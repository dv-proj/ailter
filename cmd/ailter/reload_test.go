package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/wire"
)

// reloadRig is a running ailter (serveAll with a reload loader) in front of a
// recording upstream, with its config file on disk.
type reloadRig struct {
	t          *testing.T
	file       string
	statusAddr string
	up         string // upstream URL
	proxyAddr  net.Addr
	client     *tray.Client
	mu         sync.Mutex
	upstream   []string
	errb       *bytes.Buffer
}

func newReloadRig(t *testing.T, doc func(upstream, status string) string) *reloadRig {
	t.Helper()
	r := &reloadRig{t: t, errb: &bytes.Buffer{}}
	up := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.upstream = append(r.upstream, string(b))
		r.mu.Unlock()
	}))
	t.Cleanup(up.Close)
	r.up = up.URL
	r.statusAddr = freeAddr(t)
	r.file = filepath.Join(t.TempDir(), "c.jsonc")
	r.write(doc(up.URL, r.statusAddr))
	o := config.Overrides{Config: r.file}
	cfgs, err := config.LoadAll(o, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan []net.Addr, 1)
	done := make(chan int, 1)
	go func() {
		done <- serveAll(ctx, cfgs, func() ([]*config.Config, error) { return config.LoadAll(o, noEnv) }, r.errb, func(a []net.Addr) { ready <- a })
	}()
	select {
	case a := <-ready:
		r.proxyAddr = a[0]
	case code := <-done:
		t.Fatalf(fmtServeEarly, code, r.errb.String())
	case <-time.After(10 * time.Second):
		t.Fatal(msgNotReady)
	}
	t.Cleanup(func() {
		cancel()
		<-done
	})
	r.client = &tray.Client{Base: httpScheme + r.statusAddr}
	return r
}

func (r *reloadRig) write(doc string) {
	r.t.Helper()
	if err := os.WriteFile(r.file, []byte(doc), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// send posts a message with an email address through the proxy and returns
// what the upstream received.
func (r *reloadRig) send() string {
	r.t.Helper()
	resp, err := http.Post(httpScheme+r.proxyAddr.String()+"/v1/x", mimeTextPlain, strings.NewReader(mailRaw))
	if err != nil {
		r.t.Fatal(err)
	}
	_ = resp.Body.Close()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.upstream[len(r.upstream)-1]
}

func oneConfig(extra string) func(up, status string) string {
	return func(up, status string) string {
		return fmt.Sprintf(`{"a":{`+modEmail+`,"listen":"127.0.0.1:0","upstream":%q,"status_listen":%q%s}}`, up, status, extra)
	}
}

func TestReloadAppliesAllowAndKeepsCounters(t *testing.T) {
	r := newReloadRig(t, oneConfig(""))
	if got := r.send(); got != mailMasked {
		t.Fatalf("before: %q", got)
	}
	r.write(oneConfig(`,"allow":["a@b.com"]`)(r.up, r.statusAddr))
	res, err := r.client.Reload(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 1 || res.Applied[0] != "a" || len(res.RestartNeeded) != 0 {
		t.Errorf(fmtPlusV, res)
	}
	if got := r.send(); got != mailRaw {
		t.Errorf("after reload the address must be allowed: %q", got)
	}
	st, err := r.client.Fetch(context.Background())
	if err != nil || st.Configs[0].Requests != 2 || st.Configs[0].Redacted != 1 {
		t.Errorf("counters must survive a reload: %+v %v", st, err)
	}
	if !strings.Contains(r.errb.String(), "config reloaded") {
		t.Errorf("no log line:\n%s", r.errb.String())
	}
}

func TestReloadSwitchesModeInStatus(t *testing.T) {
	r := newReloadRig(t, oneConfig(""))
	r.write(oneConfig(`,"mode":"dry_run"`)(r.up, r.statusAddr))
	if _, err := r.client.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	st, _ := r.client.Fetch(context.Background())
	if !st.Configs[0].DryRun() {
		t.Errorf(fmtPlusV, st.Configs[0])
	}
	if got := r.send(); got != mailRaw {
		t.Errorf("dry_run forwards the original: %q", got)
	}
}

func TestReloadInvalidConfigKeepsOld(t *testing.T) {
	r := newReloadRig(t, oneConfig(""))
	for name, doc := range map[string]string{
		"bad mode":   oneConfig(`,"mode":"nope"`)(r.up, r.statusAddr),
		"bad custom": oneConfig(`,"allow":["a@b.com"],"custom":[{"name":"ab","patterns":["("]}]`)(r.up, r.statusAddr),
		"not json":   `{`,
	} {
		r.write(doc)
		res, err := r.client.Reload(context.Background())
		var refused *tray.ReloadError
		if res != nil || err == nil || !asReloadError(err, &refused) || refused.Code != http.StatusBadRequest || refused.Msg == "" {
			t.Errorf("%s: %+v %v", name, res, err)
		}
		if got := r.send(); got != mailMasked {
			t.Errorf("%s: the old config must stay: %q", name, got)
		}
	}
	if err := os.Remove(r.file); err != nil {
		t.Fatal(err)
	}
	if _, err := r.client.Reload(context.Background()); err == nil {
		t.Error("a missing file must be refused")
	}
	if got := r.send(); got != mailMasked {
		t.Errorf("after the file is gone: %q", got)
	}
}

func TestReloadReportsRestartNeeded(t *testing.T) {
	r := newReloadRig(t, oneConfig(""))
	up := r.up
	r.write(fmt.Sprintf(`{"a":{"listen":"127.0.0.1:0","upstream":%q,"status_listen":"127.0.0.1:1",
		"log":{"level":"debug"},"allow":["a@b.com"]},"b":{"listen":"127.0.0.1:0","upstream":%q}}`, up+"/other", up))
	res, err := r.client.Reload(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 1 || res.Applied[0] != "a" {
		t.Errorf("applied: %+v", res.Applied)
	}
	want := "a: upstream, log.level; b: config added; status_listen"
	if got := res.RestartSummary(); got != want {
		t.Errorf("restart summary %q, want %q", got, want)
	}
	// The engine part is applied anyway, the sockets are untouched.
	if got := r.send(); got != mailRaw {
		t.Errorf("allow must be applied: %q", got)
	}
	// Still relative to what is running: a second reload reports the same.
	res2, err := r.client.Reload(context.Background())
	if err != nil || res2.RestartSummary() != want {
		t.Errorf("second reload: %+v %v", res2, err)
	}
	// A removed config keeps running.
	r.write(fmt.Sprintf(`{"b":{"listen":"127.0.0.1:0","upstream":%q,"status_listen":%q}}`, up, r.statusAddr))
	res3, err := r.client.Reload(context.Background())
	if err != nil || len(res3.Applied) != 0 || res3.RestartSummary() != "a: config removed; b: config added" {
		t.Errorf("removed: %+v %v", res3, err)
	}
	if st, err := r.client.Fetch(context.Background()); err != nil || len(st.Configs) != 1 || st.Configs[0].Name != "a" {
		t.Errorf("the running config must stay: %+v %v", st, err)
	}
}

func asReloadError(err error, target **tray.ReloadError) bool { return errors.As(err, target) }

// --- the command ---

func TestRunReload(t *testing.T) {
	var gotCT, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT, gotMethod = r.Header.Get("Content-Type"), r.Method
		_ = json.NewEncoder(w).Encode(wire.Reload{Applied: []string{"a", "b"},
			RestartNeeded: []wire.RestartEntry{{Config: "a", Fields: []string{keyListen, keyLogPath}}, {Fields: []string{keyStatusListen}}}})
	}))
	defer srv.Close()
	code, out, errs := runCLI(t, "", nil, cmdReload, flagStatus, srv.URL)
	if code != exitOK || errs != "" || gotMethod != http.MethodPost || gotCT != wire.MimeJSON {
		t.Fatalf("%d %q %q %s %s", code, out, errs, gotMethod, gotCT)
	}
	for _, want := range []string{"reloaded: a, b", "restart needed", "a: listen, log.path", keyStatusListen} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestRunReloadQuietWhenNothingToRestart(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"applied":["a"],"restart_needed":[]}`)
	}))
	defer srv.Close()
	code, out, _ := runCLI(t, "", nil, cmdReload, flagStatus, strings.TrimPrefix(srv.URL, httpScheme))
	if code != exitOK || out != "reloaded: a\n" {
		t.Errorf(fmtCodeQ, code, out)
	}
}

func TestRunReloadRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"config: mode: \"nope\" must be enforce or dry_run"}`)
	}))
	defer srv.Close()
	code, out, errs := runCLI(t, "", nil, cmdReload, flagStatus, srv.URL)
	if code != exitConfig || out != "" || !strings.Contains(errs, `mode: "nope"`) || !strings.Contains(errs, "stays") {
		t.Errorf(fmtCodeOutErr, code, out, errs)
	}
}

func TestRunReloadNoAnswer(t *testing.T) {
	addr := freeAddr(t)
	code, _, errs := runCLI(t, "", nil, cmdReload, flagStatus, addr)
	if code != exitRuntime || !strings.Contains(errs, "no answer") {
		t.Errorf(fmtCodeQ, code, errs)
	}
}

func TestRunReloadAddressFromConfig(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"applied":["a"],"restart_needed":[]}`)
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, httpScheme)
	cfg := writeCfg(t, fmt.Sprintf(`{"a":{"status_listen":%q}}`, addr))
	if code, out, errs := runCLI(t, "", nil, cmdReload, flagConfig, cfg); code != exitOK || out != "reloaded: a\n" {
		t.Errorf("config: %d %q %q", code, out, errs)
	}
	// The environment variable of serve counts too.
	cfgOff := writeCfg(t, cfgEmptyA)
	if code, _, errs := runCLI(t, "", map[string]string{"AILTER_STATUS_LISTEN": addr}, cmdReload, flagConfig, cfgOff); code != exitOK {
		t.Errorf("env: %d %q", code, errs)
	}
}

func TestRunReloadStatusPortOff(t *testing.T) {
	cfg := writeCfg(t, cfgEmptyA)
	code, out, errs := runCLI(t, "", nil, cmdReload, flagConfig, cfg)
	if code != exitConfig || out != "" || !strings.Contains(errs, "status port is off") || !strings.Contains(errs, flagStatus) {
		t.Errorf(fmtCodeOutErr, code, out, errs)
	}
	if code, _, errs := runCLI(t, "", nil, cmdReload, flagConfig, writeCfg(t, `{`)); code != exitConfig || errs == "" {
		t.Errorf("invalid config: %d %q", code, errs)
	}
}

func asShutdownError(err error, target **tray.ShutdownError) bool { return errors.As(err, target) }

func TestReloadTracksLoadTimeAndError(t *testing.T) {
	r := newReloadRig(t, oneConfig(""))
	ctx := context.Background()
	st, err := r.client.Fetch(ctx)
	if err != nil || st.ConfigLoadedAt != st.Started || st.LastError != "" {
		t.Fatalf("start value: %+v %v", st, err)
	}
	r.write(`{`)
	if _, err := r.client.Reload(ctx); err == nil {
		t.Fatal("a broken file must be refused")
	}
	bad, _ := r.client.Fetch(ctx)
	if bad.LastError == "" || bad.ConfigLoadedAt != st.ConfigLoadedAt {
		t.Errorf("failure keeps the time and sets the error: %+v", bad)
	}
	r.write(oneConfig("")(r.up, r.statusAddr))
	if _, err := r.client.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	ok, _ := r.client.Fetch(ctx)
	if ok.LastError != "" {
		t.Errorf("success clears the error: %+v", ok)
	}
	if _, err := time.Parse(time.RFC3339, ok.ConfigLoadedAt); err != nil {
		t.Errorf("config_loaded_at: %v", err)
	}
}

func TestStatusPrintsConfigState(t *testing.T) {
	var out bytes.Buffer
	printConfigState(&out, &wire.Status{ConfigLoadedAt: time.Now().UTC().Format(time.RFC3339), LastError: "bad mode"})
	if s := out.String(); !strings.Contains(s, "Config loaded ") || !strings.Contains(s, "Last error: bad mode") {
		t.Errorf("%q", s)
	}
	out.Reset()
	printConfigState(&out, &wire.Status{ConfigLoadedAt: time.Now().UTC().Format(time.RFC3339)})
	if strings.Contains(out.String(), "Last error") {
		t.Errorf("%q", out.String())
	}
}

// network.* is applied by a reload: a bind to a missing interface cuts the
// upstream off (502), removing it restores the traffic, nothing needs a restart.
func TestReloadAppliesNetworkBind(t *testing.T) {
	r := newReloadRig(t, oneConfig(""))
	post := func() int {
		resp, err := http.Post(httpScheme+r.proxyAddr.String()+"/v1/x", mimeTextPlain, strings.NewReader(mailRaw))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	reload := func(extra string) {
		t.Helper()
		r.write(oneConfig(extra)(r.up, r.statusAddr))
		res, err := r.client.Reload(context.Background())
		if err != nil || len(res.RestartNeeded) != 0 || len(res.Applied) != 1 {
			t.Fatalf(fmtPlusV+" %v", res, err)
		}
	}
	if code := post(); code != http.StatusOK {
		t.Fatalf("before: %d", code)
	}
	reload(`,"network":{"bind":"ailter-no-such-if0"}`)
	r.mu.Lock()
	n := len(r.upstream)
	r.mu.Unlock()
	if code := post(); code != http.StatusBadGateway {
		t.Errorf("bound to a missing interface: %d, want 502", code)
	}
	r.mu.Lock()
	if len(r.upstream) != n {
		t.Errorf("the upstream got a request through a missing interface")
	}
	r.mu.Unlock()
	reload("")
	if code := post(); code != http.StatusOK {
		t.Errorf("after removing bind: %d", code)
	}
}

// A reload keeps the fingerprint function: the same value gets the same fp
// before and after it, with audit.replacements on and audit.fingerprint off.
func TestReloadKeepsFingerprint(t *testing.T) {
	dir := t.TempDir()
	auditDir := filepath.Join(dir, auditDirName)
	extra := fmt.Sprintf(`,"log":{"path":%q},"audit":{"path":%q,"detail":true,"replacements":true}`,
		filepath.ToSlash(filepath.Join(dir, logFileName)), filepath.ToSlash(auditDir))
	r := newReloadRig(t, oneConfig(extra))
	r.send()
	r.write(oneConfig(extra+`,"allow":["nobody@b.com"]`)(r.up, r.statusAddr))
	if _, err := r.client.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := r.send(); got != mailMasked {
		t.Fatalf("after reload: %q", got)
	}
	var fps []string
	for _, line := range strings.Split(strings.TrimSpace(readTestFile(t, config.AuditFile(auditDir))), "\n") {
		var rec struct{ Items []auditedItem }
		if err := json.Unmarshal([]byte(line), &rec); err != nil || len(rec.Items) != 1 {
			t.Fatalf("audit %q: %v", line, err)
		}
		fps = append(fps, rec.Items[0].FP)
	}
	if len(fps) != 2 || len(fps[0]) != 8 || fps[0] != fps[1] {
		t.Errorf("fingerprints across a reload: %q", fps)
	}
}
