package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/config"
)

func noEnv(string) string { return "" }

func TestServeAllTwoConfigs(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(b)
	}))
	defer up.Close()
	dir := t.TempDir()
	logPath := filepath.ToSlash(filepath.Join(dir, "ailter.log"))
	auditPath := filepath.ToSlash(filepath.Join(dir, "audit.jsonl"))
	body := fmt.Sprintf(`{"_default":{"upstream":%q,"log":{"path":%q},"audit":{"path":%q}},
		"a":{"listen":"127.0.0.1:0"},"b":{"listen":"127.0.0.1:0"}}`, up.URL, logPath, auditPath)
	cfgFile := filepath.Join(dir, "c.json")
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
	go func() { done <- serveAll(ctx, cfgs, &errb, func(a []net.Addr) { addrs <- a }) }()
	var got []net.Addr
	select {
	case got = <-addrs:
	case code := <-done:
		t.Fatalf("serveAll exited early: %d %s", code, errb.String())
	case <-time.After(10 * time.Second):
		t.Fatal("not ready")
	}
	if len(got) != 2 {
		t.Fatalf("addrs %v", got)
	}
	for _, a := range got {
		resp, err := http.Post("http://"+a.String()+"/v1/x", "application/json", strings.NewReader(`{"m":"mail ivan@example.com"}`))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		// the upstream echoes what it received: the redacted body
		if resp.StatusCode != 200 || !strings.Contains(string(b), "[EMAIL_1]") {
			t.Errorf("%s: %d %s", a, resp.StatusCode, b)
		}
	}
	cancel()
	select {
	case code := <-done:
		if code != exitOK {
			t.Errorf("exit %d: %s", code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no shutdown")
	}
	lg, _ := os.ReadFile(logPath)
	if !strings.Contains(string(lg), "ailter started") || !strings.Contains(string(lg), "config=a") || !strings.Contains(string(lg), "config=b") {
		t.Errorf("log:\n%s", lg)
	}
}

func TestServeAllListenFailureLogged(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	dir := t.TempDir()
	logPath := filepath.ToSlash(filepath.Join(dir, "ailter.log"))
	cfgFile := filepath.Join(dir, "c.json")
	body := fmt.Sprintf(`{"a":{"listen":%q,"log":{"path":%q},"audit":{"path":%q}}}`,
		l.Addr().String(), logPath, filepath.ToSlash(filepath.Join(dir, "audit.jsonl")))
	if err := os.WriteFile(cfgFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgs, err := config.LoadAll(config.Overrides{Config: cfgFile}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	if code := serveAll(context.Background(), cfgs, &errb, nil); code != exitRuntime {
		t.Errorf("code %d", code)
	}
	lg, _ := os.ReadFile(logPath)
	if strings.Contains(string(lg), "ailter started") || !strings.Contains(string(lg), "listen") {
		t.Errorf("log:\n%s", lg)
	}
}

func TestDoStatus(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	cfg := writeCfg(t, fmt.Sprintf(`{"a":{"listen":%q}}`, "127.0.0.1:1"))
	var out, errb bytes.Buffer
	code := doStatus(&fakeSched{exist: true}, installOpts{config: cfg}, &out, &errb, noEnv)
	if code != exitOK || !strings.Contains(out.String(), "installed: yes") || !strings.Contains(out.String(), "running: no") {
		t.Errorf("code %d\n%s%s", code, out.String(), errb.String())
	}
	out.Reset()
	doStatus(&fakeSched{}, installOpts{config: cfg}, &out, &errb, noEnv)
	if !strings.Contains(out.String(), "installed: no") {
		t.Errorf("%s", out.String())
	}
	if code := doStatus(&fakeSched{}, installOpts{config: filepath.Join(t.TempDir(), "none.json")}, &out, &errb, noEnv); code != exitConfig {
		t.Errorf("missing config: %d", code)
	}
}

func TestNewLogger(t *testing.T) {
	var b bytes.Buffer
	newLogger(config.LogConfig{Level: "warn", Format: "json"}, &b).Info("hidden")
	newLogger(config.LogConfig{Level: "warn", Format: "json"}, &b).Warn("shown")
	if s := b.String(); strings.Contains(s, "hidden") || !strings.Contains(s, `"msg":"shown"`) {
		t.Errorf("json: %q", s)
	}
	b.Reset()
	newLogger(config.LogConfig{Level: "info", Format: "text"}, &b).Info("x")
	if !strings.Contains(b.String(), "msg=x") {
		t.Errorf("text: %q", b.String())
	}
}

func TestHelpAndTaskExit(t *testing.T) {
	for _, a := range []string{"-h", "--help", "help"} {
		code, out, _ := runCLI(t, "", nil, a)
		if code != 0 || !strings.Contains(out, "check-config") || !strings.Contains(out, "uninstall") {
			t.Errorf("%s: code %d out %q", a, code, out)
		}
	}
	if runtime.GOOS != "windows" {
		for _, c := range []string{"install", "uninstall", "status"} {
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
	code, out, _ := runCLI(t, "", nil, "scan", f)
	if code != 0 || out != "mail [EMAIL_1]" {
		t.Errorf("file: %d %q", code, out)
	}
	if code, _, _ := runCLI(t, "", nil, "scan", filepath.Join(t.TempDir(), "missing")); code != exitRuntime {
		t.Errorf("missing file: %d", code)
	}
	_, _, errs := runCLI(t, "not json ivan@example.com", nil, "scan", "-json")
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
	code, out, _ := runCLI(t, "", nil, "-explain", "-config", cfg)
	if code != 0 || strings.Contains(out, "user:secret") || !strings.Contains(out, "***@api.example.com") {
		t.Errorf("%d\n%s", code, out)
	}
}
