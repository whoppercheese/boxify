package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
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
	host, _ := os.Hostname()
	writeJSON(w, http.StatusOK, map[string]any{
		"available": true, "status": st, "saved": saved, "setup_mode": s.Setup.Active(), "setup_ssid": s.Setup.SSID,
		"host": host, // the address after setup: http://<host>.local/
	})
}

func (s *Server) wifiScan(w http.ResponseWriter, r *http.Request) {
	if !s.wifiAvailable(w) {
		return
	}
	if s.Setup.Active() {
		// The access point sees little or nothing: show what was around before
		// it opened, plus whatever a short live scan finds.
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		live, err := s.Setup.M.Scan(ctx)
		cancel()
		list := network.MergeVisible(s.Setup.Seen(), live)
		s.log().Info("setup mode: WLAN list", "networks", len(list), "before_hotspot", len(s.Setup.Seen()), "live", len(live), "err", err)
		writeJSON(w, http.StatusOK, map[string]any{"networks": list, "cached": true})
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
		// Wait a moment so this answer still reaches the phone; otherwise it
		// sees a broken connection and shows an error although all went well.
		connecting = true
		time.AfterFunc(s.leaveDelay(), func() { s.Setup.Retry(context.Background(), 45*time.Second) })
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

func (s *Server) wifiOpenSetup(w http.ResponseWriter, r *http.Request) {
	if !s.wifiAvailable(w) {
		return
	}
	// Answer first: the hotspot replaces the current WLAN, so this client
	// is about to lose the connection.
	writeJSON(w, http.StatusOK, map[string]any{"opening": true, "ssid": s.Setup.SSID})
	go func() {
		time.Sleep(time.Second)
		if err := s.Setup.Open(context.Background()); err != nil {
			s.log().Error("opening setup WLAN failed", "err", err)
		}
	}()
}

// captivePage is served for every foreign host while the setup hotspot is
// open. Phones request a known URL after joining a WLAN (Apple:
// captive.apple.com/hotspot-detect.html, Android: …/generate_204); any
// answer other than the expected one makes them show this page in their
// login sheet. A page works more reliably on iOS than a redirect.
const captivePage = `<!DOCTYPE html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="refresh" content="0;url=http://` + network.HotspotAddr + `/#wifi">
<title>boxify</title></head><body style="font-family:sans-serif;padding:2em">
<p><a href="http://` + network.HotspotAddr + `/#wifi">boxify – WLAN einrichten / set up WLAN</a></p></body></html>`

// captive serves captivePage for foreign hosts while the setup hotspot is open.
func (s *Server) captive(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Setup != nil && s.Setup.Active() {
			host, _, err := net.SplitHostPort(r.Host)
			if err != nil {
				host = r.Host
			}
			if host != network.HotspotAddr && !strings.HasSuffix(host, ".local") && !strings.HasPrefix(r.URL.Path, "/api/") {
				s.logProbe(host, r.URL.Path)
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write([]byte(captivePage))
				return
			}
			// Only the box's own pages count as "someone is setting up";
			// background traffic of a phone that remembered the setup WLAN
			// must not keep the box in setup mode.
			s.Setup.Touch()
		}
		next.ServeHTTP(w, r)
	})
}

// logProbe logs captive-portal checks, at most once a minute per host.
func (s *Server) logProbe(host, path string) {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	if s.probeSeen == nil {
		s.probeSeen = map[string]time.Time{}
	}
	if time.Since(s.probeSeen[host]) < time.Minute {
		return
	}
	s.probeSeen[host] = time.Now()
	s.log().Info("setup mode: request for other host, showing setup page", "host", host, "path", path)
}

// leaveDelay is how long the hotspot stays up after a network was added in setup mode.
func (s *Server) leaveDelay() time.Duration {
	if s.LeaveDelay > 0 {
		return s.LeaveDelay
	}
	return 2 * time.Second
}
