package network

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Setup opens the setup hotspot when the box has no WLAN connection for
// Grace, and closes it again once a network was added and connects.
type Setup struct {
	M        *Manager
	SSID     string
	Password string
	Grace    time.Duration
	// OnStart is called when the hotspot opens (e.g. play a sound).
	OnStart func()
	Log     *slog.Logger
	// Poll interval (tests use a short one).
	Interval time.Duration
	// While the hotspot is open and nobody uses the setup page, close it
	// every RetryEvery and try the saved networks for RetryTimeout (e.g. the
	// router at home was only restarting). Defaults 3 min / 45 s.
	RetryEvery   time.Duration
	RetryTimeout time.Duration
	// Wait between scans when none found a network before the hotspot
	// opens (default 4 s).
	ScanWait time.Duration

	mu       sync.Mutex
	active   bool
	busy     bool
	ready    bool
	openedAt time.Time
	lastUse  time.Time
	seen     []Visible // networks found before the hotspot opened
}

// Touch marks the setup page as in use; automatic retries wait meanwhile.
func (s *Setup) Touch() {
	s.mu.Lock()
	s.lastUse = time.Now()
	s.mu.Unlock()
}

// Ready reports whether NetworkManager was found and setup is running.
func (s *Setup) Ready() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ready
}

// Start waits until NetworkManager answers (it may start after the agent),
// then runs the setup watcher. Gives up after wait.
func (s *Setup) Start(ctx context.Context, wait time.Duration) {
	deadline := time.Now().Add(wait)
	for !s.M.Available(ctx) {
		if time.Now().After(deadline) {
			s.log().Info("NetworkManager not available, WLAN management off")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	if on, err := s.M.EnableRadio(ctx); err != nil {
		s.log().Warn("checking WLAN radio failed", "err", err)
	} else if on {
		s.log().Info("WLAN radio was off, switched on")
	}
	s.mu.Lock()
	s.ready = true
	s.mu.Unlock()
	s.log().Info("WLAN management on", "interface", s.M.Interface)
	s.Run(ctx)
}

// Active reports whether the setup hotspot is open.
func (s *Setup) Active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

func (s *Setup) scanWait() time.Duration {
	if s.ScanWait > 0 {
		return s.ScanWait
	}
	return 4 * time.Second
}

func (s *Setup) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

func (s *Setup) start(ctx context.Context, announce bool) bool {
	// While the hotspot is open the WLAN chip is an access point and finds
	// no other networks, so look around once before opening it.
	// Right after start the scan list can still be empty (radio just
	// switched on): ask for a fresh scan and try again a few times.
	var list []Visible
	for try := 0; try < 4; try++ {
		if l, err := s.M.Scan(ctx); err == nil && len(l) > 0 {
			list = l
			break
		}
		s.M.Run(ctx, "nmcli", "device", "wifi", "rescan", "ifname", s.M.Interface)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(s.scanWait()):
		}
	}
	s.log().Info("networks in range before opening the setup hotspot", "count", len(list))
	if len(list) > 0 {
		s.mu.Lock()
		s.seen = list
		s.mu.Unlock()
	}
	if err := s.M.StartHotspot(ctx, s.SSID, s.Password); err != nil {
		s.log().Error("starting setup hotspot failed", "err", err)
		return false
	}
	s.mu.Lock()
	s.active = true
	s.openedAt = time.Now()
	s.mu.Unlock()
	s.log().Info("setup hotspot open", "ssid", s.SSID, "address", HotspotAddr)
	if announce && s.OnStart != nil {
		s.OnStart()
	}
	return true
}

// Seen returns the networks found right before the hotspot opened.
func (s *Setup) Seen() []Visible {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Visible{}, s.seen...)
}

// Run watches the connection until ctx is done.
func (s *Setup) Run(ctx context.Context) {
	interval := s.Interval
	if interval == 0 {
		interval = 5 * time.Second
	}
	retryEvery, retryTimeout := s.RetryEvery, s.RetryTimeout
	if retryEvery == 0 {
		retryEvery = 3 * time.Minute
	}
	if retryTimeout == 0 {
		retryTimeout = 45 * time.Second
	}
	lostSince := time.Now() // count from boot
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
		s.mu.Lock()
		active, busy := s.active, s.busy
		due := active && !busy && time.Since(s.openedAt) >= retryEvery && time.Since(s.lastUse) >= retryEvery
		s.mu.Unlock()
		if due {
			s.log().Info("setup hotspot idle, trying saved networks")
			if s.Retry(ctx, retryTimeout) {
				lostSince = time.Now()
			}
			continue
		}
		if active || busy {
			continue
		}
		st, err := s.M.Status(ctx)
		if err != nil {
			continue
		}
		if st.State == "connected" {
			lostSince = time.Now()
			continue
		}
		if time.Since(lostSince) >= s.Grace {
			s.start(ctx, true)
		}
	}
}

// Open opens the setup hotspot on request (web UI), even with a working
// WLAN. The box goes back to its saved networks when the setup page is not
// used for RetryEvery.
func (s *Setup) Open(ctx context.Context) error {
	s.mu.Lock()
	if s.active || s.busy {
		s.mu.Unlock()
		return nil
	}
	s.busy = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.busy = false
		s.mu.Unlock()
	}()
	if !s.start(ctx, true) {
		return errors.New("could not open the setup WLAN")
	}
	return nil
}

// Retry closes the hotspot and tries the saved networks; if none connects
// within timeout, the hotspot opens again. Returns whether a network connected.
func (s *Setup) Retry(ctx context.Context, timeout time.Duration) bool {
	s.mu.Lock()
	if !s.active || s.busy {
		s.mu.Unlock()
		return false
	}
	s.busy = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.busy = false
		s.mu.Unlock()
	}()

	if err := s.M.StopHotspot(ctx); err != nil {
		s.log().Warn("stopping hotspot failed", "err", err)
	}
	s.mu.Lock()
	s.active = false
	s.mu.Unlock()
	if s.M.WaitConnected(ctx, timeout) {
		s.log().Info("WLAN connected, setup finished")
		return true
	}
	s.log().Warn("no saved WLAN connected, reopening setup hotspot")
	s.start(ctx, false)
	return false
}
