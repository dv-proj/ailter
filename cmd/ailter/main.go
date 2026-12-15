// Command ailter is a local filtering proxy: it redacts personal data and
// secrets from request bodies before they leave the machine and restores the
// originals in responses.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/dv-proj/ailter/internal/audit"
	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/logfile"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/netx"
	"github.com/dv-proj/ailter/internal/proxy"
	"github.com/dv-proj/ailter/internal/replog"
	"github.com/dv-proj/ailter/internal/status"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

// Exit codes.
const (
	exitOK      = 0
	exitRuntime = 1
	exitConfig  = 2
	exitBlocked = 3 // scan only: something would be blocked
)

// version is set at build time (-ldflags "-X main.version=..."); "go install
// module@vX.Y.Z" builds take it from the module information.
var version = "dev"

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 1 && (args[0] == vocab.FlagVersion.Arg() || args[0] == "-"+vocab.FlagVersion.Arg()) {
		args = []string{string(vocab.CmdVersion)}
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "-help") {
		args = []string{string(vocab.CmdHelp)}
	}
	if bareRun(args) {
		createFirstRunConfig(stderr, getenv)
	}
	cmd := vocab.CmdServe
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = vocab.Command(args[0]), args[1:]
	}
	switch cmd {
	case vocab.CmdServe:
		return runServe(args, stdout, stderr, getenv)
	case vocab.CmdScan:
		return runScan(args, stdin, stdout, stderr, getenv)
	case vocab.CmdCheckConfig:
		return runCheck(args, stdout, stderr, getenv)
	case vocab.CmdInit:
		return runInit(args, stdout, stderr, getenv)
	case vocab.CmdInstall, vocab.CmdUninstall, vocab.CmdStatus:
		return runTask(cmd, args, stdout, stderr, getenv)
	case vocab.CmdReload:
		return runReload(args, stdout, stderr, getenv)
	case vocab.CmdStop:
		return runStop(args, stdout, stderr, getenv)
	case vocab.CmdVersion:
		fmt.Fprintln(stdout, vocab.Ailter, buildVersion())
		return exitOK
	case vocab.CmdHelp:
		usage(stdout)
		return exitOK
	}
	failf(stderr, "unknown command %q", cmd)
	usage(stderr)
	return exitConfig
}

// fail prints err as an ailter error line.
func fail(stderr io.Writer, err error) { failf(stderr, "%v", err) }

// failf prints a formatted ailter error line.
func failf(stderr io.Writer, format string, args ...any) {
	fmt.Fprintf(stderr, string(vocab.Ailter)+": "+format+"\n", args...)
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage:
  ailter [serve] [-config f] [-listen addr] [-status-listen addr|off] [-upstream url] [-mode enforce|dry_run] [-log-level l] [-name n] [-check] [-explain]
  ailter scan [-config f] [-name n] [-json] [-show] [file]   (no file or "-": read stdin)
  ailter check-config [-config f] [-name n]
  ailter init [-config f] [-log f] [-status-port N] [-replace-config]   (create the starter config if it is missing)
  ailter install [-config f] [-log f] [-now] [-tray-only] [-status-port N] [-replace-config]   (Windows: run at logon via Task Scheduler)
  ailter uninstall
  ailter status [-config f]
  ailter reload [-config f] [-status addr]   (apply the config file to the running AIlter)
  ailter stop [-config f] [-status addr]     (stop the running AIlter through its status port)
  ailter version                               (also -version)
`)
}

func newLogger(c config.LogConfig, w io.Writer) *slog.Logger {
	var lv slog.Level
	_ = lv.UnmarshalText([]byte(c.Level.String()))
	opts := &slog.HandlerOptions{Level: lv}
	if c.Format == config.LogFormatJSON {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

// configFlag registers -config, the same in every command that reads a config.
func configFlag(fs *flag.FlagSet, o *config.Overrides) {
	fs.StringVar(&o.Config, string(vocab.FlagConfig), "", vocab.SettingConfig.Usage("path to the JSON config"))
}

// nameFlag registers -name for the commands that work on one named config.
func nameFlag(fs *flag.FlagSet, o *config.Overrides) {
	fs.StringVar(&o.Name, string(vocab.FlagName), "", "named config of the file (required when there are several)")
}

// takeHideConsole removes the hidden -hide-console switch (written by
// "ailter install" into the logon task) from args. It is not a registered
// flag, so it stays out of the usage text.
func takeHideConsole(args []string) (rest []string, hide bool) {
	f := vocab.FlagHideConsole.Arg()
	for _, a := range args {
		switch a {
		case f, "-" + f, f + "=true", "-" + f + "=true":
			hide = true
		default:
			rest = append(rest, a)
		}
	}
	return rest, hide
}

func runServe(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	args, hide := takeHideConsole(args)
	fs := flag.NewFlagSet(string(vocab.CmdServe), flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o config.Overrides
	configFlag(fs, &o)
	fs.StringVar(&o.Name, string(vocab.FlagName), "", "run only this named config of the file")
	fs.StringVar(&o.Listen, string(vocab.FlagListen), "", vocab.SettingListen.Usage("listen address"))
	fs.StringVar(&o.StatusListen, string(vocab.FlagStatusListen), "", vocab.SettingStatusListen.Usage("status endpoint address, loopback host:port, or off"))
	fs.StringVar(&o.Upstream, string(vocab.FlagUpstream), "", vocab.SettingUpstream.Usage("upstream base URL"))
	fs.StringVar(&o.Mode, string(vocab.FlagMode), "", vocab.SettingMode.Usage("enforce or dry_run"))
	fs.StringVar(&o.LogLevel, string(vocab.FlagLogLevel), "", vocab.SettingLogLevel.Usage("debug, info, warn or error"))
	check := fs.Bool(string(vocab.FlagCheck), false, "validate the config and flags as serve would, then exit (0 ok, 2 invalid)")
	explain := fs.Bool(string(vocab.FlagExplain), false, "like -check, and print every effective value with its source")
	if err := fs.Parse(args); err != nil {
		return exitConfig
	}
	cfgs, err := config.LoadAll(o, getenv)
	if err != nil {
		fail(stderr, err)
		return exitConfig
	}
	if *check || *explain {
		for _, cfg := range cfgs {
			if code := checkServe(cfg, stderr); code != exitOK {
				return code
			}
			if *explain {
				if err := printExplain(stdout, cfg, len(cfgs) > 1 || cfg.Named()); err != nil {
					fail(stderr, err)
					return exitConfig
				}
			}
		}
		return exitOK
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var ready func([]net.Addr)
	if hide {
		ready = func([]net.Addr) { hideConsole() } // after the startup log lines, no-op off Windows
	}
	// A reload reads the file this process started with, even if the default
	// file is deleted or another one appears later.
	again := o
	if p := config.ResolvePath(o.Config, getenv); p != "" {
		again.Config = p
	}
	return serveAll(ctx, cfgs, func() ([]*config.Config, error) { return config.LoadAll(again, getenv) }, stderr, ready)
}

// printExplain writes "path = value  (source)" lines, aligned.
func printExplain(w io.Writer, cfg *config.Config, header bool) error {
	vals, err := cfg.Explain()
	if err != nil {
		return err
	}
	if header {
		fmt.Fprintf(w, "[%s]\n", cfg.Name())
	}
	width := 0
	for _, v := range vals {
		if n := len(v.Path) + 3 + len(v.Value); n > width && n <= 60 {
			width = n
		}
	}
	for _, v := range vals {
		left := v.Path + " = " + v.Value
		fmt.Fprintf(w, "%-*s  (%s)\n", width, left, v.Source)
	}
	return nil
}

// serveFail is a serve setup step that already reported its error; code is
// the exit code serveAll returns for it.
type serveFail struct{ code int }

// serveUnit is one config of a serve run: its proxy server plus what the
// status entries and the startup announcement need from it.
type serveUnit struct {
	srv      *http.Server
	log      *slog.Logger
	announce func(statusAddr string)
	name     string
	upstream string
	handler  *proxy.Handler
	stats    *proxy.Stats
}

// serveEnv opens and shares the writers of one serve run: a log.path or
// audit.path named by the first config is reused by the later ones, with the
// first config's rotation settings.
type serveEnv struct {
	stderr    io.Writer
	logs      map[string]io.Writer
	logSets   map[string]config.LogConfig
	audits    map[string]*audit.Writer
	auditSets map[string]config.AuditConfig
	repls     map[string]*replog.Writer // by replacements file path
	replSets  map[string]config.LogConfig
	closers   []func()
	fpShared  func(string) string // process-wide fingerprint for configs with log.replacements but no audit fingerprint

	statusLog       *slog.Logger // process-level logger (log settings of the first config), no config attribute
	statusLogToFile bool
}

// logWriter returns the logger of cfg and logs its warnings. It opens
// cfg.Log.Path on first use; a shared path with different rotation settings
// only warns (the settings of the first config apply). The first config's
// logger becomes the process-level statusLog.
func (e *serveEnv) logWriter(cfg *config.Config, named bool) (*slog.Logger, *serveFail) {
	logOut := e.stderr
	if cfg.Log.Path != "" {
		w, ok := e.logs[cfg.Log.Path]
		if !ok {
			lf, err := logfile.Open(cfg.Log.Path, cfg.Log.MaxMB, cfg.Log.Keep)
			if err != nil {
				failf(e.stderr, "log.path: %v", err)
				return nil, &serveFail{code: exitRuntime}
			}
			e.closers = append(e.closers, func() { _ = lf.Close() })
			e.logs[cfg.Log.Path], w = lf, lf
		}
		logOut = w
		if p, ok := e.logSets[cfg.Log.Path]; !ok {
			e.logSets[cfg.Log.Path] = cfg.Log
		} else if p.MaxMB != cfg.Log.MaxMB || p.Keep != cfg.Log.Keep {
			failf(e.stderr, "config %q: log.path %s is shared, max_mb/keep of the first config apply", cfg.Name(), cfg.Log.Path)
		}
	}
	log := newLogger(cfg.Log, logOut)
	if e.statusLog == nil {
		e.statusLog, e.statusLogToFile = log, cfg.Log.Path != ""
	}
	if named {
		log = log.With(vocab.LogConfig, cfg.Name())
	}
	for _, w := range cfg.Warnings() {
		log.Warn(w)
	}
	return log, nil
}

// auditWriter returns the audit writer of cfg. It opens cfg.Audit.Path on
// first use; a shared path with different rotation settings only warns.
func (e *serveEnv) auditWriter(cfg *config.Config, log *slog.Logger) (*audit.Writer, *serveFail) {
	if aw, ok := e.audits[cfg.Audit.Path]; ok {
		if p := e.auditSets[cfg.Audit.Path]; p.MaxMB != cfg.Audit.MaxMB || p.Detail != cfg.Audit.Detail || p.Fingerprint != cfg.Audit.Fingerprint {
			log.Warn("audit.path is shared: max_mb/detail/fingerprint of the first config apply", vocab.LogPath, cfg.Audit.Path)
		}
		return aw, nil
	}
	aw, err := audit.New(cfg.Audit.Path, cfg.Audit.MaxMB, cfg.Audit.Detail, cfg.Audit.Fingerprint)
	if err != nil {
		log.Error("audit", vocab.LogErr, err)
		return nil, &serveFail{code: exitRuntime}
	}
	e.closers = append(e.closers, func() { aw.Close() })
	e.audits[cfg.Audit.Path] = aw
	e.auditSets[cfg.Audit.Path] = cfg.Audit
	return aw, nil
}

// fingerprint returns the fingerprint function of cfg: the audit writer's when
// it has one, else (with log.replacements on) one process-wide function made on
// first use, so audit items and the replacements file carry the same code and a
// reload keeps it. nil means no fingerprints.
func (e *serveEnv) fingerprint(cfg *config.Config, aw *audit.Writer, log *slog.Logger) (func(string) string, *serveFail) {
	if fp := aw.FingerprintFunc(); fp != nil || !cfg.Log.Replacements {
		return fp, nil
	}
	if e.fpShared == nil {
		fp, err := audit.NewFingerprint()
		if err != nil {
			log.Error("fingerprint", vocab.LogErr, err)
			return nil, &serveFail{code: exitRuntime}
		}
		e.fpShared = fp
	}
	return e.fpShared, nil
}

// replacementsWriter returns the replacements writer of cfg, or nil when
// log.replacements is off. The file is named after log.path (the same rotation
// settings); a path shared by several configs is opened once and the first
// config's settings apply. fp is the fingerprint function of the unit.
func (e *serveEnv) replacementsWriter(cfg *config.Config, fp func(string) string, log *slog.Logger) (*replog.Writer, *serveFail) {
	if !cfg.Log.Replacements {
		return nil, nil
	}
	path := config.ReplacementsPath(cfg.Log.Path)
	if rw, ok := e.repls[path]; ok {
		if p := e.replSets[path]; p.MaxMB != cfg.Log.MaxMB || p.Keep != cfg.Log.Keep {
			log.Warn("log.path is shared: max_mb/keep of the first config apply to the replacements file", vocab.LogPath, path)
		}
		return rw, nil
	}
	rw, err := replog.New(path, cfg.Log.MaxMB, cfg.Log.Keep, fp)
	if err != nil {
		log.Error("log.replacements", vocab.LogErr, err)
		return nil, &serveFail{code: exitRuntime}
	}
	e.closers = append(e.closers, func() { _ = rw.Close() })
	e.repls[path] = rw
	e.replSets[path] = cfg.Log
	return rw, nil
}

// buildUnit builds the proxy of one config: logger and audit writer (shared
// with the other configs through env), filter engine, outbound transport and
// handler, plus the startup announcement. The announcement runs after the
// status listener is bound and receives its address then.
func buildUnit(cfg *config.Config, env *serveEnv, named bool) (serveUnit, liveConfig, *serveFail) {
	log, f := env.logWriter(cfg, named)
	if f != nil {
		return serveUnit{}, liveConfig{}, f
	}
	aw, f := env.auditWriter(cfg, log)
	if f != nil {
		return serveUnit{}, liveConfig{}, f
	}
	fp, f := env.fingerprint(cfg, aw, log)
	if f != nil {
		return serveUnit{}, liveConfig{}, f
	}
	rw, f := env.replacementsWriter(cfg, fp, log)
	if f != nil {
		return serveUnit{}, liveConfig{}, f
	}
	eng, err := cfg.Engine(fp)
	if err != nil {
		fail(env.stderr, err)
		return serveUnit{}, liveConfig{}, &serveFail{code: exitConfig}
	}
	up, _ := url.Parse(cfg.Upstream)
	tr, err := netx.New(cfg.Network.Net())
	if err != nil {
		failf(env.stderr, "%v", networkErr(err))
		return serveUnit{}, liveConfig{}, &serveFail{code: exitConfig}
	}
	env.closers = append(env.closers, tr.CloseIdleConnections)
	stats := &proxy.Stats{}
	o := liveOptions(cfg, eng)
	o.Upstream, o.Log, o.Audit, o.Replacements, o.Stats, o.Transport = up, log, aw, rw, stats, tr
	handler := proxy.New(o)
	announce := func(statusAddr string) {
		attrs := []any{vocab.LogListen, cfg.Listen, vocab.LogUpstream, netx.RedactProxy(up.String()), vocab.LogMode, cfg.Mode, vocab.LogEntities, eng.Names()}
		if statusAddr != "" {
			attrs = append(attrs, vocab.LogStatus, statusAddr)
		}
		log.Info(vocab.ProductName+" started", attrs...)
		bind := cfg.Network.Bind
		if bind == "" {
			bind = "none"
		}
		log.Info("network", vocab.LogProxy, netx.RedactProxy(string(cfg.Network.Proxy)), vocab.LogBind, bind, vocab.LogDialTimeoutMS, cfg.Network.DialTimeoutMS)
		if err := netx.BindStatus(cfg.Network.Bind); err != nil {
			log.Warn("network.bind is not usable now: requests fail until it is", vocab.LogErr, err)
		}
		if cfg.Mode == mode.DryRun {
			log.Warn("dry_run: requests are forwarded UNFILTERED")
		}
	}
	return serveUnit{
		srv:      &http.Server{Addr: cfg.Listen, ReadHeaderTimeout: 10 * time.Second, Handler: handler},
		log:      log,
		announce: announce,
		name:     cfg.Name(),
		upstream: netx.RedactProxy(up.String()),
		handler:  handler,
		stats:    stats,
	}, liveConfig{cfg: cfg, handler: handler, log: log, fingerprint: fp, network: cfg.Network, tr: tr}, nil
}

// serveStatus carries what the status endpoint of one serve run needs from
// its units and the process, so startStatusServer takes a single argument.
type serveStatus struct {
	want      string // status_listen of the first config, config.StatusOff when disabled
	stderr    io.Writer
	log       *slog.Logger // process-level logger
	logToFile bool         // it writes to a file, so repeat bind warnings on stderr
	started   time.Time

	shutdownAllowed bool   // status_shutdown the process started with
	stopServe       func() // cancels serve when shutdown is requested through the port
	load            configLoader
	live            []liveConfig
	units           []serveUnit
	listeners       []net.Listener
}

// startStatusServer starts the status endpoint of a serve run on s.want. A
// bind failure only warns (the tray status is unavailable, serve continues),
// so all three results are nil when there is no status server. The caller
// owns the returned listener and must close it.
func startStatusServer(s serveStatus) (srv *http.Server, ln net.Listener, addr string) {
	if s.want == config.StatusOff {
		return nil, nil, ""
	}
	l, err := net.Listen("tcp", s.want)
	if err != nil {
		s.log.Warn("status listener not started, the tray status is unavailable", vocab.LogAddr, s.want, vocab.LogErr, err)
		if s.logToFile {
			failf(s.stderr, "warning: status listener %s not started: %v", s.want, err)
		}
		return nil, nil, ""
	}
	entries := make([]status.Entry, len(s.units))
	for i, u := range s.units {
		entries[i] = status.Entry{Name: u.name, Listen: s.listeners[i].Addr().String(), Upstream: u.upstream, Mode: u.handler.Mode, Stats: u.stats}
	}
	cfgState := status.NewConfigState(s.started)
	so := status.Options{Version: buildVersion(), Host: hostName(), Started: s.started, Entries: entries, Config: cfgState,
		ShutdownAllowed: s.shutdownAllowed, Shutdown: func() {
			s.log.Info("shutdown requested through the status port")
			s.stopServe()
		}}
	if s.load != nil {
		so.Reload = (&reloader{load: s.load, units: s.live, statusListen: s.want, shutdown: s.shutdownAllowed, log: s.log, state: cfgState}).reload
	}
	srv = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: status.New(so)}
	go func() {
		if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.log.Warn("status listener stopped", vocab.LogErr, err)
		}
	}()
	return srv, l, l.Addr().String()
}

// serveAll runs one listener per config in this process until ctx is done or
// a listener fails. ready, if not nil, receives the bound addresses once all
// listeners are open. load, if not nil, reads the configs again for a reload
// request on the status port.
func serveAll(ctx context.Context, cfgs []*config.Config, load configLoader, stderr io.Writer, ready func([]net.Addr)) int {
	ctx, stopServe := context.WithCancel(ctx) // status shutdown cancels it, like a signal does
	defer stopServe()
	if want := cfgs[0].StatusListen; want != config.StatusOff && ailterAnswers(want) {
		failf(stderr, "another %s is already running (status port %s answers). Stop it first; one config file can hold several upstreams, so a second process is not needed", vocab.ProductName, want)
		return exitRuntime
	}
	started := time.Now()
	env := &serveEnv{
		stderr:    stderr,
		logs:      map[string]io.Writer{},
		logSets:   map[string]config.LogConfig{},
		audits:    map[string]*audit.Writer{},
		auditSets: map[string]config.AuditConfig{},
		repls:     map[string]*replog.Writer{},
		replSets:  map[string]config.LogConfig{},
	}
	defer func() {
		for _, c := range env.closers {
			c()
		}
	}()
	var units []serveUnit
	var live []liveConfig
	for _, cfg := range cfgs {
		u, lc, f := buildUnit(cfg, env, len(cfgs) > 1 || cfg.Named())
		if f != nil {
			return f.code
		}
		units = append(units, u)
		live = append(live, lc)
	}
	var lns []net.Listener
	defer func() {
		for _, l := range lns {
			_ = l.Close()
		}
	}()
	for _, u := range units {
		l, err := net.Listen("tcp", u.srv.Addr)
		if err != nil {
			u.log.Error("listen", vocab.LogAddr, u.srv.Addr, vocab.LogErr, err)
			failf(stderr, "serve: %v", err)
			return exitRuntime
		}
		lns = append(lns, l)
	}
	statusSrv, statusLn, statusAddr := startStatusServer(serveStatus{
		want:            cfgs[0].StatusListen,
		stderr:          stderr,
		log:             env.statusLog,
		logToFile:       env.statusLogToFile,
		started:         started,
		shutdownAllowed: cfgs[0].StatusShutdown,
		stopServe:       stopServe,
		load:            load,
		live:            live,
		units:           units,
		listeners:       lns,
	})
	if statusLn != nil {
		defer func() { _ = statusLn.Close() }()
	}
	for _, u := range units {
		u.announce(statusAddr)
	}
	if ready != nil {
		addrs := make([]net.Addr, len(lns))
		for i, l := range lns {
			addrs[i] = l.Addr()
		}
		ready(addrs)
	}
	errc := make(chan error, len(units))
	for i, u := range units {
		go func() { errc <- u.srv.Serve(lns[i]) }()
	}
	code := exitOK
	select {
	case err := <-errc:
		failf(stderr, "serve: %v", err)
		code = exitRuntime
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if statusSrv != nil {
		_ = statusSrv.Shutdown(sctx)
	}
	for _, u := range units {
		if err := u.srv.Shutdown(sctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
			u.log.Error("shutdown", vocab.LogErr, err)
		}
	}
	return code
}

// checkServe runs the start-up steps of serve that can reject a config (engine, network), without opening files or listening.
func checkServe(cfg *config.Config, stderr io.Writer) int {
	for _, w := range cfg.Warnings() {
		fmt.Fprintln(stderr, "warning:", w)
	}
	if _, err := cfg.Engine(nil); err != nil {
		fail(stderr, err)
		return exitConfig
	}
	if err := checkNetwork(cfg); err != nil {
		failf(stderr, "%v", err)
		return exitConfig
	}
	if err := netx.BindStatus(cfg.Network.Bind); err != nil {
		fmt.Fprintln(stderr, "warning: network.bind is not usable now:", err)
	}
	fmt.Fprintln(stderr, "config ok")
	return exitOK
}

// networkErr is the error of a network block that cannot be built.
func networkErr(err error) error { return fmt.Errorf("config: network: %v", err) }

// checkNetwork builds the outbound transport of cfg and drops it again, to
// find out whether the network settings are usable.
func checkNetwork(cfg *config.Config) error {
	tr, err := netx.New(cfg.Network.Net())
	if err != nil {
		return networkErr(err)
	}
	tr.CloseIdleConnections()
	return nil
}

func runCheck(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(string(vocab.CmdCheckConfig), flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o config.Overrides
	configFlag(fs, &o)
	nameFlag(fs, &o)
	if err := fs.Parse(args); err != nil {
		return exitConfig
	}
	cfg, err := config.Load(o, getenv)
	if err != nil {
		fail(stderr, err)
		return exitConfig
	}
	for _, w := range cfg.Warnings() {
		fmt.Fprintln(stderr, "warning:", w)
	}
	b, err := cfg.Effective()
	if err != nil {
		fail(stderr, err)
		return exitConfig
	}
	fmt.Fprintln(stdout, string(b))
	return exitOK
}

// hostName is the machine name shown by the status endpoint; "" when unknown.
func hostName() string {
	h, err := os.Hostname()
	if err != nil {
		return ""
	}
	return h
}

// ailterAnswers reports whether an ailter status endpoint is already
// listening on addr (a loopback host:port).
func ailterAnswers(addr string) bool {
	if _, port, err := net.SplitHostPort(addr); err != nil || port == "0" {
		return false
	}
	c := &http.Client{Timeout: time.Second}
	resp, err := c.Get("http://" + addr + wire.HealthPath)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	return resp.StatusCode == http.StatusOK && strings.Contains(string(b), wire.HealthBody)
}
