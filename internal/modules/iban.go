package modules

import (
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
)

func buildIBAN(any) (filter.Module, error) {
	return &regexModule{
		name:     string(IBAN),
		patterns: []pat{p(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,4})?\b`, validIBAN)},
		prefilt:  func(t string) bool { return len(ibanAnchors(t)) > 0 },
		wins:     func(t string) []window { return buildWindows(t, ibanAnchors(t), 48) },
	}, nil
}

func validIBAN(s string) bool {
	s = strings.ReplaceAll(s, " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	s = s[4:] + s[:4]
	rem := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			rem = (rem*10 + int(c-'0')) % 97
		case c >= 'A' && c <= 'Z':
			rem = (rem*100 + int(c-'A') + 10) % 97
		default:
			return false
		}
	}
	return rem == 1
}

// ibanAnchors returns the starts of "AA99" (two capitals, two digits).
func ibanAnchors(t string) []int {
	var out []int
	for i := 0; i+3 < len(t); i++ {
		if t[i] >= 'A' && t[i] <= 'Z' && t[i+1] >= 'A' && t[i+1] <= 'Z' &&
			t[i+2] >= '0' && t[i+2] <= '9' && t[i+3] >= '0' && t[i+3] <= '9' {
			out = append(out, i)
		}
	}
	return out
}
