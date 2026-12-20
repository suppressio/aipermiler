// budget.test.ts — unit tests for the window helpers left in budget.ts.
// Run with: npm test (builds, then runs `node --test` inside dist/).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import * as budget from './budget';
import type { QuotaWindow } from './types/index';

function pctWindow(used: number, overrides: Partial<QuotaWindow> = {}): QuotaWindow {
  return {
    id: 'test-window',
    label: 'Test',
    periodType: 'rolling-days',
    periodLength: 7,
    unit: 'percentage',
    used,
    total: null,
    resetsAt: null,
    ...overrides,
  };
}

test('normalizedUtilization: percentage returns used directly', () => {
  assert.equal(budget.normalizedUtilization(pctWindow(42)), 42);
});

test('normalizedUtilization: count with total computes the percentage', () => {
  const win = pctWindow(0, { unit: 'count', used: 150, total: 300 });
  assert.equal(budget.normalizedUtilization(win), 50);
});

test('normalizedUtilization: count without total returns null', () => {
  const win = pctWindow(0, { unit: 'count', used: 150, total: null });
  assert.equal(budget.normalizedUtilization(win), null);
});

test('pickCriticalWindow picks the window with the highest utilization', () => {
  const windows = [pctWindow(30, { id: 'a' }), pctWindow(70, { id: 'b' }), pctWindow(0, { id: 'c', unit: 'count', used: 90, total: 100 })];
  const picked = budget.pickCriticalWindow(windows);
  assert.equal(picked?.id, 'c'); // 90% > 70% > 30%
});

test('pickCriticalWindow: on equal utilization the window with pacing wins', () => {
  const unpaced = pctWindow(30, { id: 'unpaced', periodType: 'billing-cycle', periodLength: null });
  const paced = pctWindow(30, { id: 'paced', periodType: 'billing-cycle', periodLength: 1 });
  assert.equal(budget.pickCriticalWindow([unpaced, paced])?.id, 'paced');
  assert.equal(budget.pickCriticalWindow([paced, unpaced])?.id, 'paced');
  // A higher utilization still wins, paced or not.
  assert.equal(budget.pickCriticalWindow([{ ...unpaced, used: 31 }, paced])?.id, 'unpaced');
});

test('hasPacing: only a billing cycle of unknown length has none', () => {
  assert.equal(budget.hasPacing(pctWindow(1, { periodType: 'billing-cycle', periodLength: null })), false);
  assert.equal(budget.hasPacing(pctWindow(1, { periodType: 'billing-cycle', periodLength: 1 })), true);
  assert.equal(budget.hasPacing(pctWindow(1, { periodType: 'rolling-hours', periodLength: 5 })), true);
});

test('pickCriticalWindow returns null on an empty list', () => {
  assert.equal(budget.pickCriticalWindow([]), null);
});

test('daysUntilReset is never negative', () => {
  const past = new Date(2026, 6, 1);
  const now = new Date(2026, 6, 20);
  assert.equal(budget.daysUntilReset(past, now), 0);
});

test('localDateKey is the LOCAL day, also right after local midnight (not the UTC one)', () => {
  assert.equal(budget.localDateKey(new Date(2026, 9, 1, 0, 30)), '2026-10-01');
  assert.equal(budget.localDateKey(new Date(2026, 0, 5, 23, 59)), '2026-01-05');
});

test('parseDateKey returns local midnight, so the weekday matches the key', () => {
  const date = budget.parseDateKey('2026-07-13'); // a Monday
  assert.equal(date.getDay(), 1);
  assert.equal(date.getHours(), 0);
  assert.equal(budget.localDateKey(date), '2026-07-13');
});
