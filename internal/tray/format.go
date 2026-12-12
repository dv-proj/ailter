package tray

import (
	"fmt"
	"net/url"
	"strings"
)

// MaxConfigLines is the number of config lines the menu can show; the rest is
// folded into one "... and N more" line.
const MaxConfigLines = 16

// maxHostLen caps the upstream host in a config line.
const maxHostLen = 40

// IconKind selects the tray icon.
type IconKind int

// Icon kinds: running normally, proxy stopped, running with dry_run on.
const (
	IconRunning IconKind = iota
	IconStopped
	IconDryRun
)

// State is what the tray knows about the proxy at one moment.
type State struct {
	Off     bool // the status port is disabled in the config
	Running bool
	Status  *Status
}

// SelectIcon picks the icon for a state.
func SelectIcon(s State) IconKind {
	switch {
	case s.Off, !s.Running:
		return IconStopped
	case s.Status.AnyDryRun():
		return IconDryRun
	}
	return IconRunning
}

// Texts shown when the config disables the status port.
const (
	OffHeader  = "ailter: status port is off (set status_listen in the config)"
	OffTooltip = "ailter: status port is off"
)

// Menu is the dynamic part of the tray menu, ready to be shown.
type Menu struct {
	Header    string
	Configs   []string
	Tooltip   string
	Icon      IconKind
	ShowStart bool // the "Start proxy" item
}

// BuildMenu turns a state into menu texts. canStart tells whether the ailter
// binary is known, which is what the "Start proxy" item needs.
func BuildMenu(s State, canStart bool) Menu {
	if s.Off {
		return Menu{Header: OffHeader, Tooltip: OffTooltip, Icon: IconStopped}
	}
	m := Menu{Icon: SelectIcon(s), Tooltip: Tooltip(s), ShowStart: !s.Running && canStart}
	if !s.Running || s.Status == nil {
		m.Header = "ailter: stopped"
		return m
	}
	m.Header = Header(s.Status)
	cfgs := s.Status.Configs
	for i, c := range cfgs {
		if i == MaxConfigLines-1 && len(cfgs) > MaxConfigLines {
			m.Configs = append(m.Configs, fmt.Sprintf("... and %d more", len(cfgs)-i))
			break
		}
		m.Configs = append(m.Configs, ConfigLine(c))
	}
	return m
}

// Header is the first menu line of a running proxy.
func Header(st *Status) string {
	name := "ailter"
	if st.Version != "" {
		name += " " + st.Version
	}
	return fmt.Sprintf("%s: running (up %s)", name, FormatDuration(st.UptimeS))
}

// ConfigLine is the menu line of one config.
func ConfigLine(c ConfigStatus) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s -> %s", c.Name, c.Listen, UpstreamHost(c.Upstream))
	if c.DryRun() {
		b.WriteString("  [dry_run]")
	}
	fmt.Fprintf(&b, "  %d req, %d redacted", c.Requests, c.Redacted)
	if c.Blocked != 0 {
		fmt.Fprintf(&b, ", %d blocked", c.Blocked)
	}
	if c.Errors != 0 {
		fmt.Fprintf(&b, ", %d errors", c.Errors)
	}
	return b.String()
}

// UpstreamHost reduces an upstream URL to its host (with port), shortened to
// a sane length.
func UpstreamHost(raw string) string {
	host := raw
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		host = u.Host
	}
	if r := []rune(host); len(r) > maxHostLen {
		host = string(r[:maxHostLen-3]) + "..."
	}
	return host
}

// Tooltip is the one-line summary shown when hovering the icon.
func Tooltip(s State) string {
	if s.Off {
		return OffTooltip
	}
	if !s.Running || s.Status == nil {
		return "ailter: stopped"
	}
	n := len(s.Status.Configs)
	word := "upstreams"
	if n == 1 {
		word = "upstream"
	}
	t := fmt.Sprintf("ailter: %d %s, %d redacted", n, word, s.Status.TotalRedacted())
	if s.Status.AnyDryRun() {
		t += " (dry_run)"
	}
	return t
}

// FormatDuration renders seconds as "42s", "5m", "2h 5m" or "3d 4h".
func FormatDuration(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	d, h, m := sec/86400, sec%86400/3600, sec%3600/60
	switch {
	case d > 0:
		return unitPair(d, "d", h, "h")
	case h > 0:
		return unitPair(h, "h", m, "m")
	case m > 0:
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%ds", sec)
}

func unitPair(a int64, au string, b int64, bu string) string {
	if b == 0 {
		return fmt.Sprintf("%d%s", a, au)
	}
	return fmt.Sprintf("%d%s %d%s", a, au, b, bu)
}
