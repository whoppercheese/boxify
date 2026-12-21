package companion

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

const state = `{"device_id":"dev1","credentials":{"username":"kid","data":"c2VjcmV0"}}`

func TestRestoreAfterReflash(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	ctx := context.Background()

	// box with cards and the Spotify option on
	c, ms := newBox(ts.URL, "pi1")
	c.Backup = func() any {
		return map[string]any{"version": 1, "cards": []map[string]string{{"id": "1", "kind": "content", "uri": "spotify:album:x"}}}
	}
	c.SpotifyState = func() []byte { return []byte(state) }
	c.Once(ctx)
	form(t, ts.URL, "/pair/"+s.pendingViews()[0].ID+"/approve", url.Values{"name": {"kueche"}}, "same-origin")
	c.Once(ctx) // paired, option still off: nothing kept
	if s.hasSpotify("kueche") {
		t.Fatal("kept without opt-in")
	}
	set := ms.Load()
	set.KeepSpotify = true
	ms.Save(set)
	c.Once(ctx)
	fi, err := os.Stat(s.spotifyFile("kueche"))
	if err != nil || fi.Mode().Perm() != 0o600 || c.Status().SpotifyKept.IsZero() {
		t.Fatalf("not kept: %v %v", err, fi)
	}
	// the login is never on the page and not downloadable
	resp, _ := http.Get(ts.URL + "/")
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(page), "c2VjcmV0") || !strings.Contains(string(page), "kept, last update") {
		t.Fatal("page shows the login or not the hint")
	}
	if resp, _ := http.Get(ts.URL + "/boxes/kueche/backups/spotify.json"); resp.StatusCode != 404 {
		t.Fatalf("download: %d", resp.StatusCode)
	}

	// reflashed: same serial, approved as replacement → gets everything back
	c2, ms2 := newBox(ts.URL, "pi1")
	var got Restore
	c2.Restore = func(_ context.Context, r Restore) error { got = r; return nil }
	c2.SpotifyState = func() []byte { return nil }
	c2.Once(ctx)
	form(t, ts.URL, "/pair/"+s.pendingViews()[0].ID+"/approve", url.Values{"replace": {"kueche"}}, "same-origin")
	c2.Once(ctx)
	if got.Name != "kueche" || !strings.Contains(string(got.Backup), "spotify:album:x") || string(got.Spotify) != state {
		t.Fatalf("restore %+v", got)
	}
	if st := ms2.Load(); st.RestorePending || !st.KeepSpotify {
		t.Fatalf("after restore %+v", st)
	}
	// only once
	got = Restore{}
	c2.Once(ctx)
	if got.Name != "" {
		t.Fatal("restored twice")
	}

	// option off: the server deletes its copy
	set = ms2.Load()
	set.KeepSpotify = false
	ms2.Save(set)
	c2.Once(ctx)
	if s.hasSpotify("kueche") {
		t.Fatal("not deleted after switching off")
	}

	// a state without a login is refused
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/spotify", strings.NewReader(`{"device_id":"x"}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 400 {
		t.Fatalf("empty state: %d", resp.StatusCode)
	}
}

func TestRemoveDeletesSpotify(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/spotify", strings.NewReader(state))
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 204 || !s.hasSpotify("kinderzimmer") {
		t.Fatalf("put: %v %v", err, resp)
	}
	form(t, ts.URL, "/boxes/kinderzimmer/remove", url.Values{"confirm": {"yes"}}, "same-origin")
	if s.hasSpotify("kinderzimmer") {
		t.Fatal("login kept after removing the box")
	}
}

func TestSharedAccount(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	for _, tk := range []string{tok, "fedcba9876543210fedc"} {
		b, _ := json.Marshal(Heartbeat{SpotifyLoggedIn: true, SpotifyUser: "family"})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/heartbeat", strings.NewReader(string(b)))
		req.Header.Set("Authorization", "Bearer "+tk)
		http.DefaultClient.Do(req)
	}
	for _, b := range s.boxes() {
		found := false
		for _, p := range b.Problems {
			found = found || p == "shared_account"
		}
		if !found {
			t.Fatalf("%s: no warning, %v", b.Name, b.Problems)
		}
	}
}

func TestRenameBox(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/spotify", strings.NewReader(state))
	req.Header.Set("Authorization", "Bearer "+tok)
	http.DefaultClient.Do(req)
	if _, loc := form(t, ts.URL, "/boxes/kinderzimmer/rename", url.Values{"name": {"oma"}}, "same-origin"); loc != "/?msg=exists" {
		t.Fatalf("taken: %s", loc)
	}
	if _, loc := form(t, ts.URL, "/boxes/kinderzimmer/rename", url.Values{"name": {"kueche"}}, "same-origin"); loc != "/?msg=saved" {
		t.Fatalf("rename: %s", loc)
	}
	if n, _ := s.Registry.ByToken(tok); n != "kueche" || !s.hasSpotify("kueche") || s.hasSpotify("kinderzimmer") {
		t.Fatalf("after rename: token→%q", n)
	}
}

func TestSpotifyLogoutDeletesOnServer(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	ctx := context.Background()
	cur := []byte(state)
	c := &Client{Settings: func() Settings { return Settings{URL: ts.URL, Token: tok, KeepSpotify: true} },
		Collect:      func(context.Context) Heartbeat { return Heartbeat{} },
		SpotifyState: func() []byte { return cur }}
	c.Once(ctx)
	if !s.hasSpotify("kinderzimmer") {
		t.Fatal("not kept")
	}
	cur = nil // logged out on the box
	c.SpotifyLoggedOut()
	c.Once(ctx)
	if s.hasSpotify("kinderzimmer") {
		t.Fatal("still on the server after logout")
	}
	c.Once(ctx)                                             // nothing more to do
	cur = []byte(strings.Replace(state, "kid", "other", 1)) // new account
	c.Once(ctx)
	b, _ := os.ReadFile(s.spotifyFile("kinderzimmer"))
	if !strings.Contains(string(b), "other") {
		t.Fatal("new login not kept")
	}
}
