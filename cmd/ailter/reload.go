package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

// runReload is "ailter reload": it asks the running ailter, through its status
// port, to read the config file again. Exit 0: applied (settings that need a
// restart are listed); 2: the new config was refused (the old one stays) or
// the status port is off; 1: no answer.
func runReload(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(string(vocab.CmdReload), flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o config.Overrides
	configFlag(fs, &o)
	addr := fs.String(string(vocab.FlagStatus), "", "status port of the running ailter, host:port or URL (default: status_listen of the config)")
	if err := fs.Parse(args); err != nil {
		return exitConfig
	}
	if *addr == "" {
		cfgs, err := config.LoadAll(o, getenv)
		if err != nil {
			fail(stderr, err)
			return exitConfig
		}
		if *addr = cfgs[0].StatusListen; *addr == config.StatusOff {
			failf(stderr, "the status port is off, so there is no way to reach a running ailter: set status_listen in the config (and restart ailter once), or pass %s", vocab.FlagStatus.Arg())
			return exitConfig
		}
	}
	res, err := (&tray.Client{Base: tray.NormalizeAddr(*addr)}).Reload(context.Background())
	var refused *tray.ReloadError
	switch {
	case errors.As(err, &refused):
		failf(stderr, "reload refused, the running config stays: %v", err)
		return exitConfig
	case err != nil:
		failf(stderr, "no answer from ailter at %s: %v", *addr, err)
		return exitRuntime
	}
	printReload(stdout, res)
	return exitOK
}

// printReload writes the result of a reload for people.
func printReload(w io.Writer, res *wire.Reload) {
	if len(res.Applied) == 0 {
		fmt.Fprintln(w, "reloaded: no running config was changed")
	} else {
		fmt.Fprintln(w, "reloaded:", strings.Join(res.Applied, ", "))
	}
	if len(res.RestartNeeded) == 0 {
		return
	}
	fmt.Fprintln(w, "restart needed to apply:")
	for _, e := range res.RestartNeeded {
		fmt.Fprintln(w, " ", e)
	}
}
