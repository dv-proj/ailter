package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/config"
)

func TestRunInit(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "a", cfgFileName)
	var out, errb bytes.Buffer
	if code := runInit([]string{flagConfig, cfg, flagLog, filepath.Join(dir, "l", xLogName), "-status-port", "8786"}, &out, &errb, noEnv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	b, _ := os.ReadFile(cfg)
	if string(b) != string(config.StarterJSON(filepath.Join(dir, "l", xLogName), 8786)) {
		t.Errorf("content %q", b)
	}
	// second run keeps the file
	if err := os.WriteFile(cfg, []byte(`{"x":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := runInit([]string{flagConfig, cfg}, &out, &errb, noEnv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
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
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(home, appName, cfgFileName)); err != nil {
		t.Error(err)
	}
	if code := runInit([]string{"-status-port", "70000"}, &out, &errb, env); code != exitConfig {
		t.Errorf("bad port: code %d", code)
	}
}

func TestReplaceConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, cfgFileName)
	old := cfgDryRun
	if err := os.WriteFile(cfg, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	nowFunc = func() time.Time { return time.Date(2026, 12, 12, 15, 4, 5, 0, time.UTC) }
	defer func() { nowFunc = time.Now }()
	var out, errb bytes.Buffer
	if code := runInit([]string{flagConfig, cfg, flagReplaceConfig}, &out, &errb, noEnv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	bak := filepath.Join(dir, "config.20261212-150405.jsonc")
	if b, _ := os.ReadFile(bak); string(b) != old {
		t.Errorf("backup %q", b)
	}
	if b, _ := os.ReadFile(cfg); string(b) != string(config.StarterJSON("", 0)) {
		t.Errorf("new config %q", b)
	}
	if !strings.Contains(out.String(), "renamed") {
		t.Errorf("output %q", out.String())
	}
	// a second replace in the same second must not clobber the first backup
	if code := runInit([]string{flagConfig, cfg, flagReplaceConfig}, &out, &errb, noEnv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "config.20261212-150405-2.jsonc")); err != nil {
		t.Error(err)
	}
	if b, _ := os.ReadFile(bak); string(b) != old {
		t.Errorf("first backup overwritten: %q", b)
	}
	// no file: nothing to rename, the config is just created
	cfg2 := filepath.Join(dir, "new", cfgFileName)
	out.Reset()
	if code := runInit([]string{flagConfig, cfg2, flagReplaceConfig}, &out, &errb, noEnv); code != exitOK || strings.Contains(out.String(), "renamed") {
		t.Errorf("code %d %q", code, out.String())
	}
	// without the flag an existing file stays as it is
	if err := os.WriteFile(cfg2, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := runInit([]string{flagConfig, cfg2}, &out, &errb, noEnv); code != exitOK {
		t.Fatal(code)
	}
	if b, _ := os.ReadFile(cfg2); string(b) != old {
		t.Errorf("edited: %q", b)
	}
}
