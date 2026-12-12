package tray

import (
	"errors"
	"io"
	"testing"
	"time"
)

func testEnv(goos string, env map[string]string, files ...string) Env {
	have := map[string]bool{}
	for _, f := range files {
		have[f] = true
	}
	return Env{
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
	o, err := ParseOptions(nil, testEnv("linux", nil), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != DefaultStatusAddr || o.Interval != 5*time.Second || o.Config != "" || o.Log != "" || o.Ailter != "" || o.Start {
		t.Fatalf("%+v", o)
	}
}

func TestStatusResolution(t *testing.T) {
	for _, c := range []struct {
		args []string
		env  map[string]string
		want string
	}{
		{nil, map[string]string{"AILTER_STATUS_ADDR": "127.0.0.1:9000"}, "http://127.0.0.1:9000"},
		{nil, map[string]string{"AILTER_STATUS_ADDR": ":9000"}, "http://127.0.0.1:9000"},
		{[]string{"-status", "http://h:1/"}, map[string]string{"AILTER_STATUS_ADDR": "x:2"}, "http://h:1"},
		{[]string{"-status", "10.0.0.1:7"}, nil, "http://10.0.0.1:7"},
	} {
		o, err := ParseOptions(c.args, testEnv("linux", c.env), io.Discard)
		if err != nil || o.Status != c.want {
			t.Errorf("%v %v: got %q %v, want %q", c.args, c.env, o.Status, err, c.want)
		}
	}
}

func TestConfigResolution(t *testing.T) {
	// explicit flag wins over everything
	o, _ := ParseOptions([]string{"-config", "/x.json"}, testEnv("linux", map[string]string{"AILTER_CONFIG": "/e.json"}), io.Discard)
	if o.Config != "/x.json" || !o.ConfigSet {
		t.Fatalf("flag: %+v", o)
	}
	// env next
	o, _ = ParseOptions(nil, testEnv("linux", map[string]string{"AILTER_CONFIG": "/e.json"}), io.Discard)
	if o.Config != "/e.json" || o.ConfigSet {
		t.Fatalf("env: %+v", o)
	}
	// per-OS default only if the file exists
	o, _ = ParseOptions(nil, testEnv("linux", nil, "/home/u/.config/ailter/config.json"), io.Discard)
	if o.Config != "/home/u/.config/ailter/config.json" {
		t.Fatalf("linux default: %+v", o)
	}
	o, _ = ParseOptions(nil, testEnv("windows", map[string]string{"APPDATA": `C:\Users\u\AppData\Roaming`}, `C:\Users\u\AppData\Roaming\ailter\config.json`), io.Discard)
	if o.Config != `C:\Users\u\AppData\Roaming\ailter\config.json` {
		t.Fatalf("windows default: %+v", o)
	}
	o, _ = ParseOptions(nil, testEnv("windows", map[string]string{"APPDATA": `C:\A`}), io.Discard)
	if o.Config != "" {
		t.Fatalf("missing file must give empty: %+v", o)
	}
}

func TestLogResolution(t *testing.T) {
	env := testEnv("linux", nil)
	var asked string
	env.LogFromConfig = func(p string) (string, error) { asked = p; return "/var/log/a.log", nil }
	o, _ := ParseOptions([]string{"-config", "/c.json"}, env, io.Discard)
	if o.Log != "/var/log/a.log" || asked != "/c.json" {
		t.Fatalf("from config: %+v asked %q", o, asked)
	}
	o, _ = ParseOptions([]string{"-config", "/c.json", "-log", "/mine.log"}, env, io.Discard)
	if o.Log != "/mine.log" {
		t.Fatalf("flag: %+v", o)
	}
	env.LogFromConfig = func(string) (string, error) { return "", errors.New("bad config") }
	o, _ = ParseOptions([]string{"-config", "/c.json"}, env, io.Discard)
	if o.Log != "" {
		t.Fatalf("failed lookup: %+v", o)
	}
	asked = ""
	env.LogFromConfig = func(p string) (string, error) { asked = p; return "x", nil }
	o, _ = ParseOptions(nil, env, io.Discard)
	if asked != "" || o.Log != "" {
		t.Fatalf("no config must not load: %+v", o)
	}
}

func TestAilterResolution(t *testing.T) {
	o, _ := ParseOptions(nil, testEnv("linux", nil, "/opt/ailter/ailter"), io.Discard)
	if o.Ailter != "/opt/ailter/ailter" {
		t.Fatalf("next to exe: %+v", o)
	}
	o, _ = ParseOptions(nil, testEnv("linux", map[string]string{"PATHHIT": "1"}), io.Discard)
	if o.Ailter != "/usr/bin/ailter" {
		t.Fatalf("PATH: %+v", o)
	}
	env := testEnv("windows", nil, `C:\Apps\ailter\ailter.exe`)
	env.Exe = `C:\Apps\ailter\ailter-tray.exe`
	o, _ = ParseOptions(nil, env, io.Discard)
	if o.Ailter != `C:\Apps\ailter\ailter.exe` {
		t.Fatalf("windows: %+v", o)
	}
	o, _ = ParseOptions([]string{"-ailter", "/z/ailter"}, testEnv("linux", nil, "/opt/ailter/ailter"), io.Discard)
	if o.Ailter != "/z/ailter" {
		t.Fatalf("flag: %+v", o)
	}
}

func TestOtherFlags(t *testing.T) {
	o, err := ParseOptions([]string{"-start", "-interval", "750ms", "-debug-log", "d.log", "-version"}, testEnv("linux", nil), io.Discard)
	if err != nil || !o.Start || !o.Version || o.Interval != 750*time.Millisecond || o.DebugLog != "d.log" {
		t.Fatalf("%+v %v", o, err)
	}
	for _, bad := range [][]string{{"-interval", "0s"}, {"-interval", "x"}, {"extra"}, {"-nope"}} {
		if _, err := ParseOptions(bad, testEnv("linux", nil), io.Discard); err == nil {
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
		{"enabled", []string{"-config", "/c.json"}, nil, cfg("127.0.0.1:9100", nil), "http://127.0.0.1:9100", false},
		{"off", []string{"-config", "/c.json"}, nil, cfg("off", nil), "", true},
		{"flag wins", []string{"-config", "/c.json", "-status", "h:1"}, nil, cfg("off", nil), "http://h:1", false},
		{"env wins", []string{"-config", "/c.json"}, map[string]string{"AILTER_STATUS_ADDR": "h:2"}, cfg("off", nil), "http://h:2", false},
		{"load error falls back", []string{"-config", "/c.json"}, nil, cfg("", errors.New("bad")), DefaultStatusAddr, false},
		{"no config known", nil, nil, cfg("off", nil), DefaultStatusAddr, false},
	} {
		env := testEnv("linux", c.env)
		env.StatusFromConfig = c.from
		o, err := ParseOptions(c.args, env, io.Discard)
		if err != nil || o.Status != c.want || o.StatusOff != c.wantOff {
			t.Errorf("%s: got %q off=%v %v, want %q off=%v", c.name, o.Status, o.StatusOff, err, c.want, c.wantOff)
		}
	}
}
