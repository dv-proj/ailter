// Package mode defines the run mode of a config. It is a leaf package so that
// the config, the proxy, the audit log, the status endpoint and the tray share
// one type.
package mode

// Mode says whether the proxy changes requests or only reports.
type Mode string

// The run modes.
const (
	Enforce Mode = "enforce" // redact and block
	DryRun  Mode = "dry_run" // forward unchanged, log what would happen
)

// Valid reports whether m is one of the run modes.
func (m Mode) Valid() bool { return m == Enforce || m == DryRun }

// String returns the config text of the mode.
func (m Mode) String() string { return string(m) }
