package filter

import (
	"fmt"
	"regexp"
	"strings"
)

// AllowList holds literals and "re:<RE2>" entries. A regex must match the
// whole candidate; a literal is compared after the entity's normalization.
type AllowList struct {
	norm     func(string) string
	literals map[string]struct{}
	res      []*regexp.Regexp
}

// NewAllowList compiles the entries; it returns nil for an empty list.
// norm normalizes literals and candidates (nil = exact comparison).
func NewAllowList(entries []string, norm func(string) string) (*AllowList, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	if norm == nil {
		norm = func(s string) string { return s }
	}
	a := &AllowList{norm: norm, literals: map[string]struct{}{}}
	for i, en := range entries {
		if rest, ok := strings.CutPrefix(en, "re:"); ok {
			re, err := regexp.Compile(`^(?:` + rest + `)$`)
			if err != nil {
				return nil, fmt.Errorf("[%d]: bad regex %q: %v", i, en, err)
			}
			a.res = append(a.res, re)
			continue
		}
		if en == "" {
			return nil, fmt.Errorf("[%d]: empty entry", i)
		}
		a.literals[norm(en)] = struct{}{}
	}
	return a, nil
}

// Allowed reports whether the candidate text is allow-listed.
func (a *AllowList) Allowed(cand string) bool {
	if a == nil {
		return false
	}
	for _, re := range a.res {
		if re.MatchString(cand) {
			return true
		}
	}
	if len(a.literals) > 0 {
		_, ok := a.literals[a.norm(cand)]
		return ok
	}
	return false
}
