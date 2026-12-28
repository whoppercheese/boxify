package companion

import (
	"context"
	"errors"
	"net/url"
	"testing"
)

// The box is renamed in its web page: the server follows (and refuses a
// name another box has). Renamed on the status page: the box hears it with
// its next report.
func TestRenameBoxAndServer(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	ctx := context.Background()
	name := "kinderzimmer"
	var told []string
	c := &Client{Settings: func() Settings { return Settings{URL: ts.URL, Token: tok} },
		Collect: func(context.Context) Heartbeat { return Heartbeat{Box: name} },
		OnName:  func(_ context.Context, n string) { told = append(told, n); name = n }}

	c.Once(ctx)
	if len(told) != 0 {
		t.Fatalf("same name: %v", told)
	}
	// from the box
	if err := c.Rename(ctx, "oma"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("taken: %v", err)
	}
	if err := c.Rename(ctx, "kueche"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Registry.Get("kueche"); !ok {
		t.Fatal("server did not follow")
	}
	name = "kueche"
	c.Once(ctx)
	if len(told) != 0 {
		t.Fatalf("box already has the name: %v", told)
	}
	// from the status page
	if _, loc := form(t, ts.URL, "/boxes/kueche/rename", url.Values{"name": {"bad"}}, "same-origin"); loc != "/?msg=saved" {
		t.Fatal(loc)
	}
	c.Once(ctx)
	if len(told) != 1 || told[0] != "bad" {
		t.Fatalf("box not told: %v", told)
	}
	c.Once(ctx)
	if len(told) != 1 {
		t.Fatalf("told again: %v", told)
	}
	// no server: nothing to tell
	c2 := &Client{Settings: func() Settings { return Settings{} }}
	if err := c2.Rename(ctx, "x"); err != nil {
		t.Fatal(err)
	}
}
