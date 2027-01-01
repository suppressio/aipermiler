🌐 **English** | [Italiano](USAGE.it.md)

# Using AIpermiler

> User guide, current: how to read every value of the widget and the tray, what each setting does and when notifications arrive. Installing is in [INSTALLATION.md](INSTALLATION.md), the first start in the [README](../README.md); the exact definitions of every number are in [PACING.md](PACING.md).

<p align="center"><img src="screenshots/usage-widget-en.png" alt="The AIpermiler widget with example data, a label beside each element: the title-bar buttons, the account tabs, the quota windows, the main value, instant consumption, the daily chart, today's budget, the pace metrics, the tip and the local insights" width="936"></p>

[Refresh](#reading-the-widget) · [Compact view](#compact-view) · [Accounts](#reading-the-widget) · [The verdict on each window](#the-verdict-on-each-window) · [Main value](#main-value) · [Instant consumption](#instant-consumption) · [Daily consumption vs budget](#daily-consumption-vs-budget) · [Today: used / budget](#today-used--budget) · [Pace](#pace-and-consistency) · [Consistency](#pace-and-consistency) · [Projection](#projection) · [Days to reset](#days-to-reset) · [Estimated autonomy](#estimated-autonomy) · [Daily peak / average](#daily-peak--average) · [Streak under budget](#streak-under-budget) · [Tip of the day](#tip-of-the-day) · [Local insights (Claude Code)](#local-insights-claude-code)

## Reading the widget

All the values below are about the quota window shown, usually the one needing attention most. With several accounts there is one tab per account; with several quota windows (e.g. Claude's 5-hour and weekly limits) a list above the main value shows each one with a short verdict. Click a row to see that window. When the provider announces a quota multiplier, the window shows a mark next to its name: see [Quota offers](#quota-offers).

Codex shows the **5-hour limit** and **Weekly limit**, both rolling, and a **30-day limit** when Codex reports one. As with the other rolling windows, the 5-hour limit reads in hours: time to reset, projection at reset and autonomy at the current pace, with daily indicators hidden. The weekly limit reads per working day.

GLM (z.ai) shows the **5-hour credits** and **Weekly credits** of the Coding Plan, two windows of a fixed length (no calendar month), read like Codex's: the 5-hour window in hours, the weekly one per working day, with the credits used out of the plan's total under the percentage. The 5-hour credits reset 5 hours after the first use in the window; the weekly ones every 7 days from the subscription, whatever the use.

Mistral shows the **API (monthly)** and **Vibe (monthly)** windows of the plan — two separate allowances (the API one counts the API and the coding tools, the Vibe one the Mistral Vibe client) — and a **Vibe weekly** window when the plan has one; a **5-hour** window appears when Mistral reports it. Each monthly window is a billing cycle of one month, with the reset date Mistral reports. When the plan merges the two allowances, a single **Merged API + Vibe (monthly)** window is shown instead of the two. A window Mistral marks as not included produces no row, and an inner window without a reset yet stays hidden until Mistral supplies one. Pay-as-you-go, when enabled on the plan, bills the usage beyond the included quota per use: AIpermiler shows the included quotas only, no pay-as-you-go window is computed.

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

### Quota offers

When the provider announces a quota multiplier (e.g. "2x"), the window shows a small mark next to its name in the widget: **2×**, or **up to 2×** for an "up to N" offer, with its end when there is room ("until 4 Jan"; with the time when it ends today or tomorrow). Hovering the name shows the offer's label, its end and what it means: while it lasts the quota counts 2× as much, so the daily budget is lower. In the compact view only the short mark is shown. An "up to" offer counts as the full factor. The same mark appears on the window's row in the list above the main value.

While an offer is in force on a window, the daily budget in percentage is lower — divided by the factor, since the same work moves the percentage slower — and it goes back up when the offer ends. Offers the provider exposes are shown automatically. For one it announces but does not expose, enter it by hand in Settings → Accounts → the account → **Offers**: label, factor, the windows it covers (checkboxes with the same names as the widget), start and end (local date and time, both optional). Example: label "Weekend 2x", factor 2, on the weekly limit, from Friday 18:00 to Sunday 23:00. Ended offers disappear from the list by themselves.

A window the app has no name for (an extra window) shows the provider's own label, with its value and its reset when known, and no pacing metrics.

### Main value

Percentage of the quota used, and below it the absolute value when the provider gives one (e.g. Copilot AI credits, GLM credits, Claude extra credit in USD) and the renewal date.

When the last reading of an account failed, its value is greyed out, its tab shows ⚠, and the line below says "data not up to date" with the time of the last successful update and the reason. The app keeps the last values and tries again at the next refresh. Right after the AIpermiler service restarts, the line says "refreshing" instead: nothing failed, the service has not read the account again yet. When the AIpermiler service is not running, the widget shows only the quota values, read directly, and the line says the service is not running: pace, budget, chart and tips come from the service.

### Instant consumption

How fast you are using the quota right now, in % of the quota per hour.

- **How it is computed**: the rise in usage over about the last hour of readings; after a window reset, from the first reading after the reset. While usage is rising the AIpermiler service reads the provider every 5 minutes, otherwise at the interval set in Settings (30 minutes by default).
- **Target** (the white marker): the even hourly share of the quota over the working hours of the period; when you are behind, the lower pace that brings you exactly to 100% at the reset. It never rises because the reset is near.
- **Limit** (shown after the target when higher, e.g. `0.57%/h · target 0.57%/h · limit 331%/h`): the fastest pace that still does not run out before the reset. It is a ceiling, not a pace to aim for: near the reset it grows very large while the target stays the same.
- **How to read it**: the marker is always in the middle. The faint ticks mark half the target (left) and twice the target (right), and the far right end is four times the target or more. The bar turns red above the target. A short burst is fine; a bar that stays red for hours is what to watch.
- **Background arrows**: they show where your pace is heading. `>>>` means it is speeding up, `<<<` that it is slowing down: the pace of the last hour compared with the same measure 30 minutes earlier, beyond the noise of the readings. They span the whole bar and disappear when the pace is steady, while waiting for enough readings, or when the last reading failed. With [window animations](#window-animations) off, or with the system's reduced motion, they stay still.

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

What you have used today against **today's budget**: what was left this morning, divided by the working days until the reset (today included), times today's share (half on a half day). It stays fixed for the day, unless the quota resets during the day: from then on it starts from the full new quota.

Below it: the quota left per working day from now on, next to the ideal one, and what is left today or how far over you are.

### Pace and consistency

- **Pace**: your average pace since the start of the period, on working days, as a share of the even pace that uses the whole quota by the reset. 100% is on pace, 120% is 20% faster, 80% slower. Coloured like the main value, around 100%. In the first two working days of a period it rests on very little time, so it says *preliminary estimate* and is not coloured: one heavy hour can read as several hundred percent.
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

### Local insights (Claude Code)

When enabled on one Claude account, the app reads the Claude Code sessions on this computer (token counts and tool names only, never the content of your messages). It shows how much of your usage comes from very long contexts (over 150k) or very long sessions, and your most used tools. It also shows the output tokens produced for every 1% of Claude quota used. Tokens count on the day of each response, including subagents. The short sessions the app opens to read the quotas are not counted.

## Tray icon

<p align="center"><img src="screenshots/usage-tray-en.png" alt="Five tray badges with example values, each labelled: on pace in green, ahead in orange, behind in blue, not up to date in grey, and a critical alert in red" width="776"></p>

[On pace](#badge-colours) · [Ahead](#badge-colours) · [Behind](#badge-colours) · [Not up to date](#badge-colours) · [Critical alert](#critical-alert)

### Badge colours

The tray badge shows one account and limit window as a coloured number (on macOS, text beside the icon), on the same pace scale as the widget. The tooltip lists every account.

| Badge | Meaning |
|---|---|
| **On pace** | green: on pace, or no known period (where the widget's main value stays neutral) |
| **Ahead** | orange, then red: you are ahead of pace |
| **Behind** | blue, then violet: you are behind pace |
| **Not up to date** | grey: the last reading failed |

### Choosing the view

Choose **Off**, **Auto**, or an **account · window** in the tray menu or Settings → Appearance. Auto follows the critical window of the last account whose usage increased, stays there while idle, and starts with the highest utilization. It leaves the panel on the view you are reading. Clicking a panel account tab or window only changes the panel, in every mode; in Manual, choosing a view from the tray or Settings brings the panel to it. If a Manual account is disabled or its window disappears, its checked entry is disabled and Auto is shown temporarily; the preference returns when available. Closing the widget leaves the app in the tray; *Quit* is in its menu.

### Critical alert

With **Critical alerts** enabled (default), every other view that at the current pace runs out before its reset (the same as the over-use notification) is shown in turn with its usage, highest first, between normal badges every 2 seconds in red (`!95`, or `100`; macOS `!95%`), independently of window animations. Off also disables alerts.

## Settings

| Section | What you can set |
|---|---|
| **Accounts** | add, connect, disconnect (deletes the Copilot token or the GLM/Mistral key from the keyring), enable/disable; per account: name, work schedule (off on a new account, so every day counts; turn it on to pace on working days only; the table shows it under the account's name), renewal day when the provider does not report it; quota offers entered by hand (for a multiplier the provider announces but does not expose); Claude Code binary and local insights; Codex binary; Copilot domain, scope and authentication; GLM and Mistral API keys |
| **Appearance** | language, window style (light, dark, transparent), chart range (7 or 30 days), refresh interval, accent colour, what the tray icon shows and its critical alerts, always on top, window animations (on by default) |
| **Notifications** | pace notifications: **Off**, **Excess only** or **All** (default) |
| **Service** | the AIpermiler service, which reads your accounts in the background: install it (it then starts when you log in, for your user only, no administrator rights), start, stop, uninstall, start at login on or off. While it is not running, a notice at the top offers Install or Start, and accounts become editable as soon as it runs. The AppImage cannot install it (it runs from a temporary folder): at launch it starts the bundled core automatically when no service is running (#490), and stops it on quit; to have it at login install the `.deb` package or the core archive |
| **Updates** | installed version, check now, automatic check; **User guide** opens this page on GitHub, in the interface language |
| **Diagnostics** | automatic report of a provider format change; diagnostic report file |

### Window animations

Window animations make the red values glow and blink every 10 seconds when the displayed account has an at-risk or exhausted quota (in compact mode, the account name under the value), rolling digits when its main percentage changes, and an accent segment around the window during every refresh, whether started by the widget, timer, tray or Settings. Tip and local-insights sections open and close with a short fade and slide; the same effect accompanies compact/full view switches, with the arrow pointing up in compact mode and down in full mode. Turning animations off makes view changes immediate and keeps the red values glowing without blink and the consumption arrows still; only the refresh icon rotates. With your system's reduced-motion preference, nothing moves: refresh uses a dimmed icon with a “Refreshing…” tooltip. While they move, the consumption arrows use a little CPU all the time: turn animations off to avoid it. Effects stop while the window is hidden or minimized; the tray only alternates while a Critical alert exists.

## Notifications

They follow the pace, not a fixed percentage. Choose how many in Settings → Notifications: **Off**, **Excess only** (the first three below) or **All** (default).

- **Runs out before the reset**: when the projection reaches 115%, "at the current pace Claude · 7 days runs out on Thu 6 Nov, before the reset on Sat 8 Nov"; on the 5-hour window with the time ("runs out at 12:40, before the reset at 14:00"). Again at 125%, 135%… on a weekly or monthly limit at most once a day, on the 5-hour window at every step; when the projection drops under 115% it starts over. Not while the projection is preliminary.
- **Almost out**: once per limit and period, when it reaches 98%, the 5-hour window included: "the quota is almost over. Stop at a good point and, if needed, have a prompt prepared to carry on the session another way."
- **Today's pace**: when today's use goes over 1.5× today's budget, once a day per account. It warns you on the day things go wrong, while there is still time to adjust.
- **Going unused** (All only): once per period, when three quarters of a weekly or monthly limit's working days are gone and the projection is under 80%: "50% still available; at this pace about 21% will go unused by the reset". Never on the 5-hour window, which would warn every few hours, at night too.
