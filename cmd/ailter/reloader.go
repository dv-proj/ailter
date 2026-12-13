package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/netx"
	"github.com/dv-proj/ailter/internal/proxy"
	"github.com/dv-proj/ailter/internal/status"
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
	network     config.NetworkConfig // network settings in use now (a reload can change them)
	tr          *http.Transport      // the outbound transport in use now
}

// reloader applies a changed config file to the running proxies: it rebuilds
// the engine-level settings of every running config and reports what it
// cannot change (sockets, transport, log, audit, the set of configs).
type reloader struct {
	mu           sync.Mutex // one reload at a time
	load         configLoader
	units        []liveConfig
	statusListen string // status_listen the process started with
	shutdown     bool   // status_shutdown the process started with
	log          *slog.Logger
	state        *status.ConfigState // nil: not tracked
}

// reload is status.Options.Reload. It changes nothing unless the whole new
// config is valid.
func (r *reloader) reload() (res *wire.Reload, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer func() {
		if r.state == nil {
			return
		}
		if err != nil {
			r.state.Failed(err)
		} else {
			r.state.Loaded(time.Now())
		}
	}()
	next, err := r.load()
	if err != nil {
		r.log.Warn("config reload refused, the running config stays", vocab.LogErr, err)
		return nil, err
	}
	type swap struct {
		u   liveConfig
		cfg *config.Config
		eng *filter.Engine
		tr  *http.Transport // nil: network settings unchanged
	}
	res = &wire.Reload{Applied: []string{}, RestartNeeded: []wire.RestartEntry{}}
	var swaps []swap
	for _, u := range r.units {
		i := slices.IndexFunc(next, func(c *config.Config) bool { return c.Name() == u.cfg.Name() })
		if i < 0 {
			res.RestartNeeded = append(res.RestartNeeded, wire.RestartEntry{Config: u.cfg.Name(), Fields: []string{wire.FieldConfigRemoved}})
			continue
		}
		nc := next[i]
		eng, err := nc.Engine(u.fingerprint)
		var tr *http.Transport
		if err == nil && nc.Network != u.network {
			tr, err = netx.New(nc.Network.Net())
			if err != nil {
				err = networkErr(err)
			}
		} else if err == nil {
			err = checkNetwork(nc)
		}
		if err != nil {
			if nc.Named() {
				err = fmt.Errorf("config %q: %w", nc.Name(), err)
			}
			r.log.Warn("config reload refused, the running config stays", vocab.LogErr, err)
			return nil, err
		}
		swaps = append(swaps, swap{u, nc, eng, tr})
		// status_listen and status_shutdown are process-wide: they are reported once, below.
		f := slices.DeleteFunc(u.cfg.RestartFields(nc), func(k string) bool { return k == config.KeyStatusListen || k == config.KeyStatusShutdown })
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
	if len(next) > 0 && next[0].StatusShutdown != r.shutdown {
		res.RestartNeeded = append(res.RestartNeeded, wire.RestartEntry{Fields: []string{config.KeyStatusShutdown}})
	}
	for _, s := range swaps {
		o := liveOptions(s.cfg, s.eng)
		if s.tr != nil {
			o.Transport = s.tr
		}
		s.u.handler.Reload(o)
		if s.tr != nil {
			s.u.tr.CloseIdleConnections()
			i := slices.IndexFunc(r.units, func(u liveConfig) bool { return u.cfg.Name() == s.cfg.Name() })
			r.units[i].tr, r.units[i].network = s.tr, s.cfg.Network
			if err := netx.BindStatus(s.cfg.Network.Bind); err != nil {
				s.u.log.Warn("network.bind is not usable now: requests fail until it is", vocab.LogErr, err)
			}
			s.u.log.Info("network settings reloaded")
		}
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
