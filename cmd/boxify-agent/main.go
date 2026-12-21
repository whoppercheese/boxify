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
	"path/filepath"
	"syscall"
	"time"

	"github.com/whoppercheese/boxify/internal/agent"
	"github.com/whoppercheese/boxify/internal/api"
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
		Collect: func(ctx context.Context) companion.Heartbeat { return collect(ctx, cfg, ag, st, lr, setup, ring) },
		Backup:  func() any { return st.Export() },
		HTTP:    &http.Client{Timeout: 15 * time.Second},
		Log:     log,
		Wake:    make(chan struct{}, 1),
	}
	go comp.Run(ctx, 30*time.Second)

	srv := &http.Server{
		Addr: cfg.Listen,
		Handler: (&api.Server{Agent: ag, Store: st, Spotify: lr, PIN: cfg.PIN, Version: version, UI: web.Handler(), Setup: setup, Log: log,
			Companion: comp, CompanionSettings: compFile}).Handler(),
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
