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
	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/vocab"
)

// DefaultStatusAddr is where the proxy serves its status endpoint.
const DefaultStatusAddr = "http://" + config.SuggestedStatusListen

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
	GOOS     platform.GOOS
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
	fs := flag.NewFlagSet(string(vocab.Tray), flag.ContinueOnError)
	fs.SetOutput(out)
	status := fs.String(string(vocab.FlagStatus), "", "status server `URL` or host:port (default "+DefaultStatusAddr+", env "+string(vocab.EnvStatusAddr)+")")
	fs.DurationVar(&o.Interval, string(vocab.FlagInterval), DefaultInterval, "polling interval")
	fs.StringVar(&o.Config, string(vocab.FlagConfig), "", vocab.ProductName+" config `file` (default: "+string(vocab.EnvConfig)+", then the per-user config)")
	fs.StringVar(&o.Log, string(vocab.FlagLog), "", "log `file` to open from the menu (default: log.path of the config)")
	fs.StringVar(&o.Ailter, string(vocab.FlagAilter), "", vocab.ProductName+" `binary` (default: next to this program, then PATH)")
	fs.BoolVar(&o.Start, string(vocab.FlagStart), false, "start the proxy at startup if it does not answer")
	fs.BoolVar(&o.Version, string(vocab.FlagVersion), false, "print the version and exit")
	fs.StringVar(&o.DebugLog, string(vocab.FlagDebugLog), "", "write diagnostics to this `file`")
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
	o.ConfigSet = set[string(vocab.FlagConfig)]

	if o.Config == "" {
		o.Config = DefaultConfig(env)
	}
	addr := *status
	if addr == "" {
		addr = env.Getenv(string(vocab.EnvStatusAddr))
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

// DefaultConfig is the AILTER_CONFIG variable, else the per-user config file if it exists.
func DefaultConfig(env Env) string {
	if p := env.Getenv(string(vocab.EnvConfig)); p != "" {
		return p
	}
	if p := config.DefaultPathFor(env.GOOS, env.Getenv, env.Home); p != "" && env.Exists(p) {
		return p
	}
	return ""
}

// AilterName is the proxy binary name on the given OS.
func AilterName(goos platform.GOOS) string {
	if goos == platform.GOOSWindows {
		return string(vocab.Ailter) + ".exe"
	}
	return string(vocab.Ailter)
}

// DefaultAilter looks for the ailter binary next to the tray, then in PATH.
func DefaultAilter(env Env) string {
	name := AilterName(env.GOOS)
	if env.Exe != "" {
		sep := "/"
		if env.GOOS == platform.GOOSWindows {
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
