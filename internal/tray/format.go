package tray

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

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

// stoppedText is the header and tooltip of a proxy that does not answer.
const stoppedText = vocab.ProductName + ": stopped"

// Texts shown when the config disables the status port.
const (
	OffHeader  = vocab.ProductName + ": status port is off (set status_listen in the config)"
	OffTooltip = vocab.ProductName + ": status port is off"
)

// Menu is the dynamic part of the tray menu, ready to be shown.
type Menu struct {
	Header  string
	Configs []string
	Tooltip string
	Icon    icons.Kind
	// Loaded is the "Config loaded ..." line; empty when the proxy gave no time.
	Loaded string
	// LastError is the "Last error: ..." line; empty when the last load worked.
	LastError string
	// ShowLaunch is the "Launch AIlter" item: the proxy does not answer and
	// there is a way to start it.
	ShowLaunch bool
	// ShowStop is the "Stop AIlter" item: the proxy answers and its status
	// says it accepts a stop request.
	ShowStop bool
	// ShowReload is the "Reload config" item: the status port is on and the
	// proxy answers, so there is something to reload.
	ShowReload bool
}

// Texts of the Launch and Stop menu items.
const (
	LaunchTitle   = "Launch " + vocab.ProductName
	LaunchTooltip = "Start the background service or the program"
	StopTitle     = "Stop " + vocab.ProductName
	StopTooltip   = "Stop the running proxy"
)

// BuildMenu turns a state into menu texts. canLaunch tells whether a launch
// plan exists (see LaunchPlan), which is what the "Launch" item needs.
func BuildMenu(s State, canLaunch bool) Menu {
	if s.Off {
		return Menu{Header: OffHeader, Tooltip: OffTooltip, Icon: icons.Stopped}
	}
	m := Menu{Icon: SelectIcon(s), Tooltip: Tooltip(s), ShowLaunch: !s.Running && canLaunch}
	if s.Note != "" {
		m.Tooltip += ": " + s.Note
	}
	if !s.Running || s.Status == nil {
		m.Header = stoppedText
		if s.Note != "" {
			m.Header += " (" + s.Note + ")"
		}
		return m
	}
	m.ShowReload = true
	m.ShowStop = s.Status.ShutdownAllowed
	m.Header = Header(s.Status)
	m.Loaded = LoadedLine(s.Status, time.Now())
	if s.Status.LastError != "" {
		m.LastError = lastErrorPrefix + oneLineN(s.Status.LastError, maxErrLineLen)
		m.Tooltip += ". " + lastErrorPrefix + oneLine(s.Status.LastError)
	}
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
	name := vocab.ProductName
	if st.Version != "" {
		name += " " + st.Version
	}
	if st.Host != "" {
		name += " on " + st.Host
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
		return stoppedText
	}
	n := len(s.Status.Configs)
	word := "upstreams"
	if n == 1 {
		word = "upstream"
	}
	name := vocab.ProductName
	if s.Status.Host != "" {
		name += " on " + s.Status.Host
	}
	t := fmt.Sprintf("%s: %d %s, %d redacted", name, n, word, s.Status.TotalRedacted())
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

// maxErrLineLen caps the last error in its menu line; the tooltip has the
// longer form.
const maxErrLineLen = 100

// lastErrorPrefix starts the menu line and the tooltip part of a refused reload.
const lastErrorPrefix = "Last error: "

// oneLine joins the words of msg with single spaces and caps its length.
func oneLine(msg string) string { return oneLineN(msg, maxNoteLen) }

func oneLineN(msg string, limit int) string {
	msg = strings.Join(strings.Fields(msg), " ")
	if r := []rune(msg); len(r) > limit {
		msg = string(r[:limit-3]) + "..."
	}
	return msg
}

// LoadedLine is "Config loaded HH:MM:SS" in local time, with the date when it
// is not today. "" when the status has no valid time (an older proxy).
func LoadedLine(st *wire.Status, now time.Time) string {
	t, err := time.Parse(time.RFC3339, st.ConfigLoadedAt)
	if err != nil {
		return ""
	}
	t, now = t.Local(), now.Local()
	layout := "15:04:05"
	if t.YearDay() != now.YearDay() || t.Year() != now.Year() {
		layout = "2006-01-02 15:04:05"
	}
	return "Config loaded " + t.Format(layout)
}

// noAnswer is the reason of a request the proxy did not answer.
const noAnswer = "no answer from " + vocab.ProductName

// ReloadNote is the text for the header and tooltip after a reload request:
// "reloaded", "reloaded, restart needed: listen" or "reload failed: <reason>".
func ReloadNote(res *wire.Reload, err error) string {
	if err != nil {
		msg := noAnswer
		var refused *ReloadError
		if errors.As(err, &refused) {
			msg = refused.Msg
		}
		return "reload failed: " + oneLine(msg)
	}
	if sum := res.RestartSummary(); sum != "" {
		return "reloaded, restart needed: " + sum
	}
	return "reloaded"
}

// StopNote is the text after a stop request: "stop requested", "stop is
// disabled in the config" (403) or "stop failed: <reason>".
func StopNote(err error) string {
	if err == nil {
		return "stop requested"
	}
	msg := noAnswer
	var refused *ShutdownError
	if errors.As(err, &refused) {
		if refused.Code == http.StatusForbidden {
			return "stop is disabled in the config (status_shutdown)"
		}
		msg = refused.Msg
	}
	return "stop failed: " + oneLine(msg)
}

// LaunchNote is the text after a failed launch; "" when it worked (the icon
// then changes by itself).
func LaunchNote(err error) string {
	if err == nil {
		return ""
	}
	return "launch failed: " + oneLine(err.Error())
}
