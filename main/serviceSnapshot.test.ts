// main/serviceSnapshot.test.ts — the pacing snapshot client (#341) against the service's
// own fixtures (gocore/contract/v1/service/snapshot.json, snapshot-overpace.json,
// history.json): parsing, the
// mapping to the renderer's types, the account without a service, and the client
// against a loopback fake service.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import type { AddressInfo } from 'node:net';
import { CoreProviderError, parseUsageRun } from './coreClient';
import { ServiceUnusableError } from './serviceClient';
import {
  accountFromSnapshot,
  accountWithoutService,
  ServiceDownError,
  createSnapshotClient,
  lastGoodView,
  parseServiceHistory,
  parseServiceSnapshot,
  type SnapshotClient,
} from './serviceSnapshot';
import { at } from '../tests/support/at';
import { daysUntilReset } from '../budget';

const FIXTURES = path.join(__dirname, '..', '..', 'gocore', 'contract', 'v1');
const fixture = (name: string): string => fs.readFileSync(path.join(FIXTURES, `${name}.json`), 'utf8');
const IDENTITY = { accountId: 'a1', provider: 'codex' as const, label: 'Work' };
// The fixture's own moment (its fetchedAt): the calendar days to each reset count from it.
const FIXTURE_NOW = new Date('2026-11-04T14:55:00Z');

function unusableReason(fn: () => unknown): string {
  try {
    fn();
  } catch (err) {
    if (err instanceof ServiceUnusableError) return err.reason;
    throw err;
  }
  assert.fail('expected a ServiceUnusableError');
}

test('snapshot fixture: usage document as /usage reads it, pacing in the windows order', () => {
  const read = parseServiceSnapshot(200, fixture('service/snapshot'), 'fake');
  assert.equal(read.result.fetchedAt, '2026-11-04T14:55:00Z');
  assert.equal(read.result.stale, false);
  assert.deepEqual(read.result.usage.quotaWindows.map((w) => w.id), ['five-hour', 'weekly', 'premium', 'extra']);
  assert.equal(read.pacing.critical, 1);
  assert.deepEqual(read.pacing.windows.map((w) => w.id), ['five-hour', 'weekly', 'premium', 'extra']);
  assert.equal(at(read.pacing.windows, 0).trend, 'accelerating');
  assert.equal(at(read.pacing.windows, 3).used, null);
});

test('snapshot fixture: mapped to the widget types, exact values (I-4), null stays null (I-5)', () => {
  const account = accountFromSnapshot(IDENTITY, parseServiceSnapshot(200, fixture('service/snapshot'), 'fake'), undefined, FIXTURE_NOW);
  assert.equal(account.accountId, 'a1');
  assert.equal(account.stale, false);
  assert.equal(account.lastUpdatedAt, '2026-11-04T14:55:00Z');
  assert.equal(account.serviceDown, undefined);
  // critical = 1: the weekly window opens first, its fields are on the account.
  assert.equal(account.criticalWindow?.id, 'weekly');
  assert.equal(account.projectedUsage, 84.50549450549451);
  assert.equal(account.workingDaysUntilReset, 3.75);

  const [fiveHour, weekly, premium, extra] = account.windows;
  assert.ok(fiveHour && weekly && premium && extra);
  // Rolling hours: read in hours, no days to reset.
  assert.deepEqual(fiveHour.hourly, { hoursLeft: 2, projectedAtReset: 52, autonomyHours: 6.363636363636363 });
  assert.equal(fiveHour.projectedUsage, 52);
  assert.equal(fiveHour.daysUntilReset, null);
  assert.equal(fiveHour.instantRate, 11);
  // The gauge's reference is the target (D-3.13), not the ceiling.
  assert.equal(fiveHour.sustainableRate, 20);
  // The ceiling stays apart as a limit (#72).
  assert.equal(fiveHour.ceiling, 35);
  // Where the used quota would be now (D-3.29): the ideal of the main value's colour (#65).
  assert.equal(fiveHour.idealUsed, 60);
  assert.deepEqual(fiveHour.verdict, { kind: 'on-track' });
  // The instant trend (D-3.28) drives the gauge arrows (#304).
  assert.equal(fiveHour.trend, 'accelerating');
  assert.deepEqual(fiveHour.chart, []);

  assert.deepEqual(weekly.verdict, { kind: 'on-track', perUnit: 13.714285714285714, idealPerUnit: 14.285714285714286 });
  assert.deepEqual(weekly.redistribution, { perUnit: 13.714285714285714, idealPerUnit: 14.285714285714286, unitsLeft: 4.375 });
  assert.deepEqual(weekly.todayBudget, { budget: 16, usedToday: 10 });
  assert.equal(weekly.efficiencyIndex, 1.1607142857142858);
  assert.equal(weekly.idealUsed, 46.42857142857143);
  assert.equal(weekly.estimatedAutonomyWorkingDays, 5.055555555555555);
  // Whole calendar days to the reset, as budget.daysUntilReset showed them (#376): the
  // core's 3.75 is in 24-hour days on a rolling window; R keeps its decimal.
  // Calendar days count in the local time zone: the expected value too (4 in Europe).
  const weeklyDays = daysUntilReset('2026-11-08T09:00:00Z', FIXTURE_NOW);
  assert.equal(weekly.daysUntilReset, weeklyDays);
  assert.equal(account.daysUntilReset, weeklyDays);
  assert.equal(weekly.preliminary, false);
  assert.deepEqual(weekly.deltaStats, { peak: 15, avg: 10, streakUnderBudget: 3 });
  // The consistency (D-3.22, #67): the mean distance from the daily share, 0 on the ideal.
  assert.deepEqual(weekly.efficiencyRating, { stars: 3, avgRatio: 0.3333333333333333 });
  // The pace percent (D-3.30, #67): 100 / the efficiency index.
  assert.equal(weekly.pacePercent, 86.15384615384615);
  assert.equal(fiveHour.pacePercent, null);
  // The tip as the texts name its numbers, rounded as budget.ts did (#376).
  assert.deepEqual(weekly.dailyTip, { key: 'unused', params: { unusedPercent: 15 } });
  assert.equal(weekly.chart.length, 9);
  assert.deepEqual(at(weekly.chart, 4), { date: '2026-11-02', delta: 10, fullShare: 14.285714285714286, dayUnit: 1, budget: 14.901960784313726, upcoming: false, overBudget: false });
  assert.equal(weekly.tokenYield, null);
  assert.equal(weekly.trend, null);

  // No pacing: no tip is "none", the verdict says no pacing.
  assert.deepEqual(premium.verdict, { kind: 'no-pacing' });
  assert.deepEqual(premium.dailyTip, { key: 'none', params: {} });
  assert.equal(premium.todayBudget, null);
  assert.equal(premium.idealUsed, null);
  assert.equal(premium.daysUntilReset, daysUntilReset('2026-11-30T00:00:00Z', FIXTURE_NOW));
  assert.equal(extra.efficiencyRating, null);
});

const snapshotDoc = (): Record<string, unknown> => JSON.parse(fixture('service/snapshot')) as Record<string, unknown>;
function withWeekly(change: (w: Record<string, unknown>) => void): string {
  const doc = snapshotDoc();
  const pacing = doc.pacing as { windows: Record<string, unknown>[] };
  change(at(pacing.windows, 1));
  return JSON.stringify(doc);
}

test('over-pace fixture: the weekly window runs out first, so the widget shows the autonomy', () => {
  const account = accountFromSnapshot(IDENTITY, parseServiceSnapshot(200, fixture('service/snapshot-overpace'), 'fake'), undefined, FIXTURE_NOW);
  const weekly = account.windows.find((w) => w.window.id === 'weekly');
  assert.ok(weekly);
  assert.equal(weekly.verdict.kind, 'at-risk');
  assert.ok(weekly.overuse);
  assert.ok((weekly.projectedUsage ?? 0) > 100);
  // The condition of renderer/visibility.ts showAutonomy: the autonomy shows.
  const autonomy = weekly.estimatedAutonomyWorkingDays;
  const left = weekly.workingDaysUntilReset;
  assert.ok(autonomy !== null && left !== null && autonomy < left);
});

test('verdict numbers follow the rule that decided it (§3.10)', () => {
  const verdictOf = (body: string): unknown => at(accountFromSnapshot(IDENTITY, parseServiceSnapshot(200, body, 'fake')).windows, 1).verdict;
  // Pace: the redistribution plus the current pace.
  assert.deepEqual(verdictOf(withWeekly((w) => { w.judgement = { verdict: 'at-risk', reason: 'pace', autonomyHours: null }; })),
    { kind: 'at-risk', perUnit: 13.714285714285714, idealPerUnit: 14.285714285714286, pacePerUnit: 11.868131868131869 });
  assert.deepEqual(verdictOf(withWeekly((w) => { w.judgement = { verdict: 'at-risk', reason: 'autonomy', autonomyHours: null }; })),
    { kind: 'at-risk', autonomyWorkingDays: 5.055555555555555 });
  assert.deepEqual(verdictOf(withWeekly((w) => { w.judgement = { verdict: 'at-risk', reason: 'projection', autonomyHours: null }; })),
    { kind: 'at-risk', projectedUsage: 84.50549450549451 });
  assert.deepEqual(verdictOf(withWeekly((w) => { w.judgement = { verdict: 'at-risk', reason: 'hourly', autonomyHours: 1.5 }; })),
    { kind: 'at-risk', autonomyHours: 1.5 });
  assert.deepEqual(verdictOf(withWeekly((w) => { w.judgement = { verdict: 'exhausted', reason: null, autonomyHours: null }; })),
    { kind: 'exhausted' });
});

test('local insights of the snapshot reach the window (yield) and the tip (cause)', () => {
  const body = withWeekly((w) => {
    w.tokenYield = { tokensPerPercent: 12000, trendPercent: -4.5, daysCompared: 6 };
    w.tip = { key: 'cause', params: { highPercent: 70, lowPercent: 20, days: 6 } };
  });
  const weekly = at(accountFromSnapshot(IDENTITY, parseServiceSnapshot(200, body, 'fake')).windows, 1);
  assert.deepEqual(weekly.tokenYield, { tokensPerPercent: 12000, trendPercent: -4.5, daysCompared: 6 });
  assert.deepEqual(weekly.dailyTip, { key: 'cause', params: { highPercent: 70, lowPercent: 20, days: 6 } });
});

// The renderer's tip texts, read from the dictionaries' source: the renderer is a
// separate ES-module project the main tests cannot import.
function tipTexts(locale: 'en' | 'it'): Map<string, string> {
  const source = fs.readFileSync(path.join(__dirname, '..', '..', 'renderer', 'i18n', `${locale}.ts`), 'utf8');
  const texts = new Map<string, string>();
  for (const m of source.matchAll(/'tips\.(\w+)':\s*(['"])((?:\\.|(?!\2).)*)\2/g)) {
    const [, key, , text] = m;
    if (key !== undefined && text !== undefined) texts.set(key, text);
  }
  return texts;
}

// The weekly window's tip; `resetsAt` moves the window's reset (usage and pacing alike).
function tipOfWeekly(tip: unknown, resetsAt?: string): { key: string; params: Record<string, number> } {
  const doc = JSON.parse(withWeekly((w) => { w.tip = tip; })) as { usage: { quotaWindows: Record<string, unknown>[] } };
  if (resetsAt) at(doc.usage.quotaWindows, 1).resetsAt = resetsAt;
  return at(accountFromSnapshot(IDENTITY, parseServiceSnapshot(200, JSON.stringify(doc), 'fake'), undefined, FIXTURE_NOW).windows, 1).dailyTip;
}

test('#376: every tip the core sends fills every placeholder of its text, in EN and IT', () => {
  // The core's parameter names per tip, the contract its Go test checks.
  const contract = (JSON.parse(fixture('service/tip-params')) as { tips: Record<string, string[]> }).tips;
  assert.deepEqual(Object.keys(contract).sort(), ['autonomy', 'cause', 'nearReset', 'nearResetToday', 'unused']);
  for (const locale of ['en', 'it'] as const) {
    const texts = tipTexts(locale);
    for (const [key, names] of Object.entries(contract)) {
      const text = texts.get(key);
      assert.ok(text, `${locale}: no text tips.${key}`);
      const tip = tipOfWeekly({ key, params: Object.fromEntries(names.map((n) => [n, 1.2345])) });
      assert.equal(tip.key, key);
      // {window} is the window's label, filled by the renderer itself (formatTip).
      const placeholders = [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).filter((n) => n !== 'window');
      for (const name of placeholders) {
        assert.ok(name !== undefined && Number.isFinite(tip.params[name]), `${locale}: tips.${key} needs {${String(name)}}, the tip has ${JSON.stringify(tip.params)}`);
      }
    }
  }
});

test('#376: tip numbers are rounded as budget.ts did; days to reset are whole calendar days', () => {
  assert.deepEqual(tipOfWeekly({ key: 'autonomy', params: { autonomy: 2.4444, workingUnitsToReset: 3.75, reduction: 34.8148 } }),
    { key: 'autonomy', params: { autonomyDays: 2.4, daysToReset: 3.8, reductionPercent: 35 } });
  assert.deepEqual(tipOfWeekly({ key: 'unused', params: { unused: 15.4945 } }),
    { key: 'unused', params: { unusedPercent: 15 } });
  // A v0.6.10 service still sends the rating tip it gave before #67: no text, no tip.
  assert.deepEqual(tipOfWeekly({ key: 'rating', params: { stars: 4, average: 1.1234 } }), { key: 'none', params: {} });
  // The core's days are 24-hour days on a rolling window; the text says calendar days,
  // as the window's "days to reset" (counted in the local time zone, as budget.ts did).
  const in175 = '2026-11-06T08:55:00Z';
  assert.deepEqual(tipOfWeekly({ key: 'nearReset', params: { days: 1.75, used: 81.25 } }, in175),
    { key: 'nearReset', params: { days: daysUntilReset(in175, FIXTURE_NOW), utilization: 81.3 } });
  const in04 = '2026-11-05T00:31:00Z';
  assert.deepEqual(tipOfWeekly({ key: 'nearResetToday', params: { days: 0.4, used: 90 } }, in04),
    { key: 'nearResetToday', params: { days: daysUntilReset(in04, FIXTURE_NOW), utilization: 90 } });
  assert.deepEqual(tipOfWeekly({ key: 'cause', params: { highPercent: 70.4, lowPercent: 19.6, days: 6 } }),
    { key: 'cause', params: { highPercent: 70, lowPercent: 20, days: 6 } });
});

test('#376: a tip without the numbers its text needs is no tip, never a raw placeholder', () => {
  assert.deepEqual(tipOfWeekly({ key: 'autonomy', params: { autonomyDays: 2, daysToReset: 3, reductionPercent: 30 } }), { key: 'none', params: {} });
  assert.deepEqual(tipOfWeekly({ key: 'unused', params: {} }), { key: 'none', params: {} });
});

test('#73 / E3: an exhausted window has no tip and the verdict says exhausted', () => {
  // The core gives no tip on an exhausted quota (TP-2, TP-9, E3): the widget hides the
  // tip section for `none` and the verdict carries the message.
  const body = withWeekly((w) => {
    w.used = 100;
    w.remaining = 0;
    w.tip = null;
    w.judgement = { verdict: 'exhausted', reason: null, autonomyHours: null };
  });
  const weekly = at(accountFromSnapshot(IDENTITY, parseServiceSnapshot(200, body, 'fake')).windows, 1);
  assert.deepEqual(weekly.dailyTip, { key: 'none', params: {} });
  assert.deepEqual(weekly.verdict, { kind: 'exhausted' });
});

test('a stale snapshot keeps the last values with the problem of the last read', () => {
  const read = parseServiceSnapshot(200, fixture('service/snapshot'), 'fake');
  const account = accountFromSnapshot(IDENTITY, read, { refreshing: true });
  assert.equal(account.stale, true);
  assert.equal(account.refreshing, true);
  assert.equal(account.windows.length, 4);
});

test('a snapshot error document is the account\'s answer; a malformed pacing means no usable service', () => {
  assert.throws(() => parseServiceSnapshot(503, fixture('service/error-not-read'), 'fake'), CoreProviderError);
  assert.equal(unusableReason(() => parseServiceSnapshot(404, fixture('error-usage'), 'fake')), 'unknown_account');
  const broken = [
    withWeekly((w) => { w.target = '1'; }),
    withWeekly((w) => { w.judgement = { verdict: 7, reason: null, autonomyHours: null }; }),
    withWeekly((w) => { w.id = 'monthly'; }),
    withWeekly((w) => { w.chart = null; }),
    JSON.stringify({ ...snapshotDoc(), pacing: { critical: 4, windows: (snapshotDoc().pacing as { windows: unknown[] }).windows } }),
    JSON.stringify({ ...snapshotDoc(), pacing: undefined }),
  ];
  for (const body of broken) assert.equal(unusableReason(() => parseServiceSnapshot(200, body, 'fake')), 'malformed', body.slice(0, 80));
});

test('enum values this client does not know read as the neutral value, not a broken snapshot', () => {
  const body = withWeekly((w) => {
    w.judgement = { verdict: 'cruising', reason: 'vibes', autonomyHours: null };
    w.trend = 'wobbling';
    w.tip = { key: 'newTip', params: { x: 1 } };
  });
  const read = parseServiceSnapshot(200, body, 'fake');
  const w = at(read.pacing.windows, 1);
  assert.deepEqual(w.judgement, { verdict: 'no-pacing', reason: null, autonomyHours: null });
  assert.equal(w.trend, null);
  assert.equal(w.tip, null);
});

test('Settings reads each account\'s last values from the last snapshot (renewal lock)', () => {
  const account = accountFromSnapshot(IDENTITY, parseServiceSnapshot(200, fixture('service/snapshot'), 'fake'));
  const empty = accountWithoutService({ ...IDENTITY, accountId: 'a2' }, null, { lastError: 'boom' });
  const view = lastGoodView({ generatedAt: '2026-11-04T14:55:00Z', accounts: [account, empty] });
  assert.deepEqual(Object.keys(view), ['a1']);
  const a1 = view.a1;
  assert.ok(a1);
  assert.equal(a1.lastUpdatedAt, '2026-11-04T14:55:00Z');
  assert.equal(a1.quotaWindows.length, 4);
  assert.deepEqual(lastGoodView(null), {});
});

test('unknown fields of the snapshot are ignored (additive v1)', () => {
  const body = withWeekly((w) => { w.futureField = { a: 1 }; });
  assert.equal(parseServiceSnapshot(200, body, 'fake').pacing.windows.length, 4);
});

test('fields added after v0.6.10 may be missing: a service of that version still serves the snapshot', () => {
  // The service runs on its own and can be older than the app (an update not yet
  // restarted, a core installed apart): idealUsed (#65), pacePercent (#67), overuse
  // and underuse (HYP#68) are then absent, read as unknown or none.
  const body = withWeekly((w) => { delete w.idealUsed; delete w.pacePercent; delete w.overuse; delete w.underuse; delete w.almostOut; });
  const w = at(parseServiceSnapshot(200, body, 'fake').pacing.windows, 1);
  assert.equal(w.idealUsed, null);
  assert.equal(w.pacePercent, null);
  assert.equal(w.overuse, null);
  assert.equal(w.underuse, null);
  assert.equal(w.almostOut, false);
});

test('HYP#68: over-use and under-use reach the widget snapshot as the service sends them', () => {
  const overuse = { step: 1, projection: 128.5, runsOutDay: '2026-11-06', runsOutAt: null };
  const underuse = { unused: 21, left: 50 };
  const body = withWeekly((w) => { w.overuse = overuse; w.underuse = underuse; w.almostOut = true; });
  const parsed = at(parseServiceSnapshot(200, body, 'fake').pacing.windows, 1);
  assert.deepEqual(parsed.overuse, overuse);
  assert.deepEqual(parsed.underuse, underuse);
  const mapped = at(accountFromSnapshot(IDENTITY, parseServiceSnapshot(200, body, 'fake')).windows, 1);
  assert.deepEqual([mapped.overuse, mapped.underuse, mapped.almostOut], [overuse, underuse, true]);
  assert.throws(() => parseServiceSnapshot(200, withWeekly((w) => { w.overuse = { ...overuse, step: 'one' }; }), 'fake'));
});

test('without a service: raw values, no pacing, most used window first, serviceDown', () => {
  const result = parseUsageRun({ exitCode: 0, stdout: fixture('usage-ok') }, 'fake');
  const account = accountWithoutService(IDENTITY, result);
  assert.equal(account.serviceDown, true);
  assert.equal(account.stale, false);
  assert.equal(account.lastUpdatedAt, result.fetchedAt);
  assert.equal(account.windows.length, result.usage.quotaWindows.length);
  for (const w of account.windows) {
    assert.equal(w.instantRate, null);
    assert.equal(w.todayBudget, null);
    assert.deepEqual(w.dailyTip, { key: 'none', params: {} });
    assert.ok(w.verdict.kind === 'no-pacing' || w.verdict.kind === 'exhausted');
  }
  const ratio = (w: { used: number; total: number | null }): number => (w.total ? w.used / w.total : w.used / 100);
  const mostUsed = [...result.usage.quotaWindows].sort((a, b) => ratio(b) - ratio(a))[0];
  assert.equal(account.criticalWindow?.id, mostUsed?.id);

  // A failed CLI read too: no values, the problem, still serviceDown.
  const empty = accountWithoutService(IDENTITY, null, { lastError: 'boom' });
  assert.equal(empty.serviceDown, true);
  assert.equal(empty.stale, true);
  assert.equal(empty.lastError, 'boom');
  assert.equal(empty.criticalWindow, null);
  assert.deepEqual(empty.windows, []);
});

test('history fixture: daily points and today\'s samples per window', () => {
  const history = parseServiceHistory(200, fixture('service/history'), 'fake');
  assert.equal(history.days, 7);
  const five = at(history.windows, 0);
  assert.equal(five.id, 'five-hour');
  assert.deepEqual(at(five.daily, 0), { day: '2026-11-04', used: 30, dayStartUsed: 10 });
  assert.deepEqual(at(five.samplesToday, 0), { at: '2026-11-04T13:40:00Z', used: 18 });
  const reset = parseServiceHistory(200, fixture('service/history').replace('"dayStartUsed":10}', '"dayStartUsed":10,"reset":true}'), 'fake');
  assert.deepEqual(at(at(reset.windows, 0).daily, 0), { day: '2026-11-04', used: 30, dayStartUsed: 10, reset: true });
  assert.equal(unusableReason(() => parseServiceHistory(200, fixture('service/history').replace('"provider":"fake"', '"provider":"codex"'), 'fake')), 'malformed');
  assert.equal(unusableReason(() => parseServiceHistory(404, fixture('error-usage'), 'fake')), 'unknown_account');
  assert.equal(unusableReason(() => parseServiceHistory(500, '', 'fake')), 'failed');
});

// ---------------------------------------------------------------------------
// Client against a loopback fake service
// ---------------------------------------------------------------------------

const TOKEN = 'synthetic-service-token';

async function withService(routes: Record<string, { status: number; body: string }>, run: (client: SnapshotClient, requests: { method: string; url: string; body: string }[]) => Promise<void>): Promise<void> {
  const requests: { method: string; url: string; body: string }[] = [];
  const server = http.createServer((req, res) => {
    let body = '';
    req.on('data', (chunk: Buffer) => { body += chunk.toString(); });
    req.on('end', () => {
      requests.push({ method: req.method ?? '', url: req.url ?? '', body });
      if (req.headers.authorization !== `Bearer ${TOKEN}`) {
        res.writeHead(401).end();
        return;
      }
      const route = routes[`${req.method ?? ''} ${req.url ?? ''}`];
      if (!route) {
        res.writeHead(404, { 'Content-Type': 'application/json' }).end(fixture('error-usage'));
        return;
      }
      res.writeHead(route.status, { 'Content-Type': 'application/json' }).end(route.body);
    });
  });
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address() as AddressInfo;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-snapshot-'));
  fs.writeFileSync(path.join(dir, 'api.json'), `${JSON.stringify({ schemaVersion: 1, port, token: TOKEN, version: '1.2.3', contractVersion: 1, pid: 1, startedAt: '2026-11-04T14:00:00Z' })}\n`);
  try {
    await run(createSnapshotClient({ configDir: () => dir }), requests);
  } finally {
    await new Promise<void>((resolve) => { server.close(() => { resolve(); }); server.closeAllConnections(); });
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

const HEALTH = { status: 200, body: fixture('service/health') };

test('client: snapshot with the chart span, refresh with its mode, history with its days', async () => {
  await withService({
    'GET /api/v1/health': HEALTH,
    'GET /api/v1/accounts/a%201/snapshot?chartDays=30': { status: 200, body: fixture('service/snapshot') },
    'POST /api/v1/refresh': { status: 200, body: fixture('service/usage-list') },
    'GET /api/v1/accounts/a%201/history?days=7': { status: 200, body: fixture('service/history') },
  }, async (client, requests) => {
    const read = await client.snapshot('a 1', 'fake', 30);
    assert.equal(read.pacing.critical, 1);
    await client.refresh('manual');
    const refresh = requests.find((r) => r.method === 'POST');
    assert.deepEqual(JSON.parse(refresh?.body ?? ''), { mode: 'manual' });
    const history = await client.history('a 1', 'fake', 7);
    assert.equal(history.windows.length > 0, true);
  });
});

test('client: a failing /health or the service\'s own 503 is about the whole service; a provider 503 is the account\'s', async () => {
  await withService({ 'GET /api/v1/health': { status: 500, body: '' } }, async (c) => {
    await assert.rejects(c.snapshot('a1', 'fake', 7), (err) => err instanceof ServiceDownError && err.reason === 'failed');
  });
  const stopping = JSON.stringify({ schemaVersion: 1, error: { code: 'unavailable', message: 'stopping' } });
  await withService({ 'GET /api/v1/health': HEALTH, 'GET /api/v1/accounts/a1/snapshot?chartDays=7': { status: 503, body: stopping } }, async (c) => {
    await assert.rejects(c.snapshot('a1', 'fake', 7), (err) => err instanceof ServiceDownError);
  });
  await withService({ 'GET /api/v1/health': HEALTH, 'GET /api/v1/accounts/a1/snapshot?chartDays=7': { status: 503, body: fixture('service/error-not-read') } }, async (c) => {
    await assert.rejects(c.snapshot('a1', 'fake', 7), CoreProviderError);
  });
});

test('client: no api.json is no service; a refused refresh is unusable', async () => {
  const client = createSnapshotClient({ configDir: () => path.join(os.tmpdir(), 'aipermiler-no-such-dir') });
  await assert.rejects(client.snapshot('a1', 'fake', 7), (err) => err instanceof ServiceUnusableError && err.reason === 'not_running');
  await withService({ 'GET /api/v1/health': HEALTH, 'POST /api/v1/refresh': { status: 503, body: fixture('service/error-not-read') } }, async (c) => {
    await assert.rejects(c.refresh('manual'), (err) => err instanceof ServiceUnusableError && err.reason === 'failed');
  });
});
