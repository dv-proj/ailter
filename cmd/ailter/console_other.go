//go:build !windows

package main

// hideConsole is a no-op: only Windows tasks start with their own console.
func hideConsole() {}
