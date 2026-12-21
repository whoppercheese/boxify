// Package logring keeps the last warnings and errors of the agent log, so the
// box can report them to the companion.
package logring

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

type Entry struct {
	Time  time.Time
	Level slog.Level
	Msg   string
}

// Ring stores the newest entries at Level or above.
type Ring struct {
	mu    sync.Mutex
	size  int
	items []Entry
}

func New(size int) *Ring { return &Ring{size: size} }

func (r *Ring) add(e Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = append(r.items, e)
	if len(r.items) > r.size {
		r.items = r.items[len(r.items)-r.size:]
	}
}

// Entries returns a copy, oldest first.
func (r *Ring) Entries() []Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Entry(nil), r.items...)
}

// Handler wraps next and copies records at min level or above into the ring.
func (r *Ring) Handler(next slog.Handler, min slog.Level) slog.Handler {
	return &handler{next: next, ring: r, min: min}
}

type handler struct {
	next  slog.Handler
	ring  *Ring
	min   slog.Level
	attrs []slog.Attr
}

func (h *handler) Enabled(ctx context.Context, l slog.Level) bool { return h.next.Enabled(ctx, l) }

func (h *handler) Handle(ctx context.Context, rec slog.Record) error {
	if rec.Level >= h.min {
		var b strings.Builder
		b.WriteString(rec.Message)
		add := func(a slog.Attr) bool {
			b.WriteString(" " + a.Key + "=" + a.Value.String())
			return true
		}
		for _, a := range h.attrs {
			add(a)
		}
		rec.Attrs(add)
		msg := b.String()
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		h.ring.add(Entry{Time: rec.Time, Level: rec.Level, Msg: msg})
	}
	return h.next.Handle(ctx, rec)
}

func (h *handler) WithAttrs(as []slog.Attr) slog.Handler {
	return &handler{next: h.next.WithAttrs(as), ring: h.ring, min: h.min, attrs: append(append([]slog.Attr(nil), h.attrs...), as...)}
}

func (h *handler) WithGroup(name string) slog.Handler {
	return &handler{next: h.next.WithGroup(name), ring: h.ring, min: h.min, attrs: h.attrs}
}
