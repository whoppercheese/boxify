// boxify-agent runs on the box: reads RFID cards, controls go-librespot and
// serves the local API.
//
//	boxify-agent [-config /etc/boxify/agent.yaml]       run the agent
//	boxify-agent card <id> [-api http://127.0.0.1:8080]  simulate a card
//	boxify-agent import-phoniebox <dir> [-apply] [-replace] [-api URL]
//	boxify-agent version
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/whoppercheese/boxify/internal/agent"
	"github.com/whoppercheese/boxify/internal/api"
	"github.com/whoppercheese/boxify/internal/buttons"
	"github.com/whoppercheese/boxify/internal/companion"
	"github.com/whoppercheese/boxify/internal/config"
	"github.com/whoppercheese/boxify/internal/librespot"
	"github.com/whoppercheese/boxify/internal/logring"
	"github.com/whoppercheese/boxify/internal/mdns"
	"github.com/whoppercheese/boxify/internal/network"
	"github.com/whoppercheese/boxify/internal/phoniebox"
	"github.com/whoppercheese/boxify/internal/reader"
	"github.com/whoppercheese/boxify/internal/sound"
	"github.com/whoppercheese/boxify/internal/store"
	"github.com/whoppercheese/boxify/internal/sysinfo"
	"github.com/whoppercheese/boxify/internal/web"
)

// Set at build time: -ldflags "-X main.version=..."
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "card":
			os.Exit(cardCmd(os.Args[2:]))
		case "import-phoniebox":
			os.Exit(importPhonieboxCmd(os.Args[2:]))
		case "version":
			fmt.Println(version)
			return
		}
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("boxify-agent", flag.ExitOnError)
	cfgPath := fs.String("config", "/etc/boxify/agent.yaml", "config file")
	fs.Parse(args)

	ring := logring.New(20) // recent warnings/errors for the companion
	log := slog.New(ring.Handler(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}), slog.LevelWarn))
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	lr := librespot.New(cfg.Librespot.URL)
	snd := sound.Exec{Dir: cfg.Sounds.Dir, Command: cfg.Sounds.Command, Log: log}
	shutdown := func() {
		if len(cfg.ShutdownCommand) == 0 {
			log.Info("shutdown disabled")
			return
		}
		if out, err := exec.Command(cfg.ShutdownCommand[0], cfg.ShutdownCommand[1:]...).CombinedOutput(); err != nil {
			log.Error("shutdown failed", "err", err, "output", string(out))
		}
	}
	ag := agent.New(st, lr, snd, log, shutdown)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cards := make(chan string, 8)
	var rd reader.Reader = reader.None{}
	if cfg.Reader.Type == "evdev" {
		rd = reader.Evdev{Device: cfg.Reader.Device, Log: log}
	}
	go rd.Run(ctx, cards)

	if cfg.Buttons.Enabled {
		keys, _ := cfg.ButtonKeys() // checked in config.Load
		ag.ButtonDefaults = keys
		codes := []uint16{}
		for _, c := range buttons.KeyNames {
			codes = append(codes, c)
		}
		for c := range keys {
			codes = append(codes, c)
		}
		btn := &buttons.Buttons{Lookup: ag.Button, Codes: codes, Devices: cfg.Buttons.Devices, Log: log,
			Command: func(ctx context.Context, cmd string) { ag.Command(ctx, cmd, 0) }}
		go btn.Run(ctx)
	}

	events := make(chan librespot.Event, 64)
	go lr.Events(ctx, events, func() { ag.Connected(ctx) })

	var setup *network.Setup
	if cfg.Network.Enabled {
		setup = &network.Setup{
			M: network.New(cfg.Network.Interface), SSID: cfg.Network.SetupSSID, Password: cfg.Network.SetupPassword,
			Grace:   time.Duration(cfg.Network.GraceSeconds) * time.Second,
			OnStart: func() { snd.Play(sound.Setup) }, Log: log,
		}
		go setup.Start(ctx, 2*time.Minute)
	}

	nm := &namer{name: cfg.BoxName, cmd: cfg.RenameCommand, log: log}
	compFile := &companion.SettingsFile{Path: filepath.Join(cfg.DataDir, "companion.json")}
	hostname, _ := os.Hostname()
	comp := &companion.Client{
		Save: compFile.Save,
		Discover: func(ctx context.Context) []string {
			found, err := mdns.Browse(ctx, 3*time.Second)
			if err != nil {
				log.Debug("companion search", "err", err)
			}
			var urls []string
			for _, f := range found {
				urls = append(urls, f.URL())
			}
			return urls
		},
		Serial:   sysinfo.Serial(),
		Hostname: hostname,
		Version:  version,
		Settings: func() companion.Settings {
			if s := compFile.Load(); s.URL != "" || s.Off || s.Rejected != "" {
				return s
			}
			return companion.Settings{URL: cfg.Companion.URL, Token: cfg.Companion.Token}
		},
		Collect: func(ctx context.Context) companion.Heartbeat {
			hb := collect(ctx, cfg, ag, st, lr, setup, ring)
			hb.Box = nm.Name()
			return hb
		},
		Backup: func() any { return st.Export() },
		HTTP:   &http.Client{Timeout: 15 * time.Second},
		Log:    log,
		Wake:   make(chan struct{}, 1),
	}
	if cfg.Librespot.StateFile != "" {
		comp.SpotifyState = func() []byte { return spotifyState(cfg.Librespot.StateFile) }
	}
	comp.Cards, comp.ApplyCards = st.SyncState, st.ApplySync
	nm.comp = comp
	if len(cfg.RenameCommand) > 0 {
		comp.OnName = func(ctx context.Context, name string) { // renamed on the status page
			if err := nm.Rename(ctx, name, true); err != nil {
				log.Warn("take over the name from the server", "name", name, "err", err)
			}
		}
	}
	st.OnChange = func() { // a card changed here: tell the group right away
		select {
		case comp.Wake <- struct{}{}:
		default:
		}
	}
	comp.Restore = func(ctx context.Context, r companion.Restore) error {
		return restore(ctx, cfg, st, ag, r, log)
	}
	go comp.Run(ctx, 30*time.Second)

	srv := &http.Server{
		Addr: cfg.Listen,
		Handler: (&api.Server{Agent: ag, Store: st, Spotify: lr, PIN: cfg.PIN, Version: version, UI: web.Handler(), Setup: setup, Log: log,
			Companion: comp, CompanionSettings: compFile, SpotifyLogout: spotifyLogout(cfg, log),
			BoxName: nm.Name, Rename: nm.rename()}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("api server", "err", err)
			stop()
		}
	}()
	log.Info("boxify-agent started", "version", version, "box", cfg.BoxName, "listen", cfg.Listen, "reader", cfg.Reader.Type)

	ag.Run(ctx, cards, events)

	sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Shutdown(sctx)
	log.Info("boxify-agent stopped")
	return nil
}

// collect gathers the heartbeat for the companion.
func collect(ctx context.Context, cfg config.Config, ag *agent.Agent, st *store.Store, lr *librespot.Client, setup *network.Setup, ring *logring.Ring) companion.Heartbeat {
	s := ag.State()
	hb := companion.Heartbeat{
		Box: cfg.BoxName, Time: time.Now().UTC(), AgentVersion: version, ImageVersion: sysinfo.ImageVersion(),
		UptimeSeconds:   int64(sysinfo.Uptime().Seconds()),
		SpotifyLoggedIn: s.LoggedIn, Playing: s.Playing && !s.Paused, ActiveCard: s.ActiveCard, Track: s.TrackName,
		Cards: len(st.Cards()),
	}
	if v, ok := sysinfo.Throttled(ctx); ok {
		hb.Throttled = fmt.Sprintf("0x%x", v)
		hb.UnderVoltageNow = v&companion.ThrottleUnderVoltageNow != 0
		hb.UnderVoltageSinceBoot = v&companion.ThrottleUnderVoltageBoot != 0
	}
	if t, ok := sysinfo.TempC(); ok {
		hb.TempC = t
	}
	sctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if ls, err := lr.Status(sctx); err == nil {
		hb.SpotifyUser = ls.Username
	}
	if setup != nil && setup.Ready() {
		if ns, err := setup.M.Status(sctx); err == nil && ns.State == "connected" {
			hb.WLAN = ns.Connection
			if saved, err := setup.M.Saved(sctx); err == nil {
				for _, n := range saved {
					if n.Name == ns.Connection && n.SSID != "" {
						hb.WLAN = n.SSID
					}
				}
			}
		}
	}
	for _, e := range ring.Entries() {
		hb.Errors = append(hb.Errors, companion.LogEntry{Time: e.Time.UTC(), Level: e.Level.String(), Msg: e.Msg})
	}
	return hb
}

// spotifyState returns go-librespot's state file if it holds a login.
func spotifyState(path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var st struct {
		Credentials struct {
			Username string `json:"username"`
		} `json:"credentials"`
	}
	if json.Unmarshal(b, &st) != nil || st.Credentials.Username == "" {
		return nil
	}
	return b
}

// restore applies what the companion sent after the box was set up again:
// cards and settings (all of them on an empty box, else added), and the
// Spotify login if the box is not logged in.
func restore(ctx context.Context, cfg config.Config, st *store.Store, ag *agent.Agent, r companion.Restore, log *slog.Logger) error {
	if len(r.Backup) > 0 {
		var e store.Export
		if err := json.Unmarshal(r.Backup, &e); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
		empty := len(st.Cards()) == 0
		if err := st.Import(e, empty); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
		log.Info("restored cards", "cards", len(e.Cards), "replaced", empty)
	}
	path := cfg.Librespot.StateFile
	if len(r.Spotify) == 0 || path == "" {
		return nil
	}
	if ag.State().LoggedIn && spotifyState(path) != nil {
		log.Info("spotify already logged in, login from the server not used")
		return nil
	}
	// go-librespot may write its (empty) state while stopping: check and do
	// it once more, then it has loaded the login and keeps it.
	for try := 0; try < 2; try++ {
		if err := writeOwned(path, r.Spotify, cfg.Librespot.StateOwner); err != nil {
			return fmt.Errorf("spotify login: %w", err)
		}
		if c := cfg.Librespot.RestartCommand; len(c) > 0 {
			if out, err := exec.CommandContext(ctx, c[0], c[1:]...).CombinedOutput(); err != nil {
				return fmt.Errorf("restart go-librespot: %v %s", err, out)
			}
		}
		time.Sleep(3 * time.Second)
		if spotifyState(path) != nil {
			log.Info("restored spotify login")
			return nil
		}
	}
	return errors.New("spotify login: go-librespot did not keep it")
}

// namer knows the box's name and changes it: on the server first (so a
// name taken there fails before anything changed), then on the box.
type namer struct {
	mu   sync.Mutex
	name string
	cmd  []string
	comp *companion.Client
	log  *slog.Logger
}

var boxNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,62}$`)

func (n *namer) Name() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.name
}

// rename returns the function for the web UI (nil: not supported).
func (n *namer) rename() func(ctx context.Context, name string) error {
	if len(n.cmd) == 0 {
		return nil
	}
	return func(ctx context.Context, name string) error { return n.Rename(ctx, name, false) }
}

func (n *namer) Rename(ctx context.Context, name string, fromServer bool) error {
	if !boxNameRE.MatchString(name) {
		return api.ErrBadName
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if name == n.name {
		return nil
	}
	if !fromServer && n.comp != nil {
		if err := n.comp.Rename(ctx, name); err != nil {
			return err
		}
	}
	args := append(append([]string{}, n.cmd[1:]...), name)
	if out, err := exec.CommandContext(ctx, n.cmd[0], args...).CombinedOutput(); err != nil {
		return fmt.Errorf("rename: %v %s", err, bytes.TrimSpace(out))
	}
	n.log.Info("box renamed", "from", n.name, "to", name, "by_server", fromServer)
	n.name = name
	return nil
}

// spotifyLogout returns how to make go-librespot forget its login: the state
// file keeps only the device ID, go-librespot is restarted and waits for a
// new pairing.
func spotifyLogout(cfg config.Config, log *slog.Logger) func(ctx context.Context) error {
	path := cfg.Librespot.StateFile
	if path == "" {
		return nil
	}
	return func(ctx context.Context) error {
		var old struct {
			DeviceID string `json:"device_id"`
		}
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &old)
		}
		empty, _ := json.Marshal(map[string]string{"device_id": old.DeviceID})
		for try := 0; try < 2; try++ {
			if err := writeOwned(path, empty, cfg.Librespot.StateOwner); err != nil {
				return err
			}
			if c := cfg.Librespot.RestartCommand; len(c) > 0 {
				if out, err := exec.CommandContext(ctx, c[0], c[1:]...).CombinedOutput(); err != nil {
					return fmt.Errorf("restart go-librespot: %v %s", err, out)
				}
			}
			time.Sleep(2 * time.Second)
			if spotifyState(path) == nil {
				log.Info("spotify logged out on the box")
				return nil
			}
		}
		return errors.New("go-librespot kept the login")
	}
}

// writeOwned writes a file atomically (mode 0600) owned by user.
func writeOwned(path string, b []byte, owner string) error {
	tmp := path + ".boxify-tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if owner != "" {
		u, err := user.Lookup(owner)
		if err != nil {
			os.Remove(tmp)
			return err
		}
		uid, _ := strconv.Atoi(u.Uid)
		gid, _ := strconv.Atoi(u.Gid)
		if err := os.Chown(tmp, uid, gid); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// cardCmd simulates a card via the local API (dev client, tests).
func cardCmd(args []string) int {
	fs := flag.NewFlagSet("card", flag.ExitOnError)
	apiURL := fs.String("api", "http://127.0.0.1:8080", "agent API base URL")
	pin := fs.String("pin", os.Getenv("BOXIFY_PIN"), "API PIN (or BOXIFY_PIN)")
	fs.Parse(reorder(args))
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: boxify-agent card <id> [-api URL] [-pin PIN]")
		return 2
	}
	body, _ := json.Marshal(map[string]string{"card_id": fs.Arg(0)})
	req, _ := http.NewRequest(http.MethodPost, *apiURL+"/api/v1/card", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if *pin != "" {
		req.Header.Set("X-Boxify-Pin", *pin)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	fmt.Print(string(out))
	if resp.StatusCode >= 300 {
		return 1
	}
	return 0
}

// reorder moves flags before positional args so "card 123 -api X" works.
func reorder(args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			if !bytes.Contains([]byte(a), []byte("=")) && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

// importPhoniebox reads a Phoniebox directory (or a copy of it) and prints
// what would be imported; with -apply it sends it to the running agent.
func importPhonieboxCmd(args []string) int {
	fs := flag.NewFlagSet("import-phoniebox", flag.ExitOnError)
	apiURL := fs.String("api", "http://127.0.0.1:8080", "agent API base URL")
	pin := fs.String("pin", os.Getenv("BOXIFY_PIN"), "API PIN (or BOXIFY_PIN)")
	apply := fs.Bool("apply", false, "import into the running agent")
	replace := fs.Bool("replace", false, "with -apply: replace all existing cards")
	noSettings := fs.Bool("no-settings", false, "with -apply: keep the current settings")
	fs.Parse(reorder(args))
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: boxify-agent import-phoniebox <dir> [-apply] [-replace] [-no-settings]")
		return 2
	}
	res, err := phoniebox.Import(os.DirFS(fs.Arg(0)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	for _, c := range res.Cards {
		if c.Kind == store.KindCommand {
			fmt.Printf("%s  command %s %d\n", c.ID, c.Command, c.Arg)
		} else {
			fmt.Printf("%s  %s  %s  shuffle=%v repeat=%v resume=%v\n", c.ID, c.Title, c.URI, c.Shuffle, c.Repeat, c.Resume)
		}
	}
	for _, w := range res.Warnings {
		fmt.Println("note:", w)
	}
	fmt.Printf("%d cards; settings: max %d, start %d, step %d, lock %ds, idle %dmin\n", len(res.Cards),
		res.Settings.MaxVolume, res.Settings.StartupVolume, res.Settings.VolumeStep, res.Settings.SecondSwipeLockSeconds, res.Settings.IdleShutdownMinutes)
	if !*apply {
		fmt.Println("(preview only, add -apply to import)")
		return 0
	}
	body := map[string]any{"cards": res.Cards, "replace": *replace}
	if !*noSettings {
		body["settings"] = res.Settings
	}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, *apiURL+"/api/v1/import", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if *pin != "" {
		req.Header.Set("X-Boxify-Pin", *pin)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	fmt.Print(string(out))
	if resp.StatusCode >= 300 {
		return 1
	}
	return 0
}
