package companion

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/whoppercheese/boxify/internal/store"
)

// Client runs in the box-agent: it sends a heartbeat every Interval and a
// backup of cards and settings whenever they changed. It never blocks the
// rest of the agent; failures are only logged (once per kind) and shown in
// the web UI.
type Client struct {
	Settings func() Settings
	// Save stores the token the box gets when an admin approves it.
	Save func(Settings) error
	// Serial and Hostname are sent with a pairing request.
	Serial, Hostname, Version string
	// Discover looks for servers in the home network (mDNS) and returns
	// their addresses. Used while no address is set and search is not off.
	Discover func(ctx context.Context) []string
	// SpotifyState returns go-librespot's state (login) or nil; nil func:
	// not supported on this box.
	SpotifyState func() []byte
	// Restore applies what the server sent back after reflashing.
	Restore func(ctx context.Context, r Restore) error
	// Cards and ApplyCards: the box's cards for a sync group (nil: no sync).
	Cards      func() store.SyncState
	ApplyCards func(store.SyncState) (int, error)
	// OnName is called when the server knows the box under another name
	// (renamed on the status page); nil: the box keeps its name.
	OnName   func(ctx context.Context, name string)
	Collect  func(ctx context.Context) Heartbeat
	Backup   func() any // cards and settings (store export)
	HTTP     *http.Client
	Log      *slog.Logger
	Interval time.Duration // default 1 min
	Wake     chan struct{} // optional: send now (after settings changed)

	mu         sync.Mutex
	lastOK     time.Time
	lastErr    string
	lastBackup [32]byte
	backupOK   time.Time
	pair       *pairState
	searched   time.Time
	spotifySum [32]byte
	spotifyOK  time.Time
	spotifyDel bool // deletion on the server done (option off)
	spotifyOld bool // logged out on the box: delete the copy on the server
	restored   time.Time
	lastHB     time.Time
	syncOn     bool
	syncGroup  string
	lastSync   time.Time
}

type pairState struct {
	url, id, secret, code string
}

// Status is shown in the web UI.
type Status struct {
	Enabled      bool      `json:"enabled"`
	LastContact  time.Time `json:"last_contact,omitempty"`
	LastError    string    `json:"last_error,omitempty"`
	LastBackup   time.Time `json:"last_backup,omitempty"`
	IntervalSecs int       `json:"interval_seconds"`
	// Pairing: waiting for an admin to approve the box on the server.
	PairCode string `json:"pair_code,omitempty"`
	// Rejected: address of a server that rejected this box.
	Rejected string `json:"rejected,omitempty"`
	// Searching: no address set, looking for a server in the home network.
	Searching  bool      `json:"searching,omitempty"`
	LastSearch time.Time `json:"last_search,omitempty"`
	// Spotify login on the server.
	SpotifySupported bool      `json:"spotify_supported"`
	KeepSpotify      bool      `json:"keep_spotify"`
	SpotifyKept      time.Time `json:"spotify_kept,omitempty"`
	Restored         time.Time `json:"restored,omitempty"`
	// Cards kept in sync with the box's group on the server.
	Sync      bool      `json:"sync"`
	SyncGroup string    `json:"sync_group,omitempty"`
	LastSync  time.Time `json:"last_sync,omitempty"`
}

func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	set := c.Settings()
	st := Status{Enabled: set.Enabled(), LastContact: c.lastOK, LastError: c.lastErr,
		LastBackup: c.backupOK, IntervalSecs: int(c.interval().Seconds())}
	if set.URL != "" && set.Token == "" && c.pair != nil && c.pair.id != "" {
		st.PairCode = c.pair.code
	}
	st.Rejected = set.Rejected
	st.Searching = set.URL == "" && !set.Off && c.Discover != nil
	st.LastSearch = c.searched
	st.SpotifySupported, st.KeepSpotify, st.SpotifyKept = c.SpotifyState != nil, set.KeepSpotify, c.spotifyOK
	st.Restored = c.restored
	st.Sync, st.SyncGroup, st.LastSync = c.syncOn && set.Enabled(), c.syncGroup, c.lastSync
	return st
}

// ResetPairing starts pairing over (the user saved the settings).
func (c *Client) ResetPairing() {
	c.mu.Lock()
	c.pair, c.searched = nil, time.Time{}
	c.spotifySum, c.spotifyDel = [32]byte{}, false // send again / delete again
	c.mu.Unlock()
}

// next is the time until the next round.
func (c *Client) next() time.Duration {
	s := c.Settings()
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.pair != nil:
		return 10 * time.Second // waiting for approval: ask often
	case s.URL == "" && !s.Off && c.Discover != nil:
		return 2 * time.Minute // looking for a server
	case c.syncOn && s.Enabled():
		return time.Minute // cards in sync
	}
	return c.interval()
}

func (c *Client) interval() time.Duration {
	if c.Interval > 0 {
		return c.Interval
	}
	return time.Minute
}

// Run sends the first report after a short delay (network, Spotify login),
// then every Interval, and right away when Wake fires.
func (c *Client) Run(ctx context.Context, first time.Duration) {
	t := time.NewTimer(first)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-c.Wake:
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
		}
		c.Once(ctx)
		t.Reset(c.next())
	}
}

// Once sends a heartbeat and, if cards or settings changed, a backup.
func (c *Client) Once(ctx context.Context) {
	s := c.Settings()
	if s.URL == "" {
		if s.Off || c.Discover == nil {
			return
		}
		var found bool
		if s, found = c.discover(ctx, s); !found {
			return
		}
	}
	if s.Token == "" {
		var ok bool
		if s, ok = c.pairOnce(ctx, s); !ok {
			return
		}
	}
	if s.RestorePending {
		s = c.restore(ctx, s)
	}
	c.mu.Lock()
	due := !c.syncOn || time.Since(c.lastHB) >= c.interval()-5*time.Second
	c.mu.Unlock()
	var err error
	if due {
		hb := c.Collect(ctx)
		hb.Serial = c.Serial
		var res HeartbeatResponse
		if _, err = c.send(ctx, s, http.MethodPost, "/api/v1/heartbeat", hb, &res); err == nil {
			c.mu.Lock()
			if res.Sync != c.syncOn {
				c.log().Info("companion: cards in sync with the group", "sync", res.Sync)
			}
			c.lastHB, c.syncOn = time.Now(), res.Sync
			c.mu.Unlock()
			if res.Name != "" && res.Name != hb.Box && c.OnName != nil {
				c.OnName(ctx, res.Name)
			}
		}
	}
	if err == nil && c.Backup != nil {
		b, _ := json.Marshal(c.Backup())
		sum := sha256.Sum256(b)
		c.mu.Lock()
		changed := sum != c.lastBackup
		c.mu.Unlock()
		if changed {
			if _, err = c.send(ctx, s, http.MethodPut, "/api/v1/backup", json.RawMessage(b), nil); err == nil {
				c.mu.Lock()
				c.lastBackup, c.backupOK = sum, time.Now()
				c.mu.Unlock()
				c.log().Info("companion: backup sent", "bytes", len(b))
			}
		}
	}
	if err == nil {
		err = c.syncSpotify(ctx, s)
	}
	if err == nil {
		err = c.syncCards(ctx, s)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if c.lastErr != err.Error() {
			c.log().Info("companion not reachable", "err", err) // info: the box works without it
		}
		c.lastErr = err.Error()
		return
	}
	if c.lastErr != "" || c.lastOK.IsZero() {
		c.log().Info("companion reachable", "url", s.URL)
	}
	c.lastErr, c.lastOK = "", time.Now()
}

// restore fetches cards, settings and Spotify login after the box was
// approved as a replacement. Tried again on the next round if it fails.
func (c *Client) restore(ctx context.Context, s Settings) Settings {
	if c.Restore == nil {
		s.RestorePending = false
		return s
	}
	var r Restore
	if _, err := c.send(ctx, s, http.MethodGet, "/api/v1/restore", nil, &r); err != nil {
		c.log().Warn("companion: restore", "err", err)
		return s
	}
	if err := c.Restore(ctx, r); err != nil {
		c.log().Error("companion: restore", "err", err)
		return s
	}
	s.RestorePending = false
	if r.Spotify != nil {
		s.KeepSpotify = true // it was on for the old box
	}
	if c.Save != nil {
		if err := c.Save(s); err != nil {
			c.log().Error("companion: save", "err", err)
		}
	}
	c.mu.Lock()
	c.restored = time.Now()
	c.mu.Unlock()
	c.log().Info("companion: restored", "name", r.Name, "cards", r.Backup != nil, "spotify", r.Spotify != nil)
	return s
}

// syncSpotify sends the Spotify login when it changed (option on) or deletes
// it on the server (option off).
func (c *Client) syncSpotify(ctx context.Context, s Settings) error {
	if c.SpotifyState == nil {
		return nil
	}
	if !s.KeepSpotify {
		c.mu.Lock()
		done := c.spotifyDel
		c.mu.Unlock()
		if done {
			return nil
		}
		if _, err := c.send(ctx, s, http.MethodDelete, "/api/v1/spotify", nil, nil); err != nil {
			return err
		}
		c.mu.Lock()
		c.spotifyDel, c.spotifySum, c.spotifyOK = true, [32]byte{}, time.Time{}
		c.mu.Unlock()
		return nil
	}
	b := c.SpotifyState()
	if b == nil {
		c.mu.Lock()
		old := c.spotifyOld
		c.mu.Unlock()
		if !old {
			return nil // not logged in
		}
		if _, err := c.send(ctx, s, http.MethodDelete, "/api/v1/spotify", nil, nil); err != nil {
			return err
		}
		c.mu.Lock()
		c.spotifyOld, c.spotifySum, c.spotifyOK = false, [32]byte{}, time.Time{}
		c.mu.Unlock()
		c.log().Info("companion: spotify login deleted on the server (logged out on the box)")
		return nil
	}
	sum := sha256.Sum256(b)
	c.mu.Lock()
	same := sum == c.spotifySum
	c.mu.Unlock()
	if same {
		return nil
	}
	if _, err := c.send(ctx, s, http.MethodPut, "/api/v1/spotify", json.RawMessage(b), nil); err != nil {
		return err
	}
	c.mu.Lock()
	c.spotifySum, c.spotifyOK, c.spotifyDel = sum, time.Now(), false
	c.mu.Unlock()
	c.log().Info("companion: spotify login kept on the server")
	return nil
}

// syncCards sends the box's cards to its group and takes over the group's
// library.
func (c *Client) syncCards(ctx context.Context, s Settings) error {
	c.mu.Lock()
	on := c.syncOn
	c.mu.Unlock()
	if !on || c.Cards == nil || c.ApplyCards == nil {
		return nil
	}
	var res SyncResponse
	if _, err := c.send(ctx, s, http.MethodPost, "/api/v1/sync", c.Cards(), &res); err != nil {
		return err
	}
	c.mu.Lock()
	c.syncOn, c.syncGroup = res.Sync, res.Group
	c.mu.Unlock()
	if !res.Sync || res.Library == nil {
		return nil
	}
	n, err := c.ApplyCards(*res.Library)
	if err != nil {
		return fmt.Errorf("sync: %w", err)
	}
	if n > 0 {
		c.log().Info("companion: cards taken over from the group", "group", res.Group, "changed", n)
	}
	c.mu.Lock()
	c.lastSync = time.Now()
	c.mu.Unlock()
	return nil
}

// ErrNameTaken: another box on the server has this name.
var ErrNameTaken = errors.New("name taken")

// Rename tells the server the box's new name. Without a server (or switched
// off) there is nothing to do.
func (c *Client) Rename(ctx context.Context, name string) error {
	s := c.Settings()
	if s.URL == "" || s.Token == "" || s.Off {
		return nil
	}
	code, err := c.send(ctx, s, http.MethodPost, "/api/v1/name", map[string]string{"name": name}, nil)
	if code == http.StatusConflict {
		return ErrNameTaken
	}
	return err
}

// SpotifyLoggedOut: the box forgot its Spotify login. The copy on the
// server goes right away; a new login is kept again (if the option is on).
func (c *Client) SpotifyLoggedOut() {
	c.mu.Lock()
	c.spotifyOld, c.spotifySum, c.spotifyOK, c.spotifyDel = true, [32]byte{}, time.Time{}, false
	c.mu.Unlock()
	if c.Wake != nil {
		select {
		case c.Wake <- struct{}{}:
		default:
		}
	}
}

// discover looks for a server; found: its address is saved and pairing
// starts.
func (c *Client) discover(ctx context.Context, s Settings) (Settings, bool) {
	c.mu.Lock()
	c.searched = time.Now()
	c.mu.Unlock()
	for _, u := range c.Discover(ctx) {
		if u == s.Rejected {
			continue
		}
		s.URL, s.Token = u, ""
		if c.Save != nil {
			if err := c.Save(s); err != nil {
				c.log().Error("companion: save address", "err", err)
				return s, false
			}
		}
		c.log().Info("companion: found a server", "url", u)
		return s, true
	}
	return s, false
}

// pairOnce asks the server to add this box, or whether it was approved.
// Returns the settings with the new token once approved.
func (c *Client) pairOnce(ctx context.Context, s Settings) (Settings, bool) {
	c.mu.Lock()
	p := c.pair
	if p == nil || p.url != s.URL {
		p = &pairState{url: s.URL, secret: randHex(32), code: fmt.Sprintf("%04d", randInt(10000))}
		c.pair = p
	}
	c.mu.Unlock()

	var err error
	if p.id == "" {
		var res struct {
			ID string `json:"id"`
		}
		_, err = c.send(ctx, s, http.MethodPost, "/api/v1/pair", PairRequest{Serial: c.Serial, Hostname: c.Hostname,
			AgentVersion: c.Version, Code: p.code, SecretHash: hashToken(p.secret)}, &res)
		if err == nil {
			c.mu.Lock()
			p.id = res.ID
			c.mu.Unlock()
			c.log().Info("companion: waiting for approval on the server", "code", p.code)
		}
	} else {
		var res PairResult
		var code int
		code, err = c.send(ctx, s, http.MethodPost, "/api/v1/pair/"+p.id, map[string]string{"secret": p.secret}, &res)
		switch {
		case code == http.StatusNotFound: // expired or server restarted: ask again
			c.mu.Lock()
			p.id = ""
			c.mu.Unlock()
		case err != nil:
		case res.Status == "rejected":
			c.mu.Lock()
			c.pair = nil
			c.mu.Unlock()
			c.log().Info("companion: the server rejected this box", "url", s.URL)
			if c.Save != nil { // forget the address, do not ask it again
				if err := c.Save(Settings{Rejected: s.URL, Off: s.Off}); err != nil {
					c.log().Error("companion: save", "err", err)
				}
			}
			return s, false
		case res.Status == "approved" && res.Token != "":
			s.Token, s.RestorePending = res.Token, res.Restore
			if c.Save != nil {
				if err := c.Save(s); err != nil {
					c.log().Error("companion: save token", "err", err)
					return s, false
				}
			}
			c.mu.Lock()
			c.pair = nil
			c.mu.Unlock()
			c.log().Info("companion: added to the server", "name", res.Name, "restore", res.Restore)
			return s, true
		}
	}
	c.mu.Lock()
	if err != nil {
		c.lastErr = err.Error()
	} else {
		c.lastErr = ""
	}
	c.mu.Unlock()
	return s, false
}

func randHex(n int) string { return newSecret(n) }

func randInt(n int64) int64 {
	v, err := rand.Int(rand.Reader, big.NewInt(n))
	if err != nil {
		panic(err)
	}
	return v.Int64()
}

// send does one request; out (optional) receives the JSON answer. The
// status code is returned also with an error.
func (c *Client) send(ctx context.Context, s Settings, method, path string, body, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, s.URL+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.Token != "" {
		req.Header.Set("Authorization", "Bearer "+s.Token)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return resp.StatusCode, fmt.Errorf("%s %s: %s %s", method, path, resp.Status, bytes.TrimSpace(msg))
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
			return resp.StatusCode, fmt.Errorf("%s %s: %w", method, path, err)
		}
	}
	return resp.StatusCode, nil
}

func (c *Client) log() *slog.Logger {
	if c.Log != nil {
		return c.Log
	}
	return slog.Default()
}
