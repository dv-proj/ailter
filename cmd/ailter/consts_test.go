package main

import "github.com/dv-proj/ailter/internal/vocab"

// Literals repeated across the tests of this package.
const (
	cfgFileName       = "config.jsonc"
	cfgJSONName       = "c.json"
	logFileName       = "ailter.log"
	auditDirName      = "audit"
	appName           = "ailter"
	missingName       = "missing"
	bogusName         = "bogus"
	keyListen         = "listen"
	flagConfig        = "-config"
	flagReplaceConfig = "-replace-config"
	flagHideConsole   = "-hide-console"
	flagCheck         = "-check"
	flagListen        = "-listen"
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
	fmtCodeQ          = "%d %q"
	fmtCodeOutErr     = "%d %q %q"
	mailRaw           = "mail a@b.com"
	mimeTextPlain     = "text/plain"
	mailMasked        = "mail [EMAIL_1]"
	httpScheme        = "http://"
	mimeJSON          = "application/json"
	startedMsg        = vocab.ProductName + " started"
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
	keyLogPath      = "log.path"
	cfgDryRun       = `{"x":{"mode":"dry_run"}}`
	cfgTokenBlock   = `{"a":{"modules":{"token":"block"}}}`
	cfgEmptyA       = `{"a":{}}`
	bodyMailIvan    = `{"m":"mail ivan@example.com"}`
	fmtServeEarly   = "serveAll exited early: %d %s"
	fmtLog          = "log:\n%s"
	msgNotReady     = "not ready"
	netTCP          = "tcp"
	osWindows       = "windows"
	// cfgEmailPhone lists the two entities most tests rely on: an entity is off until "modules" lists it.
	cfgEmailPhone = `{"a":{"modules":{"email":"redact","phone":"redact"}}}`
	modEmail      = `"modules":{"email":"redact"}`
	phEmail1      = "[EMAIL_1]"
	addrIvan      = "ivan@example.com"
)
