package main

import (
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/proxy"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

// configLoader reads the configs again with the flags and environment that
// "ailter serve" started with.
type configLoader func() ([]*config.Config, error)

// liveOptions are the engine-level proxy settings of a config: what a reload
// replaces in a running proxy.
func liveOptions(cfg *config.Config, eng *filter.Engine) proxy.Options {
	return proxy.Options{Engine: eng, Restore: cfg.Restore, DryRun: cfg.Mode == mode.DryRun,
		MaxBody: int64(cfg.MaxBodyMB) << 20, ScanTimeout: time.Duration(cfg.ScanTimeoutMS) * time.Millisecond}
}

// liveConfig is one running config: the config it started with (the base for
// "restart needed") and the handler to swap.
type liveConfig struct {
	cfg         *config.Config
	handler     *proxy.Handler
	log         *slog.Logger
	fingerprint func(string) string
}

// reloader applies a changed config file to the running proxies: it rebuilds
// the engine-level settings of every running config and reports what it
// cannot change (sockets, transport, log, audit, the set of configs).
type reloader struct {
	mu           sync.Mutex // one reload at a time
	load         configLoader
	units        []liveConfig
	statusListen string // status_listen the process started with
	log          *slog.Logger
}

// reload is status.Options.Reload. It changes nothing unless the whole new
// config is valid.
func (r *reloader) reload() (*wire.Reload, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	next, err := r.load()
	if err != nil {
		r.log.Warn("config reload refused, the running config stays", vocab.LogErr, err)
		return nil, err
	}
	type swap struct {
		u   liveConfig
		cfg *config.Config
		eng *filter.Engine
	}
	res := &wire.Reload{Applied: []string{}, RestartNeeded: []wire.RestartEntry{}}
	var swaps []swap
	for _, u := range r.units {
		i := slices.IndexFunc(next, func(c *config.Config) bool { return c.Name() == u.cfg.Name() })
		if i < 0 {
			res.RestartNeeded = append(res.RestartNeeded, wire.RestartEntry{Config: u.cfg.Name(), Fields: []string{wire.FieldConfigRemoved}})
			continue
		}
		nc := next[i]
		eng, err := nc.Engine(u.fingerprint)
		if err == nil {
			err = checkNetwork(nc)
		}
		if err != nil {
			if nc.Named() {
				err = fmt.Errorf("config %q: %w", nc.Name(), err)
			}
			r.log.Warn("config reload refused, the running config stays", vocab.LogErr, err)
			return nil, err
		}
		swaps = append(swaps, swap{u, nc, eng})
		// status_listen is process-wide: it is reported once, below.
		f := slices.DeleteFunc(u.cfg.RestartFields(nc), func(k string) bool { return k == config.KeyStatusListen })
		if len(f) > 0 {
			res.RestartNeeded = append(res.RestartNeeded, wire.RestartEntry{Config: u.cfg.Name(), Fields: f})
		}
	}
	for _, nc := range next {
		if !slices.ContainsFunc(r.units, func(u liveConfig) bool { return u.cfg.Name() == nc.Name() }) {
			res.RestartNeeded = append(res.RestartNeeded, wire.RestartEntry{Config: nc.Name(), Fields: []string{wire.FieldConfigAdded}})
		}
	}
	if len(next) > 0 && next[0].StatusListen != r.statusListen {
		res.RestartNeeded = append(res.RestartNeeded, wire.RestartEntry{Fields: []string{config.KeyStatusListen}})
	}
	for _, s := range swaps {
		s.u.handler.Reload(liveOptions(s.cfg, s.eng))
		for _, w := range s.cfg.Warnings() {
			s.u.log.Warn(w)
		}
		s.u.log.Info("config reloaded", vocab.LogMode, s.cfg.Mode, vocab.LogEntities, s.eng.Names())
		res.Applied = append(res.Applied, s.cfg.Name())
	}
	if len(res.RestartNeeded) > 0 {
		r.log.Warn("config reloaded, some settings need a restart", vocab.LogRestartNeeded, res.RestartSummary())
	}
	return res, nil
}
