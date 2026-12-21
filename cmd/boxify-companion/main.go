// boxify-companion is the optional server for boxify boxes: it receives
// heartbeats and backups and shows a read-only status page. The boxes work
// without it.
//
// Configuration (environment):
//
//	BOXIFY_BOXES      optional, old way: name=token,name2=token2 (taken over
//	                  into boxes.json; new boxes are added on the status page)
//	BOXIFY_DATA       data directory (default /data)
//	BOXIFY_LISTEN     listen address (default :8090)
//	BOXIFY_PASSWORD   optional password for the status page (HTTP basic auth)
//	BOXIFY_KEEP       backups kept per box (default 50)
//	BOXIFY_WEBHOOK_URL  optional: JSON POST on problems (Home Assistant, Node-RED, …)
//	BOXIFY_PAGE_URL   optional: link to the status page in notifications
//	BOXIFY_LANG       language of notifications: de or en (default en)
//	TZ                time zone for the status page, e.g. Europe/Berlin (default UTC)
//	BOXIFY_MDNS       announce the server in the home network so boxes find
//	                  it (default on; "off" to disable; Docker: network_mode host)
//	BOXIFY_URL        optional: address boxes should use (announced via mDNS;
//	                  default BOXIFY_PAGE_URL, else the server's IP address)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // TZ works in the distroless image (no zoneinfo there)

	"github.com/whoppercheese/boxify/internal/companion"
	"github.com/whoppercheese/boxify/internal/mdns"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" { // for Docker (no curl in the image)
		resp, err := http.Get("http://127.0.0.1" + listenPort() + "/healthz")
		if err != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func listenPort() string {
	l := env("BOXIFY_LISTEN", ":8090")
	for i := len(l) - 1; i >= 0; i-- {
		if l[i] == ':' {
			return l[i:]
		}
	}
	return ":8090"
}

func run() error {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	tokens, err := companion.ParseBoxes(os.Getenv("BOXIFY_BOXES"))
	if err != nil {
		return fmt.Errorf("BOXIFY_BOXES: %w", err)
	}
	keep, _ := strconv.Atoi(env("BOXIFY_KEEP", "50"))
	dir := env("BOXIFY_DATA", "/data")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	reg, err := companion.OpenRegistry(filepath.Join(dir, "boxes.json"))
	if err != nil {
		return err
	}
	if added, err := reg.ImportTokens(tokens); err != nil {
		return fmt.Errorf("take over BOXIFY_BOXES: %w", err)
	} else if len(added) > 0 {
		log.Info("boxes taken over from BOXIFY_BOXES", "boxes", added)
	}
	s := &companion.Server{Registry: reg, Dir: dir, Password: os.Getenv("BOXIFY_PASSWORD"), KeepBackups: keep, Log: log}
	if u := os.Getenv("BOXIFY_WEBHOOK_URL"); u != "" {
		s.Notify = &companion.Notifier{URL: u, PageURL: os.Getenv("BOXIFY_PAGE_URL"), Lang: env("BOXIFY_LANG", "en"),
			State: filepath.Join(dir, "notify.json"), Log: log}
	}
	srv := &http.Server{Addr: env("BOXIFY_LISTEN", ":8090"), Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if env("BOXIFY_MDNS", "on") != "off" {
		port, _ := strconv.Atoi(strings.TrimPrefix(listenPort(), ":"))
		host, _ := os.Hostname()
		txt := []string{"v=1"}
		if u := env("BOXIFY_URL", os.Getenv("BOXIFY_PAGE_URL")); u != "" {
			txt = append(txt, "url="+strings.TrimRight(u, "/"))
		}
		r := &mdns.Responder{Instance: "boxify server " + host, Host: host, Port: port, TXT: txt, Log: log}
		go func() {
			if err := r.Run(ctx); err != nil {
				log.Warn("boxes cannot find this server by themselves (enter its address on the box)", "err", err)
			}
		}()
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	var names []string
	for _, b := range reg.Boxes() {
		names = append(names, b.Name)
	}
	log.Info("boxify-companion started", "version", version, "listen", srv.Addr, "boxes", names, "password", s.Password != "", "webhook", s.Notify != nil)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
