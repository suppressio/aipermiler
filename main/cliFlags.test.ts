// main/cliFlags.test.ts — which command line prints and exits instead of starting the
// app (#503), and what it prints.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cliAction, cliText } from './cliFlags';

// A packaged app is started as [binary, ...flags], in development as [electron, '.', ...flags].
const PACKAGED = ['/usr/bin/aipermiler'];
const DEV = ['/opt/electron/electron', '.'];
const BASES = [PACKAGED, DEV];

test('--help, -h and --version print instead of starting, packaged and in development', () => {
  for (const base of BASES) {
    assert.equal(cliAction([...base, '--help']), 'help');
    assert.equal(cliAction([...base, '-h']), 'help');
    assert.equal(cliAction([...base, '--version']), 'version');
  }
});

test('anything else starts the app: no arguments, Electron and Chromium switches, unknown flags', () => {
  for (const base of BASES) {
    assert.equal(cliAction(base), 'start');
    assert.equal(cliAction([...base, '--no-sandbox', '--inspect=5858', 'file']), 'start');
  }
  // Only a whole argument is a flag.
  assert.equal(cliAction([...PACKAGED, '--help=true', 'value=--help']), 'start');
});

test('after -- nothing is a flag, as in Chromium; the first known flag wins', () => {
  assert.equal(cliAction([...PACKAGED, '--', '--help']), 'start');
  assert.equal(cliAction([...PACKAGED, '--help', '--']), 'help');
  assert.equal(cliAction([...PACKAGED, '--version', '--help']), 'version');
  assert.equal(cliAction([...PACKAGED, '-h', '--version']), 'help');
});

test('--version prints the name and the version; --help stays on one screen and points to the core CLI', () => {
  assert.equal(cliText('version', '0.7.2-beta'), 'AIpermiler 0.7.2-beta\n');
  const help = cliText('help', '0.7.2-beta');
  assert.ok(help.startsWith('AIpermiler 0.7.2-beta\n'));
  assert.ok(help.includes('aipermiler-core usage'));
  for (const flag of ['--help', '-h', '--version']) assert.ok(help.includes(flag), flag);
  assert.ok(help.endsWith('\n'));
  const lines = help.split('\n').length;
  assert.ok(lines <= 24, `${String(lines)} lines`);
});
