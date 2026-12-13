package tray_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

func TestBuildMenuReloadItem(t *testing.T) {
	running := tray.State{Running: true, Status: &wire.Status{}}
	for name, tc := range map[string]struct {
		s    tray.State
		want bool
	}{
		"running":         {running, true},
		"stopped":         {tray.State{}, false},
		"status port off": {tray.State{Off: true}, false},
		"running no body": {tray.State{Running: true}, false},
	} {
		if got := tray.BuildMenu(tc.s, true).ShowReload; got != tc.want {
			t.Errorf("%s: ShowReload %v, want %v", name, got, tc.want)
		}
	}
}

func TestBuildMenuNote(t *testing.T) {
	st := &wire.Status{Version: ver10, UptimeS: 5}
	m := tray.BuildMenu(tray.State{Running: true, Status: st, Note: "reloaded"}, true)
	if m.Header != vocab.ProductName+" 1.0: running (up 5s) (reloaded)" || m.Tooltip != vocab.ProductName+": 0 upstreams, 0 redacted: reloaded" {
		t.Errorf(fmtPlusV, m)
	}
	if m := tray.BuildMenu(tray.State{Note: "reload failed: no answer from " + vocab.ProductName}, false); m.Header != vocab.ProductName+": stopped (reload failed: no answer from "+vocab.ProductName+")" {
		t.Errorf("%q", m.Header)
	}
	if m := tray.BuildMenu(tray.State{Off: true, Note: "x"}, false); m.Header != tray.OffHeader || m.Tooltip != tray.OffTooltip {
		t.Errorf("a note must not change the off texts: %+v", m)
	}
	if got := tray.BuildMenu(tray.State{Running: true, Status: st}, true); strings.Contains(got.Header, "(") && strings.Contains(got.Header, "reload") {
		t.Errorf("no note, no suffix: %q", got.Header)
	}
}

func TestReloadNote(t *testing.T) {
	long := strings.Repeat("x ", 200)
	for name, tc := range map[string]struct {
		res  *wire.Reload
		err  error
		want string
	}{
		"ok": {&wire.Reload{Applied: []string{"a"}}, nil, "reloaded"},
		"restart": {&wire.Reload{Applied: []string{"a"}, RestartNeeded: []wire.RestartEntry{
			{Config: "a", Fields: []string{"listen"}}, {Fields: []string{"status_listen"}}}}, nil, "reloaded, restart needed: a: listen; status_listen"},
		"refused":   {nil, &tray.ReloadError{Code: 400, Msg: "config: mode: bad\nsecond line"}, "reload failed: config: mode: bad second line"},
		"no answer": {nil, errors.New("dial tcp: refused"), "reload failed: no answer from " + vocab.ProductName},
	} {
		if got := tray.ReloadNote(tc.res, tc.err); got != tc.want {
			t.Errorf(fmtGotWant, name, got, tc.want)
		}
	}
	got := tray.ReloadNote(nil, &tray.ReloadError{Msg: long})
	if r := []rune(got); len(r) > len("reload failed: ")+tray.MaxNoteLen || !strings.HasSuffix(got, ellipsis) {
		t.Errorf("long error not capped: %d runes", len(r))
	}
}

func TestClientReload(t *testing.T) {
	var gotMethod, gotCT, gotOrigin string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotCT, gotOrigin = r.Method, r.Header.Get("Content-Type"), r.Header.Get("Origin")
		if r.URL.Path != wire.ReloadPath {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(wire.Reload{Applied: []string{"a"}, RestartNeeded: []wire.RestartEntry{{Config: "a", Fields: []string{"listen"}}}})
	}))
	defer srv.Close()
	res, err := (&tray.Client{Base: srv.URL + "/"}).Reload(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost || gotCT != wire.MimeJSON || gotOrigin != "" {
		t.Errorf("request: %s %q origin %q", gotMethod, gotCT, gotOrigin)
	}
	if len(res.Applied) != 1 || res.RestartSummary() != "a: listen" {
		t.Errorf(fmtPlusV, res)
	}
}

func TestClientReloadErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		h       http.HandlerFunc
		refused bool
		msg     string
	}{
		"config error": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"config: bad"}`)
		}, true, "config: bad"},
		"no body":  {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, true, "403 Forbidden"},
		"bad json": {func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{nope") }, false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(tc.h)
			defer srv.Close()
			res, err := (&tray.Client{Base: srv.URL}).Reload(context.Background())
			var re *tray.ReloadError
			if res != nil || err == nil || errors.As(err, &re) != tc.refused || (tc.refused && re.Msg != tc.msg) {
				t.Errorf("%+v %v", res, err)
			}
		})
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	var re *tray.ReloadError
	if _, err := (&tray.Client{Base: base}).Reload(context.Background()); err == nil || errors.As(err, &re) {
		t.Errorf("no server: %v", err)
	}
}
