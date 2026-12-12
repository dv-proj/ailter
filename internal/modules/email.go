package modules

import (
	"regexp"
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
)

var emailRe = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)

type emailModule struct{}

func buildEmail(any) (filter.Module, error) { return emailModule{}, nil }

func (emailModule) Name() string { return string(Email) }

func (emailModule) MayMatch(t string) bool { return strings.IndexByte(t, '@') >= 0 }

func isEmailLocal(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '.' || c == '_' || c == '%' || c == '+' || c == '-'
}

func isEmailDomain(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-'
}

// Find runs the regex only around '@' signs (the same matches as on the whole string).
func (emailModule) Find(text string) []filter.Match {
	var out []filter.Match
	lo := 0 // end of the last match
	for k := 0; k < len(text); k++ {
		if text[k] != '@' {
			continue
		}
		ws := k
		for ws > lo && isEmailLocal(text[ws-1]) {
			ws--
		}
		we := k + 1
		for we < len(text) && isEmailDomain(text[we]) {
			we++
		}
		if ix := emailRe.FindStringIndex(text[ws:we]); ix != nil && ws+ix[0] <= k && ws+ix[1] > k {
			if isRemoteUser(text, ws+ix[0], ws+ix[1]) {
				k = ws + ix[1] - 1
				continue
			}
			out = append(out, filter.Match{Start: ws + ix[0], End: ws + ix[1]})
			lo = ws + ix[1]
			k = lo - 1
		}
	}
	return out
}

// isRemoteUser reports "user@host" of a URL (scheme://user@host/...) or of the
// scp-style git address (git@host:org/repo.git): not an e-mail address.
func isRemoteUser(text string, s, e int) bool {
	if s >= len(schemeSep) && text[s-len(schemeSep):s] == schemeSep {
		return true
	}
	if e+1 < len(text) && text[e] == ':' {
		// scp-style needs a path after the colon: org/repo, ~/x, ./x, /x, repo.git.
		// "bob@example.com:please reply" is an address followed by text.
		rest := text[e+1:]
		if i := strings.IndexAny(rest, " \t\r\n"); i >= 0 {
			rest = rest[:i]
		}
		if rest == "" {
			return false
		}
		switch rest[0] {
		case '~', '.', '/':
			return true
		}
		return strings.Contains(rest, "/") || strings.HasSuffix(rest, ".git")
	}
	return false
}
