package tray_test

import (
	"reflect"
	"testing"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
)

func TestOpenArgs(t *testing.T) {
	for goos, want := range map[platform.GOOS][]string{
		platform.GOOSWindows: {"rundll32", "url.dll,FileProtocolHandler", winLogPath},
		platform.GOOSLinux:   {"xdg-open", winLogPath},
		platform.GOOSDarwin:  {"open", winLogPath},
	} {
		name, args := tray.OpenArgs(goos, winLogPath)
		if got := append([]string{name}, args...); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

func TestStartArgs(t *testing.T) {
	if got := tray.StartArgs(cfgPath); !reflect.DeepEqual(got, []string{cmdServe, flagConfig, cfgPath}) {
		t.Fatalf("%q", got)
	}
	if got := tray.StartArgs(""); !reflect.DeepEqual(got, []string{cmdServe}) {
		t.Fatalf("%q", got)
	}
}

func TestStartCommand(t *testing.T) {
	cmd := tray.StartCommand(ailterBin, cfgPath)
	if cmd.Path != ailterBin || !reflect.DeepEqual(cmd.Args, []string{ailterBin, cmdServe, flagConfig, cfgPath}) {
		t.Fatalf("%q %q", cmd.Path, cmd.Args)
	}
	if cmd.SysProcAttr == nil {
		t.Fatal("not detached")
	}
	if cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil {
		t.Fatal("stdio must not be inherited")
	}
}
