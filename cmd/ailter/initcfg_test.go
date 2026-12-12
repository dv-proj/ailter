package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/dv-proj/ailter/internal/config"
)

func TestRunInit(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "a", "config.json")
	var out, errb bytes.Buffer
	if code := runInit([]string{"-config", cfg, "-log", filepath.Join(dir, "l", "x.log"), "-status-port", "8786"}, &out, &errb, noEnv); code != exitOK {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	b, _ := os.ReadFile(cfg)
	if string(b) != string(config.StarterJSON(filepath.Join(dir, "l", "x.log"), 8786)) {
		t.Errorf("content %q", b)
	}
	// second run keeps the file
	if err := os.WriteFile(cfg, []byte(`{"x":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := runInit([]string{"-config", cfg}, &out, &errb, noEnv); code != exitOK {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if b, _ := os.ReadFile(cfg); string(b) != `{"x":{}}` {
		t.Errorf("overwritten: %q", b)
	}
	// no -config: the per-user path from the environment
	home := t.TempDir()
	env := func(k string) string {
		if k == "XDG_CONFIG_HOME" || k == "APPDATA" {
			return home
		}
		return ""
	}
	if code := runInit(nil, &out, &errb, env); code != exitOK {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(home, "ailter", "config.json")); err != nil {
		t.Error(err)
	}
	if code := runInit([]string{"-status-port", "70000"}, &out, &errb, env); code != exitConfig {
		t.Errorf("bad port: code %d", code)
	}
}
