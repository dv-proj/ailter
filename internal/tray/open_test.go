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
			t.Errorf(fmtGotWant, goos, got, want)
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
