package modules

import (
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
)

// Fast pre-checks and window helpers. They make the regex modules skip text
// that cannot contain a match, or run the regex only around candidate spots;
// results are identical to running the regex on the whole string.

// denseDigits reports whether n ASCII digits occur within span bytes.
func denseDigits(text string, n, span int) bool {
	if n <= 1 {
		return hasDigits(text, n)
	}
	var buf [32]int
	ring := buf[:0]
	if n > len(buf) {
		ring = make([]int, 0, n)
	}
	ring = ring[:n]
	cnt := 0
	for i := 0; i < len(text); i++ {
		if c := text[i]; c < '0' || c > '9' {
			continue
		}
		if cnt >= n && i-ring[cnt%n]+1 <= span {
			return true
		}
		ring[cnt%n] = i
		cnt++
		if cnt >= n && i-ring[cnt%n]+1 <= span {
			return true
		}
	}
	return false
}

func anyContains(text string, lits ...string) bool {
	for _, l := range lits {
		if strings.Contains(text, l) {
			return true
		}
	}
	return false
}

// hasHexRun reports whether text has n consecutive [0-9a-f] bytes.
func hasHexRun(text string, n int) bool {
	run := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= '0' && c <= '9' || c >= 'a' && c <= 'f' {
			if run++; run >= n {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// group1 returns the span of capture group 1 when it took part in the match,
// otherwise the span of the whole match (idx comes from FindAll...Index).
func group1(idx []int) (s, e int) {
	if len(idx) >= 4 && idx[2] >= 0 {
		return idx[2], idx[3]
	}
	return idx[0], idx[1]
}

type window struct{ s, e int }

// keywordLineWindows returns merged windows [line start, end of the next
// non-blank line) around every case-insensitive hit of the lower-case keywords.
// A key=value match never starts before its line or reaches past that window.
func keywordLineWindows(text string, kws ...string) []window {
	var ws []window
	lineEnd := -1 // end of the line of the previous hit: one hit per line is enough
	for i := 0; i < len(text); i++ {
		c := text[i] | 0x20
		hit := false
		for _, k := range kws {
			if c == k[0] && i+len(k) <= len(text) && strings.EqualFold(text[i:i+len(k)], k) {
				hit = true
				break
			}
		}
		if !hit || i <= lineEnd {
			continue
		}
		s := strings.LastIndexByte(text[:i], '\n') + 1
		e := len(text)
		if nl := strings.IndexByte(text[i:], '\n'); nl >= 0 {
			e = i + nl
		}
		lineEnd = e
		// \s* may continue over blank lines: ws [:=] ws value spans at most
		// two more non-blank lines.
		for k := 0; k < 2; k++ {
			j := e
			for j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '\r' || text[j] == '\n') {
				j++
			}
			if j == e || j >= len(text) {
				break
			}
			if nl := strings.IndexByte(text[j:], '\n'); nl >= 0 {
				e = j + nl
			} else {
				e = len(text)
			}
		}
		if n := len(ws); n > 0 && s <= ws[n-1].e {
			ws[n-1].e = e
		} else {
			ws = append(ws, window{s, e})
		}
	}
	return ws
}

// denseAnchors returns the position of the last digit of every group of n
// digits that lies within span bytes. Every match that needs n dense digits
// contains such an anchor.
func denseAnchors(text string, n, span int) []int {
	var out []int
	var buf [32]int
	ring := buf[:0]
	if n > len(buf) {
		ring = make([]int, 0, n)
	}
	ring = ring[:n]
	cnt := 0
	for i := 0; i < len(text); i++ {
		if c := text[i]; c < '0' || c > '9' {
			continue
		}
		ring[cnt%n] = i
		cnt++
		if cnt >= n && i-ring[cnt%n]+1 <= span { // ring[cnt%n] is the oldest of the last n
			out = append(out, i)
		}
	}
	return out
}

// buildWindows turns anchors into merged windows [a-margin, a+margin],
// widened to non-word boundaries so that \b behaves as on the whole string.
func buildWindows(text string, anchors []int, margin int) []window {
	var ws []window
	for _, a := range anchors {
		s, e := a-margin, a+margin+1
		if s < 0 {
			s = 0
		}
		if e > len(text) {
			e = len(text)
		}
		for s > 0 && isWordByte(text[s-1]) {
			s--
		}
		for e < len(text) && isWordByte(text[e]) {
			e++
		}
		if n := len(ws); n > 0 && s <= ws[n-1].e {
			if e > ws[n-1].e {
				ws[n-1].e = e
			}
		} else {
			ws = append(ws, window{s, e})
		}
	}
	return ws
}

// findWindows runs fn on each window and shifts the offsets back.
func findWindows(text string, ws []window, fn func(sub string) []filter.Match) []filter.Match {
	var out []filter.Match
	for _, w := range ws {
		for _, m := range fn(text[w.s:w.e]) {
			m.Start += w.s
			m.End += w.s
			out = append(out, m)
		}
	}
	return out
}
