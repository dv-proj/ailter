//go:build !windows

package tray

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// ErrAlreadyRunning means another tray holds the instance lock.
var ErrAlreadyRunning = errors.New("ailter-tray is already running")

// Lock is a held single-instance lock.
type Lock struct{ f *os.File }

// Release drops the lock.
func (l *Lock) Release() {
	if l != nil && l.f != nil {
		_ = syscall.Flock(int(l.f.Fd()), syscall.LOCK_UN)
		_ = l.f.Close()
	}
}

// AcquireLock takes an flock on a file in the user runtime directory (or the
// temp directory); ErrAlreadyRunning if another copy holds it.
func AcquireLock(runtimeDir string) (*Lock, error) {
	if runtimeDir == "" {
		runtimeDir = os.TempDir()
	}
	name := "ailter-tray-" + strconv.Itoa(os.Getuid()) + ".lock"
	f, err := os.OpenFile(filepath.Join(runtimeDir, name), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrAlreadyRunning
		}
		return nil, err
	}
	return &Lock{f: f}, nil
}
