//go:build windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// argTaskName is the schtasks switch that names the task.
const argTaskName = "/TN"

// schtasks drives one named Task Scheduler task.
type schtasks struct{ name string }

func newScheduler(name string) scheduler { return schtasks{name: name} }

func runSchtasks(args ...string) (string, error) {
	var buf bytes.Buffer
	c := exec.Command("schtasks", args...)
	c.Stdout, c.Stderr = &buf, &buf
	err := c.Run()
	out := buf.String()
	if err != nil {
		return out, fmt.Errorf("schtasks %s: %w: %s", args[0], err, strings.TrimSpace(out))
	}
	return out, nil
}

func (t schtasks) Create(xml []byte) error {
	f, err := os.CreateTemp("", "ailter-task-*.xml")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, werr := f.Write(xml)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	_, err = runSchtasks("/Create", argTaskName, t.name, "/XML", f.Name(), "/F")
	return err
}

func (t schtasks) Run() error {
	_, err := runSchtasks("/Run", argTaskName, t.name)
	return err
}

func (t schtasks) End() error {
	_, err := runSchtasks("/End", argTaskName, t.name)
	return err
}

func (t schtasks) Delete() error {
	_, err := runSchtasks("/Delete", argTaskName, t.name, "/F")
	return err
}

func (t schtasks) Query() (string, error) {
	return runSchtasks("/Query", argTaskName, t.name, "/FO", "CSV", "/NH")
}
