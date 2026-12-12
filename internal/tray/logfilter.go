package tray

import (
	"bytes"
	"io"
	"sync"
)

// NoHostNotice is written once when the tray library reports that it could
// not register with a StatusNotifier host.
const NoHostNotice = "ailter-tray: no StatusNotifier host on the session bus; the icon appears once a tray host starts\n"

// LogFilter passes the log through to W and adds NoHostNotice the first time
// the systray library complains that registration failed.
type LogFilter struct {
	W    io.Writer
	once sync.Once
}

// Write implements io.Writer.
func (f *LogFilter) Write(p []byte) (int, error) {
	n, err := f.W.Write(p)
	if bytes.Contains(p, []byte("failed to register:")) {
		f.once.Do(func() { _, _ = io.WriteString(f.W, NoHostNotice) })
	}
	return n, err
}
