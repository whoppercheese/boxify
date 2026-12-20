package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/whoppercheese/boxify/internal/agent"
	"github.com/whoppercheese/boxify/internal/librespot"
	"github.com/whoppercheese/boxify/internal/librespot/mock"
	"github.com/whoppercheese/boxify/internal/sound"
	"github.com/whoppercheese/boxify/internal/store"
)

func setup(t *testing.T, pin string) (*httptest.Server, *mock.Server) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := mock.New()
	t.Cleanup(m.Close)
	lr := librespot.New(m.URL)
	ag := agent.New(st, lr, sound.NewRecorder(), slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	ag.CheckSession(context.Background())
	srv := httptest.NewServer((&Server{Agent: ag, Store: st, Spotify: lr, PIN: pin, Version: "test"}).Handler())
	t.Cleanup(srv.Close)
	return srv, m
}

func call(t *testing.T, method, url, body, pin string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if pin != "" {
		req.Header.Set("X-Boxify-Pin", pin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestCardFlow(t *testing.T) {
	srv, m := setup(t, "")
	code, out := call(t, "POST", srv.URL+"/api/v1/card", `{"card_id":"0012345678"}`, "")
	if code != 200 || out["result"] != "unknown" {
		t.Fatalf("%d %v", code, out)
	}
	_, out = call(t, "GET", srv.URL+"/api/v1/cards", "", "")
	if ls := out["last_seen"].(map[string]any); ls["id"] != "0012345678" {
		t.Fatalf("last_seen = %v", ls)
	}
	code, _ = call(t, "PUT", srv.URL+"/api/v1/cards/0012345678", `{"kind":"content","uri":"spotify:album:A","title":"Album A"}`, "")
	if code != 200 {
		t.Fatalf("put card %d", code)
	}
	_, out = call(t, "POST", srv.URL+"/api/v1/card", `{"card_id":"0012345678"}`, "")
	if out["result"] != "playing" || m.Context() != "spotify:album:A" {
		t.Fatalf("%v ctx=%s", out, m.Context())
	}
	code, _ = call(t, "PUT", srv.URL+"/api/v1/cards/x", `{"kind":"content"}`, "")
	if code != 400 {
		t.Fatalf("invalid card accepted: %d", code)
	}
	code, _ = call(t, "DELETE", srv.URL+"/api/v1/cards/0012345678", "", "")
	if code != 204 {
		t.Fatalf("delete %d", code)
	}
	code, _ = call(t, "DELETE", srv.URL+"/api/v1/cards/0012345678", "", "")
	if code != 404 {
		t.Fatalf("delete again %d", code)
	}
}

func TestSettingsAndVolume(t *testing.T) {
	srv, m := setup(t, "")
	code, out := call(t, "PUT", srv.URL+"/api/v1/settings", `{"max_volume":20}`, "")
	if code != 200 || out["max_volume"] != float64(20) || out["startup_volume"] != float64(5) {
		t.Fatalf("%d %v", code, out)
	}
	code, _ = call(t, "PUT", srv.URL+"/api/v1/settings", `{"max_volume":500}`, "")
	if code != 400 {
		t.Fatalf("invalid settings accepted: %d", code)
	}
	call(t, "POST", srv.URL+"/api/v1/player/volume", `{"volume":90}`, "")
	if v := m.Volume(); v != 20 {
		t.Fatalf("volume = %d, want capped 20", v)
	}
	code, _ = call(t, "POST", srv.URL+"/api/v1/player/explode", ``, "")
	if code != 400 {
		t.Fatalf("unknown command: %d", code)
	}
}

func TestPIN(t *testing.T) {
	srv, _ := setup(t, "1234")
	if code, _ := call(t, "GET", srv.URL+"/api/v1/state", "", ""); code != 401 {
		t.Fatalf("no pin: %d", code)
	}
	if code, _ := call(t, "GET", srv.URL+"/api/v1/state", "", "9999"); code != 401 {
		t.Fatalf("wrong pin: %d", code)
	}
	if code, out := call(t, "GET", srv.URL+"/api/v1/state", "", "1234"); code != 200 || out["version"] != "test" {
		t.Fatalf("right pin: %d %v", code, out)
	}
	resp, _ := http.Get(srv.URL + "/healthz")
	if resp.StatusCode != 200 {
		t.Fatalf("healthz %d", resp.StatusCode)
	}
}

func TestSpotifyAuth(t *testing.T) {
	srv, m := setup(t, "")
	_, out := call(t, "GET", srv.URL+"/api/v1/spotify/auth", "", "")
	if out["waiting"] != false {
		t.Fatalf("%v", out)
	}
	m.SetLoggedIn(false)
	_, out = call(t, "GET", srv.URL+"/api/v1/spotify/auth", "", "")
	if out["waiting"] != true || out["code"] != "MOCK" {
		t.Fatalf("%v", out)
	}
}
