// Package autostart registers the core as a per-user service with the OS's own
// manager (#371): a systemd user unit on Linux, a launchd agent on macOS, a value
// under the user's Run key on Windows (no Windows Service: owner decision on
// #152; no logon task, which needs admin rights: owner decision on #371). No
// admin rights anywhere. Every manager only writes its file and runs the
// manager's command through a Runner, so tests drive all three on any OS.
package autostart

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// State is what the manager knows about the registration. Whether the core is
// running is not here: the service itself answers that (see cli `service status`).
type State struct {
	// Manager names the OS's manager: systemd, launchd or run-key.
	Manager string
	// Installed: the registration exists (unit, agent or Run value).
	Installed bool
	// Packaged: the registration is the package's systemd unit, which uninstall
	// only disables (the package owns the file).
	Packaged bool
	// Autostart: the core starts at login.
	Autostart bool
	// Active: the manager itself runs the core right now (systemd active, launchd
	// running). A core started by hand or detached is not active; on Windows nothing
	// runs the core after login, so it is never active.
	Active bool
}

// Manager registers and controls the core's per-user service.
type Manager interface {
	// Install registers the core (the running binary) and starts it; run twice, same result.
	Install(ctx context.Context) error
	// Uninstall stops it and removes the registration; data and settings stay.
	Uninstall(ctx context.Context) error
	// Start starts the registered service through the manager.
	Start(ctx context.Context) error
	// SetAutostart turns the start at login on or off, leaving a running core alone.
	SetAutostart(ctx context.Context, on bool) error
	State(ctx context.Context) (State, error)
}

// Runner runs a command and returns its standard output; a non-zero exit is an
// *ExitError.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// Env holds what a manager needs; New fills it for the running OS.
type Env struct {
	// Exe is the absolute path of the core binary to register.
	Exe string
	Run Runner
	// UnitDir is where the manager's file goes: ~/.config/systemd/user,
	// ~/Library/LaunchAgents. PackagedUnitDir is where a package puts its systemd
	// unit (/usr/lib/systemd/user).
	UnitDir, PackagedUnitDir string
	// LogDir receives the launchd agent's stderr (~/Library/Logs).
	LogDir string
	// UID is the macOS user id (launchd's gui/<uid> domain).
	UID int
	// Detach starts `exe serve` with no console and no link to the caller (the
	// Windows manager's Start: the Run key has nothing to run on demand).
	Detach func(exe string) error
	// ConfigDir is the development override AIPERMILER_CONFIG_DIR, carried into
	// the systemd unit and the launchd agent so the registered service uses the
	// same folder as the command that installed it; "" in normal use.
	ConfigDir string
}

// ExitError is a command that exited with a non-zero code.
type ExitError struct {
	Command string
	Code    int
	Stderr  string
}

func (e *ExitError) Error() string {
	detail := strings.TrimSpace(e.Stderr)
	if detail == "" {
		return fmt.Sprintf("%s: exit code %d", e.Command, e.Code)
	}
	return fmt.Sprintf("%s: exit code %d: %s", e.Command, e.Code, detail)
}

var (
	// ErrNotInstalled is a command that needs a registration there is not.
	ErrNotInstalled = errors.New("the service is not installed")
	// ErrTemporaryLocation is an install refused because the binary would be gone at the next login.
	ErrTemporaryLocation = errors.New("the binary runs from a temporary folder (an AppImage mount): install the core package or the core tarball, then run its service install")
)

// IsNotInstalled reports a command that needs a registration there is not.
func IsNotInstalled(err error) bool { return errors.Is(err, ErrNotInstalled) }

// IsTemporaryLocation reports an install refused because the binary would be
// gone at the next login.
func IsTemporaryLocation(err error) bool { return errors.Is(err, ErrTemporaryLocation) }

// temporaryLocation: an AppImage mounts itself under /tmp/.mount_<random>, a new
// one at every start, so a registration pointing there breaks at the next login.
func temporaryLocation(exe string) bool {
	for _, part := range strings.Split(filepath.ToSlash(exe), "/") {
		if strings.HasPrefix(part, ".mount_") {
			return true
		}
	}
	return false
}

// detachedCommand is `command serve` run from the binary's own folder: a detached
// core started from an installer, the app or a terminal must not keep the caller's
// folder as its working directory (Windows cannot delete a folder a running process
// has as its working directory; an uninstalled app's folder stayed behind, #374).
func detachedCommand(command string) *exec.Cmd {
	cmd := exec.Command(command, "serve") //nolint:gosec // command is the running core binary or its windowless build
	cmd.Dir = filepath.Dir(command)
	return cmd
}
