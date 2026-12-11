//go:build windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type schtasks struct{}

func newScheduler() scheduler { return schtasks{} }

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

func (schtasks) Create(xml []byte) error {
	f, err := os.CreateTemp("", "ailter-task-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write(xml)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	_, err = runSchtasks("/Create", "/TN", taskName, "/XML", f.Name(), "/F")
	return err
}

func (schtasks) Run() error {
	_, err := runSchtasks("/Run", "/TN", taskName)
	return err
}

func (schtasks) End() error {
	_, err := runSchtasks("/End", "/TN", taskName)
	return err
}

func (schtasks) Delete() error {
	_, err := runSchtasks("/Delete", "/TN", taskName, "/F")
	return err
}

func (schtasks) Query() (string, error) {
	return runSchtasks("/Query", "/TN", taskName, "/FO", "CSV", "/NH")
}
