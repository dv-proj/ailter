package filter_test

import (
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/filter"
)

func TestActionValid(t *testing.T) {
	for a, want := range map[filter.Action]bool{
		filter.ActionRedact: true, filter.ActionBlock: true, filter.ActionOff: true,
		filter.ActionPass: false, "": false, "Redact": false,
	} {
		if got := a.Valid(); got != want {
			t.Errorf("Action(%q).Valid() = %v, want %v", string(a), got, want)
		}
	}
}

func TestActionString(t *testing.T) {
	for a, want := range map[filter.Action]string{
		filter.ActionRedact: "redact", filter.ActionBlock: "block", filter.ActionPass: "pass", filter.ActionOff: "off",
	} {
		if a.String() != want {
			t.Errorf("%q, want %q", a.String(), want)
		}
	}
}

// secretMod finds nothing itself; it only claims the secret-key rule.
type secretMod struct{ name string }

func (m secretMod) Name() string               { return m.name }
func (m secretMod) Find(string) []filter.Match { return nil }
func (m secretMod) IsSecretRule() bool         { return true }

type plainMod struct{ name string }

func (m plainMod) Name() string               { return m.name }
func (m plainMod) Find(string) []filter.Match { return nil }

// The engine picks the secret-key rule by the filter.SecretRule interface, not
// by the module name.
func TestSecretRuleByInterface(t *testing.T) {
	redact := func(mod filter.Module) string {
		e, err := filter.NewEngine([]filter.Rule{{Mod: mod, Label: "SECRET", Action: filter.ActionRedact, Priority: 10}}, filter.DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		return string(e.NewSession().RedactJSON([]byte(`{"password":"hunter2hunter2"}`)))
	}
	if got := redact(secretMod{name: "anything"}); !strings.Contains(got, "[SECRET_1]") {
		t.Errorf("a SecretRule module under another name must redact secret keys: %s", got)
	}
	if got := redact(plainMod{name: "token"}); strings.Contains(got, "[SECRET_1]") {
		t.Errorf("a module named token without the interface must not take the secret-key role: %s", got)
	}
}
