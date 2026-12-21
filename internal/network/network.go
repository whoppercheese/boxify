// Package network manages WLAN connections through NetworkManager (nmcli)
// and the setup hotspot used when no known network is in range.
package network

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Runner runs a command and returns its stdout (replaceable in tests).
type Runner func(ctx context.Context, name string, args ...string) (string, error)

func ExecRunner(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return string(out), fmt.Errorf("%s: %s", name, strings.TrimSpace(string(ee.Stderr)))
		}
	}
	return string(out), err
}

const (
	// Prefix of connections created by boxify.
	connPrefix  = "boxify-"
	HotspotConn = "boxify-setup"
	// Default NetworkManager address of the hotspot (shared mode).
	HotspotAddr = "10.42.0.1"
)

type Manager struct {
	Run       Runner
	Interface string // e.g. wlan0
}

func New(iface string) *Manager {
	if iface == "" {
		iface = "wlan0"
	}
	return &Manager{Run: ExecRunner, Interface: iface}
}

// Available reports whether nmcli exists and NetworkManager runs.
func (m *Manager) Available(ctx context.Context) bool {
	_, err := m.Run(ctx, "nmcli", "-t", "general", "status")
	return err == nil
}

// splitTerse splits one line of `nmcli -t` output (":" separated, "\:" escaped).
func splitTerse(line string) []string {
	var out []string
	var cur strings.Builder
	esc := false
	for _, r := range line {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case r == '\\':
			esc = true
		case r == ':':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	return append(out, cur.String())
}

type Saved struct {
	Name     string `json:"name"`
	SSID     string `json:"ssid"`
	Priority int    `json:"priority"`
	Active   bool   `json:"active"`
}

// Saved lists the saved WLAN connections (without the setup hotspot).
func (m *Manager) Saved(ctx context.Context) ([]Saved, error) {
	out, err := m.Run(ctx, "nmcli", "-t", "-f", "NAME,TYPE,ACTIVE", "connection", "show")
	if err != nil {
		return nil, err
	}
	list := []Saved{} // [] not null in JSON: a fresh box has no saved network
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := splitTerse(line)
		if len(f) < 3 || f[1] != "802-11-wireless" || f[0] == HotspotConn {
			continue
		}
		s := Saved{Name: f[0], Active: f[2] == "yes"}
		detail, err := m.Run(ctx, "nmcli", "-t", "-f", "802-11-wireless.ssid,connection.autoconnect-priority", "connection", "show", f[0])
		if err == nil {
			for _, d := range strings.Split(detail, "\n") {
				k, v, _ := strings.Cut(d, ":")
				switch k {
				case "802-11-wireless.ssid":
					s.SSID = v
				case "connection.autoconnect-priority":
					s.Priority, _ = strconv.Atoi(v)
				}
			}
		}
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Priority > list[j].Priority })
	return list, nil
}

type Visible struct {
	SSID     string `json:"ssid"`
	Signal   int    `json:"signal"`
	Security string `json:"security"`
}

// Scan lists visible networks (strongest first, one entry per SSID).
func (m *Manager) Scan(ctx context.Context) ([]Visible, error) {
	out, err := m.Run(ctx, "nmcli", "-t", "-f", "SSID,SIGNAL,SECURITY", "device", "wifi", "list", "ifname", m.Interface, "--rescan", "auto")
	if err != nil {
		return nil, err
	}
	best := map[string]Visible{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := splitTerse(line)
		if len(f) < 3 || f[0] == "" {
			continue
		}
		sig, _ := strconv.Atoi(f[1])
		if v, ok := best[f[0]]; !ok || sig > v.Signal {
			best[f[0]] = Visible{SSID: f[0], Signal: sig, Security: f[2]}
		}
	}
	list := make([]Visible, 0, len(best))
	for _, v := range best {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Signal > list[j].Signal })
	return list, nil
}

// Add saves a WLAN (WPA-PSK or open). Higher priority is tried first.
func (m *Manager) Add(ctx context.Context, ssid, psk string, priority int) error {
	if ssid == "" || len(ssid) > 32 {
		return errors.New("ssid must be 1..32 characters")
	}
	if psk != "" && (len(psk) < 8 || len(psk) > 63) {
		return errors.New("password must be 8..63 characters")
	}
	name := connPrefix + ssid
	// One profile per network: replace older ones (also those not made by boxify).
	if saved, err := m.Saved(ctx); err == nil {
		for _, s := range saved {
			if s.SSID == ssid && s.Name != name {
				_, _ = m.Run(ctx, "nmcli", "connection", "delete", s.Name)
			}
		}
	}
	_, _ = m.Run(ctx, "nmcli", "connection", "delete", name) // replace if present
	args := []string{"connection", "add", "type", "wifi", "ifname", m.Interface, "con-name", name, "ssid", ssid,
		"connection.autoconnect", "yes", "connection.autoconnect-priority", strconv.Itoa(priority)}
	if psk != "" {
		args = append(args, "wifi-sec.key-mgmt", "wpa-psk", "wifi-sec.psk", psk)
	}
	_, err := m.Run(ctx, "nmcli", args...)
	return err
}

// Delete removes a saved connection.
func (m *Manager) Delete(ctx context.Context, name string) error {
	if name == HotspotConn {
		return errors.New("cannot delete the setup hotspot")
	}
	_, err := m.Run(ctx, "nmcli", "connection", "delete", name)
	return err
}

type Status struct {
	State      string `json:"state"` // connected, connecting, disconnected, unavailable
	Connection string `json:"connection,omitempty"`
	Hotspot    bool   `json:"hotspot"`
}

// Status returns the state of the WLAN interface.
func (m *Manager) Status(ctx context.Context) (Status, error) {
	out, err := m.Run(ctx, "nmcli", "-t", "-f", "DEVICE,STATE,CONNECTION", "device", "status")
	if err != nil {
		return Status{}, err
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := splitTerse(line)
		if len(f) < 3 || f[0] != m.Interface {
			continue
		}
		st := Status{State: f[1], Connection: f[2]}
		if strings.HasPrefix(st.State, "connecting") {
			st.State = "connecting"
		}
		st.Hotspot = st.Connection == HotspotConn
		if st.Connection == "--" {
			st.Connection = ""
		}
		return st, nil
	}
	return Status{State: "unavailable"}, nil
}

// EnableRadio switches the WLAN radio on if NetworkManager has it off.
// Raspberry Pi OS ships with the radio off until a WLAN country is set in
// Raspberry Pi Imager; without it neither saved networks nor the setup
// hotspot can come up. Reports whether it had to switch it on.
func (m *Manager) EnableRadio(ctx context.Context) (bool, error) {
	out, err := m.Run(ctx, "nmcli", "radio", "wifi")
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(out) == "enabled" {
		return false, nil
	}
	_, err = m.Run(ctx, "nmcli", "radio", "wifi", "on")
	return err == nil, err
}

// StartHotspot opens the setup WLAN.
//
// The profile is spelled out instead of using `nmcli device wifi hotspot`:
// that one enables protected management frames (and WPA3 where offered),
// which the Pi's brcmfmac chip does not handle in AP mode – the network is
// visible but phones fail to join with "wrong password".
func (m *Manager) StartHotspot(ctx context.Context, ssid, password string) error {
	_, _ = m.Run(ctx, "nmcli", "connection", "delete", HotspotConn) // recreate with current settings
	args := []string{"connection", "add", "type", "wifi", "ifname", m.Interface, "con-name", HotspotConn, "ssid", ssid,
		"connection.autoconnect", "no",
		"802-11-wireless.mode", "ap", "802-11-wireless.band", "bg",
		"ipv4.method", "shared", "ipv6.method", "disabled"}
	if password != "" {
		args = append(args,
			"wifi-sec.key-mgmt", "wpa-psk", "wifi-sec.proto", "rsn",
			"wifi-sec.pairwise", "ccmp", "wifi-sec.group", "ccmp",
			"wifi-sec.pmf", "disable", "wifi-sec.psk", password)
	}
	if _, err := m.Run(ctx, "nmcli", args...); err != nil {
		return err
	}
	_, err := m.Run(ctx, "nmcli", "connection", "up", HotspotConn)
	return err
}

// StopHotspot closes the setup WLAN; NetworkManager then tries the saved networks.
func (m *Manager) StopHotspot(ctx context.Context) error {
	_, err := m.Run(ctx, "nmcli", "connection", "down", HotspotConn)
	return err
}

// WaitConnected polls until the interface is connected (not to the hotspot) or the timeout ends.
func (m *Manager) WaitConnected(ctx context.Context, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if st, err := m.Status(ctx); err == nil && st.State == "connected" && !st.Hotspot {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(2 * time.Second):
		}
	}
	return false
}

// MergeVisible joins scan results (strongest signal per SSID first; the
// list without a name is left out).
func MergeVisible(lists ...[]Visible) []Visible {
	best := map[string]Visible{}
	for _, l := range lists {
		for _, v := range l {
			if v.SSID == "" {
				continue
			}
			if o, ok := best[v.SSID]; !ok || v.Signal > o.Signal {
				best[v.SSID] = v
			}
		}
	}
	out := make([]Visible, 0, len(best))
	for _, v := range best {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Signal > out[j].Signal })
	return out
}
