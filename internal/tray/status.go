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

	"github.com/dv-proj/ailter/internal/wire"
)

// RequestTimeout bounds one status request.
const RequestTimeout = 2 * time.Second

// Client fetches the status of the proxy.
type Client struct {
	// Base is the status server address, e.g. http://127.0.0.1:8786.
	Base string
	// HTTP is the client to use; nil means a default client, bounded by the
	// request context of every call.
	HTTP *http.Client
}

// client returns the HTTP client to use: the injected one, or a fresh default.
func (c *Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{}
}

// maxBody caps the status body read from the server.
const maxBody = 1 << 20

// Fetch asks the proxy for its status. Any error (no answer, non-200,
// malformed JSON) means the caller should treat the proxy as stopped.
func (c *Client) Fetch(ctx context.Context) (*wire.Status, error) {
	hc := c.client()
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Base, "/")+wire.StatusPath, nil)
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
	var st wire.Status
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&st); err != nil {
		return nil, fmt.Errorf("status: bad JSON: %w", err)
	}
	return &st, nil
}

// ReloadTimeout bounds one reload request: the proxy rebuilds its engines
// before it answers.
const ReloadTimeout = 15 * time.Second

// ReloadError is the proxy refusing a reload: the new config is invalid (the
// old one stays), or the request was rejected.
type ReloadError struct {
	Code int    // HTTP status
	Msg  string // text of the proxy, or the HTTP status line
}

func (e *ReloadError) Error() string { return e.Msg }

// post sends an empty JSON POST to path and returns the status code and body.
func (c *Client) post(ctx context.Context, path string, timeout time.Duration) (int, []byte, error) {
	hc := c.client()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Base, "/")+path, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", wire.MimeJSON)
	resp, err := hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, err
	}
	if resp.StatusCode >= http.StatusMultipleChoices {
		var eb wire.ErrorBody
		if json.Unmarshal(body, &eb) != nil || eb.Error == "" {
			eb.Error = resp.Status
		}
		return resp.StatusCode, []byte(eb.Error), nil
	}
	return resp.StatusCode, body, nil
}

// Reload asks the proxy to read its config file again. An error that is a
// *ReloadError is an answer of the proxy; any other error means no answer.
func (c *Client) Reload(ctx context.Context) (*wire.Reload, error) {
	code, body, err := c.post(ctx, wire.ReloadPath, ReloadTimeout)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, &ReloadError{Code: code, Msg: string(body)}
	}
	var res wire.Reload
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("reload: bad JSON: %w", err)
	}
	return &res, nil
}

// ShutdownError is the proxy refusing to stop: status_shutdown is false (403),
// or the request was rejected.
type ShutdownError struct {
	Code int    // HTTP status
	Msg  string // text of the proxy, or the HTTP status line
}

func (e *ShutdownError) Error() string { return e.Msg }

// Shutdown asks the proxy to stop. Nil means it accepted (202) and is
// stopping; an error that is a *ShutdownError is an answer of the proxy; any
// other error means no answer.
func (c *Client) Shutdown(ctx context.Context) error {
	code, body, err := c.post(ctx, wire.ShutdownPath, RequestTimeout)
	if err != nil {
		return err
	}
	if code != http.StatusAccepted {
		msg := string(body)
		if code < http.StatusMultipleChoices {
			msg = fmt.Sprintf("unexpected answer %d", code)
		}
		return &ShutdownError{Code: code, Msg: msg}
	}
	return nil
}
