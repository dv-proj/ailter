package tray_test

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
)

func testEnv(goos platform.GOOS, env map[string]string, files ...string) tray.Env {
	have := map[string]bool{}
	for _, f := range files {
		have[f] = true
	}
	return tray.Env{
		GOOS:   goos,
		Getenv: func(k string) string { return env[k] },
		Home:   "/home/u",
		Exe:    "/opt/ailter/ailter-tray",
		Exists: func(p string) bool { return have[p] },
		LookPath: func(n string) (string, error) {
			if n == "ailter" && env["PATHHIT"] != "" {
				return "/usr/bin/ailter", nil
			}
			return "", errors.New("not found")
		},
	}
}

func TestDefaults(t *testing.T) {
	o, err := tray.ParseOptions(nil, testEnv(platform.GOOSLinux, nil), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != tray.DefaultStatusAddr || o.Interval != 5*time.Second || o.Config != "" || o.Log != "" || o.Ailter != "" || o.Start {
		t.Fatalf(fmtPlusV, o)
	}
}

func TestStatusResolution(t *testing.T) {
	for _, c := range []struct {
		args []string
		env  map[string]string
		want string
	}{
		{nil, map[string]string{envStatusAddr: "127.0.0.1:9000"}, "http://127.0.0.1:9000"},
		{nil, map[string]string{envStatusAddr: ":9000"}, "http://127.0.0.1:9000"},
		{[]string{flagStatus, "http://h:1/"}, map[string]string{envStatusAddr: "x:2"}, "http://h:1"},
		{[]string{flagStatus, "10.0.0.1:7"}, nil, "http://10.0.0.1:7"},
	} {
		o, err := tray.ParseOptions(c.args, testEnv(platform.GOOSLinux, c.env), io.Discard)
		if err != nil || o.Status != c.want {
			t.Errorf("%v %v: got %q %v, want %q", c.args, c.env, o.Status, err, c.want)
		}
	}
}

func TestConfigResolution(t *testing.T) {
	// explicit flag wins over everything
	o, _ := tray.ParseOptions([]string{flagConfig, "/x.json"}, testEnv(platform.GOOSLinux, map[string]string{"AILTER_CONFIG": cfgEnvPath}), io.Discard)
	if o.Config != "/x.json" || !o.ConfigSet {
		t.Fatalf(fmtFlagPlusV, o)
	}
	// env next
	o, _ = tray.ParseOptions(nil, testEnv(platform.GOOSLinux, map[string]string{"AILTER_CONFIG": cfgEnvPath}), io.Discard)
	if o.Config != cfgEnvPath || o.ConfigSet {
		t.Fatalf("env: %+v", o)
	}
	// per-OS default only if the file exists
	o, _ = tray.ParseOptions(nil, testEnv(platform.GOOSLinux, nil, "/home/u/.config/ailter/config.jsonc"), io.Discard)
	if o.Config != "/home/u/.config/ailter/config.jsonc" {
		t.Fatalf("linux default: %+v", o)
	}
	o, _ = tray.ParseOptions(nil, testEnv(platform.GOOSWindows, map[string]string{"APPDATA": `C:\Users\u\AppData\Roaming`}, `C:\Users\u\AppData\Roaming\ailter\config.jsonc`), io.Discard)
	if o.Config != `C:\Users\u\AppData\Roaming\ailter\config.jsonc` {
		t.Fatalf("windows default: %+v", o)
	}
	o, _ = tray.ParseOptions(nil, testEnv(platform.GOOSWindows, map[string]string{"APPDATA": `C:\A`}), io.Discard)
	if o.Config != "" {
		t.Fatalf("missing file must give empty: %+v", o)
	}
}

func TestLogResolution(t *testing.T) {
	env := testEnv(platform.GOOSLinux, nil)
	var asked string
	env.LogFromConfig = func(p string) (string, error) { asked = p; return "/var/log/a.log", nil }
	o, _ := tray.ParseOptions([]string{flagConfig, cfgPath}, env, io.Discard)
	if o.Log != "/var/log/a.log" || asked != cfgPath {
		t.Fatalf("from config: %+v asked %q", o, asked)
	}
	o, _ = tray.ParseOptions([]string{flagConfig, cfgPath, "-log", "/mine.log"}, env, io.Discard)
	if o.Log != "/mine.log" {
		t.Fatalf(fmtFlagPlusV, o)
	}
	env.LogFromConfig = func(string) (string, error) { return "", errors.New("bad config") }
	o, _ = tray.ParseOptions([]string{flagConfig, cfgPath}, env, io.Discard)
	if o.Log != "" {
		t.Fatalf("failed lookup: %+v", o)
	}
	asked = ""
	env.LogFromConfig = func(p string) (string, error) { asked = p; return "x", nil }
	o, _ = tray.ParseOptions(nil, env, io.Discard)
	if asked != "" || o.Log != "" {
		t.Fatalf("no config must not load: %+v", o)
	}
}

func TestAilterResolution(t *testing.T) {
	o, _ := tray.ParseOptions(nil, testEnv(platform.GOOSLinux, nil, ailterOpt), io.Discard)
	if o.Ailter != ailterOpt {
		t.Fatalf("next to exe: %+v", o)
	}
	o, _ = tray.ParseOptions(nil, testEnv(platform.GOOSLinux, map[string]string{"PATHHIT": "1"}), io.Discard)
	if o.Ailter != "/usr/bin/ailter" {
		t.Fatalf("PATH: %+v", o)
	}
	env := testEnv(platform.GOOSWindows, nil, `C:\Apps\ailter\ailter.exe`)
	env.Exe = `C:\Apps\ailter\ailter-tray.exe`
	o, _ = tray.ParseOptions(nil, env, io.Discard)
	if o.Ailter != `C:\Apps\ailter\ailter.exe` {
		t.Fatalf("windows: %+v", o)
	}
	o, _ = tray.ParseOptions([]string{"-ailter", "/z/ailter"}, testEnv(platform.GOOSLinux, nil, ailterOpt), io.Discard)
	if o.Ailter != "/z/ailter" {
		t.Fatalf(fmtFlagPlusV, o)
	}
}

func TestOtherFlags(t *testing.T) {
	o, err := tray.ParseOptions([]string{"-start", flagInterval, "750ms", "-debug-log", "d.log", "-version"}, testEnv(platform.GOOSLinux, nil), io.Discard)
	if err != nil || !o.Start || !o.Version || o.Interval != 750*time.Millisecond || o.DebugLog != "d.log" {
		t.Fatalf("%+v %v", o, err)
	}
	for _, bad := range [][]string{{flagInterval, "0s"}, {flagInterval, "x"}, {"extra"}, {"-nope"}} {
		if _, err := tray.ParseOptions(bad, testEnv(platform.GOOSLinux, nil), io.Discard); err == nil {
			t.Errorf("%v: want error", bad)
		}
	}
}

func TestStatusFromConfig(t *testing.T) {
	cfg := func(v string, err error) func(string) (string, error) {
		return func(string) (string, error) { return v, err }
	}
	for _, c := range []struct {
		name    string
		args    []string
		env     map[string]string
		from    func(string) (string, error)
		want    string
		wantOff bool
	}{
		{"enabled", []string{flagConfig, cfgPath}, nil, cfg("127.0.0.1:9100", nil), "http://127.0.0.1:9100", false},
		{valOff, []string{flagConfig, cfgPath}, nil, cfg(valOff, nil), "", true},
		{"flag wins", []string{flagConfig, cfgPath, flagStatus, "h:1"}, nil, cfg(valOff, nil), "http://h:1", false},
		{"env wins", []string{flagConfig, cfgPath}, map[string]string{envStatusAddr: "h:2"}, cfg(valOff, nil), "http://h:2", false},
		{"load error falls back", []string{flagConfig, cfgPath}, nil, cfg("", errors.New("bad")), tray.DefaultStatusAddr, false},
		{"no config known", nil, nil, cfg(valOff, nil), tray.DefaultStatusAddr, false},
	} {
		env := testEnv(platform.GOOSLinux, c.env)
		env.StatusFromConfig = c.from
		o, err := tray.ParseOptions(c.args, env, io.Discard)
		if err != nil || o.Status != c.want || o.StatusOff != c.wantOff {
			t.Errorf("%s: got %q off=%v %v, want %q off=%v", c.name, o.Status, o.StatusOff, err, c.want, c.wantOff)
		}
	}
}
