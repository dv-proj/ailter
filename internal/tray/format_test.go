package tray_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/tray/icons"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

func cfg(name string, mode mode.Mode) wire.ConfigStatus {
	return wire.ConfigStatus{Name: name, Listen: "127.0.0.1:8787", Upstream: "https://api.z.ai/v1", Mode: mode, Requests: 12, Redacted: 5}
}

func TestFormatDuration(t *testing.T) {
	for sec, want := range map[int64]string{
		-5: "0s", 0: "0s", 42: "42s", 60: "1m", 300: "5m", 3599: "59m",
		3600: "1h", 7500: "2h 5m", 86399: "23h 59m", 86400: "1d", 97200: "1d 3h", 3*86400 + 4*3600: "3d 4h",
	} {
		if got := tray.FormatDuration(sec); got != want {
			t.Errorf("FormatDuration(%d) = %q, want %q", sec, got, want)
		}
	}
}

func TestBuildMenuRunning(t *testing.T) {
	st := &wire.Status{Version: ver10, UptimeS: 7500, Configs: []wire.ConfigStatus{cfg(nameZai, mode.Enforce), cfg("kimi", mode.Enforce)}}
	m := tray.BuildMenu(tray.State{Running: true, Status: st}, true)
	if m.Header != vocab.ProductName+" 1.0: running (up 2h 5m)" {
		t.Fatalf("header %q", m.Header)
	}
	if m.Configs[0] != "zai  127.0.0.1:8787 -> api.z.ai  12 req, 5 redacted" {
		t.Fatalf("line %q", m.Configs[0])
	}
	if m.Icon != icons.Running || m.ShowLaunch {
		t.Fatalf("icon %v launch %v", m.Icon, m.ShowLaunch)
	}
	if m.Tooltip != vocab.ProductName+": 2 upstreams, 10 redacted" {
		t.Fatalf(fmtTooltip, m.Tooltip)
	}
}

func TestBuildMenuStopped(t *testing.T) {
	m := tray.BuildMenu(tray.State{}, true)
	if m.Header != vocab.ProductName+": stopped" || m.Tooltip != vocab.ProductName+": stopped" || m.Icon != icons.Stopped || !m.ShowLaunch || m.ShowStop || len(m.Configs) != 0 {
		t.Fatalf(fmtPlusV, m)
	}
	if tray.BuildMenu(tray.State{}, false).ShowLaunch {
		t.Fatal("launch shown without a launch plan")
	}
}

func TestBuildMenuDryRun(t *testing.T) {
	st := &wire.Status{Configs: []wire.ConfigStatus{cfg("a", mode.Enforce), cfg("b", mode.DryRun)}}
	m := tray.BuildMenu(tray.State{Running: true, Status: st}, true)
	if m.Icon != icons.DryRun {
		t.Fatalf("icon %v", m.Icon)
	}
	if !strings.Contains(m.Configs[1], "  [dry_run]  ") || strings.Contains(m.Configs[0], "dry_run") {
		t.Fatalf("lines %q", m.Configs)
	}
	if !strings.HasSuffix(m.Tooltip, "(dry_run)") {
		t.Fatalf(fmtTooltip, m.Tooltip)
	}
	if m.Header != vocab.ProductName+": running (up 0s)" {
		t.Fatalf("header without version: %q", m.Header)
	}
}

func TestZeroAndOneConfig(t *testing.T) {
	m := tray.BuildMenu(tray.State{Running: true, Status: &wire.Status{}}, false)
	if len(m.Configs) != 0 || m.Tooltip != vocab.ProductName+": 0 upstreams, 0 redacted" || m.Icon != icons.Running {
		t.Fatalf(fmtPlusV, m)
	}
	one := tray.BuildMenu(tray.State{Running: true, Status: &wire.Status{Configs: []wire.ConfigStatus{cfg("a", "")}}}, false)
	if one.Tooltip != vocab.ProductName+": 1 upstream, 5 redacted" {
		t.Fatalf(fmtTooltip, one.Tooltip)
	}
}

func TestManyConfigs(t *testing.T) {
	st := &wire.Status{}
	for i := 0; i < 20; i++ {
		st.Configs = append(st.Configs, cfg(fmt.Sprintf("c%d", i), ""))
	}
	m := tray.BuildMenu(tray.State{Running: true, Status: st}, false)
	if len(m.Configs) != tray.MaxConfigLines {
		t.Fatalf("got %d lines", len(m.Configs))
	}
	if last := m.Configs[len(m.Configs)-1]; last != "... and 5 more" {
		t.Fatalf("last line %q", last)
	}
	st.Configs = st.Configs[:tray.MaxConfigLines]
	if m = tray.BuildMenu(tray.State{Running: true, Status: st}, false); strings.Contains(m.Configs[tray.MaxConfigLines-1], "more") {
		t.Fatal("exactly MaxConfigLines must not fold")
	}
}

func TestBlockedErrorsOnlyWhenNonZero(t *testing.T) {
	c := cfg("a", "")
	if l := tray.ConfigLine(c); strings.Contains(l, "blocked") || strings.Contains(l, "errors") {
		t.Fatalf("%q", l)
	}
	c.Blocked = 2
	if l := tray.ConfigLine(c); !strings.HasSuffix(l, "5 redacted, 2 blocked") {
		t.Fatalf("%q", l)
	}
	c.Errors = 1
	if l := tray.ConfigLine(c); !strings.HasSuffix(l, "2 blocked, 1 errors") {
		t.Fatalf("%q", l)
	}
	c.Blocked = 0
	if l := tray.ConfigLine(c); strings.Contains(l, "blocked") || !strings.HasSuffix(l, "5 redacted, 1 errors") {
		t.Fatalf("%q", l)
	}
}

func TestUpstreamHost(t *testing.T) {
	long := "https://" + strings.Repeat("a", 80) + ".example.com:8443/path"
	got := tray.UpstreamHost(long)
	if len([]rune(got)) != tray.MaxHostLen || !strings.HasSuffix(got, ellipsis) {
		t.Fatalf("long: %q", got)
	}
	for in, want := range map[string]string{
		"https://api.z.ai":        "api.z.ai",
		"http://localhost:9000/x": "localhost:9000",
		"not a url":               "not a url",
		"":                        "",
	} {
		if g := tray.UpstreamHost(in); g != want {
			t.Errorf("UpstreamHost(%q) = %q, want %q", in, g, want)
		}
	}
}

func TestSelectIcon(t *testing.T) {
	dry := &wire.Status{Configs: []wire.ConfigStatus{{Mode: mode.DryRun}}}
	enf := &wire.Status{Configs: []wire.ConfigStatus{{Mode: mode.Enforce}}}
	for _, c := range []struct {
		s    tray.State
		want icons.Kind
	}{
		{tray.State{}, icons.Stopped},
		{tray.State{Status: dry}, icons.Stopped},
		{tray.State{Running: true, Status: enf}, icons.Running},
		{tray.State{Running: true, Status: dry}, icons.DryRun},
		{tray.State{Running: true}, icons.Running},
	} {
		if got := tray.SelectIcon(c.s); got != c.want {
			t.Errorf("SelectIcon(%+v) = %v, want %v", c.s, got, c.want)
		}
	}
}

func TestBuildMenuOff(t *testing.T) {
	m := tray.BuildMenu(tray.State{Off: true}, true)
	if m.Header != vocab.ProductName+": status port is off (set status_listen in the config)" || m.Tooltip != vocab.ProductName+": status port is off" ||
		m.Icon != icons.Stopped || m.ShowLaunch || m.ShowStop || len(m.Configs) != 0 {
		t.Fatalf(fmtPlusV, m)
	}
}

func TestMenuConfigLoadedAndLastError(t *testing.T) {
	now := time.Now().UTC()
	st := &wire.Status{ConfigLoadedAt: now.Format(time.RFC3339)}
	m := tray.BuildMenu(tray.State{Running: true, Status: st}, false)
	if want := "Config loaded " + now.Local().Format("15:04:05"); m.Loaded != want || m.LastError != "" {
		t.Errorf("loaded %q error %q, want %q", m.Loaded, m.LastError, want)
	}
	old := now.Add(-48 * time.Hour)
	if got := tray.LoadedLine(&wire.Status{ConfigLoadedAt: old.Format(time.RFC3339)}, now); got != "Config loaded "+old.Local().Format("2006-01-02 15:04:05") {
		t.Errorf("old: %q", got)
	}
	if got := tray.LoadedLine(&wire.Status{}, now); got != "" {
		t.Errorf("no time: %q", got)
	}
	long := strings.Repeat("word\n", 60)
	st.LastError = long
	m = tray.BuildMenu(tray.State{Running: true, Status: st}, false)
	if !strings.HasPrefix(m.LastError, "Last error: word word") || strings.Contains(m.LastError, "\n") || len([]rune(m.LastError)) > len("Last error: ")+100 {
		t.Errorf("error line %q", m.LastError)
	}
	if !strings.Contains(m.Tooltip, "Last error: word") {
		t.Errorf("tooltip %q", m.Tooltip)
	}
}

func TestHeaderHost(t *testing.T) {
	st := &wire.Status{Version: ver10, UptimeS: 5, Configs: []wire.ConfigStatus{cfg(nameZai, mode.Enforce)}}
	if h := tray.Header(st); h != vocab.ProductName+" 1.0: running (up 5s)" {
		t.Errorf("no host: %q", h)
	}
	st.Host = "box"
	m := tray.BuildMenu(tray.State{Running: true, Status: st}, false)
	if m.Header != vocab.ProductName+" 1.0 on box: running (up 5s)" || !strings.HasPrefix(m.Tooltip, vocab.ProductName+" on box: ") {
		t.Errorf("header %q tooltip %q", m.Header, m.Tooltip)
	}
}
