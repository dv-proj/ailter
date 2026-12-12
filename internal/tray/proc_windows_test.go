//go:build windows

package tray_test

import (
	"testing"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
)

func TestStartCommandHidden(t *testing.T) {
	a := tray.StartCommand(`C:\ailter.exe`, `C:\c.json`).SysProcAttr
	if a == nil || !a.HideWindow {
		t.Fatalf("want HideWindow: %+v", a)
	}
	const want = 0x08000000 | 0x00000008 | 0x00000200 // NO_WINDOW | DETACHED | NEW_PROCESS_GROUP
	if a.CreationFlags != want {
		t.Fatalf("flags %#x, want %#x", a.CreationFlags, want)
	}
	o := tray.OpenCommand(platform.GOOSWindows, `C:\x.log`).SysProcAttr
	if o == nil || !o.HideWindow || o.CreationFlags != 0x08000000 {
		t.Fatalf("open: %+v", o)
	}
}
