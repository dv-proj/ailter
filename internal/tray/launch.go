package tray

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/vocab"
)

// LaunchdLabel is the launchd label of the background service. It is written
// by scripts/install.sh (checked by a test), the Go code only addresses it.
const LaunchdLabel = "io.github.dv-proj.ailter"

// StepKind tells how a step of a launch plan runs.
type StepKind int

const (
	// StepService is a command of the service manager: it is run to the end
	// and a nonzero exit (no such unit or task) means "no service here".
	StepService StepKind = iota
	// StepDirect starts the ailter binary detached and does not wait for it.
	StepDirect
)

// ServiceTimeout bounds one service manager command.
const ServiceTimeout = 10 * time.Second

// Step is one command of a launch plan.
type Step struct {
	Kind StepKind
	Name string
	Args []string
}

// String is the command line of the step, for logs and error texts.
func (s Step) String() string { return strings.Join(append([]string{s.Name}, s.Args...), " ") }

// LaunchPlan lists, in order, what the tray tries to start AIlter: the
// background service first (so that the service manager keeps owning the
// process), then the binary itself. uid is the numeric user id (macOS only);
// ailter may be empty when the binary is unknown, then only the service is tried.
func LaunchPlan(goos platform.GOOS, uid int, ailter, config string) []Step {
	var plan []Step
	switch goos {
	case platform.GOOSLinux:
		plan = append(plan, Step{Kind: StepService, Name: "systemctl", Args: []string{"--user", "start", string(vocab.Ailter)}})
	case platform.GOOSWindows:
		plan = append(plan, Step{Kind: StepService, Name: "schtasks", Args: []string{"/Run", "/TN", string(vocab.Ailter)}})
	case platform.GOOSDarwin:
		plan = append(plan, Step{Kind: StepService, Name: "launchctl", Args: []string{"kickstart", "gui/" + strconv.Itoa(uid) + "/" + LaunchdLabel}})
	}
	if ailter != "" {
		plan = append(plan, Step{Kind: StepDirect, Name: ailter, Args: StartArgs(config)})
	}
	return plan
}

// Command builds the process of the step, not started. A direct step is
// detached: no console window on Windows, a new session elsewhere, no
// inherited stdio, so quitting the tray never stops it. A service step only
// hides its console window on Windows.
func (s Step) Command(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, s.Name, s.Args...)
	if s.Kind == StepDirect {
		detach(cmd)
	} else {
		hideWindow(cmd)
	}
	return cmd
}

// Runner runs the steps of a plan; the real one is ExecRunner, tests use a fake.
type Runner interface {
	Run(ctx context.Context, s Step) error
}

// ExecRunner runs steps as real processes.
type ExecRunner struct{}

// Run runs a service step to the end (bounded by ServiceTimeout) and starts a
// direct step without waiting.
func (ExecRunner) Run(ctx context.Context, s Step) error {
	if s.Kind == StepDirect {
		// Not bound to ctx: the process must outlive the tray.
		return Launch(s.Command(context.Background()))
	}
	ctx, cancel := context.WithTimeout(ctx, ServiceTimeout)
	defer cancel()
	out, err := s.Command(ctx).CombinedOutput()
	if err != nil {
		if msg := strings.Join(strings.Fields(string(out)), " "); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}

// RunPlan tries the steps in order and stops at the first that succeeds,
// returning it. When all fail the error joins their errors; an empty plan is
// an error too.
func RunPlan(ctx context.Context, r Runner, plan []Step) (Step, error) {
	if len(plan) == 0 {
		return Step{}, errors.New("no way to start " + vocab.ProductName + " here")
	}
	var errs []error
	for _, s := range plan {
		err := r.Run(ctx, s)
		if err == nil {
			return s, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", s.Name, err))
	}
	return Step{}, errors.Join(errs...)
}
