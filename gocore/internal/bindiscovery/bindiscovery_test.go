package bindiscovery_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/bindiscovery"
)

func TestParseVersionPlainDottedNumbersOnly(t *testing.T) {
	t.Parallel()
	if got := bindiscovery.ParseVersion("2.1.100"); !reflect.DeepEqual(got, []uint64{2, 1, 100}) {
		t.Fatalf("ParseVersion(2.1.100) = %v", got)
	}
	for _, s := range []string{"", "v1.2", "1.2-beta", "1..2", "lts"} {
		if got := bindiscovery.ParseVersion(s); got != nil {
			t.Fatalf("ParseVersion(%q) = %v, want nil", s, got)
		}
	}
}

func TestNewerNumericWithMissingPartsAsZero(t *testing.T) {
	t.Parallel()
	cases := []struct {
		a, b []uint64
		want bool
	}{
		{[]uint64{2, 1, 100}, []uint64{2, 1, 99}, true},
		{[]uint64{2, 1, 99}, []uint64{2, 1, 100}, false},
		{[]uint64{20}, []uint64{9, 11}, true},
		{[]uint64{1, 2}, []uint64{1, 2, 0}, false},
		{[]uint64{1, 2, 0}, []uint64{1, 2}, false},
		{[]uint64{1, 2, 1}, []uint64{1, 2}, true},
	}
	for _, c := range cases {
		if got := bindiscovery.Newer(c.a, c.b); got != c.want {
			t.Fatalf("Newer(%v, %v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestPathDirsAbsoluteOnly(t *testing.T) {
	t.Parallel()
	abs := filepath.Join(t.TempDir(), "bin")
	got := bindiscovery.PathDirs(strings.Join([]string{"", "relative", abs, "."}, string(os.PathListSeparator)), runtime.GOOS)
	if !reflect.DeepEqual(got, []string{abs}) {
		t.Fatalf("PathDirs = %q, want %q", got, abs)
	}
}

func TestGlobalModulesPerOS(t *testing.T) {
	t.Parallel()
	prefix := t.TempDir()
	if got, want := bindiscovery.GlobalModules(prefix, "windows"), filepath.Join(prefix, "node_modules"); got != want {
		t.Fatalf("windows GlobalModules = %q, want %q", got, want)
	}
	if got, want := bindiscovery.GlobalModules(prefix, "darwin"), filepath.Join(prefix, "lib", "node_modules"); got != want {
		t.Fatalf("darwin GlobalModules = %q, want %q", got, want)
	}
	if got := bindiscovery.AppDataModules(env(map[string]string{"APPDATA": "relative"})); got != "" {
		t.Fatalf("relative APPDATA: AppDataModules = %q, want none", got)
	}
}

func TestExtensionsNewestFirstEditorOrderOnTies(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	vscode := filepath.Join(home, ".vscode", "extensions")
	cursor := filepath.Join(home, ".cursor", "extensions")
	mkdirs(t,
		filepath.Join(vscode, "tool-1.9.0"), filepath.Join(vscode, "tool-1.10.0"), filepath.Join(vscode, "other-9.0.0"),
		filepath.Join(cursor, "tool-1.10.0"), filepath.Join(cursor, "tool-2.0.0"),
		// Not an editor in the list.
		filepath.Join(home, ".windsurf", "extensions", "tool-3.0.0"),
	)
	if err := os.WriteFile(filepath.Join(cursor, "tool-4.0.0"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	version := func(name string) []uint64 {
		v, ok := strings.CutPrefix(name, "tool-")
		if !ok {
			return nil
		}
		return bindiscovery.ParseVersion(v)
	}
	got := bindiscovery.Extensions(home, []string{".vscode", ".vscode-insiders", ".cursor"}, os.ReadDir, version)
	want := []string{
		filepath.Join(cursor, "tool-2.0.0"),
		filepath.Join(vscode, "tool-1.10.0"), filepath.Join(cursor, "tool-1.10.0"),
		filepath.Join(vscode, "tool-1.9.0"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Extensions =\n%q\nwant\n%q", got, want)
	}
}
