package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/autostart"
	"github.com/suppressio/aipermiler/gocore/internal/cli"
	"github.com/suppressio/aipermiler/gocore/internal/provider"
	"github.com/suppressio/aipermiler/gocore/internal/service"
)

// fakeManager is the OS's service manager in memory; Start (and the detached
// start) run a real service in this process, on the test's config folder.
type fakeManager struct {
	mu         sync.Mutex
	t          *testing.T
	dir        string
	state      autostart.State
	installErr error
	calls      []string
	starts     int
}

func (m *fakeManager) record(call string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, call)
}

func (m *fakeManager) Install(context.Context) error {
	m.record("install")
	if m.installErr != nil {
		return m.installErr
	}
	m.mu.Lock()
	m.state.Installed, m.state.Autostart = true, true
	m.mu.Unlock()
	return nil
}

func (m *fakeManager) Uninstall(context.Context) error {
	m.record("uninstall")
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.Installed, m.state.Autostart = false, false
	return nil
}

func (m *fakeManager) Start(context.Context) error {
	m.record("start")
	m.mu.Lock()
	m.state.Active = true
	m.mu.Unlock()
	m.runService()
	return nil
}

func (m *fakeManager) SetAutostart(_ context.Context, on bool) error {
	m.record("autostart")
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.state.Installed {
		return autostart.ErrNotInstalled
	}
	m.state.Autostart = on
	return nil
}

func (m *fakeManager) State(context.Context) (autostart.State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state, nil
}

// runService starts a real service on the folder, stopped with the test.
func (m *fakeManager) runService() {
	m.mu.Lock()
	m.starts++
	m.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = service.Run(ctx, service.Options{Dir: m.dir, Version: "9.9.9", ContractVersion: 1})
	}()
	m.t.Cleanup(func() { cancel(); <-done })
}

func newManager(t *testing.T) *fakeManager {
	t.Helper()
	// The caller sets AIPERMILER_CONFIG_DIR to m.dir: t.Setenv in the test itself
	// keeps it sequential, as paralleltest checks.
	return &fakeManager{t: t, dir: t.TempDir(), state: autostart.State{Manager: "systemd"}}
}

func runSvc(t *testing.T, m *fakeManager, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := cli.Env{
		Providers: provider.Registry{}, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Context: t.Context(),
		ServiceManager: m, Detach: func() error { m.record("detach"); m.runService(); return nil },
	}
	code = cli.RunWith(env, append([]string{"service"}, args...))
	return code, out.String(), errOut.String()
}

type statusDoc struct {
	SchemaVersion int     `json:"schemaVersion"`
	Manager       string  `json:"manager"`
	Installed     bool    `json:"installed"`
	Packaged      bool    `json:"packaged"`
	Autostart     bool    `json:"autostart"`
	Running       bool    `json:"running"`
	Answering     bool    `json:"answering"`
	Version       *string `json:"version"`
	Address       *string `json:"address"`
}

func status(t *testing.T, m *fakeManager) (int, statusDoc) {
	t.Helper()
	code, out, _ := runSvc(t, m, "status", "--json")
	var doc statusDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("status output %q: %v", out, err)
	}
	return code, doc
}

func TestServiceExitCodesAreDistinct(t *testing.T) {
	t.Parallel()
	codes := map[int]string{cli.ExitOK: "ok", cli.ExitProviderError: "error", cli.ExitUsage: "usage", cli.ExitAlreadyRunning: "already running", cli.ExitNotRunning: "not running", cli.ExitStopTimeout: "timeout", cli.ExitNotInstalled: "not installed"}
	if len(codes) != 7 {
		t.Fatalf("exit codes collide: %v", codes)
	}
}

func TestServiceStatusNotInstalledNotRunning(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	code, doc := status(t, m)
	if code != cli.ExitNotRunning {
		t.Errorf("exit = %d, want %d", code, cli.ExitNotRunning)
	}
	if doc != (statusDoc{SchemaVersion: 1, Manager: "systemd"}) {
		t.Errorf("doc = %+v", doc)
	}
	code, out, _ := runSvc(t, m, "status")
	if code != cli.ExitNotRunning || !strings.Contains(out, "not installed") || !strings.Contains(out, "not running") {
		t.Errorf("text: exit = %d, out = %q", code, out)
	}
}

func TestServiceInstallStartsAndStatusSeesIt(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	code, out, errOut := runSvc(t, m, "install", "--json")
	if code != cli.ExitOK || out != `{"schemaVersion":1,"status":"running"}`+"\n" {
		t.Fatalf("install: exit = %d, out = %q, err = %q", code, out, errOut)
	}
	code, doc := status(t, m)
	if code != cli.ExitOK || !doc.Installed || !doc.Autostart || !doc.Running || !doc.Answering || doc.Version == nil || *doc.Version != "9.9.9" || doc.Address == nil || !strings.HasPrefix(*doc.Address, "127.0.0.1:") {
		t.Errorf("status after install: exit = %d, doc = %+v", code, doc)
	}
	// Idempotent: a second install with the service up registers again, starts nothing.
	if code, _, _ := runSvc(t, m, "install"); code != cli.ExitOK {
		t.Errorf("second install exit = %d", code)
	}
	if m.starts != 1 {
		t.Errorf("services started = %d, want 1", m.starts)
	}
}

func TestServiceInstallFailure(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	m.installErr = autostart.ErrTemporaryLocation
	code, out, _ := runSvc(t, m, "install", "--json")
	if code != cli.ExitProviderError || !strings.Contains(out, "AppImage") {
		t.Errorf("exit = %d, out = %q", code, out)
	}
}

func TestServiceStartWithoutRegistrationRunsItDetached(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	code, out, _ := runSvc(t, m, "start", "--json")
	if code != cli.ExitOK || out != `{"schemaVersion":1,"status":"running"}`+"\n" {
		t.Fatalf("start: exit = %d, out = %q", code, out)
	}
	if strings.Join(m.calls, ",") != "detach" {
		t.Errorf("calls = %v", m.calls)
	}
	// Already running: nothing more is started, a core started by hand counts.
	if code, _, _ := runSvc(t, m, "start"); code != cli.ExitOK || m.starts != 1 {
		t.Errorf("second start: exit = %d, starts = %d", code, m.starts)
	}
	_, doc := status(t, m)
	if doc.Installed || !doc.Running {
		t.Errorf("hand-started core: %+v", doc)
	}
}

func TestServiceStartThroughTheManager(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	m.state.Installed = true
	if code, _, _ := runSvc(t, m, "start"); code != cli.ExitOK {
		t.Fatalf("exit = %d", code)
	}
	if strings.Join(m.calls, ",") != "start" {
		t.Errorf("calls = %v", m.calls)
	}
}

func TestServiceStartTimeout(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	var out, errOut bytes.Buffer
	env := cli.Env{
		Providers: provider.Registry{}, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Context: t.Context(),
		ServiceManager: m, Detach: func() error { return nil }, // starts nothing
	}
	code := cli.RunWith(env, []string{"service", "start", "--json", "--timeout", "300ms"})
	if code != cli.ExitStopTimeout || out.String() != `{"schemaVersion":1,"status":"timeout"}`+"\n" {
		t.Errorf("exit = %d, out = %q", code, out.String())
	}
}

func TestServiceUninstall(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	if code, out, _ := runSvc(t, m, "uninstall", "--json"); code != cli.ExitNotInstalled || out != `{"schemaVersion":1,"status":"not_installed"}`+"\n" {
		t.Fatalf("nothing installed: exit = %d, out = %q", code, out)
	}
	if code, _, _ := runSvc(t, m, "install"); code != cli.ExitOK {
		t.Fatal("install failed")
	}
	code, out, _ := runSvc(t, m, "uninstall", "--json")
	if code != cli.ExitOK || out != `{"schemaVersion":1,"status":"uninstalled"}`+"\n" {
		t.Fatalf("uninstall: exit = %d, out = %q", code, out)
	}
	code, doc := status(t, m)
	if code != cli.ExitNotRunning || doc.Installed || doc.Running {
		t.Errorf("after uninstall: exit = %d, doc = %+v", code, doc)
	}
}

func TestServiceAutostart(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	if code, out, _ := runSvc(t, m, "autostart", "off", "--json"); code != cli.ExitNotInstalled || !strings.Contains(out, "not_installed") {
		t.Fatalf("not installed: exit = %d, out = %q", code, out)
	}
	m.state.Installed, m.state.Autostart = true, true
	if code, out, _ := runSvc(t, m, "autostart", "off", "--json"); code != cli.ExitOK || out != `{"schemaVersion":1,"status":"off"}`+"\n" {
		t.Fatalf("off: exit = %d, out = %q", code, out)
	}
	if m.state.Autostart {
		t.Error("still on")
	}
	if code, _, _ := runSvc(t, m, "autostart", "on"); code != cli.ExitOK || !m.state.Autostart {
		t.Errorf("on: exit = %d", code)
	}
	// Flags may come before on/off too.
	if code, out, _ := runSvc(t, m, "autostart", "--json", "off"); code != cli.ExitOK || out != `{"schemaVersion":1,"status":"off"}`+"\n" {
		t.Errorf("--json off: exit = %d, out = %q", code, out)
	}
	for _, args := range [][]string{{"autostart"}, {"autostart", "maybe"}, {"autostart", "on", "extra"}} {
		if code, _, _ := runSvc(t, m, args...); code != cli.ExitUsage {
			t.Errorf("%v: exit = %d, want usage", args, code)
		}
	}
}

func TestServiceUnknownAction(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	for _, args := range [][]string{{}, {"restart"}, {"status", "extra"}, {"start", "--timeout", "0s"}} {
		if code, _, _ := runSvc(t, m, args...); code != cli.ExitUsage {
			t.Errorf("%v: exit = %d, want usage", args, code)
		}
	}
}

// A core started outside the manager (a detached `service start`) holds the
// lock: install stops it first, so the manager's own core starts (systemd would
// otherwise see its serve exit 3 and leave the unit failed).
func TestServiceInstallReplacesACoreStartedOutsideTheManager(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	if code, _, _ := runSvc(t, m, "start"); code != cli.ExitOK {
		t.Fatal("detached start failed")
	}
	code, out, _ := runSvc(t, m, "install", "--json")
	if code != cli.ExitOK || out != `{"schemaVersion":1,"status":"running"}`+"\n" {
		t.Fatalf("install: exit = %d, out = %q", code, out)
	}
	if got := strings.Join(m.calls, ","); got != "detach,install,start" {
		t.Errorf("calls = %s, want detach,install,start", got)
	}
	if code, doc := status(t, m); code != cli.ExitOK || !doc.Installed || !doc.Answering {
		t.Errorf("after install: exit = %d, doc = %+v", code, doc)
	}
}

func TestServiceUninstallOfThePackagedUnitSaysDisabled(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	m.state = autostart.State{Manager: "systemd", Installed: true, Packaged: true, Autostart: true}
	code, out, _ := runSvc(t, m, "uninstall")
	if code != cli.ExitOK || !strings.Contains(out, "disabled") || !strings.Contains(out, "core package") {
		t.Errorf("exit = %d, out = %q", code, out)
	}
}

// A refused install must not leave the user without the core it stopped.
func TestServiceInstallFailureRestartsTheCoreItStopped(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	if code, _, _ := runSvc(t, m, "start"); code != cli.ExitOK {
		t.Fatal("detached start failed")
	}
	m.installErr = autostart.ErrTemporaryLocation
	if code, _, _ := runSvc(t, m, "install", "--json"); code != cli.ExitProviderError {
		t.Fatalf("install exit = %d, want 1", code)
	}
	if got := strings.Join(m.calls, ","); got != "detach,install,detach" {
		t.Errorf("calls = %s, want detach,install,detach", got)
	}
	// The failed install does not wait for the restarted core: the test does.
	if _, ok := service.WaitAnswering(t.Context(), m.dir, 5*time.Second); !ok {
		t.Fatal("the restarted core never answered")
	}
	if code, doc := status(t, m); code != cli.ExitOK || !doc.Running {
		t.Errorf("after the failed install: exit = %d, doc = %+v", code, doc)
	}
}

// The documents the app reads (main/serviceControl.ts) are the shared fixtures
// contract/v1/service-status.json and service-result.json; the address's port is
// the only value that changes between runs.
func TestServiceContractFixtures(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	_, out, _ := runSvc(t, m, "install", "--json")
	if want := string(fixture(t, "service-result")); out != want {
		t.Errorf("install output = %s, want the fixture %s", out, want)
	}
	_, out, _ = runSvc(t, m, "status", "--json")
	got := regexp.MustCompile(`"address":"127\.0\.0\.1:\d+"`).ReplaceAllString(out, `"address":"127.0.0.1:0"`)
	if want := string(fixture(t, "service-status")); got != want {
		t.Errorf("status output = %s, want the fixture %s", got, want)
	}
}

// The core package's unit is already registered when its postinst runs `service
// install`, while the 0.6.x core started by hand still holds the lock (#373, seen in a
// real upgrade): install stops it, or the unit's serve would exit 3 and stay down.
func TestServiceInstallStopsAHandStartedCoreNextToARegistration(t *testing.T) {
	m := newManager(t)
	t.Setenv("AIPERMILER_CONFIG_DIR", m.dir)
	m.state.Installed = true
	m.runService() // `serve` by hand: not the manager's
	if _, ok := service.WaitAnswering(t.Context(), m.dir, 5*time.Second); !ok {
		t.Fatal("the hand-started core never answered")
	}
	if code, out, _ := runSvc(t, m, "install", "--json"); code != cli.ExitOK {
		t.Fatalf("install: exit = %d, out = %q", code, out)
	}
	if got := strings.Join(m.calls, ","); got != "install,start" {
		t.Errorf("calls = %s, want install,start (the hand-started core stopped first)", got)
	}
}
