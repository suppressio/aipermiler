// main/trayBadge.ts — usage badge of the tray icon (issue #33): which percentage it
// shows, its colour and the icon bitmap. Pure (no Electron), tested in trayBadge.test.ts.

import type { AccountSnapshot, ProviderId, QuotaWindow, QuotaWindowSnapshot, TrayBadgeChoice, TrayBadgeEntry, TrayBadgeSettings, UsageView } from '../types/index';
import { normalizedUtilization } from '../budget';

type BadgeAccount = Pick<AccountSnapshot, 'accountId' | 'quotaWindows' | 'criticalWindow' | 'stale'> & {
  lastUpdatedAt?: string;
  windows: Pick<QuotaWindowSnapshot, 'window' | 'idealUsed' | 'overuse'>[];
};

export interface Badge {
  percent: number;
  // Where the used quota would be now (x*, D-3.29): the ideal of the colour (HYP#65).
  ideal: number | null;
  stale: boolean;
  view: UsageView;
}

function badgeOf(account: BadgeAccount, win: QuotaWindow, percent: number): Badge {
  const ideal = account.windows.find(w => w.window.id === win.id)?.idealUsed ?? null;
  return { percent, ideal, stale: account.stale === true, view: { accountId: account.accountId, windowId: win.id } };
}

function criticalBadge(account: BadgeAccount): Badge | null {
  const win = account.criticalWindow;
  const percent = win ? normalizedUtilization(win) : null;
  return win && percent !== null ? badgeOf(account, win, percent) : null;
}

function autoBadge(accounts: BadgeAccount[], autoAccountId: string | null): Badge | null {
  const known = accounts.flatMap(account => {
    const badge = criticalBadge(account);
    const utilization = Math.max(...account.quotaWindows.map(win => normalizedUtilization(win) ?? -1));
    return badge ? [{ badge, utilization }] : [];
  });
  return (known.find(b => b.badge.view.accountId === autoAccountId)
    ?? known.sort((a, b) => b.utilization - a.utilization)[0])?.badge ?? null;
}

/** Stable on idle/reset. A new account/window establishes a baseline, not activity. */
export function trackAutoAccount(current: string | null, previous: BadgeAccount[], accounts: BadgeAccount[]): string | null {
  const rising = accounts.filter(account => !account.stale && account.quotaWindows.some(win => {
    const before = previous.find(a => a.accountId === account.accountId)?.quotaWindows.find(w => w.id === win.id);
    return before !== undefined && before.total === win.total && before.unit === win.unit && win.used > before.used;
  })).sort((a, b) => (b.lastUpdatedAt ?? '').localeCompare(a.lastUpdatedAt ?? ''));
  return rising[0]?.accountId ?? autoBadge(accounts, current)?.view.accountId ?? null;
}

/** The exact Manual view, or Auto while unavailable; the preference is never mutated. */
export function pickBadge(accounts: BadgeAccount[], choice: TrayBadgeSettings, autoAccountId: string | null): Badge | null {
  const view = choice.view;
  if (view.mode === 'off') return null;
  if (view.mode === 'manual') {
    const account = accounts.find(a => a.accountId === view.accountId);
    const win = account?.quotaWindows.find(w => w.id === view.windowId);
    const percent = win ? normalizedUtilization(win) : null;
    if (account && win && percent !== null) return badgeOf(account, win, percent);
  }
  return autoBadge(accounts, autoAccountId);
}

/**
 * Every window in over-use except the shown one, highest usage first: at the current
 * pace it runs out before the reset (D-3.31, HYP#68), as the over-use notification says.
 * The badge still shows its usage.
 */
export function pickAlerts(accounts: BadgeAccount[], choice: TrayBadgeSettings, shown: Badge | null): Badge[] {
  if (choice.view.mode === 'off' || !choice.critical) return [];
  return accounts.flatMap(account => account.quotaWindows.flatMap(win => {
    if (shown?.view.accountId === account.accountId && shown.view.windowId === win.id) return [];
    if (!account.windows.some(w => w.window.id === win.id && w.overuse !== null)) return [];
    const percent = normalizedUtilization(win);
    return percent !== null ? [badgeOf(account, win, percent)] : [];
  })).sort((a, b) => b.percent - a.percent);
}

export function sameChoice(a: TrayBadgeChoice, b: TrayBadgeChoice): boolean {
  return a.mode === b.mode && (a.mode !== 'manual' || (b.mode === 'manual' && a.accountId === b.accountId && a.windowId === b.windowId));
}

/** null windowId is reserved for old account-only preferences with no cached usage. */
export function resolveLegacyView(view: TrayBadgeChoice, accounts: BadgeAccount[]): TrayBadgeChoice {
  if (view.mode !== 'manual' || view.windowId !== null) return view;
  const id = accounts.find(a => a.accountId === view.accountId)?.criticalWindow?.id;
  return id === undefined ? view : { ...view, windowId: id };
}

export interface BadgeMenuAccount {
  id: string;
  label: string;
  provider: ProviderId;
  enabled: boolean;
  quotaWindows: QuotaWindow[];
}

export function badgeEntries(registry: BadgeMenuAccount[], accounts: BadgeAccount[], choice: TrayBadgeChoice): TrayBadgeEntry[] {
  const entries: TrayBadgeEntry[] = ['off', 'auto'].map(mode => ({
    view: { mode: mode === 'off' ? 'off' : 'auto' }, checked: choice.mode === mode, enabled: true,
  }));
  for (const account of registry) {
    const live = accounts.find(a => a.accountId === account.id);
    for (const win of live?.quotaWindows ?? account.quotaWindows) {
      const view: TrayBadgeChoice = { mode: 'manual', accountId: account.id, windowId: win.id };
      entries.push({ view, checked: sameChoice(choice, view), enabled: account.enabled && live?.quotaWindows.some(w => w.id === win.id) === true,
        accountLabel: account.label, provider: account.provider, window: win });
    }
  }
  if (choice.mode === 'manual' && !entries.some(e => e.checked)) {
    const account = registry.find(a => a.id === choice.accountId);
    entries.push({ view: choice, checked: true, enabled: false, accountLabel: account?.label ?? choice.accountId });
  }
  return entries;
}

export type Rgb = readonly [number, number, number];

/** The neutral badge: on pace, or without an ideal to compare with. */
const ON_PACE: Rgb = [22, 163, 74];
const STALE: Rgb = [107, 114, 128];
const OVER_NEAR: Rgb = [217, 119, 6];
const OVER_FAR: Rgb = [220, 38, 38];
const UNDER_NEAR: Rgb = [3, 105, 161];
const UNDER_FAR: Rgb = [124, 58, 237];
/** The colour of a critical alert frame (#122). */
export const ALERT_RGB: Rgb = OVER_FAR;
/** Distance from the ideal (quota points) at which the colour is full, as in the widget. */
const FULL_COLOUR_POINTS = 5;

const lerp = (a: number, b: number, t: number): number => Math.round(a + (b - a) * t);
const mix = (from: Rgb, to: Rgb, t: number): Rgb =>
  [lerp(from[0], to[0], t), lerp(from[1], to[1], t), lerp(from[2], to[2], t)];

/**
 * The badge colour, on the widget's pace scale (renderer/paceScale.ts, docs/PACING.md
 * §3.18, HYP#65): green on the ideal, orange then red over it, blue then violet under
 * it, full FULL_COLOUR_POINTS away; green without an ideal; grey when stale.
 */
export function badgeColour(badge: Pick<Badge, 'percent' | 'ideal' | 'stale'>): Rgb {
  if (badge.stale) return STALE;
  if (badge.ideal === null || Number.isNaN(badge.percent)) return ON_PACE;
  const d = badge.percent - badge.ideal;
  const k = Math.min(1, Math.abs(d) / FULL_COLOUR_POINTS);
  const [near, far] = d > 0 ? [OVER_NEAR, OVER_FAR] : [UNDER_NEAR, UNDER_FAR];
  return mix(mix(ON_PACE, near, Math.min(1, 2 * k)), far, Math.max(0, 2 * k - 1));
}

// 3×5 digit glyphs, one string per row ('#' = lit).
const GLYPHS: Record<string, readonly string[]> = {
  '!': [' # ', ' # ', ' # ', '   ', ' # '],
  '0': ['###', '# #', '# #', '# #', '###'],
  '1': [' # ', '## ', ' # ', ' # ', '###'],
  '2': ['###', '  #', '###', '#  ', '###'],
  '3': ['###', '  #', '###', '  #', '###'],
  '4': ['# #', '# #', '###', '  #', '  #'],
  '5': ['###', '#  ', '###', '  #', '###'],
  '6': ['###', '#  ', '###', '# #', '###'],
  '7': ['###', '  #', '  #', '  #', '  #'],
  '8': ['###', '# #', '###', '# #', '###'],
  '9': ['###', '# #', '###', '  #', '###'],
};

export const BADGE_SIZE = 32;
const CORNER = 6;

export function badgeText(percent: number, alert = false): string {
  const value = Math.min(100, Math.max(0, Math.round(percent)));
  return `${alert && value < 100 ? '!' : ''}${String(value)}`;
}

/** RGBA bitmap (BADGE_SIZE², row-major): a rounded square in the given colour with white digits. */
export function renderBadge(percent: number, colour: Rgb, alert = false): Uint8Array {
  const size = BADGE_SIZE;
  const pixels = new Uint8Array(size * size * 4);
  const [r, g, b] = colour;
  const inside = (x: number, y: number): boolean => {
    const dx = Math.max(CORNER - x, x - (size - 1 - CORNER), 0);
    const dy = Math.max(CORNER - y, y - (size - 1 - CORNER), 0);
    return dx * dx + dy * dy <= CORNER * CORNER;
  };
  const put = (x: number, y: number, rgb: readonly [number, number, number]): void => {
    const i = (y * size + x) * 4;
    pixels.set([rgb[0], rgb[1], rgb[2], 255], i);
  };
  for (let y = 0; y < size; y++) for (let x = 0; x < size; x++) if (inside(x, y)) put(x, y, [r, g, b]);

  const text = badgeText(percent, alert);
  const scale = text.length >= 3 ? 3 : 4;
  const gap = text.length >= 3 ? 1 : 2;
  const width = text.length * 3 * scale + (text.length - 1) * gap;
  const left = Math.floor((size - width) / 2);
  const top = Math.floor((size - 5 * scale) / 2);
  text.split('').forEach((char, index) => {
    const rows = GLYPHS[char] ?? [];
    const originX = left + index * (3 * scale + gap);
    rows.forEach((row, ry) => {
      row.split('').forEach((cell, rx) => {
        if (cell !== '#') return;
        for (let dy = 0; dy < scale; dy++) for (let dx = 0; dx < scale; dx++) put(originX + rx * scale + dx, top + ry * scale + dy, [255, 255, 255]);
      });
    });
  });
  return pixels;
}
