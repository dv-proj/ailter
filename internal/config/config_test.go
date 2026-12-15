package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/modules"
	"github.com/dv-proj/ailter/internal/testcfg"
)

// Acceptance 1.
func TestOldFormat(t *testing.T) {
	c, err := config.Parse([]byte(testcfg.AllModules(`{"upstream":"https://api.z.ai","modules":{"token":"block"}}`)))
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
		{`{"bogus":1}`, bogusKey},
		{`{"modules":{"nope":"redact"}}`, "modules.nope"},
		{`{"modules":{"phone":{"params":{"zzz":1}}}}`, "zzz"},
		{`{"modules":{"phone":{"oops":1}}}`, "oops"},
		{`{"modules":{"phone":"maybe"}}`, "modules.phone.action"},
		{`{"modules":{"phone":{"priority":0}}}`, "modules.phone.priority"},
		{`{"modules":{"phone":{"label":"bad label"}}}`, "modules.phone.label"},
		{`{"modules":{"phone":{"label":"EMAIL"},"email":"redact"}}`, "duplicate label"},
		{`{"custom":[{"name":"a_b","patterns":["("]}]}`, "custom[0]"},
		{`{"custom":[{"name":"x1","patterns":["a*"]}]}`, "empty string"},
		{`{"custom":[{"name":"x1"}]}`, "custom[0]"},
		{`{"custom":[{"name":"phone","literals":["a"]}]}`, "built-in"},
		{`{"custom":[{"name":"ab","literals":["a"]},{"name":"ab","literals":["b"]}]}`, "duplicate custom"},
		{`{"modules":{"phone":"redact"},"custom":[{"name":"ab","label":"PHONE","literals":["a"]}]}`, "duplicate label"},
		{`{"allow":["re:("]}`, "allow[0]"},
		{`{"exclude":["nothing"]}`, "exclude[0]"},
		{`{"listen":"0.0.0.0:8787"}`, keyListen},
		{`{"listen":":8787"}`, keyListen},
		{`{"status_listen":"0.0.0.0:8786"}`, config.KeyStatusListen},
		{`{"status_listen":"192.168.1.5:8786"}`, "loopback"},
		{`{"status_listen":"example.com:8786"}`, "loopback"},
		{`{"status_listen":":8786"}`, config.KeyStatusListen},
		{`{"status_listen":"127.0.0.1"}`, config.KeyStatusListen},
		{`{"status_listen":"127.0.0.1:0"}`, portWord},
		{`{"status_listen":"127.0.0.1:70000"}`, portWord},
		{`{"status_listen":"127.0.0.1:http"}`, portWord},
		{`{"status_listen":""}`, config.KeyStatusListen},
		{`{"status_listen":"127.0.0.1:8787"}`, msgSameAddr},
		{`{"listen":"localhost:9000","status_listen":"127.0.0.1:9000"}`, msgSameAddr},
		{`{"upstream":"api.z.ai"}`, keyUpstream},
		{`{"mode":"loose"}`, keyMode},
		{`{"placeholder":"x{LABEL}{N}"}`, "placeholder"},
		{`{"placeholder":"[{LABEL}]"}`, "placeholder"},
		{`{"max_body_mb":0}`, "max_body_mb"},
		{`{"scan_timeout_ms":10}`, "scan_timeout_ms"},
		{`{"json":{"embedded_depth":9}}`, "json.embedded_depth"},
		{`{"log":{"level":"loud"}}`, "log.level"},
		{`{"log":{"max_mb":0}}`, "log.max_mb"},
		{`{"log":{"keep":0}}`, "log.keep"},
		{`{"log":{"keep":21}}`, "log.keep"},
		{`{"audit":{"replacements":true}}`, config.KeyAuditReplacements},
		{`{"audit":{"replacements":true,"path":""}}`, config.KeyAuditReplacements},
		{`{"log":{"replacements":true,"path":"/l/ailter.log"}}`, "replacements"}, // moved to audit, no alias
		{`{"network":{"proxy":"ftp://h:21"}}`, keyNetworkProxy},
		{`{"network":{"proxy":"h:3128"}}`, keyNetworkProxy},
		{`{"network":{"proxy":"http://"}}`, keyNetworkProxy},
		{`{"network":{"proxy":""}}`, keyNetworkProxy},
		{`{"network":{"bind":"0.0.0.0"}}`, "network.bind"},
		{`{"network":{"ca_file":"/nonexistent/ca.pem"}}`, "network.ca_file"},
		{`{"network":{"dial_timeout_ms":5}}`, "network.dial_timeout_ms"},
		{`{"network":{"bogus":1}}`, bogusKey},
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
			t.Errorf(fmtNameErr, l, err)
		}
	}
}

// Acceptance 3: flag > env > file > defaults.
func TestPrecedence(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, cfgJSONName)
	if err := os.WriteFile(file, []byte(`{"a":{"listen":"127.0.0.1:1111","upstream":"https://file.example","mode":"dry_run","log":{"level":"warn"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"AILTER_LISTEN": "127.0.0.1:2222", "AILTER_UPSTREAM": envUpstream}
	cases := []struct {
		name   string
		o      config.Overrides
		env    map[string]string
		listen string
		up     string
		mode   mode.Mode
		level  config.LogLevel
	}{
		{"defaults", config.Overrides{}, nil, addrDefault, "https://api.z.ai", mode.Enforce, config.LogLevelInfo},
		{"file", config.Overrides{Config: file}, nil, "127.0.0.1:1111", "https://file.example", mode.DryRun, config.LogLevelWarn},
		{"env over file", config.Overrides{Config: file}, env, "127.0.0.1:2222", envUpstream, mode.DryRun, config.LogLevelWarn},
		{"flag over env", config.Overrides{Config: file, Listen: "127.0.0.1:3333", Mode: valEnforce, LogLevel: "debug"}, env, "127.0.0.1:3333", envUpstream, mode.Enforce, config.LogLevelDebug},
		{"config from env", config.Overrides{}, map[string]string{"AILTER_CONFIG": file, "AILTER_MODE": valEnforce}, "127.0.0.1:1111", "https://file.example", mode.Enforce, config.LogLevelWarn},
	}
	for _, c := range cases {
		e := c.env
		if e == nil {
			e = map[string]string{}
		}
		cfg, err := config.Load(c.o, func(k string) string { return e[k] })
		if err != nil {
			t.Fatalf(fmtNameErr, c.name, err)
		}
		if cfg.Listen != c.listen || cfg.Upstream != c.up || cfg.Mode != c.mode || cfg.Log.Level != c.level {
			t.Errorf("%s: got %s %s %s %s", c.name, cfg.Listen, cfg.Upstream, cfg.Mode, cfg.Log.Level)
		}
	}
	if _, err := config.Load(config.Overrides{Mode: bogusKey}, func(string) string { return "" }); err == nil {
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
	if n := c.Network; n.Proxy != valEnv || n.Bind != "" || n.DialTimeoutMS != 10000 {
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
		c, err := config.Parse([]byte(`{"modules":{"email":"redact"},"network":{"proxy":"` + p + `","bind":"wg0"}}`))
		if err != nil {
			t.Errorf(fmtNameErr, p, err)
			continue
		}
		if len(c.Warnings()) != 0 {
			t.Errorf("%s: warnings %v", p, c.Warnings())
		}
	}
	// A partial object keeps the other defaults.
	if c, err := config.Parse([]byte(`{"network":{"bind":"Ethernet 2"}}`)); err != nil || c.Network.Proxy != valEnv {
		t.Errorf("partial: %v", err)
	}
	c, err = config.Parse([]byte(`{"modules":{"email":"redact"},"network":{"proxy":"http://bob:hunter2@proxy.corp:3128"}}`))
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
	if c, err := config.Parse([]byte(`{"modules":{"email":"redact"},"network":{"proxy":"http://bob:pw@localhost:3128"}}`)); err != nil || len(c.Warnings()) != 0 {
		t.Errorf("loopback: %v %v", err, c.Warnings())
	}
}

func TestStatusListen(t *testing.T) {
	c, err := config.Parse([]byte(`{}`))
	if err != nil || c.StatusListen != valOff {
		t.Fatalf("default must be off: %v %q", err, c.StatusListen)
	}
	for _, v := range []string{valOff, "127.0.0.1:9", "[::1]:8786", "localhost:65535", "127.0.0.2:8786"} {
		if _, err := config.Parse([]byte(`{"status_listen":"` + v + `"}`)); err != nil {
			t.Errorf("%s rejected: %v", v, err)
		}
	}
	c, err = config.Parse([]byte(`{"status_listen":"127.0.0.1:8786"}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := c.Effective()
	if !strings.Contains(string(b), `"status_listen": "127.0.0.1:8786"`) {
		t.Errorf("effective:\n%s", b)
	}
}

func writeCfg(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), cfgJSONName)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStatusListenSources(t *testing.T) {
	noEnv := func(string) string { return "" }
	src := func(c *config.Config) string {
		vals, err := c.Explain()
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vals {
			if v.Path == config.KeyStatusListen {
				return v.Value + " " + v.Source
			}
		}
		t.Fatal("status_listen not in explain")
		return ""
	}
	f := writeCfg(t, `{"a":{"listen":"127.0.0.1:1"},"b":{"listen":"127.0.0.1:2"}}`)
	all, err := config.LoadAll(config.Overrides{Config: f}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if got := src(all[0]); got != `"off" source code` {
		t.Errorf("default: %s", got)
	}
	all, err = config.LoadAll(config.Overrides{Config: f, StatusListen: valOff}, noEnv)
	if err != nil || all[0].StatusListen != valOff || all[1].StatusListen != valOff || src(all[1]) != `"off" flag -status-listen` {
		t.Errorf("flag: %v %v", err, all)
	}
	env := func(k string) string {
		if k == "AILTER_STATUS_LISTEN" {
			return "127.0.0.1:9100"
		}
		return ""
	}
	all, err = config.LoadAll(config.Overrides{Config: f}, env)
	if err != nil || all[0].StatusListen != "127.0.0.1:9100" || src(all[0]) != `"127.0.0.1:9100" env AILTER_STATUS_LISTEN` {
		t.Errorf("env: %v", err)
	}
	all, err = config.LoadAll(config.Overrides{Config: f, StatusListen: "127.0.0.1:9200"}, env)
	if err != nil || all[1].StatusListen != "127.0.0.1:9200" {
		t.Errorf("flag over env: %v", err)
	}
	if _, err = config.LoadAll(config.Overrides{Config: f, StatusListen: "0.0.0.0:9200"}, noEnv); err == nil || !strings.Contains(err.Error(), config.KeyStatusListen) {
		t.Errorf("bad flag: %v", err)
	}
}

func TestStatusListenShared(t *testing.T) {
	noEnv := func(string) string { return "" }
	load := func(body string) ([]*config.Config, error) {
		return config.LoadAll(config.Overrides{Config: writeCfg(t, body)}, noEnv)
	}
	// from _default
	all, err := load(`{"_default":{"status_listen":"127.0.0.1:9300"},"a":{"listen":"127.0.0.1:1"},"b":{"listen":"127.0.0.1:2"}}`)
	if err != nil || all[0].StatusListen != "127.0.0.1:9300" || all[1].StatusListen != "127.0.0.1:9300" {
		t.Fatalf("_default: %v", err)
	}
	// set by one config only: shared by all
	all, err = load(`{"a":{"listen":"127.0.0.1:1"},"b":{"listen":"127.0.0.1:2","status_listen":"127.0.0.1:9303"}}`)
	if err != nil || all[0].StatusListen != "127.0.0.1:9303" || all[1].StatusListen != "127.0.0.1:9303" {
		t.Fatalf("one config: %v", err)
	}
	vals, _ := all[0].Explain()
	for _, v := range vals {
		if v.Path == config.KeyStatusListen && v.Source != "b" {
			t.Errorf("source of the shared value: %q", v.Source)
		}
	}
	// the same value in both
	if _, err = load(`{"a":{"listen":"127.0.0.1:1","status_listen":"off"},"b":{"listen":"127.0.0.1:2","status_listen":"off"}}`); err != nil {
		t.Errorf("same value: %v", err)
	}
	// conflict names both configs
	_, err = load(`{"a":{"listen":"127.0.0.1:1","status_listen":"127.0.0.1:9301"},"b":{"listen":"127.0.0.1:2","status_listen":"127.0.0.1:9302"}}`)
	if err == nil || !strings.Contains(err.Error(), quotedA) || !strings.Contains(err.Error(), quotedB) || !strings.Contains(err.Error(), config.KeyStatusListen) {
		t.Errorf("conflict: %v", err)
	}
	if _, err = load(`{"a":{"listen":"127.0.0.1:1","status_listen":"off"},"b":{"listen":"127.0.0.1:2","status_listen":"127.0.0.1:9302"}}`); err == nil {
		t.Error("off vs address accepted")
	}
	// equal to the listen of another config
	_, err = load(`{"a":{"listen":"127.0.0.1:9400","status_listen":"127.0.0.1:9401"},"b":{"listen":"127.0.0.1:9401"}}`)
	if err == nil || !strings.Contains(err.Error(), msgSameAddr) || !strings.Contains(err.Error(), quotedB) {
		t.Errorf("equal to another listen: %v", err)
	}
	// off never collides
	if _, err = load(`{"a":{"listen":"127.0.0.1:8786","status_listen":"off"}}`); err != nil {
		t.Errorf("off: %v", err)
	}
	// off by default: nothing to collide with
	if _, err = load(`{"a":{"listen":"127.0.0.1:8786"}}`); err != nil {
		t.Errorf("listen on the suggested status port while the status port is off: %v", err)
	}
	// switched on: it collides with a listen
	if _, err = load(`{"_default":{"status_listen":"127.0.0.1:8786"},"a":{"listen":"127.0.0.1:1"},"b":{"listen":"127.0.0.1:8786"}}`); err == nil {
		t.Error("another config listening on the status port accepted")
	}
}

// "pass" is an internal engine action: a config may only say redact, block or off.
func TestBadActionRejected(t *testing.T) {
	for _, doc := range []string{
		`{"modules":{"token":"pass"}}`,
		`{"modules":{"phone":{"action":"bogus"}}}`,
		`{"custom":[{"name":"x1","literals":["a"],"action":"pass"}]}`,
	} {
		_, err := config.Parse([]byte(doc))
		if err == nil || !strings.Contains(err.Error(), "must be redact, block or off") {
			t.Errorf(fmtNameErr, doc, err)
		}
	}
	for _, doc := range []string{`{"mode":"x"}`, `{"log":{"level":"trace"}}`, `{"log":{"format":"yaml"}}`} {
		if _, err := config.Parse([]byte(doc)); err == nil {
			t.Errorf("%s accepted", doc)
		}
	}
}

func TestStatusShutdown(t *testing.T) {
	c, err := config.Parse([]byte(`{}`))
	if err != nil || !c.StatusShutdown {
		t.Fatalf("default must be true: %v %v", err, c.StatusShutdown)
	}
	c, err = config.Parse([]byte(`{"status_shutdown":false}`))
	if err != nil || c.StatusShutdown {
		t.Fatalf("false must load: %v %v", err, c.StatusShutdown)
	}
	vals, err := c.Explain()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range vals {
		if v.Path == config.KeyStatusShutdown {
			found = v.Value == "false"
		}
	}
	if !found {
		t.Error("status_shutdown is not in explain")
	}
}

func TestStatusShutdownShared(t *testing.T) {
	load := func(doc string) ([]*config.Config, error) {
		f := filepath.Join(t.TempDir(), "c.json")
		if err := os.WriteFile(f, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		return config.LoadAll(config.Overrides{Config: f}, func(string) string { return "" })
	}
	all, err := load(`{"a":{"listen":"127.0.0.1:1"},"b":{"listen":"127.0.0.1:2","status_shutdown":false}}`)
	if err != nil || all[0].StatusShutdown || all[1].StatusShutdown {
		t.Fatalf("one config sets it, all must follow: %v", err)
	}
	all, err = load(`{"_default":{"status_shutdown":false},"a":{"listen":"127.0.0.1:1"},"b":{"listen":"127.0.0.1:2"}}`)
	if err != nil || all[0].StatusShutdown || all[1].StatusShutdown {
		t.Fatalf("defaults block: %v", err)
	}
	_, err = load(`{"a":{"listen":"127.0.0.1:1","status_shutdown":true},"b":{"listen":"127.0.0.1:2","status_shutdown":false}}`)
	if err == nil || !strings.Contains(err.Error(), config.KeyStatusShutdown) || !strings.Contains(err.Error(), quotedA) || !strings.Contains(err.Error(), quotedB) {
		t.Errorf("disagreeing configs must fail: %v", err)
	}
}

func TestAuditFiles(t *testing.T) {
	d := filepath.Join("home", "me", "state")
	if got, want := config.AuditFile(d), filepath.Join(d, config.AuditFileName); got != want {
		t.Errorf("audit file %q, want %q", got, want)
	}
	if got, want := config.ReplacementsFile(d), filepath.Join(d, config.ReplacementsFileName); got != want {
		t.Errorf("replacements file %q, want %q", got, want)
	}
	if config.AuditFile("") != "" || config.ReplacementsFile("") != "" {
		t.Error("an empty directory must give empty file names")
	}
}

// audit.path is a directory: an existing file or a name that looks like a file is rejected.
func TestAuditPathIsDirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "old.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	named := filepath.Join(dir, "sub.log") // a directory may have any name
	if err := os.Mkdir(named, 0o700); err != nil {
		t.Fatal(err)
	}
	q := func(p string) string {
		b, _ := json.Marshal(map[string]any{"audit": map[string]string{"path": p}})
		return string(b)
	}
	for _, p := range []string{filepath.Join(dir, "audit.jsonl"), filepath.Join(dir, "A.JSON"), filepath.Join(dir, "x.log"), file} {
		_, err := config.Parse([]byte(q(p)))
		if err == nil || !strings.Contains(err.Error(), "audit.path") || !strings.Contains(err.Error(), config.AuditFileName) {
			t.Errorf("%s: %v", p, err)
		}
	}
	for _, p := range []string{dir, filepath.Join(dir, "new"), named, filepath.Join(dir, "audit")} {
		if _, err := config.Parse([]byte(q(p))); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}

func TestAuditReplacementsSetting(t *testing.T) {
	c, err := config.Parse([]byte(`{}`))
	if err != nil || c.Audit.Replacements {
		t.Fatalf("default: %v %+v", err, c.Audit)
	}
	c, err = config.Parse([]byte(`{"audit":{"path":"/l/audit","replacements":true}}`))
	if err != nil || !c.Audit.Replacements {
		t.Fatalf("on: %v %+v", err, c.Audit)
	}
	vals, err := c.Explain()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vals {
		if v.Path == config.KeyAuditReplacements {
			if v.Value != "true" {
				t.Errorf("explain value %q", v.Value)
			}
			return
		}
	}
	t.Error("audit.replacements is not in the explain output")
}

// An entity is active only when "modules" lists it; custom entities do not need the list.
func TestModulesOffUntilListed(t *testing.T) {
	c, err := config.Parse([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if w := c.Warnings(); len(w) != 1 || !strings.Contains(w[0], "no modules enabled") {
		t.Errorf("empty config: warnings %v", w)
	}
	e, _ := c.Engine(nil)
	if n := e.Names(); strings.Contains(strings.Join(n, " "), "email") || strings.Contains(strings.Join(n, " "), "phone") {
		t.Errorf("entities without the list: %v", n)
	}
	b, _ := c.Effective()
	if strings.Count(string(b), `"action": "off"`) != len(modules.Names()) || strings.Contains(string(b), `"action": "redact"`) {
		t.Errorf("effective: every entity must be off:\n%s", b)
	}
	for _, doc := range []string{
		`{"modules":{"email":"redact"}}`,
		`{"modules":{"phone":{"params":{"min_digits":7}}}}`, // params only: listed, so on
		`{"custom":[{"name":"client","literals":["x"]}]}`,
	} {
		c, err := config.Parse([]byte(doc))
		if err != nil || len(c.Warnings()) != 0 {
			t.Errorf("%s: %v %v", doc, err, c.Warnings())
		}
	}
	c, _ = config.Parse([]byte(`{"modules":{"email":"off"}}`)) // listed as off: still nothing
	if w := c.Warnings(); len(w) != 1 {
		t.Errorf("only off: warnings %v", w)
	}
	// phone defaults: 9 digits
	c, _ = config.Parse([]byte(`{"modules":{"phone":"redact"}}`))
	if b, _ := c.Effective(); !strings.Contains(string(b), `"min_digits": 9`) {
		t.Errorf("phone default:\n%s", b)
	}
}
