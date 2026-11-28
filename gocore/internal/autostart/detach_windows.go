//go:build windows

package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

const (
	createNoWindow         = 0x08000000
	detachedProcess        = 0x00000008
	createBreakawayFromJob = 0x01000000
)

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// Detach starts the core's service with no console window and no link to the
// caller: the windowless build when it is there, otherwise the console one
// without a window. It leaves the caller's job object: the app's (libuv puts
// every child in a job killed when the app exits) or an ssh session's, so the
// core outlives them. A job that allows no breakaway refuses the flag; then
// the core starts inside it.
func Detach(exe string) error {
	command := exe
	if _, err := os.Stat(WindowlessExe(exe)); err == nil {
		command = WindowlessExe(exe)
	}
	start := func(flags uint32) (*exec.Cmd, error) {
		cmd := exec.Command(command, "serve") //nolint:gosec // command is the running core binary or its windowless build
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
		return cmd, cmd.Start()
	}
	cmd, err := start(createNoWindow | detachedProcess | createBreakawayFromJob)
	if err != nil {
		cmd, err = start(createNoWindow | detachedProcess)
	}
	if err != nil {
		return fmt.Errorf("start %s serve: %w", command, err)
	}
	if err := cmd.Process.Release(); err != nil {
		return fmt.Errorf("release the service process: %w", err)
	}
	return nil
}
