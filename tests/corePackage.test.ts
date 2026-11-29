// tests/corePackage.test.ts — the Linux core package and tarball (#373), built by
// scripts/build-core-package.js with dpkg-deb from a stand-in binary, then inspected.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

// Compiled test: dist/tests/ → project root two levels up.
const ROOT = path.join(__dirname, '..', '..');

interface CorePackage {
  debVersion(version: string): string;
  debArch(arch: string): string;
  buildCoreDeb(options: { binary: string; version: string; arch: string; outDir: string }): string;
  buildCoreTarball(options: { binary: string; version: string; arch: string; outDir: string }): string;
  buildCompleteDeb(options: { appDeb: string; binary: string; version: string; arch: string; firstServiceVersion?: string }): string;
  FIRST_COMPLETE_VERSION: string;
}
// eslint-disable-next-line @typescript-eslint/no-require-imports
const pkg = require(path.join(ROOT, 'scripts', 'build-core-package.js')) as CorePackage;

const hasDpkg = ((): boolean => {
  try {
    execFileSync('dpkg-deb', ['--version'], { stdio: 'ignore' });
    return true;
  } catch {
    return false;
  }
})();

function standIn(): { dir: string; binary: string } {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'core-pkg-'));
  const binary = path.join(dir, 'aipermiler-core');
  fs.writeFileSync(binary, '#!/bin/sh\necho stand-in\n', { mode: 0o644 });
  return { dir, binary };
}

test('Debian version and architecture', () => {
  assert.equal(pkg.debVersion('0.7.0'), '0.7.0');
  assert.equal(pkg.debVersion('0.7.0-beta'), '0.7.0~beta');
  assert.equal(pkg.debVersion('0.7.0-beta.dev.12'), '0.7.0~beta.dev.12');
  assert.equal(pkg.debArch('x64'), 'amd64');
  assert.equal(pkg.debArch('arm64'), 'arm64');
  assert.throws(() => pkg.debArch('ia32'));
});

test('core .deb: binary in PATH, the user unit, maintainer scripts, no app', { skip: !hasDpkg && 'dpkg-deb not installed' }, () => {
  const { dir, binary } = standIn();
  const deb = pkg.buildCoreDeb({ binary, version: '0.7.0-beta', arch: 'x64', outDir: dir });
  // #386: no `_amd64.deb` in the name, so the 0.6.7 in-app update never takes it.
  assert.equal(path.basename(deb), 'aipermiler-core-0.7.0-beta-linux-amd64.deb');
  const field = (name: string): string => execFileSync('dpkg-deb', ['-f', deb, name], { encoding: 'utf8' }).trim();
  assert.equal(field('Package'), 'aipermiler-core');
  assert.equal(field('Version'), '0.7.0~beta');
  assert.equal(field('Architecture'), 'amd64');
  const files = execFileSync('dpkg-deb', ['-c', deb], { encoding: 'utf8' });
  assert.match(files, /^-rwxr-xr-x root\/root .* \.\/usr\/bin\/aipermiler-core$/m);
  assert.match(files, /^-rw-r--r-- root\/root .* \.\/usr\/lib\/systemd\/user\/aipermiler-core\.service$/m);
  assert.match(files, /\.\/usr\/share\/doc\/aipermiler-core\/copyright$/m);
  assert.doesNotMatch(files, /\/opt\/|\/usr\/bin\/aipermiler$/m);
  assert.doesNotMatch(files, /^[d-]....w..../m);
  const unit = execFileSync('sh', ['-c', `dpkg-deb --fsys-tarfile "${deb}" | tar -xOf - ./usr/lib/systemd/user/aipermiler-core.service`], { encoding: 'utf8' });
  assert.equal(unit, fs.readFileSync(path.join(ROOT, 'build', 'linux', 'aipermiler-core.service'), 'utf8'));
  const control = path.join(dir, 'control');
  execFileSync('dpkg-deb', ['-e', deb, control]);
  for (const script of ['postinst', 'prerm']) {
    const file = path.join(control, script);
    assert.equal(fs.statSync(file).mode & 0o777, 0o755, script);
    execFileSync('sh', ['-n', file]);
  }
});

// The Linux tarball's file modes and `tar` options are Unix ones: not built on Windows.
test('core tarball: the binary, the licence and how to install it', { skip: process.platform === 'win32' && 'Linux package' }, () => {
  const { dir, binary } = standIn();
  const tarball = pkg.buildCoreTarball({ binary, version: '0.7.0-beta', arch: 'x64', outDir: dir });
  assert.equal(path.basename(tarball), 'aipermiler-core-0.7.0-beta-linux-x64.tar.gz');
  const listing = execFileSync('tar', ['-tvzf', tarball], { encoding: 'utf8' });
  assert.match(listing, /^-rwxr-xr-x .* aipermiler-core-0\.7\.0-beta-linux-x64\/aipermiler-core$/m);
  assert.match(listing, /aipermiler-core-0\.7\.0-beta-linux-x64\/LICENSE$/m);
  assert.match(listing, /aipermiler-core-0\.7\.0-beta-linux-x64\/INSTALL\.txt$/m);
  const install = execFileSync('tar', ['-xOzf', tarball, 'aipermiler-core-0.7.0-beta-linux-x64/INSTALL.txt'], { encoding: 'utf8' });
  assert.match(install, /aipermiler-core service install/);
});

// A stand-in for electron-builder's app .deb: control, its bash postinst/postrm, the app.
function standInAppDeb(dir: string): string {
  const tree = path.join(dir, 'app-root');
  fs.mkdirSync(path.join(tree, 'DEBIAN'), { recursive: true });
  fs.mkdirSync(path.join(tree, 'opt', 'AIpermiler'), { recursive: true });
  fs.writeFileSync(path.join(tree, 'opt', 'AIpermiler', 'aipermiler'), '#!/bin/sh\n', { mode: 0o755 });
  fs.writeFileSync(path.join(tree, 'DEBIAN', 'control'), [
    'Package: aipermiler', 'Version: 0.7.0~beta', 'Architecture: amd64', 'Maintainer: test <t@example.org>',
    'Installed-Size: 100', 'Depends: libgtk-3-0, libnss3', 'Description: ', '  the app', '',
  ].join('\n'));
  fs.writeFileSync(path.join(tree, 'DEBIAN', 'postinst'), '#!/bin/bash\n\nif [[ -d /opt ]]; then echo app-postinst; fi\n', { mode: 0o755 });
  fs.writeFileSync(path.join(tree, 'DEBIAN', 'postrm'), '#!/bin/bash\necho app-postrm\n', { mode: 0o755 });
  const deb = path.join(dir, 'aipermiler_0.7.0-beta_amd64.deb');
  execFileSync('dpkg-deb', ['--root-owner-group', '--build', tree, deb], { stdio: 'ignore' });
  return deb;
}

test('complete .deb: the app .deb gains the core, its unit and its service scripts (#386)', { skip: !hasDpkg && 'dpkg-deb not installed' }, () => {
  const { dir, binary } = standIn();
  const appDeb = standInAppDeb(dir);
  const deb = pkg.buildCompleteDeb({ appDeb, binary, version: '0.7.0-beta', arch: 'x64' });
  assert.equal(deb, appDeb, 'rebuilt in place, same file name');
  const field = (name: string): string => execFileSync('dpkg-deb', ['-f', deb, name], { encoding: 'utf8' }).trim();
  assert.equal(field('Package'), 'aipermiler');
  assert.equal(field('Version'), '0.7.0~beta');
  assert.equal(field('Depends'), 'libgtk-3-0, libnss3');
  for (const name of ['Provides', 'Conflicts', 'Replaces']) assert.equal(field(name), 'aipermiler-core', name);
  assert.ok(Number(field('Installed-Size')) > 100);
  const files = execFileSync('dpkg-deb', ['-c', deb], { encoding: 'utf8' });
  assert.match(files, /\.\/opt\/AIpermiler\/aipermiler$/m);
  assert.match(files, /^-rwxr-xr-x root\/root .* \.\/usr\/bin\/aipermiler-core$/m);
  assert.match(files, /^-rw-r--r-- root\/root .* \.\/usr\/lib\/systemd\/user\/aipermiler-core\.service$/m);
  const control = path.join(dir, 'complete-control');
  execFileSync('dpkg-deb', ['-e', deb, control]);
  const postinst = fs.readFileSync(path.join(control, 'postinst'), 'utf8');
  assert.match(postinst, /^#!\/bin\/bash\n/);
  assert.match(postinst, /echo app-postinst/, 'the app part first');
  assert.ok(postinst.indexOf('app-postinst') < postinst.indexOf('service install'), 'then the core part');
  assert.match(postinst, new RegExp(`^FIRST_SERVICE_VERSION=${pkg.FIRST_COMPLETE_VERSION.replace(/-/g, '~')}$`, 'm'));
  assert.equal(fs.readFileSync(path.join(control, 'prerm'), 'utf8'), fs.readFileSync(path.join(ROOT, 'build', 'linux', 'core-deb', 'prerm'), 'utf8'));
  assert.match(fs.readFileSync(path.join(control, 'postrm'), 'utf8'), /echo app-postrm/);
  for (const script of ['postinst', 'prerm', 'postrm']) {
    assert.equal(fs.statSync(path.join(control, script)).mode & 0o777, 0o755, script);
    execFileSync('bash', ['-n', path.join(control, script)]);
  }
  // What this script adds is never group- or world-writable, whatever the umask of the
  // machine building it (the app's own entries keep electron-builder's modes).
  assert.doesNotMatch(files, /^[d-]....w.... .* \.\/usr\//m);
  const md5 = fs.readFileSync(path.join(control, 'md5sums'), 'utf8');
  assert.match(md5, / {2}usr\/bin\/aipermiler-core$/m);
  assert.match(md5, / {2}opt\/AIpermiler\/aipermiler$/m);
});
