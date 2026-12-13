// tests/linuxIcons.test.ts — the Linux launcher entry finds its icon (HYP#455).
// `Icon=aipermiler` is looked up in the hicolor theme, whose index has no
// 1024x1024 directory: a single 1024 px icon is never found. electron-builder
// installs one icon per size when linux.icon names a folder of NxN.png files.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';

// Compiled test: dist/tests/ → project root two levels up.
const ROOT = path.join(__dirname, '..', '..');

interface PackageJson {
  build?: { linux?: { icon?: unknown } };
}

const pkg = JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8')) as PackageJson;

test('linux.icon names the folder of sized icons', () => {
  assert.equal(pkg.build?.linux?.icon, 'build/icons');
});

test('the folder holds the standard hicolor sizes', () => {
  const files = fs.readdirSync(path.join(ROOT, 'build', 'icons'));
  for (const size of [16, 32, 48, 64, 128, 256, 512]) {
    assert.ok(files.includes(`${String(size)}x${String(size)}.png`), `${String(size)}x${String(size)}.png`);
  }
});
