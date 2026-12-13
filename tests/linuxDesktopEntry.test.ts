// tests/linuxDesktopEntry.test.ts — the Linux window is tied to its launcher entry (HYP#205).
// Electron takes the window's app_id / WM_CLASS from package.json `desktopName`;
// electron-builder writes it as StartupWMClass and, with linux.syncDesktopName,
// names the installed .desktop file after it. The AppStream <launchable> must
// name the same file.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';

// Compiled test: dist/tests/ → project root two levels up.
const ROOT = path.join(__dirname, '..', '..');

interface PackageJson {
  desktopName?: unknown;
  build?: { linux?: { syncDesktopName?: unknown; desktop?: { entry?: Record<string, unknown> } } };
}

const pkg = JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8')) as PackageJson;
const metainfo = fs.readFileSync(
  path.join(ROOT, 'build', 'linux', 'com.suppressio.aipermiler.metainfo.xml'),
  'utf8',
);

test('package.json sets desktopName and syncs the .desktop file name to it', () => {
  assert.equal(pkg.desktopName, 'com.suppressio.aipermiler.desktop');
  assert.equal(pkg.build?.linux?.syncDesktopName, true);
});

test('no hand-written StartupWMClass overrides the one derived from desktopName', () => {
  assert.equal(pkg.build?.linux?.desktop?.entry?.['StartupWMClass'], undefined);
});

test('the AppStream launchable names the installed .desktop file', () => {
  const launchable = /<launchable type="desktop-id">([^<]+)<\/launchable>/.exec(metainfo);
  assert.ok(launchable, 'metainfo has a desktop-id launchable');
  assert.equal(launchable[1], pkg.desktopName);
});
