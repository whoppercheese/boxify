package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/whoppercheese/boxify/internal/agent"
	"github.com/whoppercheese/boxify/internal/companion"
	"github.com/whoppercheese/boxify/internal/librespot"
	"github.com/whoppercheese/boxify/internal/librespot/mock"
	"github.com/whoppercheese/boxify/internal/network"
	"github.com/whoppercheese/boxify/internal/sound"
	"github.com/whoppercheese/boxify/internal/store"
	"github.com/whoppercheese/boxify/internal/web"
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
	srv := httptest.NewServer((&Server{Agent: ag, Store: st, Spotify: lr, PIN: pin, Version: "test", UI: web.Handler()}).Handler())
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
	if code != 200 || out["max_volume"] != float64(20) || out["startup_volume"] != float64(15) {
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

func TestSearchAndResolve(t *testing.T) {
	srv, _ := setup(t, "")
	code, out := call(t, "GET", srv.URL+"/api/v1/spotify/search?type=albums&q=Bibi", "", "")
	items, _ := out["items"].([]any)
	if code != 200 || len(items) != 1 {
		t.Fatalf("%d %v", code, out)
	}
	if code, _ := call(t, "GET", srv.URL+"/api/v1/spotify/search?type=users&q=x", "", ""); code != 400 {
		t.Fatalf("bad type accepted: %d", code)
	}
	code, out = call(t, "GET", srv.URL+"/api/v1/spotify/resolve?link=https%3A%2F%2Fopen.spotify.com%2Falbum%2F49KpXVMyZ3vTwNfqpUQMWy%3Fsi%3Dx", "", "")
	if code != 200 || out["uri"] != "spotify:album:49KpXVMyZ3vTwNfqpUQMWy" || out["cover"] != "https://i.scdn.co/image/cover" || out["title"] == nil {
		t.Fatalf("%d %v", code, out)
	}
	if code, _ := call(t, "GET", srv.URL+"/api/v1/spotify/resolve?link=hello", "", ""); code != 400 {
		t.Fatalf("bad link accepted: %d", code)
	}
}

func TestExportImport(t *testing.T) {
	srv, _ := setup(t, "")
	call(t, "PUT", srv.URL+"/api/v1/cards/0001", `{"kind":"content","uri":"spotify:album:A"}`, "")
	resp, _ := http.Get(srv.URL + "/api/v1/export")
	ex, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	call(t, "DELETE", srv.URL+"/api/v1/cards/0001", "", "")
	code, out := call(t, "POST", srv.URL+"/api/v1/import", string(ex), "")
	if code != 200 || out["imported"] != float64(1) {
		t.Fatalf("%d %v", code, out)
	}
	code, _ = call(t, "POST", srv.URL+"/api/v1/import", `{"cards":[{"id":"x","kind":"content"}]}`, "")
	if code != 400 {
		t.Fatalf("invalid import: %d", code)
	}
}

func tarGz(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, data := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg})
		tw.Write([]byte(data))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestPhonieboxUpload(t *testing.T) {
	srv, _ := setup(t, "")
	body := tarGz(t, map[string]string{
		"RPi-Jukebox-RFID/shared/shortcuts/0011111111":          "Bibi\n",
		"RPi-Jukebox-RFID/shared/audiofolders/Bibi/spotify.txt": "spotify:album:49KpXVMyZ3vTwNfqpUQMWy\n",
		"RPi-Jukebox-RFID/shared/audiofolders/Bibi/folder.conf": "RESUME=\"ON\"\n",
		"RPi-Jukebox-RFID/shared/audiofolders/Bibi/big.mp3":     "not read",
		"RPi-Jukebox-RFID/settings/rfid_trigger_play.conf":      "CMDNEXT=\"0001000001\"\n",
		"RPi-Jukebox-RFID/settings/Max_Volume_Limit":            "40\n",
	})
	resp, err := http.Post(srv.URL+"/api/v1/import/phoniebox", "application/gzip", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	cards, _ := out["cards"].([]any)
	if resp.StatusCode != 200 || len(cards) != 2 || out["settings"].(map[string]any)["max_volume"] != float64(40) {
		t.Fatalf("%d %v", resp.StatusCode, out)
	}
	resp2, _ := http.Post(srv.URL+"/api/v1/import/phoniebox", "application/gzip", strings.NewReader("garbage"))
	if resp2.StatusCode != 400 {
		t.Fatalf("garbage accepted: %d", resp2.StatusCode)
	}
}

func TestUIServedWithoutPIN(t *testing.T) {
	srv, _ := setup(t, "1234")
	for _, p := range []string{"/", "/app.js", "/style.css"} {
		resp, err := http.Get(srv.URL + p)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s: %v %d", p, err, resp.StatusCode)
		}
		resp.Body.Close()
	}
	if code, _ := call(t, "GET", srv.URL+"/api/v1/cards", "", ""); code != 401 {
		t.Fatalf("api without pin: %d", code)
	}
}

func TestWifiUnavailableAndCaptive(t *testing.T) {
	srv, _ := setup(t, "")
	_, out := call(t, "GET", srv.URL+"/api/v1/wifi", "", "")
	if out["available"] != false {
		t.Fatalf("%v", out)
	}
	if code, _ := call(t, "GET", srv.URL+"/api/v1/wifi/scan", "", ""); code != 404 {
		t.Fatalf("scan without NM: %d", code)
	}

	// setup hotspot active: foreign hosts are redirected to the setup page
	var cmds []string
	nm := &network.Manager{Interface: "wlan0", Run: func(ctx context.Context, name string, args ...string) (string, error) {
		cmds = append(cmds, strings.Join(args, " "))
		if strings.HasPrefix(strings.Join(args, " "), "-t -f DEVICE") {
			return "wlan0:disconnected:--\n", nil
		}
		return "", nil
	}}
	st := &network.Setup{M: nm, SSID: "boxify-setup", Password: "boxify-setup", Grace: 0, Interval: time.Millisecond, ScanWait: time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	go st.Start(ctx, time.Second)
	for i := 0; i < 200 && !st.Active(); i++ {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	if !st.Active() {
		t.Fatal("setup not active")
	}
	s2 := &Server{Store: nil, Setup: st, UI: web.Handler()}
	h := s2.Handler()
	req := httptest.NewRequest("GET", "http://connectivitycheck.gstatic.com/generate_204", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "http://10.42.0.1/#wifi") {
		t.Fatalf("captive: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("GET", "http://captive.apple.com/hotspot-detect.html", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "Success") {
		t.Fatalf("apple probe must not look like internet: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("GET", "http://10.42.0.1/", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("own address: %d", rec.Code)
	}
	req = httptest.NewRequest("POST", "http://10.42.0.1/api/v1/wifi", strings.NewReader(`{"ssid":"Home","password":"secret123"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"connecting":true`) {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
}

func TestButtons(t *testing.T) {
	srv, _ := setup(t, "")
	u := srv.URL + "/api/v1/buttons"
	if code, out := call(t, "GET", u, "", ""); code != 200 || len(out["buttons"].([]any)) != 0 {
		t.Fatalf("list: %d %v", code, out)
	}
	if code, out := call(t, "PUT", u+"/115", `{"command":"random_card"}`, ""); code != 200 || out["name"] != "KEY_VOLUMEUP" {
		t.Fatalf("put: %d %v", code, out)
	}
	if code, _ := call(t, "PUT", u+"/163", `{"command":""}`, ""); code != 200 {
		t.Fatalf("put off: %d", code)
	}
	for _, bad := range [][2]string{{"/115", `{"command":"dance"}`}, {"/115", `{"command":"vol_set"}`}, {"/115", `{}`}, {"/x", `{"command":"next"}`}, {"/0", `{"command":"next"}`}} {
		if code, _ := call(t, "PUT", u+bad[0], bad[1], ""); code != 400 {
			t.Errorf("PUT %s %s: %d", bad[0], bad[1], code)
		}
	}
	_, out := call(t, "GET", u, "", "")
	bs := out["buttons"].([]any)
	if len(bs) != 2 || bs[0].(map[string]any)["command"] != "random_card" || bs[1].(map[string]any)["command"] != "" {
		t.Fatalf("buttons = %v", bs)
	}
	if code, _ := call(t, "DELETE", u+"/115", "", ""); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := call(t, "DELETE", u+"/115", "", ""); code != 404 {
		t.Fatalf("delete again: %d", code)
	}
	// buttons are part of the export
	_, exp := call(t, "GET", srv.URL+"/api/v1/export", "", "")
	if b := exp["buttons"].([]any); len(b) != 1 {
		t.Fatalf("export buttons = %v", b)
	}
}

func TestRename(t *testing.T) {
	_, m := setup(t, "")
	st, _ := store.Open(t.TempDir())
	ag := agent.New(st, librespot.New(m.URL), sound.NewRecorder(), slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	name := "boxify"
	s := &Server{Agent: ag, Store: st, BoxName: func() string { return name },
		Rename: func(_ context.Context, n string) error {
			switch n {
			case "oma":
				return companion.ErrNameTaken
			case "-x":
				return ErrBadName
			}
			name = n
			return nil
		}}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	if code, out := call(t, "GET", srv.URL+"/api/v1/state", "", ""); code != 200 || out["name"] != "boxify" || out["rename"] != true {
		t.Fatalf("%d %v", code, out)
	}
	for body, want := range map[string]int{`{"name":"oma"}`: 409, `{"name":"-x"}`: 400, `{"name":" kueche "}`: 200} {
		if code, _ := call(t, "PUT", srv.URL+"/api/v1/name", body, ""); code != want {
			t.Errorf("%s: %d, want %d", body, code, want)
		}
	}
	if name != "kueche" {
		t.Fatal(name)
	}
	s.Rename = nil
	srv2 := httptest.NewServer(s.Handler())
	defer srv2.Close()
	if code, _ := call(t, "PUT", srv2.URL+"/api/v1/name", `{"name":"x"}`, ""); code != 404 {
		t.Fatal(code)
	}
}
