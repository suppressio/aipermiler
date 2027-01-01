import { test } from 'node:test';
import assert from 'node:assert/strict';
import { windowLabel } from './windowLabel.js';
import { setLocale } from './i18n/index.js';
import type { QuotaWindow } from '../types/index';

// A window as the core sends it: the provider's own text in `label`.
const win = (id: string, label: string, periodType: QuotaWindow['periodType'] = 'rolling-hours', periodLength: number | null = 5): QuotaWindow =>
  ({ id, label, periodType, periodLength, unit: 'percentage', used: 10, total: 100, resetsAt: null });

for (const locale of ['en', 'it'] as const) {
  test(`known window ids keep their own translation in ${locale} (#242, #414, #523)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    assert.equal(windowLabel(win('claude-5h', '5 hours')), en ? '5-hour limit' : 'Limite 5 ore');
    assert.equal(windowLabel(win('claude-7d', '7 days', 'rolling-days', 7)), en ? 'Weekly limit' : 'Limite settimanale');
    assert.equal(windowLabel(win('codex-5h', '5-hour limit')), en ? '5-hour limit' : 'Limite 5 ore');
    assert.equal(windowLabel(win('codex-7d', '7-day limit', 'rolling-days', 7)), en ? 'Weekly limit' : 'Limite settimanale');
    assert.equal(windowLabel(win('codex-30d', '30-day limit', 'rolling-days', 30)), en ? '30-day limit' : 'Limite 30 giorni');
    assert.equal(windowLabel(win('glm-5h', '5h credits')), en ? '5-hour credits' : 'Crediti 5 ore');
    assert.equal(windowLabel(win('glm-7d', '7d credits', 'rolling-days', 7)), en ? 'Weekly credits' : 'Crediti settimanali');
    assert.equal(windowLabel(win('mistral-api-month', 'API monthly', 'billing-cycle', 1)), en ? 'API (monthly)' : 'API (mensile)');
    assert.equal(windowLabel(win('mistral-vibe-member-5h', 'Vibe member 5h')), en ? 'Vibe 5-hour (member)' : 'Vibe 5 ore (membro)');
    assert.equal(windowLabel(win('mistral-merged-month', 'Merged monthly', 'billing-cycle', 1)), en ? 'Merged API + Vibe (monthly)' : 'API + Vibe unite (mensile)');
    assert.equal(windowLabel(win('premium_interactions', 'Premium requests', 'billing-cycle', 1)), en ? 'Copilot AI credits' : 'Crediti AI Copilot');
    assert.equal(windowLabel(win('seven_day', 'Weekly all models', 'rolling-days', 7)), en ? 'Weekly limit (all models)' : 'Limite settimanale (tutti i modelli)');
  });
}

// A window the app has no translation for shows the provider's own label (window.label),
// never its id, for every provider (#548): extra windows are normal rows with the name
// the provider gives them.
for (const locale of ['en', 'it'] as const) {
  test(`an unknown window shows the provider label in ${locale}, for each provider (#548)`, () => {
    setLocale(locale);
    const unknownOf: Record<string, QuotaWindow> = {
      claude: win('claude-bonus', 'Bonus pool', 'billing-cycle', null),
      codex: win('codex-additional-array-0-5h', 'Extra 5-hour limit', 'rolling-hours', 5),
      copilot: win('some_category', 'Copilot — some_category', 'billing-cycle', 1),
      glm: win('glm-extra', 'Extra credits', 'billing-cycle', null),
      mistral: win('mistral-future', 'Mistral — future window', 'rolling-hours', 5),
    };
    for (const w of Object.values(unknownOf)) {
      assert.equal(windowLabel(w), w.label);
    }
  });
}

// Duration windows of Codex and Claude with no key of their own ("codex-2d",
// "claude-3h") get the translated "{n}-hour/day limit" from the id (#548).
for (const locale of ['en', 'it'] as const) {
  test(`a duration window id gets the translated limit in ${locale} (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    assert.equal(windowLabel(win('codex-2d', '2-day limit', 'rolling-days', 2)), en ? '2-day limit' : 'Limite 2 giorni');
    assert.equal(windowLabel(win('claude-3h', '3-hour limit')), en ? '3-hour limit' : 'Limite 3 ore');
    assert.equal(windowLabel(win('codex-12h', '12-hour limit')), en ? '12-hour limit' : 'Limite 12 ore');
    assert.equal(windowLabel(win('claude-14d', '14-day limit', 'rolling-days', 14)), en ? '14-day limit' : 'Limite 14 giorni');
  });
}
