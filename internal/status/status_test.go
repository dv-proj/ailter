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

	"github.com/dv-proj/ailter/internal/status"
)

func newServer(t *testing.T, entries []status.Entry) *httptest.Server {
	t.Helper()
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	srv := httptest.NewServer(status.New(status.Options{Version: "v1.2.3", Started: started, Entries: entries,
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
	resp, body := do(t, "GET", srv.URL+status.HealthPath)
	if resp.StatusCode != 200 || body != `{"status":"ok"}` {
		t.Errorf("%d %s", resp.StatusCode, body)
	}
}

func TestStatusShape(t *testing.T) {
	srv := newServer(t, []status.Entry{
		{Name: "a", Listen: "127.0.0.1:8787", Upstream: "https://***@api.z.ai", Mode: "enforce"},
		{Name: "b", Listen: "127.0.0.1:8788", Upstream: "https://api.openai.com", Mode: "dry_run"},
	})
	resp, body := do(t, "GET", srv.URL+status.StatusPath)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/json" || resp.Header.Get("Cache-Control") != "no-store" {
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
	if got.Version != "v1.2.3" || got.PID != os.Getpid() || got.Started != "2026-01-02T03:04:05Z" || got.UptimeS != 90 || len(cfgs) != 2 {
		t.Errorf("%+v\n%s", got, body)
	}
	c := cfgs[1]
	if len(c) != 9 || c["name"] != "b" || c["listen"] != "127.0.0.1:8788" || c["upstream"] != "https://api.openai.com" ||
		c["mode"] != "dry_run" || c["requests"] != float64(0) || c["redacted"] != float64(0) || c["blocked"] != float64(0) ||
		c["errors"] != float64(0) || c["last_request"] != "" {
		t.Errorf("config entry: %v", c)
	}
}

func TestEmptyConfigsIsArray(t *testing.T) {
	_, body := do(t, "GET", newServer(t, nil).URL+status.StatusPath)
	if !strings.Contains(body, `"configs":[]`) {
		t.Errorf("%s", body)
	}
}

func TestNotFoundAndMethods(t *testing.T) {
	srv := newServer(t, nil)
	for _, p := range []string{"/", "/_ailter", "/_ailter/other", "/_ailter/status/x", "/v1/messages"} {
		for _, m := range []string{"GET", "POST"} {
			if resp, _ := do(t, m, srv.URL+p); resp.StatusCode != 404 {
				t.Errorf("%s %s: %d", m, p, resp.StatusCode)
			}
		}
	}
	for _, p := range []string{status.HealthPath, status.StatusPath} {
		for _, m := range []string{"POST", "PUT", "DELETE", "HEAD", "PATCH"} {
			resp, _ := do(t, m, srv.URL+p)
			if resp.StatusCode != 405 || resp.Header.Get("Allow") != "GET" || resp.Header.Get("Cache-Control") != "no-store" {
				t.Errorf("%s %s: %d %v", m, p, resp.StatusCode, resp.Header)
			}
		}
	}
	resp, body := do(t, "GET", srv.URL+"/nope")
	if resp.Header.Get("Content-Type") != "application/json" || !strings.Contains(body, "not found") {
		t.Errorf("404 body: %s %v", body, resp.Header)
	}
}
