package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/whoppercheese/boxify/internal/network"
)

func (s *Server) wifiAvailable(w http.ResponseWriter) bool {
	if s.Setup == nil || !s.Setup.Ready() {
		writeErr(w, http.StatusNotFound, errors.New("WLAN management is not available on this box"))
		return false
	}
	return true
}

func (s *Server) wifiStatus(w http.ResponseWriter, r *http.Request) {
	if s.Setup == nil || !s.Setup.Ready() {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	st, err := s.Setup.M.Status(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	saved, err := s.Setup.M.Saved(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available": true, "status": st, "saved": saved, "setup_mode": s.Setup.Active(), "setup_ssid": s.Setup.SSID,
	})
}

func (s *Server) wifiScan(w http.ResponseWriter, r *http.Request) {
	if !s.wifiAvailable(w) {
		return
	}
	list, err := s.Setup.M.Scan(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"networks": list})
}

func (s *Server) wifiAdd(w http.ResponseWriter, r *http.Request) {
	if !s.wifiAvailable(w) {
		return
	}
	var req struct {
		SSID     string `json:"ssid"`
		Password string `json:"password"`
		Priority int    `json:"priority"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Priority == 0 {
		req.Priority = 10
	}
	if err := s.Setup.M.Add(r.Context(), req.SSID, req.Password, req.Priority); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	connecting := false
	if s.Setup.Active() {
		// Leave the hotspot and try the new network (the phone loses the
		// connection to the box now; the box reopens the hotspot if it fails).
		connecting = true
		go s.Setup.Retry(context.Background(), 45*time.Second)
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true, "connecting": connecting})
}

func (s *Server) wifiDelete(w http.ResponseWriter, r *http.Request) {
	if !s.wifiAvailable(w) {
		return
	}
	if err := s.Setup.M.Delete(r.Context(), r.PathValue("name")); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// captive sends every request for a foreign host to the setup page while the
// setup hotspot is open. Phones check a known URL after joining a WLAN; the
// redirect makes them show the boxify page right away.
func (s *Server) captive(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Setup != nil && s.Setup.Active() {
			s.Setup.Touch()
			host, _, err := net.SplitHostPort(r.Host)
			if err != nil {
				host = r.Host
			}
			if host != network.HotspotAddr && !strings.HasSuffix(host, ".local") && !strings.HasPrefix(r.URL.Path, "/api/") {
				http.Redirect(w, r, "http://"+network.HotspotAddr+"/#wifi", http.StatusFound)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
