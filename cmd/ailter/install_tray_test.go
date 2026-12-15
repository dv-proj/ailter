package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/vocab"
)

// namedSched records calls into a log shared by several fakes, to check the order.
type namedSched struct {
	name  string
	log   *[]string
	exist bool
	xml   []byte
}

func (n *namedSched) rec(c string) { *n.log = append(*n.log, n.name+":"+c) }
func (n *namedSched) Create(x []byte) error {
	n.xml = x
	n.rec("create")
	return nil
}
func (n *namedSched) Run() error { n.rec("run"); return nil }
func (n *namedSched) End() error { n.rec("end"); return errors.New("not running") }
func (n *namedSched) Delete() error {
	n.rec("delete")
	return nil
}
func (n *namedSched) Query() (string, error) {
	if !n.exist {
		return "", errors.New(missingName)
	}
	return "\"\\" + n.name + "\",\"N/A\",\"Running\"\r\n", nil
}

func decodeXML(t *testing.T, b []byte) string {
	t.Helper()
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xFE {
		t.Fatalf("no BOM: % x", b[:min(len(b), 4)])
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 2; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return string(utf16.Decode(u))
}

func TestTrayTaskArgumentsAndPath(t *testing.T) {
	if got := trayTaskArguments(`C:\Users\A B\config.jsonc`); got != `-config "C:\Users\A B\config.jsonc"` {
		t.Errorf(fmtGot, got)
	}
	if strings.Contains(trayTaskArguments("c"), "-start") {
		t.Error("the tray task must not start the proxy")
	}
	if got := trayExePath(filepath.Join("d", "ailter.exe")); got != filepath.Join("d", trayExeName) {
		t.Errorf(fmtGot, got)
	}
}

func TestBuildTrayTaskXML(t *testing.T) {
	x := buildTrayTaskXML(`PC\a&b`, `C:\x y\ailter-tray.exe`, `C:\c.json`)
	for _, w := range []string{
		"<UserId>PC\\a&amp;b</UserId>", "<LogonTrigger>", "<RunLevel>LeastPrivilege</RunLevel>",
		"<Hidden>true</Hidden>", "<MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>",
		"<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>", `<Command>C:\x y\ailter-tray.exe</Command>`,
		`<Arguments>-config &quot;C:\c.json&quot;</Arguments>`, vocab.ProductName + " tray icon",
	} {
		if !strings.Contains(x, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Contains(x, "RestartOnFailure") {
		t.Error("the tray task needs no restart policy")
	}
	if !strings.Contains(buildTaskXML("u", "e", "c"), "<RestartOnFailure>") {
		t.Error("the proxy task keeps its restart policy")
	}
}

func trayTestSet(dir string, trayExists bool) (taskSet, *namedSched, *namedSched, *[]string) {
	var log []string
	m := &namedSched{name: appName, log: &log}
	tr := &namedSched{name: "ailter-tray", log: &log}
	return taskSet{
		main: m, tray: tr,
		exe:    func() (string, error) { return filepath.Join(dir, "ailter.exe"), nil },
		exists: func(p string) bool { return trayExists && p == filepath.Join(dir, trayExeName) },
	}, m, tr, &log
}

func TestInstallRegistersTrayNextToExe(t *testing.T) {
	dir := t.TempDir()
	cfg, lg := filepath.Join(dir, "c", cfgFileName), filepath.Join(dir, "l", xLogName)
	ts, m, tr, log := trayTestSet(dir, true)
	var out, errb bytes.Buffer
	if code := runTaskSet(ts, cmdInstall, []string{flagConfig, cfg, flagLog, lg, flagNow}, &out, &errb, os.Getenv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	want := []string{"ailter:create", "ailter-tray:create", "ailter:run", "ailter-tray:run"}
	if !reflect.DeepEqual(*log, want) {
		t.Errorf(fmtCalls, *log)
	}
	if x := decodeXML(t, m.xml); !strings.Contains(x, "serve -config") || !strings.Contains(x, flagHideConsole) {
		t.Errorf("proxy task xml:\n%s", x)
	}
	x := decodeXML(t, tr.xml)
	if !strings.Contains(x, filepath.Join(dir, trayExeName)) || !strings.Contains(x, "-config &quot;"+cfg+"&quot;") {
		t.Errorf("tray task xml:\n%s", x)
	}
	if !strings.Contains(out.String(), `"ailter-tray"`) || !strings.Contains(out.String(), "started tray") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestInstallWithoutTrayExe(t *testing.T) {
	dir := t.TempDir()
	ts, _, _, log := trayTestSet(dir, false)
	var out, errb bytes.Buffer
	args := []string{flagConfig, filepath.Join(dir, cfgJSONName), flagLog, filepath.Join(dir, xLogName), flagNow}
	if code := runTaskSet(ts, cmdInstall, args, &out, &errb, os.Getenv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	if !reflect.DeepEqual(*log, []string{"ailter:create", "ailter:run"}) {
		t.Errorf(fmtCalls, *log)
	}
}

func TestInstallTrayOnly(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "c", cfgFileName)
	ts, _, _, log := trayTestSet(dir, true)
	var out, errb bytes.Buffer
	args := []string{flagConfig, cfg, flagLog, filepath.Join(dir, xLogName), "-tray-only", flagNow}
	if code := runTaskSet(ts, cmdInstall, args, &out, &errb, os.Getenv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	if !reflect.DeepEqual(*log, []string{"ailter-tray:create", "ailter-tray:run"}) {
		t.Errorf(fmtCalls, *log)
	}
	if _, err := os.Stat(cfg); err == nil {
		t.Error("-tray-only must not create the config")
	}

	// without the tray exe it is an error and nothing is registered
	ts, _, _, log = trayTestSet(dir, false)
	errb.Reset()
	if code := runTaskSet(ts, cmdInstall, args, &out, &errb, os.Getenv); code != exitRuntime || len(*log) != 0 || !strings.Contains(errb.String(), trayExeName) {
		t.Errorf("code %d calls %v err %q", code, *log, errb.String())
	}
	// no tray support at all (plain runTaskWith)
	if code := runTaskWith(&fakeSched{}, cmdInstall, []string{"-tray-only", flagConfig, cfg, flagLog, "x"}, &out, &errb, os.Getenv); code != exitRuntime {
		t.Errorf("code %d", code)
	}
}

func TestUninstallRemovesBothTrayFirst(t *testing.T) {
	ts, m, tr, log := trayTestSet(t.TempDir(), true)
	m.exist, tr.exist = true, true
	var out, errb bytes.Buffer
	if code := runTaskSet(ts, cmdUninstall, nil, &out, &errb, os.Getenv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	want := []string{"ailter-tray:end", "ailter-tray:delete", "ailter:end", "ailter:delete"}
	if !reflect.DeepEqual(*log, want) {
		t.Errorf(fmtCalls, *log)
	}
	// only the tray task exists: it is still removed
	*log = nil
	m.exist = false
	out.Reset()
	if code := runTaskSet(ts, cmdUninstall, nil, &out, &errb, os.Getenv); code != exitOK || !reflect.DeepEqual(*log, want[:2]) {
		t.Errorf("code %d calls %v", code, *log)
	}
	// no tray task: the old output only
	*log = nil
	tr.exist = false
	out.Reset()
	runTaskSet(ts, cmdUninstall, nil, &out, &errb, os.Getenv)
	if len(*log) != 0 || strings.Contains(out.String(), "ailter-tray") {
		t.Errorf("calls %v out %q", *log, out.String())
	}
}

func TestStatusReportsTrayTask(t *testing.T) {
	ts, m, tr, _ := trayTestSet(t.TempDir(), true)
	m.exist, tr.exist = true, true
	cfg := writeCfg(t, `{"a":{"listen":"127.0.0.1:1"}}`)
	var out, errb bytes.Buffer
	if code := doStatus(ts, installOpts{config: cfg}, &out, &errb, noEnv); code != exitOK {
		t.Fatalf(fmtCodeOut, code, errb.String())
	}
	if !strings.Contains(out.String(), "tray task: yes (Running)") {
		t.Errorf("%s", out.String())
	}
	tr.exist = false
	out.Reset()
	doStatus(ts, installOpts{config: cfg}, &out, &errb, noEnv)
	if !strings.Contains(out.String(), "tray task: no\n") {
		t.Errorf("%s", out.String())
	}
}

func TestTakeHideConsole(t *testing.T) {
	rest, hide := takeHideConsole([]string{flagConfig, "c", flagHideConsole, flagCheck})
	if !hide || !reflect.DeepEqual(rest, []string{flagConfig, "c", flagCheck}) {
		t.Errorf("%v %v", rest, hide)
	}
	if rest, hide = takeHideConsole([]string{flagCheck}); hide || len(rest) != 1 {
		t.Errorf("%v %v", rest, hide)
	}
	code, _, stderr := runCLI(t, "", nil, cmdServe, flagHideConsole, flagCheck, flagConfig, writeCfg(t, cfgEmptyA))
	if code != 0 {
		t.Errorf("serve -hide-console -check: %d %s", code, stderr)
	}
	_, _, usageErr := runCLI(t, "", nil, cmdServe, "-bogus")
	if strings.Contains(usageErr, "hide-console") {
		t.Errorf("-hide-console must stay out of the usage:\n%s", usageErr)
	}
}

func TestEnsureFilesStatusPort(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "a", cfgFileName)
	logp := filepath.Join(dir, "l", logFileName)
	var out bytes.Buffer
	hint, err := ensureFiles(cfg, logp, 9000, false, &out)
	if err != nil || !hint { // the starter has the log commented: the note about log.path applies
		t.Fatalf("hint %v err %v", hint, err)
	}
	all, err := config.LoadAll(config.Overrides{Config: cfg}, noEnv)
	if err != nil || all[0].StatusListen != "127.0.0.1:9000" || all[0].Log.Path != "" {
		t.Fatalf("%v %+v", err, all)
	}
	if text, _ := os.ReadFile(cfg); !strings.Contains(string(text), `// "log": {"path": `+strconv.Quote(logp)) {
		t.Errorf("the log example does not hold %q:\n%s", logp, text)
	}
	// without a port the status port stays off
	cfg2 := filepath.Join(dir, "b.json")
	if _, err := ensureFiles(cfg2, logp, 0, false, &out); err != nil {
		t.Fatal(err)
	}
	all, err = config.LoadAll(config.Overrides{Config: cfg2}, noEnv)
	if err != nil || all[0].StatusListen != config.StatusOff {
		t.Fatalf("%v %+v", err, all)
	}
	// an existing config is never edited; the hint names the line to add
	before, _ := os.ReadFile(cfg2)
	out.Reset()
	if _, err := ensureFiles(cfg2, logp, 9001, false, &out); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(cfg2)
	if !bytes.Equal(before, after) || !strings.Contains(out.String(), `"status_listen": "127.0.0.1:9001"`) {
		t.Errorf("edited or no hint: %q", out.String())
	}
	// already on: no hint
	out.Reset()
	if _, err := ensureFiles(cfg, logp, 9000, false, &out); err != nil || strings.Contains(out.String(), keyStatusListen) {
		t.Errorf("unexpected hint: %v %q", err, out.String())
	}
}
