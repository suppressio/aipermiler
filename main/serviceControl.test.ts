// main/serviceControl.test.ts — the core's service commands (#371) as Settings runs them
// (#372), against the shared fixtures service-status.json and service-result.json.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { CoreOutputError, type CoreRun, type CoreRunner } from './coreClient';
import {
  ServiceActionError,
  appImageAutoStart,
  createQuitStopper,
  createServiceControl,
  parseServiceActionRun,
  parseServiceStatusRun,
  serviceActionArgs,
} from './serviceControl';

// Compiled test: dist/main/ → project root two levels up.
const FIXTURES = path.join(__dirname, '..', '..', 'gocore', 'contract', 'v1');
const fixture = (name: string): string => fs.readFileSync(path.join(FIXTURES, `${name}.json`), 'utf8');

test('service-status.json: every field, a running core (exit 0)', () => {
  assert.deepEqual(parseServiceStatusRun({ exitCode: 0, stdout: fixture('service-status') }), {
    manager: 'systemd', installed: true, packaged: false, autostart: true, running: true, answering: true, version: '9.9.9',
  });
});

test('service status: not running is exit 4 with the same document, version null', () => {
  const stopped = fixture('service-status')
    .replace('"running":true', '"running":false').replace('"answering":true', '"answering":false')
    .replace('"version":"9.9.9"', '"version":null').replace('"address":"127.0.0.1:0"', '"address":null');
  assert.deepEqual(parseServiceStatusRun({ exitCode: 4, stdout: stopped }), {
    manager: 'systemd', installed: true, packaged: false, autostart: true, running: false, answering: false, version: null,
  });
});

test('service status: a manager failure is the error document of exit 1', () => {
  assert.throws(() => parseServiceStatusRun({ exitCode: 1, stdout: fixture('error-unavailable') }),
    (err: unknown) => err instanceof ServiceActionError && err.code === 'failed' && err.message === 'Provider is temporarily unavailable');
});

test('service status: a malformed or unexpected document is an output error', () => {
  for (const run of [
    { exitCode: 0, stdout: fixture('service-status').replace('"installed":true', '"installed":"yes"') },
    { exitCode: 0, stdout: fixture('service-status').replace('"schemaVersion":1', '"schemaVersion":2') },
    { exitCode: 3, stdout: fixture('service-status') },
    { exitCode: 2, stdout: fixture('error-usage') },
    { exitCode: 0, stdout: 'not json' },
  ]) {
    assert.throws(() => parseServiceStatusRun(run), CoreOutputError, run.stdout.slice(0, 40));
  }
});

test('service actions: the CLI arguments', () => {
  assert.deepEqual(serviceActionArgs('install'), ['service', 'install', '--json', '--timeout', '15s']);
  assert.deepEqual(serviceActionArgs('start'), ['service', 'start', '--json', '--timeout', '15s']);
  assert.deepEqual(serviceActionArgs('stop'), ['service', 'stop', '--json']);
  assert.deepEqual(serviceActionArgs('uninstall'), ['service', 'uninstall', '--json']);
  assert.deepEqual(serviceActionArgs('autostartOn'), ['service', 'autostart', 'on', '--json']);
  assert.deepEqual(serviceActionArgs('autostartOff'), ['service', 'autostart', 'off', '--json']);
});

test('service-result.json: success; stop of nothing (exit 4) is success too', () => {
  assert.doesNotThrow(() => { parseServiceActionRun({ exitCode: 0, stdout: fixture('service-result') }, 'start'); });
  assert.doesNotThrow(() => { parseServiceActionRun({ exitCode: 4, stdout: '{"schemaVersion":1,"status":"not_running"}\n' }, 'stop'); });
});

test('service actions: timeout (5), not installed (6), failure (1) are typed errors', () => {
  const codeOf = (run: CoreRun, action: Parameters<typeof parseServiceActionRun>[1]): string => {
    try {
      parseServiceActionRun(run, action);
    } catch (err) {
      return err instanceof ServiceActionError ? `${err.code}: ${err.message}` : `other: ${String(err)}`;
    }
    return 'ok';
  };
  assert.equal(codeOf({ exitCode: 5, stdout: '{"schemaVersion":1,"status":"timeout"}\n' }, 'start'), 'timeout: The service did not answer in time');
  assert.equal(codeOf({ exitCode: 6, stdout: '{"schemaVersion":1,"status":"not_installed"}\n' }, 'uninstall'), 'not_installed: The service is not installed');
  assert.equal(codeOf({ exitCode: 1, stdout: fixture('error-unavailable') }, 'install'), 'failed: Provider is temporarily unavailable');
  // Exit 4 is success only for stop.
  assert.match(codeOf({ exitCode: 4, stdout: '{"schemaVersion":1,"status":"not_running"}\n' }, 'start'), /^other: CoreOutputError/);
});

test('the client runs the bundled binary with the arguments and a timeout above the core wait', async () => {
  const calls: { binary: string; args: string[]; timeoutMs: number }[] = [];
  const answers: CoreRun[] = [
    { exitCode: 0, stdout: fixture('service-result') },
    { exitCode: 0, stdout: fixture('service-status') },
  ];
  const run: CoreRunner = (binary, args, _stdin, timeoutMs) => {
    calls.push({ binary, args, timeoutMs });
    const next = answers.shift();
    if (!next) throw new Error('unexpected call');
    return Promise.resolve(next);
  };
  const control = createServiceControl({ binary: () => '/opt/core', run });
  await control.act('install');
  assert.equal((await control.status()).running, true);
  assert.deepEqual(calls.map((c) => [c.binary, c.args.join(' ')]), [
    ['/opt/core', 'service install --json --timeout 15s'],
    ['/opt/core', 'service status --json'],
  ]);
  // install may first stop a core started outside the manager (15 s), then wait 15 s.
  assert.ok((calls[0]?.timeoutMs ?? 0) > 30_000, String(calls[0]?.timeoutMs));
});

test('service status: the exit code and running must agree', () => {
  const stopped = fixture('service-status').replace('"running":true', '"running":false').replace('"answering":true', '"answering":false');
  assert.throws(() => parseServiceStatusRun({ exitCode: 4, stdout: fixture('service-status') }), CoreOutputError);
  assert.throws(() => parseServiceStatusRun({ exitCode: 0, stdout: stopped }), CoreOutputError);
});

test('a core started from an AppImage is stopped when the app quits; nothing else is', async () => {
  const acted: string[] = [];
  const timeouts: (number | undefined)[] = [];
  let release = (): void => undefined;
  const control = {
    status: () => Promise.reject(new Error('unused')),
    act: (a: string, timeoutMs?: number) => { acted.push(a); timeouts.push(timeoutMs); return new Promise<void>((r) => { release = r; }); },
  };
  let appImage = true;
  const guard = createQuitStopper(control, () => appImage);
  assert.equal(guard.pending(), false);
  // A start that timed out may still have started the core: it counts.
  guard.noteAction('start', false);
  assert.equal(guard.pending(), true);
  guard.noteAction('stop', false);
  assert.equal(guard.pending(), true, 'a failed stop stopped nothing');
  guard.noteAction('stop', true);
  assert.equal(guard.pending(), false);
  guard.noteAction('start', true);
  const first = guard.stopIfStarted();
  // A second quit while the stop runs waits for the same stop.
  assert.equal(guard.pending(), true);
  const second = guard.stopIfStarted();
  release();
  await Promise.all([first, second]);
  assert.deepEqual(acted, ['stop']);
  assert.ok((timeouts[0] ?? 99_999) <= 20_000, 'quit does not wait the full action timeout');
  assert.equal(guard.pending(), false, 'once');
  // Outside an AppImage the core is the user's service: the app never stops it on quit.
  appImage = false;
  guard.noteAction('start', true);
  assert.equal(guard.pending(), false);
});

// #490: the AppImage auto-start probes the service and starts the bundled core
// only when it is down; outside an AppImage it does nothing.
test('AppImage auto-start: service down starts the core, tracked by the quit stopper', async () => {
  const acted: string[] = [];
  const control = {
    status: () => Promise.resolve({ manager: 'systemd', installed: false, packaged: false, autostart: false, running: false, answering: false, version: null }),
    act: (a: string) => { acted.push(a); return Promise.resolve(); },
  };
  const noted: string[] = [];
  const stopper = { noteAction: (a: string) => { noted.push(a); } };
  const result = await appImageAutoStart(control, true, stopper);
  assert.equal(result.started, true);
  assert.equal(result.error, null);
  assert.deepEqual(acted, ['start']);
  assert.deepEqual(noted, ['start']);
});

test('AppImage auto-start: service already running starts nothing', async () => {
  const acted: string[] = [];
  const control = {
    status: () => Promise.resolve({ manager: 'systemd', installed: true, packaged: false, autostart: true, running: true, answering: true, version: '1.0.0' }),
    act: (a: string) => { acted.push(a); return Promise.resolve(); },
  };
  const noted: string[] = [];
  const stopper = { noteAction: (a: string) => { noted.push(a); } };
  const result = await appImageAutoStart(control, true, stopper);
  assert.equal(result.started, false);
  assert.equal(result.error, null);
  assert.deepEqual(acted, []);
  assert.deepEqual(noted, []);
});

test('AppImage auto-start: outside an AppImage does nothing', async () => {
  const control = {
    status: () => Promise.reject(new Error('must not be called')),
    act: () => Promise.reject(new Error('must not be called')),
  };
  const result = await appImageAutoStart(control, false, { noteAction: () => undefined });
  assert.equal(result.started, false);
  assert.equal(result.error, null);
});

test('AppImage auto-start: a failed start is returned, not thrown, and the quit still stops the core', async () => {
  const acted: string[] = [];
  const control = {
    status: () => Promise.resolve({ manager: 'systemd', installed: false, packaged: false, autostart: false, running: false, answering: false, version: null }),
    act: (a: string) => {
      acted.push(a);
      return a === 'start' ? Promise.reject(new ServiceActionError('timeout', 'no answer in time')) : Promise.resolve();
    },
  };
  const stopper = createQuitStopper(control, () => true);
  const result = await appImageAutoStart(control, true, stopper);
  assert.equal(result.started, false);
  assert.match(String(result.error), /no answer in time/);
  // The core may be up although its start timed out.
  assert.equal(stopper.pending(), true);
  await stopper.stopIfStarted();
  assert.deepEqual(acted, ['start', 'stop']);
});

test('AppImage auto-start: quitting while the core starts stops it too', async () => {
  let started: () => void = () => undefined;
  let acting: () => void = () => undefined;
  const reachedAct = new Promise<void>((resolve) => { acting = resolve; });
  const control = {
    status: () => Promise.resolve({ manager: 'systemd', installed: false, packaged: false, autostart: false, running: false, answering: false, version: null }),
    act: () => new Promise<void>((resolve) => { started = resolve; acting(); }),
  };
  const stopper = createQuitStopper(control, () => true);
  const starting = appImageAutoStart(control, true, stopper);
  await reachedAct;
  assert.equal(stopper.pending(), true);
  started();
  assert.equal((await starting).started, true);
});
