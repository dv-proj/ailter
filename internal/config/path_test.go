package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/platform"
)

func TestDefaultPathFor(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		goos       platform.GOOS
		home, want string
		env        map[string]string
	}{
		{osWindows, "", `C:\Users\u\AppData\Roaming\ailter\config.jsonc`, map[string]string{envAppData: `C:\Users\u\AppData\Roaming`}},
		{osWindows, "", `C:\A\ailter\config.jsonc`, map[string]string{envAppData: `C:\A\`}},
		{osWindows, `C:\Users\u`, "", nil},
		{osLinux, homeU, "/home/u/.config/ailter/config.jsonc", nil},
		{"darwin", "/Users/u", "/Users/u/.config/ailter/config.jsonc", nil},
		{osLinux, homeU, "/x/ailter/config.jsonc", map[string]string{envXDG: "/x"}},
		{osLinux, homeU, "/home/u/.config/ailter/config.jsonc", map[string]string{envXDG: "rel"}},
		{osLinux, "", "", nil},
	} {
		if got := config.DefaultPathFor(c.goos, env(c.env), c.home); got != c.want {
			t.Errorf("%s %v home=%q: got %q, want %q", c.goos, c.env, c.home, got, c.want)
		}
	}
}

func TestDefaultLogDirFor(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		goos       platform.GOOS
		home, want string
		env        map[string]string
	}{
		{osWindows, "", `C:\L\ailter`, map[string]string{envLocalAppData: `C:\L\`}},
		{osWindows, `C:\Users\u`, "", nil},
		{osLinux, homeU, "/home/u/.local/state/ailter", nil},
		{osLinux, homeU, "/s/ailter", map[string]string{envXDGState: "/s"}},
		{osLinux, homeU, "/home/u/.local/state/ailter", map[string]string{envXDGState: "rel"}},
		{"darwin", "/Users/u", "/Users/u/Library/Logs", nil},
		{osLinux, "", "", nil},
	} {
		if got := config.DefaultLogDirFor(c.goos, env(c.env), c.home); got != c.want {
			t.Errorf("%s %v home=%q: got %q, want %q", c.goos, c.env, c.home, got, c.want)
		}
	}
}

func TestResolvePath(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{envXDG: home, envAppData: home} // APPDATA is what Windows uses
	get := func(k string) string { return env[k] }
	if got := config.ResolvePath("", get); got != "" {
		t.Fatalf("no file yet: %q", got)
	}
	def := filepath.Join(home, "ailter", cfgFileName)
	if err := os.MkdirAll(filepath.Dir(def), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(def, []byte(`{"a":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := config.ResolvePath("", get); got != def {
		t.Fatalf("default: %q", got)
	}
	env["AILTER_CONFIG"] = "/e.json"
	if got := config.ResolvePath("", get); got != "/e.json" {
		t.Fatalf("env: %q", got)
	}
	if got := config.ResolvePath("/f.json", get); got != "/f.json" {
		t.Fatalf("flag: %q", got)
	}
}

func TestLoadAllUsesPerUserFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "ailter", cfgFileName)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"z":{"listen":"127.0.0.1:9101"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	get := func(k string) string {
		if k == envXDG || k == envAppData { // APPDATA is what Windows uses
			return dir
		}
		return ""
	}
	cfgs, err := config.LoadAll(config.Overrides{}, get)
	if err != nil || len(cfgs) != 1 || cfgs[0].Name() != "z" || cfgs[0].StatusListen != config.StatusOff {
		t.Fatalf(fmtErrCfg, err, cfgs)
	}
}

func TestStatusOffByDefault(t *testing.T) {
	none := func(string) string { return "" }
	cfgs, err := config.LoadAll(config.Overrides{Listen: "127.0.0.1:9102"}, none)
	if err != nil || cfgs[0].StatusListen != config.StatusOff {
		t.Fatalf(fmtErrCfg, err, cfgs)
	}
	// the flag switches it on
	cfgs, err = config.LoadAll(config.Overrides{Listen: "127.0.0.1:9102", StatusListen: "127.0.0.1:9103"}, none)
	if err != nil || cfgs[0].StatusListen != "127.0.0.1:9103" {
		t.Fatalf(fmtErrCfg, err, cfgs)
	}
}
