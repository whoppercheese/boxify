package companion

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/whoppercheese/boxify/internal/store"
)

func syncBox(t *testing.T, srv, token string) (*Client, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{Settings: func() Settings { return Settings{URL: srv, Token: token} },
		Collect: func(context.Context) Heartbeat { return Heartbeat{SpotifyLoggedIn: true} },
		Cards:   st.SyncState, ApplyCards: st.ApplySync}
	return c, st
}

func card(id, uri string) store.Card {
	return store.Card{ID: id, Kind: store.KindContent, URI: uri, Title: uri}
}

func TestSyncGroup(t *testing.T) {
	s, ts := newServer(t)
	defer ts.Close()
	ctx := context.Background()
	a, sa := syncBox(t, ts.URL, tok)                    // kinderzimmer
	b, sb := syncBox(t, ts.URL, "fedcba9876543210fedc") // oma
	sa.PutCard(card("1", "spotify:album:a1"))
	sa.PutCard(card("2", "spotify:album:a2"))
	sb.PutCard(card("3", "spotify:album:b3"))
	sb.PutCard(card("1", "spotify:album:b1")) // same card, other content

	// sync off: nothing is shared
	a.Once(ctx)
	b.Once(ctx)
	if len(sb.Cards()) != 2 || a.Status().Sync {
		t.Fatal("shared although sync is off")
	}
	form(t, ts.URL, "/groups/all/sync", url.Values{"sync": {"on"}}, "same-origin")

	a.Once(ctx) // heartbeat says sync, then sync: library = a's cards
	b.Once(ctx) // b joins: brings 3, conflict for 1, gets 2
	a.Once(ctx) // a gets 3
	if !a.Status().Sync || a.Status().SyncGroup != "all" {
		t.Fatalf("status %+v", a.Status())
	}
	if _, ok := sa.Card("3"); !ok {
		t.Fatal("a did not get b's card")
	}
	if _, ok := sb.Card("2"); !ok {
		t.Fatal("b did not get a's card")
	}
	g := s.groupViews()[0]
	if len(g.Conflicts) != 1 || g.Conflicts[0].ID != "1" || g.Conflicts[0].Box != "oma" || g.Cards != 3 {
		t.Fatalf("group %+v", g)
	}
	// admin takes b's version: everyone gets it
	form(t, ts.URL, "/groups/all/conflict", url.Values{"id": {"1"}, "box": {"oma"}, "take": {"theirs"}}, "same-origin")
	a.Once(ctx)
	b.Once(ctx)
	for _, st := range []*store.Store{sa, sb} {
		if c, _ := st.Card("1"); c.URI != "spotify:album:b1" {
			t.Fatalf("after conflict: %+v", c)
		}
	}

	// deleted on a: gone on b, in the trash
	sa.DeleteCard("2")
	a.Once(ctx)
	b.Once(ctx)
	if _, ok := sb.Card("2"); ok {
		t.Fatal("deleted card still on b")
	}
	a.Once(ctx)
	if _, ok := sa.Card("2"); ok {
		t.Fatal("deleted card came back on a")
	}
	g = s.groupViews()[0]
	if len(g.Trash) != 1 || g.Trash[0].ID != "2" || g.Trash[0].By != "kinderzimmer" {
		t.Fatalf("trash %+v", g.Trash)
	}
	resp, _ := http.Get(ts.URL + "/?tab=groups")
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(page), "spotify:album:a2") || !strings.Contains(string(page), "/groups/all/restore") {
		t.Fatal("trash not on the page")
	}
	// restore from the trash: back on both
	form(t, ts.URL, "/groups/all/restore", url.Values{"id": {"2"}}, "same-origin")
	a.Once(ctx)
	b.Once(ctx)
	for _, st := range []*store.Store{sa, sb} {
		if _, ok := st.Card("2"); !ok {
			t.Fatal("restored card missing")
		}
	}
	if len(s.groupViews()[0].Trash) != 0 {
		t.Fatal("still in the trash")
	}

	// a box in another group does not get the cards
	form(t, ts.URL, "/boxes/oma/group", url.Values{"new": {"oma-gruppe"}}, "same-origin")
	sa.PutCard(card("4", "spotify:album:a4"))
	a.Once(ctx)
	b.Once(ctx)
	if _, ok := sb.Card("4"); ok || b.Status().Sync {
		t.Fatal("box in another group got the card")
	}
}
