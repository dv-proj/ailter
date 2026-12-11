package filter

import (
	"container/heap"
	"crypto/sha256"
	"sort"
	"unsafe"
)

// span is a resolved, non-overlapping finding (pass spans are not kept).
type span struct {
	Start, End int
	Rule       int
	Action     Action
}

type cand struct {
	s, e, prio, rule int
	whole            bool // secret-key candidate: its uncovered pieces are redacted as they are
	act              Action
}

type candQueue []cand

func (q candQueue) Len() int      { return len(q) }
func (q candQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q candQueue) Less(i, j int) bool {
	a, b := q[i], q[j]
	if a.prio != b.prio {
		return a.prio > b.prio
	}
	if la, lb := a.e-a.s, b.e-b.s; la != lb {
		return la > lb
	}
	if a.s != b.s {
		return a.s < b.s
	}
	return a.rule < b.rule
}
func (q *candQueue) Push(x any) { *q = append(*q, x.(cand)) }
func (q *candQueue) Pop() any {
	old := *q
	n := len(old)
	x := old[n-1]
	*q = old[:n-1]
	return x
}

// collect runs rule i on text (a piece of the original string starting at
// offset off) and queues its candidates.
func (e *Engine) collect(q *candQueue, i int, text string, off int) {
	if e.pf[i] != nil && !e.pf[i].MayMatch(text) {
		return
	}
	r := &e.rules[i]
	for _, m := range r.Mod.Find(text) {
		if m.Start < 0 || m.End <= m.Start || m.End > len(text) {
			continue
		}
		prio := r.Priority
		if m.Generic {
			prio = r.GenericPriority
		}
		act := r.Action
		if m.Pass || (r.Allow != nil && r.Allow.Allowed(text[m.Start:m.End])) {
			act = ActionPass
		}
		heap.Push(q, cand{s: m.Start + off, e: m.End + off, prio: prio, rule: i, act: act})
	}
}

// resolve implements the resolution algorithm of spec 5.3. It returns the
// accepted redact/block spans sorted by Start; ok is false on timeout.
func (e *Engine) resolve(sess *Session, text string, secret bool) (spans []span, ok bool) {
	var q candQueue
	for i := range e.rules {
		e.collect(&q, i, text, 0)
		if sess.expired() {
			return nil, false
		}
	}
	if secret && e.secretRule >= 0 {
		r := &e.rules[e.secretRule]
		act := r.Action
		if r.Allow != nil && r.Allow.Allowed(text) {
			act = ActionPass
		}
		q = append(q, cand{s: 0, e: len(text), prio: r.Priority, rule: e.secretRule, act: act, whole: true})
	}
	if len(q) == 0 {
		return nil, true
	}
	heap.Init(&q)
	var acc []span // all accepted spans (including pass), sorted by Start
	var passes int
	for q.Len() > 0 {
		c := heap.Pop(&q).(cand)
		i := sort.Search(len(acc), func(k int) bool { return acc[k].End > c.s })
		j := i
		for j < len(acc) && acc[j].Start < c.e {
			j++
		}
		if i == j { // no overlap
			acc = append(acc, span{})
			copy(acc[i+1:], acc[i:])
			acc[i] = span{c.s, c.e, c.rule, c.act}
			if c.act == ActionPass {
				passes++
			}
			continue
		}
		// Partly covered: rescan the uncovered pieces with the same module.
		piece := func(from, to int) {
			if c.whole {
				heap.Push(&q, cand{s: from, e: to, prio: c.prio, rule: c.rule, act: c.act})
			} else {
				e.collect(&q, c.rule, text[from:to], from)
			}
		}
		pos := c.s
		for k := i; k < j; k++ {
			if acc[k].Start > pos {
				piece(pos, acc[k].Start)
			}
			if acc[k].End > pos {
				pos = acc[k].End
			}
		}
		if pos < c.e {
			piece(pos, c.e)
		}
		if sess.expired() {
			return nil, false
		}
	}
	if passes == 0 {
		return acc, true
	}
	out := acc[:0]
	for _, sp := range acc {
		if sp.Action != ActionPass {
			out = append(out, sp)
		}
	}
	return out, true
}

// cacheMinLen: shorter strings are cheaper to scan than to hash.
const cacheMinLen = 24

func (e *Engine) resolveCached(sess *Session, text string, secret bool) ([]span, bool) {
	if e.cache == nil || len(text) < cacheMinLen {
		return e.resolve(sess, text, secret)
	}
	h := sha256.New()
	if secret {
		h.Write([]byte{1})
	} else {
		h.Write([]byte{0})
	}
	h.Write(unsafe.Slice(unsafe.StringData(text), len(text)))
	var key [32]byte
	h.Sum(key[:0])
	if sp, ok := e.cache.get(key); ok {
		return sp, true
	}
	sp, ok := e.resolve(sess, text, secret)
	if ok {
		e.cache.put(key, append([]span(nil), sp...))
	}
	return sp, ok
}
