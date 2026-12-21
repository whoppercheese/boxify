// Package sysinfo reads a few health values of the Raspberry Pi. Every value
// is optional: on other machines (dev client) they are simply missing.
package sysinfo

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Root is prepended to all paths (tests).
var Root = ""

// Throttled returns the firmware throttle flags, from sysfs or vcgencmd.
func Throttled(ctx context.Context) (uint64, bool) {
	if b, err := os.ReadFile(Root + "/sys/devices/platform/soc/soc:firmware/get_throttled"); err == nil {
		if v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 16, 64); err == nil {
			return v, true
		}
	}
	if Root != "" {
		return 0, false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "vcgencmd", "get_throttled").Output()
	if err != nil {
		return 0, false
	}
	s := strings.TrimSpace(string(out))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "throttled="), "0x")
	v, err := strconv.ParseUint(s, 16, 64)
	return v, err == nil
}

// TempC returns the SoC temperature in °C.
func TempC() (float64, bool) {
	b, err := os.ReadFile(Root + "/sys/class/thermal/thermal_zone0/temp")
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	if err != nil {
		return 0, false
	}
	return float64(int(v/100)) / 10, true
}

// Uptime returns the time since boot.
func Uptime() time.Duration {
	b, err := os.ReadFile(Root + "/proc/uptime")
	if err != nil {
		return 0
	}
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return time.Duration(v * float64(time.Second))
}

// ImageVersion returns the version of the boxify SD image, if any.
func ImageVersion() string {
	b, err := os.ReadFile(Root + "/etc/boxify/image-version")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
