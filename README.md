🌐 **English** | [Italiano](README.it.md)

# AIpermiler

**Go further on fewer tokens.** Hypermiling, for your AI quota.

A small always-on-top widget for Windows, macOS and Linux that tells you how fast you are using your **Claude**, **GitHub Copilot**, **Codex** (ChatGPT subscription) and **GLM** (z.ai GLM Coding Plan) quotas, and how much you can still use today so the quota lasts until it renews.

> **Claude quotas need Claude Code.** Anthropic does not allow third-party apps to sign in to claude.ai or to store its session ([Claude Code legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)). Since v0.6.0 the app reads the Claude quotas through [Claude Code](https://code.claude.com/docs/en/setup) installed and signed in on this computer, with your own sign-in.

<p align="center"><img src="docs/screenshots/widget-en.png" alt="The AIpermiler widget with example data" width="406"></p>

<sub>Example data, not a real account.</sub>

- **Several accounts**, any mix of Copilot, Codex and GLM (e.g. a personal Codex account and a company Copilot seat); a Claude account carries the local insights.
- **Your working days**: each account can follow its own schedule (full, half or day off per day of the week), so weekends do not count as time you could have spent the quota.
- **A budget for today**, recomputed every morning from what is left.
- **Notifications** when at the current pace a limit runs out before its reset, when today's use goes well over today's budget, and when a good part of a weekly or monthly limit would go unused.
- English and Italian interface.

> Personal project in active development (`v0.x-beta`). What is planned and in progress: [roadmap](https://github.com/users/suppressio/projects/5).

---

## Install

Open the **[latest release](https://github.com/suppressio/aipermiler/releases/latest)** and download, under *Assets*, the file for your system:

| System | File |
|---|---|
| Windows | `AIpermiler-Setup-<version>.exe` |
| macOS (Apple Silicon) | `AIpermiler-<version>-arm64.pkg` |
| Linux, any distribution | `AIpermiler-<version>.AppImage` |
| Debian, Ubuntu | `aipermiler_<version>_amd64.deb` (app and core) |
| Debian, Ubuntu, the core alone (no app) | `aipermiler-core-<version>-linux-amd64.deb` |
| Linux, the core alone (other distributions) | `aipermiler-core-<version>-linux-x64.tar.gz` |

Other versions, including pre-releases for testing, are on the [Releases](https://github.com/suppressio/aipermiler/releases) page.

**Windows.** The installer has three components: the AIpermiler core (always installed: it reads your accounts in the background and starts when you log in, for your user only, with no administrator rights), the app, and the command line (`aipermiler-core` in your `PATH`). Untick the app for the core alone. Uninstalling from Settings → Apps offers the same choice: untick the core to remove only the app and keep the service running (removing the core removes the app too); your data stays in both cases. Coming from 0.6.x, run the new installer over it: the old app and its service are replaced. For scripted installs: `/S`, with `--no-app` or `--no-path`; the uninstaller takes `/S --keep-core`.

**macOS.** The installer has two components, like on Windows: the AIpermiler core (always installed, as `aipermiler-core` in `/usr/local/bin`; it starts when you log in, for your user only) and the app, in Applications. It asks for your administrator password, as any installer that writes there. Untick the app for the core alone. Moving the app to the Trash keeps the core and your data; to remove the core too: `aipermiler-core service uninstall`, then `sudo rm /usr/local/bin/aipermiler-core`. Coming from 0.6.x, run the installer: the app is replaced and its service with it. The installer is not signed: recent macOS versions block it when you open it. System Settings → Privacy & Security may then offer *Open Anyway*; on macOS 26 the warning can offer only *Move to Trash* and *Done*. Then choose *Done* and install it from Terminal instead (Gatekeeper checks what you open from Finder, not `installer`):

```
sudo installer -pkg ~/Downloads/AIpermiler-<version>-arm64.pkg -target /
```

It asks for your password and ends with `The install was successful.` The app it installs opens without either step. Tried on an Apple Silicon Mac with macOS 26.

**Linux.** On Debian and Ubuntu one file has everything: `aipermiler_<version>_amd64.deb`. Install it from the folder you downloaded it to:

```bash
sudo apt install ./aipermiler_*.deb
```

It installs the app and the `aipermiler-core` command and, installed with `sudo` (or a `pkexec` prompt), starts the AIpermiler service for the user who installs it; it then starts every time that user logs in. A software center may install it without saying who you are: then turn the service on from Settings → Service. Another user of the same computer turns it on with `aipermiler-core service install`, or from Settings → Service. An update restarts the service. Coming from 0.6.7 or 0.6.8, the new file replaces the old packages (on 0.6.8 the app and the core were two) and registers the service for you; another user of the same computer who had it turns it on again from Settings → Service. Removing it (`sudo apt remove aipermiler`) stops the service; your data stays. The `aipermiler` command opens the app; `aipermiler-core` is the core.

The `aipermiler-core-…-linux-amd64.deb` file is only for a computer without the app, such as a server: it has the core and its service, no app. Installing the complete file over it replaces it; to go back to the core alone, remove `aipermiler` first. The AppImage has its own core and runs the service only while it is open; the tarball has the core alone, with the steps in its `INSTALL.txt`.

The packages are not signed: Windows SmartScreen and macOS Gatekeeper show a warning the first time. The app checks for new versions at startup and every 24 hours and opens the right download in your browser.

**Coming from IA Hypermiler (v0.4.x)?** The app was renamed to AIpermiler in v0.5.0. Versions up to 0.4.18 announce the update but cannot open its download: get it from the [latest release](https://github.com/suppressio/aipermiler/releases/latest) by hand. Install it as usual: it replaces IA Hypermiler on Windows and on Debian/Ubuntu, while on macOS and with the AppImage you can delete the old app afterwards. On the first start your settings, accounts and history are moved over, and connected Copilot accounts stay connected. From v0.6.0 upgrading directly from v0.4.x is no longer supported: install v0.5.0 first, start it once, then update. Already on v0.6.0 or later and your accounts are gone? Run the [migration script](docs/UPGRADE-FROM-0.4.md).

**Upgrading to v0.7.0** (not released yet): the Go core keeps your settings and history in its own store. Run the [migration script](docs/UPGRADE-TO-0.7.md) once and they come back; the app's old file is never changed.

## First start

1. Open **Settings** (⚙ in the widget, or from the tray icon) → **Add account**.
2. **Claude**: needs [Claude Code](https://code.claude.com/docs/en/setup) installed and signed in on this computer with your Claude subscription (run `claude` once and sign in). Add an account with this provider: it reads the 5-hour and 7-day limits through your own Claude Code sign-in, with no login window and no claude.ai session stored by the app. Each read opens a short Claude Code session that only asks for `/usage` (no model request, so it uses none of your quota), at every refresh (every 30 minutes by default). If Claude Code is installed somewhere unusual, set its path in the account (*Claude Code binary*). Signed out, without Claude Code installed, signed in with an API key, or when Claude Code waits for an answer of its own (first start, an API key in the environment), the account says so and what to do. Only one Claude account can be active, since there is one Claude Code sign-in per computer.
   **Codex (ChatGPT)**: needs Codex signed in on this computer, the [Codex CLI](https://developers.openai.com/codex/cli) (`codex login`) or the Codex extension of VS Code. Add an account with this provider: it reads the usage at once, through your own Codex sign-in, with no login window and no ChatGPT session stored by the app. If Codex is installed somewhere unusual, set its path in the account (*Codex binary*). Signed out, the account says so and tells you where to sign in. Only one Codex account can be active, since there is one Codex sign-in per computer (#188 tracks one sign-in per account).
   **GitHub Copilot**: paste a Personal Access Token (fine-grained, *Plan* read-only, or classic with no scope), or sign in with a GitHub OAuth App. For a company seat on a `<name>.ghe.com` tenant, set the GitHub domain first. The token is kept in your system keyring (Windows Credential Manager, macOS Keychain, GNOME Keyring or KWallet on Linux), not in the app's files; a token saved by an earlier version is moved there at the first start. Connecting and disconnecting a Copilot account goes through the AIpermiler service: while it is not running these buttons are disabled and Settings says so.
   **GLM (z.ai)**: create an API key of type *Personal Coding Plan* in the z.ai console (API Keys → Personal Coding Plan; a Standard key does not read the plan) and paste it in the account. The key is kept in your system keyring, like the Copilot token, never in the app's files; the app reads the 5-hour and weekly credits of the plan with it. Connecting and disconnecting go through the AIpermiler service, as for Copilot.
3. Optional, per account: the **work schedule** (last section of the account) and, only when the provider does not report it, the **renewal day**.

The tray badge shows one account and limit window as a coloured number (on the same pace scale as the widget: green when on pace or without a known period, orange then red when ahead, blue then violet when behind; grey when stale; on macOS, text beside the icon). Choose **Off**, **Auto**, or an **account · window** in the tray menu or Settings → Appearance. Auto follows the critical window of the last account whose usage increased, stays there while idle, and starts with the highest utilization. It leaves the panel on the view you are reading. Clicking a panel account tab or window only changes the panel, in every mode; in Manual, choosing a view from the tray or Settings brings the panel to it. If a Manual account is disabled or its window disappears, its checked entry is disabled and Auto is shown temporarily; the preference returns when available. With **Critical alerts** enabled (default), every other view that at the current pace runs out before its reset (the same as the over-use notification) is shown in turn with its usage, highest first, between normal badges every 2 seconds in red (`!95`, or `100`; macOS `!95%`), independently of window animations. Off also disables alerts. The tooltip lists every account. Closing the widget leaves the app in the tray; *Quit* is in its menu.

---

## Reading the widget

All the values below are about the quota window shown, usually the one needing attention most. With several accounts there is one tab per account; with several quota windows (e.g. Claude's 5-hour and weekly limits) a list above the main value shows each one with a short verdict. Click a row to see that window.

Codex shows the **5-hour limit** and **Weekly limit**, both rolling. As with the other rolling windows, the 5-hour limit reads in hours: time to reset, projection at reset and autonomy at the current pace, with daily indicators hidden. The weekly limit reads per working day.

GLM (z.ai) shows the **5-hour credits** and **Weekly credits** of the Coding Plan, two windows of a fixed length (no calendar month), read like Codex's: the 5-hour window in hours, the weekly one per working day, with the credits used out of the plan's total under the percentage. The 5-hour credits reset 5 hours after the first use in the window; the weekly ones every 7 days from the subscription, whatever the use.

### Compact view

The triangle in the title bar (between minimize and close) shrinks the widget to just the percentage and the instant consumption bar of the window it opens on; the window is then fixed in size. Click it again to get the full view back, at its previous size and position. The choice is remembered across restarts.

### The verdict on each window

From the quota left **now**, spread over the working days until the reset, compared with an even split of the whole period:

| Verdict | Meaning |
|---|---|
| **on track** | within ±5% of the even split |
| **room to spare** | you have used less than planned: more per day is available |
| **quota reduced** | you have used more than planned: less per day is left |
| **at risk** | less than half the even split is left per day, or your current pace would run out before the reset |

### Main value

Percentage of the quota used, and below it the absolute value when the provider gives one (e.g. Copilot AI credits, GLM credits, Claude extra credit in USD) and the renewal date.

When the last reading of an account failed, its value is greyed out, its tab shows ⚠, and the line below says "data not up to date" with the time of the last successful update and the reason. The app keeps the last values and tries again at the next refresh. Right after the AIpermiler service restarts, the line says "refreshing" instead: nothing failed, the service has not read the account again yet. When the AIpermiler service is not running, the widget shows only the quota values, read directly, and the line says the service is not running: pace, budget, chart and tips come from the service.

### Instant consumption

How fast you are using the quota right now, in % of the quota per hour.

- **How it is computed**: the rise in usage over about the last hour of readings; after a window reset, from the first reading after the reset. While usage is rising the AIpermiler service reads the provider every 5 minutes, otherwise at the interval set in Settings (30 minutes by default).
- **Target** (the white marker): the even hourly share of the quota over the working hours of the period; when you are behind, the lower pace that brings you exactly to 100% at the reset. It never rises because the reset is near.
- **Limit** (shown after the target when higher, e.g. `0.57%/h · target 0.57%/h · limit 331%/h`): the fastest pace that still does not run out before the reset. It is a ceiling, not a pace to aim for: near the reset it grows very large while the target stays the same.
- **How to read it**: the marker is always in the middle. The faint ticks mark half the target (left) and twice the target (right), and the far right end is four times the target or more. The bar turns red above the target. A short burst is fine; a bar that stays red for hours is what to watch.
- **Background arrows**: they show where your pace is heading. `>>>` means it is speeding up, `<<<` that it is slowing down: the pace of the last hour compared with the same measure 30 minutes earlier, beyond the noise of the readings. They span the whole bar and disappear when the pace is steady, while waiting for enough readings, or when the last reading failed. They show only with window animations on and the system's reduced motion off.

### Daily consumption vs budget

One slot per day: the last 7 or 30 days (Settings → Chart range), then the next 2 or 5 days. Today is the slot with a light background.

- **Wide bar**: what you used that day. Red when it went over that day's budget.
- **Thin bar beside it**: the even split of a full working day. The coloured part is that day's working share (all of it, half on a half day); the grey part is the share the day does not get (all of it on a day off).
- **Dashed line**, the part that moves:
  - on a past day, the budget you had **that morning**;
  - today, **today's budget**;
  - on the days to come, what is left **redistributed** over the working days until the reset.

  A heavy day lowers the line of the days after it; a light day raises it.
- **Ideal share** (top right): the even split of a full working day for the whole period.

### Today: used / budget

What you have used today against **today's budget**: what was left this morning, divided by the working days until the reset (today included), times today's share (half on a half day). It stays fixed for the day.

Below it: the quota left per working day from now on, next to the ideal one, and what is left today or how far over you are.

### Pace and consistency

- **Pace**: your average pace since the start of the period, on working days, as a share of the even pace that uses the whole quota by the reset. 100% is on pace, 120% is 20% faster, 80% slower. Coloured like the main value, around 100%.
- **Consistency** (stars, over the chart range): how close each working day stayed to its share of the quota, in both directions. For each day the distance from its share counts up to 100% (a day without use is as far as a day at twice the share), then the average: 5 stars up to 10%, 4 up to 25%, 3 up to 50%, 2 up to 75%, 1 beyond. Hovering the stars shows the average distance.

### Projection

Where usage would be at the reset if you keep going like this: half the average pace of the period, half the pace of the last three completed working days. It can go over 100%: that is the point.

### Days to reset

Calendar days until the reset, and in brackets the working days according to the account's schedule.

### Estimated autonomy

How many working days the quota lasts at the current pace. **Shown only when it runs out before the reset**: otherwise it would only repeat the projection.

### Daily peak / average

Your heaviest day and your average day among the completed days of the chart range. Shown from two completed days on.

### Streak under budget

Consecutive completed days, up to yesterday, that stayed within their budget: the same days that are not red in the chart. Days off with no use are skipped. Hidden while it is 0.

### Tip of the day

Shown only when it adds something the numbers above do not say: you would run out before the reset (and by how much to slow down), at this pace part of the quota would go unused (projection under 95%), a quota almost used up close to the reset, or (with local insights) a link between your heaviest days and very long contexts.

### Colours

- **Main value and window bars** show whether you are on pace, not how much you used: they stay neutral when you are where you should be today, turn **orange** and then **red** when you are ahead (using the quota too fast), **blue** and then **violet** when you are behind (part of the quota would go unused). The colour is full 5 points away from where you should be. A thin tick on each window bar marks that point, and hovering the bar or the main value shows it ("Ideal today: 46%"): the share of the working time of the period already gone. A window without a known period (no start or no reset) is not coloured.
- **Projection** and **Pace** follow the same scale around 100%: neutral when you would use exactly the whole quota by the reset, red over it, violet under it. No colour while it is a preliminary estimate.
- A bar of an at-risk or exhausted window stays red whatever the pace.
- **Today: used / budget** turns **orange** once you have used 80% of today's budget and **red** only when you go over it.
- **Chart bars** are red when that day went over its budget (the dashed line).

### Local insights (Claude Code, optional)

When enabled on one Claude account, the app reads the Claude Code sessions on this computer (token counts and tool names only, never the content of your messages). It shows how much of your usage comes from very long contexts (over 150k) or very long sessions, and your most used tools. It also shows the output tokens produced for every 1% of Claude quota used. Tokens count on the day of each response, including subagents. The short sessions the app opens to read the quotas are not counted.

---

## Settings

| Section | What you can set |
|---|---|
| **Accounts** | add, connect, disconnect (deletes the saved session), enable/disable; per account: name, work schedule, renewal day when the provider does not report it, Claude local insights, Copilot domain and authentication |
| **Appearance** | language, window style (light, dark, transparent), chart range (7 or 30 days), refresh interval, accent colour, window animations (on by default) |
| **Notifications** | pace notifications: **Off**, **Excess only** or **All** (default) |
| **Service** | the AIpermiler service, which reads your accounts in the background: install it (it then starts when you log in, for your user only, no administrator rights), start, stop, uninstall, start at login on or off. While it is not running, a notice at the top offers Install or Start, and accounts become editable as soon as it runs. The AppImage cannot install it (it runs from a temporary folder): its Start runs the service only while the app is open; to have it at login install the `.deb` package or the core archive |
| **Updates** | installed version, check now, automatic check; **User guide** opens this page |
| **Diagnostics** | automatic report of a provider format change; diagnostic report file |

Window animations make the red values glow and blink every 10 seconds when the displayed account has an at-risk or exhausted quota (in compact mode, the account name under the value), rolling digits when its main percentage changes, and an accent segment around the window during every refresh, whether started by the widget, timer, tray or Settings. Tip and local-insights sections open and close with a short fade and slide; the same effect accompanies compact/full view switches, with the arrow pointing up in compact mode and down in full mode. Turning animations off makes view changes immediate and keeps the red values glowing without blink and hides the consumption arrows; only the refresh icon rotates. With your system's reduced-motion preference, nothing moves: refresh uses a dimmed icon with a “Refreshing…” tooltip. Effects stop while the window is hidden or minimized; the tray only alternates while a Critical alert exists.

## Notifications

They follow the pace, not a fixed percentage. Choose how many in Settings → Notifications: **Off**, **Excess only** (the first three below) or **All** (default).

- **Runs out before the reset**: when the projection reaches 115%, "at the current pace Claude · 7 days runs out on Thu 6 Nov, before the reset on Sat 8 Nov"; on the 5-hour window with the time ("runs out at 12:40, before the reset at 14:00"). Again at 125%, 135%… on a weekly or monthly limit at most once a day, on the 5-hour window at every step; when the projection drops under 115% it starts over. Not while the projection is preliminary.
- **Almost out**: once per limit and period, when it reaches 98%, the 5-hour window included: "the quota is almost over. Stop at a good point and, if needed, have a prompt prepared to carry on the session another way."
- **Today's pace**: when today's use goes over 1.5× today's budget, once a day per account. It warns you on the day things go wrong, while there is still time to adjust.
- **Going unused** (All only): once per period, when three quarters of a weekly or monthly limit's working days are gone and the projection is under 80%: "50% still available; at this pace about 21% will go unused by the reset". Never on the 5-hour window, which would warn every few hours, at night too.

## Privacy and security

- The Copilot token and the GLM API key are stored only on your computer, in the system keyring, and are never shown to the interface or written to logs. The claude.ai sessions saved by earlier versions are deleted at the first start, and so are the chatgpt.com cookies of the old Codex login: Codex is now read through your own Codex sign-in, of which the app stores nothing.
- The app talks only to the GitHub API of your domain, to Codex on this computer (which talks to ChatGPT itself), to the z.ai usage API for GLM and to GitHub Releases for the update check. Nothing is sent anywhere else.
- **Reporting a problem**: Settings → Diagnostics → *Create diagnostic report (GitHub)* saves a text file in Downloads and opens a GitHub issue draft. The file **does** contain your usage values (percentages, amounts, reset dates) but no names, ids or credentials. Issues on this repository are **public**: read the file before attaching it, or describe the problem without it.
- Codex is read through `codex app-server`, a command Codex marks as experimental, so it may change. GLM is read through z.ai's usage endpoint, the one z.ai's own plugin reads, which is not in its API reference: it may change too. If a provider changes its response format, a pre-filled issue draft opens with the structure only (field names and types, never values). You can turn this off in Settings.

---

## Development

Building from source, tests, packaging and the project structure are in [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).

## License

[MIT](LICENSE) © 2026 Daniele 'suppressio'.
