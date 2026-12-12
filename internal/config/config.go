// Package config loads, merges and validates the ailter configuration and
// builds the filter engine from it.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/modules"
	"github.com/dv-proj/ailter/internal/netx"
)

// Config is the JSON config file (spec 4.2).
type Config struct {
	Listen        string   `json:"listen"`
	StatusListen  string   `json:"status_listen"`
	AllowRemote   bool     `json:"allow_remote"`
	Upstream      string   `json:"upstream"`
	Mode          string   `json:"mode"`
	Restore       bool     `json:"restore"`
	Placeholder   string   `json:"placeholder"`
	MaxBodyMB     int      `json:"max_body_mb"`
	ScanTimeoutMS int      `json:"scan_timeout_ms"`
	CacheMB       int      `json:"cache_mb"`
	Allow         []string `json:"allow"`
	Exclude       []string `json:"exclude"`

	JSON  JSONConfig  `json:"json"`
	Log   LogConfig   `json:"log"`
	Audit AuditConfig `json:"audit"`

	Network NetworkConfig `json:"network"`

	Modules map[string]ModuleConfig `json:"modules"`
	Custom  []CustomConfig          `json:"custom"`

	// Origin of the values, for Explain.
	name   string
	named  bool
	docKey map[string]any
	docDef map[string]any
	over   map[string]string

	// Filled by validate.
	rules    []filter.Rule
	opts     filter.Options
	warnings []string
}

// JSONConfig tunes the JSON walker.
type JSONConfig struct {
	SkipKeys      []string `json:"skip_keys"`
	SecretKeys    []string `json:"secret_keys"`
	SkipBase64Min int      `json:"skip_base64_min"`
	EmbeddedDepth int      `json:"embedded_depth"`
}

// LogConfig selects the log level, format and optional rotating file.
type LogConfig struct {
	Level  string `json:"level"`
	Format string `json:"format"`
	Path   string `json:"path"`
	MaxMB  int    `json:"max_mb"`
	Keep   int    `json:"keep"`
}

// AuditConfig configures the JSONL audit file.
type AuditConfig struct {
	Path        string `json:"path"`
	Detail      bool   `json:"detail"`
	Fingerprint bool   `json:"fingerprint"`
	MaxMB       int    `json:"max_mb"`
}

// NetworkConfig is the outbound network setup (spec 4.2, network.*).
type NetworkConfig struct {
	Proxy         string `json:"proxy"`           // "env", "none" or a proxy URL
	Bind          string `json:"bind"`            // interface name or local IP
	CAFile        string `json:"ca_file"`         // extra PEM CA bundle
	DialTimeoutMS int    `json:"dial_timeout_ms"` // >= 100
}

// Net returns the options for netx.New.
func (n NetworkConfig) Net() netx.Options {
	return netx.Options{Proxy: n.Proxy, Bind: n.Bind, CAFile: n.CAFile,
		DialTimeout: time.Duration(n.DialTimeoutMS) * time.Millisecond}
}

// ModuleConfig is `modules.<name>`: an action string or an object.
type ModuleConfig struct {
	Action   string          `json:"action,omitempty"`
	Priority *int            `json:"priority,omitempty"`
	Label    string          `json:"label,omitempty"`
	Allow    []string        `json:"allow,omitempty"`
	Params   json.RawMessage `json:"params,omitempty"`
}

// UnmarshalJSON accepts "redact" or an object; unknown fields are an error.
func (m *ModuleConfig) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*m = ModuleConfig{Action: s}
		return nil
	}
	if len(b) == 0 || b[0] != '{' {
		return errors.New("must be an action string or an object")
	}
	type plain ModuleConfig
	var v plain
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return err
	}
	*m = ModuleConfig(v)
	return nil
}

// CustomConfig is one `custom[]` entity (spec 4.3).
type CustomConfig struct {
	Name          string   `json:"name"`
	Label         string   `json:"label"`
	Action        string   `json:"action"`
	Priority      *int     `json:"priority"`
	Literals      []string `json:"literals"`
	CaseSensitive bool     `json:"case_sensitive"`
	Patterns      []string `json:"patterns"`
	Allow         []string `json:"allow"`
}

// The status endpoint is opt-in: StatusOff (the default) means no listener.
// SuggestedStatusListen is the address installers and docs propose when you
// switch it on; the program itself never enables it.
const (
	SuggestedStatusListen = "127.0.0.1:8786"
	StatusOff             = "off"
)

// Default returns the built-in defaults.
func Default() *Config {
	o := filter.DefaultOptions()
	return &Config{
		Listen:        "127.0.0.1:8787",
		StatusListen:  StatusOff,
		Upstream:      "https://api.z.ai",
		Mode:          "enforce",
		Restore:       true,
		Placeholder:   filter.DefaultPlaceholder,
		MaxBodyMB:     64,
		ScanTimeoutMS: 3000,
		CacheMB:       64,
		Allow:         []string{},
		Exclude:       []string{"uuid", "hex_hash"},
		JSON: JSONConfig{SkipKeys: o.SkipKeys, SecretKeys: o.SecretKeys,
			SkipBase64Min: o.SkipBase64Min, EmbeddedDepth: o.EmbeddedDepth},
		Log:     LogConfig{Level: "info", Format: "text", MaxMB: 10, Keep: 3},
		Audit:   AuditConfig{MaxMB: 50},
		Network: NetworkConfig{Proxy: netx.ProxyEnv, DialTimeoutMS: 10000},
		Modules: map[string]ModuleConfig{},
		Custom:  []CustomConfig{},
	}
}

// Overrides are the command-line flags (empty = not set).
type Overrides struct {
	Config, Name, Listen, StatusListen, Upstream, Mode, LogLevel string
}

// Parse decodes one config document over the defaults and validates it.
func Parse(data []byte) (*Config, error) {
	c := Default()
	if err := c.decode(data); err != nil {
		return nil, err
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) decode(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(c); err != nil {
		return fmt.Errorf("config: %v", err)
	}
	if dec.More() {
		return errors.New("config: trailing data after the JSON object")
	}
	return nil
}

// Warnings returns non-fatal findings of validation.
func (c *Config) Warnings() []string { return c.warnings }

var (
	labelRe  = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,15}$`)
	customRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)
)

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	a, err := netip.ParseAddr(strings.Trim(h, "[]"))
	return err == nil && a.IsLoopback()
}

func oneOf(v string, vals ...string) bool {
	for _, x := range vals {
		if v == x {
			return true
		}
	}
	return false
}

func (c *Config) validate() error {
	c.warnings = nil
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("config: listen: %q: %v", c.Listen, err)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
		return fmt.Errorf("config: listen: bad port %q", port)
	}
	if !isLoopbackHost(host) && !c.AllowRemote {
		return fmt.Errorf("config: listen: %q is not a loopback address; set allow_remote to accept it (an open proxy would let others use the client's API key)", c.Listen)
	}
	if c.AllowRemote {
		c.warnings = append(c.warnings, "allow_remote is on: anyone who can reach the listen address can use the client's API key")
	}
	if err := c.validateStatusListen(); err != nil {
		return err
	}
	up, err := url.Parse(c.Upstream)
	if err != nil || up.Host == "" || (up.Scheme != "http" && up.Scheme != "https") {
		return fmt.Errorf("config: upstream: %q needs an http(s) scheme and a host", c.Upstream)
	}
	if up.Scheme == "http" && !isLoopbackHost(up.Hostname()) {
		c.warnings = append(c.warnings, "upstream uses plain http to a non-loopback host")
	}
	if !oneOf(c.Mode, "enforce", "dry_run") {
		return fmt.Errorf("config: mode: %q must be enforce or dry_run", c.Mode)
	}
	if err := filter.ValidatePlaceholder(c.Placeholder); err != nil {
		return fmt.Errorf("config: placeholder: %v", err)
	}
	if c.MaxBodyMB < 1 || c.MaxBodyMB > 1024 {
		return fmt.Errorf("config: max_body_mb: %d must be in 1..1024", c.MaxBodyMB)
	}
	if c.ScanTimeoutMS < 100 {
		return fmt.Errorf("config: scan_timeout_ms: %d must be >= 100", c.ScanTimeoutMS)
	}
	if c.CacheMB < 0 {
		return fmt.Errorf("config: cache_mb: %d must be >= 0", c.CacheMB)
	}
	if c.JSON.SkipBase64Min < 0 {
		return fmt.Errorf("config: json.skip_base64_min: %d must be >= 0", c.JSON.SkipBase64Min)
	}
	if c.JSON.EmbeddedDepth < 0 || c.JSON.EmbeddedDepth > 5 {
		return fmt.Errorf("config: json.embedded_depth: %d must be in 0..5", c.JSON.EmbeddedDepth)
	}
	if !oneOf(c.Log.Level, "debug", "info", "warn", "error") {
		return fmt.Errorf("config: log.level: %q must be debug, info, warn or error", c.Log.Level)
	}
	if !oneOf(c.Log.Format, "text", "json") {
		return fmt.Errorf("config: log.format: %q must be text or json", c.Log.Format)
	}
	if c.Log.MaxMB < 1 {
		return fmt.Errorf("config: log.max_mb: %d must be >= 1", c.Log.MaxMB)
	}
	if c.Log.Keep < 1 || c.Log.Keep > 20 {
		return fmt.Errorf("config: log.keep: %d must be in 1..20", c.Log.Keep)
	}
	if c.Audit.MaxMB < 1 {
		return fmt.Errorf("config: audit.max_mb: %d must be >= 1", c.Audit.MaxMB)
	}
	if err := c.validateNetwork(); err != nil {
		return err
	}
	return c.build()
}

// validateStatusListen checks status_listen: "off" or a loopback host:port
// with a port in 1..65535 that differs from this config's listen address.
func (c *Config) validateStatusListen() error {
	if c.StatusListen == StatusOff {
		return nil
	}
	host, port, err := net.SplitHostPort(c.StatusListen)
	if err != nil {
		return fmt.Errorf("config: status_listen: %q: %v (use host:port or %q)", c.StatusListen, err, StatusOff)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("config: status_listen: bad port %q (must be 1..65535)", port)
	}
	if !isLoopbackHost(host) {
		return fmt.Errorf("config: status_listen: %q is not a loopback address (127.0.0.1, ::1 or localhost): the status page shows upstream hosts and counters", c.StatusListen)
	}
	if listenOverlap(c.StatusListen, c.Listen) {
		return fmt.Errorf("config: status_listen: %q is the same address as listen", c.StatusListen)
	}
	return nil
}

func (c *Config) validateNetwork() error {
	n := c.Network
	pu, err := netx.ParseProxy(n.Proxy)
	if err != nil {
		return fmt.Errorf("config: network.proxy: %v", err)
	}
	if pu != nil && pu.Scheme == "http" && pu.User != nil && !isLoopbackHost(pu.Hostname()) {
		c.warnings = append(c.warnings, "network.proxy: credentials are sent in clear text over http to a non-loopback proxy")
	}
	if err := netx.ValidateBind(n.Bind); err != nil {
		return fmt.Errorf("config: network.bind: %v", err)
	}
	if n.CAFile != "" {
		if _, err := netx.LoadCA(n.CAFile); err != nil {
			return fmt.Errorf("config: network.ca_file: %v", err)
		}
	}
	if n.DialTimeoutMS < 100 {
		return fmt.Errorf("config: network.dial_timeout_ms: %d must be >= 100", n.DialTimeoutMS)
	}
	return nil
}

func (c *Config) build() error {
	if _, err := filter.NewAllowList(c.Allow, nil); err != nil {
		return fmt.Errorf("config: allow%v", err)
	}
	for i, x := range c.Exclude {
		if !oneOf(x, modules.ExclusionNames()...) {
			return fmt.Errorf("config: exclude[%d]: unknown exclusion %q (available: %v)", i, x, modules.ExclusionNames())
		}
	}
	builtin := map[string]bool{}
	for _, n := range modules.Names() {
		builtin[n] = true
	}
	var unknown []string
	for n := range c.Modules {
		if !builtin[n] {
			unknown = append(unknown, n)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("config: modules.%s: unknown module (available: %v)", unknown[0], modules.Names())
	}

	if len(c.JSON.SecretKeys) > 0 && c.Modules["token"].Action == "off" {
		c.warnings = append(c.warnings, "json.secret_keys has no effect while modules.token is off")
	}

	var rules []filter.Rule
	labels := map[string]string{} // label -> entity
	claim := func(field, label, entity string) error {
		if prev, ok := labels[label]; ok {
			return fmt.Errorf("config: %s: duplicate label %q (also used by %s)", field, label, prev)
		}
		labels[label] = entity
		return nil
	}
	allowFor := func(field string, own []string, norm func(string) string) (*filter.AllowList, error) {
		if _, err := filter.NewAllowList(own, norm); err != nil {
			return nil, fmt.Errorf("config: %s%v", field, err)
		}
		all := append(append([]string{}, c.Allow...), own...)
		al, err := filter.NewAllowList(all, norm)
		if err != nil {
			return nil, fmt.Errorf("config: %s%v", field, err)
		}
		return al, nil
	}
	checkAction := func(field, a string) error {
		if !oneOf(a, "redact", "block", "off") {
			return fmt.Errorf("config: %s: %q must be redact, block or off", field, a)
		}
		return nil
	}
	checkPrio := func(field string, p *int) error {
		if p != nil && (*p < 1 || *p > 999) {
			return fmt.Errorf("config: %s: %d must be in 1..999", field, *p)
		}
		return nil
	}
	opts := filter.Options{
		Placeholder: c.Placeholder, SkipKeys: c.JSON.SkipKeys, SecretKeys: c.JSON.SecretKeys,
		SkipBase64Min: c.JSON.SkipBase64Min, EmbeddedDepth: c.JSON.EmbeddedDepth,
		KeyMinLen: 4, CacheBytes: c.CacheMB << 20,
	}

	for _, spec := range modules.Catalogue() {
		f := "modules." + spec.Name
		mc := c.Modules[spec.Name]
		act := mc.Action
		if act == "" {
			act = string(spec.Action)
		}
		if err := checkAction(f+".action", act); err != nil {
			return err
		}
		if err := checkPrio(f+".priority", mc.Priority); err != nil {
			return err
		}
		label := mc.Label
		if label == "" {
			label = spec.Label
		} else if !labelRe.MatchString(label) {
			return fmt.Errorf("config: %s.label: %q must match %s", f, label, labelRe)
		}
		mod, err := modules.Build(spec.Name, mc.Params)
		if err != nil {
			return fmt.Errorf("config: %s.params: %v", f, err)
		}
		if act == "off" {
			continue
		}
		if err := claim(f+".label", label, spec.Name); err != nil {
			return err
		}
		al, err := allowFor(f+".allow", mc.Allow, spec.Norm)
		if err != nil {
			return err
		}
		prio := spec.Priority
		if mc.Priority != nil {
			prio = *mc.Priority
		}
		if k, ok := mod.(interface{ KeyMinLen() int }); ok {
			opts.KeyMinLen = k.KeyMinLen()
		}
		rules = append(rules, filter.Rule{Mod: mod, Label: label, Action: filter.Action(act),
			Priority: prio, GenericPriority: spec.GenericPriority, Allow: al})
	}

	seen := map[string]bool{}
	for i, cu := range c.Custom {
		f := fmt.Sprintf("custom[%d]", i)
		if !customRe.MatchString(cu.Name) {
			return fmt.Errorf("config: %s.name: %q must match %s", f, cu.Name, customRe)
		}
		if builtin[cu.Name] {
			return fmt.Errorf("config: %s.name: %q is a built-in entity name", f, cu.Name)
		}
		if seen[cu.Name] {
			return fmt.Errorf("config: %s.name: duplicate custom entity %q", f, cu.Name)
		}
		seen[cu.Name] = true
		act := cu.Action
		if act == "" {
			act = "redact"
		}
		if err := checkAction(f+".action", act); err != nil {
			return err
		}
		if err := checkPrio(f+".priority", cu.Priority); err != nil {
			return err
		}
		label := cu.Label
		if label == "" {
			label = strings.ToUpper(cu.Name)
		}
		if !labelRe.MatchString(label) {
			if cu.Label == "" {
				return fmt.Errorf("config: %s: the default label %q (upper-cased name) must match %s; set \"label\" explicitly", f, label, labelRe)
			}
			return fmt.Errorf("config: %s.label: %q must match %s", f, label, labelRe)
		}
		mod, err := modules.BuildCustom(modules.CustomSpec{Name: cu.Name, Literals: cu.Literals,
			CaseSensitive: cu.CaseSensitive, Patterns: cu.Patterns})
		if err != nil {
			return fmt.Errorf("config: %s: %v", f, err)
		}
		if act == "off" {
			continue
		}
		if err := claim(f+".label", label, cu.Name); err != nil {
			return err
		}
		al, err := allowFor(f+".allow", cu.Allow, nil)
		if err != nil {
			return err
		}
		prio := modules.CustomPriority
		if cu.Priority != nil {
			prio = *cu.Priority
		}
		rules = append(rules, filter.Rule{Mod: mod, Label: label, Action: filter.Action(act),
			Priority: prio, GenericPriority: prio, Allow: al})
	}

	for _, x := range c.Exclude {
		m, err := modules.BuildExclusion(x)
		if err != nil {
			return fmt.Errorf("config: exclude: %v", err)
		}
		rules = append(rules, filter.Rule{Mod: m, Action: filter.ActionPass, Priority: modules.ExclusionPriority})
	}
	c.rules, c.opts = rules, opts
	// Fail early on engine-level problems (placeholder, labels).
	if _, err := filter.NewEngine(rules, opts); err != nil {
		return fmt.Errorf("config: %v", err)
	}
	return nil
}

// Engine builds the filter engine. fp, if not nil, fingerprints values for audit items.
func (c *Config) Engine(fp func(string) string) (*filter.Engine, error) {
	o := c.opts
	o.Fingerprint = fp
	return filter.NewEngine(c.rules, o)
}
