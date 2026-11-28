package autostart_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/autostart"
)

const (
	runKey      = `reg add HKCU\Software\Microsoft\Windows\CurrentVersion\Run /v AIpermiler Core`
	queryRun    = `reg query HKCU\Software\Microsoft\Windows\CurrentVersion\Run /v AIpermiler Core`
	approved    = `HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	queryApprov = `reg query ` + approved + ` /v AIpermiler Core`
)

type runKeyRig struct {
	fake     *fakeRunner
	dir      string
	detached []string
	m        autostart.Manager
}

func newRunKey(t *testing.T) *runKeyRig {
	t.Helper()
	rig := &runKeyRig{fake: newFake(), dir: t.TempDir()}
	for _, name := range []string{"aipermiler-core.exe", "aipermiler-core-service.exe"} {
		if err := os.WriteFile(filepath.Join(rig.dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rig.m = autostart.NewRunKey(autostart.Env{
		Exe: filepath.Join(rig.dir, "aipermiler-core.exe"),
		Run: rig.fake,
		Detach: func(exe string) error {
			rig.detached = append(rig.detached, exe)
			return nil
		},
	})
	// No value registered yet: reg query exits 1.
	rig.fake.answer(queryRun, "ERROR: The system was unable to find the specified registry key or value.", 1)
	rig.fake.answer(queryApprov, "ERROR: The system was unable to find the specified registry key or value.", 1)
	return rig
}

func (r *runKeyRig) registered() {
	r.fake.answer(queryRun, "\r\nHKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Run\r\n    AIpermiler Core    REG_SZ    \""+
		filepath.Join(r.dir, "aipermiler-core-service.exe")+"\" serve\r\n\r\n", 0)
}

func TestRunKeyInstallWritesTheWindowlessCommand(t *testing.T) {
	t.Parallel()
	rig := newRunKey(t)
	if err := rig.m.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []string{
		runKey + ` /t REG_SZ /d "` + filepath.Join(rig.dir, "aipermiler-core-service.exe") + `" serve /f`,
		`reg delete ` + approved + ` /v AIpermiler Core /f`,
	}
	if got := rig.fake.commands(); !slices.Equal(got, want) {
		t.Fatalf("commands =\n%q\nwant\n%q", got, want)
	}
	if len(rig.detached) != 0 {
		t.Error("install started the core: the CLI starts it after install")
	}
}

func TestRunKeyInstallNeedsTheWindowlessBinary(t *testing.T) {
	t.Parallel()
	rig := newRunKey(t)
	if err := os.Remove(filepath.Join(rig.dir, "aipermiler-core-service.exe")); err != nil {
		t.Fatal(err)
	}
	err := rig.m.Install(t.Context())
	if err == nil || !strings.Contains(err.Error(), "aipermiler-core-service.exe") {
		t.Fatalf("err = %v, want the missing windowless binary named", err)
	}
	if got := rig.fake.commands(); len(got) != 0 {
		t.Errorf("commands = %q, want none", got)
	}
}

func TestRunKeyState(t *testing.T) {
	t.Parallel()
	rig := newRunKey(t)
	st, err := rig.m.State(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if st != (autostart.State{Manager: "run-key"}) {
		t.Errorf("not registered: state = %+v", st)
	}

	rig.registered()
	if st, err = rig.m.State(t.Context()); err != nil || st != (autostart.State{Manager: "run-key", Installed: true, Autostart: true}) {
		t.Errorf("registered, never disabled: state = %+v, %v", st, err)
	}

	// Settings > Apps > Startup (and our autostart off) write an odd first byte.
	rig.fake.answer(queryApprov, "\r\nHKEY_CURRENT_USER\\...\\StartupApproved\\Run\r\n    AIpermiler Core    REG_BINARY    0300000066AF9C7C5A46D901\r\n", 0)
	if st, err = rig.m.State(t.Context()); err != nil || st.Autostart {
		t.Errorf("disabled in StartupApproved: state = %+v, %v", st, err)
	}
	rig.fake.answer(queryApprov, "\r\nHKEY_CURRENT_USER\\...\\StartupApproved\\Run\r\n    AIpermiler Core    REG_BINARY    020000000000000000000000\r\n", 0)
	if st, err = rig.m.State(t.Context()); err != nil || !st.Autostart {
		t.Errorf("enabled in StartupApproved: state = %+v, %v", st, err)
	}
}

func TestRunKeyStateReportsAFailingReg(t *testing.T) {
	t.Parallel()
	rig := newRunKey(t)
	rig.fake.answer(queryRun, "", 5)
	if _, err := rig.m.State(t.Context()); err == nil {
		t.Error("reg exit 5 read as not installed")
	}
}

func TestRunKeyNeedsARegistration(t *testing.T) {
	t.Parallel()
	rig := newRunKey(t)
	for name, call := range map[string]func() error{
		"uninstall": func() error { return rig.m.Uninstall(t.Context()) },
		"start":     func() error { return rig.m.Start(t.Context()) },
		"autostart": func() error { return rig.m.SetAutostart(t.Context(), true) },
	} {
		if err := call(); !errors.Is(err, autostart.ErrNotInstalled) {
			t.Errorf("%s: err = %v, want ErrNotInstalled", name, err)
		}
	}
}

func TestRunKeyStartAutostartUninstall(t *testing.T) {
	t.Parallel()
	rig := newRunKey(t)
	rig.registered()

	if err := rig.m.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rig.detached, []string{filepath.Join(rig.dir, "aipermiler-core.exe")}) {
		t.Errorf("start detached %q", rig.detached)
	}

	if err := rig.m.SetAutostart(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if err := rig.m.SetAutostart(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if err := rig.m.Uninstall(t.Context()); err != nil {
		t.Fatal(err)
	}
	var writes []string
	for _, c := range rig.fake.commands() {
		if !strings.HasPrefix(c, "reg query") {
			writes = append(writes, c)
		}
	}
	want := []string{
		`reg add ` + approved + ` /v AIpermiler Core /t REG_BINARY /d 030000000000000000000000 /f`,
		`reg delete ` + approved + ` /v AIpermiler Core /f`,
		`reg delete HKCU\Software\Microsoft\Windows\CurrentVersion\Run /v AIpermiler Core /f`,
		`reg delete ` + approved + ` /v AIpermiler Core /f`,
	}
	if !slices.Equal(writes, want) {
		t.Errorf("writes =\n%q\nwant\n%q", writes, want)
	}
}

func TestRunKeyDeleteOfAMissingApprovalIsFine(t *testing.T) {
	t.Parallel()
	rig := newRunKey(t)
	rig.fake.answer(`reg delete `+approved, "ERROR: The system was unable to find the specified registry key or value.", 1)
	if err := rig.m.Install(t.Context()); err != nil {
		t.Errorf("install with no StartupApproved value: %v", err)
	}
}

func TestWindowlessExe(t *testing.T) {
	t.Parallel()
	if got := autostart.WindowlessExe(`C:\a b\aipermiler-core.exe`); got != `C:\a b\aipermiler-core-service.exe` {
		t.Errorf("WindowlessExe = %q", got)
	}
}
