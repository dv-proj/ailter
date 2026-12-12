// Package platform names the operating systems ailter knows about. It is a
// leaf package: the OS name is converted from runtime.GOOS once, here, and
// everything else takes the typed value.
package platform

import "runtime"

// GOOS is a runtime.GOOS value.
type GOOS string

// The operating systems with their own behavior (paths, icons, open command).
const (
	GOOSWindows GOOS = "windows"
	GOOSLinux   GOOS = "linux"
	GOOSDarwin  GOOS = "darwin"
)

// Current is the OS the program runs on.
func Current() GOOS { return GOOS(runtime.GOOS) }
