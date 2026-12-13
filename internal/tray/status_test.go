package tray_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/wire"
)

const okBody = `{"version":"1.2.3","pid":42,"started":"2026-01-02T03:04:05Z","uptime_s":7500,
"configs":[{"name":"zai","listen":"127.0.0.1:8787","upstream":"https://api.z.ai","mode":"dry_run",
"requests":10,"redacted":3,"blocked":1,"errors":0,"last_request":""}]}`

func TestFetchOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wire.StatusPath || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(okBody))
	}))
	defer srv.Close()
	c := &tray.Client{Base: srv.URL + "/"}
	st, err := c.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Version != "1.2.3" || st.PID != 42 || st.UptimeS != 7500 || len(st.Configs) != 1 {
		t.Fatalf("bad status: %+v", st)
	}
	if got := st.Configs[0]; got.Name != nameZai || !got.DryRun() || got.Redacted != 3 || got.Blocked != 1 {
		t.Fatalf("bad config: %+v", got)
	}
}

func TestFetchErrors(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"404":      http.NotFound,
		"bad json": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{nope")) },
		"empty":    func(http.ResponseWriter, *http.Request) {},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(h)
			defer srv.Close()
			if _, err := (&tray.Client{Base: srv.URL}).Fetch(context.Background()); err == nil {
				t.Fatal(msgWantError)
			}
		})
	}
}

func TestFetchNoServer(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	if _, err := (&tray.Client{Base: base}).Fetch(context.Background()); err == nil {
		t.Fatal(msgWantError)
	}
}

func TestFetchTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	start := time.Now()
	_, err := (&tray.Client{Base: srv.URL}).Fetch(context.Background())
	if err == nil {
		t.Fatal("want timeout")
	}
	if d := time.Since(start); d > tray.RequestTimeout+time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestFetchBadURL(t *testing.T) {
	if _, err := (&tray.Client{Base: "http://bad host"}).Fetch(context.Background()); err == nil {
		t.Fatal(msgWantError)
	}
}
