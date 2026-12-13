package status_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dv-proj/ailter/internal/status"
	"github.com/dv-proj/ailter/internal/wire"
)

// reloadServer serves a status port whose reload is fn; calls counts the calls.
func reloadServer(t *testing.T, fn func() (*wire.Reload, error)) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(status.New(status.Options{Reload: func() (*wire.Reload, error) {
		calls.Add(1)
		return fn()
	}}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func post(t *testing.T, url string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url+wire.ReloadPath, strings.NewReader("{}"))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

var jsonHdr = map[string]string{hdrContentType: wire.MimeJSON}

func TestReloadOK(t *testing.T) {
	srv, calls := reloadServer(t, func() (*wire.Reload, error) {
		return &wire.Reload{Applied: []string{zaiName},
			RestartNeeded: []wire.RestartEntry{{Config: zaiName, Fields: []string{"listen"}}, {Fields: []string{"status_listen"}}}}, nil
	})
	for _, ct := range []string{wire.MimeJSON, "application/json; charset=utf-8", "Application/JSON"} {
		resp, body := post(t, srv.URL, map[string]string{hdrContentType: ct})
		if resp.StatusCode != http.StatusOK || resp.Header.Get(hdrContentType) != wire.MimeJSON || resp.Header.Get(hdrCacheControl) != noStore {
			t.Fatalf("%q: %d %v %s", ct, resp.StatusCode, resp.Header, body)
		}
		var got wire.Reload
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatal(err, body)
		}
		if len(got.Applied) != 1 || got.Applied[0] != zaiName || len(got.RestartNeeded) != 2 ||
			got.RestartNeeded[0].Config != zaiName || got.RestartNeeded[1].Config != "" || got.RestartNeeded[1].Fields[0] != "status_listen" {
			t.Errorf("%s", body)
		}
		if got.RestartSummary() != "zai: listen; status_listen" {
			t.Errorf("summary %q", got.RestartSummary())
		}
	}
	if calls.Load() != 3 {
		t.Errorf(fmtCallsN, calls.Load())
	}
}

func TestReloadInvalidConfigIs400(t *testing.T) {
	srv, _ := reloadServer(t, func() (*wire.Reload, error) { return nil, errors.New("config: listen: bad") })
	resp, body := post(t, srv.URL, jsonHdr)
	var eb wire.ErrorBody
	if resp.StatusCode != http.StatusBadRequest || json.Unmarshal([]byte(body), &eb) != nil || eb.Error != "config: listen: bad" {
		t.Errorf(fmtCodeBody, resp.StatusCode, body)
	}
}

func TestReloadRejectsCrossSiteRequests(t *testing.T) {
	srv, calls := reloadServer(t, func() (*wire.Reload, error) { return &wire.Reload{}, nil })
	cases := map[string]struct {
		hdr  map[string]string
		code int
	}{
		"origin":           {map[string]string{hdrContentType: wire.MimeJSON, hdrOrigin: evilOrigin}, http.StatusForbidden},
		"null origin":      {map[string]string{hdrContentType: wire.MimeJSON, hdrOrigin: "null"}, http.StatusForbidden},
		"empty origin":     {map[string]string{hdrContentType: wire.MimeJSON, hdrOrigin: ""}, http.StatusForbidden},
		"no content type":  {nil, http.StatusUnsupportedMediaType},
		"form":             {map[string]string{hdrContentType: "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
		"text plain":       {map[string]string{hdrContentType: mimePlain}, http.StatusUnsupportedMediaType},
		"json lookalike":   {map[string]string{hdrContentType: "application/jsonx"}, http.StatusUnsupportedMediaType},
		"origin and form":  {map[string]string{hdrContentType: mimePlain, hdrOrigin: evilOrigin}, http.StatusForbidden},
		"garbage type":     {map[string]string{hdrContentType: ";;;"}, http.StatusUnsupportedMediaType},
		"suffix json type": {map[string]string{hdrContentType: "application/vnd.api+json"}, http.StatusUnsupportedMediaType},
	}
	want := int32(0)
	for name, c := range cases {
		resp, body := post(t, srv.URL, c.hdr)
		if resp.StatusCode != c.code {
			t.Errorf("%s: %d %s, want %d", name, resp.StatusCode, body, c.code)
		}
		if c.code == http.StatusOK {
			want++
		}
	}
	if calls.Load() != want {
		t.Errorf("a refused request reloaded: %d calls, want %d", calls.Load(), want)
	}
}

func TestReloadMethods(t *testing.T) {
	srv, calls := reloadServer(t, func() (*wire.Reload, error) { return &wire.Reload{}, nil })
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodHead, http.MethodPatch, "OPTIONS"} {
		req, _ := http.NewRequest(m, srv.URL+wire.ReloadPath, nil)
		req.Header.Set(hdrContentType, wire.MimeJSON)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get(hdrAllow) != http.MethodPost {
			t.Errorf("%s: %d %v", m, resp.StatusCode, resp.Header)
		}
	}
	if calls.Load() != 0 {
		t.Errorf(fmtCallsN, calls.Load())
	}
}

func TestReloadAbsentWithoutHook(t *testing.T) {
	srv := newServer(t, nil) // no Reload option
	if resp, _ := post(t, srv.URL, jsonHdr); resp.StatusCode != http.StatusNotFound {
		t.Errorf("%d", resp.StatusCode)
	}
}

func TestStatusMethodsUnchangedWithReload(t *testing.T) {
	srv, _ := reloadServer(t, func() (*wire.Reload, error) { return &wire.Reload{}, nil })
	resp, _ := do(t, http.MethodPost, srv.URL+wire.StatusPath)
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get(hdrAllow) != http.MethodGet {
		t.Errorf("%d %v", resp.StatusCode, resp.Header)
	}
}
