// Package sound plays short status sounds.
package sound

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Sound names; the files are <name>.wav in the sounds directory.
const (
	Ready      = "ready"      // logged in to Spotify, box is ready
	Unknown    = "unknown"    // unknown card
	Error      = "error"      // Spotify problem (login, unavailable content, playback errors)
	NoInternet = "nointernet" // no Spotify session after start
	Click      = "click"      // optional feedback on every card
	Setup      = "setup"      // setup hotspot opened (no known WLAN)
)

type Player interface {
	Play(name string)
}

// Exec plays sounds with an external command (e.g. aplay) without blocking.
type Exec struct {
	Dir     string
	Command []string
	Log     *slog.Logger
}

func (e Exec) Play(name string) {
	log := e.Log
	if log == nil {
		log = slog.Default()
	}
	if len(e.Command) == 0 {
		log.Info("sound (disabled)", "sound", name)
		return
	}
	path := filepath.Join(e.Dir, name+".wav")
	if _, err := os.Stat(path); err != nil {
		log.Warn("sound file missing", "path", path)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		args := append(append([]string{}, e.Command[1:]...), path)
		if out, err := exec.CommandContext(ctx, e.Command[0], args...).CombinedOutput(); err != nil {
			log.Warn("playing sound failed", "sound", name, "err", err, "output", string(out))
		}
	}()
}

// Recorder remembers played sounds (tests).
type Recorder struct {
	ch chan string
}

func NewRecorder() *Recorder { return &Recorder{ch: make(chan string, 100)} }

func (r *Recorder) Play(name string) { r.ch <- name }

// Next returns the next played sound or "" after the timeout.
func (r *Recorder) Next(timeout time.Duration) string {
	select {
	case s := <-r.ch:
		return s
	case <-time.After(timeout):
		return ""
	}
}
