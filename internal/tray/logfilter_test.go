package tray_test

import (
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/tray"
)

func TestLogFilter(t *testing.T) {
	var b strings.Builder
	f := &tray.LogFilter{W: &b}
	_, _ = f.Write([]byte("systray error: failed to register: boom\n"))
	_, _ = f.Write([]byte("systray error: failed to register: boom\n"))
	_, _ = f.Write([]byte("other\n"))
	out := b.String()
	if strings.Count(out, tray.NoHostNotice) != 1 || !strings.Contains(out, "other") {
		t.Fatalf("%q", out)
	}
}
