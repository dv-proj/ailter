package replog_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/replog"
)

const (
	entPhone = "phone"
	phPhone  = "[PHONE_1]"
	phPhone2 = "[PHONE_2]"
	valPhone = "+7 916 123-45-67"
	fpFixed  = "0a1b2c3d"
	osWin    = "windows"
)

func fixedFP(string) string { return fpFixed }

func open(t *testing.T, fp func(string) string) (*replog.Writer, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sub", "ailter.replacements.log")
	w, err := replog.New(path, 1, 2, fp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w, path
}

func lines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.TrimSuffix(string(b), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestFormatAndMode(t *testing.T) {
	w, path := open(t, fixedFP)
	if err := w.Write(entPhone, phPhone, valPhone); err != nil {
		t.Fatal(err)
	}
	want := fpFixed + ":" + entPhone + ":" + phPhone + ":" + valPhone
	if got := lines(t, path); len(got) != 1 || got[0] != want {
		t.Errorf("lines %q, want %q", got, want)
	}
	if st, err := os.Stat(path); err != nil || (runtime.GOOS != osWin && st.Mode().Perm() != 0o600) {
		t.Errorf("mode %v err %v", st, err)
	}
}

func TestOwnKeyFingerprint(t *testing.T) {
	w, path := open(t, nil)
	_ = w.Write(entPhone, phPhone, valPhone)
	_ = w.Write(entPhone, phPhone2, valPhone)
	got := lines(t, path)
	if len(got) != 2 {
		t.Fatalf("%q", got)
	}
	a, _, _ := strings.Cut(got[0], ":")
	b, _, _ := strings.Cut(got[1], ":")
	if len(a) != 8 || a != b {
		t.Errorf("fingerprints %q %q", a, b)
	}
	w2, path2 := open(t, nil)
	_ = w2.Write(entPhone, phPhone, valPhone)
	if c, _, _ := strings.Cut(lines(t, path2)[0], ":"); c == a {
		t.Error("fingerprint equal across writers")
	}
}

func TestEscapeKeepsOneLine(t *testing.T) {
	w, path := open(t, fixedFP)
	_ = w.Write("token", "[TOKEN_1]", "a\nb\r\nc\\d\\n")
	got := lines(t, path)
	want := fpFixed + `:token:[TOKEN_1]:a\nb\r\nc\\d\\n`
	if len(got) != 1 || got[0] != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestDedupe(t *testing.T) {
	w, path := open(t, fixedFP)
	for i := 0; i < 3; i++ {
		_ = w.Write(entPhone, phPhone, valPhone)
	}
	_ = w.Write(entPhone, phPhone2, valPhone)          // other placeholder
	_ = w.Write(entPhone, phPhone, "+7 916 000-00-00") // other value
	_ = w.Write("token", phPhone, valPhone)            // other module
	if got := lines(t, path); len(got) != 4 {
		t.Errorf("%d lines: %q", len(got), got)
	}
}

func TestDedupeSetIsBounded(t *testing.T) {
	w, path := open(t, fixedFP)
	for i := 0; i <= replog.MaxSeen; i++ { // MaxSeen+1 distinct records: the set is cleared at the last one
		_ = w.Write(entPhone, phPhone, strings.Repeat("x", i%7)+string(rune('a'+i%26))+strings.Repeat("y", i/26))
	}
	n := len(lines(t, path))
	_ = w.Write(entPhone, phPhone, "a") // i == 0, forgotten by now
	if got := len(lines(t, path)); got != n+1 {
		t.Errorf("lines %d, want %d", got, n+1)
	}
}

func TestTruncate(t *testing.T) {
	w, path := open(t, fixedFP)
	long := strings.Repeat("a", replog.MaxValue+10)
	_ = w.Write(entPhone, phPhone, long)
	// 2-byte runes: a cut at an odd offset would split one
	wide := strings.Repeat("я", replog.MaxValue)
	_ = w.Write(entPhone, phPhone2, wide)
	exact := strings.Repeat("b", replog.MaxValue)
	_ = w.Write(entPhone, "[PHONE_3]", exact)
	got := lines(t, path)
	prefix := fpFixed + ":" + entPhone + ":"
	if want := prefix + phPhone + ":" + long[:replog.MaxValue] + "..."; got[0] != want {
		t.Errorf("long value: %d bytes", len(got[0]))
	}
	if want := prefix + phPhone2 + ":" + wide[:replog.MaxValue] + "..."; got[1] != want {
		t.Errorf("wide value: %d bytes", len(got[1]))
	}
	if want := prefix + "[PHONE_3]:" + exact; got[2] != want {
		t.Errorf("value of the limit size was cut: %d bytes", len(got[2]))
	}
	if !strings.HasSuffix(got[1], "я...") {
		t.Error("cut inside a rune")
	}
	// the fingerprint is taken from the whole value, not from the cut one
	w2, path2 := open(t, func(v string) string { return strings.Repeat("f", len(v)%9) })
	_ = w2.Write(entPhone, phPhone, long)
	if got := lines(t, path2)[0]; !strings.HasPrefix(got, strings.Repeat("f", len(long)%9)+":") {
		t.Errorf("fingerprint of the cut value: %q", got[:12])
	}
}

func TestRotation(t *testing.T) {
	w, path := open(t, fixedFP)
	for i := 0; i < 400; i++ { // about 1.6 MB of distinct 4 KB values
		_ = w.Write(entPhone, phPhone, strings.Repeat("v", replog.MaxValue-4)+strings.Repeat("x", i%4)+string(rune('A'+i%26))+strings.Repeat("z", i/26))
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Errorf("no rotated file: %v", err)
	}
	if st, err := os.Stat(path); err != nil || st.Size() > 1<<20 || (runtime.GOOS != osWin && st.Mode().Perm() != 0o600) {
		t.Errorf("current file: %v %v", st, err)
	}
}

func TestNilWriter(t *testing.T) {
	var w *replog.Writer
	if w.Write(entPhone, phPhone, valPhone) != nil || w.Close() != nil {
		t.Error("nil writer must be a no-op")
	}
	off, err := replog.New("", 1, 1, nil)
	if off != nil || err != nil {
		t.Errorf("empty path: %v %v", off, err)
	}
}
