// Package filter contains the module-agnostic redaction engine.
package filter

import (
	"errors"
	"fmt"
	"strings"
)

// Match is a half-open byte range [Start, End) of sensitive data found in a string.
type Match struct {
	Start, End int
	// Generic marks a low-confidence template; it is ranked with the rule's
	// GenericPriority instead of Priority.
	Generic bool
	// Pass tells the engine to keep this span unchanged (but it still takes
	// part in overlap resolution, e.g. a private IP keeps "phone" off it).
	Pass bool
}

// Module detects one category of sensitive data (phones, emails, tokens, ...).
// Find must be a pure function of its argument: results may be cached.
type Module interface {
	Name() string
	Find(text string) []Match
}

// Prefilter is an optional fast reject. MayMatch must never give false negatives.
type Prefilter interface {
	MayMatch(text string) bool
}

// Action says what the engine does with a span.
type Action string

const (
	ActionRedact Action = "redact" // replace with a placeholder
	ActionBlock  Action = "block"  // reject the whole request
	ActionPass   Action = "pass"   // internal: keep the text (allow-listed and excluded spans)
)

// Rule binds a module to its label, action and priorities.
type Rule struct {
	Mod             Module
	Label           string // placeholder label, e.g. "PHONE"
	Action          Action
	Priority        int // used when Match.Generic == false
	GenericPriority int // used when Match.Generic == true
	Allow           *AllowList
}

// ErrTimeout is reported by Session.Err when the scan budget is exceeded.
var ErrTimeout = errors.New("scan timeout")

// Engine is an immutable set of rules; safe for concurrent use.
type Engine struct {
	rules []Rule
	pf    []Prefilter
	opts  Options

	skipKeys     map[string]bool
	secretSuffix []string
	secretRule   int // index of the "token" rule, -1 if absent
	ph           placeholderFormat
	cache        *cache
}

// NewEngine validates the rules and options and builds an engine.
func NewEngine(rules []Rule, opts Options) (*Engine, error) {
	d := DefaultOptions()
	if opts.Placeholder == "" {
		opts.Placeholder = d.Placeholder
	}
	ph, err := parsePlaceholder(opts.Placeholder)
	if err != nil {
		return nil, err
	}
	e := &Engine{rules: rules, opts: opts, ph: ph, secretRule: -1, skipKeys: map[string]bool{}}
	labels := map[string]string{}
	for i, r := range rules {
		if r.Mod == nil {
			return nil, fmt.Errorf("rule %d: nil module", i)
		}
		if r.Action != ActionPass {
			if r.Label == "" {
				return nil, fmt.Errorf("rule %q: empty label", r.Mod.Name())
			}
			if prev, ok := labels[r.Label]; ok {
				return nil, fmt.Errorf("duplicate label %q (%s, %s)", r.Label, prev, r.Mod.Name())
			}
			labels[r.Label] = r.Mod.Name()
		}
		pf, _ := r.Mod.(Prefilter)
		e.pf = append(e.pf, pf)
		if r.Mod.Name() == "token" && r.Action != ActionPass {
			e.secretRule = i
		}
	}
	for _, k := range opts.SkipKeys {
		e.skipKeys[k] = true
	}
	for _, k := range opts.SecretKeys {
		if n := normKey(k); n != "" {
			e.secretSuffix = append(e.secretSuffix, n)
		}
	}
	if opts.CacheBytes > 0 {
		e.cache = newCache(opts.CacheBytes)
	}
	return e, nil
}

// Names returns the registered rules as name=action/priority (for logging).
func (e *Engine) Names() []string {
	out := make([]string, 0, len(e.rules))
	for _, r := range e.rules {
		out = append(out, fmt.Sprintf("%s=%s/%d", r.Mod.Name(), r.Action, r.Priority))
	}
	return out
}

func normKey(k string) string {
	k = strings.ToLower(k)
	k = strings.ReplaceAll(k, "_", "")
	return strings.ReplaceAll(k, "-", "")
}

func (e *Engine) isSecretKey(key string) bool {
	if key == "" {
		return false
	}
	n := normKey(key)
	for _, s := range e.secretSuffix {
		if strings.HasSuffix(n, s) {
			return true
		}
	}
	return false
}

// opaqueKeys hold data that must go back to upstream byte-for-byte: neither
// redacted nor restored (signed thinking blocks).
var opaqueKeys = map[string]bool{"thinking": true, "signature": true}
