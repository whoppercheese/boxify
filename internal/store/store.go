// Package store keeps cards, settings and resume positions in a single JSON
// file. Writes are atomic (temp file + fsync + rename) so a power cut never
// leaves a half-written file behind.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const fileName = "boxify.json"

// Card kinds.
const (
	KindContent = "content"
	KindCommand = "command"
)

// Commands a command card can trigger.
var Commands = []string{"stop", "next", "prev", "vol_up", "vol_down", "vol_set", "shuffle_toggle", "random_card"}

type Card struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Content cards
	URI     string `json:"uri,omitempty"`
	Title   string `json:"title,omitempty"`
	Cover   string `json:"cover,omitempty"`
	Shuffle bool   `json:"shuffle,omitempty"`
	Repeat  bool   `json:"repeat,omitempty"`
	Resume  bool   `json:"resume,omitempty"`
	// Command cards
	Command string `json:"command,omitempty"`
	// Argument for vol_set (percent).
	Arg int `json:"arg,omitempty"`
	// Set when Spotify could not play this card's content.
	Broken bool `json:"broken,omitempty"`
}

func (c Card) Validate() error {
	if c.ID == "" {
		return errors.New("card id is required")
	}
	switch c.Kind {
	case KindContent:
		if c.URI == "" {
			return errors.New("content card needs a uri")
		}
	case KindCommand:
		ok := false
		for _, cmd := range Commands {
			if c.Command == cmd {
				ok = true
			}
		}
		if !ok {
			return fmt.Errorf("unknown command %q", c.Command)
		}
	default:
		return fmt.Errorf("unknown card kind %q", c.Kind)
	}
	return nil
}

type Settings struct {
	MaxVolume     int `json:"max_volume"`
	StartupVolume int `json:"startup_volume"`
	VolumeStep    int `json:"volume_step"`
	// Seconds during which putting the same card on again is ignored.
	SecondSwipeLockSeconds int `json:"second_swipe_lock_seconds"`
	// Minutes without playback and without cards before the box powers off. 0 = never.
	IdleShutdownMinutes int  `json:"idle_shutdown_minutes"`
	ClickSound          bool `json:"click_sound"`
	SoundsEnabled       bool `json:"sounds_enabled"`
}

func DefaultSettings() Settings {
	return Settings{
		MaxVolume:              50,
		StartupVolume:          15,
		VolumeStep:             5,
		SecondSwipeLockSeconds: 2,
		IdleShutdownMinutes:    15,
		SoundsEnabled:          true,
	}
}

func (s Settings) Validate() error {
	if s.MaxVolume < 1 || s.MaxVolume > 100 {
		return errors.New("max_volume must be 1..100")
	}
	if s.StartupVolume < 0 || s.StartupVolume > s.MaxVolume {
		return errors.New("startup_volume must be 0..max_volume")
	}
	if s.VolumeStep < 1 || s.VolumeStep > 50 {
		return errors.New("volume_step must be 1..50")
	}
	if s.SecondSwipeLockSeconds < 0 || s.SecondSwipeLockSeconds > 60 {
		return errors.New("second_swipe_lock_seconds must be 0..60")
	}
	if s.IdleShutdownMinutes < 0 {
		return errors.New("idle_shutdown_minutes must be >= 0")
	}
	return nil
}

type ResumePosition struct {
	TrackURI   string    `json:"track_uri"`
	PositionMs int64     `json:"position_ms"`
	SavedAt    time.Time `json:"saved_at"`
}

type data struct {
	Version  int                       `json:"version"`
	Settings Settings                  `json:"settings"`
	Cards    map[string]Card           `json:"cards"`
	Resume   map[string]ResumePosition `json:"resume"`
}

type Store struct {
	mu   sync.Mutex
	path string
	d    data
}

// Open loads the store from dir, or starts with defaults if there is no file.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		path: filepath.Join(dir, fileName),
		d: data{
			Version:  1,
			Settings: DefaultSettings(),
			Cards:    map[string]Card{},
			Resume:   map[string]ResumePosition{},
		},
	}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.d); err != nil {
		return nil, fmt.Errorf("read %s: %w", s.path, err)
	}
	if s.d.Cards == nil {
		s.d.Cards = map[string]Card{}
	}
	if s.d.Resume == nil {
		s.d.Resume = map[string]ResumePosition{}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.d, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	if d, err := os.Open(filepath.Dir(s.path)); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Settings
}

func (s *Store) SetSettings(v Settings) error {
	if err := v.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Settings = v
	return s.saveLocked()
}

func (s *Store) Card(id string) (Card, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.d.Cards[id]
	return c, ok
}

// Cards returns all cards sorted by kind, then title, then id.
func (s *Store) Cards() []Card {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Card, 0, len(s.d.Cards))
	for _, c := range s.d.Cards {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].Title != out[j].Title {
			return out[i].Title < out[j].Title
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Store) PutCard(c Card) error {
	if err := c.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Cards[c.ID] = c
	return s.saveLocked()
}

func (s *Store) DeleteCard(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.d.Cards[id]; !ok {
		return os.ErrNotExist
	}
	delete(s.d.Cards, id)
	delete(s.d.Resume, id)
	return s.saveLocked()
}

// MarkBroken sets or clears the broken flag of a card (no error if the card is gone).
func (s *Store) MarkBroken(id string, broken bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.d.Cards[id]
	if !ok || c.Broken == broken {
		return nil
	}
	c.Broken = broken
	s.d.Cards[id] = c
	return s.saveLocked()
}

func (s *Store) Resume(cardID string) (ResumePosition, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.d.Resume[cardID]
	return r, ok
}

func (s *Store) SetResume(cardID string, r ResumePosition) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.d.Resume[cardID]; ok && old.TrackURI == r.TrackURI && abs(old.PositionMs-r.PositionMs) < 1000 {
		return nil // avoid needless writes to the SD card
	}
	s.d.Resume[cardID] = r
	return s.saveLocked()
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// Export is the portable form of a box's configuration.
type Export struct {
	Version  int       `json:"version"`
	Settings *Settings `json:"settings,omitempty"`
	Cards    []Card    `json:"cards"`
}

func (s *Store) Export() Export {
	set := s.Settings()
	return Export{Version: 1, Settings: &set, Cards: s.Cards()}
}

// Import adds (or with replace: replaces all) cards and, if given, the
// settings. Everything is validated first and written in one go.
func (s *Store) Import(e Export, replace bool) error {
	for _, c := range e.Cards {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("card %s: %w", c.ID, err)
		}
	}
	if e.Settings != nil {
		if err := e.Settings.Validate(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if replace {
		s.d.Cards = map[string]Card{}
		s.d.Resume = map[string]ResumePosition{}
	}
	for _, c := range e.Cards {
		s.d.Cards[c.ID] = c
	}
	if e.Settings != nil {
		s.d.Settings = *e.Settings
	}
	return s.saveLocked()
}
