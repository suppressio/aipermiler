package bindiscovery_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/bindiscovery"
)

func mkdirs(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestNodeManagerPrefixesNewestFirstPerManager(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	nvm := filepath.Join(home, ".nvm", "versions", "node")
	fnm := filepath.Join(home, ".local", "share", "fnm", "node-versions")
	asdf := filepath.Join(home, ".asdf", "installs", "nodejs")
	mise := filepath.Join(home, ".local", "share", "mise", "installs", "node")
	mkdirs(t,
		filepath.Join(nvm, "v9.11.2"), filepath.Join(nvm, "v22.12.0"), filepath.Join(nvm, "v20.18.1"), filepath.Join(nvm, "v22.9.0"),
		filepath.Join(fnm, "v22.11.0", "installation"),
		filepath.Join(asdf, "20.10.0"),
		filepath.Join(mise, "22.1.0"), filepath.Join(mise, "lts"),
	)
	got := bindiscovery.NodeManagerPrefixes(home, "linux", env(nil), os.ReadDir, "@openai/codex")
	want := []string{
		// Numeric, not lexical: 22.12 before 22.9, 20 before 9.
		filepath.Join(nvm, "v22.12.0"), filepath.Join(nvm, "v22.9.0"), filepath.Join(nvm, "v20.18.1"), filepath.Join(nvm, "v9.11.2"),
		filepath.Join(fnm, "v22.11.0", "installation"),
		filepath.Join(asdf, "20.10.0"),
		filepath.Join(mise, "22.1.0"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NodeManagerPrefixes =\n%q\nwant\n%q", got, want)
	}
}

func TestNodeManagerPrefixesHonourManagerVariables(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	custom := map[string]string{
		"NVM_DIR":       filepath.Join(root, "nvm"),
		"FNM_DIR":       filepath.Join(root, "fnm"),
		"VOLTA_HOME":    filepath.Join(root, "volta"),
		"ASDF_DATA_DIR": filepath.Join(root, "asdf"),
	}
	mkdirs(t,
		filepath.Join(custom["NVM_DIR"], "versions", "node", "v22.0.0"),
		filepath.Join(custom["FNM_DIR"], "node-versions", "v22.0.0", "installation"),
		filepath.Join(custom["VOLTA_HOME"], "tools", "image", "packages", "@openai", "codex"),
		filepath.Join(custom["ASDF_DATA_DIR"], "installs", "nodejs", "22.0.0"),
		// The default folders are ignored when the variable points elsewhere.
		filepath.Join(home, ".nvm", "versions", "node", "v18.0.0"),
	)
	got := bindiscovery.NodeManagerPrefixes(home, "darwin", env(custom), os.ReadDir, "@openai/codex")
	want := []string{
		filepath.Join(custom["NVM_DIR"], "versions", "node", "v22.0.0"),
		filepath.Join(custom["FNM_DIR"], "node-versions", "v22.0.0", "installation"),
		filepath.Join(custom["VOLTA_HOME"], "tools", "image", "packages", "@openai", "codex"),
		filepath.Join(custom["ASDF_DATA_DIR"], "installs", "nodejs", "22.0.0"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NodeManagerPrefixes =\n%q\nwant\n%q", got, want)
	}
}

func TestNodeManagerPrefixesMacFnmFolder(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	mac := filepath.Join(home, "Library", "Application Support", "fnm", "node-versions", "v22.0.0", "installation")
	mkdirs(t, mac)
	if got := bindiscovery.NodeManagerPrefixes(home, "darwin", env(nil), os.ReadDir, "@anthropic-ai/claude-code"); !reflect.DeepEqual(got, []string{mac}) {
		t.Fatalf("NodeManagerPrefixes = %q, want %q", got, mac)
	}
	if got := bindiscovery.NodeManagerPrefixes(home, "linux", env(nil), os.ReadDir, "@anthropic-ai/claude-code"); len(got) != 0 {
		t.Fatalf("linux NodeManagerPrefixes = %q, want none", got)
	}
}

func TestNodeManagerPrefixesNothingOnWindowsOrWithoutHome(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	mkdirs(t, filepath.Join(home, ".nvm", "versions", "node", "v22.0.0"))
	if got := bindiscovery.NodeManagerPrefixes(home, "windows", env(nil), os.ReadDir, "@openai/codex"); len(got) != 0 {
		t.Fatalf("windows NodeManagerPrefixes = %q, want none", got)
	}
	if got := bindiscovery.NodeManagerPrefixes("", "linux", env(nil), os.ReadDir, "@openai/codex"); len(got) != 0 {
		t.Fatalf("no home: NodeManagerPrefixes = %q, want none", got)
	}
	if got := bindiscovery.NodeManagerPrefixes("relative", "linux", env(map[string]string{"NVM_DIR": "also-relative"}), os.ReadDir, "@openai/codex"); len(got) != 0 {
		t.Fatalf("relative folders: NodeManagerPrefixes = %q, want none", got)
	}
}
