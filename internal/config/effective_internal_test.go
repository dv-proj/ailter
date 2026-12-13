package config

import (
	"reflect"
	"testing"
)

// TestEffectiveMirrorsConfig: the effective struct is a hand-written mirror
// of the json paths of Config (the shape of "ailter check-config" output), so
// a new Config setting must be mirrored there too; this test forces the
// decision instead of letting the output drift.
func TestEffectiveMirrorsConfig(t *testing.T) {
	want := map[string]bool{}
	tagPaths(reflect.TypeOf(Config{}), "", want)
	have := map[string]bool{}
	tagPaths(reflect.TypeOf(effective{}), "", have)
	for k := range want {
		if !have[k] {
			t.Errorf("effective lacks %q (mirror the new Config setting there)", k)
		}
	}
	for k := range have {
		if !want[k] {
			t.Errorf("effective has %q, which Config does not have", k)
		}
	}
}
