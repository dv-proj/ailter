package tray

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/dv-proj/ailter/internal/tray/icons"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

// MaxConfigLines is the number of config lines the menu can show; the rest is
// folded into one "... and N more" line.
const MaxConfigLines = 16

// maxHostLen caps the upstream host in a config line.
const maxHostLen = 40

// State is what the tray knows about the proxy at one moment.
type State struct {
	Off     bool // the status port is disabled in the config
	Running bool
	Status  *wire.Status
	// Note is the result of the last user action (a reload), shown in the
	// header and the tooltip until the UI clears it. The poller ignores it.
	Note string
}

// SelectIcon picks the icon for a state.
func SelectIcon(s State) icons.Kind {
	switch {
	case s.Off, !s.Running:
		return icons.Stopped
	case s.Status.AnyDryRun():
		return icons.DryRun
	}
	return icons.Running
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
	Icon      icons.Kind
	ShowStart bool // the "Start proxy" item
	// ShowReload is the "Reload config" item: the status port is on and the
	// proxy answers, so there is something to reload.
	ShowReload bool
}

// BuildMenu turns a state into menu texts. canStart tells whether the ailter
// binary is known, which is what the "Start proxy" item needs.
func BuildMenu(s State, canStart bool) Menu {
	if s.Off {
		return Menu{Header: OffHeader, Tooltip: OffTooltip, Icon: icons.Stopped}
	}
	m := Menu{Icon: SelectIcon(s), Tooltip: Tooltip(s), ShowStart: !s.Running && canStart}
	if s.Note != "" {
		m.Tooltip += ": " + s.Note
	}
	if !s.Running || s.Status == nil {
		m.Header = "ailter: stopped"
		if s.Note != "" {
			m.Header += " (" + s.Note + ")"
		}
		return m
	}
	m.ShowReload = true
	m.Header = Header(s.Status)
	if s.Note != "" {
		m.Header += " (" + s.Note + ")"
	}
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
func Header(st *wire.Status) string {
	name := string(vocab.Ailter)
	if st.Version != "" {
		name += " " + st.Version
	}
	return fmt.Sprintf("%s: running (up %s)", name, FormatDuration(st.UptimeS))
}

// ConfigLine is the menu line of one config.
func ConfigLine(c wire.ConfigStatus) string {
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

// maxNoteLen caps an error text in a note.
const maxNoteLen = 120

// ReloadNote is the text for the header and tooltip after a reload request:
// "reloaded", "reloaded, restart needed: listen" or "reload failed: <reason>".
func ReloadNote(res *wire.Reload, err error) string {
	if err != nil {
		msg := "no answer from ailter"
		var refused *ReloadError
		if errors.As(err, &refused) {
			msg = refused.Msg
		}
		msg = strings.Join(strings.Fields(msg), " ") // one line
		if r := []rune(msg); len(r) > maxNoteLen {
			msg = string(r[:maxNoteLen-3]) + "..."
		}
		return "reload failed: " + msg
	}
	if sum := res.RestartSummary(); sum != "" {
		return "reloaded, restart needed: " + sum
	}
	return "reloaded"
}
