🌐 **English** | [Italiano](PACING.it.md)

# The pacing model

> The model behind every number the widget, chart, notifications and tips show: definitions, edge cases, invariants, state, and tables of examples. It is **independent of the code**: when the code and this document disagree, the document is the intent and the code is the bug (the disagreements found before the refactoring, #75, are listed in §9, each fixed or kept as intended). The example tables become the table-driven tests of the next issue.
>
> Status: **draft for review** (#74). Nothing in the code changes with this document.

---

## 0. Conventions

- **Quota percentage points** (`pp`): every quantity of quota is a percentage of the window's total, 0-100 (a window over its limit can exceed 100). A `count` window with a total is first normalized (`used / total × 100`); without a total it has no utilization and no pacing at all.
- **Units**: `pp` (quota), `pp/unit` (per working unit), `pp/h` (per hour), `h` (hours), `unit` (working units, §2).
- **Rounding**: a value is stored at full precision and rounded **only to be shown**, in snapshot, never to be used by another computation (invariant I-4). Tables show the rounded result; the formulas use the exact one.
- **Time**: all days are **local** calendar days (`YYYY-MM-DD` in local time), never UTC.
- **`now`** is always an argument: the model has no hidden clock.
- **Scenario S**, used by every table unless a row says otherwise: schedule Monday-Friday full days (Saturday and Sunday off), `hoursPerDay = 8`, billing cycle **[2026-10-01, 2026-11-01)**, `now` = **Tuesday 2026-10-20 10:00**, 3 hours of work observed today, no recent pace unless stated. In S: the period has **N = 22** working units (October 2026 has 22 weekdays), the even share is **s = 100 / 22 = 4.545 pp/unit** (0.568 pp/h over 8 h days), 13 units are over before today, today is a full day (1 unit) of which 0.375 is elapsed (3 h / 8 h), so elapsed **E = 13.375**, remaining **R = 8.625**, and **U = 9** counting today whole.

---

## 1. Window kinds

A provider exposes one or more **quota windows** of an account. The kind decides which quantities exist.

| Kind (`periodType`) | Example | Period | Reset | Day-based quantities (§3.2-3.8) | Hour-based quantities (§3.9-3.10) |
|---|---|---|---|---|---|
| **Rolling hours** (`rolling-hours`) | Claude/Codex 5-hour window | `periodLength` hours ending at `resetsAt` | `resetsAt` | **none** (a "day" spans several resets) | all |
| **Rolling days** (`rolling-days`) | Claude/Codex weekly window | `periodLength` days ending at `resetsAt` | `resetsAt` | all | target, instant pace |
| **Billing cycle** (`billing-cycle`, known length) | Copilot monthly quotas, Claude `spend`/`extra_usage` | `periodLength` months ending at the reset | window `resetsAt`, else provider `subscriptionRenewsAt`, else the manual day of month | all | target, instant pace |
| **Billing cycle of unknown length / one-off credits** (`periodLength = null`) | credits recognized only by value shape | **unknown start** | own `resetsAt` if any | none: only days to reset | instant pace only (no target, I-6) |

A window without a reset date and without a way to derive it has no forward-looking quantity at all (§5, E6).

**Period.** `[start, end)` where `end` is the reset and `start = end − periodLength` (hours, days or calendar months). **Rolling hours and rolling days keep their exact timestamps**; a rolling day is 24 hours. **Billing-cycle bounds are truncated to local days** for working-unit counting (§2), including the part of today already worked. Rolling windows require their own `resetsAt`: provider renewal and the manual day are billing-cycle fallbacks only.

---

## 2. Time: calendar and working

**D-2.1 Day unit** `u(d)` ∈ {1, 0.5, 0} — full, half, off day, from the account's schedule; **every day is 1 when the schedule is disabled**. Domain: a local calendar day.

**D-2.2 Working units between** `W(a, b) = Σ u(d)` for local days `d` in `[a, b)`; `0` when `b ≤ a`. For billing cycles this is the period total `N = W(start, end)`. For rolling days, use `Wᵣ(a, b) = Σ u(d) × duration([a, b) ∩ d) / duration(d)` over overlapping local days (`duration(d)` is 24 h, or 23 or 25 h on the days daylight saving time changes, so a day never counts more than `u(d)`, I-8), with `0` when `b ≤ a`; then `N = Wᵣ(start, end)`. With the schedule disabled `u(d) = 1`; with it enabled full, half and off days retain their weights, including partially overlapping first and last days.

**D-2.3 Today's elapsed units** `e` **for billing cycles and rolling days** (the part of today already worked), domain `[0, u(today)]`:
- schedule enabled: `0` while no activity was seen today; otherwise `min(u(today), max(2 h, worked) / hoursPerDay)` where *worked* = last increase − first activity of the day (§3.1); `0` on a day off without activity (a day off with activity weighs what was worked, D-2.8);
- schedule disabled: fraction of the calendar day elapsed (`10:00` → 0.4167), over that day's real length (23 or 25 hours on the days daylight saving time changes, so `e` never exceeds 1).

For billing cycles, D-2.4 to D-2.6 hold for `today` inside the period, `start ≤ today < end` (local days). For rolling days they hold for `start ≤ now < end` (exact instants). Outside it: **before the start** `E = 0`, `R = U = N`; **from the end on** `E = N`, `R = U = 0`.

**D-2.4 Elapsed units** `E = W(start, today) + e`.

**D-2.5 Remaining units** `R = (u(today) − e) + W(today + 1, end)`. Invariant: `E + R = N` (I-8). For rolling days, `E = Wᵣ(start, max(start, today)) + e` and `R = Wᵣ(max(start, today), end) − e` (#438), with `e` as in D-2.3: with the schedule enabled the activity span with the 2-hour floor, `0` while no activity was seen, capped at today's part of the window `Wᵣ(max(start, today), min(end, today + 1))`; with the schedule disabled the weighted overlap elapsed today, `Wᵣ(max(start, today), now)`.

**D-2.6 Units from today** `U = u(today) + W(today + 1, end)` — today counted whole (`R` with `e = 0`). Used wherever a fixed-for-the-day number is needed (today's budget, redistributed quota). For rolling days, `U = Wᵣ(max(start, today), end)`: only the part of today within the window counts, and `U` stays fixed during that day.

**D-2.7 Remaining working hours** `H = R × hoursPerDay`, also with the schedule disabled (every day is then a working day of `hoursPerDay` hours). Only where a window is read in hours (§3.9) `H = calendar hours to the reset`.

**D-2.8 Day off with activity** (#438): a day off on which the quota was used weighs what was worked, like a working day: `u(d) = min(1, max(2 h, worked) / hoursPerDay)`, with *worked* the day's activity span (D-3.3). A day off without activity stays 0. It applies to every day-based window, billing cycles and rolling days, to today and to past days of the period (on a rolling-days window the part of the day after the window start, D-2.2). Only days already seen weigh: future days off stay 0. Of a past day only the daily delta is kept, not its samples: it counts as activity when it rose above 0.05 pp (from 0 on a reset day, D-3.35) and its *worked* is taken as 0, so the 2 h floor applies. `N`, `E` and `R` grow together, so `E + R = N` (I-8) holds, and the even share, the ideal marker and the under-use threshold follow. With the schedule disabled every day is already 1.

| # | Input | Expected |
|---|---|---|
| T-1 | Mon-Fri, [Mon 10-05, Mon 10-12) | W = 5 |
| T-2 | same, Friday `half` | W = 4.5 |
| T-3 | same, schedule disabled | W = 7 |
| T-4 | b ≤ a | W = 0 |
| T-5 | S | N = 22, s = 4.545, E = 13.375, R = 8.625, U = 9 |
| T-6 | S, 0 h worked yet (no activity) | e = 0, E = 13, R = 9 |
| T-7 | S, activity but only 0.5 h worked | e = 2/8 = 0.25 (floor of 2 h) |
| T-8 | S, 12 h of activity span | e = 1 (capped at the day unit) |
| T-9 | S on Saturday 10-24 10:00 | e = 0, E = 17, R = 5, U = 5 |
| T-10 | S with the schedule disabled (N = 31) | e = 10/24 = 0.4167, E = 19.4167, R = 11.5833, H = 92.67 h |
| T-11 | `now` before the period start | E = 0, R = N |
| T-12 | `now` after the period end | E = N, R = 0 |
| T-13 | S, Friday 10-30 17:00, 7.9 h worked | e = 0.9875, R = 0.0125, H = 0.1 h |
| T-14 | S with `now` = Monday 11-02 09:00, no activity (cycle over, no fresh reset yet) | E = 22, R = 0, U = 0 |
| T-15 | HYP#78, rolling 7 days [Wed 2026-10-14 23:00, Wed 10-21 23:00), now Sat 10-17 18:38, schedule disabled | N = 7, E = 4058/1440 ≈ 2.82, R = 6022/1440 ≈ 4.18, U = 119/24, e = 1118/1440 |
| T-16 | same window, Mon-Fri full, now Fri 10-16 12:00, 4 h worked | N = 5, E = 37/24, R = 83/24, U = 95/24, e = 0.5 |
| T-17 | same window, Mon-Fri full, now Sat 10-17 18:38 (day off inside the window) | N = 5, E = 49/24, R = U = 71/24, e = 0 |
| T-18 | as T-16, Friday half, 0.5 h worked (floor of 2 h) | N = 4.5, E = 31/24, R = 77/24, U = 83/24, e = 0.25 |
| T-19 | rolling 7 days [Wed 10-14 00:00, Wed 10-21 00:00), now Sat 10-17 18:38, schedule disabled | N = 7, E = 5438/1440, R = 4642/1440, U = 4 |
| T-20 | rolling 7 days [Wed 10-14 01:00, Wed 10-21 01:00), now Sat 10-17 18:38, schedule disabled | N = 7, E = 5378/1440, R = 4702/1440, U = 97/24 |
| T-21 | GLM case (#438): rolling 7 days [Sun 2026-12-06 02:07, Sun 12-13 02:07), Mon-Fri × 8 h, Sunday used (2 h floor), now Mon 12-07 02:45, today used (2 h floor) | N = 5 + 0.25 × 1313/1440, E = 0.25 × 1313/1440 + 0.25, R = N − E, U = 5, e = 0.25; with x = 19.8 the pace is 217%, not 850% |
| T-22 | as T-21, 5 h worked on the Sunday | N = 5 + 0.625 × 1313/1440, E = 0.625 × 1313/1440 + 0.25, U = 5, e = 0.25 |
| T-23 | S, Sat 10-24 10:00, 3 h worked today (day off with activity) | N = 22.375, E = 17.375, R = 5, U = 5.375, e = 0.375, H = 40 h |
| T-24 | S, Mon 10-26 10:00, no activity today, activity on Sat 10-24 | N = 22.25, E = 17.25, R = U = 5, e = 0 |
| T-25 | as T-21 with the schedule disabled | N = 7, E = 1313/1440 + 165/1440, e = 165/1440: today stays the calendar fraction |

---

## 3. Quantities

### 3.1 Used, remaining, today's activity

- **D-3.1 Used** `x` (pp): the normalized utilization of the window now. Not clamped: 103 stays 103.
- **D-3.2 Remaining** `rem = max(0, 100 − x)` (pp).
- **D-3.3 Today's activity span**: the samples of the local day are compared with the previous one (the first with the day's baseline `x₀`, §7); a rise **above 0.05 pp** is activity, a drop is a reset, not activity. `start` = the sample before the first rise (or the first rise itself if it is the day's first sample); `end` = the last rise; `start` moves earlier to the day's first local Claude Code session when that is earlier. No rise → no span. Worked hours = `end − start`.

| # | Input | Expected |
|---|---|---|
| A-1 | baseline 57.00, samples 09:00 57.00, 10:00 57.03 | no span (rise 0.03 ≤ 0.05) |
| A-2 | baseline 57.00, samples 09:00 57.00, 10:00 58.00, 12:30 59.00 | start 09:00, end 12:30, worked 3.5 h |
| A-3 | baseline 57.00, first sample of the day 10:00 58.00 | start = end = 10:00, worked 0 h (floor of 2 h applies through D-2.3) |
| A-4 | baseline 57.00, samples 09:00 57.00, 10:00 3.00 (reset) | no span |
| A-5 | as A-2 and a Claude Code session started 08:15 | start 08:15, worked 4.25 h |
| A-6 | normalization: count 150/300; count without total; percentage 37.5 | 50; none; 37.5 |

### 3.2 Ideal pace

**D-3.4 Even share** `s = 100 / N` (pp/unit); the share of a day is `s × u(day)`. Domain: `N > 0`, otherwise undefined (no pacing). With offers: `s = 100 / N'`, `u'(day)` (§3.19, D-3.37, D-3.39).
**D-3.5 Ideal hourly pace** `s_h = s / hoursPerDay` for day-based windows; `100 / periodLength` for rolling hours (5 h → 20 pp/h). With offers: `100 /` weighted hours of the window (§3.19).
**D-3.29 Ideal used now** `x* = 100 × E / N` (pp) for day-based windows: where the used quota would be now at the even share (HYP#65); `100 × (1 − hoursLeft / periodLength)` for rolling hours. With offers: `x* = 100 × E' / N'`; rolling hours `100 ×` weighted hours gone `/` weighted hours of the window (§3.19). `0` at the period start (`E = 0`), `100` at the reset. Undefined (no marker, no ideal-based colour) when `N ≤ 0`, the period start is unknown, or the reset is missing or already past (I-6). It is the ideal of the main value's colour and the marker on its bar (§3.18).

| # | Input | Expected |
|---|---|---|
| IU-1 | S | x* = 100 × 13.375 / 22 = **60.80** |
| IU-2 | S on Thu 10-01 09:00, no activity (E = 0) | x* = 0 |
| IU-3 | S, Fri 10-30 17:00, 7.9 h worked (R = 0.0125) | x* = 100 × 21.9875 / 22 = 99.94 |
| IU-4 | 5-hour window, 2 h left | x* = 60 |
| IU-5 | 5-hour window, 5 h left (just reset) | x* = 0 |
| IU-6 | E9, unknown period start | — |
| IU-7 | E5, reset passed | — |

### 3.3 Efficiency index

**D-3.6** `idx = s / (x / E)` — ideal pace over the actual period-average pace; > 1 consuming less than planned, < 1 more. Cumulative since the period start, no blending. Null when `x < 0.1` (noise), `N ≤ 0` or `E ≤ 0`. Not for rolling hours. Not shown since HYP#67, which replaced it with D-3.30 (the service still sends it, for older apps). With offers: `N'`, `E'` in place of `N`, `E` (§3.19).

**D-3.30 Pace percent** `π = 100 × (x / E) / s = 100 × x / x* = 100 / idx` (%): the actual period-average pace as a share of the ideal one, in the same direction as everything else: 100 on the ideal, over 100 faster, under 100 slower (HYP#67). Null where `idx` is. With offers: `π = 100 × x / x*`, `x*` of D-3.29 (§3.19). Coloured on the pace scale with ideal 100 (§3.18), except while preliminary (§3.13), like the projection.

### 3.4 Recent pace and blended pace

**D-3.7 Recent pace** `p_r` (pp/unit): over the last 3 **completed** working days of the history (today excluded, days off without activity and reset days skipped): `Σ delta / Σ u`. With offers: `Σ work(d)/f0 / Σ u(d)`, the work in today's percentage points over the real units (§3.19, D-3.38). Null with fewer than 2 usable days. On a rolling-days window `u` of a day is only its part inside the window, `Wᵣ(max(start, d), d + 1)` (D-2.2): the day the window started weighs the hours left after the start, a day before the start weighs 0 and is skipped (HYP#78). Billing cycles keep whole days, as without a known start.

| # | Input | Expected |
|---|---|---|
| RP-1 | T-15 window [Wed 10-14 23:00, Wed 10-21 23:00), now Sat 10-17 18:38, schedule disabled; daily deltas 10-14 0, 10-15 12, 10-16 9 | u(10-14) = 1/24: `p_r` = 21 / (1/24 + 2) = 504/49 ≈ 10.29 (whole days gave 21 / 3 = 7) |
| RP-2 | same window; deltas 10-13 5, 10-14 0, 10-16 9 (no point on 10-15) | 10-13 is before the start, skipped: `p_r` = 9 / (1/24 + 1) = 216/25 = 8.64 (whole days gave 14 / 3 ≈ 4.67) |

**D-3.8 Blended pace** `p = (x / E + p_r) / 2` (just `x / E` when `p_r` is null; just `p_r` when `E = 0`; null when neither exists). With offers the period average is `X'/E` with the real `E` (§3.19, D-3.38): `p = (X'/E + p_r) / 2`. It is the one pace used by projection, autonomy and the verdict.

### 3.5 Projection at reset and autonomy

**D-3.9 Projection** `proj = x + p × R` (pp), **not capped at 100** (227% says how far over the pace leads). With offers: `proj = x + p × R'` (§3.19). No pace → `x`.
**D-3.10 Autonomy** `a = (100 − x) / p` working units, `0` when `x ≥ 100`, `∞` when `p ≤ 0` or unknown. With offers: the **real** working units until `x` reaches 100 at pace `p`, walking the weights forward from now, past the reset with the last weight (§3.19, D-3.39); then `a < R` keeps its meaning. Compared with the time left `R`.

### 3.6 Instant pace and trend, ceiling, target (the gauge)

**D-3.11 Instant pace** `v` (pp/h): from the last sample at or before `now − 1 h` (but not older than `now − 2 h`; otherwise the oldest sample inside the last hour) to the newest, `(x_new − x_old) / hours`. With offers each increment between two samples counts `× factor of the newer sample / f0` (§3.19, D-3.39). When `used` goes down inside that span (a reset), the pace starts again from the first sample after the last drop: the samples before it are not compared (until #361 the negative delta was clamped to 0, so the gauge read 0 for about an hour after every reset while consumption went on). Null with fewer than 2 samples in the span or less than 5 minutes between them.
**D-3.12 Ceiling** `C = rem / H` (pp/h) — the fastest pace that does not exhaust the quota before the reset, over the hours that can actually be worked (D-2.7; calendar hours for rolling hours, and when no working time is left). With offers: `C = rem / H'`, and for rolling hours `rem /` weighted hours left (§3.19). `0` when `rem = 0`.
**D-3.13 Target** `T = min(C, s_h)` — what the gauge compares `v` with. It is the ceiling when the user is behind (`C < s_h`: slow down) and the even hourly share otherwise: **the target never exceeds the ceiling and never rises because the reset is near** (I-1, I-2). Undefined (the gauge shows `v` without a target) when the period start is unknown (`s_h` unknown, I-6) or the reset is missing or already past.
**D-3.14 Gauge position** `g(v, T)`: `0` if `v ≤ 0`; `1` if `T ≤ 0`; else `0.5 + log₂(v / T) / 4` clamped to `[0.02, 1]` (target in the middle, ½× at a quarter, 2× at three quarters, ≥ 4× at the end).

| # | Input | Expected |
|---|---|---|
| G-1 | samples 10:00 40.0, 10:30 41.0, 11:00 42.5; now 11:00 | v = 2.5 pp/h (anchor 10:00) |
| G-2 | samples 10:50 40.0, 11:00 40.2; now 11:00 | v = 1.2 pp/h (no anchor, oldest in the hour) |
| G-3 | samples 10:56 40.0, 11:00 40.2 | v = null (< 5 min) |
| G-4 | samples 08:30 40.0 (2.5 h old), 10:50 41.0, 11:00 41.2 | anchor too old: v from 10:50 → 1.2 pp/h |
| G-5 | samples 10:00 40.0, 10:50 3.0 (reset), 11:00 3.5 | v = 3 pp/h (anchor 10:50, the first sample after the reset: 0.5 in 10 min; 40.0 is not compared) |
| G-14 | samples 10:00 40.0, 10:56 3.0 (reset), 11:00 3.5 | v = null (less than 5 minutes since the reset) |
| G-15 | samples 10:00 40.0, 11:00 3.0 (reset) | v = null (no second sample after the reset; 0 before #361) |
| G-16 | samples 17:56 97.0, 18:06 2.0 (reset), 18:56 15.0; now 18:56 | v = 15.6 pp/h (anchor 18:06; 97.0 would give 0 until 19:06: #361) |
| G-17 | samples 10:00 40.0, 10:20 3.0 (reset), 10:40 30.0, 10:45 1.0 (reset), 11:00 6.0 | v = 20 pp/h (anchor 10:45, after the last reset) |
| G-6 | S, x = 60 | rem = 40, H = 69 h, C = 0.580, s_h = 0.568, **T = 0.57** |
| G-7 | S, x = 40 (ahead) | C = 0.870, T = s_h = 0.57 (never above the even share) |
| G-8 | S, x = 80 (behind) | C = 0.290, T = 0.29 |
| G-9 | 5-hour window, 0 used, 5 h left | C = 20, s_h = 20, T = 20 |
| G-10 | 5-hour window, x = 67, 2 h left | C = 16.5, s_h = 20, T = 16.5 |
| G-11 | S, x = 100 | rem = 0, C = 0, T = 0; gauge: 0 if v = 0, 1 if v > 0 |
| G-12 | S, x = 66.9, Friday 10-30 17:00 (H = 0.1 h) | C = 331, **T = 0.57** (see §8, #72) |
| G-13 | g(5, 10) / g(10, 10) / g(20, 10) / g(40, 10) / g(0, 10) / g(0.1, 10) / g(5, 0) | 0.25 / 0.5 / 0.75 / 1 / 0 / 0.02 / 1 |

**D-3.28 Instant trend** (the gauge arrows, #132, approach on #302): `Δ = v(now) − v(now − 30 min)` (pp/h), both instant paces by D-3.11 from the samples as they were at that moment (samples after it are ignored), both in the same `f0` (§3.19). Each pace spans `h` hours, from its anchor to its newest sample; integer values make each pace uncertain by up to 1 point over its span, so the noise threshold is `θ = 2 × (1/h₁ + 1/h₂)` pp/h (about 4 pp/h with two full hours, one rule for every window). **Accelerating** when `Δ > θ`, **slowing down** when `Δ < −θ`, **steady** otherwise (no arrows), however fast or slow the consumption. **No trend** (null) when either pace is null (fewer than 2 samples or less than 5 minutes: the first 30 minutes after the app starts, or no sample for the last two hours), when the current read is not fresh (a failed refresh shows the last known values), or when a reset falls inside either span (`used` goes down between two of its samples; the span as anchored before D-3.11 restarts after the reset). No day-off rule: the trend is measured from consumption alone. On a slow window (rolling 7 days, monthly) one-point steps stay under `θ`: its hourly trend cannot be measured, and there are no arrows.

| # | Input (now 11:00) | Expected |
|---|---|---|
| TR-1 | samples 09:30 10, 10:00 16, 10:30 22, 11:00 28 | v₁ = 12, v₂ = 12, Δ = 0, θ = 4: **steady** (fast but steady) |
| TR-2 | samples 09:30 10, 10:00 10, 10:30 11, 11:00 20 | v₁ = 10, v₂ = 1, Δ = 9 > 4: **accelerating** |
| TR-3 | samples 09:30 0, 10:00 10, 10:30 20, 11:00 21 | v₁ = 11, v₂ = 20, Δ = −9 < −4: **slowing down** |
| TR-4 | slow window, samples 09:30 40, 10:00 40, 10:30 40, 11:00 41 | v₁ = 1, v₂ = 0, Δ = 1: **steady** (a one-point step is noise) |
| TR-5 | samples 09:30 10, 10:00 10, 10:30 10, 11:00 14 | Δ = 4 = θ: **steady** (the threshold itself is steady) |
| TR-6 | samples 10:20 0, 10:30 1, 11:00 10 (just started) | v₁ = 15 over 40 min, v₂ = 6 over 10 min, Δ = 9, θ = 2 × (1.5 + 6) = 15: **steady** |
| TR-7 | samples 10:35 5, 10:45 6, 11:00 8 (first 30 minutes) | v₂ null: **no trend** |
| TR-8 | as TR-2, but the read at 11:00 is not fresh (refresh failure) | **no trend** |
| TR-9 | samples 08:00 10, 09:00 12, none since (refreshes failing) | v₁ null: **no trend** |
| TR-10 | samples 09:30 50, 10:00 60, 10:30 70, 10:45 2 (reset), 11:00 12 | reset inside v₁'s span: **no trend** |
| TR-11 | samples 09:30 80, 09:45 1 (reset), 10:00 2, 10:30 5, 11:00 20 | reset inside v₂'s span only: **no trend** |
| TR-12 | as TR-2 on Saturday 10-24 (day off in S) | **accelerating** (no day-off rule) |

### 3.7 Today's budget

**D-3.15 Today's budget** `B = (100 − x₀) / U × u(today)` (pp) — what was left at the **start** of the day spread over the working units from today on, times today's unit. With offers: `B = (100 − x₀) / U' × u'(today)`, both means over the whole of today, so `B` stays fixed when a known offer ends during the day (§3.19, OF-3). **Fixed for the whole day**, unless the window resets during it (D-3.35). `x₀` is the day's baseline (§7). Undefined (null) without a baseline, on a day off, outside the period, or when `U = 0`. On a rolling-days window `u(today)` is only today's part inside the window, `Wᵣ(max(start, today), min(end, today + 1))` (D-2.2, #329), like `U`: on the first and the last, partial day `B` is the share of those hours, never more than what is left, and the chart shows the same budget for the day today and once it is past (D-3.23).
**D-3.16 Used today** `used_today = x − x₀`, never negative; if the value fell by more than **1 pp** below the baseline a reset happened in the day and `used_today = x` (the new count). After a reset recorded on the day (D-3.35) `x₀` is 0, so `used_today = x` also once the new count passes the old baseline. Both sides retain **full precision**: a live value needs no rounding before being compared with a stored one. Rounding happens only when the result is shown, in snapshot. A drop of up to 1 pp is noise (a provider falling back to an integer percent), not a reset.
**D-3.35 Reset day** (#509): the window reset during the day when, between two fresh reads of the same day, a new period started or the value fell by more than **1 pp**; a previous read of 0 has nothing to reset. It is recorded on the day's point (§7) and holds for the rest of the day and once the day is past. The baseline set in the morning belongs to the old window, so from then on `x₀ = 0` in `B`, `used_today` and the day's budget in the chart, and the day's delta is null (D-3.21). It is the one case in which `B` changes during the day. The activity span (D-3.3) still compares the day's first sample with the recorded baseline: that sample was read before the reset.
**D-3.17 Pace alert**: `used_today > 1.5 × B`, with `B > 0` — `B` of D-3.15, with offers the weighted one (§3.19).

| # | Input | Expected |
|---|---|---|
| B-1 | S, x₀ = 57, x = 60 | B = 4.78, used_today = 3 |
| B-2 | S, x₀ = 57.04, x = 57.0449 | used_today = 0.0049 (shown as 0.00; inputs and stored values stay exact) |
| B-3 | S, x₀ = 40.0, x = 39.6 | used_today = 0 (drop 0.4 ≤ 1: not a reset) |
| B-4 | S, x₀ = 40.0, x = 3.5 | used_today = 3.5 (reset) |
| B-5 | S, x₀ = 90, x = 103 | B = 1.11, used_today = 13, alert (13 > 1.67) |
| B-6 | S on Saturday | B = null |
| B-7 | S, no baseline | B = null |
| B-8 | B = 4.78 | alert above 7.17: used 7.2 → yes; 7.17 → no |
| B-9 | S, Friday 10-30 17:00, x₀ = 58, x = 60 | B = 42 (U = 1), used_today = 2 |
| B-10 | rolling `[Wed 10-14 23:00, Wed 10-21 23:00)`, schedule disabled, now Wed 10-21 10:00 (last, partial day), x₀ = 80, x = 100.5 | U = 23/24, u(today) = 23/24, B = 20 (not 20.87), used_today = 20.5, chart over |
| B-11 | same window, now Wed 10-14 23:30 (first day, 1 h inside), x₀ = 0, x = 2 | U = 7, u(today) = 1/24, B = 0.60, used_today = 2, alert (2 > 0.89) |
| B-12 | rolling `[Wed 10-14 22:00, Wed 10-21 22:00)`, schedule disabled, read at 21:00 with x = 9 (x₀ = 6), now Wed 10-14 23:00, x = 1 | reset day: x₀ = 0, B = 100 / 7 × 2/24 = 1.19 (not 1.12), used_today = 1 |
| B-13 | as B-12 with x = 5 / x = 8 | used_today = 5 / 8 (not 0 / 2) |
| B-14 | rolling `[Wed 10-14 01:00, Wed 10-21 01:00)`, read at 00:05 with x = 97 (x₀ = 97), now 10:00, x = 1 | reset day: B = 100 / 7 × 23/24 = 13.69 (not 0.41), no alert |
| B-15 | rolling `[Wed 10-14 22:00, Wed 10-21 22:00)`, Tue 10-20: x₀ = 97, 10:00 x = 97, 12:00 x = 1, now 13:00 x = 6, same period (the provider gave the quota back early) | reset day: U = 1 + 22/24, B = 52.17 (not 1.57), used_today = 6 |
| B-16 | as B-15 with 40.0 then 39.6 | not a reset day: x₀ = 40, B = 31.30, used_today = 0 |
| B-17 | OF-13: a 2x offer in force, B = 48/15 = 3.20, used_today = 5 | pace alert (5 > 1.5 × 3.20 = 4.80); without the offer B = 48/9 = 5.33, no alert |

### 3.8 Redistributed quota

**D-3.18 Redistributed quota** `q = rem / U` (pp/unit): what is left **now** over the working units from today on (today whole). With offers: `q = rem / U'` over the weighted units (§3.19, D-3.39), while the `U` sent next to it stays the **real** one — a number of working units the app draws as such, not a weighted quantity. Next to them the even share `s = 100 / N'` (D-3.4). It follows today's consumption while the day runs (B does not). Null when `U = 0` or `N = 0`. It is the primary pacing signal: it needs no history.
**D-3.19 Ratio** `ρ = q / s`.

| # | Input | Expected |
|---|---|---|
| Q-1 | S, x = 60 | q = 4.444, s = 4.545, U = 9, ρ = 0.978 |
| Q-2 | S, x = 40 | q = 6.667, ρ = 1.467 |
| Q-3 | S, x = 80 | q = 2.222, ρ = 0.489 |
| Q-4 | S on Saturday 10-24, x = 70 | U = 5, q = 6.0, ρ = 1.32 |
| Q-5 | S, x = 100 | q = 0, ρ = 0 |
| Q-6 | start of window, S on 10-01 09:00, x = 0 | U = 22, q = s = 4.545, ρ = 1 |

### 3.9 Hourly outlook (rolling-hours windows)

**D-3.20** `hoursLeft = max(0, resetsAt − now)`; `projectedAtReset = x + v × hoursLeft` (no measured pace counts as 0); with offers `x + v ×` (integral of `w` over the hours left) (§3.19); `autonomyHours = 0` when `x ≥ 100`, `(100 − x) / v` when `v > 0` — with offers the real hours until 100, walking the weights — otherwise null. Null without a reset moment. **Reset passed** (`resetsAt ≤ now`, stale data, E5): `hoursLeft = 0`, `projectedAtReset = x`, `autonomyHours` null whatever `x` and `v`, and the window has no forward-looking verdict (§3.10 step 2 does not apply). With offers also `x* = 100 ×` weighted hours gone `/` weighted hours of the window, `s_h = 100 /` weighted hours of the window, `C = rem /` weighted hours left (§3.19).

| # | Input | Expected |
|---|---|---|
| H-1 | x = 67, 2 h left, v = 10 | projected 87, autonomy 3.3 h |
| H-2 | x = 67, 2 h left, v = 20 | projected 107, autonomy 1.65 h |
| H-3 | x = 67, 2 h left, v = null | projected 67, autonomy null |
| H-4 | x = 100, 2 h left | projected ≥ 100, autonomy 0 |
| H-5 | reset passed: resetsAt 09:00, now 10:00, x = 80, v = 10 | hoursLeft 0, projected 80, autonomy null, verdict no pacing |

### 3.10 Verdict

Evaluated in this order; the first that applies wins. `p` is the blended pace, `preliminary` is `E < 2`.

1. `x ≥ 100` → **exhausted**.
2. Rolling hours with the reset still ahead (`resetsAt > now`): `projectedAtReset > 100` → **at risk** (with autonomy hours), else **on track**. With the reset passed it falls through to 5 (E5).
3. With a redistribution (`q`, `s > 0`):
   a. `p` known, not preliminary, and `p > 1.5 × q` → **at risk** (pace).
   b. `ρ < 0.5` → **at risk**; `ρ < 0.95` → **behind**; `ρ ≤ 1.05` → **on track**; otherwise **ahead**.
4. No redistribution but a pace: `a < R` → **at risk** (autonomy); `proj > 100` → **at risk** (projection); otherwise **on track**.
5. Nothing known → **no pacing**.

The widget opens on an exhausted or at-risk window first, then the most used, then the one with pacing.

| # | Input | Expected |
|---|---|---|
| V-1 | S, x = 100 | exhausted |
| V-2 | S, x = 60 (ρ 0.978), p = 4.743 | on track |
| V-3 | S, x = 65 (ρ 0.856), p = 4.86 | behind |
| V-4 | S, x = 80 (ρ 0.489) | at risk |
| V-5 | S, x = 40 (ρ 1.467) | ahead |
| V-6 | S, x = 60 (ρ 0.978), p = 7.0 (> 1.5 × 4.444 = 6.667) | at risk (pace) |
| V-7 | as V-6 but preliminary | on track |
| V-8 | ρ exactly 0.95 / 1.05 / 0.5 | on track / on track / behind |
| V-9 | rolling hours, projected 87 / 107 | on track / at risk (1.65 h) |
| V-10 | no redistribution, a = 8.4 < R = 8.625 | at risk (autonomy) |
| V-11 | unknown period, nothing computable | no pacing |
| V-12 | pick: 5-hour at 67 % on track, weekly at 55 % at risk | weekly first |

### 3.11 Rating (consistency)

**D-3.21 Daily delta** of a completed day: `x_end − x₀` of that day (pp), null on a reset day (D-3.35) or when negative (reset in between, not attributable); the day's baseline when recorded, otherwise the previous day's last value. **Ideal share of the day** `s × u(day)` (with offers `s × u'(day)`, §3.19).
**D-3.22 Rating (consistency)**: over the last 7 or 30 completed days with an ideal share > 0 and a delta: per day the deviation from the share `e = min(1, |delta − share| / share)` (so a day without use and a day at twice the share both give 1: the rating is **symmetric**, it no longer rewards saving, HYP#67), `avg = mean(e)`, stars `5` if `avg ≤ 0.10`, `4` if `≤ 0.25`, `3` if `≤ 0.50`, `2` if `≤ 0.75`, else `1`. Days off are excluded. With offers the share of a day is `s × u'(day)`, also for a rated day before the period (an offer that ended with the previous one, §3.19). **No rating** (null) when there is no usable day, **no consumption at all** on the rated days, or the window is rolling hours or without pacing. Today is never rated.

| # | Input | Expected |
|---|---|---|
| R-1 | share 4.55; deltas 2.0, 4.55, 9.1 | deviations 0.56, 0, 1; avg 0.52 → **2 stars** (4 before HYP#67, which rewarded the saving) |
| R-2 | deltas 0, 0 | no rating (nothing consumed) |
| R-3 | deltas 0, 1.0 (share 4.55) | deviations 1, 0.78 → avg 0.89, 1 star |
| R-4 | a reset day (delta null) among two days on the share | the reset day is ignored: avg 0, 5 stars |
| R-5 | avg 0.10 / 0.25 / 0.50 / 0.75 / 0.76 | 5 / 4 / 3 / 2 / 1 stars |
| R-6 | a Saturday with use 3.0 | excluded (share 0) |
| R-10 | share 10; deltas 9, 11, 10, 12, 8 | deviations 0.1, 0.1, 0, 0.2, 0.2; avg 0.12 → **4 stars** |
| R-11 | share 4.55; deltas 0 and 13.65 (three times the share) | both deviations capped at 1: as far from the ideal under as over |

### 3.12 Chart, peak/average, streak

**D-3.23 Chart slots**: the last 7 or 30 days ending today and 2 or 5 days to come. Per slot: `delta` (past and today), `fullShare = s` (inside the period only), `dayUnit`, and the **moving budget**. `dayUnit` is always the **real** working unit of the day, a fraction of a working day (1 / 0.5 / 0) the app draws as such; with offers `fullShare = s ×` mean weight of the day's part inside the window, so `fullShare × dayUnit = s × u'(day)` and the app needs no change (§3.19, D-3.39):
- past day with a baseline `x₀(d)`: `(100 − x₀(d)) / W(d, end) × u(d)`, with `x₀(d) = 0` on a reset day (D-3.35);
- today: `B`;
- future day: `q × u(d)`;
- outside the period or without pacing: none.
With offers the budgets use the weighted units of that day (`W'(d, end)` in the divisor, `u'(d) = u(d) ×` mean weight of the day) and the upcoming ones `q × u'(d)` (§3.19, D-3.39); the bars and the deltas stay percentage points as consumed.
`overBudget = delta > limit` where `limit` is the moving budget, or `s × u(d)` when there is none; strict inequality.
On a rolling-days window (#329) a day is inside the period when it overlaps `[start, end)`, so the last, partial day counts too, and `u(d)` is only its part inside the window, `Wᵣ(max(start, d), min(end, d + 1))` (D-2.2); a past day's budget divides by `Wᵣ(max(start, d), end)`. Billing cycles keep whole local days.
**D-3.24 Peak / average**: over completed days (before today) with a delta, days off included.
**D-3.25 Streak**: counting back from the most recent completed day; a day off without use is skipped; a day `overBudget`, or without any limit, ends it. Null without a limit to compare with or without any consumption.

| # | Input | Expected |
|---|---|---|
| C-1 | S, Thu 10-15, x₀ = 52 | budget = 48 / 12 × 1 = 4.0 |
| C-2 | delta 4.2 / 4.0 against 4.0 | over / not over |
| C-3 | S, x = 60, Wed 10-21 slot | q × 1 = 4.44 |
| C-4 | S, Sat 10-24 slot | 0 |
| C-5 | slot before 10-01 | no budget, no share, never over |
| C-6 | completed days (recent first): Mon 2.0 under, Sun 0, Sat 0, Fri 3.5 under, Thu 5.0 over | peak 5.0, avg 2.1, streak 2 |
| C-7 | all deltas 0 | peak 0, avg 0, streak null |
| C-8 | one completed day only | peak/average hidden (needs 2 days) |

Rolling-days rows (#329): window `[Wed 10-14 23:00, Wed 10-21 23:00)`, schedule disabled, `N = 1/24 + 6 + 23/24 = 7`, `s = 14.29`.

| # | Input | Expected |
|---|---|---|
| C-14 | now Wed 10-21, Thu 10-15 with x₀ = 0 | budget = 100 / (6 + 23/24) × 1 = 14.37, not 100 / 6 = 16.67 |
| C-15 | now Wed 10-21 (last, partial day), B = 20, delta 30 | budget 20, over |
| C-16 | now Wed 10-21, Wed 10-14 (first day, 1 h inside) with x₀ = 0, delta 2 | u = 1/24, budget = 100 / 7 × 1/24 = 0.60, over |
| C-17 | now Mon 10-19, q = 10 | Wed 10-21 ahead: q × 23/24 = 9.58; Thu 10-22: no budget, no share |
| C-18 | window of B-12, now Thu 10-15, Wed 10-14 a reset day with x₀ = 6 that ended at 8 | budget 1.19, the same as on the day; delta null, never over |

### 3.13 Projection summary and "preliminary"

Projection and autonomy rest on `E` working units; below **2** they are flagged *preliminary* and the warning colour and the pace override of the verdict are off.

| # | Input | Expected |
|---|---|---|
| P-1 | S, x = 60, p_r = 5.0 | x/E = 4.486, p = 4.743, proj = **100.9**, a = **8.4**, working days to reset 8.6 |
| P-2 | S, x = 60, no p_r | p = 4.486, proj = 98.7, a = 8.9 |
| P-3 | S on 10-01 09:00, x = 0 | E = 0, p null, proj = 0, a = ∞ (hidden), preliminary |
| P-4 | S, x = 100 | a = 0 |
| P-5 | S, x = 0.05 | efficiency index null (< 0.1) |
| P-6 | S, x = 60 | efficiency index = 4.545 / 4.486 = **1.01**; pace percent π = 100 × 60 / 60.80 = **98.7** |
| P-7 | S, x = 103 | p = 7.70, proj = 169.4 (uncapped); verdict exhausted wins |

### 3.14 Tips

A tip is **data** (`{ key, params }`); the candidates are those whose condition holds, one is picked at random among them, none → no tip. **An exhausted quota (`x ≥ 100`) has no candidates at all** (I-3, D3): the conditions below apply only when `x < 100`. A tip is shown only when it adds an action or a cause that no other number states.

| Key | Condition | Params |
|---|---|---|
| `autonomy` | not preliminary, `x < 100`, `0 < a < R` (finite), and the displayed reduction is **between 1 % and 99 %** | `a`, `R`, `reduction = (1 − a / R) × 100` |
| `unused` | not preliminary, `x < 100`, a projection (§3.5, not rolling hours) under **95** | `unused = 100 − proj` (HYP#67: replaces the `rating` tip, which praised saving next to a red projection) |
| `nearReset` / `nearResetToday` | days to reset ≤ 2 (< 1 → *today*, matching the text "less than a day"; the TypeScript code uses calendar days = 0) and `x ≥ 70` | days, `x` |
| `cause` | consumption cause is clear (§3.15) | percentages, days |

| # | Input | Expected |
|---|---|---|
| TP-1 | a = 8.4, R = 8.6 | `autonomy`, reduction 2 % |
| TP-2 | a = 0 (x = 100) | no `autonomy` tip (§8, #73) |
| TP-3 | a = 0.04, R = 8.6 (reduction 99.5 → 100) | no `autonomy` tip |
| TP-4 | a = 8.58, R = 8.6 (reduction 0.23 → 0) | no `autonomy` tip |
| TP-5 | proj 94 | `unused`, 6 % |
| TP-10 | proj 95 | no `unused` tip |
| TP-11 | preliminary, proj 50 | no `unused` tip |
| TP-12 | proj 109.8, 5 stars (the case of HYP#67) | no `unused` tip, no praise of the rating |
| TP-6 | x = 72, 2 days / 0 days to reset | `nearReset` / `nearResetToday` |
| TP-7 | x = 69, 1 day to reset | no tip |
| TP-8 | preliminary | no `autonomy` tip |
| TP-9 | x = 100, 1 day to reset, stars 5, clear cause | no tip (exhausted) |

### 3.15 Local insights (Claude, opt-in)

**D-3.26 Yield**: over days present both in the quota history and in the local sessions, with a positive delta and output tokens: `Σ output tokens / Σ delta` (tokens per pp), with offers `Σ work(d)/f0` in place of `Σ delta` (§3.19). Needs ≥ 3 days and ≥ 1 pp in total. Trend: yield of the second half over the first half, in %.
**D-3.27 Consumption cause**: ≥ 5 compared days; days above the median delta vs the others (with offers: above the median work); stated only when the share of tokens produced above 150k context is ≥ 1.5× and ≥ 20 points higher on the heavy days.

| # | Input | Expected |
|---|---|---|
| Y-1 | tokens/delta: 30k/3, 45k/3, 60k/3 | 15 000 tokens/pp; trend +100 % |
| Y-2 | 2 days only | null |
| Y-3 | total delta 0.8 pp | null |
| Y-4 | deltas 1..5, high-context share 60 % (days 4-5) vs 20 % (days 1-3) | cause (60, 20, 5 days) |
| Y-5 | same, 30 % vs 20 % | null (gap 10 < 20) |
| Y-6 | 4 days | null |

### 3.16 Period end and renewal

The period end is, in order: the window's `resetsAt`, the provider's `subscriptionRenewsAt`, the manual day of month (`resolveRenewalDate`: the next occurrence strictly after `now`). Only `dayOfMonth` is supported. A day beyond the length of a month (29-31) means the last day of that month, never the following month.

| # | Input | Expected |
|---|---|---|
| N-1 | day 15, now 10-20 | 2026-11-15 |
| N-2 | day 20, now 10-20 10:00 | 2026-11-20 (the day is already started, strictly after) |
| N-3 | window reset 10-27 and provider renewal 11-01 | end 10-27 |
| N-4 | no window reset, provider renewal 11-01 | end 11-01 |
| N-5 | none of them, manual day 15 | end 2026-11-15 |
| N-6 | day 31, now 10-20 | 2026-10-31 |
| N-7 | day 31, now 10-31 | 2026-11-30 (shorter month: its last day) |
| N-8 | day 30, now 01-31 | 2026-02-28 (the January occurrence has passed; February is clamped) |
| N-9 | day 29, now 2028-02-10 | 2028-02-29 (leap year) |

### 3.17 Notifications

Pace-based notifications (HYP#68, epic HYP#63) replace the fixed threshold notification (`x ≥ 80`): they warn when the pace leads past the quota before the reset, and when a good part of it would go unused. The thresholds are fixed constants, not settings.

**D-3.31 Over-use**: `Π` is the projection of a day-based window (D-3.9, with offers `x + p × R'` of D-3.39), **not preliminary** (§3.13), or the projection at reset of a rolling-hours window (D-3.20) with its reset still ahead. Defined when `x < 100` and `Π ≥ 115`; its **step** is `k = ⌊(Π − 115) / 10⌋` (0 from 115, 1 from 125, 2 from 135…). Without it (under 115, exhausted, preliminary, no reset ahead) there is no over-use.
**D-3.32 Run-out moment** of an over-use: on a rolling-hours window `now + autonomyHours` (D-3.20); on a day-based window the **local day** on which the working units from now, counted day by day (what is left of today, then each day's unit, D-2.2), first reach the autonomy `a` (D-3.10). `Π > 100` gives `a < R`, so that day comes before the reset.
**D-3.33 Under-use**: a day-based window, not preliminary, with `E / N ≥ 0.75` (three quarters of the **real** working units of the period gone, D-2.2) and `Π < 80` (`Π` of D-3.39 with offers): `unused = 100 − Π`, `left = 100 − x`. Never on a rolling-hours window: without a working-hours filter it would fire every few hours, at night too.
**D-3.34 Almost out**: any window with `98 ≤ x < 100`, rolling hours included, preliminary or not: the last warning before the quota ends, with time to stop at a good point. At 100 it would say nothing new.

| # | Input | Expected |
|---|---|---|
| OU-1 | day-based, x = 60, Π = 114.99 | no over-use |
| OU-2 | day-based, x = 60, Π = 115 | step **0** |
| OU-3 | day-based, x = 60, Π = 124.99 | step 0 |
| OU-4 | day-based, x = 60, Π = 125 | step **1** |
| OU-5 | day-based, x = 60, Π = 137 | step 2 |
| OU-6 | day-based, x = 30, Π = 130, preliminary | no over-use |
| OU-7 | day-based, x = 100, Π = 140 | no over-use (exhausted) |
| OU-8 | rolling hours, x = 60, v = 20 pp/h, 3 h to the reset | projectedAtReset = 120, step 0, runs out in **2 h** |
| OU-9 | rolling hours, reset passed | no over-use |
| OU-10 | OF-1: a 2x offer ends before the reset, proj 115.87 | over-use step 0 appears because of the offer (without it proj 91.31) |
| RO-1 | Mon–Fri 1, Sat–Sun 0; Tuesday, 0.5 of today left; a = 1.2 | runs out **Wednesday** (0.5 + 1 = 1.5 ≥ 1.2) |
| RO-2 | as RO-1, a = 0.3 | runs out **today** |
| RO-3 | Mon–Fri 1; Friday, 0.4 left; a = 0.9 | runs out **Monday** (the weekend counts 0) |
| RO-4 | as RO-1, a = 0.5 | runs out **today** (reaching `a` exactly counts) |
| UU-1 | day-based, E/N = 0.74, Π = 60 | no under-use |
| UU-2 | day-based, E/N = 0.75, x = 50, Π = 79 | under-use: unused **21**, left **50** |
| UU-3 | day-based, E/N = 0.80, Π = 80 | no under-use |
| UU-4 | day-based, E/N = 0.90, Π = 60, preliminary | no under-use |
| UU-5 | rolling hours, 80 % of the window gone, projectedAtReset 40 | no under-use |
| UU-6 | OF-12: a 2x offer started mid-window, proj 78.81 at E/N = 0.88 | under-use: unused **21.19**, left **27** (without the offer proj 80.57, none) |
| AO-1 | x = 97.99 | not almost out |
| AO-2 | x = 98 | almost out |
| AO-3 | rolling hours, x = 99.5 | almost out |
| AO-4 | x = 100 | not almost out (exhausted) |

**Level** (Settings, saved by the core): **Off** (none), **Excess only** (over-use, almost out and today's pace), **All** (default: also under-use). A store without the level, as the threshold left it, reads **All**.

| Notification | Condition | Frequency |
|---|---|---|
| Over-use | a window has an over-use (D-3.31): "at the current pace {account} · {window} runs out on {run-out}, before the reset on {reset}" | a step higher than the last one notified for the same window and period; on a day-based window at most once a day, on a rolling-hours window every step; under 115 the window starts over |
| Under-use | a window has an under-use (D-3.33), level All: "{account} · {window}: {left}% still available, at this pace about {unused}% will go unused" | once per window and period |
| Almost out | a window is almost out (D-3.34), level Excess only or All: "{account} · {window} is at {used}%: the quota is almost over. Stop at a good point and, if needed, have a prompt prepared to carry on the session another way." | once per window and period |
| Today's pace | any paced window has `used_today > 1.5 × B`, `B > 0` (D-3.17) | once per day per account |

| # | Sequence (one window, one period) | Notified |
|---|---|---|
| NF-1 | day 1: step 0 | step 0 |
| NF-2 | day 1: step 0, later step 0 again | step 0 once |
| NF-3 | day 1: step 0, later step 1 | step 0 only (once a day); day 2 step 1: yes |
| NF-4 | day 1: step 1 notified; day 2: under 115; day 3: step 0 | day 1 step 1, day 3 step 0 (starts over) |
| NF-5 | rolling hours: step 0 at 10:00, step 1 at 10:30, step 1 at 11:00 | 10:00, 10:30 |
| NF-6 | rolling hours: step 0 notified, then a new window (another reset), step 0 | both |
| NF-7 | under-use on day 22, again on day 23 | day 22 only |
| NF-8 | level Excess only: under-use | none |
| NF-9 | level Off: over-use, under-use, today's pace | none |
| NF-10 | almost out at 98, again at 99 | at 98 only |
| NF-11 | almost out, then a new period (another reset), almost out | both |

### 3.18 Colours

**Pace scale** (HYP#65, epic HYP#63): the main value and the projection are coloured by their distance from the ideal, `d = value − ideal` (pp), in both directions: white (the neutral text colour) at `d = 0`, then gradually orange and red over the ideal, full red at `d ≥ 5`; blue and violet under it, full violet at `d ≤ −5` (for example `d = 2.5` is half way to red, `d = −2.5` half way to violet, `d = 7` full red). The ideal is `x*` (D-3.29) for the main value, 100 for the projection (D-3.9; no colour while preliminary) and for the projection at reset of a rolling-hours window (D-3.20). Without an ideal the value is not coloured. A subtle marker on the main bar shows `x*`, with its value in the tooltip. Colour is never the only signal: values and texts stay.

Today's used/budget: orange from 80 % of the budget (a fixed constant since HYP#68, no longer the notification threshold), red above 100 % of it. Chart bar: red when `overBudget`. All from the same quantities as above, never from separately rounded copies.

### 3.19 Quota offers: timeline, weights and work (#358, #546)

An **offer** multiplies the quota: with factor 2 the same work moves the percentage half as fast. `f(t)` is the factor in force for the window at `t` (`usage.FactorAt`: a provider offer wins over a manual one on the same window, then the largest in force; 1 when none), `f0 = f(now)`. The **offer the snapshot reports for a window** (`pacing.windows[].offer`, #548) is the one in force now, chosen once by `usage.OfferAt`: a provider offer over a manual one on the same window, then the largest factor, on a tie the one that ends last (no end last of all); `null` when none — the widget shows its mark.

**D-3.36 Timeline and weight.** The timeline `f(t)` is a step function: before the first change `f = 1`. The **past** (`t ≤ now`) is the recorded step function of the window's history (`history.State.factorChanges`, D-3.40); the **future** (`t > now`) is always recomputed from the offers in hand (provider + manual) at the moment of the snapshot — also on a stale read — never from the recorded entries. `f0 = f(now)` comes from the offers in hand, and the timeline **holds it from now on**: when the recorded past says another factor at `now` (a stale read, or a manual offer added between two reads), an entry `{now, f0}` is added, so the instants after `now` weigh `f0 / f0 = 1` (OF-15). The **weight** of an instant is `w(t) = f0 / f(t)`: one unit of steady work at `t` moves the percentage `w(t)` times what it moves now. With no offer, or one factor over the whole window, `w = 1` everywhere and every quantity below is bit-identical to the unweighted one (I-13, I-14): the code takes the plain path (the weight is nil when `f` is `f0` on the whole window span — a change at the span's start or end, or a change to `f0` itself, does not count), the same numbers.

**D-3.37 Weighted units.** `N'`, `E'`, `R'`, `U'`, `u'(day)` are `N`, `E`, `R`, `U`, `u(day)` with each part of a day multiplied by the mean weight over the calendar part of the day it stands for, clipped to the window: a whole day, its mean over the day; for today `e'` uses the mean over [day start, now] and **the rest of today** `R'`'s part uses the mean over [now, end of today's part inside the window] — `R' = (u(today) − e) ×` that mean `+ the weighted days after`, and `N' = E' + R'` (I-15); `U'` and `u'(today)` use the mean over the whole of today (so today's budget stays fixed when a known offer ends during the day, OF-3). Day lengths are the real ones (23/25 h on the days daylight saving time changes). `H' = R' × hoursPerDay`. Rolling hours: the same integral over hours. The **real** `N`, `E`, `R`, `U` stay what they are: what is shown as working units, what decides preliminary (`E < 2`) and the three quarters of the under-use (D-3.33). Invariants: `E' + R' = N'` and `0 ≤ R' ≤ N'` (I-15).

**D-3.38 Work in the period.** `work(d)` is `DailyPoint.Work`, or the day's delta when it is absent (#545). `X' = x + Σ` over the period's daily points of `(work(d)/f0 − rawDelta(d))` `+ P × (f(period start)/f0 − 1)`, where `rawDelta(d) = used − baseline` of the point (on a reset day, what the point says since the reset), `P = max(0, x − Σ rawDelta)` is the part of `x` no daily point accounts for (a fresh install mid-window) and `f(period start)` is the timeline's factor at the period's start. The points are walked **by day**, and both sums restart at a point whose baseline is 0 — a reset inside the window (D-3.35, B-15: the provider gives the quota back early, same period) or the first day of a rolling-days window: the points before it belong to the old window and `x` holds only what was consumed since the reset (OF-16). Never below 0. Without offers every term is 0 and `X' = x`.

**D-3.39 Formulas with the weighted units** (in place of the real ones wherever §3 says so):
- `s = 100/N'`; `x* = 100 E'/N'`; `π = 100 x/x*`; `idx` accordingly; `s_h` from `s` (D-3.4, D-3.5, D-3.29, D-3.30).
- `p_r = Σ work(d)/f0 / Σ u(d)` over the same days as D-3.7, with real units. Blend: `p = (X'/E + p_r)/2` with the real `E` (D-3.8).
- `proj = x + p × R'` (D-3.9). `a` = the **real** working units until `x` reaches 100 at pace `p`, walking the weights forward from now **only inside the window** — for a billing cycle the day of the reset does not count, W truncates to midnight like RunOutDay — and past the reset in the closed form `a =` real units so far `+ (target − weighted so far) /` last weight, with the last weight just **before** the reset (`f0 / f(reset⁻)`, not `f(reset)`): finite even when the schedule has no working day left, and an offer ending exactly at the reset equals no offer (I-14, OF-17) (D-3.10). Then `a < R` keeps its meaning, and the run-out day, the verdict and the tip keep using `a` and `R` as they are (D-3.32, §3.10, §3.14).
- `B = (100 − x₀)/U' × u'(today)` (D-3.15); `q = rem/U'` (D-3.18); `C = rem/H'` (D-3.12); `T = min(C, s_h)` (D-3.13).
- chart: `dayUnit` stays the real `u(d)`; `fullShare = s ×` mean weight of the day's part inside the window, so `fullShare × dayUnit = s × u'(day)`; a past day's budget uses `W'(d, end)` and `u'(d)`, upcoming budgets `q × u'(d)`; rating share `s × u'(day)` (D-3.22, D-3.23). The `U` sent in the redistribution stays the real one. Bars and deltas stay percentage points as consumed; streak and over-budget follow from the same budgets.
- token yield and consumption cause (§3.15) compare days with each other: `work(d)/f0` in place of the delta.
- instant pace `v`: each increment between two samples counts `× factor of the newer sample / f0` (D-3.11); the trend uses the same `f0` for both paces (D-3.28); reset detection inside the span stays on the raw values.
- rolling hours: `projectedAtReset = x + v × (integral of w over the hours left)`; `autonomyHours` = real hours until 100, walking the weights inside the window and past the reset at the last weight just before it, in the closed form (never +Inf, OF-17); `x* = 100 ×` weighted hours gone `/` weighted hours of the window; `s_h = 100 /` weighted hours of the window; `C = rem /` weighted hours left (D-3.20).
- used today, remaining, almost out: unchanged (D-3.2, D-3.16, D-3.34).

**D-3.40 The recorded factor timeline** (`history.State.factorChanges`, `{at, factor}`, omitted when empty, so a store without offers stays byte-identical). `history.Record` writes it on every fresh read: keep the entries at or before the read, add one at the read if the factor differs from the value the timeline has there — **replacing only an entry at the same instant**, so an unannounced end of an offer does not erase its start (OF-14) — then the **future** changes known now from the offers (so an offer whose end was known ends at its exact moment even if the app was closed then, OF-9). A leading entry with factor 1 is dropped: it says what "before the first entry" already says, so a window whose offers are all older than the retention goes back to no field at all (OF-14). If the window has no daily point yet, the first entry is dated at the period's start when that is known (OF-8). Pruned by the daily retention, always keeping the last entry before the cutoff.

Edge cases with offers (scenario S unless stated; "no offer" is the same input without the offer):

| # | Input | Expected |
|---|---|---|
| OF-1 | 2x offer from the period start until **Fri 2026-10-23 00:00** (before the reset); now Tue 10-20 10:00, e = 0.375; 13 past working days with delta 4 pp each (work 8), x₀ = 52, x = 56 | N' = 28, E' = 13.375, R' = 14.625, U' = 15, H' = 117; s = 25/7 = 3.571, x* = 47.77; X' = 56, p_r = 4, p = 438/107 = 4.093; **proj = 115.87** (over-use step 0, runs out Fri 10-29), no offer 91.31; a = 6.69 < R = 8.625 (no offer 10.75); B = 48/15 = 3.20 (no offer 5.33); q = 44/15 = 2.933, ρ = 0.821 → behind; C = 44/117 = 0.376, T = 0.376; v = 3 (samples 09:00 53, 10:00 56 at factor 2) |
| OF-2 | 2x offer from **Thu 2026-10-15 00:00**, no end; now 10-20 10:00; the 10 working days before 10-15 with delta 6 pp (factor 1, no work), the days 10-15/16/19 with delta 3 pp (work 6); x₀ = 69, x = 72 | N' = 32, E' = 23.375, R' = U' − e' = 8.625, U' = 9; s = 3.125, x* = 73.05; X' = 72 − 56/2 = 44, p_r = 3, p = 3.065; proj = 72 + p × 8.625 = **98.44** (no over-use), no offer 108.15 (also under 115); B = 31/9 = 3.44 (as no offer, U' = U here); q = 28/9, ρ = 0.996 → on track; a = 11.16 > R, no run-out |
| OF-3 | 2x offer until **today 10-20 14:00**; x₀ = 60 | at 10:00 (f0 = 2, e = 0.375): u'(today) = (14×1 + 10×2)/24 = 17/12, U' = 209/12, E' = 107/8, R' = (1 − 0.375) × mean([10:00, 24:00)) + 16 = 239/14 (mean = (4×1 + 10×2)/14 = 12/7), N' = E' + R' = 1705/56, B = 40 × 17/209 = 3.25; at 15:00 (f0 = 1, e = 1): u'(today) = 17/24, U' = 209/24, E' = 13/2 + 8/15 = 211/30, R' = 8, N' = 451/30, **B = the same 3.25** — the budget does not move when the offer ends during the day; the chart's `dayUnit` stays 1 and `fullShare = s × u'(today)` |
| OF-4 | rolling 7 days [Wed 10-14 23:00, Wed 10-21 23:00), schedule disabled, 2x offer until **Fri 10-16 00:00** (before the reset), now Sat 10-17 18:38; points: 10-14 delta 0 (u = 1/24), 10-15 delta 6 work 12, 10-16 delta 4 (no work), today delta 20; x₀ = 10, x = 30 | N' = 155.5/24 = 6.479 (N = 7), E' = 3308/1440 = 2.297 (E = 2.818), R' = 6022/1440 = 4.182 = R, U' = 119/24, e' = 1118/1440; s = 4800/311 = 15.43, x* = 35.46; X' = 30 + 6 = 36, p_r = 384/49 = 7.84, p = 10.31; proj = 30 + p × 4.182 = **73.10**, no offer 62.50; B = 90 × 24/119 = 18.15 (as no offer) |
| OF-5 | rolling 5 hours [10-20 08:00, 13:00), 2x offer until **11:00** (inside the window), now 10:00, samples 09:00 40, 10:00 42 | weighted hours of the window = 3×1 + 2×2 = 7, gone = 2, left = 5; x* = 200/7 = 28.57, s_h = 100/7 = 14.29; v = (42−40)×2/2 = 2; projectedAtReset = 42 + 2×5 = 52 (no offer 48); autonomyHours = 15 h walking the weights (no offer 29 h); C = 58/5 = 11.6, T = 11.6; on track |
| OF-6 | two windows: `monthly` with the OF-1 offer, `weekly` [Wed 10-14 23:00, Wed 10-21 23:00) without | each window reads its own factor: `monthly` as OF-1 (N' = 28 …), `weekly` identical to a build without offers (N = 7, E = 4058/1440 …) |
| OF-7 | 2x offer over the **whole** window [2026-09-30, 2026-11-02); history work = 2 × delta | w = 1 everywhere: N' = N, E' = E, R' = R, U' = U, X' = x, p_r, proj, B, q, C, T and the verdict **all equal** to the no-offer build with the same percentages (I-14) |
| OF-8 | first read 10-20 10:00 factor 2, no daily point yet, period start 10-01, offer ends 10-23 | `factorChanges` = [{10-01, 2}, {10-23, 1}]: the first entry dated at the period's start; a later read on 10-23 with factor 1 adds nothing (the timeline already has 1 there) |
| OF-9 | app closed when the offer ended: entries {start, 2}, {10-23 14:00, 1} recorded before 14:00; next read 10-23 18:00 factor 1 | the end stays at its exact moment **14:00** (no entry at 18:00); the snapshot at 18:00 reads f(12:00) = 2, f(15:00) = 1 |
| OF-10 | stale read (`fresh` false) with the offers of the last good read ending 10-23 | the future is recomputed from the offers in hand also on the stale read: R' counts w = 2 from 10-23; the past comes from the recorded entries only |
| OF-11 | OF-1 | over-use **appears** because of the offer: step 0 at proj 115.87; without it proj 91.31, none (OU-10) |
| OF-12 | now Wed 2026-10-28 10:00 (E = 19.375, E/N = 0.88), 2x offer from 10-20 00:00 still in force; the 13 daily points before 10-20 sum to 52 at factor 1, those from 10-20 sum to 12 at factor 2; x₀ = 64, x = 73, p_r = 2 | X' = 73 − 26 = 47, p = 2.213, proj = **78.81** → under-use (unused 21.19, left 27); without the offer proj = 80.57, none (UU-6) |
| OF-13 | as OF-1 but x = 57 (used_today = 5) | B = 48/15 = 3.20 with the offer → pace alert (5 > 4.80); without it B = 48/9 = 5.33, no alert (B-17) |
| OF-14 | reads 10-06 f2, 10-15 f1 (the offer ended unannounced), 10-18 f3, 10-22 f1, daily points from 10-05 | `factorChanges` keeps all four: [{10-06,2},{10-15,1},{10-18,3},{10-22,1}] — an entry is replaced only at the same instant; if every kept entry is older than the retention and the leading one has factor 1, the field goes back to absent |
| OF-15 | stale read with a **manual** 2x offer until 10-23, nothing recorded; now 10-20 10:00, e = 0.375 | the timeline holds {now, 2}: the hours after now weigh 1, not 2. Billing (13 past days delta 4, x₀ = 52, x = 56): E' = 26.75, R' = 14.625, N' = 331/8, q = 528/185, B = 816/185, X' = 28, p = 219/107, proj = 73559/856 = 85.93. Rolling hours [08:00, 13:00) with the manual offer until 11:00, samples 09:00 40 / 10:00 42 at factor 1: v = 1, weighted hours left = 5, projectedAtReset = 47, x* = 400/9, autonomyHours = 29.5 |
| OF-16 | B-15: the provider resets the quota early inside the same period — reset day 10-12 (baseline 0), offer 2x from 10-12; now 10-20 10:00, x₀ = 20, x = 23; the points may come in any order | X' restarts at the reset point: X' = 23 (the old window's points are dropped), p = 505/214, proj = 74221/1712 = 43.35; on a rolling-days window with the offer ended before now (f0 = 1 ≠ the offer's 2): X' = 34, proj = 103.40. Fresh install: only today's point, recorded timeline {10-01, 2}, {10-15, 1}, f0 = 1, x₀ = 52, x = 56: P = 52, X' = 56 + 52 × (2/1 − 1) = 108, p = 864/107, proj = 13444/107 = 125.64 → over-use step 1 (without the term 75.35, none) |
| OF-17 | an offer covering the whole window and **ending exactly at the reset** | every field equals the no-offer build on all three window kinds (I-14) — the change at the reset does not count as inside the window. A schedule with every day off and use on a day off: the autonomy past the reset is the closed form, finite, and the JSON encodes. A billing reset at 15:00 (window built directly): the day of the reset does not count, as at midnight |

Property (I-16): with constant work per working unit, the projection from any moment of the period equals the real final percentage of the window (small tolerance) — with a random schedule and a random offer on day starts, recording only the reads up to now; and with the schedule disabled (work uniform in time), offers at any minute and now at any minute, on a billing cycle and on a rolling 7-day window with two offers in the period: exact.

---

## 4. Refresh cadence (context for the state)

A refresh reads the provider, records, computes, stores the result in memory for the renderer. After a fresh fetch where a window rose, the next one comes after 5 minutes, otherwise after the configured interval; failures back off per account. Only **freshly fetched** values are samples. See CLAUDE.md, *Auto-refresh*.

---

## 5. Edge cases

Each row says what the quantities are. "—" = undefined, the indicator is hidden (never shown as 0). Scenario S unless stated.

| # | Edge case | Input | Expected |
|---|---|---|---|
| E1 | **Start of window** | S on Thu 10-01 09:00, x = 0, x₀ = 0 | E = 0, R = 22, idx —, proj 0, a hidden, B = 4.55 (used 0), q = s = 4.55, verdict on track, preliminary, T = 0.57, v — |
| E2 | **Last minutes before the reset** | S, Fri 10-30 17:00, 7.9 h worked, x = 60, x₀ = 58 | R = 0.0125, proj 60.0, a = 14.7 > R (no tip), q = 40 (ρ 8.8, ahead), B = 42, **T = 0.57** (ceiling 400 ignored) |
| E3 | **Quota exhausted** | S, x = 100, x₀ = 90 | verdict exhausted, a = 0, rem 0, q = 0, T = 0, B = 1.11 used 10 (pace alert), no `autonomy` tip, no `rating`-based push to consume |
| E3b | **Over the limit** | S, x = 103 | as E3; shown value 103, never clamped; remaining 0 |
| E4 | **No usage yet today** | S, x = x₀ = 60, no activity | e = 0, E = 13, R = 9, used_today 0, B = 4.44, v = 0 or —, gauge position 0, today not rated |
| E5 | **Reset passed** (stale last response, `resetsAt` < `now`) | 5-hour window, resetsAt 09:00, now 10:00, x = 80 stale | no forward-looking values: hoursLeft 0, projected = 80, autonomy —, T —, verdict from x only (exhausted if ≥ 100, else no pacing); shown as stale until a fresh fetch |
| E6 | **Missing reset date** | rolling window without `resetsAt` | no pacing, no target, only x |
| E6b | billing cycle without window reset | provider renewal 11-01 used; none → manual day | see N-3..N-5 |
| E7 | **Schedule disabled** | S, disabled | see T-10; idx = 1.04 for x = 60; T from H = 92.67 h: C = 0.43, s_h = 100/(31×8) = 0.40, T = 0.40 |
| E8 | **Non-working day** | S, Sat 10-24 10:00, x = x₀ = 70 | e = 0, B —, q = 6.0 (U = 5), slot limit 0, no `rating` entry (share 0), streak skips the day only if unused; with use today the day weighs the 2 h floor (D-2.8, slot unit 0.25) and is `overBudget` only above that share |
| E9 | **Unknown period start** | billing cycle `periodLength = null`, resetsAt 10-27, x = 72 | days to reset 7; idx, proj, a, B, q, T, rating **—**; verdict no pacing; v shown without target; tip `nearReset` only within 2 days |
| E10 | **Half day** | S, Friday `half`, 10:00, 4 h worked | e = min(0.5, 4/8) = 0.5; R drops accordingly |
| E11 | **First day of history** | no history point | baseline: 0 if the period started today, else the current value (consumption before the first refresh is unknown) |
| E12 | **Reset during the day** | S, x₀ = 60, now 3.5 | reset day (D-3.35): x₀ = 0, used_today = 3.5, B = 100 / 9 = 11.11 (not 4.44); the day's delta is null (not attributable), also if the new count ends the day above 60 |
| E13 | **Day without a refresh** | app closed all of Tue, last stored value Mon 60, Wed first refresh 64 | Wed's baseline = Mon's last value (60), so Wed's delta is 4 and includes Tue's use; Tue has no point and no bar |
| E14 | **Count window without total** | used 12, total null | utilization —, no pacing (days and working days to the reset and the chart stay), never picked as critical over one with a value |

---

## 6. Invariants

- **I-1** The target never exceeds the ceiling: `T ≤ C`.
- **I-2** The target never grows because the reset is near: `T ≤ s_h`, and `T` is independent of how few hours are left (only `C` is).
- **I-3** A tip never asks for a reduction of 100 % or more, or of less than 1 %; nothing is advised on an exhausted quota.
- **I-4** A shown value is never derived from another rounded value. Stored values retain full precision; live and stored values are compared without rounding. Rounding happens only at the last step when a value is shown, in snapshot.
- **I-5** A value that does not exist is hidden, not shown as 0 (no history → no rating, not five stars; no usage → no pace).
- **I-6** Nothing forward-looking is fabricated for an unknown period start or a missing/past reset.
- **I-7** Today is never judged as a completed day (rating, peak, streak); today's budget is fixed during the day.
- **I-8** `E + R = N`; `0 ≤ e ≤ u(today)`; `U ≥ R`.
- **I-9** The streak, the colour of a chart bar and the budget it is compared with are the same flag.
- **I-10** Projection is never capped; remaining is never negative; utilization is never clamped for display.
- **I-11** Calendar days are local.
- **I-12** One writer per piece of state (§7).
- **I-13** With no offer (or no factor change inside the window) every quantity is bit-identical to the unweighted model: the code takes the plain path, `w = 1` everywhere, `X' = x`, and no history field appears.
- **I-14** An offer of one factor over the whole window — including one ending exactly at the reset — changes nothing: `N' = N`, `E' = E`, `R' = R`, `U' = U`, `X' = x`, and the verdict, the projection, the budgets and the paces are the same as no offer with the same percentages (history `work = factor × delta`), on billing cycles, rolling days and rolling hours alike (OF-17).
- **I-15** `E' + R' = N'` and `0 ≤ R' ≤ N'`; the weighted units add up like the real ones (I-8), over random change points during today too.
- **I-16** With constant work per working unit, the projection from any moment of the period equals the real final percentage of the window (property test, small tolerance).

---

## 7. State

What is persisted, who writes it, when, at what precision. Everything else in this document is **computed on every refresh from this state and the live response**, and never stored.

| State | Content | Single writer | When | Precision | Read by |
|---|---|---|---|---|---|
| `history.dailyUsage` | per account and window and local day: `used` (last value of the day), `dayStartUsed` (baseline), `reset` (the window reset during the day, D-3.35; absent when not), `work` (what the window would have consumed that day without offers, #545; absent when no offer was in force that day) | the refresh (`recordDailyUsage`) | the day's point on every **fresh** refresh; `dayStartUsed` set once when the point is created; `reset` set by the refresh that sees it, then never cleared; `work` accumulated read by read, restarted by a reset like `used`, never negative on a noise drop | full precision (exact) | deltas, chart, rating, recent pace (`work/f0`, D-3.7), today's budget; `X'` (D-3.38) |
| `history.factorChanges` | per account and window: the recorded step function of the offer factor in force, `{at, factor}`, omitted when empty (#546, D-3.40): entries at or before the last read are the past, the ones after it the changes known from that read's offers | the refresh, through `history.Record` | every fresh read: entries at or before the read kept, one added at the read if the factor differs from the timeline's value there — replacing only an entry at the same instant, and dropping a leading entry with factor 1 — then the future changes known now from the offers; pruned by the daily retention, always keeping the last entry before the cutoff; the first entry of a window without daily points is dated at the period's start when known | exact timestamps | the past of the timeline f(t) (D-3.36); the future is always recomputed from the offers in hand |
| `dayStartUsed` rule | previous day's last value if inside the period and not dropped by more than 1 pp; 0 if the period started after it or a reset happened; with no history 0 when the period started today, else the current value | `updateDailyPoint` (pure) through the same writer | at creation of the day's point | full precision (exact) | B, used_today, activity span |
| `history.recentSamples` | timestamped `used` per account and window, with the optional `factor` (the offer factor in force at that read, #545; absent when 1) | the refresh (`recordRecentSample`) | only a **freshly fetched** value | full precision (exact) | instant pace and trend (`× factor / f0`, D-3.11/D-3.28), activity span |
| `history.lastGood` | last successful raw response per account, offers of that read included (#545) | the fetch path | on a successful fetch | exact | shown as stale when a fetch fails |
| `meta.notifiedToday` | `<account>:pace:<day>` flags | the notification step | when a notification fires | — | the same step; only today's flags are kept |
| `meta.paceNotices` | per account, window and reset: the last over-use step notified and its day, whether the under-use and the almost-out warning were notified (HYP#68) | the notification step | when an over-use or under-use notification fires; a window under 115 loses its step | — | the same step; an entry is dropped once its reset has passed |
| Account settings | schedule, manual renewal day, host, …, the manual `offers` (#545: factor, windows, start, end; a provider offer wins over a manual one on the same window) | Settings, through the service (`PUT /api/v1/settings`, #337) | on user save | — | the factor in force at each read and after now (the timeline of D-3.36/D-3.40) |
| Local insights cache | tokens per day, first session of the day | the Go core (`aipermiler-core insights claude`) | at most every few minutes | — | yield, cause, activity span |

Retention: daily points `retentionDays`; samples the whole current day and at least 4 hours.

Rules: a computation **reads** state and never writes it; the snapshot sent to the renderer is not persisted; the renderer reads values and never recomputes them (it only formats).

---

## 8. Regression cases (the issues that led here)

| Issue | What went wrong | Case | Expected |
|---|---|---|---|
| #64 | today's budget/usage compared values at different precisions; a provider's integer fallback read as a reset | B-2, B-3, B-4 | used_today 0.0049 (shown as 0.00); 0; 3.5 |
| #64 | the rating tip stated a ratio different from the tooltip | R-1 + TP | the tip's `avgRatio` is the rating's `avgRatio` (1.26) |
| #72 | the gauge target reached 331 %/h near the reset (remaining quota over a handful of working hours) | **G-12**, E2 | T = 0.57 (the even share), not 331; C = 331 is the ceiling only |
| #73 | the advice asked for "a pace 100 % lower" on an exhausted quota | **TP-2**, TP-3, E3 | no tip |
| HYP#78 | a rolling 7-day window was shifted to midnight: the first hour counted as a whole day and the last 23 hours were dropped | **T-15**: Wed 14/10 23:00 → Wed 21/10 23:00 local; now Sat 17/10 18:38, schedule disabled | elapsed **2.82** days, remaining **4.18**, replacing 3.78 / 3.22; full precision 4058/1440 and 6022/1440 |
| #67 | efficiency index read backwards, stars rewarding saving, a rating tip next to a red projection | R-1…R-11, P-6, TP-5, TP-12 | pace percent (D-3.30), symmetric consistency (D-3.22), `unused` tip |
| HYP#68 | the fixed 80 % notification warned late or never (31 % of the week after one 18 % day, the 5-hour window exhausted unnoticed) and never said a quota would go unused | OU-1…OU-9, RO-1…RO-4, UU-1…UU-5, AO-1…AO-4, NF-1…NF-11 | over-use from projection 115 in steps of 10, with the run-out moment; a last warning at 98 %; under-use once per period |
| #361 | after a 5-hour window reset the instant pace read 0 for about an hour while consumption went on (anchor before the reset, negative delta clamped to 0) | **G-5**, G-14…G-17 | the pace restarts from the first sample after the reset; null until it has a second sample 5 minutes away |

---

## 9. Known deviations of the TypeScript code (input of #75)

Found while writing the model, when the pacing was still `budget.ts`; they were the input of the refactoring into the Go core (#75, done). The TypeScript pacing and its parity script were removed afterwards (HYP#467): the items below describe the code of that time. Each item says whether it was fixed or kept as intended; `cmd/pacingcheck` fails on an item that says neither.

1. **Target = ceiling** (`sustainableHourlyRate` returns `C`): G-7 gives 0.87 instead of 0.57, G-12 gives 331 instead of 0.57. Only the calendar fallback prevents the zero-hours case. — fixed (#275): the Go `pace.Target` is `min(C, s_h)`, composed by the snapshot (#322; G-12 and E2 end to end).
2. **Target for an unknown period start** is the calendar ceiling (one-off credits); the model has none (I-6). — fixed (#322): without a period start the snapshot has no target (E9, I-6).
3. **`autonomy` tip** has no bounds on the reduction: TP-2 shows 100 %, TP-4 0 %. It is computed from the *rounded* autonomy and working days (TP-1: 8.4 / 8.6), not the exact ones (I-4). Fixed in the Go `advice` package (HYP#165): the bounds are checked on the displayed reduction, the parameters stay exact. The app shows the Go value since #341; `budget.ts` stays only for the parity script. — fixed (#165)
4. **Verdict ratio** is computed from `perUnit` and `idealPerUnit` already rounded to 0.01 (I-4): `ρ` at the 0.95/1.05/0.5 edges can flip. The verdict compares `proj > 100` on the value rounded to 0.1. — fixed (#164): the Go verdict reads the exact `q`, `s` and projection, and the snapshot passes them unrounded (#322, I-4).
5. **Daily point written on every refresh, also stale** (the lone `fresh` flag is applied to samples only): the model has one rule, fresh only (I-12). — fixed (#162): `history.Record` ignores observations that are not fresh, and the snapshot passes the response's freshness (#322; E5, I-12).
6. **Reset passed**: `sustainableHourlyRate` answers `0` instead of "undefined"; the gauge then reads as "always over". — fixed (#275): `pace.Ceiling` is undefined with the reset passed, so the snapshot has no target then (#322; E5, I-6).
7. **Rolling window without `resetsAt`** falls back to the manual renewal rule as period end; meaningless for a rolling window (E6). — fixed (#161): `quotaperiod.ResolvePeriod` gives rolling windows only their own reset.
8. **Rolling-days bounds truncated to local days** (`startOfDay`): HYP#78 counts 3.78 elapsed / 3.22 remaining instead of 2.82 / 4.18. Confirmed model (§1-2): keep exact rolling timestamps and weight each local day's overlap by its scheduled unit, divided by that day's length (D-2.2); billing cycles keep whole local days. Implemented in the Go `quotaperiod` package (HYP#161); The app shows the Go value since #341; `budget.ts` stays only for the parity script. — fixed (#161)
9. ~~**`resolveRenewalDate` with day 29-31** overflowed into the following month~~ — fixed (#111, N-6..N-9).
10. **`budget.ts` mixes** day-based pacing, hour-based gauge, history bookkeeping, chart, insights and tips in one file; the model suggests the split used by this document (§2 time, §3.2-3.8 pacing, §3.6/3.9 hourly, §3.11-3.12 history, §3.14-3.15 advice). — fixed (#75): the Go packages `quotaperiod`, `history`, `pace`, `outlook` and `advice`, composed by `snapshot` (#322), and `insights` (#324).
11. **Schedule disabled on a daylight saving day**: `todayElapsedUnits` divides the time since midnight by 24 hours, so on a 25-hour day `e` passes 1 in the last hour and `E + R` no longer equals `N` (I-8); on a 23-hour day the day never reaches 1. Found by the snapshot's invariant sweep (#322). — fixed (#322): the Go `quotaperiod` divides by that day's real length, for today's calendar fraction (D-2.3) and for the overlap of rolling days (D-2.2); The app shows the Go value since #341; `budget.ts` stays only for the parity script.
12. **Peak and average with one completed day**: `deltaStats` shows them from a single day, C-8 hides them (one day says nothing more than its own value). Found by the parity comparison (#325). — fixed (#165): the Go `advice.Summarize` follows C-8; The app shows the Go value since #341; `budget.ts` stays only for the parity script.
13. **Rating from rounded values**: `efficiencyRating` takes the daily deltas and shares rounded to 0.01 (`dailyDeltas`), then averages their ratios (I-4): `avgRatio` differs in the second decimal and a star can flip at an edge. Found by the parity comparison (#325). — fixed (#165): the Go `advice.Rate` works on exact values; The app shows the Go value since #341; `budget.ts` stays only for the parity script.
14. **Recent pace over whole local days on rolling windows**: `recentPacePerUnit` gives the day a rolling window started a whole unit and also counts days before its start, so one hour of the first day with no use pulls the recent pace down (HYP#78: RP-1 gives 7 instead of 10.29, RP-2 4.67 instead of 8.64). Implemented in the Go `pace` package (D-3.7); The app shows the Go value since #341; `budget.ts` stays only for the parity script. The other side, intended: right after a rolling reset the previous window's days no longer damp the pace, so until two days inside the window are complete projection and autonomy rest on the period average alone (the verdict and tips are preliminary meanwhile, E < 2). — fixed (#78)
15. **Instant pace after a reset**: `instantaneousRate` clamps the negative delta to 0, so the pace reads 0 for about an hour after every reset of a 5-hour window (G-5 gives 0 instead of 3). Implemented in the Go `pace` package (D-3.11); The app shows the Go value since #341; `budget.ts` stays only for the parity script. — fixed (#361)
16. **Pace percent, consistency, `unused` tip** (HYP#67): `budget.ts` keeps the efficiency index, the old rating that rewarded saving and the `rating` tip; the parity scenarios list their rating difference. The app shows the Go values; `budget.ts` stays only for the parity script. — intended (#67)
17. **Usage on a day off and today in rolling-days windows** (#438): `budget.ts` gives a day off unit 0 whatever was used on it, so a weekend session divides by almost no elapsed time (GLM, 2026-12-07: pace 850%), and counts today in rolling-days windows as the calendar fraction. — fixed (#443, #444): the Go `quotaperiod` weighs a day off with activity (D-2.8) and counts today in rolling days as D-2.3; `budget.ts` stays only for the parity script, whose scenarios list the resulting differences as intended.
18. **Chart of rolling-days windows on whole local days** (#329): the chart (`budget.ts`, and the Go port of #328 on purpose) took the period as whole local days, so the last, partial day of a rolling window had no budget and was never over, past days divided by whole days (14.37 shown as 16.67) and the first day, with one hour inside, got a whole unit; today's budget `B` also took today's whole unit, so on the last, partial day it exceeded what was left. — fixed (#329): the Go `advice.Chart` weighs each day's overlap with the window (D-3.23, C-14..C-17) and `B` takes today's part inside it (D-3.15, B-10, B-11); `budget.ts` stays only for the parity script, whose scenarios list the resulting differences as intended.
19. **A day without midnight** (#363): where daylight saving time starts at midnight (America/Santiago, 2026-09-06) the day has no 00:00, and the Go core took 23:00 of the day before as its start: the units of a rolling-days window never ended, a billing cycle counted that day twice, and its daily point carried the date of the day before. — fixed (#363): a local day starts at its first existing instant (`quotaperiod.DayStart`), 01:00 there, and lasts 23 hours.

---

## 10. Decisions to confirm in review

- **D1** `T = min(C, s_h)` (the even hourly share caps the target). Alternative: `T = C` with a floor on the hours left. The cap is the only rule that satisfies I-2 for any `H`.
- **D2** No target when the period start is unknown (one-off credits lose the target they have today).
- **D3** An exhausted quota shows no tip at all, and the projection stays uncapped.
- **D4** Daily points are written from fresh data only.
- **D5** Reset passed: forward-looking values hidden until a fresh fetch.
- **D6** Rating thresholds and the 3× cap, the ±5 % band, 0.5×, 1.5× pace ratio and the 2-unit preliminary limit stay as they are (tuning is #28, after real use).
