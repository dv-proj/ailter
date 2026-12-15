package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/modules"
)

func TestStarterJSONLoads(t *testing.T) {
	for _, status := range []int{0, 8786, 8788, 8790} { // 8788 and 8790 collide with the default port plan
		p := filepath.Join(t.TempDir(), cfgFileName)
		if err := os.WriteFile(p, config.StarterJSON(logPathL, status), 0o600); err != nil {
			t.Fatal(err)
		}
		all, err := config.LoadAll(config.Overrides{Config: p}, func(string) string { return "" })
		if err != nil {
			t.Fatalf("status %d: %v", status, err)
		}
		if len(all) != len(config.StarterProviders) {
			t.Fatalf("status %d: %d configs, want %d", status, len(all), len(config.StarterProviders))
		}
		seen := map[string]bool{}
		for _, c := range all {
			if seen[c.Listen] {
				t.Errorf("status %d: port %s used twice", status, c.Listen)
			}
			seen[c.Listen] = true
			if c.Log.Path != logPathL {
				t.Errorf("%s: log %q", c.Name(), c.Log.Path)
			}
			if (status > 0) != (c.StatusListen != config.StatusOff) {
				t.Errorf("%s: status %q for port %d", c.Name(), c.StatusListen, status)
			}
		}
	}
}

func TestStarterPorts(t *testing.T) {
	got := config.StarterPorts(0)
	if len(got) != len(config.StarterProviders) || got[0] != config.FirstStarterPort || got[len(got)-1] != config.FirstStarterPort+len(got)-1 {
		t.Fatalf("%v", got)
	}
	got = config.StarterPorts(8789) // skipped
	for _, p := range got {
		if p == 8789 {
			t.Fatalf("status port used: %v", got)
		}
	}
	if len(got) != len(config.StarterProviders) {
		t.Fatalf("%v", got)
	}
}

func TestStarterProvidersFile(t *testing.T) {
	if _, err := config.ParseProviders(config.StarterProvidersRaw); err != nil {
		t.Fatal(err)
	}
	if len(config.StarterProviders) < 2 {
		t.Fatalf("%d providers", len(config.StarterProviders))
	}
}

func TestParseProviders(t *testing.T) {
	ok := `{"_comment":"c","providers":[{"name":"a","upstream":"https://a.example","paths":{"openai":"/v1"}},{"name":"b-1","upstream":"http://127.0.0.1:1/"}]}`
	got, err := config.ParseProviders([]byte(ok))
	if err != nil || len(got) != 2 || got[0].Name != "a" || got[0].Paths["openai"] != "/v1" || got[1].Name != "b-1" {
		t.Fatalf(fmtErrCfg, err, got)
	}
	for _, bad := range []string{
		``, `{}`, `{"providers":[]}`, `{"providers":[{"name":"a"}]}`,
		`{"providers":[{"name":"a","upstream":"https://x.example"},{"name":"a","upstream":"https://y.example"}]}`,
		`{"providers":[{"name":"_default","upstream":"https://x.example"}]}`,
		`{"providers":[{"name":"bad_name!","upstream":"https://x.example"}]}`,
		`{"providers":[{"name":"a","upstream":"ftp://x.example"}]}`,
		`{"providers":[{"name":"a","upstream":"x.example"}]}`,
		`{"providers":[{"name":"a","upstream":"https://x.example/path"}]}`,
		`{"providers":[{"name":"a","upstream":"https://x.example","paths":{"openai":"v1"}}]}`,
		`{"providers":[{"name":"a","upstream":"https://x.example","extra":1}]}`,
	} {
		if _, err := config.ParseProviders([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// Every commented example of the starter config is valid once its "// " is removed.
func TestStarterExamplesWork(t *testing.T) {
	on := uncommentExamples(config.StarterJSON(logPathL, 8786))
	p := filepath.Join(t.TempDir(), cfgFileName)
	if err := os.WriteFile(p, on, 0o600); err != nil {
		t.Fatal(err)
	}
	all, err := config.LoadAll(config.Overrides{Config: p}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("%v\n%s", err, on)
	}
	c := all[0]
	if len(c.Allow) == 0 || len(c.Exclude) == 0 || len(c.Modules) == 0 || len(c.Custom) == 0 ||
		c.Audit.Path == "" || c.MaxBodyMB != 8 || c.Network.Proxy != valEnv {
		t.Errorf("an example did not reach the config: %+v", c)
	}
	for _, sp := range modules.Catalogue() {
		mc, ok := c.Modules[string(sp.Name)]
		if !ok {
			t.Errorf("no modules example for %q", sp.Name)
			continue
		}
		if sp.ExampleParams != nil {
			continue
		}
		got, err := modules.EffectiveParams(sp.Name, mc.Params)
		if err != nil {
			t.Errorf(fmtNameErr, sp.Name, err)
			continue
		}
		var want any
		if sp.Params != nil {
			want = sp.Params()
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: example params %+v differ from defaults %+v", sp.Name, got, want)
		}
		if mc.Action != sp.Action {
			t.Errorf("%s: example action %q, default %q", sp.Name, mc.Action, sp.Action)
		}
	}
	var wantExcl []string
	for _, n := range modules.ExclusionNames() {
		wantExcl = append(wantExcl, string(n))
	}
	if !reflect.DeepEqual(c.Exclude, wantExcl) {
		t.Errorf("exclude example %v, want %v", c.Exclude, wantExcl)
	}
}

// keepIndentAndText replaces a match of "(indent)// (text)" by the uncommented line.
const keepIndentAndText = "$1$2"

// uncommentExamples removes the "// " in front of every example line (not the
// explanatory lines, which start with a letter).
func uncommentExamples(text []byte) []byte {
	return regexp.MustCompile(`(?m)^(\s*)// ((?:"|\{|\}|\]| ).*)$`).ReplaceAll(text, []byte(keepIndentAndText))
}

func TestStarterListsEveryEntity(t *testing.T) {
	out := string(config.StarterJSON("", 0))
	for _, sp := range modules.Catalogue() {
		if sp.Doc == "" {
			t.Errorf("%s: empty Doc", sp.Name)
		}
		if !strings.Contains(out, "// "+sp.Doc) || !strings.Contains(out, strconv.Quote(string(sp.Name))+": {") {
			t.Errorf("starter config does not mention %s", sp.Name)
		}
	}
	for _, n := range modules.ExclusionNames() {
		if !strings.Contains(out, strconv.Quote(string(n))) {
			t.Errorf("starter config does not mention exclusion %s", n)
		}
	}
}

func TestStarterDefaultsAreInert(t *testing.T) {
	all, err := loadStarter(t, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	c := all[0]
	if len(c.Allow) != 0 || len(c.Custom) != 0 || len(c.Modules) != 0 || c.Audit.Path != "" || c.Mode != mode.Enforce {
		t.Errorf("commented examples leaked: %+v", c)
	}
}

func loadStarter(t *testing.T, logPath string, status int) ([]*config.Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), cfgFileName)
	if err := os.WriteFile(p, config.StarterJSON(logPath, status), 0o600); err != nil {
		t.Fatal(err)
	}
	return config.LoadAll(config.Overrides{Config: p}, func(string) string { return "" })
}

func loadStarterText(t *testing.T, text []byte) (*config.Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), cfgFileName)
	if err := os.WriteFile(p, text, 0o600); err != nil {
		t.Fatal(err)
	}
	all, err := config.LoadAll(config.Overrides{Config: p}, func(string) string { return "" })
	if err != nil {
		return nil, err
	}
	return all[0], nil
}

// The starter loads as is (defaults), and every entity line works switched on
// alone: the "modules" wrapper is already live.
func TestStarterUncommentOneEntity(t *testing.T) {
	text := config.StarterJSON(logPathL, 8786)
	c, err := loadStarterText(t, text)
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if len(c.Modules) != 0 {
		t.Errorf("the starter as is changed modules: %v", c.Modules)
	}
	for _, sp := range modules.Catalogue() {
		re := regexp.MustCompile(`(?m)^(\s*)// (\s+"` + regexp.QuoteMeta(string(sp.Name)) + `": .*)$`)
		if !re.Match(text) {
			t.Errorf("no commented line for %q", sp.Name)
			continue
		}
		one := re.ReplaceAll(text, []byte(keepIndentAndText))
		c, err := loadStarterText(t, one)
		if err != nil {
			t.Errorf("%s alone: %v", sp.Name, err)
			continue
		}
		if _, ok := c.Modules[string(sp.Name)]; !ok || len(c.Modules) != 1 {
			t.Errorf("%s alone: modules %v", sp.Name, c.Modules)
		}
	}
}

// Both new settings are in the starter, with and without a log path.
func TestStarterMentionsReplacementsAndFingerprint(t *testing.T) {
	for _, logPath := range []string{logPathL, ""} {
		text := string(config.StarterJSON(logPath, 0))
		for _, want := range []string{`"replacements": false`, `"fingerprint": false`, "<log>.replacements"} {
			if !strings.Contains(text, want) {
				t.Errorf("log path %q: no %q in the starter", logPath, want)
			}
		}
	}
}

// With a log path the replacements line works switched on alone, and with
// true as well; without one the whole log example works switched on.
func TestStarterUncommentReplacements(t *testing.T) {
	line := regexp.MustCompile(`(?m)^(\s*)// ("replacements": false,)$`)
	text := config.StarterJSON(logPathL, 8786)
	if !line.Match(text) {
		t.Fatalf("no commented replacements line:\n%s", text)
	}
	on := line.ReplaceAll(text, []byte(keepIndentAndText))
	c, err := loadStarterText(t, on)
	if err != nil || c.Log.Replacements || c.Log.Path != logPathL {
		t.Fatalf("false: %v %+v", err, c.Log)
	}
	c, err = loadStarterText(t, []byte(strings.Replace(string(on), `"replacements": false`, `"replacements": true`, 1)))
	if err != nil || !c.Log.Replacements {
		t.Fatalf("true: %v %+v", err, c.Log)
	}
	// no log.path in the starter: the commented example, all switched on
	all := uncommentExamples(config.StarterJSON("", 0))
	c, err = loadStarterText(t, all)
	if err != nil || c.Log.Path == "" || c.Log.Replacements {
		t.Fatalf("no path: %v %+v", err, c.Log)
	}
}

// Without a log path the audit example must still hold an absolute path: a bare
// file name would be resolved against the working directory of the process.
func TestStarterAuditPathIsAbsoluteWithoutLog(t *testing.T) {
	t.Setenv("HOME", homeU)
	t.Setenv(envXDGState, "")
	t.Setenv(envLocalAppData, testLocalAppData)
	m := regexp.MustCompile(`// "audit": \{"path": ("(?:[^"\\]|\\.)*")`).FindSubmatch(config.StarterJSON("", 0))
	if m == nil {
		t.Fatal("no audit example in the starter config")
	}
	p, err := strconv.Unquote(string(m[1]))
	if err != nil || !filepath.IsAbs(p) {
		t.Errorf("audit path %s (%v) is not absolute", m[1], err)
	}
}
