// Package companion holds the box ↔ companion protocol, the client that runs
// in the box-agent and the companion server.
//
// The box reports to the companion only when a URL and token are set, and
// never waits for it: playback and the web UI do not depend on it.
package companion

import "time"

// Heartbeat is what a box reports regularly (POST /api/v1/heartbeat).
type Heartbeat struct {
	Box           string    `json:"box"`
	Serial        string    `json:"serial,omitempty"` // hardware serial, survives reflashing
	Time          time.Time `json:"time"`
	AgentVersion  string    `json:"agent_version"`
	ImageVersion  string    `json:"image_version,omitempty"`
	UptimeSeconds int64     `json:"uptime_seconds"`

	// Raspberry Pi firmware flags (vcgencmd get_throttled), e.g. "0x50005".
	Throttled             string  `json:"throttled,omitempty"`
	UnderVoltageNow       bool    `json:"undervoltage_now"`
	UnderVoltageSinceBoot bool    `json:"undervoltage_since_boot"`
	TempC                 float64 `json:"temp_c,omitempty"`

	WLAN string `json:"wlan,omitempty"` // SSID in use

	SpotifyLoggedIn bool   `json:"spotify_logged_in"`
	SpotifyUser     string `json:"spotify_user,omitempty"`
	Playing         bool   `json:"playing"`
	ActiveCard      string `json:"active_card,omitempty"`
	Track           string `json:"track,omitempty"`
	Cards           int    `json:"cards"`

	// Recent warnings and errors from the agent log (newest last).
	Errors []LogEntry `json:"errors,omitempty"`
}

type LogEntry struct {
	Time  time.Time `json:"time"`
	Level string    `json:"level"`
	Msg   string    `json:"msg"`
}

// Throttled bits (Raspberry Pi firmware).
const (
	ThrottleUnderVoltageNow  = 1 << 0
	ThrottleUnderVoltageBoot = 1 << 16
)
