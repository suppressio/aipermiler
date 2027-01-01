import { test } from 'node:test';
import assert from 'node:assert/strict';
import { requirePanelSession } from './panelSession';

test('a panel session from the renderer is kept only when well formed (HYP#138)', () => {
  const ok = { view: { accountId: 'a', windowId: null }, selection: '{"mode":"auto"}', closedSections: ['tips-section'] };
  assert.deepEqual(requirePanelSession(ok), ok);
  assert.deepEqual(requirePanelSession({ ...ok, view: null, closedSections: [1, 'x'], extra: 1 }), { ...ok, view: null, closedSections: ['x'] });
  for (const bad of [null, 'x', {}, { ...ok, view: {} }, { ...ok, view: { accountId: 'a', windowId: 3 } }, { ...ok, selection: 1 }, { ...ok, closedSections: 'x' }]) {
    assert.throws(() => requirePanelSession(bad), /Panel session/);
  }
});
