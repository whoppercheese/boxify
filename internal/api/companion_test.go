package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whoppercheese/boxify/internal/companion"
)

func TestCompanionSettings(t *testing.T) {
	file := &companion.SettingsFile{Path: filepath.Join(t.TempDir(), "companion.json")}
	c := &companion.Client{Settings: file.Load, Collect: func(context.Context) companion.Heartbeat { return companion.Heartbeat{} },
		Wake: make(chan struct{}, 1)}
	srv := httptest.NewServer((&Server{Companion: c, CompanionSettings: file}).Handler())
	defer srv.Close()

	put := func(body string) (int, map[string]any) {
		req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/companion", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m map[string]any
		json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m
	}
	// URL without a token: the box asks the server to add it
	if code, m := put(`{"url":"http://srv:8090"}`); code != 200 || m["token_set"] != false {
		t.Fatalf("url without token: %d %v", code, m)
	}
	<-c.Wake
	code, m := put(`{"url":"http://srv:8090","token":"0123456789abcdef"}`)
	if code != 200 || m["url"] != "http://srv:8090" || m["token_set"] != true || m["token"] != nil {
		t.Fatalf("%d %v", code, m)
	}
	if strings.Contains(func() string { b, _ := json.Marshal(m); return string(b) }(), "0123456789abcdef") {
		t.Fatal("token sent back")
	}
	select {
	case <-c.Wake:
	default:
		t.Fatal("no wake after saving")
	}
	// same URL keeps the token
	if _, m = put(`{"url":"http://srv:8090/"}`); m["token_set"] != true || file.Load().Token != "0123456789abcdef" {
		t.Fatalf("token lost: %v", m)
	}
	// another server: the token does not belong there
	if _, m = put(`{"url":"http://other:8090"}`); m["token_set"] != false {
		t.Fatalf("token kept for another server: %v", m)
	}
	// empty URL switches off
	if _, m = put(`{"url":""}`); m["token_set"] != false || file.Load().Enabled() {
		t.Fatalf("not switched off: %v", m)
	}
}
