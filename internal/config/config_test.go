package config

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "agent.yaml")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadDefaultsAndOverrides(t *testing.T) {
	c, err := Load(write(t, "reader:\n  type: none\nlisten: \":9000\"\nsounds:\n  command: []\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":9000" || c.Librespot.URL != "http://127.0.0.1:3678" || c.DataDir != "/data/boxify" {
		t.Fatalf("%+v", c)
	}
	if len(c.Sounds.Command) != 0 {
		t.Fatalf("sounds command not cleared: %v", c.Sounds.Command)
	}
}

func TestValidate(t *testing.T) {
	if c, err := Load(write(t, "reader:\n  type: evdev\n")); err != nil || c.Reader.Device != "auto" {
		t.Errorf("evdev without device: %v %q, want auto", err, c.Reader.Device)
	}
	if _, err := Load(write(t, "reader:\n  type: magic\n")); err == nil {
		t.Error("unknown reader accepted")
	}
	if _, err := Load(write(t, "reader: [")); err == nil {
		t.Error("broken yaml accepted")
	}
}

func TestExampleConfigIsValid(t *testing.T) {
	for _, f := range []string{"../../deploy/agent.example.yaml", "../../deploy/agent.dev.yaml"} {
		if _, err := Load(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func TestButtonKeys(t *testing.T) {
	c, err := Load(write(t, "buttons:\n  keys:\n    KEY_F1: random_card\n    \"165\": vol_up\n    KEY_STOPCD: \"\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Buttons.Enabled {
		t.Error("buttons not enabled by default")
	}
	keys, _ := c.ButtonKeys()
	if keys[59] != "random_card" || keys[165] != "vol_up" || keys[115] != "vol_up" || keys[166] != "" {
		t.Fatalf("keys = %v", keys)
	}
	for _, bad := range []string{"KEY_NOPE: next", "KEY_F1: dance", "KEY_F1: vol_set"} {
		if _, err := Load(write(t, "buttons:\n  keys:\n    "+bad+"\n")); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
