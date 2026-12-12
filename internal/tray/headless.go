package tray

import (
	"strings"

	"github.com/dv-proj/ailter/internal/platform"
)

// Headless reports whether there is no graphical session to show a tray icon
// in, and why. Only Linux is checked: it needs DISPLAY or WAYLAND_DISPLAY and
// must not be WSL. getenv and readFile are injected for tests.
func Headless(goos platform.GOOS, getenv func(string) string, readFile func(string) ([]byte, error)) (bool, string) {
	if goos != platform.GOOSLinux {
		return false, ""
	}
	for _, f := range []string{"/proc/sys/kernel/osrelease", "/proc/version"} {
		if b, err := readFile(f); err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft") {
			return true, "WSL"
		}
	}
	if getenv("DISPLAY") == "" && getenv("WAYLAND_DISPLAY") == "" {
		return true, "no DISPLAY or WAYLAND_DISPLAY"
	}
	return false, ""
}
