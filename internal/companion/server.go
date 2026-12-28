package companion

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Server is the companion: it receives heartbeats and backups from boxes and
// shows them on a read-only status page. It never changes a box.
type Server struct {
	// Registry is the list of boxes and their token hashes.
	Registry *Registry
	// Dir holds boxes/<name>/status.json and boxes/<name>/backups/*.json.
	Dir string
	// Password protects the status page and backup downloads (HTTP basic
	// auth, any user name). Empty: open, for a LAN.
	Password string
	// KeepBackups is the number of backups kept per box (default 50).
	KeepBackups int
	// Notify sends webhooks about problems (optional).
	Notify *Notifier
	Log    *slog.Logger
	Now    func() time.Time

	mu      sync.Mutex
	pending map[string]*pending // pairing requests (in memory only)
}

// HeartbeatResponse tells the box what the server expects from it.
type HeartbeatResponse struct {
	// Sync: the box's group keeps cards in sync (POST /api/v1/sync every
	// minute and after each change).
	Sync bool `json:"sync"`
	// Name of the box on the server; a box that manages its host name
	// takes it over (renamed on the status page).
	Name string `json:"name,omitempty"`
}

// Record is a box's last heartbeat as stored by the companion.
type Record struct {
	Heartbeat
	Received time.Time `json:"received"`
	Remote   string    `json:"remote,omitempty"`
}

var boxNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,62}$`)

// ParseBoxes reads "name=token,name2=token2" into a token → name map.
func ParseBoxes(s string) (map[string]string, error) {
	m := map[string]string{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' }) {
		name, token, ok := strings.Cut(part, "=")
		if !ok || !boxNameRE.MatchString(name) || len(token) < 16 {
			return nil, fmt.Errorf("box %q: want name=token with a token of at least 16 characters", name)
		}
		if _, dup := m[token]; dup {
			return nil, fmt.Errorf("box %q: token used twice", name)
		}
		m[token] = name
	}
	return m, nil
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Server) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("POST /api/v1/heartbeat", s.box(s.heartbeat))
	mux.HandleFunc("PUT /api/v1/backup", s.box(s.backup))
	mux.HandleFunc("PUT /api/v1/spotify", s.box(s.putSpotify))
	mux.HandleFunc("DELETE /api/v1/spotify", s.box(s.deleteSpotify))
	mux.HandleFunc("GET /api/v1/restore", s.box(s.restore))
	mux.HandleFunc("POST /api/v1/sync", s.box(s.syncCards))
	mux.HandleFunc("POST /api/v1/name", s.box(s.nameFromBox))
	mux.HandleFunc("POST /api/v1/pair", s.pairRequest)
	mux.HandleFunc("POST /api/v1/pair/{id}", s.pairPoll)
	mux.HandleFunc("GET /api/v1/boxes", s.admin(s.listJSON))
	mux.HandleFunc("GET /boxes/{box}/backups/{file}", s.admin(s.download))
	mux.HandleFunc("GET /{$}", s.admin(s.page))
	mux.HandleFunc("POST /notify-test", s.admin(s.notifyTest))
	mux.HandleFunc("POST /pair/{id}/approve", s.admin(s.approve))
	mux.HandleFunc("POST /pair/{id}/reject", s.admin(s.reject))
	mux.HandleFunc("POST /boxes/{box}/remove", s.admin(s.removeBox))
	mux.HandleFunc("POST /boxes/{box}/group", s.admin(s.setBoxGroup))
	mux.HandleFunc("POST /boxes/{box}/rename", s.admin(s.renameBox))
	mux.HandleFunc("POST /groups/{group}/sync", s.admin(s.setGroupSync))
	mux.HandleFunc("POST /groups/{group}/conflict", s.admin(s.resolveConflict))
	mux.HandleFunc("POST /groups/{group}/restore", s.admin(s.restoreCard))
	return mux
}

// box authenticates a box by its bearer token.
func (s *Server) box(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		name, ok := s.Registry.ByToken(tok)
		if !ok {
			http.Error(w, "unknown box token", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		h(w, r, name)
	}
}

func (s *Server) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Password != "" {
			_, pw, ok := r.BasicAuth()
			if !ok || subtle.ConstantTimeCompare([]byte(pw), []byte(s.Password)) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="boxify"`)
				http.Error(w, "password required", http.StatusUnauthorized)
				return
			}
		}
		// Forms on the status page change things: refuse requests from other
		// sites (the browser would send the password along).
		if r.Method != http.MethodGet && !sameOrigin(r) {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'")
		w.Header().Set("X-Frame-Options", "DENY")
		h(w, r)
	}
}

func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin" || site == "none"
	}
	if o := r.Header.Get("Origin"); o != "" && o != "null" {
		u, err := url.Parse(o)
		return err == nil && u.Host == r.Host
	}
	return true // not a browser, or a very old one
}

func (s *Server) boxDir(name string) string { return filepath.Join(s.Dir, "boxes", name) }

func (s *Server) heartbeat(w http.ResponseWriter, r *http.Request, name string) {
	var hb Heartbeat
	if err := json.NewDecoder(r.Body).Decode(&hb); err != nil {
		http.Error(w, "bad heartbeat: "+err.Error(), http.StatusBadRequest)
		return
	}
	hb.Box = name // the token decides, not the box
	if err := s.Registry.SetSerial(name, hb.Serial); err != nil {
		s.log().Error("store serial", "box", name, "err", err)
	}
	if len(hb.Errors) > 50 {
		hb.Errors = hb.Errors[len(hb.Errors)-50:]
	}
	rec := Record{Heartbeat: hb, Received: s.now().UTC(), Remote: r.RemoteAddr}
	if err := s.writeJSON(filepath.Join(s.boxDir(name), "status.json"), rec); err != nil {
		s.log().Error("store heartbeat", "box", name, "err", err)
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}
	if s.Notify != nil {
		go s.Notify.Update(context.Background(), rec, rec.Received) // the box does not wait for the webhook
	}
	_, sync := s.syncEnabled(name)
	writeJSONResp(w, http.StatusOK, HeartbeatResponse{Sync: sync, Name: name})
}

func (s *Server) backup(w http.ResponseWriter, r *http.Request, name string) {
	b, err := io.ReadAll(r.Body)
	if err != nil || !json.Valid(b) {
		http.Error(w, "backup must be JSON", http.StatusBadRequest)
		return
	}
	dir := filepath.Join(s.boxDir(name), "backups")
	s.mu.Lock()
	defer s.mu.Unlock()
	files, _ := backupFiles(dir)
	if len(files) > 0 {
		if last, err := os.ReadFile(filepath.Join(dir, files[len(files)-1])); err == nil && sha256.Sum256(last) == sha256.Sum256(b) {
			w.WriteHeader(http.StatusNoContent) // unchanged
			return
		}
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}
	file := s.now().UTC().Format("20060102T150405Z") + ".json"
	if err := writeFileAtomic(filepath.Join(dir, file), b); err != nil {
		s.log().Error("store backup", "box", name, "err", err)
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}
	keep := s.KeepBackups
	if keep <= 0 {
		keep = 50
	}
	files = append(files, file)
	for len(files) > keep {
		os.Remove(filepath.Join(dir, files[0]))
		files = files[1:]
	}
	s.log().Info("backup stored", "box", name, "file", file, "bytes", len(b))
	w.WriteHeader(http.StatusCreated)
}

func backupFiles(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// BoxView is one box on the status page.
type BoxView struct {
	Name      string
	Serial    string
	Group     string
	Spotify   bool // Spotify login kept on the server
	SpotifyAt time.Time
	Seen      bool
	Record    Record
	Problems  []string
	Backups   []string // newest first
}

func (s *Server) boxes() []BoxView {
	var out []BoxView
	for _, e := range s.Registry.Boxes() {
		n := e.Name
		v := BoxView{Name: n, Serial: e.Serial, Group: groupOf(e)}
		if fi, err := os.Stat(s.spotifyFile(n)); err == nil {
			v.Spotify, v.SpotifyAt = true, fi.ModTime()
		}
		if b, err := os.ReadFile(filepath.Join(s.boxDir(n), "status.json")); err == nil && json.Unmarshal(b, &v.Record) == nil {
			v.Seen = true
			v.Problems = Problems(v.Record)
		}
		files, _ := backupFiles(filepath.Join(s.boxDir(n), "backups"))
		for i := len(files) - 1; i >= 0; i-- {
			v.Backups = append(v.Backups, files[i])
		}
		out = append(out, v)
	}
	// One Spotify account plays on one device at a time (boxes that are
	// switched off do not count).
	now := s.now()
	users := map[string]int{}
	for _, v := range out {
		if v.Seen && v.Record.SpotifyUser != "" && isOnline(now, v.Record.Received) {
			users[v.Record.SpotifyUser]++
		}
	}
	for i, v := range out {
		if v.Seen && users[v.Record.SpotifyUser] > 1 && isOnline(now, v.Record.Received) {
			out[i].Problems = append(out[i].Problems, "shared_account")
		}
	}
	return out
}

// Problems lists what a parent should look at, from the last heartbeat.
func Problems(r Record) []string {
	var p []string
	if !r.SpotifyLoggedIn {
		p = append(p, "spotify")
	}
	if r.UnderVoltageNow {
		p = append(p, "undervoltage_now")
	} else if r.UnderVoltageSinceBoot {
		p = append(p, "undervoltage")
	}
	if r.TempC >= 75 {
		p = append(p, "hot")
	}
	for _, e := range r.Errors {
		if e.Level == "ERROR" && r.Received.Sub(e.Time) < 24*time.Hour {
			p = append(p, "errors")
			break
		}
	}
	return p
}

func (s *Server) listJSON(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.boxes())
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	box, file := r.PathValue("box"), r.PathValue("file")
	if _, known := s.Registry.Get(box); !known || !regexp.MustCompile(`^\d{8}T\d{6}Z\.json$`).MatchString(file) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="boxify-%s-%s"`, box, file))
	http.ServeFile(w, r, filepath.Join(s.boxDir(box), "backups", file))
}

func (s *Server) writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return writeFileAtomic(path, b)
}

func writeFileAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return errors.Join(err)
	}
	return nil
}
