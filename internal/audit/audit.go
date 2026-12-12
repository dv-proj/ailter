// Package audit writes the JSONL audit log. Records never contain values,
// parts of values or surrounding text.
package audit

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/dv-proj/ailter/internal/logfile"
	"github.com/dv-proj/ailter/internal/mode"
)

// Outcome is what happened to a request.
type Outcome string

// The request outcomes (audit and log values).
const (
	OutcomeForwarded Outcome = "forwarded" // sent upstream, redacted when there were findings
	OutcomeBlocked   Outcome = "blocked"   // rejected with a block response
	OutcomeDryRun    Outcome = "dry_run"   // sent upstream unchanged (dry_run mode)
	OutcomeError     Outcome = "error"     // rejected because the scan failed
)

// String returns the audit text of the outcome.
func (o Outcome) String() string { return string(o) }

// Item is one finding (only with detail).
type Item struct {
	Entity string `json:"entity"`
	Path   string `json:"path"`
	Len    int    `json:"len"`
	FP     string `json:"fp,omitempty"`
}

// Record is one audit line.
type Record struct {
	TS       string         `json:"ts"`
	Req      string         `json:"req"`
	Method   string         `json:"method"`
	Path     string         `json:"path"`
	Mode     mode.Mode      `json:"mode"`
	Outcome  Outcome        `json:"outcome"`
	Bytes    int            `json:"bytes"`
	ScanMS   int64          `json:"scan_ms"`
	Findings map[string]int `json:"findings"`
	Blocked  []string       `json:"blocked"`
	Items    []Item         `json:"items,omitempty"`
}

// Writer appends records to a file; a nil *Writer is a no-op.
type Writer struct {
	f           *logfile.Writer
	detail      bool
	fingerprint bool
	key         []byte
}

// New opens (or creates, mode 0600) the audit file. An empty path returns nil.
func New(path string, maxMB int, detail, fingerprint bool) (*Writer, error) {
	if path == "" {
		return nil, nil
	}
	w := &Writer{detail: detail, fingerprint: fingerprint}
	if fingerprint {
		w.key = make([]byte, 32)
		if _, err := rand.Read(w.key); err != nil {
			return nil, err
		}
	}
	f, err := logfile.Open(path, maxMB, 1)
	if err != nil {
		return nil, err
	}
	w.f = f
	return w, nil
}

// Detail reports whether items are written.
func (w *Writer) Detail() bool { return w != nil && w.detail }

// Fingerprint returns the 8-hex HMAC-SHA256 of v, or "" when fingerprints are
// off. The key is random per process and never stored.
func (w *Writer) Fingerprint(v string) string {
	if w == nil || !w.fingerprint {
		return ""
	}
	h := hmac.New(sha256.New, w.key)
	h.Write([]byte(v))
	return hex.EncodeToString(h.Sum(nil)[:4])
}

// FingerprintFunc returns Fingerprint as a function, or nil when off.
func (w *Writer) FingerprintFunc() func(string) string {
	if w == nil || !w.fingerprint {
		return nil
	}
	return w.Fingerprint
}

// Write appends one record, rotating the file at max size.
func (w *Writer) Write(r Record) error {
	if w == nil {
		return nil
	}
	if r.TS == "" {
		r.TS = time.Now().UTC().Format(time.RFC3339)
	}
	if r.Findings == nil {
		r.Findings = map[string]int{}
	}
	if r.Blocked == nil {
		r.Blocked = []string{}
	}
	if !w.detail {
		r.Items = nil
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	_, err = w.f.Write(b)
	return err
}

// Close closes the file.
func (w *Writer) Close() error {
	if w == nil {
		return nil
	}
	return w.f.Close()
}
