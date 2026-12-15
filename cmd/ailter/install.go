package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

// Task Scheduler task names used by install, uninstall and status.
const (
	taskName     = string(vocab.Ailter) // runs "ailter serve"
	trayTaskName = string(vocab.Tray)   // runs ailter-tray.exe, registered when it sits next to ailter.exe
)

// trayExeName is the tray program next to ailter.exe.
const trayExeName = string(vocab.Tray) + ".exe"

// scheduler is the thin layer over schtasks.exe; the real one lives in
// install_windows.go, tests use a fake.
type scheduler interface {
	Create(xml []byte) error // register (replace) the task from UTF-16LE XML
	Run() error              // start the task now
	End() error              // stop the running instance
	Delete() error
	Query() (out string, err error) // err != nil means the task does not exist
}

// taskSet is what install, uninstall and status work on: the proxy task and
// the optional tray task. A nil tray means "no tray support" (tests, non-Windows).
type taskSet struct {
	main, tray scheduler
	exe        func() (string, error) // path of the running ailter.exe; nil: os.Executable
	exists     func(string) bool      // regular file exists; nil: os.Stat
}

func (ts taskSet) executable() (string, error) {
	if ts.exe != nil {
		return ts.exe()
	}
	exe, err := os.Executable()
	if err == nil {
		if r, e := filepath.EvalSymlinks(exe); e == nil {
			exe = r
		}
	}
	return exe, err
}

// fileExists has a twin in cmd/ailter-tray: the two binaries share no
// package, and one is not worth creating for a 4-line helper.
func (ts taskSet) fileExists(p string) bool {
	if ts.exists != nil {
		return ts.exists(p)
	}
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

type installOpts struct {
	config, log string
	now         bool
	trayOnly    bool // register only the tray task
	statusPort  int  // > 0: write status_listen into a new config, hint for an existing one
	replaceCfg  bool // rename an existing config (date suffix) and write the starter config
}

// validStatusPort checks the value of -status-port (0 is "not given") and
// reports the problem to stderr.
func validStatusPort(stderr io.Writer, port int) bool {
	if port < 0 || port > 65535 {
		failf(stderr, "%s %d: must be 1..65535", vocab.FlagStatusPort.Arg(), port)
		return false
	}
	return true
}

// defaultPaths returns the default config and log file locations.
func defaultPaths(getenv func(string) string) (cfg, log string, err error) {
	cfg = config.DefaultPathFor(platform.GOOSWindows, getenv, "")
	local := getenv("LOCALAPPDATA")
	if cfg == "" || local == "" {
		return "", "", errors.New("APPDATA/LOCALAPPDATA are not set; pass -config and -log")
	}
	return cfg, filepath.Join(local, "ailter", "ailter.log"), nil
}

// trayExePath is where the tray program is expected for a given ailter.exe.
func trayExePath(exe string) string {
	return filepath.Join(filepath.Dir(exe), trayExeName)
}

// checkPath rejects paths that cannot be quoted in the task arguments.
func checkPath(p string) error {
	if strings.ContainsAny(p, "\"\r\n") {
		return fmt.Errorf("unsupported character in path %q", p)
	}
	return nil
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// runTask handles install, uninstall and status.
func runTask(cmd vocab.Command, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	s := newScheduler(taskName)
	if s == nil {
		failf(stderr, "%s is only supported on Windows", cmd)
		return exitRuntime
	}
	return runTaskSet(taskSet{main: s, tray: newScheduler(trayTaskName)}, cmd, args, stdout, stderr, getenv)
}

// runTaskWith runs cmd on the proxy task alone (no tray support).
func runTaskWith(s scheduler, cmd vocab.Command, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	return runTaskSet(taskSet{main: s}, cmd, args, stdout, stderr, getenv)
}

func runTaskSet(ts taskSet, cmd vocab.Command, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(string(cmd), flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o installOpts
	if cmd != vocab.CmdUninstall {
		fs.StringVar(&o.config, string(vocab.FlagConfig), "", `path to the JSON config (default %APPDATA%\ailter\config.jsonc)`)
	}
	if cmd == vocab.CmdInstall {
		fs.StringVar(&o.log, string(vocab.FlagLog), "", `log file (default %LOCALAPPDATA%\ailter\ailter.log)`)
		fs.BoolVar(&o.now, string(vocab.FlagNow), false, "start the task(s) right after installing")
		fs.BoolVar(&o.trayOnly, string(vocab.FlagTrayOnly), false, "register only the tray task (needs "+trayExeName+" next to ailter.exe)")
		fs.IntVar(&o.statusPort, string(vocab.FlagStatusPort), 0, "switch the status port on: write status_listen 127.0.0.1:PORT into a new config (an existing config is never edited)")
		fs.BoolVar(&o.replaceCfg, string(vocab.FlagReplaceConfig), false, "if the config exists, rename it with a date suffix and write the starter config")
	}
	if err := fs.Parse(args); err != nil {
		return exitConfig
	}
	if !validStatusPort(stderr, o.statusPort) {
		return exitConfig
	}
	if cmd == vocab.CmdInstall {
		return doInstall(ts, o, stdout, stderr, getenv)
	}
	if cmd == vocab.CmdUninstall {
		return doUninstall(ts, stdout, stderr)
	}
	return doStatus(ts, o, stdout, stderr, getenv)
}

func doInstall(ts taskSet, o installOpts, stdout, stderr io.Writer, getenv func(string) string) int {
	dc, dl, err := defaultPaths(getenv)
	if o.config == "" || o.log == "" {
		if err != nil {
			fail(stderr, err)
			return exitConfig
		}
	}
	if o.config == "" {
		o.config = dc
	}
	if o.log == "" {
		o.log = dl
	}
	exe, err := ts.executable()
	if err != nil {
		fail(stderr, err)
		return exitRuntime
	}
	trayExe := ""
	if ts.tray != nil {
		if p := trayExePath(exe); ts.fileExists(p) {
			trayExe = p
		}
	}
	if o.trayOnly && trayExe == "" {
		failf(stderr, "%s needs %s next to %s", vocab.FlagTrayOnly.Arg(), trayExeName, exe)
		return exitRuntime
	}
	for _, p := range []string{exe, trayExe, o.config, o.log} {
		if err := checkPath(p); err != nil {
			fail(stderr, err)
			return exitConfig
		}
	}
	if o.config, err = filepath.Abs(o.config); err != nil {
		fail(stderr, err)
		return exitConfig
	}
	if o.log, err = filepath.Abs(o.log); err != nil {
		fail(stderr, err)
		return exitConfig
	}
	u, err := user.Current()
	if err != nil {
		fail(stderr, err)
		return exitRuntime
	}
	if o.trayOnly && (o.statusPort > 0 || o.replaceCfg) {
		if _, err := ensureFiles(o.config, o.log, o.statusPort, o.replaceCfg, stdout); err != nil {
			fail(stderr, err)
			return exitRuntime
		}
	}
	if !o.trayOnly {
		hint, err := ensureFiles(o.config, o.log, o.statusPort, o.replaceCfg, stdout)
		if err != nil {
			fail(stderr, err)
			return exitRuntime
		}
		if err := ts.main.Create(encodeUTF16LE(buildTaskXML(u.Username, exe, o.config))); err != nil {
			fail(stderr, err)
			return exitRuntime
		}
		fmt.Fprintf(stdout, "installed task %q (starts at logon)\n  config: %s\n", taskName, o.config)
		if hint {
			fmt.Fprintf(stdout, "  note: %s has no log.path; the background task has no console, so logs are lost.\n  Add \"log\": {\"path\": %q} to the config (or to \"_default\"); the starter config has this line commented.\n", o.config, o.log)
		} else {
			fmt.Fprintf(stdout, "  log:    %s (see log.path in the config)\n", o.log)
		}
	}
	if trayExe != "" {
		if err := ts.tray.Create(encodeUTF16LE(buildTrayTaskXML(u.Username, trayExe, o.config))); err != nil {
			fail(stderr, err)
			return exitRuntime
		}
		fmt.Fprintf(stdout, "installed task %q (tray icon, starts at logon)\n", trayTaskName)
	}
	if o.now {
		if !o.trayOnly {
			if err := ts.main.Run(); err != nil {
				fail(stderr, err)
				return exitRuntime
			}
			fmt.Fprintln(stdout, "started")
		}
		if trayExe != "" {
			if err := ts.tray.Run(); err != nil {
				fail(stderr, err)
				return exitRuntime
			}
			fmt.Fprintln(stdout, "started tray")
		}
	}
	return exitOK
}

// ensureFiles creates the directories and, if no config exists, the starter
// config (config.StarterJSON: logPath in the commented log example, the status
// port when statusPort > 0, one entry per agent). It reports (hint) that
// log.path is not set: always for a new starter, which has the log commented,
// and for an existing config that has none. For an existing config it prints
// the status_listen line to add when the status port is off; the config is
// never modified.
func ensureFiles(cfg, logPath string, statusPort int, replace bool, stdout io.Writer) (hint bool, err error) {
	for _, p := range []string{cfg, logPath} {
		if p == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return false, err
		}
	}
	if replace {
		if old, err := backupConfig(cfg); err != nil {
			return false, err
		} else if old != "" {
			fmt.Fprintf(stdout, "renamed %s to %s\n", cfg, old)
		}
	}
	f, err := os.OpenFile(cfg, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		all, lerr := config.LoadAll(config.Overrides{Config: cfg}, func(string) string { return "" })
		if lerr != nil {
			return false, fmt.Errorf("the existing config %s is invalid: %v", cfg, lerr)
		}
		if statusPort > 0 && all[0].StatusListen == config.StatusOff {
			fmt.Fprintf(stdout, "  note: the status port is off in %s, so the tray icon, ailter reload and ailter stop cannot reach it.\n  Add \"status_listen\": \"127.0.0.1:%d\" to the config (or to \"_default\") and restart %s.\n", cfg, statusPort, vocab.ProductName)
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
	_, werr := f.Write(config.StarterJSON(logPath, statusPort))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		fmt.Fprintln(stdout, "created", cfg)
	}
	return werr == nil, werr
}

// nowFunc is the clock of backupConfig (replaced in tests).
var nowFunc = time.Now

// backupConfig renames an existing config so that the date and time come before
// the extension (config.jsonc becomes config.20060102-150405.jsonc, plus -N when
// that name is taken) and returns the new path; "" when there was no file.
func backupConfig(cfg string) (string, error) {
	if _, err := os.Stat(cfg); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	ext := filepath.Ext(cfg)
	base := strings.TrimSuffix(cfg, ext) + "." + nowFunc().Format("20060102-150405")
	dst := base + ext
	for i := 2; ; i++ {
		if _, err := os.Lstat(dst); errors.Is(err, os.ErrNotExist) {
			break
		}
		dst = fmt.Sprintf("%s-%d%s", base, i, ext)
	}
	if err := os.Rename(cfg, dst); err != nil {
		return "", fmt.Errorf("cannot rename the config: %v", err)
	}
	return dst, nil
}

// doUninstall removes the tray task first (stopping its process), then the proxy task.
func doUninstall(ts taskSet, stdout, stderr io.Writer) int {
	code := exitOK
	if ts.tray != nil {
		if _, err := ts.tray.Query(); err == nil {
			_ = ts.tray.End() // not running is fine
			if err := ts.tray.Delete(); err != nil {
				fail(stderr, err)
				code = exitRuntime
			} else {
				fmt.Fprintf(stdout, "removed task %q\n", trayTaskName)
			}
		}
	}
	if _, err := ts.main.Query(); err != nil {
		fmt.Fprintf(stdout, "task %q is not installed\n", taskName)
		return code
	}
	_ = ts.main.End() // not running is fine
	if err := ts.main.Delete(); err != nil {
		fail(stderr, err)
		return exitRuntime
	}
	fmt.Fprintf(stdout, "removed task %q\n", taskName)
	return code
}

func doStatus(ts taskSet, o installOpts, stdout, stderr io.Writer, getenv func(string) string) int {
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
		fail(stderr, err)
		return exitConfig
	}
	out, qerr := ts.main.Query()
	installed := qerr == nil
	state := parseTaskStatus(out)
	fmt.Fprintln(stdout, "installed:", yesNo(installed))
	if state != "" {
		fmt.Fprintln(stdout, "state:", state)
	}
	if ts.tray != nil {
		tout, terr := ts.tray.Query()
		line := "tray task: " + yesNo(terr == nil)
		if tstate := parseTaskStatus(tout); terr == nil && tstate != "" {
			line += " (" + tstate + ")"
		}
		fmt.Fprintln(stdout, line)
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
	if want := cfgs[0].StatusListen; want != config.StatusOff {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if st, err := (&tray.Client{Base: tray.NormalizeAddr(want)}).Fetch(ctx); err == nil {
			printConfigState(stdout, st)
		}
	}
	return exitOK
}

// printConfigState writes when the running config was loaded and the last
// refused reload, if any, the same facts the tray shows.
func printConfigState(w io.Writer, st *wire.Status) {
	if st.Host != "" {
		fmt.Fprintln(w, "host:", st.Host)
	}
	if l := tray.LoadedLine(st, time.Now()); l != "" {
		fmt.Fprintln(w, l)
	}
	if st.LastError != "" {
		fmt.Fprintln(w, "Last error:", st.LastError)
	}
}
