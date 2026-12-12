package tray

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/dv-proj/ailter/internal/config"
)

// DefaultStatusAddr is where the proxy serves its status endpoint.
const DefaultStatusAddr = "http://127.0.0.1:8786"

// Options are the resolved command line settings of the tray.
type Options struct {
	Status    string // status server base URL, "" when StatusOff
	StatusOff bool   // the config disables the status port: do not poll
	Interval  time.Duration
	Config    string // config file, "" if unknown
	Log       string // log file, "" if unknown
	Ailter    string // ailter binary, "" if unknown
	Start     bool   // start the proxy at startup if it does not answer
	Version   bool
	DebugLog  string
	ConfigSet bool // -config was given explicitly
}

// Env is everything option resolution needs from the outside world, so tests
// can run without touching the machine.
type Env struct {
	GOOS     string
	Getenv   func(string) string
	Home     string
	Exe      string                       // path of the running executable
	Exists   func(string) bool            // regular file exists
	LookPath func(string) (string, error) // exec.LookPath
	// LogFromConfig returns log.path of the first config in the file.
	LogFromConfig func(cfgPath string) (string, error)
	// StatusFromConfig returns status_listen of the first config in the file:
	// "off" or host:port.
	StatusFromConfig func(cfgPath string) (string, error)
}

// ParseOptions parses args and fills the defaults from env.
func ParseOptions(args []string, env Env, out io.Writer) (Options, error) {
	var o Options
	fs := flag.NewFlagSet("ailter-tray", flag.ContinueOnError)
	fs.SetOutput(out)
	status := fs.String("status", "", "status server `URL` or host:port (default "+DefaultStatusAddr+", env AILTER_STATUS_ADDR)")
	fs.DurationVar(&o.Interval, "interval", DefaultInterval, "polling interval")
	fs.StringVar(&o.Config, "config", "", "ailter config `file` (default: AILTER_CONFIG, then the per-user config)")
	fs.StringVar(&o.Log, "log", "", "log `file` to open from the menu (default: log.path of the config)")
	fs.StringVar(&o.Ailter, "ailter", "", "ailter `binary` (default: next to this program, then PATH)")
	fs.BoolVar(&o.Start, "start", false, "start the proxy at startup if it does not answer")
	fs.BoolVar(&o.Version, "version", false, "print the version and exit")
	fs.StringVar(&o.DebugLog, "debug-log", "", "write diagnostics to this `file`")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if o.Interval <= 0 {
		return o, errors.New("-interval must be positive")
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	o.ConfigSet = set["config"]

	if o.Config == "" {
		o.Config = DefaultConfig(env)
	}
	addr := *status
	if addr == "" {
		addr = env.Getenv("AILTER_STATUS_ADDR")
	}
	if addr == "" && o.Config != "" && env.StatusFromConfig != nil {
		if v, err := env.StatusFromConfig(o.Config); err == nil {
			v = strings.TrimSpace(v)
			if strings.EqualFold(v, config.StatusOff) {
				o.StatusOff = true
				return finishOptions(o, env), nil
			}
			addr = v
		}
	}
	if addr == "" {
		addr = DefaultStatusAddr
	}
	o.Status = NormalizeAddr(addr)
	return finishOptions(o, env), nil
}

func finishOptions(o Options, env Env) Options {
	if o.Log == "" && o.Config != "" && env.LogFromConfig != nil {
		if p, err := env.LogFromConfig(o.Config); err == nil {
			o.Log = p
		}
	}
	if o.Ailter == "" {
		o.Ailter = DefaultAilter(env)
	}
	return o
}

// NormalizeAddr turns "host:port" or ":port" into an http URL.
func NormalizeAddr(a string) string {
	a = strings.TrimSpace(a)
	if !strings.Contains(a, "://") {
		if h, p, err := net.SplitHostPort(a); err == nil && h == "" {
			a = net.JoinHostPort("127.0.0.1", p)
		}
		a = "http://" + a
	}
	return strings.TrimRight(a, "/")
}

// DefaultConfig is AILTER_CONFIG, else the per-user config file if it exists.
func DefaultConfig(env Env) string {
	if p := env.Getenv("AILTER_CONFIG"); p != "" {
		return p
	}
	if p := config.DefaultPathFor(env.GOOS, env.Getenv, env.Home); p != "" && env.Exists(p) {
		return p
	}
	return ""
}

// AilterName is the proxy binary name on the given OS.
func AilterName(goos string) string {
	if goos == "windows" {
		return "ailter.exe"
	}
	return "ailter"
}

// DefaultAilter looks for the ailter binary next to the tray, then in PATH.
func DefaultAilter(env Env) string {
	name := AilterName(env.GOOS)
	if env.Exe != "" {
		sep := "/"
		if env.GOOS == "windows" {
			sep = `\`
		}
		dir := env.Exe
		if i := strings.LastIndexAny(dir, `/\`); i >= 0 {
			dir = dir[:i]
		} else {
			dir = ""
		}
		if dir != "" {
			if p := dir + sep + name; env.Exists(p) {
				return p
			}
		}
	}
	if p, err := env.LookPath(name); err == nil {
		return p
	}
	return ""
}
