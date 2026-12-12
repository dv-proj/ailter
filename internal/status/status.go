// Package status serves the process-wide local status endpoint polled by the
// tray program: liveness and per-config counters, never request content.
package status

import (
	"encoding/json"
	"mime"
	"net/http"
	"os"
	"time"

	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/proxy"
	"github.com/dv-proj/ailter/internal/wire"
)

// Entry describes one running config.
type Entry struct {
	Name     string
	Listen   string           // address as bound
	Upstream string           // already free of credentials
	Mode     func() mode.Mode // the mode now (a reload can change it)
	Stats    *proxy.Stats
}

// Options configure the handler.
type Options struct {
	Version string
	Started time.Time
	Entries []Entry
	Now     func() time.Time // nil = time.Now
	// Reload re-reads the config the process started with and applies it. An
	// error means the new config was refused and the old one stays; its text
	// is shown to the caller, so it must not hold secrets. nil: no reload
	// endpoint.
	Reload func() (*wire.Reload, error)
}

// headerOrigin is sent by browsers on cross-site requests; a local program
// never sets it.
const headerOrigin = "Origin"

// New builds the handler: GET /_ailter/health, GET /_ailter/status and, when
// Options.Reload is set, POST /_ailter/reload.
func New(o Options) http.Handler {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	pid := os.Getpid()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == wire.ReloadPath && o.Reload != nil {
			serveReload(w, r, o.Reload)
			return
		}
		if r.URL.Path != wire.HealthPath && r.URL.Path != wire.StatusPath {
			reply(w, http.StatusNotFound, []byte(`{"error":"not found"}`))
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			reply(w, http.StatusMethodNotAllowed, []byte(`{"error":"method not allowed"}`))
			return
		}
		if r.URL.Path == wire.HealthPath {
			reply(w, http.StatusOK, []byte(wire.HealthBody))
			return
		}
		st := wire.Status{Version: o.Version, PID: pid, Started: o.Started.UTC().Format(time.RFC3339),
			UptimeS: int64(now().Sub(o.Started) / time.Second), Configs: make([]wire.ConfigStatus, 0, len(o.Entries))}
		for _, e := range o.Entries {
			s := e.Stats.Snapshot()
			c := wire.ConfigStatus{Name: e.Name, Listen: e.Listen, Upstream: e.Upstream, Mode: e.Mode(),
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
	h.Set("Content-Type", wire.MimeJSON)
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

// serveReload answers POST ReloadPath. A web page can make a browser send a
// request to a loopback port, so the request must look like one a program
// sends: no Origin header (browsers add it to every cross-site POST) and the
// JSON content type (a plain HTML form cannot send it without a preflight).
func serveReload(w http.ResponseWriter, r *http.Request, reload func() (*wire.Reload, error)) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		replyJSON(w, http.StatusMethodNotAllowed, wire.ErrorBody{Error: "method not allowed"})
		return
	}
	if len(r.Header.Values(headerOrigin)) > 0 {
		replyJSON(w, http.StatusForbidden, wire.ErrorBody{Error: "requests with an Origin header are refused"})
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != wire.MimeJSON {
		replyJSON(w, http.StatusUnsupportedMediaType, wire.ErrorBody{Error: "Content-Type must be " + wire.MimeJSON})
		return
	}
	res, err := reload()
	if err != nil {
		replyJSON(w, http.StatusBadRequest, wire.ErrorBody{Error: err.Error()})
		return
	}
	replyJSON(w, http.StatusOK, res)
}

func replyJSON(w http.ResponseWriter, code int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		reply(w, http.StatusInternalServerError, []byte(`{"error":"internal error"}`))
		return
	}
	reply(w, code, b)
}
