package status_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dv-proj/ailter/internal/status"
	"github.com/dv-proj/ailter/internal/wire"
)

// shutdownServer serves a status port whose shutdown hook counts its calls.
func shutdownServer(t *testing.T, allowed bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(status.New(status.Options{ShutdownAllowed: allowed, Shutdown: func() { calls.Add(1) }}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func postShutdown(t *testing.T, url string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url+wire.ShutdownPath, strings.NewReader("{}"))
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

func TestShutdownAccepted(t *testing.T) {
	srv, calls := shutdownServer(t, true)
	resp, body := postShutdown(t, srv.URL, jsonHdr)
	if resp.StatusCode != http.StatusAccepted || body != wire.ShutdownBody || resp.Header.Get(hdrContentType) != wire.MimeJSON {
		t.Fatalf("%d %v %s", resp.StatusCode, resp.Header, body)
	}
	if calls.Load() != 1 {
		t.Errorf(fmtCallsN, calls.Load())
	}
}

func TestShutdownDisabledIs403(t *testing.T) {
	srv, calls := shutdownServer(t, false)
	resp, body := postShutdown(t, srv.URL, jsonHdr)
	var eb wire.ErrorBody
	if resp.StatusCode != http.StatusForbidden || json.Unmarshal([]byte(body), &eb) != nil || !strings.Contains(eb.Error, "status_shutdown") {
		t.Errorf(fmtCodeBody, resp.StatusCode, body)
	}
	if calls.Load() != 0 {
		t.Errorf("a refused shutdown stopped the process: %d calls", calls.Load())
	}
}

func TestShutdownGuards(t *testing.T) {
	srv, calls := shutdownServer(t, true)
	cases := map[string]struct {
		hdr  map[string]string
		code int
	}{
		"origin":          {map[string]string{hdrContentType: wire.MimeJSON, hdrOrigin: evilOrigin}, http.StatusForbidden},
		"empty origin":    {map[string]string{hdrContentType: wire.MimeJSON, hdrOrigin: ""}, http.StatusForbidden},
		"no content type": {nil, http.StatusUnsupportedMediaType},
		"form":            {map[string]string{hdrContentType: "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
		"text plain":      {map[string]string{hdrContentType: mimePlain}, http.StatusUnsupportedMediaType},
	}
	for name, c := range cases {
		if resp, body := postShutdown(t, srv.URL, c.hdr); resp.StatusCode != c.code {
			t.Errorf("%s: %d %s, want %d", name, resp.StatusCode, body, c.code)
		}
	}
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodHead, http.MethodPatch, "OPTIONS"} {
		req, _ := http.NewRequest(m, srv.URL+wire.ShutdownPath, nil)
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
		t.Errorf("a refused request stopped the process: %d calls", calls.Load())
	}
}

func TestShutdownAbsentWithoutHook(t *testing.T) {
	srv := newServer(t, nil) // no Shutdown option
	if resp, _ := postShutdown(t, srv.URL, jsonHdr); resp.StatusCode != http.StatusNotFound {
		t.Errorf("%d", resp.StatusCode)
	}
}

func TestStatusReportsShutdownAllowed(t *testing.T) {
	for allowed, hook := range map[bool]bool{true: true, false: true} {
		var o status.Options
		o.ShutdownAllowed = allowed
		if hook {
			o.Shutdown = func() {}
		}
		srv := httptest.NewServer(status.New(o))
		resp, err := http.Get(srv.URL + wire.StatusPath)
		if err != nil {
			t.Fatal(err)
		}
		var st wire.Status
		err = json.NewDecoder(resp.Body).Decode(&st)
		_ = resp.Body.Close()
		srv.Close()
		if err != nil || st.ShutdownAllowed != allowed {
			t.Errorf("allowed=%v: got %v (%v)", allowed, st.ShutdownAllowed, err)
		}
	}
}
