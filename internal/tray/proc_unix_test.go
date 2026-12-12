//go:build !windows

package tray_test

import (
	"testing"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
)

func TestStartCommandSetsid(t *testing.T) {
	if !tray.StartCommand("ailter", "").SysProcAttr.Setsid {
		t.Fatal("want Setsid")
	}
	if tray.OpenCommand(platform.GOOSLinux, "/x").SysProcAttr != nil {
		t.Fatal("open needs no special attributes")
	}
}
