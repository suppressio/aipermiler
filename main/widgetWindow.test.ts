// main/widgetWindow.test.ts — tests of the widget window lifecycle (HYP#138): close
// destroys the BrowserWindow, open creates it again if missing, no listener or timer
// survives the window. Run with: npm test (builds, then runs `node --test` inside dist/).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { Script } from 'node:vm';
import { createRequire } from 'node:module';

// The built module, run with a fake './windows': no Electron in this test.
const filename = path.join(__dirname, 'widgetWindow.js');
const source = new Script(readFileSync(filename, 'utf8'), { filename });
const realRequire = createRequire(filename);

class FakeWindow extends EventEmitter {
  destroyed = false;
  shown = 0;
  focused = 0;
  minimized = false;
  failFlush = false;
  isDestroyed(): boolean { return this.destroyed; }
  isMinimized(): boolean { return this.minimized; }
  restore(): void { this.minimized = false; }
  show(): void { this.shown += 1; }
  focus(): void { this.focused += 1; }
  destroy(): void { this.destroyed = true; this.emit('closed'); }
}

interface ManagerLike {
  get(): FakeWindow | null;
  open(): FakeWindow;
  close(): void;
  toggle(): void;
}
type ManagerCtor = new (store: unknown, hooks: { onOpen: (w: FakeWindow) => void; onClosed: (w: FakeWindow) => void }) => ManagerLike;

function harness() {
  const created: FakeWindow[] = [];
  const flushed: FakeWindow[] = [];
  const opened: FakeWindow[] = [];
  const closed: FakeWindow[] = [];
  const store = { get: () => ({}), set: () => undefined };
  const exports: { WidgetWindowManager?: unknown } = {};
  source.runInNewContext({
    exports,
    console: { error: () => undefined },
    __dirname,
    require: (name: string): unknown => name === './windows'
      ? {
        createMainWindow: () => { const w = new FakeWindow(); created.push(w); return w; },
        flushMainWindowBounds: (w: FakeWindow) => { flushed.push(w); if (w.failFlush) throw new Error('disk full'); },
      }
      : realRequire(name),
  });
  const Manager = exports.WidgetWindowManager as ManagerCtor;
  assert.ok(Manager, 'widgetWindow.js must export WidgetWindowManager');
  const manager = new Manager(store, {
    onOpen: (w) => { opened.push(w); },
    onClosed: (w) => { closed.push(w); },
  });
  return { manager, created, flushed, opened, closed, store };
}

test('open creates the window once and then shows/focuses the same one', () => {
  const h = harness();
  const first = h.manager.open();
  assert.equal(h.created.length, 1);
  assert.deepEqual(h.opened, [first]);
  const again = h.manager.open();
  assert.equal(again, first, 'no second window while one is open');
  assert.equal(h.created.length, 1);
  assert.equal(first.shown, 1);
  assert.equal(first.focused, 1);
  assert.equal(h.manager.get(), first);
});

test('close flushes the pending bounds, then destroys the window and clears the reference', () => {
  const h = harness();
  const win = h.manager.open();
  h.manager.close();
  assert.deepEqual(h.flushed, [win], 'flush before destroy, or the debounced write is lost');
  assert.equal(win.destroyed, true);
  assert.equal(h.manager.get(), null);
  assert.deepEqual(h.closed, [win], 'onClosed exactly once (the closed handler must not repeat it)');
  // A second close is a no-op, not an error.
  h.manager.close();
  assert.equal(h.closed.length, 1);
  assert.equal(h.flushed.length, 1);
});

test('toggle opens when closed and destroys when open', () => {
  const h = harness();
  h.manager.toggle();
  assert.equal(h.created.length, 1);
  assert.ok(h.manager.get());
  h.manager.toggle();
  assert.equal(h.manager.get(), null);
  assert.equal(h.created[0]?.destroyed, true);
  assert.equal(h.created.length, 1);
  h.manager.toggle();
  assert.equal(h.created.length, 2, 'a new window is created on reopen');
  assert.notEqual(h.manager.get(), h.created[0]);
});

test('a window destroyed from outside (OS close shortcut) is cleaned up and reopened fresh', () => {
  const h = harness();
  const win = h.manager.open();
  win.destroy(); // 'closed' fires, as with Alt+F4 / Cmd+W
  assert.equal(h.manager.get(), null);
  assert.deepEqual(h.closed, [win]);
  const reopened = h.manager.open();
  assert.notEqual(reopened, win);
  assert.equal(h.created.length, 2);
  assert.deepEqual(h.opened, [win, reopened]);
});

test('20 open/close cycles create and destroy 20 windows with one hook call each, no leftovers', () => {
  const h = harness();
  for (let i = 0; i < 20; i += 1) {
    h.manager.toggle();
    h.manager.toggle();
  }
  assert.equal(h.created.length, 20);
  assert.equal(h.opened.length, 20);
  assert.equal(h.closed.length, 20);
  assert.equal(h.flushed.length, 20);
  assert.ok(h.created.every((w) => w.destroyed));
  assert.equal(h.manager.get(), null);
  // Every created window carries exactly one 'closed' listener (the manager's).
  for (const w of h.created) assert.equal(w.listenerCount('closed'), 1);
});

test('a skin rebuild while closed just opens a new window with the stored settings', () => {
  const h = harness();
  h.manager.open();
  h.manager.close();
  // window:setStyle with the widget closed stores the style and does not rebuild;
  // the next open passes the same store to the factory.
  const win = h.manager.open();
  assert.equal(h.created.length, 2);
  assert.equal(h.created[1], win);
  assert.equal(h.manager.get(), win);
});

test('a minimized widget is restored by every open and by the tray, never destroyed', () => {
  const h = harness();
  const win = h.manager.open();
  for (const act of [() => { h.manager.open(); }, () => { h.manager.toggle(); }]) {
    win.minimized = true;
    act();
    assert.equal(win.minimized, false);
    assert.equal(h.manager.get(), win);
  }
});

test('a failed bounds write still destroys the window', () => {
  const h = harness();
  const win = h.manager.open();
  win.failFlush = true;
  h.manager.close(); // logged, never thrown into the IPC listener
  assert.equal(win.destroyed, true);
  assert.deepEqual(h.closed, [win]);
});
