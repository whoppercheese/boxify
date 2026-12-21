package companion

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Settings is the box's connection to a companion. Kept in its own file
// (not in boxify.json) so the token never ends up in exports or backups.
type Settings struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	// Off: do not look for a server in the home network.
	Off bool `json:"off,omitempty"`
	// Rejected: the server at this address rejected the box; it is not
	// asked again unless the address is saved by hand.
	Rejected string `json:"rejected,omitempty"`
	// KeepSpotify: keep the Spotify login on the server, so a reflashed box
	// gets it back (opt-in).
	KeepSpotify bool `json:"keep_spotify,omitempty"`
	// RestorePending: the server approved this box as a replacement; fetch
	// cards, settings and Spotify login once.
	RestorePending bool `json:"restore_pending,omitempty"`
}

func (s Settings) Enabled() bool { return s.URL != "" && s.Token != "" }

func (s Settings) Validate() error {
	if s.URL == "" {
		return nil
	}
	u, err := url.Parse(s.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("url must look like http://server:8090")
	}
	if strings.ContainsAny(s.Token, " \t\r\n") {
		return errors.New("token must not contain spaces")
	}
	return nil
}

// SettingsFile stores Settings as JSON (mode 0600).
type SettingsFile struct {
	Path string
	mu   sync.Mutex
}

func (f *SettingsFile) Load() Settings {
	f.mu.Lock()
	defer f.mu.Unlock()
	var s Settings
	if b, err := os.ReadFile(f.Path); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

func (f *SettingsFile) Save(s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	s.URL = strings.TrimRight(strings.TrimSpace(s.URL), "/")
	f.mu.Lock()
	defer f.mu.Unlock()
	b, _ := json.MarshalIndent(s, "", "  ")
	tmp := f.Path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, f.Path); err != nil {
		return fmt.Errorf("save companion settings: %w", err)
	}
	return nil
}
