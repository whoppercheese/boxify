package companion

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/whoppercheese/boxify/internal/store"
)

// A sync group shares one card library: a card taught on one box is known
// on all boxes of the group, a deleted card disappears everywhere. Per card
// the newest change wins; deletions are kept with their time (tombstones),
// so a box that was off cannot bring a deleted card back.

const (
	trashDays    = 30
	tombstoneAge = 365 * 24 * time.Hour
)

// Tomb is a deleted card; Card is kept for the trash.
type Tomb struct {
	Time time.Time   `json:"time"`
	Card *store.Card `json:"card,omitempty"`
	By   string      `json:"by,omitempty"`
}

// Conflict: a box joined with a card that differs from the group's.
type Conflict struct {
	ID   string     `json:"id"`
	Box  string     `json:"box"`
	Card store.Card `json:"card"` // the box's version
	Time time.Time  `json:"time"`
}

// Library is a group's cards.
type Library struct {
	Cards     map[string]store.Card `json:"cards"`
	Deleted   map[string]Tomb       `json:"deleted"`
	Members   map[string]time.Time  `json:"members"` // box → last sync
	Conflicts []Conflict            `json:"conflicts,omitempty"`
}

type groupsFile struct {
	Groups map[string]GroupConfig `json:"groups"`
}

// GroupConfig is the setting of a group.
type GroupConfig struct {
	Sync bool `json:"sync"`
}

func (s *Server) groupsPath() string { return filepath.Join(s.Dir, "groups.json") }

func (s *Server) libPath(g string) string {
	return filepath.Join(s.Dir, "groups", g, "library.json")
}

// groupsLocked reads the group settings; s.mu must be held.
func (s *Server) groupsLocked() map[string]GroupConfig {
	var f groupsFile
	if b, err := os.ReadFile(s.groupsPath()); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	if f.Groups == nil {
		f.Groups = map[string]GroupConfig{}
	}
	if _, ok := f.Groups[DefaultGroup]; !ok {
		f.Groups[DefaultGroup] = GroupConfig{}
	}
	for _, b := range s.Registry.Boxes() {
		if _, ok := f.Groups[groupOf(b)]; !ok {
			f.Groups[groupOf(b)] = GroupConfig{}
		}
	}
	return f.Groups
}

func (s *Server) saveGroupsLocked(g map[string]GroupConfig) error {
	b, _ := json.MarshalIndent(groupsFile{Groups: g}, "", "  ")
	return writeFileAtomic(s.groupsPath(), b)
}

func groupOf(b BoxEntry) string {
	if b.Group == "" {
		return DefaultGroup
	}
	return b.Group
}

func (s *Server) loadLibLocked(g string) *Library {
	lib := &Library{}
	if b, err := os.ReadFile(s.libPath(g)); err == nil {
		_ = json.Unmarshal(b, lib)
	}
	if lib.Cards == nil {
		lib.Cards = map[string]store.Card{}
	}
	if lib.Deleted == nil {
		lib.Deleted = map[string]Tomb{}
	}
	if lib.Members == nil {
		lib.Members = map[string]time.Time{}
	}
	return lib
}

func (s *Server) saveLibLocked(g string, lib *Library) error {
	if err := os.MkdirAll(filepath.Dir(s.libPath(g)), 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(lib, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.libPath(g), b)
}

// syncEnabled tells whether the box's group keeps cards in sync.
func (s *Server) syncEnabled(box string) (string, bool) {
	e, ok := s.Registry.Get(box)
	if !ok {
		return "", false
	}
	g := groupOf(e)
	s.mu.Lock()
	defer s.mu.Unlock()
	return g, s.groupsLocked()[g].Sync
}

// merge takes a box's cards into the library. A box joining the group
// brings its cards in; cards with the same ID but other content become
// conflicts for the admin (the group's version stays meanwhile).
func (lib *Library) merge(box string, st store.SyncState, now time.Time) {
	_, member := lib.Members[box]
	for _, c := range st.Cards {
		c.Broken = false // per box
		if t, gone := lib.Deleted[c.ID]; gone && !c.Updated.After(t.Time) {
			continue
		}
		lc, ok := lib.Cards[c.ID]
		switch {
		case !ok:
			lib.Cards[c.ID] = c
			delete(lib.Deleted, c.ID)
		case lc.SameContent(c):
			if c.Updated.After(lc.Updated) {
				lib.Cards[c.ID] = c
			}
		case !member:
			lib.addConflict(Conflict{ID: c.ID, Box: box, Card: c, Time: now})
		case c.Updated.After(lc.Updated):
			lib.Cards[c.ID] = c
		}
	}
	for id, t := range st.Deleted {
		if lc, ok := lib.Cards[id]; ok && !lc.Updated.After(t) {
			card := lc
			lib.Deleted[id] = Tomb{Time: t, Card: &card, By: box}
			delete(lib.Cards, id)
		} else if old, gone := lib.Deleted[id]; !ok && (!gone || t.After(old.Time)) {
			old.Time = t
			lib.Deleted[id] = old
		}
	}
	for id, t := range lib.Deleted {
		if now.Sub(t.Time) > tombstoneAge {
			delete(lib.Deleted, id)
		}
	}
	lib.Members[box] = now
}

func (lib *Library) addConflict(c Conflict) {
	for i, o := range lib.Conflicts {
		if o.ID == c.ID && o.Box == c.Box {
			lib.Conflicts[i] = c
			return
		}
	}
	lib.Conflicts = append(lib.Conflicts, c)
}

func (lib *Library) state() store.SyncState {
	st := store.SyncState{Cards: make([]store.Card, 0, len(lib.Cards)), Deleted: map[string]time.Time{}}
	for _, c := range lib.Cards {
		st.Cards = append(st.Cards, c)
	}
	sort.Slice(st.Cards, func(i, j int) bool { return st.Cards[i].ID < st.Cards[j].ID })
	for id, t := range lib.Deleted {
		st.Deleted[id] = t.Time
	}
	return st
}

// SyncResponse answers POST /api/v1/sync.
type SyncResponse struct {
	Sync    bool             `json:"sync"`
	Group   string           `json:"group,omitempty"`
	Library *store.SyncState `json:"library,omitempty"`
}

func (s *Server) syncCards(w http.ResponseWriter, r *http.Request, name string) {
	g, on := s.syncEnabled(name)
	if !on {
		writeJSONResp(w, http.StatusOK, SyncResponse{Sync: false})
		return
	}
	var st store.SyncState
	if err := json.NewDecoder(r.Body).Decode(&st); err != nil {
		http.Error(w, "bad sync state: "+err.Error(), http.StatusBadRequest)
		return
	}
	for _, c := range st.Cards {
		if err := c.Validate(); err != nil {
			http.Error(w, "card "+c.ID+": "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	s.mu.Lock()
	lib := s.loadLibLocked(g)
	before := len(lib.Cards)
	lib.merge(name, st, s.now().UTC())
	err := s.saveLibLocked(g, lib)
	out := lib.state()
	s.mu.Unlock()
	if err != nil {
		s.log().Error("store library", "group", g, "err", err)
		http.Error(w, "storage error", http.StatusInternalServerError)
		return
	}
	if len(lib.Cards) != before {
		s.log().Info("library changed", "group", g, "box", name, "cards", len(lib.Cards))
	}
	writeJSONResp(w, http.StatusOK, SyncResponse{Sync: true, Group: g, Library: &out})
}

// GroupView is a group on the status page.
type GroupView struct {
	Name      string
	Sync      bool
	Boxes     []string
	Cards     int
	Conflicts []ConflictView
	Trash     []TrashView
}

type ConflictView struct {
	Index         int
	ID, Box       string
	Theirs, Group string // titles
}

type TrashView struct {
	ID, Title, By string
	Time          time.Time
}

func cardLabel(c store.Card) string {
	switch {
	case c.Kind == store.KindCommand:
		return c.Command
	case c.Title != "":
		return c.Title
	}
	return c.URI
}

func (s *Server) groupViews() []GroupView {
	boxes := s.Registry.Boxes()
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	var out []GroupView
	for name, cfg := range s.groupsLocked() {
		v := GroupView{Name: name, Sync: cfg.Sync}
		for _, b := range boxes {
			if groupOf(b) == name {
				v.Boxes = append(v.Boxes, b.Name)
			}
		}
		lib := s.loadLibLocked(name)
		v.Cards = len(lib.Cards)
		for i, c := range lib.Conflicts {
			v.Conflicts = append(v.Conflicts, ConflictView{Index: i, ID: c.ID, Box: c.Box, Theirs: cardLabel(c.Card), Group: cardLabel(lib.Cards[c.ID])})
		}
		for id, t := range lib.Deleted {
			if t.Card != nil && now.Sub(t.Time) < trashDays*24*time.Hour {
				v.Trash = append(v.Trash, TrashView{ID: id, Title: cardLabel(*t.Card), By: t.By, Time: t.Time})
			}
		}
		sort.Slice(v.Trash, func(i, j int) bool { return v.Trash[i].Time.After(v.Trash[j].Time) })
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// --- status page actions

func (s *Server) setGroupSync(w http.ResponseWriter, r *http.Request) {
	g := r.PathValue("group")
	s.mu.Lock()
	groups := s.groupsLocked()
	if _, ok := groups[g]; !ok {
		s.mu.Unlock()
		redirectMsg(w, r, "gone")
		return
	}
	groups[g] = GroupConfig{Sync: r.FormValue("sync") == "on"}
	err := s.saveGroupsLocked(groups)
	s.mu.Unlock()
	if err != nil {
		redirectMsg(w, r, "error")
		return
	}
	s.log().Info("group sync", "group", g, "sync", groups[g].Sync)
	redirectMsg(w, r, "saved")
}

func (s *Server) setBoxGroup(w http.ResponseWriter, r *http.Request) {
	g := r.FormValue("new")
	if g == "" {
		g = r.FormValue("group")
	}
	if !boxNameRE.MatchString(g) {
		redirectMsg(w, r, "badname")
		return
	}
	if err := s.Registry.SetGroup(r.PathValue("box"), g); err != nil {
		redirectMsg(w, r, "gone")
		return
	}
	redirectMsg(w, r, "saved")
}

// resolve a conflict: "theirs" takes the box's version, "ours" keeps the
// group's. Either way the chosen version becomes the newest, so every box
// takes it over.
func (s *Server) resolveConflict(w http.ResponseWriter, r *http.Request) {
	g := r.PathValue("group")
	s.mu.Lock()
	defer s.mu.Unlock()
	lib := s.loadLibLocked(g)
	id, box := r.FormValue("id"), r.FormValue("box")
	idx := -1
	for i, c := range lib.Conflicts {
		if c.ID == id && c.Box == box {
			idx = i
		}
	}
	if idx < 0 {
		redirectMsg(w, r, "gone")
		return
	}
	c := lib.Conflicts[idx]
	chosen, ok := lib.Cards[c.ID]
	if r.FormValue("take") == "theirs" || !ok {
		chosen = c.Card
	}
	chosen.Updated = s.now().UTC()
	lib.Cards[c.ID] = chosen
	delete(lib.Deleted, c.ID)
	lib.Conflicts = append(lib.Conflicts[:idx], lib.Conflicts[idx+1:]...)
	if err := s.saveLibLocked(g, lib); err != nil {
		redirectMsg(w, r, "error")
		return
	}
	redirectMsg(w, r, "saved")
}

func (s *Server) restoreCard(w http.ResponseWriter, r *http.Request) {
	g, id := r.PathValue("group"), r.FormValue("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	lib := s.loadLibLocked(g)
	t, ok := lib.Deleted[id]
	if !ok || t.Card == nil {
		redirectMsg(w, r, "gone")
		return
	}
	c := *t.Card
	c.Updated = s.now().UTC() // newer than the deletion: every box takes it back
	lib.Cards[id] = c
	delete(lib.Deleted, id)
	if err := s.saveLibLocked(g, lib); err != nil {
		redirectMsg(w, r, "error")
		return
	}
	s.log().Info("card restored from trash", "group", g, "card", id)
	redirectMsg(w, r, "restored")
}

var errNoBox = errors.New("no such box")

// SetGroup moves a box to another sync group.
func (r *Registry) SetGroup(name, group string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.indexLocked(name)
	if i < 0 {
		return errNoBox
	}
	r.boxes[i].Group = group
	return r.saveLocked()
}

// Rename gives a box another name (its token stays valid).
func (r *Registry) Rename(old, name string) error {
	if !boxNameRE.MatchString(name) {
		return errors.New("invalid name")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.indexLocked(old)
	if i < 0 {
		return errNoBox
	}
	if r.indexLocked(name) >= 0 {
		return errBoxExists
	}
	r.boxes[i].Name = name
	return r.saveLocked()
}

// renameBox renames a box with its status, backups and Spotify login, and
// in its group's library.
func (s *Server) renameBox(w http.ResponseWriter, r *http.Request) {
	switch err := s.rename(r.PathValue("box"), r.FormValue("name")); {
	case errors.Is(err, errNoBox):
		redirectMsg(w, r, "gone")
	case errors.Is(err, errBoxExists):
		redirectMsg(w, r, "exists")
	case errors.Is(err, errBadName):
		redirectMsg(w, r, "badname")
	case err != nil:
		redirectMsg(w, r, "error")
	default:
		redirectMsg(w, r, "saved")
	}
}

// nameFromBox: the box was renamed in its web page (POST /api/v1/name).
func (s *Server) nameFromBox(w http.ResponseWriter, r *http.Request, box string) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	switch err := s.rename(box, req.Name); {
	case errors.Is(err, errBoxExists):
		http.Error(w, "name taken", http.StatusConflict)
	case errors.Is(err, errBadName):
		http.Error(w, "invalid name", http.StatusBadRequest)
	case err != nil:
		http.Error(w, "error", http.StatusInternalServerError)
	default:
		writeJSONResp(w, http.StatusOK, map[string]string{"name": req.Name})
	}
}

var errBadName = errors.New("invalid name")

// rename gives a box a new name: registry, data, group, notifications.
// The box takes the name over with its next report.
func (s *Server) rename(old, name string) error {
	e, ok := s.Registry.Get(old)
	if !ok {
		return errNoBox
	}
	if name == old {
		return nil
	}
	switch err := s.Registry.Rename(old, name); {
	case errors.Is(err, errBoxExists):
		return err
	case err != nil && err.Error() == "invalid name":
		return errBadName
	case err != nil:
		return err
	}
	s.mu.Lock()
	if _, err := os.Stat(s.boxDir(name)); err == nil { // left over from a removed box
		os.Rename(s.boxDir(name), s.boxDir(name)+".old-"+s.now().UTC().Format("20060102T150405"))
	}
	if err := os.Rename(s.boxDir(old), s.boxDir(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log().Error("rename box data", "err", err)
	}
	g := groupOf(e)
	lib := s.loadLibLocked(g)
	if t, ok := lib.Members[old]; ok {
		delete(lib.Members, old)
		lib.Members[name] = t
		for i := range lib.Conflicts {
			if lib.Conflicts[i].Box == old {
				lib.Conflicts[i].Box = name
			}
		}
		s.saveLibLocked(g, lib)
	}
	s.mu.Unlock()
	if s.Notify != nil {
		s.Notify.Rename(old, name)
	}
	s.log().Info("box renamed", "from", old, "to", name)
	return nil
}
