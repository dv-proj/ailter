package modules

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
)

type tokenParams struct {
	Generic     bool    `json:"generic"`
	MinEntropy  float64 `json:"min_entropy"`
	MinCapsLen  int     `json:"min_caps_len"`
	MinMixedLen int     `json:"min_mixed_len"`
	MinAlnumLen int     `json:"min_alnum_len"`
	KeyMinLen   int     `json:"key_min_len"`
}

func defaultTokenParams() *tokenParams {
	return &tokenParams{Generic: true, MinEntropy: 3.0, MinCapsLen: 20, MinMixedLen: 32, MinAlnumLen: 20, KeyMinLen: filter.DefaultKeyMinLen}
}

// knownPat is a known token format. pre is a cheap necessary condition
// (a literal that must occur in the text); a capture group 1 limits the match.
type knownPat struct {
	re  *regexp.Regexp
	pre func(string) bool
}

func lit(re string, lits ...string) knownPat {
	return knownPat{regexp.MustCompile(re), func(t string) bool { return anyContains(t, lits...) }}
}

// Known formats (priority of the rule).
var knownTokenPatterns = []knownPat{
	lit(`\bAKIA[0-9A-Z]{16}\b`, "AKIA"),
	lit(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`, "ghp_", "gho_", "ghu_", "ghs_", "ghr_"),
	lit(`\bgithub_pat_[A-Za-z0-9_]{22,}`, "github_pat_"),
	lit(`\bsk-[A-Za-z0-9_-]{20,}`, "sk-"), // OpenAI, Anthropic (sk-ant-...)
	lit(`\bxox[baprs]-[A-Za-z0-9-]{10,}`, "xox"),
	lit(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`, "eyJ"), // JWT
	{regexp.MustCompile(`\b[0-9a-f]{32}\.[A-Za-z0-9]{16}\b`), func(t string) bool { // Z.ai / GLM key
		return strings.IndexByte(t, '.') >= 0 && hasHexRun(t, 32)
	}},
	lit(`\bAIza[0-9A-Za-z_-]{35}`, "AIza"),                              // Google API
	lit(`\bya29\.[0-9A-Za-z_-]{20,}`, "ya29."),                          // Google OAuth
	lit(`\b[rs]k_(?:live|test)_[0-9A-Za-z]{16,}`, "k_live_", "k_test_"), // Stripe
	lit(`\bglpat-[A-Za-z0-9_-]{20,}`, "glpat-"),                         // GitLab
	lit(`\bnpm_[A-Za-z0-9]{36}\b`, "npm_"),
	lit(`\bhf_[A-Za-z0-9]{30,}`, "hf_"), // Hugging Face
	// Underscore keeps a run out of the generic rule, so prefixed formats are
	// listed: a fixed prefix plus a long tail, which snake_case names never have.
	lit(`\bgsk_[A-Za-z0-9]{40,}`, "gsk_"),      // Groq
	lit(`\bdo[por]_v1_[0-9a-f]{64}\b`, "_v1_"), // DigitalOcean
	{regexp.MustCompile(`\b\d{8,10}:[A-Za-z0-9_-]{35}`), func(t string) bool { // Telegram bot
		return strings.IndexByte(t, ':') >= 0 && denseDigits(t, 8, 8)
	}},
	lit(`\by[0-3]_[A-Za-z0-9_-]{30,}`, "y0_", "y1_", "y2_", "y3_"), // Yandex OAuth/IAM
	lit(`\bAQVN[A-Za-z0-9_-]{35,}`, "AQVN"),                        // Yandex API key
	lit(`\bt1\.[A-Za-z0-9_-]{50,}`, "t1."),                         // Yandex IAM
	lit(`AccountKey=([A-Za-z0-9+/=]{40,})`, "AccountKey="),         // Azure
	lit(`https://hooks\.slack\.com/services/[A-Za-z0-9/]+`, "hooks.slack.com"),
}

var (
	bearerRe   = regexp.MustCompile(`(?i)\bbearer\s+([A-Za-z0-9._~+/=-]{20,})`)
	basicRe    = regexp.MustCompile(`(?i)\bbasic\s+([A-Za-z0-9+/=]{12,})`)
	keyValueRe = regexp.MustCompile(`(?i)\b[\w.-]*(?:api[_-]?key|secret|token|passw(?:or)?d|pwd)[\w.-]*\\?["']?\s*[:=]\s*(?:\\?"([^"\n]{8,}?)\\?"|\\?'([^'\n]{8,}?)\\?'|([^\s"',;]{8,}))`)

	identChainRe = regexp.MustCompile(`^[A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)+$`)
	camelUpperRe = regexp.MustCompile(`^(?:[A-Z][a-z0-9]+)+$`)
	camelLowerRe = regexp.MustCompile(`^[a-z]+(?:[A-Z][a-z0-9]+)+$`)
	plainWordRe  = regexp.MustCompile(`^[A-Z]?[a-z]+$`)
)

type tokenModule struct {
	p tokenParams
}

func buildToken(a any) (filter.Module, error) {
	tp := *a.(*tokenParams)
	switch {
	case tp.MinEntropy < 0:
		return nil, fmt.Errorf("min_entropy must be >= 0")
	case tp.MinCapsLen < 1 || tp.MinMixedLen < 1 || tp.MinAlnumLen < 1:
		return nil, fmt.Errorf("min_caps_len, min_mixed_len and min_alnum_len must be >= 1")
	case tp.KeyMinLen < 1:
		return nil, fmt.Errorf("key_min_len must be >= 1")
	}
	return &tokenModule{p: tp}, nil
}

func (m *tokenModule) Name() string { return string(Token) }

// IsSecretRule marks the token rule as the one that redacts JSON secret keys
// (filter.SecretRule).
func (m *tokenModule) IsSecretRule() bool { return true }

// KeyMinLen is the minimal value length for JSON secret keys (engine option).
func (m *tokenModule) KeyMinLen() int { return m.p.KeyMinLen }

func (m *tokenModule) Find(text string) []filter.Match {
	var out []filter.Match
	add := func(re *regexp.Regexp, base int, t string, ok func(string) bool) {
		for _, idx := range re.FindAllStringSubmatchIndex(t, -1) {
			s, e := group1(idx)
			if e > s && (ok == nil || ok(t[s:e])) {
				out = append(out, filter.Match{Start: base + s, End: base + e})
			}
		}
	}
	for _, kp := range knownTokenPatterns {
		if kp.pre(text) {
			add(kp.re, 0, text, nil)
		}
	}
	if containsFold(text, "bearer") {
		add(bearerRe, 0, text, nil)
	}
	if containsFold(text, "basic") {
		add(basicRe, 0, text, func(v string) bool { return !plainWordRe.MatchString(v) })
	}
	for _, w := range keywordLineWindows(text, "apikey", "api_key", "api-key", "secret", "token", "passw", "pwd") {
		t := text[w.s:w.e]
		for _, idx := range keyValueRe.FindAllStringSubmatchIndex(t, -1) {
			var s, e int
			quoted := true
			switch {
			case idx[2] >= 0:
				s, e = idx[2], idx[3]
			case idx[4] >= 0:
				s, e = idx[4], idx[5]
			default:
				s, e = idx[6], idx[7]
				quoted = false
			}
			if !quoted && looksLikeCode(t[s:e]) {
				continue
			}
			out = append(out, filter.Match{Start: w.s + s, End: w.s + e})
		}
	}
	if m.p.Generic {
		out = m.generic(text, out)
	}
	return out
}

// generic reports long unbroken runs of word characters (the templates
// LETTERSONLYINCAPS, MixedCaseLetters, letters+digits). It is a one-pass
// equivalent of the regexes \b[A-Z]{N,}\b, \b[A-Za-z]{N,}\b, \b[A-Za-z0-9]{N,}\b:
// the whole run between non-word bytes must have the right shape.
func (m *tokenModule) generic(text string, out []filter.Match) []filter.Match {
	minLen := min(m.p.MinCapsLen, m.p.MinMixedLen, m.p.MinAlnumLen)
	n := len(text)
	for i := 0; i < n; {
		if !isWordByte(text[i]) {
			i++
			continue
		}
		j := i
		var upper, lower, digit, under bool
		for ; j < n && isWordByte(text[j]); j++ {
			c := text[j]
			switch {
			case c >= 'A' && c <= 'Z':
				upper = true
			case c >= 'a' && c <= 'z':
				lower = true
			case c >= '0' && c <= '9':
				digit = true
			default:
				under = true
			}
		}
		if l := j - i; l >= minLen && !under {
			run := text[i:j]
			hit := false
			switch {
			case !lower && !digit && l >= m.p.MinCapsLen: // only capitals
				hit = true
			case !digit && upper && lower && l >= m.p.MinMixedLen: // letters, both cases
				hit = true
			case (upper || lower) && digit && l >= m.p.MinAlnumLen: // letters mixed with digits
				hit = true
			}
			if hit && shannon(run) >= m.p.MinEntropy && !camelCase(run) {
				out = append(out, filter.Match{Start: i, End: j, Generic: true})
			}
		}
		i = j
	}
	return out
}

// looksLikeCode rejects an unquoted value that is an expression, not a secret.
func looksLikeCode(v string) bool {
	if strings.Contains(v, "(") || identChainRe.MatchString(v) {
		return true
	}
	for _, p := range []string{"$", "${", "<", "%", "{{"} {
		if strings.HasPrefix(v, p) {
			return true
		}
	}
	return false
}

func camelCase(s string) bool { return camelUpperRe.MatchString(s) || camelLowerRe.MatchString(s) }

// shannon is the Shannon entropy of s in bits per byte.
func shannon(s string) float64 {
	var freq [256]int
	for i := 0; i < len(s); i++ {
		freq[s[i]]++
	}
	n := float64(len(s))
	h := 0.0
	for _, c := range freq {
		if c > 0 {
			f := float64(c) / n
			h -= f * math.Log2(f)
		}
	}
	return h
}
