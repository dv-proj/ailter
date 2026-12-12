//go:build !windows

package main

// newScheduler returns nil: Task Scheduler exists only on Windows.
func newScheduler(name string) scheduler { return nil }
