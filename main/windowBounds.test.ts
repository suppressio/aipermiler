// main/windowBounds.test.ts — unit tests for the bounds persistence rule (HYP#138).
// Run with: npm test (builds, then runs `node --test` inside dist/).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { boundsToPersist } from './windowBounds';

const live = { x: 12, y: 34, width: 500, height: 640 };
const stored = { x: 1, y: 2, width: 360, height: 480 };

test('full view persists the live position and size', () => {
  assert.deepEqual(boundsToPersist(live, stored, false), { x: 12, y: 34, width: 500, height: 640 });
});

test('compact view persists only the position, keeping the stored full size', () => {
  assert.deepEqual(boundsToPersist(live, stored, true), { x: 12, y: 34, width: 360, height: 480 });
});

test('compact view does not clobber a stored size when the window was never moved', () => {
  // x/y missing in the store: the live position wins, the size still comes from the store.
  assert.deepEqual(boundsToPersist(live, { width: 360, height: 480 }, true), { x: 12, y: 34, width: 360, height: 480 });
});
