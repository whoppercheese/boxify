package agent

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/whoppercheese/boxify/internal/librespot"
	"github.com/whoppercheese/boxify/internal/librespot/mock"
	"github.com/whoppercheese/boxify/internal/sound"
	"github.com/whoppercheese/boxify/internal/store"
)

type env struct {
	t     *testing.T
	ag    *Agent
	st    *store.Store
	mock  *mock.Server
	snd   *sound.Recorder
	clock time.Time
	shut  atomic.Int32
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := mock.New()
	t.Cleanup(m.Close)
	e := &env{t: t, st: st, mock: m, snd: sound.NewRecorder(), clock: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.ag = New(st, librespot.New(m.URL), e.snd, log, func() { e.shut.Add(1) })
	e.ag.Now = func() time.Time { return e.clock }
	e.ag.startedAt = e.clock
	e.ag.lastActivity = e.clock
	return e
}

func (e *env) advance(d time.Duration) { e.clock = e.clock.Add(d) }

func (e *env) login() {
	e.ag.CheckSession(context.Background())
	if s := e.snd.Next(time.Second); s != sound.Ready {
		e.t.Fatalf("expected ready sound, got %q", s)
	}
}

func (e *env) card(id string) Result {
	return e.ag.HandleCard(context.Background(), id)
}

func (e *env) put(c store.Card) {
	if err := e.st.PutCard(c); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) event(typ string, data string) {
	e.ag.HandleEvent(context.Background(), librespot.Event{Type: typ, Data: []byte(data)})
}

func expect(t *testing.T, got Result, want string) {
	t.Helper()
	if got.Result != want {
		t.Fatalf("result = %+v, want %s", got, want)
	}
}

const album = "spotify:album:A"

func TestStartupSetsVolumeAndPlaysReady(t *testing.T) {
	e := newEnv(t)
	e.mock.Emit("x", nil) // no subscribers, no-op
	e.login()
	if v := e.mock.Volume(); v != 15 {
		t.Fatalf("startup volume = %d, want 15", v)
	}
	if !e.ag.State().LoggedIn {
		t.Fatal("not logged in")
	}
}

func TestNoSessionSoundAfterOneMinute(t *testing.T) {
	e := newEnv(t)
	e.mock.SetLoggedIn(false)
	e.ag.CheckSession(context.Background())
	if s := e.snd.Next(50 * time.Millisecond); s != "" {
		t.Fatalf("unexpected sound %q", s)
	}
	e.advance(61 * time.Second)
	e.ag.CheckSession(context.Background())
	if s := e.snd.Next(time.Second); s != sound.NoInternet {
		t.Fatalf("got %q, want nointernet", s)
	}
	e.ag.CheckSession(context.Background()) // only once
	if s := e.snd.Next(50 * time.Millisecond); s != "" {
		t.Fatalf("sound repeated: %q", s)
	}
	// card without session → error sound
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})
	r := e.card("1111")
	if r.Result != ResultError || r.Reason != ReasonNoSession {
		t.Fatalf("got %+v", r)
	}
	if s := e.snd.Next(time.Second); s != sound.Error {
		t.Fatalf("got %q, want error", s)
	}
}

func TestUnknownCard(t *testing.T) {
	e := newEnv(t)
	e.login()
	expect(t, e.card("0012345678"), ResultUnknown)
	if s := e.snd.Next(time.Second); s != sound.Unknown {
		t.Fatalf("got %q", s)
	}
	if ls := e.ag.LastSeenCard(); ls.ID != "0012345678" {
		t.Fatalf("last seen = %+v", ls)
	}
}

func TestPlayToggleAndLock(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})

	expect(t, e.card("1111"), ResultPlaying)
	if e.mock.Context() != album {
		t.Fatalf("context = %q", e.mock.Context())
	}
	// same card within the lock time: ignored
	e.advance(time.Second)
	expect(t, e.card("1111"), ResultIgnored)
	// after the lock: pause, then resume
	e.advance(2 * time.Second)
	expect(t, e.card("1111"), ResultPaused)
	if !e.mock.Paused() {
		t.Fatal("mock not paused")
	}
	e.advance(3 * time.Second)
	expect(t, e.card("1111"), ResultResumed)
	if e.mock.Paused() {
		t.Fatal("mock still paused")
	}
}

func TestOtherCardStartsNewContentWithShuffleRepeat(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})
	e.put(store.Card{ID: "2222", Kind: store.KindContent, URI: "spotify:playlist:P", Shuffle: true, Repeat: true})
	expect(t, e.card("1111"), ResultPlaying)
	expect(t, e.card("2222"), ResultPlaying)
	if e.mock.Context() != "spotify:playlist:P" {
		t.Fatalf("context = %q", e.mock.Context())
	}
	sh, _ := e.mock.LastCall("/player/shuffle_context")
	rp, _ := e.mock.LastCall("/player/repeat_context")
	if sh.Body["shuffle_context"] != true || rp.Body["repeat_context"] != true {
		t.Fatalf("shuffle %v repeat %v", sh.Body, rp.Body)
	}
	// shuffle must be set before play
	calls := e.mock.Calls()
	last := calls[len(calls)-1]
	if last.Path != "/player/play" {
		t.Fatalf("last call = %s, want play", last.Path)
	}
}

func TestResume(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album, Resume: true})
	e.put(store.Card{ID: "2222", Kind: store.KindContent, URI: "spotify:album:B"})

	expect(t, e.card("1111"), ResultPlaying)
	e.mock.SetPosition("spotify:track:T4", 94000)
	// switching cards stores the position of the resume card
	expect(t, e.card("2222"), ResultPlaying)
	r, ok := e.st.Resume("1111")
	if !ok || r.TrackURI != "spotify:track:T4" || r.PositionMs != 94000 {
		t.Fatalf("resume = %+v %v", r, ok)
	}
	// back to the first card: continues there
	expect(t, e.card("1111"), ResultPlaying)
	c, _ := e.mock.LastCall("/player/play")
	if c.Body["skip_to_uri"] != "spotify:track:T4" || c.Body["position"] != float64(94000) {
		t.Fatalf("play body = %v", c.Body)
	}
	// end of album → next time from the start
	e.event("stopped", `{}`)
	e.advance(5 * time.Second)
	expect(t, e.card("2222"), ResultPlaying)
	expect(t, e.card("1111"), ResultPlaying)
	c, _ = e.mock.LastCall("/player/play")
	if _, has := c.Body["skip_to_uri"]; has {
		t.Fatalf("expected fresh start, got %v", c.Body)
	}
}

func TestResumeNotStoredForCardsWithoutResume(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})
	e.put(store.Card{ID: "2222", Kind: store.KindContent, URI: "spotify:album:B"})
	e.card("1111")
	e.mock.SetPosition("spotify:track:T4", 94000)
	e.card("2222")
	if _, ok := e.st.Resume("1111"); ok {
		t.Fatal("resume stored for card without resume")
	}
}

func TestVolumeCommandsAreCapped(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "9001", Kind: store.KindCommand, Command: "vol_up"})
	e.put(store.Card{ID: "9002", Kind: store.KindCommand, Command: "vol_down"})
	e.put(store.Card{ID: "9003", Kind: store.KindCommand, Command: "vol_set", Arg: 80})

	expect(t, e.card("9001"), ResultCommand)
	if v := e.mock.Volume(); v != 20 {
		t.Fatalf("after vol_up = %d, want 20", v)
	}
	e.advance(3 * time.Second)
	expect(t, e.card("9002"), ResultCommand)
	if v := e.mock.Volume(); v != 15 {
		t.Fatalf("after vol_down = %d, want 15", v)
	}
	e.advance(3 * time.Second)
	expect(t, e.card("9003"), ResultCommand)
	if v := e.mock.Volume(); v != 50 {
		t.Fatalf("vol_set 80 = %d, want capped 50", v)
	}
	// API path is capped too
	e.ag.Command(context.Background(), "vol_set", 100)
	if v := e.mock.Volume(); v != 50 {
		t.Fatalf("api vol_set = %d", v)
	}
}

func TestExternalVolumeIsPulledBack(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.event("volume", `{"value": 90}`)
	if v := e.mock.Volume(); v != 50 {
		t.Fatalf("volume = %d, want 50", v)
	}
	e.event("volume", `{"value": 12}`)
	if v := e.ag.State().Volume; v != 12 {
		t.Fatalf("state volume = %d", v)
	}
}

func TestCommandCards(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})
	e.put(store.Card{ID: "9010", Kind: store.KindCommand, Command: "stop"})
	e.put(store.Card{ID: "9011", Kind: store.KindCommand, Command: "next"})
	e.put(store.Card{ID: "9012", Kind: store.KindCommand, Command: "prev"})
	e.put(store.Card{ID: "9013", Kind: store.KindCommand, Command: "shuffle_toggle"})
	e.card("1111")
	for _, id := range []string{"9011", "9012", "9013", "9010"} {
		e.advance(3 * time.Second)
		expect(t, e.card(id), ResultCommand)
	}
	for _, p := range []string{"/player/next", "/player/prev", "/player/pause"} {
		if _, ok := e.mock.LastCall(p); !ok {
			t.Fatalf("missing call %s", p)
		}
	}
	sh, _ := e.mock.LastCall("/player/shuffle_context")
	if sh.Body["shuffle_context"] != true {
		t.Fatalf("shuffle toggle body = %v", sh.Body)
	}
	// stop is a pause: the content card resumes
	e.advance(3 * time.Second)
	expect(t, e.card("1111"), ResultResumed)
}

func TestRandomCard(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})
	e.put(store.Card{ID: "2222", Kind: store.KindContent, URI: "spotify:album:B"})
	e.put(store.Card{ID: "9020", Kind: store.KindCommand, Command: "random_card"})
	e.card("1111")
	expect(t, e.card("9020"), ResultPlaying)
	if e.mock.Context() != "spotify:album:B" {
		t.Fatalf("random picked %q, want the other album", e.mock.Context())
	}
}

func TestPlaybackErrorBurstStopsAndMarksCard(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})
	e.card("1111")
	e.event("playback_error", `{"uri":"spotify:track:x"}`)
	e.advance(time.Second)
	e.event("playback_error", `{"uri":"spotify:track:y"}`)
	if s := e.snd.Next(50 * time.Millisecond); s != "" {
		t.Fatalf("sound too early: %q", s)
	}
	e.advance(time.Second)
	e.event("playback_error", `{"uri":"spotify:track:z"}`)
	if s := e.snd.Next(time.Second); s != sound.Error {
		t.Fatalf("got %q, want error", s)
	}
	if !e.mock.Paused() {
		t.Fatal("not paused after error burst")
	}
	if c, _ := e.st.Card("1111"); !c.Broken {
		t.Fatal("card not marked broken")
	}
	// successful playback clears the mark
	e.event("playing", `{}`)
	if c, _ := e.st.Card("1111"); c.Broken {
		t.Fatal("broken mark not cleared")
	}
}

func TestSpreadOutErrorsDoNotTrigger(t *testing.T) {
	e := newEnv(t)
	e.login()
	for i := 0; i < 5; i++ {
		e.event("playback_error", `{}`)
		e.advance(20 * time.Second)
	}
	if s := e.snd.Next(50 * time.Millisecond); s != "" {
		t.Fatalf("unexpected sound %q", s)
	}
}

func TestFailedPlay(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})
	e.mock.SetFailPlay(true)
	r := e.card("1111")
	if r.Result != ResultError || r.Reason != ReasonUnavailable {
		t.Fatalf("got %+v", r)
	}
	if s := e.snd.Next(time.Second); s != sound.Error {
		t.Fatalf("got %q", s)
	}
}

func TestIdleShutdown(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.advance(14 * time.Minute)
	e.ag.Tick(context.Background())
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})
	e.card("1111") // activity, playing
	e.advance(30 * time.Minute)
	e.ag.Tick(context.Background()) // playing: no shutdown
	e.event("paused", `{}`)
	e.advance(14 * time.Minute)
	e.ag.Tick(context.Background())
	time.Sleep(20 * time.Millisecond)
	if n := e.shut.Load(); n != 0 {
		t.Fatalf("shutdown too early (%d)", n)
	}
	e.advance(2 * time.Minute)
	e.ag.Tick(context.Background())
	e.ag.Tick(context.Background())
	time.Sleep(20 * time.Millisecond)
	if n := e.shut.Load(); n != 1 {
		t.Fatalf("shutdown calls = %d, want 1", n)
	}
}

func TestIdleShutdownDisabled(t *testing.T) {
	e := newEnv(t)
	s := e.st.Settings()
	s.IdleShutdownMinutes = 0
	if err := e.st.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	e.advance(10 * time.Hour)
	e.ag.Tick(context.Background())
	time.Sleep(20 * time.Millisecond)
	if e.shut.Load() != 0 {
		t.Fatal("shutdown although disabled")
	}
}

func TestPeriodicResumeSave(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album, Resume: true})
	e.card("1111")
	e.mock.SetPosition("spotify:track:T2", 30000)
	e.advance(61 * time.Second)
	e.ag.Tick(context.Background())
	if r, ok := e.st.Resume("1111"); !ok || r.PositionMs != 30000 {
		t.Fatalf("resume = %+v %v", r, ok)
	}
}

func TestEventsStreamEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.login()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan librespot.Event, 8)
	go librespot.New(e.mock.URL).Events(ctx, events, nil)
	deadline := time.Now().Add(2 * time.Second)
	for e.mock.Subscribers() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	e.mock.Emit("volume", map[string]any{"value": 77})
	select {
	case ev := <-events:
		if ev.Type != "volume" || *ev.Decode().Value != 77 {
			t.Fatalf("event = %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no event received")
	}
}

func TestTeachThenPlayImmediately(t *testing.T) {
	e := newEnv(t)
	e.login()
	expect(t, e.card("4444"), ResultUnknown)
	expect(t, e.card("4444"), ResultIgnored) // reader bounce: no second sound
	e.put(store.Card{ID: "4444", Kind: store.KindContent, URI: album})
	expect(t, e.card("4444"), ResultPlaying)
}

func TestRestartWhilePlayingStaysQuiet(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1", Kind: store.KindContent, URI: album})
	expect(t, e.card("1"), ResultPlaying)
	e.ag.Command(context.Background(), "vol_set", 33)

	// the agent restarts (update) while go-librespot keeps playing
	snd := sound.NewRecorder()
	ag2 := New(e.st, librespot.New(e.mock.URL), snd, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	ag2.CheckSession(context.Background())
	if !ag2.State().LoggedIn {
		t.Fatal("not logged in")
	}
	if s := snd.Next(100 * time.Millisecond); s != "" {
		t.Fatalf("sound %q while music plays", s)
	}
	if v := e.mock.Volume(); v != 33 {
		t.Fatalf("volume changed to %d", v)
	}
}

func TestRestartAdoptsPlaybackSoSameCardPauses(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.put(store.Card{ID: "1", Kind: store.KindContent, URI: album})
	expect(t, e.card("1"), ResultPlaying)
	e.mock.SetPosition("spotify:track:3", 42000) // somewhere in track 3

	// agent restarts (update) while go-librespot keeps playing
	ag2 := New(e.st, librespot.New(e.mock.URL), sound.NewRecorder(), slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	ag2.CheckSession(context.Background())
	ag2.Connected(context.Background())
	if st := ag2.State(); st.ActiveCard != "1" || st.ActiveURI != album {
		t.Fatalf("not adopted: %+v", st)
	}
	e.mock.ResetCalls()
	if r := ag2.HandleCard(context.Background(), "1"); r.Result != ResultPaused {
		t.Fatalf("same card after restart: %+v, want paused", r)
	}
	if _, ok := e.mock.LastCall("/player/play"); ok {
		t.Fatal("playback restarted from the beginning")
	}
}

func TestPlayPause(t *testing.T) {
	e := newEnv(t)
	e.login()
	ctx := context.Background()
	// nothing played yet
	if r := e.ag.Command(ctx, "play_pause", 0); r.Result != ResultError || r.Reason != ReasonInvalid {
		t.Fatalf("play_pause before any card: %+v", r)
	}
	e.put(store.Card{ID: "1111", Kind: store.KindContent, URI: album})
	expect(t, e.card("1111"), ResultPlaying)
	expect(t, e.ag.Command(ctx, "play_pause", 0), ResultCommand)
	if s := e.ag.State(); s.Playing || !s.Paused {
		t.Fatalf("after first play_pause: %+v", s)
	}
	expect(t, e.ag.Command(ctx, "play_pause", 0), ResultCommand)
	if s := e.ag.State(); !s.Playing {
		t.Fatalf("after second play_pause: %+v", s)
	}
	if _, ok := e.mock.LastCall("/player/resume"); !ok {
		t.Fatal("no resume call")
	}
	// the album finished: play_pause starts the card again
	e.event("stopped", `{}`)
	expect(t, e.ag.Command(ctx, "play_pause", 0), ResultPlaying)
}

func TestButtonsLearnDefaultsThenStored(t *testing.T) {
	e := newEnv(t)
	e.ag.ButtonDefaults = map[uint16]string{115: "vol_up"}
	if c := e.ag.Button(115); c != "vol_up" {
		t.Fatalf("first press = %q", c)
	}
	if c := e.ag.Button(59); c != "" { // unknown key: stored without a command
		t.Fatalf("unknown key = %q", c)
	}
	if lb := e.ag.State().LastButton; lb.Code != 59 || !lb.At.Equal(e.clock) {
		t.Fatalf("last button = %+v", lb)
	}
	if got := e.st.Buttons(); len(got) != 2 || got[0] != (store.Button{Code: 59}) || got[1] != (store.Button{Code: 115, Command: "vol_up"}) {
		t.Fatalf("stored = %v", got)
	}
	// changed in the web UI: the stored command wins over the default
	e.st.PutButton(store.Button{Code: 115, Command: "next"})
	if c := e.ag.Button(115); c != "next" {
		t.Fatalf("after change = %q", c)
	}
}
