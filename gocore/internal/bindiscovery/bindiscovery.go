// Package bindiscovery holds the steps the Codex and Claude Code discoveries share
// to find a CLI binary the service may run (#416): the absolute PATH entries, the
// fixed macOS prefixes, npm's global module folders (system, %APPDATA%, Node version
// managers) and the VS Code-family extension folders, newest version first. Each
// adapter keeps its own layout inside those folders and its own checks of a binary.
package bindiscovery

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/suppressio/aipermiler/gocore/internal/pathlist"
)

// ParseVersion reads a plain dotted version ("22.12.0"); anything else is nil.
func ParseVersion(s string) []uint64 {
	var numbers []uint64
	for _, part := range strings.Split(s, ".") {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return nil
		}
		numbers = append(numbers, n)
	}
	return numbers
}

// Newer compares versions by number (2.1.100 is newer than 2.1.99); missing parts
// count as 0, so 1.2 and 1.2.0 are equal.
func Newer(a, b []uint64) bool {
	for i := 0; i < len(a) || i < len(b); i++ {
		var av, bv uint64
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			return av > bv
		}
	}
	return false
}

// Versioned is a folder and the version its name carries.
type Versioned struct {
	Path    string
	Version []uint64
}

// NewestFirst sorts list in place and returns its paths, newest version first;
// equal versions keep the order they were found in.
func NewestFirst(list []Versioned) []string {
	sort.SliceStable(list, func(i, j int) bool { return Newer(list[i].Version, list[j].Version) })
	out := make([]string, 0, len(list))
	for _, v := range list {
		out = append(out, v.Path)
	}
	return out
}

// PathDirs returns the absolute entries of a PATH value: the service never runs a
// binary from an implicit current folder or a relative entry.
func PathDirs(path, goos string) []string {
	var out []string
	for _, dir := range pathlist.Split(path, goos) {
		if filepath.IsAbs(dir) {
			out = append(out, dir)
		}
	}
	return out
}

var root = string(filepath.Separator)

// MacBinDirs are searched whatever PATH says: the launchd PATH of a GUI app or of
// the service has neither /opt/homebrew/bin nor /usr/local/bin.
func MacBinDirs() []string {
	return []string{filepath.Join(root, "opt", "homebrew", "bin"), filepath.Join(root, "usr", "local", "bin")}
}

// MacModules are npm's global module folders of the macOS Node installer and of
// Homebrew.
func MacModules() []string {
	return []string{GlobalModules(filepath.Join(root, "usr", "local"), "darwin"), GlobalModules(filepath.Join(root, "opt", "homebrew"), "darwin")}
}

// GlobalModules is the folder of npm's global packages under an npm prefix.
func GlobalModules(prefix, goos string) string {
	if goos == "windows" {
		return filepath.Join(prefix, "node_modules")
	}
	return filepath.Join(prefix, "lib", "node_modules")
}

// AppDataModules is npm's default global module folder on Windows, "" when APPDATA
// is not an absolute path.
func AppDataModules(getenv func(string) string) string {
	appdata := getenv("APPDATA")
	if !filepath.IsAbs(appdata) {
		return ""
	}
	return filepath.Join(appdata, "npm", "node_modules")
}

// Extensions lists the extension folders under home/<editor>/extensions, editors
// in the order given (".vscode", ".cursor", …), newest version first: version reads
// a folder name and is nil for another extension or platform. Folders that cannot
// be read are skipped.
func Extensions(home string, editors []string, readDir func(string) ([]os.DirEntry, error), version func(name string) []uint64) []string {
	var found []Versioned
	for _, editor := range editors {
		dir := filepath.Join(home, editor, "extensions")
		entries, err := readDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if v := version(entry.Name()); entry.IsDir() && v != nil {
				found = append(found, Versioned{filepath.Join(dir, entry.Name()), v})
			}
		}
	}
	return NewestFirst(found)
}
