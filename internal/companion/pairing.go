package companion

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// PairRequest is what a box without a token sends (POST /api/v1/pair).
type PairRequest struct {
	Serial       string `json:"serial"`
	Hostname     string `json:"hostname"`
	AgentVersion string `json:"agent_version"`
	// Code is shown on the box and on the status page, so the admin can
	// check they approve the right box.
	Code string `json:"code"`
	// SecretHash: sha256 (hex) of a secret only the box knows. The token is
	// handed out only to whoever shows the secret.
	SecretHash string `json:"secret_sha256"`
}

// PairResult answers a box polling its request.
type PairResult struct {
	Status string `json:"status"` // pending, approved, rejected
	Name   string `json:"name,omitempty"`
	Token  string `json:"token,omitempty"`
	// Restore: the box replaces an existing one and should fetch its
	// backup.
	Restore bool `json:"restore,omitempty"`
}

type pending struct {
	ID       string
	Req      PairRequest
	Remote   string
	Created  time.Time
	KnownAs  string // box with the same serial
	Result   PairResult
	Decided  time.Time
	notified bool
}

const (
	maxPending  = 20
	pendingTTL  = 24 * time.Hour
	decidedTTL  = 15 * time.Minute // approved token can be fetched again for a while
	pairPollGap = 10 * time.Second
)

var (
	codeRE   = regexp.MustCompile(`^[0-9]{4}$`)
	hexRE    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	serialRE = regexp.MustCompile(`^[A-Za-z0-9._:-]{0,64}$`)
	hostRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,62}$`)
)

func (p PairRequest) validate() error {
	switch {
	case !codeRE.MatchString(p.Code):
		return errors.New("code must be 4 digits")
	case !hexRE.MatchString(p.SecretHash):
		return errors.New("secret_sha256 must be 64 hex digits")
	case !serialRE.MatchString(p.Serial):
		return errors.New("invalid serial")
	case p.Hostname != "" && !hostRE.MatchString(p.Hostname):
		return errors.New("invalid hostname")
	case len(p.AgentVersion) > 64:
		return errors.New("agent_version too long")
	}
	return nil
}

// expireLocked drops old requests; s.mu must be held.
func (s *Server) expireLocked(now time.Time) {
	for id, p := range s.pending {
		if now.Sub(p.Created) > pendingTTL || (!p.Decided.IsZero() && now.Sub(p.Decided) > decidedTTL) {
			delete(s.pending, id)
		}
	}
}

// pairRequest: a box asks to be added. No token needed; nothing is stored
// on disk until an admin approves.
func (s *Server) pairRequest(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req PairRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := req.validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	now := s.now()
	s.mu.Lock()
	if s.pending == nil {
		s.pending = map[string]*pending{}
	}
	s.expireLocked(now)
	for id, p := range s.pending { // same box asks again (restart): replace
		if (req.Serial != "" && p.Req.Serial == req.Serial) || p.Req.SecretHash == req.SecretHash {
			delete(s.pending, id)
		}
	}
	if len(s.pending) >= maxPending {
		s.mu.Unlock()
		http.Error(w, "too many waiting boxes", http.StatusTooManyRequests)
		return
	}
	p := &pending{ID: newSecret(8), Req: req, Remote: r.RemoteAddr, Created: now, Result: PairResult{Status: "pending"}}
	p.KnownAs, _ = s.Registry.BySerial(req.Serial)
	s.pending[p.ID] = p
	s.mu.Unlock()
	s.log().Info("box asks to be added", "hostname", req.Hostname, "code", req.Code, "known_as", p.KnownAs, "remote", r.RemoteAddr)
	if s.Notify != nil {
		go s.Notify.Pairing(context.Background(), req.Hostname, req.Code, p.KnownAs)
	}
	writeJSONResp(w, http.StatusAccepted, map[string]any{"id": p.ID, "poll_seconds": int(pairPollGap.Seconds())})
}

// pairPoll: the box asks whether it was approved, proving it sent the
// request by showing the secret.
func (s *Server) pairPoll(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req struct {
		Secret string `json:"secret"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.expireLocked(s.now())
	p, ok := s.pending[r.PathValue("id")]
	if ok && subtle.ConstantTimeCompare([]byte(hashToken(req.Secret)), []byte(p.Req.SecretHash)) != 1 {
		ok = false
	}
	var res PairResult
	if ok {
		res = p.Result
	}
	s.mu.Unlock()
	if !ok {
		http.Error(w, "unknown request", http.StatusNotFound) // the box starts over
		return
	}
	writeJSONResp(w, http.StatusOK, res)
}

// PendingView is a waiting box on the status page.
type PendingView struct {
	ID, Hostname, Code, Remote, KnownAs, AgentVersion string
	Created                                           time.Time
}

func (s *Server) pendingViews() []PendingView {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked(s.now())
	var out []PendingView
	for _, p := range s.pending {
		if p.Result.Status != "pending" {
			continue
		}
		out = append(out, PendingView{ID: p.ID, Hostname: p.Req.Hostname, Code: p.Req.Code, Remote: hostOnly(p.Remote),
			KnownAs: p.KnownAs, AgentVersion: p.Req.AgentVersion, Created: p.Created})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	return out
}

func hostOnly(addr string) string {
	if i := strings.LastIndex(addr, ":"); i > 0 {
		return strings.Trim(addr[:i], "[]")
	}
	return addr
}

// approve (status page form): name, and replace=<box> to restore/replace an
// existing box.
func (s *Server) approve(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := strings.TrimSpace(r.FormValue("name"))
	replace := r.FormValue("replace")
	s.mu.Lock()
	p, ok := s.pending[id]
	if !ok || p.Result.Status != "pending" {
		s.mu.Unlock()
		redirectMsg(w, r, "gone")
		return
	}
	req := p.Req
	s.mu.Unlock()

	var tok string
	var err error
	if replace != "" {
		name = replace
		tok, err = s.Registry.Replace(replace, req.Serial)
	} else {
		tok, err = s.Registry.Add(name, req.Serial)
	}
	switch {
	case errors.Is(err, errBoxExists):
		redirectMsg(w, r, "exists")
		return
	case err != nil && err.Error() == "invalid name":
		redirectMsg(w, r, "badname")
		return
	case err != nil:
		s.log().Error("approve box", "err", err)
		redirectMsg(w, r, "error")
		return
	}
	s.mu.Lock()
	p.Result = PairResult{Status: "approved", Name: name, Token: tok, Restore: replace != ""}
	p.Decided = s.now()
	s.mu.Unlock()
	s.log().Info("box added", "name", name, "replaced", replace != "", "code", req.Code)
	redirectMsg(w, r, "added")
}

func (s *Server) reject(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if p, ok := s.pending[r.PathValue("id")]; ok && p.Result.Status == "pending" {
		p.Result = PairResult{Status: "rejected"}
		p.Decided = s.now()
	}
	s.mu.Unlock()
	redirectMsg(w, r, "rejected")
}

// removeBox unregisters a box (its token stops working) and deletes its
// Spotify login. Status and backups stay on disk.
func (s *Server) removeBox(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("confirm") != "yes" {
		redirectMsg(w, r, "confirm")
		return
	}
	if err := s.Registry.Remove(r.PathValue("box")); err != nil {
		redirectMsg(w, r, "gone")
		return
	}
	s.mu.Lock()
	os.Remove(s.spotifyFile(r.PathValue("box"))) // a removed box's login does not stay here
	s.mu.Unlock()
	s.log().Info("box removed", "name", r.PathValue("box"))
	redirectMsg(w, r, "removed")
}

func redirectMsg(w http.ResponseWriter, r *http.Request, msg string) {
	to := "/?msg=" + url.QueryEscape(msg)
	if strings.HasPrefix(r.URL.Path, "/groups/") {
		to += "&tab=groups" // stay on the tab the form was on
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func writeJSONResp(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
