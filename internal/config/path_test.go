package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultPathFor(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		goos, home, want string
		env              map[string]string
	}{
		{"windows", "", `C:\Users\u\AppData\Roaming\ailter\config.json`, map[string]string{"APPDATA": `C:\Users\u\AppData\Roaming`}},
		{"windows", "", `C:\A\ailter\config.json`, map[string]string{"APPDATA": `C:\A\`}},
		{"windows", `C:\Users\u`, "", nil},
		{"linux", "/home/u", "/home/u/.config/ailter/config.json", nil},
		{"darwin", "/Users/u", "/Users/u/.config/ailter/config.json", nil},
		{"linux", "/home/u", "/x/ailter/config.json", map[string]string{"XDG_CONFIG_HOME": "/x"}},
		{"linux", "/home/u", "/home/u/.config/ailter/config.json", map[string]string{"XDG_CONFIG_HOME": "rel"}},
		{"linux", "", "", nil},
	} {
		if got := DefaultPathFor(c.goos, env(c.env), c.home); got != c.want {
			t.Errorf("%s %v home=%q: got %q, want %q", c.goos, c.env, c.home, got, c.want)
		}
	}
}

func TestResolvePath(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"XDG_CONFIG_HOME": home, "APPDATA": home} // APPDATA is what Windows uses
	get := func(k string) string { return env[k] }
	if got := ResolvePath("", get); got != "" {
		t.Fatalf("no file yet: %q", got)
	}
	def := filepath.Join(home, "ailter", "config.json")
	if err := os.MkdirAll(filepath.Dir(def), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(def, []byte(`{"a":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ResolvePath("", get); got != def {
		t.Fatalf("default: %q", got)
	}
	env["AILTER_CONFIG"] = "/e.json"
	if got := ResolvePath("", get); got != "/e.json" {
		t.Fatalf("env: %q", got)
	}
	if got := ResolvePath("/f.json", get); got != "/f.json" {
		t.Fatalf("flag: %q", got)
	}
}

func TestLoadAllUsesPerUserFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "ailter", "config.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"z":{"listen":"127.0.0.1:9101"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	get := func(k string) string {
		if k == "XDG_CONFIG_HOME" || k == "APPDATA" { // APPDATA is what Windows uses
			return dir
		}
		return ""
	}
	cfgs, err := LoadAll(Overrides{}, get)
	if err != nil || len(cfgs) != 1 || cfgs[0].Name() != "z" || cfgs[0].StatusListen != StatusOff {
		t.Fatalf("%v %+v", err, cfgs)
	}
}

func TestStatusOffByDefault(t *testing.T) {
	none := func(string) string { return "" }
	cfgs, err := LoadAll(Overrides{Listen: "127.0.0.1:9102"}, none)
	if err != nil || cfgs[0].StatusListen != StatusOff {
		t.Fatalf("%v %+v", err, cfgs)
	}
	// the flag switches it on
	cfgs, err = LoadAll(Overrides{Listen: "127.0.0.1:9102", StatusListen: "127.0.0.1:9103"}, none)
	if err != nil || cfgs[0].StatusListen != "127.0.0.1:9103" {
		t.Fatalf("%v %+v", err, cfgs)
	}
}
