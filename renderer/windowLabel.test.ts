import { test } from 'node:test';
import assert from 'node:assert/strict';
import { windowLabel } from './windowLabel.js';
import { setLocale } from './i18n/index.js';
import type { QuotaWindow } from '../types/index';

function win(id: string, periodType: QuotaWindow['periodType'] = 'rolling-hours', periodLength: number | null = 5): QuotaWindow {
  return { id, label: 'ignored', periodType, periodLength, unit: 'percentage', used: 10, total: 100, resetsAt: null };
}

for (const locale of ['en', 'it'] as const) {
  test(`Codex window labels preserve identity and duration in ${locale}`, () => {
    setLocale(locale);
    const hours = locale === 'en' ? '5-hour limit' : 'Limite 5 ore';
    const days = locale === 'en' ? '2-day limit' : 'Limite 2 giorni';
    assert.equal(windowLabel(win('codex-5h'), 'codex'), hours);
    assert.equal(windowLabel(win('codex-7d', 'rolling-days', 7), 'codex'), locale === 'en' ? 'Weekly limit' : 'Limite settimanale');
    // The free plan's window: its own name, never the id in front (#414).
    assert.equal(windowLabel(win('codex-30d', 'rolling-days', 30), 'codex'), locale === 'en' ? '30-day limit' : 'Limite 30 giorni');
    assert.equal(windowLabel(win('codex-review-5h'), 'codex'), `${locale === 'en' ? 'Code review' : 'Revisione codice'}: ${hours}`);
    assert.equal(windowLabel(win('codex-additional-key-fast-model-2d', 'rolling-days', 2), 'codex'), `“fast-model”: ${days}`);
    assert.equal(windowLabel(win('codex-unknown', 'rolling-hours', null), 'codex'), 'codex-unknown');
    assert.equal(windowLabel(win('codex-billing', 'billing-cycle', 30), 'codex'), 'codex-billing');
    const ids = ['codex-5h', 'codex-review-5h', 'codex-additional-array-0-5h', 'codex-additional-array-1-5h', 'codex-additional-key-model-a-5h', 'codex-additional-key-model-b-5h', 'codex-additional-key-Code review-5h', 'codex-additional-key-Additional #1-5h'];
    assert.equal(new Set(ids.map((id) => windowLabel(win(id), 'codex'))).size, ids.length);
    assert.equal(windowLabel(win('codex-additional-array-0-5h'), 'codex'), `${locale === 'en' ? 'Additional' : 'Aggiuntivo'} #1: ${hours}`);
  });
}

for (const locale of ['en', 'it'] as const) {
  test(`Claude core windows have their own labels in ${locale} (#242)`, () => {
    setLocale(locale);
    assert.equal(windowLabel(win('claude-5h'), 'claude'), locale === 'en' ? '5-hour limit' : 'Limite 5 ore');
    assert.equal(windowLabel(win('claude-7d', 'rolling-days', 7), 'claude'), locale === 'en' ? 'Weekly limit' : 'Limite settimanale');
  });
}

for (const locale of ['en', 'it'] as const) {
  test(`GLM windows have their own labels in ${locale} (#391)`, () => {
    setLocale(locale);
    assert.equal(windowLabel(win('glm-5h'), 'glm'), locale === 'en' ? '5-hour credits' : 'Crediti 5 ore');
    assert.equal(windowLabel(win('glm-7d', 'rolling-days', 7), 'glm'), locale === 'en' ? 'Weekly credits' : 'Crediti settimanali');
  });
}

for (const locale of ['en', 'it'] as const) {
  test(`Mistral windows have their own labels in ${locale} (#523)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    // Every id the core can emit (gocore/internal/mistral/mapping.go), merged and member included.
    assert.equal(windowLabel(win('mistral-api-month', 'billing-cycle', 1), 'mistral'), en ? 'API (monthly)' : 'API (mensile)');
    assert.equal(windowLabel(win('mistral-vibe-month', 'billing-cycle', 1), 'mistral'), en ? 'Vibe (monthly)' : 'Vibe (mensile)');
    assert.equal(windowLabel(win('mistral-vibe-week', 'rolling-days', 7), 'mistral'), en ? 'Vibe weekly' : 'Vibe settimanale');
    assert.equal(windowLabel(win('mistral-vibe-5h'), 'mistral'), en ? 'Vibe 5-hour' : 'Vibe 5 ore');
    assert.equal(windowLabel(win('mistral-vibe-member-week', 'rolling-days', 7), 'mistral'), en ? 'Vibe weekly (member)' : 'Vibe settimanale (membro)');
    assert.equal(windowLabel(win('mistral-vibe-member-5h'), 'mistral'), en ? 'Vibe 5-hour (member)' : 'Vibe 5 ore (membro)');
    assert.equal(windowLabel(win('mistral-merged-month', 'billing-cycle', 1), 'mistral'), en ? 'Merged API + Vibe (monthly)' : 'API + Vibe unite (mensile)');
    assert.equal(windowLabel(win('mistral-merged-week', 'rolling-days', 7), 'mistral'), en ? 'Merged weekly' : 'Settimanale unita');
    assert.equal(windowLabel(win('mistral-merged-5h'), 'mistral'), en ? 'Merged 5-hour' : '5 ore unite');
    assert.equal(windowLabel(win('mistral-merged-member-week', 'rolling-days', 7), 'mistral'), en ? 'Merged weekly (member)' : 'Settimanale unita (membro)');
    assert.equal(windowLabel(win('mistral-merged-member-5h'), 'mistral'), en ? 'Merged 5-hour (member)' : '5 ore unite (membro)');
    // An id the core does not emit today never shows another provider's label.
    assert.equal(windowLabel(win('mistral-future'), 'mistral'), 'Mistral — mistral-future');
  });
}
