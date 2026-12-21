package network

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeNM simulates nmcli.
type fakeNM struct {
	mu        sync.Mutex
	calls     []string
	state     string // device state of wlan0
	conn      string
	saved     map[string]string // name -> ssid
	connectOK bool              // after hotspot down: does a saved network connect?
	lastAdd   string
	hotspotUp []string // profile (connection add ...) of each hotspot start
	radioOff  bool
	// noScanYet: the scan list is empty until a rescan was asked for
	// (radio just switched on).
	noScanYet bool
}

func (f *fakeNM) run(ctx context.Context, name string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := strings.Join(args, " ")
	f.calls = append(f.calls, cmd)
	switch {
	case cmd == "-t general status":
		return "connected:full\n", nil
	case cmd == "radio wifi":
		if f.radioOff {
			return "disabled\n", nil
		}
		return "enabled\n", nil
	case cmd == "device wifi rescan ifname wlan0":
		f.noScanYet = false
		return "", nil
	case cmd == "radio wifi on":
		f.radioOff = false
		return "", nil
	case strings.HasPrefix(cmd, "-t -f DEVICE,STATE,CONNECTION"):
		return "wlan0:" + f.state + ":" + f.conn + "\nlo:connected (externally):lo\n", nil
	case strings.HasPrefix(cmd, "-t -f NAME,TYPE,ACTIVE"):
		var b strings.Builder
		for n := range f.saved {
			b.WriteString(strings.ReplaceAll(n, ":", `\:`) + ":802-11-wireless:no\n")
		}
		b.WriteString("Wired:802-3-ethernet:no\n")
		return b.String(), nil
	case strings.HasPrefix(cmd, "-t -f 802-11-wireless.ssid"):
		n := args[len(args)-1]
		return "802-11-wireless.ssid:" + f.saved[n] + "\nconnection.autoconnect-priority:10\n", nil
	case strings.HasPrefix(cmd, "-t -f SSID,SIGNAL,SECURITY"):
		if f.conn == HotspotConn || f.noScanYet {
			return "", nil // an access point sees no other networks
		}
		return "Home:70:WPA2\nHome:40:WPA2\nCafe\\:Guest:55:\n:30:WPA2\n", nil
	case strings.HasPrefix(cmd, "connection add"):
		f.lastAdd = cmd
		f.saved[args[7]] = args[9]
		return "", nil
	case strings.HasPrefix(cmd, "connection delete"):
		delete(f.saved, args[2])
		return "", nil
	case cmd == "connection up "+HotspotConn:
		f.hotspotUp = append(f.hotspotUp, f.lastAdd)
		f.state, f.conn = "connected", HotspotConn
		return "", nil
	case cmd == "connection down "+HotspotConn:
		if f.connectOK {
			f.state, f.conn = "connected", "boxify-Home"
		} else {
			f.state, f.conn = "disconnected", "--"
		}
		return "", nil
	}
	return "", nil
}

func newFake() (*fakeNM, *Manager) {
	f := &fakeNM{state: "disconnected", conn: "--", saved: map[string]string{}}
	return f, &Manager{Run: f.run, Interface: "wlan0"}
}

func TestSplitTerse(t *testing.T) {
	got := splitTerse(`Cafe\:Guest:55:`)
	if len(got) != 3 || got[0] != "Cafe:Guest" || got[1] != "55" || got[2] != "" {
		t.Fatalf("%q", got)
	}
}

func TestScanSavedAddDelete(t *testing.T) {
	f, m := newFake()
	ctx := context.Background()
	vis, err := m.Scan(ctx)
	if err != nil || len(vis) != 2 || vis[0].SSID != "Home" || vis[0].Signal != 70 || vis[1].SSID != "Cafe:Guest" {
		t.Fatalf("%+v %v", vis, err)
	}
	if err := m.Add(ctx, "Home", "short", 10); err == nil {
		t.Fatal("short password accepted")
	}
	if err := m.Add(ctx, "Home", "longenough", 10); err != nil {
		t.Fatal(err)
	}
	saved, _ := m.Saved(ctx)
	if len(saved) != 1 || saved[0].Name != "boxify-Home" || saved[0].SSID != "Home" {
		t.Fatalf("%+v", saved)
	}
	if err := m.Delete(ctx, HotspotConn); err == nil {
		t.Fatal("hotspot deletable")
	}
	m.Delete(ctx, "boxify-Home")
	if len(f.saved) != 0 {
		t.Fatal("not deleted")
	}
}

func TestSetupOpensHotspotAndRetry(t *testing.T) {
	f, m := newFake()
	f.noScanYet = true // first start: the list fills only after a rescan
	var started atomic.Int32
	s := &Setup{M: m, ScanWait: time.Millisecond, SSID: "boxify-setup", Password: "boxify-setup", Grace: 50 * time.Millisecond,
		Interval: 10 * time.Millisecond, OnStart: func() { started.Add(1) }}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Start(ctx, time.Second)
	deadline := time.Now().Add(2 * time.Second)
	for (!s.Active() || started.Load() == 0) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !s.Active() || started.Load() != 1 {
		t.Fatalf("hotspot not started (active=%v started=%d)", s.Active(), started.Load())
	}
	if seen := s.Seen(); len(seen) != 2 || seen[0].SSID != "Home" {
		t.Fatalf("networks seen before opening the hotspot: %+v", seen)
	}
	if list, _ := m.Scan(ctx); len(list) != 0 {
		t.Fatalf("fake: scan while hotspot open should be empty, got %+v", list)
	}
	f.mu.Lock()
	prof := f.hotspotUp[0]
	f.mu.Unlock()
	for _, want := range []string{"802-11-wireless.mode ap", "wifi-sec.key-mgmt wpa-psk", "wifi-sec.pmf disable", "wifi-sec.psk boxify-setup", "ipv4.method shared"} {
		if !strings.Contains(prof, want) {
			t.Errorf("hotspot profile lacks %q: %s", want, prof)
		}
	}
	// no saved network connects: hotspot reopens (quietly)
	if s.Retry(ctx, 50*time.Millisecond) || !s.Active() || started.Load() != 1 {
		t.Fatalf("retry without network: active=%v started=%d", s.Active(), started.Load())
	}
	// a network connects: setup ends
	f.mu.Lock()
	f.connectOK = true
	f.mu.Unlock()
	if !s.Retry(ctx, time.Second) || s.Active() {
		t.Fatal("retry with network did not finish setup")
	}
}

func TestSetupStaysQuietWhenConnected(t *testing.T) {
	f, m := newFake()
	f.state, f.conn = "connected", "boxify-Home"
	s := &Setup{M: m, ScanWait: time.Millisecond, SSID: "x", Grace: 30 * time.Millisecond, Interval: 5 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	s.Run(ctx)
	if s.Active() {
		t.Fatal("hotspot opened although connected")
	}
}

func TestSetupRetriesSavedNetworksWhenIdle(t *testing.T) {
	f, m := newFake()
	s := &Setup{M: m, ScanWait: time.Millisecond, SSID: "boxify-setup", Password: "boxify-setup", Grace: 0,
		Interval: 5 * time.Millisecond, RetryEvery: 80 * time.Millisecond, RetryTimeout: 30 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Start(ctx, time.Second)
	waitFor(t, s.Active)
	// someone uses the setup page: no retry while in use
	for i := 0; i < 30; i++ {
		s.Touch()
		time.Sleep(5 * time.Millisecond)
	}
	if !s.Active() {
		t.Fatal("retried while the setup page was in use")
	}
	// home network is back: the idle retry finds it
	f.mu.Lock()
	f.connectOK = true
	f.mu.Unlock()
	waitFor(t, func() bool { return !s.Active() })
	if st, _ := m.Status(ctx); st.State != "connected" || st.Hotspot {
		t.Fatalf("status %+v", st)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timeout")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAddReplacesProfileWithSameSSID(t *testing.T) {
	f, m := newFake()
	f.saved["netplan-wlan0-Home"] = "Home"
	if err := m.Add(context.Background(), "Home", "newpassword", 10); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.saved["netplan-wlan0-Home"]; ok || f.saved["boxify-Home"] != "Home" || len(f.saved) != 1 {
		t.Fatalf("profiles: %v", f.saved)
	}
}

func TestOpenOnRequestAndBackWhenIdle(t *testing.T) {
	f, m := newFake()
	f.state, f.conn, f.connectOK = "connected", "boxify-Home", true
	var started atomic.Int32
	s := &Setup{M: m, ScanWait: time.Millisecond, SSID: "boxify-setup", Password: "boxify-setup", Grace: time.Hour,
		Interval: 5 * time.Millisecond, RetryEvery: 60 * time.Millisecond, RetryTimeout: 50 * time.Millisecond,
		OnStart: func() { started.Add(1) }}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Start(ctx, time.Second)
	waitFor(t, s.Ready)
	if err := s.Open(ctx); err != nil || !s.Active() || started.Load() != 1 {
		t.Fatalf("open: %v active=%v", err, s.Active())
	}
	waitFor(t, func() bool { return !s.Active() })
	if st, _ := m.Status(ctx); st.Connection != "boxify-Home" {
		t.Fatalf("not back home: %+v", st)
	}
}

func TestEnableRadio(t *testing.T) {
	f := &fakeNM{saved: map[string]string{}, radioOff: true}
	m := &Manager{Interface: "wlan0", Run: f.run}
	on, err := m.EnableRadio(context.Background())
	if err != nil || !on || f.radioOff {
		t.Fatalf("radio off: on=%v err=%v still off=%v", on, err, f.radioOff)
	}
	on, err = m.EnableRadio(context.Background())
	if err != nil || on {
		t.Fatalf("radio already on: on=%v err=%v", on, err)
	}
}

func TestSavedEmptyIsNotNil(t *testing.T) {
	f := &fakeNM{saved: map[string]string{}}
	m := &Manager{Interface: "wlan0", Run: f.run}
	list, err := m.Saved(context.Background())
	if err != nil || list == nil {
		t.Fatalf("want empty non-nil list (JSON []), got %#v, %v", list, err)
	}
}

func TestMergeVisible(t *testing.T) {
	got := MergeVisible([]Visible{{SSID: "Home", Signal: 40}, {SSID: "Cafe", Signal: 55}}, []Visible{{SSID: "Home", Signal: 70}, {SSID: ""}}, nil)
	if len(got) != 2 || got[0].SSID != "Home" || got[0].Signal != 70 || got[1].SSID != "Cafe" {
		t.Fatalf("%+v", got)
	}
}
