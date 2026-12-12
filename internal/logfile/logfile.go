// Package logfile is an append-only file writer with size-based rotation.
package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Writer appends to a file (mode 0600) and, when a write would push the file
// over the size limit, shifts path -> path.1 -> ... -> path.<keep> (the oldest
// is dropped). It is safe for concurrent use.
type Writer struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	keep     int
	f        *os.File
	size     int64
}

// Open creates the parent directory and opens path for appending.
// keep is the number of rotated files to retain (at least 1).
func Open(path string, maxMB, keep int) (*Writer, error) {
	if keep < 1 {
		keep = 1
	}
	w := &Writer{path: path, maxBytes: int64(maxMB) << 20, keep: keep}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Writer) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	if st.Mode().IsRegular() {
		_ = f.Chmod(0o600)
	}
	w.f, w.size = f, st.Size()
	return nil
}

// rotated is the name of the n-th rotated file.
func (w *Writer) rotated(n int) string { return fmt.Sprintf("%s.%d", w.path, n) }

// rotate shifts the files. It always reopens the log afterwards, so a failed
// rename (for example a file held open on Windows) does not stop logging.
func (w *Writer) rotate() error {
	_ = w.f.Close()
	_ = os.Remove(w.rotated(w.keep))
	var first error
	for i := w.keep - 1; i >= 1; i-- {
		if err := os.Rename(w.rotated(i), w.rotated(i+1)); err != nil && !os.IsNotExist(err) && first == nil {
			first = err
		}
	}
	if err := os.Rename(w.path, w.path+".1"); err != nil && first == nil {
		first = err
	}
	if err := w.open(); err != nil {
		return err
	}
	if first != nil {
		w.size = 0 // keep appending, retry the rotation after another full file
	}
	return nil
}

// Write appends p, rotating first if it would exceed the size limit.
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

// Close closes the file.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.f.Close()
}
