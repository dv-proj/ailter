// Package vocab is the vocabulary of the ailter command line: program and task
// names, subcommands, flag names, environment variables and the keys of the
// structured log. It is a leaf
// package so that the two binaries, the config loader, the Windows installer
// and the tray share one spelling: a renamed flag then breaks the build or a
// test instead of silently breaking the task that passes it.
package vocab

// Program is the name of an executable (without the .exe suffix).
type Program string

// The programs.
const (
	Ailter Program = "ailter"      // the proxy; also the name of its logon task
	Tray   Program = "ailter-tray" // the tray icon; also the name of its logon task
)

// ProductName is the official name of the product in user-visible text.
// The program, task, path and command names stay lowercase (see Program).
const ProductName = "AIlter"

// Command is a subcommand of ailter.
type Command string

// The subcommands. Serve is the default when none is given.
const (
	CmdServe       Command = "serve"
	CmdScan        Command = "scan"
	CmdCheckConfig Command = "check-config"
	CmdInit        Command = "init"
	CmdInstall     Command = "install"
	CmdUninstall   Command = "uninstall"
	CmdStatus      Command = "status"
	CmdReload      Command = "reload"
	CmdStop        Command = "stop"
	CmdVersion     Command = "version"
	CmdHelp        Command = "help"
)

// Flag is a command-line flag name without the leading dash.
type Flag string

// Flags of ailter (and, for FlagConfig, FlagLog and FlagVersion, of ailter-tray).
const (
	FlagConfig        Flag = "config"
	FlagName          Flag = "name"
	FlagListen        Flag = "listen"
	FlagStatusListen  Flag = "status-listen"
	FlagUpstream      Flag = "upstream"
	FlagMode          Flag = "mode"
	FlagLogLevel      Flag = "log-level"
	FlagCheck         Flag = "check"
	FlagExplain       Flag = "explain"
	FlagJSON          Flag = "json"
	FlagShow          Flag = "show"
	FlagLog           Flag = "log"
	FlagStatusPort    Flag = "status-port"
	FlagReplaceConfig Flag = "replace-config"
	FlagNow           Flag = "now"
	FlagTrayOnly      Flag = "tray-only"
	FlagHideConsole   Flag = "hide-console" // hidden: written by "ailter install" into the logon task
	FlagVersion       Flag = "version"
)

// Flags of ailter-tray (besides the shared ones above).
const (
	FlagStatus   Flag = "status"
	FlagInterval Flag = "interval"
	FlagAilter   Flag = "ailter"
	FlagStart    Flag = "start"
	FlagDebugLog Flag = "debug-log"
)

// Arg is the flag as written on the command line: "-config".
func (f Flag) Arg() string { return "-" + string(f) }

// Env is the name of an environment variable.
type Env string

// The environment variables.
const (
	EnvConfig       Env = "AILTER_CONFIG"
	EnvListen       Env = "AILTER_LISTEN"
	EnvStatusListen Env = "AILTER_STATUS_LISTEN"
	EnvUpstream     Env = "AILTER_UPSTREAM"
	EnvMode         Env = "AILTER_MODE"
	EnvLogLevel     Env = "AILTER_LOG_LEVEL"
	EnvStatusAddr   Env = "AILTER_STATUS_ADDR" // ailter-tray: where to poll
)

// Setting is a setting that a flag and an environment variable can override.
// It is the one table behind the flag registration, the environment lookup and
// the "(env X)" part of the usage text.
type Setting struct {
	Flag Flag
	Env  Env
}

// The overridable settings of ailter.
var (
	SettingConfig       = Setting{FlagConfig, EnvConfig}
	SettingListen       = Setting{FlagListen, EnvListen}
	SettingStatusListen = Setting{FlagStatusListen, EnvStatusListen}
	SettingUpstream     = Setting{FlagUpstream, EnvUpstream}
	SettingMode         = Setting{FlagMode, EnvMode}
	SettingLogLevel     = Setting{FlagLogLevel, EnvLogLevel}
)

// Usage is the flag description with the environment variable appended.
func (s Setting) Usage(text string) string {
	return text + " (env " + string(s.Env) + ")"
}
