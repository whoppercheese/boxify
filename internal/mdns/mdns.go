// Package mdns lets boxes find the companion in the home network without
// typing an address: the companion answers mDNS queries for _boxify._tcp
// (like avahi/Bonjour), the box asks for it.
//
// Only what boxify needs: one service, IPv4, legacy unicast answers.
package mdns

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/sys/unix"
)

// Service is the DNS-SD service type of the companion.
const Service = "_boxify._tcp.local."

var group = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

// Responder announces the companion.
type Responder struct {
	Instance string   // e.g. "boxify server"
	Host     string   // host name without .local (default: os.Hostname)
	Port     int      // HTTP port
	TXT      []string // e.g. "url=http://server.fritz.box:8090", "v=1"
	Log      *slog.Logger
}

func (r *Responder) instanceName() string {
	return escapeLabel(r.Instance) + "." + Service
}

func escapeLabel(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, ".", `\.`)
}

// Answer builds the response to a query, or nil if it is not for us.
// addrs are the IPv4 addresses to announce.
func (r *Responder) Answer(query []byte, addrs []net.IP, unicast bool) []byte {
	var p dnsmessage.Parser
	h, err := p.Start(query)
	if err != nil || h.Response {
		return nil
	}
	qs, err := p.AllQuestions()
	if err != nil {
		return nil
	}
	inst := strings.ToLower(r.instanceName())
	want := false
	var asked []dnsmessage.Question
	for _, q := range qs {
		n := strings.ToLower(q.Name.String())
		if (n == Service && (q.Type == dnsmessage.TypePTR || q.Type == dnsmessage.TypeALL)) ||
			(n == inst && (q.Type == dnsmessage.TypeSRV || q.Type == dnsmessage.TypeTXT || q.Type == dnsmessage.TypeALL)) {
			want = true
			asked = append(asked, q)
		}
	}
	if !want {
		return nil
	}
	svc := dnsmessage.MustNewName(Service)
	in, err := dnsmessage.NewName(r.instanceName())
	if err != nil {
		return nil
	}
	host, err := dnsmessage.NewName(r.Host + ".local.")
	if err != nil {
		return nil
	}
	ttl := uint32(120)
	hdr := dnsmessage.ResourceHeader{Class: dnsmessage.ClassINET, TTL: ttl}
	if !unicast {
		hdr.Class |= 1 << 15 // cache flush
	}
	resp := dnsmessage.Message{Header: dnsmessage.Header{Response: true, Authoritative: true}}
	if unicast { // legacy unicast: echo ID and questions
		resp.ID = h.ID
		resp.Questions = asked
	}
	ptrHdr := hdr
	ptrHdr.Name, ptrHdr.Class = svc, dnsmessage.ClassINET // shared record: no cache flush
	resp.Answers = append(resp.Answers, dnsmessage.Resource{Header: ptrHdr, Body: &dnsmessage.PTRResource{PTR: in}})
	srvHdr := hdr
	srvHdr.Name = in
	resp.Additionals = append(resp.Additionals, dnsmessage.Resource{Header: srvHdr, Body: &dnsmessage.SRVResource{Target: host, Port: uint16(r.Port)}})
	txt := r.TXT
	if len(txt) == 0 {
		txt = []string{""}
	}
	resp.Additionals = append(resp.Additionals, dnsmessage.Resource{Header: srvHdr, Body: &dnsmessage.TXTResource{TXT: txt}})
	for _, ip := range addrs {
		if v4 := ip.To4(); v4 != nil {
			aHdr := hdr
			aHdr.Name = host
			resp.Additionals = append(resp.Additionals, dnsmessage.Resource{Header: aHdr, Body: &dnsmessage.AResource{A: [4]byte(v4)}})
		}
	}
	b, err := resp.Pack()
	if err != nil {
		return nil
	}
	return b
}

func reuse(network, address string, c syscall.RawConn) error {
	var serr error
	err := c.Control(func(fd uintptr) {
		if serr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEADDR, 1); serr != nil {
			return
		}
		serr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEPORT, 1)
	})
	return errors.Join(err, serr)
}

func localAddrs() []net.IP {
	var out []net.IP
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				out = append(out, n.IP.To4())
			}
		}
	}
	return out
}

// Run answers queries until ctx ends. It shares port 5353 with avahi, if
// that runs too.
func (r *Responder) Run(ctx context.Context) error {
	lc := net.ListenConfig{Control: reuse}
	pc, err := lc.ListenPacket(ctx, "udp4", "0.0.0.0:5353")
	if err != nil {
		return err
	}
	defer pc.Close()
	go func() { <-ctx.Done(); pc.Close() }()
	uc := pc.(*net.UDPConn)
	joined := 0
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagMulticast == 0 || ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		if err := joinGroup(uc, &ifc); err == nil {
			joined++
		}
	}
	if joined == 0 {
		return errors.New("mdns: no multicast interface (in Docker: network_mode: host)")
	}
	buf := make([]byte, 9000)
	for {
		n, src, err := uc.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		unicast := src.Port != 5353
		resp := r.Answer(buf[:n], localAddrs(), unicast)
		if resp == nil {
			continue
		}
		dst := group
		if unicast {
			dst = src
		}
		if _, err := uc.WriteToUDP(resp, dst); err != nil && r.Log != nil {
			r.Log.Debug("mdns answer", "err", err)
		}
	}
}

func joinGroup(c *net.UDPConn, ifc *net.Interface) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var serr error
	err = raw.Control(func(fd uintptr) {
		mreq := &unix.IPMreqn{Multiaddr: [4]byte{224, 0, 0, 251}, Ifindex: int32(ifc.Index)}
		serr = unix.SetsockoptIPMreqn(int(fd), unix.IPPROTO_IP, unix.IP_ADD_MEMBERSHIP, mreq)
	})
	return errors.Join(err, serr)
}

// Found is a companion that answered.
type Found struct {
	Instance string
	Addr     net.IP // where the answer came from
	Port     int
	TXT      map[string]string
}

// URL is the address a box should use: the url from TXT if the companion
// announced one, else the address the answer came from.
func (f Found) URL() string {
	if u := f.TXT["url"]; strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return strings.TrimRight(u, "/")
	}
	return "http://" + net.JoinHostPort(f.Addr.String(), strconv.Itoa(f.Port))
}

// Query is the packet a box sends.
func Query() []byte {
	m := dnsmessage.Message{Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(Service), Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET}}}
	b, _ := m.Pack()
	return b
}

// Parse reads an answer; ok is false if it is not a companion.
func Parse(b []byte, from net.IP) (Found, bool) {
	var m dnsmessage.Message
	if err := m.Unpack(b); err != nil || !m.Header.Response {
		return Found{}, false
	}
	f := Found{Addr: from, TXT: map[string]string{}}
	for _, rr := range append(m.Answers, m.Additionals...) {
		switch body := rr.Body.(type) {
		case *dnsmessage.PTRResource:
			if strings.EqualFold(rr.Header.Name.String(), Service) {
				f.Instance = strings.TrimSuffix(body.PTR.String(), "."+Service)
			}
		case *dnsmessage.SRVResource:
			f.Port = int(body.Port)
		case *dnsmessage.TXTResource:
			for _, kv := range body.TXT {
				if k, v, ok := strings.Cut(kv, "="); ok {
					f.TXT[k] = v
				}
			}
		}
	}
	return f, f.Instance != "" && f.Port > 0
}

// Browse asks for companions and collects answers until timeout.
func Browse(ctx context.Context, timeout time.Duration) ([]Found, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil, err
	}
	defer c.Close()
	q := Query()
	if _, err := c.WriteToUDP(q, group); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	c.SetReadDeadline(deadline)
	go func() { // once more, in case the first query got lost
		time.Sleep(timeout / 3)
		c.WriteToUDP(q, group)
	}()
	seen := map[string]bool{}
	var out []Found
	buf := make([]byte, 9000)
	for {
		n, src, err := c.ReadFromUDP(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return out, nil
			}
			return out, err
		}
		if f, ok := Parse(buf[:n], src.IP); ok && !seen[f.URL()] {
			seen[f.URL()] = true
			out = append(out, f)
		}
	}
}
