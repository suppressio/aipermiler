// tests/coreDebScripts.test.ts — the core package's maintainer scripts (#373) with
// stand-in id/getent/runuser in PATH: which user they act for, and when.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

// Compiled test: dist/tests/ → project root two levels up.
const SCRIPTS = path.join(__dirname, '..', '..', 'build', 'linux', 'core-deb');

const USERS: Record<string, number> = { alice: 1000, bob: 1001 };

// Debian maintainer scripts: POSIX sh with awk and grep, Linux and macOS runners only.
const skip = process.platform === 'win32' && 'POSIX shell scripts (Linux package)';
// postinst compares versions with dpkg (#386): not on the macOS runner.
const hasDpkg = spawnSync('dpkg', ['--version'], { stdio: 'ignore' }).status === 0;
const skipNoDpkg = skip || (!hasDpkg && 'dpkg not installed');

function sandbox(loggedIn: string[], fragments: Record<string, string> = {}): { env: NodeJS.ProcessEnv; log: () => string[] } {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'core-deb-'));
  const bin = path.join(dir, 'bin');
  const runUser = path.join(dir, 'run-user');
  fs.mkdirSync(bin);
  fs.mkdirSync(runUser);
  for (const user of loggedIn) fs.mkdirSync(path.join(runUser, String(USERS[user])));
  const logFile = path.join(dir, 'log');
  const passwd = Object.entries(USERS).map(([u, id]) => `${u}:x:${String(id)}:${String(id)}::/home/${u}:/bin/sh`).join('\n');
  const stub = (name: string, body: string): void => { fs.writeFileSync(path.join(bin, name), `#!/bin/sh\n${body}\n`, { mode: 0o755 }); };
  stub('id', `grep "^$2:" <<'EOF' | cut -d: -f3\n${passwd}\nEOF\n[ -n "$(grep "^$2:" <<'EOF'\n${passwd}\nEOF\n)" ]`);
  stub('getent', `awk -F: -v k="$2" '$1==k || $3==k' <<'EOF'\n${passwd}\nEOF\n[ -n "$(awk -F: -v k="$2" '$1==k || $3==k' <<'EOF'\n${passwd}\nEOF\n)" ]`);
  const fragmentCases = Object.entries(fragments).map(([u, f]) => `  ${u}) echo "${f}" ;;`).join('\n');
  stub('runuser', `echo "$*" >> "${logFile}"\ncase "$*" in *FragmentPath*) case "$2" in\n${fragmentCases}\n  *) exit 1 ;; esac ;; esac\nexit 0`);
  return {
    env: { PATH: `${bin}:/usr/bin:/bin`, AIPERMILER_RUN_USER_ROOT: runUser },
    log: () => (fs.existsSync(logFile) ? fs.readFileSync(logFile, 'utf8').trim().split('\n').filter(Boolean) : []),
  };
}

function run(script: string, args: string[], env: NodeJS.ProcessEnv): { status: number | null; stdout: string } {
  const result = spawnSync('sh', [path.join(SCRIPTS, script), ...args], { env, encoding: 'utf8' });
  return { status: result.status, stdout: result.stdout };
}

test('postinst, first install: service install for the sudo user, against their manager', { skip }, () => {
  const box = sandbox(['alice']);
  const out = run('postinst', ['configure', ''], { ...box.env, SUDO_USER: 'alice' });
  assert.equal(out.status, 0);
  assert.match(out.stdout, /service installed and started for alice/);
  assert.deepEqual(box.log(), [`-u alice -- env HOME=/home/alice XDG_RUNTIME_DIR=${String(box.env.AIPERMILER_RUN_USER_ROOT)}/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=${String(box.env.AIPERMILER_RUN_USER_ROOT)}/1000/bus /usr/bin/aipermiler-core service install`]);
});

test('postinst, first install: pkexec user; no user, root or no session → the hint only', { skip }, () => {
  const pk = sandbox(['bob']);
  assert.match(run('postinst', ['configure', ''], { ...pk.env, PKEXEC_UID: '1001' }).stdout, /started for bob/);
  for (const extra of [{}, { SUDO_USER: 'root' }, { PKEXEC_UID: '0' }, { SUDO_USER: 'bob' }]) {
    const box = sandbox(['alice']); // bob has no session
    const out = run('postinst', ['configure', ''], { ...box.env, ...extra });
    assert.equal(out.status, 0, JSON.stringify(extra));
    assert.match(out.stdout, /run as your user: aipermiler-core service install/, JSON.stringify(extra));
    assert.deepEqual(box.log(), [], JSON.stringify(extra));
  }
});

test('postinst, upgrade: try-restart for every logged-in user, nothing installed', { skip: skipNoDpkg }, () => {
  const box = sandbox(['alice', 'bob']);
  const out = run('postinst', ['configure', '0.7.0~beta'], { ...box.env, SUDO_USER: 'alice' });
  assert.equal(out.status, 0);
  const calls = box.log().map((l) => l.replace(/ -- env .* (systemctl|\/usr)/, ' $1'));
  assert.deepEqual(calls, [
    '-u alice systemctl --user daemon-reload', '-u alice systemctl --user try-restart aipermiler-core.service',
    '-u bob systemctl --user daemon-reload', '-u bob systemctl --user try-restart aipermiler-core.service',
  ]);
});

// #386: an upgrade from a version older than FIRST_SERVICE_VERSION had no service of this
// package (the complete .deb over the 0.6.7 all-in-one or the 0.6.8 app-only one, whose
// core package's prerm just disabled the unit): it registers the service like a first install.
test('postinst, upgrade from a version without this package\'s service: service install', { skip: skipNoDpkg }, () => {
  const box = sandbox(['alice']);
  const out = run('postinst', ['configure', '0.6.7~beta'], { ...box.env, SUDO_USER: 'alice' });
  assert.equal(out.status, 0);
  assert.match(out.stdout, /service installed and started for alice/);
  assert.ok(box.log().every((l) => !l.includes('try-restart')));
  const same = sandbox(['alice']);
  run('postinst', ['configure', '0.6.8~beta'], { ...same.env, SUDO_USER: 'alice' });
  assert.ok(same.log().some((l) => l.endsWith('try-restart aipermiler-core.service')));
  assert.ok(same.log().every((l) => !l.endsWith('service install')));
});

test('prerm: on removal only the package\'s unit is stopped; on upgrade nothing', { skip }, () => {
  const box = sandbox(['alice', 'bob'], { alice: '/usr/lib/systemd/user/aipermiler-core.service', bob: '/home/bob/.config/systemd/user/aipermiler-core.service' });
  const out = run('prerm', ['remove'], box.env);
  assert.equal(out.status, 0);
  assert.match(out.stdout, /stopped and disabled for alice/);
  assert.doesNotMatch(out.stdout, /bob/);
  assert.ok(box.log().some((l) => l.startsWith('-u alice') && l.endsWith('disable --now aipermiler-core.service')));
  assert.ok(!box.log().some((l) => l.startsWith('-u bob') && l.includes('disable')));
  for (const arg of ['upgrade', 'deconfigure', 'failed-upgrade']) {
    const quiet = sandbox(['alice'], { alice: '/usr/lib/systemd/user/aipermiler-core.service' });
    assert.equal(run('prerm', [arg], quiet.env).status, 0);
    assert.deepEqual(quiet.log(), [], arg);
  }
});

// #386: the complete .deb's postinst as built (app part + core part with its own
// FIRST_SERVICE_VERSION), run in the sandbox: over the 0.6.8 pair it must register the
// service, between complete packages only restart it.
interface CompletePackage {
  buildCompleteDeb(options: { appDeb: string; binary: string; version: string; arch: string }): string;
  FIRST_COMPLETE_VERSION: string;
}
const hasDpkgDeb = spawnSync('dpkg-deb', ['--version'], { stdio: 'ignore' }).status === 0;

function completePostinst(): string {
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  const builder = require(path.join(SCRIPTS, '..', '..', '..', 'scripts', 'build-core-package.js')) as CompletePackage;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'complete-postinst-'));
  const tree = path.join(dir, 'app');
  fs.mkdirSync(path.join(tree, 'DEBIAN'), { recursive: true });
  fs.mkdirSync(path.join(tree, 'opt', 'AIpermiler'), { recursive: true });
  fs.writeFileSync(path.join(tree, 'opt', 'AIpermiler', 'aipermiler'), '#!/bin/sh\n', { mode: 0o755 });
  fs.writeFileSync(path.join(tree, 'DEBIAN', 'control'), 'Package: aipermiler\nVersion: 0.7.0~beta\nArchitecture: amd64\nMaintainer: t <t@example.org>\nInstalled-Size: 1\nDepends: libnss3\nDescription: app\n');
  fs.writeFileSync(path.join(tree, 'DEBIAN', 'postinst'), '#!/bin/bash\necho app-postinst\n', { mode: 0o755 });
  const appDeb = path.join(dir, 'aipermiler_0.7.0-beta_amd64.deb');
  execFileSync('dpkg-deb', ['--root-owner-group', '--build', tree, appDeb], { stdio: 'ignore' });
  const binary = path.join(dir, 'aipermiler-core');
  fs.writeFileSync(binary, '#!/bin/sh\n', { mode: 0o755 });
  builder.buildCompleteDeb({ appDeb, binary, version: '0.7.0-beta', arch: 'x64' });
  const control = path.join(dir, 'control');
  execFileSync('dpkg-deb', ['-e', appDeb, control]);
  return path.join(control, 'postinst');
}

test('complete .deb postinst: over the 0.6.8 pair it installs the service, between complete ones it restarts', { skip: skipNoDpkg || (!hasDpkgDeb && 'dpkg-deb not installed') }, () => {
  const postinst = completePostinst();
  const over068 = sandbox(['alice']);
  const first = spawnSync('bash', [postinst, 'configure', '0.6.8~beta'], { env: { ...over068.env, SUDO_USER: 'alice' }, encoding: 'utf8' });
  assert.equal(first.status, 0);
  assert.match(first.stdout, /^app-postinst$/m);
  assert.match(first.stdout, /service installed and started for alice/);
  const between = sandbox(['alice']);
  const next = spawnSync('bash', [postinst, 'configure', '0.6.9~beta'], { env: { ...between.env, SUDO_USER: 'alice' }, encoding: 'utf8' });
  assert.equal(next.status, 0);
  assert.ok(between.log().some((l) => l.endsWith('try-restart aipermiler-core.service')));
  assert.ok(between.log().every((l) => !l.endsWith('service install')));
});
