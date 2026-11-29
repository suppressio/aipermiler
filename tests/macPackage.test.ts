// tests/macPackage.test.ts — the macOS installer (#375): one .pkg with components, the
// same scheme as the Linux .deb and the Windows installer (#373, #374): the core in a
// fixed place in PATH (/usr/local/bin), registered for the installing user by the
// installer, the app optional in /Applications. Built on a Mac by
// scripts/build-mac-package.js; here its pieces are checked, and the postinstall
// script runs against stand-in commands.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

// Compiled test: dist/tests/ → project root two levels up.
const ROOT = path.join(__dirname, '..', '..');

interface MacPackage {
  distributionXml(options: { version: string; arch: string }): string;
  appComponentPlist(): string;
  pkgCommands(options: { version: string; arch: string; appBundle: string; coreBinary: string; work: string; outDir: string }): { command: string; args: string[] }[];
}
// eslint-disable-next-line @typescript-eslint/no-require-imports
const mac = require(path.join(ROOT, 'scripts', 'build-mac-package.js')) as MacPackage;

test('distribution: the core is required, the app optional, both always offered', () => {
  const xml = mac.distributionXml({ version: '0.7.0-beta', arch: 'arm64' });
  assert.match(xml, /<options customize="always" require-scripts="false" hostArchitectures="arm64"\/>/);
  assert.match(xml, /<choice id="core" [^>]*enabled="false" selected="true"/);
  assert.match(xml, /<choice id="app" [^>]*start_selected="true"/);
  assert.match(xml, /<pkg-ref id="com\.suppressio\.aipermiler\.core" version="0\.7\.0-beta"[^>]*>aipermiler-core\.pkg<\/pkg-ref>/);
  assert.match(xml, /<pkg-ref id="com\.suppressio\.aipermiler\.app" version="0\.7\.0-beta"[^>]*>aipermiler-app\.pkg<\/pkg-ref>/);
  // Installer names Intel x86_64, not Node's x64.
  assert.match(mac.distributionXml({ version: '1', arch: 'x64' }), /hostArchitectures="x86_64"/);
  // The licence is shown.
  assert.match(xml, /<license file="LICENSE"\/>/);
  // The core installs first: its postinstall registers the service.
  assert.ok(xml.indexOf('<line choice="core"/>') < xml.indexOf('<line choice="app"/>'));
});

test('app component: installed exactly in /Applications, replacing an older AIpermiler.app', () => {
  const plist = mac.appComponentPlist();
  assert.match(plist, /<key>RootRelativeBundlePath<\/key>\s*<string>AIpermiler\.app<\/string>/);
  assert.match(plist, /<key>BundleIsRelocatable<\/key>\s*<false\/>/);
  assert.match(plist, /<key>BundleOverwriteAction<\/key>\s*<string>upgrade<\/string>/);
});

test('build: the core to /usr/local/bin with its scripts, the app to /Applications, one product', () => {
  const cmds = mac.pkgCommands({ version: '0.7.0-beta', arch: 'arm64', appBundle: '/b/mac-arm64/AIpermiler.app', coreBinary: '/b/core-bin/aipermiler-core', work: '/w', outDir: '/out' });
  const line = (c: { command: string; args: string[] }): string => [c.command, ...c.args].join(' ');
  const all = cmds.map(line);
  assert.ok(all.some((l) => l.startsWith('pkgbuild --root /w/core-root --identifier com.suppressio.aipermiler.core --version 0.7.0-beta --install-location / --scripts /w/core-scripts ')), all.join('\n'));
  assert.ok(all.some((l) => l.startsWith('pkgbuild --root /w/app-root --component-plist /w/app-component.plist --identifier com.suppressio.aipermiler.app --version 0.7.0-beta --install-location /Applications ')), all.join('\n'));
  assert.equal(all.at(-1), 'productbuild --distribution /w/distribution.xml --package-path /w --resources /w/resources /out/AIpermiler-0.7.0-beta-arm64.pkg');
});

// --- postinstall, against stand-in stat/id/launchctl/sudo ------------------------------

const SCRIPT = path.join(ROOT, 'build', 'macos', 'core-scripts', 'postinstall');
const skip = process.platform === 'win32' && 'POSIX shell script (macOS package)';
const USERS: Record<string, number> = { alice: 501, bob: 502 };

function sandbox(console: string, loggedIn: string[], withAgent: string[]): { env: NodeJS.ProcessEnv; log: () => string[] } {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'mac-pkg-'));
  const bin = path.join(dir, 'bin');
  const users = path.join(dir, 'Users');
  fs.mkdirSync(bin);
  for (const u of Object.keys(USERS)) fs.mkdirSync(path.join(users, u, 'Library', 'LaunchAgents'), { recursive: true });
  for (const u of withAgent) fs.writeFileSync(path.join(users, u, 'Library', 'LaunchAgents', 'com.suppressio.aipermiler.core.plist'), '<plist/>');
  const logFile = path.join(dir, 'log');
  const stub = (name: string, body: string): void => { fs.writeFileSync(path.join(bin, name), `#!/bin/sh\n${body}\n`, { mode: 0o755 }); };
  stub('stat', `echo "${console}"`);
  stub('id', `case "$2" in ${Object.entries(USERS).map(([u, n]) => `${u}) echo ${String(n)} ;;`).join(' ')} *) exit 1 ;; esac`);
  const live = loggedIn.map((u) => String(USERS[u])).join('|') || 'none';
  stub('launchctl', `case "$1" in print) case "$2" in ${loggedIn.length ? loggedIn.map((u) => `gui/${String(USERS[u])}`).join('|') : 'none'}) exit 0 ;; *) exit 1 ;; esac ;; asuser) echo "$*" >> "${logFile}" ;; esac\n# ${live}`);
  return {
    env: { PATH: `${bin}:/usr/bin:/bin`, AIPERMILER_USERS_ROOT: users },
    log: () => (fs.existsSync(logFile) ? fs.readFileSync(logFile, 'utf8').trim().split('\n').filter(Boolean) : []),
  };
}

function run(env: NodeJS.ProcessEnv): { status: number | null; stdout: string } {
  const r = spawnSync('sh', [SCRIPT], { env, encoding: 'utf8' });
  return { status: r.status, stdout: r.stdout };
}

test('postinstall, first install: service install for the user at the console', { skip }, () => {
  const box = sandbox('alice', ['alice'], []);
  const out = run(box.env);
  assert.equal(out.status, 0);
  assert.match(out.stdout, /service installed and started for alice/);
  assert.deepEqual(box.log(), ['asuser 501 sudo -u alice -H /usr/local/bin/aipermiler-core service install']);
});

test('postinstall, update: every logged-in user with the agent gets the new binary, once', { skip }, () => {
  const box = sandbox('alice', ['alice', 'bob'], ['alice', 'bob']);
  const out = run(box.env);
  assert.equal(out.status, 0);
  assert.deepEqual(box.log(), [
    'asuser 501 sudo -u alice -H /usr/local/bin/aipermiler-core service install',
    'asuser 502 sudo -u bob -H /usr/local/bin/aipermiler-core service install',
  ]);
});

test('postinstall: nobody at the console, or a user not logged in → the hint only', { skip }, () => {
  for (const [consoleUser, loggedIn] of [['root', []], ['loginwindow', []], ['alice', []]] as const) {
    const box = sandbox(consoleUser, [...loggedIn], ['bob']);
    const out = run(box.env);
    assert.equal(out.status, 0);
    assert.match(out.stdout, /run as your user: aipermiler-core service install/, consoleUser);
    assert.deepEqual(box.log(), [], consoleUser);
  }
});

test('postinstall: a failed service install for the console user still prints the hint', { skip }, () => {
  const box = sandbox('alice', ['alice'], ['alice']);
  fs.writeFileSync(path.join(String(box.env.PATH).split(':')[0] ?? '', 'launchctl'), '#!/bin/sh\ncase "$1" in print) exit 0 ;; asuser) exit 1 ;; esac\n', { mode: 0o755 });
  const out = run(box.env);
  assert.equal(out.status, 0);
  assert.match(out.stdout, /run as your user: aipermiler-core service install/);
});
