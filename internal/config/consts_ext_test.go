package config_test

import "github.com/dv-proj/ailter/internal/config"

// Literals repeated across the external tests of this package.
const (
	bogusKey         = "bogus"
	quotedA          = `"a"`
	quotedB          = `"b"`
	keyListen        = "listen"
	keyUpstream      = "upstream"
	keyMode          = "mode"
	portWord         = "port"
	msgSameAddr      = "same address as listen"
	keyNetworkProxy  = "network.proxy"
	fmtNameErr       = "%s: %v"
	cfgJSONName      = "c.json"
	envUpstream      = "https://env.example"
	valOff           = "off"
	fmtErrCfg        = "%v %+v"
	cfgFileName      = "config.jsonc"
	oaiName          = "oai"
	addrLocal18795   = "127.0.0.1:18795"
	envAppData       = "APPDATA"
	envXDG           = "XDG_CONFIG_HOME"
	homeU            = "/home/u"
	testLocalAppData = `C:\L`
	envLocalAppData  = "LOCALAPPDATA"
	envXDGState      = "XDG_STATE_HOME"
	logPathL         = "/l/ailter.log"
	osWindows        = "windows"
	osLinux          = "linux"
	addrDefault      = "127.0.0.1:8787"
	valEnforce       = "enforce"
	valEnv           = "env"
	zaiName          = config.ZaiName
	originCodeText   = config.OriginCodeText
)
