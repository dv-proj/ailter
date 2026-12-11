package main

import (
	"encoding/json"
	"flag"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"sort"

	"ai-filter/internal/filter"
	"ai-filter/internal/modules"
	"ai-filter/internal/proxy"
)

type config struct {
	Listen   string            `json:"listen"`
	Upstream string            `json:"upstream"`
	Restore  *bool             `json:"restore"` // put originals back into responses (default true)
	Modules  map[string]string `json:"modules"` // name -> "redact" | "block" | "off"
}

func main() {
	cfgPath := flag.String("config", "", "path to JSON config (optional)")
	listen := flag.String("listen", "", "override listen address")
	upstream := flag.String("upstream", "", "override upstream base URL")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	cfg := config{Listen: "127.0.0.1:8787", Upstream: "https://api.z.ai", Modules: map[string]string{}}
	if *cfgPath != "" {
		b, err := os.ReadFile(*cfgPath)
		if err == nil {
			err = json.Unmarshal(b, &cfg)
		}
		if err != nil {
			log.Error("config", "err", err)
			os.Exit(1)
		}
	}
	if *listen != "" {
		cfg.Listen = *listen
	}
	if *upstream != "" {
		cfg.Upstream = *upstream
	}
	if len(cfg.Modules) == 0 { // default: everything, redact
		for _, n := range modules.Names() {
			cfg.Modules[n] = "redact"
		}
	}

	eng := filter.NewEngine()
	names := make([]string, 0, len(cfg.Modules))
	for n := range cfg.Modules {
		names = append(names, n)
	}
	sort.Strings(names) // fixed order: on equal spans the earlier module wins (card before phone)
	for _, name := range names {
		act := cfg.Modules[name]
		if act == "off" {
			continue
		}
		if act != string(filter.ActionRedact) && act != string(filter.ActionBlock) {
			log.Error("bad action", "module", name, "action", act)
			os.Exit(1)
		}
		m, err := modules.New(name)
		if err != nil {
			log.Error("module", "err", err)
			os.Exit(1)
		}
		eng.Add(m, filter.Action(act))
	}

	up, err := url.Parse(cfg.Upstream)
	if err != nil || up.Host == "" {
		log.Error("bad upstream", "value", cfg.Upstream)
		os.Exit(1)
	}
	log.Info("ai-filter started", "listen", cfg.Listen, "upstream", up.String(), "modules", eng.Names())
	if err := http.ListenAndServe(cfg.Listen, proxy.New(up, eng, log, cfg.Restore == nil || *cfg.Restore)); err != nil {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}
