package config

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/modules"
	"github.com/dv-proj/ailter/internal/netx"
)

type effModule struct {
	Action   filter.Action `json:"action"`
	Priority int           `json:"priority"`
	Label    string        `json:"label"`
	Allow    []string      `json:"allow"`
	Params   any           `json:"params,omitempty"`
}

type effCustom struct {
	Name          string        `json:"name"`
	Label         string        `json:"label"`
	Action        filter.Action `json:"action"`
	Priority      int           `json:"priority"`
	Literals      []string      `json:"literals"`
	CaseSensitive bool          `json:"case_sensitive"`
	Patterns      []string      `json:"patterns"`
	Allow         []string      `json:"allow"`
}

type effective struct {
	Listen         string               `json:"listen"`
	StatusListen   string               `json:"status_listen"`
	StatusShutdown bool                 `json:"status_shutdown"`
	AllowRemote    bool                 `json:"allow_remote"`
	Upstream       string               `json:"upstream"`
	Mode           mode.Mode            `json:"mode"`
	Restore        bool                 `json:"restore"`
	Placeholder    string               `json:"placeholder"`
	MaxBodyMB      int                  `json:"max_body_mb"`
	ScanTimeoutMS  int                  `json:"scan_timeout_ms"`
	CacheMB        int                  `json:"cache_mb"`
	Allow          []string             `json:"allow"`
	Exclude        []string             `json:"exclude"`
	JSON           JSONConfig           `json:"json"`
	Log            LogConfig            `json:"log"`
	Audit          AuditConfig          `json:"audit"`
	Network        NetworkConfig        `json:"network"`
	Modules        map[string]effModule `json:"modules"`
	Custom         []effCustom          `json:"custom"`
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Effective returns the config with every default filled in, as indented JSON.
func (c *Config) Effective() ([]byte, error) {
	e := effective{
		Listen: c.Listen, StatusListen: c.StatusListen, StatusShutdown: c.StatusShutdown, AllowRemote: c.AllowRemote, Upstream: c.Upstream, Mode: c.Mode,
		Restore: c.Restore, Placeholder: c.Placeholder, MaxBodyMB: c.MaxBodyMB,
		ScanTimeoutMS: c.ScanTimeoutMS, CacheMB: c.CacheMB, Allow: nz(c.Allow), Exclude: nz(c.Exclude),
		JSON: c.JSON, Log: c.Log, Audit: c.Audit,
		Modules: map[string]effModule{}, Custom: []effCustom{},
		Network: c.Network,
	}
	e.Network.Proxy = netx.ProxySetting(netx.RedactProxy(string(c.Network.Proxy)))
	e.Upstream = netx.RedactProxy(c.Upstream)
	for _, s := range modules.Catalogue() {
		mc, listed := c.Modules[string(s.Name)]
		m := effModule{Action: s.Action, Priority: s.Priority,
			Label: s.Label, Allow: nz(mc.Allow)}
		if mc.Action != "" {
			m.Action = mc.Action
		}
		if !listed { // an entity that is not listed is off
			m.Action = filter.ActionOff
		}
		if mc.Priority != nil {
			m.Priority = *mc.Priority
		}
		if mc.Label != "" {
			m.Label = mc.Label
		}
		p, err := modules.EffectiveParams(s.Name, mc.Params)
		if err != nil {
			return nil, err
		}
		m.Params = nonNilSlices(p)
		e.Modules[string(s.Name)] = m
	}
	for _, cu := range c.Custom {
		ec := effCustom{Name: cu.Name, Label: cu.Label, Action: cu.Action, Priority: modules.CustomPriority,
			Literals: nz(cu.Literals), CaseSensitive: cu.CaseSensitive, Patterns: nz(cu.Patterns), Allow: nz(cu.Allow)}
		if ec.Label == "" {
			ec.Label = strings.ToUpper(cu.Name)
		}
		if ec.Action == "" {
			ec.Action = filter.ActionRedact
		}
		if cu.Priority != nil {
			ec.Priority = *cu.Priority
		}
		e.Custom = append(e.Custom, ec)
	}
	return json.MarshalIndent(e, "", "  ")
}

// nonNilSlices replaces nil slice fields of a params struct with empty ones,
// so they print as [] and not null.
func nonNilSlices(p any) any {
	v := reflect.ValueOf(p)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return p
	}
	v = v.Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if f.Kind() == reflect.Slice && f.IsNil() && f.CanSet() {
			f.Set(reflect.MakeSlice(f.Type(), 0, 0))
		}
	}
	return p
}
