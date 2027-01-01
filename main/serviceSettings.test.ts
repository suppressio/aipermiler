// main/serviceSettings.test.ts — Settings through the service (#337): the mapping app
// settings ↔ service document against the service's fixtures
// (gocore/contract/v1/service/settings.json, error-invalid-settings.json), the field of a
// validation error, and the client against a loopback fake of the service.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import type { AddressInfo } from 'node:net';
import type { AccountConfig, CopilotAccountSettings } from '../types/index';
import { defaultAccountFor, normalizeAccounts } from '../store/migrate';
import { ServiceUnusableError } from './serviceClient';
import {
  ServiceSettingsInvalidError,
  accountsFromService,
  accountsToSave,
  connectionDocument,
  createServiceSettingsClient,
  fieldOfInvalidSettings,
  fromServiceAccount,
  hasUnmigratedAccounts,
  invalidSettingsPath,
  keepNoRenewalDay,
  mirrorAccounts,
  parseSettingsAnswer,
  parseSettingsDocument,
  showUpgradeNotice,
  settlesUpgradeNotice,
  mayCopyCoreGlobals,
  toServiceAccount,
  toServiceDocument,
  withConnectionFields,
} from './serviceSettings';
import { at } from '../tests/support/at';

// Compiled test: dist/main/ → project root two levels up.
const FIXTURES = path.join(__dirname, '..', '..', 'gocore', 'contract', 'v1', 'service');
const fixture = (name: string): string => fs.readFileSync(path.join(FIXTURES, `${name}.json`), 'utf8');
const SETTINGS = fixture('settings');
const INVALID = fixture('error-invalid-settings');

function copilot(account: AccountConfig | undefined): CopilotAccountSettings {
  assert.ok(account?.provider === 'copilot', 'expected a Copilot account');
  return account;
}

test('the service fixture maps to app accounts and back to the same document', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const accounts = accountsFromService(doc, []);
  const back = toServiceDocument({
    accounts,
    refreshIntervalMinutes: doc.settings.refreshIntervalMinutes,
    notifications: doc.settings.notifications,
    notificationThresholdPercent: doc.settings.notificationThresholdPercent,
    retentionDays: doc.settings.retentionDays,
  });
  // The manual offers of the account ride along in both directions (#548).
  assert.deepEqual(back, JSON.parse(SETTINGS));
});

test("the fixture's manual offers are parsed and validated (#545)", () => {
  const doc = parseSettingsDocument(SETTINGS);
  const codex = doc.accounts.find((a) => a.id === 'codex');
  assert.deepEqual(codex?.offers, [{
    label: 'Weekend 2x',
    factor: 2,
    upTo: false,
    windows: ['codex-7d'],
    startsAt: '2026-10-31T00:00:00Z',
    endsAt: '2026-11-30T00:00:00Z',
    source: 'manual',
  }]);
  // Type-level malformations only: value rules (label length, factor maximum,
  // window ids, dates) belong to the core, a stricter client would refuse a
  // document the core accepts (#545 review).
  const malformed: unknown[] = [
    5,
    [5],
    [{ ...validOffer(), label: 5 }],
    [{ ...validOffer(), factor: 0 }],
    [{ ...validOffer(), factor: 'x' }],
    [{ ...validOffer(), factor: Number.NaN }],
    [{ ...validOffer(), windows: 'w' }],
    [{ ...validOffer(), windows: [5] }],
    [{ ...validOffer(), startsAt: 5 }],
    [{ ...validOffer(), endsAt: 5 }],
    [{ ...validOffer(), upTo: 'yes' }],
    [{ ...validOffer(), source: 'other' }],
  ];
  for (const offers of malformed) {
    const doc = JSON.parse(SETTINGS) as { accounts: Array<Record<string, unknown>> };
    const codex = doc.accounts[3];
    assert.ok(codex);
    codex.offers = offers;
    assert.throws(() => parseSettingsDocument(JSON.stringify(doc)), ServiceUnusableError, JSON.stringify(offers));
  }
  // Value-level shapes the core accepts parse here too.
  const lenient: unknown[] = [
    [{ ...validOffer(), factor: 101 }],
    [{ ...validOffer(), label: '  ' }],
    [{ ...validOffer(), label: 'x'.repeat(61) }],
    [{ ...validOffer(), windows: [] }],
    [{ ...validOffer(), windows: [''] }],
  ];
  for (const offers of lenient) {
    const doc = JSON.parse(SETTINGS) as { accounts: Array<Record<string, unknown>> };
    const codex = doc.accounts[3];
    assert.ok(codex);
    codex.offers = offers;
    assert.doesNotThrow(() => parseSettingsDocument(JSON.stringify(doc)), JSON.stringify(offers));
  }
});

function validOffer(): Record<string, unknown> {
  return {
    label: '2x', factor: 2, upTo: true, windows: ['w'],
    startsAt: '2026-10-31T00:00:00Z', endsAt: '2026-11-30T00:00:00Z', source: 'manual',
  };
}

test('the Settings document round trip with offers added, changed and removed (#548)', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const accounts = accountsFromService(doc, []);
  const codex = accounts.find((a) => a.id === 'codex');
  assert.ok(codex);
  // Changed: the factor of the fixture's offer.
  const changed = codex.offers[0];
  assert.ok(changed);
  changed.factor = 3;
  // Added.
  codex.offers.push({
    label: 'Night 1.5x', factor: 1.5, upTo: false, windows: ['codex-5h'],
    startsAt: '2026-11-05T20:00:00Z', endsAt: null, source: 'manual',
  });
  const back = toServiceDocument({
    accounts,
    refreshIntervalMinutes: doc.settings.refreshIntervalMinutes,
    notifications: doc.settings.notifications,
    notificationThresholdPercent: doc.settings.notificationThresholdPercent,
    retentionDays: doc.settings.retentionDays,
  });
  const sent = back.accounts.find((a) => a.id === 'codex');
  const sentOffers = sent?.offers ?? [];
  assert.equal(sentOffers.length, 2);
  assert.equal(at(sentOffers, 0).factor, 3);
  assert.deepEqual(at(sentOffers, 1), {
    label: 'Night 1.5x', factor: 1.5, upTo: false, windows: ['codex-5h'],
    startsAt: '2026-11-05T20:00:00Z', endsAt: null, source: 'manual',
  });
  // Removed: the document goes back with one offer less, and parses again.
  codex.offers.splice(0, 1);
  const back2 = toServiceDocument({
    accounts,
    refreshIntervalMinutes: doc.settings.refreshIntervalMinutes,
    notifications: doc.settings.notifications,
    notificationThresholdPercent: doc.settings.notificationThresholdPercent,
    retentionDays: doc.settings.retentionDays,
  });
  const sent2 = back2.accounts.find((a) => a.id === 'codex');
  const sent2Offers = sent2?.offers ?? [];
  assert.equal(sent2Offers.length, 1);
  assert.equal(at(sent2Offers, 0).label, 'Night 1.5x');
  // An account without offers sends none (omitted, like the core writes them).
  const claude = accounts.find((a) => a.id === 'claude');
  assert.ok(claude);
  claude.offers = [];
  const back3 = toServiceDocument({
    accounts,
    refreshIntervalMinutes: doc.settings.refreshIntervalMinutes,
    notifications: doc.settings.notifications,
    notificationThresholdPercent: doc.settings.notificationThresholdPercent,
    retentionDays: doc.settings.retentionDays,
  });
  assert.equal(back3.accounts.find((a) => a.id === 'claude')?.offers, undefined);
});

// An emptied factor input is a real number in the draft (NaN, not a null cast to
// number): it serializes to null, which the core reads as 0 and refuses, and the
// field error lands on that row's factor input (#548 review).
test('an empty offer factor comes back as a field error on that row (#548)', () => {
  const raw = [{
    id: 'codex-1', provider: 'codex', label: 'Codex',
    offers: [{ label: 'Empty factor', factor: null, upTo: false, windows: ['codex-5h'], startsAt: null, endsAt: null, source: 'manual' }],
  }];
  const accounts = normalizeAccounts(raw);
  const offer = at(accounts, 0).offers[0];
  assert.ok(offer !== undefined);
  assert.equal(typeof offer.factor, 'number'); // honest type: no `as number` lie
  assert.ok(Number.isNaN(offer.factor));
  // What a save sends: NaN serializes to null, the core reads it as 0 and refuses.
  assert.ok(JSON.stringify(accounts).includes('"factor":null'));
  const sent = accounts.map((a) => ({ id: a.id }));
  assert.deepEqual(fieldOfInvalidSettings('accounts[0].offers[0].factor', sent), { accountId: 'codex-1', path: 'offers.0.factor' });
});

test("the service's answer parser is not stricter than the core: a 60-character label with accents and emoji parses (#545)", () => {
  const label = 'à'.repeat(20) + '🎉'.repeat(20) + 'x'.repeat(20); // 60 runes, 120 UTF-16 units, 140 bytes
  assert.equal(Array.from(label).length, 60);
  const doc = JSON.parse(SETTINGS) as { accounts: Array<Record<string, unknown>> };
  const codex = doc.accounts[3];
  assert.ok(codex);
  const offers = codex.offers as Array<Record<string, unknown>>;
  assert.ok(offers[0]);
  offers[0].label = label;
  const parsed = parseSettingsDocument(JSON.stringify(doc));
  assert.equal(parsed.accounts[3]?.offers?.[0]?.label, label);
});

test('an offers path of a validation error maps to the offer input of the form (#548)', () => {
  const sent = [{ id: 'a' }];
  assert.deepEqual(fieldOfInvalidSettings('accounts[0].offers[0].factor', sent), { accountId: 'a', path: 'offers.0.factor' });
  assert.deepEqual(fieldOfInvalidSettings('accounts[0].offers[2].endsAt', sent), { accountId: 'a', path: 'offers.2.endsAt' });
  assert.deepEqual(fieldOfInvalidSettings('accounts[0].offers[1].windows', sent), { accountId: 'a', path: 'offers.1.windows' });
  assert.deepEqual(fieldOfInvalidSettings('accounts[0].offers[0].source', sent), { accountId: 'a', path: 'offers.0.source' });
  // The whole list (e.g. "at most 20 offers") marks the first offer's label input.
  assert.deepEqual(fieldOfInvalidSettings('accounts[0].offers', sent), { accountId: 'a', path: 'offers.0.label' });
  // Anything else still maps to nothing.
  assert.equal(fieldOfInvalidSettings('accounts[0].offers[0]', sent), null);
  assert.equal(fieldOfInvalidSettings('accounts[0].offers.x.factor', sent), null);
});

test('service fields become the app fields: days Sunday first, renewal day 0 as none, Copilot and Claude fields', () => {
  const [claude, company, personal, codex] = accountsFromService(parseSettingsDocument(SETTINGS), []);
  assert.ok(claude?.provider === 'claude');
  assert.deepEqual(claude.workSchedule, {
    enabled: true,
    days: { sun: 'off', mon: 'full', tue: 'full', wed: 'full', thu: 'full', fri: 'half', sat: 'off' },
    hoursPerDay: 8,
  });
  assert.deepEqual(claude.subscription.renewalRule, { type: 'dayOfMonth' });
  assert.equal(claude.binaryPath, '/opt/claude/bin/claude');
  assert.equal(claude.localInsights, true);
  const org = copilot(company);
  assert.equal(org.enabled, false);
  assert.equal(org.host, 'acme.ghe.com');
  assert.equal(org.accountScope, 'organization');
  assert.equal(org.authMethod, 'oauth');
  assert.equal(org.manualQuota, 0);
  assert.deepEqual(org.subscription.renewalRule, { type: 'dayOfMonth', day: 15 });
  const own = copilot(personal);
  assert.equal(own.host, 'github.com');
  assert.equal(own.manualQuota, 300);
  assert.equal(own.label, '');
  assert.ok(codex?.provider === 'codex');
  assert.equal(codex.binaryPath, null);
});

test('fields only Electron keeps come from the local account with the same id', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const local = copilot(defaultAccountFor('copilot', 'copilot-1a2b3c4d'));
  local.credentials = { token: null, username: 'octocat' };
  local.oauthApp = { clientId: 'Iv1.synthetic' };
  local.label = 'Old label';
  const mapped = copilot(accountsFromService(doc, [local])[1]);
  assert.deepEqual(mapped.credentials, { token: null, username: 'octocat' });
  assert.deepEqual(mapped.oauthApp, { clientId: 'Iv1.synthetic' });
  // The service wins on its own fields.
  assert.equal(mapped.label, 'Company');
  assert.equal(mapped.host, 'acme.ghe.com');
});

test('a local account of another provider under the same id is not merged', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const account = doc.accounts[0];
  assert.ok(account);
  const mapped = fromServiceAccount(account, defaultAccountFor('codex', 'claude'));
  assert.equal(mapped.provider, 'claude');
});

test('unset values are omitted as the service writes them', () => {
  const pat = copilot(defaultAccountFor('copilot', 'c1'));
  const doc = toServiceAccount({ ...pat, manualQuota: 0 });
  assert.equal('host' in doc, false, 'github.com is the core default');
  assert.equal('manualQuota' in doc, false);
  assert.equal(doc.scope, 'personal');
  assert.equal(doc.authMethod, 'pat');
  const claude = toServiceAccount(defaultAccountFor('claude', 'k'));
  assert.equal('binaryPath' in claude, false);
  assert.equal('localInsights' in claude, false);
  assert.equal(claude.renewalDay, 1);
  assert.deepEqual(claude.schedule.days, [0, 1, 1, 1, 1, 1, 0]);
});

test('mirror: service accounts updated or added, an account only Electron has is kept', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const onlyLocal = defaultAccountFor('copilot', 'legacy');
  const stale = { ...defaultAccountFor('codex', 'codex'), label: 'Stale' };
  const fromService = accountsFromService(doc, [onlyLocal, stale]);
  const mirrored = mirrorAccounts([onlyLocal, stale], fromService);
  assert.deepEqual(mirrored.map((a) => a.id), ['legacy', 'codex', 'claude', 'copilot-1a2b3c4d', 'copilot']);
  assert.equal(mirrored.find((a) => a.id === 'codex')?.label, 'Codex');
  // The store's normal form: a renewal day of none falls back to the store default.
  assert.deepEqual(mirrored.find((a) => a.id === 'claude')?.subscription.renewalRule, { type: 'dayOfMonth', day: 1 });
});

test('invalid settings: the fixture names the field of the account sent at that index', () => {
  assert.throws(() => parseSettingsAnswer(400, INVALID), (err: unknown) => {
    assert.ok(err instanceof ServiceSettingsInvalidError);
    assert.equal(err.path, 'accounts[1].renewalDay');
    assert.equal(err.message, 'accounts[1].renewalDay: must be 0 (none) or 1-31');
    assert.deepEqual(fieldOfInvalidSettings(err.path, [{ id: 'a' }, { id: 'b' }]), { accountId: 'b', path: 'subscription.renewalRule.day' });
    return true;
  });
});

test('invalid settings: global fields, schedule fields, and paths with no input', () => {
  const sent = [{ id: 'a' }];
  assert.deepEqual(fieldOfInvalidSettings('settings.refreshIntervalMinutes', sent), { accountId: null, path: 'ui.refreshIntervalMinutes' });
  assert.deepEqual(fieldOfInvalidSettings('settings.notifications', sent), { accountId: null, path: 'ui.notifications' });
  // The threshold is no longer in the form (HYP#68).
  assert.equal(fieldOfInvalidSettings('settings.notificationThresholdPercent', sent), null);
  assert.deepEqual(fieldOfInvalidSettings('accounts[0].schedule.hoursPerDay', sent), { accountId: 'a', path: 'workSchedule.hoursPerDay' });
  assert.deepEqual(fieldOfInvalidSettings('accounts[0].scope', sent), { accountId: 'a', path: 'accountScope' });
  // No such account sent, no input for the field, no index (Go 1.26 path of a wrong
  // type), no path at all: a general message.
  assert.equal(fieldOfInvalidSettings('accounts[3].label', sent), null);
  assert.equal(fieldOfInvalidSettings('accounts[0].id', sent), null);
  assert.equal(fieldOfInvalidSettings('accounts.label', sent), null);
  assert.equal(fieldOfInvalidSettings('settings.retentionDays', sent), null);
  assert.equal(fieldOfInvalidSettings(null, sent), null);
});

test('invalidSettingsPath reads only a leading JSON path', () => {
  assert.equal(invalidSettingsPath('accounts[12].schedule.hoursPerDay: must be over 0'), 'accounts[12].schedule.hoursPerDay');
  assert.equal(invalidSettingsPath('settings: missing'), 'settings');
  assert.equal(invalidSettingsPath('request body is not JSON'), null);
});

test('other answers: no usable service, or a failure to show', () => {
  const reasonOf = (status: number, body: string): string => {
    try {
      parseSettingsAnswer(status, body);
    } catch (err) {
      assert.ok(err instanceof ServiceUnusableError);
      return err.reason;
    }
    return 'none';
  };
  assert.equal(reasonOf(401, ''), 'unauthorized');
  assert.equal(reasonOf(503, '{"schemaVersion":1,"error":{"code":"unavailable","message":"x"}}'), 'failed');
  assert.equal(reasonOf(400, '{"schemaVersion":1,"error":{"code":"usage","message":"x"}}'), 'rejected');
  assert.equal(reasonOf(200, '{"schemaVersion":2}'), 'malformed');
  assert.equal(reasonOf(200, '{"schemaVersion":1,"settings":{"refreshIntervalMinutes":5,"retentionDays":1,"notificationThresholdPercent":1},"accounts":[{"id":"x"}]}'), 'malformed');
});

// --- client against a loopback fake ---------------------------------------------------

const TOKEN = 'synthetic-service-token';

interface Seen { method: string; url: string; contentType: string | undefined; body: string }

async function withFake(answer: (seen: Seen) => { status: number; body: string }, run: (dir: string, seen: Seen[]) => Promise<void>): Promise<void> {
  const seen: Seen[] = [];
  const server = http.createServer((req, res) => {
    let body = '';
    req.on('data', (chunk: Buffer) => { body += chunk.toString('utf8'); });
    req.on('end', () => {
      if (req.headers.authorization !== `Bearer ${TOKEN}`) {
        res.writeHead(401).end();
        return;
      }
      if (req.url === '/api/v1/health') {
        res.writeHead(200).end(fixture('health'));
        return;
      }
      const s = { method: req.method ?? '', url: req.url ?? '', contentType: req.headers['content-type'], body };
      seen.push(s);
      const a = answer(s);
      res.writeHead(a.status, { 'Content-Type': 'application/json' }).end(a.body);
    });
  });
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address() as AddressInfo;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-settings-'));
  fs.writeFileSync(path.join(dir, 'api.json'), JSON.stringify({ schemaVersion: 1, port, token: TOKEN, version: '1.2.3', contractVersion: 1, pid: 1, startedAt: '2026-11-25T08:00:00Z' }));
  try {
    await run(dir, seen);
  } finally {
    await new Promise<void>((resolve) => { server.close(() => { resolve(); }); server.closeAllConnections(); });
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

test('client: GET reads the document, PUT sends it as JSON and reads the answer', async () => {
  await withFake((s) => ({ status: 200, body: s.method === 'PUT' ? s.body : SETTINGS }), async (dir, seen) => {
    const client = createServiceSettingsClient({ configDir: () => dir });
    const doc = await client.get();
    assert.equal(doc.accounts.length, 4);
    const saved = await client.put({ ...doc, settings: { ...doc.settings, refreshIntervalMinutes: 20 } });
    assert.equal(saved.settings.refreshIntervalMinutes, 20);
    assert.deepEqual(seen.map((s) => `${s.method} ${s.url}`), ['GET /api/v1/settings', 'PUT /api/v1/settings']);
    assert.equal(seen[1]?.contentType, 'application/json');
  });
});

test('client: a refused PUT is a ServiceSettingsInvalidError, nothing else is tried', async () => {
  await withFake(() => ({ status: 400, body: INVALID }), async (dir, seen) => {
    const client = createServiceSettingsClient({ configDir: () => dir });
    await assert.rejects(client.put(parseSettingsDocument(SETTINGS)), ServiceSettingsInvalidError);
    assert.equal(seen.length, 1);
  });
});

test('client: no api.json is a service not running', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-settings-'));
  try {
    const client = createServiceSettingsClient({ configDir: () => dir });
    await assert.rejects(client.get(), (err: unknown) => err instanceof ServiceUnusableError && err.reason === 'not_running');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('keepNoRenewalDay: an empty renewal day in the form is saved as none, not as the store default', () => {
  const raw = [
    { id: 'a', provider: 'claude', subscription: { renewalRule: { type: 'dayOfMonth', day: null } } },
    { id: 'b', provider: 'claude', subscription: { renewalRule: { type: 'dayOfMonth', day: 12 } } },
  ];
  const twelve = defaultAccountFor('claude', 'b');
  twelve.subscription = { renewalRule: { type: 'dayOfMonth', day: 12 } };
  const kept = keepNoRenewalDay(raw, [defaultAccountFor('claude', 'a'), twelve]);
  assert.equal(toServiceAccount(at(kept, 0)).renewalDay, 0);
  assert.equal(toServiceAccount(at(kept, 1)).renewalDay, 12);
});

test('withConnectionFields: enabled, Copilot authentication and host from Electron\'s copy', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const company = at(doc.accounts, 1);
  const cfg = { ...copilot(defaultAccountFor('copilot', company.id)), enabled: true, authMethod: 'pat' as const, host: 'github.com' };
  const out = withConnectionFields(company, cfg);
  assert.equal(out.enabled, true);
  assert.equal(out.authMethod, 'pat');
  assert.equal('host' in out, false);
  assert.equal(out.label, 'Company', 'other fields stay the service\'s');
  const codex = at(doc.accounts, 3);
  assert.deepEqual(withConnectionFields(codex, { ...defaultAccountFor('codex', 'codex'), enabled: false }), { ...codex, enabled: false });
});

test('hasUnmigratedAccounts: Electron\'s copy has an account the service lacks', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const local = accountsFromService(doc, []);
  assert.equal(hasUnmigratedAccounts(local, doc.accounts), false);
  assert.equal(hasUnmigratedAccounts([], doc.accounts), false);
  assert.equal(hasUnmigratedAccounts([...local, defaultAccountFor('codex', 'legacy')], doc.accounts), true);
});

test('showUpgradeNotice: unmigrated accounts with the service up, any account with it down, never once dismissed', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const local = accountsFromService(doc, []);
  const legacy = [...local, defaultAccountFor('codex', 'legacy')];
  assert.equal(showUpgradeNotice({ dismissed: false, local: legacy, service: doc.accounts }), true);
  assert.equal(showUpgradeNotice({ dismissed: false, local, service: doc.accounts }), false);
  // Service down (the migration script needs it stopped): Electron's accounts are enough.
  assert.equal(showUpgradeNotice({ dismissed: false, local, service: null }), true);
  assert.equal(showUpgradeNotice({ dismissed: false, local: [], service: null }), false);
  assert.equal(showUpgradeNotice({ dismissed: true, local: legacy, service: doc.accounts }), false);
  assert.equal(showUpgradeNotice({ dismissed: true, local, service: null }), false);
});

test('accountsToSave: only accounts the service has now, the ones missing from the patch kept', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const known = accountsFromService(doc, []);
  const edited = { ...at(known, 0), label: 'Edited' };
  // Removed from the service by another client, or only in Electron's copy (not migrated).
  const gone = defaultAccountFor('codex', 'gone');
  const out = accountsToSave([gone, edited], known);
  assert.deepEqual(out.map((a) => a.id), known.map((a) => a.id));
  assert.equal(out[0]?.label, 'Edited');
});

test('connectionDocument: the connection fields of one service account, null when the service lacks it', () => {
  const doc = parseSettingsDocument(SETTINGS);
  const company = at(doc.accounts, 1);
  const cfg = { ...copilot(defaultAccountFor('copilot', company.id)), enabled: true, authMethod: 'pat' as const, host: 'github.com' };
  const out = connectionDocument(doc, company.id, cfg);
  assert.ok(out);
  assert.deepEqual(out.accounts[1], withConnectionFields(company, cfg));
  assert.deepEqual(out.accounts.filter((_, i) => i !== 1), doc.accounts.filter((_, i) => i !== 1));
  assert.deepEqual(out.settings, doc.settings);
  assert.equal(connectionDocument(doc, 'legacy', { ...defaultAccountFor('codex', 'legacy') }), null);
});

test('the upgrade notice settles on a fresh install and after a full migration, never with unmigrated accounts', () => {
  assert.equal(settlesUpgradeNotice([], []), true, 'fresh install, service empty');
  assert.equal(settlesUpgradeNotice([], [{ id: 'a' }]), true, 'fresh install, accounts added through the service');
  assert.equal(settlesUpgradeNotice([{ id: 'a' }], [{ id: 'a' }, { id: 'b' }]), true, 'migration done');
  assert.equal(settlesUpgradeNotice([{ id: 'a' }, { id: 'old' }], [{ id: 'a' }]), false, 'v0.6 account not migrated');
});

test('a save copies the core globals into Electron only when the old file is no longer the migration source', () => {
  const local = [{ id: 'a' }, { id: 'old' }];
  const service = [{ id: 'a' }];
  assert.equal(mayCopyCoreGlobals({ dismissed: false, local, service }), false, 'unmigrated, notice not dismissed: old file untouched');
  assert.equal(mayCopyCoreGlobals({ dismissed: true, local, service }), true, 'unmigrated but dismissed: done with the old file');
  assert.equal(mayCopyCoreGlobals({ dismissed: false, local: [{ id: 'a' }], service }), true, 'migration done');
  assert.equal(mayCopyCoreGlobals({ dismissed: false, local: [], service: [] }), true, 'fresh install');
});

test('GLM (#391): the common fields only, back and forth; the plan level is Electron\'s own', () => {
  const body = '{"schemaVersion":1,"settings":{"refreshIntervalMinutes":30,"retentionDays":90,"notificationThresholdPercent":80,"notifications":"excess"},"accounts":['
    + '{"id":"glm-1","provider":"glm","label":"GLM (z.ai)","enabled":true,"renewalDay":0,"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8}}]}';
  const doc = parseSettingsDocument(body);
  const [account] = accountsFromService(doc, []);
  assert.ok(account?.provider === 'glm');
  assert.deepEqual(account, { ...defaultAccountFor('glm', 'glm-1', 'GLM (z.ai)'), enabled: true, subscription: { renewalRule: { type: 'dayOfMonth' } },
    workSchedule: { enabled: false, days: { sun: 'full', mon: 'full', tue: 'full', wed: 'full', thu: 'full', fri: 'full', sat: 'full' }, hoursPerDay: 8 } });
  const local = { ...defaultAccountFor('glm', 'glm-1'), planLevel: 'lite' };
  const withLocal = accountsFromService(doc, [local])[0];
  assert.equal(withLocal?.provider === 'glm' ? withLocal.planLevel : null, 'lite');
  assert.ok(withLocal);
  const back = toServiceDocument({ accounts: [withLocal], refreshIntervalMinutes: 30, notifications: 'excess', notificationThresholdPercent: 80, retentionDays: 90 });
  assert.deepEqual(back, JSON.parse(body));
  assert.deepEqual(withConnectionFields(at(doc.accounts, 0), { ...local, enabled: false }), { ...at(doc.accounts, 0), enabled: false });
});

test('Mistral (#523): the common fields only, back and forth; the plan tier is Electron\'s own', () => {
  const body = '{"schemaVersion":1,"settings":{"refreshIntervalMinutes":30,"retentionDays":90,"notificationThresholdPercent":80,"notifications":"excess"},"accounts":['
    + '{"id":"mistral-1","provider":"mistral","label":"Mistral","enabled":true,"renewalDay":0,"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8}}]}';
  const doc = parseSettingsDocument(body);
  const [account] = accountsFromService(doc, []);
  assert.ok(account?.provider === 'mistral');
  assert.deepEqual(account, { ...defaultAccountFor('mistral', 'mistral-1', 'Mistral'), enabled: true, subscription: { renewalRule: { type: 'dayOfMonth' } },
    workSchedule: { enabled: false, days: { sun: 'full', mon: 'full', tue: 'full', wed: 'full', thu: 'full', fri: 'full', sat: 'full' }, hoursPerDay: 8 } });
  const local = { ...defaultAccountFor('mistral', 'mistral-1'), planTier: 'INDIVIDUAL' };
  const withLocal = accountsFromService(doc, [local])[0];
  assert.equal(withLocal?.provider === 'mistral' ? withLocal.planTier : null, 'INDIVIDUAL');
  assert.ok(withLocal);
  const back = toServiceDocument({ accounts: [withLocal], refreshIntervalMinutes: 30, notifications: 'excess', notificationThresholdPercent: 80, retentionDays: 90 });
  assert.deepEqual(back, JSON.parse(body));
  assert.deepEqual(withConnectionFields(at(doc.accounts, 0), { ...local, enabled: false }), { ...at(doc.accounts, 0), enabled: false });
});

test('HYP#68: a service older than the notification level sends none, read as All; the threshold goes back as read', () => {
  const body = '{"schemaVersion":1,"settings":{"refreshIntervalMinutes":30,"retentionDays":90,"notificationThresholdPercent":90},"accounts":[]}';
  const doc = parseSettingsDocument(body);
  assert.equal(doc.settings.notifications, 'all');
  const back = toServiceDocument({ accounts: [], refreshIntervalMinutes: 30, notifications: 'off', notificationThresholdPercent: doc.settings.notificationThresholdPercent, retentionDays: 90 });
  assert.deepEqual(back.settings, { refreshIntervalMinutes: 30, retentionDays: 90, notificationThresholdPercent: 90, notifications: 'off' });
  // A level this app does not know (a newer service): All.
  assert.equal(parseSettingsDocument(body.replace('"notificationThresholdPercent":90', '"notificationThresholdPercent":90,"notifications":"some"')).settings.notifications, 'all');
});

test('#440: a new account reaches the service with its work schedule disabled', () => {
  for (const provider of ['claude', 'codex', 'copilot', 'glm', 'mistral'] as const) {
    const schedule = toServiceAccount(defaultAccountFor(provider, `${provider}-1`)).schedule;
    assert.equal(schedule.enabled, false, provider);
    assert.deepEqual(schedule.days, [0, 1, 1, 1, 1, 1, 0], provider);
  }
});

test("an account's own offers are manual ones only: a provider's is dropped (#548)", () => {
  const offer = { label: '2x', factor: 2, upTo: false, windows: ['codex-7d'], startsAt: null, endsAt: null };
  const accounts = normalizeAccounts([{ id: 'codex-1', provider: 'codex', label: 'Codex', offers: [{ ...offer, source: 'provider' }, { ...offer, source: 'manual' }] }]);
  assert.deepEqual(at(accounts, 0).offers, [{ ...offer, source: 'manual' }]);
});
