🌐 **English** | [Italiano](ARCHITECTURE.it.md)

# Architecture

> Current design: what is built and why, kept up to date as features land (sections marked *implemented* / *updated*). It started as the Day 1 design; the dated record of changes is in [EVOLUTION.md](EVOLUTION.md), the exact pacing model in [PACING.md](PACING.md), the core's contract in [CORE-CLI.md](CORE-CLI.md).
> It is based on the real constraints found in `RESEARCH.md` (v3): Claude mostly exposes **usage percentages** over multiple concurrent windows (5 hours + weekly), not a token pool with a single total; Copilot instead exposes discrete counters (premium requests / credits) over a monthly billing cycle.

---

## 0. A design decision that comes before everything else

The original concept in `CLAUDE.md` (`{ used, total, resetDate }`) assumes **a single counter per service**. Research shows that is not enough:

- **Claude**: 2-3 concurrent, independent quota windows — `five_hour` (rolling 5h), `seven_day` (rolling 7 days, all models), `seven_day_opus` (rolling 7 days, Opus only). Each has its own `utilization` (%) and its own `resets_at`. There is no "monthly token total" to read from the account: the monthly renewal exists only as the **subscription billing date**, unrelated to the usage windows.
- **Codex (ChatGPT)**: percentages over rolling 5-hour and 7-day windows, read by the Go core from `codex app-server` (#148) and identified by `windowDurationMins`, never by primary/secondary position.
- **Copilot**: a discrete counter (`premium_requests` + `ai_credit`) tied to the monthly billing cycle — here the original "used/total/resetDate" model works as is.
- **GLM (z.ai GLM Coding Plan)**: credits over a 5-hour window (it resets 5 hours after the first use) and a weekly one (every 7 days from the subscription), read by the Go core from z.ai's usage endpoint with the plan's API key (#390, approach and sources on #389). Each entry gives used, total and reset: two `count` windows of a fixed length, both with a total, no billing-cycle window (the plan renews by subscription date, which the endpoint does not return).
- **Mistral**: percentages over a monthly billing cycle per allowance — `api_budget` and `vibe_budget` (separate on Pro, one merged budget when `merged=true`), plus inner weekly/5-hour windows, read by the Go core from the public Billing API with the plan's API key (#525, approach and sources on #522).

**Proposal (adopted):** generalize the service interface from a single counter to a **list of "quota windows"** (`quotaWindows`) per account, each with its own period type (`rolling-hours`, `rolling-days`, `billing-cycle`) and unit (`percentage` for Claude, Codex and Mistral, `count` for Copilot and GLM). The requested "tokens/day" indicator is therefore redefined as **"% of quota used per working day"** for Claude, "premium requests used per working day" for Copilot and "credits used per working day" for GLM — still normalizing everything to a percentage for visual comparison in the widget when a single aggregated number must be shown.

This had to be confirmed explicitly because it changes the `fetchUsage()` interface written in `CLAUDE.md`:

```js
// Extended interface (replaces { used, total, resetDate, dailyHistory })
{
  planTier: string,
  subscriptionRenewsAt: Date | null,        // billing date, if known
  quotaWindows: Array<{
    id: string,                              // 'five_hour' | 'seven_day' | 'seven_day_opus' | 'ai_credits' | ...
    label: string,
    periodType: 'rolling-hours' | 'rolling-days' | 'billing-cycle',
    periodLength: number | null,             // hours, days or months by periodType (5, 7, 1); null = unknown period: billing-cycle of null length, shown, never paced (#545)
    unit: 'percentage' | 'count',
    used: number,                            // 0-100 for percentage, absolute value for count
    total: number | null,                    // null when the service exposes no total (Claude case)
    resetsAt: Date,
  }>,
  offers: Array<{ label: string, factor: number, upTo: boolean, windows: string[],
                  startsAt: Date | null, endsAt: Date | null, source: 'provider' | 'manual' }>,  // #545, omitted when empty
  dailyHistory: Array<{ date: string, perWindow: Record<string, number> }>,
}
```

A reduced scope (only the most relevant window per service, e.g. only `seven_day` for Claude, ignoring 5h and Opus) was possible, but it would lose the "I am about to exceed the 5-hour window today" view, probably the most actionable information to avoid being blocked mid-day.

---

## 1. Settings — data schema

Extends `store/index.ts` (defaults in `store/defaults.ts`, normalization of the file on disk in `store/normalize.ts`). Electron's store is a plain owner-only JSON file, `aipermiler-config.json` in userData (`store/fileStore.ts`, #463; electron-store encrypted it until then, with a key committed in the repository). It holds no provider secret: the Copilot token and the GLM and Mistral API keys are in the OS keyring, owned by the Go core (#179, #390, #525), and Codex stores nothing secret (#178). Secrets never reach the renderer.

**Where settings live (#337):** accounts, the refresh interval, the alert threshold and the history retention belong to the core's service, the only writer of its `store.json`; the Settings window reads and saves them through it (docs/CORE-CLI.md, "Settings through the service") and shows them read-only when no service runs. Its Service section (#372) installs, starts, stops and uninstalls the core's per-user service and turns its start at login on or off, through the bundled core's `service` commands (`main/serviceControl.ts`; per-OS logic in the core, #371); after a start the accounts become editable without reopening Settings. At launch the AppImage, which cannot install the service, starts its bundled core when no service runs (`appImageAutoStart`, #490); any other package starts nothing. A core started from the AppImage runs from its temporary mount, so the app stops it before quitting (`createQuitStopper`): otherwise it crashes (SIGBUS) once the mount is gone. Electron's store keeps only what is its own: `ui` (display, window, tray badge), `updates`, `diagnostics`, the Copilot OAuth App `clientId` and connected username, plus a copy of the accounts and of those settings for the widget and its timers until they read the service (#341).

**Rename to AIpermiler (v0.5.0, #200):** the app was called IA Hypermiler up to v0.4.18, with its store in `<appData>/ia-hypermiler` and the Copilot token in the keyring service `hypermiler`. v0.5.0 was the bridge release that moved both (and replaced the old app in the installers); the migrations were removed in v0.6.0 (#204). An installation of v0.4.x must go through v0.5.0 first: v0.6.0 and later neither read the old folder or keyring service nor replace the old app. The NSIS GUID stays pinned to the one of the old appId, since changing it would install side by side with an app already upgraded.

**Copilot:** read through the Go core CLI since #179 (`aipermiler-core usage copilot --account <id> --host … --scope …`). Connecting goes through the core's always-on service since #338 (`main/serviceCopilot.ts`, docs/CORE-CLI.md "Copilot account actions"): a PAT goes to `PUT /api/v1/accounts/{id}/token` (the service hands it to `token set` on stdin), the OAuth App sign-in is `POST /api/v1/accounts/{id}/login` (PKCE loopback in the core; the app only opens the authorization URL the service announces, checked against the account's host, then polls `GET …/login` until the user name or an error; Settings can cancel it, `DELETE …/login`). The core keeps the token in the OS keyring; disconnect and removal call `DELETE …/token`. Without a running service these actions are disabled in Settings with a message (owner decision D1 on #181: no CLI fallback). `main.ts moveCopilotTokensToKeyring` hands over a token stored by an earlier version once, then clears it from the store.

**Codex:** read through the Go core CLI since #178: `main/providers.ts` asks `main/core.ts` (`aipermiler-core usage codex [--codex-bin <path>]`, contract in [CORE-CLI](CORE-CLI.md)), and the core runs `codex app-server` with the user's own Codex sign-in. No login window, partition cookies or token in the app. Signed out is the `signed_out` code, shown as a sign-in hint (`error.codexSignedOut`). The account `partition` only remains so the chatgpt.com cookies of the old login route (#82) are cleared once at startup.
**GLM:** read through the Go core CLI since #390 (`aipermiler-core usage glm --account <id>`, contract in [CORE-CLI](CORE-CLI.md)): one `GET api.z.ai/api/monitor/usage/quota/limit` with the plan's API key from the OS keyring (`glm/<id>`), windows recognized by `(type, unit, number)` — `CREDIT_LIMIT (3, 5)` → `glm-5h`, `(6, 1)` → `glm-7d` — and z.ai's errors read from the body (it answers HTTP 200 with `success`/`code`): 401 → `signed_out` / `token_rejected`, 1001 → `signed_out` / `not_connected`, a keyring that cannot be reached → `unavailable` / `keyring_unavailable`. Connecting goes through the core's always-on service since #391 (`accounts:connectGlm` → `PUT /api/v1/accounts/{id}/token`, the key in the request body, `token set` on stdin after a first quota read; the same token actions as Copilot's in `main/serviceCopilot.ts`, no login, no host: the key goes to `api.z.ai` only): the plan level z.ai answered comes back as `username` and Electron keeps it as `planLevel`, the mark of a connected account, the only field of the account Electron keeps for itself. Disconnect and removal call `DELETE …/token`. There is no renewal day to enter: every window reports its reset.

**Mistral:** read through the Go core CLI since #525 (`aipermiler-core usage mistral --account <id>`, contract in [CORE-CLI](CORE-CLI.md)): `GET api.mistral.ai/v1/billing/subscription` and `/v1/billing/budget` with the API key from the OS keyring (`mistral/<id>`), one shared 10 s deadline, no redirect followed. Windows: `api_budget` → `mistral-api-month`, `vibe_budget` → `mistral-vibe-month`, one `mistral-merged-month` when `merged=true`; inner `week`/`5h` windows with `-member-` variants; `included=false` and null-reset inner windows emit nothing. Connecting goes through the core's always-on service since #523 (`accounts:connectMistral` → `PUT /api/v1/accounts/{id}/token`, the key in the request body, `token set` on stdin after the billing reads; the same token actions as Copilot's and GLM's in `main/serviceCopilot.ts`, no login, no host: the key goes to `api.mistral.ai` only): the plan name Mistral answered comes back as `username` and Electron keeps it as `planTier`, the mark of a connected account. Disconnect and removal call `DELETE …/token`. There is no renewal day to enter: every emitted window reports its reset.

```js
{
  // Registry of N provider-independent accounts (issue #4, EVOLUTION.md point 3):
  // common part + specific part, discriminated union on `provider`. Up to v0.1.2 these
  // were two fixed slots { claude, copilot }: converted once at startup by
  // store/migrate.ts, keeping the ids 'claude'/'copilot' (so history.* stays valid
  // without rewrites). The provider-specific main-process part lives in main/providers.ts.
  accounts: Array<{
    // --- common ---
    id: string,                // 'claude'/'copilot' if migrated, otherwise '<provider>-<uuid8>'
    provider: 'claude' | 'copilot' | 'codex' | 'glm',
    label: string,             // name shown in the table and the widget tabs ("Claude", "Claude 2"…)
    enabled: boolean,
    subscription: {
      renewalRule: { type: 'dayOfMonth', day: number } | { type: 'rrule', rrule: string },
    },
    workSchedule: {  // per account since 0.4.6 (it used to be one global setting, inherited by every account on upgrade)
      enabled: boolean, // when false, every day counts as a full day (pacing not tied to specific days/hours — e.g. a personal account)
      days: {
        mon: 'full' | 'half' | 'off',
        tue: 'full' | 'half' | 'off',
        wed: 'full' | 'half' | 'off',
        thu: 'full' | 'half' | 'off',
        fri: 'full' | 'half' | 'off',
        sat: 'full' | 'half' | 'off',
        sun: 'full' | 'half' | 'off',
      },
      hoursPerDay: number, // a single number, not a start/end range (user feedback, Day 2): the
                           // working span is read from the day's samples, first to last increase
                           // (pacing/pace.TodayActivity, started earlier by today's first local
                           // Claude Code session); today's elapsed part = span / hoursPerDay
                           // (pacing/pace.TodayActivity, at least 2h).
    },
  } & (
    { // --- provider: 'claude' ---
      authMethod: 'password' | 'google' | 'sso',
      session: {
        sessionKey: string,        // encrypted; always null since #140
        organizationId: string | null, // resolved automatically at login (GET /api/organizations)
        capturedAt: string,        // ISO date
        expiresAt: string | null,  // estimated ~30 days, to re-validate
      },
      partition: string,         // 'persist:account-<id>': claude.ai cookies isolated per account,
                                 // cleared by Disconnect/Remove and before every login (issue #4)
      localInsights: boolean,    // local Claude Code sessions attributed to this account (max 1)
    } | { // --- provider: 'codex' ---
      partition: string,         // persist:account-<id>, held the old chatgpt.com cookies (cleared once, #178)
      binaryPath: string | null, // absolute path of codex, or null: the core finds it
    } | { // --- provider: 'copilot' ---
      authMethod: 'pat' | 'oauth',  // chooses which connection panel to show; updated from the last successful connection
      accountScope: 'personal' | 'organization', // chooses the endpoints read (personal plan vs company seat)
      credentials: { token: string | null, username: string | null },  // token: null since #179 (it lives in the core's OS keyring,
                                 // entry copilot/<id>); only a token of an earlier version waits here until moved
      oauthApp: { clientId: string | null },  // not a secret; the client secret is never persisted
      manualQuota: number, // the billing API does not expose the plan total: value entered by the user
      experimentalWarningAcknowledged: boolean,
    } | { // --- provider: 'glm' ---
      planLevel: string | null,  // the plan z.ai named at the key check ("lite"), the mark of a connected
                                 // account (#391); the API key is in the core's OS keyring (glm/<id>, #390)
    }
  )>,


  ui: {
    language: 'auto' | 'en' | 'it',       // 'auto' follows the system language (see §4c)
    windowStyle: 'filled' | 'filled-dark' | 'transparent-digital',
    alwaysOnTop: boolean,
    animations: boolean,                 // default true; reduced motion overrides it
    accentColor: string,
    bounds: { x, y, width, height },       // persisted position/size
    chartRange: 'week' | 'month',
    notifications: 'off' | 'excess' | 'all', // pace notifications (HYP#68), the core's setting; replaced notificationThresholdPercent
  },

  history: {
    // Written by Electron until #341; since then the core's service keeps the history
    // (store.json); only the one-off cleanup of #140 still touches these fields.
    // append-only, one record per day per quota window; configurable retention (default 90 days) so the file does not grow forever
    dailyUsage: Array<{ date: string, accountId: string, windowId: string, used: number }>,
    lastGood: Record<accountId, RawAccountUsage>, // last successful data per account (fallback)
  },

  advisorCache: { generatedAt: string, adviceText: string },

  meta: {
    notifiedToday: Record<string, boolean>, // anti-duplicate notification flag per account/day
    claudeCookiesMigrated?: boolean,         // one-off copy of cookies from defaultSession into the migrated Claude account partition
  },
}
```

Sections of the Settings panel (separate window `renderer/settings.html`, opened from the tray or a gear icon in the widget):

1. **Accounts and sessions** — *(updated, issue #4)* a **table** of accounts (Name | Provider | Status | Active | actions Configure/Connect/Disconnect/Remove) with "Add account"; "Configure" opens the provider panel below the row (common + specific fields). Original description: for Claude and Copilot, connection status, method (password/SSO/PAT/OAuth device), a "Connect/Reconnect" button opening a login `BrowserWindow` for Claude or the device flow for Copilot, estimated session expiry, a "company seat" toggle with an automatic warning when active on Copilot ("experimental feature, may stop working without notice").
2. **Renewal** — subscription renewal day *(the plan type and the Claude account scope were removed in 2026-10: entered by hand and used by no computation; the account name tells accounts apart)* (a simple "day of month" picker; stored as a minimal rule so different recurrences can be added later without changing the schema). *(Since 2026-10:)* the manual day is only a fallback — a window's period end is its own `resetsAt`, then the provider's `subscriptionRenewsAt` (Copilot `quota_reset_date`; the billing report restarts on the 1st of the next UTC month by definition), then the manual day. Settings locks the field and shows the provider's date when every paced window has one (`renderer/renewal.ts`); today only the Claude company `spend` limit needs it.
3. **Work schedule** — *(per account since 0.4.6: last section of each account detail, collapsed with a one-line summary)* 7 day selectors with 3 states (full/half/off), an "enabled" switch (off = every day counts as a full day, e.g. a personal account; off on a new account since 0.7.1, #440) and hours/day (reserved). Used to compute budget and projections on "remaining working days", not calendar days.
4. **Appearance** — language (Automatic / English / Italiano), window style (the three skins below), always-on-top, accent color, default chart range (week/month).
5. **Notifications** — alert percentage threshold (default 80%, as in `CLAUDE.md`, now configurable), possibly per window (e.g. a separate alert for Claude's 5h limit). *(Updated, HYP#68:)* replaced by the pace notifications Off / Excess only / All, a setting of the core (docs/PACING.md §3.17). *(HYP#513:)* every pace notification shown adds a JSON line to `pace-notices.jsonl` in the app's data folder (`main/noticeLog.ts`): `at`, `kind` (`overuse`, `underuse`, `almostOut`, `today`), `accountId`, `windowId` and, for an over-use, `step`. It says which alerts the user saw, for the tuning of the pacing constants (#28); no label, only on this computer; the lines older than the history retention go with the next notification. Nothing reads it in the app.
6. **Advanced** — placeholder for future evolutions (see §5): future local server, data export.

---

## 2. Main window — the three "skins"

They all read the same data (IPC from main, no duplicated logic) and only change `renderer/style.css` + `BrowserWindow` creation flags.

**"Filled" style (classic - light):**
opaque background, block layout with borders. *(Updated:)* always `frame: false` with the app's custom title bar, revealed on hover — with `frame: true` the native OS title bar showed above the custom one (user feedback).

**"Filled" style (dark):** *(added, user feedback)*
Same opaque structure as the classic skin, with inverted colors (dark background, light text) — see the `--*-filled-dark` tokens in `renderer/style.css`. No behavioural difference from the classic skin besides colors (same custom title bar, same hover behaviour, same layout).

**"Transparent/digital" style:**
`frame: false`, `transparent: true`. HUD-style numbers/bars (monospace font, light static glow). System buttons (close/minimize) recreated as custom overlay controls, `opacity: 0` by default and `opacity: 1` only on hover, with `-webkit-app-region: drag` on the title bar strip to move the window without a native title bar.

**Optional state animations (#119, #66, #121):** animations are allowed but must be switchable off, low-key, carry state, and off with `prefers-reduced-motion`. Settings → Appearance → **Window animations** (`ui.animations`, default `true`, also normalized for existing stores) controls renderer-only effects, without dependencies:

- If any quota window of the displayed account is at risk or exhausted, the values shown in red (`.severity-warning`, and the at-risk/exhausted verdict of the window rows) carry a static red `text-shadow` glow, painted once (#125; it replaced a border around the whole window, which did not say which value was at risk). Where the window rows are hidden, the label under the value carries the alarm instead (red, with a dot), so an at-risk window under the colour threshold is never silent: in compact mode the account name, in the full view of an account with a single window the whole label. A timer makes those values blink every 10 s for 1.5 s (a near-white shade with a red glow, then a darker one, three times), with no animation between blinks. Only `opacity` is animated (#447): each value gets a `::after` copy of its text in the blink colour with its own static glow (`data-pulse-text`, written by the renderer at every pulse and after every render during one, empty alternative text for screen readers); both layers are painted once, the copy fades in for the bright beats, the value fades towards the background for the dark ones (light skin: the copy is the darker tone). The earlier `color` + `text-shadow` blink repainted the text on every frame, in software because the app disables GPU compositing (~307 → ~123 ms of CPU per pulse measured under Xvfb). In compact mode the account name, itself a `::before`, only dims; an odometer mid-roll gets no copy; a stale main value keeps its dimmed opacity and does not blink. Bars are clipped by their track and do not glow. The timer is cleared when the alarm ends, the setting is disabled, reduced motion is requested, or the document becomes hidden/minimized.
- The main usage percentage rolls its changed digits upwards over 700 ms with an ease-out `translateY` transition. First render, account/window/language switches and placeholders appear immediately. Decimal/group separators remain literal; completed transitions collapse back to plain text, with the complete value available to assistive technology throughout.
- During any refresh (widget, timer, tray or Settings), a thin accent segment with a static soft `box-shadow` travels around all four window edges using `transform`. Viewport coordinates follow resizing and compact mode. `refreshOnce()` sends the typed `usage:refreshing` event with `true` before each run; the preload exposes it as `onUsageRefreshing`. The existing `usage:update` event ends successful refreshes; a failed run sends `usage:refreshing` with `false` because no snapshot follows. Both signals skip absent or destroyed widget windows. The widget also starts its indicator optimistically when requesting a refresh.
- Instant consumption arrows (#66, #304) show the instant trend computed by the core (D-3.28 of docs/PACING.md, the snapshot's `trend`): `renderer/instantFlow.ts` maps `accelerating` to right arrows, `slowing-down` to left ones, `steady` or no trend to none, at one steady speed (18 px/s, a 48 px period in 2.7 s). They span the whole bar: no gap to the target (`flowSpan` and the ±15% dead zone are gone) and no day-off rule (approach of #302). A separate, clipped, low-opacity repeating strip moves exactly one 48 px period using only `translateX`; no background-position, paint/layout animation or JS frame loop. The strip moves only under `.motion-effects`: when animations are disabled, reduced motion is requested, or the window is hidden, it is still, so the trend is never lost. **Choice (#477):** the motion stays smooth although it uses CPU all the time it is visible, because the app composites in software (`app.disableHardwareAcceleration()`, #99): about 18 ms per second under Xvfb, against 2 with still arrows. Stepped motion cost less (4–11 ms with a JS timer, 8–15 with CSS `steps()`) but looked worse; a moving `background-position` cost twice as much (35 ms), because it repaints on every frame. Whoever wants no cost turns the animations off.
- The native tip and local-insights `<details>` open and close over 200 ms: the body fades/slides while FLIP moves the sections below. On close, the body leaves flow once but stays visible with absolute positioning; `open` is removed only after the effect ends. Intercepting the `<summary>` click preserves native keyboard activation and accessible semantics.
- Expanding the compact view resizes the window first, then the extra sections fade/slide in over 200 ms. Compacting fades/slides them out before resizing and holds them invisible until the IPC reply. The arrow points up in compact mode and down in full mode, with a 180° rotation. `layoutMotion.ts` handles FLIP, Web Animations API and IPC sequencing: repeated clicks finish active effects and the latest choice wins, without concurrent resize calls. The main process keeps its existing immediate resize.

Only `opacity`/`transform` are animated (`renderer/style.test.ts` checks every `@keyframes`): no animated shadows, filters, gradients, `offset-path`, per-frame JS loops or tray animation. With the setting off, values update immediately, the red glow stays without blink and the arrows are still; only the refresh button's SVG rotates during refresh. With `prefers-reduced-motion: reduce`, all motion (including hover transitions) stops and refresh is a dimmed icon with a localized “Refreshing…” tooltip. Visibility changes cancel the pulse timers, finish digit and layout transitions (also when motion is disabled) and remove refresh animation classes; showing the window restarts a full 10 s pulse wait. Visual checks on all three skins in both languages and open-window CPU measurements (idle/alarm/refresh, the `app.getAppMetrics()` method in [EVOLUTION.md](EVOLUTION.md)) must be performed on the owner's desktop: Electron is blocked in the implementation sandbox.

**Always-on-top:** toggle in Settings and in the tray menu, applied with `win.setAlwaysOnTop(bool, 'floating')`; persisted and re-applied at startup.

**Window life (#138):** the widget window exists only while it is open — the app lives in the tray, not in the window. Every close path (the custom close button `window:close`, the tray toggle, an OS shortcut such as Alt+F4/Cmd+W) **destroys** the `BrowserWindow`; every open path (tray click, the tray menu entry, the macOS dock `activate`, a pace-notification click, a new instance starting) creates it again if missing, with the stored position, size, skin, compact state and always-on-top. The lifecycle is `main/widgetWindow.ts` (`WidgetWindowManager`), wired in `main.ts` through `liveWidget()`; `main/windows.ts` only builds the windows. Consequences: the minute poll, the tray and the notifications keep running with no window; the cursor hover poll (`startWindowHoverPolling`) runs only while a window exists; a bounds write still waiting for its debounce is flushed on close (`flushMainWindowBounds` in `main/windows.ts`), so the last position/size is never lost; a recreated widget pulls the last snapshot at once through `usage:get` and asks for a provider read only when there is none yet, so opening the widget costs no read; the account and window on show and the folded sections are handed to the main process at every change (`panel:save`, memory only) and taken back on open (`panel:get`); a minimized widget is restored, not destroyed, by the tray click; a skin change rebuilds the window only while it is open — closed, the next open already uses the new skin. The Settings window is independent: closing one never affects the other, and with both closed the app stays alive and quits only from the tray's Quit. The app has no single-instance lock (two instances must keep each other's store writes), so each instance owns its own window.

---

## 3. Widget content

Central body — big "current usage" number: the most critical quota window right now (highest `utilization`), labelled with which window it is (e.g. "Weekly limit: 62%").

Below it, a chart, selectable week/month, with the ideal budget line (linear pacing) to see at a glance whether usage is above or below.

*(Implemented this way after EVOLUTION.md point 1 — the chart used to show the cumulative % per day, a copy of the provider dashboard.)* Each bar is **that day's consumption** (`pacing/advice.Deltas`: difference with the day's baseline `dayStartUsed`, or with the previous day for older points, resets excluded), next to a thin bar with the even share of a full working day (coloured for the working part of that day, grey for the rest: half on a half day, all of it on a day off) and a dashed line with the **moving budget** (`pacing/advice.Chart`): on a past day what was available that morning (what was left at the start of the day over the working units from that day to the reset, times the day's unit), today's budget today, and on the 2 (7-day view) or 5 (30-day view) days to come the remaining quota redistributed — a heavy day lowers the line of the days after it. Bars above that day's budget use `--warning`. Days of a previous period show only their consumption. Today's slot has a faint background band. Not shown for `rolling-hours` windows. When the account has several quota windows, a **list with a verdict** computed by the app (`pacing/outlook.Judge`) sits above the current value, the critical one first (on equal utilization the one with pacing), replacing tabs that only lined up the provider's metrics. The verdict rests on the **remaining quota redistributed** (`pacing/outlook.Redistribute`: what is left now over the working units from today on, next to the even share of the period): at risk below half the even share, *quota reduced* below 95%, on track within ±5%, *room to spare* above — with the quota per working day in the text. It needs no history, so it is there from the first refresh of the morning, and after a heavy day it says what is left to spend instead of extrapolating that day to the whole period. Rolling-hours windows keep the projection/autonomy verdict; exhausted and no pacing are unchanged.

**Value per token** *(EVOLUTION.md point 4, Claude accounts with local insights only)*: "Yield" = output tokens of local Claude Code sessions per 1% of quota used (`pacing/insights.TokenYield`, with trend), and a causal tip about large context (`pacing/insights.ConsumptionCause`) shown **only** when the signal is clear. Tokens count on the local day of each response, subagents included (Go core, #298; until #299 the SDK attributed each session to the day it was last modified).

Metrics panel *(since v0.6.7 every metric is computed by the Go core, `gocore/internal/pacing`; the `budget.*` names below are the original TypeScript functions, the definitions are in docs/PACING.md)*:

- **Tokens (or % of quota) per current working day** — requested. *(Implemented as "Today: used / budget", `pacing/outlook.TodayBudget`:)* today's budget = what was left at the start of the day spread over the working units from today on, fixed for the day unless the window resets during it (PACING D-3.35); today's consumption is measured from the day's own baseline (`DailyUsagePoint.dayStartUsed`, exact also on a reset day). Above `PACE_ALERT_RATIO` (1.5×) a system notification fires, at most once a day per account — the 80% threshold alone came too late (heavy use on day one of the month went unnoticed).
- **Weekly trend** — requested (the chart above)
- **Efficiency index** — requested. *(Updated: replaced in the widget by the pace percent, its inverse as a percentage, and the stars became a symmetric consistency, HYP#67, docs/PACING.md D-3.30, D-3.22.)* Formula: ratio between the ideal and actual consumption pace, computed on elapsed **working units** (not calendar days):
  `efficiencyIndex = idealPace / actualPace` where `idealPace = 100% / totalWorkingUnitsInPeriod` and `actualPace = currentUtilization / elapsedWorkingUnits`. Around 1 = on track; >1 = using less than planned (room to use more); <1 = consuming faster than sustainable.
- **Projection** — requested: projected usage at the end of the period, extrapolating the pace over the remaining working units. The pace blends 50/50 the period average with the last 3 completed working days (`pacing/pace.RecentPace`), so a change of habit shows at once; not capped at 100% (e.g. "227%" says how far over the pace leads). Elapsed time counts the part of today already worked (`pacing/pace.TodayActivity`). With fewer than 2 working units elapsed, projection and autonomy are marked as a *preliminary estimate* and the tips built on them are skipped. Rating, peak/average and streak count only completed days (today's running 0% scored as a perfect day).
- **Days to reset** — requested: both calendar days and remaining **working** days (often more useful).
- **Estimated autonomy days** *(added)* — after how many working days the quota runs out at the current pace; useful when it is < days to reset (a more direct risk signal than the efficiency index alone). *(Updated:)* shown only then — otherwise it repeated the projection (`renderer/visibility.ts`).
- **Peak vs daily average** *(added; computed on daily deltas, `pacing/advice.Summarize`)* — to tell whether problems are concentrated on unusual days or spread out. *(Updated:)* shown from two completed days on.
- **Streak under budget** *(added)* — consecutive working days within the ideal budget, as light positive reinforcement (consistent with "plain": just a number, no badges/flashy gamification). *(Updated:)* hidden while it is 0; a day breaks it when it went over its moving budget — the same days drawn red in the chart.
- **Combined multi-service view** *(added, when both Claude and Copilot are active)* — an "overall health" indicator aggregating the most critical windows of the two services, for an overview before opening the details.
- **Tip of the day** — requested. *(Implemented:)* derived from real data by `pacing/advice.TipCandidates` (the Go core) (explicit conditions on the computed metrics, never a generic sentence); *(updated:)* only tips that add an action or a cause — those restating the gauge, the projection or the redistributed quota were removed, and with no tip the section is hidden; `agents/advisor.ts` (Claude Sonnet, 24h cache as in `CLAUDE.md`) is still a stub.

---

## 4. Cross-platform system tray

Native Electron `Tray` with a per-platform icon (`.ico`/`.png`/`.icns` assets handled by `electron-builder`). Uniform behaviour:
- Left click → open/close the main window: close destroys the window, open creates it again if missing (#138; on macOS a left click usually opens the menu: open/close is therefore also an explicit menu entry, for consistency on every platform).
- Right click (or click on macOS) → context menu: Show/Hide, Settings, Refresh now, Always on top (quick toggle), Quit; plus "Update available (X)…" when a new version exists.
- Icon tooltip: every account's critical-window percentage (e.g. "Claude 62% · Copilot 40%"), stale data marked (`main/traySummary.ts`).
- Usage badge (`main/trayBadge.ts`): pure selection, Auto tracking, alert detection, menu entries and bitmap rendering; Electron wiring stays in `main/tray.ts`. `ui.trayBadge = { view, critical }`, where `view` is `{ mode: 'off' }`, `{ mode: 'auto' }` (default), or `{ mode: 'manual', accountId, windowId }`; `critical` defaults to true. The main process persists this choice and publishes `TrayViewState` (selection, effective shown view, radio entries) through `view:get` / `view:update` in the shared IPC contract; the selection is changed only from the tray menu or Settings (`settings:set`), never by the panel. Both tray and Settings list Off, Auto, then every account · window. Every view/snapshot change rebuilds the native menu.
- Auto tracks the last account with an increased counter against the previous snapshot, ignoring stale results, new windows and changed totals; simultaneous rises use the newest `lastUpdatedAt`, with stable account order for ties. It starts at highest utilization and holds while idle or after a reset. The account's critical window supplies the number. In every mode (Off, Auto, Manual) a panel click only moves the panel's local view; in Auto and Off the panel keeps it, in Manual it holds until the selection changes. Otherwise in Manual the panel shows the selected view, also when the badge cannot draw it (a window without a percentage), and the badge's effective view only while the selected one is missing; a selection change from the tray or Settings reaches the panel. An account without quota windows opens locally in every mode, until the selection changes. A disabled account or missing window keeps its Manual preference and disabled checked entry, temporarily displaying Auto; availability restores it. Old string values migrate in `store/migrate.ts`: off → Off, critical → Auto with Critical on, account id → Manual on its cached critical window (or a null window resolved once on the first usable snapshot).
- Critical alert: every other window in over-use (`pickAlerts`: at the current pace it runs out before its reset, the snapshot's `overuse`, HYP#68; highest usage first, stale values keep their mark) is shown in turn every 2 s as `!NN`, then the normal view returns (normal → `!97` → `!84` → normal); the tooltip names every account. Windows/Linux render a 32 px rounded bitmap with white 3×5 glyphs: coloured on the pace scale (HYP#65), grey when stale. macOS keeps the icon and uses the title (`62%`, `*` when stale). Critical checks every other account/window for an over-use: while an alert exists a 2 s timer runs the cycle above, alerts in red with `!95` (`100` drops `!` to fit); macOS uses `!95%`. This information is independent of `ui.animations`. Badge values are cached between updates; timer ticks do not read the store. No timer runs without an alert, with Off/Critical disabled, or after quitting. Windows taskbar overlays are not used; Linux requires StatusNotifier support (e.g. GNOME's AppIndicator extension).
- Checked on real trays (2027-01-01, HYP#207) by running `createTray` with made-up percentages: one and two digits, `100`, stale, and the alert cycle. Windows 11 at 100% scale draws the 32 px bitmap at 16 px and every number stays readable, `100` and `!96` included, so there is no smaller variant; the icon was also seen on a dark taskbar. GNOME 48 (Debian 13, Wayland) with the AppIndicator extension: readable and updated in place; without it no icon appears. macOS 26 (hosted runner, 1x screen): the title shows `57%`, `63%*`, `!96%` next to the icon and updates. Not checked: other Windows scales, a Retina screen, KDE.

---

## 4b. App updates (issue #5)

- **What it does:** at startup (after ~10s, packaged app only) and every 24h, `services/updates.ts` reads the project's GitHub Releases list and compares the highest version (semver with pre-releases, drafts excluded; GitHub pre-releases only when the installed version is one) with `app.getVersion()`. When newer: one system notification per version (`updates.notifiedVersion`), a tray menu entry and an "Updates" card in Settings with "Download X" (opens the package for the current OS in the browser) and "Check now". Can be disabled (`updates.autoCheck`).
- **Endpoint:** `GET https://api.github.com/repos/suppressio/aipermiler/releases` (official REST API, anonymous, 60 requests/h per IP: ample margin). **Not** `/releases/latest`: CI publishes every release as a pre-release (`releaseType: "prerelease"`) and the owner promotes the tested ones by hand, so the full list is needed. Pre-releases may hold builds still to test: whoever runs a normal release is offered only normal releases, whoever runs a pre-release also newer pre-releases. No user data in the request.
- **Package choice:** `.exe` on Windows, `.pkg` of the same architecture on macOS, or the `.dmg` of an older release without a `.pkg` (CI builds arm64 only: on an Intel Mac the release page opens), `.AppImage` when the app runs as an AppImage (`process.env.APPIMAGE`), otherwise the complete `.deb` (app + core, never the core-only one, #386) on Linux.
- **Why no automatic installation (electron-updater):** the user's choice — no new dependency, and with unsigned packages in-app updates would not work on macOS anyway. The URL opened always comes from the store (written by the main process) and must start with `https://github.com/suppressio/aipermiler/`, never from a value passed by the renderer.

## 4c. Interface language (multilingual)

- **Languages:** English (primary) and Italian. `ui.language`: `'auto'` (Italian when the system language is `it*`, English otherwise) or an explicit choice; applied immediately to widget, Settings and tray, without a restart.
- **No library:** typed flat dictionaries + `Intl` for numbers and dates. The renderer has no bundler, so it cannot import from `node_modules`; for two languages a dictionary per process is enough. `en.ts` is the reference, `it.ts` is typed on the same keys: a missing or extra key does not compile.
- **Each process owns its texts** (two separate TypeScript projects): `renderer/i18n/` for the UI (including tips and verdicts), `main/i18n/` for tray, notifications, dialogs, login window and OAuth callback page.
- **Data, not sentences:** the core's tips (`pacing/advice`) are `{ key, params }` and the renderer composes the sentence; quota window labels are translated by `id`. Technical error messages from services stay in English (they are code); the main process frames them in the user's language for known cases (session expired).
- **Text in HTML:** English by default + `data-i18n`, `data-i18n-title`, `data-i18n-aria-label`, `data-i18n-placeholder` attributes.
- **Code and documents:** all code is in English; human-facing documents exist in English (`X.md`) and Italian (`X.it.md`).

## 5. Future evolutions (not implemented, only prepared for)

**Integration with external desktop tools (Rainmeter, KDE Plasma, etc.):**
To avoid duplicating logic, `budget.ts` and the metric computation stay pure modules in the main process, callable both from the IPC channel to the renderer and — in the future — from a small **local loopback HTTP server** (`127.0.0.1`, local access token generated at startup) exposing a read-only endpoint such as `GET /api/status` with the same JSON used internally. Rainmeter could read it with a WebParser/JSON plugin; a KDE Plasmoid with a small QML doing periodic fetches. *(Updated:)* the loopback server exists: it is the core's always-on service, on a random port written to `api.json` with a token generated at every start (docs/CORE-CLI.md); no `/api/status` endpoint for external widgets yet.

**Advanced usage analysis (model used, number of agents, parallel activity):**
For Claude Code this data is already in the local session files (model, token counts by type, session id) — the richest source, at almost zero cost, to start this feature from (the first part is implemented: local insights and value per token). For claude.ai web usage and for Copilot the available data is poorer (aggregate usage only). The `history.dailyUsage` schema has an optional `meta` field (ignored by the v1 aggregation) to avoid migrations when this feature arrives:
```js
{ date, accountId, windowId, used, meta: { model?, sessionId?, parallelAgents?, activityType? } }
```

**Retrospective and undecided future directions:**
After the MVP (Day 3), the user opened a conceptual retrospective on the direction of the project (moving away from the provider's view, separating data/backend from the UI with an internal API, multi-provider genericity, redefining "efficiency" towards value per token, Electron's resource cost in tray-only mode). Moved to a dedicated document so "what is being built" (this file) is not mixed with "directions not decided yet, under cost/benefit evaluation" — see **`EVOLUTION.md`**.

---

## 6. Impact on the file structure (compared with the skeleton in `CLAUDE.md`)

Additions proposed in Session 2 (confirmed and implemented):
- `renderer/settings.html` + `renderer/settings.ts` + `renderer/settings.css` — separate Settings window.
- `main/windows.ts` — creation/management of the main `BrowserWindow` (skins) and of the Settings window, so `main.ts` is not weighed down. `main/widgetWindow.ts` — the widget window's lifecycle (created on open, destroyed on close, #138); `main/windowBounds.ts` — the pure bounds-persistence rule (what of a move/resize is stored, compact vs full).
- `main/tray.ts` — isolated tray logic.
- `budget.ts` — extended for multiple windows, efficiency, projection, estimated autonomy (still a pure module, tested by `budget.test.ts` as required in `PLAN.md`).

Further additions on Day 2, Session 1 (real services layer):
- `main/claude-auth.ts` — deletes the claude.ai sessions stored by earlier versions; the app no longer signs in to claude.ai (#140).
- `services/_http.ts` — HTTP helper shared by the services (explicit timeout, readable errors, never a silent `null` — CLAUDE.md rule).
- Migration to TypeScript (user feedback, after Day 2 Session 1): every file converted to `.ts`, shared types in `types/index.ts`, tests with `node:test` (`budget.test.ts`, `services/*.test.ts`, `tests/integration/*`). Details in CLAUDE.md, "Build and test".
- `store.history.lastGood.<accountId>` — cache of the last successful snapshot per account, used as a fallback when a fetch fails (shown in the UI with its timestamp and a "data not up to date" note).

Later additions are listed in the `AGENTS.md` project structure (account registry and providers, store normalization, i18n, update check).

---

## Open questions confirmed before writing the code (historical)

1. Generalize `fetchUsage()` to the multi-window model (§0), or start with a simplified version (one "main" window per service)? → multi-window, adopted.
2. Is the efficiency formula in §3 useful as is? → adopted.
3. Confirm the proposed additions (estimated autonomy days, peak vs average, streak, combined view)? → the first three implemented.
4. Tray: "left click = toggle, right click = menu" on every platform? → adopted, with show/hide also as a menu entry.
