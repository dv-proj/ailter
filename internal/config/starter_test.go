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
	"github.com/dv-proj/ailter/internal/filter"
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
			if c.Log.Path != "" { // the log example is commented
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
	if len(c.Allow) != 0 || len(c.Custom) != 0 || len(c.Modules) != liveEntities || c.Audit.Path != "" || c.Mode != mode.Enforce {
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

// liveEntities is how many entities the starter switches on: email and token.
const liveEntities = 2

// isStarterLive reports whether the starter has the entity as a live line.
func isStarterLive(n modules.EntityName) bool { return n == modules.Email || n == modules.Token }

// The starter loads as is with only email and token on, and every other entity
// line works switched on alone: the "modules" wrapper is already live.
func TestStarterUncommentOneEntity(t *testing.T) {
	text := config.StarterJSON(logPathL, 8786)
	c, err := loadStarterText(t, text)
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	for _, n := range []modules.EntityName{modules.Email, modules.Token} {
		if mc, ok := c.Modules[string(n)]; !ok || mc.Action != filter.ActionRedact {
			t.Errorf("the starter as is lists %v, want %s on", c.Modules, n)
		}
	}
	if len(c.Modules) != liveEntities {
		t.Errorf("the starter as is lists %v, want only email and token", c.Modules)
	}
	for _, sp := range modules.Catalogue() {
		if isStarterLive(sp.Name) { // a live line
			continue
		}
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
		if _, ok := c.Modules[string(sp.Name)]; !ok || len(c.Modules) != liveEntities+1 {
			t.Errorf("%s alone: modules %v", sp.Name, c.Modules)
		}
	}
}

// Both new settings are in the starter, with and without a log path.
func TestStarterMentionsReplacementsAndFingerprint(t *testing.T) {
	for _, logPath := range []string{logPathL, ""} {
		text := string(config.StarterJSON(logPath, 0))
		for _, want := range []string{`"replacements": false`, `"fingerprint": false`, config.ReplacementsFileName, config.AuditFileName} {
			if !strings.Contains(text, want) {
				t.Errorf("log path %q: no %q in the starter", logPath, want)
			}
		}
	}
}

// The log block is commented in every starter and its example path is the
// given log path, else one in the default log directory. The audit example
// works switched on alone and with "replacements": true.
func TestStarterLogCommentedAndReplacementsExample(t *testing.T) {
	for _, logPath := range []string{logPathL, ""} {
		text := config.StarterJSON(logPath, 8786)
		c, err := loadStarterText(t, text)
		if err != nil || c.Log.Path != "" || c.Audit.Path != "" {
			t.Fatalf("as is: %v %+v %+v", err, c.Log, c.Audit)
		}
		all, err := loadStarterText(t, uncommentExamples(text))
		if err != nil || all.Log.Path == "" || all.Audit.Path == "" || all.Audit.Replacements || all.Audit.Fingerprint {
			t.Fatalf("all on: %v %+v %+v", err, all.Log, all.Audit)
		}
		if logPath != "" && (all.Log.Path != logPath || all.Audit.Path != filepath.Dir(logPath)) {
			t.Errorf("paths: %q %q", all.Log.Path, all.Audit.Path)
		}
		on := strings.Replace(string(uncommentExamples(text)), `"replacements": false`, `"replacements": true`, 1)
		if c, err = loadStarterText(t, []byte(on)); err != nil || !c.Audit.Replacements {
			t.Fatalf("replacements on: %v %+v", err, c.Audit)
		}
		// the audit line alone is valid
		re := regexp.MustCompile(`(?m)^(\s*)// ("audit": .*)$`)
		if one, err := loadStarterText(t, re.ReplaceAll(text, []byte(keepIndentAndText))); err != nil || one.Audit.Path == "" {
			t.Fatalf("audit alone: %v %+v", err, one.Audit)
		}
	}
}

// Without a log path the audit example must still hold an absolute directory: a
// bare name would be resolved against the working directory of the process.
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

// The starter has the email and token entities as live lines and says that entities are off until listed.
func TestStarterEmailTokenLiveOthersCommented(t *testing.T) {
	text := string(config.StarterJSON("", 0))
	live := regexp.MustCompile(`(?m)^\s*"(\w+)": \{"action"`).FindAllStringSubmatch(text, -1)
	if len(live) != liveEntities {
		t.Errorf("live entity lines %v, want only email and token", live)
	}
	for _, l := range live {
		if !isStarterLive(modules.EntityName(l[1])) {
			t.Errorf("live entity line %q, want only email and token", l[1])
		}
	}
	for _, bad := range []string{"default action", "on by default"} {
		if i := strings.Index(text, bad); i >= 0 && strings.Contains(text[max(0, i-60):i+40], "entit") {
			t.Errorf("starter says %q about entities", bad)
		}
	}
	if !strings.Contains(text, "off until") {
		t.Error("the starter does not say that entities are off until listed")
	}
}
