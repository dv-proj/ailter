//go:build !windows

package tray

import "testing"

func TestStartCommandSetsid(t *testing.T) {
	if !StartCommand("ailter", "").SysProcAttr.Setsid {
		t.Fatal("want Setsid")
	}
	if OpenCommand("linux", "/x").SysProcAttr != nil {
		t.Fatal("open needs no special attributes")
	}
}
