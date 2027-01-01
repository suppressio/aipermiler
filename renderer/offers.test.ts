// renderer/offers.test.ts — the ended manual offers leave the Settings draft at load
// (#548 review): every remaining offer keeps its index in the account's array, so a
// field error of the service (accounts[i].offers[j].field) marks the right row, and
// the next save stores the list without the ended ones.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { dropEndedOffers, offerEnded } from './offers.js';
import type { AccountConfig, Offer } from '../types/index';

// Indexed access under noUncheckedIndexedAccess (tests/support/at.ts is CommonJS,
// the renderer tests are ES modules: the helper is inlined here).
function at<T>(items: readonly T[], index: number): T {
  const item = items[index];
  assert.ok(item !== undefined, `expected an element at index ${index} (length ${items.length})`);
  return item;
}

// Local 2026-11-04 15:00; the ends are built from local Dates so the test holds in any zone.
const NOW = new Date(2026, 10, 4, 15, 0);
const local = (h: number, min: number, day = 4, month = 10): string => new Date(2026, month, day, h, min).toISOString();

const offer = (over: Partial<Offer>): Offer => ({
  label: 'Offer', factor: 2, upTo: false, windows: ['claude-7d'],
  startsAt: null, endsAt: null, source: 'manual', ...over,
});

const account = (id: string, offers: Offer[]): AccountConfig => ({
  id,
  provider: 'claude',
  label: id,
  enabled: true,
  authMethod: 'sso',
  session: { sessionKey: null, organizationId: null, capturedAt: null, expiresAt: null },
  partition: `partition-${id}`,
  localInsights: false,
  binaryPath: null,
  subscription: { renewalRule: { type: 'dayOfMonth', day: 1 } },
  workSchedule: { enabled: true, days: { mon: 'full', tue: 'full', wed: 'full', thu: 'full', fri: 'full', sat: 'off', sun: 'off' }, hoursPerDay: 8 },
  offers,
});

test('offerEnded: no end never ends, a past end ends (at the end itself too), a future end does not (#548)', () => {
  assert.equal(offerEnded(offer({ endsAt: null }), NOW), false);
  assert.equal(offerEnded(offer({ endsAt: local(14, 59) }), NOW), true); // one minute before NOW
  assert.equal(offerEnded(offer({ endsAt: local(15, 0) }), NOW), true); // the end itself
  assert.equal(offerEnded(offer({ endsAt: local(15, 1) }), NOW), false);
  assert.equal(offerEnded(offer({ endsAt: local(9, 30, 5) }), NOW), false); // tomorrow
  assert.equal(offerEnded(offer({ endsAt: 'garbage' }), NOW), false);
});

test('dropEndedOffers removes the ended offers and keeps the indexes of the rest (#548)', () => {
  const accounts = [
    account('a', [
      offer({ label: 'kept 0', endsAt: null }),
      offer({ label: 'ended 1', endsAt: local(10, 0, 1) }), // 2026-11-01, past
      offer({ label: 'kept 2', endsAt: local(9, 0, 1, 12) }), // 2026-12-01, future
    ]),
    account('b', [offer({ label: 'ended only', endsAt: local(10, 0, 1, 10) })]), // 2026-10-01, past
  ];
  const out = dropEndedOffers(accounts, NOW);
  // The draft goes out with the ended offers gone: the next save stores this list, and
  // the rows of the remaining offers keep their indexes in the sent document.
  assert.deepEqual(at(out, 0).offers.map((o) => o.label), ['kept 0', 'kept 2']);
  assert.deepEqual(at(out, 1).offers, []);
  // The remaining offers are the same objects, and the input is untouched.
  assert.equal(at(out, 0).offers[0], at(accounts, 0).offers[0]);
  assert.equal(at(accounts, 0).offers.length, 3);
});

test('dropEndedOffers returns the same account objects when nothing has ended (#548)', () => {
  const accounts = [account('a', [offer({ label: 'running' })])];
  const out = dropEndedOffers(accounts, NOW);
  assert.equal(at(out, 0), at(accounts, 0)); // no copy when nothing is dropped
  assert.deepEqual(out.map((a) => a.offers.map((o) => o.label)), [['running']]);
});
