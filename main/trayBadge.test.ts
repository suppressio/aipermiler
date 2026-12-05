import { test } from 'node:test';
import assert from 'node:assert/strict';
import { BADGE_SIZE, badgeText, badgeColour, pickBadge, renderBadge, trackAutoAccount, pickAlerts, badgeEntries, resolveLegacyView } from './trayBadge';
import type { QuotaWindow } from '../types/index';

const window: QuotaWindow = { id: 'any-window', label: 'Limit', periodType: 'rolling-days', periodLength: 7, used: 42, total: 100, unit: 'percentage', resetsAt: null };
// A window in over-use (D-3.31, HYP#68): the projection runs past the quota.
const over = { step: 0, projection: 120, runsOutDay: '2026-11-06', runsOutAt: null };
const account = (accountId: string, used: number, other = 10, stale = false, ideal: number | null = null, overuse: [boolean, boolean] = [used >= 80, other >= 80]) => ({
  accountId, criticalWindow: { ...window, used },
  quotaWindows: [{ ...window, used }, { ...window, id: 'other', used: other }], stale,
  // The ideal used now (x*, D-3.29) of each window, from the core's snapshot (HYP#65).
  windows: [
    { window: { ...window, used }, idealUsed: ideal, overuse: overuse[0] ? over : null },
    { window: { ...window, id: 'other', used: other }, idealUsed: null, overuse: overuse[1] ? over : null },
  ],
});
const accounts = [account('a', 62), account('b', 90, 85, true)];
const auto = { view: { mode: 'auto' as const }, critical: true };
const manual = { view: { mode: 'manual' as const, accountId: 'a', windowId: 'other' }, critical: true };

test('badge: startup uses highest utilization, Auto follows activity and stays on idle/reset', () => {
  const initial = trackAutoAccount(null, [], accounts);
  assert.equal(initial, 'b');
  assert.equal(trackAutoAccount(initial, accounts, [account('a', 63), accounts[1]!]), 'a');
  assert.equal(trackAutoAccount('a', accounts, [account('a', 20), account('b', 90)]), 'a');
  assert.equal(pickBadge(accounts, auto, 'a')?.percent, 62);
  assert.equal(pickBadge(accounts, auto, null)?.percent, 90);
  assert.equal(trackAutoAccount('a', accounts, [account('b', 90)]), 'b');
});

test('startup ranks accounts by utilization even when their critical window is chosen for pacing risk', () => {
  const mixed = [account('a', 30, 95), account('b', 80)];
  assert.equal(trackAutoAccount(null, [], mixed), 'a');
  assert.equal(pickBadge(mixed, auto, null)?.percent, 30);
});

test('Auto ignores stale rises, new windows and changed totals; ties are stable', () => {
  assert.equal(trackAutoAccount('a', accounts, [account('a', 62), account('b', 99, 85, true)]), 'a');
  const changed = account('b', 95);
  changed.quotaWindows[0] = { ...window, used: 95, total: 200 };
  assert.equal(trackAutoAccount('a', accounts, [account('a', 62), changed]), 'a');
  assert.equal(trackAutoAccount('a', accounts, [account('a', 63), account('b', 91)]), 'a');
});

test('Auto chooses the most recent rise and only existing windows count as activity', () => {
  const a = { ...account('a', 63), lastUpdatedAt: '2026-10-22T10:00:00Z' };
  const b = { ...account('b', 91), lastUpdatedAt: '2026-10-22T10:00:01Z' };
  assert.equal(trackAutoAccount('a', accounts, [a, b]), 'b');
  const changed = account('b', 90, 85);
  changed.quotaWindows.push({ ...window, id: 'new', used: 99 });
  assert.equal(trackAutoAccount('a', accounts, [account('a', 62), changed]), 'a');
});

test('badge: Manual shows the exact window, unavailable choice falls back without mutation', () => {
  assert.equal(pickBadge(accounts, manual, 'b')?.percent, 10);
  const missing = { ...manual, view: { ...manual.view, windowId: 'missing' } };
  assert.equal(pickBadge(accounts, missing, 'b')?.percent, 90);
  assert.equal(missing.view.windowId, 'missing');
  assert.equal(pickBadge([accounts[1]!], manual, 'b')?.percent, 90);
  assert.equal(pickBadge(accounts, manual, 'b')?.percent, 10);
  assert.equal(pickBadge(accounts, { ...auto, view: { mode: 'off' } }, 'a'), null);
  assert.equal(pickBadge([], auto, null), null);
});

test('alerts list every other view in over-use, highest usage first, showing the usage', () => {
  const shown = pickBadge(accounts, auto, 'b');
  assert.deepEqual(pickAlerts(accounts, auto, shown).map(a => a.percent), [85]);
  assert.deepEqual(pickAlerts(accounts, { ...auto, critical: false }, shown), []);
  assert.deepEqual(pickAlerts(accounts, { ...auto, view: { mode: 'off' } }, null), []);
  const single = [account('a', 80, 0)];
  assert.deepEqual(pickAlerts(single, auto, pickBadge(single, auto, 'a')), []);
  const many = [account('a', 84, 0), account('b', 97, 0, true), account('c', 3, 0)];
  const alerts = pickAlerts(many, auto, pickBadge(many, auto, 'c'));
  assert.deepEqual(alerts.map(a => [a.view.accountId, a.percent, a.stale]), [['b', 97, true], ['a', 84, false]]);
});

test('HYP#68: the alert follows the over-use, not the usage', () => {
  // 40% used but running out before the reset: alert, shown as 40.
  const ahead = [account('a', 10, 0), account('b', 40, 0, false, null, [true, false])];
  assert.deepEqual(pickAlerts(ahead, auto, pickBadge(ahead, auto, 'a')).map(a => [a.view.accountId, a.percent]), [['b', 40]]);
  // 95% used near the end of the period, on pace: no alert.
  const late = [account('a', 10, 0), account('b', 95, 0, false, null, [false, false])];
  assert.deepEqual(pickAlerts(late, auto, pickBadge(late, auto, 'a')), []);
});

test('menu entries keep exactly one checked unavailable Manual view and restore it', () => {
  const registry = [{ id: 'a', label: 'Claude', provider: 'claude' as const, enabled: false, quotaWindows: accounts[0]!.quotaWindows }];
  const entries = badgeEntries(registry, [], manual.view);
  assert.equal(entries.filter(e => e.checked).length, 1);
  assert.equal(entries.find(e => e.checked)?.enabled, false);
  assert.equal(badgeEntries([{ ...registry[0]!, enabled: true }], accounts, manual.view).find(e => e.checked)?.enabled, true);
  const missing = badgeEntries([], [], manual.view);
  assert.equal(missing.filter(e => e.checked).length, 1);
  assert.equal(missing.find(e => e.checked)?.enabled, false);
});

test('pending legacy Manual view resolves once, missing explicit views are never replaced', () => {
  const pending = { ...manual.view, windowId: null };
  assert.deepEqual(resolveLegacyView(pending, accounts), { ...manual.view, windowId: 'any-window' });
  assert.deepEqual(resolveLegacyView(manual.view, accounts), manual.view);
  assert.deepEqual(resolveLegacyView(pending, []), pending);
});

test('badge colour follows the pace scale of the widget (HYP#65), stale wins', () => {
  const green: [number, number, number] = [22, 163, 74];
  // On the ideal, or without one: the neutral green.
  assert.deepEqual(badgeColour({ percent: 46, ideal: 46, stale: false }), green);
  assert.deepEqual(badgeColour({ percent: 95, ideal: null, stale: false }), green);
  // Over: orange by 2.5 points, full red from 5; under: blue, then full violet.
  assert.deepEqual(badgeColour({ percent: 48.5, ideal: 46, stale: false }), [217, 119, 6]);
  assert.deepEqual(badgeColour({ percent: 51, ideal: 46, stale: false }), [220, 38, 38]);
  assert.deepEqual(badgeColour({ percent: 80, ideal: 46, stale: false }), [220, 38, 38]);
  assert.deepEqual(badgeColour({ percent: 43.5, ideal: 46, stale: false }), [3, 105, 161]);
  assert.deepEqual(badgeColour({ percent: 20, ideal: 46, stale: false }), [124, 58, 237]);
  // Half way to orange: an even mix of green and orange.
  assert.deepEqual(badgeColour({ percent: 47.25, ideal: 46, stale: false }), [120, 141, 40]);
  // 80% when 80% of the working time is gone is on pace: green, not red (epic HYP#63).
  assert.deepEqual(badgeColour({ percent: 80, ideal: 80, stale: false }), green);
  assert.deepEqual(badgeColour({ percent: 99, ideal: 46, stale: true }), [107, 114, 128]);
});

test('the badge carries the ideal of its window', () => {
  const paced = [account('a', 62, 10, false, 55)];
  assert.equal(pickBadge(paced, auto, null)?.ideal, 55);
  assert.equal(pickBadge(paced, manual, null)?.ideal, null);
});

test('badge text is a rounded 0-100 integer', () => {
  assert.equal(badgeText(61.6), '62');
  assert.equal(badgeText(130), '100');
  assert.equal(badgeText(-3), '0');
  assert.equal(badgeText(95, true), '!95');
  assert.equal(badgeText(100, true), '100');
  assert.notDeepEqual(renderBadge(95, [220, 38, 38], true), renderBadge(95, [220, 38, 38]));
});

test('badge bitmap: right size, transparent corners, white digits inside', () => {
  const lit = (pixels: Uint8Array, x: number, y: number) => pixels.slice((y * BADGE_SIZE + x) * 4, (y * BADGE_SIZE + x) * 4 + 4).join(',');
  for (const percent of [0, 7, 62, 100]) {
    const pixels = renderBadge(percent, [22, 163, 74]);
    assert.equal(pixels.length, BADGE_SIZE * BADGE_SIZE * 4);
    assert.equal(lit(pixels, 0, 0), '0,0,0,0');
    assert.equal(lit(pixels, 16, 1), '22,163,74,255');
    let white = 0;
    for (let i = 0; i < pixels.length; i += 4) if (pixels[i] === 255 && pixels[i + 1] === 255 && pixels[i + 2] === 255) white++;
    assert.ok(white > 30, `digits drawn for ${String(percent)}`);
  }
  assert.notDeepEqual(renderBadge(62, [22, 163, 74]), renderBadge(63, [22, 163, 74]));
});
