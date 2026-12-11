package filter

import (
	"bufio"
	"encoding/json"
	"io"
	"sort"
	"strings"
)

// Restorer puts original values back into model responses, replacing the
// placeholders created by a Session. It handles plain JSON bodies and SSE
// streams, including placeholders split across stream deltas.
// A Restorer is used by one response goroutine only.
type Restorer struct {
	phs     []string
	maxLen  int
	first   byte
	plain   *strings.Replacer // placeholder -> original
	escaped *strings.Replacer // placeholder -> original, JSON-escaped (JSON inside a string)
	carry   map[string]string
	tmpl    map[string]template
}

type template struct {
	head           []string // non-data event lines (e.g. "event: ...")
	prefix, suffix string   // payload around the carried literal
}

// streamKeys are JSON keys whose string values arrive in deltas.
// (thinking is opaque and never restored.)
var streamKeys = map[string]bool{"text": true, "content": true,
	"reasoning_content": true, "partial_json": true, "arguments": true}

// innerJSONKeys hold JSON text inside a string, so originals need double escaping.
var innerJSONKeys = map[string]bool{"partial_json": true, "arguments": true}

// NewRestorer returns nil when the session produced no placeholders.
func (s *Session) NewRestorer() *Restorer {
	if len(s.seen) == 0 {
		return nil
	}
	r := &Restorer{carry: map[string]string{}, tmpl: map[string]template{}, first: s.e.ph.first}
	var a, b []string
	for k, ph := range s.seen {
		orig := k[strings.IndexByte(k, 0)+1:]
		r.phs = append(r.phs, ph)
		if len(ph) > r.maxLen {
			r.maxLen = len(ph)
		}
		a = append(a, ph, orig)
		esc := string(marshalString(orig))
		b = append(b, ph, esc[1:len(esc)-1])
	}
	sort.Strings(r.phs)
	r.plain, r.escaped = strings.NewReplacer(a...), strings.NewReplacer(b...)
	return r
}

func (r *Restorer) restore(key, s string) string {
	if innerJSONKeys[key] {
		return r.escaped.Replace(s)
	}
	return r.plain.Replace(s)
}

// RestoreJSON restores placeholders in a complete JSON body (keys and values,
// except under opaque keys).
func (r *Restorer) RestoreJSON(body []byte) []byte {
	if !json.Valid(body) {
		return []byte(r.plain.Replace(string(body)))
	}
	return mapStrings(body, func(l *lit) (string, bool) {
		if l.IsKey {
			n := r.plain.Replace(l.Str)
			return n, n != l.Str
		}
		if opaqueKeys[l.Key] {
			return "", false
		}
		n := r.restore(l.Key, l.Str)
		return n, n != l.Str
	})
}

// heldSuffix returns the tail of s that may be the beginning of a placeholder.
func (r *Restorer) heldSuffix(s string) string {
	// the longest candidate first: with "<<" + "EMAIL-1>>" the held tail must be "<<", not "<"
	for i := max(0, len(s)-r.maxLen+1); i < len(s); i++ {
		if s[i] != r.first {
			continue
		}
		suf := s[i:]
		for _, ph := range r.phs {
			if len(ph) > len(suf) && strings.HasPrefix(ph, suf) {
				return suf
			}
		}
	}
	return ""
}

// Stream copies an SSE stream from src to dst, restoring placeholders.
func (r *Restorer) Stream(src io.Reader, dst io.Writer) error {
	br := bufio.NewReaderSize(src, 64<<10)
	var ev []string
	emit := func(pre []string, lines []string) error {
		for _, p := range pre {
			if _, err := io.WriteString(dst, p); err != nil {
				return err
			}
		}
		for _, l := range lines {
			if _, err := io.WriteString(dst, l+"\n"); err != nil {
				return err
			}
		}
		return nil
	}
	for {
		line, rerr := br.ReadString('\n')
		if t := strings.TrimRight(line, "\r\n"); t != "" {
			ev = append(ev, t)
		} else if line != "" && len(ev) > 0 { // blank line: event complete
			pre, out := r.event(ev)
			ev = nil
			if err := emit(pre, append(out, "")); err != nil {
				return err
			}
		} else if line != "" {
			if _, err := io.WriteString(dst, "\n"); err != nil {
				return err
			}
		}
		if rerr != nil {
			pre, out := r.event(ev)
			if err := emit(append(pre, r.flush()...), out); err != nil {
				return err
			}
			if rerr == io.EOF {
				return nil
			}
			return rerr
		}
	}
}

// event restores one SSE event; pre are complete events to send before it.
func (r *Restorer) event(lines []string) (pre []string, out []string) {
	if len(lines) == 0 {
		return nil, nil
	}
	di, n := -1, 0
	for i, l := range lines {
		if strings.HasPrefix(l, "data:") {
			di, n = i, n+1
		}
	}
	if n != 1 {
		return nil, lines
	}
	data := strings.TrimPrefix(strings.TrimPrefix(lines[di], "data:"), " ")
	if strings.TrimSpace(data) == "[DONE]" {
		return r.flush(), lines
	}
	if !json.Valid([]byte(data)) {
		return nil, lines
	}
	head := append(append([]string{}, lines[:di]...), lines[di+1:]...)
	stop := false
	res := mapStrings([]byte(data), func(l *lit) (string, bool) {
		if l.IsKey {
			n := r.plain.Replace(l.Str)
			return n, n != l.Str
		}
		if l.Key == "type" && (l.Str == "content_block_stop" || l.Str == "message_stop" || l.Str == "message_delta") {
			stop = true
		}
		if opaqueKeys[l.Key] {
			return "", false
		}
		if !streamKeys[l.Key] {
			n := r.restore(l.Key, l.Str)
			return n, n != l.Str
		}
		s := r.carry[l.Key] + l.Str
		keep := r.heldSuffix(s)
		if keep != "" {
			r.carry[l.Key] = keep
			r.tmpl[l.Key] = template{head: head, prefix: data[:l.Start], suffix: data[l.End:]}
		} else {
			delete(r.carry, l.Key)
		}
		n := r.restore(l.Key, s[:len(s)-len(keep)])
		return n, n != l.Str
	})
	if stop {
		pre = r.flush()
	}
	out = append(append([]string{}, head...), "data: "+string(res))
	return pre, out
}

// flush emits held-back text as synthetic events built from the last delta event.
func (r *Restorer) flush() []string {
	var keys []string
	for k := range r.carry {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		t := r.tmpl[k]
		lines := append(append([]string{}, t.head...), "data: "+t.prefix+string(marshalString(r.carry[k]))+t.suffix)
		out = append(out, strings.Join(lines, "\n")+"\n\n")
	}
	r.carry = map[string]string{}
	return out
}
