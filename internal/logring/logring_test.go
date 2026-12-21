package logring

import (
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestRing(t *testing.T) {
	r := New(2)
	log := slog.New(r.Handler(slog.NewTextHandler(io.Discard, nil), slog.LevelWarn))
	log.Info("ignored")
	log.Warn("one")
	log.With("k", "v").Error("two", "err", "boom")
	log.Error("three")
	e := r.Entries()
	if len(e) != 2 || !strings.HasPrefix(e[0].Msg, "two k=v err=boom") || e[1].Msg != "three" {
		t.Fatalf("%+v", e)
	}
}
