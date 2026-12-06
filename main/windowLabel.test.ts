import { test } from 'node:test';
import assert from 'node:assert/strict';
import { windowLabel } from './windowLabel';
import { setLocale } from './i18n/index';
import type { QuotaWindow } from '../types/index';

const win = (id: string, periodLength: number): QuotaWindow => ({ id, label: id, periodType: 'rolling-days', periodLength,
  unit: 'percentage', used: 10, total: 100, resetsAt: null });

test('notifications name the Codex 30-day window without its id (#414)', () => {
  setLocale('en');
  assert.equal(windowLabel(win('codex-30d', 30), 'codex'), '30-day limit');
  setLocale('it');
  assert.equal(windowLabel(win('codex-30d', 30), 'codex'), 'Limite 30 giorni');
  setLocale('en');
});
