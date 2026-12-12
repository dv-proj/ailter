package status_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/status"
	"github.com/dv-proj/ailter/internal/wire"
)

func modeOf(m mode.Mode) func() mode.Mode { return func() mode.Mode { return m } }

func newServer(t *testing.T, entries []status.Entry) *httptest.Server {
	t.Helper()
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	srv := httptest.NewServer(status.New(status.Options{Version: versionTest, Started: started, Entries: entries,
		Now: func() time.Time { return started.Add(90*time.Second + 400*time.Millisecond) }}))
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, method, url string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestHealth(t *testing.T) {
	srv := newServer(t, nil)
	resp, body := do(t, http.MethodGet, srv.URL+wire.HealthPath)
	if resp.StatusCode != http.StatusOK || body != wire.HealthBody {
		t.Errorf("%d %s", resp.StatusCode, body)
	}
}

func TestStatusShape(t *testing.T) {
	srv := newServer(t, []status.Entry{
		{Name: "a", Listen: addr8787, Upstream: "https://***@api.z.ai", Mode: modeOf(mode.Enforce)},
		{Name: "b", Listen: addr8788, Upstream: "https://api.openai.com", Mode: modeOf(mode.DryRun)},
	})
	resp, body := do(t, http.MethodGet, srv.URL+wire.StatusPath)
	if resp.StatusCode != http.StatusOK || resp.Header.Get(hdrContentType) != "application/json" || resp.Header.Get(hdrCacheControl) != noStore {
		t.Fatalf("%d %v", resp.StatusCode, resp.Header)
	}
	var got struct {
		Version string `json:"version"`
		PID     int    `json:"pid"`
		Started string `json:"started"`
		UptimeS int    `json:"uptime_s"`
		Configs []map[string]any
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err, body)
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal([]byte(body), &raw)
	if raw["configs"] == nil {
		t.Fatalf("no configs key: %s", body)
	}
	var cfgs []map[string]any
	_ = json.Unmarshal(raw["configs"], &cfgs)
	if got.Version != versionTest || got.PID != os.Getpid() || got.Started != "2026-01-02T03:04:05Z" || got.UptimeS != 90 || len(cfgs) != 2 {
		t.Errorf("%+v\n%s", got, body)
	}
	c := cfgs[1]
	if len(c) != 9 || c["name"] != "b" || c["listen"] != addr8788 || c["upstream"] != "https://api.openai.com" ||
		c["mode"] != "dry_run" || c["requests"] != float64(0) || c["redacted"] != float64(0) || c["blocked"] != float64(0) ||
		c["errors"] != float64(0) || c["last_request"] != "" {
		t.Errorf("config entry: %v", c)
	}
}

func TestEmptyConfigsIsArray(t *testing.T) {
	_, body := do(t, http.MethodGet, newServer(t, nil).URL+wire.StatusPath)
	if !strings.Contains(body, `"configs":[]`) {
		t.Errorf("%s", body)
	}
}

func TestNotFoundAndMethods(t *testing.T) {
	srv := newServer(t, nil)
	for _, p := range []string{"/", "/_ailter", "/_ailter/other", "/_ailter/status/x", "/v1/messages"} {
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			if resp, _ := do(t, m, srv.URL+p); resp.StatusCode != http.StatusNotFound {
				t.Errorf("%s %s: %d", m, p, resp.StatusCode)
			}
		}
	}
	for _, p := range []string{wire.HealthPath, wire.StatusPath} {
		for _, m := range []string{http.MethodPost, "PUT", "DELETE", "HEAD", "PATCH"} {
			resp, _ := do(t, m, srv.URL+p)
			if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get(hdrAllow) != http.MethodGet || resp.Header.Get(hdrCacheControl) != noStore {
				t.Errorf("%s %s: %d %v", m, p, resp.StatusCode, resp.Header)
			}
		}
	}
	resp, body := do(t, http.MethodGet, srv.URL+"/nope")
	if resp.Header.Get(hdrContentType) != "application/json" || !strings.Contains(body, "not found") {
		t.Errorf("404 body: %s %v", body, resp.Header)
	}
}
