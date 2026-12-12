package vocab

// Keys of the structured log fields (log/slog). They are plain string
// constants, not a named type: slog takes a key only when it is a string, and
// shows any other type as !BADKEY. The linter sloglint (no-raw-keys,
// key-naming-case snake) keeps call sites on these constants.
const (
	LogAddr          = "addr"
	LogApplied       = "applied"
	LogBind          = "bind"
	LogBlocked       = "blocked"
	LogBytes         = "bytes"
	LogConfig        = "config"
	LogDialTimeoutMS = "dial_timeout_ms"
	LogEntities      = "entities"
	LogEntity        = "entity"
	LogErr           = "err"
	LogFindings      = "findings"
	LogLen           = "len"
	LogListen        = "listen"
	LogMethod        = "method"
	LogMode          = "mode"
	LogOutcome       = "outcome"
	LogPath          = "path"
	LogProxy         = "proxy"
	LogReason        = "reason"
	LogReq           = "req"
	LogRestartNeeded = "restart_needed"
	LogScanMS        = "scan_ms"
	LogStatus        = "status"
	LogType          = "type"
	LogUpstream      = "upstream"
	LogWouldBlock    = "would_block"
)
