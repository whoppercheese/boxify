package companion

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type hook struct {
	mu   sync.Mutex
	msgs []Message
	fail bool
}

func (h *hook) server() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.fail {
			w.WriteHeader(500)
			return
		}
		var m Message
		json.NewDecoder(r.Body).Decode(&m)
		h.msgs = append(h.msgs, m)
	}))
}

func (h *hook) take() []Message {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.msgs
	h.msgs = nil
	return m
}

func TestNotifier(t *testing.T) {
	h := &hook{}
	ts := h.server()
	defer ts.Close()
	state := filepath.Join(t.TempDir(), "notify.json")
	n := &Notifier{URL: ts.URL, Lang: "de", State: state, PageURL: "http://srv/"}
	t0 := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	rec := func(at time.Duration, loggedIn, uv bool) {
		n.Update(context.Background(), Record{Heartbeat: Heartbeat{Box: "kz", SpotifyLoggedIn: loggedIn, UnderVoltageSinceBoot: uv}, Received: t0.Add(at)}, t0.Add(at))
	}

	// right after a start Spotify is not logged in yet: no message
	rec(0, false, false)
	rec(5*time.Minute, true, false)
	if m := h.take(); len(m) != 0 {
		t.Fatalf("short problem must not notify: %+v", m)
	}

	// lasting problem: one message after the second report
	rec(10*time.Minute, false, false)
	rec(15*time.Minute, false, false)
	m := h.take()
	if len(m) != 1 || m[0].Problem != "spotify" || m[0].State != "problem" || !strings.Contains(m[0].Message, "Spotify-Anmeldung fehlt") ||
		m[0].Title != "boxify: kz" || m[0].URL != "http://srv/" || m[0].Severity != "warning" {
		t.Fatalf("%+v", m)
	}
	rec(20*time.Minute, false, false)
	if m := h.take(); len(m) != 0 {
		t.Fatalf("no repeat before 6 h: %+v", m)
	}
	// state survives a restart of the companion
	n = &Notifier{URL: ts.URL, Lang: "de", State: state}
	rec(6*time.Hour+15*time.Minute, false, false)
	if m := h.take(); len(m) != 1 || m[0].Problem != "spotify" {
		t.Fatalf("repeat after 6 h: %+v", m)
	}
	// solved: only after 15 minutes without the problem
	rec(6*time.Hour+20*time.Minute, true, false)
	if m := h.take(); len(m) != 0 {
		t.Fatalf("resolved too early: %+v", m)
	}
	rec(6*time.Hour+36*time.Minute, true, false)
	if m := h.take(); len(m) != 1 || m[0].State != "resolved" || !strings.Contains(m[0].Message, "Wieder in Ordnung: Spotify-Anmeldung") {
		t.Fatalf("resolved: %+v", m)
	}

	// webhook down: retried with the next report
	h.fail = true
	rec(7*time.Hour, true, true)
	rec(7*time.Hour+5*time.Minute, true, true)
	h.fail = false
	rec(7*time.Hour+10*time.Minute, true, true)
	if m := h.take(); len(m) != 1 || m[0].Problem != "undervoltage" {
		t.Fatalf("retry after webhook failure: %+v", m)
	}
	rec(12*time.Hour, true, true)
	if m := h.take(); len(m) != 0 {
		t.Fatalf("undervoltage repeats only daily: %+v", m)
	}

	if err := n.Test(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m := h.take(); len(m) != 1 || m[0].State != "test" {
		t.Fatalf("test: %+v", m)
	}
}

func TestNotifyTestButton(t *testing.T) {
	h := &hook{}
	hs := h.server()
	defer hs.Close()
	s, ts := newServer(t)
	defer ts.Close()
	s.Notify = &Notifier{URL: hs.URL}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Post(ts.URL+"/notify-test", "", nil)
	if err != nil || resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?test=ok" {
		t.Fatalf("%v %v", resp, err)
	}
	if m := h.take(); len(m) != 1 {
		t.Fatalf("%+v", m)
	}
}

// Undervoltage "right now" comes and goes every minute: one message, no
// "fine again" in between.
func TestNotifierUndervoltageFlapping(t *testing.T) {
	h := &hook{}
	ts := h.server()
	defer ts.Close()
	n := &Notifier{URL: ts.URL, Lang: "de"}
	t0 := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	for i := 0; i < 60; i++ {
		at := t0.Add(time.Duration(i) * time.Minute)
		n.Update(context.Background(), Record{Heartbeat: Heartbeat{Box: "kz", SpotifyLoggedIn: true,
			UnderVoltageNow: i%2 == 0, UnderVoltageSinceBoot: true}, Received: at}, at)
	}
	m := h.take()
	if len(m) != 1 || m[0].State != "problem" || !strings.HasPrefix(m[0].Problem, "undervoltage") {
		t.Fatalf("flapping: %+v", m)
	}
	// a restart without undervoltage: fine again after 15 minutes
	for i := 60; i < 80; i++ {
		at := t0.Add(time.Duration(i) * time.Minute)
		n.Update(context.Background(), Record{Heartbeat: Heartbeat{Box: "kz", SpotifyLoggedIn: true}, Received: at}, at)
	}
	if m := h.take(); len(m) != 1 || m[0].State != "resolved" || m[0].Problem != "undervoltage" {
		t.Fatalf("resolved: %+v", m)
	}
}
