package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/wire"
)

const cmdStop = "stop"

// serveWithShutdown starts serveAll on a status port and returns the status
// address and the channel that receives its exit code.
func serveWithShutdown(t *testing.T, extra string) (statusAddr string, done chan int) {
	t.Helper()
	statusAddr = freeAddr(t)
	cfgFile := writeCfg(t, fmt.Sprintf(`{"a":{"listen":%q,"status_listen":%q%s}}`, addrEphemeral, statusAddr, extra))
	cfgs, err := config.LoadAll(config.Overrides{Config: cfgFile}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ready := make(chan []net.Addr, 1)
	done = make(chan int, 1)
	go func() { done <- serveAll(ctx, cfgs, nil, &errb, func(a []net.Addr) { ready <- a }) }()
	select {
	case <-ready:
	case code := <-done:
		t.Fatalf(fmtServeEarly, code, errb.String())
	case <-time.After(10 * time.Second):
		t.Fatal(msgNotReady)
	}
	return statusAddr, done
}

func TestStopEndsServeWithExitZero(t *testing.T) {
	addr, done := serveWithShutdown(t, "")
	if st := getStatus(t, addr); !st.ShutdownAllowed {
		t.Fatalf("shutdown must be allowed by default: %+v", st)
	}
	code, out, errs := runCLI(t, "", nil, cmdStop, flagStatus, addr)
	if code != exitOK || !strings.Contains(out, "stopping") || errs != "" {
		t.Fatalf(fmtCodeOutErr, code, out, errs)
	}
	select {
	case code := <-done:
		if code != exitOK {
			t.Errorf("serve exit %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop")
	}
	if _, err := http.Get(httpScheme + addr + wire.HealthPath); err == nil {
		t.Error("status listener still open")
	}
}

func TestStopRefusedWhenDisabled(t *testing.T) {
	addr, done := serveWithShutdown(t, `,"status_shutdown":false`)
	if st := getStatus(t, addr); st.ShutdownAllowed {
		t.Fatalf("shutdown must be reported as not allowed: %+v", st)
	}
	code, out, errs := runCLI(t, "", nil, cmdStop, flagStatus, addr)
	if code != exitConfig || out != "" || !strings.Contains(errs, "status_shutdown") || !strings.Contains(errs, "keeps running") {
		t.Fatalf(fmtCodeOutErr, code, out, errs)
	}
	select {
	case code := <-done:
		t.Fatalf("serve stopped despite status_shutdown=false: %d", code)
	case <-time.After(300 * time.Millisecond):
	}
	if getStatus(t, addr).Version == "" {
		t.Error("status port is gone")
	}
}

func TestStopNoAnswer(t *testing.T) {
	code, _, errs := runCLI(t, "", nil, cmdStop, flagStatus, freeAddr(t))
	if code != exitRuntime || !strings.Contains(errs, "no answer") {
		t.Errorf(fmtCodeQ, code, errs)
	}
}

func TestStopStatusPortOffAndBadConfig(t *testing.T) {
	code, out, errs := runCLI(t, "", nil, cmdStop, flagConfig, writeCfg(t, cfgEmptyA))
	if code != exitConfig || out != "" || !strings.Contains(errs, "status port is off") {
		t.Errorf("off: %d %q %q", code, out, errs)
	}
	if code, _, errs := runCLI(t, "", nil, cmdStop, flagConfig, writeCfg(t, `{`)); code != exitConfig || errs == "" {
		t.Errorf("bad config: %d %q", code, errs)
	}
}

func TestStopAddressFromConfig(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, wire.ShutdownBody)
	}))
	defer srv.Close()
	cfg := writeCfg(t, fmt.Sprintf(`{"a":{"status_listen":%q}}`, strings.TrimPrefix(srv.URL, httpScheme)))
	if code, _, errs := runCLI(t, "", nil, cmdStop, flagConfig, cfg); code != exitOK {
		t.Errorf(fmtCodeQ, code, errs)
	}
}

func TestTrayClientShutdownErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK) // not 202
	}))
	defer srv.Close()
	var refused *tray.ShutdownError
	if err := (&tray.Client{Base: srv.URL}).Shutdown(context.Background()); !asShutdownError(err, &refused) {
		t.Errorf("a 200 answer is not an acceptance: %v", err)
	}
}

func TestReloadReportsStatusShutdownRestart(t *testing.T) {
	r := newReloadRig(t, oneConfig(""))
	r.write(oneConfig(`,"status_shutdown":false`)(r.up, r.statusAddr))
	res, err := r.client.Reload(context.Background())
	if err != nil || res.RestartSummary() != config.KeyStatusShutdown {
		t.Errorf("%+v %v", res, err)
	}
}
