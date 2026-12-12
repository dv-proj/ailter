package proxy

import (
	"sync/atomic"
	"time"
)

// Stats are the counters of one proxy. Methods are safe for concurrent use and
// for a nil receiver. Counters never hold request content.
type Stats struct {
	requests atomic.Int64
	redacted atomic.Int64
	blocked  atomic.Int64
	errors   atomic.Int64
	last     atomic.Int64 // unix nanoseconds of the last scanned request, 0 = none
}

// StatsSnapshot is a point-in-time copy of Stats.
type StatsSnapshot struct {
	Requests    int64     // requests with a body that went through scanning
	Redacted    int64     // values replaced in forwarded requests
	Blocked     int64     // requests rejected with 403 by a block action
	Errors      int64     // requests rejected by scanning or failed towards the upstream
	LastRequest time.Time // zero when there was none
}

// Snapshot returns the current values.
func (s *Stats) Snapshot() StatsSnapshot {
	if s == nil {
		return StatsSnapshot{}
	}
	snap := StatsSnapshot{Requests: s.requests.Load(), Redacted: s.redacted.Load(),
		Blocked: s.blocked.Load(), Errors: s.errors.Load()}
	if ns := s.last.Load(); ns != 0 {
		snap.LastRequest = time.Unix(0, ns).UTC()
	}
	return snap
}

func (s *Stats) request() {
	if s != nil {
		s.requests.Add(1)
		s.last.Store(time.Now().UnixNano())
	}
}

func (s *Stats) redact(n int) {
	if s != nil && n > 0 {
		s.redacted.Add(int64(n))
	}
}

func (s *Stats) block() {
	if s != nil {
		s.blocked.Add(1)
	}
}

func (s *Stats) fail() {
	if s != nil {
		s.errors.Add(1)
	}
}
