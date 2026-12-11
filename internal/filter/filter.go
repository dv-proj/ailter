// Package filter contains the module-agnostic redaction engine.
package filter

import (
	"fmt"
	"sort"
	"strings"
)

// Match is a half-open byte range [Start, End) of sensitive data found in a string.
type Match struct {
	Start, End int
}

// Module detects one category of sensitive data (phones, emails, tokens, ...).
type Module interface {
	Name() string
	Find(text string) []Match
}

// Action says what the engine does when a module finds something.
type Action string

const (
	ActionRedact Action = "redact" // replace with a placeholder
	ActionBlock  Action = "block"  // reject the whole request
)

type entry struct {
	mod    Module
	action Action
}

// Engine is an immutable set of modules; safe for concurrent use.
type Engine struct {
	entries []entry
}

func NewEngine() *Engine { return &Engine{} }

// Add registers a module. Call before serving requests.
func (e *Engine) Add(m Module, a Action) { e.entries = append(e.entries, entry{m, a}) }

// Names returns registered module names with their actions (for logging).
func (e *Engine) Names() []string {
	var out []string
	for _, en := range e.entries {
		out = append(out, fmt.Sprintf("%s=%s", en.mod.Name(), en.action))
	}
	return out
}

// Session holds per-request state: stable placeholders and findings.
type Session struct {
	e        *Engine
	seen     map[string]string // module+"\x00"+value -> placeholder
	counts   map[string]int
	Findings map[string]int // module -> number of matches
	Blocked  []string       // modules whose action is block and that matched
}

func (e *Engine) NewSession() *Session {
	return &Session{e: e, seen: map[string]string{}, counts: map[string]int{}, Findings: map[string]int{}}
}

type found struct {
	Match
	en entry
}

// Redact replaces every detected span with a placeholder like [PHONE_1].
// Equal values get equal placeholders within one session.
func (s *Session) Redact(text string) string {
	var all []found
	for _, en := range s.e.entries {
		for _, m := range en.mod.Find(text) {
			if m.Start >= 0 && m.End > m.Start && m.End <= len(text) {
				all = append(all, found{m, en})
			}
		}
	}
	if len(all) == 0 {
		return text
	}
	// Leftmost first; for equal start, longest first. Overlaps are dropped.
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Start != all[j].Start {
			return all[i].Start < all[j].Start
		}
		return all[i].End > all[j].End
	})
	var b strings.Builder
	pos := 0
	for _, f := range all {
		if f.Start < pos {
			continue
		}
		name := f.en.mod.Name()
		s.Findings[name]++
		if f.en.action == ActionBlock {
			s.markBlocked(name)
		}
		b.WriteString(text[pos:f.Start])
		b.WriteString(s.placeholder(name, text[f.Start:f.End]))
		pos = f.End
	}
	b.WriteString(text[pos:])
	return b.String()
}

func (s *Session) markBlocked(name string) {
	for _, n := range s.Blocked {
		if n == name {
			return
		}
	}
	s.Blocked = append(s.Blocked, name)
}

func (s *Session) placeholder(module, value string) string {
	key := module + "\x00" + value
	if p, ok := s.seen[key]; ok {
		return p
	}
	s.counts[module]++
	p := fmt.Sprintf("[%s_%d]", strings.ToUpper(module), s.counts[module])
	s.seen[key] = p
	return p
}
