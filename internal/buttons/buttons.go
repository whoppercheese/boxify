// Package buttons turns hardware buttons into player commands.
//
// Buttons are wired to GPIO pins and turned into media keys by the kernel
// (dtoverlay=gpio-key in config.txt), so they show up as input devices like
// a keyboard. The kernel debounces them; this package only finds the
// devices, reads key presses and maps them to commands.
package buttons

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"math/bits"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Linux key codes (linux/input-event-codes.h) a button can send.
var KeyNames = map[string]uint16{
	"KEY_MUTE":         113,
	"KEY_VOLUMEDOWN":   114,
	"KEY_VOLUMEUP":     115,
	"KEY_NEXTSONG":     163,
	"KEY_PLAYPAUSE":    164,
	"KEY_PREVIOUSSONG": 165,
	"KEY_STOPCD":       166,
	"KEY_PLAYCD":       200,
	"KEY_PAUSECD":      201,
	"KEY_SHUFFLE":      410,
	"KEY_F1":           59,
	"KEY_F2":           60,
	"KEY_F3":           61,
	"KEY_F4":           62,
	"KEY_F5":           63,
	"KEY_F6":           64,
}

// KeyName returns the name of a key code (KEY_VOLUMEUP), or "KEY_<code>".
func KeyName(code uint16) string {
	for n, c := range KeyNames {
		if c == code {
			return n
		}
	}
	return "KEY_" + strconv.Itoa(int(code))
}

// DefaultKeys maps the media keys to commands.
func DefaultKeys() map[uint16]string {
	return map[uint16]string{
		114: "vol_down",
		115: "vol_up",
		163: "next",
		164: "play_pause",
		165: "prev",
		166: "stop",
		200: "resume",
		201: "pause",
	}
}

// ParseKey accepts a key name (KEY_VOLUMEUP) or a key code (115).
func ParseKey(s string) (uint16, error) {
	if c, ok := KeyNames[strings.ToUpper(strings.TrimSpace(s))]; ok {
		return c, nil
	}
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 16)
	if err != nil || n == 0 || n > 767 {
		return 0, fmt.Errorf("unknown key %q (use a name like KEY_VOLUMEUP or a key code)", s)
	}
	return uint16(n), nil
}

// Repeating commands fire again while their button is held.
var repeating = map[string]bool{"vol_up": true, "vol_down": true}

// Keys a keyboard has and a button device doesn't: devices with these are
// keyboards (or the RFID reader) and are left alone.
var keyboardKeys = []uint16{2 /* KEY_1 */, 30 /* KEY_A */}

type Buttons struct {
	// Lookup returns the command for a pressed key ("" = none); called on
	// every press, so changes in the web UI apply right away.
	Lookup func(code uint16) string
	// Runs a command; called from the device goroutines.
	Command func(ctx context.Context, cmd string)
	Log     *slog.Logger
	// Key codes that mark an input device as buttons (default: all of
	// KeyNames).
	Codes []uint16
	// Fixed input devices; empty = find them (input devices that send one of
	// Codes and are not keyboards), and keep looking.
	Devices []string

	// For tests; defaults /sys/class/input, /dev/input, 5 s, 500 ms, 250 ms.
	SysDir, DevDir string
	Rescan         time.Duration
	RepeatDelay    time.Duration
	RepeatInterval time.Duration
}

func (b *Buttons) defaults() {
	if b.Log == nil {
		b.Log = slog.Default()
	}
	if b.Codes == nil {
		for _, c := range KeyNames {
			b.Codes = append(b.Codes, c)
		}
	}
	if b.SysDir == "" {
		b.SysDir = "/sys/class/input"
	}
	if b.DevDir == "" {
		b.DevDir = "/dev/input"
	}
	if b.Rescan == 0 {
		b.Rescan = 5 * time.Second
	}
	if b.RepeatDelay == 0 {
		b.RepeatDelay = 500 * time.Millisecond
	}
	if b.RepeatInterval == 0 {
		b.RepeatInterval = 250 * time.Millisecond
	}
}

// Find returns the button devices: event devices whose key capabilities
// include one of codes but no keyboard keys.
func Find(sysDir, devDir string, codes []uint16) []string {
	matches, _ := filepath.Glob(filepath.Join(sysDir, "event*"))
	sort.Strings(matches)
	var out []string
	for _, m := range matches {
		raw, err := os.ReadFile(filepath.Join(m, "device", "capabilities", "key"))
		if err != nil {
			continue
		}
		caps := parseCaps(string(raw))
		if caps.has(keyboardKeys...) {
			continue
		}
		if caps.has(codes...) {
			out = append(out, filepath.Join(devDir, filepath.Base(m)))
		}
	}
	return out
}

// caps is a key bitmap as the kernel prints it in sysfs: hex words of
// unsigned long, most significant first.
type caps []uint64

func parseCaps(s string) caps {
	f := strings.Fields(s)
	c := make(caps, len(f))
	for i, w := range f {
		v, _ := strconv.ParseUint(w, 16, 64)
		c[len(f)-1-i] = v
	}
	return c
}

func (c caps) has(codes ...uint16) bool {
	for _, code := range codes {
		i, bit := int(code)/bits.UintSize, uint(code)%bits.UintSize
		if i < len(c) && c[i]&(1<<bit) != 0 {
			return true
		}
	}
	return false
}

// Run reads the button devices until ctx is done.
func (b *Buttons) Run(ctx context.Context) {
	b.defaults()
	var mu sync.Mutex
	open := map[string]bool{}
	scan := func() {
		devs := b.Devices
		if len(devs) == 0 {
			devs = Find(b.SysDir, b.DevDir, b.Codes)
		}
		for _, dev := range devs {
			mu.Lock()
			busy := open[dev]
			mu.Unlock()
			if busy {
				continue
			}
			f, err := os.Open(dev)
			if err != nil {
				continue
			}
			mu.Lock()
			open[dev] = true
			mu.Unlock()
			b.Log.Info("buttons opened", "device", dev)
			go func() {
				stop := context.AfterFunc(ctx, func() { f.Close() })
				err := b.read(ctx, f)
				stop()
				f.Close()
				if ctx.Err() == nil {
					b.Log.Warn("buttons closed", "device", dev, "err", err)
				}
				mu.Lock()
				delete(open, dev)
				mu.Unlock()
			}()
		}
	}
	scan()
	t := time.NewTicker(b.Rescan)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			scan()
		}
	}
}

// inputEvent is struct input_event on 64-bit Linux (timeval = 2 × int64).
type inputEvent struct {
	Sec, Usec int64
	Type      uint16
	Code      uint16
	Value     int32
}

const evKey = 0x01

// read handles the key events from r: a press runs the key's command; a
// held volume button repeats it until it is released.
func (b *Buttons) read(ctx context.Context, r io.Reader) error {
	b.defaults()
	held := map[uint16]context.CancelFunc{}
	defer func() {
		for _, cancel := range held {
			cancel()
		}
	}()
	var ev inputEvent
	for {
		if err := binary.Read(r, binary.LittleEndian, &ev); err != nil {
			return err
		}
		if ev.Type != evKey || ev.Code < 59 { // ignore Esc, letters, digits, Enter …
			continue
		}
		switch ev.Value {
		case 1: // press
			cmd := b.Lookup(ev.Code)
			b.Log.Debug("button", "key", ev.Code, "command", cmd)
			if cmd == "" {
				continue
			}
			b.Command(ctx, cmd)
			if repeating[cmd] && held[ev.Code] == nil {
				release, cancel := context.WithCancel(ctx)
				held[ev.Code] = cancel
				go b.repeat(ctx, release, cmd)
			}
		case 0: // release
			if cancel := held[ev.Code]; cancel != nil {
				cancel()
				delete(held, ev.Code)
			}
		} // 2 = kernel autorepeat: we repeat ourselves
	}
}

// repeat runs cmd until release is done. Commands get ctx, so a release
// doesn't cancel one that is running.
func (b *Buttons) repeat(ctx, release context.Context, cmd string) {
	select {
	case <-release.Done():
		return
	case <-time.After(b.RepeatDelay):
	}
	t := time.NewTicker(b.RepeatInterval)
	defer t.Stop()
	for release.Err() == nil {
		b.Command(ctx, cmd)
		select {
		case <-release.Done():
		case <-t.C:
		}
	}
}
