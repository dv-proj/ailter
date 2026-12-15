package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestLogLevelValid(t *testing.T) {
	for l, want := range map[LogLevel]bool{
		LogLevelDebug: true, LogLevelInfo: true, LogLevelWarn: true, LogLevelError: true,
		"": false, "INFO": false, "trace": false,
	} {
		if got := l.Valid(); got != want {
			t.Errorf("LogLevel(%q).Valid() = %v, want %v", string(l), got, want)
		}
	}
	if LogLevelWarn.String() != "warn" {
		t.Errorf("String: %q", LogLevelWarn.String())
	}
}

func TestLogFormatValid(t *testing.T) {
	for f, want := range map[LogFormat]bool{LogFormatText: true, LogFormatJSON: true, "": false, "JSON": false, "yaml": false} {
		if got := f.Valid(); got != want {
			t.Errorf("LogFormat(%q).Valid() = %v, want %v", string(f), got, want)
		}
	}
	if LogFormatJSON.String() != "json" {
		t.Errorf("String: %q", LogFormatJSON.String())
	}
}

func TestOriginString(t *testing.T) {
	for o, want := range map[origin]string{
		{kind: originCode}:                       originCodeText,
		{kind: originDefaults}:                   DefaultsKey,
		{kind: originConfig, detail: zaiName}:    zaiName,
		{kind: originEnv, detail: "AILTER_MODE"}: "env AILTER_MODE",
		{kind: originFlag, detail: "log-level"}:  "flag -log-level",
	} {
		if got := o.String(); got != want {
			t.Errorf("%+v: %q, want %q", o, got, want)
		}
	}
}

// tagPaths lists the dotted json paths of the struct fields of t.
func tagPaths(t reflect.Type, prefix string, out map[string]bool) {
	for i := 0; i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		path := prefix + name
		out[path] = true
		if ft := t.Field(i).Type; ft.Kind() == reflect.Struct {
			tagPaths(ft, path+".", out)
		}
	}
}

// The key constants are written by hand because struct tags cannot use
// constants; this test ties them to the json tags of Config.
func TestKeyConstantsMatchTags(t *testing.T) {
	paths := map[string]bool{}
	tagPaths(reflect.TypeOf(Config{}), "", paths)
	for _, k := range []string{keyListen, KeyStatusListen, keyUpstream, keyMode, keyLogLevel, keyAuditPath, KeyAuditReplacements, keyModules} {
		if !paths[k] {
			t.Errorf("key %q is not a json path of Config", k)
		}
	}
	// "action" is a field of ModuleConfig, the value type of Config.Modules.
	mod := map[string]bool{}
	tagPaths(reflect.TypeOf(ModuleConfig{}), "", mod)
	if !mod[keyAction] {
		t.Errorf("key %q is not a json field of ModuleConfig", keyAction)
	}
}
