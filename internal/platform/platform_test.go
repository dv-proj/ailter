package platform_test

import (
	"runtime"
	"testing"

	"github.com/dv-proj/ailter/internal/platform"
)

func TestCurrent(t *testing.T) {
	if string(platform.Current()) != runtime.GOOS {
		t.Errorf("Current() = %q, want %q", platform.Current(), runtime.GOOS)
	}
}

func TestConstantsMatchRuntimeNames(t *testing.T) {
	for goos, want := range map[platform.GOOS]string{platform.GOOSWindows: "windows", platform.GOOSLinux: "linux", platform.GOOSDarwin: "darwin"} {
		if string(goos) != want {
			t.Errorf("%q, want %q", goos, want)
		}
	}
}
