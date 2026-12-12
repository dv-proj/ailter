package tray

import (
	"errors"

	"github.com/dv-proj/ailter/internal/vocab"
)

// ErrAlreadyRunning means another tray holds the single-instance lock (a file
// lock on Unix, a named mutex on Windows).
var ErrAlreadyRunning = errors.New(string(vocab.Tray) + " is already running")
