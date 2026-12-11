// Package modules holds the built-in detectors, the exclusions and the
// custom-entity builder. To add a detector, implement filter.Module in a new
// file and add it to the catalogue below.
package modules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
)

// Spec is a catalogue entry: the defaults for one built-in entity.
type Spec struct {
	Name            string
	Label           string
	Action          filter.Action
	Priority        int
	GenericPriority int                 // 0 when the module has no generic templates
	Norm            func(string) string // allow-list normalization (nil = exact)
	Params          func() any          // pointer to a params struct with defaults (nil = no params)
	build           func(p any) (filter.Module, error)
}

// Catalogue order is also the tie-break order of the resolution algorithm.
var catalogue = []Spec{
	{Name: "private_key", Label: "PRIVATE_KEY", Priority: 100, build: buildPrivateKey},
	{Name: "url_creds", Label: "CREDS", Priority: 95, build: buildURLCreds},
	{Name: "token", Label: "TOKEN", Priority: 90, GenericPriority: 10, Params: func() any { return defaultTokenParams() }, build: buildToken},
	{Name: "email", Label: "EMAIL", Priority: 80, Norm: strings.ToLower, build: buildEmail},
	{Name: "iban", Label: "IBAN", Priority: 75, Norm: normAlnumUpper, build: buildIBAN},
	{Name: "card", Label: "CARD", Priority: 70, Norm: normDigits, build: buildCard},
	{Name: "ru_passport", Label: "PASSPORT", Priority: 60, Norm: normDigits, Params: func() any { return defaultRUParams("passport") }, build: buildRUPassport},
	{Name: "ru_snils", Label: "SNILS", Priority: 60, Norm: normDigits, Params: func() any { return defaultRUParams("snils") }, build: buildRUSnils},
	{Name: "ru_inn", Label: "INN", Priority: 60, Norm: normDigits, Params: func() any { return defaultRUParams("inn") }, build: buildRUInn},
	{Name: "module_host", Label: "HOST", Priority: 65, Norm: strings.ToLower, Params: func() any { return &hostParams{} }, build: buildModuleHost},
	{Name: "ip", Label: "IP", Priority: 55, Params: func() any { return &ipParams{SkipPrivate: true, V6: true} }, build: buildIP},
	{Name: "phone", Label: "PHONE", Priority: 20, Norm: normDigits, Params: func() any { return &phoneParams{MinDigits: 6} }, build: buildPhone},
}

// CustomPriority and CustomAction are the defaults of custom entities.
const CustomPriority = 85

// Catalogue returns the built-in entity specs in resolution order.
func Catalogue() []Spec {
	out := make([]Spec, len(catalogue))
	for i, s := range catalogue {
		s.Action = filter.ActionRedact
		out[i] = s
	}
	return out
}

// Lookup finds a spec by name.
func Lookup(name string) (Spec, bool) {
	for _, s := range Catalogue() {
		if s.Name == name {
			return s, true
		}
	}
	return Spec{}, false
}

// Names returns the built-in entity names.
func Names() []string {
	var n []string
	for _, s := range catalogue {
		n = append(n, s.Name)
	}
	return n
}

// EffectiveParams decodes params over the defaults (strict) and returns the
// resulting params struct (nil for modules without params).
func EffectiveParams(name string, params json.RawMessage) (any, error) {
	s, ok := Lookup(name)
	if !ok {
		return nil, fmt.Errorf("unknown module %q (available: %v)", name, Names())
	}
	if s.Params == nil {
		if len(bytes.TrimSpace(params)) > 0 && string(bytes.TrimSpace(params)) != "{}" && string(bytes.TrimSpace(params)) != "null" {
			return nil, fmt.Errorf("module %q takes no params", name)
		}
		return nil, nil
	}
	p := s.Params()
	if len(bytes.TrimSpace(params)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(params))
		dec.DisallowUnknownFields()
		if err := dec.Decode(p); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// Build creates a built-in module with the given params (nil = defaults).
func Build(name string, params json.RawMessage) (filter.Module, error) {
	p, err := EffectiveParams(name, params)
	if err != nil {
		return nil, err
	}
	for _, s := range catalogue {
		if s.Name == name {
			return s.build(p)
		}
	}
	return nil, fmt.Errorf("unknown module %q", name)
}

// ---- helpers shared by modules ----

// pat is one regex template with an optional validator for its matches.
type pat struct {
	re *regexp.Regexp
	ok func(string) bool
}

func p(expr string, ok func(string) bool) pat { return pat{regexp.MustCompile(expr), ok} }

// regexModule is a helper for regex-based detectors. If a pattern has a
// capture group 1, only that group is reported (e.g. the value of key=value).
type regexModule struct {
	name     string
	patterns []pat
	prefilt  func(string) bool
	// wins, if set, limits the regexes to windows around anchors (same
	// matches as on the whole string, much faster on large inputs).
	wins func(string) []window
}

func (m *regexModule) Name() string { return m.name }

func (m *regexModule) MayMatch(text string) bool { return m.prefilt == nil || m.prefilt(text) }

func (m *regexModule) Find(text string) []filter.Match {
	if m.wins != nil {
		return findWindows(text, m.wins(text), m.find)
	}
	return m.find(text)
}

func (m *regexModule) find(text string) []filter.Match {
	var out []filter.Match
	for _, pt := range m.patterns {
		for _, idx := range pt.re.FindAllStringSubmatchIndex(text, -1) {
			s, e := idx[0], idx[1]
			if len(idx) >= 4 && idx[2] >= 0 {
				s, e = idx[2], idx[3]
			}
			if e <= s || (pt.ok != nil && !pt.ok(text[s:e])) {
				continue
			}
			out = append(out, filter.Match{Start: s, End: e})
		}
	}
	return out
}

func digits(s string) []int {
	var d []int
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= '0' && c <= '9' {
			d = append(d, int(c-'0'))
		}
	}
	return d
}

func normDigits(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func normAlnumUpper(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z':
			b.WriteByte(c - 32)
		case c >= '0' && c <= '9', c >= 'A' && c <= 'Z':
			b.WriteByte(c)
		}
	}
	return b.String()
}

// hasDigitRun reports whether text has at least n ASCII digits (one pass).
func hasDigits(text string, n int) bool {
	if n <= 0 {
		return true
	}
	c := 0
	for i := 0; i < len(text); i++ {
		if text[i] >= '0' && text[i] <= '9' {
			if c++; c >= n {
				return true
			}
		}
	}
	return false
}

// containsFold reports whether lower-case sub occurs in s ignoring ASCII case.
func containsFold(s, sub string) bool {
	n := len(sub)
	for i := 0; i+n <= len(s); i++ {
		if s[i]|0x20 == sub[0] && strings.EqualFold(s[i:i+n], sub) {
			return true
		}
	}
	return false
}
