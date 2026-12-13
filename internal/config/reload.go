package config

import (
	"reflect"
	"strings"
)

// restartSettings are the top-level settings that a running proxy cannot take
// over from a reloaded config: the sockets, the log and audit files.
// Everything else (allow, exclude, modules, custom, mode, limits,
// placeholder, json, restore, network) is rebuilt by a reload.
// TestReloadClassification keeps this table and the Config struct in step.
var restartSettings = []struct {
	key  string
	diff func(a, b *Config) []string
}{
	{keyListen, func(a, b *Config) []string { return diffIf(keyListen, a.Listen != b.Listen) }},
	{keyUpstream, func(a, b *Config) []string { return diffIf(keyUpstream, a.Upstream != b.Upstream) }},
	{KeyStatusListen, func(a, b *Config) []string { return diffIf(KeyStatusListen, a.StatusListen != b.StatusListen) }},
	{KeyStatusShutdown, func(a, b *Config) []string { return diffIf(KeyStatusShutdown, a.StatusShutdown != b.StatusShutdown) }},
	{keyLog, func(a, b *Config) []string { return structDiff(keyLog, a.Log, b.Log) }},
	{keyAudit, func(a, b *Config) []string { return structDiff(keyAudit, a.Audit, b.Audit) }},
}

// RestartFields lists the settings of next that differ from c and need a
// restart to take effect, as config key paths ("listen", "log.path"). A group
// such as "log" is reported by its changed members.
func (c *Config) RestartFields(next *Config) []string {
	var out []string
	for _, s := range restartSettings {
		out = append(out, s.diff(c, next)...)
	}
	return out
}

func diffIf(key string, changed bool) []string {
	if changed {
		return []string{key}
	}
	return nil
}

// structDiff compares two values of one struct type field by field and
// returns "prefix.<json tag>" of every field that differs.
func structDiff(prefix string, a, b any) []string {
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	var out []string
	for i := 0; i < va.NumField(); i++ {
		if va.Field(i).Interface() == vb.Field(i).Interface() {
			continue
		}
		tag, _, _ := strings.Cut(va.Type().Field(i).Tag.Get("json"), ",")
		out = append(out, prefix+"."+tag)
	}
	return out
}
