// Package replog writes the replacements file: one line per replaced value,
// with the original value in clear text. It is opt-in (audit.replacements) and
// the file is as sensitive as the requests themselves.
package replog

import (
	"crypto/sha256"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/dv-proj/ailter/internal/audit"
	"github.com/dv-proj/ailter/internal/logfile"
)

const (
	// maxValue is the longest value written, in bytes; a longer one is cut at a
	// rune boundary and ends with ellipsis.
	maxValue = 4096
	ellipsis = "..."
	// maxSeen bounds the set of written records; it is cleared when full, so a
	// long-running process may write a repeated record again.
	maxSeen = 100000
	sep     = ":"
)

// escaper keeps a record on one line.
var escaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`)

// Writer appends replacement records to a file. A nil *Writer is a no-op. It
// is safe for concurrent use.
type Writer struct {
	f    *logfile.Writer
	fp   func(string) string
	mu   sync.Mutex
	seen map[[sha256.Size]byte]struct{}
}

// New opens (or creates, mode 0600) the replacements file; maxMB and keep are
// its rotation. fp fingerprints the values; nil makes a new random key, so the
// codes match the audit "fp" only when the audit writer's function is passed.
// An empty path returns nil.
func New(path string, maxMB, keep int, fp func(string) string) (*Writer, error) {
	if path == "" {
		return nil, nil
	}
	if fp == nil {
		var err error
		if fp, err = audit.NewFingerprint(); err != nil {
			return nil, err
		}
	}
	f, err := logfile.Open(path, maxMB, keep)
	if err != nil {
		return nil, err
	}
	return &Writer{f: f, fp: fp, seen: map[[sha256.Size]byte]struct{}{}}, nil
}

// Write appends "<fingerprint>:<entity>:<placeholder>:<value>" unless the same
// triple was written before by this writer.
func (w *Writer) Write(entity, placeholder, value string) error {
	if w == nil {
		return nil
	}
	if !w.first(entity, placeholder, value) {
		return nil
	}
	_, err := w.f.Write([]byte(w.fp(value) + sep + entity + sep + placeholder + sep + format(value) + "\n"))
	return err
}

// first records the triple and reports whether it is new.
func (w *Writer) first(entity, placeholder, value string) bool {
	h := sha256.New()
	for _, part := range []string{entity, placeholder, value} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	var k [sha256.Size]byte
	h.Sum(k[:0])
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.seen[k]; ok {
		return false
	}
	if len(w.seen) >= maxSeen {
		clear(w.seen)
	}
	w.seen[k] = struct{}{}
	return true
}

// format cuts a long value and escapes it into one line.
func format(v string) string {
	if len(v) > maxValue {
		cut := maxValue
		for cut > 0 && !utf8.RuneStart(v[cut]) {
			cut--
		}
		v = v[:cut] + ellipsis
	}
	return escaper.Replace(v)
}

// Close closes the file.
func (w *Writer) Close() error {
	if w == nil {
		return nil
	}
	return w.f.Close()
}
