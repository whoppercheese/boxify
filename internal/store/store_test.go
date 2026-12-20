package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPersistAndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Settings().MaxVolume != 30 {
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
	set.StartupVolume = 50 // above max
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
