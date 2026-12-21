package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/whoppercheese/boxify/internal/companion"
)

// The token is never sent back to the browser, only whether one is set.
// While the box waits for approval, status.pair_code is the code to compare
// on the server's status page.
func (s *Server) companionGet(w http.ResponseWriter, r *http.Request) {
	if s.Companion == nil || s.CompanionSettings == nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	set := s.Companion.Settings()
	writeJSON(w, http.StatusOK, map[string]any{
		"available": true, "url": set.URL, "token_set": set.Token != "", "off": set.Off, "status": s.Companion.Status(),
	})
}

func (s *Server) companionPut(w http.ResponseWriter, r *http.Request) {
	if s.Companion == nil || s.CompanionSettings == nil {
		writeErr(w, http.StatusNotFound, errors.New("companion not available"))
		return
	}
	var req struct {
		URL   string  `json:"url"`
		Token *string `json:"token"` // nil: keep the current token
		// Off: no server and no search in the home network. An empty url
		// without off: search.
		Off bool `json:"off"`
		// KeepSpotify: nil keeps the current choice.
		KeepSpotify *bool `json:"keep_spotify"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cur := s.CompanionSettings.Load()
	set := companion.Settings{URL: strings.TrimRight(strings.TrimSpace(req.URL), "/"), Token: cur.Token}
	if set.URL != cur.URL {
		set.Token = "" // a token belongs to one server: pair with the new one
	}
	set.Off = req.Off && set.URL == ""
	set.KeepSpotify = cur.KeepSpotify
	if req.KeepSpotify != nil {
		set.KeepSpotify = *req.KeepSpotify
	}
	if set.URL == cur.URL && set.Token == cur.Token {
		set.RestorePending = cur.RestorePending
	}
	if set.URL == "" && !set.Off {
		set.Rejected = cur.Rejected // searching again: still skip that one
	}
	if req.Token != nil {
		set.Token = strings.TrimSpace(*req.Token)
	}
	if set.URL == "" {
		set.Token = ""
	}
	// A URL without a token asks the server to add this box (approve there).
	if err := s.CompanionSettings.Save(set); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if set.URL != cur.URL || set.Token != cur.Token || set.Off != cur.Off {
		s.Companion.ResetPairing() // a new code / search right away
	}
	if s.Companion.Wake != nil {
		select {
		case s.Companion.Wake <- struct{}{}:
		default:
		}
	}
	s.companionGet(w, r)
}
