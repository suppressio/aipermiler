🌐 **English** | [Italiano](EVOLUTION.it.md)

# Project evolution

> Dated record of how the project has changed: the retrospective opened after the MVP, then `## Update (YYYY-MM-DD)` sections, newest last, with the decisions, the completed changes and the release history up to v0.7.0. The current design is in [ARCHITECTURE.md](ARCHITECTURE.md) and [PACING.md](PACING.md); the original three-day plan in [PLAN.md](PLAN.md).

---

## Baseline frame (assumptions confirmed by the user, 2026-08-31)

These assumptions correct/narrow the scope compared with a first, more "open" reading of the directions below — they must be kept in mind in every later evaluation:

- **The user is and remains the developer**, owner of their own credit budget (bought, obtained with a free plan, or assigned by their company). There is no multi-user audience to serve.
- **An agent or an external CLI reading the app's data acts on behalf of the developer**, it is not a foreign consumer — an extension of the same user, not a third-party audience owed a contract that stays stable over time. This lowers the perceived cost/risk of a local API (point 2 below), but does not remove it: an unauthenticated local process can still be reached by any other process on the same machine, not only by the developer's tools.
- **A large transformation is fine**, not just an internal refactor — the user explicitly calls it an **evolution**, not a problem to minimize.
- **Inherited technical debt is to be paid off along the way**, not all at once (e.g. the open bug of the Copilot tab after login, `workSchedule.hoursPerDay` not used yet by `budget.ts`) — no urgency stated on these, they stay in the `CLAUDE.md` log.
- **The interface is considered relatively mature** (skins, dragging, tabs, icons — recent work judged enough for now). The most felt gap is not the UI itself but that the content shown stays too close to what Anthropic already offers in its own dashboard.

---

## The 5 directions

1. **Move away from the provider's view.** The goal is not to show the same numbers/charts Claude or GitHub already expose in their dashboards, but to decide independently which data really helps efficiency. The existing derived metrics (`efficiencyIndex`, instant/sustainable gauge, star rating, `generateDailyTip`) already go this way; still a direct copy of the provider UI are the "Weekly trend" chart (the same bar-chart-per-day as claude.ai) and the per-quota-window tabs (a plain side-by-side of the two metrics Anthropic exposes).

2. **Separate data/backend from the UI, with an internal API.** `main.ts` today mixes fetch orchestration, snapshot computation (`computeAccountSnapshot`/`computeWindowSnapshot`) and IPC/broadcast in the same file, with the snapshot computation written against the Electron store (not pure like `budget.ts`). The goal is for data to come before the interface — the UI is a "courtesy", not the product. The app must be able to live in the system tray only (the main process already runs headless with the window closed — that part exists), exposing the same data outside its own renderer too: an agent building its own MCP on top, or an independent client written by others (e.g. a Go CLI), both always on behalf of the developer who owns the data.

3. **Multi-provider genericity (OpenAI, z.ai, others).** The contract already imposed by CLAUDE.md (`fetchUsage(credentials): Promise<RawAccountUsage>` with a normalized `QuotaWindow`) is already a suitable base to add new providers at the single-service level. The real bottleneck is higher up: `AppSettings.accounts` has only two named slots (`claude`/`copilot`), not a dynamic registry — and so do the Settings panels and the account tabs in the widget.

4. **Redefine "efficiency" from pacing to value per token.** `efficiencyIndex`/`efficiencyRating` measure today how much the real consumption pace deviates from an ideal pace that avoids running out of quota — not whether that consumption is well spent. The signal for a value-per-token analysis already exists but is isolated: the local insights (today the Go core, `gocore/internal/insights`) read context size, session length, tool/MCP usage, but today it is an informational panel disconnected from the quota consumption numbers (and it covers only Claude, not Copilot). The leap in value would be crossing the two sources for actionable advice ("you consume fast *because* X") instead of just a thermometer.

5. **Electron's resource cost, even with the window closed.** Even in tray-only mode the main process and much of the Chromium/GPU runtime stay resident to keep the icon and polling alive — a conceptually simple workload pays the overhead of a full browser. It ties into point 2: if the core is extracted as a standalone Node process, the always-on piece might no longer be Electron. A trade-off not to underestimate: the tray icon and auto-start at login are provided for free and cross-platform by Electron today; removing it from the always-on piece means reimplementing them per platform.

---

## Points of attention from the "outside" analysis

- The 5 points are not independent initiatives: they are the same direction (from "widget" to "personal data platform about AI usage, with the UI as one client among many") seen from 5 angles.
- The structural irony of point 2: the app already has a whole diagnostics discipline for when *a provider's API* changes format under it (`FormatDriftError`). If the app itself becomes an API consulted by other developer tools, it will face the same problem in reverse (stability of its own contract over time) — there is no thinking on how yet. Answered in #26: a versioned contract with shared fixtures, see [CORE-CLI](CORE-CLI.md).
- A non-trivial tension between points 1/3 (parity between providers) and point 4 (the richest insight exists only for Claude via local files): the more is invested in deep analysis, the more asymmetric the product becomes in favour of Claude.
- Point 5 is an unmeasured hypothesis today: nobody has verified how much RAM/CPU the app really uses in tray-only mode on a real machine — before investing in a solution (expensive: independent daemon + packaging/auto-start per platform), the problem is worth quantifying.
- There is a low-cost alternative for much of the need in point 2: an on-demand headless CLI command (e.g. `--json`/export) instead of an always-on server with network authentication — see row "2b" in the table below.

---

## Cost/benefit evaluation

| # | Direction | Benefit | Cost | Risk | Dependencies |
|---|---|---|---|---|---|
| **1** | Move away from the provider's view (own chart/tabs, not a copy of Anthropic) | High — really sets the product apart from the Anthropic dashboard; the derived metrics already exist, the right visual hierarchy is missing | Low — no new infrastructure, mainly deciding what to promote and what to demote in the UI | Low, reversible | None — can start right away |
| **2a** | Extract a pure core (fetch+snapshot) from `main.ts` | Medium directly, high as a prerequisite — unlocks 2b/2c, testability, reuse | Medium — a real refactor, but covered by 91+ existing tests, low regression risk | Low | None |
| **2b** | On-demand headless CLI (`--json`/export) invoked by the developer or their agent | High for its cost — covers "the agent does the developer's bidding" with no network, ports, daemons | Low, builds on 2a | Low — no new network surface | 2a |
| **2c** | Always-on local HTTP server (continuous/remote access) | High but only if continuous access is really needed, not on demand | High — local authentication still needed, lifecycle management, unresolved whether it lives inside or outside Electron | Medium — new resident surface | 2a, and only if 2b proves insufficient |
| **3** | Multi-provider genericity (schema/UI) | Low today — no second real provider connected yet | Medium if done now on its own; much lower if done together with the 2a refactor | Risk of over-engineering for a hypothetical need | Better done during 2a, not as a separate intervention |
| **4** | Redefine efficiency: pacing → value per token | High — the closest to the app's stated purpose | Medium-high — crossing two sources separated today, risk of weak correlations if rushed | Medium — a bad insight undermines trust more than no insight | Pays off more after point 1 |
| **5** | Reduce Electron's cost in tray-only mode | Unknown — nobody has measured how much it really weighs today | High if really solved (independent daemon + packaging/auto-start for 3 OSes) — the most expensive item on the list | High: risk of investing heavily in a problem that may be more theoretical than real | None for the measurement; 2a if it is then decided to act |

---

## Suggested sequence

1. **Point 1** — low cost, high benefit, no dependency.
2. **2a**, together with **point 3** — touch the account schema once, not twice.
3. **2b** — almost free once 2a is done.
4. **Point 4** — after point 1, so as not to repeat the mistake of the disconnected panel.
5. **Point 5** — measure real tray consumption first, then possibly act (the most expensive of all).
6. **2c** — only if, after using 2b for a while, a real need for continuous/remote access emerges.

---

## Status (updated 2026-09-30)

The user's choice: evolve the app "along with my usage", **without upending its architecture** — hence points 1, 3 and 4, feasible within the current structure (Electron + main.ts + IPC + store). 2a (core extraction) was not done: point 3 was achieved without it, at a contained cost. Sequence executed: issue #3 → point 3 → point 1 → point 4, one commit per phase.

| # | Status | What was done |
|---|---|---|
| **1** | ✅ done | "Daily consumption vs budget" chart (delta per day + ideal share, `budget.dailyDeltas`) instead of the cumulative %; window list with a verdict computed by the app (`budget.windowVerdict`) instead of tabs; peak/average and streak computed on deltas (on the cumulative value they were effectively wrong). |
| **3** | ✅ done (with issue #4) | Registry of N provider-independent accounts (`AccountConfig[]`, common part + specific part), `main/providers.ts` for everything provider-dependent, accounts table in Settings, automatic migration from the two-slot schema (`store/migrate.ts`). One Electron partition per Claude account: fixes the logout bug that did not clear the session. Adding a new provider (e.g. OpenAI) = a service with `fetchUsage` + a branch in each function of `main/providers.ts` + a detail template in `settings.html`. |
| **4** | ✅ done (first version) | "Yield" (output tokens per 1% of quota, with trend) and a causal tip about large context, shown only with a clear signal. The **tension** noted above remains: it exists only for Claude (the only local source). Known limit: a session is attributed to the day it was last modified (the SDK does not expose message times). |
| 2a/2b/2c, 5 | ⏸ not addressed | As in the suggested sequence; point 5 must be **measured** before any intervention. |

## Open questions / next step

- Check with real usage whether the `consumptionCause` thresholds (≥5 days, ≥1.5×, ≥20 points) are too strict (the sentence never appears) or too loose.
- Measure point 5 (RAM/CPU in tray-only mode) before deciding whether to tackle 2a/5.

## Update (2026-10-01): 2a becomes the next step

The user's next request — making the app more robust and moving to test-driven development — changed the priority of **2a**: without extracting from `main.ts` a pure core (with the store injected), the orchestration logic cannot be tested without starting Electron, so test-first work is not possible. Done meanwhile: stricter TypeScript, type-aware ESLint at zero findings and gating in CI, store normalization, IPC input validation. Agreed order: first a single IPC contract (channels + types shared by main, preload and renderer), then the core extraction (2a), with tests written first to pin the current behaviour. 2b stays "almost free" once 2a is done.

## Update (2026-10-16): measuring point 5 — tool ready, numbers pending

`scripts/measure-resources.js` loads the built app in a throw-away profile (no accounts, no network) and samples `app.getAppMetrics()` first with the widget open, then after closing it (tray-only), printing a CSV and an average/maximum summary of total RAM (working set) and CPU over all app processes. It is cross-platform, so the same run works on Linux, Windows and macOS:

```
npm run build
env -u ELECTRON_RUN_AS_NODE npx electron scripts/measure-resources.js 5 240 30   # minutes open, minutes tray-only, seconds between samples
```

**Result: not measured yet.** The environment where this was prepared cannot start Electron (no GTK libraries), so no figure is claimed here. To do on real machines (Linux, Windows): run the command above for a few hours, add the summary lines to this section, and compare with a similar always-on tray app measured the same way (e.g. a chat client or a sync tool: Task Manager "Memory (active private working set)" / `ps` RSS summed over the process tree).

Decision rule proposed, to be confirmed with the figures: tray-only total below ~250 MB and average CPU below ~0.5% → **nothing** (point 5 closed); noticeably above, but dominated by one process (GPU/renderer kept alive) → **tuning** first (e.g. destroy the window instead of hiding it, `app.disableHardwareAcceleration()`); only if tuning is not enough → point 5 (after 2a).

Observation from reading the code: the 120 ms cursor poll (`startWindowHoverPolling`) keeps running in tray-only mode whenever `mainWindow` is hidden rather than destroyed; it is the first candidate if CPU turns out not to be idle.

## Update (2026-10-18): point 5 measured on Linux

Linux (Debian, KDE Plasma on X11, NVIDIA driver, 24 cores, 62 GB RAM), build from `next` after v0.4.14-beta, `measure-resources.js 5 60 30` on the real desktop (throw-away profile, no accounts). The script hides the window like the widget close button (`window:close` in `main.ts`), so the renderer and the 120 ms cursor poll stay alive as in real use:

```
SUMMARY open: processes=4 avgMB=712 maxMB=712 avgCPU=0.02% maxCPU=0.0% samples=6
SUMMARY tray: processes=4 avgMB=711 maxMB=712 avgCPU=0.01% maxCPU=0.0% samples=117
```

The summed working set counts the pages shared between processes (Chromium libraries, driver mappings) once per process, so it overstates the real footprint. The PSS (`/proc/<pid>/smaps_rollup`, shared pages split among their users) of the whole process tree, read in tray-only mode, was **~351 MB**: GPU process 136 MB, browser 86 MB, renderer 55 MB, network service 26 MB, zygotes and broker the rest. A first run that destroyed the window instead of hiding it gave ~320 MB: the renderer was gone, the GPU process was not.

Reading against the rule above: CPU is idle (0.01% average, the cursor poll does not show), memory is above ~250 MB and the GPU process is the largest share → **tuning** first (#99): `app.disableHardwareAcceleration()` (the widget is plain HTML/SVG, no animations), then destroying the window on close (~30-55 MB). Hypothesis, to be checked after #99: tuning may bring it to ~180-220 MB, below the ~250 MB rule. If it does not, or if a native tray app measured the same way is far lighter, point 5 or a system-webview shell goes to the architecture review (#12) with these figures. Not done: the comparison with another tray app, and Windows (#98).

**#99, 2026-10-22** (same Linux machine, X11/KDE, throw-away profile, tray-only PSS of the app's process tree): `app.disableHardwareAcceleration()` took it from ~378 to ~295 MB (−83 MB, −22%), almost all from the GPU process (172 → 97 MB: Chromium keeps a software GPU process). CPU still idle. The three skins render correctly, transparent-digital included (screenshots on the real display). Kept: noticeably lighter with no visible regression, though still above the ~250 MB rule; destroying the window on close is the next tuning step. Windows not checked yet (#98).

**#98, 2026-10-25** (Windows, installed v0.4.17-beta, so hardware acceleration already off; **real profile** with accounts and network, not the throw-away one; tray-only for 60 min, 30 s samples, first 3 skipped; summed working set and CPU over all `ia-hypermiler` processes, measured with PowerShell `Get-Process` instead of `measure-resources.js` so no source checkout was needed; CPU % = delta CPU seconds / 30 s / logical cores × 100, i.e. 100% = whole machine, while `percentCPUUsage` in the Linux figures has 100% = one core; no per-process breakdown):

```
SUMMARY tray: processes=4 avgMB=320 maxMB=346 avgCPU=0.05% maxCPU=0.6% samples=117
```

CPU is low here too, even with real polling: almost all samples at or below 0.2% of the machine, one 0.6% spike over the hour. On the one-core scale of the Linux figures (12 logical cores) that is ~0.6% average, slightly above the ~0.5% rule, with one ~7% spike: a small absolute load, but not idle like the Linux throw-away profile (0.01%). Real polling and the 120 ms cursor poll are the candidates; #138 also stops the latter. Memory slowly went down from ~346 to ~303 MB per sample, likely Windows trimming the working set of idle processes. Like on Linux, the summed working set counts shared pages once per process, so it overstates the footprint; it is not comparable with the Linux PSS figures above, only roughly with the Linux summed working set (712 MB, before #99, throw-away profile, different tool and OS). Reading against the rule: CPU just above and memory above ~250 MB by a modest margin → **tuning** (#138), not point 5; which process dominates was not measured on Windows, so this follows the Linux breakdown by analogy. The remaining tuning step is the same as on Linux: destroy the window on close (~30-55 MB on Linux PSS; the Windows saving is not estimated). After that the rule applies as written above: point 5 only if tuning is not enough.

## Update (2026-10-22): 2a done (#23)

`core/usage.ts` holds fetch orchestration and snapshot computation: `createUsageCore(deps).buildUsageSnapshot(mode)` plus `computeAccountSnapshot`/`computeWindowSnapshot`/`resolvePeriodBounds` and the history draft. Everything Electron-bound is injected (`UsageCoreDeps`): the store (`UsageStore`: accounts, ui, history, last good result), the provider fetch, connection check, local insights, error wording, the format-drift hook, the clock and the logger. The per-account backoff state now lives inside the core instance. `main.ts` keeps windows, tray, IPC, timers, notifications, the local-insights utility process and the settings-store adapter. The code was moved without changes; `core/usage.test.ts` pins its behaviour on an in-memory store (first refresh, rise detection, stale fallback, backoff, manual cache, local insights, pruning, rolling-hours vs monthly windows). Next: 2b, a headless CLI over the same core. Not moved: the local insights cache policy (`computeLocalInsightsIfNeeded`, it starts an Electron utility process) and the notifications.

## Update (2026-10-25): Claude quotas removed (#140), new direction (#139)

Anthropic's [Claude Code legal and compliance](https://code.claude.com/docs/en/legal-and-compliance) page says that third-party developers may not offer Claude.ai sign-in in their apps, and *"may not collect, store, or intermediate Claude.ai credentials or session tokens — sign-in to a Claude account must complete through Anthropic's own flow"*, with enforcement possible without notice. Capturing `sessionKey` from an embedded login window, the only way this app read Claude quotas, is exactly that case. #140 removes it: no Claude sign-in, no claude.ai fetch, and the sessions stored by earlier versions are deleted at the first start. Claude accounts stay for the local insights, which read only local Claude Code files.

Reusing Claude Code's own OAuth tokens is forbidden by the same rule. Two allowed sources exist, both through Anthropic's unmodified binary and sign-in: the status line JSON (`rate_limits.five_hour` / `seven_day`), which Claude Code does **not** run in the VS Code extension (tested 2026-10-25, reported in anthropics/claude-code#21943), and the `/usage` panel of `claude` run in a pseudo-terminal (spike #141). They come back through the Go core (#147, milestone v0.6.0); the standalone core in Go (#139, milestone v0.7.0) is also the answer to point 5: a small always-on core with the Electron UI as an optional client.

## Update (2026-10-31): Go core resource budget (#145)

Measured on Linux, `uname -m`: `x86_64`, with `go version go1.27.3 linux/amd64`. The skeleton exposes only `version` and `help`, with no providers or network calls.

| Target | Stripped size (MB) |
|---|---:|
| linux/amd64 | 2.7 |
| linux/arm64 | 2.7 |
| windows/amd64 | 2.9 |
| darwin/arm64 | 2.6 |
| darwin/amd64 | 2.8 |

For one `hypermiler version` run on linux/amd64, medians over 10 runs: **1.46 ms wall time** and **6.4 MB max RSS** (6,380 KiB; range 6,188-6,472). Method: each target built from `gocore/` with `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build -trimpath -ldflags "-s -w" ./cmd/hypermiler`, version left at `dev`, size = file bytes / 1,000,000. Wall time from `time.perf_counter()` around `subprocess.run([binary, "version"])` in Python, one fresh Python process per run. Max RSS from `busybox time -v` (a parent that forks, so the child inherits only busybox's own ~1.7 MB before `exec`; a Python parent would report its own ~14 MB instead).

This is the baseline to compare every later step against: adapters #148/#149 will add a spawned process and network time.

**With the Codex adapter (#148)**, same machine, real signed-in `codex-cli 0.163.0` (native binary found from the npm shim on `PATH`): one `hypermiler usage codex --json` takes **~0.53 s wall** and **~0.3 s CPU** (user + system of the whole process tree), over 3 runs with `busybox time -v`. Its max RSS is **~490 MB**, and that is the spawned `codex app-server`, not the core (which stays at the ~6 MB above): `ru_maxrss` of the children is the largest single descendant. It lasts half a second per refresh and nothing stays resident (no `codex` process left after the run), but it is the number to watch if the refresh pace gets faster.

**With the Copilot adapter (#149)** the binary carries `net/http`, TLS and the keyring (D-Bus on Linux): stripped sizes grow to **8.3 MB** linux/amd64, 7.7 linux/arm64, 8.2 windows/amd64, 7.5 darwin/arm64, 8.1 darwin/amd64 (from 2.6-2.9). One `usage copilot` that stops at the keyring lookup (no token stored) takes **~12.6 MB** max RSS (`busybox time -v`, 5 runs), with a negligible wall time; a real read adds the GitHub calls (each bounded at 10 s).

## Update (2026-12-06): release history up to v0.7.0

Moved here from `AGENTS.md` (2026-12-06). Releases after v0.7.0 are described in the [GitHub Releases](https://github.com/suppressio/aipermiler/releases) notes; a summary up to v1.0.0 is added as its own update at that release (#430). The full session-by-session log is in the git history (`CLAUDE.md` before 2026-10-01, `AGENTS.md` until 2026-12-06).

### Releases

| When | Version | Milestone |
|---|---|---|
| Day 1 | — | API research (docs/RESEARCH.md v3), architecture (multi-window quota model), Electron skeleton with mocks |
| Day 2 | — | Real services (Claude internal endpoint + session, Copilot official API), TypeScript migration, unit tests |
| Day 3 | v0.1.0-beta | Notifications, robustness, format-drift diagnostics, first real-account fixes, cross-platform CI |
| post-MVP | v0.1.x | UX rounds (frameless skins, title-bar drag, accent color, Save/Cancel), Copilot OAuth (hypothesis disproved), local Claude Code insights, instant gauge + star rating, data-driven tips, toggleable work schedule, dark skin |
| 2026-09-30 | v0.2.0-beta | N provider-independent accounts with isolated sessions (#4), own chart + window verdicts, value per token, reset time when today (#3) |
| 2026-09-30 | v0.2.1-beta | Fix: hidden window list stayed visible across accounts (`[hidden]` vs `display:flex`) |
| 2026-09-30 | v0.3.0-beta | Update check + browser download (#5) |
| 2026-10-01 | v0.4.0-beta | Robustness: stricter TS, type-aware ESLint gating CI, store normalization, IPC validation, unhandled promises, packaged icon fix; English/Italian UI; code in English; bilingual docs |
| 2026-10-01 | v0.4.1-beta | MIT license (packages metadata included) |
| 2026-10-01 | v0.4.2-beta | Fix: company Claude accounts read the new `spend` object (#6) |
| 2026-10-01 | v0.4.3-beta | Copilot: billing 400 fallback, token-based-billing snapshots (`credits_used`), clear message for enterprise-managed seats (#7) |
| 2026-10-01 | v0.4.4-beta | Copilot: GitHub domain per account — company seats on a `<tenant>.ghe.com` tenant read with a tenant PAT |
| 2026-10-01 | v0.4.5-beta | Copilot: personal scope reads the internal quotas first (billing report as fallback), OAuth no longer experimental; Settings tooltips no longer clipped |
| 2026-10-01 | v0.4.6-beta | Work schedule per account (inside each account detail), the old global one inherited on upgrade; fix: Copilot sync used github.com instead of the account's `.ghe.com` host |
| 2026-10-01 | v0.4.7-beta | Work schedule as the last, collapsed section of each account detail, with a one-line summary |
| 2026-10-01 | v0.4.8-beta | Pacing overhaul: monthly windows (Claude spend, Copilot) finally paced, working day from the day's samples, today's budget + pace notification, recent-pace and uncapped projection, local day keys, renewal date read from the provider |
| 2026-10-02 | v0.4.9-beta | Verdict from the remaining quota redistributed per working day; first-day baseline, phantom activity and running-day fixes; warning colours tied to the notification threshold (#13); "report usage response" issue draft; startup freeze fixed (local insights in a utility process, one store read/write per refresh), Settings loading state |
| 2026-10-02 | v0.4.10-beta | Claude `extra_usage` read as the monthly budget (deduplicated against `spend` on equal amounts), sane values on almost unused quotas, one diagnostic report for every account in Settings → Diagnostics, synthetic-only test data |
| 2026-10-02 | v0.4.11-beta | Diagnostic report file with explicit confirmation (ids redacted, log buffer), rolling-hours windows read in hours, verdict sees the current pace, working-hours gauge target with the schedule disabled, at-risk window shown first, Settings: info tooltips, locked fields visible, plan/Claude scope removed; local insights as their own section |
| 2026-10-02 | v0.4.12-beta | Diagnostic report: `system` section (time zone, screens, app memory/CPU, timings), only reset/timing dates kept; Copilot manual quota only for the personal scope, consumption rounded; local test builds (`npm run package:test`) and CI test builds without releases. First release marked as GitHub "latest" |
| 2026-10-07 | v0.4.13-beta | Absolute value under the percentage for count windows with a total (Copilot AI credits, Claude extra credit in USD; #14, #18, #21); configurable refresh interval (#15); dependencies updated, Electron 31 → 44 (#19); packages without the Claude Agent SDK native binaries, .deb 196 → 97 MB (#34). From here on, work lands through PRs with Claude/Copilot cross-review |
| 2026-10-09 | v0.4.14-beta | Reactive pacing overhaul: adaptive refresh (5 min after a rise), 1h instant pace, moving budget on the chart, leaner widget layout, user-only README (#38, #39, #40, #41); consistent streak/bar colours with the budget (#42); chart: highlight today's slot, thinner share bars (#43); fix: Free tier response no longer triggers a drift report, widget shows "Free plan" label (#44, #45) |
| 2026-10-18 | v0.4.15-beta | Codex provider: ChatGPT login in a per-account partition, usage from the web session (5-hour and weekly windows), Settings, widget labels, diagnostics (#82, #83, #86-#90); tray tooltip with every account's usage (#33); AppStream metadata and readable name for the Linux .deb (#10); shared IPC contract (#22); tray-only footprint measured on Linux (#27) |
| 2026-10-22 | v0.4.16-beta | Compact widget view: percentage and instant gauge only, toggle in the title bar (#60); pacing fixes: today's usage against the baseline at the same precision, reset only on a real drop (#64); Codex accounts without the useless manual renewal day (#95); slimmer packages, only en/it Chromium locales and no unused Anthropic SDK (#35); hardware acceleration off, tray-only PSS ~378 → ~295 MB on Linux (#99); CI lint + tests on every PR to `next`, rc tags never publish (#97, #100); pacing model written down in docs/PACING.md (#74) |
| 2026-10-24 | v0.4.17-beta | Usage badge on the tray icon with an Auto/Manual view shared with the panel and a critical alert (#33, #122); optional window animations: alarm pulse, odometer, neon refresh border (#119); animated push/slow-down arrows on the instant bar pointing to the target (#66, #125); alarm glow and blink on red values (#125); animated collapsible sections and compact/full switch, compact label (#121); renewal day 29-31 clamped to the last day of shorter months (#111); tests guard the IPC contract and channel wiring (#71) |
| 2026-10-25 | v0.4.18-beta | Hotfix: no claude.ai sign-in and stored sessions deleted, Anthropic forbids third-party apps from storing claude.ai session tokens; Claude accounts keep the local insights, quotas return with the Go core (#140, #139) |
| 2026-11-01 | v0.5.0-beta | Renamed to AIpermiler: userData and keyring migrations, in-place upgrade of the Windows installer and the .deb, repository renamed, public roadmap board (#9, #200, #201, #48); Go core CLI with a versioned JSON contract, bundled in the packages, reads Codex (`codex app-server`, no chatgpt.com cookies) and Copilot (token in the OS keyring) (#145, #159, #26, #148, #149, #177, #178, #179); Claude PTY spikes on Linux, Windows, macOS (#141, #183); tray badge cycles every alert (#131), solid skins with visible title bar and styled scrollbar (#133), Electron 45 (#136). macOS package not yet verified (#212) |
| 2026-11-07 | v0.6.0-beta | Claude quotas back through the Go core: `claude /usage` driven in a PTY (Linux, Windows via ConPTY and a job object) with the user's own Claude Code sign-in, quotas read from the status line (#147, #219-#221, #223, #228, #229), shown in the app (#180); IA Hypermiler → AIpermiler migrations removed, upgrades from ≤ v0.4.x go through v0.5.0 (#204); main process bundled with esbuild (#36); Dependabot for GitHub Actions and Go modules (#208); fixes from the release tests (#242). macOS not verified, moved to v0.7.0 (#212) |
| 2026-11-10 | v0.6.1-beta | Claude on an Enterprise plan billed through usage credits: no false format drift (#249, #253), the Usage credits block of `/usage` shown as the `spend` window as in v0.4.x (#255, #257); format-drift draft signatures expire after 24 hours (#259); migration script for upgrades from IA Hypermiler v0.4.x that skipped v0.5.0 (#260) |
| 2026-11-11 | v0.6.2-beta | Claude probe waits for the status line, the echo and the `/usage` panel under one overall deadline; a frozen `claude` is a timeout, not format drift, and a failing account no longer looks current in the widget (#266); softer alarm pulse on red values, readable on the light skin (#130); AppStream `<release>` added on version bump and validated in CI (#206) |
| 2026-11-16 | v0.6.3-beta | Go core: pacing packages `quotaperiod`, `history` and `pace` (period and working units, history single writer, used/remaining, ideal, efficiency, blended pace, projection, autonomy), not yet wired into the app (#161, #162, #273, #274) |
| 2026-11-19 | v0.6.4-beta | Go core: the `pace` package gains the instant pace, the ceiling, the target and the gauge position, still not wired into the app (#275) |
| 2026-11-23 | v0.6.5-beta | Local Claude insights counted by the Go core from Claude Code's session files, output tokens no longer counted 2–2.5 times, Agent SDK removed (#298, #299, #301); Go core: store file with one writer and crash-safe writes (#295), pacing outlook (#164), always-on service `serve` with lock, loopback API, `api.json`, refresh loop, usage/refresh/raw endpoints and `service stop`, not yet used by the app (#247, #283, #248, #286; Windows 11 checks #292); migration script to the core's store (#311); PACING.md coverage check (#276); Dependabot alerts cleared (#216) |
| 2026-11-23 | v0.6.6-beta | Windows package of v0.6.5-beta: a migration-script test expected Linux path separators on the Windows runner, so that build published no Windows package; test fixed, same app (#311) |
| 2026-11-28 | v0.6.7-beta | The app reads usage, settings, Copilot sign-in, history and pacing from the always-on service, falling back to the CLI when it is not running (#181, #182, #284, #285, #326, #336-#341); pacing computed by the Go core and shown in widget, tray and notifications: snapshot, advice, local insights (#165, #166, #322, #324, #325, #348, #349); gauge arrows follow the instant trend (#132, #303, #304), label tells the target from the limit (#72), no tip on an exhausted quota (#73), rolling 7-day windows keep their exact bounds and recent pace (#78); parity with budget.ts on real histories (#323) |
| 2026-11-29 | v0.6.8-beta | Fixes from testing 0.6.7: the core starts at login as a per-user service, `service install/uninstall/start/status/autostart` (systemd user unit, launchd agent, Windows Run key) (#371); Settings → Service section and an actionable not-running banner, the AppImage runs its core only while open (#372); Linux packages split into the app and `aipermiler-core` in `PATH`, so `aipermiler serve` no longer opens the app (#373); tips show their texts instead of raw placeholders and days to reset in whole days (#376) |
| 2026-11-29 | v0.6.9-beta | Hotfix: one complete Linux `.deb` with the app and the core, which registers the service also over 0.6.7 and the 0.6.8 pair; the core-only `.deb` renamed so the in-app update (0.6.7 included) offers the complete one (#386) |
| 2026-12-01 | v0.6.10-beta | Windows installer with components (#374): core, app and command line, per user without admin rights; the core in `%LOCALAPPDATA%\Programs\aipermiler-core`, started at logon and stopped before an update; the app no longer bundles it. macOS `.pkg` with the core in `/usr/local/bin` and the app (#375, never run on a real Mac). Fix: Claude on a plan billed through usage credits is read again when the reset falls in another year: the `/usage` panel then carries the year, which the core did not parse, and every such account was a format drift from 1 December (#394) |
| 2026-12-06 | v0.7.0-beta | Standalone core in Go with the Electron UI as its client (#139): the always-on service is the only reader of the providers, the pacing and the history, the app shows its snapshot (#151, #152); pace-based indicators (#63): two-sided pace colours on the main value, projection and tray badge with an ideal marker (#65), pace percent and symmetric consistency instead of efficiency index and stars (#67), Off / Excess only / All pace notifications and a last warning at 98% (#68, #361); z.ai GLM Coding Plan provider (#393, #390-#392); macOS on Apple Silicon checked on a GitHub runner and a real Mac (#174, #409): menu bar icon at 18 points (#410), Codex and Claude Code found under Node version managers (#411) and Codex inside ChatGPT.app (#417), Terminal install of the unsigned `.pkg` (#418); Codex 30-day window label (#414). Open in v0.8.0: Claude Keychain on a real Mac (#193), update check end to end (#212), Windows code signing (#11) |
| 2026-12-08 | v0.7.1-beta | Pacing fixes (#438, research #442): a usage on a day off adds elapsed working time instead of inflating the pace, and the today part of rolling-days windows counts its active span with the 2 h floor instead of the calendar fraction (#443, #444); new accounts start with the work schedule disabled, and the Accounts table shows the schedule summary under each account name (#440, #441); the Pace carries no warning colour while the estimate is preliminary, like the Projection (#437); docs rewritten per the docs-layout skill: README for new users, INSTALLATION and USAGE guides, history moved from AGENTS.md to EVOLUTION.md, Italian settings table named as in the UI (#432); Claude's Keychain read by the core's launchd agent on the Intel macOS VM, closing the spike follow-up (#193) |
| 2026-12-20 | v0.7.2-beta | Fixes and cleanup: the alarm blink animates only opacity on pre-painted copies of the red values, same look at a fraction of the CPU (#447); Electron's settings in a plain owner-only JSON file instead of electron-store, the old encrypted file read once (#463); the daily chart and today's budget weigh a rolling-days window's partial days (#329); the service stop waits for a pending Copilot login (#364); on Linux the window is tied to its launcher entry, which gets an icon in every size (#205, #455); projection digits equal on arm64 (#368); the TypeScript pacing and the TS↔Go parity check removed (#369, #467, #468); one shared binary discovery for Codex and Claude Code (#416); TypeScript 6 (#80); USAGE opens with annotated widget and tray images (#434, #435, #436) |

### Lessons learned

Written while the project grew; some describe code that no longer exists. The ones still valid are rules in `AGENTS.md`.

- **Codex login User-Agent** (historical: the chatgpt.com login route was removed in #178): Google refuses embedded login when a rewritten User-Agent contradicts the client hints. Never change the UA of the Codex login window or its partition.
- **ChatGPT usage authentication** (historical, #178): cookies alone get 401 on `wham/usage`; the Bearer from `/api/auth/session` is required. Node `fetch` works with the partition cookies + UA (probe #86, docs/RESEARCH.md §6); `session.fetch` is the fallback.
- **electron-store shallow merge**: new nested fields were `undefined` on existing stores → solved by `store/normalize.ts`.
- **ESM-only SDK in a CommonJS main process**: `require()` and even a TS-compiled `import()` fail with ERR_REQUIRE_ESM inside Electron → `new Function('s', 'return import(s)')` in `services/claudeLocalSessions.ts` (historical: the SDK and that file left in #299).
- **claude.ai behind Cloudflare**: `sessionKey` alone gets a 403 challenge; the full cookie header (incl. `cf_clearance`) + a browser User-Agent are needed. Usage field names are obfuscated and rotate → windows are recognized by value shape.
- **Check the provider's terms, not only whether it works**: the claude.ai session capture worked for months, but Anthropic forbids third-party apps from collecting or storing claude.ai session tokens. Removed in #140 (stored sessions deleted at startup); before adding a source, read the provider's policy on third-party access.
- **Copilot company seats**: the seat may live on a GitHub Enterprise Cloud tenant with data residency (`<tenant>.ghe.com`, API on `api.<tenant>.ghe.com`), not on github.com — there `copilot_internal/user` has token-based-billing `quota_snapshots` (`credits_used`, `entitlement`), read with VS Code's rules. A github.com account linked to an enterprise (`access_type_sku: enterprise_managed`) has no data at all → `CopilotUsageUnavailableError`, not a drift. Each Copilot account has a validated `host` (`services/githubHost.ts`): the token is only ever sent to github.com or a `.ghe.com` tenant.
- **Logout reused the session**: cookies lived in `session.defaultSession` → one partition per Claude account, cleared on disconnect/remove/before login.
- **`[hidden]` vs author `display`**: a class with `display:flex` overrides `hidden` → global `[hidden] { display: none !important }`.
- **`build/` in .gitignore**: it is electron-builder's resources dir; icons were never committed (fixed — verify the packaged icon on the next release).
- **Optional parameters with a "safe" default hide wiring bugs**: the Copilot host was optional (default github.com) and `main/providers.ts` never passed it, so v0.4.4/0.4.5 sent tenant tokens to api.github.com (401). `CopilotCredentials.host` and `resolveUsername(token, host)` are now required, so the compiler catches a missing host.
- **Release tags** must start with `v` for CI to run.
- **`periodLength: null` silently disabled pacing**: the Claude company `spend` window and every Copilot window had it, so efficiency/projection/autonomy/verdict/tips were always empty there (noticed only after heavy use on day one went without warning). Billing-cycle windows known to be monthly declare `periodLength: 1` (months). Also: the current day only counted once over, so day one of a period had 0 elapsed units.
- **Synchronous work on the main process froze the app** (Settings blank for seconds at the first open): the encrypted store re-reads and decrypts the whole file on every `get` and rewrites it on every `set`, and the local Claude Code scan parsed up to 300 session files in-process. A refresh now reads the history once and writes it once (`HistoryDraft` in `main.ts`), refreshes do not overlap (one queued at most), and the scan runs outside the main process, the stale cache shown meanwhile (an Electron utility process until #299, the Go core since).
- **UTC day keys**: `toISOString().slice(0, 10)` is the UTC day, `new Date('YYYY-MM-DD')` is UTC midnight — both wrong for local working days → `localDateKey`/`parseDateKey`.
- **A dependency that outlived its job** (#463): electron-store kept encrypting Electron's settings with a key committed in the repository, long after the last secret had moved to the OS keyring. Its next major (conf 15) also failed to open about 1 in 300 of the files it had written itself → replaced by a plain owner-only JSON file (`store/fileStore.ts`). Before upgrading a dependency, ask what it still does for the app.

## Update (2026-12-06): where the directions stand at v0.7.0

- **1 and 4** (away from the provider's view, value per token): the efficiency index and the stars gave way to the pace percent and a symmetric consistency (HYP#67); value per token stays for Claude accounts with local insights.
- **2** (data separated from the UI, internal API): done. The Go core's always-on service reads the providers, keeps the history and computes the pacing; the Electron app shows its snapshot over the loopback API (#139, docs/CORE-CLI.md).
- **3** (more providers): Codex (`codex app-server`) and the z.ai GLM Coding Plan (#390) are read by the core next to Claude and Copilot.
- **5** (Electron's resource cost): the work moved to the core, which runs without Electron; the app's own footprint has not been measured again since #99.

## Update (2027-01-01): the widget window is destroyed on close (#138)

- **Window life**: every close (the widget's close button, the tray toggle, an OS shortcut such as Alt+F4/Cmd+W) destroys the `BrowserWindow`; every open (tray click, tray menu entry, macOS dock `activate`, a pace-notification click, a new instance starting) creates it again if missing, with the stored position, size, skin, compact state and always-on-top. The lifecycle lives in `main/widgetWindow.ts` (`WidgetWindowManager`); the app itself stays in the tray (docs/ARCHITECTURE.md §2). A reopened widget pulls the last snapshot at once through `usage:get` and asks for no provider read, with the account, window and folded sections it had; the cursor hover poll runs only while a window exists; a pending bounds write is flushed on close, so the last position is never lost; a skin change rebuilds the window only while it is open.
- **Measured on Linux** (Xvfb, software rendering, `electron --no-sandbox`, dev build, the real Go core service running with one seeded account, 20 open/close cycles driven through the same entry points as the UI — `window:close` IPC and the open paths — then a 75 s rest in the closed state; PSS = sum of `smaps_rollup` Pss over the main pid and all its descendants; 3 runs each, identical flags; raw values, no run failed):
  - hidden window (before the change): **237402, 238345, 236381 kB** (avg 238043 kB ≈ 232.5 MiB; 6 processes, 1 renderer process still alive)
  - destroyed window (after): **201004, 200926, 200743 kB** (avg 200891 kB ≈ 196.2 MiB; 5 processes, 0 renderer processes)
  - delta ≈ **−37.2 MB PSS (−15.6%)**: the hidden renderer process. Reopen time from the show request: 16–17 ms to `show`, 42–46 ms to `ready-to-show`, 47–53 ms to `did-finish-load` (before: 0–8 ms to `show`, the page was already loaded). Renderer processes after each of the 20 closes: **0** (destroyed) vs **1** (hidden). The minute poll read the service with no window open: loopback `health` + `accounts/<id>/snapshot` GET about 57 s into the closed rest, with 0 windows.
  - Below the ~250 MB rule on Linux, but software rendering under Xvfb is lighter than a real desktop (~295 MB after #99): compare the two builds with each other, not with that figure. The −37 MB is inside the 30-55 MB estimated earlier.
- **Measured on Windows** (Windows 11 Pro in a virtual machine, 8 cores, unpacked build of each version, fresh profile with no account and no core service, closed with the widget's own button, read about 30 s later; 3 alternating runs each; sums over all the app's processes):
  - private memory: **125.8, 125.0, 129.0 MB** hidden; **98.5, 99.5, 99.3 MB** destroyed (about −27 MB); 4 processes before, 3 after, no renderer left.
  - working set: 27.2, 221.9, 254.2 MB hidden; 166.9, 157.0, 188.7 MB destroyed. In the first hidden run, right after the system's start, Windows had emptied the working set by itself: private memory is the figure to compare.
- **Rule of point 5**: the app is below ~250 MB in the tray on both systems in these conditions. They are lighter than the real profiles of #98 and #99, so a real profile on Windows has still to confirm it. **macOS is not measured.**
