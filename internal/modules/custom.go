package modules

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dv-proj/ailter/internal/filter"
)

// CustomSpec describes a user-defined entity.
type CustomSpec struct {
	Name          string
	Literals      []string
	CaseSensitive bool
	Patterns      []string
}

type customModule struct {
	name string
	lit  *regexp.Regexp
	pats []*regexp.Regexp
}

// BuildCustom compiles literals into one regex of QuoteMeta alternatives
// (longest first) and patterns as RE2.
func BuildCustom(c CustomSpec) (filter.Module, error) {
	if len(c.Literals) == 0 && len(c.Patterns) == 0 {
		return nil, fmt.Errorf("at least one of literals and patterns is required")
	}
	m := &customModule{name: c.Name}
	if len(c.Literals) > 0 {
		lits := append([]string(nil), c.Literals...)
		sort.SliceStable(lits, func(i, j int) bool { return len(lits[i]) > len(lits[j]) })
		var alts []string
		for i, l := range lits {
			if l == "" {
				return nil, fmt.Errorf("literals[%d]: empty literal", i)
			}
			// any run of whitespace (a line break, a double or no-break space) matches a space
			a := spaceRe.ReplaceAllString(regexp.QuoteMeta(l), `[\s\x{a0}\x{202f}]+`)
			if isASCIIWord(l[0]) {
				a = `\b` + a
			}
			if isASCIIWord(l[len(l)-1]) {
				a += `\b`
			}
			alts = append(alts, a)
		}
		expr := "(?:" + strings.Join(alts, "|") + ")"
		if !c.CaseSensitive {
			expr = "(?i)" + expr
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, fmt.Errorf("literals: %v", err)
		}
		m.lit = re
	}
	for i, ps := range c.Patterns {
		re, err := regexp.Compile(ps)
		if err != nil {
			return nil, fmt.Errorf("patterns[%d]: %v", i, err)
		}
		if re.MatchString("") {
			return nil, fmt.Errorf("patterns[%d]: %q matches the empty string", i, ps)
		}
		m.pats = append(m.pats, re)
	}
	return m, nil
}

var spaceRe = regexp.MustCompile(`[ \t\r\n\x{a0}\x{202f}]+`)

func isASCIIWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func (m *customModule) Name() string { return m.name }

func (m *customModule) Find(text string) []filter.Match {
	var out []filter.Match
	if m.lit != nil {
		for _, ix := range m.lit.FindAllStringIndex(text, -1) {
			if ix[1] > ix[0] && wordBounded(text, ix[0], ix[1]) {
				out = append(out, filter.Match{Start: ix[0], End: ix[1]})
			}
		}
	}
	for _, re := range m.pats {
		for _, idx := range re.FindAllStringSubmatchIndex(text, -1) {
			s, e := idx[0], idx[1]
			if len(idx) >= 4 && idx[2] >= 0 {
				s, e = idx[2], idx[3]
			}
			if e > s {
				out = append(out, filter.Match{Start: s, End: e})
			}
		}
	}
	return out
}

// wordBounded extends \b to non-ASCII letters: a literal that starts (ends)
// with a letter or digit must not touch another letter or digit.
func wordBounded(text string, s, e int) bool {
	if r, _ := utf8.DecodeRuneInString(text[s:e]); isWordRune(r) && s > 0 {
		if pr, _ := utf8.DecodeLastRuneInString(text[:s]); isWordRune(pr) {
			return false
		}
	}
	if r, _ := utf8.DecodeLastRuneInString(text[s:e]); isWordRune(r) && e < len(text) {
		if nr, _ := utf8.DecodeRuneInString(text[e:]); isWordRune(nr) {
			return false
		}
	}
	return true
}

func isWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
