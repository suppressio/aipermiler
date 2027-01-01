// renderer/dates.test.ts — local day keys of the daily history.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { localDateKey, localDateTimeToRfc3339, parseDateKey, rfc3339ToLocalDateTime } from './dates.js';

test('localDateKey uses the local day, also right after local midnight', () => {
  assert.equal(localDateKey(new Date(2026, 9, 1, 0, 30)), '2026-10-01');
  assert.equal(localDateKey(new Date(2026, 0, 5, 23, 59)), '2026-01-05');
});

test('parseDateKey returns local midnight of the key (round trip)', () => {
  const date = parseDateKey('2026-10-01');
  assert.equal(date.getFullYear(), 2026);
  assert.equal(date.getMonth(), 9);
  assert.equal(date.getDate(), 1);
  assert.equal(date.getHours(), 0);
  assert.equal(localDateKey(date), '2026-10-01');
});

// The offer date inputs of Settings (#548): a datetime-local value is local time, the
// service's document takes RFC 3339. The round trip is exact also across a DST change:
// both directions work on the local calendar fields, never on UTC slices.
test('localDateTimeToRfc3339 and back: empty, valid, invalid (#548)', () => {
  assert.equal(localDateTimeToRfc3339(''), null);
  assert.equal(localDateTimeToRfc3339('not a date'), null);
  assert.equal(localDateTimeToRfc3339('2026-02-30T10:00'), null); // no Feb 30
  const rfc = localDateTimeToRfc3339('2026-11-04T15:30');
  assert.ok(rfc !== null && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/.test(rfc), `rfc = ${String(rfc)}`);
  // The instant is the local calendar time the Date resolves to, whatever the zone.
  assert.equal(new Date(rfc).getTime(), new Date(2026, 10, 4, 15, 30).getTime());
  assert.equal(rfc3339ToLocalDateTime(rfc), '2026-11-04T15:30');
  assert.equal(rfc3339ToLocalDateTime(null), '');
  assert.equal(rfc3339ToLocalDateTime(''), '');
  assert.equal(rfc3339ToLocalDateTime('garbage'), '');
});

test('the datetime-local round trip is exact across a DST change (#548)', () => {
  // Europe/Rome changes to summer time on 2026-03-29 at 02:00 (offset +1 → +2); the
  // test runs in the machine's zone, so both sides of a change are covered by picking
  // instants whose local offset differs (whatever the zone is, the round trip must hold).
  const samples = ['2026-03-29T01:30', '2026-03-29T03:30', '2026-10-25T02:30', '2026-11-01T01:30', '2026-06-15T12:00'];
  for (const local of samples) {
    const rfc = localDateTimeToRfc3339(local);
    assert.ok(rfc !== null, local);
    assert.equal(rfc3339ToLocalDateTime(rfc), local, `round trip of ${local} via ${rfc}`);
  }
  // The two sides of the change are different instants than two wall-clock hours apart:
  // each local time maps to the instant the Date resolves it to, and reads back as itself.
  const before = localDateTimeToRfc3339('2026-03-29T01:30');
  const after = localDateTimeToRfc3339('2026-03-29T03:30');
  assert.ok(before !== null && after !== null);
  const expectedDiff = new Date(2026, 2, 29, 3, 30).getTime() - new Date(2026, 2, 29, 1, 30).getTime();
  assert.equal(new Date(after).getTime() - new Date(before).getTime(), expectedDiff);
  assert.equal(rfc3339ToLocalDateTime(before), '2026-03-29T01:30');
  assert.equal(rfc3339ToLocalDateTime(after), '2026-03-29T03:30');
});

// A time that does not exist (02:30 on the spring DST night in Europe/Rome, where
// 02:00 jumps to 03:00) resolves to a valid instant at or after the gap, never before
// it, and reads back as a real local time (#548 review: toISOString, not a hand-built
// offset, which put 02:30 at 01:30).
test('a nonexistent local time lands at or after the DST gap (#548)', () => {
  const rfc = localDateTimeToRfc3339('2026-03-29T02:30');
  assert.ok(rfc !== null);
  const resolved = new Date(2026, 2, 29, 2, 30);
  assert.equal(new Date(rfc).getTime(), resolved.getTime()); // the instant the Date resolves to
  if (resolved.getHours() !== 2) { // the machine's zone really has the gap at 02:30
    assert.ok(new Date(rfc).getTime() >= new Date(2026, 2, 29, 3, 0).getTime(), `${rfc} is before the gap`);
    assert.equal(rfc3339ToLocalDateTime(rfc), '2026-03-29T03:30');
  }
});
