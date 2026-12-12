package main

import (
	"context"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/proxy"
)

// taskName is the Task Scheduler task name used by install, uninstall and status.
const taskName = "ailter"

// scheduler is the thin layer over schtasks.exe; the real one lives in
// install_windows.go, tests use a fake.
type scheduler interface {
	Create(xml []byte) error // register (replace) the task from UTF-16LE XML
	Run() error              // start the task now
	End() error              // stop the running instance
	Delete() error
	Query() (out string, err error) // err != nil means the task does not exist
}

type installOpts struct {
	config, log string
	now         bool
}

// defaultPaths returns the default config and log file locations.
func defaultPaths(getenv func(string) string) (cfg, log string, err error) {
	appData, local := getenv("APPDATA"), getenv("LOCALAPPDATA")
	if appData == "" || local == "" {
		return "", "", errors.New("APPDATA/LOCALAPPDATA are not set; pass -config and -log")
	}
	return filepath.Join(appData, "ailter", "config.json"), filepath.Join(local, "ailter", "ailter.log"), nil
}

// taskArguments builds the arguments of the task action. Paths are quoted so
// that spaces work; a double quote or line break in a path is rejected earlier.
func taskArguments(cfg string) string {
	return fmt.Sprintf(`serve -config "%s"`, cfg)
}

// checkPath rejects paths that cannot be quoted in the task arguments.
func checkPath(p string) error {
	if strings.ContainsAny(p, "\"\r\n") {
		return fmt.Errorf("unsupported character in path %q", p)
	}
	return nil
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(s)
}

// buildTaskXML renders the Task Scheduler definition (schema 1.2).
func buildTaskXML(userID, exe, cfg string) string {
	u := xmlEscape(userID)
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>ailter local filtering proxy</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>` + u + `</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + u + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>true</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>999</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + xmlEscape(exe) + `</Command>
      <Arguments>` + xmlEscape(taskArguments(cfg)) + `</Arguments>
    </Exec>
  </Actions>
</Task>
`
}

// encodeUTF16LE returns s as UTF-16LE with a byte order mark.
func encodeUTF16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2, 2+2*len(u))
	b[0], b[1] = 0xFF, 0xFE
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

// parseTaskStatus extracts the state column from `schtasks /Query /FO CSV /NH`
// (TaskName, Next Run Time, Status). Column order does not depend on the locale;
// the state text itself is localized, so it is shown but never compared.
func parseTaskStatus(out string) string {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(out)))
	r.FieldsPerRecord = -1
	rec, err := r.Read()
	if err != nil || len(rec) < 3 {
		return ""
	}
	return strings.TrimSpace(rec[2])
}

// healthURL builds the health check URL for a listen address.
func healthURL(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "http://" + listen + proxy.HealthPath
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + proxy.HealthPath
}

func checkHealth(url string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "error: " + err.Error()
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "unreachable"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "unhealthy (" + resp.Status + ")"
	}
	return "ok"
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// runTask handles install, uninstall and status.
func runTask(cmd string, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	s := newScheduler()
	if s == nil {
		fmt.Fprintf(stderr, "ailter: %s is only supported on Windows\n", cmd)
		return exitRuntime
	}
	return runTaskWith(s, cmd, args, stdout, stderr, getenv)
}

func runTaskWith(s scheduler, cmd string, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o installOpts
	if cmd != "uninstall" {
		fs.StringVar(&o.config, "config", "", `path to the JSON config (default %APPDATA%\ailter\config.json)`)
	}
	if cmd == "install" {
		fs.StringVar(&o.log, "log", "", `log file (default %LOCALAPPDATA%\ailter\ailter.log)`)
		fs.BoolVar(&o.now, "now", false, "start the task right after installing")
	}
	if err := fs.Parse(args); err != nil {
		return exitConfig
	}
	switch cmd {
	case "install":
		return doInstall(s, o, stdout, stderr, getenv)
	case "uninstall":
		return doUninstall(s, stdout, stderr)
	}
	return doStatus(s, o, stdout, stderr, getenv)
}

func doInstall(s scheduler, o installOpts, stdout, stderr io.Writer, getenv func(string) string) int {
	dc, dl, err := defaultPaths(getenv)
	if o.config == "" || o.log == "" {
		if err != nil {
			fmt.Fprintln(stderr, "ailter:", err)
			return exitConfig
		}
	}
	if o.config == "" {
		o.config = dc
	}
	if o.log == "" {
		o.log = dl
	}
	exe, err := os.Executable()
	if err == nil {
		if r, e := filepath.EvalSymlinks(exe); e == nil {
			exe = r
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitRuntime
	}
	for _, p := range []string{exe, o.config, o.log} {
		if err := checkPath(p); err != nil {
			fmt.Fprintln(stderr, "ailter:", err)
			return exitConfig
		}
	}
	if o.config, err = filepath.Abs(o.config); err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitConfig
	}
	if o.log, err = filepath.Abs(o.log); err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitConfig
	}
	hint, err := ensureFiles(o.config, o.log, stdout)
	if err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitRuntime
	}
	u, err := user.Current()
	if err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitRuntime
	}
	if err := s.Create(encodeUTF16LE(buildTaskXML(u.Username, exe, o.config))); err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitRuntime
	}
	fmt.Fprintf(stdout, "installed task %q (starts at logon)\n  config: %s\n", taskName, o.config)
	if hint {
		fmt.Fprintf(stdout, "  note: %s has no log.path; the background task has no console, so logs are lost.\n  Add \"log\": {\"path\": %q} to the config (or to \"_default\").\n", o.config, o.log)
	} else {
		fmt.Fprintf(stdout, "  log:    %s (see log.path in the config)\n", o.log)
	}
	if o.now {
		if err := s.Run(); err != nil {
			fmt.Fprintln(stderr, "ailter:", err)
			return exitRuntime
		}
		fmt.Fprintln(stdout, "started")
	}
	return exitOK
}

// ensureFiles creates the directories and, if no config exists, a minimal one
// that sends the log to logPath. For an existing config it reports (hint) that
// log.path is not set; the config is never modified.
func ensureFiles(cfg, logPath string, stdout io.Writer) (hint bool, err error) {
	for _, p := range []string{cfg, logPath} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return false, err
		}
	}
	f, err := os.OpenFile(cfg, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		all, lerr := config.LoadAll(config.Overrides{Config: cfg}, func(string) string { return "" })
		if lerr != nil {
			return false, fmt.Errorf("the existing config %s is invalid: %v", cfg, lerr)
		}
		for _, c := range all {
			if c.Log.Path == "" {
				return lerr == nil, nil
			}
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	body, _ := json.Marshal(map[string]any{config.LegacyName: map[string]any{"log": map[string]any{"path": logPath}}})
	_, werr := f.Write(append(body, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		fmt.Fprintln(stdout, "created", cfg)
	}
	return false, werr
}

func doUninstall(s scheduler, stdout, stderr io.Writer) int {
	if _, err := s.Query(); err != nil {
		fmt.Fprintf(stdout, "task %q is not installed\n", taskName)
		return exitOK
	}
	_ = s.End() // not running is fine
	if err := s.Delete(); err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitRuntime
	}
	fmt.Fprintf(stdout, "removed task %q\n", taskName)
	return exitOK
}

func doStatus(s scheduler, o installOpts, stdout, stderr io.Writer, getenv func(string) string) int {
	if o.config == "" {
		// The installed config, as `install` uses it; none yet means the defaults.
		if dc, _, derr := defaultPaths(getenv); derr == nil {
			if _, serr := os.Stat(dc); serr == nil {
				o.config = dc
			}
		}
	}
	cfgs, err := config.LoadAll(config.Overrides{Config: o.config}, getenv)
	if err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitConfig
	}
	out, qerr := s.Query()
	installed := qerr == nil
	state := parseTaskStatus(out)
	fmt.Fprintln(stdout, "installed:", yesNo(installed))
	if state != "" {
		fmt.Fprintln(stdout, "state:", state)
	}
	running := true
	var lines []string
	for _, cfg := range cfgs {
		url := healthURL(cfg.Listen)
		health := checkHealth(url)
		running = running && health == "ok"
		prefix := ""
		if len(cfgs) > 1 {
			prefix = cfg.Name() + " "
		}
		lines = append(lines, fmt.Sprintf("%shealth: %s (%s)", prefix, health, url))
	}
	fmt.Fprintln(stdout, "running:", yesNo(running))
	for _, l := range lines {
		fmt.Fprintln(stdout, l)
	}
	return exitOK
}
