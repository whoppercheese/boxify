package companion

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// form posts a status page form like a browser on the same site.
func form(t *testing.T, base, path string, v url.Values, site string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, base+path, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if site != "" {
		req.Header.Set("Sec-Fetch-Site", site)
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

type memSettings struct {
	mu sync.Mutex
	s  Settings
}

func (m *memSettings) Load() Settings        { m.mu.Lock(); defer m.mu.Unlock(); return m.s }
func (m *memSettings) Save(s Settings) error { m.mu.Lock(); defer m.mu.Unlock(); m.s = s; return nil }

func newBox(url, serial string) (*Client, *memSettings) {
	ms := &memSettings{s: Settings{URL: url}}
	return &Client{Settings: ms.Load, Save: ms.Save, Serial: serial, Hostname: "boxify", Version: "v1",
		Collect: func(context.Context) Heartbeat { return Heartbeat{SpotifyLoggedIn: true} }}, ms
}

func TestPairing(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	ctx := context.Background()

	c, ms := newBox(ts.URL, "abc123")
	c.Once(ctx) // sends the request
	st := c.Status()
	if st.PairCode == "" || len(st.PairCode) != 4 || st.Enabled {
		t.Fatalf("status %+v", st)
	}
	p := s.pendingViews()
	if len(p) != 1 || p[0].Code != st.PairCode || p[0].Hostname != "boxify" || p[0].KnownAs != "" {
		t.Fatalf("pending %+v", p)
	}
	// page shows the code
	resp, _ := http.Get(ts.URL + "/")
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(b), st.PairCode) {
		t.Fatal("code not on the page")
	}
	c.Once(ctx) // still pending
	if ms.Load().Token != "" {
		t.Fatal("token before approval")
	}

	// another site cannot approve
	if code, _ := form(t, ts.URL, "/pair/"+p[0].ID+"/approve", url.Values{"name": {"kueche"}}, "cross-site"); code != http.StatusForbidden {
		t.Fatalf("cross-site: %d", code)
	}
	// name taken
	if _, loc := form(t, ts.URL, "/pair/"+p[0].ID+"/approve", url.Values{"name": {"oma"}}, "same-origin"); loc != "/?msg=exists" {
		t.Fatalf("taken name: %s", loc)
	}
	if _, loc := form(t, ts.URL, "/pair/"+p[0].ID+"/approve", url.Values{"name": {"küche!"}}, "same-origin"); loc != "/?msg=badname" {
		t.Fatalf("bad name: %s", loc)
	}
	if _, loc := form(t, ts.URL, "/pair/"+p[0].ID+"/approve", url.Values{"name": {"kueche"}}, "same-origin"); loc != "/?msg=added" {
		t.Fatalf("approve: %s", loc)
	}
	c.Once(ctx) // gets the token, then reports
	if ms.Load().Token == "" || c.Status().LastContact.IsZero() || c.Status().PairCode != "" {
		t.Fatalf("not paired: %+v", c.Status())
	}
	e, ok := s.Registry.Get("kueche")
	if !ok || e.Serial != "abc123" || e.Group != DefaultGroup || strings.Contains(e.TokenHash, ms.Load().Token) {
		t.Fatalf("entry %+v", e)
	}
	if len(s.pendingViews()) != 0 {
		t.Fatal("request still shown")
	}

	// reflashed: same serial, no token → shown as "kueche set up again"
	c2, ms2 := newBox(ts.URL, "abc123")
	c2.Once(ctx)
	p = s.pendingViews()
	if len(p) != 1 || p[0].KnownAs != "kueche" {
		t.Fatalf("pending %+v", p)
	}
	form(t, ts.URL, "/pair/"+p[0].ID+"/approve", url.Values{"name": {"ignored"}, "replace": {"kueche"}}, "same-origin")
	c2.Once(ctx)
	if ms2.Load().Token == "" || ms2.Load().Token == ms.Load().Token {
		t.Fatal("no new token")
	}
	if _, ok := s.Registry.ByToken(ms.Load().Token); ok {
		t.Fatal("old token still valid")
	}
	if n, _ := s.Registry.ByToken(ms2.Load().Token); n != "kueche" {
		t.Fatalf("new token belongs to %q", n)
	}

	// rejected: the box stops asking until its settings are saved again
	c3, _ := newBox(ts.URL, "zzz")
	c3.Once(ctx)
	p = s.pendingViews()
	form(t, ts.URL, "/pair/"+p[0].ID+"/reject", nil, "same-origin")
	c3.Once(ctx)
	c3.Once(ctx)
	if !c3.Status().PairRejected || len(s.pendingViews()) != 0 {
		t.Fatalf("after reject: %+v, %d pending", c3.Status(), len(s.pendingViews()))
	}
	c3.ResetPairing()
	c3.Once(ctx)
	if len(s.pendingViews()) != 1 {
		t.Fatal("no new request after reset")
	}

	// remove needs the tick
	if _, loc := form(t, ts.URL, "/boxes/kueche/remove", nil, "same-origin"); loc != "/?msg=confirm" {
		t.Fatalf("remove without confirm: %s", loc)
	}
	form(t, ts.URL, "/boxes/kueche/remove", url.Values{"confirm": {"yes"}}, "same-origin")
	if _, ok := s.Registry.ByToken(ms2.Load().Token); ok {
		t.Fatal("removed box still valid")
	}
}

func TestPairPollNeedsSecret(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	c, _ := newBox(ts.URL, "s1")
	c.Once(context.Background())
	id := s.pendingViews()[0].ID
	resp, err := http.Post(ts.URL+"/api/v1/pair/"+id, "application/json", strings.NewReader(`{"secret":"wrong"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong secret: %d", resp.StatusCode)
	}
	for _, bad := range []string{`{}`, `{"code":"12","secret_sha256":"x"}`, `{"code":"1234","secret_sha256":"` + strings.Repeat("a", 64) + `","hostname":"<b>"}`} {
		resp, _ := http.Post(ts.URL+"/api/v1/pair", "application/json", strings.NewReader(bad))
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, resp.StatusCode)
		}
	}
}

func TestRegistryTakesOverTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "boxes.json")
	r, _ := OpenRegistry(path)
	added, err := r.ImportTokens(map[string]string{tok: "kinderzimmer"})
	if err != nil || len(added) != 1 {
		t.Fatal(added, err)
	}
	r2, err := OpenRegistry(path) // persisted, token only as hash
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := r2.ByToken(tok); !ok || n != "kinderzimmer" {
		t.Fatal("token not found after reload")
	}
	if added, _ := r2.ImportTokens(map[string]string{"another-token-0123": "kinderzimmer"}); len(added) != 0 {
		t.Fatal("existing box overwritten")
	}
	if _, ok := r2.ByToken(""); ok {
		t.Fatal("empty token accepted")
	}
}
