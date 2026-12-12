package tray_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/wire"
)

type fakeFetcher struct {
	mu  sync.Mutex
	st  *wire.Status
	err error
}

func (f *fakeFetcher) Fetch(context.Context) (*wire.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	cp := *f.st
	return &cp, nil
}

func (f *fakeFetcher) set(st *wire.Status, err error) {
	f.mu.Lock()
	f.st, f.err = st, err
	f.mu.Unlock()
}

func TestPollReportsChangesOnly(t *testing.T) {
	f := &fakeFetcher{st: &wire.Status{UptimeS: 100, Configs: []wire.ConfigStatus{{Name: "a", Requests: 1}}}}
	var got []tray.State
	p := &tray.Poller{Fetcher: f, OnChange: func(s tray.State) { got = append(got, s) }}
	ctx := context.Background()

	p.Poll(ctx) // first poll always reports
	if len(got) != 1 || !got[0].Running {
		t.Fatalf("first: %+v", got)
	}
	f.set(&wire.Status{UptimeS: 105, Configs: []wire.ConfigStatus{{Name: "a", Requests: 1}}}, nil)
	p.Poll(ctx) // only the uptime seconds moved
	if len(got) != 1 {
		t.Fatalf("uptime seconds must not count: %d", len(got))
	}
	f.set(&wire.Status{UptimeS: 110, Configs: []wire.ConfigStatus{{Name: "a", Requests: 2}}}, nil)
	p.Poll(ctx)
	if len(got) != 2 {
		t.Fatalf("counter change: %d", len(got))
	}
	f.set(&wire.Status{UptimeS: 170, Configs: []wire.ConfigStatus{{Name: "a", Requests: 2}}}, nil)
	p.Poll(ctx) // formatted uptime goes from "1m" (110s) to "2m" (170s)
	if len(got) != 3 {
		t.Fatalf("formatted uptime change: %d", len(got))
	}
	f.set(nil, errors.New("down"))
	p.Poll(ctx)
	p.Poll(ctx)
	if len(got) != 4 || got[3].Running || got[3].Status != nil {
		t.Fatalf("stop: %+v", got)
	}
	f.set(&wire.Status{}, nil)
	p.Poll(ctx)
	if len(got) != 5 || !got[4].Running {
		t.Fatalf("restart: %+v", got)
	}
}

func TestPollerRun(t *testing.T) {
	f := &fakeFetcher{err: errors.New("down")}
	ch := make(chan tray.State, 8)
	p := &tray.Poller{Fetcher: f, Interval: 10 * time.Millisecond, OnChange: func(s tray.State) { ch <- s }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()

	if s := <-ch; s.Running {
		t.Fatal("want stopped first")
	}
	f.set(&wire.Status{}, nil)
	select {
	case s := <-ch:
		if !s.Running {
			t.Fatal("want running")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no change reported")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}
