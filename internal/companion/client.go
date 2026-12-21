package companion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Client runs in the box-agent: it sends a heartbeat every Interval and a
// backup of cards and settings whenever they changed. It never blocks the
// rest of the agent; failures are only logged (once per kind) and shown in
// the web UI.
type Client struct {
	Settings func() Settings
	Collect  func(ctx context.Context) Heartbeat
	Backup   func() any // cards and settings (store export)
	HTTP     *http.Client
	Log      *slog.Logger
	Interval time.Duration // default 5 min
	Wake     chan struct{} // optional: send now (after settings changed)

	mu         sync.Mutex
	lastOK     time.Time
	lastErr    string
	lastBackup [32]byte
	backupOK   time.Time
}

// Status is shown in the web UI.
type Status struct {
	Enabled      bool      `json:"enabled"`
	LastContact  time.Time `json:"last_contact,omitempty"`
	LastError    string    `json:"last_error,omitempty"`
	LastBackup   time.Time `json:"last_backup,omitempty"`
	IntervalSecs int       `json:"interval_seconds"`
}

func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Status{Enabled: c.Settings().Enabled(), LastContact: c.lastOK, LastError: c.lastErr,
		LastBackup: c.backupOK, IntervalSecs: int(c.interval().Seconds())}
}

func (c *Client) interval() time.Duration {
	if c.Interval > 0 {
		return c.Interval
	}
	return 5 * time.Minute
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
		t.Reset(c.interval())
	}
}

// Once sends a heartbeat and, if cards or settings changed, a backup.
func (c *Client) Once(ctx context.Context) {
	s := c.Settings()
	if !s.Enabled() {
		return
	}
	hb := c.Collect(ctx)
	err := c.send(ctx, s, http.MethodPost, "/api/v1/heartbeat", hb)
	if err == nil && c.Backup != nil {
		b, _ := json.Marshal(c.Backup())
		sum := sha256.Sum256(b)
		c.mu.Lock()
		changed := sum != c.lastBackup
		c.mu.Unlock()
		if changed {
			if err = c.send(ctx, s, http.MethodPut, "/api/v1/backup", json.RawMessage(b)); err == nil {
				c.mu.Lock()
				c.lastBackup, c.backupOK = sum, time.Now()
				c.mu.Unlock()
				c.log().Info("companion: backup sent", "bytes", len(b))
			}
		}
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

func (c *Client) send(ctx context.Context, s Settings, method, path string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, s.URL+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.Token)
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return fmt.Errorf("%s %s: %s %s", method, path, resp.Status, bytes.TrimSpace(msg))
	}
	return nil
}

func (c *Client) log() *slog.Logger {
	if c.Log != nil {
		return c.Log
	}
	return slog.Default()
}
