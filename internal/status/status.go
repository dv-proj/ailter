// Package status serves the process-wide local status endpoint polled by the
// tray program: liveness and per-config counters, never request content.
package status

import (
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/dv-proj/ailter/internal/proxy"
)

// Paths answered by the handler.
const (
	HealthPath = "/_ailter/health"
	StatusPath = "/_ailter/status"
)

// Entry describes one running config.
type Entry struct {
	Name     string
	Listen   string // address as bound
	Upstream string // already free of credentials
	Mode     string // enforce or dry_run
	Stats    *proxy.Stats
}

// Options configure the handler.
type Options struct {
	Version string
	Started time.Time
	Entries []Entry
	Now     func() time.Time // nil = time.Now
}

type configJSON struct {
	Name        string `json:"name"`
	Listen      string `json:"listen"`
	Upstream    string `json:"upstream"`
	Mode        string `json:"mode"`
	Requests    int64  `json:"requests"`
	Redacted    int64  `json:"redacted"`
	Blocked     int64  `json:"blocked"`
	Errors      int64  `json:"errors"`
	LastRequest string `json:"last_request"`
}

type statusJSON struct {
	Version string       `json:"version"`
	PID     int          `json:"pid"`
	Started string       `json:"started"`
	UptimeS int64        `json:"uptime_s"`
	Configs []configJSON `json:"configs"`
}

// New builds the handler: GET /_ailter/health and GET /_ailter/status.
func New(o Options) http.Handler {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	pid := os.Getpid()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != HealthPath && r.URL.Path != StatusPath {
			reply(w, http.StatusNotFound, []byte(`{"error":"not found"}`))
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			reply(w, http.StatusMethodNotAllowed, []byte(`{"error":"method not allowed"}`))
			return
		}
		if r.URL.Path == HealthPath {
			reply(w, http.StatusOK, []byte(`{"status":"ok"}`))
			return
		}
		st := statusJSON{Version: o.Version, PID: pid, Started: o.Started.UTC().Format(time.RFC3339),
			UptimeS: int64(now().Sub(o.Started) / time.Second), Configs: make([]configJSON, 0, len(o.Entries))}
		for _, e := range o.Entries {
			s := e.Stats.Snapshot()
			c := configJSON{Name: e.Name, Listen: e.Listen, Upstream: e.Upstream, Mode: e.Mode,
				Requests: s.Requests, Redacted: s.Redacted, Blocked: s.Blocked, Errors: s.Errors}
			if !s.LastRequest.IsZero() {
				c.LastRequest = s.LastRequest.UTC().Format(time.RFC3339)
			}
			st.Configs = append(st.Configs, c)
		}
		b, err := json.Marshal(st)
		if err != nil {
			reply(w, http.StatusInternalServerError, []byte(`{"error":"internal error"}`))
			return
		}
		reply(w, http.StatusOK, b)
	})
}

func reply(w http.ResponseWriter, code int, body []byte) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}
