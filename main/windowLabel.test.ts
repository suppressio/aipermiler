import { test } from 'node:test';
import assert from 'node:assert/strict';
import { windowLabel } from './windowLabel';
import { setLocale } from './i18n/index';
import type { QuotaWindow } from '../types/index';

// A window as the core sends it: the provider's own text in `label`.
const win = (id: string, label: string, periodLength: number | null = 5): QuotaWindow => ({
  id, label, periodType: 'rolling-days', periodLength, unit: 'percentage', used: 10, total: 100, resetsAt: null,
});

test('known window ids keep their own translation (#414, #523)', () => {
  setLocale('en');
  assert.equal(windowLabel(win('codex-30d', '30-day limit', 30)), '30-day limit');
  assert.equal(windowLabel(win('mistral-api-month', 'API monthly', 1)), 'API (monthly)');
  assert.equal(windowLabel(win('mistral-merged-5h', 'Merged 5h', 5)), 'Merged 5-hour');
  assert.equal(windowLabel(win('glm-5h', '5h credits', 5)), '5-hour credits');
  setLocale('it');
  assert.equal(windowLabel(win('codex-30d', '30-day limit', 30)), 'Limite 30 giorni');
  assert.equal(windowLabel(win('mistral-vibe-month', 'Vibe monthly', 1)), 'Vibe (mensile)');
  assert.equal(windowLabel(win('claude-7d', 'Weekly', 7)), 'Limite settimanale');
  setLocale('en');
});

// A window the app has no translation for shows the provider's own label (window.label),
// never its id, for every provider (#548): extra windows are normal rows with the name
// the provider gives them.
test('an unknown window shows the provider label, for each provider (#548)', () => {
  const unknownOf: Record<string, QuotaWindow> = {
    claude: win('claude-bonus', 'Bonus pool', null),
    codex: win('codex-additional-array-0-5h', 'Extra 5-hour limit', 5),
    copilot: win('some_category', 'Copilot — some_category', 1),
    glm: win('glm-extra', 'Extra credits', null),
    mistral: win('mistral-future', 'Mistral — future window', 5),
  };
  for (const locale of ['en', 'it'] as const) {
    setLocale(locale);
    for (const w of Object.values(unknownOf)) {
      assert.equal(windowLabel(w), w.label);
    }
  }
  setLocale('en');
});

// Duration windows of Codex and Claude with no key of their own ("codex-2d",
// "claude-3h") get the translated "{n}-hour/day limit" from the id (#548).
for (const locale of ['en', 'it'] as const) {
  test(`a duration window id gets the translated limit in ${locale} (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    assert.equal(windowLabel(win('codex-2d', '2-day limit', 2)), en ? '2-day limit' : 'Limite 2 giorni');
    assert.equal(windowLabel(win('claude-3h', '3-hour limit', 3)), en ? '3-hour limit' : 'Limite 3 ore');
    assert.equal(windowLabel(win('claude-14d', '14-day limit', 14)), en ? '14-day limit' : 'Limite 14 giorni');
  });
}
setLocale('en');
