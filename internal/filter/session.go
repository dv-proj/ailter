package filter

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Item is one finding, kept for logs, audit and the scan command.
type Item struct {
	Entity string
	// Placeholder is the exact text put into the request.
	Placeholder string
	Label       string
	Action      Action
	Path        string // JSON path ("" for a plain-text body)
	Offset      int    // byte offset in the scanned string
	Len         int
	FP          string // value fingerprint (only with Options.Fingerprint)
	Value       string // original value (only with Session.KeepValues)
}

const maxItems = 100000

// Session holds per-request state: stable placeholders and findings.
// It is used by one goroutine.
type Session struct {
	e        *Engine
	seen     map[string]string // label+"\x00"+value -> placeholder
	counts   map[string]int
	reserved map[string]map[int]bool
	maxPH    int

	Findings map[string]int // entity -> number of winning matches (not pass)
	Blocked  []string       // entities whose action is block and that matched

	// Settings the caller may set before scanning.
	Deadline   time.Time // zero = no limit
	WantItems  bool      // collect Items
	KeepValues bool      // store original values in Items (local scan only)
	// OnReplace, if set, is called for every replaced value with the entity
	// name, the exact placeholder written into the text and the original value.
	// It runs on the scanning goroutine, also for block findings and in dry_run.
	OnReplace func(entity, placeholder, value string)

	Items       []Item
	BlockPath   string // path of the first block finding
	BlockEntity string
	timedOut    bool

	// current position, for paths
	curPath func() string
}

// NewSession starts a request-scoped session.
func (e *Engine) NewSession() *Session {
	return &Session{e: e, seen: map[string]string{}, counts: map[string]int{},
		reserved: map[string]map[int]bool{}, Findings: map[string]int{}}
}

// Err returns ErrTimeout if the deadline was exceeded.
func (s *Session) Err() error {
	if s.timedOut {
		return ErrTimeout
	}
	return nil
}

func (s *Session) expired() bool {
	if s.timedOut {
		return true
	}
	if !s.Deadline.IsZero() && time.Now().After(s.Deadline) {
		s.timedOut = true
	}
	return s.timedOut
}

// Redact replaces every detected span of one string with a placeholder like
// [PHONE_1]. Equal values get equal placeholders within one session.
func (s *Session) Redact(text string) string {
	s.reserve(text)
	return s.redact(text, false)
}

// RedactText is Redact for a whole non-JSON request body.
func (s *Session) RedactText(text string) string { return s.Redact(text) }

func (s *Session) redact(text string, secret bool) string {
	if s.expired() {
		return text
	}
	spans, ok := s.e.resolveCached(s, text, secret)
	if !ok || s.expired() {
		return text
	}
	if len(spans) == 0 {
		return text
	}
	var b strings.Builder
	pos := 0
	for _, sp := range spans {
		r := &s.e.rules[sp.Rule]
		name := r.Mod.Name()
		s.Findings[name]++
		if sp.Action == ActionBlock {
			s.markBlocked(name)
		}
		b.WriteString(text[pos:sp.Start])
		b.WriteString(s.replace(r, sp, name, text[sp.Start:sp.End]))
		pos = sp.End
	}
	b.WriteString(text[pos:])
	return b.String()
}

func (s *Session) record(r *Rule, sp span, name, value, ph string) {
	path := ""
	if s.curPath != nil {
		path = s.curPath()
	}
	if sp.Action == ActionBlock && s.BlockEntity == "" {
		s.BlockEntity, s.BlockPath = name, path
	}
	if !s.WantItems || len(s.Items) >= maxItems {
		return
	}
	it := Item{Entity: name, Placeholder: ph, Label: r.Label, Action: sp.Action, Path: path, Offset: sp.Start, Len: sp.End - sp.Start}
	if s.e.opts.Fingerprint != nil {
		it.FP = s.e.opts.Fingerprint(value)
	}
	if s.KeepValues {
		it.Value = value
	}
	s.Items = append(s.Items, it)
}

func (s *Session) markBlocked(name string) {
	for _, n := range s.Blocked {
		if n == name {
			return
		}
	}
	s.Blocked = append(s.Blocked, name)
}

// reserve notes placeholder-shaped text in the input so that the counters skip
// those numbers and literal user text is never "restored" into something else.
func (s *Session) reserve(text string) {
	ph := s.e.ph
	if strings.IndexByte(text, ph.first) < 0 {
		return
	}
	for _, m := range ph.reserve.FindAllStringSubmatch(text, -1) {
		label, num := m[1], m[2]
		if !ph.labelFirst() {
			label, num = m[2], m[1]
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			continue
		}
		if s.reserved[label] == nil {
			s.reserved[label] = map[int]bool{}
		}
		s.reserved[label][n] = true
	}
}

// isPlaceholder reports whether the whole string is one placeholder.
func (s *Session) isPlaceholder(str string) bool {
	loc := s.e.ph.reserve.FindStringIndex(str)
	return loc != nil && loc[0] == 0 && loc[1] == len(str)
}

// replace returns the placeholder for value, records the finding when items or
// a block need it, and reports the replacement.
func (s *Session) replace(r *Rule, sp span, entity, value string) string {
	p := s.placeholder(r.Label, value)
	if s.WantItems || sp.Action == ActionBlock {
		s.record(r, sp, entity, value, p)
	}
	if s.OnReplace != nil {
		s.OnReplace(entity, p, value)
	}
	return p
}

func (s *Session) placeholder(label, value string) string {
	key := label + "\x00" + value
	if p, ok := s.seen[key]; ok {
		return p
	}
	n := s.counts[label]
	for {
		n++
		if !s.reserved[label][n] {
			break
		}
	}
	s.counts[label] = n
	p := s.e.ph.make(label, n)
	if len(p) > s.maxPH {
		s.maxPH = len(p)
	}
	s.seen[key] = p
	return p
}

// FirstBlock describes the first blocking finding ("token at messages[0].content").
func (s *Session) FirstBlock() string {
	if s.BlockEntity == "" {
		return ""
	}
	if s.BlockPath == "" {
		return s.BlockEntity + " in the request body"
	}
	return fmt.Sprintf("%s at %s", s.BlockEntity, s.BlockPath)
}
