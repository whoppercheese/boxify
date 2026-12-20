package network

import (
	"context"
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

	mu     sync.Mutex
	active bool
	busy   bool
	ready  bool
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

func (s *Setup) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

func (s *Setup) start(ctx context.Context) {
	if err := s.M.StartHotspot(ctx, s.SSID, s.Password); err != nil {
		s.log().Error("starting setup hotspot failed", "err", err)
		return
	}
	s.mu.Lock()
	s.active = true
	s.mu.Unlock()
	s.log().Info("no WLAN – setup hotspot open", "ssid", s.SSID, "address", HotspotAddr)
	if s.OnStart != nil {
		s.OnStart()
	}
}

// Run watches the connection until ctx is done.
func (s *Setup) Run(ctx context.Context) {
	interval := s.Interval
	if interval == 0 {
		interval = 5 * time.Second
	}
	lostSince := time.Now() // count from boot
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
		s.mu.Lock()
		skip := s.active || s.busy
		s.mu.Unlock()
		if skip {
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
			s.start(ctx)
		}
	}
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
	s.start(ctx)
	return false
}
