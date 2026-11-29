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
  assert.equal(path.basename(deb), 'aipermiler-core_0.7.0~beta_amd64.deb');
  const field = (name: string): string => execFileSync('dpkg-deb', ['-f', deb, name], { encoding: 'utf8' }).trim();
  assert.equal(field('Package'), 'aipermiler-core');
  assert.equal(field('Version'), '0.7.0~beta');
  assert.equal(field('Architecture'), 'amd64');
  const files = execFileSync('dpkg-deb', ['-c', deb], { encoding: 'utf8' });
  assert.match(files, /^-rwxr-xr-x root\/root .* \.\/usr\/bin\/aipermiler-core$/m);
  assert.match(files, /^-rw-r--r-- root\/root .* \.\/usr\/lib\/systemd\/user\/aipermiler-core\.service$/m);
  assert.match(files, /\.\/usr\/share\/doc\/aipermiler-core\/copyright$/m);
  assert.doesNotMatch(files, /\/opt\/|\/usr\/bin\/aipermiler$/m);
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
