package companion

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Notifier sends a webhook when a box gets a problem, repeats it while the
// problem lasts and says when it is solved. Body (JSON):
//
//	{"title": "boxify: kinderzimmer", "message": "…", "severity": "warning",
//	 "box": "kinderzimmer", "problem": "spotify", "state": "problem", "url": "…"}
//
// state is "problem", "resolved" or "test"; severity "warning" or "info".
// Works with Home Assistant webhooks (trigger.json.title/message), Node-RED
// and anything else that takes a JSON POST.
type Notifier struct {
	URL string
	// PageURL is put into each message as a link to the status page.
	PageURL string
	Lang    string // "de" or "en"
	// Confirm: a problem must last this long (two reports) before anyone is
	// told; Spotify logs in only ~30 s after a start. Default 4 min.
	Confirm time.Duration
	// Repeat per problem while it lasts. Defaults: undervoltage 24 h, else 6 h.
	Repeat map[string]time.Duration
	// ResolveAfter: a problem must be gone this long before "fine again" is
	// sent; if it comes back earlier nothing is sent (default 15 min).
	ResolveAfter time.Duration
	State        string // file for the notification state
	HTTP         *http.Client
	Log          *slog.Logger

	mu sync.Mutex
	st map[string]map[string]*notifyState // box → problem → state
}

type notifyState struct {
	FirstSeen time.Time `json:"first_seen"`
	LastSent  time.Time `json:"last_sent,omitempty"`
	// Gone: when the problem was last missing from a report (it counts as
	// solved only after ResolveAfter without it).
	Gone time.Time `json:"gone,omitempty"`
}

// Message is the webhook body.
type Message struct {
	Title    string `json:"title"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
	Box      string `json:"box,omitempty"`
	Problem  string `json:"problem,omitempty"`
	State    string `json:"state"`
	URL      string `json:"url,omitempty"`
}

var notifyText = map[string]map[string]string{
	"de": {
		"spotify":          "Spotify-Anmeldung fehlt. Karten spielen nicht. Weboberfläche der Box öffnen (System → Spotify) und neu koppeln.",
		"undervoltage_now": "Gerade Unterspannung. Netzteil oder Kabel ist zu schwach, die Box kann ausgehen.",
		"undervoltage":     "Unterspannung seit dem Start. Netzteil oder Kabel ist zu schwach.",
		"hot":              "Die Box ist sehr warm (%s).",
		"resolved":         "Wieder in Ordnung: %s",
		"test":             "Testmeldung vom boxify-Server. Benachrichtigungen kommen an.",
		"pair.new":         "Eine neue Box möchte sich verbinden: %s (Code %s). Auf der Statusseite aufnehmen.",
		"pair.known":       "%s wurde neu aufgesetzt (Code %s). Auf der Statusseite wiederherstellen.",
		"n.spotify":        "Spotify-Anmeldung", "n.undervoltage_now": "Unterspannung", "n.undervoltage": "Unterspannung", "n.hot": "Temperatur",
	},
	"en": {
		"spotify":          "Spotify login missing. Cards do not play. Open the box's web page (System → Spotify) and pair again.",
		"undervoltage_now": "Undervoltage right now. The power supply or cable is too weak, the box may switch off.",
		"undervoltage":     "Undervoltage since start. The power supply or cable is too weak.",
		"hot":              "The box is very warm (%s).",
		"resolved":         "Fine again: %s",
		"test":             "Test message from the boxify server. Notifications arrive.",
		"pair.new":         "A new box asks to be added: %s (code %s). Add it on the status page.",
		"pair.known":       "%s was set up again (code %s). Restore it on the status page.",
		"n.spotify":        "Spotify login", "n.undervoltage_now": "undervoltage", "n.undervoltage": "undervoltage", "n.hot": "temperature",
	},
}

// notified problems (the status page shows more, e.g. recent errors)
var notifyProblems = map[string]bool{"spotify": true, "undervoltage_now": true, "undervoltage": true, "hot": true}

func (n *Notifier) text(k string) string {
	l := n.Lang
	if _, ok := notifyText[l]; !ok {
		l = "en"
	}
	return notifyText[l][k]
}

func (n *Notifier) confirm() time.Duration {
	if n.Confirm > 0 {
		return n.Confirm
	}
	return 4 * time.Minute
}

func (n *Notifier) resolveAfter() time.Duration {
	if n.ResolveAfter > 0 {
		return n.ResolveAfter
	}
	return 15 * time.Minute
}

func (n *Notifier) repeat(p string) time.Duration {
	if d, ok := n.Repeat[p]; ok {
		return d
	}
	if p == "undervoltage" || p == "undervoltage_now" {
		return 24 * time.Hour
	}
	return 6 * time.Hour
}

func (n *Notifier) log() *slog.Logger {
	if n.Log != nil {
		return n.Log
	}
	return slog.Default()
}

func (n *Notifier) load() {
	if n.st != nil {
		return
	}
	n.st = map[string]map[string]*notifyState{}
	if n.State != "" {
		if b, err := os.ReadFile(n.State); err == nil {
			_ = json.Unmarshal(b, &n.st)
		}
	}
}

func (n *Notifier) save() {
	if n.State == "" {
		return
	}
	b, _ := json.MarshalIndent(n.st, "", "  ")
	_ = os.MkdirAll(filepath.Dir(n.State), 0o750)
	if err := writeFileAtomic(n.State, b); err != nil {
		n.log().Error("save notification state", "err", err)
	}
}

// Update looks at a box's current problems and sends what is due.
func (n *Notifier) Update(ctx context.Context, rec Record, now time.Time) {
	if n == nil || n.URL == "" {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.load()
	box := n.st[rec.Box]
	if box == nil {
		box = map[string]*notifyState{}
		n.st[rec.Box] = box
	}
	// Undervoltage right now and since the start are one problem here
	// (the flag "right now" comes and goes); the text says which.
	if s := box["undervoltage_now"]; s != nil { // state from older versions
		box["undervoltage"] = s
		delete(box, "undervoltage_now")
	}
	current := map[string]bool{}
	for _, p := range Problems(rec) {
		if p == "undervoltage_now" {
			p = "undervoltage"
		}
		if notifyProblems[p] {
			current[p] = true
		}
	}
	var msgs []Message
	keys := make([]string, 0, len(current))
	for p := range current {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, p := range keys {
		s := box[p]
		if s == nil {
			box[p] = &notifyState{FirstSeen: now}
			continue // confirm with a later report
		}
		s.Gone = time.Time{} // back (or still there)
		due := s.LastSent.IsZero() && now.Sub(s.FirstSeen) >= n.confirm() ||
			!s.LastSent.IsZero() && now.Sub(s.LastSent) >= n.repeat(p)
		if !due {
			continue
		}
		key := p
		if p == "undervoltage" && rec.UnderVoltageNow {
			key = "undervoltage_now"
		}
		text := n.text(key)
		if p == "hot" {
			text = fmt.Sprintf(text, fmt.Sprintf("%.0f °C", rec.TempC))
		}
		if n.send(ctx, Message{Title: "boxify: " + rec.Box, Message: text, Severity: "warning", Box: rec.Box, Problem: key, State: "problem", URL: n.PageURL}) {
			s.LastSent = now
		}
	}
	for p, s := range box {
		if current[p] {
			continue
		}
		if s.LastSent.IsZero() { // never told anyone: just forget it
			delete(box, p)
			continue
		}
		if s.Gone.IsZero() {
			s.Gone = now
		}
		if now.Sub(s.Gone) < n.resolveAfter() {
			continue // wait: it may come back
		}
		msgs = append(msgs, Message{Title: "boxify: " + rec.Box, Message: fmt.Sprintf(n.text("resolved"), n.text("n."+p)),
			Severity: "info", Box: rec.Box, Problem: p, State: "resolved", URL: n.PageURL})
		delete(box, p)
	}
	for _, m := range msgs {
		n.send(ctx, m)
	}
	n.save()
}

// Test sends a test message.
func (n *Notifier) Test(ctx context.Context) error {
	if n == nil || n.URL == "" {
		return fmt.Errorf("no webhook configured (BOXIFY_WEBHOOK_URL)")
	}
	if !n.send(ctx, Message{Title: "boxify", Message: n.text("test"), Severity: "info", State: "test", URL: n.PageURL}) {
		return fmt.Errorf("webhook failed, see the server log")
	}
	return nil
}

// Rename moves the notification state of a renamed box.
func (n *Notifier) Rename(old, name string) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.load()
	if st, ok := n.st[old]; ok {
		delete(n.st, old)
		n.st[name] = st
		n.save()
	}
}

// Pairing tells the admin that a box waits for approval. known is the box
// with the same serial number, if any.
func (n *Notifier) Pairing(ctx context.Context, hostname, code, known string) {
	if n == nil || n.URL == "" {
		return
	}
	m := Message{Title: "boxify", Severity: "info", State: "pairing", URL: n.PageURL}
	if known != "" {
		m.Title, m.Box, m.Message = "boxify: "+known, known, fmt.Sprintf(n.text("pair.known"), known, code)
	} else {
		m.Message = fmt.Sprintf(n.text("pair.new"), hostname, code)
	}
	n.send(ctx, m)
}

func (n *Notifier) send(ctx context.Context, m Message) bool {
	b, _ := json.Marshal(m)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.URL, bytes.NewReader(b))
	if err != nil {
		n.log().Error("webhook", "err", err)
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	hc := n.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		n.log().Warn("webhook failed", "err", err, "box", m.Box, "problem", m.Problem)
		return false
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		n.log().Warn("webhook failed", "status", resp.Status, "box", m.Box, "problem", m.Problem)
		return false
	}
	n.log().Info("notification sent", "box", m.Box, "problem", m.Problem, "state", m.State)
	return true
}
