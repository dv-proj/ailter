package modules

import (
	"net/netip"
	"regexp"
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
)

type ipParams struct {
	SkipPrivate bool `json:"skip_private"`
	V6          bool `json:"v6"`
}

var (
	ip4Re = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)

	// localRanges are non-public ranges that skip_private lets through besides
	// what netip classifies as private/loopback/link-local: documentation
	// ranges and 100.64.0.0/10 (RFC 6598 shared address space, CGNAT, used by
	// Tailscale and carrier NAT; not routable on the internet, so like RFC 1918).
	// A four-part version string such as 1.2.3.4 is indistinguishable from a
	// public address without context, so it is masked (no context heuristic).
	localRanges = []netip.Prefix{
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("2001:db8::/32"),
	}
)

type ipModule struct{ p ipParams }

func buildIP(a any) (filter.Module, error) {
	pp := *a.(*ipParams)
	return &ipModule{p: pp}, nil
}

func (m *ipModule) Name() string { return "ip" }

func (m *ipModule) mayV4(text string) bool {
	return strings.IndexByte(text, '.') >= 0 && denseDigits(text, 4, 15)
}

// A valid IPv6 address has "::" or exactly 7 colons.
func (m *ipModule) mayV6(text string) bool {
	return m.p.V6 && (strings.Contains(text, "::") || strings.Count(text, ":") >= 7)
}

func (m *ipModule) MayMatch(text string) bool { return m.mayV4(text) || m.mayV6(text) }

func (m *ipModule) Find(text string) []filter.Match {
	var out []filter.Match
	var v4 [][]int
	if m.mayV4(text) {
		for _, w := range buildWindows(text, denseAnchors(text, 4, 15), 16) {
			for _, ix := range ip4Re.FindAllStringIndex(text[w.s:w.e], -1) {
				v4 = append(v4, []int{w.s + ix[0], w.s + ix[1]})
			}
		}
	}
	for _, ix := range v4 {
		// "1.2.3.4.5" is a longer dotted number, not an address
		if ix[1] < len(text)-1 && text[ix[1]] == '.' && text[ix[1]+1] >= '0' && text[ix[1]+1] <= '9' {
			continue
		}
		if ix[0] > 1 && text[ix[0]-1] == '.' && text[ix[0]-2] >= '0' && text[ix[0]-2] <= '9' {
			continue
		}
		if addr, err := netip.ParseAddr(text[ix[0]:ix[1]]); err == nil {
			out = append(out, filter.Match{Start: ix[0], End: ix[1], Pass: m.p.SkipPrivate && isLocalIP(addr)})
		}
	}
	if !m.mayV6(text) {
		return out
	}
	for _, ix := range ip6Candidates(text) {
		s, e := ix[0], ix[1]
		if strings.Count(text[s:e], ":") < 2 || isIPWordByte(text, s-1) || isIPWordByte(text, e) {
			continue
		}
		addr, err := netip.ParseAddr(text[s:e])
		if err != nil || !addr.Is6() {
			continue
		}
		out = append(out, filter.Match{Start: s, End: e, Pass: m.p.SkipPrivate && isLocalIP(addr)})
	}
	return out
}

// isIPWordByte reports whether text[i] would make an IPv6 candidate part of a
// longer word (std::vector, foo::bar).
func isIPWordByte(text string, i int) bool {
	if i < 0 || i >= len(text) {
		return false
	}
	c := text[i]
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func isLocalIP(a netip.Addr) bool {
	a = a.Unmap()
	if a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	if a.Is4() && a == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return true
	}
	for _, p := range localRanges {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func isHexColon(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == ':'
}

// ip6Candidates is the one-pass equivalent of the regex [0-9A-Fa-f:]{3,39}.
func ip6Candidates(text string) [][]int {
	var out [][]int
	for i := 0; i < len(text); {
		if !isHexColon(text[i]) {
			i++
			continue
		}
		j := i
		for j < len(text) && j-i < 39 && isHexColon(text[j]) {
			j++
		}
		if j-i >= 3 {
			out = append(out, []int{i, j})
		}
		i = j
	}
	return out
}
