// Package modules holds the built-in detectors. To add one, implement
// filter.Module in a new file and register it in the registry below.
package modules

import (
	"fmt"
	"regexp"
	"sort"

	"ai-filter/internal/filter"
)

var registry = map[string]func() filter.Module{
	"phone": Phone,
	"email": Email,
	"token": Token,
	"card":  Card,
}

// New builds a module by name.
func New(name string) (filter.Module, error) {
	f, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown module %q (available: %v)", name, Names())
	}
	return f(), nil
}

func Names() []string {
	var n []string
	for k := range registry {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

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
}

func (m *regexModule) Name() string { return m.name }

func (m *regexModule) Find(text string) []filter.Match {
	var out []filter.Match
	for _, pt := range m.patterns {
		for _, idx := range pt.re.FindAllStringSubmatchIndex(text, -1) {
			s, e := idx[0], idx[1]
			if len(idx) >= 4 && idx[2] >= 0 {
				s, e = idx[2], idx[3]
			}
			if pt.ok != nil && !pt.ok(text[s:e]) {
				continue
			}
			out = append(out, filter.Match{Start: s, End: e})
		}
	}
	return out
}

func digits(s string) []int {
	var d []int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			d = append(d, int(c-'0'))
		}
	}
	return d
}
