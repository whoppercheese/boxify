// Package spotifyuri turns Spotify share links into Spotify URIs.
package spotifyuri

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Kinds a card can play.
var playable = map[string]bool{"album": true, "playlist": true, "artist": true, "show": true, "episode": true, "track": true}

var idRe = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)

var ErrInvalid = errors.New("not a Spotify link or URI")

// Parse accepts
//
//	spotify:album:4aawyAB9vmqN3uQ7FjRGTy
//	https://open.spotify.com/album/4aawyAB9vmqN3uQ7FjRGTy?si=...
//	https://open.spotify.com/intl-de/playlist/37i9dQZF1DXcBWIGoYBM5M
//
// and returns the URI and its kind (album, playlist, ...).
func Parse(s string) (uri, kind string, err error) {
	s = strings.TrimSpace(s)
	var parts []string
	if strings.HasPrefix(s, "spotify:") {
		parts = strings.Split(s, ":")[1:]
	} else {
		u, perr := url.Parse(s)
		if perr != nil || (u.Host != "open.spotify.com" && u.Host != "play.spotify.com") {
			return "", "", ErrInvalid
		}
		for _, p := range strings.Split(strings.Trim(u.Path, "/"), "/") {
			if p != "" && !strings.HasPrefix(p, "intl-") && p != "embed" {
				parts = append(parts, p)
			}
		}
	}
	if len(parts) != 2 || !playable[parts[0]] || !idRe.MatchString(parts[1]) {
		return "", "", ErrInvalid
	}
	return "spotify:" + parts[0] + ":" + parts[1], parts[0], nil
}
