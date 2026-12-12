package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/mode"
)

func TestStripComments(t *testing.T) {
	in := "{\n  // line comment with \"quote\n  \"a\": \"http://x // not a comment\", /* block\n  \"b\": 1 */ \"c\": \"q\\\"//\\\\\" // tail\n}\n"
	out, err := config.StripComments([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(out), "\n") != strings.Count(in, "\n") || len(out) != len(in) {
		t.Fatalf("layout changed: %q", out)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("%v: %q", err, out)
	}
	if m["a"] != "http://x // not a comment" || m["c"] != `q"//\` || len(m) != 2 {
		t.Fatalf("%v", m)
	}
	if _, err := config.StripComments([]byte("{} /* open")); err == nil {
		t.Error("unterminated block comment accepted")
	}
	if out, err := config.StripComments([]byte(`{"a": 1}`)); err != nil || string(out) != `{"a": 1}` {
		t.Errorf("plain JSON changed: %q %v", out, err)
	}
}

// A config file with comments loads through LoadAll like plain JSON.
func TestLoadAllWithComments(t *testing.T) {
	text := `// leading comment
{
  /* shared values */
  "_default": {
    "mode": "dry_run", // trailing comment
    // "allow": ["commented out"],
    "upstream": "https://api.example.com" /* not "https://other.example" */
  },
  // a named config
  "alpha": {"listen": "127.0.0.1:9201"}, // the url in a string is not a comment: below
  "beta": {"listen": "127.0.0.1:9202", "allow": ["see http://example.com // not a comment"]}
}
`
	p := filepath.Join(t.TempDir(), cfgFileName)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	all, err := config.LoadAll(config.Overrides{Config: p}, func(string) string { return "" })
	if err != nil || len(all) != 2 {
		t.Fatalf("%v %d", err, len(all))
	}
	for _, c := range all {
		if c.Mode != mode.DryRun || c.Upstream != "https://api.example.com" {
			t.Errorf("%s: mode %q upstream %q", c.Name(), c.Mode, c.Upstream)
		}
	}
	if len(all[0].Allow) != 0 || len(all[1].Allow) != 1 || all[1].Allow[0] != "see http://example.com // not a comment" {
		t.Errorf("allow: %v %v", all[0].Allow, all[1].Allow)
	}
}

// Errors keep the position of the original text, and bad comments are reported.
func TestLoadAllCommentErrors(t *testing.T) {
	dir := t.TempDir()
	load := func(text string) error {
		p := filepath.Join(dir, cfgJSONName)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := config.LoadAll(config.Overrides{Config: p}, func(string) string { return "" })
		return err
	}
	if err := load("{\n  // note\n  \"a\": {\"listen\": 5}\n}\n"); err == nil {
		t.Error("a wrong value type was accepted")
	}
	if err := load("{\"a\": {} /* never closed\n}"); err == nil || !strings.Contains(err.Error(), "unterminated") {
		t.Errorf("unterminated comment: %v", err)
	}
	if err := load("{\"a\": {\"listen\": \"127.0.0.1:9203\",}}"); err == nil {
		t.Error("a trailing comma was accepted")
	}
	// a comment alone does not make a config
	if err := load("// nothing here\n{}"); err == nil {
		t.Error("an empty config was accepted")
	}
}
