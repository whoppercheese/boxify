// Package config loads the box-agent configuration file.
//
// The config file holds things that belong to the installation (paths,
// devices, URLs). Everything a parent changes in the web UI (cards, volume
// limits, ...) lives in the store instead.
package config

import (
	"fmt"
	"os"
	"slices"

	"github.com/whoppercheese/boxify/internal/buttons"
	"github.com/whoppercheese/boxify/internal/store"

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
	Buttons   Buttons   `yaml:"buttons"`
	Sounds    Sounds    `yaml:"sounds"`
	// Command run for idle shutdown. Empty disables shutdown.
	ShutdownCommand []string `yaml:"shutdown_command"`
	// Command that renames the box (host name, Spotify name, kept across
	// restarts); the new name is appended. Empty: the name cannot be changed
	// in the web UI and the box ignores renames on the server.
	RenameCommand []string `yaml:"rename_command"`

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

// Buttons are GPIO buttons the kernel turns into media keys
// (dtoverlay=gpio-key), see docs/HARDWARE.md.
type Buttons struct {
	// Read button devices. Harmless without buttons (default: on).
	Enabled bool `yaml:"enabled"`
	// Input devices, e.g. /dev/input/event1. Empty (default): found by
	// themselves – input devices with media keys that are not keyboards.
	Devices []string `yaml:"devices"`
	// Extra or changed default key → command mappings, e.g. KEY_F1:
	// random_card. The key is a name (KEY_...) or a key code; an empty
	// command turns a default key off. Only for buttons the box has not seen
	// yet: afterwards the web UI decides.
	Keys map[string]string `yaml:"keys"`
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
		Reader:  Reader{Type: "evdev", Device: "auto"},
		Buttons: Buttons{Enabled: true},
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
	if _, err := c.ButtonKeys(); err != nil {
		return err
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

// ButtonKeys returns the default key code → command map for buttons the box
// has not seen yet: the built-in defaults with buttons.keys applied. Once
// seen, a button's command is stored and changed in the web UI.
func (c Config) ButtonKeys() (map[uint16]string, error) {
	keys := buttons.DefaultKeys()
	for k, cmd := range c.Buttons.Keys {
		code, err := buttons.ParseKey(k)
		if err != nil {
			return nil, fmt.Errorf("buttons.keys: %w", err)
		}
		if cmd == "" {
			delete(keys, code)
			continue
		}
		if !slices.Contains(store.ButtonCommands, cmd) {
			return nil, fmt.Errorf("buttons.keys: unknown command %q for %s", cmd, k)
		}
		keys[code] = cmd
	}
	return keys, nil
}
