package buttons

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestParseKey(t *testing.T) {
	for in, want := range map[string]uint16{"KEY_VOLUMEUP": 115, "key_nextsong": 163, "164": 164} {
		if got, err := ParseKey(in); err != nil || got != want {
			t.Errorf("ParseKey(%q) = %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "KEY_NOPE", "0", "70000"} {
		if _, err := ParseKey(in); err == nil {
			t.Errorf("ParseKey(%q) accepted", in)
		}
	}
}

func TestCaps(t *testing.T) {
	// KEY_VOLUMEDOWN (114), KEY_VOLUMEUP (115) in word 1; KEY_SHUFFLE (410) in word 6
	c := parseCaps("4000000 0 0 0 0 c000000000000 0\n")
	if !c.has(114) || !c.has(115) || !c.has(410) || c.has(163) || c.has(2) || c.has(2000) {
		t.Fatalf("caps = %x", c)
	}
}

func writeCaps(t *testing.T, sys, event, keyCaps string) {
	t.Helper()
	d := filepath.Join(sys, event, "device", "capabilities")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "key"), []byte(keyCaps+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	sys := t.TempDir()
	writeCaps(t, sys, "event0", "1000000000007 ff9f207ac14057ff febeffdfffefffff fffffffffffffffe") // keyboard
	writeCaps(t, sys, "event1", "c000000000000 0")                                                  // volume buttons
	writeCaps(t, sys, "event2", "800000000 0 0")                                                    // KEY_NEXTSONG (163)
	writeCaps(t, sys, "event3", "0")                                                                // no keys
	writeCaps(t, sys, "event4", "1 0")                                                              // KEY_F... (64), not mapped
	got := Find(sys, "/dev/input", []uint16{114, 115, 163})
	want := []string{"/dev/input/event1", "/dev/input/event2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func key(code uint16, value int32) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, inputEvent{Type: evKey, Code: code, Value: value})
	binary.Write(&b, binary.LittleEndian, inputEvent{}) // EV_SYN
	return b.Bytes()
}

func lookup(m map[uint16]string) func(uint16) string {
	return func(c uint16) string { return m[c] }
}

type recorder struct {
	mu   sync.Mutex
	cmds []string
}

func (r *recorder) cmd(_ context.Context, c string) {
	r.mu.Lock()
	r.cmds = append(r.cmds, c)
	r.mu.Unlock()
}

func (r *recorder) get() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.cmds...)
}

func TestPresses(t *testing.T) {
	rec := &recorder{}
	b := &Buttons{Lookup: lookup(DefaultKeys()), Command: rec.cmd}
	var in []byte
	for _, c := range []uint16{163, 165, 164, 30 /* KEY_A: not mapped */, 115} {
		in = append(in, key(c, 1)...)
		in = append(in, key(c, 2)...) // kernel autorepeat is ignored
		in = append(in, key(c, 0)...)
	}
	if err := b.read(context.Background(), bytes.NewReader(in)); err != io.EOF {
		t.Fatalf("err = %v", err)
	}
	want := []string{"next", "prev", "play_pause", "vol_up"}
	if got := rec.get(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestHeldVolumeRepeats(t *testing.T) {
	rec := &recorder{}
	b := &Buttons{Lookup: lookup(DefaultKeys()), Command: rec.cmd, RepeatDelay: 40 * time.Millisecond, RepeatInterval: 20 * time.Millisecond}
	pr, pw := io.Pipe()
	done := make(chan error)
	go func() { done <- b.read(context.Background(), pr) }()

	pw.Write(key(114, 1))
	time.Sleep(150 * time.Millisecond)
	pw.Write(key(114, 0))
	n := len(rec.get())
	if n < 3 {
		t.Fatalf("held volume button ran %d times", n)
	}
	// a held next button doesn't repeat
	pw.Write(key(163, 1))
	time.Sleep(100 * time.Millisecond)
	pw.Write(key(163, 0))
	pw.Close()
	<-done
	got := rec.get()
	if len(got) < n+1 || got[len(got)-1] != "next" || len(got) > n+2 { // at most one repeat in flight at release
		t.Fatalf("after release: %v", got)
	}
	for _, c := range got[:len(got)-1] {
		if c != "vol_down" {
			t.Fatalf("unexpected %v", got)
		}
	}
}

func TestRunReopensDevices(t *testing.T) {
	sys, dev := t.TempDir(), t.TempDir()
	writeCaps(t, sys, "event5", "c000000000000 0")
	// a regular file stands in for the device: read hits EOF, the device is
	// closed and opened again on the next scan
	if err := os.WriteFile(filepath.Join(dev, "event5"), key(115, 1), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	b := &Buttons{Lookup: lookup(map[uint16]string{115: "next"}), Command: rec.cmd, SysDir: sys, DevDir: dev, Rescan: 20 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for len(rec.get()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(rec.get()) < 2 {
		t.Fatalf("commands = %v", rec.get())
	}
}
