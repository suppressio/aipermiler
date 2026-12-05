// renderer/severity.test.ts — warning colour of today's consumption against today's budget (issue #13).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { todaySeverity } from './severity.js';

test('todaySeverity: red only over budget, orange from the threshold of the budget', () => {
  assert.equal(todaySeverity(4.1, 5, 80), 'caution'); // 82% of the budget, still under it
  assert.equal(todaySeverity(3, 5, 80), 'none');
  assert.equal(todaySeverity(5, 5, 80), 'caution'); // exactly at the budget: not over
  assert.equal(todaySeverity(5.2, 5, 80), 'warning');
  assert.equal(todaySeverity(0.5, 0, 80), 'warning'); // nothing to spend today
  assert.equal(todaySeverity(0, 0, 80), 'none');
});
