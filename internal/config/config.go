// Package config loads, merges and validates the ailter configuration and
// builds the filter engine from it.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/modules"
	"github.com/dv-proj/ailter/internal/netx"
)

// Config is the JSON config file (spec 4.2).
type Config struct {
	Listen       string `json:"listen"`
	StatusListen string `json:"status_listen"`
	// StatusShutdown lets POST /_ailter/shutdown on the status port stop the
	// process. Process-wide like StatusListen.
	StatusShutdown bool      `json:"status_shutdown"`
	AllowRemote    bool      `json:"allow_remote"`
	Upstream       string    `json:"upstream"`
	Mode           mode.Mode `json:"mode"`
	Restore        bool      `json:"restore"`
	Placeholder    string    `json:"placeholder"`
	MaxBodyMB      int       `json:"max_body_mb"`
	ScanTimeoutMS  int       `json:"scan_timeout_ms"`
	CacheMB        int       `json:"cache_mb"`
	Allow          []string  `json:"allow"`
	Exclude        []string  `json:"exclude"`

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
	over   map[string]origin // key path -> env variable, flag or the config that set it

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
	Level  LogLevel  `json:"level"`
	Format LogFormat `json:"format"`
	Path   string    `json:"path"`
	MaxMB  int       `json:"max_mb"`
	Keep   int       `json:"keep"`
}

// The files audit.path (a directory) holds, with fixed names.
const (
	AuditFileName        = "audit.jsonl"
	ReplacementsFileName = "audit.replacements.jsonl"
)

// AuditFile is the audit file inside the audit directory dir; "" for an empty dir.
func AuditFile(dir string) string { return joinDir(dir, AuditFileName) }

// ReplacementsFile is the audit.replacements file inside the audit directory
// dir; "" for an empty dir.
func ReplacementsFile(dir string) string { return joinDir(dir, ReplacementsFileName) }

func joinDir(dir, name string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, name)
}

// LogLevel is the log.level setting.
type LogLevel string

// The log levels (the text names of slog levels).
const (
	LogLevelDebug LogLevel = "debug"
	LogLevelInfo  LogLevel = "info"
	LogLevelWarn  LogLevel = "warn"
	LogLevelError LogLevel = "error"
)

// Valid reports whether l is one of the log levels.
func (l LogLevel) Valid() bool {
	return l == LogLevelDebug || l == LogLevelInfo || l == LogLevelWarn || l == LogLevelError
}

// String returns the config text of the level.
func (l LogLevel) String() string { return string(l) }

// LogFormat is the log.format setting.
type LogFormat string

// The log formats.
const (
	LogFormatText LogFormat = "text"
	LogFormatJSON LogFormat = "json"
)

// Valid reports whether f is one of the log formats.
func (f LogFormat) Valid() bool { return f == LogFormatText || f == LogFormatJSON }

// String returns the config text of the format.
func (f LogFormat) String() string { return string(f) }

// AuditConfig configures the audit files. Path is a directory: AuditFile(Path)
// is the JSONL audit file, ReplacementsFile(Path) the replacements file.
type AuditConfig struct {
	Path        string `json:"path"`
	Detail      bool   `json:"detail"`
	Fingerprint bool   `json:"fingerprint"`
	MaxMB       int    `json:"max_mb"`
	// Replacements writes every replaced value, in clear text, to
	// ReplacementsFile(Path). It needs Path and implies Fingerprint.
	Replacements bool `json:"replacements"`
}

// NetworkConfig is the outbound network setup (spec 4.2, network.*).
type NetworkConfig struct {
	Proxy         netx.ProxySetting `json:"proxy"`           // "env", "none" or a proxy URL
	Bind          string            `json:"bind"`            // interface name or local IP
	CAFile        string            `json:"ca_file"`         // extra PEM CA bundle
	DialTimeoutMS int               `json:"dial_timeout_ms"` // >= 100
}

// Net returns the options for netx.New.
func (n NetworkConfig) Net() netx.Options {
	return netx.Options{Proxy: n.Proxy, Bind: n.Bind, CAFile: n.CAFile,
		DialTimeout: time.Duration(n.DialTimeoutMS) * time.Millisecond}
}

// ModuleConfig is `modules.<name>`: an action string or an object.
type ModuleConfig struct {
	Action   filter.Action   `json:"action,omitempty"`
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
		*m = ModuleConfig{Action: filter.Action(s)}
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
	Name          string        `json:"name"`
	Label         string        `json:"label"`
	Action        filter.Action `json:"action"`
	Priority      *int          `json:"priority"`
	Literals      []string      `json:"literals"`
	CaseSensitive bool          `json:"case_sensitive"`
	Patterns      []string      `json:"patterns"`
	Allow         []string      `json:"allow"`
}

// The status endpoint is opt-in: StatusOff (the default) means no listener.
// SuggestedStatusListen is the address installers and docs propose when you
// switch it on; the program itself never enables it.
const (
	SuggestedStatusListen = "127.0.0.1:8786"
	StatusOff             = "off"
)

// errConfigFmt prefixes the errors of reading and decoding a config.
const errConfigFmt = "config: %v"

// Key paths of the settings that code outside the struct tags refers to (the
// override table and Explain). TestKeyConstantsMatchTags checks them against
// the json tags of Config.
const (
	keyListen       = "listen"
	KeyStatusListen = "status_listen"
	// KeyStatusShutdown is the status_shutdown setting.
	KeyStatusShutdown = "status_shutdown"
	keyUpstream       = "upstream"
	keyMode           = "mode"
	keyLogLevel       = "log.level"
	keyLog            = "log"
	keyAuditPath      = "audit.path"
	// KeyAuditReplacements is the audit.replacements setting.
	KeyAuditReplacements = "audit.replacements"
	keyAudit             = "audit"
	keyNetwork           = "network"
	keyModules           = "modules"
	keyAction            = "action"
)

// defaultExclude is the default "exclude" list, taken from the exclusion table.
func defaultExclude() []string {
	var out []string
	for _, n := range modules.DefaultExclusions() {
		out = append(out, string(n))
	}
	return out
}

// Default returns the built-in defaults.
func Default() *Config {
	o := filter.DefaultOptions()
	return &Config{
		Listen:         "127.0.0.1:" + strconv.Itoa(FirstStarterPort),
		StatusListen:   StatusOff,
		StatusShutdown: true,
		Upstream:       "https://api.z.ai",
		Mode:           mode.Enforce,
		Restore:        true,
		Placeholder:    filter.DefaultPlaceholder,
		MaxBodyMB:      64,
		ScanTimeoutMS:  3000,
		CacheMB:        filter.DefaultCacheBytes >> 20,
		Allow:          []string{},
		Exclude:        defaultExclude(),
		JSON: JSONConfig{SkipKeys: o.SkipKeys, SecretKeys: o.SecretKeys,
			SkipBase64Min: o.SkipBase64Min, EmbeddedDepth: o.EmbeddedDepth},
		Log:     LogConfig{Level: LogLevelInfo, Format: LogFormatText, MaxMB: 10, Keep: 3},
		Audit:   AuditConfig{MaxMB: 50},
		Network: NetworkConfig{Proxy: netx.ProxyEnv, DialTimeoutMS: int(netx.DefaultDialTimeout / time.Millisecond)},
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
		return fmt.Errorf(errConfigFmt, err)
	}
	if dec.More() {
		return errors.New("config: trailing data after the JSON object")
	}
	return nil
}

// Warnings returns non-fatal findings of validation.
func (c *Config) Warnings() []string { return c.warnings }

// Engine builds the filter engine. fp, if not nil, fingerprints values for audit items.
func (c *Config) Engine(fp func(string) string) (*filter.Engine, error) {
	o := c.opts
	o.Fingerprint = fp
	return filter.NewEngine(c.rules, o)
}
