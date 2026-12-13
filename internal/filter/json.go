package filter

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// lit is one JSON string literal found by the walker.
type lit struct {
	Start, End int    // byte range of the quoted literal in the document
	Str        string // decoded value
	IsKey      bool   // object key
	Key        string // nearest enclosing object key (arrays inherit it); for keys, the parent's
}

// minScanDigits is the shortest JSON integer that is scanned (INN is 10 digits).
const minScanDigits = 10

type frame struct {
	arr       bool
	key       string // objects: current key
	pk        string // the key as shown in paths ("*" when it is not path-safe)
	idx       int    // arrays: current element index
	expectKey bool   // objects: next string is a key
	needVal   bool   // arrays: next token starts a new element
}

// walker rewrites string literals of a VALID JSON document, preserving key
// order, whitespace and all non-string values byte-for-byte. It keeps a key
// stack (push on { and [, pop on } and ]).
type walker struct {
	body    []byte
	fn      func(*lit) (string, bool) // new decoded value, changed
	stack   []frame
	base    string // path prefix inside embedded JSON ("a.b>")
	baseKey string // nearest key for top-level values of embedded JSON
	depth   int
	numbers bool // also scan long integers (the value is replaced by a string)
	// skipTools leaves the values of the top-level toolDefKeys untouched.
	skipTools bool
	// skipValue, if set, lets a read-only pass ignore a value without decoding it.
	skipValue func(raw []byte, escaped bool) bool
}

func (w *walker) nearestKey() string {
	for i := len(w.stack) - 1; i >= 0; i-- {
		if !w.stack[i].arr {
			return w.stack[i].key
		}
	}
	return w.baseKey
}

// path builds a path like messages[3].content[0].text; ">" marks embedded JSON.
func (w *walker) path() string {
	var b strings.Builder
	b.WriteString(w.base)
	for _, f := range w.stack {
		if f.arr {
			if f.idx >= 0 {
				b.WriteByte('[')
				b.WriteString(strconv.Itoa(f.idx))
				b.WriteByte(']')
			}
			continue
		}
		if f.pk == "" {
			continue
		}
		if b.Len() > 0 && !strings.HasSuffix(b.String(), ">") {
			b.WriteByte('.')
		}
		b.WriteString(f.pk)
	}
	return b.String()
}

func (w *walker) run() []byte {
	body := w.body
	var out []byte
	last := 0
	var cur lit
	for i := 0; i < len(body); {
		c := body[i]
		switch c {
		case '"':
			j := i + 1
			esc := false
			for j < len(body) && body[j] != '"' {
				if body[j] == '\\' {
					esc = true
					j++
				}
				j++
			}
			j++
			if j > len(body) {
				j = len(body)
			}
			var top *frame
			if n := len(w.stack); n > 0 {
				top = &w.stack[n-1]
			}
			isKey := top != nil && !top.arr && top.expectKey
			if top != nil && top.arr && top.needVal {
				top.idx++
				top.needVal = false
			}
			if !isKey && w.skipValue != nil && w.skipValue(body[i+1:j-1], esc) {
				i = j
				continue
			}
			var str string
			if !esc {
				str = string(body[i+1 : j-1])
			} else if s, ok := unquote(body[i+1 : j-1]); ok {
				str = s
			} else if err := json.Unmarshal(body[i:j], &str); err != nil {
				i = j
				continue
			}
			cur = lit{Start: i, End: j, Str: str, IsKey: isKey}
			if isKey {
				top.key, top.expectKey, top.pk = str, false, "*"
				cur.Key = w.nearestKeyAbove()
			} else {
				cur.Key = w.nearestKey()
			}
			ns, changed := w.fn(&cur)
			if isKey && !changed {
				top.pk = safePathKey(str)
			}
			if changed {
				if out == nil {
					out = make([]byte, 0, len(body)+64)
				}
				out = append(out, body[last:i]...)
				out = append(out, marshalString(ns)...)
				last = j
			}
			i = j
			if isKey && w.skipTools && len(w.stack) == 1 && toolDefKeySet[str] {
				i = skipJSONValue(body, j)
			}
			continue
		case '{', '[':
			if n := len(w.stack); n > 0 && w.stack[n-1].arr && w.stack[n-1].needVal {
				w.stack[n-1].idx++
				w.stack[n-1].needVal = false
			}
			if c == '{' {
				w.stack = append(w.stack, frame{expectKey: true})
			} else {
				w.stack = append(w.stack, frame{arr: true, idx: -1, needVal: true})
			}
		case '}', ']':
			if len(w.stack) > 0 {
				w.stack = w.stack[:len(w.stack)-1]
			}
		case ',':
			if n := len(w.stack); n > 0 {
				if w.stack[n-1].arr {
					w.stack[n-1].needVal = true
				} else {
					w.stack[n-1].expectKey = true
				}
			}
		case ' ', '\t', '\n', '\r', ':':
		default: // number, true, false, null
			if n := len(w.stack); n > 0 && w.stack[n-1].arr && w.stack[n-1].needVal {
				w.stack[n-1].idx++
				w.stack[n-1].needVal = false
			}
			if w.numbers && (c == '-' || c >= '0' && c <= '9') {
				// consume the whole number token, so that the digits of a
				// fraction or an exponent are never taken for an integer
				j, plain := i, true
				for ; j < len(body) && isNumberByte(body[j]); j++ {
					if body[j] < '0' || body[j] > '9' {
						plain = false
					}
				}
				// a long plain integer (INN, phone, card); negative numbers,
				// fractions and exponents stay numbers
				if plain && j-i >= minScanDigits {
					cur = lit{Start: i, End: j, Str: string(body[i:j]), Key: w.nearestKey()}
					if ns, changed := w.fn(&cur); changed {
						if out == nil {
							out = make([]byte, 0, len(body)+64)
						}
						out = append(out, body[last:i]...)
						out = append(out, marshalString(ns)...)
						last = j
					}
				}
				i = j
				continue
			}
		}
		i++
	}
	if out == nil {
		return body
	}
	return append(out, body[last:]...)
}

// skipJSONValue returns the index just after the value that follows the key
// ending at i (the colon and spaces are skipped). The input is valid JSON.
func skipJSONValue(body []byte, i int) int {
	for i < len(body) && (body[i] == ':' || body[i] == ' ' || body[i] == '\t' || body[i] == '\n' || body[i] == '\r') {
		i++
	}
	depth, inStr := 0, false
	for ; i < len(body); i++ {
		c := body[i]
		switch {
		case inStr:
			switch c {
			case '\\':
				i++
			case '"':
				inStr = false
				if depth == 0 {
					return i + 1
				}
			}
		case c == '"':
			inStr = true
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			if depth == 0 {
				return i
			}
			if depth--; depth == 0 {
				return i + 1
			}
		case depth == 0 && (c == ',' || c == ' ' || c == '\t' || c == '\n' || c == '\r'):
			return i
		}
	}
	return i
}

func isNumberByte(c byte) bool {
	return c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.' || c == 'e' || c == 'E'
}

// nearestKeyAbove is the nearest key of the containers around an object key.
func (w *walker) nearestKeyAbove() string {
	for i := len(w.stack) - 2; i >= 0; i-- {
		if !w.stack[i].arr {
			return w.stack[i].key
		}
	}
	return w.baseKey
}

// mapStrings rewrites the string literals of a valid JSON document.
func mapStrings(body []byte, fn func(*lit) (string, bool)) []byte {
	w := &walker{body: body, fn: fn}
	return w.run()
}

// unquote decodes the body of a JSON string literal (without the quotes).
// It reports false for input it does not handle, so the caller can fall back.
func unquote(raw []byte) (string, bool) {
	b := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' {
			b = append(b, c)
			continue
		}
		i++
		if i >= len(raw) {
			return "", false
		}
		switch raw[i] {
		case '"', '\\', '/':
			b = append(b, raw[i])
		case 'b':
			b = append(b, '\b')
		case 'f':
			b = append(b, '\f')
		case 'n':
			b = append(b, '\n')
		case 'r':
			b = append(b, '\r')
		case 't':
			b = append(b, '\t')
		case 'u':
			r, ok := hex4(raw, i+1)
			if !ok {
				return "", false
			}
			i += 4
			if r >= 0xD800 && r < 0xE000 { // surrogates: leave the rare cases to encoding/json
				if r >= 0xDC00 || i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
					return "", false
				}
				r2, ok := hex4(raw, i+3)
				if !ok || r2 < 0xDC00 || r2 >= 0xE000 {
					return "", false
				}
				i += 6
				r = 0x10000 + (r-0xD800)<<10 + (r2 - 0xDC00)
			}
			b = utf8.AppendRune(b, r)
		default:
			return "", false
		}
	}
	return string(b), true
}

func hex4(raw []byte, i int) (rune, bool) {
	if i+4 > len(raw) {
		return 0, false
	}
	var r rune
	for _, c := range raw[i : i+4] {
		switch {
		case c >= '0' && c <= '9':
			r = r<<4 | rune(c-'0')
		case c >= 'a' && c <= 'f':
			r = r<<4 | rune(c-'a'+10)
		case c >= 'A' && c <= 'F':
			r = r<<4 | rune(c-'A'+10)
		default:
			return 0, false
		}
	}
	return r, true
}

// safePathKey returns the key if it can safely appear in logs: short and made
// of identifier characters only (a key may itself hold a sensitive value).
func safePathKey(k string) string {
	if k == "" || len(k) > 40 {
		return "*"
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' && c != '-' && c != '$' {
			return "*"
		}
	}
	return k
}

func marshalString(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// RedactJSON redacts the string literals of a JSON document following the
// rules of spec 6.2. If body is not valid JSON it is treated as plain text.
func (s *Session) RedactJSON(body []byte) []byte {
	if !json.Valid(body) {
		return []byte(s.Redact(string(body)))
	}
	// Pass 1: reserve placeholder-shaped text typed by the user.
	first := s.e.ph.first
	(&walker{body: body, skipTools: true,
		skipValue: func(raw []byte, escaped bool) bool { return !escaped && bytes.IndexByte(raw, first) < 0 },
		fn: func(l *lit) (string, bool) {
			if !opaqueKeys[l.Key] {
				s.reserve(l.Str)
			}
			return "", false
		}}).run()
	return s.walkJSON(body, "", "", 0)
}

func (s *Session) walkJSON(data []byte, base, baseKey string, depth int) []byte {
	w := &walker{body: data, base: base, baseKey: baseKey, depth: depth, numbers: true, skipTools: depth == 0}
	w.fn = func(l *lit) (string, bool) { return s.redactLit(l, w) }
	return w.run()
}

// redactLit applies the value rules of spec 6.2 in order.
func (s *Session) redactLit(l *lit, w *walker) (string, bool) {
	s.curPath = w.path
	e := s.e
	if l.IsKey { // keys are redacted like values, but rules matched on the original key
		r := s.redact(l.Str, false)
		return r, r != l.Str
	}
	// 1. skip key; skip keys name protocol fields, so they hold only in the
	// request itself, not in JSON embedded in a string (a file, tool arguments)
	if (w.depth == 0 && e.skipKeys[l.Key]) || opaqueKeys[l.Key] {
		return "", false
	}
	str := l.Str
	secret := e.secretRule >= 0 && e.isSecretKey(l.Key) &&
		len(str) >= e.opts.KeyMinLen && !s.isPlaceholder(str) // 2. secret key (before the binary skip)
	if !secret && isBinary(str, e.opts.SkipBase64Min) { // 3. binary, unless it is an encoded PEM block
		if dec, ok := decodePEMBase64(str); ok {
			return s.redactEncoded(str, dec)
		}
		return "", false
	}
	if !secret && w.depth < e.opts.EmbeddedDepth { // 4. embedded JSON
		if t := strings.TrimLeft(str, " \t\r\n"); t != "" && (t[0] == '{' || t[0] == '[') && json.Valid([]byte(str)) {
			out := s.walkJSON([]byte(str), w.path()+">", l.Key, w.depth+1)
			if ns := string(out); ns != str {
				return ns, true
			}
			return "", false
		}
	}
	r := s.redact(str, secret) // 5. scan
	return r, r != str
}

// pemProbe is how many base64 characters are decoded to look for a PEM header.
const pemProbe = 88 // 66 bytes

// decodePEMBase64 decodes a base64 blob (standard alphabet, line breaks and
// padding allowed) whose first bytes contain a PEM header ("-----BEGIN").
func decodePEMBase64(s string) (string, bool) {
	clean := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if c := s[i]; c != '\r' && c != '\n' {
			clean = append(clean, c)
		}
	}
	if len(clean) < pemProbe {
		return "", false
	}
	head := make([]byte, base64.RawStdEncoding.DecodedLen(pemProbe))
	n, _ := base64.RawStdEncoding.Decode(head, bytes.TrimRight(clean[:pemProbe], "="))
	if !bytes.Contains(head[:n], []byte("-----BEGIN")) {
		return "", false
	}
	clean = bytes.TrimRight(clean, "=")
	out := make([]byte, base64.RawStdEncoding.DecodedLen(len(clean)))
	n, _ = base64.RawStdEncoding.Decode(out, clean) // a broken tail keeps the decoded head
	return string(out[:n]), true
}

// redactEncoded scans the decoded text of a base64 blob. If a finding covers a
// PEM header, the whole blob is replaced by the placeholder of its rule (an
// encoded private key becomes [PRIVATE_KEY_n]); findings elsewhere, such as
// generic templates in the body of a certificate, leave the blob skipped.
func (s *Session) redactEncoded(str, decoded string) (string, bool) {
	if s.expired() {
		return "", false
	}
	spans, ok := s.e.resolveCached(s, decoded, false)
	if !ok {
		return "", false
	}
	best, found := span{}, false
	for _, sp := range spans {
		if !strings.Contains(decoded[sp.Start:sp.End], "-----BEGIN") {
			continue
		}
		if !found || s.e.rules[sp.Rule].Priority > s.e.rules[best.Rule].Priority {
			best, found = sp, true
		}
	}
	if !found {
		return "", false
	}
	best.Start, best.End = 0, len(str)
	r := &s.e.rules[best.Rule]
	name := r.Mod.Name()
	s.Findings[name]++
	if best.Action == ActionBlock {
		s.markBlocked(name)
	}
	if s.WantItems || best.Action == ActionBlock {
		s.record(r, best, name, str)
	}
	return s.placeholder(r.Label, str), true
}

func isBase64Byte(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
		c == '+' || c == '/' || c == '=' || c == '\r' || c == '\n'
}

// dataURIPrefix starts a data: URI.
const dataURIPrefix = "data:"

// isBinary reports data URIs and long base64 blobs.
func isBinary(s string, minLen int) bool {
	if strings.HasPrefix(s, dataURIPrefix) {
		if c := strings.IndexByte(s, ','); c > 0 && strings.HasSuffix(s[:c], ";base64") {
			return true
		}
	}
	if minLen <= 0 || len(s) < minLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isBase64Byte(s[i]) {
			return false
		}
	}
	return true
}
