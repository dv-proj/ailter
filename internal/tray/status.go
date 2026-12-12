// Package tray holds the testable logic of the ailter-tray program: the status
// client, the menu and tooltip builders, the poller and the option handling.
// The UI itself lives in cmd/ailter-tray.
package tray

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// StatusPath is the status endpoint served by the ailter proxy.
const StatusPath = "/_ailter/status"

// RequestTimeout bounds one status request.
const RequestTimeout = 2 * time.Second

// ConfigStatus is the state of one running config (one listener).
type ConfigStatus struct {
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

// DryRun reports whether the config only logs what it would redact.
func (c ConfigStatus) DryRun() bool { return c.Mode == "dry_run" }

// Status is the body of GET /_ailter/status.
type Status struct {
	Version string         `json:"version"`
	PID     int            `json:"pid"`
	Started string         `json:"started"`
	UptimeS int64          `json:"uptime_s"`
	Configs []ConfigStatus `json:"configs"`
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

// Client fetches the status of the proxy.
type Client struct {
	// Base is the status server address, e.g. http://127.0.0.1:8786.
	Base string
	// HTTP is the client to use; nil means a client with RequestTimeout.
	HTTP *http.Client
}

// maxBody caps the status body read from the server.
const maxBody = 1 << 20

// Fetch asks the proxy for its status. Any error (no answer, non-200,
// malformed JSON) means the caller should treat the proxy as stopped.
func (c *Client) Fetch(ctx context.Context) (*Status, error) {
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: RequestTimeout}
	}
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Base, "/")+StatusPath, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return nil, fmt.Errorf("status: %s", resp.Status)
	}
	var st Status
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&st); err != nil {
		return nil, fmt.Errorf("status: bad JSON: %w", err)
	}
	return &st, nil
}
