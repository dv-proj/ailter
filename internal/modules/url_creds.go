package modules

import (
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
)

func isSchemeByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '+' || c == '.' || c == '-'
}

// schemeSep separates the scheme from the rest of a URL.
const schemeSep = "://"

// url_creds: the userinfo "user:pass" of scheme://user:pass@host (the
// password part must not be empty).
func buildURLCreds(any) (filter.Module, error) {
	return &regexModule{
		name:     string(URLCreds),
		patterns: []pat{p(`[A-Za-z][A-Za-z0-9+.-]*://([^\s/?#@:]*:[^\s/?#]+)@`, nil)},
		prefilt:  func(t string) bool { return strings.Contains(t, schemeSep) },
		wins: func(t string) []window {
			var ws []window
			for from := 0; ; {
				k := strings.Index(t[from:], schemeSep)
				if k < 0 {
					break
				}
				k += from
				from = k + 3
				s := k
				for s > 0 && isSchemeByte(t[s-1]) {
					s--
				}
				e := k + 3
				for e < len(t) && !strings.ContainsRune(" \t\r\n/?#", rune(t[e])) {
					e++
				}
				if e < len(t) && t[e] == '@' {
					e++
				}
				if n := len(ws); n > 0 && s <= ws[n-1].e {
					ws[n-1].e = e
				} else {
					ws = append(ws, window{s, e})
				}
			}
			return ws
		},
	}, nil
}
