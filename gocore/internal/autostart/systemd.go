package autostart

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// UnitName is the systemd user unit's name, the same packaged or written here.
const UnitName = "aipermiler-core.service"

type systemd struct{ env Env }

// NewSystemd returns the Linux manager: a systemd user unit. The core package
// ships it in PackagedUnitDir; otherwise (tarball, or another binary than the
// packaged one) Install writes it in UnitDir, where it overrides the packaged one.
func NewSystemd(env Env) Manager { return systemd{env} }

func (s systemd) userUnit() string     { return filepath.Join(s.env.UnitDir, UnitName) }
func (s systemd) packagedUnit() string { return filepath.Join(s.env.PackagedUnitDir, UnitName) }

func (s systemd) systemctl(ctx context.Context, args ...string) (string, error) {
	return s.env.Run.Run(ctx, "systemctl", append([]string{"--user"}, args...)...)
}

// UnitFile is the unit for a binary: restarted on failure, except when another
// core already holds the lock (exit 3).
func UnitFile(exe, configDir string) string {
	env := ""
	if configDir != "" {
		env = "Environment=" + systemdQuote("AIPERMILER_CONFIG_DIR="+configDir, false) + "\n"
	}
	return "[Unit]\n" +
		"Description=AIpermiler core service\n" +
		"Documentation=https://github.com/suppressio/aipermiler/blob/main/docs/CORE-CLI.md\n" +
		"\n[Service]\n" +
		env +
		"ExecStart=" + systemdQuote(exe, true) + " serve\n" +
		"Restart=on-failure\n" +
		"RestartSec=5\n" +
		"RestartPreventExitStatus=3\n" +
		"\n[Install]\n" +
		"WantedBy=default.target\n"
}

// systemdQuote quotes one word of a unit line: backslash and double quote
// escaped, % doubled (systemd's specifier character); on an ExecStart line $
// is doubled too (systemd expands $VAR there, not in Environment=).
func systemdQuote(word string, exec bool) string {
	pairs := []string{`\`, `\\`, `"`, `\"`, "%", "%%"}
	if exec {
		pairs = append(pairs, "$", "$$")
	}
	return `"` + strings.NewReplacer(pairs...).Replace(word) + `"`
}

// packagedFor reports whether the package's unit runs this very binary.
func (s systemd) packagedFor(exe string) bool {
	data, err := os.ReadFile(s.packagedUnit())
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "ExecStart" {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			return false
		}
		// The path may carry systemd's prefixes (- @ : + !) and quotes.
		path := strings.Trim(strings.TrimLeft(strings.Trim(fields[0], `"`), "-@:+!"), `"`)
		return sameFile(path, exe)
	}
	return false
}

func sameFile(a, b string) bool {
	if a == b {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (s systemd) Install(ctx context.Context) error {
	exe := s.env.Exe
	if temporaryLocation(exe) {
		return ErrTemporaryLocation
	}
	switch {
	case s.packagedFor(exe) && s.env.ConfigDir == "" && exists(s.userUnit()):
		// The packaged binary with a user unit left by an earlier install (tarball,
		// 0.6.x): it would override the package's unit, and the package's prerm would
		// not stop it on removal. Its enable link goes first, then the file.
		if _, err := s.systemctl(ctx, "disable", UnitName); err != nil {
			return err
		}
		if err := os.Remove(s.userUnit()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", s.userUnit(), err)
		}
		if _, err := s.systemctl(ctx, "daemon-reload"); err != nil {
			return err
		}
	case !s.packagedFor(exe) || s.env.ConfigDir != "":
		// Another binary, or the development config override (which the package's
		// unit does not carry): a user unit of its own.
		if err := writeFileAtomic(s.userUnit(), []byte(UnitFile(exe, s.env.ConfigDir))); err != nil {
			return err
		}
		if _, err := s.systemctl(ctx, "daemon-reload"); err != nil {
			return err
		}
	}
	if _, err := s.systemctl(ctx, "enable", UnitName); err != nil {
		return err
	}
	// restart, not `enable --now`: a unit that already runs (an earlier install, a
	// tarball's binary now replaced by the package's) must run the binary just
	// registered, as launchd's bootout + bootstrap does.
	_, err := s.systemctl(ctx, "restart", UnitName)
	return err
}

// installed: the user's own unit, or the package's when it runs this binary
// (a package unit that starts another binary is not ours to drive).
func (s systemd) installed() bool { return exists(s.userUnit()) || s.packagedFor(s.env.Exe) }

func (s systemd) Uninstall(ctx context.Context) error {
	if !s.installed() {
		return ErrNotInstalled
	}
	if _, err := s.systemctl(ctx, "disable", "--now", UnitName); err != nil {
		return err
	}
	if !exists(s.userUnit()) {
		return nil
	}
	if err := os.Remove(s.userUnit()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", s.userUnit(), err)
	}
	_, err := s.systemctl(ctx, "daemon-reload")
	return err
}

func (s systemd) Start(ctx context.Context) error {
	if !s.installed() {
		return ErrNotInstalled
	}
	_, err := s.systemctl(ctx, "start", UnitName)
	return err
}

func (s systemd) SetAutostart(ctx context.Context, on bool) error {
	if !s.installed() {
		return ErrNotInstalled
	}
	verb := "disable"
	if on {
		verb = "enable"
	}
	_, err := s.systemctl(ctx, verb, UnitName)
	return err
}

func (s systemd) State(ctx context.Context) (State, error) {
	state := State{Manager: "systemd", Installed: s.installed()}
	if !state.Installed {
		return state, nil
	}
	state.Packaged = !exists(s.userUnit())
	// is-enabled exits non-zero for every state but enabled: its output says
	// which. Anything else (no user manager to reach) is an error, not "off".
	out, err := s.systemctl(ctx, "is-enabled", UnitName)
	var exitErr *ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return State{}, err
	}
	answer := strings.TrimSpace(out)
	switch answer {
	case "enabled":
		state.Autostart = true
	// enabled-runtime is gone at the next boot: not a start at login.
	case "enabled-runtime", "disabled", "static", "indirect", "linked", "linked-runtime", "masked", "masked-runtime", "generated", "transient", "alias":
	default:
		if err != nil {
			return State{}, err
		}
		return State{}, fmt.Errorf("systemctl is-enabled: unexpected answer %q", answer)
	}
	// is-active exits non-zero for every state but active; its output is the state.
	activeOut, err := s.systemctl(ctx, "is-active", UnitName)
	if err != nil && !errors.As(err, &exitErr) {
		return State{}, err
	}
	switch strings.TrimSpace(activeOut) {
	case "active", "activating", "reloading":
		state.Active = true
	}
	return state, nil
}

// writeFileAtomic writes through a temporary file in the same folder, so a
// crash never leaves half a unit for the manager to read.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil { //nolint:gosec // a unit or agent file is not secret; the manager must read it
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
