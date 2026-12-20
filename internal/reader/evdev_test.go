package reader

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func keyEvents(codes ...uint16) []byte {
	var b bytes.Buffer
	for _, c := range codes {
		for _, v := range []int32{1, 0} { // press, release
			binary.Write(&b, binary.LittleEndian, inputEvent{Type: evKey, Code: c, Value: v})
		}
		binary.Write(&b, binary.LittleEndian, inputEvent{}) // EV_SYN
	}
	return b.Bytes()
}

// digits returns key codes for a string of digits.
func digits(s string) []uint16 {
	m := map[rune]uint16{'1': 2, '2': 3, '3': 4, '4': 5, '5': 6, '6': 7, '7': 8, '8': 9, '9': 10, '0': 11}
	var out []uint16
	for _, r := range s {
		out = append(out, m[r])
	}
	return out
}

func TestParseEvents(t *testing.T) {
	var in []byte
	in = append(in, keyEvents(append(digits("0012345678"), keyEnter)...)...)
	in = append(in, keyEvents(append(digits("12"), keyEnter)...)...)                   // too short: noise
	in = append(in, keyEvents(append(append(digits("55"), 30), keyEnter)...)...)       // letter 'a' resets
	in = append(in, keyEvents(append([]uint16{82, 79, 80, 81, 75}, keyKPEnter)...)...) // keypad
	var got []string
	err := parseEvents(bytes.NewReader(in), func(id string) { got = append(got, id) })
	if err != io.EOF {
		t.Fatalf("err = %v", err)
	}
	want := []string{"0012345678", "01234"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{"0012345678": true, "1234": true, "123": false, "12a4": false, "": false} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) != %v", id, want)
		}
	}
}

func TestFindDevice(t *testing.T) {
	dir := t.TempDir()
	if FindDevice(dir) != "" {
		t.Fatal("found a device in an empty dir")
	}
	for _, n := range []string{"usb-Logitech_Keyboard-event-kbd", "usb-Sycreader_RFID_Technology_SYC_ID_IC_USB_Reader-event-kbd", "usb-Mouse-event-mouse"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o644)
	}
	if got := filepath.Base(FindDevice(dir)); got != "usb-Sycreader_RFID_Technology_SYC_ID_IC_USB_Reader-event-kbd" {
		t.Fatalf("got %s", got)
	}
	os.Remove(filepath.Join(dir, "usb-Sycreader_RFID_Technology_SYC_ID_IC_USB_Reader-event-kbd"))
	if got := filepath.Base(FindDevice(dir)); got != "usb-Logitech_Keyboard-event-kbd" {
		t.Fatalf("fallback: got %s", got)
	}
}
