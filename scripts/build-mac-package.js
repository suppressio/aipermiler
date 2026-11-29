#!/usr/bin/env node
// scripts/build-mac-package.js — the macOS installer (#375): one .pkg with components,
// the same scheme as the Linux .deb (#373) and the Windows installer (#374):
//   - core (required): /usr/local/bin/aipermiler-core, in every user's PATH; its
//     postinstall (build/macos/core-scripts) runs `service install` for the user at the
//     console and reloads the launchd agent of every logged-in user on an update;
//   - app (optional, ticked): AIpermiler.app in /Applications, without a core of its
//     own: it runs /usr/local/bin/aipermiler-core (main/coreClient.ts).
// Removing the app (drag it to the Trash) leaves the core, its agent and the data.
// Like `sudo apt install`, the .pkg asks for an administrator password: /usr/local/bin
// and /Applications belong to the system. The service itself runs as the user.
//
// Runs on macOS only (pkgbuild, productbuild), after electron-builder has built the app
// bundle (`--mac dir`): `node scripts/package-mac.js` does both.
//
// Usage: node scripts/build-mac-package.js --app <AIpermiler.app> [--binary
//          core-bin/aipermiler-core] [--version <v>] [--arch arm64|x64] [--out release]

const { execFileSync } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');

const root = path.join(__dirname, '..');
const pkg = require(path.join(root, 'package.json'));

const CORE_ID = 'com.suppressio.aipermiler.core';
const APP_ID = 'com.suppressio.aipermiler.app';

function escapeXml(text) {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

/** productbuild's distribution: the components and how the installer offers them. */
// Installer's architecture names: Intel is x86_64, not Node's x64.
function hostArch(arch) {
  return arch === 'x64' ? 'x86_64' : arch;
}

function distributionXml({ version, arch }) {
  const v = escapeXml(version);
  return `<?xml version="1.0" encoding="utf-8"?>
<installer-gui-script minSpecVersion="2">
  <title>AIpermiler</title>
  <options customize="always" require-scripts="false" hostArchitectures="${escapeXml(hostArch(arch))}"/>
  <license file="LICENSE"/>
  <domains enable_localSystem="true"/>
  <choices-outline>
    <line choice="core"/>
    <line choice="app"/>
  </choices-outline>
  <choice id="core" title="AIpermiler core (service)" description="Reads your accounts in the background and keeps the history. Starts when you log in, for your user only. The command aipermiler-core in /usr/local/bin." enabled="false" selected="true">
    <pkg-ref id="${CORE_ID}"/>
  </choice>
  <choice id="app" title="AIpermiler app" description="The widget, the menu bar icon and the settings, in /Applications." start_selected="true">
    <pkg-ref id="${APP_ID}"/>
  </choice>
  <pkg-ref id="${CORE_ID}" version="${v}" onConclusion="none">aipermiler-core.pkg</pkg-ref>
  <pkg-ref id="${APP_ID}" version="${v}" onConclusion="none">aipermiler-app.pkg</pkg-ref>
</installer-gui-script>
`;
}

/** pkgbuild's component plist: AIpermiler.app always lands in /Applications. */
function appComponentPlist() {
  return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<array>
  <dict>
    <key>RootRelativeBundlePath</key>
    <string>AIpermiler.app</string>
    <key>BundleIsRelocatable</key>
    <false/>
    <key>BundleIsVersionChecked</key>
    <false/>
    <key>BundleHasStrictIdentifier</key>
    <true/>
    <key>BundleOverwriteAction</key>
    <string>upgrade</string>
  </dict>
</array>
</plist>
`;
}

/** The commands that build the product from prepared folders (see buildMacPackage). */
function pkgCommands({ version, arch, work, outDir }) {
  return [
    { command: 'pkgbuild', args: ['--root', path.posix.join(work, 'core-root'), '--identifier', CORE_ID, '--version', version, '--install-location', '/', '--scripts', path.posix.join(work, 'core-scripts'), path.posix.join(work, 'aipermiler-core.pkg')] },
    { command: 'pkgbuild', args: ['--root', path.posix.join(work, 'app-root'), '--component-plist', path.posix.join(work, 'app-component.plist'), '--identifier', APP_ID, '--version', version, '--install-location', '/Applications', path.posix.join(work, 'aipermiler-app.pkg')] },
    { command: 'productbuild', args: ['--distribution', path.posix.join(work, 'distribution.xml'), '--package-path', work, '--resources', path.posix.join(work, 'resources'), path.posix.join(outDir, `AIpermiler-${version}-${arch}.pkg`)] },
  ];
}

function buildMacPackage({ appBundle, coreBinary, version, arch, outDir }) {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-pkg-'));
  try {
    const bin = path.join(work, 'core-root', 'usr', 'local', 'bin');
    fs.mkdirSync(bin, { recursive: true });
    fs.copyFileSync(coreBinary, path.join(bin, 'aipermiler-core'));
    fs.chmodSync(path.join(bin, 'aipermiler-core'), 0o755);
    fs.cpSync(path.join(root, 'build', 'macos', 'core-scripts'), path.join(work, 'core-scripts'), { recursive: true });
    fs.chmodSync(path.join(work, 'core-scripts', 'postinstall'), 0o755);
    fs.mkdirSync(path.join(work, 'app-root'));
    execFileSync('ditto', [appBundle, path.join(work, 'app-root', 'AIpermiler.app')]);
    fs.writeFileSync(path.join(work, 'app-component.plist'), appComponentPlist());
    fs.writeFileSync(path.join(work, 'distribution.xml'), distributionXml({ version, arch }));
    fs.mkdirSync(path.join(work, 'resources'));
    fs.copyFileSync(path.join(root, 'LICENSE'), path.join(work, 'resources', 'LICENSE'));
    fs.mkdirSync(outDir, { recursive: true });
    for (const { command, args } of pkgCommands({ version, arch, work, outDir })) {
      execFileSync(command, args, { stdio: 'inherit' });
    }
    return path.join(outDir, `AIpermiler-${version}-${arch}.pkg`);
  } finally {
    fs.rmSync(work, { recursive: true, force: true });
  }
}

module.exports = { distributionXml, appComponentPlist, pkgCommands, buildMacPackage };

if (require.main === module) {
  const args = process.argv.slice(2);
  const option = (name, fallback) => {
    const i = args.indexOf(name);
    return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
  };
  const appBundle = option('--app', null);
  if (!appBundle) {
    console.error('build-mac-package: --app <AIpermiler.app> is required');
    process.exit(2);
  }
  console.log(`build-mac-package: ${buildMacPackage({
    appBundle: path.resolve(appBundle),
    coreBinary: path.resolve(option('--binary', path.join(root, 'core-bin', 'aipermiler-core'))),
    version: option('--version', process.env.AIPERMILER_CORE_VERSION || pkg.version),
    arch: option('--arch', process.arch),
    outDir: path.resolve(option('--out', path.join(root, 'release'))),
  })}`);
}
