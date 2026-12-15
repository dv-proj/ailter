package config_test

import (
	"slices"
	"testing"

	"github.com/dv-proj/ailter/internal/config"
)

func parseOK(t *testing.T, doc string) *config.Config {
	t.Helper()
	c, err := config.Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRestartFields(t *testing.T) {
	base := parseOK(t, `{}`)
	for name, tc := range map[string]struct {
		doc  string
		want []string
	}{
		"same":                   {`{}`, nil},
		"engine only":            {`{"allow":["x@y.com"],"mode":"dry_run","exclude":[],"max_body_mb":1,"modules":{"email":"off"},"custom":[{"name":"abc","literals":["x"]}],"restore":false,"placeholder":"<{LABEL}:{N}>","cache_mb":1,"scan_timeout_ms":500}`, nil},
		keyListen:                {`{"listen":"127.0.0.1:9999"}`, []string{keyListen}},
		keyUpstream:              {`{"upstream":"https://example.org"}`, []string{keyUpstream}},
		config.KeyStatusListen:   {`{"status_listen":"127.0.0.1:8786"}`, []string{config.KeyStatusListen}},
		config.KeyStatusShutdown: {`{"status_shutdown":false}`, []string{config.KeyStatusShutdown}},
		"log members":            {`{"log":{"level":"debug","path":"/x/ailter.log"}}`, []string{"log.level", "log.path"}},
		"log replacements":       {`{"log":{"path":"/x/ailter.log","replacements":true}}`, []string{"log.path", "log.replacements"}},
		"audit member":           {`{"audit":{"max_mb":7}}`, []string{"audit.max_mb"}},
		"network is applied":     {`{"network":{"bind":"127.0.0.1"}}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := base.RestartFields(parseOK(t, tc.doc))
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
