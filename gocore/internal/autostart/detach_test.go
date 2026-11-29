package autostart_test

import (
	"path/filepath"
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/autostart"
)

// A detached core runs in its own folder: started from an installer or a terminal it
// would otherwise keep the caller's folder busy, and Windows cannot delete a folder a
// running process has as its working directory (an uninstalled app's folder stayed
// behind, #374).
func TestDetachedCommandRunsInTheBinarysFolder(t *testing.T) {
	t.Parallel()
	exe := filepath.Join(t.TempDir(), "core", "aipermiler-core")
	cmd := autostart.DetachedCommand(exe)
	if cmd.Dir != filepath.Dir(exe) {
		t.Errorf("Dir = %q, want %q", cmd.Dir, filepath.Dir(exe))
	}
	if len(cmd.Args) != 2 || cmd.Args[1] != "serve" {
		t.Errorf("Args = %q, want [<exe> serve]", cmd.Args)
	}
}
