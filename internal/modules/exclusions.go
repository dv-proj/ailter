package modules

import (
	"fmt"
	"regexp"

	"github.com/dv-proj/ailter/internal/filter"
)

// ExclusionPriority is the priority of exclusions (action pass).
const ExclusionPriority = 50

// ExclusionNames lists the available built-in exclusions.
func ExclusionNames() []string { return []string{"uuid", "hex_hash", "iso_date", "semver"} }

// BuildExclusion creates an exclusion module (used with action pass).
func BuildExclusion(name string) (filter.Module, error) {
	switch name {
	case "uuid":
		re := regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
		return &regexModule{name: name, patterns: []pat{{re: re}}, wins: func(t string) []window {
			var anchors []int // dashes after 8 hex digits
			for i := 8; i < len(t); i++ {
				if t[i] == '-' && isHexRun(t[i-8:i]) {
					anchors = append(anchors, i)
				}
			}
			return buildWindows(t, anchors, 36)
		}}, nil
	case "hex_hash":
		return hexHash{}, nil
	case "iso_date":
		re := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2})?)?`)
		return &isoDate{re}, nil
	case "semver":
		return semver{}, nil
	}
	return nil, fmt.Errorf("unknown exclusion %q (available: %v)", name, ExclusionNames())
}

func isHexRun(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// hexHash: 40 or 64 lower-case hex digits as a whole word (\b[0-9a-f]{40}\b, \b[0-9a-f]{64}\b).
type hexHash struct{}

func (hexHash) Name() string { return "hex_hash" }

func (hexHash) Find(text string) []filter.Match {
	var out []filter.Match
	for i := 0; i < len(text); {
		if !isWordByte(text[i]) {
			i++
			continue
		}
		j, hex := i, true
		for ; j < len(text) && isWordByte(text[j]); j++ {
			if c := text[j]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				hex = false
			}
		}
		if hex && (j-i == 40 || j-i == 64) {
			out = append(out, filter.Match{Start: i, End: j})
		}
		i = j
	}
	return out
}

// isoDate: 2026-12-11 and 2026-12-11T10:15[:00] (regex anchored at each "dddd-dd-dd").
type isoDate struct{ re *regexp.Regexp }

func (isoDate) Name() string { return "iso_date" }

func (m *isoDate) Find(text string) []filter.Match {
	var out []filter.Match
	last := 0
	for i := 0; i+10 <= len(text); i++ {
		if i < last || !isDigit(text[i]) || text[i+4] != '-' || text[i+7] != '-' {
			continue
		}
		end := min(i+19, len(text))
		if ix := m.re.FindStringIndex(text[i:end]); ix != nil {
			out = append(out, filter.Match{Start: i, End: i + ix[1]})
			last = i + ix[1]
		}
	}
	return out
}

// semver: v1.22.333 (\bv\d+\.\d+\.\d+\b).
type semver struct{}

func (semver) Name() string { return "semver" }

func (semver) Find(text string) []filter.Match {
	var out []filter.Match
	for i := 0; i+1 < len(text); i++ {
		if text[i] != 'v' || !isDigit(text[i+1]) || (i > 0 && isWordByte(text[i-1])) {
			continue
		}
		j, ok := i+1, true
		for part := 0; part < 3 && ok; part++ {
			k := j
			for k < len(text) && isDigit(text[k]) {
				k++
			}
			if k == j {
				ok = false
				break
			}
			j = k
			if part < 2 {
				if j < len(text) && text[j] == '.' {
					j++
				} else {
					ok = false
				}
			}
		}
		if ok && (j == len(text) || !isWordByte(text[j])) {
			out = append(out, filter.Match{Start: i, End: j})
			i = j - 1
		}
	}
	return out
}
