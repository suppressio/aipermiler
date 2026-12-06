// main/paceNotices.ts — which pace notifications to show (docs/PACING.md §3.17,
// HYP#68): the core's snapshot says whether a window has an over-use or an
// under-use; this module decides, with the state of what was already notified,
// which of them become a notification now. Pure, tested in paceNotices.test.ts.

import type { NotificationLevel, PaceNoticeEntry, PaceOveruse, PaceUnderuse } from '../types/index';

/** One window as the notification step reads it. */
export interface NoticeWindow {
  accountId: string;
  windowId: string;
  /** Rolling hours: every step, no once-a-day limit. */
  rollingHours: boolean;
  /** The window's reset (ISO): a new value is a new period. */
  resetsAt: string;
  overuse: PaceOveruse | null;
  underuse: PaceUnderuse | null;
  /** 98 ≤ used < 100 (D-3.34), with the usage it says. */
  almostOut: boolean;
  used: number;
}

/** What was notified for one window and period (store meta.paceNotices): the last over-use step and its day, the under-use. */
export type PaceNoticeState = PaceNoticeEntry;

export type PaceNotice =
  | { kind: 'overuse'; window: NoticeWindow; overuse: PaceOveruse }
  | { kind: 'underuse'; window: NoticeWindow; underuse: PaceUnderuse }
  | { kind: 'almostOut'; window: NoticeWindow; used: number };

function keyOf(w: NoticeWindow): string {
  return `${w.accountId}|${w.windowId}|${w.resetsAt}`;
}

function resetOfKey(key: string): number {
  return Date.parse(key.slice(key.lastIndexOf('|') + 1));
}

/**
 * The notifications to show now and the state to keep. `today` is the local day key.
 * An over-use is notified when its step is higher than the last one notified for the
 * window and period: on a day-based window at most once a day, on a rolling-hours one
 * every step; a window without over-use starts over. Almost out (Excess only and All)
 * and an under-use (All only), once per window and period. Entries whose reset has passed are dropped.
 */
export function paceNotices(
  windows: NoticeWindow[],
  previous: Record<string, PaceNoticeState>,
  level: NotificationLevel,
  today: string,
  now: Date,
): { notices: PaceNotice[]; state: Record<string, PaceNoticeState> } {
  const state: Record<string, PaceNoticeState> = {};
  for (const [key, entry] of Object.entries(previous)) {
    if (resetOfKey(key) > now.getTime()) state[key] = { ...entry };
  }
  const notices: PaceNotice[] = [];
  for (const w of windows) {
    if (w.resetsAt === '' || !(Date.parse(w.resetsAt) > now.getTime())) continue;
    const key = keyOf(w);
    const entry: PaceNoticeState = state[key] ?? {};
    if (w.overuse === null) {
      delete entry.step;
      delete entry.day;
    } else if (level !== 'off' && w.overuse.step > (entry.step ?? -1) && (w.rollingHours || entry.day !== today)) {
      notices.push({ kind: 'overuse', window: w, overuse: w.overuse });
      entry.step = w.overuse.step;
      entry.day = today;
    }
    if (w.almostOut && level !== 'off' && entry.almostOut !== true) {
      notices.push({ kind: 'almostOut', window: w, used: w.used });
      entry.almostOut = true;
    }
    if (w.underuse !== null && level === 'all' && entry.underuse !== true) {
      notices.push({ kind: 'underuse', window: w, underuse: w.underuse });
      entry.underuse = true;
    }
    state[key] = entry;
  }
  // A window with nothing notified keeps no entry.
  for (const [key, entry] of Object.entries(state)) {
    if (Object.keys(entry).length === 0) Reflect.deleteProperty(state, key);
  }
  return { notices, state };
}
