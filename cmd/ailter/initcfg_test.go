package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/vocab"
)

const (
	envXDG     = "XDG_CONFIG_HOME"
	envAppData = "APPDATA"
	envConfig  = string(vocab.EnvConfig)
	tinyCfg    = `{"x":{}}`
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
	if err := os.WriteFile(cfg, []byte(tinyCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := runInit([]string{flagConfig, cfg}, &out, &errb, noEnv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	if b, _ := os.ReadFile(cfg); string(b) != tinyCfg {
		t.Errorf("overwritten: %q", b)
	}
	// no -config: the per-user path from the environment
	home := t.TempDir()
	env := func(k string) string {
		if k == envXDG || k == envAppData {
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

func TestBareRun(t *testing.T) {
	for args, want := range map[string]bool{"": true, "serve": true, "serve " + flagCheck: false, flagCheck: false, "scan": false, "init": false} {
		var a []string
		if args != "" {
			a = strings.Fields(args)
		}
		if got := bareRun(a); got != want {
			t.Errorf("bareRun(%q) = %v", args, got)
		}
	}
}

func TestFirstRunConfig(t *testing.T) {
	home := t.TempDir()
	env := func(k string) string {
		if k == envXDG || k == envAppData {
			return home
		}
		return ""
	}
	cfg := filepath.Join(home, appName, cfgFileName)
	var errb bytes.Buffer
	createFirstRunConfig(&errb, env)
	b, err := os.ReadFile(cfg)
	if err != nil || string(b) != string(config.StarterJSON("", 0)) {
		t.Fatalf("not created: %v", err)
	}
	if !strings.Contains(errb.String(), cfg) {
		t.Errorf("message %q", errb.String())
	}
	if all, err := config.LoadAll(config.Overrides{}, env); err != nil || len(all) < 2 {
		t.Errorf("serve would not start the new file: %v", err)
	}
	// an existing file is kept and nothing is printed
	if err := os.WriteFile(cfg, []byte(tinyCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	errb.Reset()
	createFirstRunConfig(&errb, env)
	if b, _ := os.ReadFile(cfg); string(b) != tinyCfg || errb.Len() != 0 {
		t.Errorf("changed: %q %q", b, errb.String())
	}
}

func TestFirstRunConfigNotCreated(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(home, appName, cfgFileName)
	explicit := filepath.Join(home, "x", cfgFileName)
	env := func(k string) string {
		switch k {
		case envXDG, envAppData:
			return home
		case envConfig:
			return explicit
		}
		return ""
	}
	var errb bytes.Buffer
	createFirstRunConfig(&errb, env)
	for _, p := range []string{cfg, explicit} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s created with AILTER_CONFIG set", p)
		}
	}
	// flags or -config: run does not create the file (and does not serve: -check)
	for _, args := range [][]string{{flagCheck, "-upstream", "https://api.anthropic.com"}, {flagCheck, flagConfig, explicit}} {
		var out bytes.Buffer
		run(args, strings.NewReader(""), &out, &errb, func(k string) string {
			if k == envConfig {
				return ""
			}
			return env(k)
		})
		if _, err := os.Stat(cfg); err == nil {
			t.Errorf("%v created the config", args)
		}
	}
}

func TestFirstRunConfigFailure(t *testing.T) {
	home := t.TempDir()
	blocker := filepath.Join(home, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// the parent of the config directory is a regular file: MkdirAll fails
	env := func(k string) string {
		if k == envXDG || k == envAppData {
			return blocker
		}
		return ""
	}
	var errb bytes.Buffer
	createFirstRunConfig(&errb, env)
	if !strings.Contains(errb.String(), "warning") {
		t.Errorf("no warning: %q", errb.String())
	}
}
