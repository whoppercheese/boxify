package api

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing/fstest"
	"time"

	"github.com/whoppercheese/boxify/internal/phoniebox"
	"github.com/whoppercheese/boxify/internal/spotifyuri"
	"github.com/whoppercheese/boxify/internal/store"
)

var searchKinds = map[string]bool{"albums": true, "playlists": true, "shows": true, "artists": true}

// search proxies go-librespot's search: ?type=albums&q=...
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("type")
	if kind == "" {
		kind = "albums"
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if !searchKinds[kind] || q == "" || len(q) > 200 {
		writeErr(w, http.StatusBadRequest, errors.New("type (albums, playlists, shows, artists) and q are required"))
		return
	}
	items, err := s.Spotify.Search(r.Context(), kind, q, 20)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// resolve turns a pasted link or URI into a URI plus title and cover.
func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	uri, kind, err := spotifyuri.Parse(r.URL.Query().Get("link"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out := map[string]any{"uri": uri, "kind": kind}
	// The first request starts a background listing; poll briefly.
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	for {
		ct, err := s.Spotify.ContextTracks(ctx, uri)
		if err != nil {
			break // still return the URI; title/cover stay empty
		}
		if ct.Ready && (ct.Cached == ct.Length || ctx.Err() != nil) {
			out["tracks"] = ct.Length
			names := []string{}
			for _, t := range ct.Tracks {
				if t.Track == nil {
					continue
				}
				if _, ok := out["cover"]; !ok && t.Track.AlbumCoverURL != "" {
					out["cover"] = t.Track.AlbumCoverURL
				}
				if kind == "album" {
					out["title"] = t.Track.AlbumName
				}
				if len(names) < 5 {
					names = append(names, t.Track.Name)
				}
			}
			out["first_tracks"] = names
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(400 * time.Millisecond):
			continue
		}
		break
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Disposition", `attachment; filename="boxify-export.json"`)
	writeJSON(w, http.StatusOK, s.Store.Export())
}

func (s *Server) importJSON(w http.ResponseWriter, r *http.Request) {
	var req struct {
		store.Export
		Replace bool `json:"replace"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	for i := range req.Export.Cards {
		req.Export.Cards[i].Updated = time.Time{} // imported now: newer than the group's
	}
	if err := s.Store.Import(req.Export, req.Replace); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": len(req.Cards)})
}

// importPhoniebox reads a .tar or .tar.gz of a Phoniebox installation and
// returns what would be imported (preview). Applying it is a separate
// POST /api/v1/import.
func (s *Server) importPhoniebox(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<30) // audio folders may be large; we only keep small files
	fsys, err := readTar(r.Body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := phoniebox.Import(fsys)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// readTar keeps only the small files the Phoniebox importer needs.
func readTar(body io.Reader) (fstest.MapFS, error) {
	br := bufio.NewReader(body)
	var rd io.Reader = br
	if magic, _ := br.Peek(2); len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		rd = gz
	}
	tr := tar.NewReader(rd)
	fsys := fstest.MapFS{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.New("not a valid .tar or .tar.gz file")
		}
		name := strings.TrimPrefix(strings.TrimPrefix(h.Name, "./"), "/")
		if h.Typeflag != tar.TypeReg || h.Size > 64<<10 || !wanted(name) {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		fsys[name] = &fstest.MapFile{Data: b}
	}
	if len(fsys) == 0 {
		return nil, errors.New("no Phoniebox files found in the archive")
	}
	return fsys, nil
}

func wanted(name string) bool {
	return strings.Contains(name, "shared/shortcuts/") ||
		strings.HasSuffix(name, "/spotify.txt") ||
		strings.HasSuffix(name, "/folder.conf") ||
		strings.Contains(name, "settings/")
}
