package proxy_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ai-filter/internal/filter"
	"ai-filter/internal/modules"
	"ai-filter/internal/proxy"
)

func TestProxy(t *testing.T) {
	var got string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
	}))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	e := filter.NewEngine()
	em, _ := modules.New("email")
	tk, _ := modules.New("token")
	e.Add(em, filter.ActionRedact)
	e.Add(tk, filter.ActionBlock)
	p := httptest.NewServer(proxy.New(u, e, slog.New(slog.NewTextHandler(io.Discard, nil)), true))
	defer p.Close()

	resp, _ := http.Post(p.URL+"/v1/messages", "application/json", strings.NewReader(`{"m":"hi a@b.com"}`))
	resp.Body.Close()
	if got != `{"m":"hi [EMAIL_1]"}` {
		t.Errorf("upstream got %q", got)
	}
	got = ""
	resp, _ = http.Post(p.URL, "application/json", strings.NewReader(`{"m":"AKIAIOSFODNN7EXAMPLE"}`))
	resp.Body.Close()
	if resp.StatusCode != 403 || got != "" {
		t.Errorf("status=%d upstream=%q", resp.StatusCode, got)
	}
}

func TestProxyRestore(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"echo":"` + strings.Trim(string(b), `{}"m:`) + `"}`))
	}))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	e := filter.NewEngine()
	em, _ := modules.New("email")
	e.Add(em, filter.ActionRedact)
	p := httptest.NewServer(proxy.New(u, e, slog.New(slog.NewTextHandler(io.Discard, nil)), true))
	defer p.Close()
	resp, _ := http.Post(p.URL, "application/json", strings.NewReader(`{"m":"a@b.com"}`))
	b, _ := io.ReadAll(resp.Body)
	if string(b) != `{"echo":"a@b.com"}` {
		t.Errorf("got %s", b)
	}
}
