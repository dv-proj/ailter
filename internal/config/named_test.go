package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTmp(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNamedConfigs(t *testing.T) {
	p := writeTmp(t, `{
	  "zai": {"listen":"127.0.0.1:8787","modules":{"token":"block"}},
	  "oai": {"listen":"127.0.0.1:8788","upstream":"https://api.openai.com","mode":"dry_run"},
	  "_default": {"upstream":"https://api.z.ai","mode":"enforce","max_body_mb":8,"modules":{"phone":"redact"}}
	}`)
	all, err := LoadAll(Overrides{Config: p}, func(string) string { return "" })
	if err != nil || len(all) != 2 {
		t.Fatalf("%v %d", err, len(all))
	}
	oai, zai := all[0], all[1] // sorted by name
	if oai.Name() != "oai" || zai.Name() != "zai" {
		t.Fatalf("%s %s", oai.Name(), zai.Name())
	}
	if zai.Upstream != "https://api.z.ai" || zai.MaxBodyMB != 8 || zai.Modules["token"].Action != "block" || zai.Modules["phone"].Action != "redact" {
		t.Errorf("zai merge: %+v", zai)
	}
	if oai.Upstream != "https://api.openai.com" || oai.Mode != "dry_run" || oai.Modules["token"].Action != "" {
		t.Errorf("oai: %+v", oai)
	}
	vals, err := zai.Explain()
	if err != nil {
		t.Fatal(err)
	}
	src := map[string]string{}
	for _, v := range vals {
		src[v.Path] = v.Source
	}
	for path, want := range map[string]string{
		"listen": "zai", "upstream": "_default", "max_body_mb": "_default", "cache_mb": "source code",
		"modules.token.action": "zai", "modules.phone.action": "_default", "modules.email.action": "source code",
		"modules.token.priority": "source code",
	} {
		if src[path] != want {
			t.Errorf("%s: source %q, want %q", path, src[path], want)
		}
	}
	if _, err := Load(Overrides{Config: p}, func(string) string { return "" }); err == nil || !strings.Contains(err.Error(), "-name") {
		t.Errorf("Load with several configs: %v", err)
	}
	c, err := Load(Overrides{Config: p, Name: "oai", Mode: "enforce"}, func(string) string { return "" })
	if err != nil || c.Mode != "enforce" {
		t.Fatalf("%v", err)
	}
	vals, _ = c.Explain()
	for _, v := range vals {
		if v.Path == "mode" && v.Source != "flag -mode" {
			t.Errorf("mode source %q", v.Source)
		}
	}
}

func TestNamedConfigErrors(t *testing.T) {
	for _, c := range []struct{ doc, want string }{
		{`{"a":{"bogus":1}}`, `"a"`},
		{`{"a":{"listen":"127.0.0.1:1"},"b":{"listen":"127.0.0.1:1"}}`, "same address"},
		{`{"a":5}`, "must be an object"},
		{`{"_default":{}}`, "no configs"},
		{`{"listen":"127.0.0.1:1"}`, "must be an object"},
		{`{}`, "no configs"},
		{`{"bad name":{}}`, "must match"},
		{`{"a":{"mode":"x"}}`, "mode"},
	} {
		_, err := LoadAll(Overrides{Config: writeTmp(t, c.doc)}, func(string) string { return "" })
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.doc, err)
		}
	}
}

func TestFlatFileHint(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(p, []byte(`{"log":{"path":"x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := LoadAll(Overrides{Config: p}, func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "setting name") {
		t.Errorf("no hint: %v", err)
	}
}

func TestListenOverlap(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"127.0.0.1:8787", "127.0.0.1:8787", true},
		{"127.0.0.1:18795", "localhost:18795", true},
		{"LOCALHOST:18795", "127.0.0.1:18795", true},
		{"0.0.0.0:18795", "127.0.0.1:18795", true},
		{":18795", "localhost:18795", true},
		{"127.0.0.1:18795", "127.0.0.1:18796", false},
		{"127.0.0.1:18795", "[::1]:18795", false},
		{"127.0.0.1:0", "127.0.0.1:0", false},
	} {
		if got := listenOverlap(c.a, c.b); got != c.want {
			t.Errorf("%s vs %s: got %v", c.a, c.b, got)
		}
	}
}

func TestSameListenResolved(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	body := `{"a":{"listen":"127.0.0.1:18795"},"b":{"listen":"localhost:18795"}}`
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := LoadAll(Overrides{Config: p}, func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "same address") {
		t.Errorf("err %v", err)
	}
}

func TestOffModuleParamsValidated(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	body := `{"a":{"modules":{"phone":{"action":"off","params":{"min_digits":0}}}}}`
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadAll(Overrides{Config: p}, func(string) string { return "" })
	if err == nil {
		_, err = cfg[0].Engine(nil)
	}
	if err == nil || !strings.Contains(err.Error(), "min_digits") {
		t.Errorf("err %v", err)
	}
}

func TestEffectiveMasksUpstreamAndEmptySlices(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	body := `{"a":{"upstream":"https://user:pw@api.example.com"}}`
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(Overrides{Config: p}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	b, err := cfg.Effective()
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	if strings.Contains(out, "user:pw") || !strings.Contains(out, "https://***@api.example.com") {
		t.Errorf("upstream not masked:\n%s", out)
	}
	if strings.Contains(out, "null") {
		t.Errorf("null in effective config:\n%s", out)
	}
}
