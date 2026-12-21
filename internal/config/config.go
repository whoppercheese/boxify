// Package config loads the box-agent configuration file.
//
// The config file holds things that belong to the installation (paths,
// devices, URLs). Everything a parent changes in the web UI (cards, volume
// limits, ...) lives in the store instead.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	// Name of this box, used in logs and towards the companion.
	BoxName string `yaml:"box_name"`
	// Directory for persistent data (cards, settings, resume positions).
	DataDir string `yaml:"data_dir"`
	// Listen address of the local API / web UI.
	Listen string `yaml:"listen"`
	// Optional PIN protecting the local API. Empty = no PIN.
	PIN string `yaml:"pin"`

	Librespot Librespot `yaml:"librespot"`
	Reader    Reader    `yaml:"reader"`
	Sounds    Sounds    `yaml:"sounds"`
	// Command run for idle shutdown. Empty disables shutdown.
	ShutdownCommand []string `yaml:"shutdown_command"`

	Network Network `yaml:"network"`

	// Optional companion server. Usually set in the web UI (stored on the
	// data partition); these values are used when nothing is set there.
	Companion Companion `yaml:"companion"`
}

type Companion struct {
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
}

type Network struct {
	// Manage WLAN through NetworkManager and open a setup hotspot when no
	// known network is in range. Ignored when NetworkManager is not running.
	Enabled   bool   `yaml:"enabled"`
	Interface string `yaml:"interface"`
	// Name and password (8+ characters) of the setup hotspot.
	SetupSSID     string `yaml:"setup_ssid"`
	SetupPassword string `yaml:"setup_password"`
	// Seconds without a WLAN connection before the hotspot opens.
	GraceSeconds int `yaml:"grace_seconds"`
}

type Librespot struct {
	// Base URL of the go-librespot API.
	URL string `yaml:"url"`
	// go-librespot's state file (Spotify login and device ID). Needed to keep
	// the login on the companion and to bring it back after reflashing.
	// Empty: not supported.
	StateFile string `yaml:"state_file"`
	// Owner of the state file (user go-librespot runs as), e.g. "boxify".
	StateOwner string `yaml:"state_owner"`
	// Command that restarts go-librespot after the state file was restored.
	RestartCommand []string `yaml:"restart_command"`
}

type Reader struct {
	// "evdev" (USB reader in keyboard mode), "none" (cards only via API/CLI).
	Type string `yaml:"type"`
	// Input device for evdev, e.g. /dev/input/by-id/usb-...-event-kbd, or
	// "auto" (default): the reader is found among the USB keyboards.
	Device string `yaml:"device"`
}

type Sounds struct {
	// Directory with ready.wav, unknown.wav, error.wav, ...
	Dir string `yaml:"dir"`
	// Command to play a WAV file; the file path is appended.
	// Empty disables sounds (dev client).
	Command []string `yaml:"command"`
}

func Default() Config {
	return Config{
		BoxName: "boxify",
		DataDir: "/data/boxify",
		Listen:  ":8080",
		Librespot: Librespot{
			URL: "http://127.0.0.1:3678",
		},
		Reader: Reader{Type: "evdev", Device: "auto"},
		Sounds: Sounds{
			Dir:     "/usr/share/boxify/sounds",
			Command: []string{"aplay", "-q"},
		},
		ShutdownCommand: []string{"systemctl", "poweroff"},
		Network: Network{
			Enabled:       true,
			Interface:     "wlan0",
			SetupSSID:     "boxify-setup",
			SetupPassword: "boxify-setup",
			GraceSeconds:  45,
		},
	}
}

// Load reads the file at path on top of the defaults.
func Load(path string) (Config, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("parse %s: %w", path, err)
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	switch c.Reader.Type {
	case "evdev":
		if c.Reader.Device == "" {
			c.Reader.Device = "auto"
		}
	case "none":
	default:
		return fmt.Errorf("unknown reader.type %q (evdev, none)", c.Reader.Type)
	}
	if c.DataDir == "" {
		return fmt.Errorf("data_dir is required")
	}
	if c.Librespot.URL == "" {
		return fmt.Errorf("librespot.url is required")
	}
	if c.Network.Enabled && c.Network.SetupPassword != "" && len(c.Network.SetupPassword) < 8 {
		return fmt.Errorf("network.setup_password must have at least 8 characters")
	}
	return nil
}
