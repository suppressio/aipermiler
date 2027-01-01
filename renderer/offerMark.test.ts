// renderer/offerMark.test.ts — the offer mark of a window in the widget (#548): built
// from the offer of the snapshot, in both languages, with and without an end. The
// exact sentences are asserted: the mark with its end is built once (offerMarkText)
// and passed whole to the tooltip, so a missing end leaves no stray space (#548 review).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { offerMarkText, offerShortMark, offerTooltip, offerUntilText } from './offerMark.js';
import { formatDateShort, setLocale } from './i18n/index.js';
import type { Offer } from '../types/index';

const offer = (over: Partial<Offer>): Offer => ({
  label: 'Weekend 2x', factor: 2, upTo: false, windows: ['claude-7d'],
  startsAt: null, endsAt: null, source: 'provider', ...over,
});

// 2026-11-04 is a Wednesday; the end dates are relative to this "now".
const NOW = new Date(2026, 10, 4, 15, 0); // local 2026-11-04 15:00

// The end used in most tests: 2026-11-20 17:00 local (16:00Z), 16 days after NOW.
const END_LATER = '2026-11-20T16:00:00Z'; // local 2026-11-20 17:00 → "20 Nov" / "20 nov" (same year as NOW)

for (const locale of ['en', 'it'] as const) {
  test(`the short mark in ${locale}: 2, 1.5, up to (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    assert.equal(offerShortMark(offer({ factor: 2 })), '2×');
    assert.equal(offerShortMark(offer({ factor: 1.5 })), en ? '1.5×' : '1,5×');
    assert.equal(offerShortMark(offer({ factor: 2, upTo: true })), en ? 'up to 2×' : 'fino a 2×');
    assert.equal(offerShortMark(offer({ factor: 0.5, upTo: true })), en ? 'up to 0.5×' : 'fino a 0,5×');
  });

  test(`the end clause in ${locale}: no end, later, tomorrow, today, another year (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    // No end: no clause.
    assert.equal(offerUntilText(offer({ endsAt: null }), NOW), null);
    // Later, same year: the short date, no year ("until 20 Nov" / "fino al 20 nov").
    assert.equal(offerUntilText(offer({ endsAt: END_LATER }), NOW), en ? 'until 20 Nov' : 'fino al 20 nov');
    // Another year: the year is shown ("until 8 Jan 2027" / "fino al 8 gen 2027").
    assert.equal(offerUntilText(offer({ endsAt: '2027-01-08T10:00:00Z' }), NOW), en ? 'until 8 Jan 2027' : 'fino al 8 gen 2027');
    // Tomorrow: short date and time.
    const tomorrowLocal = new Date(2026, 10, 5, 9, 30);
    assert.equal(
      offerUntilText(offer({ endsAt: tomorrowLocal.toISOString() }), NOW),
      en ? 'until 5 Nov at 09:30' : 'fino al 5 nov alle 09:30',
    );
    // Today: the time only, with "today".
    const todayLocal = new Date(2026, 10, 4, 18, 45);
    assert.equal(
      offerUntilText(offer({ endsAt: todayLocal.toISOString() }), NOW),
      en ? 'until 18:45 today' : 'fino alle 18:45 di oggi',
    );
    // An unparsable end is no clause.
    assert.equal(offerUntilText(offer({ endsAt: 'garbage' }), NOW), null);
  });

  test(`the mark on the window's name line in ${locale}: full and compact, comma for up to (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    // Plain offer with an end: one space ("2× until 20 Nov" / "2× fino al 20 nov").
    assert.equal(offerMarkText(offer({ factor: 2, endsAt: END_LATER }), NOW, false), en ? '2× until 20 Nov' : '2× fino al 20 nov');
    // "Up to" with an end: a comma ("up to 2×, until 20 Nov" / "fino a 2×, fino al 20 nov"),
    // because "fino a 2× fino al 20 nov" would repeat "fino".
    assert.equal(
      offerMarkText(offer({ factor: 2, upTo: true, endsAt: END_LATER }), NOW, false),
      en ? 'up to 2×, until 20 Nov' : 'fino a 2×, fino al 20 nov',
    );
    // The compact view shows the short mark only, with or without an end.
    assert.equal(offerMarkText(offer({ factor: 2, endsAt: END_LATER }), NOW, true), '2×');
    assert.equal(offerMarkText(offer({ factor: 2, upTo: true, endsAt: END_LATER }), NOW, true), en ? 'up to 2×' : 'fino a 2×');
    // Without an end there is no clause and no stray space in either view.
    assert.equal(offerMarkText(offer({ factor: 2 }), NOW, false), '2×');
    assert.equal(offerMarkText(offer({ factor: 2, upTo: true }), NOW, false), en ? 'up to 2×' : 'fino a 2×');
    assert.equal(offerMarkText(offer({ factor: 2 }), NOW, true), '2×');
  });

  test(`the tooltip in ${locale} is the exact sentence, with and without an end (#548)`, () => {
    setLocale(locale);
    const en = locale === 'en';
    // The mark with its end goes in whole: no missing space before "until".
    assert.equal(
      offerTooltip(offer({ label: 'Weekend 2x', factor: 2, endsAt: END_LATER }), NOW),
      en
        ? 'Weekend 2x — 2× until 20 Nov: while it lasts the quota counts 2× as much, so the daily budget is lower'
        : 'Weekend 2x — 2× fino al 20 nov: finché dura, la quota vale 2×, quindi il budget giornaliero è più basso',
    );
    // "Up to" with an end keeps its comma in the tooltip too.
    assert.equal(
      offerTooltip(offer({ label: 'Weekend 2x', factor: 2, upTo: true, endsAt: END_LATER }), NOW),
      en
        ? 'Weekend 2x — up to 2×, until 20 Nov: while it lasts the quota counts 2× as much, so the daily budget is lower'
        : 'Weekend 2x — fino a 2×, fino al 20 nov: finché dura, la quota vale 2×, quindi il budget giornaliero è più basso',
    );
    // Without an end: no stray space after the mark.
    assert.equal(
      offerTooltip(offer({ label: 'Lucky', factor: 3 }), NOW),
      en
        ? 'Lucky — 3×: while it lasts the quota counts 3× as much, so the daily budget is lower'
        : 'Lucky — 3×: finché dura, la quota vale 3×, quindi il budget giornaliero è più basso',
    );
  });
}

test('formatDateShort shows the year only when it is not the current one', () => {
  setLocale('en');
  assert.equal(formatDateShort(new Date(2026, 10, 20, 17), NOW), '20 Nov');
  assert.equal(formatDateShort(new Date(2027, 0, 8, 11), NOW), '8 Jan 2027');
  setLocale('it');
  assert.equal(formatDateShort(new Date(2026, 10, 20, 17), NOW), '20 nov');
  assert.equal(formatDateShort(new Date(2027, 0, 8, 11), NOW), '8 gen 2027');
  setLocale('en');
});

test('setLocale back to en after the loop', () => {
  setLocale('en');
});
