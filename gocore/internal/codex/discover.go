package codex

import (
	"encoding/binary"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/suppressio/aipermiler/gocore/internal/bindiscovery"
)

type discovery struct {
	ReadHeader   func(string) ([4]byte, error)
	Getenv       func(string) string
	Stat         func(string) (fs.FileInfo, error)
	EvalSymlinks func(string) (string, error)
	ReadDir      func(string) ([]os.DirEntry, error)
	UserHomeDir  func() (string, error)
	GOOS, GOARCH string
}

func systemDiscovery() discovery {
	return discovery{readHeader, os.Getenv, os.Stat, filepath.EvalSymlinks, os.ReadDir, os.UserHomeDir, runtime.GOOS, runtime.GOARCH}
}

type nativeLayout struct{ pkg, triple string }

// Spikes verified linux/amd64, windows/amd64 and darwin/amd64; ARM64 entries are inferred.
var nativeLayouts = map[string]nativeLayout{
	"linux/amd64":   {"codex-linux-x64", "x86_64-unknown-linux-musl"},
	"linux/arm64":   {"codex-linux-arm64", "aarch64-unknown-linux-musl"},
	"darwin/amd64":  {"codex-darwin-x64", "x86_64-apple-darwin"},
	"darwin/arm64":  {"codex-darwin-arm64", "aarch64-apple-darwin"},
	"windows/amd64": {"codex-win32-x64", "x86_64-pc-windows-msvc"},
	"windows/arm64": {"codex-win32-arm64", "aarch64-pc-windows-msvc"},
}

func (d discovery) executable(path string) bool {
	info, err := d.Stat(path)
	return err == nil && info.Mode().IsRegular() && (d.GOOS == "windows" || info.Mode().Perm()&0o111 != 0)
}

func readHeader(path string) ([4]byte, error) {
	var header [4]byte
	file, err := os.Open(path)
	if err != nil {
		return header, err
	}
	defer func() { _ = file.Close() }()
	_, err = io.ReadFull(file, header[:])
	return header, err
}

func (d discovery) nativeExecutable(path string) bool {
	if !d.executable(path) {
		return false
	}
	header, err := d.ReadHeader(path)
	if err != nil {
		return false
	}
	switch d.GOOS {
	case "linux":
		return header == [4]byte{0x7f, 'E', 'L', 'F'}
	case "windows":
		return header[0] == 'M' && header[1] == 'Z'
	case "darwin":
		// Mach-O in either byte order, including universal/fat binaries.
		switch binary.BigEndian.Uint32(header[:]) {
		case 0xfeedface, 0xcefaedfe, 0xfeedfacf, 0xcffaedfe, 0xcafebabe, 0xbebafeca, 0xcafebabf, 0xbfbafeca:
			return true
		}
	}
	return false
}

func (d discovery) filename() string {
	if d.GOOS == "windows" {
		return "codex.exe"
	}
	return "codex"
}

func (d discovery) native(pkgroot string) string {
	layout, ok := nativeLayouts[d.GOOS+"/"+d.GOARCH]
	if !ok {
		return ""
	}
	path := filepath.Join(pkgroot, "node_modules", "@openai", layout.pkg, "vendor", layout.triple, "bin", d.filename())
	if d.nativeExecutable(path) {
		return path
	}
	return ""
}

func (d discovery) candidate(path string) string {
	if !d.executable(path) || (d.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe")) {
		return ""
	}
	if d.GOOS != "windows" {
		resolved, err := d.EvalSymlinks(path)
		if err != nil {
			return ""
		}
		pkgroot := filepath.Dir(filepath.Dir(resolved))
		if resolved == filepath.Join(pkgroot, "bin", "codex.js") && filepath.Base(pkgroot) == "codex" && filepath.Base(filepath.Dir(pkgroot)) == "@openai" {
			return d.native(pkgroot)
		}
	}
	if d.nativeExecutable(path) {
		return path
	}
	if d.GOOS == "darwin" {
		return d.chatGPTLauncher(path)
	}
	return ""
}

// chatGPTLauncher follows the Codex CLI launcher of ChatGPT.app (#417), a shell script
// in codex-cli/bin that runs ../CodexCLI.app/Contents/MacOS/codex: the native binary
// next to it, found by that fixed layout and never by reading or running the script.
func (d discovery) chatGPTLauncher(path string) string {
	resolved, err := d.EvalSymlinks(path)
	if err != nil || filepath.Base(resolved) != "codex" || filepath.Base(filepath.Dir(resolved)) != "bin" {
		return ""
	}
	cli := filepath.Dir(filepath.Dir(resolved))
	if filepath.Base(cli) != "codex-cli" {
		return ""
	}
	native := filepath.Join(cli, "CodexCLI.app", "Contents", "MacOS", "codex")
	if d.nativeExecutable(native) {
		return native
	}
	return ""
}

func (d discovery) discover(explicit string) (string, error) {
	if explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", unavailable("codex binary path must be absolute")
		}
		if found := d.candidate(explicit); found != "" {
			return found, nil
		}
		if d.executable(explicit) {
			// It exists and runs, so "not found" would mislead (#417).
			return "", notInstalled("the file at --codex-bin is not a Codex binary (a script or wrapper?); set the codex binary itself")
		}
		return "", notInstalled("Codex binary not found or not executable at --codex-bin")
	}
	for _, dir := range bindiscovery.PathDirs(d.Getenv("PATH"), d.GOOS) {
		if found := d.candidate(filepath.Join(dir, d.filename())); found != "" {
			return found, nil
		}
	}
	if d.GOOS == "darwin" {
		for _, dir := range bindiscovery.MacBinDirs() {
			if found := d.candidate(filepath.Join(dir, "codex")); found != "" {
				return found, nil
			}
		}
	}
	home, err := d.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		home = ""
	}
	for _, root := range d.npmRoots(home) {
		if found := d.native(filepath.Join(root, "@openai", "codex")); found != "" {
			return found, nil
		}
	}
	if home != "" {
		if found := d.extension(home); found != "" {
			return found, nil
		}
	}
	if d.GOOS == "darwin" {
		// The desktop apps carry their own binary; last, as the CLI and the extension
		// are what users update. ChatGPT.app first: the Codex app was merged into it
		// (#417, seen on a real Mac); Codex.app (#411) stays for older installs.
		apps := []string{filepath.Join(string(filepath.Separator), "Applications")}
		if home != "" {
			apps = append(apps, filepath.Join(home, "Applications"))
		}
		for _, app := range []string{filepath.Join("ChatGPT.app", "Contents", "Resources", "codex-cli", "bin", "codex"), filepath.Join("Codex.app", "Contents", "Resources", "codex")} {
			for _, dir := range apps {
				if found := d.candidate(filepath.Join(dir, app)); found != "" {
					return found, nil
				}
			}
		}
	}
	return "", notInstalled("Codex CLI or VS Code extension not found; install it or set --codex-bin")
}

func (d discovery) npmRoots(home string) []string {
	var roots []string
	for _, key := range []string{"NPM_CONFIG_PREFIX", "npm_config_prefix"} {
		if prefix := d.Getenv(key); filepath.IsAbs(prefix) {
			roots = append(roots, bindiscovery.GlobalModules(prefix, d.GOOS))
		}
	}
	switch d.GOOS {
	case "windows":
		if appdata := bindiscovery.AppDataModules(d.Getenv); appdata != "" {
			roots = append(roots, appdata)
		}
	case "linux":
		usr := filepath.Join(string(filepath.Separator), "usr")
		roots = append(roots, bindiscovery.GlobalModules(usr, d.GOOS), bindiscovery.GlobalModules(filepath.Join(usr, "local"), d.GOOS))
		if home != "" {
			roots = append(roots, bindiscovery.GlobalModules(filepath.Join(home, ".npm-global"), d.GOOS))
		}
	case "darwin":
		roots = append(roots, bindiscovery.MacModules()...)
	}
	// npm under a Node version manager: not on the service's PATH (#411).
	return append(roots, bindiscovery.NodeManagerModules(home, d.GOOS, d.Getenv, d.ReadDir, "@openai/codex")...)
}

func extensionVersion(name string) []uint64 {
	version, ok := strings.CutPrefix(name, "openai.chatgpt-")
	if !ok {
		return nil
	}
	version, _, _ = strings.Cut(version, "-")
	return bindiscovery.ParseVersion(version)
}

func (d discovery) extension(home string) string {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[d.GOARCH]
	if arch == "" {
		return ""
	}
	platforms := []string{d.GOOS + "-" + arch}
	if d.GOOS == "darwin" {
		platforms = []string{"macos-" + arch, "darwin-" + arch}
	}
	editors := []string{".vscode", ".vscode-server", ".vscode-insiders", ".cursor", ".windsurf", ".vscode-oss"}
	for _, dir := range bindiscovery.Extensions(home, editors, d.ReadDir, extensionVersion) {
		for _, platform := range platforms {
			path := filepath.Join(dir, "bin", platform, d.filename())
			if d.nativeExecutable(path) {
				return path
			}
		}
	}
	return ""
}
