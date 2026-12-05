// Package nodemanager lists the npm global prefixes of the Node version managers
// (nvm, fnm, volta, asdf, mise) in the user's home (#411).
//
// The core's service runs with launchd's or systemd's PATH, never the user's shell
// one, so a CLI installed with `npm i -g` under a version manager is not on it: the
// Codex and Claude discoveries look in these prefixes, after the fixed ones. A prefix
// is the folder that holds `lib/node_modules` (and `bin`) on macOS and Linux.
// Windows is left out: the service starts from the user's Run key with the user's
// own PATH, where npm's global folder already is.
package nodemanager

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Prefixes returns the npm global prefixes found under home, manager by manager
// (nvm, fnm, volta, asdf, mise), newest Node version first within each one. pkg is
// the npm package name (e.g. "@openai/codex"): volta installs each global package
// in a prefix of its own. Folders that do not exist are skipped; a relative home or
// manager variable gives nothing, so nothing is ever read from the current folder.
func Prefixes(home, goos string, getenv func(string) string, readDir func(string) ([]os.DirEntry, error), pkg string) []string {
	if goos == "windows" || !filepath.IsAbs(home) {
		return nil
	}
	dir := func(variable string, fallback ...string) []string {
		if value := getenv(variable); value != "" {
			if filepath.IsAbs(value) {
				return []string{value}
			}
			return nil
		}
		return fallback
	}
	var out []string
	versions := func(parent, suffix string) {
		entries, err := readDir(parent)
		if err != nil {
			return
		}
		type found struct {
			path    string
			version []uint64
		}
		var list []found
		for _, entry := range entries {
			if version := parseVersion(entry.Name()); entry.IsDir() && version != nil {
				list = append(list, found{filepath.Join(parent, entry.Name(), suffix), version})
			}
		}
		sort.SliceStable(list, func(i, j int) bool { return newer(list[i].version, list[j].version) })
		for _, f := range list {
			out = append(out, f.path)
		}
	}

	for _, nvm := range dir("NVM_DIR", filepath.Join(home, ".nvm")) {
		versions(filepath.Join(nvm, "versions", "node"), "")
	}
	fnmDefaults := []string{filepath.Join(home, ".local", "share", "fnm")}
	if goos == "darwin" {
		fnmDefaults = append(fnmDefaults, filepath.Join(home, "Library", "Application Support", "fnm"))
	}
	for _, fnm := range dir("FNM_DIR", fnmDefaults...) {
		versions(filepath.Join(fnm, "node-versions"), "installation")
	}
	for _, volta := range dir("VOLTA_HOME", filepath.Join(home, ".volta")) {
		prefix := filepath.Join(volta, "tools", "image", "packages", filepath.FromSlash(pkg))
		if _, err := readDir(prefix); err == nil {
			out = append(out, prefix)
		}
	}
	for _, asdf := range dir("ASDF_DATA_DIR", filepath.Join(home, ".asdf")) {
		versions(filepath.Join(asdf, "installs", "nodejs"), "")
	}
	for _, mise := range dir("MISE_DATA_DIR", filepath.Join(home, ".local", "share", "mise")) {
		versions(filepath.Join(mise, "installs", "node"), "")
	}
	return out
}

// parseVersion reads "v22.12.0" or "22.12.0"; anything else (aliases such as "lts",
// "default", symlinks named after them) is nil and skipped.
func parseVersion(name string) []uint64 {
	name = strings.TrimPrefix(name, "v")
	var numbers []uint64
	for _, part := range strings.Split(name, ".") {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return nil
		}
		numbers = append(numbers, n)
	}
	return numbers
}

func newer(a, b []uint64) bool {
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
