package phoniebox

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/whoppercheese/boxify/internal/store"
)

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func fixture() fstest.MapFS {
	p := "home/pi/RPi-Jukebox-RFID/"
	return fstest.MapFS{
		p + "shared/shortcuts/0011111111":                  file("Bibi 167\n"),
		p + "shared/shortcuts/0022222222":                  file("Kinderlieder\n"),
		p + "shared/shortcuts/0033333333":                  file("MP3 Folder\n"),
		p + "shared/shortcuts/0044444444":                  file("Missing\n"),
		p + "shared/shortcuts/0055555555":                  file("Kinderlieder\n"), // command card + folder
		p + "shared/shortcuts/placeholder":                 file(""),
		p + "shared/audiofolders/Bibi 167/spotify.txt":     file("spotify:album:49KpXVMyZ3vTwNfqpUQMWy\n"),
		p + "shared/audiofolders/Bibi 167/folder.conf":     file("CURRENTFILENAME=\"x\"\nRESUME=\"ON\"\nSHUFFLE=\"OFF\"\nLOOP=\"OFF\"\n"),
		p + "shared/audiofolders/Kinderlieder/spotify.txt": file("https://open.spotify.com/playlist/1iLlwGGBk5KimjPCIqfF1V?si=x"),
		p + "shared/audiofolders/Kinderlieder/folder.conf": file("RESUME=\"OFF\"\nSHUFFLE=\"ON\"\nLOOP=\"ON\"\n"),
		p + "shared/audiofolders/MP3 Folder/01.mp3":        file("x"),
		p + "settings/rfid_trigger_play.conf": file(`# comment
CMDNEXT="0001000001"
CMDPREV="0002000002"
CMDSTOP="0002000002"
CMDVOLUP="%CMDVOLUP%"
CMDVOL30="0007777777"
CMDSHUTDOWN="0008888888"
CMDRANDCARD="0055555555"
`),
		p + "settings/Max_Volume_Limit":          file("30\n"),
		p + "settings/Startup_Volume":            file("5\n"),
		p + "settings/Audio_Volume_Change_Step":  file("2\n"),
		p + "settings/Second_Swipe":              file("PAUSE\n"),
		p + "settings/Second_Swipe_Pause":        file("2\n"),
		p + "settings/Idle_Time_Before_Shutdown": file("15\n"),
	}
}

func TestImport(t *testing.T) {
	res, err := Import(fixture())
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]store.Card{}
	for _, c := range res.Cards {
		if err := c.Validate(); err != nil {
			t.Errorf("invalid card %+v: %v", c, err)
		}
		byID[c.ID] = c
	}
	want := map[string]store.Card{
		"0011111111": {ID: "0011111111", Kind: "content", URI: "spotify:album:49KpXVMyZ3vTwNfqpUQMWy", Title: "Bibi 167", Resume: true},
		"0022222222": {ID: "0022222222", Kind: "content", URI: "spotify:playlist:1iLlwGGBk5KimjPCIqfF1V", Title: "Kinderlieder", Shuffle: true, Repeat: true},
		"0001000001": {ID: "0001000001", Kind: "command", Command: "next", Title: "CMDNEXT"},
		"0007777777": {ID: "0007777777", Kind: "command", Command: "vol_set", Arg: 30, Title: "CMDVOL30"},
		"0055555555": {ID: "0055555555", Kind: "command", Command: "random_card", Title: "CMDRANDCARD"},
	}
	if len(byID) != len(want) {
		t.Errorf("got %d cards: %+v", len(byID), res.Cards)
	}
	for id, w := range want {
		if byID[id] != w {
			t.Errorf("card %s = %+v, want %+v", id, byID[id], w)
		}
	}
	joined := strings.Join(res.Warnings, "\n")
	for _, w := range []string{"0002000002 is assigned to several commands", "CMDSHUTDOWN is not supported", "MP3 Folder", "Missing", "0055555555 is both"} {
		if !strings.Contains(joined, w) {
			t.Errorf("missing warning containing %q in:\n%s", w, joined)
		}
	}
	s := res.Settings
	if s.MaxVolume != 30 || s.StartupVolume != 5 || s.VolumeStep != 2 || s.SecondSwipeLockSeconds != 2 || s.IdleShutdownMinutes != 15 {
		t.Errorf("settings = %+v", s)
	}
	if len(res.Missing) != 0 {
		t.Errorf("missing = %v", res.Missing)
	}
}

func TestNoPhoniebox(t *testing.T) {
	if _, err := Import(fstest.MapFS{"foo/bar": file("x")}); err == nil {
		t.Fatal("expected error")
	}
}
