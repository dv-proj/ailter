// Package wire is the contract of the local status port between the ailter
// proxy (server) and the ailter-tray program (client): paths, the health
// body and the JSON documents. It is a leaf package so that both sides share
// one definition and a drift fails the build.
package wire

import (
	"strings"

	"github.com/dv-proj/ailter/internal/mode"
)

// Paths answered by the status port. HealthPath is also answered by the proxy
// listeners and never forwarded upstream. ReloadPath and ShutdownPath take POST
// only.
const (
	HealthPath = "/_ailter/health"
	StatusPath = "/_ailter/status"
	ReloadPath = "/_ailter/reload"

	// ShutdownPath stops the process (graceful, exit 0) unless the config
	// sets status_shutdown to false: then it answers 403.
	ShutdownPath = "/_ailter/shutdown"
)

// MimeJSON is the media type of every body on the status port, and the only
// Content-Type that ReloadPath and ShutdownPath accept.
const MimeJSON = "application/json"

// HealthBody is the body of a healthy GET HealthPath answer.
const HealthBody = `{"status":"ok"}`

// ConfigStatus is the state of one running config (one listener).
type ConfigStatus struct {
	Name        string    `json:"name"`
	Listen      string    `json:"listen"`
	Upstream    string    `json:"upstream"`
	Mode        mode.Mode `json:"mode"`
	Requests    int64     `json:"requests"`
	Redacted    int64     `json:"redacted"`
	Blocked     int64     `json:"blocked"`
	Errors      int64     `json:"errors"`
	LastRequest string    `json:"last_request"`
}

// DryRun reports whether the config only logs what it would redact.
func (c ConfigStatus) DryRun() bool { return c.Mode == mode.DryRun }

// Status is the body of GET StatusPath.
type Status struct {
	Version string `json:"version"`
	PID     int    `json:"pid"`
	// Host is the host name of the machine AIlter runs on (empty when unknown),
	// so a tray that watches another machine can say which one.
	Host    string         `json:"host"`
	Started string         `json:"started"`
	UptimeS int64          `json:"uptime_s"`
	Configs []ConfigStatus `json:"configs"`
	// ShutdownAllowed is the status_shutdown setting: whether POST
	// ShutdownPath stops the process.
	ShutdownAllowed bool `json:"shutdown_allowed"`
	// ConfigLoadedAt is when the running config was last loaded successfully
	// (RFC3339, UTC): the start time, then each successful reload.
	ConfigLoadedAt string `json:"config_loaded_at"`
	// LastError is the text of the last refused reload; empty (and omitted)
	// when the last load worked.
	LastError string `json:"last_error,omitempty"`
}

// AnyDryRun reports whether at least one config runs in dry_run mode.
func (s *Status) AnyDryRun() bool {
	if s == nil {
		return false
	}
	for _, c := range s.Configs {
		if c.DryRun() {
			return true
		}
	}
	return false
}

// TotalRedacted sums the redacted counters of all configs.
func (s *Status) TotalRedacted() int64 {
	var n int64
	if s != nil {
		for _, c := range s.Configs {
			n += c.Redacted
		}
	}
	return n
}

// Markers in RestartEntry.Fields for a config that is not a changed setting:
// the set of configs of the file differs from the running one.
const (
	FieldConfigAdded   = "config added"
	FieldConfigRemoved = "config removed"
)

// RestartEntry says which settings of one config differ from the running
// ones and need a restart to take effect. Config is "" for a process-wide
// setting (status_listen, status_shutdown).
type RestartEntry struct {
	Config string   `json:"config"`
	Fields []string `json:"fields"`
}

// String is "name: field, field" ("field, field" for a process-wide entry).
func (e RestartEntry) String() string {
	f := strings.Join(e.Fields, ", ")
	if e.Config == "" {
		return f
	}
	return e.Config + ": " + f
}

// Reload is the body of a successful POST ReloadPath: the configs whose
// engine-level settings were replaced and the settings that need a restart.
type Reload struct {
	Applied       []string       `json:"applied"`
	RestartNeeded []RestartEntry `json:"restart_needed"`
}

// RestartSummary is the restart-needed entries on one line, "" when none.
func (r *Reload) RestartSummary() string {
	parts := make([]string, len(r.RestartNeeded))
	for i, e := range r.RestartNeeded {
		parts[i] = e.String()
	}
	return strings.Join(parts, "; ")
}

// ShutdownBody is the body of the 202 answer of POST ShutdownPath.
const ShutdownBody = `{"status":"stopping"}`

// ErrorBody is the body of a failed POST ReloadPath (the old config stays) or
// a refused POST ShutdownPath.
type ErrorBody struct {
	Error string `json:"error"`
}
