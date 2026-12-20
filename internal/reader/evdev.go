package reader

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Evdev reads a USB RFID reader that acts as a keyboard: it "types" the card
// number followed by Enter. The device is grabbed exclusively so the digits
// don't end up on a console.
type Evdev struct {
	// Device path, or "auto"/"" to find the reader among the USB keyboards
	// (and keep looking, so it can be plugged in later).
	Device string
	Log    *slog.Logger
	// Dir searched in auto mode (tests); default /dev/input/by-id.
	Dir string
}

// FindDevice returns the most likely RFID reader among the keyboard-like
// input devices in dir: one whose name hints at a reader, else the first.
func FindDevice(dir string) string {
	matches, _ := filepath.Glob(filepath.Join(dir, "*-event-kbd"))
	sort.Strings(matches)
	for _, m := range matches {
		n := strings.ToLower(filepath.Base(m))
		for _, hint := range []string{"rfid", "reader", "syc", "card", "nfc"} {
			if strings.Contains(n, hint) {
				return m
			}
		}
	}
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

func (e Evdev) device() string {
	if e.Device != "" && e.Device != "auto" {
		return e.Device
	}
	dir := e.Dir
	if dir == "" {
		dir = "/dev/input/by-id"
	}
	return FindDevice(dir)
}

const (
	evKey      = 0x01
	keyPress   = 1
	keyEnter   = 28
	keyKPEnter = 96
)

// keyDigits maps Linux key codes to digits (top row and keypad).
var keyDigits = map[uint16]byte{
	2: '1', 3: '2', 4: '3', 5: '4', 6: '5', 7: '6', 8: '7', 9: '8', 10: '9', 11: '0',
	79: '1', 80: '2', 81: '3', 75: '4', 76: '5', 77: '6', 71: '7', 72: '8', 73: '9', 82: '0',
}

// Run opens the device and keeps reopening it (reader unplugged, not yet
// present at boot) until ctx is done.
func (e Evdev) Run(ctx context.Context, cards chan<- string) error {
	log := e.Log
	if log == nil {
		log = slog.Default()
	}
	warned := false
	for ctx.Err() == nil {
		dev := e.device()
		var f *os.File
		err := errors.New("no USB keyboard-like device found")
		if dev != "" {
			f, err = os.Open(dev)
		}
		if err != nil {
			if !warned {
				log.Warn("rfid reader not available, retrying", "device", e.Device, "err", err)
				warned = true
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(2 * time.Second):
			}
			continue
		}
		warned = false
		if err := grab(f); err != nil {
			log.Warn("could not grab rfid reader exclusively", "err", err)
		}
		log.Info("rfid reader opened", "device", dev)
		go func() { <-ctx.Done(); f.Close() }()
		err = parseEvents(f, func(id string) {
			select {
			case cards <- id:
			case <-ctx.Done():
			}
		})
		f.Close()
		if ctx.Err() == nil {
			log.Warn("rfid reader closed, reopening", "err", err)
			time.Sleep(time.Second)
		}
	}
	return nil
}

// inputEvent is struct input_event on 64-bit Linux (timeval = 2 × int64).
type inputEvent struct {
	Sec, Usec int64
	Type      uint16
	Code      uint16
	Value     int32
}

// parseEvents reads input events from r and calls emit for every valid ID
// terminated by Enter.
func parseEvents(r io.Reader, emit func(string)) error {
	var buf []byte
	var ev inputEvent
	for {
		if err := binary.Read(r, binary.LittleEndian, &ev); err != nil {
			return err
		}
		if ev.Type != evKey || ev.Value != keyPress {
			continue
		}
		switch {
		case ev.Code == keyEnter || ev.Code == keyKPEnter:
			if id := string(buf); ValidID(id) {
				emit(id)
			}
			buf = buf[:0]
		default:
			if d, ok := keyDigits[ev.Code]; ok {
				if len(buf) < 64 {
					buf = append(buf, d)
				}
			} else {
				buf = buf[:0] // unexpected key: start over
			}
		}
	}
}
