package config

import "testing"

// TestReloadClassification: every top-level setting is either rebuilt by a
// reload or listed in restartSettings, so a new setting must be classified.
func TestReloadClassification(t *testing.T) {
	applied := []string{"allow_remote", keyMode, "restore", "placeholder", "max_body_mb", "scan_timeout_ms",
		"cache_mb", "allow", "exclude", string(LogFormatJSON), "modules", "custom", keyNetwork}
	known := map[string]bool{}
	for _, s := range restartSettings {
		known[s.key] = true
	}
	for _, k := range applied {
		if known[k] {
			t.Errorf("%s is both applied and restart-only", k)
		}
		known[k] = true
	}
	for k := range settingNames {
		if !known[k] {
			t.Errorf("setting %q is neither applied by a reload nor listed in restartSettings", k)
		}
	}
	for k := range known {
		if !settingNames[k] {
			t.Errorf("%q is not a setting", k)
		}
	}
}
