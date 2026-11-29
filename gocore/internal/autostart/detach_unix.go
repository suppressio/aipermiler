//go:build !windows

package autostart

import (
	"fmt"
	"os/exec"
	"syscall"
)

func hideWindow(*exec.Cmd) {}

// Detach starts `exe serve` in its own session, with no terminal and no link
// to the caller: the core started by `service start` when nothing is registered.
func Detach(exe string) error {
	cmd := exec.Command(exe, "serve") //nolint:gosec // exe is the running core binary
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s serve: %w", exe, err)
	}
	if err := cmd.Process.Release(); err != nil {
		return fmt.Errorf("release the service process: %w", err)
	}
	return nil
}
