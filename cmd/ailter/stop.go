package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/vocab"
)

// runStop is "ailter stop": it asks the running ailter, through its status
// port, to shut down. Exit 0: it accepted and is stopping; 2: it refused
// (status_shutdown is false), the status port is off or the local config is
// bad; 1: no answer.
func runStop(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(string(vocab.CmdStop), flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o config.Overrides
	configFlag(fs, &o)
	addr, code := statusAddrFlag(fs, &o, args, stderr, getenv)
	if code != exitOK {
		return code
	}
	err := (&tray.Client{Base: tray.NormalizeAddr(addr)}).Shutdown(context.Background())
	var refused *tray.ShutdownError
	switch {
	case errors.As(err, &refused):
		failf(stderr, "stop refused, %s keeps running: %v", vocab.ProductName, err)
		return exitConfig
	case err != nil:
		failf(stderr, "no answer from %s at %s: %v", vocab.ProductName, addr, err)
		return exitRuntime
	}
	fmt.Fprintf(stdout, "%s is stopping\n", vocab.ProductName)
	return exitOK
}
