package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/dv-proj/ailter/internal/config"
)

func TestTaskArguments(t *testing.T) {
	if got := taskArguments(`C:\Users\A B\config.jsonc`); got != `serve -config "C:\Users\A B\config.jsonc" -hide-console` {
		t.Errorf(fmtGot, got)
	}
}

func TestBuildTaskXML(t *testing.T) {
	x := buildTaskXML(`PC\a&b`, `C:\x y\ailter.exe`, `C:\c.json`)
	if strings.Contains(x, "cmd.exe") {
		t.Error("cmd.exe must not be used")
	}
	for _, w := range []string{
		"<UserId>PC\\a&amp;b</UserId>", "<LogonTrigger>", "<RunLevel>LeastPrivilege</RunLevel>",
		"<Hidden>true</Hidden>", "<MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>",
		"<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>", "<StartWhenAvailable>true</StartWhenAvailable>",
		"<Interval>PT1M</Interval>", "<Count>999</Count>", `<Command>C:\x y\ailter.exe</Command>`,
		`<Arguments>serve -config &quot;C:\c.json&quot; -hide-console</Arguments>`,
	} {
		if !strings.Contains(x, w) {
			t.Errorf("missing %q", w)
		}
	}
}

func TestEncodeUTF16LE(t *testing.T) {
	b := encodeUTF16LE("aя😀")
	if b[0] != 0xFF || b[1] != 0xFE || len(b)%2 != 0 {
		t.Fatalf("bad bom/len: % x", b)
	}
	u := make([]uint16, 0, len(b)/2-1)
	for i := 2; i < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	if got := string(utf16.Decode(u)); got != "aя😀" {
		t.Errorf("got %q", got)
	}
}

func TestCheckPathAndDefaults(t *testing.T) {
	if checkPath(`C:\a"b`) == nil || checkPath(`C:\a b`) != nil {
		t.Error("checkPath")
	}
	env := map[string]string{envAppData: `/r`, "LOCALAPPDATA": `/l`}
	c, l, err := defaultPaths(func(k string) string { return env[k] })
	if err != nil || c != `/r\ailter\config.jsonc` || l != filepath.Join("/l", appName, logFileName) {
		t.Errorf("%q %q %v", c, l, err)
	}
	if _, _, err := defaultPaths(func(string) string { return "" }); err == nil {
		t.Error("want error")
	}
}

func TestParseStatusAndHealthURL(t *testing.T) {
	if got := parseTaskStatus("\"\\ailter\",\"N/A\",\"Running\"\r\n"); got != "Running" {
		t.Errorf("got %q", got)
	}
	if parseTaskStatus("nothing") != "" {
		t.Error("want empty")
	}
	if got := healthURL(":8787"); got != "http://127.0.0.1:8787/_ailter/health" {
		t.Error(got)
	}
	if got := healthURL("127.0.0.1:1"); got != "http://127.0.0.1:1/_ailter/health" {
		t.Error(got)
	}
}

type fakeSched struct {
	xml   []byte
	calls []string
	exist bool
}

func (f *fakeSched) Create(x []byte) error {
	f.xml = x
	f.calls = append(f.calls, "create")
	return nil
}
func (f *fakeSched) Run() error    { f.calls = append(f.calls, "run"); return nil }
func (f *fakeSched) End() error    { f.calls = append(f.calls, "end"); return errors.New("not running") }
func (f *fakeSched) Delete() error { f.calls = append(f.calls, "delete"); return nil }
func (f *fakeSched) Query() (string, error) {
	if !f.exist {
		return "", errors.New(missingName)
	}
	return "Status: Ready\n", nil
}

func TestInstallUninstallFlow(t *testing.T) {
	dir := t.TempDir()
	cfg, log := filepath.Join(dir, "a", cfgFileName), filepath.Join(dir, "b", xLogName)
	f := &fakeSched{}
	var out, errb bytes.Buffer
	if code := runTaskWith(f, cmdInstall, []string{flagConfig, cfg, flagLog, log, flagNow}, &out, &errb, os.Getenv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	if strings.Join(f.calls, ",") != "create,run" || len(f.xml) < 2 || f.xml[0] != 0xFF {
		t.Errorf(fmtCalls, f.calls)
	}
	if b, _ := os.ReadFile(cfg); string(b) != string(config.StarterJSON(log, 0)) {
		t.Errorf("config %q", b)
	}
	if !strings.Contains(out.String(), keyLogPath) { // the starter has the log commented
		t.Errorf("no log.path note for the starter: %s", out.String())
	}
	out.Reset()
	// existing config is never overwritten
	_ = os.WriteFile(cfg, []byte(cfgDryRun), 0o600)
	runTaskWith(f, cmdInstall, []string{flagConfig, cfg, flagLog, log}, &out, &errb, os.Getenv)
	if b, _ := os.ReadFile(cfg); string(b) != cfgDryRun {
		t.Errorf("config overwritten: %q", b)
	}
	if !strings.Contains(out.String(), keyLogPath) {
		t.Errorf("missing hint: %s", out.String())
	}
	f.calls, f.exist = nil, true
	if code := runTaskWith(f, cmdUninstall, nil, &out, &errb, os.Getenv); code != exitOK || strings.Join(f.calls, ",") != "end,delete" {
		t.Errorf("code %d calls %v", code, f.calls)
	}
}
