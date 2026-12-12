//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

const swHide = 0

// hideConsole detaches the process from its console, hiding the window first
// when this process is the only one attached to it (a logon task); a console
// shared with a shell is left alone.
func hideConsole() {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	getWindow := k32.NewProc("GetConsoleWindow")
	list := k32.NewProc("GetConsoleProcessList")
	var pids [2]uint32
	n, _, _ := list.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if n != 1 {
		return // no console (0), or shared with other processes
	}
	if hwnd, _, _ := getWindow.Call(); hwnd != 0 {
		_, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("ShowWindow").Call(hwnd, swHide)
	}
	_, _, _ = k32.NewProc("FreeConsole").Call()
}
