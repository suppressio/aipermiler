// main/windows.test.ts — when the widget's bounds are written (HYP#138). The built module
// runs with a fake electron.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { Script } from 'node:vm';
import { DEFAULTS } from '../store/defaults';

const filename = path.join(__dirname, 'windows.js');
const source = new Script(readFileSync(filename, 'utf8'), { filename });
const realRequire = createRequire(filename);

class FakeWindow extends EventEmitter {
  bounds = { x: 10, y: 20, width: 400, height: 500 };
  isDestroyed(): boolean { return false; }
  getBounds(): typeof this.bounds { return { ...this.bounds, x: -32000, y: -32000 }; } // minimized, on Windows
  getNormalBounds(): typeof this.bounds { return this.bounds; }
  setMenuBarVisibility(): void { /* not under test */ }
  loadFile(): Promise<void> { return Promise.resolve(); }
}

test('closing writes the bounds of a pending move, and nothing when the widget has not moved', () => {
  const ui = structuredClone(DEFAULTS.ui);
  const writes: unknown[] = [];
  const store = { get: () => ui, set: (key: string, value: unknown) => { writes.push([key, value]); } };
  const exports: { createMainWindow?: (s: unknown) => FakeWindow; flushMainWindowBounds?: (w: FakeWindow, s: unknown) => void } = {};
  let pending = 0;
  source.runInNewContext({
    exports, console, __dirname,
    setTimeout: () => { pending += 1; return pending; },
    clearTimeout: () => { pending -= 1; },
    require: (name: string): unknown => name === 'electron' ? { BrowserWindow: FakeWindow, screen: {} } : realRequire(name),
  });
  assert.ok(exports.createMainWindow && exports.flushMainWindowBounds);
  const win = exports.createMainWindow(store);
  exports.flushMainWindowBounds(win, store);
  win.emit('close');
  assert.deepEqual(writes, [], 'a widget never moved keeps no position, so it opens centred');
  win.emit('move');
  exports.flushMainWindowBounds(win, store);
  win.emit('close');
  assert.equal(JSON.stringify(writes), JSON.stringify([['ui.bounds', win.bounds]]), 'written once, before the debounce');
  assert.equal(pending, 0);
});
