package tray

import (
	"context"
	"reflect"
	"time"

	"github.com/dv-proj/ailter/internal/wire"
)

// DefaultInterval is the polling period.
const DefaultInterval = 5 * time.Second

// Fetcher gets the proxy status; *Client implements it.
type Fetcher interface {
	Fetch(ctx context.Context) (*wire.Status, error)
}

// Poller polls the proxy and reports state changes.
type Poller struct {
	Fetcher  Fetcher
	Interval time.Duration
	// OnChange is called for the first poll and then whenever the visible
	// state changes. It runs on the polling goroutine.
	OnChange func(State)

	last    State
	hasLast bool
}

// Poll fetches once and calls OnChange if the state differs from the last
// reported one. It returns the fresh state.
func (p *Poller) Poll(ctx context.Context) State {
	st, err := p.Fetcher.Fetch(ctx)
	s := State{Running: err == nil, Status: st}
	if err != nil {
		s.Status = nil
	}
	if !p.hasLast || !sameState(p.last, s) {
		p.last, p.hasLast = s, true
		if p.OnChange != nil {
			p.OnChange(s)
		}
	}
	return s
}

// Run polls immediately and then every Interval until ctx is done.
func (p *Poller) Run(ctx context.Context) {
	iv := p.Interval
	if iv <= 0 {
		iv = DefaultInterval
	}
	p.Poll(ctx)
	t := time.NewTicker(iv)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.Poll(ctx)
		}
	}
}

// sameState compares what the menu shows: uptime counts only through its
// formatted text, so a changing second does not count as a change.
func sameState(a, b State) bool {
	if a.Running != b.Running {
		return false
	}
	if a.Status == nil || b.Status == nil {
		return a.Status == b.Status
	}
	x, y := *a.Status, *b.Status
	if FormatDuration(x.UptimeS) != FormatDuration(y.UptimeS) {
		return false
	}
	x.UptimeS, y.UptimeS = 0, 0
	return reflect.DeepEqual(x, y)
}
