// Package mock is a fake go-librespot API for tests and local development
// without Spotify credentials.
package mock

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"github.com/coder/websocket"
)

// Call is one request the mock received.
type Call struct {
	Path string
	Body map[string]any
}

type Server struct {
	*httptest.Server

	mu       sync.Mutex
	calls    []Call
	loggedIn bool
	context  string
	track    string
	position int64
	paused   bool
	stopped  bool
	volume   int
	shuffle  bool
	repeat   bool
	// FailPlay makes /player/play return 500.
	failPlay bool
	subs     map[chan []byte]struct{}
}

func New() *Server {
	s := &Server{loggedIn: true, stopped: true, volume: 5, subs: map[chan []byte]struct{}{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/status", s.status)
	mux.HandleFunc("/auth/code", s.authCode)
	mux.HandleFunc("/events", s.events)
	mux.HandleFunc("/player/", s.player)
	mux.HandleFunc("/search/", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{
			{"uri": "spotify:album:49KpXVMyZ3vTwNfqpUQMWy", "name": "Result for " + r.URL.Query().Get("q"), "image_url": "https://i.scdn.co/image/x", "artist_names": []string{"Artist"}},
		}})
	})
	mux.HandleFunc("/context/tracks", func(w http.ResponseWriter, r *http.Request) {
		uri := r.URL.Query().Get("uri")
		json.NewEncoder(w).Encode(map[string]any{"ready": true, "length": 2, "cached": 2, "uri": uri, "tracks": []map[string]any{
			{"track": map[string]any{"uri": "spotify:track:1", "name": "One", "album_name": "Album " + uri, "album_cover_url": "https://i.scdn.co/image/cover"}},
			{"track": map[string]any{"uri": "spotify:track:2", "name": "Two", "album_name": "Album " + uri, "album_cover_url": "https://i.scdn.co/image/cover"}},
		}})
	})
	s.Server = httptest.NewServer(mux)
	return s
}

func (s *Server) SetLoggedIn(v bool) { s.mu.Lock(); s.loggedIn = v; s.mu.Unlock() }
func (s *Server) SetFailPlay(v bool) { s.mu.Lock(); s.failPlay = v; s.mu.Unlock() }

// SetPosition sets the current track and position reported by /status.
func (s *Server) SetPosition(track string, pos int64) {
	s.mu.Lock()
	s.track, s.position = track, pos
	s.mu.Unlock()
}

func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Call(nil), s.calls...)
}

func (s *Server) ResetCalls() { s.mu.Lock(); s.calls = nil; s.mu.Unlock() }

// LastCall returns the last call to path, if any.
func (s *Server) LastCall(path string) (Call, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.calls) - 1; i >= 0; i-- {
		if s.calls[i].Path == path {
			return s.calls[i], true
		}
	}
	return Call{}, false
}

func (s *Server) Volume() int     { s.mu.Lock(); defer s.mu.Unlock(); return s.volume }
func (s *Server) Paused() bool    { s.mu.Lock(); defer s.mu.Unlock(); return s.paused }
func (s *Server) Context() string { s.mu.Lock(); defer s.mu.Unlock(); return s.context }

// Emit sends an event to all connected /events clients.
func (s *Server) Emit(typ string, data map[string]any) {
	b, _ := json.Marshal(map[string]any{"type": typ, "data": data})
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- b:
		default:
		}
	}
}

// Subscribers returns the number of connected event clients.
func (s *Server) Subscribers() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.subs) }

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loggedIn {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	st := map[string]any{
		"username": "test", "device_name": "mock", "stopped": s.stopped, "paused": s.paused,
		"volume": s.volume, "volume_steps": 100, "shuffle_context": s.shuffle, "repeat_context": s.repeat,
	}
	if s.context != "" {
		st["context_uri"] = s.context
	}
	if s.track != "" {
		st["track"] = map[string]any{"uri": s.track, "name": "Track", "position": s.position, "duration": 600000}
	}
	json.NewEncoder(w).Encode(st)
}

func (s *Server) authCode(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loggedIn {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"url": "https://spotify.com/pair?code=MOCK", "code": "MOCK", "expires_at": "2030-01-01T00:00:00Z"})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ch := make(chan []byte, 64)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
		c.CloseNow()
	}()
	ctx := c.CloseRead(r.Context())
	for {
		select {
		case <-ctx.Done():
			return
		case b := <-ch:
			if err := c.Write(ctx, websocket.MessageText, b); err != nil {
				return
			}
		}
	}
}

func (s *Server) player(w http.ResponseWriter, r *http.Request) {
	body := map[string]any{}
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&body)
	}
	path := r.URL.Path
	s.mu.Lock()
	if r.Method == http.MethodGet && path == "/player/volume" {
		v := s.volume
		s.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"value": v, "max": 100})
		return
	}
	s.calls = append(s.calls, Call{Path: path, Body: body})
	var emit []func()
	switch strings.TrimPrefix(path, "/player/") {
	case "play":
		if s.failPlay {
			s.mu.Unlock()
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		s.context, _ = body["uri"].(string)
		s.track, _ = body["skip_to_uri"].(string)
		if s.track == "" {
			s.track = s.context + ":track1"
		}
		if p, ok := body["position"].(float64); ok {
			s.position = int64(p)
		} else {
			s.position = 0
		}
		s.paused, s.stopped = false, false
		ctx, tr := s.context, s.track
		emit = append(emit, func() { s.Emit("playing", map[string]any{"uri": tr, "context_uri": ctx}) })
	case "pause":
		s.paused = true
		emit = append(emit, func() { s.Emit("paused", map[string]any{}) })
	case "resume":
		s.paused = false
		emit = append(emit, func() { s.Emit("playing", map[string]any{}) })
	case "playpause":
		s.paused = !s.paused
		p := s.paused
		emit = append(emit, func() {
			if p {
				s.Emit("paused", map[string]any{})
			} else {
				s.Emit("playing", map[string]any{})
			}
		})
	case "stop":
		s.stopped, s.paused = true, false
		emit = append(emit, func() { s.Emit("stopped", map[string]any{}) })
	case "volume":
		if v, ok := body["volume"].(float64); ok {
			if rel, _ := body["relative"].(bool); rel {
				s.volume += int(v)
			} else {
				s.volume = int(v)
			}
		}
		v := s.volume
		emit = append(emit, func() { s.Emit("volume", map[string]any{"value": v}) })
	case "shuffle_context":
		s.shuffle, _ = body["shuffle_context"].(bool)
	case "repeat_context":
		s.repeat, _ = body["repeat_context"].(bool)
	case "next", "prev", "seek":
	default:
		s.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	s.mu.Unlock()
	w.WriteHeader(http.StatusOK)
	for _, f := range emit {
		f()
	}
}
