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
	ActionOff    Action = "off"    // config only: the entity is switched off, it never becomes a rule
)

// Valid reports whether a is an action a config may set: redact, block or off.
// ActionPass is internal and not valid there.
func (a Action) Valid() bool { return a == ActionRedact || a == ActionBlock || a == ActionOff }

// String returns the config text of the action.
func (a Action) String() string { return string(a) }

// SecretRule is implemented by the module that owns the whole-value
// redaction of JSON secret keys (the token module). The engine picks the rule
// by this interface, not by the module name.
type SecretRule interface {
	IsSecretRule() bool
}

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
	secretRule   int // index of the SecretRule rule, -1 if absent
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
		if sr, ok := r.Mod.(SecretRule); ok && sr.IsSecretRule() && r.Action != ActionPass {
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

// secretQualifiers may follow a secret name in a key without changing its
// meaning: secret_key, aws_secret_access_key, token_value, private_key_pem.
// Words such as count, name, type or id are not here: token_count, secret_name,
// token_type and secret_id are not secrets.
var secretQualifiers = map[string]bool{
	"key": true, "value": true, "val": true, "data": true, "access": true,
	"string": true, "str": true, "text": true, "raw": true, "plain": true, "plaintext": true,
	"b64": true, "base64": true, "encoded": true, "pem": true,
}

// isSecretKey reports a key that ends with a secret name ("dbPassword",
// "x-api-key") or holds one as whole words followed only by qualifiers
// ("aws_secret_access_key", "client_secret_value", "access_token_value").
func (e *Engine) isSecretKey(key string) bool {
	if key == "" {
		return false
	}
	n := normKey(key)
	var words []string
	for _, s := range e.secretSuffix {
		if strings.HasSuffix(n, s) {
			return true
		}
		if !strings.Contains(n, s) {
			continue
		}
		if words == nil {
			words = splitWords(key)
		}
		if secretWords(words, s) {
			return true
		}
	}
	return false
}

// secretWords reports whether words[i:j] spell name and every word after j is a qualifier.
func secretWords(words []string, name string) bool {
	for i := range words {
		cat := ""
		for j := i; j < len(words) && len(cat) < len(name); j++ {
			cat += words[j]
			if cat != name {
				continue
			}
			rest := words[j+1:]
			ok := len(rest) > 0
			for _, w := range rest {
				ok = ok && secretQualifiers[w]
			}
			if ok {
				return true
			}
		}
	}
	return false
}

// splitWords splits a key into lower-case words at '_', '-', '.', spaces and
// camelCase boundaries ("AWSSecretAccessKey" -> aws secret access key).
func splitWords(key string) []string {
	var words []string
	start := -1
	flush := func(end int) {
		if start >= 0 && end > start {
			words = append(words, strings.ToLower(key[start:end]))
		}
		start = -1
	}
	isUpper := func(c byte) bool { return c >= 'A' && c <= 'Z' }
	isLower := func(c byte) bool { return c >= 'a' && c <= 'z' }
	for i := 0; i < len(key); i++ {
		c := key[i]
		switch {
		case c == '_' || c == '-' || c == '.' || c == ' ':
			flush(i)
			continue
		case isUpper(c) && start >= 0 && i > 0 &&
			(isLower(key[i-1]) || key[i-1] >= '0' && key[i-1] <= '9' ||
				isUpper(key[i-1]) && i+1 < len(key) && isLower(key[i+1])):
			flush(i)
		}
		if start < 0 {
			start = i
		}
	}
	flush(len(key))
	return words
}

// opaqueKeys hold data that must go back to upstream byte-for-byte: neither
// redacted nor restored (signed thinking blocks).
var opaqueKeys = map[string]bool{"thinking": true, "signature": true}

// toolDefKey is a top-level request key that holds tool definitions.
type toolDefKey string

// Top-level keys with tool definitions. Their schemas are code, not user data:
// redacting a "$schema" date or a number in a description makes the provider
// reject the request. Tool call arguments and results sit in messages and stay
// scanned. Gemini nests function_declarations inside tools, so it is covered.
const (
	keyTools                toolDefKey = "tools"                 // Anthropic, OpenAI Chat and Responses, Gemini
	keyFunctions            toolDefKey = "functions"             // OpenAI legacy
	keyFunctionDeclarations toolDefKey = "function_declarations" // Gemini
	keyFunctionDeclsCamel   toolDefKey = "functionDeclarations"  // Gemini, camelCase
)

// ToolDefKeys is the one table of the skipped keys; the docs are checked against it.
func ToolDefKeys() []string {
	return []string{string(keyTools), string(keyFunctions), string(keyFunctionDeclarations), string(keyFunctionDeclsCamel)}
}

var toolDefKeySet = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range ToolDefKeys() {
		m[k] = true
	}
	return m
}()
