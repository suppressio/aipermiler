package autostart

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// ExecRunner runs real commands, with no shell.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	hideWindow(cmd)
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		detail := stderr.String()
		if detail == "" {
			detail = stdout.String()
		}
		return stdout.String(), &ExitError{Command: name, Code: exitErr.ExitCode(), Stderr: detail}
	}
	if err != nil {
		return "", fmt.Errorf("run %s: %w", name, err)
	}
	return stdout.String(), nil
}

// Executable is the running binary's absolute path, symlinks resolved.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate the running binary: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

// New returns the manager of the running OS for the running binary.
func New() (Manager, error) {
	exe, err := Executable()
	if err != nil {
		return nil, err
	}
	env := Env{Exe: exe, Run: ExecRunner{}, ConfigDir: os.Getenv("AIPERMILER_CONFIG_DIR")}
	switch runtime.GOOS {
	case "linux":
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" || !filepath.IsAbs(base) {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, fmt.Errorf("locate the home folder: %w", err)
			}
			base = filepath.Join(home, ".config")
		}
		env.UnitDir = filepath.Join(base, "systemd", "user")
		env.PackagedUnitDir = "/usr/lib/systemd/user"
		return NewSystemd(env), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("locate the home folder: %w", err)
		}
		env.UnitDir = filepath.Join(home, "Library", "LaunchAgents")
		env.LogDir = filepath.Join(home, "Library", "Logs")
		env.UID = os.Getuid()
		return NewLaunchd(env), nil
	case "windows":
		env.Detach = Detach
		return NewRunKey(env), nil
	default:
		return nil, fmt.Errorf("no service manager supported on %s", runtime.GOOS)
	}
}
