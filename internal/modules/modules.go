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

// EntityName identifies a built-in entity (the key of `modules.<name>` in the config).
type EntityName string

// Built-in entity names.
const (
	PrivateKey EntityName = "private_key"
	URLCreds   EntityName = "url_creds"
	Token      EntityName = "token"
	Email      EntityName = "email"
	IBAN       EntityName = "iban"
	Card       EntityName = "card"
	RUPassport EntityName = "ru_passport"
	RUSnils    EntityName = "ru_snils"
	RUInn      EntityName = "ru_inn"
	ModuleHost EntityName = "module_host"
	IP         EntityName = "ip"
	Phone      EntityName = "phone"
)

// Spec is a catalogue entry: the defaults for one built-in entity.
type Spec struct {
	Name            EntityName
	Label           string
	Action          filter.Action
	Priority        int
	GenericPriority int                 // 0 when the module has no generic templates
	Norm            func(string) string // allow-list normalization (nil = exact)
	Params          func() any          // pointer to a params struct with defaults (nil = no params)
	Doc             string              // one short line: what the entity detects (shown in the starter config)
	ExampleParams   func() any          // params shown in the starter config instead of Params() (nil = defaults)
	build           func(p any) (filter.Module, error)
}

// Catalogue order is also the tie-break order of the resolution algorithm.
var catalogue = []Spec{
	{Name: PrivateKey, Label: "PRIVATE_KEY", Priority: 100, Doc: "PEM private key blocks.", build: buildPrivateKey},
	{Name: URLCreds, Label: "CREDS", Priority: 95, Doc: "Credentials inside URLs (user:password@host).", build: buildURLCreds},
	{Name: Token, Label: "TOKEN", Priority: 90, GenericPriority: 10, Params: func() any { return defaultTokenParams() }, Doc: "API keys and tokens of known vendors, plus generic secrets by entropy.", build: buildToken},
	{Name: Email, Label: "EMAIL", Priority: 80, Norm: strings.ToLower, Doc: "Email addresses.", build: buildEmail},
	{Name: IBAN, Label: "IBAN", Priority: 75, Norm: normAlnumUpper, Doc: "IBAN bank account numbers.", build: buildIBAN},
	{Name: Card, Label: "CARD", Priority: 70, Norm: normDigits, Doc: "Bank card numbers (checked with the Luhn algorithm).", build: buildCard},
	{Name: RUPassport, Label: "PASSPORT", Priority: 60, Norm: normDigits, Params: func() any { return defaultRUParams(RUPassport) }, Doc: "Russian passport series and number.", build: buildRUPassport},
	{Name: RUSnils, Label: "SNILS", Priority: 60, Norm: normDigits, Params: func() any { return defaultRUParams(RUSnils) }, Doc: "Russian SNILS insurance numbers.", build: buildRUSnils},
	{Name: RUInn, Label: "INN", Priority: 60, Norm: normDigits, Params: func() any { return defaultRUParams(RUInn) }, Doc: "Russian INN tax numbers.", build: buildRUInn},
	{Name: ModuleHost, Label: "HOST", Priority: 65, Norm: strings.ToLower, Params: func() any { return &hostParams{} }, ExampleParams: func() any { return map[string]any{"hosts": []string{"corp.example.com"}} }, Doc: "Your own host names; empty until you list hosts.", build: buildModuleHost},
	{Name: IP, Label: "IP", Priority: 55, Params: func() any { return &ipParams{SkipPrivate: true, V6: true} }, Doc: "IPv4 and IPv6 addresses.", build: buildIP},
	{Name: Phone, Label: "PHONE", Priority: 20, Norm: normDigits, Params: func() any { return &phoneParams{MinDigits: defaultPhoneMinDigits} }, Doc: "Phone numbers (any run of digits of the minimum length).", build: buildPhone},
}

// defaultPhoneMinDigits is the default phone.min_digits.
const defaultPhoneMinDigits = 9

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
func Lookup(name EntityName) (Spec, bool) {
	for _, s := range Catalogue() {
		if s.Name == name {
			return s, true
		}
	}
	return Spec{}, false
}

// Names returns the built-in entity names.
func Names() []EntityName {
	var n []EntityName
	for _, s := range catalogue {
		n = append(n, s.Name)
	}
	return n
}

// EffectiveParams decodes params over the defaults (strict) and returns the
// resulting params struct (nil for modules without params).
func EffectiveParams(name EntityName, params json.RawMessage) (any, error) {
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
func Build(name EntityName, params json.RawMessage) (filter.Module, error) {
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
			s, e := group1(idx)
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
