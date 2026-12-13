package modules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
)

// hostParams configures module_host. With no hosts the module matches nothing.
//
//	"example.com"    the domain and all its subdomains
//	"*.example.com"  same as above
//	"*.xyz"          every host in the .xyz top-level domain
//
// Except lists hosts (and their subdomains) that stay visible, e.g. when a
// wildcard TLD is used: {"hosts": ["*.io"], "except": ["github.io"]}.
type hostParams struct {
	Hosts  []string `json:"hosts"`
	Except []string `json:"except"`
}

// hostLabelRe matches one DNS label of a host entry (not a redaction label).
var hostLabelRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$`)

type hostModule struct {
	re     *regexp.Regexp
	except []string // lower-case domains
}

// parseHost returns the lower-case domain without a leading "*." (a one-label domain is allowed only as a wildcard).
func parseHost(h string) (string, error) {
	h = strings.ToLower(strings.TrimSpace(h))
	wild := strings.HasPrefix(h, "*.")
	h = strings.TrimPrefix(h, "*.")
	labels := strings.Split(h, ".")
	for _, l := range labels {
		if !hostLabelRe.MatchString(l) {
			return "", fmt.Errorf("invalid host %q (ASCII/punycode labels only)", h)
		}
	}
	if len(labels) == 1 && !wild {
		return "", fmt.Errorf("host %q has no dot; write *.%s to hide a whole top-level domain", h, h)
	}
	return h, nil
}

func buildModuleHost(a any) (filter.Module, error) {
	hp := a.(*hostParams)
	m := &hostModule{}
	var alts []string
	for i, h := range hp.Hosts {
		d, err := parseHost(h)
		if err != nil {
			return nil, fmt.Errorf("hosts[%d]: %v", i, err)
		}
		// any number of leading labels, then the domain
		alts = append(alts, `(?:[a-z0-9_-]+\.)*`+regexp.QuoteMeta(d))
		if !strings.Contains(d, ".") { // *.tld: at least one label before it
			alts[len(alts)-1] = `(?:[a-z0-9_-]+\.)+` + regexp.QuoteMeta(d)
		}
	}
	for i, h := range hp.Except {
		d, err := parseHost(h)
		if err != nil {
			return nil, fmt.Errorf("except[%d]: %v", i, err)
		}
		m.except = append(m.except, d)
	}
	if len(alts) > 0 {
		m.re = regexp.MustCompile(`(?i)(?:` + strings.Join(alts, "|") + `)`)
	}
	return m, nil
}

func (m *hostModule) Name() string { return string(ModuleHost) }

func (m *hostModule) MayMatch(text string) bool {
	return m.re != nil && strings.IndexByte(text, '.') >= 0
}

func isHostChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}

func (m *hostModule) Find(text string) []filter.Match {
	if m.re == nil {
		return nil
	}
	var out []filter.Match
next:
	for _, ix := range m.re.FindAllStringIndex(text, -1) {
		s, e := ix[0], ix[1]
		if s > 0 && isHostChar(text[s-1]) { // inside a longer name
			continue
		}
		if e < len(text) {
			c := text[e]
			// "example.com-x", "example.comx", "example.com.au" are other hosts
			if isHostChar(c) || (c == '.' && e+1 < len(text) && isHostChar(text[e+1])) {
				continue
			}
		}
		host := strings.ToLower(text[s:e])
		for _, x := range m.except {
			if host == x || strings.HasSuffix(host, "."+x) {
				continue next
			}
		}
		out = append(out, filter.Match{Start: s, End: e})
	}
	return out
}
