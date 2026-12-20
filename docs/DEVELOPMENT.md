🌐 **English** | [Italiano](DEVELOPMENT.it.md)

# Development

> How to build AIpermiler from source, test it and package it. For what the app does see the [README](../README.md); for how to read it, [USAGE.md](USAGE.md).

## Requirements

- Node.js 22 LTS or later
- npm
- Go (version in `gocore/go.mod`) to build the core CLI that `npm start` and the packages bundle; not needed for `npm test`

## Run from source

```bash
git clone https://github.com/suppressio/aipermiler.git
cd aipermiler
npm install
npm start
```

`npm start` compiles TypeScript (main process + renderer), builds the Go core into `core-bin/` (`scripts/build-core.js`) and starts Electron. To use a core built elsewhere, set `AIPERMILER_CORE_BIN` to its absolute path: `npm start` then skips the Go build and the app runs that binary. Settings → Diagnostics shows the core version, or why it cannot run. On first start there are no accounts: open Settings and add one.

Running from source uses the same userData folder as the installed app, so it reads and writes the installed app's settings. To keep an installed copy untouched, start with another config home, e.g. `XDG_CONFIG_HOME=$(mktemp -d) npm start` on Linux.

## Build, lint and test

```bash
npm run build      # TypeScript (main + renderer) + static assets into dist/
npm run lint       # ESLint with type-aware rules (must stay at zero findings)
npm run typecheck  # tsc --noEmit on every TypeScript project
npm test           # build + unit tests (Node's built-in node:test runner)
npm run coverage   # tests with Node's built-in coverage
```

- **Unit tests** always run and never touch the network (`fetch` and the SDK are mocked). Test data is synthetic only.
- **No integration tests** since #179: the provider reads moved to the Go core, whose adapters are tested against fakes (`httptest`, a fake `codex app-server`). Real accounts are checked by hand with the core binary (`aipermiler-core usage <provider>`, see [CORE-CLI](CORE-CLI.md)), never with credentials pasted in chat or commits.

### USAGE images

```bash
npm run docs:images
```

Rebuilds `docs/screenshots/usage-widget-{en,it}.png` and `usage-tray-{en,it}.png`: the widget and the tray badge with a label beside each element and a line to it. The widget is the built renderer with a fake preload and synthetic data (`scripts/docs-images/synthetic.js`, from the contract fixtures `service/snapshot.json` and, for the Claude account shown, `service/snapshot-overpace.json`, over pace so that every indicator shows): the script never reads your store or accounts. The labels live in `scripts/docs-images/callouts.en.json` and `callouts.it.json` (name, text, CSS selector of the element, side, and `"anchor": "below"` to reach a button between other buttons from below); each line points to the element its selector finds, so run the script again after a widget change and commit the images. It does not run in CI. On a headless Linux run `npm run build`, then `xvfb-run -a npx electron --no-sandbox scripts/docs-images/main.js`.

## Go core checks

The Go core lives in `gocore/` (its own module, `go.mod` pins the Go version; the packages ship its binary, see *Packaging*). Needs Go 1.26+ and [golangci-lint](https://golangci-lint.run/) v2. From `gocore/`:

```bash
gofmt -l .           # must print nothing
go vet ./...
go test -race ./...
golangci-lint run    # strict config in .golangci.yml, includes the depguard import rules
```

The `go-checks` job in `.github/workflows/ci.yml` runs the same checks on every PR to `next` and fails the PR like `lint-test`. After the tests, its `cross-compile` step builds `./cmd/aipermiler` for Linux amd64/arm64, Windows amd64 and macOS arm64/amd64 with `CGO_ENABLED=0`, `-trimpath` and `-ldflags "-s -w"`, printing each size from a temporary directory. Import rules (which package may import which) are the `depguard` section of `gocore/.golangci.yml`; a violation is a lint failure.

Pacing coverage (#276): `go run ./cmd/pacingcheck` (from `gocore/`) extracts every id of `docs/PACING.md` (table rows and bold definitions: T-, A-, G-, B-, E…, D-3.x, I-n, …) and fails naming the ids that no `*_test.go` or `testdata` file under `internal/pacing/` mentions, and the §9 items not marked `— fixed (#n)` or `— intended: why` after their text. It also fails when it finds no id or no §9 item, so a changed format never passes as covered. An id deliberately without a test goes in `gocore/pacing-allowlist.txt` as `ID reason`; an entry for an id that is covered, or that is not in the document, fails too. The CI step gates every PR (#325).

Pacing parity (#325): `npm run build && npm run parity:pacing` runs `budget.ts` (through `core/usage.ts` `computeAccountSnapshot`) and the Go packages (`go run ./cmd/pacingparity`, from `gocore/`) on the same scenarios, `scripts/pacing-parity/scenarios/*.json` (one account read, its window history, the settings; synthetic data only), and compares the readings: projection, autonomy, today's budget, redistribution, hourly outlook, instant and sustainable rate, rating, verdict, chart, statistics and the history after the read. A TypeScript value counts as equal when it is the Go value rounded as TypeScript rounds that field (`PRECISION` in the script: 0.1 or 0.01, from `budget.ts`; I-4: the Go packages keep exact values); a field not listed there is compared exactly. The scenario format is checked by the Go side, which runs first: a `schedule` with `hoursPerDay`, day weights only 1, 0.5 or 0 (all TypeScript knows), `renewalDay` 1-31 and `chartDays` 7 or 30 (defaults 1 and 7 on both sides), `readAt` not after `now`. Every other difference must be listed in the scenario's `expectedDifferences` (`{paths, ref}`, the path where the difference is reported, a leaf or a node that is null on one side, matched exactly) with the §9 deviation or §8 row of `docs/PACING.md` that explains it; an unlisted one is a porting error, a listed path that no longer differs is stale (each path on its own), both fail the run (exit 1). A difference with no §9/§8 explanation gets an item of its own and is listed as `porting-error: <what> (<item>)` meanwhile (reported as `warn`, exit 0). To compare recorded real histories (#323) pass a folder of scenario files of the same format kept outside the repo: `node scripts/pacing-parity.js ~/histories`. It is not a CI step: it needs a build and compares two implementations that #75 replaces.

`cmd/aipermiler/main.go` only calls `internal/cli.Run`: one binary with `usage`, `version` and `help` (`-h`/`--help` also work). `usage <provider>` supports readable text and the versioned `--json` contract; `version --json` reports the core build and platform. Codex is registered (#148); Copilot follows in #149; `serve` starts the always-on service (#247, `internal/service`: single-instance lock, loopback API, `api.json`; [CORE-CLI](CORE-CLI.md#service)), with the refresh loop (#283) the usage, refresh and raw endpoints (#248) and the settings endpoints (#284); Copilot actions are the rest of #31. Exit codes are 0 for success (including stale usage), 1 for provider errors, 2 for invalid arguments and 3 for `serve` finding another service already running. `internal/usage` owns the provider-neutral model, JSON documents, error codes, structure-only diagnostics and text rendering; `internal/provider` owns the provider interface and factories. Shared normative JSON fixtures live in `gocore/contract/v1/`, verified byte for byte by Go tests and read by the TypeScript client tests (`main/coreClient.test.ts`). See [CORE-CLI](CORE-CLI.md) for the full contract and secret handling.

`internal/codex` owns native binary discovery, the one-shot app-server probe and quota mapping, with synthetic schema fixtures and process lifecycle tests (#148). The steps the Codex and Claude Code discoveries share (absolute PATH entries, fixed macOS prefixes, npm global folders, Node version managers, VS Code-family extensions newest version first) live in `internal/bindiscovery` (#416); each adapter keeps only its own layout and binary checks. `internal/copilot` is the Copilot adapter, its `token`/`login`/`raw` commands and the OAuth PKCE loopback (#149), tested against a fake GitHub (`httptest`); `internal/github` holds the allowed hosts and the JSON client (10 s per call); `internal/secrets` the OS keyring (`github.com/zalando/go-keyring`, one of the core's two direct dependencies with `github.com/creack/pty`) and an in-memory store for tests. On Linux the keyring is the Secret Service of the desktop session (GNOME Keyring, KWallet): without one, Copilot reports `keyring_unavailable`. `internal/glm` is the GLM adapter (#390): one read of z.ai's quota endpoint with the plan key from the keyring, its `token`/`raw` commands, tested against a fake z.ai (`httptest`); its fixtures are the real answer shapes with synthetic numbers.

`internal/buildinfo` owns the single `Name` constant (currently `aipermiler`, pending #9) and the build-time `Version` (default `dev`). `internal/config` locates/creates the config directory, `internal/logging` builds the logger, and `internal/pacing` holds the pure pacing model. Build and run from `gocore/`:

```bash
go build -trimpath -ldflags "-s -w -X github.com/suppressio/aipermiler/gocore/internal/buildinfo.Version=dev" ./cmd/aipermiler
./aipermiler-core version
```

`config.Dir()` joins `os.UserConfigDir()` with `buildinfo.Name`; `config.Ensure()` creates it with mode `0o700` (owner-only on Unix), writing no files. `AIPERMILER_CONFIG_DIR` overrides the directory for tests/development and must be an absolute path when nonempty. `AIPERMILER_LOG_LEVEL` accepts `debug`, `info`, `warn` or `error`, defaulting to `warn`; an invalid value falls back to `warn` and emits one warning. Logs go to stderr; stdout is reserved for command output and the JSON contract (#26). Help/version do not create a config directory. Resource measurements are in [EVOLUTION](EVOLUTION.md#update-2026-10-31-go-core-resource-budget-145).

## Packaging

```bash
npm run package       # installer for the current platform in release/
npm run package:test  # local test build: lint + tests, then the Linux .debs (complete and core-only), the core tarball and Windows packages in release/test/
```

- The packages carry the Go core CLI: `npm run build:core` (`scripts/build-core.js`, cgo-free, version from `package.json` or `AIPERMILER_CORE_VERSION`; `--target win32-x64` and the like cross-compile) writes `core-bin/aipermiler-core[.exe]` (on Windows also `aipermiler-core-service.exe`, the same core without a console window, which the start at login runs: #371), and electron-builder `extraResources` copies it to `<resources>/core/`. The app runs it with `execFile` (`main/coreClient.ts`, see [CORE-CLI](CORE-CLI.md)). `core-bin/` holds one target's build at a time (it is emptied first), so a Linux core never ships in a Windows package.
- Windows installer (#374, decision 8 on #152, choice B on #374): a custom NSIS script, `build/windows/installer.nsi` (`nsis.script`, assisted, per user, English and Italian), with three components: the core (required: `aipermiler-core.exe` and its windowless build in `%LOCALAPPDATA%\Programs\aipermiler-core`, `service stop` of every running core before replacing it, the 0.6.x one in the old app folder included, then `service install` from the core's folder), the app (`%LOCALAPPDATA%\Programs\AIpermiler`; a 0.6.x install is removed by its own uninstaller first) and the command line (the core's folder in the user's `PATH`). The uninstaller is written next to the core (always installed) and has the same components: unticking the core removes only the app; removing the core removes the app too (it does not work without it). Silent use: `/S` with `--no-app`, `--no-path`; the uninstaller `/S --keep-core`. The script never reads section flags at run time: electron-builder's makensis for Linux (NSIS 3.0.4) gets them wrong (`SectionGetFlags` returns nothing, `UnselectSection` skips other sections), so each section records that it ran. The app's `win` package no longer bundles the core (`extraResources` is per platform: Linux and macOS only), and the app runs the installed one. With a custom script electron-builder builds no separate uninstaller, so no Wine is needed: `makensis` compiles the installer on Linux, and the CI job `windows-installer` does so on every PR, Dependabot's electron-builder bumps included. Tested on a Windows 11 VM as a standard user: upgrade from the 0.6.7 installer with its core running, app-only uninstall (core kept running), reinstall (core stopped, replaced, restarted), full uninstall (no folder, `PATH` entry, Run key or process left, data kept), core-only install, start at login, the app finding the installed core.
- macOS installer (#375): the same scheme as the Linux packages and the Windows installer (the core in a fixed place in `PATH`, registered for the installing user by the installer, the app optional and separate). `scripts/package-mac.js` has electron-builder build the app bundle only (`--mac dir`, no core inside), then `scripts/build-mac-package.js` wraps it with the core into one `.pkg` (`pkgbuild` per component, `productbuild` with a distribution offering the core, required, and the app, ticked): `/usr/local/bin/aipermiler-core` with the postinstall `build/macos/core-scripts/postinstall` (`service install` for the user at the console, `launchctl asuser`; on an update, every logged-in user with the agent gets `service install` again, which reloads the agent on the new binary), and `AIpermiler.app` in `/Applications` (component plist: not relocatable, upgrade in place). The release workflow uploads the `.pkg` to the release. Pieces and the postinstall are tested with stand-in commands (`tests/macPackage.test.ts`); **the package has not been run on a real Mac yet** (#375).
- `npm run package`: build + core + `scripts/package.js` → `.dmg` on macOS, `.exe`/NSIS on Windows (electron-builder), in `release/`. On Linux `scripts/package-linux.js` (#373, #386, decisions 7 and 9 revised on #152): the AppImage with its bundled core; the **complete** `.deb`, `aipermiler_<version>_<arch>.deb`: electron-builder's app `.deb` without a bundled core (electron-builder runs once per target, because `extraResources` is per platform), rebuilt by `buildCompleteDeb` (`scripts/build-core-package.js`, `dpkg-deb -R`/`--build`) with `/usr/bin/aipermiler-core` and the systemd user unit `build/linux/aipermiler-core.service` (a Go test keeps it equal to the one `service install` writes), `Provides`/`Conflicts`/`Replaces: aipermiler-core`, postinst = electron-builder's then the core's, prerm = the core's, postrm = electron-builder's; the **core-only** `.deb`, `aipermiler-core-<version>-linux-<arch>.deb` (named without `_<arch>.deb`, so the 0.6.7 in-app update, which takes the first `*_amd64.deb`, gets the complete one), and the core tarball. The maintainer scripts in `build/linux/core-deb/`: postinst runs `service install` for the installing user (`SUDO_USER` or `PKEXEC_UID`, through `runuser`) on a first install and on an upgrade from a version older than `FIRST_SERVICE_VERSION` (the complete `.deb` sets the first complete release: over the 0.6.7 all-in-one or the 0.6.8 app-only package there was no service of its own), otherwise `try-restart` for every logged-in user; prerm on removal stops and disables the package's unit, a user's own unit is left alone. The release workflow uploads the `.deb`s and the tarball next to the AppImage. Tested in a Debian container with systemd: see #386.
- Main-process bundle (#36): electron-builder's `beforePack` hook (`scripts/bundle-main.js`) replaces `dist/main.js` and `dist/preload.js` with esbuild bundles (CommonJS, `node24` for Electron 45), and `build.files` packs only those two files and `dist/renderer/`. `date-fns` and its dependencies live in the bundles, so it is a dev dependency; the app has no runtime dependency since the Agent SDK left it (#299). Paths to the renderer and preload come from `main/appDir.ts` (the entry's folder), never from a module's own `__dirname`, which differs between the bundle and the plain tsc output used by `npm start` and the tests. The asar went from 18 MB to 5.6 MB.
- `npm run package:test`: version `<version>.dev.<timestamp>` (the core gets the same), never published; the core is cross-compiled for each package right before it. The Windows NSIS `.exe` needs Wine (or Windows); without it, a ready-to-run `.zip`. This is the preferred way to try a change on a real machine.
- Linux: software centers read AppStream metadata, not the `.deb` control file. `build/linux/com.suppressio.aipermiler.metainfo.xml` (license, author, EN + IT description, releases) is installed to `/usr/share/metainfo/` by the `deb.fpm` config in `package.json`; the `.desktop` entry has `Name=AIpermiler` and is installed as `com.suppressio.aipermiler.desktop`, the AppStream component id: `desktopName` in `package.json` with `linux.syncDesktopName` gives the file name, Electron's `app_id` / `WM_CLASS` and `StartupWMClass` the same value, so desktops tie the running window to the launcher entry, and `<launchable>` in the metainfo names that file (`tests/linuxDesktopEntry.test.ts`). The `<release>` entry of each version is added by `scripts/sync-metainfo.js` (`npm version` runs it, or `npm run metainfo:sync`); CI runs `npm run metainfo:check` and `appstreamcli validate` on the file, so a missing entry or an invalid file fails the build.

### Cross-platform build (GitHub Actions)

`.github/workflows/build.yml` builds on macOS, Windows and Linux in parallel from the same commit:

- every job sets up Go and builds the core on its own runner, for its own OS and architecture, before packaging;
- a pushed `v*` tag (e.g. `v0.4.0-beta`) → lint, tests, packages attached to the GitHub Release of the tag; `-rc` tags (e.g. `v0.4.14-beta-rc.1`) are skipped;
- a manual run (`gh workflow run build.yml`, or the Actions tab) → test build: packages only as run artifacts (14 days), no release, no update notification.

`.github/workflows/ci.yml` runs lint and tests on Linux for every PR to `next` and every push to it.

`.github/workflows/macos-checks.yml` (#174, #193, #212) runs by hand (`gh workflow run macos-checks.yml`), and on a PR that changes it or `scripts/macos-checks/`, on a GitHub-hosted Apple Silicon runner that is discarded after the job. `scripts/macos-checks/run.sh` installs the `.pkg` built there (service and app included), then Codex (npm, Homebrew, VS Code extension, desktop app) and Claude Code (native installer, npm, Homebrew, VS Code extension) one at a time, then both with npm under nvm, fnm, volta, mise and asdf (#411), and reads each through the installed core from the shell and from a launchd job. Nothing is signed in: the report (job summary and artifact) shows the signed-out answers, to be read by hand. The checks that need a sign-in are done by hand: Claude's Keychain read by the core's launchd agent on the Intel macOS VM (#193, docs/CLAUDE-USAGE-SOURCE.md), Codex quotas on a real Mac (#174).

Packages are not signed: macOS Gatekeeper and Windows SmartScreen show a warning at install time.

---

## Project structure

```
aipermiler/
├── gocore/                    ← Go core (one binary, aipermiler-core): provider adapters, pacing, history, always-on service, CLI (+ tests)
├── main.ts, preload.ts        ← Electron main process (wiring) + secure bridge to the renderer
├── main/                      ← windows, tray, notifications, client of the core's CLI and service, per-provider branches, main-process i18n
├── renderer/                  ← widget and Settings window (vanilla HTML/CSS/TS) + UI i18n
├── services/                  ← HTTP helper with timeout, response shapes and format drift, update check, GitHub host validation (+ tests)
├── diagnostics/               ← format-drift report and diagnostic report file
├── store/                     ← Electron's own settings (plain owner-only JSON file), defaults, normalization, migration
├── budget.ts, core/           ← legacy TypeScript pacing: a few helpers still used, and the reference side of the pacing parity
├── agents/                    ← Claude agent for usage advice (stub)
├── types/                     ← shared TypeScript types and the IPC contract
├── tests/                     ← test helpers, the IPC contract guard, migration script tests
├── scripts/, build/           ← build and packaging scripts, packaging resources
├── docs/                      ← documentation, English + Italian (this file too) + README screenshots (synthetic data)
└── README.md, AGENTS.md       ← user guide, instructions for coding agents (CLAUDE.md only imports AGENTS.md)
```

Further reading:

- [`ARCHITECTURE.md`](ARCHITECTURE.md) — data model, windows, indicators, extensibility
- [`CORE-CLI.md`](CORE-CLI.md) — the Go core's CLI, service and JSON contract
- [`PACING.md`](PACING.md) — the pacing model: definitions, edge cases, invariants, state, example tables
- [`RESEARCH.md`](RESEARCH.md) — what can really be read from the Claude, Copilot and Codex APIs, and with which limits
- [`EVOLUTION.md`](EVOLUTION.md) — dated record of the project's changes, decisions and release history
- [`PLAN.md`](PLAN.md) — the original day-by-day plan
- [`AGENTS.md`](../AGENTS.md) — instructions for coding agents: stack, architecture rules, workflow

## Security rules

- `nodeIntegration: false` and `contextIsolation: true` always: the renderer never has direct access to Node.js; every value coming from it through IPC is validated.
- No provider secret in the app: the Copilot token and the GLM plan key live in the OS keyring, owned by the Go core (#179, #390); Codex keeps nothing secret, and Claude is read through the user's own Claude Code sign-in. The Copilot OAuth client secret and the GLM plan key are typed in Settings and handed to the core's service in the request body (then to the core on stdin, #338, #391), never saved by the app. No secret reaches the renderer, the logs or the diagnostic report (`main/serviceCopilot.test.ts`).
- URLs opened in the browser are built in the main process from fixed prefixes, never taken from the renderer.

## Project status

- ✅ Claude, Copilot, Codex and z.ai GLM read by the Go core: Claude through the user's own Claude Code (`/usage` in a PTY), Codex through `codex app-server`, Copilot (personal plans, and company seats on a `.ghe.com` tenant; a github.com seat managed by an enterprise exposes no data, see `RESEARCH.md`) and GLM with a token in the OS keyring
- ✅ Always-on core service: the only reader of the providers, keeps the history and computes the pacing; the app shows its snapshot, the CLI is the fallback when the service is not running
- ✅ Several accounts, English/Italian UI, update check, format-drift diagnostics, diagnostic report
- ✅ Own visualizations: daily consumption vs moving budget, window verdicts, instant gauge, pace percent and consistency, value per token
- ✅ Strict TypeScript (`noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, …), type-aware ESLint at zero findings, unit tests on every pure module; Go core with strict lint and tests
- ✅ Cross-platform CI publishing pre-releases; local test builds
- ✅ Shared IPC contract between main, preload and renderer (`types/ipc.ts`)
- 🟨 Advice agent (`agents/advisor.ts`) still a stub
- 🟨 Unsigned packages: Gatekeeper and SmartScreen warn at install time
