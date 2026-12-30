# AGENTS.md — AIpermiler

Instructions for every coding agent (Claude Code, Codex, pi, Copilot). Read it in full before touching the code.

This file holds rules and architecture only: no release history (git log, release notes), no milestone plans or
issue status (GitHub). Do not add them.

---

## What this project is

**AIpermiler** is an Electron desktop app that monitors AI token usage (Claude, GitHub Copilot, Codex, the z.ai GLM Coding Plan and Mistral) and computes an optimal daily budget so the quota lasts until renewal. It shows an always-visible widget with daily consumption against the ideal budget, end-of-period projection, pace metrics and tips derived from real data. UI in English and Italian.

The providers, the history and the pacing live in a Go core (`gocore/`): an always-on per-user service reads the providers on its own loop and serves a pacing snapshot over a loopback API; the Electron app is its client and shows that snapshot.

**Languages:** the conversation with the user is in **Italian**. All **code** (identifiers, comments, test names, logs, internal error messages) is in **English**. Human-facing **documents** exist in English (`X.md`, primary) and Italian (`X.it.md`, secondary) with a language switcher at the top; this file is English only.

---

## Stack and dependencies

| Role | Technology |
|---|---|
| Language | TypeScript, `strict: true` + `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, `noUnusedLocals/Parameters`, `noImplicitReturns`, `noFallthroughCasesInSwitch`, `noImplicitOverride`. No `any` |
| Core | Go module in `gocore/` (one binary `aipermiler-core`, CLI + service), strict lint + depguard |
| Desktop shell | Electron (current LTS) |
| UI | Vanilla HTML + CSS + SVG — no framework, no bundler. The renderer compiles to native ES modules (`<script type="module">`) |
| i18n | No library: typed flat dictionaries (`renderer/i18n/`, `main/i18n/`) + `Intl` |
| Persistence | Core: `store.json` (settings, accounts, history), one writer, the service. Electron: its own UI settings in a plain owner-only JSON file (`store/fileStore.ts`), normalized at startup (`store/normalize.ts`) |
| Build | `tsc` (three configs: `tsconfig.json` main/preload/services/store/budget/agents/tests — CommonJS; `tsconfig.renderer.json` renderer — ES modules; `tsconfig.renderer.test.json` renderer tests only, adds Node types) + `scripts/copy-assets.js` |
| Lint | ESLint + typescript-eslint `strictTypeChecked` (`eslint.config.mjs`) |
| Tests | `node:test` + `node:assert` (no external test library); coverage via Node's built-in `--experimental-test-coverage`. Go: `go test` |
| Packaging | electron-builder; main process and preload bundled with esbuild at pack time (`scripts/bundle-main.js`); custom Linux/macOS/Windows packaging scripts that ship the core |
| Runtime | Node.js 22 LTS |

**Do not add dependencies without asking.** Every new library must be justified and agreed before installing it. Agreed so far: TypeScript, `@types/node`, ESLint + `@eslint/js` + `typescript-eslint`, esbuild (dev dependencies); in the Go core, `github.com/zalando/go-keyring` for the OS keyring and `github.com/creack/pty` for the Claude PTY.

---

## Project structure

```
aipermiler/
├── AGENTS.md, CLAUDE.md (only `@AGENTS.md`), README.md / README.it.md (user guide only), LICENSE
├── docs/                        ← every other document, EN + .it.md: INSTALLATION, USAGE (user guides), DEVELOPMENT,
│                                  CORE-CLI (JSON contract v1), ARCHITECTURE, PACING (source of truth of the pacing model),
│                                  RESEARCH (what the provider APIs expose), EVOLUTION (dated record), *-USAGE-SOURCE,
│                                  UPGRADE-*, PLAN (historical), screenshots/ (synthetic data only)
├── .github/workflows/           ← ci.yml (lint + tests + Go checks on PRs), build.yml (packages), macos-checks.yml
├── build/                       ← electron-builder resources, linux/ and macos/ core scripts, windows/installer.nsi — TRACKED, not an output
├── scripts/                     ← build, packaging and user migration scripts; spikes/ = throwaway research code
├── gocore/
│   ├── cmd/aipermiler/          ← the binary; cmd/pacingcheck
│   ├── contract/v1/             ← normative JSON fixtures shared by Go and the TypeScript clients; service/ = the service's documents
│   └── internal/                ← claude, codex, copilot, glm, mistral (provider adapters, registered in provider.Default()),
│                                  pacing/ (quotaperiod, history, pace, outlook, advice, insights, snapshot), refresh/ (service loop
│                                  and policy), service/ (lock, loopback API, api.json), autostart/, store/, secrets/ (keyring),
│                                  insights/ (Claude Code session JSONL), usage/ (model and contract),
│                                  bindiscovery/ (binary discovery steps shared by codex and claude), pathlist/,
│                                  pacinglog/ (monthly log of the pacing's inputs, write-only), …
├── types/index.ts, types/ipc.ts ← shared types and the IPC contract (runtime-free)
├── main.ts                      ← Electron main process: wiring only
├── preload.ts                   ← contextBridge renderer ↔ main
├── main/                        ← main-process modules, test next to each: ipc.ts (typed wrappers), core.ts + coreClient.ts
│                                  (the core CLI), serviceClient.ts / serviceSnapshot.ts / usageReader.ts (what the widget
│                                  shows), serviceSettings.ts, serviceCopilot.ts, serviceControl.ts, providers.ts +
│                                  coreRequests.ts (per-provider branches), tray*, paceNotices.ts, windows.ts, i18n/
├── renderer/                    ← widget (index.html, app.ts) and Settings (settings.html, settings.ts); one small module
│                                  per concern with its test; dom.ts (byId); i18n/ (en.ts reference, it.ts)
├── services/                    ← _http.ts (fetch with timeout), _shape.ts (FormatDriftError, shapes), updates.ts, githubHost.ts
├── diagnostics/                 ← format-drift issue drafts, manual diagnostic report, log buffer
├── store/                       ← Electron's settings file (fileStore), defaults, merge, normalize, legacy migration
├── budget.ts                    ← a few helpers the app still imports (local day keys, window utilization, critical
│                                  window). No pacing logic here: the Go core computes it
├── agents/advisor.ts            ← dormant stub (HYP#29)
└── tests/                       ← IPC contract guard, migration script tests, helpers
```

---

## Architectural rules — DO NOT deviate

### Electron security
- `nodeIntegration` always `false`, `contextIsolation` always `true`.
- The renderer never has direct access to Node.js: everything goes through `preload.ts` via `contextBridge`.
- No provider secret in the app: the Copilot token and the GLM and Mistral API keys live in the OS keyring, owned by the Go core; they reach the core on stdin, never argv. Codex keeps nothing secret. Secrets typed in Settings (Copilot OAuth client secret, GLM plan key, Mistral API key) go to the core's service in the request body, never saved by Electron (`main/serviceCopilot.ts`). Any secret still in the Electron store stays in the main process — never in the renderer, never in localStorage. `settings:get`/`settings:set` redact secrets towards the renderer (`providers.redactSecrets`) and preserve the real values on write (`providers.preserveSecrets`).
- IPC channels and payload types are declared once in `types/ipc.ts`; main registers through `main/ipc.ts` (`handle`/`listen`/`sendToRenderer`), the preload through typed helpers on the same maps. A new channel = one entry there. The renderer tsconfig has `rootDir: "."` so it can import `types/`; those files must stay runtime-free.
- Every value coming from the renderer through IPC is `unknown` and is validated in the handler (`requireString`/`requireBoolean`/`requireOneOf` in `main.ts`). `settings:set` accepts only Electron's own renderer-editable sections (`ui`, `diagnostics`, `updates`) and normalizes the patch before writing. Accounts and the core settings go to the core's service (`settings:saveCore`, `main/serviceSettings.ts`): the service is the only writer of `store.json`, Electron never writes it, and without a service Settings shows them read-only.
- URLs opened with `shell.openExternal` come from the main process (store/constants), never from the renderer; update URLs must start with the project repository prefix.

### Cross-platform
- No hard-coded path separators: always `path.join()`/`path.resolve()` (`filepath` in Go).
- No `shell.exec()` or OS-specific commands.
- Think through every path on Windows, macOS and Linux before writing it. The service runs under systemd/launchd/the Windows Run key, with their `PATH`, not the user's shell.

### Service interface
Every provider is read by the Go core. `main/core.ts` runs `aipermiler-core usage <provider> --json`, or reads the same document from the core's service when it runs (`main/serviceClient.ts`, the CLI as fallback), and gets `RawAccountUsage` (contract v1, docs/CORE-CLI.md; types in `types/index.ts`, multi-window rationale in docs/ARCHITECTURE.md §0):

```ts
// RawAccountUsage = { planTier, subscriptionRenewsAt, quotaWindows: QuotaWindow[] }
// QuotaWindow    = { id, label, periodType, periodLength, unit: 'percentage'|'count', used, total, resetsAt }
```

A failure is an explicit error (contract error codes → `CoreProviderError`, `FormatDriftError`, `CoreBinaryError`…) — never `null`/`undefined` silently. The service records the history and computes the pace; Electron reads its pacing snapshot (`main/usageReader.ts`) and keeps no history.

Adding a provider = an adapter in `gocore/internal/` (registered in `provider.Default()`, fixtures, docs/CORE-CLI.md) + a branch in every function of `main/providers.ts` (exhaustive switches make tsc fail if one is forgotten) and in `main/coreRequests.ts` + a detail template in `settings.html` + dictionary keys. A billing-cycle window known to be monthly declares `periodLength: 1`: `null` silently disables its pacing.

### Error handling
- Every network call has an explicit timeout (max 10 seconds) — use `services/_http.ts` (Go: `internal/github` client). One exception: `POST /api/v1/refresh` to the core's own loopback service waits for the whole run it asked for (5 min, `main/serviceSnapshot.ts`).
- If the data cannot be read, the UI shows the last known data with the timestamp of the last successful update.
- Never a blank screen or a silent crash: no floating promises (`runDetached` in main, `runGuarded`/`guarded` in the renderer); startup failure shows an error dialog and quits.
- No heavy synchronous work on the main process: the settings store reads the whole file on every `get` and rewrites it on every `set`.

### Diagnostics: automatic "format drift" report
When a provider response no longer matches the expected format, the core returns a `format_drift` error with the response shape, mapped to `FormatDriftError` (`services/_shape.ts`, `main/coreClient.ts`). `main/usageReader.ts` passes every failed or stale read to `maybeReportFormatDrift()` in `main.ts`:

- **Never automatic publishing**: only a pre-filled GitHub issue draft opens in the system browser (`shell.openExternal`, via `diagnostics/githubIssue.ts`); the user reviews and submits it by hand. The app has and uses no GitHub token.
- **Never real values in the report**: only the response "shape" (field names + `typeof`), never usage values or real dates. The body is in English (public repository).
- **Deduplicated by structure signature** (`shapeSignature()`), signatures stored in `store.diagnostics.reportedSignatures` and expired 24 hours after their draft (`liveSignatures()`).
- **Can be disabled** in Settings (`diagnostics.autoReportFormatDrift`, default `true`).

**Manual diagnostic report** (Settings → Diagnostics): after an explicit confirmation (native dialog listing what goes in and that nothing is sent), one text file in Downloads (`diagnostics/report.ts`) with, per connected account (named "<Provider> #n"): the raw usage response redacted by `redactResponse()` (`diagnostics/githubIssue.ts`), the settings that affect pacing (no labels, host only as github.com / "a .ghe.com tenant"), the app's reading of the data, recent history; plus environment, a `system` section (`main.ts reportSystem`: time zone, screens, memory/CPU of the app, timings, core count, RAM rounded to GB — never CPU/GPU models, computer/user names, paths or ids) and the last main-process errors/warnings (`diagnostics/logBuffer.ts`, memory only). Free texts go through `neutralize()` and `shortError()`. The folder is shown and a short GitHub issue draft opens: the user attaches the file by hand, or not. Unlike the drift report it **does** carry usage values; never credentials, ids, names or free text.

### Store (Electron)
- `aipermiler-config.json` in userData, plain JSON, owner-only (`0o600`), written atomically, read from the file every time so that two app instances keep each other's writes (`store/fileStore.ts`, HYP#463). It holds no secret: never add one. A file electron-store 8 encrypted is read once and rewritten; an unreadable one is kept aside as `.unreadable-<time>` and the app starts from the defaults.
- The store on disk is normalized at startup and after every `settings:set` (`store/normalize.ts`: deep merge with `store/defaults.ts`, wrong types replaced, legacy schemas migrated). Therefore `AppSettings` types are true: read top-level keys with their types, **never** dotted paths with casts (`store.get('a.b') as T`) and never `?? []` fallbacks; `set` takes a top-level key or one typed dotted level (`'ui.bounds'`). A new field only needs to be added to `store/defaults.ts`.

### Internationalization
- Every user-visible string goes through `t()` (renderer: `renderer/i18n`, main: `main/i18n`) or a `data-i18n*` attribute in HTML (English default text in the markup). A new key goes into `en.ts` **and** `it.ts` (the compiler enforces key parity, the tests also check placeholders).
- Main and renderer own their texts separately (separate TS projects); `resolveLocale` must stay identical in both.
- Tips, verdicts and similar are **data** (`{ key, params }`), composed into sentences by the renderer. Technical error messages stay English; `friendlyErrorMessage` frames known cases in the user's language.
- Numbers and dates via the `Intl` helpers in `renderer/i18n/index.ts`, never a hard-coded locale.
- Day keys are LOCAL `YYYY-MM-DD` (`localDateKey`/`parseDateKey`, `renderer/dates.ts`): never `toISOString().slice(0, 10)` or `new Date('YYYY-MM-DD')`, which are UTC.
- Documents: update both `X.md` and `X.it.md`. The README is for a new user: what the app does, the short install, the first start, privacy. Installation details go in docs/INSTALLATION.md; what each indicator, setting and notification means and how to read it in docs/USAGE.md (update it whenever an indicator changes); developer content in docs/DEVELOPMENT.md; the dated record of changes in docs/EVOLUTION.md. Follow the `docs-layout` skill (agent-harness). Screenshots use synthetic data only.

### Code quality
- `npm run lint` must stay at **zero findings** (it gates CI). Do not turn off a rule to hide a real problem.
- No `!` non-null assertions in production code: `byId()` in the renderer, explicit checks elsewhere.
- Values from outside (IPC, network JSON) are typed `unknown` / `T | null` and narrowed.
- No optional parameter with a "safe" default for something that must be wired (e.g. the Copilot host): make it required so the compiler catches a missing value.
- `[hidden]` loses to an author `display`: keep the global `[hidden] { display: none !important }`.

---

## Core business logic

### Pacing
Computed by the Go core (`gocore/internal/pacing`), specified in `docs/PACING.md` (definitions, IDs, edge cases, invariants, example tables). The app computes no pacing: it shows the service's snapshot. Pacing works on working units (the per-account work schedule), not calendar days; the period end is the window's `resetsAt`, then the provider's `subscriptionRenewsAt`, then the manual renewal day (Settings locks the manual field when the provider reports every paced window's reset, `renderer/renewal.ts`).

### Pace notifications (docs/PACING.md §3.17)
- Level **Off / Excess only / All** (default All), a core setting (`notifications` in `store.json`).
- Over-use: a window of the snapshot has `overuse` (projection ≥ 115, steps of 10, with the run-out day or time): a higher step than the last one notified, at most once a day on day-based windows, every step on rolling-hours ones. Almost out (Excess only and All): `almostOut` (98 ≤ used < 100), once per window and period. Under-use (All only): `underuse` (three quarters of the period gone, projection < 80), once per window and period. `main/paceNotices.ts` decides, with `store.meta.paceNotices` (per account, window and reset).
- Today's pace: a window has `paceAlert` (today's consumption above 1.5× today's budget), at most once per day per account (`store.meta.notifiedToday`); not at level Off.
- Every pace notification shown is recorded by `main/noticeLog.ts` (`pace-notices.jsonl` in userData), for the tuning of the constants.
- The tray's critical alert follows the over-use; today's used/budget turns orange at a fixed 80% of the budget.

### Auto-refresh
- The core's service reads the providers on its own loop (configured interval, 5 minutes while consumption rises, per-account backoff, 1-minute manual cache; `gocore/internal/refresh/policy`) and keeps the history. Electron reads the service's snapshot once a minute (a loopback read, never a provider read) with one `setTimeout` re-armed after every read, also with the window closed, and sends it to the renderer (`usage:update`).
- The refresh button, the tray and a sign-in or disconnection send `POST /api/v1/refresh` with their mode (`manual`, `forced`), then read the snapshots. Reads do not overlap: one queued at most, with the stronger mode.
- Without a service the widget shows the raw values read through the CLI and says the service is not running, at the configured interval (default **30 minutes**, at least 5); a manual refresh reuses a CLI read under a minute old, a forced one always reads, a failed read keeps the last values as stale. An account the service cannot answer for is read the same way, alone, without the note.

### Update check
- At startup (packaged app only) and every 24h: GitHub Releases list (not `/releases/latest`, which skips pre-releases; pre-releases are offered only to whoever runs one), one notification per version, download opens in the browser. No electron-updater (unsigned packages).

### Advisor agent (dormant, HYP#29)
`agents/advisor.ts` is a stub, not wired. If HYP#29 goes ahead: specific, practical advice (never generic); `model` `claude-sonnet-4-6`, `max_tokens: 1000`; context = last 7 days of consumption, current daily budget, services used; result cached in Electron's settings store, regenerated at most once every 24 hours; plain HTTP through accounts the user already connected, no Anthropic SDK.

---

## What NOT to do

- Do not invent API endpoints not documented in `docs/RESEARCH.md`.
- Do not sign in to claude.ai or collect, store or forward claude.ai credentials or session tokens: Anthropic forbids it for third-party apps ([Claude Code legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)). Claude data comes only through Anthropic's own binaries and sign-in. `main/claude-auth.ts` only deletes sessions stored by old versions.
- Do not sign in to chatgpt.com or store ChatGPT cookies or tokens: Codex is read only through the user's own unmodified `codex` binary and sign-in, by the Go core. Never read or copy `auth.json` or anything under `CODEX_HOME`.
- Before adding a data source, read the provider's policy on third-party access, not only whether it works.
- Copilot tokens go only to github.com or the account's own `<tenant>.ghe.com` (`services/githubHost.ts`, `gocore/internal/github`).
- Animations are allowed but must be switchable off in Settings, low-key, carry state, and off with `prefers-reduced-motion`. Keep them in the visible widget renderer only (never the tray), animate only `opacity`/`transform`, and stop timers when hidden. With animations disabled, only the refresh icon rotates during refresh; reduced motion uses a static refresh state. Not an animation: the tray badge's critical alert alternates frames every 2 s while another view is over the threshold; it does not follow `ui.animations` or reduced motion.
- Do not expose secrets or credentials in any git-tracked file, chat, commit, issue or log — not even for tests.
- Do not use `any`. If a type is really dynamic use `unknown` with explicit narrowing.
- Do not make unrequested architectural refactors: if you see a structural problem, report it before fixing it.
- Do not write user-visible text outside the i18n dictionaries, and do not write code comments in Italian.

---

## Workflow for agents

1. **New feature:** always use plan mode before writing code — describe what you will do and wait for confirmation.
2. **Bug fix:** describe the bug, the likely cause and the proposed fix before applying it.
3. **Before a release:** `npm run lint`, `npm test`; review `agents/`, `services/` and `main.ts` for calls without timeout, secrets in the renderer, non cross-platform paths, `setInterval` leaks.
4. **UI changes:** verify visually without asking the user for screenshots — offscreen rendering works in this environment: `env -u ELECTRON_RUN_AS_NODE xvfb-run -a npx electron --no-sandbox <script>` with a `BrowserWindow` `show: false` + a fake preload + `webContents.capturePage()`. Check both languages.

### Branches
The shared git rules apply (agent-harness, GIT-*): `next` is the default branch, PRs merged with rebase and `Refs #n`; `main` only receives the release PR or a `hotfix/*` PR. Agents run by the dispatcher work on the branch prepared for them (`agent/<n>-slug`) and do not push.

### Pacing changes: spec, tests, code
Any change to a quantity in `docs/PACING.md` §3 (values, verdict, tips, notification thresholds) goes in this order, in the same PR:

1. update `PACING.md` and `PACING.it.md` (definition, edge case, invariant, example row);
2. write the Go tests from the example rows and invariants, naming the ID (e.g. `D-3.20`, `I-3`); `cmd/pacingcheck` (CI) fails if an ID has no test;
3. change the code in `gocore/internal/pacing` until they pass.

Presentation-only changes (layout, wording, colours that don't change a threshold) skip step 1. Review flags a PR that changes the indicators without touching `PACING.md`.

---

## Build and test

- `npm run build` — compiles the three TS configs and copies html/css into `dist/renderer/`. Output always in `dist/`, never committed.
- `npm start` — build + Go core (`scripts/build-core.js --dev`, needs Go, skipped when `AIPERMILER_CORE_BIN` points to a core) + `electron .`
- `npm run lint` — ESLint, must be zero findings.
- `npm run typecheck` — `tsc --noEmit` on every config.
- `npm test` — build + `cd dist && node --env-file-if-exists=../.env.test --test`. **Not** `node --test dist` from the root: on Node 22 a bare directory argument fails with MODULE_NOT_FOUND. Unit tests mock `fetch` and never touch the network.
- Go: see docs/DEVELOPMENT.md → Go core checks (CI job `go-checks`).
- `npm run coverage` — tests with Node's built-in coverage (counts only files imported by at least one test).
- `npm run package` — build + Go core + `scripts/package.js` (installers in `release/`, **not** `dist/`): Windows NSIS installer with components (`build/windows/installer.nsi`), macOS `.pkg` with the core in `/usr/local/bin` and the app, Linux AppImage, complete `.deb` (app + core + service), core-only `.deb` and tarball.
- `npm run package:test` — LOCAL test build: lint + tests like CI, then the Linux `.deb`s, the core tarball and the Windows packages in `release/test/`, version `<version>.dev.<timestamp>`, never published. The preferred way to try changes: the user shares the files over the local network.

### CI (GitHub Actions)
- `ci.yml`: lint + tests + Go checks on every PR to `next` and every push to it, the Windows installer compiled on every PR.
- `build.yml`: a pushed tag starting with `v` → **release** (`-rc` tags excluded); a manual run → **test build** (`<version>.dev.<run number>`, run artifacts only, no release, no update notification). Builds on macOS, Windows and Ubuntu; packages attached to the GitHub Release. Release notes are written by hand (EN + IT).
- No code signing (`CSC_IDENTITY_AUTO_DISCOVERY: false`): Gatekeeper/SmartScreen warn at install time.
- `package.json` `author` must carry an email (Debian "Maintainer"): the GitHub noreply address, never a real one.

### Real accounts
No integration tests: the core's adapters are tested against fakes. Real accounts are checked by hand with the core binary (`aipermiler-core usage <provider>`); **never provide credentials in chat**.
