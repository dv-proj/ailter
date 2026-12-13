// Package status serves the process-wide local status endpoint polled by the
// tray program: liveness and per-config counters, never request content.
package status

import (
	"encoding/json"
	"mime"
	"net/http"
	"os"
	"sync"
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

// ConfigState holds when the config was last loaded and why the last reload
// failed. It is safe for concurrent use; the zero value is not ready, use
// NewConfigState.
type ConfigState struct {
	mu      sync.Mutex
	loaded  time.Time
	lastErr string
}

// NewConfigState starts the state with the first successful load at "at".
func NewConfigState(at time.Time) *ConfigState { return &ConfigState{loaded: at} }

// Loaded records a successful load at "at" and clears the last error.
func (c *ConfigState) Loaded(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loaded, c.lastErr = at, ""
}

// Failed records a refused reload; the load time stays.
func (c *ConfigState) Failed(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastErr = err.Error()
}

// Snapshot returns the load time and the last error text.
func (c *ConfigState) Snapshot() (time.Time, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loaded, c.lastErr
}

// Options configure the handler.
type Options struct {
	Version string
	Host    string // os.Hostname() at start; "" when unknown
	Started time.Time
	Entries []Entry
	Now     func() time.Time // nil = time.Now
	// Config is the source of config_loaded_at and last_error. nil: the
	// config counts as loaded at Started, with no error.
	Config *ConfigState
	// Reload re-reads the config the process started with and applies it. An
	// error means the new config was refused and the old one stays; its text
	// is shown to the caller, so it must not hold secrets. nil: no reload
	// endpoint.
	Reload func() (*wire.Reload, error)
	// Shutdown stops the process; it is called after the 202 answer is
	// written. nil: no shutdown endpoint.
	Shutdown func()
	// ShutdownAllowed is the status_shutdown setting. When false the
	// endpoint answers 403 and Shutdown is never called.
	ShutdownAllowed bool
}

// headerOrigin is sent by browsers on cross-site requests; a local program
// never sets it.
const headerOrigin = "Origin"

// New builds the handler: GET /_ailter/health, GET /_ailter/status and, when
// Options.Reload is set, POST /_ailter/reload and, when Options.Shutdown is
// set, POST /_ailter/shutdown.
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
		if r.URL.Path == wire.ShutdownPath && o.Shutdown != nil {
			serveShutdown(w, r, o.ShutdownAllowed, o.Shutdown)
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
		st := wire.Status{Version: o.Version, Host: o.Host, PID: pid, Started: o.Started.UTC().Format(time.RFC3339),
			UptimeS: int64(now().Sub(o.Started) / time.Second), ShutdownAllowed: o.Shutdown != nil && o.ShutdownAllowed, Configs: make([]wire.ConfigStatus, 0, len(o.Entries))}
		loaded, lastErr := o.Started, ""
		if o.Config != nil {
			loaded, lastErr = o.Config.Snapshot()
		}
		st.ConfigLoadedAt, st.LastError = loaded.UTC().Format(time.RFC3339), lastErr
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

// guardPost lets through only a request that looks like one a program sends,
// and answers the others. A web page can make a browser send a request to a
// loopback port, so a state-changing request needs: the POST method, no Origin
// header (browsers add it to every cross-site POST) and the JSON content type
// (a plain HTML form cannot send it without a preflight).
func guardPost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		replyJSON(w, http.StatusMethodNotAllowed, wire.ErrorBody{Error: "method not allowed"})
		return false
	}
	if len(r.Header.Values(headerOrigin)) > 0 {
		replyJSON(w, http.StatusForbidden, wire.ErrorBody{Error: "requests with an Origin header are refused"})
		return false
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != wire.MimeJSON {
		replyJSON(w, http.StatusUnsupportedMediaType, wire.ErrorBody{Error: "Content-Type must be " + wire.MimeJSON})
		return false
	}
	return true
}

// serveShutdown answers POST ShutdownPath: 202 and then stop, or 403 when the
// config forbids it.
func serveShutdown(w http.ResponseWriter, r *http.Request, allowed bool, stop func()) {
	if !guardPost(w, r) {
		return
	}
	if !allowed {
		replyJSON(w, http.StatusForbidden, wire.ErrorBody{Error: "shutdown through the status port is disabled (status_shutdown is false)"})
		return
	}
	reply(w, http.StatusAccepted, []byte(wire.ShutdownBody))
	// The caller must see the answer before the listener goes away.
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	stop()
}

// serveReload answers POST ReloadPath.
func serveReload(w http.ResponseWriter, r *http.Request, reload func() (*wire.Reload, error)) {
	if !guardPost(w, r) {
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
