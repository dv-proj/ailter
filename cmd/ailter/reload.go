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
	addr, code := statusAddrFlag(fs, &o, args, stderr, getenv)
	if code != exitOK {
		return code
	}
	res, err := (&tray.Client{Base: tray.NormalizeAddr(addr)}).Reload(context.Background())
	var refused *tray.ReloadError
	switch {
	case errors.As(err, &refused):
		failf(stderr, "reload refused, the running config stays: %v", err)
		return exitConfig
	case err != nil:
		failf(stderr, "no answer from %s at %s: %v", vocab.ProductName, addr, err)
		return exitRuntime
	}
	printReload(stdout, res)
	return exitOK
}

// statusAddrFlag registers -status, parses args and returns the status port
// to talk to: the flag, else status_listen of the config. The code is exitOK or
// the exit code to return (2: bad flags or config, status port off).
func statusAddrFlag(fs *flag.FlagSet, o *config.Overrides, args []string, stderr io.Writer, getenv func(string) string) (string, int) {
	addr := fs.String(string(vocab.FlagStatus), "", "status port of the running "+vocab.ProductName+", host:port or URL (default: status_listen of the config)")
	if err := fs.Parse(args); err != nil {
		return "", exitConfig
	}
	if *addr != "" {
		return *addr, exitOK
	}
	cfgs, err := config.LoadAll(*o, getenv)
	if err != nil {
		fail(stderr, err)
		return "", exitConfig
	}
	if cfgs[0].StatusListen == config.StatusOff {
		failf(stderr, "the status port is off, so there is no way to reach a running %s: set status_listen in the config (and restart %[1]s once), or pass %s", vocab.ProductName, vocab.FlagStatus.Arg())
		return "", exitConfig
	}
	return cfgs[0].StatusListen, exitOK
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
