// renderer/paceScale.test.ts — two-sided pace colour scale (HYP#65, docs/PACING.md §3.18).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { paceTone, markerPosition, extrapolatedTone, paceHintKey } from './paceScale.js';

test('paceTone: neutral on the ideal', () => {
  assert.deepEqual(paceTone(60, 60), { side: null, near: 0, far: 0 });
});

test('paceTone over the ideal: orange by 2.5 points, full red from 5', () => {
  assert.deepEqual(paceTone(61.25, 60), { side: 'over', near: 0.5, far: 0 });
  assert.deepEqual(paceTone(62.5, 60), { side: 'over', near: 1, far: 0 });
  assert.deepEqual(paceTone(63.75, 60), { side: 'over', near: 1, far: 0.5 });
  assert.deepEqual(paceTone(65, 60), { side: 'over', near: 1, far: 1 });
  assert.deepEqual(paceTone(109.8, 100), { side: 'over', near: 1, far: 1 }); // beyond: still full red
});

test('paceTone under the ideal: blue by 2.5 points, full violet from 5', () => {
  assert.deepEqual(paceTone(57.5, 60), { side: 'under', near: 1, far: 0 });
  assert.deepEqual(paceTone(55, 60), { side: 'under', near: 1, far: 1 });
  assert.deepEqual(paceTone(21, 100), { side: 'under', near: 1, far: 1 });
});

test('paceTone: no colour without a value or an ideal', () => {
  assert.equal(paceTone(null, 60), null);
  assert.equal(paceTone(60, null), null);
  assert.equal(paceTone(undefined, 60), null);
  assert.equal(paceTone(Number.NaN, 60), null);
});

test('markerPosition: the ideal on a 0-100 bar, hidden without one', () => {
  assert.equal(markerPosition(46.4), 46.4);
  assert.equal(markerPosition(0), 0);
  assert.equal(markerPosition(120), 100);
  assert.equal(markerPosition(null), null);
});

test('extrapolatedTone: Pace and Projection carry no colour while preliminary (§3.13, D-3.30, #437)', () => {
  // A weekly window started on a weekend: 858% after 0.12 working units, preliminary.
  assert.equal(extrapolatedTone(858, true), null);
  assert.deepEqual(extrapolatedTone(858, false), { side: 'over', near: 1, far: 1 });
  assert.deepEqual(extrapolatedTone(100, false), { side: null, near: 0, far: 0 });
  assert.equal(extrapolatedTone(null, false), null);
});

test('paceHintKey: a preliminary Pace says so, like the Projection (#437)', () => {
  assert.equal(paceHintKey(858, false, true), 'widget.metric.preliminary');
  assert.equal(paceHintKey(120, false, false), 'widget.metric.paceHint');
  assert.equal(paceHintKey(null, true, false), 'widget.metric.paceNegligible');
  assert.equal(paceHintKey(null, false, true), null);
});
