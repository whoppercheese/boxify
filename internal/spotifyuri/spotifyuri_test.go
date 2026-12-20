package spotifyuri

import "testing"

func TestParse(t *testing.T) {
	ok := map[string]string{
		"spotify:album:49KpXVMyZ3vTwNfqpUQMWy":                               "spotify:album:49KpXVMyZ3vTwNfqpUQMWy",
		"https://open.spotify.com/album/49KpXVMyZ3vTwNfqpUQMWy?si=abc123":    "spotify:album:49KpXVMyZ3vTwNfqpUQMWy",
		" https://open.spotify.com/intl-de/playlist/1iLlwGGBk5KimjPCIqfF1V ": "spotify:playlist:1iLlwGGBk5KimjPCIqfF1V",
		"https://open.spotify.com/embed/show/1iLlwGGBk5KimjPCIqfF1V":         "spotify:show:1iLlwGGBk5KimjPCIqfF1V",
		"https://open.spotify.com/artist/08M6tIv9n50XyVLtABiZG5":             "spotify:artist:08M6tIv9n50XyVLtABiZG5",
	}
	for in, want := range ok {
		got, _, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"", "hello", "https://example.com/album/49KpXVMyZ3vTwNfqpUQMWy", "spotify:album:short",
		"spotify:user:x:playlist:49KpXVMyZ3vTwNfqpUQMWy", "https://open.spotify.com/user/49KpXVMyZ3vTwNfqpUQMWy"}
	for _, in := range bad {
		if _, _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) accepted", in)
		}
	}
}
