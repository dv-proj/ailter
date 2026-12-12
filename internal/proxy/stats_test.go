package proxy_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/proxy"
	"github.com/dv-proj/ailter/internal/wire"
)

func wantStats(t *testing.T, st *proxy.Stats, requests, redacted, blocked, errs int64) proxy.StatsSnapshot {
	t.Helper()
	s := st.Snapshot()
	if s.Requests != requests || s.Redacted != redacted || s.Blocked != blocked || s.Errors != errs {
		t.Errorf("stats = %+v, want requests=%d redacted=%d blocked=%d errors=%d", s, requests, redacted, blocked, errs)
	}
	return s
}

func TestStatsRedactAndBlock(t *testing.T) {
	st := &proxy.Stats{}
	e := newEnv(t, setup{cfg: cfgTokenBlock, mutate: func(o *proxy.Options) { o.Stats = st }})
	if s := wantStats(t, st, 0, 0, 0, 0); !s.LastRequest.IsZero() {
		t.Errorf("last request before any request: %v", s.LastRequest)
	}
	before := time.Now().Add(-time.Second)
	e.post("/x", mimeJSON, `{"m":"a@b.com and c@d.com"}`)
	s := wantStats(t, st, 1, 2, 0, 0)
	if s.LastRequest.Before(before) || s.LastRequest.After(time.Now().Add(time.Second)) || s.LastRequest.Location() != time.UTC {
		t.Errorf("last request %v", s.LastRequest)
	}
	e.post("/x", mimePlain, "nothing to find")
	wantStats(t, st, 2, 2, 0, 0)
	resp, _ := e.post("/x", mimeJSON, `{"m":"AKIAIOSFODNN7EXAMPLE a@b.com"}`)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf(fmtStatus, resp.StatusCode)
	}
	wantStats(t, st, 3, 2, 1, 0)
	// requests without a body and the local health check are not counted
	resp2, err := http.Get(e.proxy.URL + wire.HealthPath)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	resp2, err = http.Get(e.proxy.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	wantStats(t, st, 3, 2, 1, 0)
}

func TestStatsDryRunReplacesNothing(t *testing.T) {
	st := &proxy.Stats{}
	e := newEnv(t, setup{cfg: cfgTokenBlock, mutate: func(o *proxy.Options) { o.Stats = st; o.DryRun = true }})
	e.post("/x", mimeJSON, `{"m":"a@b.com AKIAIOSFODNN7EXAMPLE"}`)
	wantStats(t, st, 1, 0, 0, 0)
}

func TestStatsErrors(t *testing.T) {
	st := &proxy.Stats{}
	e := newEnv(t, setup{mutate: func(o *proxy.Options) { o.Stats = st }})
	// rejected by scanning: multipart, binary, too large
	if resp, _ := e.post("/x", "multipart/form-data; boundary=x", "--x--"); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("multipart: %d", resp.StatusCode)
	}
	if resp, _ := e.post("/x", "application/octet-stream", "\xff\xfe\x00"); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("binary: %d", resp.StatusCode)
	}
	wantStats(t, st, 2, 0, 0, 2)
}

type failRT struct{}

func (failRT) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("boom") }

func TestStatsUpstreamError(t *testing.T) {
	st := &proxy.Stats{}
	e := newEnv(t, setup{mutate: func(o *proxy.Options) { o.Stats = st; o.Transport = failRT{} }})
	if resp, _ := e.post("/x", mimePlain, mailRaw); resp.StatusCode != http.StatusBadGateway {
		t.Errorf(fmtStatus, resp.StatusCode)
	}
	// the request was scanned and redacted, then failed towards the upstream
	wantStats(t, st, 1, 1, 0, 1)
	// a request without a body fails too
	resp, err := http.Get(e.proxy.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	wantStats(t, st, 1, 1, 0, 2)
	if strings.Contains(e.logs.String(), "a@b.com") {
		t.Errorf("value in the log: %s", e.logs.String())
	}
}

func TestStatsNilSafe(t *testing.T) {
	e := newEnv(t, setup{cfg: cfgTokenBlock})
	e.post("/x", mimePlain, "a@b.com AKIAIOSFODNN7EXAMPLE")
	e.post("/x", "multipart/form-data; boundary=x", "--x--")
	var st *proxy.Stats
	if s := st.Snapshot(); s != (proxy.StatsSnapshot{}) {
		t.Errorf("nil snapshot %+v", s)
	}
}
