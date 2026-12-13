// Command ailter-tray shows a system tray icon with the state of the ailter
// proxy: running or stopped, its upstreams and counters.
//
// On Windows build it as a GUI program, so that it has no console window:
//
//	go build -ldflags "-H windowsgui" ./cmd/ailter-tray
//
// A GUI program has no stderr; pass -debug-log <file> to get diagnostics.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/vocab"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// failf prints a formatted error line of the tray program.
func failf(stderr io.Writer, format string, args ...any) {
	fmt.Fprintf(stderr, string(vocab.Tray)+": "+format+"\n", args...)
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := tray.ParseOptions(args, realEnv(), stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		failf(stderr, "%v", err)
		return 2
	}
	if opts.Version {
		fmt.Fprintln(stdout, vocab.Tray, version)
		return 0
	}

	logOut := stderr
	if opts.DebugLog != "" {
		f, err := os.OpenFile(opts.DebugLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			failf(stderr, "debug log: %v", err)
			return 1
		}
		defer f.Close()
		logOut = f
	} else if platform.Current() == platform.GOOSWindows {
		logOut = io.Discard
	}
	log.SetFlags(log.LstdFlags)
	log.SetOutput(&tray.LogFilter{W: logOut})
	log.SetPrefix(string(vocab.Tray) + ": ")

	if hl, why := tray.Headless(platform.Current(), os.Getenv, os.ReadFile); hl {
		failf(stderr, "no graphical session, nothing to do")
		if opts.DebugLog != "" {
			log.Printf("headless: %s", why)
		}
		return 0
	}

	lock, err := tray.AcquireLock(os.Getenv("XDG_RUNTIME_DIR"))
	if errors.Is(err, tray.ErrAlreadyRunning) {
		log.Print("another instance is running, exiting")
		return 0
	}
	if err != nil {
		// Not fatal: better two trays than none.
		log.Printf("single-instance lock: %v", err)
	}
	defer lock.Release()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	log.Printf("starting: status=%s config=%q log=%q ailter=%q", opts.Status, opts.Config, opts.Log, opts.Ailter)
	runUI(ctx, opts)
	return 0
}

func realEnv() tray.Env {
	home, _ := os.UserHomeDir()
	exe, _ := os.Executable()
	return tray.Env{
		GOOS:     platform.Current(),
		Getenv:   os.Getenv,
		Home:     home,
		Exe:      exe,
		Exists:   fileExists,
		LookPath: exec.LookPath,
		LogFromConfig: func(path string) (string, error) {
			all, err := config.LoadAll(config.Overrides{Config: path}, os.Getenv)
			if err != nil {
				return "", err
			}
			if len(all) == 0 || all[0].Log.Path == "" {
				return "", errors.New("no log.path")
			}
			return all[0].Log.Path, nil
		},
		StatusFromConfig: func(path string) (string, error) {
			all, err := config.LoadAll(config.Overrides{Config: path}, os.Getenv)
			if err != nil {
				return "", err
			}
			if len(all) == 0 {
				return "", errors.New("no config")
			}
			return all[0].StatusListen, nil
		},
	}
}

// fileExists has a twin, taskSet.fileExists in cmd/ailter: the two binaries
// share no package, and one is not worth creating for a 4-line helper.
func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
