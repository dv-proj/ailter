package tray_test

import (
	"errors"
	"testing"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
)

func TestHeadless(t *testing.T) {
	files := func(m map[string]string) func(string) ([]byte, error) {
		return func(p string) ([]byte, error) {
			if s, ok := m[p]; ok {
				return []byte(s), nil
			}
			return nil, errors.New("absent")
		}
	}
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	native := files(map[string]string{"/proc/version": "Linux version 6.1 (gcc)"})
	for _, c := range []struct {
		name string
		goos platform.GOOS
		env  map[string]string
		rf   func(string) ([]byte, error)
		want bool
	}{
		{"x11", platform.GOOSLinux, map[string]string{"DISPLAY": ":0"}, native, false},
		{"wayland", platform.GOOSLinux, map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, native, false},
		{"no display", platform.GOOSLinux, nil, native, true},
		{"wsl osrelease", platform.GOOSLinux, map[string]string{"DISPLAY": ":0"}, files(map[string]string{"/proc/sys/kernel/osrelease": "6.6.1-microsoft-standard-WSL2"}), true},
		{"wsl version", platform.GOOSLinux, map[string]string{"WAYLAND_DISPLAY": "w"}, files(map[string]string{"/proc/version": "Linux version 5 Microsoft"}), true},
		{"windows", platform.GOOSWindows, nil, native, false},
		{"darwin", "darwin", nil, native, false},
	} {
		got, why := tray.Headless(c.goos, env(c.env), c.rf)
		if got != c.want || (got && why == "") {
			t.Errorf("%s: got %v %q, want %v", c.name, got, why, c.want)
		}
	}
}
