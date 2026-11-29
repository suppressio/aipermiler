#!/usr/bin/env node
// scripts/package-mac.js — the macOS package of a release (#375): electron-builder
// builds the app bundle only (`--mac dir`, no core inside: the app runs
// /usr/local/bin/aipermiler-core), then scripts/build-mac-package.js wraps it with the
// core into one .pkg with components. macOS only (pkgbuild, productbuild).
//
// Usage: node scripts/package-mac.js [--version <version>] [--out <dir>]
// Needs the macOS core in core-bin/ (npm run build:core) and the app built (npm run build).
// The release workflow uploads the .pkg to the release itself: it is not one of
// electron-builder's artifacts.

const { build, Platform } = require('electron-builder');
const fs = require('fs');
const path = require('path');
const { buildMacPackage } = require('./build-mac-package');

const root = path.join(__dirname, '..');
const pkg = require(path.join(root, 'package.json'));

function option(args, name, fallback) {
  const i = args.indexOf(name);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
}

async function main() {
  const args = process.argv.slice(2);
  const version = option(args, '--version', pkg.version);
  const outDir = path.resolve(root, option(args, '--out', path.join(root, 'release')));
  await build({
    targets: Platform.MAC.createTarget('dir'),
    config: { extraMetadata: { version }, directories: { output: outDir } },
    publish: 'never',
  });
  // electron-builder's folder for this architecture: mac-arm64, or mac for x64.
  const appBundle = path.join(outDir, process.arch === 'x64' ? 'mac' : `mac-${process.arch}`, 'AIpermiler.app');
  if (!fs.existsSync(appBundle)) throw new Error(`package-mac: ${appBundle} not found`);
  console.log(`package-mac: ${buildMacPackage({
    appBundle,
    coreBinary: path.join(root, 'core-bin', 'aipermiler-core'),
    version,
    arch: process.arch,
    outDir,
  })}`);
}

if (require.main === module) {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}
