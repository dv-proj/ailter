package tray

import (
	"reflect"
	"testing"
)

func TestOpenArgs(t *testing.T) {
	for goos, want := range map[string][]string{
		"windows": {"rundll32", "url.dll,FileProtocolHandler", `C:\a b\x.log`},
		"linux":   {"xdg-open", `C:\a b\x.log`},
		"darwin":  {"open", `C:\a b\x.log`},
	} {
		name, args := OpenArgs(goos, `C:\a b\x.log`)
		if got := append([]string{name}, args...); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

func TestStartArgs(t *testing.T) {
	if got := StartArgs("/c.json"); !reflect.DeepEqual(got, []string{"serve", "-config", "/c.json"}) {
		t.Fatalf("%q", got)
	}
	if got := StartArgs(""); !reflect.DeepEqual(got, []string{"serve"}) {
		t.Fatalf("%q", got)
	}
}

func TestStartCommand(t *testing.T) {
	cmd := StartCommand("/bin/ailter", "/c.json")
	if cmd.Path != "/bin/ailter" || !reflect.DeepEqual(cmd.Args, []string{"/bin/ailter", "serve", "-config", "/c.json"}) {
		t.Fatalf("%q %q", cmd.Path, cmd.Args)
	}
	if cmd.SysProcAttr == nil {
		t.Fatal("not detached")
	}
	if cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil {
		t.Fatal("stdio must not be inherited")
	}
}
