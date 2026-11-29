#!/usr/bin/env node
// scripts/build-core-package.js — the Linux packages of the core (#373, #386; owner
// decisions 2, 5 and 9 revised on #152):
//   - the complete .deb: electron-builder's app .deb rebuilt with the core in it
//     (buildCompleteDeb), the one file most people install;
//   - the core-only .deb (built with dpkg-deb), for machines without a UI;
//   - a tarball of the core for other distributions.
//
// The .deb holds /usr/bin/aipermiler-core, the systemd user unit
// /usr/lib/systemd/user/aipermiler-core.service (build/linux/aipermiler-core.service,
// checked against the core's own by a Go test) and the maintainer scripts in
// build/linux/core-deb/: postinst runs `service install` for the installing user and
// restarts the unit on upgrade, prerm stops it on removal.
//
// Usage: node scripts/build-core-package.js [--binary core-bin/aipermiler-core]
//          [--version <version>] [--arch x64|arm64] [--out release]
// Defaults: the binary of `npm run build:core`, package.json's version, this machine.

const { execFileSync } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const os = require('os');
const path = require('path');

const root = path.join(__dirname, '..');
const pkg = require(path.join(root, 'package.json'));

// The first release whose app .deb holds the core and its service (#386). An upgrade of
// the `aipermiler` package from an older one (0.6.7 all-in-one, 0.6.8 app-only) is a
// first install for the service: its postinst registers it.
const FIRST_COMPLETE_VERSION = '0.6.9-beta';

/** dpkg sorts `~` before anything, so 0.7.0~beta < 0.7.0 as 0.7.0-beta < 0.7.0 in semver (as electron-builder's .deb). */
function debVersion(version) {
  return version.replace(/-/g, '~');
}

function debArch(arch) {
  const map = { x64: 'amd64', arm64: 'arm64' };
  if (!map[arch]) throw new Error(`build-core-package: unsupported architecture "${arch}" (x64 or arm64)`);
  return map[arch];
}

function copy(from, to, mode) {
  fs.mkdirSync(path.dirname(to), { recursive: true });
  fs.copyFileSync(from, to);
  fs.chmodSync(to, mode);
}

function buildCoreDeb(options) {
  return withPackageUmask(() => buildCoreOnlyDeb(options));
}

function buildCoreOnlyDeb({ binary, version, arch, outDir }) {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-core-deb-'));
  try {
    const tree = path.join(work, 'root');
    addCoreFiles(tree, binary);
    copy(path.join(root, 'LICENSE'), path.join(tree, 'usr', 'share', 'doc', 'aipermiler-core', 'copyright'), 0o644);
    for (const script of ['postinst', 'prerm']) {
      copy(path.join(root, 'build', 'linux', 'core-deb', script), path.join(tree, 'DEBIAN', script), 0o755);
    }
    const sizeKiB = Math.ceil(fs.statSync(binary).size / 1024) + 8;
    const control = [
      'Package: aipermiler-core',
      `Version: ${debVersion(version)}`,
      `Architecture: ${debArch(arch)}`,
      `Maintainer: ${pkg.author}`,
      `Installed-Size: ${String(sizeKiB)}`,
      'Section: utils',
      'Priority: optional',
      `Homepage: ${pkg.homepage}`,
      'Description: AIpermiler core and its per-user service',
      ' The AIpermiler core reads the AI accounts (Claude, GitHub Copilot, Codex) in',
      ' the background and keeps their history for the AIpermiler app. The command',
      ' is aipermiler-core; the package installs a systemd user unit, enabled for the',
      ' installing user. No administrator rights are used at run time.',
      '',
    ].join('\n');
    fs.writeFileSync(path.join(tree, 'DEBIAN', 'control'), control);
    fs.mkdirSync(outDir, { recursive: true });
    // Not `<name>_<version>_<arch>.deb`: the 0.6.7 in-app update takes the first
    // `*_amd64.deb` of a release, and it must be the complete one (#386).
    const deb = path.join(outDir, `aipermiler-core-${version}-linux-${debArch(arch)}.deb`);
    execFileSync('dpkg-deb', ['--root-owner-group', '--build', tree, deb], { stdio: ['ignore', 'ignore', 'inherit'] });
    return deb;
  } finally {
    fs.rmSync(work, { recursive: true, force: true });
  }
}

// The core's files in a package tree: binary, systemd user unit (shared by both .debs).
function addCoreFiles(tree, binary) {
  copy(binary, path.join(tree, 'usr', 'bin', 'aipermiler-core'), 0o755);
  copy(path.join(root, 'build', 'linux', 'aipermiler-core.service'), path.join(tree, 'usr', 'lib', 'systemd', 'user', 'aipermiler-core.service'), 0o644);
}

// Package trees are built under umask 022 whatever the build machine's (RICK: 002), so
// no directory or file in a .deb is group-writable, as in electron-builder's own.
function withPackageUmask(fn) {
  const previous = process.umask(0o022);
  try {
    return fn();
  } finally {
    process.umask(previous);
  }
}

function md5sums(tree) {
  const lines = [];
  const walk = (dir) => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
      const full = path.join(dir, entry.name);
      const rel = path.relative(tree, full).split(path.sep).join('/');
      if (rel === 'DEBIAN') continue;
      if (entry.isDirectory()) walk(full);
      else if (entry.isFile()) lines.push(`${crypto.createHash('md5').update(fs.readFileSync(full)).digest('hex')}  ${rel}`);
    }
  };
  walk(tree);
  return lines.join('\n') + '\n';
}

/**
 * Rebuilds electron-builder's app .deb in place as the complete package (#386): the
 * app plus /usr/bin/aipermiler-core and its user unit. It provides, conflicts with and
 * replaces `aipermiler-core`, so it installs over the 0.6.8 pair or the core-only .deb.
 * postinst = the app's postinst, then the core's (FIRST_SERVICE_VERSION set to the
 * first complete release); prerm = the core's (the app has none); postrm = the app's.
 */
function buildCompleteDeb(options) {
  return withPackageUmask(() => rebuildAsComplete(options));
}

function rebuildAsComplete({ appDeb, binary, version, arch, firstServiceVersion = FIRST_COMPLETE_VERSION }) {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-complete-deb-'));
  try {
    const tree = path.join(work, 'root');
    execFileSync('dpkg-deb', ['-R', appDeb, tree]);
    const debian = path.join(tree, 'DEBIAN');
    if (fs.existsSync(path.join(debian, 'prerm'))) {
      throw new Error('build-core-package: the app .deb now has a prerm: merge it with the core one');
    }
    addCoreFiles(tree, binary);

    const control = fs.readFileSync(path.join(debian, 'control'), 'utf8');
    const fields = control.split('\n');
    const get = (name) => fields.find((l) => l.startsWith(`${name}:`));
    if (get('Package') !== 'Package: aipermiler') throw new Error(`build-core-package: ${appDeb} is not the aipermiler app package`);
    if (get('Version') !== `Version: ${debVersion(version)}`) throw new Error(`build-core-package: ${appDeb} is not version ${version}`);
    if (get('Architecture') !== `Architecture: ${debArch(arch)}`) throw new Error(`build-core-package: ${appDeb} is not ${debArch(arch)}`);
    if (/aipermiler-core/.test(get('Depends') || '')) throw new Error('build-core-package: the app .deb must not depend on aipermiler-core');
    if (['Provides', 'Conflicts', 'Replaces'].some((name) => get(name))) {
      throw new Error('build-core-package: the app .deb already has Provides/Conflicts/Replaces: merge them');
    }
    const size = Number((get('Installed-Size') || '').split(':')[1]);
    const added = Math.ceil(fs.statSync(binary).size / 1024) + 4;
    const out = fields
      .map((l) => (l.startsWith('Installed-Size:') ? `Installed-Size: ${String(size + added)}` : l))
      .join('\n')
      .replace(/^(Depends: .*)$/m, '$1\nProvides: aipermiler-core\nConflicts: aipermiler-core\nReplaces: aipermiler-core');
    if (!/^Provides: aipermiler-core$/m.test(out) || !/^Replaces: aipermiler-core$/m.test(out)) {
      throw new Error('build-core-package: the app .deb control has no single-line Depends to put Provides/Conflicts/Replaces after');
    }
    fs.writeFileSync(path.join(debian, 'control'), out);

    const appPostinst = fs.readFileSync(path.join(debian, 'postinst'), 'utf8');
    if (!appPostinst.startsWith('#!/bin/bash\n') || /^\s*exit\b/m.test(appPostinst)) {
      throw new Error('build-core-package: the app postinst is no longer a bash script without exit: review the merge');
    }
    const corePostinst = fs.readFileSync(path.join(root, 'build', 'linux', 'core-deb', 'postinst'), 'utf8')
      .replace(/^#!.*\n/, '')
      .replace(/^FIRST_SERVICE_VERSION=.*$/m, `FIRST_SERVICE_VERSION=${debVersion(firstServiceVersion)}`);
    fs.writeFileSync(path.join(debian, 'postinst'), `${appPostinst.trimEnd()}\n\n# --- the core's service (#386) ---\n${corePostinst}`, { mode: 0o755 });
    fs.chmodSync(path.join(debian, 'postinst'), 0o755);
    copy(path.join(root, 'build', 'linux', 'core-deb', 'prerm'), path.join(debian, 'prerm'), 0o755);
    fs.writeFileSync(path.join(debian, 'md5sums'), md5sums(tree), { mode: 0o644 });

    execFileSync('dpkg-deb', ['-Zxz', '--root-owner-group', '--build', tree, appDeb], { stdio: ['ignore', 'ignore', 'inherit'] });
    return appDeb;
  } finally {
    fs.rmSync(work, { recursive: true, force: true });
  }
}

function buildCoreTarball({ binary, version, arch, outDir }) {
  const name = `aipermiler-core-${version}-linux-${arch}`;
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-core-tar-'));
  try {
    const dir = path.join(work, name);
    copy(binary, path.join(dir, 'aipermiler-core'), 0o755);
    copy(path.join(root, 'LICENSE'), path.join(dir, 'LICENSE'), 0o644);
    const install = fs.readFileSync(path.join(root, 'build', 'linux', 'core-deb', 'INSTALL.txt'), 'utf8')
      .replace('{version}', version).replace('{arch}', arch);
    fs.writeFileSync(path.join(dir, 'INSTALL.txt'), install, { mode: 0o644 });
    fs.mkdirSync(outDir, { recursive: true });
    const tarball = path.join(outDir, `${name}.tar.gz`);
    execFileSync('tar', ['--owner=0', '--group=0', '-czf', tarball, '-C', work, name]);
    return tarball;
  } finally {
    fs.rmSync(work, { recursive: true, force: true });
  }
}

module.exports = { FIRST_COMPLETE_VERSION, debVersion, debArch, buildCoreDeb, buildCompleteDeb, buildCoreTarball };

if (require.main === module) {
  const args = process.argv.slice(2);
  const option = (name, fallback) => {
    const i = args.indexOf(name);
    return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
  };
  const options = {
    binary: path.resolve(option('--binary', path.join(root, 'core-bin', 'aipermiler-core'))),
    version: option('--version', process.env.AIPERMILER_CORE_VERSION || pkg.version),
    arch: option('--arch', process.arch),
    outDir: path.resolve(option('--out', path.join(root, 'release'))),
  };
  console.log(`build-core-package: ${buildCoreDeb(options)}`);
  console.log(`build-core-package: ${buildCoreTarball(options)}`);
}
