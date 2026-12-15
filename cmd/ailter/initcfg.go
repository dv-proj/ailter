package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/vocab"
)

// runInit implements "ailter init": it creates the starter config (see
// config.StarterJSON) when the file is missing and never edits an existing
// one unless -replace-config is given: then the old file is renamed with a
// date suffix first. It works on every OS; install.sh uses it, and "ailter install" on
// Windows does the same through ensureFiles.
func runInit(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(string(vocab.CmdInit), flag.ContinueOnError)
	fs.SetOutput(stderr)
	var cfg, logPath string
	var statusPort int
	var replace bool
	fs.StringVar(&cfg, string(vocab.FlagConfig), "", "config file to create (default: the per-user config path)")
	fs.StringVar(&logPath, string(vocab.FlagLog), "", "log file named in the commented \"log\" example, and its directory as audit.path in the audit example (default: the per-user log directory)")
	fs.IntVar(&statusPort, string(vocab.FlagStatusPort), 0, "switch the status port on (tray icon, reload, stop): write status_listen 127.0.0.1:PORT")
	fs.BoolVar(&replace, string(vocab.FlagReplaceConfig), false, "if the config exists, rename it with a date suffix (config.YYYYMMDD-HHMMSS.jsonc) and write the starter config")
	if err := fs.Parse(args); err != nil {
		return exitConfig
	}
	if !validStatusPort(stderr, statusPort) {
		return exitConfig
	}
	if cfg == "" {
		if cfg = config.DefaultPath(getenv); cfg == "" {
			failf(stderr, "cannot determine the per-user config path; pass %s", vocab.FlagConfig.Arg())
			return exitConfig
		}
	}
	if _, err := ensureFiles(cfg, logPath, statusPort, replace, stdout); err != nil {
		fail(stderr, err)
		return exitRuntime
	}
	return exitOK
}

// bareRun reports whether ailter was started without any parameters: no
// arguments, or only the serve command.
func bareRun(args []string) bool {
	return len(args) == 0 || (len(args) == 1 && args[0] == string(vocab.CmdServe))
}

// createFirstRunConfig writes the starter config for a bare run when the
// per-user file is missing, so the first "ailter" already serves every
// provider. An explicit path (AILTER_CONFIG) is never created. A failure
// (read-only home, container) is only a warning: serve goes on without a file.
func createFirstRunConfig(stderr io.Writer, getenv func(string) string) {
	if getenv(string(vocab.EnvConfig)) != "" {
		return
	}
	cfg := config.DefaultPath(getenv)
	if cfg == "" {
		return
	}
	if _, err := os.Stat(cfg); err == nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(cfg), 0o755); err != nil {
		failf(stderr, "warning: cannot create the starter config %s: %v", cfg, err)
		return
	}
	f, err := os.OpenFile(cfg, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if !errors.Is(err, os.ErrExist) {
			failf(stderr, "warning: cannot create the starter config %s: %v", cfg, err)
		}
		return
	}
	_, werr := f.Write(config.StarterJSON("", 0))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		failf(stderr, "warning: cannot write the starter config %s: %v", cfg, werr)
		_ = os.Remove(cfg)
		return
	}
	fmt.Fprintf(stderr, string(vocab.Ailter)+": created the starter config %s\n", cfg)
}
