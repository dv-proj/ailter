package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/tray"
)

func runCLI(t *testing.T, stdin string, env map[string]string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errb, func(k string) string { return env[k] })
	return code, out.String(), errb.String()
}

func writeCfg(t *testing.T, s string) string {
	p := filepath.Join(t.TempDir(), cfgJSONName)
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// Acceptance 2 (exit code and field name) and 4 (check-config).
func TestCheckConfig(t *testing.T) {
	for _, c := range []struct{ cfg, field string }{
		{`{"a":{"bogus":1}}`, bogusName},
		{`{"a":{"modules":{"nope":"redact"}}}`, "nope"},
		{`{"a":{"modules":{"phone":{"params":{"zzz":1}}}}}`, "zzz"},
		{`{"a":{"custom":[{"name":"ab","patterns":["("]}]}}`, "custom[0]"},
		{`{"a":{"modules":{"phone":{"label":"EMAIL"},"email":"redact"}}}`, "label"},
		{`{"a":{"listen":"0.0.0.0:8787"}}`, keyListen},
		{`{"a":{"status_listen":"0.0.0.0:8786"}}`, keyStatusListen},
		{`{"a":{"status_listen":"127.0.0.1:1","listen":"127.0.0.1:2"},"b":{"status_listen":"127.0.0.1:3","listen":"127.0.0.1:4"}}`, "process-wide"},
	} {
		code, _, stderr := runCLI(t, "", nil, cmdCheckConfig, flagConfig, writeCfg(t, c.cfg))
		if code != 2 || !strings.Contains(stderr, c.field) {
			t.Errorf("%s: code %d stderr %q", c.cfg, code, stderr)
		}
	}
	code, stdout, stderr := runCLI(t, "", nil, cmdCheckConfig, flagConfig, writeCfg(t, cfgTokenBlock))
	if code != 0 || !strings.Contains(stdout, `"ru_snils"`) || !strings.Contains(stdout, `"min_digits": 9`) {
		t.Errorf("code %d stdout %s stderr %s", code, stdout, stderr)
	}
	// the config path from the environment, and an invalid flag in serve
	if code, _, _ := runCLI(t, "", map[string]string{envConfig: writeCfg(t, `{"x":{"bogus":1}}`)}, cmdCheckConfig); code != 2 {
		t.Errorf("env config: %d", code)
	}
	if code, _, _ := runCLI(t, "", nil, "-mode", bogusName); code != 2 {
		t.Errorf("serve with bad mode: %d", code)
	}
	if code, _, _ := runCLI(t, "", nil, "nothing"); code != 2 {
		t.Errorf("unknown command: %d", code)
	}
}

func TestServeCheck(t *testing.T) {
	code, _, stderr := runCLI(t, "", nil, cmdServe, flagCheck, flagConfig, writeCfg(t, cfgTokenBlock))
	if code != 0 || !strings.Contains(stderr, "config ok") {
		t.Errorf("valid: code %d stderr %q", code, stderr)
	}
	code, _, stderr = runCLI(t, "", nil, flagCheck, flagConfig, writeCfg(t, `{"a":{"bogus":1}}`))
	if code != 2 || !strings.Contains(stderr, bogusName) {
		t.Errorf("invalid: code %d stderr %q", code, stderr)
	}
	// flags are validated together with the file
	if code, _, _ := runCLI(t, "", nil, flagCheck, "-listen", "0.0.0.0:8787"); code != 2 {
		t.Errorf("non-loopback listen: %d", code)
	}
	// nothing is opened: a log path that cannot exist is not touched
	cfg := writeCfg(t, `{"a":{"log":{"path":"/proc/ailter-no/x.log"}}}`)
	if code, _, stderr := runCLI(t, "", nil, flagCheck, flagConfig, cfg); code != 0 {
		t.Errorf("log path must not be opened: %d %q", code, stderr)
	}
}

func TestScan(t *testing.T) {
	scanCfg := writeCfg(t, cfgEmailPhone)
	code, stdout, stderr := runCLI(t, "a\nmail ivan@example.com tel +7 916 123-45-67\n", nil, cmdScan, flagConfig, scanCfg)
	if code != 0 || stdout != "a\nmail [EMAIL_1] tel [PHONE_1]\n" {
		t.Errorf("code %d stdout %q", code, stdout)
	}
	if !strings.Contains(stderr, "email") || !strings.Contains(stderr, "2:6") || strings.Contains(stderr, "ivan") {
		t.Errorf("table:\n%s", stderr)
	}
	_, _, stderr = runCLI(t, "mail ivan@example.com", nil, cmdScan, flagConfig, scanCfg, "-show")
	if !strings.Contains(stderr, "ivan@example.com") {
		t.Errorf("-show:\n%s", stderr)
	}
	cfg := writeCfg(t, cfgTokenBlock)
	code, _, _ = runCLI(t, "key AKIAIOSFODNN7EXAMPLE", nil, cmdScan, flagConfig, cfg)
	if code != 3 {
		t.Errorf("block exit code %d", code)
	}
	code, stdout, stderr = runCLI(t, `{"messages":[{"content":"x@y.com"}]}`, nil, cmdScan, flagConfig, scanCfg, "-json")
	if code != 0 || stdout != `{"messages":[{"content":"[EMAIL_1]"}]}` || !strings.Contains(stderr, "messages[0].content") {
		t.Errorf("json: %d %q\n%s", code, stdout, stderr)
	}
}

func TestServeExplain(t *testing.T) {
	cfg := writeCfg(t, `{"a":{"listen":"127.0.0.1:18781","modules":{"token":"block"}},"b":{"listen":"127.0.0.1:18782"},"_default":{"max_body_mb":8}}`)
	code, out, stderr := runCLI(t, "", nil, flagExplain, flagConfig, cfg)
	if code != 0 || !strings.Contains(stderr, "config ok") {
		t.Fatalf("code %d stderr %q", code, stderr)
	}
	for _, want := range []string{"[a]", "[b]", `max_body_mb = 8`, `(_default)`, `cache_mb = 64`, `(source code)`, `modules.token.action = "block"`, `(a)`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	code, out, _ = runCLI(t, "", nil, flagExplain, flagName, "b", "-listen", "127.0.0.1:18790", flagConfig, cfg)
	if code != 0 || strings.Contains(out, "[a]") || !strings.Contains(out, "(flag -listen)") {
		t.Errorf("code %d\n%s", code, out)
	}
	if code, _, stderr = runCLI(t, "", nil, flagCheck, flagName, "zz", flagConfig, cfg); code != 2 || !strings.Contains(stderr, "zz") {
		t.Errorf("unknown name: %d %q", code, stderr)
	}
	if code, _, stderr = runCLI(t, "", nil, cmdCheckConfig, flagConfig, cfg); code != 2 || !strings.Contains(stderr, flagName) {
		t.Errorf("check-config without -name: %d %q", code, stderr)
	}
}

func TestVersion(t *testing.T) {
	for _, a := range []string{"version", "-version", "--version"} {
		var out, errb bytes.Buffer
		if code := run([]string{a}, strings.NewReader(""), &out, &errb, func(string) string { return "" }); code != 0 || !strings.HasPrefix(out.String(), "ailter ") {
			t.Errorf("%s: code %d, out %q", a, code, out.String())
		}
	}
}

func TestStatusListenCLI(t *testing.T) {
	cfg := writeCfg(t, `{"a":{"listen":"127.0.0.1:18781","status_listen":"127.0.0.1:18786"}}`)
	code, out, stderr := runCLI(t, "", nil, flagExplain, flagConfig, cfg)
	if code != 0 || !strings.Contains(out, `status_listen = "127.0.0.1:18786"`) || !strings.Contains(out, "(a)") {
		t.Errorf("explain: %d\n%s%s", code, out, stderr)
	}
	code, out, _ = runCLI(t, "", map[string]string{"AILTER_STATUS_LISTEN": "off"}, flagExplain, flagConfig, cfg)
	if code != 0 || !strings.Contains(out, `status_listen = "off"`) || !strings.Contains(out, "(env AILTER_STATUS_LISTEN)") {
		t.Errorf("env: %d\n%s", code, out)
	}
	code, out, _ = runCLI(t, "", nil, flagExplain, flagConfig, cfg, flagStatusListen, "localhost:18787")
	if code != 0 || !strings.Contains(out, `status_listen = "localhost:18787"`) || !strings.Contains(out, "(flag -status-listen)") {
		t.Errorf("flag: %d\n%s", code, out)
	}
	if code, _, stderr = runCLI(t, "", nil, flagCheck, flagStatusListen, "10.0.0.1:8786"); code != 2 || !strings.Contains(stderr, keyStatusListen) {
		t.Errorf("non-loopback: %d %q", code, stderr)
	}
	if code, _, stderr = runCLI(t, "", nil, flagCheck, flagStatusListen, "127.0.0.1:8787"); code != 2 || !strings.Contains(stderr, keyStatusListen) {
		t.Errorf("equal to listen: %d %q", code, stderr)
	}
	if code, _, _ = runCLI(t, "", nil, cmdCheckConfig, flagConfig, cfg); code != 0 {
		t.Errorf("check-config: %d", code)
	}
}

// The tray starts "ailter serve -config f": the arguments it builds must be
// accepted by the proxy's own command line (the words come from one
// vocabulary, this checks the pair keeps working).
func TestTrayStartArgsAreAccepted(t *testing.T) {
	args := append(tray.StartArgs(writeCfg(t, cfgEmptyA)), flagCheck)
	if code, _, stderr := runCLI(t, "", nil, args...); code != exitOK {
		t.Errorf("%v: %d %s", args, code, stderr)
	}
}

// A config without entities filters nothing: scan leaves the text as is, serve -check
// warns, and -explain shows every entity off.
func TestNoModulesFiltersNothing(t *testing.T) {
	cfg := writeCfg(t, `{"a":{}}`)
	text := "mail ivan@example.com tel +7 916 123-45-67 key AKIAIOSFODNN7EXAMPLE"
	if code, out, _ := runCLI(t, text, nil, cmdScan, flagConfig, cfg); code != exitOK || out != text {
		t.Errorf("scan: %d %q", code, out)
	}
	code, out, stderr := runCLI(t, "", nil, flagExplain, flagConfig, cfg)
	if code != exitOK || !strings.Contains(stderr, "warning: no modules enabled, nothing is filtered") ||
		!strings.Contains(out, `modules.phone.action = "off"`) || !strings.Contains(out, `modules.email.action = "off"`) {
		t.Errorf("explain: %d\n%s\n%s", code, stderr, out)
	}
	// no config file at all: the same
	if code, out, _ := runCLI(t, text, nil, cmdScan); code != exitOK || out != text {
		t.Errorf("scan without a config: %d %q", code, out)
	}
	if _, _, stderr := runCLI(t, "", nil, flagCheck, flagListen, "127.0.0.1:18790"); !strings.Contains(stderr, "no modules enabled") {
		t.Errorf("flag-only run: %q", stderr)
	}
	// only email: a 10-digit number and a date stay, and no warning
	code, out, _ = runCLI(t, "a@b.com 1234567890 2026-12-15", nil, cmdScan, flagConfig, writeCfg(t, `{"a":{"modules":{"email":"redact"}}}`))
	if code != exitOK || out != "[EMAIL_1] 1234567890 2026-12-15" {
		t.Errorf("email only: %d %q", code, out)
	}
	// phone on: 9 or more digits, no dot as a separator, a date stays
	phone := writeCfg(t, `{"a":{"modules":{"phone":"redact"}}}`)
	for in, want := range map[string]string{
		"tel 2026-12-15":    "tel 2026-12-15",
		"+7 912.345.67.89":  "+7 912.345.67.89",
		"+7 912 345 67 89":  "[PHONE_1]",
		"tel 123456789 end": "tel [PHONE_1] end",
	} {
		if _, got, _ := runCLI(t, in, nil, cmdScan, flagConfig, phone); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// audit.path is a directory: a file-style value from an older config is refused
// by serve -check, -explain and check-config with exit 2.
func TestOldAuditFilePathRefused(t *testing.T) {
	cfg := writeCfg(t, fmt.Sprintf(`{"a":{"audit":{"path":%q}}}`, filepath.ToSlash(filepath.Join(t.TempDir(), config.AuditFileName))))
	for _, args := range [][]string{{flagCheck}, {flagExplain}, {cmdCheckConfig}} {
		code, _, stderr := runCLI(t, "", nil, append(args, flagConfig, cfg)...)
		if code != exitConfig || !strings.Contains(stderr, "audit.path") || !strings.Contains(stderr, "directory") {
			t.Errorf("%v: %d %q", args, code, stderr)
		}
	}
}
