package modules

import (
	"regexp"
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
)

var (
	pkBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY( BLOCK)?-----`)
	pkEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]*PRIVATE KEY( BLOCK)?-----`)
)

type privateKey struct{}

func buildPrivateKey(any) (filter.Module, error) { return privateKey{}, nil }

func (privateKey) Name() string { return string(PrivateKey) }

func (privateKey) MayMatch(text string) bool { return strings.Contains(text, "-----BEGIN") }

// Find reports a PEM private key up to its END line; without an END line the
// match runs to the end of the string (fail-closed).
func (privateKey) Find(text string) []filter.Match {
	var out []filter.Match
	pos := 0
	for pos < len(text) {
		b := pkBegin.FindStringIndex(text[pos:])
		if b == nil {
			break
		}
		start := pos + b[0]
		end := len(text)
		if e := pkEnd.FindStringIndex(text[pos+b[1]:]); e != nil {
			end = pos + b[1] + e[1]
		}
		out = append(out, filter.Match{Start: start, End: end})
		pos = end
	}
	return out
}
