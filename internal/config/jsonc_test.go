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
	// a trailing comma is allowed, also with comments before the bracket
	for _, ok := range []string{
		"{\"a\": {\"listen\": \"127.0.0.1:9203\",}}",
		"{\"a\": {\"listen\": \"127.0.0.1:9203\", // last\n /* x */ },\n}",
		"{\"a\": {\"listen\": \"127.0.0.1:9203\", \"allow\": [\"x\", // y\n],},}",
	} {
		if err := load(ok); err != nil {
			t.Errorf("trailing comma rejected: %v\n%s", err, ok)
		}
	}
	// a comma inside a string is not touched; a bare comma is still an error
	if err := load("{\"a\": {\"allow\": [\"x,}\", \"y,]\"]}}"); err != nil {
		t.Errorf("comma in a string: %v", err)
	}
	if err := load("{\"a\": {\"listen\": \"127.0.0.1:9203\",,}}"); err == nil {
		t.Error("a double comma was accepted")
	}
	// a comment alone does not make a config
	if err := load("// nothing here\n{}"); err == nil {
		t.Error("an empty config was accepted")
	}
}

func TestSyntaxErrorPosition(t *testing.T) {
	dir := t.TempDir()
	cases := []struct{ name, text, want string }{
		{"missing colon", "{\n  \"a\": {\n    \"listen\": 5,\n    \"upstream\" \"x\"\n  }\n}\n", "line 4, column 16"},
		{"after a comment", "{\n  // note \"q\n  \"a\" {}\n}\n", "line 3, column 7"},
		{"non-ASCII before", "{\n  // комментарий\n  \"a\": {\"listen\" 5}\n}\n", "line 3, column 18"},
		{"double comma", "{\"a\": {\"listen\": \"127.0.0.1:9203\",,}}", "line 1, column 36"},
	}
	for _, c := range cases {
		p := filepath.Join(dir, cfgJSONName)
		if err := os.WriteFile(p, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := config.LoadAll(config.Overrides{Config: p}, func(string) string { return "" })
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q in %v", c.name, c.want, err)
		}
	}
}
