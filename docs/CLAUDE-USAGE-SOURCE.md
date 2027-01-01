🌐 **English** | [Italiano](CLAUDE-USAGE-SOURCE.it.md)

# Claude quota source: `claude /usage` in a PTY

> Findings and decision of spikes #141 and #183, part of #139. Status: **done on Linux (#141), Windows 11 and Intel macOS (#183), go as the Claude source for the Go core (#147).** Apple Silicon and the Homebrew cask checked signed out on a GitHub runner (#409), the Keychain read by the core's launchd agent on the Intel VM (#193). Not checked: a real update prompt, the status line read on Windows. Every claim says whether it was run (*verified*) or deduced (*inferred*).

## Setup

**#141, 2026-10-26, Linux** (Debian testing, Claude Code 2.1.311, claude.ai Max login): `scripts/spikes/claude-usage-pty.py`, Python `pty.fork()`, 50×140 window, `TERM=xterm-256color`, `--settings '{"disableAllHooks":true}'`, cwd in a scratch folder, then type `/usage` + Enter and kill the process.

**#183, 2026-10-31, Windows and macOS**, with a throw-away Go probe that does what the core will do (`scripts/spikes/claude-usage-pty-go/`): find the binary, start it in a PTY (`creack/pty` on Linux/macOS, ConPTY through `golang.org/x/sys/windows` on Windows), wait for the prompt, type `/usage`, render the screen with a small VT emulator, parse it, kill the whole process tree, report wall and CPU time. Same claude.ai login on every OS, signed in by the maintainer with `claude` → `/login` and signed out at the end. The probe never opens Claude's credential files.

- **Windows 11** (build 26300, VM on a temporary overlay), four installs side by side: native installer (2.1.316), winget `Anthropic.ClaudeCode` (2.1.302), npm global with Node 26 (2.1.316), VS Code extension `anthropic.claude-code` (2.1.314). Probe built as a GUI app (`-H=windowsgui`, no console of its own, like the core).
- **macOS 14.8.9 Sonoma** (Intel VM, the one of #171), three installs: native installer, npm global (`sudo npm i -g`, Node from nodejs.org, prefix `/usr/local`), VS Code extension. Probe run over SSH and as a launchd job in the user's GUI session (`launchctl bootstrap gui/<uid>`), the context GUI apps start from (a real `.app` opened from Finder was not tried).
- **Linux** (Debian testing, 2.1.316): the same Go probe, to compare with Python.

**#193, 2026-12-06, macOS Keychain from the core's service** (the same Intel VM, Claude Code 2.1.316): the v0.7.0-beta core built for `darwin/amd64`, registered with `service install` (launchd agent in the GUI session), a Claude account added through `PUT /api/v1/settings`; signed in by the maintainer from the GUI session with `claude auth login`, signed out at the end with `claude auth logout`.

**#183, 2026-11-01, status line and side effects** (Linux and the same macOS VM): the probe gets our own `statusLine` command through `--settings` and reads the quotas from the JSON that command receives after `/usage` (`-statusline`); a VS Code extension login with no CLI use; a user hook in `~/.claude/settings.json`; the files a probe adds or changes; leaving through `/exit` (`-graceful`).

Flags used on every run: `--settings '{"disableAllHooks":true}' --strict-mcp-config --setting-sources local` (no hooks, no MCP servers, no user or project settings or plugins). `--bare` cannot be used: its help says "OAuth and keychain are never read", so a claude.ai login is invisible to it.

## Results

| Question | Answer |
|---|---|
| Does a PTY drive work? | Yes on all three OSes (verified). The TUI starts, `/usage` opens the *Usage* tab of the settings panel, both windows are parsed. On Windows ConPTY's repaint uses cursor moves and erases instead of plain lines: a VT emulator (cursor addressing, erase line/display, scroll) is needed, stripping escapes is not enough. |
| Fields shown | `Current session` (5 h window) and `Current week (all models)`, each with `NN% used` and `Resets <time> (<IANA zone>)`, e.g. `Resets 12:10am (Europe/Rome)`, `Resets Oct 28, 10pm (Europe/Rome)`. Above them a `Session` block (cost, duration, tokens of this run), below `Usage credits` and a local "what's contributing" breakdown (not needed). Per-model weekly lines did not show on this account; the parser keeps any `<label>` + `NN% used`, so they would be picked up. Same layout on Linux, Windows and macOS (2.1.302-2.1.316). |
| Does `/usage` consume quota or call a model? | No. The panel shows `Total cost: $0.0000` and `0 input, 0 output` tokens, and the percentages stayed identical over repeated probes (verified, #141 and #183). |
| Side effects on Claude's files | Measured around single probes on macOS (verified): `~/.claude.json` is rewritten on every start (rotating backups in `~/.claude/backups`, 5 kept); `~/.claude/history.jsonl` gets one `/usage` line (~170 bytes) per probe, filed under the probe's folder, so it grows by a few KB a day at a 30 min refresh; sometimes a transcript in `~/.claude/projects/<probe folder>/` with only system entries and the local `/usage` command, no model reply (2 of 5 runs measured on macOS, 10 files left by this spike's Linux runs; #141 saw none). Those transcripts are listed by the Agent SDK's `listSessions` (verified: 9 probe sessions out of 144 on Linux), so our own local insights (`services/claudeLocalSessions.ts`) would count each probe as the day's first session and, at 48 probes a day, push real sessions out of its 300-session scan. Deleting the probe's own transcript, whose path the status line JSON reports (`transcript_path`), removes them: 0 listed after 3 runs with `-cleanup` (verified). A killed probe leaves its entry in `~/.claude/sessions/<pid>.json`, removed by the next start (at most one at a time); leaving through `/exit` leaves none. Claude's own transcript cleanup (`cleanupPeriodDays`) is expected to prune the probe folder too (inferred). |
| Cost per probe | Go probe, signed in, from start to the kill (verified): Linux ~2.9-3.5 s wall, ~1.7 s CPU; Windows ~3.1-3.7 s wall, ~1.5-1.9 s CPU (job object accounting, the whole tree); macOS ~2.8-3.1 s wall, ~1.1-1.3 s CPU (9 runs, 3 per binary). The prompt is ready after ~1.6-2.2 s; the rest is the 1.2 s quiet wait before typing and the panel load. At a 30 min refresh this is ~0.1% of one core. The Python prototype of #141 took ~8.6 s only because of its fixed 3 s waits. |
| Process tree and leftovers | Claude starts helpers: the Windows job counted 30-35 processes over a probe, 1 still alive at the kill. No `claude` process left behind on any OS (verified): POSIX kills the process group (`pty.Start` sets `Setsid`, so `claude` leads its own group); Windows puts `claude.exe` in a job object with `KILL_ON_JOB_CLOSE` and terminates the job. On Windows even `TerminateProcess` of `claude.exe` alone left nothing (verified with `-nojob`), so the job is a safety net, not a fix for an observed leak. |
| Console window (Windows) | From the GUI-built probe run in the desktop session (`schtasks /it`), 167 screenshots ~55 ms apart showed **no window** (verified; a control run with `timeout.exe` did show one, so the method sees windows). **`CREATE_NO_WINDOW` breaks ConPTY**: the screen stays empty and the probe times out after 25 s (verified). This is the opposite of the Codex rule (`docs/CODEX-USAGE-SOURCE.md`, where `CREATE_NO_WINDOW` is required for a pipe child): the pseudo console already hides the child. |
| Folder trust prompt | A new folder gets `Quick safety check: Is this a project you created or one you trust?` before the prompt (verified on Windows in `%TEMP%`, on Linux under `$HOME`, on macOS in `~/Library/Caches`). It did not show under `/tmp` on Linux, which is why #141 missed it (why `/tmp` is exempt was not looked into). Answered once (Down + Enter on "Yes, I trust this folder") in a **fixed** working directory, it is remembered: later probes in the same folder went straight to the prompt (verified on Windows and macOS). A new temp folder per probe would hit it every time. |
| Offline / refresh failed | The panel shows the last cached numbers plus `Showing last-known usage as of … (could not refresh)` (verified offline on Windows in 3.2 s and on macOS in 2.8 s, network link of the VM unplugged; #141 on Linux). No long network timeout: keep the values, mark them stale. |
| Not signed in | After a logout the TUI starts normally with `Not logged in · Run /login` in the footer (Windows 0.45 s, macOS 0.41 s, verified). A fresh config folder shows the first-run theme picker before any login (Linux, macOS, ~0.5 s, verified). `Select login method` (#141) is the screen after the theme. All three are recognised before `/usage` is typed. |
| `claude auth status` | Prints JSON (`loggedIn`, `authMethod`, plus email and organisation when signed in) in ~0.16-0.25 s, no PTY needed (verified on Windows and macOS). A cheap pre-check before a full probe. The core reads only `loggedIn` and `authMethod`, never stores or logs the rest. |
| macOS Keychain and SSH | Claude keeps the claude.ai login in the login Keychain. Over SSH it is not reachable: `claude auth status` says `loggedIn: false` while the same command from the GUI session says `true` (verified). The TUI over SSH also shows no "Not logged in" text: `/usage` opens with only the `Session` block and no windows, so the probe waited its 12 s and returned `not_ready` (verified). Same lesson as Codex on Windows: the core must run in the user's GUI session, and the adapter should treat "Usage tab open, no windows" as signed out after a negative `auth status`, not as a timeout. |
| macOS Keychain from the core's launchd agent | With the login made in the GUI session, the core's service (launchd agent, #371) reads the quotas (5-hour and 7-day windows) and a launchd job in the same session gets `loggedIn: true`, `authMethod: claude.ai` from `claude auth status`, while the same command over SSH still says `false` (verified, #193, Intel VM). Before the login the service answers `signed_out`; after the logout the last values stay, `stale` with `staleReason` `signed_out` (verified). No `claude` process of the service left behind. Inferred to hold on Apple Silicon too: the Keychain and launchd domains do not depend on the CPU, and the arm64 discovery was checked on the runner (#409). |
| Update or notice prompt | Not reproduced: the older winget build (2.1.302, with 2.1.316 out) started without any prompt. The probe treats an unknown screen with no prompt as `not_ready` after its timeout; the update regex is a guess (unverified). The native installer updates itself in the background; whether a probe start triggers a download was not measured (`DISABLE_AUTOUPDATER=1` in the child env would avoid it, unverified). |
| Quotas from the status line | Claude passes `rate_limits.five_hour` / `seven_day` (`used_percentage`, `resets_at` in Unix seconds) to the `statusLine` command; the [docs](https://code.claude.com/docs/en/statusline) say only after the first API response. Verified on Linux and macOS: with our own `statusLine` (passed through `--settings`, nothing written to the user's settings), a start alone gives no `rate_limits`; after `/usage`, once the panel is closed with Esc (the status line is hidden while it is open), the command receives both windows, still with cost 0 and 0 tokens. Same percentages as the panel of the same run in 7 of 8 compared runs (`screenMatch`, Linux and macOS); the miss was one point on the 5-hour window while the machine was in active use, probably usage moving between the two reads (inferred). Offline was not tried in this mode: the stale banner is read from the panel before Esc. Undocumented behaviour, seen on 2.1.314-2.1.316. Not tried on Windows, where the shell running the command differs. |
| Hooks | `disableAllHooks` also turns the status line off (verified: no status line run). Without it, a `SessionStart` and a `UserPromptSubmit` hook in `~/.claude/settings.json` did not run during a probe with `--setting-sources local` (verified on macOS; the same hook did run for the user's own VS Code session). |
| VS Code extension login only | The user signed in from the extension's panel only, never with the CLI: the extension's bundled binary and the CLI both reported `loggedIn: true` from the GUI session, and the probe read the quotas through either (verified on macOS). One login, shared by every binary. |
| Leaving | Typing `/exit` (after Esc) makes `claude` exit by itself in ~1 s (Linux, macOS, verified), so no kill is needed and nothing is cut mid-write; it adds ~1-1.5 s of wall time. The process-group kill / job stays as the fallback. |
| Gotchas | Strip the parent session's markers from the child env when the app itself runs inside Claude Code (inherited markers change behaviour); since #228 a fixed list, not the whole `CLAUDE_CODE_*` prefix, which also holds user configuration (see CORE-CLI.md). Set `TERM=xterm-256color`. `--no-session-persistence` is rejected outside `--print`. Cursor moves can drop every space (`Currentsession`, `12%used`, `Resets12:10am`), so never rely on spaces or `\b` between words. |
| Free limit reset offer (#79, 2026-11-21, 2.1.330) | **Not readable from an allowed source.** The `/usage` panel shows no reset offer (verified with `claude-usage-pty.py --raw`; whether the account held an offer at that moment is unknown). Claude Code shows the offer through its own `/limit-reset` command, a notice and the at-limit dialog, and gets it from Anthropic's API with the user's OAuth token, which the app must not use (#140) (read in the bundle, not run). The status line JSON has only `rate_limits`. Claude Code's local config keeps only a cached yes/no flag, with no kind or expiry, undocumented: not used. The core types only `/usage`, Esc and `/exit`, so `/limit-reset` stays out too. #79 closed as not planned; reopen if `/usage` or the status line starts showing the offer. |
| Parse stability | It is a TUI, not an API. Keep a raw screen fixture per Claude Code version and fail loudly (format drift) when neither window is found. |

## Extra windows and offers from the panel (#547, 2027-01)

Evidence (Claude Code on Linux, seen 2027-01-01, Windows and macOS not checked; synthetic numbers), as the panel is drawn:

```text
 Settings  Status  Config  Usage  Stats
 ⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿
 Current session · 2x
 ██████┃██████▌          ▌                          40% used
 Resets 2:30am (Europe/Rome) · 39m of 5h
 Current week (all models) · Up to 2x
 ██████████▌   ┃                                    12% used
 Resets Jan 6, 10pm (Europe/Rome) · day 3 of 7
 Up to 2x usage until Jan 3, 4pm PT · Terms apply: example.com/terms
 What's contributing to your usage?
 Approximate · sessions on this computer only
 Last 24h · shares overlap
 70%  Start fresh when you switch tasks · run /clear
 15%  Run fewer sessions at once · up to 4 at once
 Skills                  % of usage
 /example                        2%
 Usage credits
 Usage credits are off · /usage-credits to turn them on
 Session
 Estimated cost:         $0.0000
 Usage:                  0 input, 0 output, 0 cache read, 0 cache write
 ←/→ to switch · d to show day · w to show week · esc to close
```

The status line JSON of the same read holds only `five_hour` and `seven_day`: nothing about the offer.

Decision:

- The status line JSON stays the source of the two known windows; the panel gives only their factor. The two are matched by title first, compared without spaces and case (`currentsession` → `claude-5h`, `currentweek(allmodels)` → `claude-7d` — the names of our own two windows, not a list of models or promotions), because a reset can be shared (a per-model window resets with the weekly one). Only for a JSON window whose title was not found, the reset match (within 90 s) and then the order remain as a fallback. A known title whose window the JSON did not give is skipped: never an extra window, its factor note not used.
- The raw panel output is rendered to screen lines with a small VT emulator at the PTY's size (50×140, `screen.go`, from `scripts/spikes/claude-usage-pty-go/screen.go`): cursor moves can drop every space, so stripping escapes is not enough. The existing normalized text, markers and credits path are untouched; no extra probe and no longer waits: the render reuses the output the probe already captured, and does nothing when there is nothing to read.
- A window block is a title line, a `N% used` line (a progress bar may precede the number), optionally a `Resets …` line. A title can carry more than one note, one per middle dot (`Current session · 2x · new`): each part that reads as `Nx` / `Up to Nx` (decimal, 0 < N ≤ 100, the multiplication sign `×` too) gives the factor and becomes an offer (`usage.Offer`, source `provider`, `startsAt` null, label the note as shown), one per distinct factor and `upTo`, with the ids of the windows that carry it. A part holding a digit followed by x or × that does not read as a factor is an unreadable offer, logged; any other part is ignored. Any other block becomes an extra window `panel-<slug of the title>`: label the title as shown, `percentage`, used N, total 100, `resetsAt` from its line or null, period unknown (`billing-cycle`, `periodLength` null: value only). The parser knows the shape of the lines, not their names: the "Usage credits" block (percent line followed by an amounts line), the `Session` cost block and the "what's contributing" breakdown are not windows.
- The promotion line (`… until <date> <zone> …`, possibly wrapped over two lines) gives the offers their `endsAt`: a line that names a factor applies to every offer with that factor, whatever its "up to" (on the real panel the session says `2x`, the weekly `Up to 2x`, and the single end line `Up to 2x usage until Jan 3, 4pm PT` ends both); a line that names none fills only the offers no naming line covered; an unreadable line never removes an end another line gave. Dates: with or without a year, with or without minutes, am/pm. Zone: an IANA name in parentheses or a US abbreviation (PT/PST/PDT, MT, CT, ET and variants, UTC/GMT) mapped to its IANA zone, so daylight saving is right; the core embeds the zone database (`time/tzdata`, +459 KB on the binary) because Windows ships none. Without a year: the next occurrence after now, except one that passed recently — a stale panel, not a farther one: less than an hour for a time only (`Resets 12:10am` read at 23:00 is tonight's), less than a day for a month and day, the previous year included around the turn of the year (read on Jan 1 at 01:00, `Dec 31, 11pm` is last year's).
- A part that looks like an offer but does not read never fails the read: the two windows are still returned, the offer is dropped, the part is logged at debug level (like the credits drift, #493). Not surfaced to the user yet: the natural place is the format-drift report of the panel shape, which today only covers the credits block and the status line.
- Tests: synthetic raw-terminal fixtures (cursor moves, redraws, wraps) in `internal/claude/panel_test.go` and `screen_test.go`; see `docs/CORE-CLI.md` for the contract.

### Binary layouts

All verified by installing them, except Homebrew (read from the cask metadata on formulae.brew.sh).

| OS | Install | Where the native binary is | On `PATH`? |
|---|---|---|---|
| Windows | native installer (`irm https://claude.ai/install.ps1 \| iex`) | `%USERPROFILE%\.local\bin\claude.exe` (a ~335 MB copy; versions under `.local\share\claude\versions\`) | **No**, the installer does not add it |
| Windows | winget `Anthropic.ClaudeCode` | `%LOCALAPPDATA%\Microsoft\WinGet\Packages\Anthropic.ClaudeCode_Microsoft.Winget.Source_8wekyb3d8bbwe\claude.exe` | yes, symlink in `WinGet\Links` |
| Windows | npm global | `%APPDATA%\npm\node_modules\@anthropic-ai\claude-code\bin\claude.exe` | only shims: `claude.cmd` (runs that `.exe` directly, no Node), `claude.ps1`, a `sh` script |
| Windows | VS Code extension | `%USERPROFILE%\.vscode\extensions\anthropic.claude-code-<ver>-win32-x64\resources\native-binary\claude.exe` | no |
| macOS | native installer (`curl -fsSL https://claude.ai/install.sh \| bash`) | `~/.local/bin/claude` → `~/.local/share/claude/versions/<ver>` | not on the launchd `PATH` |
| macOS | npm global (nodejs.org Node) | `/usr/local/bin/claude` → `/usr/local/lib/node_modules/@anthropic-ai/claude-code/bin/claude.exe`, a native Mach-O despite the name | `/usr/local/bin` is not on the launchd `PATH` |
| macOS | VS Code extension | `~/.vscode/extensions/anthropic.claude-code-<ver>-darwin-x64/resources/native-binary/claude` | no |
| macOS | Homebrew cask `claude-code` / `claude-code@latest` (inferred) | `$(brew --prefix)/bin/claude`: `/opt/homebrew/bin` on Apple Silicon, `/usr/local/bin` on Intel (the same path npm uses) | no |
| Linux | npm global | `<prefix>/lib/node_modules/@anthropic-ai/claude-code/bin/claude.exe` | via `<prefix>/bin/claude` |

npm's postinstall hard-links the platform package's native binary to `bin/claude.exe` (read in `install.cjs`; on macOS the file had a link count of 2). If postinstall did not run, `bin/claude.exe` is a stub under 4 KB and a `cli-wrapper.cjs` is used instead (read in the package, not reproduced): skip any candidate under 1 MB or ending in `.js`/`.cjs`. Unlike Codex, the npm shims never need Node on Windows; on macOS the symlink already points at the native file. The extension's bundled binary has its own version (2.1.314 next to the CLI's 2.1.316), so neither source can be assumed newer.

### PTY library

| Option | Licence | Dependencies | Size | Notes |
|---|---|---|---|---|
| **`github.com/creack/pty` v1.1.24** (Linux, macOS) | MIT | none | ~1,850 lines | The de facto Go PTY package; on Windows it has no usable implementation |
| **ConPTY through `golang.org/x/sys/windows`** (Windows) | BSD-3 | already in the core (indirect via `go-keyring`, v0.27.0: would become direct) | ~130 lines of our own (`pty_windows.go`) | `CreatePseudoConsole`, the attribute list, job objects and `ComposeCommandLine` are all in x/sys; only the job accounting struct (used for the CPU figure) is missing |
| `github.com/aymanbagabas/go-pty` v0.2.3 (both) | MIT | pulls `u-root`, `x/crypto`, a newer `x/sys`; requires Go 1.25 | — | Rejected: heavier and forces a Go upgrade of the core (1.24) |
| Our own POSIX PTY on `x/sys/unix` | — | none new | ~100 lines per OS (Linux and Darwin ioctls differ) | Possible, but more of our own code to keep for little gain |

Binary size impact on the core was not measured; from the code size it is expected to be small (inferred).

## Decision

- **Primary Claude source for the Go core: one-shot `claude` + `/usage` in a PTY, quotas read from the status line JSON.** 50×140, `TERM=xterm-256color`, flags `--settings '{"statusLine":{"type":"command","command":"<core> <sink mode>"}}' --strict-mcp-config --setting-sources local` (no `disableAllHooks`: it turns the status line off; user hooks stay out through `--setting-sources local`). Type `/usage`, wait for the panel, Esc, read `rate_limits` from what our command received; parse the rendered screen (VT emulator) only as a fallback when the JSON does not arrive within a few seconds, and report format drift when neither gives the windows. Then Esc + `/exit`, kill the whole tree only after a timeout. Timeout per probe ~25 s; `not_ready` when no panel appears 12 s after typing.
- **PTY:** `creack/pty` on Linux/macOS, ConPTY written on `golang.org/x/sys/windows` (no Windows PTY library). **Approved by the owner (2026-11-01)** for the core, with the costs above: the PTY is a stopgap, not worth our own implementation.
- **Working directory:** one fixed, empty folder owned by the app (e.g. under the OS cache dir), not a new temp folder per probe, so the folder trust prompt comes at most once. **Decided by the owner (2026-11-01):** the core answers that prompt itself ("Yes, I trust this folder"), only for its own empty folder (nothing in it to trust; settings come from `--setting-sources local` only). Dropped: reporting `not_ready` and asking the user to run `claude` there once.
- **States before `/usage`:** theme picker or `Select login method` or `Not logged in` → signed out; trust prompt → as above; anything else that blocks → `not_ready` at the timeout. `could not refresh` → values kept, marked stale. Optionally `claude auth status` first (~0.2 s): `loggedIn: false` → signed out without a PTY, and it also turns the macOS "Usage tab with no windows" into a clear state.
- **Windows:** spawn the native `claude.exe` directly (never `claude.cmd`/`.ps1`), **without** `CREATE_NO_WINDOW`, suspended, inside a job object with `KILL_ON_JOB_CLOSE`, then resume; terminate the job at the end.
- **macOS:** look in fixed prefixes, never rely on the shell `PATH`; run the core in the user's GUI session (over SSH or as a system daemon the Keychain login is invisible).
- **Binary discovery order:**
  1. explicit path from the account settings;
  2. `PATH` entries (`claude`, `claude.exe`), symlinks resolved;
  3. the native installer's `~/.local/bin/claude[.exe]` (not on `PATH` on Windows, nor on the launchd `PATH`);
  4. fixed prefixes per OS: Windows npm `%APPDATA%\npm\node_modules\@anthropic-ai\claude-code\bin\claude.exe`, then the winget package folder; macOS `/opt/homebrew/bin/claude`, `/usr/local/bin/claude`, then the npm `lib/node_modules/…/bin/claude.exe` under `/usr/local` and `/opt/homebrew`; Linux the npm `lib/node_modules/…/bin/claude.exe` under `/usr/local` and `/usr`;
  5. the newest VS Code-family extension (`.vscode`, `.vscode-insiders`, `.cursor`, `.windsurf`, `.vscode-server`): `anthropic.claude-code-<ver>-<os>-<arch>/resources/native-binary/claude[.exe]`, the current OS's folder only, newest by **semver** (the probe sorts names lexically, which puts 2.1.99 after 2.1.100).

  Skip `.js`/`.cjs` targets and files under 1 MB (npm stub); de-duplicate by resolved path.
- **A stopgap:** this source exists because Claude Code offers no supported command or API for the subscription usage. When Anthropic exposes one, it replaces the PTY and the status line read; the rest of the adapter (discovery, states, contract) stays.
- **Session hygiene:** after each probe delete the probe's own transcript, the `transcript_path` the status line reported, only a `.jsonl` inside Claude's `projects` folder, for a session whose `cwd` is the probe's folder; nothing else in `~/.claude` is touched (the `/usage` line in `history.jsonl` stays). Also make the local insights skip sessions whose `cwd` is the probe's folder, for probes cut short before the cleanup (#147 for the core, #180 for the Electron side).
- **Hard rules:** run only the unmodified `claude` binary with the user's own sign-in; never read its credential files; never ask the user to sign in inside our app (#140); strip the parent session's markers from the child env (a fixed list since #228, not the whole `CLAUDE_CODE_*` prefix); type only `/usage`, Esc and `/exit` (plus the trust answer, if agreed), never a prompt: no model request on the user's plan.
- **To do before shipping:** Apple Silicon and Homebrew (#193); the status line read on Windows (#147, with the adapter); a status line JSON fixture and a raw screen fixture per Claude Code version, tests from the fixtures (#147).

## Prototype

- `scripts/spikes/claude-usage-pty.py` (#141) — Python, POSIX only. `--raw` prints the cleaned screen; extra `claude` flags go after `--`.
- `scripts/spikes/claude-usage-pty-go/` (#183) — Go, Linux/macOS/Windows, its own `go.mod` (the dependencies stay out of the core). `go run . [-bin PATH] [-discover] [-raw] [-out FILE] [-timeout 25s] [-workdir DIR] [-accept-trust] [-launchd-path] [-statusline] [-graceful] [-cleanup]`; Windows only: `-nojob`, `-nowindow` (the negative checks above). Prints one JSON result with the state, the windows, the timings and the discovery candidates.

Both are throw-away: not part of the build, lint or tests.
