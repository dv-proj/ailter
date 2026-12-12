package status_test

import (
	"context"
	"testing"

	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/proxy"
	"github.com/dv-proj/ailter/internal/status"
	"github.com/dv-proj/ailter/internal/tray"
)

// The tray client must read what the status server writes: both sides share
// the wire types, and this test fails if the JSON contract stops matching.
func TestServerClientRoundTrip(t *testing.T) {
	srv := newServer(t, []status.Entry{
		{Name: zaiName, Listen: addr8787, Upstream: "https://api.z.ai", Mode: modeOf(mode.Enforce), Stats: &proxy.Stats{}},
		{Name: "kimi", Listen: addr8788, Upstream: "https://api.moonshot.ai", Mode: modeOf(mode.DryRun), Stats: &proxy.Stats{}},
	})
	st, err := (&tray.Client{Base: srv.URL}).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Version != versionTest || st.UptimeS != 90 || len(st.Configs) != 2 {
		t.Fatalf("status = %+v", st)
	}
	if c := st.Configs[0]; c.Name != zaiName || c.Listen != addr8787 || c.Upstream != "https://api.z.ai" || c.Mode != mode.Enforce || c.DryRun() {
		t.Errorf("config 0 = %+v", c)
	}
	if c := st.Configs[1]; c.Name != "kimi" || c.Mode != mode.DryRun || !c.DryRun() {
		t.Errorf("config 1 = %+v", c)
	}
	if !st.AnyDryRun() {
		t.Error("AnyDryRun = false, want true")
	}
}
