package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/dv-proj/ailter/internal/config"
)

// runInit implements "ailter init": it creates the starter config (see
// config.StarterJSON) when the file is missing and never edits an existing
// one. It works on every OS; install.sh uses it, and "ailter install" on
// Windows does the same through ensureFiles.
func runInit(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var cfg, logPath string
	var statusPort int
	fs.StringVar(&cfg, "config", "", "config file to create (default: the per-user config path)")
	fs.StringVar(&logPath, "log", "", "log file to write into log.path (default: no log.path)")
	fs.IntVar(&statusPort, "status-port", 0, "switch the status port on: write status_listen 127.0.0.1:PORT")
	if err := fs.Parse(args); err != nil {
		return exitConfig
	}
	if statusPort < 0 || statusPort > 65535 {
		fmt.Fprintf(stderr, "ailter: -status-port %d: must be 1..65535\n", statusPort)
		return exitConfig
	}
	if cfg == "" {
		if cfg = config.DefaultPath(getenv); cfg == "" {
			fmt.Fprintln(stderr, "ailter: cannot determine the per-user config path; pass -config")
			return exitConfig
		}
	}
	if _, err := ensureFiles(cfg, logPath, statusPort, stdout); err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitRuntime
	}
	return exitOK
}
