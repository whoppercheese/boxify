// Package phoniebox imports cards and settings from a Phoniebox v2
// (RPi-Jukebox-RFID) installation.
//
// It reads the installation directory (usually /home/pi/RPi-Jukebox-RFID)
// as an fs.FS:
//
//	shared/shortcuts/<card id>                  → folder name
//	shared/audiofolders/<folder>/spotify.txt    → Spotify URI
//	shared/audiofolders/<folder>/folder.conf    → SHUFFLE / LOOP / RESUME
//	settings/rfid_trigger_play.conf             → command cards
//	settings/Max_Volume_Limit, Startup_Volume, Audio_Volume_Change_Step,
//	settings/Second_Swipe, Second_Swipe_Pause, Idle_Time_Before_Shutdown
//
// Only Spotify folders are imported; local audio files are reported.
package phoniebox

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/whoppercheese/boxify/internal/reader"
	"github.com/whoppercheese/boxify/internal/spotifyuri"
	"github.com/whoppercheese/boxify/internal/store"
)

type Result struct {
	Cards []store.Card `json:"cards"`
	// Settings found in the Phoniebox; fields not found keep the defaults
	// and are listed in Missing.
	Settings store.Settings `json:"settings"`
	Missing  []string       `json:"missing_settings,omitempty"`
	Warnings []string       `json:"warnings,omitempty"`
}

// commandMap maps Phoniebox command names to boxify commands.
var commandMap = map[string]struct {
	cmd string
	arg int
}{
	"CMDSTOP":     {"stop", 0},
	"CMDPAUSE":    {"stop", 0},
	"CMDNEXT":     {"next", 0},
	"CMDPREV":     {"prev", 0},
	"CMDVOLUP":    {"vol_up", 0},
	"CMDVOLDOWN":  {"vol_down", 0},
	"CMDSHUFFLE":  {"shuffle_toggle", 0},
	"CMDRANDCARD": {"random_card", 0},
	"CMDMUTE":     {"vol_set", 0},
}

// FindRoot returns the subdirectory of fsys that contains the Phoniebox
// (with "shared/shortcuts"), searching a few levels deep. This lets users
// upload a tarball of /home/pi or of the RPi-Jukebox-RFID directory.
func FindRoot(fsys fs.FS) (string, error) {
	var found string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || found != "" {
			return fs.SkipDir
		}
		if d.IsDir() && strings.Count(p, "/") > 4 {
			return fs.SkipDir
		}
		if d.IsDir() && path.Base(p) == "shortcuts" && path.Base(path.Dir(p)) == "shared" {
			found = path.Dir(path.Dir(p))
			return fs.SkipAll
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return "", err
	}
	if found == "" {
		return "", errors.New("no Phoniebox found (missing shared/shortcuts)")
	}
	return found, nil
}

func Import(fsys fs.FS) (Result, error) {
	root, err := FindRoot(fsys)
	if err != nil {
		return Result{}, err
	}
	sub, err := fs.Sub(fsys, root)
	if err != nil {
		return Result{}, err
	}
	res := Result{Settings: store.DefaultSettings()}
	cmdCards := map[string]bool{}
	res.importCommands(sub, cmdCards)
	if err := res.importShortcuts(sub, cmdCards); err != nil {
		return res, err
	}
	res.importSettings(sub)
	sort.Slice(res.Cards, func(i, j int) bool {
		if res.Cards[i].Kind != res.Cards[j].Kind {
			return res.Cards[i].Kind < res.Cards[j].Kind
		}
		return res.Cards[i].ID < res.Cards[j].ID
	})
	return res, nil
}

func (r *Result) warn(format string, a ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, a...))
}

func readTrim(fsys fs.FS, p string) (string, bool) {
	b, err := fs.ReadFile(fsys, p)
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(b)), true
}

// parseConf reads KEY="value" lines.
func parseConf(b []byte) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return out
}

func (r *Result) importCommands(fsys fs.FS, used map[string]bool) {
	b, err := fs.ReadFile(fsys, "settings/rfid_trigger_play.conf")
	if err != nil {
		r.warn("settings/rfid_trigger_play.conf not found: no command cards imported")
		return
	}
	conf := parseConf(b)
	byCard := map[string][]string{}
	keys := make([]string, 0, len(conf))
	for k := range conf {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, name := range keys {
		id := conf[name]
		if !reader.ValidID(id) {
			continue // unset (placeholder like %CMDNEXT%) or not a card
		}
		byCard[id] = append(byCard[id], name)
	}
	ids := make([]string, 0, len(byCard))
	for id := range byCard {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		names := byCard[id]
		used[id] = true
		if len(names) > 1 {
			r.warn("card %s is assigned to several commands (%s): not imported, assign it again", id, strings.Join(names, ", "))
			continue
		}
		name := names[0]
		c, ok := commandMap[name]
		if !ok && strings.HasPrefix(name, "CMDVOL") {
			if n, err := strconv.Atoi(strings.TrimPrefix(name, "CMDVOL")); err == nil && n >= 0 && n <= 100 {
				c, ok = struct {
					cmd string
					arg int
				}{"vol_set", n}, true
			}
		}
		if !ok {
			r.warn("card %s: Phoniebox command %s is not supported, skipped", id, name)
			continue
		}
		r.Cards = append(r.Cards, store.Card{ID: id, Kind: store.KindCommand, Command: c.cmd, Arg: c.arg, Title: name})
	}
}

func (r *Result) importShortcuts(fsys fs.FS, cmdCards map[string]bool) error {
	entries, err := fs.ReadDir(fsys, "shared/shortcuts")
	if err != nil {
		return fmt.Errorf("read shared/shortcuts: %w", err)
	}
	for _, e := range entries {
		id := e.Name()
		if e.IsDir() || !reader.ValidID(id) {
			continue
		}
		folder, _ := readTrim(fsys, "shared/shortcuts/"+id)
		if folder == "" {
			continue
		}
		if cmdCards[id] {
			r.warn("card %s is both a command card and linked to folder %q: kept as command card", id, folder)
			continue
		}
		dir := "shared/audiofolders/" + folder
		raw, ok := readTrim(fsys, dir+"/spotify.txt")
		if !ok {
			r.warn("card %s → folder %q has no spotify.txt (local files are not supported yet), skipped", id, folder)
			continue
		}
		uri, _, err := spotifyuri.Parse(firstLine(raw))
		if err != nil {
			r.warn("card %s → folder %q: %q is not a Spotify URI, skipped", id, folder, firstLine(raw))
			continue
		}
		card := store.Card{ID: id, Kind: store.KindContent, URI: uri, Title: folder}
		if b, err := fs.ReadFile(fsys, dir+"/folder.conf"); err == nil {
			conf := parseConf(b)
			card.Shuffle = strings.EqualFold(conf["SHUFFLE"], "ON")
			card.Repeat = strings.EqualFold(conf["LOOP"], "ON")
			card.Resume = strings.EqualFold(conf["RESUME"], "ON")
		}
		r.Cards = append(r.Cards, card)
	}
	return nil
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(l)
}

func (r *Result) importSettings(fsys fs.FS) {
	num := func(name string, set func(int)) {
		v, ok := readTrim(fsys, "settings/"+name)
		if !ok {
			r.Missing = append(r.Missing, name)
			return
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			r.warn("settings/%s: %q is not a number, ignored", name, v)
			return
		}
		set(n)
	}
	s := &r.Settings
	num("Max_Volume_Limit", func(n int) { s.MaxVolume = n })
	num("Startup_Volume", func(n int) { s.StartupVolume = n })
	num("Audio_Volume_Change_Step", func(n int) { s.VolumeStep = n })
	num("Second_Swipe_Pause", func(n int) { s.SecondSwipeLockSeconds = n })
	num("Idle_Time_Before_Shutdown", func(n int) { s.IdleShutdownMinutes = n })
	if v, ok := readTrim(fsys, "settings/Second_Swipe"); ok && !strings.EqualFold(v, "PAUSE") {
		r.warn("Second_Swipe=%s: boxify always pauses/resumes on the second swipe", v)
	}
	if s.StartupVolume > s.MaxVolume {
		s.StartupVolume = s.MaxVolume
	}
	if err := s.Validate(); err != nil {
		r.warn("imported settings invalid (%v), using defaults", err)
		r.Settings = store.DefaultSettings()
	}
}
