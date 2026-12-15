package filter_test

import (
	"testing"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/testcfg"
)

func engine(t testing.TB, cfg string) *filter.Engine {
	t.Helper()
	c, err := config.Parse([]byte(testcfg.AllModules(cfg)))
	if err != nil {
		t.Fatal(err)
	}
	e, err := c.Engine(nil)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
