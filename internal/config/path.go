package config

import (
	"os"
	"path"
	"runtime"
	"strings"
)

// DefaultPath is the per-user config file: %APPDATA%\ailter\config.json on
// Windows, $XDG_CONFIG_HOME/ailter/config.json (else ~/.config/ailter/config.json)
// elsewhere. It returns "" when the directory cannot be determined. The file
// itself may not exist.
func DefaultPath(getenv func(string) string) string {
	return DefaultPathFor(runtime.GOOS, getenv, getenv("HOME")) // via getenv: tests stay off the real home
}

// DefaultPathFor is DefaultPath for an explicit OS and home directory.
func DefaultPathFor(goos string, getenv func(string) string, home string) string {
	if goos == "windows" {
		if ad := getenv("APPDATA"); ad != "" {
			return strings.TrimRight(ad, `\/`) + `\ailter\config.json` // not filepath.Join: stays right when built for another host
		}
		return ""
	}
	// slash-separated on purpose: this branch is for Unix-like systems, and path
	// (unlike filepath) gives the same answer when the code is built for Windows
	if x := getenv("XDG_CONFIG_HOME"); strings.HasPrefix(x, "/") {
		return path.Join(x, "ailter", "config.json")
	}
	if home == "" {
		return ""
	}
	return path.Join(home, ".config", "ailter", "config.json")
}

// ResolvePath picks the config file: the explicit path (flag), then
// AILTER_CONFIG, then the per-user file when it exists. "" means no file.
func ResolvePath(explicit string, getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if explicit != "" {
		return explicit
	}
	if p := getenv("AILTER_CONFIG"); p != "" {
		return p
	}
	if def := DefaultPath(getenv); def != "" {
		if st, err := os.Stat(def); err == nil && st.Mode().IsRegular() {
			return def
		}
	}
	return ""
}
