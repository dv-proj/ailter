//go:build windows

package tray

import (
	"syscall"
	"unsafe"

	"github.com/dv-proj/ailter/internal/vocab"
)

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
	name, err := syscall.UTF16PtrFromString(`Local\` + string(vocab.Tray))
	if err != nil {
		return nil, err
	}
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
	h, _, callErr := proc.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return nil, callErr
	}
	if callErr == syscall.ERROR_ALREADY_EXISTS {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return nil, ErrAlreadyRunning
	}
	return &Lock{h: syscall.Handle(h)}, nil
}
