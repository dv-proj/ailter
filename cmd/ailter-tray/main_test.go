package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	var out, errb bytes.Buffer
	if rc := run([]string{"-version"}, &out, &errb); rc != 0 || !strings.HasPrefix(out.String(), "ailter-tray ") {
		t.Fatalf("rc %d out %q err %q", rc, out.String(), errb.String())
	}
}

func TestBadFlag(t *testing.T) {
	var out, errb bytes.Buffer
	if rc := run([]string{"-nope"}, &out, &errb); rc != 2 {
		t.Fatalf("rc %d", rc)
	}
}
