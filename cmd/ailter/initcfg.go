package main

import (
	"flag"
	"io"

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
	fs.StringVar(&logPath, string(vocab.FlagLog), "", "log file to write into log.path (default: no log.path)")
	fs.IntVar(&statusPort, string(vocab.FlagStatusPort), 0, "switch the status port on: write status_listen 127.0.0.1:PORT")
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
