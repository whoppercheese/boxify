package companion

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// The Spotify login of a box (go-librespot's state.json) is kept in its own
// file, readable only by the companion. It is never shown, never part of a
// card backup and only sent back to the same box on restore.

func (s *Server) spotifyFile(name string) string {
	return filepath.Join(s.boxDir(name), "spotify.json")
}

// putSpotify stores the box's Spotify login (opt-in on the box).
func (s *Server) putSpotify(w http.ResponseWriter, r *http.Request, name string) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		http.Error(w, "read error", http.StatusBadRequest)
		return
	}
	var st struct {
		Credentials struct {
			Username string `json:"username"`
			Data     []byte `json:"data"`
		} `json:"credentials"`
	}
	if json.Unmarshal(b, &st) != nil || st.Credentials.Username == "" || len(st.Credentials.Data) == 0 {
		http.Error(w, "not a go-librespot state with a login", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.boxDir(name), 0o750); err != nil {
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}
	tmp := s.spotifyFile(name) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil || os.Rename(tmp, s.spotifyFile(name)) != nil {
		os.Remove(tmp)
		s.log().Error("store spotify login", "box", name, "err", err)
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}
	s.log().Info("spotify login stored", "box", name)
	w.WriteHeader(http.StatusNoContent)
}

// deleteSpotify: the box switched the option off.
func (s *Server) deleteSpotify(w http.ResponseWriter, r *http.Request, name string) {
	s.mu.Lock()
	err := os.Remove(s.spotifyFile(name))
	s.mu.Unlock()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}
	if err == nil {
		s.log().Info("spotify login deleted", "box", name)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) hasSpotify(name string) bool {
	_, err := os.Stat(s.spotifyFile(name))
	return err == nil
}

// Restore is what a box gets back after it was set up again.
type Restore struct {
	Name    string          `json:"name"`
	Backup  json.RawMessage `json:"backup,omitempty"`  // latest card backup
	Spotify json.RawMessage `json:"spotify,omitempty"` // go-librespot state
}

// restore sends a box its own latest backup and Spotify login.
func (s *Server) restore(w http.ResponseWriter, r *http.Request, name string) {
	out := Restore{Name: name}
	s.mu.Lock()
	dir := filepath.Join(s.boxDir(name), "backups")
	if files, _ := backupFiles(dir); len(files) > 0 {
		if b, err := os.ReadFile(filepath.Join(dir, files[len(files)-1])); err == nil && json.Valid(b) {
			out.Backup = b
		}
	}
	if b, err := os.ReadFile(s.spotifyFile(name)); err == nil && json.Valid(b) {
		out.Spotify = b
	}
	s.mu.Unlock()
	s.log().Info("box restores", "box", name, "backup", out.Backup != nil, "spotify", out.Spotify != nil)
	writeJSONResp(w, http.StatusOK, out)
}
