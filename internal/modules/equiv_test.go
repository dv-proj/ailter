package modules

import (
	"math/rand"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/filter"
)

// The fast scanners must give the same spans as the plain regexes they replace.

func randText(r *rand.Rand, alphabet []string, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(alphabet[r.Intn(len(alphabet))])
	}
	return b.String()
}

func spans(ms []filter.Match) [][2]int {
	var out [][2]int
	for _, m := range ms {
		out = append(out, [2]int{m.Start, m.End})
	}
	return out
}

func TestPhoneEquivalentToRegex(t *testing.T) {
	re := regexp.MustCompile(`[+(]{0,2}\d(?:[ \t().,/\\_+-]{0,3}\d)*`)
	m := &phoneModule{min: 1}
	r := rand.New(rand.NewSource(1))
	alpha := []string{"1", "2", "7", "0", " ", "-", "(", ")", "+", ".", ",", "/", "\\", "_", "a", "\t", "é", "\n"}
	for i := 0; i < 5000; i++ {
		s := randText(r, alpha, r.Intn(40))
		var want [][2]int
		for _, ix := range re.FindAllStringIndex(s, -1) {
			want = append(want, [2]int{ix[0], ix[1]})
		}
		if got := spans(m.Find(s)); !reflect.DeepEqual(got, want) {
			t.Fatalf("%q\n got  %v\n want %v", s, got, want)
		}
	}
}

func TestGenericEquivalentToRegex(t *testing.T) {
	tp := tokenParams{Generic: true, MinEntropy: 0, MinCapsLen: 4, MinMixedLen: 6, MinAlnumLen: 5, KeyMinLen: 4}
	mod := &tokenModule{p: tp}
	caps, mixed, alnum := regexp.MustCompile(`\b[A-Z]{4,}\b`), regexp.MustCompile(`\b[A-Za-z]{6,}\b`), regexp.MustCompile(`\b[A-Za-z0-9]{5,}\b`)
	has := func(s string, f func(rune) bool) bool { return strings.IndexFunc(s, f) >= 0 }
	isU := func(r rune) bool { return r >= 'A' && r <= 'Z' }
	isL := func(r rune) bool { return r >= 'a' && r <= 'z' }
	isD := func(r rune) bool { return r >= '0' && r <= '9' }
	r := rand.New(rand.NewSource(2))
	alpha := []string{"A", "B", "z", "q", "1", "9", "_", " ", "-", "é", ".", "Z", "k"}
	for i := 0; i < 5000; i++ {
		s := randText(r, alpha, r.Intn(30))
		set := map[[2]int]bool{}
		for _, ix := range caps.FindAllStringIndex(s, -1) {
			if !camelCase(s[ix[0]:ix[1]]) {
				set[[2]int{ix[0], ix[1]}] = true
			}
		}
		for _, ix := range mixed.FindAllStringIndex(s, -1) {
			if v := s[ix[0]:ix[1]]; has(v, isU) && has(v, isL) && !camelCase(v) {
				set[[2]int{ix[0], ix[1]}] = true
			}
		}
		for _, ix := range alnum.FindAllStringIndex(s, -1) {
			if v := s[ix[0]:ix[1]]; (has(v, isU) || has(v, isL)) && has(v, isD) && !camelCase(v) {
				set[[2]int{ix[0], ix[1]}] = true
			}
		}
		got := map[[2]int]bool{}
		for _, sp := range spans(mod.generic(s, nil)) {
			got[sp] = true
		}
		if !reflect.DeepEqual(got, set) {
			t.Fatalf("%q\n got  %v\n want %v", s, got, set)
		}
	}
}

func TestEmailEquivalentToRegex(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	alpha := []string{"a", "b", "1", "@", ".", "-", "_", "%", "+", " ", "com", "ru", "x", "é", "\n"}
	for i := 0; i < 20000; i++ {
		s := randText(r, alpha, r.Intn(30))
		var want [][2]int
		for _, ix := range emailRe.FindAllStringIndex(s, -1) {
			want = append(want, [2]int{ix[0], ix[1]})
		}
		if got := spans(emailModule{}.Find(s)); !reflect.DeepEqual(got, want) {
			t.Fatalf("%q\n got  %v\n want %v", s, got, want)
		}
	}
}

func TestKeyValueWindowsEquivalent(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	alpha := []string{"token", "Secret", "api_key", "passw", "pwd", "=", ":", " ", "\n", "\n\n", "\"", "'", "abcdefghij", "x", "_", ".", "-", ";", "é"}
	m := &tokenModule{p: tokenParams{MinEntropy: 100}}
	for i := 0; i < 20000; i++ {
		s := randText(r, alpha, r.Intn(14))
		var want [][2]int
		for _, idx := range keyValueRe.FindAllStringSubmatchIndex(s, -1) {
			a, b, quoted := idx[6], idx[7], false
			if idx[2] >= 0 {
				a, b, quoted = idx[2], idx[3], true
			} else if idx[4] >= 0 {
				a, b, quoted = idx[4], idx[5], true
			}
			if !quoted && looksLikeCode(s[a:b]) {
				continue
			}
			want = append(want, [2]int{a, b})
		}
		var got [][2]int
		for _, sp := range m.Find(s) {
			got = append(got, [2]int{sp.Start, sp.End})
		}
		// Find also reports other formats; only compare when none of them fire
		if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
			t.Fatalf("%q\n got  %v\n want %v", s, got, want)
		}
	}
}

func TestWindowedRegexesEquivalent(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	alpha := []string{"1", "2", "3", "7", "0", "9", " ", "-", ".", "a", "A", "B", "_", "é", "\n", "4", "5", "6", "8"}
	card, _ := Build("card", nil)
	iban, _ := Build("iban", nil)
	cardM, ibanM := card.(*regexModule), iban.(*regexModule)
	ip4 := regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	ru := map[string]*ruModule{}
	for _, n := range []string{"ru_passport", "ru_snils", "ru_inn"} {
		mod, err := Build(n, []byte(`{"require_context":false}`))
		if err != nil {
			t.Fatal(err)
		}
		ru[n] = mod.(*ruModule)
	}
	for i := 0; i < 30000; i++ {
		var s string
		switch i % 3 {
		case 0:
			s = randText(r, alpha, r.Intn(70))
		case 1: // digit-heavy: cards, INN, SNILS, IPs
			s = randText(r, []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "0", "1", " ", "-", ".", "a"}, r.Intn(60))
		default: // IBAN-like
			s = randText(r, []string{"D", "E", "8", "9", "3", "7", " ", "0", "4", "A", "B", "1"}, r.Intn(50))
		}
		check := func(name string, got, want []filter.Match) {
			if !reflect.DeepEqual(spans(got), spans(want)) {
				t.Fatalf("%s %q\n got  %v\n want %v", name, s, spans(got), spans(want))
			}
		}
		check("card", cardM.Find(s), cardM.find(s))
		check("iban", ibanM.Find(s), ibanM.find(s))
		for n, m := range ru {
			check(n, m.Find(s), m.find(s, window{0, len(s)}))
		}
		var want [][2]int
		for _, ix := range ip4.FindAllStringIndex(s, -1) {
			want = append(want, [2]int{ix[0], ix[1]})
		}
		got := spans(findWindows(s, buildWindows(s, denseAnchors(s, 4, 15), 16), func(sub string) []filter.Match {
			var out []filter.Match
			for _, ix := range ip4.FindAllStringIndex(sub, -1) {
				out = append(out, filter.Match{Start: ix[0], End: ix[1]})
			}
			return out
		}))
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ip4 %q\n got  %v\n want %v", s, got, want)
		}
	}
}

func TestExclusionsEquivalentToRegex(t *testing.T) {
	regs := map[string][]*regexp.Regexp{
		"uuid":     {regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)},
		"hex_hash": {regexp.MustCompile(`\b[0-9a-f]{40}\b`), regexp.MustCompile(`\b[0-9a-f]{64}\b`)},
		"iso_date": {regexp.MustCompile(`\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2})?)?`)},
		"semver":   {regexp.MustCompile(`\bv\d+\.\d+\.\d+\b`)},
	}
	alphabets := map[string][]string{
		"uuid":     {"a", "F", "0", "9", "-", "-", "-", "g", "_", " ", "12345678", "abcd", "1234"},
		"hex_hash": {"a", "f", "0", "9", "_", " ", "g", "abcdef0123", "0123456789abcdef0123456789abcdef", "-"},
		"iso_date": {"2", "0", "1", "-", "T", " ", ":", "12", "2026", "x", "9"},
		"semver":   {"v", "1", "2", ".", "3", "x", " ", "_", "-", "10", "V"},
	}
	templates := map[string]string{
		"uuid":     "123e4567-e89b-12d3-abcd-426614174000",
		"hex_hash": "da39a3ee5e6b4b0d3255bfef95601890afd80709",
		"iso_date": "2026-12-11T10:15:00",
		"semver":   "v1.22.333",
	}
	r := rand.New(rand.NewSource(6))
	for name, rs := range regs {
		mod, err := BuildExclusion(name)
		if err != nil {
			t.Fatal(err)
		}
		matched := 0
		for i := 0; i < 30000; i++ {
			s := randText(r, alphabets[name], r.Intn(14))
			if i%2 == 0 { // a mutated well-formed sample in random surroundings
				tp := []byte(templates[name])
				for k := r.Intn(3); k > 0; k-- {
					tp[r.Intn(len(tp))] = "a0-.v1_ 9:T"[r.Intn(11)]
				}
				s = randText(r, alphabets[name], r.Intn(3)) + string(tp) + randText(r, alphabets[name], r.Intn(3))
			}
			// regexes are tried independently and merged by leftmost start, as the engine would see them
			var want, got [][2]int
			for _, re := range rs {
				for _, ix := range re.FindAllStringIndex(s, -1) {
					want = append(want, [2]int{ix[0], ix[1]})
				}
			}
			for _, m := range mod.Find(s) {
				got = append(got, [2]int{m.Start, m.End})
			}
			sortSpans(want)
			sortSpans(got)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s %q\n got  %v\n want %v", name, s, got, want)
			}
			if len(want) > 0 {
				matched++
			}
		}
		if matched < 20 {
			t.Errorf("%s: only %d matching samples", name, matched)
		}
	}
}

func sortSpans(s [][2]int) {
	sort.Slice(s, func(i, j int) bool { return s[i][0] < s[j][0] || s[i][0] == s[j][0] && s[i][1] < s[j][1] })
}

func TestIPv6CandidatesEquivalent(t *testing.T) {
	re := regexp.MustCompile(`[0-9A-Fa-f:]{3,39}`)
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 5000; i++ {
		s := randText(r, []string{"a", "F", "0", ":", "::", "g", " ", "0123456789abcdef", "z"}, r.Intn(20))
		var want [][2]int
		for _, ix := range re.FindAllStringIndex(s, -1) {
			want = append(want, [2]int{ix[0], ix[1]})
		}
		var got [][2]int
		for _, ix := range ip6Candidates(s) {
			got = append(got, [2]int{ix[0], ix[1]})
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%q\n got  %v\n want %v", s, got, want)
		}
	}
}

func TestURLCredsWindowsEquivalent(t *testing.T) {
	m, _ := Build("url_creds", nil)
	rm := m.(*regexModule)
	r := rand.New(rand.NewSource(8))
	alpha := []string{"http", "://", "a", ":", "@", "/", "?", "#", " ", "x", "-", "+", ".", "\n", "pw"}
	n := 0
	for i := 0; i < 30000; i++ {
		s := randText(r, alpha, r.Intn(16))
		got, want := spans(rm.Find(s)), spans(rm.find(s))
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%q\n got  %v\n want %v", s, got, want)
		}
		if len(want) > 0 {
			n++
		}
	}
	if n < 20 {
		t.Errorf("only %d matching samples", n)
	}
}
