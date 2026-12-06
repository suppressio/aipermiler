#!/bin/bash
# scripts/macos-checks/run.sh — the macOS Apple Silicon checks that need no sign-in
# (#174, #193, #212), run by .github/workflows/macos-checks.yml on a GitHub-hosted
# macos runner (arm64, throwaway: everything is installed system-wide on purpose).
#
# Usage: scripts/macos-checks/run.sh <pkg> <report.md>
#   <pkg>        the .pkg built by scripts/package-mac.js
#   <report.md>  where the report goes (Markdown, read by hand)
#
# What it does, in this order:
#   1. #212: installs the .pkg, checks the core's launchd agent and that the app starts
#      and finds the installed core.
#   2. #174: Codex from npm, Homebrew, the VS Code extension, the Codex app and ChatGPT.app, one at a time: the
#      core's own discovery (shell PATH and a launchd job with launchd's PATH), the
#      signed-out answer, codex processes left behind (none expected).
#   3. #193: Claude Code from the native installer, npm, Homebrew and the VS Code
#      extension, one at a time, the same way, plus the cost of one read.
#   4. #411: both CLIs installed with npm under nvm, fnm, volta, mise and asdf, one
#      manager at a time, read the same way (launchd has none of them on its PATH).
# Every result goes in the report; the script fails only when the package itself
# does not install or its service does not run (the rest is read by hand: the
# signed-out answers are what the issues ask to see, not a pass/fail).

set -u

PKG=$1
REPORT=$2
CORE=/usr/local/bin/aipermiler-core
LABEL=com.suppressio.aipermiler.check
WORK=${RUNNER_TEMP:-/tmp}/macos-checks
mkdir -p "$WORK"
: >"$REPORT"
UID_NUM=$(id -u)

say() { printf '%s\n' "$*" >>"$REPORT"; }
block() {
  # block <title> <command...>: the command's output (stdout and stderr) and exit code.
  local title=$1
  shift
  say ""
  say "**$title**"
  say '```'
  "$@" >>"$REPORT" 2>&1
  say "exit $?"
  say '```'
}
fail() {
  say ""
  say "FAILED: $*"
  echo "FAILED: $*" >&2
  exit 1
}

# leftovers <name>: processes of <name> still running after a read; none expected,
# so any is marked UNEXPECTED in the report.
leftovers() {
  sleep 3
  local found
  found=$(pgrep -fl "$1" | grep -v -e macos-checks -e grep || true)
  if [ -n "$found" ]; then say "- UNEXPECTED: $1 processes left: $found"; else say "- $1 processes left: none"; fi
}

# launchd_run <name> <args...>: runs the args as a one-shot launchd job in the GUI
# session, with launchd's own PATH (no shell profile), like the core's service.
launchd_run() {
  local name=$1
  shift
  local plist=$HOME/Library/LaunchAgents/$LABEL.plist out=$WORK/$name.launchd.out
  rm -f "$out"
  mkdir -p "$HOME/Library/LaunchAgents"
  {
    echo '<?xml version="1.0" encoding="UTF-8"?>'
    echo '<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">'
    echo '<plist version="1.0"><dict>'
    echo "<key>Label</key><string>$LABEL</string>"
    echo '<key>ProgramArguments</key><array>'
    for arg in "$@"; do echo "<string>$arg</string>"; done
    echo '</array>'
    echo '<key>RunAtLoad</key><true/>'
    echo "<key>StandardOutPath</key><string>$out</string>"
    echo "<key>StandardErrorPath</key><string>$out</string>"
    echo '</dict></plist>'
  } >"$plist"
  launchctl bootstrap "gui/$UID_NUM" "$plist" >>"$REPORT" 2>&1 || say "(launchctl bootstrap gui/$UID_NUM failed)"
  # Wait until the job has run and exited (launchd prints a numeric last exit code),
  # not only until it is not running: right after bootstrap it may not have started.
  local i state finished=""
  for i in $(seq 1 100); do
    state=$(launchctl print "gui/$UID_NUM/$LABEL" 2>/dev/null)
    if ! printf '%s' "$state" | grep -q 'state = running' && printf '%s' "$state" | grep -Eq 'last exit code = -?[0-9]'; then
      finished=1
      break
    fi
    sleep 2
  done
  say ""
  say "**$name, as a launchd job (launchd PATH)**"
  [ -n "$finished" ] || say "UNEXPECTED: the job had not finished after 200 s; the output below may be partial"
  say '```'
  cat "$out" >>"$REPORT" 2>/dev/null || say "(no output)"
  launchctl print "gui/$UID_NUM/$LABEL" 2>/dev/null | grep -E 'last exit code|path = ' >>"$REPORT"
  say '```'
  launchctl bootout "gui/$UID_NUM/$LABEL" >/dev/null 2>&1
  rm -f "$plist"
}

# usage_checks <provider> <name> [explicit binary]: the core's discovery and the
# signed-out answer, from the shell and from launchd, then leftovers.
usage_checks() {
  local provider=$1 name=$2 explicit=${3:-}
  block "$name: aipermiler-core usage $provider (shell PATH)" "$CORE" usage "$provider" --json --timeout 90s
  if [ -n "$explicit" ]; then
    block "$name: --$provider-bin $explicit" "$CORE" usage "$provider" --json --timeout 90s "--$provider-bin" "$explicit"
  fi
  launchd_run "$name" "$CORE" usage "$provider" --json --timeout 90s
  leftovers "$provider"
}

say "# macOS checks (#174, #193, #212)"
say ""
say "- machine: $(uname -m), macOS $(sw_vers -productVersion) ($(sw_vers -buildVersion))"
say "- chip: $(sysctl -n machdep.cpu.brand_string 2>/dev/null)"
say "- user: $(id -un) (uid $UID_NUM), console user: $(stat -f%Su /dev/console)"
say "- GUI session: $(launchctl print "gui/$UID_NUM" >/dev/null 2>&1 && echo yes || echo no)"
say "- Homebrew: $(command -v brew) $(brew --version 2>/dev/null | head -1)"
say "- codex before the checks: $(command -v codex || echo none); claude: $(command -v claude || echo none)"
[ "$(uname -m)" = arm64 ] || fail "not an Apple Silicon runner"

# --- 1. #212: the package -----------------------------------------------------------
say ""
say "## #212: the .pkg on Apple Silicon"
block "pkgutil --check-signature (unsigned expected)" pkgutil --check-signature "$PKG"
block "sudo installer -pkg" sudo installer -pkg "$PKG" -target /
[ -x "$CORE" ] || fail "$CORE not installed"
[ -d /Applications/AIpermiler.app ] || fail "/Applications/AIpermiler.app not installed"
block "file $CORE" file "$CORE"
block "aipermiler-core version" "$CORE" version
sleep 5
block "aipermiler-core service status --json" "$CORE" service status --json
"$CORE" service status --json | grep -q '"answering":true' || fail "the core's service does not answer after the install"
block "launchd agent" sh -c "launchctl print gui/$UID_NUM/com.suppressio.aipermiler.core | grep -E 'state =|program =|path ='"
block "the agent's plist" cat "$HOME/Library/LaunchAgents/com.suppressio.aipermiler.core.plist"

APP_LOG=$WORK/app.log
/Applications/AIpermiler.app/Contents/MacOS/AIpermiler >"$APP_LOG" 2>&1 &
APP_PID=$!
sleep 30
say ""
if kill -0 "$APP_PID" 2>/dev/null; then say "- app running after 30 s: yes (pid $APP_PID)"; else say "- app running after 30 s: NO"; fi
screencapture -x "$WORK/app.png" 2>>"$REPORT" && say "- screenshot: app.png (artifact)" || say "- screenshot: not taken"
block "app log" cat "$APP_LOG"
grep -q '^\[main\] core aipermiler' "$APP_LOG" && say "- the app found the installed core: yes" || say "- the app found the installed core: NO"
kill "$APP_PID" 2>/dev/null
sleep 3
pkill -f /Applications/AIpermiler.app 2>/dev/null

# The service, installed for this user by the package, keeps running for the checks
# below: they use the installed core binary, not the service.

# --- 2. #174: Codex -----------------------------------------------------------------
say ""
say "## #174: Codex on Apple Silicon"
usage_checks codex "codex, none installed"

say ""
say "### npm (@openai/codex)"
npm install -g @openai/codex >"$WORK/npm-codex.log" 2>&1 || say "(npm install failed: see the job log)"
SHIM=$(command -v codex || true)
[ -n "$SHIM" ] || say "UNEXPECTED: no codex in PATH after npm install"
block "npm shim" sh -c "ls -l '$SHIM'; readlink -f '$SHIM'"
block "native binary in the package" sh -c "ls -l \"\$(npm root -g)\"/@openai/codex/node_modules/@openai/codex-darwin-arm64/vendor/aarch64-apple-darwin/bin/ 2>&1; find \"\$(npm root -g)/@openai\" -maxdepth 6 -name codex -type f 2>/dev/null"
usage_checks codex "codex from npm" "$SHIM"
npm uninstall -g @openai/codex >/dev/null 2>&1

say ""
say "### Homebrew"
block "brew install codex" brew install codex
if [ -x /opt/homebrew/bin/codex ]; then
  block "/opt/homebrew/bin/codex" sh -c "ls -l /opt/homebrew/bin/codex; readlink -f /opt/homebrew/bin/codex; file \"\$(readlink -f /opt/homebrew/bin/codex)\""
  usage_checks codex "codex from Homebrew" /opt/homebrew/bin/codex
fi
brew uninstall codex >/dev/null 2>&1
block "Homebrew casks named codex (desktop app?)" brew search --cask codex

say ""
say "### VS Code extension (openai.chatgpt)"
brew install --cask visual-studio-code >"$WORK/vscode.log" 2>&1 || say "(VS Code install failed: see the job log)"
CODE=/opt/homebrew/bin/code
"$CODE" --install-extension openai.chatgpt >>"$WORK/vscode.log" 2>&1 || say "(extension install failed)"
block "extension binaries" sh -c "ls -d \"$HOME\"/.vscode/extensions/openai.chatgpt-*; find \"$HOME\"/.vscode/extensions/openai.chatgpt-* -name codex -type f -perm -u+x"
usage_checks codex "codex from the VS Code extension"
rm -rf "$HOME"/.vscode/extensions/openai.chatgpt-*

say ""
say "### Codex desktop app (Homebrew cask codex-app)"
block "brew install --cask codex-app" brew install --cask codex-app
block "the app and its binaries" sh -c "ls -d /Applications/*odex*.app; find /Applications/*odex*.app -name 'codex*' -type f -perm -u+x 2>/dev/null; ls -l /opt/homebrew/bin/codex 2>&1"
APP_CODEX=$(find /Applications/*odex*.app -name codex -type f -perm -u+x 2>/dev/null | head -n 1)
[ -n "$APP_CODEX" ] || say "UNEXPECTED: no codex binary inside the desktop app"
usage_checks codex "codex with only the desktop app" "$APP_CODEX"
brew uninstall --cask codex-app >/dev/null 2>&1

say ""
say "### ChatGPT desktop app (Homebrew cask chatgpt), which ships Codex (#417)"
block "brew install --cask chatgpt" brew install --cask chatgpt
block "the Codex CLI inside ChatGPT.app" sh -c "find /Applications/ChatGPT.app -path '*codex-cli*' -name codex -type f -perm -u+x 2>&1; file /Applications/ChatGPT.app/Contents/Resources/codex-cli/bin/codex /Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex 2>&1"
usage_checks codex "codex with only ChatGPT.app" /Applications/ChatGPT.app/Contents/Resources/codex-cli/bin/codex
brew uninstall --cask chatgpt >/dev/null 2>&1

# --- 3. #193: Claude Code -----------------------------------------------------------
say ""
say "## #193: Claude Code on Apple Silicon"
usage_checks claude "claude, none installed"

say ""
say "### native installer (claude.ai/install.sh)"
curl -fsSL https://claude.ai/install.sh | bash >"$WORK/claude-native.log" 2>&1 || say "(native install failed: see the job log)"
block "native install" sh -c "ls -l \"$HOME\"/.local/bin/claude; readlink -f \"$HOME\"/.local/bin/claude; file \"\$(readlink -f \"$HOME\"/.local/bin/claude)\""
block "cost of one read (signed out, /usr/bin/time -l)" /usr/bin/time -l "$CORE" usage claude --json --timeout 90s
usage_checks claude "claude from the native installer" "$HOME/.local/bin/claude"
rm -rf "$HOME/.local/bin/claude" "$HOME/.local/share/claude"

say ""
say "### npm (@anthropic-ai/claude-code)"
npm install -g @anthropic-ai/claude-code >"$WORK/npm-claude.log" 2>&1 || say "(npm install failed: see the job log)"
block "npm install" sh -c "ls -l \"\$(command -v claude)\"; readlink -f \"\$(command -v claude)\"; ls \"\$(npm root -g)\"/@anthropic-ai/claude-code/bin 2>&1"
usage_checks claude "claude from npm"
npm uninstall -g @anthropic-ai/claude-code >/dev/null 2>&1

say ""
say "### Homebrew cask (claude-code)"
block "brew install --cask claude-code" brew install --cask claude-code
if [ -e /opt/homebrew/bin/claude ]; then
  block "/opt/homebrew/bin/claude" sh -c "ls -l /opt/homebrew/bin/claude; readlink -f /opt/homebrew/bin/claude; file \"\$(readlink -f /opt/homebrew/bin/claude)\""
  usage_checks claude "claude from Homebrew" /opt/homebrew/bin/claude
fi
brew uninstall --cask claude-code >/dev/null 2>&1

say ""
say "### VS Code extension (anthropic.claude-code)"
"$CODE" --install-extension anthropic.claude-code >>"$WORK/vscode.log" 2>&1 || say "(extension install failed)"
block "extension binaries" sh -c "ls -d \"$HOME\"/.vscode/extensions/anthropic.claude-code-*; find \"$HOME\"/.vscode/extensions/anthropic.claude-code-* -name claude -type f -perm -u+x"
usage_checks claude "claude from the VS Code extension"

# --- 4. #411: npm under a Node version manager ---------------------------------------
# The service has launchd's PATH: npm installs under a version manager are found only
# through the manager folders of the discovery (internal/nodemanager). Each manager
# installs Node and both CLIs, is read signed out (shell and launchd), then removed.
say ""
say "## #411: Codex and Claude Code installed with npm under a Node version manager"
rm -rf "$HOME"/.vscode/extensions/anthropic.claude-code-*
NODE_MAJOR=22

# manager_checks <name> <prefix glob>: the binaries the manager's npm left, then the reads.
manager_checks() {
  local name=$1 glob=$2
  block "$name: npm packages" sh -c "ls -d $glob/lib/node_modules/@openai/codex $glob/lib/node_modules/@anthropic-ai/claude-code 2>&1"
  usage_checks codex "codex under $name"
  usage_checks claude "claude under $name"
}

say ""
say "### nvm"
(
  export NVM_DIR="$HOME/.nvm"
  curl -fsSL https://raw.githubusercontent.com/nvm-sh/nvm/v0.40.3/install.sh | PROFILE=/dev/null bash
  . "$NVM_DIR/nvm.sh"
  nvm install "$NODE_MAJOR"
  npm install -g @openai/codex @anthropic-ai/claude-code
) >"$WORK/nvm.log" 2>&1 || say "(nvm install failed: see nvm.log)"
manager_checks nvm "$HOME/.nvm/versions/node/v*"
rm -rf "$HOME/.nvm"

say ""
say "### fnm"
(
  brew install fnm
  export FNM_DIR="$HOME/.local/share/fnm"
  fnm install "$NODE_MAJOR"
  fnm exec --using="$NODE_MAJOR" npm install -g @openai/codex @anthropic-ai/claude-code
) >"$WORK/fnm.log" 2>&1 || say "(fnm install failed: see fnm.log)"
block "fnm folders" sh -c "ls -d \"$HOME\"/.local/share/fnm/node-versions/* \"$HOME/Library/Application Support/fnm/node-versions\"/* 2>&1"
manager_checks fnm "$HOME/.local/share/fnm/node-versions/v*/installation"
rm -rf "$HOME/.local/share/fnm" "$HOME/Library/Application Support/fnm"

say ""
say "### volta"
(
  curl -fsSL https://get.volta.sh | bash -s -- --skip-setup
  export VOLTA_HOME="$HOME/.volta" PATH="$HOME/.volta/bin:$PATH"
  volta install "node@$NODE_MAJOR"
  volta install @openai/codex @anthropic-ai/claude-code
) >"$WORK/volta.log" 2>&1 || say "(volta install failed: see volta.log)"
block "volta package folders" sh -c "find \"$HOME/.volta/tools/image/packages\" -maxdepth 4 -type d -name node_modules 2>&1 | head -20"
usage_checks codex "codex under volta"
usage_checks claude "claude under volta"
rm -rf "$HOME/.volta"

say ""
say "### mise"
(
  brew install mise
  mise install "node@$NODE_MAJOR"
  mise exec "node@$NODE_MAJOR" -- npm install -g @openai/codex @anthropic-ai/claude-code
) >"$WORK/mise.log" 2>&1 || say "(mise install failed: see mise.log)"
manager_checks mise "$HOME/.local/share/mise/installs/node/[0-9]*"
rm -rf "$HOME/.local/share/mise"

say ""
say "### asdf"
(
  brew install asdf
  asdf plugin add nodejs
  asdf install nodejs "latest:$NODE_MAJOR"
  version=$(asdf list nodejs | tr -d ' *' | tail -n 1)
  # asdf exec took the runner's own npm (packages outside asdf, seen on the first run):
  # run the npm of the Node asdf installed, first on PATH so it finds its node.
  PATH="$HOME/.asdf/installs/nodejs/$version/bin:$PATH" npm install -g @openai/codex @anthropic-ai/claude-code
) >"$WORK/asdf.log" 2>&1 || say "(asdf install failed: see asdf.log)"
manager_checks asdf "$HOME/.asdf/installs/nodejs/[0-9]*"
rm -rf "$HOME/.asdf"

say ""
say "## end"
block "aipermiler-core service status --json (still answering)" "$CORE" service status --json
exit 0
