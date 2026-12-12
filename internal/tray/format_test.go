package tray_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/tray/icons"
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
	st := &wire.Status{Version: "1.0", UptimeS: 7500, Configs: []wire.ConfigStatus{cfg("zai", mode.Enforce), cfg("kimi", mode.Enforce)}}
	m := tray.BuildMenu(tray.State{Running: true, Status: st}, true)
	if m.Header != "ailter 1.0: running (up 2h 5m)" {
		t.Fatalf("header %q", m.Header)
	}
	if m.Configs[0] != "zai  127.0.0.1:8787 -> api.z.ai  12 req, 5 redacted" {
		t.Fatalf("line %q", m.Configs[0])
	}
	if m.Icon != icons.Running || m.ShowStart {
		t.Fatalf("icon %v start %v", m.Icon, m.ShowStart)
	}
	if m.Tooltip != "ailter: 2 upstreams, 10 redacted" {
		t.Fatalf(fmtTooltip, m.Tooltip)
	}
}

func TestBuildMenuStopped(t *testing.T) {
	m := tray.BuildMenu(tray.State{}, true)
	if m.Header != "ailter: stopped" || m.Tooltip != "ailter: stopped" || m.Icon != icons.Stopped || !m.ShowStart || len(m.Configs) != 0 {
		t.Fatalf(fmtPlusV, m)
	}
	if tray.BuildMenu(tray.State{}, false).ShowStart {
		t.Fatal("start shown without the ailter binary")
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
	if m.Header != "ailter: running (up 0s)" {
		t.Fatalf("header without version: %q", m.Header)
	}
}

func TestZeroAndOneConfig(t *testing.T) {
	m := tray.BuildMenu(tray.State{Running: true, Status: &wire.Status{}}, false)
	if len(m.Configs) != 0 || m.Tooltip != "ailter: 0 upstreams, 0 redacted" || m.Icon != icons.Running {
		t.Fatalf(fmtPlusV, m)
	}
	one := tray.BuildMenu(tray.State{Running: true, Status: &wire.Status{Configs: []wire.ConfigStatus{cfg("a", "")}}}, false)
	if one.Tooltip != "ailter: 1 upstream, 5 redacted" {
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
	if len([]rune(got)) != tray.MaxHostLen || !strings.HasSuffix(got, "...") {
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
	if m.Header != "ailter: status port is off (set status_listen in the config)" || m.Tooltip != "ailter: status port is off" ||
		m.Icon != icons.Stopped || m.ShowStart || len(m.Configs) != 0 {
		t.Fatalf(fmtPlusV, m)
	}
}
