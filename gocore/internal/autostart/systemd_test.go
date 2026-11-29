package autostart_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/autostart"
)

type systemdFixture struct {
	fake     *fakeRunner
	userDir  string
	packaged string
	manager  autostart.Manager
}

func newSystemd(t *testing.T, exe string) systemdFixture {
	t.Helper()
	root := t.TempDir()
	f := systemdFixture{fake: newFake(), userDir: filepath.Join(root, "home", ".config", "systemd", "user"), packaged: filepath.Join(root, "usr", "lib", "systemd", "user")}
	f.manager = autostart.NewSystemd(autostart.Env{Exe: exe, Run: f.fake, UnitDir: f.userDir, PackagedUnitDir: f.packaged})
	return f
}

func TestSystemdInstallWritesTheUserUnitAndEnablesIt(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/home/u/apps/AI permiler/aipermiler-core")
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(f.userDir, "aipermiler-core.service"))
	if err != nil {
		t.Fatal(err)
	}
	unit := string(data)
	for _, line := range []string{
		`ExecStart="/home/u/apps/AI permiler/aipermiler-core" serve`,
		"Restart=on-failure",
		"RestartPreventExitStatus=3",
		"WantedBy=default.target",
	} {
		if !strings.Contains(unit, line+"\n") {
			t.Errorf("unit has no %q:\n%s", line, unit)
		}
	}
	want := []string{"systemctl --user daemon-reload", "systemctl --user enable aipermiler-core.service", "systemctl --user restart aipermiler-core.service"}
	if got := f.fake.commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
	// Idempotent: the same file, the same commands.
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(filepath.Join(f.userDir, "aipermiler-core.service"))
	if string(again) != unit {
		t.Error("a second install changed the unit")
	}
	if got := f.fake.commands(); !slices.Equal(got, append(want, want...)) {
		t.Errorf("second install commands = %q", got)
	}
}

func TestSystemdUnitCarriesTheConfigOverride(t *testing.T) {
	t.Parallel()
	if unit := autostart.UnitFile("/x/aipermiler-core", "/tmp/dev 1"); !strings.Contains(unit, `Environment="AIPERMILER_CONFIG_DIR=/tmp/dev 1"`+"\n") {
		t.Errorf("unit:\n%s", unit)
	}
	if unit := autostart.UnitFile("/x/aipermiler-core", ""); strings.Contains(unit, "Environment") {
		t.Errorf("no override, unit:\n%s", unit)
	}
}

func TestSystemdExecStartEscaping(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, `/opt/50%/$HOME/a"b\c`)
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(f.userDir, "aipermiler-core.service"))
	if want := `ExecStart="/opt/50%%/$$HOME/a\"b\\c" serve`; !strings.Contains(string(data), want+"\n") {
		t.Errorf("unit has no %q:\n%s", want, data)
	}
}

func TestSystemdInstallUsesThePackagedUnitForThePackagedBinary(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/usr/bin/aipermiler-core")
	writePackaged(t, f.packaged)
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.userDir, "aipermiler-core.service")); !os.IsNotExist(err) {
		t.Errorf("a user unit was written next to the packaged one: %v", err)
	}
	want := []string{"systemctl --user enable aipermiler-core.service", "systemctl --user restart aipermiler-core.service"}
	if got := f.fake.commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
}

func TestSystemdInstallOfAnotherBinaryOverridesThePackagedUnit(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/home/u/core/aipermiler-core")
	writePackaged(t, f.packaged)
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(f.userDir, "aipermiler-core.service"))
	if err != nil || !strings.Contains(string(data), `ExecStart="/home/u/core/aipermiler-core" serve`) {
		t.Fatalf("user unit = %q, %v", data, err)
	}
}

func TestSystemdRefusesATemporaryAppImageMount(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/tmp/.mount_AIpermXYZ/resources/core/aipermiler-core")
	if err := f.manager.Install(t.Context()); !autostart.IsTemporaryLocation(err) {
		t.Fatalf("err = %v, want a temporary location error", err)
	}
	if got := f.fake.commands(); len(got) != 0 {
		t.Errorf("commands ran: %q", got)
	}
}

func TestSystemdState(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/home/u/core/aipermiler-core")
	state, err := f.manager.State(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if state != (autostart.State{Manager: "systemd"}) {
		t.Errorf("no unit: state = %+v", state)
	}
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.fake.answer("systemctl --user is-enabled", "enabled\n", 0)
	if state, _ = f.manager.State(t.Context()); state != (autostart.State{Manager: "systemd", Installed: true, Autostart: true}) {
		t.Errorf("enabled: state = %+v", state)
	}
	f.fake.answer("systemctl --user is-enabled", "disabled\n", 1)
	if state, _ = f.manager.State(t.Context()); state != (autostart.State{Manager: "systemd", Installed: true}) {
		t.Errorf("disabled: state = %+v", state)
	}
	// A runtime enable is gone at the next boot: not a start at login.
	f.fake.answer("systemctl --user is-enabled", "enabled-runtime\n", 0)
	if state, _ = f.manager.State(t.Context()); state.Autostart {
		t.Errorf("enabled-runtime: state = %+v", state)
	}
}

func TestSystemdPackagedState(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/usr/bin/aipermiler-core")
	writePackaged(t, f.packaged)
	f.fake.answer("systemctl --user is-enabled", "disabled\n", 1)
	state, err := f.manager.State(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if state != (autostart.State{Manager: "systemd", Installed: true, Packaged: true}) {
		t.Errorf("state = %+v", state)
	}
}

func TestSystemdUninstall(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/home/u/core/aipermiler-core")
	if err := f.manager.Uninstall(t.Context()); !autostart.IsNotInstalled(err) {
		t.Fatalf("nothing installed: err = %v", err)
	}
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := len(f.fake.commands())
	if err := f.manager.Uninstall(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.userDir, "aipermiler-core.service")); !os.IsNotExist(err) {
		t.Errorf("unit left: %v", err)
	}
	want := []string{"systemctl --user disable --now aipermiler-core.service", "systemctl --user daemon-reload"}
	if got := f.fake.commands()[before:]; !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
}

func TestSystemdUninstallOfThePackagedUnitOnlyDisablesIt(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/usr/bin/aipermiler-core")
	writePackaged(t, f.packaged)
	if err := f.manager.Uninstall(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []string{"systemctl --user disable --now aipermiler-core.service"}
	if got := f.fake.commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(f.packaged, "aipermiler-core.service")); err != nil {
		t.Errorf("the packaged unit is the package's: %v", err)
	}
}

func TestSystemdStartAndAutostart(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/home/u/core/aipermiler-core")
	if err := f.manager.Start(t.Context()); !autostart.IsNotInstalled(err) {
		t.Fatalf("start without unit: err = %v", err)
	}
	if err := f.manager.SetAutostart(t.Context(), true); !autostart.IsNotInstalled(err) {
		t.Fatalf("autostart without unit: err = %v", err)
	}
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := len(f.fake.commands())
	for _, step := range []func() error{
		func() error { return f.manager.Start(t.Context()) },
		func() error { return f.manager.SetAutostart(t.Context(), false) },
		func() error { return f.manager.SetAutostart(t.Context(), true) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"systemctl --user start aipermiler-core.service",
		"systemctl --user disable aipermiler-core.service",
		"systemctl --user enable aipermiler-core.service",
	}
	if got := f.fake.commands()[before:]; !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
}

func TestSystemdFailureCarriesTheCommandOutput(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/home/u/core/aipermiler-core")
	f.fake.answer("systemctl --user enable", "Failed to connect to bus: No medium found", 1)
	err := f.manager.Install(t.Context())
	if err == nil || !strings.Contains(err.Error(), "Failed to connect to bus") {
		t.Fatalf("err = %v", err)
	}
}

func writePackaged(t *testing.T, dir string) {
	t.Helper()
	writePackagedExec(t, dir, "ExecStart=/usr/bin/aipermiler-core serve")
}

func writePackagedExec(t *testing.T, dir, execStart string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	unit := "[Service]\n" + execStart + "\n"
	if err := os.WriteFile(filepath.Join(dir, "aipermiler-core.service"), []byte(unit), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSystemdPackagedUnitExecStartForms(t *testing.T) {
	t.Parallel()
	for _, line := range []string{
		`ExecStart = -/usr/bin/aipermiler-core serve`,
		`ExecStart="/usr/bin/aipermiler-core" serve`,
		`ExecStart=@/usr/bin/aipermiler-core aipermiler-core serve`,
		`ExecStart=:+/usr/bin/aipermiler-core serve`,
	} {
		f := newSystemd(t, "/usr/bin/aipermiler-core")
		writePackagedExec(t, f.packaged, line)
		f.fake.answer("systemctl --user is-enabled", "enabled\n", 0)
		if st, err := f.manager.State(t.Context()); err != nil || !st.Packaged {
			t.Errorf("%s: state = %+v, %v; want packaged", line, st, err)
		}
	}
}

func TestSystemdPackagedUnitOfAnotherBinaryIsNotOurs(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/home/u/core/aipermiler-core")
	writePackaged(t, f.packaged)
	st, err := f.manager.State(t.Context())
	if err != nil || st != (autostart.State{Manager: "systemd"}) {
		t.Errorf("state = %+v, %v; want not installed", st, err)
	}
	for name, call := range map[string]func() error{
		"start":     func() error { return f.manager.Start(t.Context()) },
		"autostart": func() error { return f.manager.SetAutostart(t.Context(), true) },
		"uninstall": func() error { return f.manager.Uninstall(t.Context()) },
	} {
		if err := call(); !autostart.IsNotInstalled(err) {
			t.Errorf("%s: err = %v, want not installed", name, err)
		}
	}
	if got := f.fake.commands(); len(got) != 0 {
		t.Errorf("the package's unit was driven: %q", got)
	}
}

func TestSystemdStateReportsAnUnreachableManager(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/home/u/core/aipermiler-core")
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.fake.answer("systemctl --user is-enabled", "Failed to connect to bus: No medium found", 1)
	if _, err := f.manager.State(t.Context()); err == nil {
		t.Error("a bus failure read as start at login off")
	}
}

// The core package ships this unit (#373): it must be the one `service install` would
// write for /usr/bin/aipermiler-core, so packagedFor recognises it.
func TestPackagedUnitFileMatchesTheGeneratedOne(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "build", "linux", "aipermiler-core.service"))
	if err != nil {
		t.Fatal(err)
	}
	if want := autostart.UnitFile("/usr/bin/aipermiler-core", ""); string(data) != want {
		t.Errorf("build/linux/aipermiler-core.service =\n%s\nwant\n%s", data, want)
	}
}

// Active: systemd itself runs the core (#373: a core started by hand next to the
// package's unit is not, and install must stop it first).
func TestSystemdActive(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/home/u/core/aipermiler-core")
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.fake.answer("systemctl --user is-enabled", "enabled\n", 0)
	for out, want := range map[string]bool{"active\n": true, "activating\n": true, "reloading\n": true, "inactive\n": false, "failed\n": false} {
		code := 0
		if !want {
			code = 3
		}
		f.fake.answer("systemctl --user is-active", out, code)
		if st, err := f.manager.State(t.Context()); err != nil || st.Active != want {
			t.Errorf("is-active %q: state = %+v, %v", out, st, err)
		}
	}
}

// A user unit left by an earlier `service install` (tarball, 0.6.x) would override the
// package's: installing the packaged binary removes it, so the package's unit runs and
// the package's prerm stops it on removal (#373 review).
func TestSystemdInstallOfThePackagedBinaryReplacesAnOldUserUnit(t *testing.T) {
	t.Parallel()
	f := newSystemd(t, "/usr/bin/aipermiler-core")
	writePackaged(t, f.packaged)
	user := filepath.Join(f.userDir, "aipermiler-core.service")
	if err := os.MkdirAll(f.userDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(user, []byte(autostart.UnitFile("/home/u/.local/bin/aipermiler-core", "")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.manager.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(user); !os.IsNotExist(err) {
		t.Errorf("the old user unit is still there: %v", err)
	}
	want := []string{"systemctl --user disable aipermiler-core.service", "systemctl --user daemon-reload", "systemctl --user enable aipermiler-core.service", "systemctl --user restart aipermiler-core.service"}
	if got := f.fake.commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
	f.fake.answer("systemctl --user is-enabled", "enabled\n", 0)
	if st, err := f.manager.State(t.Context()); err != nil || !st.Packaged {
		t.Errorf("state = %+v, %v; want packaged", st, err)
	}
}
