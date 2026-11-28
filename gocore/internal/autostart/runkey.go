package autostart

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

const (
	// RunValue is the value's name under the Run key, also the name Windows
	// shows in Settings > Apps > Startup and in Task Manager.
	RunValue = "AIpermiler Core"
	runKey   = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	// approvedKey is where Settings > Apps > Startup and Task Manager record a
	// Run entry turned off: a binary value whose first byte is odd (03) when
	// disabled. No value means enabled.
	approvedKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	disabledBin = "030000000000000000000000"
)

type runKeyManager struct{ env Env }

// NewRunKey returns the Windows manager: a value under the user's Run key that
// starts the windowless build (<name>-service.exe serve) at login. A standard
// user can write it (a Task Scheduler logon task needs admin rights, verified
// on Windows 11: owner decision on #371). The start at login is turned off the
// way Settings > Apps > Startup does it, so both show the same state. Windows
// does not restart a core that exits: the next login or `service start` does.
func NewRunKey(env Env) Manager { return runKeyManager{env} }

// WindowlessExe is the windowless build next to a core binary.
func WindowlessExe(exe string) string {
	return strings.TrimSuffix(exe, filepath.Ext(exe)) + "-service.exe"
}

func (r runKeyManager) reg(ctx context.Context, args ...string) (string, error) {
	return r.env.Run.Run(ctx, "reg", args...)
}

// query returns the value's data line ("REG_SZ  data"), or "" when the value is
// missing. reg exits 1 for a missing value; any other failure is an error.
func (r runKeyManager) query(ctx context.Context, key string) (string, error) {
	out, err := r.reg(ctx, "query", key, "/v", RunValue)
	var exitErr *ExitError
	if errors.As(err, &exitErr) && exitErr.Code == 1 {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, "REG_"); i >= 0 && strings.HasPrefix(strings.TrimSpace(line), RunValue) {
			return strings.TrimSpace(line[i:]), nil
		}
	}
	return "", nil
}

// deleteApproval removes the Startup "disabled" mark; a missing one is fine.
func (r runKeyManager) deleteApproval(ctx context.Context) error {
	_, err := r.reg(ctx, "delete", approvedKey, "/v", RunValue, "/f")
	var exitErr *ExitError
	if errors.As(err, &exitErr) && exitErr.Code == 1 {
		return nil
	}
	return err
}

func (r runKeyManager) installed(ctx context.Context) error {
	data, err := r.query(ctx, runKey)
	if err != nil {
		return err
	}
	if data == "" {
		return ErrNotInstalled
	}
	return nil
}

// Install writes the Run value and clears a Startup "disabled" mark. Starting
// the core is the caller's (service install starts it right after).
func (r runKeyManager) Install(ctx context.Context) error {
	if temporaryLocation(r.env.Exe) {
		return ErrTemporaryLocation
	}
	command := WindowlessExe(r.env.Exe)
	if !exists(command) {
		return fmt.Errorf("%s not found next to the core: the start at login runs it so that no console window opens", filepath.Base(command))
	}
	if _, err := r.reg(ctx, "add", runKey, "/v", RunValue, "/t", "REG_SZ", "/d", `"`+command+`" serve`, "/f"); err != nil {
		return err
	}
	return r.deleteApproval(ctx)
}

func (r runKeyManager) Uninstall(ctx context.Context) error {
	if err := r.installed(ctx); err != nil {
		return err
	}
	if _, err := r.reg(ctx, "delete", runKey, "/v", RunValue, "/f"); err != nil {
		return err
	}
	return r.deleteApproval(ctx)
}

// Start starts the core detached, as the login would.
func (r runKeyManager) Start(ctx context.Context) error {
	if err := r.installed(ctx); err != nil {
		return err
	}
	return r.env.Detach(r.env.Exe)
}

func (r runKeyManager) SetAutostart(ctx context.Context, on bool) error {
	if err := r.installed(ctx); err != nil {
		return err
	}
	if on {
		return r.deleteApproval(ctx)
	}
	_, err := r.reg(ctx, "add", approvedKey, "/v", RunValue, "/t", "REG_BINARY", "/d", disabledBin, "/f")
	return err
}

func (r runKeyManager) State(ctx context.Context) (State, error) {
	data, err := r.query(ctx, runKey)
	if err != nil || data == "" {
		return State{Manager: "run-key"}, err
	}
	approval, err := r.query(ctx, approvedKey)
	if err != nil {
		return State{}, err
	}
	return State{Manager: "run-key", Installed: true, Autostart: !disabledMark(approval)}, nil
}

// disabledMark reads a StartupApproved value ("REG_BINARY  03…"): an odd first
// byte is an entry turned off.
func disabledMark(data string) bool {
	fields := strings.Fields(data)
	if len(fields) < 2 || len(fields[1]) < 2 {
		return false
	}
	var first byte
	if _, err := fmt.Sscanf(fields[1][:2], "%02x", &first); err != nil {
		return false
	}
	return first&1 == 1
}
