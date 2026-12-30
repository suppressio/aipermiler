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

test('Mistral windows have their own labels in the main process too (#523)', () => {
  setLocale('en');
  assert.equal(windowLabel(win('mistral-api-month', 1), 'mistral'), 'API (monthly)');
  assert.equal(windowLabel(win('mistral-vibe-month', 1), 'mistral'), 'Vibe (monthly)');
  assert.equal(windowLabel(win('mistral-vibe-week', 7), 'mistral'), 'Vibe weekly');
  assert.equal(windowLabel(win('mistral-vibe-member-5h', 5), 'mistral'), 'Vibe 5-hour (member)');
  assert.equal(windowLabel(win('mistral-merged-month', 1), 'mistral'), 'Merged API + Vibe (monthly)');
  assert.equal(windowLabel(win('mistral-merged-member-week', 7), 'mistral'), 'Merged weekly (member)');
  assert.equal(windowLabel(win('mistral-future', 5), 'mistral'), 'Mistral — mistral-future');
  setLocale('it');
  assert.equal(windowLabel(win('mistral-vibe-month', 1), 'mistral'), 'Vibe (mensile)');
  assert.equal(windowLabel(win('mistral-merged-5h', 5), 'mistral'), '5 ore unite');
  setLocale('en');
});
