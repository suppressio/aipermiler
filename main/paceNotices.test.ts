import { test } from 'node:test';
import assert from 'node:assert/strict';
import { paceNotices, type NoticeWindow, type PaceNoticeState } from './paceNotices';

const RESET = '2026-11-08T09:00:00Z';
const NOW = new Date('2026-11-04T10:00:00Z');

function weekly(step: number | null, underuse: { unused: number; left: number } | null = null, resetsAt = RESET): NoticeWindow {
  return {
    accountId: 'claude',
    windowId: 'weekly',
    rollingHours: false,
    resetsAt,
    overuse: step === null ? null : { step, projection: 115 + step * 10, runsOutDay: '2026-11-06', runsOutAt: null },
    underuse,
    almostOut: false,
    used: 60,
  };
}

function fiveHour(step: number | null, resetsAt: string): NoticeWindow {
  return {
    accountId: 'claude',
    windowId: 'five_hour',
    rollingHours: true,
    resetsAt,
    overuse: step === null ? null : { step, projection: 115 + step * 10, runsOutDay: null, runsOutAt: '2026-11-04T11:00:00Z' },
    underuse: null,
    almostOut: false,
    used: 60,
  };
}

// One read after another, the state carried between them: the steps notified.
function run(reads: { window: NoticeWindow; day: string; now?: Date }[], level: 'off' | 'excess' | 'all' = 'all'): (number | 'under' | 'out')[][] {
  let state: Record<string, PaceNoticeState> = {};
  return reads.map(({ window, day, now }) => {
    const out = paceNotices([window], state, level, day, now ?? NOW);
    state = out.state;
    return out.notices.map((n) => (n.kind === 'overuse' ? n.overuse.step : n.kind === 'underuse' ? 'under' : 'out'));
  });
}

test('NF-1 a first over-use is notified', () => {
  assert.deepEqual(run([{ window: weekly(0), day: '2026-11-04' }]), [[0]]);
});

test('NF-2 the same step is notified once', () => {
  assert.deepEqual(run([{ window: weekly(0), day: '2026-11-04' }, { window: weekly(0), day: '2026-11-04' }, { window: weekly(0), day: '2026-11-05' }]), [[0], [], []]);
});

test('NF-3 a day-based window gets one over-use a day; the higher step waits for the next day', () => {
  assert.deepEqual(run([{ window: weekly(0), day: '2026-11-04' }, { window: weekly(1), day: '2026-11-04' }, { window: weekly(1), day: '2026-11-05' }]), [[0], [], [1]]);
});

test('NF-4 under 115 the window starts over', () => {
  assert.deepEqual(run([{ window: weekly(1), day: '2026-11-04' }, { window: weekly(null), day: '2026-11-05' }, { window: weekly(0), day: '2026-11-06' }]), [[1], [], [0]]);
});

test('NF-5 a rolling-hours window gets every step, the same step once', () => {
  const reset = '2026-11-04T13:00:00Z';
  assert.deepEqual(run([
    { window: fiveHour(0, reset), day: '2026-11-04' },
    { window: fiveHour(1, reset), day: '2026-11-04' },
    { window: fiveHour(1, reset), day: '2026-11-04' },
  ]), [[0], [1], []]);
});

test('NF-6 a new rolling-hours window (another reset) starts over', () => {
  assert.deepEqual(run([
    { window: fiveHour(0, '2026-11-04T13:00:00Z'), day: '2026-11-04' },
    { window: fiveHour(0, '2026-11-04T18:00:00Z'), day: '2026-11-04', now: new Date('2026-11-04T14:00:00Z') },
  ]), [[0], [0]]);
});

test('NF-7 an under-use is notified once per window and period', () => {
  const under = { unused: 21, left: 50 };
  assert.deepEqual(run([
    { window: weekly(null, under), day: '2026-11-22' },
    { window: weekly(null, under), day: '2026-11-23' },
    { window: weekly(null, under, '2026-11-15T09:00:00Z'), day: '2026-11-23', now: new Date('2026-11-10T10:00:00Z') },
  ]), [['under'], [], ['under']]);
});

test('NF-8 level Excess only: no under-use, the over-use still', () => {
  assert.deepEqual(run([{ window: weekly(null, { unused: 21, left: 50 }), day: '2026-11-22' }, { window: weekly(0), day: '2026-11-22' }], 'excess'), [[], [0]]);
});

test('NF-9 level Off: nothing', () => {
  assert.deepEqual(run([{ window: { ...weekly(0, { unused: 21, left: 50 }), almostOut: true, used: 98 }, day: '2026-11-04' }], 'off'), [[]]);
});

test('NF-10 almost out is said once per window and period, also at level Excess only', () => {
  const reset = '2026-11-04T13:00:00Z';
  assert.deepEqual(run([
    { window: { ...fiveHour(null, reset), almostOut: true, used: 98 }, day: '2026-11-04' },
    { window: { ...fiveHour(null, reset), almostOut: true, used: 99 }, day: '2026-11-04' },
  ], 'excess'), [['out'], []]);
});

test('NF-11 a new period (another reset) says almost out again', () => {
  assert.deepEqual(run([
    { window: { ...fiveHour(null, '2026-11-04T13:00:00Z'), almostOut: true, used: 98 }, day: '2026-11-04' },
    { window: { ...fiveHour(null, '2026-11-04T18:00:00Z'), almostOut: true, used: 98.5 }, day: '2026-11-04', now: new Date('2026-11-04T14:00:00Z') },
  ]), [['out'], ['out']]);
});

test('an entry is dropped once its reset has passed', () => {
  const first = paceNotices([fiveHour(0, '2026-11-04T13:00:00Z')], {}, 'all', '2026-11-04', NOW);
  assert.equal(Object.keys(first.state).length, 1);
  const later = paceNotices([], first.state, 'all', '2026-11-04', new Date('2026-11-04T13:00:01Z'));
  assert.deepEqual(later.state, {});
});

test('a window without a reset has no notices: its period cannot be told apart', () => {
  const out = paceNotices([weekly(2, null, '')], {}, 'all', '2026-11-04', NOW);
  assert.deepEqual(out.notices, []);
});
