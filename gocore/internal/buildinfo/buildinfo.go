// Package buildinfo holds the binary identity and build version.
package buildinfo

// Name follows the rename in #9. It names the config folder, the keyring service and
// the User-Agent, so it never changes with the binary's file name.
const Name = "aipermiler"

// Command is the binary's file name in PATH (owner decision 1 on #152, #373): distinct
// from the app's `aipermiler`, which opens the window.
const Command = "aipermiler-core"

// Version is set at build time with -ldflags -X.
var Version = "dev"
