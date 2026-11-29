#!/usr/bin/env node
// scripts/package-linux.js — every Linux package of a release (#373, #386, owner
// decisions 7 and 9 revised on #152):
//   - AppImage: the app with its bundled core (it cannot register the service);
//   - aipermiler .deb, complete: electron-builder's app .deb (no bundled core) rebuilt
//     with /usr/bin/aipermiler-core and its service (buildCompleteDeb); the app runs
//     that core (main/coreClient.ts). The one file to install;
//   - aipermiler-core .deb (core only, for machines without a UI) and tarball.
// electron-builder runs once per app target, because extraResources (the bundled core)
// is per platform, not per target.
//
// Usage: node scripts/package-linux.js [--publish always|never] [--version <version>]
//          [--out <dir>] [--skip-appimage]
// Needs the Linux core in core-bin/ (npm run build:core) and the app built (npm run build).

const { build, Platform } = require('electron-builder');
const path = require('path');
const { buildCompleteDeb, buildCoreDeb, buildCoreTarball } = require('./build-core-package');

const root = path.join(__dirname, '..');
const pkg = require(path.join(root, 'package.json'));

function option(args, name, fallback) {
  const i = args.indexOf(name);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
}

async function main() {
  const args = process.argv.slice(2);
  const publish = option(args, '--publish', 'never');
  const version = option(args, '--version', pkg.version);
  const outDir = path.resolve(root, option(args, '--out', path.join(root, 'release')));
  // Only the overrides: electron-builder merges them into package.json's build.
  const base = { extraMetadata: { version }, directories: { output: outDir } };

  if (!args.includes('--skip-appimage')) {
    await build({ targets: Platform.LINUX.createTarget('AppImage'), config: base, publish });
  }
  const core = { binary: path.join(root, 'core-bin', 'aipermiler-core'), version, arch: process.arch, outDir };
  // Never published by electron-builder: the .deb it writes is rebuilt first, and the
  // release workflow uploads it.
  const artifacts = await build({
    targets: Platform.LINUX.createTarget('deb'),
    // null, not []: electron-builder merges this config into package.json's build, and
    // arrays are concatenated there while null replaces. extraResources is per platform
    // in package.json (#374).
    config: { ...base, linux: { extraResources: null } },
    publish: 'never',
  });
  const appDeb = artifacts.find((file) => file.endsWith('.deb'));
  if (!appDeb) throw new Error(`package-linux: electron-builder wrote no .deb (${artifacts.join(', ')})`);
  console.log(`package-linux: ${buildCompleteDeb({ ...core, appDeb })}`);
  console.log(`package-linux: ${buildCoreDeb(core)}`);
  console.log(`package-linux: ${buildCoreTarball(core)}`);
}

if (require.main === module) {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}
