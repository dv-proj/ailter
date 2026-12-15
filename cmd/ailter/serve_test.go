package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/wire"
)

func noEnv(string) string { return "" }

func TestServeAllTwoConfigs(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(b)
	}))
	defer up.Close()
	dir := t.TempDir()
	logPath := filepath.ToSlash(filepath.Join(dir, logFileName))
	auditDir := filepath.ToSlash(filepath.Join(dir, auditDirName))
	body := fmt.Sprintf(`{"_default":{`+modEmail+`,"status_listen":"off","upstream":%q,"log":{"path":%q},"audit":{"path":%q}},
		"a":{"listen":"127.0.0.1:0"},"b":{"listen":"127.0.0.1:0"}}`, up.URL, logPath, auditDir)
	cfgFile := filepath.Join(dir, cfgJSONName)
	if err := os.WriteFile(cfgFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgs, err := config.LoadAll(config.Overrides{Config: cfgFile}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addrs := make(chan []net.Addr, 1)
	done := make(chan int, 1)
	var errb bytes.Buffer
	go func() { done <- serveAll(ctx, cfgs, nil, &errb, func(a []net.Addr) { addrs <- a }) }()
	var got []net.Addr
	select {
	case got = <-addrs:
	case code := <-done:
		t.Fatalf(fmtServeEarly, code, errb.String())
	case <-time.After(10 * time.Second):
		t.Fatal(msgNotReady)
	}
	if len(got) != 2 {
		t.Fatalf("addrs %v", got)
	}
	for _, a := range got {
		resp, err := http.Post(httpScheme+a.String()+"/v1/x", mimeJSON, strings.NewReader(bodyMailIvan))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		// the upstream echoes what it received: the redacted body
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), "[EMAIL_1]") {
			t.Errorf("%s: %d %s", a, resp.StatusCode, b)
		}
	}
	cancel()
	select {
	case code := <-done:
		if code != exitOK {
			t.Errorf(fmtExitOut, code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no shutdown")
	}
	lg, _ := os.ReadFile(logPath)
	if !strings.Contains(string(lg), startedMsg) || !strings.Contains(string(lg), "config=a") || !strings.Contains(string(lg), "config=b") {
		t.Errorf(fmtLog, lg)
	}
}

// auditedItem is the part of an audit item the tests read.
type auditedItem struct{ PH, FP string }

// serveOneMail runs serveAll with an audit file (detail on) and the given
// audit.replacements and audit.fingerprint settings, sends the same message twice
// and returns the audit items of the first record and the replacements file
// (empty when it was not written).
func serveOneMail(t *testing.T, replacements, fingerprint bool) (items []auditedItem, replFile string) {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) }))
	defer up.Close()
	dir := t.TempDir()
	logPath := filepath.ToSlash(filepath.Join(dir, logFileName))
	auditDir := filepath.Join(dir, auditDirName)
	cfgFile := writeCfg(t, fmt.Sprintf(`{"a":{`+modEmail+`,"status_listen":"off","listen":%q,"upstream":%q,"log":{"path":%q},"audit":{"path":%q,"detail":true,"fingerprint":%t,"replacements":%t}}}`,
		addrEphemeral, up.URL, logPath, filepath.ToSlash(auditDir), fingerprint, replacements))
	cfgs, err := config.LoadAll(config.Overrides{Config: cfgFile}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addrs := make(chan []net.Addr, 1)
	done := make(chan int, 1)
	var errb bytes.Buffer
	go func() { done <- serveAll(ctx, cfgs, nil, &errb, func(a []net.Addr) { addrs <- a }) }()
	select {
	case a := <-addrs:
		for i := 0; i < 2; i++ { // the second request repeats the first: one replacements line
			resp, err := http.Post(httpScheme+a[0].String()+"/v1/x", mimeJSON, strings.NewReader(bodyMailIvan))
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
		}
	case code := <-done:
		t.Fatalf(fmtServeEarly, code, errb.String())
	case <-time.After(10 * time.Second):
		t.Fatal(msgNotReady)
	}
	cancel()
	<-done
	var rec struct{ Items []auditedItem }
	first, _, _ := strings.Cut(readTestFile(t, config.AuditFile(auditDir)), "\n")
	if err := json.Unmarshal([]byte(first), &rec); err != nil || len(rec.Items) != 1 {
		t.Fatalf("audit %q: %v", first, err)
	}
	rpath := config.ReplacementsFile(auditDir)
	if replacements {
		if st, err := os.Stat(rpath); err != nil || (runtime.GOOS != osWindows && st.Mode().Perm() != 0o600) {
			t.Errorf("mode %v %v", st, err)
		}
		replFile = readTestFile(t, rpath)
	} else if _, err := os.Stat(rpath); err == nil {
		t.Error("the replacements file exists though the setting is off")
	}
	if strings.Contains(readTestFile(t, filepath.FromSlash(logPath)), addrIvan) {
		t.Error("the log holds the value")
	}
	return rec.Items, replFile
}

// audit.replacements: the file is named after the audit file; its codes are the fp of
// the audit items, with and without audit.fingerprint, and each item names the
// placeholder of its line. Both off: no fp.
func TestServeAllReplacements(t *testing.T) {
	for _, c := range []struct{ replacements, fingerprint bool }{{true, true}, {true, false}} {
		items, repl := serveOneMail(t, c.replacements, c.fingerprint)
		if items[0].PH != phEmail1 || len(items[0].FP) != 8 {
			t.Fatalf("%+v: item %+v", c, items[0])
		}
		if want := items[0].FP + ":email:" + items[0].PH + ":" + addrIvan + "\n"; repl != want {
			t.Errorf("%+v: replacements %q, want %q", c, repl, want)
		}
	}
	items, _ := serveOneMail(t, false, false)
	if items[0].PH != phEmail1 || items[0].FP != "" {
		t.Errorf("both off: item %+v", items[0])
	}
	if items, _ = serveOneMail(t, false, true); len(items[0].FP) != 8 {
		t.Errorf("audit fingerprint only: item %+v", items[0])
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The starter with every example switched on is accepted by serve -check; the
// replacements setting needs the audit path.
func TestServeCheckStarterAndReplacements(t *testing.T) {
	on := regexp.MustCompile(`(?m)^(\s*)// ((?:"|\{|\}|\]| ).*)$`)
	for _, logPath := range []string{filepath.ToSlash(filepath.Join(t.TempDir(), logFileName)), ""} {
		text := on.ReplaceAll(config.StarterJSON(logPath, 0), []byte("$1$2"))
		if code, _, stderr := runCLI(t, "", nil, cmdServe, flagCheck, flagConfig, writeCfg(t, string(text))); code != exitOK {
			t.Errorf("starter with log %q: %d %s", logPath, code, stderr)
		}
		on := strings.Replace(string(text), `"replacements": false`, `"replacements": true`, 1)
		if code, _, stderr := runCLI(t, "", nil, cmdServe, flagCheck, flagConfig, writeCfg(t, on)); code != exitOK {
			t.Errorf("replacements true with log %q: %d %s", logPath, code, stderr)
		}
	}
	code, _, stderr := runCLI(t, "", nil, cmdServe, flagCheck, flagConfig, writeCfg(t, `{"a":{"audit":{"replacements":true}}}`))
	if code != exitConfig || !strings.Contains(stderr, config.KeyAuditReplacements) {
		t.Errorf("replacements without an audit path: %d %s", code, stderr)
	}
}

func TestServeAllListenFailureLogged(t *testing.T) {
	l, err := net.Listen(netTCP, addrEphemeral)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	dir := t.TempDir()
	logPath := filepath.ToSlash(filepath.Join(dir, logFileName))
	cfgFile := filepath.Join(dir, cfgJSONName)
	body := fmt.Sprintf(`{"a":{"status_listen":"off","listen":%q,"log":{"path":%q},"audit":{"path":%q}}}`,
		l.Addr().String(), logPath, filepath.ToSlash(filepath.Join(dir, auditDirName)))
	if err := os.WriteFile(cfgFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgs, err := config.LoadAll(config.Overrides{Config: cfgFile}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	if code := serveAll(context.Background(), cfgs, nil, &errb, nil); code != exitRuntime {
		t.Errorf("code %d", code)
	}
	lg, _ := os.ReadFile(logPath)
	if strings.Contains(string(lg), startedMsg) || !strings.Contains(string(lg), keyListen) {
		t.Errorf(fmtLog, lg)
	}
	if !strings.Contains(string(lg), "no modules enabled") { // this config lists no entity: warned at start
		t.Errorf("no warning about empty modules:\n%s", lg)
	}
}

func TestDoStatus(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	cfg := writeCfg(t, fmt.Sprintf(`{"a":{"listen":%q}}`, "127.0.0.1:1"))
	var out, errb bytes.Buffer
	code := doStatus(taskSet{main: &fakeSched{exist: true}}, installOpts{config: cfg}, &out, &errb, noEnv)
	if code != exitOK || !strings.Contains(out.String(), "installed: yes") || !strings.Contains(out.String(), "running: no") {
		t.Errorf("code %d\n%s%s", code, out.String(), errb.String())
	}
	out.Reset()
	doStatus(taskSet{main: &fakeSched{}}, installOpts{config: cfg}, &out, &errb, noEnv)
	if !strings.Contains(out.String(), "installed: no") {
		t.Errorf("%s", out.String())
	}
	if code := doStatus(taskSet{main: &fakeSched{}}, installOpts{config: filepath.Join(t.TempDir(), "none.json")}, &out, &errb, noEnv); code != exitConfig {
		t.Errorf("missing config: %d", code)
	}
}

func TestNewLogger(t *testing.T) {
	var b bytes.Buffer
	newLogger(config.LogConfig{Level: config.LogLevelWarn, Format: config.LogFormatJSON}, &b).Info("hidden")
	newLogger(config.LogConfig{Level: config.LogLevelWarn, Format: config.LogFormatJSON}, &b).Warn("shown")
	if s := b.String(); strings.Contains(s, "hidden") || !strings.Contains(s, `"msg":"shown"`) {
		t.Errorf("json: %q", s)
	}
	b.Reset()
	newLogger(config.LogConfig{Level: config.LogLevelInfo, Format: config.LogFormatText}, &b).Info("x")
	if !strings.Contains(b.String(), "msg=x") {
		t.Errorf("text: %q", b.String())
	}
}

func TestHelpAndTaskExit(t *testing.T) {
	for _, a := range []string{"-h", "--help", "help"} {
		code, out, _ := runCLI(t, "", nil, a)
		if code != 0 || !strings.Contains(out, cmdCheckConfig) || !strings.Contains(out, cmdUninstall) {
			t.Errorf("%s: code %d out %q", a, code, out)
		}
	}
	if runtime.GOOS != osWindows {
		for _, c := range []string{cmdInstall, cmdUninstall, "status"} {
			if code, _, errs := runCLI(t, "", nil, c); code != exitRuntime || !strings.Contains(errs, "Windows") {
				t.Errorf("%s: %d %q", c, code, errs)
			}
		}
	}
}

func TestScanFileAndJSONNoPath(t *testing.T) {
	f := filepath.Join(t.TempDir(), "n.txt")
	if err := os.WriteFile(f, []byte("mail ivan@example.com"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(t, "", nil, cmdScan, flagConfig, writeCfg(t, cfgEmailPhone), f)
	if code != 0 || out != mailMasked {
		t.Errorf("file: %d %q", code, out)
	}
	if code, _, _ := runCLI(t, "", nil, cmdScan, filepath.Join(t.TempDir(), missingName)); code != exitRuntime {
		t.Errorf("missing file: %d", code)
	}
	_, _, errs := runCLI(t, "not json ivan@example.com", nil, cmdScan, flagConfig, writeCfg(t, cfgEmailPhone), "-json")
	for _, l := range strings.Split(errs, "\n")[1:] {
		if strings.Contains(l, "email") && !strings.Contains(l, " -  ") {
			t.Errorf("path column: %q", l)
		}
	}
}

func TestLineColOnePass(t *testing.T) {
	text := "ab\nвгд\nxyz"
	c := newLineCol(text)
	for _, w := range []struct{ off, line, col int }{{0, 1, 1}, {3, 2, 1}, {5, 2, 2}, {9, 2, 4}, {10, 3, 1}, {99, 3, 4}} {
		if l, cl := c.at(w.off); l != w.line || cl != w.col {
			t.Errorf("off %d: %d:%d", w.off, l, cl)
		}
	}
	if l, cl := lineCol(text, 1); l != 1 || cl != 2 {
		t.Errorf("%d:%d", l, cl)
	}
}

func TestExplainMasksUpstream(t *testing.T) {
	cfg := writeCfg(t, `{"a":{"upstream":"https://user:secret@api.example.com"}}`)
	code, out, _ := runCLI(t, "", nil, flagExplain, flagConfig, cfg)
	if code != 0 || strings.Contains(out, "user:secret") || !strings.Contains(out, "***@api.example.com") {
		t.Errorf("%d\n%s", code, out)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen(netTCP, addrEphemeral)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// lineCol converts a byte offset to a 1-based line and rune column.
func lineCol(text string, off int) (int, int) { return newLineCol(text).at(off) }

func getStatus(t *testing.T, addr string) wire.Status {
	t.Helper()
	resp, err := http.Get(httpScheme + addr + wire.StatusPath)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var d wire.Status
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %v", resp.StatusCode, err)
	}
	return d
}

func startServe(t *testing.T, cfgs []*config.Config, errb *bytes.Buffer) (addrs []net.Addr, stop func() int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ready := make(chan []net.Addr, 1)
	done := make(chan int, 1)
	go func() { done <- serveAll(ctx, cfgs, nil, errb, func(a []net.Addr) { ready <- a }) }()
	select {
	case addrs = <-ready:
	case code := <-done:
		t.Fatalf(fmtServeEarly, code, errb.String())
	case <-time.After(10 * time.Second):
		t.Fatal(msgNotReady)
	}
	return addrs, func() int {
		cancel()
		select {
		case code := <-done:
			return code
		case <-time.After(10 * time.Second):
			t.Fatal("no shutdown")
			return -1
		}
	}
}

func TestServeAllStatusEndpoint(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(b)
	}))
	defer up.Close()
	dir := t.TempDir()
	statusAddr := freeAddr(t)
	logPath := filepath.ToSlash(filepath.Join(dir, logFileName))
	body := fmt.Sprintf(`{"_default":{`+modEmail+`,"status_listen":%q,"upstream":%q,"log":{"path":%q},"audit":{"path":%q}},
		"a":{"listen":"127.0.0.1:0"},"b":{"listen":"127.0.0.1:0","mode":"dry_run","modules":{"token":"block"}}}`,
		statusAddr, strings.Replace(up.URL, httpScheme, "http://user:pw@", 1), logPath, filepath.ToSlash(filepath.Join(dir, auditDirName)))
	cfgFile := filepath.Join(dir, cfgJSONName)
	if err := os.WriteFile(cfgFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgs, err := config.LoadAll(config.Overrides{Config: cfgFile}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	addrs, stop := startServe(t, cfgs, &errb)
	d := getStatus(t, statusAddr)
	if d.Version != buildVersion() || d.PID != os.Getpid() || len(d.Configs) != 2 || d.Started == "" {
		t.Fatalf(fmtPlusV, d)
	}
	if _, err := time.Parse(time.RFC3339, d.Started); err != nil {
		t.Error(err)
	}
	a, b := d.Configs[0], d.Configs[1]
	if a.Name != "a" || b.Name != "b" || a.Listen != addrs[0].String() || b.Listen != addrs[1].String() ||
		a.Mode != mode.Enforce || b.Mode != mode.DryRun || a.LastRequest != "" ||
		strings.Contains(a.Upstream, "pw") || !strings.Contains(a.Upstream, "***@") {
		t.Errorf("entries: %+v", d.Configs)
	}
	post := func(addr net.Addr, text string) {
		resp, err := http.Post(httpScheme+addr.String()+"/v1/x", mimeJSON, strings.NewReader(text))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("POST %s: status %d", addr, resp.StatusCode)
		}
	}
	post(addrs[0], `{"m":"mail ivan@example.com and petr@example.com"}`)
	post(addrs[0], `{"m":"nothing"}`)
	post(addrs[1], bodyMailIvan)
	d = getStatus(t, statusAddr)
	a, b = d.Configs[0], d.Configs[1]
	if a.Requests != 2 || a.Redacted != 2 || a.Blocked != 0 || a.Errors != 0 || a.LastRequest == "" {
		t.Errorf("a: %+v", a)
	}
	if b.Requests != 1 || b.Redacted != 0 || b.LastRequest == "" { // dry_run replaces nothing
		t.Errorf("b: %+v", b)
	}
	resp, err := http.Post(httpScheme+statusAddr+wire.StatusPath, mimeTextPlain, strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", resp.StatusCode)
	}
	if code := stop(); code != exitOK {
		t.Errorf(fmtExitOut, code, errb.String())
	}
	if _, err := http.Get(httpScheme + statusAddr + wire.HealthPath); err == nil {
		t.Error("status listener still open after shutdown")
	}
	lg, _ := os.ReadFile(logPath)
	if !strings.Contains(string(lg), "status="+statusAddr) {
		t.Errorf("started line lacks the status address:\n%s", lg)
	}
}

func TestServeAllStatusPortBusy(t *testing.T) {
	busy, err := net.Listen(netTCP, addrEphemeral)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(w, r.Body) }))
	defer up.Close()
	dir := t.TempDir()
	logPath := filepath.ToSlash(filepath.Join(dir, logFileName))
	cfgFile := filepath.Join(dir, cfgJSONName)
	body := fmt.Sprintf(`{"a":{`+modEmail+`,"listen":"127.0.0.1:0","upstream":%q,"status_listen":%q,"log":{"path":%q},"audit":{"path":%q}}}`,
		up.URL, busy.Addr().String(), logPath, filepath.ToSlash(filepath.Join(dir, auditDirName)))
	if err := os.WriteFile(cfgFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgs, err := config.LoadAll(config.Overrides{Config: cfgFile}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	addrs, stop := startServe(t, cfgs, &errb)
	resp, err := http.Post(httpScheme+addrs[0].String()+"/v1/x", mimeJSON, strings.NewReader(bodyMailIvan))
	if err != nil {
		t.Fatal(err)
	}
	rb, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(rb), "[EMAIL_1]") {
		t.Errorf("proxy: %d %s", resp.StatusCode, rb)
	}
	if code := stop(); code != exitOK {
		t.Errorf("exit %d", code)
	}
	lg, _ := os.ReadFile(logPath)
	if !strings.Contains(string(lg), "status listener not started") || !strings.Contains(string(lg), startedMsg) || strings.Contains(string(lg), "status="+busy.Addr().String()) {
		t.Errorf(fmtLog, lg)
	}
	if !strings.Contains(errb.String(), "status listener") {
		t.Errorf("stderr lacks the warning: %q", errb.String())
	}
}

func TestServeAllStatusOff(t *testing.T) {
	cfgs, err := config.LoadAll(config.Overrides{Listen: addrEphemeral, StatusListen: "off"}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	_, stop := startServe(t, cfgs, &errb)
	if code := stop(); code != exitOK || strings.Contains(errb.String(), "status") {
		t.Errorf(fmtExitOut, code, errb.String())
	}
}

func TestServeAllRefusesSecondInstance(t *testing.T) {
	status := freeAddr(t)
	first, err := config.LoadAll(config.Overrides{Listen: addrEphemeral, StatusListen: status}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	_, stop := startServe(t, first, &errb)
	defer stop()
	second, err := config.LoadAll(config.Overrides{Listen: addrEphemeral, StatusListen: status}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	var errb2 bytes.Buffer
	if code := serveAll(context.Background(), second, nil, &errb2, nil); code != exitRuntime || !strings.Contains(errb2.String(), "already running") {
		t.Errorf(fmtExitOut, code, errb2.String())
	}
}

func TestAilterAnswers(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "hello") }))
	defer other.Close()
	if ailterAnswers(strings.TrimPrefix(other.URL, httpScheme)) {
		t.Error("a foreign server is not ailter")
	}
	if ailterAnswers(freeAddr(t)) || ailterAnswers(addrEphemeral) || ailterAnswers("bad") {
		t.Error("nothing listens")
	}
}

// network.bind must reach the outbound transport: with an interface that does
// not exist the request fails with 502 and never reaches the upstream.
func TestServeAllBindIsApplied(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
	}))
	defer up.Close()
	dir := t.TempDir()
	body := fmt.Sprintf(`{"a":{"listen":"127.0.0.1:0","status_listen":"off","upstream":%q,"network":{"bind":"ailter-no-such-if0"}}}`, up.URL)
	cfgFile := filepath.Join(dir, cfgJSONName)
	if err := os.WriteFile(cfgFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgs, err := config.LoadAll(config.Overrides{Config: cfgFile}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	addrs, stop := startServe(t, cfgs, &errb)
	resp, err := http.Post(httpScheme+addrs[0].String()+"/v1/x", wire.MimeJSON, strings.NewReader(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway || hits.Load() != 0 {
		t.Errorf("status %d, upstream hits %d: bind was ignored", resp.StatusCode, hits.Load())
	}
	stop()
}
