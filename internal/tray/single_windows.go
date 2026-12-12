//go:build windows

package tray

import (
	"errors"
	"syscall"
	"unsafe"
)

// ErrAlreadyRunning means another tray holds the instance mutex.
var ErrAlreadyRunning = errors.New("ailter-tray is already running")

const errorAlreadyExists syscall.Errno = 183

// Lock is a held single-instance mutex.
type Lock struct{ h syscall.Handle }

// Release closes the mutex handle.
func (l *Lock) Release() {
	if l != nil && l.h != 0 {
		_ = syscall.CloseHandle(l.h)
	}
}

// AcquireLock creates the named mutex of the current session; the argument is
// unused on Windows. ErrAlreadyRunning if another copy owns it.
func AcquireLock(string) (*Lock, error) {
	name, err := syscall.UTF16PtrFromString(`Local\ailter-tray`)
	if err != nil {
		return nil, err
	}
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
	h, _, callErr := proc.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return nil, callErr
	}
	if callErr == errorAlreadyExists {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return nil, ErrAlreadyRunning
	}
	return &Lock{h: syscall.Handle(h)}, nil
}
