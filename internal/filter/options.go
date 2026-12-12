package filter

import (
	"fmt"
	"regexp"
	"strings"
)

// The two tokens of a placeholder format.
const (
	tokenLabel = "{LABEL}"
	tokenN     = "{N}"
)

// DefaultPlaceholder is the default placeholder format.
const DefaultPlaceholder = "[{LABEL}_{N}]"

// Defaults shared with the config and the modules.
const (
	DefaultKeyMinLen  = 4        // minimal value length for secret keys
	DefaultCacheBytes = 64 << 20 // scan-result cache budget
)

// Default key lists (spec 6.2): JSON key names, not entity names.
var (
	DefaultSkipKeys       = []string{"model", "role", "type", "id", "tool_use_id", "tool_call_id", "media_type", "stop_reason", "signature", "thinking"}
	DefaultSecretKeyNames = []string{"password", "passwd", "pwd", "secret", "apikey", "accesstoken", "refreshtoken", "privatekey", "accesskey", "signingkey", "authorization", "token", "credentials"}
)

// Options configure the engine and the JSON walker.
type Options struct {
	Placeholder   string   // format with {LABEL} and {N}
	SkipKeys      []string // values under these keys are not scanned
	SecretKeys    []string // string values under keys ending with one of these are redacted whole
	SkipBase64Min int      // 0 turns off skipping base64 blobs
	EmbeddedDepth int      // parse JSON found inside strings, 0 turns it off
	KeyMinLen     int      // minimal value length for secret keys
	CacheBytes    int      // scan-result cache budget, 0 turns it off

	// Fingerprint, if set, produces the short value fingerprint for audit items.
	Fingerprint func(value string) string
}

// DefaultOptions returns the defaults of the spec.
func DefaultOptions() Options {
	return Options{
		Placeholder:   DefaultPlaceholder,
		SkipKeys:      append([]string(nil), DefaultSkipKeys...),
		SecretKeys:    append([]string(nil), DefaultSecretKeyNames...),
		SkipBase64Min: 256,
		EmbeddedDepth: 3,
		KeyMinLen:     DefaultKeyMinLen,
		CacheBytes:    DefaultCacheBytes,
	}
}

type placeholderFormat struct {
	format  string
	reserve *regexp.Regexp // finds placeholder-shaped text
	first   byte
}

// ValidatePlaceholder checks a placeholder format.
func ValidatePlaceholder(f string) error {
	_, err := parsePlaceholder(f)
	return err
}

func parsePlaceholder(f string) (placeholderFormat, error) {
	if !strings.Contains(f, tokenLabel) || !strings.Contains(f, tokenN) {
		return placeholderFormat{}, fmt.Errorf("placeholder %q must contain {LABEL} and {N}", f)
	}
	if !isPunct(f[0]) || !isPunct(f[len(f)-1]) {
		return placeholderFormat{}, fmt.Errorf("placeholder %q: first and last byte must be ASCII punctuation", f)
	}
	if strings.Count(f, tokenLabel) != 1 || strings.Count(f, tokenN) != 1 {
		return placeholderFormat{}, fmt.Errorf("placeholder %q must contain {LABEL} and {N} exactly once", f)
	}
	a, b := strings.Index(f, tokenLabel), strings.Index(f, tokenN)
	lo, hi := a+len(tokenLabel), b
	if b < a {
		lo, hi = b+len(tokenN), a
	}
	if !strings.ContainsFunc(f[lo:hi], func(c rune) bool { return c > 0x7f || !isAlnum(byte(c)) }) {
		return placeholderFormat{}, fmt.Errorf("placeholder %q: {LABEL} and {N} must be separated by a non-alphanumeric character", f)
	}
	fixed := strings.NewReplacer(tokenLabel, "", tokenN, "").Replace(f)
	if len(fixed) > 16 {
		return placeholderFormat{}, fmt.Errorf("placeholder %q: at most 16 bytes besides {LABEL} and {N}", f)
	}
	for i := 0; i < len(fixed); i++ {
		if c := fixed[i]; c == '"' || c == '\\' || c <= ' ' || c >= 0x7f {
			return placeholderFormat{}, fmt.Errorf("placeholder %q: quotes, backslashes, spaces and non-ASCII bytes are not allowed", f)
		}
	}
	// {LABEL} and {N} are replaced by sentinels so that QuoteMeta sees only literal text.
	q := regexp.QuoteMeta(strings.NewReplacer(tokenLabel, "\x00L", tokenN, "\x00N").Replace(f))
	q = strings.ReplaceAll(q, "\x00L", `([A-Z][A-Z0-9_]*)`)
	q = strings.ReplaceAll(q, "\x00N", `(\d{1,9})`)
	re, err := regexp.Compile(q)
	if err != nil {
		return placeholderFormat{}, fmt.Errorf("placeholder %q: %v", f, err)
	}
	// group order in the regexp follows the order in the format
	return placeholderFormat{format: f, reserve: re, first: f[0]}, nil
}

func isPunct(c byte) bool {
	return c > ' ' && c < 0x7f && (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z')
}

// labelFirst reports whether {LABEL} comes before {N} in the format.
func (p placeholderFormat) labelFirst() bool {
	return strings.Index(p.format, tokenLabel) < strings.Index(p.format, tokenN)
}

func (p placeholderFormat) make(label string, n int) string {
	return strings.NewReplacer(tokenLabel, label, tokenN, fmt.Sprint(n)).Replace(p.format)
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
