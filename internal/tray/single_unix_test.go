//go:build !windows

package tray_test

import (
	"errors"
	"testing"

	"github.com/dv-proj/ailter/internal/tray"
)

func TestAcquireLock(t *testing.T) {
	dir := t.TempDir()
	l1, err := tray.AcquireLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tray.AcquireLock(dir); !errors.Is(err, tray.ErrAlreadyRunning) {
		t.Fatalf("second: %v", err)
	}
	l1.Release()
	l2, err := tray.AcquireLock(dir)
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	l2.Release()
	var nilLock *tray.Lock
	nilLock.Release()
}
