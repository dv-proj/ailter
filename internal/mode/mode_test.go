package mode_test

import (
	"testing"

	"github.com/dv-proj/ailter/internal/mode"
)

func TestValid(t *testing.T) {
	for m, want := range map[mode.Mode]bool{mode.Enforce: true, mode.DryRun: true, "": false, "DRY_RUN": false, "off": false} {
		if got := m.Valid(); got != want {
			t.Errorf("Mode(%q).Valid() = %v, want %v", string(m), got, want)
		}
	}
}

func TestString(t *testing.T) {
	if mode.Enforce.String() != "enforce" || mode.DryRun.String() != "dry_run" {
		t.Errorf("String: %q, %q", mode.Enforce.String(), mode.DryRun.String())
	}
}
