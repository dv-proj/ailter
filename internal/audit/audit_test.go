package audit_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/audit"
	"github.com/dv-proj/ailter/internal/mode"
)

// Acceptance 35 (file level): mode 0600, fp stable within a process, different after a restart.
func TestFileModeAndFingerprint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "audit.jsonl")
	w, err := audit.New(path, 1, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	st, err := os.Stat(path)
	if err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
		t.Fatalf("mode %v err %v", st.Mode(), err)
	}
	a, b := w.Fingerprint(secretWord), w.Fingerprint(secretWord)
	if len(a) != 8 || a != b || a == w.Fingerprint(otherWord) {
		t.Errorf("fp %q %q", a, b)
	}
	w2, _ := audit.New(filepath.Join(t.TempDir(), "x.jsonl"), 1, true, true)
	defer w2.Close()
	if w2.Fingerprint(secretWord) == a {
		t.Error("fp equal across writers")
	}
	if off, _ := audit.New("", 1, true, true); off != nil || off.Fingerprint("x") != "" || off.Write(audit.Record{}) != nil {
		t.Error("nil writer must be a no-op")
	}
	nofp, _ := audit.New(filepath.Join(t.TempDir(), "n.jsonl"), 1, false, false)
	defer nofp.Close()
	if nofp.Fingerprint("x") != "" || nofp.FingerprintFunc() != nil {
		t.Error("fingerprint must be off")
	}
}

func TestRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.jsonl")
	w, err := audit.New(path, 1, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	rec := audit.Record{Req: "r", Method: "POST", Path: "/" + strings.Repeat("p", 1000), Mode: mode.Enforce, Outcome: audit.OutcomeForwarded}
	for i := 0; i < 2500; i++ {
		if err := w.Write(rec); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Errorf("no rotated file: %v", err)
	}
	if st, _ := os.Stat(path); st == nil || st.Size() > 1<<20 {
		t.Errorf("current file too big: %v", st)
	}
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("mode after rotation %v", st.Mode())
	}
}

func TestOutcomeString(t *testing.T) {
	for o, want := range map[audit.Outcome]string{
		audit.OutcomeForwarded: "forwarded", audit.OutcomeBlocked: "blocked",
		audit.OutcomeDryRun: "dry_run", audit.OutcomeError: "error",
	} {
		if o.String() != want {
			t.Errorf("%q, want %q", o.String(), want)
		}
	}
}

func TestNewFingerprint(t *testing.T) {
	a, err := audit.NewFingerprint()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := audit.NewFingerprint()
	first, again := a(secretWord), a(secretWord)
	if len(first) != 8 || first != again || first == a(otherWord) || first == b(secretWord) {
		t.Errorf("fingerprints %q %q %q", first, a(otherWord), b(secretWord))
	}
}
