// store/fileStore.test.ts — Electron's settings file (store/fileStore.ts, HYP#463): plain
// owner-only JSON written atomically, and the one-time read of the file electron-store 8
// encrypted.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { openFileStore } from './fileStore';

// Compiled test: dist/store/ → project root two levels up.
const ROOT = path.join(__dirname, '..', '..');
const TESTDATA = path.join(ROOT, 'scripts', 'migrate-core-store', 'testdata');
// The development key electron-store 8 encrypted the file with (store/index.ts).
const KEY = 'dev-only-placeholder-change-before-release';

interface Settings { ui: { language: string; compact: boolean }; accounts: unknown[] }
const DEFAULTS: Settings = { ui: { language: 'en', compact: false }, accounts: [] };

// A small stand-in for store/normalize.ts: defaults under whatever the file holds.
function normalize(raw: unknown): Settings {
  const r = (typeof raw === 'object' && raw !== null ? raw : {}) as Partial<Settings>;
  return { ui: { ...DEFAULTS.ui, ...r.ui }, accounts: Array.isArray(r.accounts) ? r.accounts : [] };
}

function tempFile(): string {
  return path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-filestore-')), 'aipermiler-config.json');
}

function open(file: string, warnings: string[] = []) {
  return openFileStore<Settings>({ file, legacyKey: KEY, normalize, warn: (m) => warnings.push(m) });
}

const mode = (file: string): number => fs.statSync(file).mode & 0o777;
const onDisk = (file: string): unknown => JSON.parse(fs.readFileSync(file, 'utf8'));

test('fileStore: a missing file starts from the defaults and is written as plain owner-only JSON', () => {
  const file = tempFile();
  const store = open(file);
  assert.deepEqual(store.store, DEFAULTS);
  assert.deepEqual(onDisk(file), DEFAULTS);
  if (process.platform !== 'win32') assert.equal(mode(file), 0o600);
});

test('fileStore: set by key and by one dotted level, read back after reopening', () => {
  const file = tempFile();
  const store = open(file);
  store.set('accounts', [{ id: 'a' }]);
  store.set('ui.compact', true);
  assert.equal(store.get('ui').compact, true);
  const again = open(file);
  assert.deepEqual(again.store, { ui: { language: 'en', compact: true }, accounts: [{ id: 'a' }] });
  store.store = { ...DEFAULTS, ui: { language: 'it', compact: false } };
  assert.equal(open(file).get('ui').language, 'it');
});

test('fileStore: values read are copies, so changing one changes nothing until set', () => {
  const store = open(tempFile());
  store.get('ui').compact = true;
  store.store.accounts.push({ id: 'x' });
  assert.deepEqual(store.store, DEFAULTS);
});

test('fileStore: a write leaves no temporary file behind and keeps the mode owner-only', () => {
  const file = tempFile();
  fs.writeFileSync(file, JSON.stringify(DEFAULTS), { mode: 0o644 });
  const store = open(file);
  store.set('ui.language', 'it');
  assert.deepEqual(fs.readdirSync(path.dirname(file)), [path.basename(file)]);
  if (process.platform !== 'win32') assert.equal(mode(file), 0o600);
});

test('fileStore: a file electron-store 8 encrypted is read once and rewritten as plain JSON, whatever the IV', () => {
  const expected = normalize(JSON.parse(fs.readFileSync(path.join(TESTDATA, 'settings.json'), 'utf8')));
  for (const name of ['ascii', 'valid-multibyte', 'truncated-3byte', 'all-invalid', 'new-salt-pads']) {
    const file = tempFile();
    fs.copyFileSync(path.join(TESTDATA, `iv-${name}.bin`), file);
    const warnings: string[] = [];
    const store = open(file, warnings);
    if (name === 'new-salt-pads') {
      // Written with other settings: the point is only that it opens.
      assert.equal(store.get('ui').language, 'en', name);
    } else {
      assert.deepEqual(store.store, expected, name);
    }
    assert.deepEqual(onDisk(file), store.store, `${name}: rewritten as plain JSON`);
    if (process.platform !== 'win32') assert.equal(mode(file), 0o600, name);
    assert.deepEqual(warnings, [], name);
  }
});

test('fileStore: plain JSON with a colon at byte 16 is read as JSON, not as an encrypted file', () => {
  const file = tempFile();
  const text = '{\n\t"diagnostics": {},\n\t"ui": {"language": "it"}\n}';
  assert.equal(text[16], ':');
  fs.writeFileSync(file, text);
  assert.equal(open(file).get('ui').language, 'it');
});

test('fileStore: an unreadable file is kept aside and the app starts from the defaults, with a warning', () => {
  for (const content of [Buffer.from('{ not json'), Buffer.concat([Buffer.alloc(16, 7), Buffer.from(':'), Buffer.alloc(32, 9)])]) {
    const file = tempFile();
    fs.writeFileSync(file, content);
    const warnings: string[] = [];
    const store = open(file, warnings);
    assert.deepEqual(store.store, DEFAULTS);
    assert.equal(warnings.length, 1);
    const kept = fs.readdirSync(path.dirname(file)).filter((f) => f.startsWith('aipermiler-config.json.unreadable-'));
    assert.equal(kept.length, 1);
    assert.deepEqual(fs.readFileSync(path.join(path.dirname(file), kept[0] ?? '')), content);
  }
});

test('fileStore: two app instances on one file keep each other\'s writes (each set reads the file first)', () => {
  const file = tempFile();
  const a = open(file);
  const b = open(file);
  a.set('ui.language', 'it');
  b.set('ui.compact', true);
  a.set('accounts', [{ id: 'a' }]);
  assert.deepEqual(open(file).store, { ui: { language: 'it', compact: true }, accounts: [{ id: 'a' }] });
});

test('fileStore: a failed write throws, leaves memory and disk as they were and no temporary file', () => {
  if (process.platform === 'win32') return; // a read-only folder is a POSIX permission
  const file = tempFile();
  const store = open(file);
  const dir = path.dirname(file);
  fs.chmodSync(dir, 0o500);
  try {
    assert.throws(() => { store.set('ui.compact', true); });
    assert.throws(() => { store.store = { ...DEFAULTS, accounts: [1] }; });
  } finally {
    fs.chmodSync(dir, 0o700);
  }
  assert.deepEqual(store.store, DEFAULTS);
  assert.deepEqual(onDisk(file), DEFAULTS);
  assert.deepEqual(fs.readdirSync(dir), [path.basename(file)]);
});

test('fileStore: the unreadable-file warning names the file kept aside, not its full path', () => {
  const file = tempFile();
  fs.writeFileSync(file, '{ not json');
  const warnings: string[] = [];
  open(file, warnings);
  assert.equal(warnings.length, 1);
  assert.match(warnings[0] ?? '', /aipermiler-config\.json\.unreadable-/);
  assert.ok(!(warnings[0] ?? '').includes(path.dirname(file)), 'no folder in the warning');
});

test('fileStore: reads come from the file, so an instance sees the other\'s writes and a whole-store write keeps them', () => {
  const file = tempFile();
  const a = open(file);
  const b = open(file);
  a.set('ui.language', 'it');
  assert.equal(b.get('ui').language, 'it');
  b.set('ui', { ...b.get('ui'), compact: true });
  a.store = { ...a.store, accounts: [{ id: 'a' }] };
  assert.deepEqual(open(file).store, { ui: { language: 'it', compact: true }, accounts: [{ id: 'a' }] });
});

test('fileStore: a file damaged after opening is read from memory, and the next write replaces it', () => {
  const file = tempFile();
  const store = open(file);
  store.set('ui.language', 'it');
  fs.writeFileSync(file, '{ damaged');
  assert.equal(store.get('ui').language, 'it');
  store.set('ui.compact', true);
  assert.deepEqual(onDisk(file), { ui: { language: 'it', compact: true }, accounts: [] });
});
