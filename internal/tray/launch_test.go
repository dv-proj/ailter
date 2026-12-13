package tray_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

// direct is the step that starts the binary itself.
var direct = tray.Step{Kind: tray.StepDirect, Name: ailterBin, Args: []string{cmdServe, flagConfig, cfgPath}}

// serviceStep is a step of the service manager.
var serviceStep = tray.LaunchPlan(platform.GOOSLinux, 0, "", "")[0]

func TestLaunchPlan(t *testing.T) {
	const uid = 501
	for goos, service := range map[platform.GOOS]tray.Step{
		platform.GOOSLinux:   {Name: "systemctl", Args: []string{"--user", "start", string(vocab.Ailter)}},
		platform.GOOSWindows: {Name: "schtasks", Args: []string{"/Run", "/TN", string(vocab.Ailter)}},
		platform.GOOSDarwin:  {Name: "launchctl", Args: []string{"kickstart", "gui/501/" + tray.LaunchdLabel}},
	} {
		service.Kind = tray.StepService
		if got, want := tray.LaunchPlan(goos, uid, ailterBin, cfgPath), []tray.Step{service, direct}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", goos, got, want)
		}
		if got := tray.LaunchPlan(goos, uid, "", cfgPath); !reflect.DeepEqual(got, []tray.Step{service}) {
			t.Errorf("%s without binary: %+v", goos, got)
		}
	}
	if got := tray.LaunchPlan("plan9", uid, ailterBin, ""); len(got) != 1 || got[0].Kind != tray.StepDirect || !reflect.DeepEqual(got[0].Args, []string{cmdServe}) {
		t.Errorf("unknown OS: %+v", got)
	}
	if got := tray.LaunchPlan("plan9", uid, "", ""); len(got) != 0 {
		t.Errorf("nothing to run: %+v", got)
	}
}

// fakeRunner records the steps and fails those for which fail says so.
type fakeRunner struct {
	ran  []tray.Step
	fail func(tray.Step) error
}

func (f *fakeRunner) Run(_ context.Context, s tray.Step) error {
	f.ran = append(f.ran, s)
	if f.fail == nil {
		return nil
	}
	return f.fail(s)
}

func TestRunPlan(t *testing.T) {
	plan := tray.LaunchPlan(platform.GOOSLinux, 0, ailterBin, cfgPath)
	errUnit := errors.New("unit not found")

	r := &fakeRunner{}
	if got, err := tray.RunPlan(context.Background(), r, plan); err != nil || got.Kind != tray.StepService || len(r.ran) != 1 {
		t.Errorf("service works: %+v %v ran %d", got, err, len(r.ran))
	}

	r = &fakeRunner{fail: func(s tray.Step) error {
		if s.Kind == tray.StepService {
			return errUnit
		}
		return nil
	}}
	if got, err := tray.RunPlan(context.Background(), r, plan); err != nil || !reflect.DeepEqual(got, direct) || len(r.ran) != 2 {
		t.Errorf("fallback: %+v %v ran %d", got, err, len(r.ran))
	}

	r = &fakeRunner{fail: func(tray.Step) error { return errUnit }}
	_, err := tray.RunPlan(context.Background(), r, plan)
	if !errors.Is(err, errUnit) || len(r.ran) != 2 || !strings.Contains(err.Error(), "systemctl") || !strings.Contains(err.Error(), ailterBin) {
		t.Errorf("all fail: %v ran %d", err, len(r.ran))
	}

	if _, err := tray.RunPlan(context.Background(), &fakeRunner{}, nil); err == nil {
		t.Error("empty plan: " + msgWantError)
	}
}

func TestStepCommand(t *testing.T) {
	cmd := direct.Command(context.Background())
	if cmd.Path != ailterBin || !reflect.DeepEqual(cmd.Args, append([]string{ailterBin}, direct.Args...)) {
		t.Fatalf("%q %q", cmd.Path, cmd.Args)
	}
	if cmd.SysProcAttr == nil {
		t.Fatal("not detached")
	}
	if cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil {
		t.Fatal("stdio must not be inherited")
	}
	svc := tray.LaunchPlan(platform.GOOSWindows, 0, "", "")[0]
	if got := svc.String(); got != "schtasks /Run /TN ailter" {
		t.Errorf("String() = %q", got)
	}
}

// The launchd label is written by the install and removed by the uninstall
// script; the Go code must address the same one.
func TestLaunchdLabelMatchesScripts(t *testing.T) {
	for _, f := range []string{"install.sh", "uninstall.sh"} {
		b, err := os.ReadFile("../../scripts/" + f)
		if err != nil {
			t.Fatal(err)
		}
		// Line by line: a Windows checkout may turn the line ends into CRLF.
		found := slices.ContainsFunc(strings.Split(string(b), "\n"), func(l string) bool {
			return strings.TrimSpace(l) == "LABEL="+tray.LaunchdLabel
		})
		if !found {
			t.Errorf("%s: no LABEL=%s", f, tray.LaunchdLabel)
		}
	}
}

func TestBuildMenuStop(t *testing.T) {
	for name, tc := range map[string]struct {
		s    tray.State
		want bool
	}{
		"running, allowed":  {tray.State{Running: true, Status: &wire.Status{ShutdownAllowed: true}}, true},
		"running, refused":  {tray.State{Running: true, Status: &wire.Status{}}, false},
		"stopped":           {tray.State{}, false},
		"status port off":   {tray.State{Off: true, Status: &wire.Status{ShutdownAllowed: true}}, false},
		"running, no body":  {tray.State{Running: true}, false},
		"stopped, old body": {tray.State{Status: &wire.Status{ShutdownAllowed: true}}, false},
	} {
		if got := tray.BuildMenu(tc.s, true).ShowStop; got != tc.want {
			t.Errorf("%s: ShowStop %v, want %v", name, got, tc.want)
		}
	}
	if tray.BuildMenu(tray.State{Running: true, Status: &wire.Status{ShutdownAllowed: true}}, true).ShowLaunch {
		t.Error("launch shown while running")
	}
}

func TestStopNote(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"ok":        {nil, "stop requested"},
		"forbidden": {&tray.ShutdownError{Code: 403, Msg: "403 Forbidden"}, "stop is disabled in the config (status_shutdown)"},
		"refused":   {&tray.ShutdownError{Code: 400, Msg: "bad\nrequest"}, "stop failed: bad request"},
		"no answer": {errors.New("dial"), "stop failed: no answer from " + vocab.ProductName},
	} {
		if got := tray.StopNote(tc.err); got != tc.want {
			t.Errorf(fmtGotWant, name, got, tc.want)
		}
	}
}

func TestLaunchNote(t *testing.T) {
	if got := tray.LaunchNote(nil); got != "" {
		t.Errorf("%q", got)
	}
	got := tray.LaunchNote(errors.New("systemctl: exit status 5\nailter: " + strings.Repeat("x", 300)))
	if !strings.HasPrefix(got, "launch failed: systemctl: exit status 5 ailter: ") || len([]rune(got)) > len("launch failed: ")+tray.MaxNoteLen || !strings.HasSuffix(got, ellipsis) {
		t.Errorf("%q", got)
	}
}
