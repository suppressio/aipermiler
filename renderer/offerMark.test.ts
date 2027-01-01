// renderer/offerMark.test.ts — the offer mark of a window in the widget (#548): built
// from the offer of the snapshot, in both languages, with and without an end.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { offerMarkText, offerShortMark, offerTooltip, offerUntilText } from './offerMark.js';
import { setLocale } from './i18n/index.js';
import type { Offer } from '../types/index';

const offer = (over: Partial<Offer>): Offer => ({
  label: 'Weekend 2x', factor: 2, upTo: false, windows: ['claude-7d'],
  startsAt: null, endsAt: null, source: 'provider', ...over,
});

// 2026-11-04 is a Wednesday; the end dates are relative to this "now".
const NOW = new Date(2026, 10, 4, 15, 0); // local 2026-11-04 15:00

for (const locale of ['en', 'it'] as const) {
  test(`the short mark in ${locale}: 2, 1.5, up to (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    assert.equal(offerShortMark(offer({ factor: 2 })), en ? '2×' : '2×');
    assert.equal(offerShortMark(offer({ factor: 1.5 })), en ? '1.5×' : '1,5×');
    assert.equal(offerShortMark(offer({ factor: 2, upTo: true })), en ? 'up to 2×' : 'fino a 2×');
    assert.equal(offerShortMark(offer({ factor: 0.5, upTo: true })), en ? 'up to 0.5×' : 'fino a 0,5×');
  });

  test(`the end clause in ${locale}: no end, later, tomorrow, today (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    // No end: no clause.
    assert.equal(offerUntilText(offer({ endsAt: null }), NOW), null);
    // Later: the date only, through the Intl helpers.
    const later = offerUntilText(offer({ endsAt: '2026-11-20T16:00:00Z' }), NOW);
    assert.ok(later !== null && later.includes(en ? 'until' : 'fino al'), later ?? 'no clause');
    assert.ok(later.includes('20'), later); // the day of the month, in the active locale
    // Tomorrow: date and time.
    const tomorrowLocal = new Date(2026, 10, 5, 9, 30);
    const tomorrow = offerUntilText(offer({ endsAt: tomorrowLocal.toISOString() }), NOW);
    assert.ok(tomorrow !== null && tomorrow.includes(en ? 'at' : 'alle'), String(tomorrow));
    // Today: the time only, with "today".
    const todayLocal = new Date(2026, 10, 4, 18, 45);
    const today = offerUntilText(offer({ endsAt: todayLocal.toISOString() }), NOW);
    assert.ok(today !== null && today.includes(en ? 'today' : 'oggi'), String(today));
    // An unparsable end is no clause.
    assert.equal(offerUntilText(offer({ endsAt: 'garbage' }), NOW), null);
  });

  test(`the mark on the window's name line in ${locale}: full and compact (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    const withEnd = offer({ factor: 2, endsAt: '2026-11-20T16:00:00Z' });
    const full = offerMarkText(withEnd, NOW, false);
    const compact = offerMarkText(withEnd, NOW, true);
    assert.ok(full.startsWith(en ? '2× until' : '2× fino al'), full);
    assert.equal(compact, en ? '2×' : '2×'); // the compact view shows the short mark only
    // Without an end there is no clause in either view.
    assert.equal(offerMarkText(offer({ factor: 2 }), NOW, false), '2×');
    assert.equal(offerMarkText(offer({ factor: 2 }), NOW, true), '2×');
    // "Up to" in the full view.
    assert.ok(offerMarkText(offer({ factor: 2, upTo: true, endsAt: '2026-11-20T16:00:00Z' }), NOW, false)
      .startsWith(en ? 'up to 2× until' : 'fino a 2× fino al'));
  });

  test(`the tooltip in ${locale} carries label, mark, end and the budget meaning (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    const tip = offerTooltip(offer({ label: 'Weekend 2x', factor: 2, endsAt: '2026-11-20T16:00:00Z' }), NOW);
    assert.ok(tip.includes('Weekend 2x'), tip);
    assert.ok(tip.includes(en ? '2×' : '2×'), tip);
    assert.ok(tip.includes(en ? 'until' : 'fino al'), tip);
    assert.ok(tip.includes(en ? 'daily budget is lower' : 'budget giornaliero è più basso'), tip);
    // Without an end the tooltip still says what the offer means.
    const noEnd = offerTooltip(offer({ label: 'Lucky', factor: 3 }), NOW);
    assert.ok(noEnd.includes('Lucky') && noEnd.includes(en ? '3×' : '3×'), noEnd);
  });
}

test('setLocale back to en after the loop', () => {
  setLocale('en');
});
