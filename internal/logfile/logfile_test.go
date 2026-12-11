package logfile_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/dv-proj/ailter/internal/logfile"
)

func TestRotationShiftsAndDropsOldest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "x.log")
	w, err := logfile.Open(path, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	chunk := func(c byte) []byte { return bytes.Repeat([]byte{c}, 700<<10) }
	for _, c := range []byte("abcd") { // each 700 KiB: every write rotates
		if _, err := w.Write(chunk(c)); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]byte{path: 'd', path + ".1": 'c', path + ".2": 'b'}
	for p, c := range want {
		b, err := os.ReadFile(p)
		if err != nil || len(b) == 0 || b[0] != c {
			t.Errorf("%s: err %v first %q", p, err, b[:min(1, len(b))])
		}
	}
	if _, err := os.Stat(path + ".3"); err == nil {
		t.Error("oldest file must be dropped")
	}
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
}

func TestConcurrentWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.log")
	w, err := logfile.Open(path, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				if _, err := w.Write(append(bytes.Repeat([]byte("x"), 1000), '\n')); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	total := 0
	for _, p := range []string{path, path + ".1", path + ".2", path + ".3"} {
		if b, err := os.ReadFile(p); err == nil {
			total += bytes.Count(b, []byte("\n"))
			if len(b)%1001 != 0 {
				t.Error("torn line")
			}
		}
	}
	if total == 0 {
		t.Error("nothing written")
	}
}

func TestWriteSurvivesFailedRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.log")
	w, err := logfile.Open(path, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if _, err := w.Write(bytes.Repeat([]byte{'a'}, 700<<10)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".1", 0o700); err != nil { // the rename target is a non-empty directory
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path+".1", "f"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := w.Write(bytes.Repeat([]byte{'b'}, 700<<10)); err != nil {
			t.Fatalf("write %d after a failed rotation: %v", i, err)
		}
	}
}
