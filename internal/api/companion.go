package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/whoppercheese/boxify/internal/companion"
)

// The token is never sent back to the browser, only whether one is set.
func (s *Server) companionGet(w http.ResponseWriter, r *http.Request) {
	if s.Companion == nil || s.CompanionSettings == nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	set := s.Companion.Settings()
	writeJSON(w, http.StatusOK, map[string]any{
		"available": true, "url": set.URL, "token_set": set.Token != "", "status": s.Companion.Status(),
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
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	set := companion.Settings{URL: strings.TrimSpace(req.URL), Token: s.CompanionSettings.Load().Token}
	if req.Token != nil {
		set.Token = strings.TrimSpace(*req.Token)
	}
	if set.URL == "" {
		set.Token = "" // switched off
	}
	if set.URL != "" && set.Token == "" {
		writeErr(w, http.StatusBadRequest, errors.New("token is required"))
		return
	}
	if err := s.CompanionSettings.Save(set); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if s.Companion.Wake != nil {
		select {
		case s.Companion.Wake <- struct{}{}:
		default:
		}
	}
	s.companionGet(w, r)
}
