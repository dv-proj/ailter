package modules

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dv-proj/ailter/internal/filter"
)

type ruParams struct {
	RequireContext bool     `json:"require_context"`
	Context        []string `json:"context"`
}

// ruContext are the default context words of each RU identifier.
var ruContext = map[EntityName][]string{
	RUPassport: {"паспорт", "passport", "серия"},
	RUSnils:    {"снилс", "snils"},
	RUInn:      {"инн", "inn"},
}

func defaultRUParams(kind EntityName) *ruParams {
	return &ruParams{RequireContext: true, Context: slices.Clone(ruContext[kind])} // a copy: decoding the params writes into the slice
}

// contextBytes is how far before a match a context keyword may end.
const contextBytes = 40

// ruModule detects a Russian identifier by regex, checksum and context words.
type ruModule struct {
	name    string
	n, span int // the shortest match has n digits within span bytes
	pat     pat
	valid   func(digits string) bool
	ctx     []string
	need    bool
}

func newRU(name EntityName, expr string, n, span int, valid func(string) bool, a any) (filter.Module, error) {
	pp := a.(*ruParams)
	if pp.RequireContext && len(pp.Context) == 0 {
		return nil, fmt.Errorf("require_context needs a non-empty context list")
	}
	m := &ruModule{name: string(name), n: n, span: span, pat: p(expr, nil), valid: valid, need: pp.RequireContext}
	for _, c := range pp.Context {
		if c == "" {
			return nil, fmt.Errorf("empty context word")
		}
		m.ctx = append(m.ctx, strings.ToLower(c))
	}
	return m, nil
}

func (m *ruModule) Name() string { return m.name }

func (m *ruModule) MayMatch(text string) bool { return denseDigits(text, m.n, m.span) }

func (m *ruModule) Find(text string) []filter.Match {
	var out []filter.Match
	for _, w := range buildWindows(text, denseAnchors(text, m.n, m.span), m.span+2) {
		out = append(out, m.find(text, w)...)
	}
	return out
}

// find scans one window; context words are looked up in the whole text.
func (m *ruModule) find(text string, w window) []filter.Match {
	var out []filter.Match
	for _, idx := range m.pat.re.FindAllStringSubmatchIndex(text[w.s:w.e], -1) {
		s, e := group1(idx)
		s, e = w.s+s, w.s+e
		if m.valid != nil && !m.valid(normDigits(text[s:e])) {
			continue
		}
		if m.need && !m.hasContext(text, s) {
			continue
		}
		out = append(out, filter.Match{Start: s, End: e})
	}
	return out
}

// hasContext looks for a keyword in the contextBytes before start. A keyword
// must start at a word boundary ("winner" is not "inn"); short keywords must
// also end at one, longer ones may carry an ending (паспорта). RE2 has no \b for
// Cyrillic, so the neighbours are checked as runes.
func (m *ruModule) hasContext(text string, start int) bool {
	from := start - contextBytes
	if from < 0 {
		from = 0
	}
	for from < start && !utf8.RuneStart(text[from]) {
		from++
	}
	w := strings.ToLower(text[from:start])
	for _, c := range m.ctx {
		short := utf8.RuneCountInString(c) <= 5
		for off := 0; ; {
			i := strings.Index(w[off:], c)
			if i < 0 {
				break
			}
			i += off
			off = i + 1
			for off < len(w) && !utf8.RuneStart(w[off]) {
				off++
			}
			var before rune = -1
			if i > 0 {
				before, _ = utf8.DecodeLastRuneInString(w[:i])
			} else if from > 0 {
				before, _ = utf8.DecodeLastRuneInString(text[:from])
			}
			if before >= 0 && isCtxWordRune(before, true) {
				continue
			}
			if short && i+len(c) < len(w) {
				after, _ := utf8.DecodeRuneInString(w[i+len(c):])
				if isCtxWordRune(after, false) {
					continue
				}
			}
			return true
		}
	}
	return false
}

// isCtxWordRune: a letter or underscore (and a digit before the word) glues to a keyword.
func isCtxWordRune(r rune, digits bool) bool {
	return r == '_' || unicode.IsLetter(r) || digits && unicode.IsDigit(r)
}

func buildRUPassport(a any) (filter.Module, error) {
	return newRU(RUPassport, `\b\d{2} ?\d{2} ?\d{6}\b`, 10, 12, nil, a)
}

func buildRUSnils(a any) (filter.Module, error) {
	return newRU(RUSnils, `\b\d{3}-?\d{3}-?\d{3}[ -]?\d{2}\b`, 11, 14, validSnils, a)
}

func buildRUInn(a any) (filter.Module, error) {
	return newRU(RUInn, `\b(\d{10}|\d{12})\b`, 10, 10, validINN, a)
}

func validSnils(d string) bool {
	if len(d) != 11 {
		return false
	}
	sum := 0
	for i := 0; i < 9; i++ {
		sum += int(d[i]-'0') * (9 - i)
	}
	ctrl := sum % 101
	if ctrl == 100 {
		ctrl = 0
	}
	return ctrl == int(d[9]-'0')*10+int(d[10]-'0')
}

func innDigit(d string, w []int) int {
	sum := 0
	for i, k := range w {
		sum += int(d[i]-'0') * k
	}
	return sum % 11 % 10
}

func validINN(d string) bool {
	switch len(d) {
	case 10:
		return innDigit(d, []int{2, 4, 10, 3, 5, 9, 4, 6, 8}) == int(d[9]-'0')
	case 12:
		return innDigit(d, []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}) == int(d[10]-'0') &&
			innDigit(d, []int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8}) == int(d[11]-'0')
	}
	return false
}
