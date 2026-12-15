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
	PH     string `json:"ph,omitempty"`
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

// Keep is the number of rotated audit files kept; the replacements file next to
// the audit file keeps the same number.
const Keep = 1

// Writer appends records to a file; a nil *Writer is a no-op.
type Writer struct {
	f      *logfile.Writer
	detail bool
	fp     func(string) string // nil when fingerprints are off
}

// New opens (or creates, mode 0600) the audit file. An empty path returns nil.
func New(path string, maxMB int, detail, fingerprint bool) (*Writer, error) {
	if path == "" {
		return nil, nil
	}
	w := &Writer{detail: detail}
	if fingerprint {
		fp, err := NewFingerprint()
		if err != nil {
			return nil, err
		}
		w.fp = fp
	}
	f, err := logfile.Open(path, maxMB, Keep)
	if err != nil {
		return nil, err
	}
	w.f = f
	return w, nil
}

// Detail reports whether items are written.
func (w *Writer) Detail() bool { return w != nil && w.detail }

// NewFingerprint returns a function that gives the 8-hex HMAC-SHA256 of a
// value. The key is random, lives only in the returned function and is never
// stored, so the fingerprints of one process do not match those of another.
func NewFingerprint() (func(string) string, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return func(v string) string {
		h := hmac.New(sha256.New, key)
		h.Write([]byte(v))
		return hex.EncodeToString(h.Sum(nil)[:4])
	}, nil
}

// Fingerprint returns the 8-hex HMAC-SHA256 of v, or "" when fingerprints are
// off.
func (w *Writer) Fingerprint(v string) string {
	if w == nil || w.fp == nil {
		return ""
	}
	return w.fp(v)
}

// FingerprintFunc returns Fingerprint as a function, or nil when off.
func (w *Writer) FingerprintFunc() func(string) string {
	if w == nil {
		return nil
	}
	return w.fp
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
