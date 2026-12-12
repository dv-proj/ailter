package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStarterJSONLoads(t *testing.T) {
	for _, status := range []int{0, 8786, 8788, 8790} { // 8788 and 8790 collide with the default port plan
		p := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(p, StarterJSON("/l/ailter.log", status), 0o600); err != nil {
			t.Fatal(err)
		}
		all, err := LoadAll(Overrides{Config: p}, func(string) string { return "" })
		if err != nil {
			t.Fatalf("status %d: %v", status, err)
		}
		if len(all) != len(StarterProviders) {
			t.Fatalf("status %d: %d configs, want %d", status, len(all), len(StarterProviders))
		}
		seen := map[string]bool{}
		for _, c := range all {
			if seen[c.Listen] {
				t.Errorf("status %d: port %s used twice", status, c.Listen)
			}
			seen[c.Listen] = true
			if c.Log.Path != "/l/ailter.log" {
				t.Errorf("%s: log %q", c.Name(), c.Log.Path)
			}
			if (status > 0) != (c.StatusListen != StatusOff) {
				t.Errorf("%s: status %q for port %d", c.Name(), c.StatusListen, status)
			}
		}
	}
}

func TestStarterPorts(t *testing.T) {
	got := StarterPorts(0)
	if len(got) != len(StarterProviders) || got[0] != FirstStarterPort || got[len(got)-1] != FirstStarterPort+len(got)-1 {
		t.Fatalf("%v", got)
	}
	got = StarterPorts(8789) // skipped
	for _, p := range got {
		if p == 8789 {
			t.Fatalf("status port used: %v", got)
		}
	}
	if len(got) != len(StarterProviders) {
		t.Fatalf("%v", got)
	}
}

func TestStarterProvidersFile(t *testing.T) {
	if _, err := parseProviders(starterProviders); err != nil {
		t.Fatal(err)
	}
	if len(StarterProviders) < 2 {
		t.Fatalf("%d providers", len(StarterProviders))
	}
}

func TestParseProviders(t *testing.T) {
	ok := `{"_comment":"c","providers":[{"name":"a","upstream":"https://a.example","paths":{"openai":"/v1"}},{"name":"b-1","upstream":"http://127.0.0.1:1/"}]}`
	got, err := parseProviders([]byte(ok))
	if err != nil || len(got) != 2 || got[0].Name != "a" || got[0].Paths["openai"] != "/v1" || got[1].Name != "b-1" {
		t.Fatalf("%v %+v", err, got)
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
		if _, err := parseProviders([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
