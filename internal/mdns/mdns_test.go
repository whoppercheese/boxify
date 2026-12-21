package mdns

import (
	"net"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func TestAnswerAndParse(t *testing.T) {
	r := &Responder{Instance: "boxify server", Host: "homeserver", Port: 8090, TXT: []string{"v=1"}}
	addrs := []net.IP{net.IPv4(192, 168, 1, 5)}
	for _, unicast := range []bool{true, false} {
		resp := r.Answer(Query(), addrs, unicast)
		if resp == nil {
			t.Fatal("no answer")
		}
		f, ok := Parse(resp, net.IPv4(192, 168, 1, 5))
		if !ok || f.Instance != "boxify server" || f.Port != 8090 || f.TXT["v"] != "1" {
			t.Fatalf("parsed %+v", f)
		}
		if f.URL() != "http://192.168.1.5:8090" {
			t.Fatalf("url %s", f.URL())
		}
	}
	// announced URL wins over the source address
	r.TXT = []string{"url=http://homeserver.lan:8090/"}
	f, _ := Parse(r.Answer(Query(), addrs, true), net.IPv4(10, 0, 0, 1))
	if f.URL() != "http://homeserver.lan:8090" {
		t.Fatalf("url %s", f.URL())
	}
	// other services and answers are ignored
	other := dnsmessage.Message{Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("_http._tcp.local."), Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET}}}
	b, _ := other.Pack()
	if r.Answer(b, addrs, true) != nil {
		t.Fatal("answered another service")
	}
	if r.Answer(r.Answer(Query(), addrs, true), addrs, true) != nil {
		t.Fatal("answered an answer")
	}
	if _, ok := Parse(Query(), nil); ok {
		t.Fatal("query parsed as answer")
	}
}
