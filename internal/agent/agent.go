// Package agent contains the box logic: what happens when a card is put on
// the box, volume limits, resume positions, error handling and idle shutdown.
package agent

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/whoppercheese/boxify/internal/librespot"
	"github.com/whoppercheese/boxify/internal/sound"
	"github.com/whoppercheese/boxify/internal/store"
)

// Librespot is the part of the go-librespot client the agent uses.
type Librespot interface {
	Status(ctx context.Context) (librespot.Status, error)
	Play(ctx context.Context, r librespot.PlayRequest) error
	Pause(ctx context.Context) error
	Resume(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	SetVolume(ctx context.Context, v int) error
	ShuffleContext(ctx context.Context, on bool) error
	RepeatContext(ctx context.Context, on bool) error
}

// Results of HandleCard / Command.
const (
	ResultPlaying = "playing"
	ResultPaused  = "paused"
	ResultResumed = "resumed"
	ResultCommand = "command"
	ResultUnknown = "unknown"
	ResultIgnored = "ignored"
	ResultError   = "error"
)

// Error reasons.
const (
	ReasonNoSession   = "no_session"  // not logged in to Spotify / no internet
	ReasonUnavailable = "unavailable" // Spotify refused to play the content
	ReasonPlayback    = "playback"    // repeated playback errors
	ReasonInvalid     = "invalid"     // bad command argument
)

type Result struct {
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
	CardID string `json:"card_id,omitempty"`
}

const (
	errorBurstCount  = 3
	errorBurstWindow = 30 * time.Second
	resumeSaveEvery  = 60 * time.Second
	noSessionSound   = 60 * time.Second
	// While there is no Spotify session, ask go-librespot often: at boot the
	// ready sound should come right after the login (it is a local request).
	sessionPollWaiting = 250 * time.Millisecond
	sessionPollReady   = 30 * time.Second
)

type Agent struct {
	st       *store.Store
	lr       Librespot
	snd      sound.Player
	log      *slog.Logger
	shutdown func()

	// Now is the clock (replaceable in tests).
	Now func() time.Time
	// ButtonDefaults: key code → command for buttons the box has not seen
	// yet (set before Run).
	ButtonDefaults map[uint16]string

	mu            sync.Mutex
	loggedIn      bool
	startedAt     time.Time
	warnedSession bool
	activeCard    string
	activeURI     string
	playing       bool
	paused        bool
	stopped       bool
	volume        int
	trackURI      string
	trackName     string
	lastSwipeCard string
	lastSwipeAt   time.Time
	lastActivity  time.Time
	lastResumeAt  time.Time
	lastSeen      LastSeen
	lastButton    LastButton
	errTimes      []time.Time
	shutdownDone  bool
}

// LastButton is the button pressed last (for assigning it in the web UI).
type LastButton struct {
	Code uint16    `json:"code,omitempty"`
	At   time.Time `json:"at,omitzero"`
}

type LastSeen struct {
	ID string    `json:"id,omitempty"`
	At time.Time `json:"at,omitempty"`
}

func New(st *store.Store, lr Librespot, snd sound.Player, log *slog.Logger, shutdown func()) *Agent {
	if log == nil {
		log = slog.Default()
	}
	a := &Agent{st: st, lr: lr, snd: snd, log: log, shutdown: shutdown, Now: time.Now, stopped: true}
	a.startedAt = a.Now()
	a.lastActivity = a.startedAt
	return a
}

func callCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 5*time.Second)
}

func (a *Agent) playSound(name string) {
	if a.st.Settings().SoundsEnabled {
		a.snd.Play(name)
	}
}

// ---------------------------------------------------------------- cards

// HandleCard is called for every card put on the box.
func (a *Agent) HandleCard(ctx context.Context, id string) Result {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.Now()
	a.lastActivity = now
	set := a.st.Settings()

	lock := time.Duration(set.SecondSwipeLockSeconds) * time.Second
	card, ok := a.st.Card(id)
	if !ok {
		// Unknown cards don't take part in the swipe lock (a card taught a
		// moment ago must play right away), only the sound is debounced.
		if id == a.lastSeen.ID && now.Sub(a.lastSeen.At) < lock {
			return Result{Result: ResultIgnored, CardID: id}
		}
		a.lastSeen = LastSeen{ID: id, At: now}
		a.log.Info("unknown card", "card", id)
		a.playSound(sound.Unknown)
		return Result{Result: ResultUnknown, CardID: id}
	}
	if id == a.lastSwipeCard && now.Sub(a.lastSwipeAt) < lock {
		return Result{Result: ResultIgnored, CardID: id}
	}
	a.lastSwipeCard, a.lastSwipeAt = id, now
	if set.ClickSound {
		a.playSound(sound.Click)
	}
	if card.Kind == store.KindCommand {
		r := a.commandLocked(ctx, card.Command, card.Arg)
		r.CardID = id
		return r
	}

	if !a.loggedIn {
		a.playSound(sound.Error)
		return Result{Result: ResultError, Reason: ReasonNoSession, CardID: id}
	}

	// Same content again: toggle pause/resume.
	if a.activeURI == card.URI && !a.stopped {
		c, cancel := callCtx(ctx)
		defer cancel()
		if a.playing {
			if err := a.lr.Pause(c); err != nil {
				return a.failLocked(id, err)
			}
			a.playing, a.paused = false, true
			a.saveResumeLocked(ctx)
			return Result{Result: ResultPaused, CardID: id}
		}
		if err := a.lr.Resume(c); err != nil {
			return a.failLocked(id, err)
		}
		a.playing, a.paused = true, false
		return Result{Result: ResultResumed, CardID: id}
	}
	return a.startLocked(ctx, card)
}

func (a *Agent) startLocked(ctx context.Context, card store.Card) Result {
	// Remember where the previous card was.
	if a.activeCard != "" && a.activeCard != card.ID {
		a.saveResumeLocked(ctx)
	}
	c, cancel := callCtx(ctx)
	defer cancel()
	if err := a.lr.ShuffleContext(c, card.Shuffle); err != nil {
		a.log.Warn("set shuffle failed", "err", err)
	}
	if err := a.lr.RepeatContext(c, card.Repeat); err != nil {
		a.log.Warn("set repeat failed", "err", err)
	}
	req := librespot.PlayRequest{URI: card.URI}
	if card.Resume && !card.Shuffle {
		if r, ok := a.st.Resume(card.ID); ok {
			req.SkipToURI, req.Position = r.TrackURI, r.PositionMs
		}
	}
	if err := a.lr.Play(c, req); err != nil {
		return a.failLocked(card.ID, err)
	}
	a.log.Info("playing card", "card", card.ID, "uri", card.URI, "resume_track", req.SkipToURI, "resume_ms", req.Position)
	a.activeCard, a.activeURI = card.ID, card.URI
	a.playing, a.paused, a.stopped = true, false, false
	a.errTimes = nil
	a.lastResumeAt = a.Now()
	return Result{Result: ResultPlaying, CardID: card.ID}
}

func (a *Agent) failLocked(cardID string, err error) Result {
	reason := ReasonUnavailable
	if errors.Is(err, librespot.ErrNoSession) {
		reason = ReasonNoSession
		a.loggedIn = false
	}
	a.log.Warn("card failed", "card", cardID, "reason", reason, "err", err)
	a.playSound(sound.Error)
	return Result{Result: ResultError, Reason: reason, CardID: cardID}
}

// ---------------------------------------------------------------- commands

// Button is called for every button press and returns the command to run
// ("" = none). A button pressed for the first time is stored with its
// default command, so it shows up in the web UI and can be changed there.
func (a *Agent) Button(code uint16) string {
	a.mu.Lock()
	a.lastButton = LastButton{Code: code, At: a.Now()}
	a.mu.Unlock()
	if b, ok := a.st.Button(code); ok {
		return b.Command
	}
	b := store.Button{Code: code, Command: a.ButtonDefaults[code]}
	if err := a.st.PutButton(b); err != nil {
		a.log.Warn("store button", "code", code, "err", err)
	}
	a.log.Info("new button", "code", code, "command", b.Command)
	return b.Command
}

// Command runs a player command (from a command card or the API).
func (a *Agent) Command(ctx context.Context, cmd string, arg int) Result {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lastActivity = a.Now()
	return a.commandLocked(ctx, cmd, arg)
}

func (a *Agent) commandLocked(ctx context.Context, cmd string, arg int) Result {
	set := a.st.Settings()
	c, cancel := callCtx(ctx)
	defer cancel()
	var err error
	switch cmd {
	case "stop", "pause":
		err = a.lr.Pause(c)
		if err == nil {
			a.playing, a.paused = false, true
			a.saveResumeLocked(ctx)
		}
	case "resume":
		err = a.lr.Resume(c)
		if err == nil {
			a.playing, a.paused = true, false
		}
	case "play_pause":
		switch {
		case a.playing:
			return a.commandLocked(ctx, "pause", 0)
		case a.paused:
			return a.commandLocked(ctx, "resume", 0)
		}
		// stopped (finished, or after a playback error): start the last card again
		card, ok := a.st.Card(a.activeCard)
		if !ok || card.Kind != store.KindContent {
			return Result{Result: ResultError, Reason: ReasonInvalid}
		}
		return a.startLocked(ctx, card)
	case "next":
		err = a.lr.Next(c)
	case "prev":
		err = a.lr.Prev(c)
	case "vol_up":
		err = a.setVolumeLocked(c, a.volume+set.VolumeStep)
	case "vol_down":
		err = a.setVolumeLocked(c, a.volume-set.VolumeStep)
	case "vol_set":
		if arg < 0 || arg > 100 {
			return Result{Result: ResultError, Reason: ReasonInvalid}
		}
		err = a.setVolumeLocked(c, arg)
	case "shuffle_toggle":
		var st librespot.Status
		if st, err = a.lr.Status(c); err == nil {
			err = a.lr.ShuffleContext(c, !st.ShuffleCtx)
		}
	case "random_card":
		var cands []store.Card
		for _, card := range a.st.Cards() {
			if card.Kind == store.KindContent && card.URI != a.activeURI && !card.Broken {
				cands = append(cands, card)
			}
		}
		if len(cands) == 0 {
			return Result{Result: ResultError, Reason: ReasonInvalid}
		}
		return a.startLocked(ctx, cands[rand.IntN(len(cands))])
	default:
		return Result{Result: ResultError, Reason: ReasonInvalid}
	}
	if err != nil {
		a.log.Warn("command failed", "command", cmd, "err", err)
		if errors.Is(err, librespot.ErrNoSession) {
			a.loggedIn = false
		}
		return Result{Result: ResultError, Reason: ReasonUnavailable}
	}
	return Result{Result: ResultCommand}
}

// setVolumeLocked clamps v to 0..max_volume and applies it.
func (a *Agent) setVolumeLocked(ctx context.Context, v int) error {
	max := a.st.Settings().MaxVolume
	if v > max {
		v = max
	}
	if v < 0 {
		v = 0
	}
	if err := a.lr.SetVolume(ctx, v); err != nil {
		return err
	}
	a.volume = v
	return nil
}

// ---------------------------------------------------------------- resume

func (a *Agent) saveResumeLocked(ctx context.Context) {
	if a.activeCard == "" || a.stopped {
		return // nothing playing, or the album/playlist finished (start over next time)
	}
	card, ok := a.st.Card(a.activeCard)
	if !ok || !card.Resume || card.Shuffle {
		return
	}
	c, cancel := callCtx(ctx)
	defer cancel()
	st, err := a.lr.Status(c)
	if err != nil || st.Stopped || st.Track == nil || st.Track.URI == "" {
		return
	}
	if st.ContextURI != nil && *st.ContextURI != "" && *st.ContextURI != card.URI {
		return // something else is playing (e.g. started from the Spotify app)
	}
	r := store.ResumePosition{TrackURI: st.Track.URI, PositionMs: st.Track.Position, SavedAt: a.Now()}
	if err := a.st.SetResume(card.ID, r); err != nil {
		a.log.Warn("saving resume position failed", "err", err)
	}
	a.lastResumeAt = a.Now()
}

// ---------------------------------------------------------------- events

// HandleEvent processes one go-librespot event.
func (a *Agent) HandleEvent(ctx context.Context, ev librespot.Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d := ev.Decode()
	now := a.Now()
	switch ev.Type {
	case "playing":
		a.playing, a.paused, a.stopped = true, false, false
		a.lastActivity = now
		if d.URI != "" {
			a.trackURI = d.URI
		}
		if a.activeCard != "" && len(a.errTimes) == 0 {
			_ = a.st.MarkBroken(a.activeCard, false)
		}
	case "paused":
		a.playing, a.paused = false, true
	case "metadata":
		a.trackURI, a.trackName = d.URI, d.Name
	case "stopped", "inactive":
		// End of the album/playlist or the session moved to another device.
		if ev.Type == "stopped" && a.activeCard != "" && a.playing {
			_ = a.st.SetResume(a.activeCard, store.ResumePosition{SavedAt: now}) // start over next time
		}
		a.playing, a.paused, a.stopped = false, false, true
		a.lastActivity = now
	case "volume":
		if d.Value == nil {
			return
		}
		a.volume = *d.Value
		if max := a.st.Settings().MaxVolume; a.volume > max {
			// Changed from outside (e.g. the Spotify app): pull it back.
			c, cancel := callCtx(ctx)
			defer cancel()
			if err := a.setVolumeLocked(c, max); err != nil {
				a.log.Warn("enforcing max volume failed", "err", err)
			} else {
				a.log.Info("volume above limit, reset", "was", *d.Value, "max", max)
			}
		}
	case "playback_error":
		a.errTimes = append(a.errTimes, now)
		kept := a.errTimes[:0]
		for _, t := range a.errTimes {
			if now.Sub(t) <= errorBurstWindow {
				kept = append(kept, t)
			}
		}
		a.errTimes = kept
		a.log.Warn("playback error", "track", d.URI, "recent_errors", len(a.errTimes))
		if len(a.errTimes) >= errorBurstCount {
			// Don't keep skipping through a broken album: stop and tell.
			c, cancel := callCtx(ctx)
			defer cancel()
			_ = a.lr.Pause(c)
			a.playing, a.paused = false, true
			if a.activeCard != "" {
				_ = a.st.MarkBroken(a.activeCard, true)
			}
			a.errTimes = nil
			a.playSound(sound.Error)
		}
	}
}

// Connected is called after the event stream (re)connected: resync state.
func (a *Agent) Connected(ctx context.Context) {
	c, cancel := callCtx(ctx)
	defer cancel()
	st, err := a.lr.Status(c)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		return
	}
	a.volume = st.Volume
	a.stopped = st.Stopped
	a.paused = st.Paused
	a.playing = !st.Stopped && !st.Paused
	a.adoptLocked(st)
}

// adoptLocked takes over what go-librespot is playing, e.g. after the agent
// was restarted by an update while a playlist was playing or paused. Without
// it the agent doesn't know the active card, and putting that card on again
// starts it from the beginning instead of pausing.
func (a *Agent) adoptLocked(st librespot.Status) {
	if st.Stopped || st.ContextURI == nil || *st.ContextURI == "" || *st.ContextURI == a.activeURI {
		return
	}
	a.activeURI, a.activeCard = *st.ContextURI, ""
	for _, c := range a.st.Cards() {
		if c.Kind == store.KindContent && c.URI == a.activeURI {
			a.activeCard = c.ID
			break
		}
	}
	if st.Track != nil {
		a.trackURI = st.Track.URI
	}
	a.log.Info("taking over current playback", "uri", a.activeURI, "card", a.activeCard, "paused", st.Paused)
}

// ---------------------------------------------------------------- session & ticks

// CheckSession polls go-librespot for a Spotify session. On the first success
// it sets the startup volume and plays the ready sound.
func (a *Agent) CheckSession(ctx context.Context) {
	c, cancel := callCtx(ctx)
	defer cancel()
	st, err := a.lr.Status(c)
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.Now()
	if err != nil {
		if a.loggedIn {
			a.log.Warn("spotify session lost", "err", err)
		}
		a.loggedIn = false
		if !a.warnedSession && now.Sub(a.startedAt) >= noSessionSound {
			a.warnedSession = true
			a.playSound(sound.NoInternet)
		}
		return
	}
	if !a.loggedIn {
		a.loggedIn = true
		a.warnedSession = false
		a.volume = st.Volume
		if st.Stopped {
			if err := a.setVolumeLocked(c, a.st.Settings().StartupVolume); err != nil {
				a.log.Warn("setting startup volume failed", "err", err)
			}
		}
		a.log.Info("spotify session ready", "user", st.Username)
		if st.Stopped || st.Paused {
			a.playSound(sound.Ready)
		} // else music is playing (e.g. the agent was restarted by an update): stay quiet

	}
}

// Tick runs periodic work: resume positions while playing, idle shutdown.
func (a *Agent) Tick(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.Now()
	if a.playing {
		a.lastActivity = now
		if now.Sub(a.lastResumeAt) >= resumeSaveEvery {
			a.saveResumeLocked(ctx)
		}
		return
	}
	idle := time.Duration(a.st.Settings().IdleShutdownMinutes) * time.Minute
	if idle > 0 && !a.shutdownDone && now.Sub(a.lastActivity) >= idle {
		a.shutdownDone = true
		a.log.Info("idle, shutting down", "idle_minutes", idle.Minutes())
		if a.shutdown != nil {
			go a.shutdown()
		}
	}
}

// Run drives the agent until ctx is done: cards from the reader, events from
// go-librespot, session checks and ticks.
func (a *Agent) Run(ctx context.Context, cards <-chan string, events <-chan librespot.Event) {
	session := time.NewTicker(sessionPollWaiting)
	defer session.Stop()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	a.CheckSession(ctx)
	for {
		select {
		case <-ctx.Done():
			a.mu.Lock()
			a.saveResumeLocked(context.Background())
			a.mu.Unlock()
			return
		case id := <-cards:
			r := a.HandleCard(ctx, id)
			a.log.Info("card", "card", id, "result", r.Result, "reason", r.Reason)
		case ev := <-events:
			a.HandleEvent(ctx, ev)
		case <-session.C:
			a.CheckSession(ctx)
			a.mu.Lock()
			if a.loggedIn {
				session.Reset(sessionPollReady)
			} else {
				session.Reset(sessionPollWaiting)
			}
			a.mu.Unlock()
		case <-tick.C:
			a.Tick(ctx)
		}
	}
}

// ---------------------------------------------------------------- state

type State struct {
	LoggedIn   bool       `json:"logged_in"`
	Playing    bool       `json:"playing"`
	Paused     bool       `json:"paused"`
	Stopped    bool       `json:"stopped"`
	Volume     int        `json:"volume"`
	MaxVolume  int        `json:"max_volume"`
	ActiveCard string     `json:"active_card,omitempty"`
	ActiveURI  string     `json:"active_uri,omitempty"`
	TrackURI   string     `json:"track_uri,omitempty"`
	TrackName  string     `json:"track_name,omitempty"`
	LastSeen   LastSeen   `json:"last_seen"`
	LastButton LastButton `json:"last_button"`
	IdleSince  string     `json:"idle_since,omitempty"`
}

func (a *Agent) State() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := State{
		LoggedIn: a.loggedIn, Playing: a.playing, Paused: a.paused, Stopped: a.stopped,
		Volume: a.volume, MaxVolume: a.st.Settings().MaxVolume,
		ActiveCard: a.activeCard, ActiveURI: a.activeURI,
		TrackURI: a.trackURI, TrackName: a.trackName, LastSeen: a.lastSeen, LastButton: a.lastButton,
	}
	if !a.playing {
		s.IdleSince = a.lastActivity.Format(time.RFC3339)
	}
	return s
}

// LastSeenCard returns the last unknown card (for teaching it in the web UI).
func (a *Agent) LastSeenCard() LastSeen {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastSeen
}
