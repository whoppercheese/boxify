package companion

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// DefaultGroup is the sync group new boxes join.
const DefaultGroup = "all"

// BoxEntry is a box known to the companion. Only the hash of its token is
// stored.
type BoxEntry struct {
	Name      string    `json:"name"`
	TokenHash string    `json:"token_sha256"`
	Serial    string    `json:"serial,omitempty"`
	Group     string    `json:"group,omitempty"`
	Added     time.Time `json:"added"`
}

// Registry is the list of boxes (boxes.json in the data directory).
type Registry struct {
	Path string

	mu    sync.Mutex
	boxes []BoxEntry
}

var errBoxExists = errors.New("a box with this name exists")

// OpenRegistry loads the registry (a missing file is an empty registry).
func OpenRegistry(path string) (*Registry, error) {
	r := &Registry{Path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	var f struct {
		Boxes []BoxEntry `json:"boxes"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	r.boxes = f.Boxes
	return r, nil
}

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

func newSecret(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	return hex.EncodeToString(b)
}

func (r *Registry) saveLocked() error {
	if r.Path == "" {
		return nil
	}
	b, err := json.MarshalIndent(map[string]any{"boxes": r.boxes}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(r.Path), 0o750); err != nil {
		return err
	}
	return writeFileAtomic(r.Path, b)
}

// ImportTokens takes over boxes from BOXIFY_BOXES (token → name). Boxes
// already in the registry are left alone. Returns the names taken over.
func (r *Registry) ImportTokens(tokens map[string]string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var added []string
	for tok, name := range tokens {
		if r.indexLocked(name) >= 0 {
			continue
		}
		r.boxes = append(r.boxes, BoxEntry{Name: name, TokenHash: hashToken(tok), Group: DefaultGroup, Added: time.Now().UTC()})
		added = append(added, name)
	}
	if len(added) == 0 {
		return nil, nil
	}
	sort.Strings(added)
	return added, r.saveLocked()
}

func (r *Registry) indexLocked(name string) int {
	for i, b := range r.boxes {
		if b.Name == name {
			return i
		}
	}
	return -1
}

// ByToken returns the name of the box with this token.
func (r *Registry) ByToken(tok string) (string, bool) {
	if tok == "" {
		return "", false
	}
	h := []byte(hashToken(tok))
	r.mu.Lock()
	defer r.mu.Unlock()
	name := ""
	for _, b := range r.boxes {
		if subtle.ConstantTimeCompare(h, []byte(b.TokenHash)) == 1 {
			name = b.Name
		}
	}
	return name, name != ""
}

// BySerial returns the box last seen with this serial number.
func (r *Registry) BySerial(serial string) (string, bool) {
	if serial == "" {
		return "", false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, b := range r.boxes {
		if b.Serial == serial {
			return b.Name, true
		}
	}
	return "", false
}

// Get returns a box by name.
func (r *Registry) Get(name string) (BoxEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := r.indexLocked(name); i >= 0 {
		return r.boxes[i], true
	}
	return BoxEntry{}, false
}

// Boxes returns all boxes sorted by name.
func (r *Registry) Boxes() []BoxEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := append([]BoxEntry(nil), r.boxes...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Add registers a new box and returns its token.
func (r *Registry) Add(name, serial string) (string, error) {
	if !boxNameRE.MatchString(name) {
		return "", errors.New("invalid name")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.indexLocked(name) >= 0 {
		return "", errBoxExists
	}
	tok := newSecret(24)
	r.clearSerialLocked(serial)
	r.boxes = append(r.boxes, BoxEntry{Name: name, TokenHash: hashToken(tok), Serial: serial, Group: DefaultGroup, Added: time.Now().UTC()})
	return tok, r.saveLocked()
}

// Replace gives an existing box a new token and serial (reflashed box or new
// hardware). The old token stops working.
func (r *Registry) Replace(name, serial string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.indexLocked(name)
	if i < 0 {
		return "", os.ErrNotExist
	}
	tok := newSecret(24)
	r.clearSerialLocked(serial)
	r.boxes[i].TokenHash = hashToken(tok)
	r.boxes[i].Serial = serial
	return tok, r.saveLocked()
}

// one serial belongs to one box
func (r *Registry) clearSerialLocked(serial string) {
	if serial == "" {
		return
	}
	for i := range r.boxes {
		if r.boxes[i].Serial == serial {
			r.boxes[i].Serial = ""
		}
	}
}

// SetSerial records the serial a box reports (first heartbeat of boxes
// taken over from BOXIFY_BOXES).
func (r *Registry) SetSerial(name, serial string) error {
	if serial == "" {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.indexLocked(name)
	if i < 0 || r.boxes[i].Serial == serial {
		return nil
	}
	r.clearSerialLocked(serial)
	r.boxes[i].Serial = serial
	return r.saveLocked()
}

// Remove deletes a box from the registry; its token stops working.
func (r *Registry) Remove(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.indexLocked(name)
	if i < 0 {
		return os.ErrNotExist
	}
	r.boxes = append(r.boxes[:i], r.boxes[i+1:]...)
	return r.saveLocked()
}
