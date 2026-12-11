package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/config"
)

// Acceptance 1.
func TestOldFormat(t *testing.T) {
	c, err := config.Parse([]byte(`{"upstream":"https://api.z.ai","modules":{"token":"block"}}`))
	if err != nil {
		t.Fatal(err)
	}
	e, err := c.Engine(nil)
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Join(e.Names(), " ")
	for _, want := range []string{"token=block/90", "phone=redact/20", "email=redact/80", "ip=redact/55", "uuid=pass/50"} {
		if !strings.Contains(names, want) {
			t.Errorf("missing %s in %s", want, names)
		}
	}
}

// Acceptance 2.
func TestInvalid(t *testing.T) {
	cases := []struct{ cfg, field string }{
		{`{"bogus":1}`, "bogus"},
		{`{"modules":{"nope":"redact"}}`, "modules.nope"},
		{`{"modules":{"phone":{"params":{"zzz":1}}}}`, "zzz"},
		{`{"modules":{"phone":{"oops":1}}}`, "oops"},
		{`{"modules":{"phone":"maybe"}}`, "modules.phone.action"},
		{`{"modules":{"phone":{"priority":0}}}`, "modules.phone.priority"},
		{`{"modules":{"phone":{"label":"bad label"}}}`, "modules.phone.label"},
		{`{"modules":{"phone":{"label":"EMAIL"}}}`, "duplicate label"},
		{`{"custom":[{"name":"a_b","patterns":["("]}]}`, "custom[0]"},
		{`{"custom":[{"name":"x1","patterns":["a*"]}]}`, "empty string"},
		{`{"custom":[{"name":"x1"}]}`, "custom[0]"},
		{`{"custom":[{"name":"phone","literals":["a"]}]}`, "built-in"},
		{`{"custom":[{"name":"ab","literals":["a"]},{"name":"ab","literals":["b"]}]}`, "duplicate custom"},
		{`{"custom":[{"name":"ab","label":"PHONE","literals":["a"]}]}`, "duplicate label"},
		{`{"allow":["re:("]}`, "allow[0]"},
		{`{"exclude":["nothing"]}`, "exclude[0]"},
		{`{"listen":"0.0.0.0:8787"}`, "listen"},
		{`{"listen":":8787"}`, "listen"},
		{`{"upstream":"api.z.ai"}`, "upstream"},
		{`{"mode":"loose"}`, "mode"},
		{`{"placeholder":"x{LABEL}{N}"}`, "placeholder"},
		{`{"placeholder":"[{LABEL}]"}`, "placeholder"},
		{`{"max_body_mb":0}`, "max_body_mb"},
		{`{"scan_timeout_ms":10}`, "scan_timeout_ms"},
		{`{"json":{"embedded_depth":9}}`, "json.embedded_depth"},
		{`{"log":{"level":"loud"}}`, "log.level"},
		{`{"log":{"max_mb":0}}`, "log.max_mb"},
		{`{"log":{"keep":0}}`, "log.keep"},
		{`{"log":{"keep":21}}`, "log.keep"},
		{`{"network":{"proxy":"ftp://h:21"}}`, "network.proxy"},
		{`{"network":{"proxy":"h:3128"}}`, "network.proxy"},
		{`{"network":{"proxy":"http://"}}`, "network.proxy"},
		{`{"network":{"proxy":""}}`, "network.proxy"},
		{`{"network":{"bind":"0.0.0.0"}}`, "network.bind"},
		{`{"network":{"ca_file":"/nonexistent/ca.pem"}}`, "network.ca_file"},
		{`{"network":{"dial_timeout_ms":5}}`, "network.dial_timeout_ms"},
		{`{"network":{"bogus":1}}`, "bogus"},
		{`{"modules":{"ru_inn":{"params":{"require_context":true,"context":[]}}}}`, "modules.ru_inn"},
	}
	for _, c := range cases {
		_, err := config.Parse([]byte(c.cfg))
		if err == nil {
			t.Errorf("%s: accepted", c.cfg)
			continue
		}
		if !strings.Contains(err.Error(), c.field) {
			t.Errorf("%s: error %q does not name %q", c.cfg, err, c.field)
		}
	}
	if c, err := config.Parse([]byte(`{"listen":"0.0.0.0:8787","allow_remote":true}`)); err != nil || len(c.Warnings()) == 0 {
		t.Errorf("allow_remote: err=%v", err)
	}
	for _, l := range []string{"127.0.0.1:1", "[::1]:1", "localhost:1"} {
		if _, err := config.Parse([]byte(`{"listen":"` + l + `"}`)); err != nil {
			t.Errorf("%s: %v", l, err)
		}
	}
}

// Acceptance 3: flag > env > file > defaults.
func TestPrecedence(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "c.json")
	if err := os.WriteFile(file, []byte(`{"a":{"listen":"127.0.0.1:1111","upstream":"https://file.example","mode":"dry_run","log":{"level":"warn"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"AILTER_LISTEN": "127.0.0.1:2222", "AILTER_UPSTREAM": "https://env.example"}
	getenv := func(k string) string { return env[k] }
	cases := []struct {
		name   string
		o      config.Overrides
		env    map[string]string
		listen string
		up     string
		mode   string
		level  string
	}{
		{"defaults", config.Overrides{}, nil, "127.0.0.1:8787", "https://api.z.ai", "enforce", "info"},
		{"file", config.Overrides{Config: file}, nil, "127.0.0.1:1111", "https://file.example", "dry_run", "warn"},
		{"env over file", config.Overrides{Config: file}, env, "127.0.0.1:2222", "https://env.example", "dry_run", "warn"},
		{"flag over env", config.Overrides{Config: file, Listen: "127.0.0.1:3333", Mode: "enforce", LogLevel: "debug"}, env, "127.0.0.1:3333", "https://env.example", "enforce", "debug"},
		{"config from env", config.Overrides{}, map[string]string{"AILTER_CONFIG": file, "AILTER_MODE": "enforce"}, "127.0.0.1:1111", "https://file.example", "enforce", "warn"},
	}
	for _, c := range cases {
		e := c.env
		if e == nil {
			e = map[string]string{}
		}
		_ = getenv
		cfg, err := config.Load(c.o, func(k string) string { return e[k] })
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if cfg.Listen != c.listen || cfg.Upstream != c.up || cfg.Mode != c.mode || cfg.Log.Level != c.level {
			t.Errorf("%s: got %s %s %s %s", c.name, cfg.Listen, cfg.Upstream, cfg.Mode, cfg.Log.Level)
		}
	}
	if _, err := config.Load(config.Overrides{Mode: "bogus"}, func(string) string { return "" }); err == nil {
		t.Error("bad flag value accepted")
	}
}

// Acceptance 4 (the CLI wrapper is tested in cmd/ailter).
func TestEffective(t *testing.T) {
	c, err := config.Parse([]byte(`{"modules":{"token":"block","phone":{"params":{"min_digits":7}}},"custom":[{"name":"client","literals":["x"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Effective()
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`"min_digits": 7`, `"min_entropy": 3`, `"ru_inn"`, `"require_context": true`, `"skip_private": true`,
		`"label": "CLIENT"`, `"priority": 85`, `"placeholder": "[{LABEL}_{N}]"`, `"max_body_mb": 64`, `"hex_hash"`} {
		if !strings.Contains(s, want) {
			t.Errorf("effective config misses %s\n%s", want, s)
		}
	}
	if _, err := config.Parse(b); err != nil { // the dump is itself a valid config
		t.Errorf("effective config does not reload: %v", err)
	}
}

func TestNetwork(t *testing.T) {
	c, err := config.Parse([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if n := c.Network; n.Proxy != "env" || n.Bind != "" || n.DialTimeoutMS != 10000 {
		t.Errorf("defaults: %+v", n)
	}
	pem := filepath.Join(t.TempDir(), "bad.pem")
	if err := os.WriteFile(pem, []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Parse([]byte(`{"network":{"ca_file":"` + filepath.ToSlash(pem) + `"}}`)); err == nil || !strings.Contains(err.Error(), "network.ca_file") {
		t.Errorf("unparsable ca_file: %v", err)
	}
	for _, p := range []string{"none", "http://127.0.0.1:3128", "socks5h://u:p@127.0.0.1:1080"} {
		c, err := config.Parse([]byte(`{"network":{"proxy":"` + p + `","bind":"wg0"}}`))
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if len(c.Warnings()) != 0 {
			t.Errorf("%s: warnings %v", p, c.Warnings())
		}
	}
	// A partial object keeps the other defaults.
	if c, err := config.Parse([]byte(`{"network":{"bind":"Ethernet 2"}}`)); err != nil || c.Network.Proxy != "env" {
		t.Errorf("partial: %v", err)
	}
	c, err = config.Parse([]byte(`{"network":{"proxy":"http://bob:hunter2@proxy.corp:3128"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if w := c.Warnings(); len(w) != 1 || !strings.Contains(w[0], "clear text") {
		t.Errorf("warnings = %v", w)
	}
	b, err := c.Effective()
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	if strings.Contains(out, "hunter2") || strings.Contains(out, "bob") || !strings.Contains(out, `"proxy": "http://***@proxy.corp:3128"`) {
		t.Errorf("effective proxy not masked:\n%s", out)
	}
	if !strings.Contains(out, `"dial_timeout_ms": 10000`) {
		t.Errorf("effective lacks network defaults:\n%s", out)
	}
	// http with credentials to loopback: no warning.
	if c, err := config.Parse([]byte(`{"network":{"proxy":"http://bob:pw@localhost:3128"}}`)); err != nil || len(c.Warnings()) != 0 {
		t.Errorf("loopback: %v %v", err, c.Warnings())
	}
}
