// main/coreClient.test.ts — the core CLI client against the shared contract fixtures
// (gocore/contract/v1/, the same files the Go tests reproduce byte for byte), plus the
// real execFile runner with a Node script standing in for the binary.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {
  CoreBinaryError,
  CoreOutputError,
  CoreProviderError,
  CoreTimeoutError,
  createCoreClient,
  execFileRunner,
  authorizeUrlOf,
  parseConnectedRun,
  parseInsightsRun,
  parseDeletedRun,
  parseLoginRun,
  parseRawRun,
  parseUsageRun,
  parseVersionRun,
  spawnStreamRunner,
  requireFresh,
  resolveCoreBinary,
  type CoreRun,
  type CoreRunner,
} from './coreClient';
import { FormatDriftError } from '../services/_shape';

// Compiled test: dist/main/ → project root two levels up.
const FIXTURES = path.join(__dirname, '..', '..', 'gocore', 'contract', 'v1');
const fixture = (name: string): string => fs.readFileSync(path.join(FIXTURES, `${name}.json`), 'utf8');
const runOf = (name: string, exitCode: number): CoreRun => ({ exitCode, stdout: fixture(name) });

test('every shared fixture is read by this client (none left untested)', () => {
  const files = fs.readdirSync(FIXTURES).filter((f) => f.endsWith('.json')).sort();
  assert.deepEqual(files, [
    'account-connected.json', 'account-deleted.json',
    'error-format-drift.json', 'error-insights-drift.json', 'error-not-ready.json', 'error-signed-out.json', 'error-timeout.json',
    'error-unavailable-reason.json', 'error-unavailable.json', 'error-usage.json',
    'insights-claude.json', 'insights-empty.json', 'login-authorize.json', 'raw.json',
    'service-result.json', 'service-status.json',
    'usage-claude.json', 'usage-count-window.json', 'usage-offers.json', 'usage-ok.json', 'usage-stale.json', 'version.json',
  ]);
  // service-status and service-result (#371) are read by main/serviceControl.ts (#372,
  // serviceControl.test.ts).
  // The service's own documents (#248), read by main/serviceClient.ts (#182, serviceClient.test.ts);
  // the settings ones (#284) by main/serviceSettings.ts (#337, serviceSettings.test.ts);
  // snapshot (#326), snapshot-overpace (#435), snapshot-offer (#548) and history (#339) by
  // main/serviceSnapshot.ts (#341, serviceSnapshot.test.ts),
  // tip-params is the snapshot tips' parameter names (#376, serviceSnapshot.test.ts).
  const service = fs.readdirSync(path.join(FIXTURES, 'service')).filter((f) => f.endsWith('.json')).sort();
  assert.deepEqual(service, [
    'error-invalid-settings.json', 'error-not-read.json', 'health.json', 'history.json', 'settings.json',
    'snapshot-offer.json', 'snapshot-overpace.json', 'snapshot.json', 'tip-params.json', 'usage-list.json', 'usage-not-read.json',
  ]);
});

test('usage-ok: RawAccountUsage with ISO strings, every window field', () => {
  const result = parseUsageRun(runOf('usage-ok', 0), 'fake');
  assert.equal(result.stale, false);
  assert.equal(result.staleReason, null);
  assert.equal(result.fetchedAt, '2026-10-31T21:10:00Z');
  assert.deepEqual(result.usage, {
    planTier: 'plus',
    subscriptionRenewsAt: null,
    quotaWindows: [
      { id: 'five-hour', label: '5 hours', periodType: 'rolling-hours', periodLength: 5, unit: 'percentage', used: 21, total: 100, resetsAt: '2026-10-31T22:10:00Z' },
      { id: 'weekly', label: '7 days', periodType: 'rolling-days', periodLength: 7, unit: 'percentage', used: 42, total: 100, resetsAt: '2026-11-07T21:10:00Z' },
    ],
  });
});

test('usage-claude: the Claude windows from the status line, no plan tier', () => {
  const { usage } = parseUsageRun(runOf('usage-claude', 0), 'claude');
  assert.equal(usage.planTier, null);
  assert.deepEqual(usage.quotaWindows.map((w) => [w.id, w.periodType, w.periodLength, w.used, w.resetsAt]), [
    ['claude-5h', 'rolling-hours', 5, 23.5, '2026-11-01T22:00:00Z'],
    ['claude-7d', 'rolling-days', 7, 41, '2026-11-07T17:00:00Z'],
  ]);
});

test('usage-count-window: billing-cycle count window and renewal date', () => {
  const { usage } = parseUsageRun(runOf('usage-count-window', 0), 'fake');
  assert.equal(usage.planTier, null);
  assert.equal(usage.subscriptionRenewsAt, '2026-11-30T21:10:00Z');
  assert.deepEqual(usage.quotaWindows.map((w) => [w.id, w.periodType, w.periodLength, w.unit, w.used, w.total]), [['credits', 'billing-cycle', 1, 'count', 250, 1000]]);
});

test('usage-offers: an offer and a window of unknown period (#545)', () => {
  const { usage } = parseUsageRun(runOf('usage-offers', 0), 'fake');
  assert.equal(usage.planTier, 'plus');
  assert.deepEqual(usage.quotaWindows.map((w) => [w.id, w.periodType, w.periodLength, w.used, w.total, w.resetsAt]), [
    ['five-hour', 'rolling-hours', 5, 21, 100, '2026-10-31T22:10:00Z'],
    ['weekly', 'rolling-days', 7, 42, 100, '2026-11-07T21:10:00Z'],
    // An unknown window is a normal window that declares billing-cycle with a
    // null periodLength: shown, never paced (the idiom budget.hasPacing reads).
    ['bonus', 'billing-cycle', null, 12, null, null],
  ]);
  assert.deepEqual(usage.offers, [{
    label: '2x',
    factor: 2,
    upTo: true,
    windows: ['five-hour', 'weekly'],
    startsAt: '2026-10-30T21:10:00Z',
    endsAt: '2026-11-03T16:00:00Z',
    source: 'provider',
  }]);
});

test('usage-ok has no offers key at all (#545)', () => {
  const { usage } = parseUsageRun(runOf('usage-ok', 0), 'fake');
  assert.equal('offers' in usage, false);
});

test('a malformed offer is a CoreOutputError naming its field (#545)', () => {
  const cases: Array<[string, unknown, string]> = [
    ['label', '', 'usage.offers[0].label'],
    ['factor', 0, 'usage.offers[0].factor'],
    ['factor', Number.NaN, 'usage.offers[0].factor'],
    ['factor', '2', 'usage.offers[0].factor'],
    ['upTo', 'yes', 'usage.offers[0].upTo'],
    ['windows', [], 'usage.offers[0].windows'],
    ['windows', [''], 'usage.offers[0].windows'],
    ['startsAt', 5, 'usage.offers[0].startsAt'],
    ['source', 'hand', 'usage.offers[0].source'],
  ];
  for (const [field, value, want] of cases) {
    const broken = JSON.parse(fixture('usage-offers')) as { usage: { offers: Array<Record<string, unknown>> } };
    const first = broken.usage.offers[0];
    assert.ok(first);
    first[field] = value;
    const stdout = `${JSON.stringify(broken)}\n`;
    assert.throws(() => parseUsageRun({ exitCode: 0, stdout }, 'fake'), (err: unknown) => {
      return err instanceof CoreOutputError && err.message.includes(want);
    }, `${field}=${String(value)}`);
  }
  const notArray = JSON.parse(fixture('usage-offers')) as { usage: Record<string, unknown> };
  notArray.usage.offers = 5;
  assert.throws(() => parseUsageRun({ exitCode: 0, stdout: `${JSON.stringify(notArray)}\n` }, 'fake'), (err: unknown) => {
    return err instanceof CoreOutputError && err.message.includes('usage.offers must be an array');
  });
});

test('a window with an unknown periodType (or null) is refused', () => {
  for (const periodType of ['monthly', null]) {
    const doc = JSON.parse(fixture('usage-ok')) as { usage: { quotaWindows: Array<Record<string, unknown>> } };
    const firstWindow = doc.usage.quotaWindows[0];
    assert.ok(firstWindow);
    firstWindow.periodType = periodType;
    assert.throws(() => parseUsageRun({ exitCode: 0, stdout: `${JSON.stringify(doc)}\n` }, 'fake'), (err: unknown) => {
      return err instanceof CoreOutputError && err.message.includes('usage.quotaWindows[0].periodType');
    }, String(periodType));
  }
});

test('usage-stale: exit 0 with the stale mark and its reason', () => {
  const result = parseUsageRun(runOf('usage-stale', 0), 'fake');
  assert.equal(result.stale, true);
  assert.deepEqual(result.staleReason, { code: 'unavailable', message: 'Provider is temporarily unavailable', reason: null });
  assert.equal(result.usage.quotaWindows.length, 2);
});

for (const [name, code] of [
  ['error-signed-out', 'signed_out'],
  ['error-not-ready', 'not_ready'],
  ['error-timeout', 'timeout'],
  ['error-unavailable', 'unavailable'],
] as const) {
  test(`${name}: exit 1 → CoreProviderError ${code}`, () => {
    assert.throws(() => parseUsageRun(runOf(name, 1), 'fake'), (err: unknown) => err instanceof CoreProviderError && err.code === code && err.provider === 'fake');
  });
}

test('error-format-drift: becomes the FormatDriftError of the TypeScript services (shape only)', () => {
  assert.throws(() => parseUsageRun(runOf('error-format-drift', 1), 'fake'), (err: unknown) => {
    assert.ok(err instanceof FormatDriftError);
    assert.equal(err.endpointLabel, '/usage');
    assert.deepEqual(err.shape, { active: 'boolean', items: [{ remaining: 'number' }], label: 'string', reset: 'null' });
    return true;
  });
});

test('insights-claude: ClaudeLocalInsights as the core counts them (#298)', () => {
  const insights = parseInsightsRun(runOf('insights-claude', 0));
  assert.deepEqual(insights, {
    computedAt: '2026-10-31T21:10:00Z',
    windowDays: 7,
    sessionsAnalyzed: 1,
    totalOutputTokens: 4000,
    highContextOutputTokens: 1000,
    longSessionOutputTokens: 0,
    highContextSharePercent: 25,
    longSessionSharePercent: 0,
    topTools: [{ name: 'Bash', sharePercent: 50 }, { name: 'Read', sharePercent: 50 }],
    daily: [{ date: '2026-10-31', outputTokens: 4000, highContextOutputTokens: 1000 }],
    firstSessionStartByDay: { '2026-10-31': '2026-10-31T08:00:00.000Z' },
  });
});

test('insights-empty: no output tokens in the window is null, not an error', () => {
  assert.equal(parseInsightsRun(runOf('insights-empty', 0)), null);
});

test('error-insights-drift: the FormatDriftError of the drift report, shape only', () => {
  assert.throws(() => parseInsightsRun(runOf('error-insights-drift', 1)), (err: unknown) => {
    assert.ok(err instanceof FormatDriftError);
    assert.equal(err.endpointLabel, 'projects/*/*.jsonl');
    assert.ok(err.shape !== null);
    return true;
  });
});

test('insights documents with a wrong field or for another provider are CoreOutputError', () => {
  const good = JSON.parse(fixture('insights-claude')) as { insights: Record<string, unknown> };
  for (const [field, value] of [['totalOutputTokens', '4000'], ['topTools', null], ['daily', [{ date: 1 }]], ['firstSessionStartByDay', []], ['highContextSharePercent', 'x']] as const) {
    const doc = { ...good, insights: { ...good.insights, [field]: value } };
    assert.throws(() => parseInsightsRun({ exitCode: 0, stdout: JSON.stringify(doc) }), CoreOutputError, field);
  }
  assert.throws(() => parseInsightsRun({ exitCode: 0, stdout: fixture('insights-claude').replace('"claude"', '"codex"') }), CoreOutputError);
  assert.throws(() => parseInsightsRun(runOf('error-usage', 2)), CoreOutputError);
});

test('insights(): `insights claude --json --days N` with the core deadline', async () => {
  const rec = recordingRunner({ exitCode: 0, stdout: fixture('insights-empty') });
  assert.equal(await createCoreClient({ binary: () => 'core', run: rec.runner }).insights(8), null);
  assert.deepEqual(rec.calls.map((c) => [c.args, c.stdin, c.timeoutMs]), [[['insights', 'claude', '--json', '--days', '8', '--timeout', '120s'], null, 135000]]);
});

test('error-usage: exit 2 is a bug in our arguments, reported with the core message', () => {
  assert.throws(() => parseUsageRun(runOf('error-usage', 2), 'fake'), (err: unknown) => err instanceof CoreOutputError && /rejected the arguments: Unknown provider: nope/.test(err.message));
});

test('version.json: name, version, os, arch', () => {
  assert.deepEqual(parseVersionRun(runOf('version', 0)), { name: 'aipermiler', version: 'dev', os: 'linux', arch: 'amd64' });
  assert.throws(() => parseVersionRun({ exitCode: 2, stdout: fixture('error-usage') }), CoreOutputError);
});

test('documents that contradict the exit code, the provider or the schema are CoreOutputError', () => {
  const cases: CoreRun[] = [
    { exitCode: 0, stdout: fixture('error-unavailable') },
    { exitCode: 1, stdout: fixture('usage-ok') },
    { exitCode: 3, stdout: fixture('usage-ok') },
    { exitCode: 0, stdout: fixture('usage-ok').replace('"schemaVersion":1', '"schemaVersion":2') },
    { exitCode: 0, stdout: 'Codex · 5h 21%\n' },
    { exitCode: 0, stdout: '[]' },
    { exitCode: 0, stdout: fixture('usage-ok').replace('"stale":false', '"stale":true') },
    { exitCode: 0, stdout: fixture('usage-ok').replace('"periodType":"rolling-hours"', '"periodType":"hourly"') },
    { exitCode: 0, stdout: fixture('usage-ok').replace('"used":21', '"used":"21"') },
    { exitCode: 0, stdout: fixture('usage-ok').replace('"quotaWindows":[', '"quotaWindows":null,"x":[') },
  ];
  for (const run of cases) assert.throws(() => parseUsageRun(run, 'fake'), CoreOutputError, run.stdout);
  assert.throws(() => parseUsageRun(runOf('usage-ok', 0), 'codex'), /another provider/);
});

test('an output that is not JSON never reaches the error message (it could hold provider data)', () => {
  assert.throws(() => parseUsageRun({ exitCode: 0, stdout: '{"secret-ish": 42' }, 'fake'), (err: unknown) => err instanceof CoreOutputError && !err.message.includes('secret-ish'));
});

test('an unknown error or stale code is read as unavailable (versioning rule)', () => {
  const unknownError = fixture('error-unavailable').replace('"code":"unavailable"', '"code":"quota_paused"');
  assert.throws(() => parseUsageRun({ exitCode: 1, stdout: unknownError }, 'fake'), (err: unknown) => err instanceof CoreProviderError && err.code === 'unavailable');
  const unknownStale = fixture('usage-stale').replace('"code":"unavailable"', '"code":"quota_paused"');
  assert.equal(parseUsageRun({ exitCode: 0, stdout: unknownStale }, 'fake').staleReason?.code, 'unavailable');
});

test('additive fields are ignored (versioning rule)', () => {
  const extended = fixture('usage-ok').replace('"stale":false', '"stale":false,"futureField":{"a":1}');
  assert.equal(parseUsageRun({ exitCode: 0, stdout: extended }, 'fake').usage.quotaWindows.length, 2);
});

function recordingRunner(result: CoreRun): { runner: CoreRunner; calls: { binary: string; args: string[]; stdin: string | null; timeoutMs: number }[] } {
  const calls: { binary: string; args: string[]; stdin: string | null; timeoutMs: number }[] = [];
  return {
    calls,
    runner: (binary, args, stdin, timeoutMs) => {
      calls.push({ binary, args, stdin, timeoutMs });
      return Promise.resolve(result);
    },
  };
}

test('usage(): --json, the core deadline and the provider flags; a secret only on stdin', async () => {
  const ok = { exitCode: 0, stdout: fixture('usage-ok') };
  const plain = recordingRunner(ok);
  await createCoreClient({ binary: () => '/opt/core/aipermiler', run: plain.runner }).usage({ provider: 'fake', flags: ['--host', 'github.com'] });
  assert.deepEqual(plain.calls, [{ binary: '/opt/core/aipermiler', args: ['usage', 'fake', '--json', '--timeout', '120s', '--host', 'github.com'], stdin: null, timeoutMs: 135000 }]);

  const withSecret = recordingRunner(ok);
  await createCoreClient({ binary: () => '/opt/core/aipermiler', run: withSecret.runner }).usage({ provider: 'fake', flags: [], secret: 'synthetic-token-value' });
  const call = withSecret.calls[0];
  assert.ok(call);
  assert.equal(call.stdin, 'synthetic-token-value');
  assert.equal(call.args.at(-1), '--secret-stdin');
  assert.ok(!call.args.some((arg) => arg.includes('synthetic-token-value')), 'the secret never goes in argv');
});

test('version(): `version --json` with a short timeout', async () => {
  const rec = recordingRunner({ exitCode: 0, stdout: fixture('version') });
  const version = await createCoreClient({ binary: () => 'core', run: rec.runner }).version();
  assert.equal(version.version, 'dev');
  assert.deepEqual(rec.calls.map((c) => [c.args, c.timeoutMs]), [[['version', '--json'], 5000]]);
});

test('a binary that cannot be resolved fails that call, not the client', async () => {
  const client = createCoreClient({ binary: () => { throw new CoreBinaryError('AIPERMILER_CORE_BIN must be an absolute path'); } });
  await assert.rejects(client.version(), CoreBinaryError);
});

test('resolveCoreBinary: override, packaged resources, development core-bin', () => {
  const bundled = new Set<string>();
  const exists = (p: string): boolean => bundled.has(p);
  const base = { env: {}, isPackaged: false, resourcesPath: path.join(path.sep, 'app', 'resources'), appPath: path.join(path.sep, 'repo'), platform: 'linux' as const, exists };
  assert.equal(resolveCoreBinary(base), path.join(path.sep, 'repo', 'core-bin', 'aipermiler-core'));
  bundled.add(path.join(path.sep, 'app', 'resources', 'core', 'aipermiler-core'));
  bundled.add(path.join(path.sep, 'app', 'resources', 'core', 'aipermiler-core.exe'));
  assert.equal(resolveCoreBinary({ ...base, isPackaged: true }), path.join(path.sep, 'app', 'resources', 'core', 'aipermiler-core'));
  assert.equal(resolveCoreBinary({ ...base, isPackaged: true, platform: 'win32' }), path.join(path.sep, 'app', 'resources', 'core', 'aipermiler-core.exe'));
  const override = path.resolve('custom', 'aipermiler-core');
  assert.equal(resolveCoreBinary({ ...base, isPackaged: true, env: { AIPERMILER_CORE_BIN: override } }), override);
  assert.throws(() => resolveCoreBinary({ ...base, env: { AIPERMILER_CORE_BIN: 'relative/aipermiler-core' } }), CoreBinaryError);
});

// Decision 6 on #152 (#373): the Linux .deb of the app ships no core; it runs the core
// package's fixed path, never a PATH lookup. The AppImage keeps its bundled one.
test('resolveCoreBinary: a packaged Linux app without a bundled core runs /usr/bin/aipermiler-core', () => {
  const base = { env: {}, isPackaged: true, resourcesPath: '/opt/AIpermiler/resources', appPath: '/opt/AIpermiler/resources/app.asar', platform: 'linux' as const };
  assert.equal(resolveCoreBinary({ ...base, exists: () => false }), '/usr/bin/aipermiler-core');
  const bundled = path.join('/opt/AIpermiler/resources', 'core', 'aipermiler-core');
  assert.equal(resolveCoreBinary({ ...base, exists: (p) => p === bundled }), bundled);
  // Windows (#374): the installer puts the core in its own folder, outside the app's.
  const win = { ...base, platform: 'win32' as const, resourcesPath: 'C:\\Users\\u\\AppData\\Local\\Programs\\AIpermiler\\resources', env: { LOCALAPPDATA: 'C:\\Users\\u\\AppData\\Local' } };
  assert.equal(resolveCoreBinary({ ...win, exists: () => false }), path.join('C:\\Users\\u\\AppData\\Local', 'Programs', 'aipermiler-core', 'aipermiler-core.exe'));
  assert.throws(() => resolveCoreBinary({ ...win, env: {}, exists: () => false }), CoreBinaryError);
  // macOS (#375): the installer's core component in /usr/local/bin, in every user's PATH.
  assert.equal(resolveCoreBinary({ ...base, platform: 'darwin', exists: () => false }), '/usr/local/bin/aipermiler-core');
});

// The real runner, with Node itself as the "binary" (cross-platform, no shell).
const node = process.execPath;

test('execFileRunner: stdout and exit code of a non-zero exit, stdin delivered and closed', async () => {
  const script = "let s='';process.stdin.on('data',d=>s+=d).on('end',()=>{process.stdout.write(JSON.stringify({got:s}));process.exitCode=1})";
  assert.deepEqual(await execFileRunner(node, ['-e', script], 'synthetic-secret', 10000), { exitCode: 1, stdout: '{"got":"synthetic-secret"}' });
  // Without a secret stdin is still closed: a binary that reads it does not hang.
  assert.deepEqual(await execFileRunner(node, ['-e', script], null, 10000), { exitCode: 1, stdout: '{"got":""}' });
});

test('execFileRunner: missing binary → CoreBinaryError, no answer in time → CoreTimeoutError', async () => {
  await assert.rejects(execFileRunner(path.join(__dirname, 'no-such-core-binary'), [], null, 10000), CoreBinaryError);
  await assert.rejects(execFileRunner(node, ['-e', 'setTimeout(()=>{},10000)'], null, 300), CoreTimeoutError);
});

test('execFileRunner: an output over the size limit is refused', async () => {
  await assert.rejects(execFileRunner(node, ['-e', "process.stdout.write('x'.repeat(2*1024*1024))"], null, 10000), CoreOutputError);
});

test('requireFresh: the usage of a fresh result; a stale one throws its reason', () => {
  const fresh = parseUsageRun(runOf('usage-ok', 0), 'fake');
  assert.equal(requireFresh(fresh, 'fake'), fresh.usage);
  const stale = parseUsageRun(runOf('usage-stale', 0), 'fake');
  assert.throws(() => requireFresh(stale, 'fake'), (err: unknown) => err instanceof CoreProviderError && err.code === 'unavailable' && err.message === 'Provider is temporarily unavailable');
});

test('error-unavailable-reason: the reason reaches CoreProviderError (#179)', () => {
  assert.throws(() => parseUsageRun(runOf('error-unavailable-reason', 1), 'fake'), (err: unknown) => err instanceof CoreProviderError && err.code === 'unavailable' && err.reason === 'enterprise_managed_seat');
  assert.throws(() => parseUsageRun(runOf('error-unavailable', 1), 'fake'), (err: unknown) => err instanceof CoreProviderError && err.reason === null);
});

test('account documents: connected, deleted, raw; errors as for usage', () => {
  assert.equal(parseConnectedRun(runOf('account-connected', 0), 'fake'), 'octo');
  assert.doesNotThrow(() => { parseDeletedRun(runOf('account-deleted', 0), 'fake'); });
  assert.deepEqual(parseRawRun(runOf('raw', 0), 'fake'), { endpointLabel: '{api}/fake', response: { z: 1, a: [true, null] } });
  assert.throws(() => parseConnectedRun(runOf('error-signed-out', 1), 'fake'), (err: unknown) => err instanceof CoreProviderError && err.code === 'signed_out');
  assert.throws(() => parseConnectedRun(runOf('error-usage', 2), 'fake'), /rejected the arguments/);
  assert.throws(() => parseConnectedRun(runOf('account-deleted', 0), 'fake'), CoreOutputError);
  assert.throws(() => { parseDeletedRun(runOf('account-connected', 0), 'fake'); }, CoreOutputError);
  assert.throws(() => parseRawRun(runOf('account-connected', 1), 'fake'), CoreOutputError);
});

test('login: the authorize event, then the result on the last line', () => {
  const event = fixture('login-authorize').trim();
  assert.equal(authorizeUrlOf(event, 'fake'), 'https://github.com/login/oauth/authorize?client_id=Iv1.synthetic&state=synthetic');
  assert.equal(authorizeUrlOf(event, 'copilot'), null);
  assert.equal(authorizeUrlOf(fixture('account-connected'), 'fake'), null);
  assert.equal(authorizeUrlOf('not json', 'fake'), null);
  assert.equal(parseLoginRun({ exitCode: 0, stdout: fixture('login-authorize') + fixture('account-connected') }, 'fake'), 'octo');
  assert.throws(() => parseLoginRun({ exitCode: 1, stdout: fixture('login-authorize') + fixture('error-timeout') }, 'fake'), (err: unknown) => err instanceof CoreProviderError && err.code === 'timeout');
});

test('tokenSet/tokenDelete/raw/login: arguments, token and client secret only on stdin', async () => {
  const rec = recordingRunner({ exitCode: 0, stdout: fixture('account-connected') });
  const client = createCoreClient({ binary: () => 'core', run: rec.runner });
  assert.equal(await client.tokenSet({ provider: 'fake', flags: ['--account', 'a1'], token: 'synthetic-pat', verify: true }), 'octo');
  await client.tokenSet({ provider: 'fake', flags: ['--account', 'a1'], token: 'synthetic-pat', verify: false });
  assert.deepEqual(rec.calls.map((c) => [c.args, c.stdin]), [
    [['token', 'set', 'fake', '--json', '--timeout', '120s', '--account', 'a1'], 'synthetic-pat'],
    [['token', 'set', 'fake', '--json', '--timeout', '120s', '--account', 'a1', '--no-verify'], 'synthetic-pat'],
  ]);
  const del = recordingRunner({ exitCode: 0, stdout: fixture('account-deleted') });
  await createCoreClient({ binary: () => 'core', run: del.runner }).tokenDelete({ provider: 'fake', flags: ['--account', 'a1'] });
  assert.deepEqual(del.calls.map((c) => [c.args, c.stdin]), [[['token', 'delete', 'fake', '--json', '--timeout', '120s', '--account', 'a1'], null]]);

  const streamed: { args: string[]; stdin: string | null; timeoutMs: number }[] = [];
  const urls: string[] = [];
  const login = createCoreClient({
    binary: () => 'core',
    stream: (_binary, args, stdin, timeoutMs, onLine) => {
      streamed.push({ args, stdin, timeoutMs });
      onLine(fixture('login-authorize').trim());
      onLine(fixture('account-connected').trim());
      return Promise.resolve({ exitCode: 0, stdout: fixture('login-authorize') + fixture('account-connected') });
    },
  });
  assert.equal(await login.login({ provider: 'fake', flags: ['--account', 'a1', '--client-id', 'Iv1.synthetic'], clientSecret: 'synthetic-secret', onAuthorize: (url) => { urls.push(url); } }), 'octo');
  assert.deepEqual(urls, ['https://github.com/login/oauth/authorize?client_id=Iv1.synthetic&state=synthetic']);
  assert.deepEqual(streamed, [{ args: ['login', 'fake', '--json', '--timeout', '300s', '--account', 'a1', '--client-id', 'Iv1.synthetic'], stdin: 'synthetic-secret', timeoutMs: 315000 }]);
  for (const call of [...rec.calls, ...streamed]) assert.ok(!call.args.some((a) => a.includes('synthetic-pat') || a.includes('synthetic-secret')), 'secrets never in argv');
});

test('spawnStreamRunner: each line before the process ends, stdin delivered, exit code kept', async () => {
  const seen: { line: string; at: number }[] = [];
  const script = "let s='';process.stdin.on('data',d=>s+=d).on('end',()=>{process.stdout.write('first '+s+'\\n');setTimeout(()=>{process.stdout.write('second\\n');process.exitCode=1},300)})";
  const started = Date.now();
  const run = await spawnStreamRunner(node, ['-e', script], 'synthetic', 10000, (line) => { seen.push({ line, at: Date.now() - started }); });
  assert.deepEqual(seen.map((s) => s.line), ['first synthetic', 'second']);
  assert.ok((seen[1]?.at ?? 0) - (seen[0]?.at ?? 0) >= 200, 'the first line arrived before the second was written');
  assert.deepEqual(run, { exitCode: 1, stdout: 'first synthetic\nsecond\n' });
  await assert.rejects(spawnStreamRunner(path.join(__dirname, 'no-such-core-binary'), [], null, 10000, () => undefined), CoreBinaryError);
  await assert.rejects(spawnStreamRunner(node, ['-e', 'setTimeout(()=>{},10000)'], null, 300, () => undefined), CoreTimeoutError);
});
