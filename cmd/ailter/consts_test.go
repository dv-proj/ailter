package main

// Literals repeated across the tests of this package.
const (
	cfgFileName       = "config.jsonc"
	cfgJSONName       = "c.json"
	logFileName       = "ailter.log"
	auditFileName     = "audit.jsonl"
	appName           = "ailter"
	missingName       = "missing"
	bogusName         = "bogus"
	keyListen         = "listen"
	flagConfig        = "-config"
	flagReplaceConfig = "-replace-config"
	flagHideConsole   = "-hide-console"
	flagCheck         = "-check"
	flagExplain       = "-explain"
	flagName          = "-name"
	flagStatusListen  = "-status-listen"
	flagStatus        = "-status"
	cmdCheckConfig    = "check-config"
	cmdInstall        = "install"
	fmtCodeOut        = "code %d: %s"
	fmtExitOut        = "exit %d: %s"
	fmtGot            = "got %s"
	fmtCalls          = "calls %v"
	fmtPlusV          = "%+v"
	mailRaw           = "mail a@b.com"
	mailMasked        = "mail [EMAIL_1]"
	httpScheme        = "http://"
	mimeJSON          = "application/json"
	startedMsg        = "ailter started"
	addrEphemeral     = "127.0.0.1:0"
)

const (
	flagLog         = "-log"
	flagNow         = "-now"
	xLogName        = "x.log"
	cmdUninstall    = "uninstall"
	cmdServe        = "serve"
	cmdScan         = "scan"
	cmdReload       = "reload"
	keyStatusListen = "status_listen"
	cfgDryRun       = `{"x":{"mode":"dry_run"}}`
	cfgTokenBlock   = `{"a":{"modules":{"token":"block"}}}`
	cfgEmptyA       = `{"a":{}}`
	bodyMailIvan    = `{"m":"mail ivan@example.com"}`
	fmtServeEarly   = "serveAll exited early: %d %s"
	fmtLog          = "log:\n%s"
	msgNotReady     = "not ready"
	netTCP          = "tcp"
)
