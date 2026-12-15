package config

import (
	"os"
	"path"
	"strings"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/vocab"
)

// appDir is the per-user directory name of the config and the logs on Unix-like systems.
const appDir = "ailter"

// DefaultPath is the per-user config file: %APPDATA%\ailter\config.jsonc on
// Windows, $XDG_CONFIG_HOME/ailter/config.jsonc (else ~/.config/ailter/config.jsonc)
// elsewhere. It returns "" when the directory cannot be determined. The file
// itself may not exist.
func DefaultPath(getenv func(string) string) string {
	return DefaultPathFor(platform.Current(), getenv, getenv("HOME")) // via getenv: tests stay off the real home
}

// DefaultPathFor is DefaultPath for an explicit OS and home directory.
func DefaultPathFor(goos platform.GOOS, getenv func(string) string, home string) string {
	if goos == platform.GOOSWindows {
		if ad := getenv("APPDATA"); ad != "" {
			return strings.TrimRight(ad, `\/`) + `\ailter\config.jsonc` // not filepath.Join: stays right when built for another host
		}
		return ""
	}
	// slash-separated on purpose: this branch is for Unix-like systems, and path
	// (unlike filepath) gives the same answer when the code is built for Windows
	if x := getenv("XDG_CONFIG_HOME"); strings.HasPrefix(x, "/") {
		return path.Join(x, appDir, "config.jsonc")
	}
	if home == "" {
		return ""
	}
	return path.Join(home, ".config", appDir, "config.jsonc")
}

// DefaultLogDir is where the installers keep the log: %LOCALAPPDATA%\ailter on
// Windows, ~/Library/Logs on macOS, $XDG_STATE_HOME/ailter (else
// ~/.local/state/ailter) elsewhere. It returns "" when the directory cannot be
// determined. The starter config uses it for the audit file example when it
// has no log path.
func DefaultLogDir(getenv func(string) string) string {
	return DefaultLogDirFor(platform.Current(), getenv, getenv("HOME"))
}

// DefaultLogDirFor is DefaultLogDir for an explicit OS and home directory.
func DefaultLogDirFor(goos platform.GOOS, getenv func(string) string, home string) string {
	switch {
	case goos == platform.GOOSWindows:
		if ad := getenv("LOCALAPPDATA"); ad != "" {
			return strings.TrimRight(ad, `\/`) + `\ailter`
		}
		return ""
	case home == "":
		return ""
	case goos == platform.GOOSDarwin:
		return path.Join(home, "Library", "Logs")
	}
	if x := getenv("XDG_STATE_HOME"); strings.HasPrefix(x, "/") {
		return path.Join(x, appDir)
	}
	return path.Join(home, ".local", "state", appDir)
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
	if p := getenv(string(vocab.EnvConfig)); p != "" {
		return p
	}
	if def := DefaultPath(getenv); def != "" {
		if st, err := os.Stat(def); err == nil && st.Mode().IsRegular() {
			return def
		}
	}
	return ""
}
