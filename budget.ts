// budget.ts — the few helpers the app still uses: local day keys, window utilization and the
// critical window (tray, notifications, legacy store migration, service snapshot mapping). All pacing is computed by the Go core
// (gocore/internal/pacing, docs/PACING.md): no pacing logic here (HYP#467).
//
// A QuotaWindow is { id, label, periodType, periodLength, unit: 'percentage'|'count', used, total, resetsAt }:
// unit 'percentage' has used already 0-100; unit 'count' has absolute used/total.

import { differenceInCalendarDays } from 'date-fns';
import type { QuotaWindow } from './types/index';

/**
 * Calendar-day key (YYYY-MM-DD) in LOCAL time — the key of history.dailyUsage and of
 * the per-day notification flags. Not `toISOString().slice(0, 10)`: that is the UTC
 * day, so a refresh between local midnight and the UTC offset landed on the previous
 * day.
 */
export function localDateKey(date: Date): string {
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${String(date.getFullYear())}-${month}-${day}`;
}

/**
 * Local midnight of a YYYY-MM-DD key. Not `new Date(key)`, which parses a date-only
 * string as UTC midnight: west of Greenwich that is the previous local day (wrong
 * weekday, wrong working unit).
 */
export function parseDateKey(key: string): Date {
  const [year = NaN, month = NaN, day = NaN] = key.split('-').map(Number);
  return new Date(year, month - 1, day);
}

/** Utilization normalized to a 0-100 percentage, or null when it cannot be computed (count without total). */
export function normalizedUtilization(win: QuotaWindow): number | null {
  if (win.unit === 'percentage') return win.used;
  if (typeof win.total === 'number' && win.total > 0) {
    return (win.used / win.total) * 100;
  }
  return null;
}

/**
 * Whether a window's period start can be derived, so that pacing (efficiency,
 * projection, today's budget, verdict) can be computed. A "billing-cycle" window with
 * an unknown periodLength (e.g. credits recognized only by the shape of the value in
 * services/claude.ts, both recurring and one-off: there is no way to tell them apart
 * without guessing an undocumented format) has no certain period start: no pacing
 * fabricated on a fictitious span, only daysUntilReset. Known monthly windows (Claude
 * spend limit, Copilot quotas) declare periodLength 1 and get full pacing.
 */
export function hasPacing(window: QuotaWindow): boolean {
  return window.periodType !== 'billing-cycle' || window.periodLength !== null;
}

/**
 * Picks the most critical quota window (highest normalized utilization). On equal
 * utilization a window with pacing wins: two windows reporting the same value (e.g. the same
 * budget read from two objects of the response) must not make the unpaced one the
 * default view, with every pacing metric empty.
 */
export function pickCriticalWindow(quotaWindows: QuotaWindow[]): QuotaWindow | null {
  const [first] = quotaWindows;
  if (!first) return null;
  const [top] = quotaWindows
    .map((w) => ({ window: w, utilization: normalizedUtilization(w) }))
    .filter((x): x is { window: QuotaWindow; utilization: number } => x.utilization !== null)
    .sort((a, b) => b.utilization - a.utilization || Number(hasPacing(b.window)) - Number(hasPacing(a.window)));
  return top ? top.window : first;
}

/** Calendar days left until the reset (>= 0). */
export function daysUntilReset(resetsAt: Date | string, now: Date = new Date()): number {
  return Math.max(0, differenceInCalendarDays(new Date(resetsAt), now));
}
