#!/usr/bin/env node
// scripts/build-core-package.js — the Linux core package (#373): `aipermiler-core` as its
// own .deb (built with dpkg-deb: electron-builder builds only the app's) and as a tarball
// for other distributions (owner decisions 2, 5 and 9 on #152).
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
const fs = require('fs');
const os = require('os');
const path = require('path');

const root = path.join(__dirname, '..');
const pkg = require(path.join(root, 'package.json'));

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

function buildCoreDeb({ binary, version, arch, outDir }) {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-core-deb-'));
  try {
    const tree = path.join(work, 'root');
    copy(binary, path.join(tree, 'usr', 'bin', 'aipermiler-core'), 0o755);
    copy(path.join(root, 'build', 'linux', 'aipermiler-core.service'), path.join(tree, 'usr', 'lib', 'systemd', 'user', 'aipermiler-core.service'), 0o644);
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
    const deb = path.join(outDir, `aipermiler-core_${debVersion(version)}_${debArch(arch)}.deb`);
    execFileSync('dpkg-deb', ['--root-owner-group', '--build', tree, deb], { stdio: ['ignore', 'ignore', 'inherit'] });
    return deb;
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

module.exports = { debVersion, debArch, buildCoreDeb, buildCoreTarball };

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
