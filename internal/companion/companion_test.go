package companion

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const tok = "0123456789abcdef0123"

func newServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	tokens, err := ParseBoxes("kinderzimmer=" + tok + ",oma=fedcba9876543210fedc")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	reg, err := OpenRegistry(filepath.Join(dir, "boxes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.ImportTokens(tokens); err != nil {
		t.Fatal(err)
	}
	s := &Server{Registry: reg, Dir: dir, KeepBackups: 3}
	return s, httptest.NewServer(s.Handler())
}

func TestParseBoxes(t *testing.T) {
	for _, bad := range []string{"x", "a=short", "bad name=0123456789abcdef", "a=0123456789abcdef,b=0123456789abcdef"} {
		if _, err := ParseBoxes(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestClientServer(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	backup := map[string]any{"version": 1, "cards": []string{"a"}}
	c := &Client{
		Settings: func() Settings { return Settings{URL: ts.URL, Token: tok} },
		Collect: func(context.Context) Heartbeat {
			return Heartbeat{Box: "claims-other-name", AgentVersion: "v1", UnderVoltageSinceBoot: true, SpotifyLoggedIn: true, Cards: 1}
		},
		Backup: func() any { return backup },
	}
	s.Now = func() time.Time { return time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) }
	c.Once(context.Background())
	c.Once(context.Background()) // unchanged: no second backup
	st := c.Status()
	if st.LastError != "" || st.LastContact.IsZero() || st.LastBackup.IsZero() {
		t.Fatalf("status %+v", st)
	}
	boxes := s.boxes()
	if len(boxes) != 2 || boxes[0].Name != "kinderzimmer" || !boxes[0].Seen || boxes[1].Seen {
		t.Fatalf("boxes %+v", boxes)
	}
	if boxes[0].Record.Box != "kinderzimmer" || len(boxes[0].Backups) != 1 {
		t.Fatalf("record %+v backups %v", boxes[0].Record, boxes[0].Backups)
	}
	if p := boxes[0].Problems; len(p) != 1 || p[0] != "undervoltage" {
		t.Fatalf("problems %v", p)
	}

	// changed cards → new backup; only KeepBackups are kept
	for i := 0; i < 4; i++ {
		backup["cards"] = []int{i}
		s.Now = func() time.Time { return time.Date(2026, 12, 21, 10, 0, i, 0, time.UTC) }
		c.Once(context.Background())
	}
	files, _ := backupFiles(filepath.Join(s.Dir, "boxes", "kinderzimmer", "backups"))
	if len(files) != 3 || files[2] != "20261221T100003Z.json" {
		t.Fatalf("files %v", files)
	}
	b, _ := os.ReadFile(filepath.Join(s.Dir, "boxes", "kinderzimmer", "backups", files[2]))
	var got map[string]any
	if json.Unmarshal(b, &got) != nil || got["cards"].([]any)[0].(float64) != 3 {
		t.Fatalf("backup content %s", b)
	}

	// status page and download
	req, _ := http.NewRequest("GET", ts.URL+"/", nil)
	req.Header.Set("Accept-Language", "de-DE,de;q=0.9")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	page := new(strings.Builder)
	buf := make([]byte, 1<<16)
	for {
		n, err := resp.Body.Read(buf)
		page.Write(buf[:n])
		if err != nil {
			break
		}
	}
	resp.Body.Close()
	for _, want := range []string{"kinderzimmer", "Unterspannung seit dem Start", "hat sich noch nie gemeldet", "/boxes/kinderzimmer/backups/20261221T100003Z.json"} {
		if !strings.Contains(page.String(), want) {
			t.Errorf("page lacks %q", want)
		}
	}
	resp, _ = http.Get(ts.URL + "/boxes/kinderzimmer/backups/20261221T100003Z.json")
	if resp.StatusCode != 200 {
		t.Fatalf("download %d", resp.StatusCode)
	}
	resp, _ = http.Get(ts.URL + "/boxes/kinderzimmer/backups/..%2Fstatus.json")
	if resp.StatusCode != 404 {
		t.Fatalf("path traversal: %d", resp.StatusCode)
	}
}

func TestAuth(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	c := &Client{Settings: func() Settings { return Settings{URL: ts.URL, Token: "wrong-token-123456"} },
		Collect: func(context.Context) Heartbeat { return Heartbeat{} }}
	c.Once(context.Background())
	if st := c.Status(); !strings.Contains(st.LastError, "401") {
		t.Fatalf("want 401, got %+v", st)
	}
	s.Password = "secret"
	resp, _ := http.Get(ts.URL + "/")
	if resp.StatusCode != 401 {
		t.Fatalf("page without password: %d", resp.StatusCode)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/", nil)
	req.SetBasicAuth("", "secret")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("page with password: %d", resp.StatusCode)
	}
}

func TestClientDisabledAndWake(t *testing.T) {
	var n atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1); w.WriteHeader(204) }))
	defer ts.Close()
	var set atomic.Value
	set.Store(Settings{})
	c := &Client{Settings: func() Settings { return set.Load().(Settings) }, Collect: func(context.Context) Heartbeat { return Heartbeat{} },
		Interval: time.Hour, Wake: make(chan struct{}, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx, time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	if n.Load() != 0 {
		t.Fatal("sent without settings")
	}
	set.Store(Settings{URL: ts.URL, Token: tok})
	c.Wake <- struct{}{}
	deadline := time.Now().Add(2 * time.Second)
	for n.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n.Load() == 0 {
		t.Fatal("wake did not send")
	}
}

func TestSettingsFile(t *testing.T) {
	f := &SettingsFile{Path: filepath.Join(t.TempDir(), "companion.json")}
	if f.Load().Enabled() {
		t.Fatal("empty must be disabled")
	}
	if err := f.Save(Settings{URL: "ftp://x", Token: "t"}); err == nil {
		t.Fatal("want url error")
	}
	if err := f.Save(Settings{URL: "http://server:8090/ ", Token: tok}); err != nil {
		t.Fatal(err)
	}
	if s := f.Load(); s.URL != "http://server:8090" || s.Token != tok {
		t.Fatalf("%+v", s)
	}
	if fi, _ := os.Stat(f.Path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}
