package modules

import (
	"strings"
	"unicode"

	"ai-filter/internal/filter"
)

// Length thresholds for the generic "looks like a token" templates.
const (
	minCapsLen  = 20 // LETTERSONLYINCAPS
	minMixedLen = 32 // letters of both cases, no digits
	minAlnumLen = 20 // letters and digits mixed
)

// Token: known API key formats, JWTs, private keys, "secret = value"
// assignments, plus generic templates for long unbroken character runs.
func Token() filter.Module {
	return &regexModule{name: "token", patterns: []pat{
		// known formats
		p(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----`, nil),
		p(`\bAKIA[0-9A-Z]{16}\b`, nil),
		p(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`, nil),
		p(`\bgithub_pat_[A-Za-z0-9_]{22,}`, nil),
		p(`\bsk-[A-Za-z0-9_-]{20,}`, nil), // OpenAI, Anthropic (sk-ant-...)
		p(`\bxox[baprs]-[A-Za-z0-9-]{10,}`, nil),
		p(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`, nil), // JWT
		p(`\b[0-9a-f]{32}\.[A-Za-z0-9]{16}\b`, nil),                            // Z.ai / GLM key
		p(`(?i)\bbearer\s+([A-Za-z0-9._~+/=-]{20,})`, nil),
		p(`(?i)\b[\w.-]*(?:api[_-]?key|secret|token|passw(?:or)?d|pwd)[\w.-]*["']?\s*[:=]\s*["']?([^\s"',;]{8,})`, nil),
		// generic templates
		p(`\b[A-Z]{20,}\b`, nil), // long run of capitals
		p(`\b[A-Za-z]{32,}\b`, func(s string) bool { // long letters-only run, both cases
			return strings.ContainsFunc(s, unicode.IsUpper) && strings.ContainsFunc(s, unicode.IsLower)
		}),
		p(`\b[A-Za-z0-9]{20,}\b`, func(s string) bool { // letters mixed with digits
			return strings.ContainsFunc(s, unicode.IsLetter) && strings.ContainsFunc(s, unicode.IsDigit)
		}),
	}}
}
