// Package api serves the local HTTP API of the box (used by the web UI, the
// CLI and for scripting).
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/whoppercheese/boxify/internal/agent"
	"github.com/whoppercheese/boxify/internal/buttons"
	"github.com/whoppercheese/boxify/internal/companion"
	"github.com/whoppercheese/boxify/internal/librespot"
	"github.com/whoppercheese/boxify/internal/network"
	"github.com/whoppercheese/boxify/internal/store"
)

type Server struct {
	Agent   *agent.Agent
	Store   *store.Store
	Spotify *librespot.Client
	PIN     string
	Version string
	// UI serves the web UI (static files); nil disables it.
	UI http.Handler
	// Setup manages WLAN and the setup hotspot; nil when not available.
	Setup *network.Setup
	Log   *slog.Logger
	// Optional companion client and its settings (web UI section "Server").
	Companion         *companion.Client
	CompanionSettings *companion.SettingsFile
	// SpotifyLogout makes go-librespot forget its login (nil: not supported).
	SpotifyLogout func(ctx context.Context) error
	// BoxName returns the box's name; Rename changes it (nil: not supported).
	BoxName func() string
	Rename  func(ctx context.Context, name string) error
	// LeaveDelay: how long the setup hotspot stays up after a network was
	// added, so the answer reaches the phone (default 2 s).
	LeaveDelay time.Duration

	probeMu   sync.Mutex
	probeSeen map[string]time.Time
}

func (s *Server) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /api/v1/state", s.state)
	mux.HandleFunc("POST /api/v1/card", s.card)
	mux.HandleFunc("GET /api/v1/cards", s.listCards)
	mux.HandleFunc("PUT /api/v1/cards/{id}", s.putCard)
	mux.HandleFunc("DELETE /api/v1/cards/{id}", s.deleteCard)
	mux.HandleFunc("GET /api/v1/buttons", s.listButtons)
	mux.HandleFunc("PUT /api/v1/buttons/{code}", s.putButton)
	mux.HandleFunc("DELETE /api/v1/buttons/{code}", s.deleteButton)
	mux.HandleFunc("GET /api/v1/settings", s.getSettings)
	mux.HandleFunc("PUT /api/v1/settings", s.putSettings)
	mux.HandleFunc("POST /api/v1/player/{cmd}", s.player)
	mux.HandleFunc("GET /api/v1/spotify/auth", s.spotifyAuth)
	mux.HandleFunc("POST /api/v1/spotify/logout", s.spotifyLogout)
	mux.HandleFunc("PUT /api/v1/name", s.putName)
	mux.HandleFunc("GET /api/v1/spotify/search", s.search)
	mux.HandleFunc("GET /api/v1/spotify/resolve", s.resolve)
	mux.HandleFunc("GET /api/v1/export", s.export)
	mux.HandleFunc("POST /api/v1/import", s.importJSON)
	mux.HandleFunc("POST /api/v1/import/phoniebox", s.importPhoniebox)
	mux.HandleFunc("GET /api/v1/wifi", s.wifiStatus)
	mux.HandleFunc("GET /api/v1/wifi/scan", s.wifiScan)
	mux.HandleFunc("POST /api/v1/wifi", s.wifiAdd)
	mux.HandleFunc("DELETE /api/v1/wifi/{name}", s.wifiDelete)
	mux.HandleFunc("POST /api/v1/wifi/setup", s.wifiOpenSetup)
	mux.HandleFunc("GET /api/v1/companion", s.companionGet)
	mux.HandleFunc("PUT /api/v1/companion", s.companionPut)
	if s.UI != nil {
		mux.Handle("GET /", s.UI)
	}
	return s.captive(s.auth(mux))
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.PIN != "" && strings.HasPrefix(r.URL.Path, "/api/") {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Boxify-Pin")), []byte(s.PIN)) != 1 {
				writeErr(w, http.StatusUnauthorized, errors.New("pin required"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	d := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"version": s.Version, "state": s.Agent.State(), "rename": s.Rename != nil}
	if s.BoxName != nil {
		out["name"] = s.BoxName()
	}
	if s.Spotify != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if st, err := s.Spotify.Status(ctx); err == nil {
			out["user"] = st.Username
			if st.Track != nil {
				out["track"] = st.Track
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) card(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CardID string `json:"card_id"`
	}
	if err := decode(r, &req); err != nil || req.CardID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("card_id is required"))
		return
	}
	writeJSON(w, http.StatusOK, s.Agent.HandleCard(r.Context(), req.CardID))
}

func (s *Server) listCards(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"cards": s.Store.Cards(), "last_seen": s.Agent.LastSeenCard()})
}

func (s *Server) putCard(w http.ResponseWriter, r *http.Request) {
	var c store.Card
	if err := decode(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	c.ID = r.PathValue("id")
	if err := s.Store.PutCard(c); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) deleteCard(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteCard(r.PathValue("id")); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, os.ErrNotExist) {
			status = http.StatusNotFound
		}
		writeErr(w, status, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type buttonInfo struct {
	store.Button
	Name string `json:"name"`
}

// listButtons returns the buttons the box has seen and the last pressed one.
func (s *Server) listButtons(w http.ResponseWriter, r *http.Request) {
	out := []buttonInfo{}
	for _, b := range s.Store.Buttons() {
		out = append(out, buttonInfo{Button: b, Name: buttons.KeyName(b.Code)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"buttons": out, "commands": store.ButtonCommands, "last_button": s.Agent.State().LastButton})
}

func buttonCode(r *http.Request) (uint16, error) {
	n, err := strconv.ParseUint(r.PathValue("code"), 10, 16)
	if err != nil {
		return 0, errors.New("key code must be a number")
	}
	return uint16(n), nil
}

func (s *Server) putButton(w http.ResponseWriter, r *http.Request) {
	code, err := buttonCode(r)
	var req struct {
		Command *string `json:"command"`
	}
	if err == nil {
		if err = decode(r, &req); err == nil && req.Command == nil {
			err = errors.New("command is required")
		}
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	b := store.Button{Code: code, Command: *req.Command}
	if err := s.Store.PutButton(b); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, buttonInfo{Button: b, Name: buttons.KeyName(code)})
}

func (s *Server) deleteButton(w http.ResponseWriter, r *http.Request) {
	code, err := buttonCode(r)
	if err == nil {
		err = s.Store.DeleteButton(code)
	}
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, os.ErrNotExist) {
			status = http.StatusNotFound
		}
		writeErr(w, status, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.Settings())
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	v := s.Store.Settings()
	if err := decode(r, &v); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.Store.SetSettings(v); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// player runs pause, resume, play_pause, stop, next, prev, vol_up, vol_down,
// shuffle_toggle, random_card, or volume ({"volume": n}).
func (s *Server) player(w http.ResponseWriter, r *http.Request) {
	cmd := r.PathValue("cmd")
	arg := 0
	if cmd == "volume" {
		var req struct {
			Volume *int `json:"volume"`
		}
		if err := decode(r, &req); err != nil || req.Volume == nil {
			writeErr(w, http.StatusBadRequest, errors.New("volume is required"))
			return
		}
		cmd, arg = "vol_set", *req.Volume
	}
	res := s.Agent.Command(r.Context(), cmd, arg)
	status := http.StatusOK
	if res.Result == agent.ResultError && res.Reason == agent.ReasonInvalid {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, res)
}

// ErrBadName: names are letters, digits and - (max. 63, not starting with -).
var ErrBadName = errors.New("invalid name")

// putName renames the box (host name, Spotify, server).
func (s *Server) putName(w http.ResponseWriter, r *http.Request) {
	if s.Rename == nil {
		writeErr(w, http.StatusNotFound, errors.New("not available"))
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	switch err := s.Rename(r.Context(), strings.TrimSpace(req.Name)); {
	case errors.Is(err, ErrBadName):
		writeErr(w, http.StatusBadRequest, err)
	case errors.Is(err, companion.ErrNameTaken):
		writeErr(w, http.StatusConflict, err)
	case err != nil:
		writeErr(w, http.StatusBadGateway, err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"name": s.BoxName()})
	}
}

// spotifyLogout forgets the Spotify login (e.g. to use another account).
// Cards and settings stay.
func (s *Server) spotifyLogout(w http.ResponseWriter, r *http.Request) {
	if s.SpotifyLogout == nil {
		writeErr(w, http.StatusNotFound, errors.New("not available"))
		return
	}
	if err := s.SpotifyLogout(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if s.Companion != nil {
		s.Companion.SpotifyLoggedOut()
	}
	writeJSON(w, http.StatusOK, map[string]any{"logged_out": true})
}

// spotifyAuth returns the pairing link while go-librespot waits for a login.
func (s *Server) spotifyAuth(w http.ResponseWriter, r *http.Request) {
	if s.Spotify == nil {
		writeErr(w, http.StatusNotFound, errors.New("not available"))
		return
	}
	code, err := s.Spotify.AuthCode(r.Context())
	if errors.Is(err, librespot.ErrNoSession) {
		writeJSON(w, http.StatusOK, map[string]any{"waiting": false})
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"waiting": true, "url": code.URL, "code": code.Code, "expires_at": code.ExpiresAt})
}
