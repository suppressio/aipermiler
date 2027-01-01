import { test } from 'node:test';
import assert from 'node:assert/strict';
import { toPanelSession } from './panelSession';

test('a panel session from the renderer is kept only when well formed (HYP#138)', () => {
  const ok = { view: { accountId: 'a', windowId: null }, overrides: null, closedSections: ['tips-section'] };
  assert.deepEqual(toPanelSession(ok), ok);
  assert.deepEqual(toPanelSession({ ...ok, view: null, closedSections: [1, 'x'], extra: 1 }), { ...ok, view: null, closedSections: ['x'] });
  for (const bad of [null, 'x', {}, { ...ok, view: {} }, { ...ok, view: { accountId: 'a', windowId: 3 } }, { ...ok, overrides: 1 }, { ...ok, closedSections: 'x' }]) {
    assert.equal(toPanelSession(bad), null);
  }
});
