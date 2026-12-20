// Package claude reads the Claude subscription quotas through the user's own,
// unmodified `claude` binary (#147). This file finds that binary, in the order
// decided on #183 (docs/CLAUDE-USAGE-SOURCE.md, Decision).
package claude

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/suppressio/aipermiler/gocore/internal/bindiscovery"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// minNativeSize tells the native binary (well over 100 MB) from the npm stub left
// when postinstall did not run (under 4 KB) and from wrapper scripts.
const minNativeSize = 1 << 20

// discovery holds the file system and environment seams, so every OS layout is
// tested on one host; systemDiscovery is the real one.
type discovery struct {
	Getenv       func(string) string
	Stat         func(string) (fs.FileInfo, error)
	EvalSymlinks func(string) (string, error)
	ReadDir      func(string) ([]os.DirEntry, error)
	UserHomeDir  func() (string, error)
	GOOS, GOARCH string
}

func systemDiscovery() discovery {
	return discovery{os.Getenv, os.Stat, filepath.EvalSymlinks, os.ReadDir, os.UserHomeDir, runtime.GOOS, runtime.GOARCH}
}

// Reasons of `unavailable` a client explains in the user's language (#180).
const (
	// Claude Code is not installed (or not where --claude-bin points).
	ReasonNotInstalled = "not_installed"
	// Signed in with an API key or a cloud provider: no subscription quota.
	ReasonNoSubscription = "no_subscription"
	// Signed in on a plan billed through usage credits: no quota windows (#249).
	ReasonUsageCredits = "usage_credits"
	// Claude Code waits for the user to answer about an API key in its environment.
	ReasonAPIKeyQuestion = "api_key_question"
)

func unavailableBecause(reason, message string) *usage.Error {
	return &usage.Error{Code: usage.CodeUnavailable, Reason: reason, Message: message}
}

func unavailable(message string) *usage.Error {
	return &usage.Error{Code: usage.CodeUnavailable, Message: message}
}

func (d discovery) filename() string {
	if d.GOOS == "windows" {
		return "claude.exe"
	}
	return "claude"
}

// native returns the resolved path when path leads to a native claude binary, or "".
// npm shims (.cmd, .ps1, sh scripts), .js/.cjs entry points and the npm stub are not.
func (d discovery) native(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	resolved, err := d.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	ext := strings.ToLower(filepath.Ext(resolved))
	if ext == ".js" || ext == ".cjs" || (d.GOOS == "windows" && ext != ".exe") {
		return ""
	}
	info, err := d.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Size() < minNativeSize {
		return ""
	}
	if d.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return ""
	}
	return resolved
}

// discover returns the binary to run: the explicit path when given (an error when it
// is not a native claude binary, never a silent fallback), else the first candidate.
func (d discovery) discover(explicit string) (string, error) {
	if explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", unavailableBecause(ReasonNotInstalled, "claude binary path must be absolute")
		}
		if found := d.native(explicit); found != "" {
			return found, nil
		}
		return "", unavailableBecause(ReasonNotInstalled, "no native claude binary at --claude-bin (not found, not executable, or an npm shim)")
	}
	if found := d.candidates(); len(found) > 0 {
		return found[0], nil
	}
	return "", unavailableBecause(ReasonNotInstalled, "Claude Code not found; install it or set --claude-bin")
}

// candidates lists every native binary found, in discovery order, de-duplicated by
// resolved path (an npm symlink and its target are one candidate).
func (d discovery) candidates() []string {
	var out []string
	seen := map[string]bool{}
	add := func(path string) {
		if found := d.native(path); found != "" && !seen[found] {
			seen[found] = true
			out = append(out, found)
		}
	}
	for _, dir := range bindiscovery.PathDirs(d.Getenv("PATH"), d.GOOS) {
		add(filepath.Join(dir, d.filename()))
		if d.GOOS == "windows" {
			// An npm prefix in PATH holds only the claude.cmd shim; the native binary
			// it runs sits in the prefix's node_modules (the prefix is not always
			// %APPDATA%\npm: Node from winget uses its own folder, verified on #223).
			add(npmBinary(filepath.Join(dir, "node_modules")))
		}
	}
	home, err := d.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		home = ""
	}
	if home != "" {
		add(filepath.Join(home, ".local", "bin", d.filename()))
	}
	for _, path := range d.fixedPrefixes() {
		add(path)
	}
	// npm under a Node version manager: not on the service's PATH (#411).
	for _, modules := range bindiscovery.NodeManagerModules(home, d.GOOS, d.Getenv, d.ReadDir, "@anthropic-ai/claude-code") {
		add(npmBinary(modules))
	}
	if home != "" {
		for _, path := range d.extensions(home) {
			add(path)
		}
	}
	return out
}

// npmBinary is the native binary npm's postinstall links into the package.
func npmBinary(modules string) string {
	return filepath.Join(modules, "@anthropic-ai", "claude-code", "bin", "claude.exe")
}

// fixedPrefixes are searched whatever PATH says.
func (d discovery) fixedPrefixes() []string {
	var out []string
	switch d.GOOS {
	case "windows":
		if appdata := bindiscovery.AppDataModules(d.Getenv); appdata != "" {
			out = append(out, npmBinary(appdata))
		}
		if local := d.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
			out = append(out, d.winget(filepath.Join(local, "Microsoft", "WinGet", "Packages"))...)
		}
	case "darwin":
		for _, dir := range bindiscovery.MacBinDirs() {
			out = append(out, filepath.Join(dir, "claude"))
		}
		for _, modules := range bindiscovery.MacModules() {
			out = append(out, npmBinary(modules))
		}
	case "linux":
		usr := filepath.Join(string(filepath.Separator), "usr")
		out = append(out, npmBinary(bindiscovery.GlobalModules(filepath.Join(usr, "local"), d.GOOS)), npmBinary(bindiscovery.GlobalModules(usr, d.GOOS)))
	}
	return out
}

// winget lists claude.exe in the winget package folders (Anthropic.ClaudeCode_<source>).
func (d discovery) winget(packages string) []string {
	entries, err := d.ReadDir(packages)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "Anthropic.ClaudeCode_") {
			out = append(out, filepath.Join(packages, entry.Name(), "claude.exe"))
		}
	}
	return out
}

// extensionPlatform is the suffix of the extension folder for the current OS and
// architecture (anthropic.claude-code-<version>-<platform>), "" when unknown.
func (d discovery) extensionPlatform() string {
	goos := map[string]string{"linux": "linux", "darwin": "darwin", "windows": "win32"}[d.GOOS]
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[d.GOARCH]
	if goos == "" || arch == "" {
		return ""
	}
	return goos + "-" + arch
}

// extensionVersion parses anthropic.claude-code-<version>-<platform>; nil when the
// name is another extension, another platform or not a plain dotted version.
func extensionVersion(name, platform string) []uint64 {
	rest, ok := strings.CutPrefix(name, "anthropic.claude-code-")
	if !ok {
		return nil
	}
	version, ok := strings.CutSuffix(rest, "-"+platform)
	if !ok {
		return nil
	}
	return bindiscovery.ParseVersion(version)
}

// extensions lists the bundled binaries of the VS Code-family extensions, newest
// version first by number (2.1.100 is newer than 2.1.99), current platform only.
func (d discovery) extensions(home string) []string {
	platform := d.extensionPlatform()
	if platform == "" {
		return nil
	}
	editors := []string{".vscode", ".vscode-insiders", ".cursor", ".windsurf", ".vscode-server"}
	version := func(name string) []uint64 { return extensionVersion(name, platform) }
	var out []string
	for _, dir := range bindiscovery.Extensions(home, editors, d.ReadDir, version) {
		out = append(out, filepath.Join(dir, "resources", "native-binary", d.filename()))
	}
	return out
}
