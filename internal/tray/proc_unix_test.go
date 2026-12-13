//go:build !windows

package tray_test

import (
	"context"
	"testing"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
)

func TestStepCommandSetsid(t *testing.T) {
	if !direct.Command(context.Background()).SysProcAttr.Setsid {
		t.Fatal("want Setsid")
	}
	if svc := serviceStep.Command(context.Background()); svc.SysProcAttr != nil {
		t.Fatal("a service command needs no special attributes")
	}
	if tray.OpenCommand(platform.GOOSLinux, "/x").SysProcAttr != nil {
		t.Fatal("open needs no special attributes")
	}
}
