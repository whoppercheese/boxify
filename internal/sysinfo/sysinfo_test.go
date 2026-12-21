package sysinfo

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRead(t *testing.T) {
	dir := t.TempDir()
	write := func(p, s string) {
		p = filepath.Join(dir, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	write("sys/devices/platform/soc/soc:firmware/get_throttled", "50005\n")
	write("sys/class/thermal/thermal_zone0/temp", "45084\n")
	write("proc/uptime", "123.45 400.00\n")
	write("etc/boxify/image-version", "abc1234\n")
	Root = dir
	defer func() { Root = "" }()
	if v, ok := Throttled(context.Background()); !ok || v != 0x50005 {
		t.Fatalf("throttled %x %v", v, ok)
	}
	if v, ok := TempC(); !ok || v != 45.0 {
		t.Fatalf("temp %v %v", v, ok)
	}
	if Uptime().Seconds() < 123 || ImageVersion() != "abc1234" {
		t.Fatalf("uptime %v image %q", Uptime(), ImageVersion())
	}
	Root = filepath.Join(dir, "missing")
	if _, ok := Throttled(context.Background()); ok {
		t.Fatal("missing file must report not ok")
	}
}
