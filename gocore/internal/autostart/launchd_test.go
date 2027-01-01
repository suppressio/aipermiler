package autostart_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/autostart"
)

func newLaunchd(t *testing.T, exe string) (*fakeRunner, string, autostart.Manager) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Library", "LaunchAgents")
	fake := newFake()
	return fake, filepath.Join(dir, "com.suppressio.aipermiler.core.plist"),
		autostart.NewLaunchd(autostart.Env{Exe: exe, Run: fake, UnitDir: dir, LogDir: "/Users/u/Library/Logs", UID: 501})
}

func TestLaunchdInstall(t *testing.T) {
	t.Parallel()
	fake, plist, m := newLaunchd(t, "/Applications/AIpermiler Core/aipermiler-core&")
	if err := m.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(plist)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"<key>Label</key><string>com.suppressio.aipermiler.core</string>",
		"<key>ProgramArguments</key><array><string>/Applications/AIpermiler Core/aipermiler-core&amp;</string><string>serve</string></array>",
		"<key>RunAtLoad</key><true/>",
		"<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>",
		"<key>StandardErrorPath</key><string>" + filepath.FromSlash("/Users/u/Library/Logs/aipermiler-core.log") + "</string>",
	} {
		if !strings.Contains(string(data), part) {
			t.Errorf("plist has no %q:\n%s", part, data)
		}
	}
	want := []string{
		"launchctl bootout gui/501/com.suppressio.aipermiler.core",
		"launchctl bootstrap gui/501 " + plist,
	}
	if got := fake.commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
}

func TestLaunchdAgentCarriesTheConfigOverride(t *testing.T) {
	t.Parallel()
	if p := autostart.AgentPlist("/x", "/l", "/tmp/dev", true); !strings.Contains(p, "<key>EnvironmentVariables</key><dict><key>AIPERMILER_CONFIG_DIR</key><string>/tmp/dev</string></dict>") {
		t.Errorf("plist:\n%s", p)
	}
}

func TestLaunchdInstallIgnoresANotLoadedBootout(t *testing.T) {
	t.Parallel()
	fake, _, m := newLaunchd(t, "/usr/local/bin/aipermiler-core")
	fake.answer("launchctl bootout", "Boot-out failed: 3: No such process", 3)
	if err := m.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestLaunchdStateStartAutostartUninstall(t *testing.T) {
	t.Parallel()
	fake, plist, m := newLaunchd(t, "/usr/local/bin/aipermiler-core")
	if state, _ := m.State(t.Context()); state != (autostart.State{Manager: "launchd"}) {
		t.Errorf("state = %+v", state)
	}
	if err := m.Start(t.Context()); !autostart.IsNotInstalled(err) {
		t.Fatalf("start: %v", err)
	}
	if err := m.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	if state, _ := m.State(t.Context()); state != (autostart.State{Manager: "launchd", Installed: true, Autostart: true}) {
		t.Errorf("installed: state = %+v", state)
	}
	// Off: the plist no longer starts the core at login, nor keeps it alive; the
	// running one is left alone (no bootout).
	before := len(fake.commands())
	if err := m.SetAutostart(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(plist)
	if !strings.Contains(string(data), "<key>RunAtLoad</key><false/>") || strings.Contains(string(data), "KeepAlive") {
		t.Errorf("off plist:\n%s", data)
	}
	if got := fake.commands()[before:]; len(got) != 0 {
		t.Errorf("autostart off ran %q", got)
	}
	if state, _ := m.State(t.Context()); state.Autostart {
		t.Error("autostart still on")
	}
	before = len(fake.commands())
	if err := m.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := m.Uninstall(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"launchctl kickstart gui/501/com.suppressio.aipermiler.core",
		"launchctl bootout gui/501/com.suppressio.aipermiler.core",
	}
	if got := fake.commands()[before:]; !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
	if _, err := os.Stat(plist); !os.IsNotExist(err) {
		t.Errorf("plist left: %v", err)
	}
}

func TestLaunchdStartLoadsAnAgentThatIsNotLoaded(t *testing.T) {
	t.Parallel()
	fake, plist, m := newLaunchd(t, "/usr/local/bin/aipermiler-core")
	if err := m.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	fake.answer("launchctl kickstart", "Could not find service", 113)
	before := len(fake.commands())
	err := m.Start(t.Context())
	got := fake.commands()[before:]
	want := []string{
		"launchctl kickstart gui/501/com.suppressio.aipermiler.core",
		"launchctl bootstrap gui/501 " + plist,
		"launchctl kickstart gui/501/com.suppressio.aipermiler.core",
	}
	if !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
	if err == nil {
		t.Error("the second kickstart failed too: want an error")
	}
}

func TestLaunchdInstallRetriesABootstrapWhileTheOldJobGoes(t *testing.T) {
	t.Parallel()
	fake, plist, m := newLaunchd(t, "/usr/local/bin/aipermiler-core")
	fake.answerOnce("launchctl bootstrap", "Bootstrap failed: 5: Input/output error", 5)
	if err := m.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"launchctl bootout gui/501/com.suppressio.aipermiler.core",
		"launchctl bootstrap gui/501 " + plist,
		"launchctl bootstrap gui/501 " + plist,
	}
	if got := fake.commands(); !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
}

func TestLaunchdInstallGivesUpOnAPersistentBootstrapFailure(t *testing.T) {
	t.Parallel()
	fake, _, m := newLaunchd(t, "/usr/local/bin/aipermiler-core")
	fake.answer("launchctl bootstrap", "Bootstrap failed: 5: Input/output error", 5)
	if err := m.Install(t.Context()); err == nil {
		t.Fatal("install succeeded")
	}
}

func TestLaunchdActive(t *testing.T) {
	t.Parallel()
	fake, _, m := newLaunchd(t, "/usr/local/bin/aipermiler-core")
	if err := m.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	fake.answer("launchctl print gui/501/com.suppressio.aipermiler.core", "gui/501/com.suppressio.aipermiler.core = {\n\tactive count = 1\n\tstate = running\n}\n", 0)
	if st, err := m.State(t.Context()); err != nil || !st.Active {
		t.Errorf("running: state = %+v, %v", st, err)
	}
	fake.answer("launchctl print gui/501/com.suppressio.aipermiler.core", "gui/501/com.suppressio.aipermiler.core = {\n\tstate = not running\n}\n", 0)
	if st, _ := m.State(t.Context()); st.Active {
		t.Error("not running read as active")
	}
	fake.answer("launchctl print gui/501/com.suppressio.aipermiler.core", "Could not find service", 113)
	if st, err := m.State(t.Context()); err != nil || st.Active {
		t.Errorf("not loaded: state = %+v, %v", st, err)
	}
}
