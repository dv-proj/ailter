package filter

import (
	"bytes"
	"encoding/json"
)

// lit is one JSON string literal found by mapStrings.
type lit struct {
	Start, End int    // byte range of the quoted literal in the document
	Str        string // decoded value
	IsKey      bool   // object key
	Key        string // nearest preceding object key (for values)
}

// mapStrings rewrites string literals of a VALID JSON document in place,
// preserving key order, whitespace and all non-string values byte-for-byte.
// fn returns the new decoded value and whether it changed.
func mapStrings(body []byte, fn func(lit) (string, bool)) []byte {
	var out bytes.Buffer
	out.Grow(len(body))
	lastKey := ""
	for i := 0; i < len(body); {
		if body[i] != '"' {
			out.WriteByte(body[i])
			i++
			continue
		}
		j := i + 1
		for body[j] != '"' {
			if body[j] == '\\' {
				j++
			}
			j++
		}
		j++
		var str string
		if err := json.Unmarshal(body[i:j], &str); err != nil {
			out.Write(body[i:j])
			i = j
			continue
		}
		k := j
		for k < len(body) && (body[k] == ' ' || body[k] == '\t' || body[k] == '\n' || body[k] == '\r') {
			k++
		}
		l := lit{Start: i, End: j, Str: str, IsKey: k < len(body) && body[k] == ':'}
		if l.IsKey {
			lastKey = str
		} else {
			l.Key = lastKey
		}
		if ns, changed := fn(l); changed {
			out.Write(marshalString(ns))
		} else {
			out.Write(body[i:j])
		}
		i = j
	}
	return out.Bytes()
}

// RedactJSON redacts every string literal in a JSON document.
// If body is not valid JSON it is treated as plain text.
func (s *Session) RedactJSON(body []byte) []byte {
	if !json.Valid(body) {
		return []byte(s.Redact(string(body)))
	}
	return mapStrings(body, func(l lit) (string, bool) {
		red := s.Redact(l.Str)
		return red, red != l.Str
	})
}

func marshalString(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}
