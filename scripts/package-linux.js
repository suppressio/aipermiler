#!/usr/bin/env node
// scripts/package-linux.js — every Linux package of a release (#373, owner decisions 7
// and 9 on #152):
//   - AppImage: the app with its bundled core (it cannot register the service);
//   - aipermiler .deb: the app without a core, depending on aipermiler-core of the
//     same version (the app then runs /usr/bin/aipermiler-core, main/coreClient.ts);
//   - aipermiler-core .deb and tarball (scripts/build-core-package.js).
// electron-builder runs once per app target, because extraResources (the bundled core)
// is per platform, not per target. `deb.depends` replaces electron-builder's default
// dependencies (fpm takes no extra flag through `deb.fpm`), so they are read from
// electron-builder itself and the core is added: an electron-builder update that moves
// them fails this script instead of shipping a .deb without its libraries.
//
// Usage: node scripts/package-linux.js [--publish always|never] [--version <version>]
//          [--out <dir>] [--skip-appimage]
// Needs the Linux core in core-bin/ (npm run build:core) and the app built (npm run build).

const { build, Platform } = require('electron-builder');
const path = require('path');
const { buildCoreDeb, buildCoreTarball, debVersion } = require('./build-core-package');

const root = path.join(__dirname, '..');
const pkg = require(path.join(root, 'package.json'));

function defaultDebDepends() {
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  const FpmTarget = require('app-builder-lib/out/targets/FpmTarget').default;
  const depends = FpmTarget && FpmTarget.prototype.getDefaultDepends && FpmTarget.prototype.getDefaultDepends.call(null, 'deb');
  if (!Array.isArray(depends) || depends.length === 0) {
    throw new Error('package-linux: electron-builder no longer exposes its default .deb dependencies (FpmTarget.getDefaultDepends): update this script');
  }
  return depends;
}

function option(args, name, fallback) {
  const i = args.indexOf(name);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
}

async function main() {
  const args = process.argv.slice(2);
  const publish = option(args, '--publish', 'never');
  const version = option(args, '--version', pkg.version);
  const outDir = path.resolve(root, option(args, '--out', path.join(root, 'release')));
  const base = {
    ...pkg.build,
    extraMetadata: { ...(pkg.build.extraMetadata || {}), version },
    directories: { ...pkg.build.directories, output: outDir },
  };

  if (!args.includes('--skip-appimage')) {
    await build({ targets: Platform.LINUX.createTarget('AppImage'), config: base, publish });
  }
  await build({
    targets: Platform.LINUX.createTarget('deb'),
    config: {
      ...base,
      // null, not []: electron-builder merges this config into package.json's build, and
      // arrays are concatenated there while null replaces.
      extraResources: null,
      deb: { ...base.deb, depends: [...defaultDebDepends(), `aipermiler-core (= ${debVersion(version)})`] },
    },
    publish,
  });
  const core = { binary: path.join(root, 'core-bin', 'aipermiler-core'), version, arch: process.arch, outDir };
  console.log(`package-linux: ${buildCoreDeb(core)}`);
  console.log(`package-linux: ${buildCoreTarball(core)}`);
}

if (require.main === module) {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}
