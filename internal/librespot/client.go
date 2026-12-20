// Package librespot is a small client for the go-librespot REST API and its
// WebSocket event stream.
package librespot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// ErrNoSession is returned when go-librespot has no Spotify session
// (not logged in yet, or waiting for device authorization).
var ErrNoSession = errors.New("go-librespot has no active session")

type Client struct {
	base string
	http *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		base: strings.TrimRight(baseURL, "/"),
		http: &http.Client{Timeout: 5 * time.Second},
	}
}

type Track struct {
	URI           string   `json:"uri"`
	Name          string   `json:"name"`
	ArtistNames   []string `json:"artist_names"`
	AlbumName     string   `json:"album_name"`
	AlbumCoverURL string   `json:"album_cover_url"`
	Position      int64    `json:"position"`
	Duration      int64    `json:"duration"`
}

type Status struct {
	Username    string  `json:"username"`
	DeviceName  string  `json:"device_name"`
	Stopped     bool    `json:"stopped"`
	Paused      bool    `json:"paused"`
	Buffering   bool    `json:"buffering"`
	Volume      int     `json:"volume"`
	VolumeSteps int     `json:"volume_steps"`
	ShuffleCtx  bool    `json:"shuffle_context"`
	RepeatCtx   bool    `json:"repeat_context"`
	ContextURI  *string `json:"context_uri"`
	Track       *Track  `json:"track"`
}

type AuthCode struct {
	URL       string    `json:"url"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

type PlayRequest struct {
	URI       string `json:"uri"`
	SkipToURI string `json:"skip_to_uri,omitempty"`
	Position  int64  `json:"position,omitempty"`
	Paused    bool   `json:"paused,omitempty"`
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent && out != nil {
		return ErrNoSession
	}
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, strings.TrimSpace(string(msg)))
	}
	if out != nil {
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		if len(bytes.TrimSpace(b)) == 0 {
			return ErrNoSession
		}
		return json.Unmarshal(b, out)
	}
	return nil
}

// Status returns the player status. ErrNoSession if not logged in.
func (c *Client) Status(ctx context.Context) (Status, error) {
	var s Status
	err := c.do(ctx, http.MethodGet, "/status", nil, &s)
	if err == nil && s.Username == "" {
		return s, ErrNoSession
	}
	return s, err
}

// AuthCode returns the pairing link while go-librespot waits for a login.
func (c *Client) AuthCode(ctx context.Context) (AuthCode, error) {
	var a AuthCode
	err := c.do(ctx, http.MethodGet, "/auth/code", nil, &a)
	return a, err
}

func (c *Client) Play(ctx context.Context, r PlayRequest) error {
	return c.do(ctx, http.MethodPost, "/player/play", r, nil)
}

func (c *Client) post(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodPost, path, nil, nil)
}

func (c *Client) Pause(ctx context.Context) error     { return c.post(ctx, "/player/pause") }
func (c *Client) Resume(ctx context.Context) error    { return c.post(ctx, "/player/resume") }
func (c *Client) PlayPause(ctx context.Context) error { return c.post(ctx, "/player/playpause") }
func (c *Client) Stop(ctx context.Context) error      { return c.post(ctx, "/player/stop") }
func (c *Client) Next(ctx context.Context) error      { return c.post(ctx, "/player/next") }
func (c *Client) Prev(ctx context.Context) error      { return c.post(ctx, "/player/prev") }

func (c *Client) Seek(ctx context.Context, positionMs int64) error {
	return c.do(ctx, http.MethodPost, "/player/seek", map[string]any{"position": positionMs}, nil)
}

// SetVolume sets the absolute volume (0..volume_steps, 0..100 with boxify's config).
func (c *Client) SetVolume(ctx context.Context, v int) error {
	return c.do(ctx, http.MethodPost, "/player/volume", map[string]any{"volume": v}, nil)
}

func (c *Client) Volume(ctx context.Context) (int, error) {
	var v struct {
		Value int `json:"value"`
		Max   int `json:"max"`
	}
	err := c.do(ctx, http.MethodGet, "/player/volume", nil, &v)
	return v.Value, err
}

func (c *Client) ShuffleContext(ctx context.Context, on bool) error {
	return c.do(ctx, http.MethodPost, "/player/shuffle_context", map[string]any{"shuffle_context": on}, nil)
}

func (c *Client) RepeatContext(ctx context.Context, on bool) error {
	return c.do(ctx, http.MethodPost, "/player/repeat_context", map[string]any{"repeat_context": on}, nil)
}

// Event is one message of the /events stream.
type Event struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// EventData holds the fields boxify uses from the various event payloads.
type EventData struct {
	URI        string `json:"uri"`
	ContextURI string `json:"context_uri"`
	Name       string `json:"name"`
	Value      *int   `json:"value"`
	Position   int64  `json:"position"`
}

func (e Event) Decode() EventData {
	var d EventData
	if len(e.Data) > 0 {
		_ = json.Unmarshal(e.Data, &d)
	}
	return d
}

// Events streams events until ctx is done, reconnecting with a short backoff.
// connected is called (if not nil) after every successful (re)connect.
func (c *Client) Events(ctx context.Context, out chan<- Event, connected func()) {
	wsURL := "ws" + strings.TrimPrefix(c.base, "http") + "/events"
	backoff := time.Second
	for ctx.Err() == nil {
		conn, _, err := websocket.Dial(ctx, wsURL, nil)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 10*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		conn.SetReadLimit(1 << 20)
		if connected != nil {
			connected()
		}
		for {
			_, b, err := conn.Read(ctx)
			if err != nil {
				break
			}
			var ev Event
			if json.Unmarshal(b, &ev) == nil && ev.Type != "" {
				select {
				case out <- ev:
				case <-ctx.Done():
				}
			}
		}
		conn.CloseNow()
	}
}

// SearchItem is one search result (albums, playlists, shows, artists).
type SearchItem struct {
	URI         string   `json:"uri"`
	Name        string   `json:"name"`
	ImageURL    string   `json:"image_url"`
	ArtistNames []string `json:"artist_names,omitempty"`
	Owner       string   `json:"owner_username,omitempty"`
	Year        int      `json:"year,omitempty"`
}

// Search runs /search/{kind} (albums, playlists, shows, artists).
func (c *Client) Search(ctx context.Context, kind, q string, limit int) ([]SearchItem, error) {
	var out struct {
		Items []SearchItem `json:"items"`
	}
	v := url.Values{"q": {q}, "limit": {strconv.Itoa(limit)}}
	err := c.do(ctx, http.MethodGet, "/search/"+kind+"?"+v.Encode(), nil, &out)
	return out.Items, err
}

type ContextTracks struct {
	Ready  bool `json:"ready"`
	Length int  `json:"length"`
	Cached int  `json:"cached"`
	Tracks []struct {
		Track *Track `json:"track"`
	} `json:"tracks"`
}

// ContextTracks lists the tracks of a context. The first call for a context
// returns Ready=false while go-librespot fetches it in the background.
func (c *Client) ContextTracks(ctx context.Context, uri string) (ContextTracks, error) {
	var out ContextTracks
	err := c.do(ctx, http.MethodGet, "/context/tracks?"+url.Values{"uri": {uri}}.Encode(), nil, &out)
	return out, err
}
