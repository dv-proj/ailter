package proxy_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/proxy"
	"github.com/dv-proj/ailter/internal/testcfg"
)

// optionsFor builds the engine-level proxy options of a config text.
func optionsFor(t *testing.T, cfg string, up *url.URL) proxy.Options {
	t.Helper()
	c, err := config.Parse([]byte(testcfg.AllModules(cfg)))
	if err != nil {
		t.Fatal(err)
	}
	eng, err := c.Engine(nil)
	if err != nil {
		t.Fatal(err)
	}
	return proxy.Options{Upstream: up, Engine: eng, Restore: c.Restore, DryRun: c.Mode == mode.DryRun,
		MaxBody: int64(c.MaxBodyMB) << 20, ScanTimeout: time.Duration(c.ScanTimeoutMS) * time.Millisecond, Stats: &proxy.Stats{}}
}

func TestReloadSwapsEngineAndMode(t *testing.T) {
	var mu sync.Mutex
	var got []string
	up := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, string(b))
		mu.Unlock()
	}))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	o := optionsFor(t, `{}`, u)
	h := proxy.New(o)
	srv := httptest.NewServer(h)
	defer srv.Close()
	send := func() {
		t.Helper()
		resp, err := http.Post(srv.URL+"/v1/x", mimePlain, strings.NewReader(mailRaw))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}

	send()
	if h.Mode() != mode.Enforce {
		t.Fatalf("mode %s", h.Mode())
	}
	// The same proxy, a new config: the address is allowed, the mode is dry_run.
	n := optionsFor(t, `{"allow":["a@b.com"],"mode":"dry_run"}`, u)
	n.Upstream, n.Stats = nil, nil // ignored by Reload
	h.Reload(n)
	send()
	if h.Mode() != mode.DryRun {
		t.Fatalf("mode %s after reload", h.Mode())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0] != mailMasked || got[1] != mailRaw {
		t.Errorf(fmtUpstreamGot, got)
	}
	// The counters of the old engine era stay with the proxy.
	if s := o.Stats.Snapshot(); s.Requests != 2 || s.Redacted != 1 {
		t.Errorf("stats %+v", s)
	}
}

// TestReloadUnderLoad swaps the engine while requests are in flight; every
// request is filtered by one of the two engines, whole. Run with -race.
func TestReloadUnderLoad(t *testing.T) {
	var bad atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if s := string(b); s != mailMasked && s != mailRaw {
			bad.Add(1)
		}
	}))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	deny := optionsFor(t, `{}`, u)
	allow := optionsFor(t, `{"allow":["a@b.com"]}`, u)
	h := proxy.New(deny)
	srv := httptest.NewServer(h)
	defer srv.Close()

	stop := make(chan struct{})
	var swaps sync.WaitGroup
	swaps.Add(1)
	go func() {
		defer swaps.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if i%2 == 0 {
				h.Reload(allow)
			} else {
				h.Reload(deny)
			}
			_ = h.Mode()
		}
	}()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				resp, err := http.Post(srv.URL+"/v1/x", mimePlain, strings.NewReader(mailRaw))
				if err != nil {
					t.Error(err)
					return
				}
				_ = resp.Body.Close()
			}
		}()
	}
	wg.Wait()
	close(stop)
	swaps.Wait()
	if bad.Load() != 0 {
		t.Errorf("%d requests were filtered by neither engine", bad.Load())
	}
	if s := deny.Stats.Snapshot(); s.Requests != 200 {
		t.Errorf("stats %+v: the counters must survive the swaps", s)
	}
}
