package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/dv-proj/ailter/internal/vocab"
)

// DefaultsKey is the reserved name of the shared section in a named config file.
const DefaultsKey = "_default"

// LegacyName is the name of the config used when no file is given.
const LegacyName = "default"

// settingNames are the top-level setting names of a config, to explain the
// error of a file written without a config name.
var settingNames = func() map[string]bool {
	m := map[string]bool{}
	t := reflect.TypeOf(Config{})
	for i := 0; i < t.NumField(); i++ {
		if tag, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); tag != "" && tag != "-" {
			m[tag] = true
		}
	}
	return m
}()

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

func parseObject(b []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, locate(b, err)
	}
	if m == nil {
		return nil, errors.New("must be a JSON object")
	}
	if dec.More() {
		return nil, errors.New("trailing data after the JSON object")
	}
	return m, nil
}

func clone(v any) any {
	switch x := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = clone(e)
		}
		return m
	case []any:
		s := make([]any, len(x))
		for i, e := range x {
			s[i] = clone(e)
		}
		return s
	}
	return v
}

// merge lays src over dst: objects merge key by key, everything else
// (scalars, arrays, an object over a scalar) is replaced.
func merge(dst, src map[string]any) {
	for k, v := range src {
		sm, sok := v.(map[string]any)
		dm, dok := dst[k].(map[string]any)
		if sok && dok {
			merge(dm, sm)
			continue
		}
		dst[k] = clone(v)
	}
}

// docItem is one top-level entry of a config file: the config's own section
// (key) and the shared "_default" section it merges over (def, nil without one).
type docItem struct {
	name     string
	key, def map[string]any
}

// readDoc reads the document at path: every top-level key must name a config
// object or be "_default", and the configs come back sorted by name.
func readDoc(path string) ([]docItem, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf(errConfigFmt, err)
	}
	b, cerr := stripComments(b) // the file may carry // and /* */ comments
	if cerr != nil {
		return nil, fmt.Errorf("config: %v (file %s)", cerr, path)
	}
	top, perr := parseObject(b)
	if perr != nil {
		return nil, fmt.Errorf("config: %v (file %s)", perr, path)
	}
	var def map[string]any
	names := make([]string, 0, len(top))
	for k, v := range top {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("config: %q must be an object (file %s)", k, path)
		}
		if k == DefaultsKey {
			def = m
			continue
		}
		if !nameRe.MatchString(k) {
			return nil, fmt.Errorf("config: name %q must match %s (file %s)", k, nameRe, path)
		}
		names = append(names, k)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("config: no configs defined, only %q (file %s)", DefaultsKey, path)
	}
	sort.Strings(names)
	items := make([]docItem, 0, len(names))
	for _, n := range names {
		items = append(items, docItem{name: n, key: top[n].(map[string]any), def: def})
	}
	return items, nil
}

// LoadAll applies defaults, the config file (named configs), the environment
// and the flags, and returns every selected config, validated. Each top-level
// key of the file is a config; "_default" holds values shared by all of them.
// Without a file the defaults form one config named LegacyName.
func LoadAll(o Overrides, getenv func(string) string) ([]*Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	path := ResolvePath(o.Config, getenv)
	var items []docItem
	named := false
	if path == "" {
		items = []docItem{{name: LegacyName}}
	} else {
		var err error
		items, err = readDoc(path)
		if err != nil {
			return nil, err
		}
		named = true
	}
	if o.Name != "" {
		var sel []docItem
		for _, it := range items {
			if it.name == o.Name {
				sel = append(sel, it)
			}
		}
		if len(sel) == 0 {
			var have []string
			for _, it := range items {
				have = append(have, it.name)
			}
			return nil, fmt.Errorf("config: no config named %q (have: %s)", o.Name, strings.Join(have, ", "))
		}
		items = sel
	}
	var out []*Config
	for _, it := range items {
		c, err := loadOne(it, named, o, getenv)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if listenOverlap(out[i].Listen, out[j].Listen) {
				return nil, fmt.Errorf("config: %q and %q listen on the same address %s", out[i].name, out[j].name, out[i].Listen)
			}
		}
	}
	if err := shareStatusListen(out); err != nil {
		return nil, err
	}
	if _, err := shareProcessWide(out, KeyStatusShutdown, func(c *Config) *bool { return &c.StatusShutdown }); err != nil {
		return nil, err
	}
	return out, nil
}

// loadOne builds one config: it merges the item's section over "_default",
// decodes the merged document with the built-in defaults, applies the
// environment and the flags, and validates. Errors of a named config carry
// the config name.
func loadOne(it docItem, named bool, o Overrides, getenv func(string) string) (*Config, error) {
	doc := map[string]any{}
	if it.def != nil {
		merge(doc, it.def)
	}
	merge(doc, it.key)
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	c := Default()
	c.name, c.named, c.docKey, c.docDef = it.name, named, it.key, it.def
	c.over = map[string]origin{}
	fail := func(err error) error {
		if !named {
			return err
		}
		msg := strings.TrimPrefix(err.Error(), "config: ")
		if settingNames[it.name] {
			msg += fmt.Sprintf(" (%q is a setting name: the file must hold named configs, for example {\"default\": {...}})", it.name)
		}
		return fmt.Errorf("config %q: %s", it.name, msg)
	}
	if len(doc) > 0 {
		if err := c.decode(b); err != nil {
			return nil, fail(err)
		}
	}
	override(c, getenv, &c.Listen, vocab.SettingListen, o.Listen, keyListen)
	override(c, getenv, &c.StatusListen, vocab.SettingStatusListen, o.StatusListen, KeyStatusListen)
	override(c, getenv, &c.Upstream, vocab.SettingUpstream, o.Upstream, keyUpstream)
	override(c, getenv, &c.Mode, vocab.SettingMode, o.Mode, keyMode)
	override(c, getenv, &c.Log.Level, vocab.SettingLogLevel, o.LogLevel, keyLogLevel)
	if err := c.validate(); err != nil {
		return nil, fail(err)
	}
	return c, nil
}

// override sets *dst from the environment variable and then from the flag
// (the flag wins), and records where the value came from. The plain text of the
// environment and the flags becomes the setting's type here; validate checks it.
func override[T ~string](c *Config, getenv func(string) string, dst *T, s vocab.Setting, flagValue, field string) {
	if v := getenv(string(s.Env)); v != "" {
		*dst = T(v)
		c.over[field] = origin{kind: originEnv, detail: string(s.Env)}
	}
	if flagValue != "" {
		*dst = T(flagValue)
		c.over[field] = origin{kind: originFlag, detail: string(s.Flag)}
	}
}

// shareProcessWide makes a process-wide setting shared: every config that
// sets it must set the same value, and all configs end up with that value. It
// returns the config whose value is shared (the first that sets it, or the
// first config when nobody does).
func shareProcessWide[T comparable](cfgs []*Config, key string, field func(*Config) *T) (*Config, error) {
	var first *Config
	for _, c := range cfgs {
		if c.source([]string{key}).kind == originCode {
			continue
		}
		if first == nil {
			first = c
			continue
		}
		if *field(c) != *field(first) {
			return nil, fmt.Errorf("config: %s is process-wide: %q sets %#v, %q sets %#v", key, first.name, *field(first), c.name, *field(c))
		}
	}
	if first == nil {
		first = cfgs[0] // nobody set it: the default is shared as is
	}
	for _, c := range cfgs {
		if *field(c) != *field(first) {
			*field(c) = *field(first)
			c.over[key] = origin{kind: originConfig, detail: first.name} // shown as the source in -explain
		}
	}
	return first, nil
}

// shareStatusListen makes status_listen process-wide (see shareProcessWide).
// The shared value must not collide with the listen address of any config.
func shareStatusListen(cfgs []*Config) error {
	first, err := shareProcessWide(cfgs, KeyStatusListen, func(c *Config) *string { return &c.StatusListen })
	if err != nil {
		return err
	}
	if first.StatusListen == StatusOff {
		return nil
	}
	for _, c := range cfgs {
		if listenOverlap(first.StatusListen, c.Listen) {
			return fmt.Errorf("config: status_listen %s is the same address as listen of %q", first.StatusListen, c.name)
		}
	}
	return nil
}

// Load returns the single selected config. Several configs need Overrides.Name.
func Load(o Overrides, getenv func(string) string) (*Config, error) {
	all, err := LoadAll(o, getenv)
	if err != nil {
		return nil, err
	}
	if len(all) > 1 {
		var n []string
		for _, c := range all {
			n = append(n, c.name)
		}
		return nil, fmt.Errorf("config: the file has several configs (%s); pick one with -name", strings.Join(n, ", "))
	}
	return all[0], nil
}

// Name is the config name (the top-level key, or "default" without a file).
func (c *Config) Name() string { return c.name }

// Named reports whether the config came from a named (multi-config) file.
func (c *Config) Named() bool { return c.named }

// Value is one effective setting with the place it came from.
type Value struct {
	Path   string
	Value  string // compact JSON
	Source string // origin text: "source code", "_default", the config name, "env X" or "flag -x"
}

// originKind says where a setting value comes from.
type originKind int

const (
	originCode     originKind = iota // built-in default
	originDefaults                   // the shared "_default" section of the file
	originConfig                     // the config's own section (detail: its name)
	originEnv                        // an environment variable (detail: its name)
	originFlag                       // a command-line flag (detail: its name)
)

// origin is the source of one effective value.
type origin struct {
	kind   originKind
	detail string
}

// String is the text shown by -explain.
func (o origin) String() string {
	switch o.kind {
	case originDefaults:
		return DefaultsKey
	case originConfig:
		return o.detail
	case originEnv:
		return "env " + o.detail
	case originFlag:
		return "flag -" + o.detail
	case originCode:
	}
	return "source code"
}

func has(doc map[string]any, path []string) bool {
	var cur any = doc
	for i, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			// A module given as a plain action string sets only its action.
			return len(path) >= 2 && path[0] == keyModules && i == 2 && p == keyAction
		}
		v, ok := m[p]
		if !ok {
			return false
		}
		cur = v
	}
	return true
}

func (c *Config) source(path []string) origin {
	if o, ok := c.over[strings.Join(path, ".")]; ok {
		return o
	}
	if has(c.docKey, path) {
		return origin{kind: originConfig, detail: c.name}
	}
	if has(c.docDef, path) {
		return origin{kind: originDefaults}
	}
	return origin{kind: originCode}
}

// Explain lists every effective setting with its origin.
func (c *Config) Explain() ([]Value, error) {
	b, err := c.Effective()
	if err != nil {
		return nil, err
	}
	m, err := parseObject(b)
	if err != nil {
		return nil, err
	}
	var out []Value
	var walk func(path []string, v any)
	walk = func(path []string, v any) {
		if m, ok := v.(map[string]any); ok && len(m) > 0 {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				walk(append(append([]string{}, path...), k), m[k])
			}
			return
		}
		j, _ := json.Marshal(v)
		out = append(out, Value{Path: strings.Join(path, "."), Value: string(j), Source: c.source(path).String()})
	}
	walk(nil, m)
	return out, nil
}

// listenOverlap reports whether two listen addresses would bind the same
// socket: same port and the same host after resolving localhost, or either
// host is a wildcard.
func listenOverlap(a, b string) bool {
	ha, pa, ea := splitListen(a)
	hb, pb, eb := splitListen(b)
	if ea != nil || eb != nil {
		return a == b
	}
	if pa != pb || pa == 0 { // port 0 picks a free port each time
		return false
	}
	return ha == hb || ha == "" || hb == ""
}

// splitListen returns a canonical host ("" for a wildcard) and the numeric port.
func splitListen(addr string) (string, int, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", 0, err
	}
	n, err := net.LookupPort("tcp", port)
	if err != nil {
		return "", 0, err
	}
	if strings.EqualFold(host, "localhost") {
		return "127.0.0.1", n, nil
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if ip.IsUnspecified() {
			return "", n, nil
		}
		return ip.String(), n, nil
	}
	if host == "" {
		return "", n, nil
	}
	return strings.ToLower(host), n, nil
}
