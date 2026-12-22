package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPersistAndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Settings().MaxVolume != 50 {
		t.Fatal("defaults not applied")
	}
	if err := s.PutCard(Card{ID: "0001", Kind: KindContent, URI: "spotify:album:A", Resume: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutCard(Card{ID: "0002", Kind: KindCommand, Command: "next"}); err != nil {
		t.Fatal(err)
	}
	set := s.Settings()
	set.MaxVolume = 40
	if err := s.SetSettings(set); err != nil {
		t.Fatal(err)
	}
	if err := s.SetResume("0001", ResumePosition{TrackURI: "t", PositionMs: 5000}); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Cards()) != 2 || s2.Settings().MaxVolume != 40 {
		t.Fatalf("reload: cards=%d max=%d", len(s2.Cards()), s2.Settings().MaxVolume)
	}
	if r, ok := s2.Resume("0001"); !ok || r.PositionMs != 5000 {
		t.Fatalf("resume = %+v", r)
	}
	if _, err := os.Stat(filepath.Join(dir, fileName+".tmp")); !os.IsNotExist(err) {
		t.Fatal("temp file left behind")
	}
	if err := s2.DeleteCard("0001"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s2.Resume("0001"); ok {
		t.Fatal("resume kept after delete")
	}
	if err := s2.DeleteCard("nope"); !os.IsNotExist(err) {
		t.Fatalf("delete unknown: %v", err)
	}
}

func TestValidation(t *testing.T) {
	s, _ := Open(t.TempDir())
	bad := []Card{
		{ID: "", Kind: KindContent, URI: "x"},
		{ID: "1", Kind: KindContent},
		{ID: "1", Kind: KindCommand, Command: "explode"},
		{ID: "1", Kind: "other"},
	}
	for _, c := range bad {
		if err := s.PutCard(c); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	set := DefaultSettings()
	set.StartupVolume = 60 // above max
	if err := s.SetSettings(set); err == nil {
		t.Error("accepted startup > max")
	}
	set = DefaultSettings()
	set.MaxVolume = 0
	if err := s.SetSettings(set); err == nil {
		t.Error("accepted max 0")
	}
}

func TestCorruptFileIsAnError(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, fileName), []byte("{not json"), 0o644)
	if _, err := Open(dir); err == nil {
		t.Fatal("expected error for corrupt file")
	}
}

func TestExportImport(t *testing.T) {
	a, _ := Open(t.TempDir())
	a.PutCard(Card{ID: "0001", Kind: KindContent, URI: "spotify:album:A"})
	a.PutCard(Card{ID: "0002", Kind: KindCommand, Command: "next"})
	ex := a.Export()

	b, _ := Open(t.TempDir())
	b.PutCard(Card{ID: "0003", Kind: KindContent, URI: "spotify:album:C"})
	if err := b.Import(ex, false); err != nil {
		t.Fatal(err)
	}
	if len(b.Cards()) != 3 {
		t.Fatalf("merge: %d cards", len(b.Cards()))
	}
	if err := b.Import(ex, true); err != nil {
		t.Fatal(err)
	}
	if len(b.Cards()) != 2 {
		t.Fatalf("replace: %d cards", len(b.Cards()))
	}
	bad := Export{Cards: []Card{{ID: "x", Kind: KindContent}}}
	if err := b.Import(bad, true); err == nil || len(b.Cards()) != 2 {
		t.Fatal("invalid import accepted or partially applied")
	}
}

func TestSync(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	a, _ := Open(t.TempDir())
	b, _ := Open(t.TempDir())
	a.Now, b.Now = clock, clock
	changes := 0
	a.OnChange = func() { changes++ }

	a.PutCard(Card{ID: "1", Kind: KindContent, URI: "spotify:album:a", Title: "A"})
	a.PutCard(Card{ID: "2", Kind: KindContent, URI: "spotify:album:b"})
	if changes != 2 {
		t.Fatalf("OnChange %d", changes)
	}
	n, err := b.ApplySync(a.SyncState())
	if err != nil || n != 2 || len(b.Cards()) != 2 {
		t.Fatalf("apply %d %v", n, err)
	}
	if n, _ := b.ApplySync(a.SyncState()); n != 0 {
		t.Fatalf("second apply changed %d", n)
	}
	// newer change on b wins over the older one on a
	now = now.Add(time.Minute)
	b.MarkBroken("1", true)
	b.PutCard(Card{ID: "1", Kind: KindContent, URI: "spotify:album:a2", Title: "A2"})
	if c, _ := b.Card("1"); c.Broken {
		t.Fatal("new content keeps broken flag")
	}
	a.ApplySync(b.SyncState())
	if c, _ := a.Card("1"); c.URI != "spotify:album:a2" {
		t.Fatalf("a has %+v", c)
	}
	b.ApplySync(a.SyncState())
	if c, _ := b.Card("1"); c.URI != "spotify:album:a2" {
		t.Fatal("older version came back")
	}
	// deleted on a: gone on b; b (off at that time) cannot bring it back
	now = now.Add(time.Minute)
	a.DeleteCard("2")
	b.ApplySync(a.SyncState())
	if _, ok := b.Card("2"); ok {
		t.Fatal("deleted card still on b")
	}
	a.ApplySync(b.SyncState())
	if _, ok := a.Card("2"); ok {
		t.Fatal("deleted card came back")
	}
	// changed after the deletion: comes back (newest wins)
	now = now.Add(time.Minute)
	b.PutCard(Card{ID: "2", Kind: KindContent, URI: "spotify:album:new"})
	a.ApplySync(b.SyncState())
	if c, ok := a.Card("2"); !ok || c.URI != "spotify:album:new" {
		t.Fatal("card taught again after deletion not taken over")
	}
	// broken flag stays per box when the content is the same
	a.MarkBroken("2", true)
	now = now.Add(time.Minute)
	if n, _ := a.ApplySync(b.SyncState()); n != 0 {
		t.Fatal("same card applied again")
	}
	if c, _ := a.Card("2"); !c.Broken {
		t.Fatal("broken flag lost")
	}
	// replace import leaves tombstones for the cards that are gone
	a.Import(Export{Cards: []Card{{ID: "9", Kind: KindCommand, Command: "stop"}}}, true)
	if _, ok := a.SyncState().Deleted["1"]; !ok {
		t.Fatal("no tombstone after replace import")
	}
	// survives reopening
	a2, _ := Open(filepath.Dir(a.path))
	if _, ok := a2.SyncState().Deleted["1"]; !ok || len(a2.Cards()) != 1 {
		t.Fatal("tombstones not saved")
	}
}

func TestButtons(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	if err := s.PutButton(Button{Code: 115, Command: "vol_up"}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Button{{Code: 0, Command: "next"}, {Code: 115, Command: "vol_set"}, {Code: 115, Command: "x"}} {
		if s.PutButton(bad) == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	s2, _ := Open(dir) // persisted
	if b, ok := s2.Button(115); !ok || b.Command != "vol_up" {
		t.Fatalf("reloaded: %+v %v", b, ok)
	}
	// import: merged, with replace the old buttons go
	e := Export{Buttons: []Button{{Code: 163, Command: "next"}}}
	if err := s2.Import(e, false); err != nil || len(s2.Buttons()) != 2 {
		t.Fatalf("merge: %v %v", err, s2.Buttons())
	}
	if err := s2.Import(e, true); err != nil || len(s2.Buttons()) != 1 {
		t.Fatalf("replace: %v %v", err, s2.Buttons())
	}
	if s2.Import(Export{Buttons: []Button{{Code: 1, Command: "dance"}}}, false) == nil {
		t.Error("bad button imported")
	}
	if err := s2.DeleteButton(163); err != nil || len(s2.Buttons()) != 0 {
		t.Fatalf("delete: %v", err)
	}
}
