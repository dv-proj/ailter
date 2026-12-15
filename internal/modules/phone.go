package modules

import (
	"fmt"

	"github.com/dv-proj/ailter/internal/filter"
)

type phoneParams struct {
	MinDigits int `json:"min_digits"`
	MaxDigits int `json:"max_digits"` // 0 = no limit
}

// phoneModule finds any sequence of at least min_digits digits, optionally
// separated by spaces and punctuation (- ( ) , / \ _ +), e.g.
// "+7 (916) 123-45-67". A dot is not a separator, so versions and decimal
// numbers ("1.2.3.4.5") do not join into one run. Deliberately aggressive:
// dates like 2026-12-11 match too. It is a hand-written equivalent of the regex
// `[+(]{0,2}\d(?:[ \t(),/\\_+-]{0,3}\d)*`, which is slow on large inputs.
type phoneModule struct{ min, max int }

func buildPhone(a any) (filter.Module, error) {
	pp := a.(*phoneParams)
	if pp.MinDigits < 1 {
		return nil, fmt.Errorf("min_digits must be >= 1")
	}
	if pp.MaxDigits != 0 && pp.MaxDigits < pp.MinDigits {
		return nil, fmt.Errorf("max_digits must be 0 or >= min_digits")
	}
	return &phoneModule{pp.MinDigits, pp.MaxDigits}, nil
}

func (m *phoneModule) Name() string { return string(Phone) }

func (m *phoneModule) MayMatch(text string) bool {
	return denseDigits(text, m.min, (m.min-1)*4+1)
}

func isPhoneSep(c byte) bool {
	switch c {
	case ' ', '\t', '(', ')', ',', '/', '\\', '_', '+', '-':
		return true
	}
	return false
}

func (m *phoneModule) Find(text string) []filter.Match {
	var out []filter.Match
	n := len(text)
	for i := 0; i < n; {
		d := i
		for d < n && (text[d] < '0' || text[d] > '9') {
			d++
		}
		if d >= n {
			break
		}
		s := d
		for k := 0; k < 2 && s > i && (text[s-1] == '+' || text[s-1] == '('); k++ {
			s--
		}
		e, digits := d+1, 1
		for {
			j, cnt := e, 0
			for j < n && cnt < 3 && isPhoneSep(text[j]) {
				j++
				cnt++
			}
			if j < n && text[j] >= '0' && text[j] <= '9' {
				e, digits = j+1, digits+1
				continue
			}
			break
		}
		if digits >= m.min && (m.max == 0 || digits <= m.max) {
			out = append(out, filter.Match{Start: s, End: e})
		}
		i = e
	}
	return out
}
