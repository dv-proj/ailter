//go:build windows

package tray

import (
	"os/exec"
	"syscall"
)

// Process creation flags, see CreateProcess.
const (
	createNoWindow       = 0x08000000
	detachedProcess      = 0x00000008
	createNewProcessGrp  = 0x00000200 // syscall.CREATE_NEW_PROCESS_GROUP
	detachedCreationFlag = createNoWindow | detachedProcess | createNewProcessGrp
)

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: detachedCreationFlag}
}
