// store/migrate.test.ts — migration from the two-slot schema `{ claude, copilot }` to
// the `AccountConfig[]` registry (issue #4). Pure functions, no electron-store.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import {
  claudePartitionFor,
  defaultClaudeAccount,
  defaultCopilotAccount,
  defaultCodexAccount,
  defaultAccountFor,
  defaultGlmAccount,
  defaultMistralAccount,
  enforceSingleSignInAccounts,
  enforceSingleLocalInsights,
  migrateAccounts,
  migrateTrayBadge,
  nextAccountLabel,
  normalizeAccounts,
  PROVIDER_DISPLAY_NAMES,
  purgeClaudeSessions,
} from './migrate';
import { DEFAULT_WORK_SCHEDULE } from './defaults';
import { at } from '../tests/support/at';

const legacyClaude = {
  enabled: true,
  accountScope: 'organization',
  authMethod: 'sso',
  session: { sessionKey: 'sk-real', organizationId: 'org-1', capturedAt: '2026-09-01T00:00:00Z', expiresAt: null },
  planTier: 'enterprise',
  subscription: { renewalRule: { type: 'dayOfMonth', day: 15 } },
};

const legacyCopilot = {
  enabled: true,
  accountScope: 'personal',
  authMethod: 'oauth',
  credentials: { token: 'ghp_real', username: 'someone' },
  oauthApp: { clientId: 'Iv1.x' },
  manualQuota: 500,
  planTier: 'pro_plus',
  subscription: { renewalRule: { type: 'dayOfMonth', day: 3 } },
  experimentalWarningAcknowledged: true,
};

test('migrateAccounts: legacy → array, ids kept so the history stays valid', () => {
  const result = migrateAccounts({ claude: legacyClaude, copilot: legacyCopilot }, false);
  assert.deepEqual(result.map((a) => a.id), ['claude', 'copilot']);
  assert.deepEqual(result.map((a) => a.provider), ['claude', 'copilot']);
});

test('migrateAccounts: keeps credentials and configuration, adds the partition', () => {
  const migrated = migrateAccounts({ claude: legacyClaude, copilot: legacyCopilot }, false);
  const claude = at(migrated, 0);
  const copilot = at(migrated, 1);
  assert.equal(claude.provider, 'claude');
  assert.equal(claude.session.sessionKey, 'sk-real');
  assert.equal('planTier' in claude, false); // obsolete field dropped
  assert.equal('accountScope' in claude, false);
  assert.equal(claude.subscription.renewalRule.day, 15);
  assert.equal(claude.partition, claudePartitionFor('claude'));
  assert.equal(claude.label, 'Claude');

  assert.equal(copilot.provider, 'copilot');
  assert.equal(copilot.credentials.token, 'ghp_real');
  assert.equal(copilot.manualQuota, 500);
  assert.equal(copilot.oauthApp.clientId, 'Iv1.x');
});

test('migrateAccounts: the old global localInsights flag moves to the Claude account', () => {
  const claude = at(migrateAccounts({ claude: legacyClaude }, true), 0);
  assert.equal(claude.provider === 'claude' && claude.localInsights, true);
});

test('migrateAccounts: a never-configured legacy slot creates no ghost rows', () => {
  const neverUsed = { claude: { ...legacyClaude, enabled: false, session: { sessionKey: null } }, copilot: { ...legacyCopilot, enabled: false, credentials: { token: null, username: null } } };
  assert.deepEqual(migrateAccounts(neverUsed, false), []);
});

test('migrateAccounts: an incomplete legacy slot (electron-store shallow merge) gets the missing defaults', () => {
  const partial = { claude: { enabled: true, session: { sessionKey: 'sk' } } };
  const claude = at(migrateAccounts(partial, false), 0);
  assert.equal(claude.provider, 'claude');
  assert.equal(claude.session.organizationId, null);
  assert.deepEqual(claude.subscription.renewalRule, { type: 'dayOfMonth', day: 1 });
});

test('normalizeAccounts drops obsolete fields stored by older versions', () => {
  const [claude, copilot] = normalizeAccounts([
    { id: 'c1', provider: 'claude', planTier: 'max_5x', accountScope: 'organization' },
    { id: 'g1', provider: 'copilot', planTier: 'business', accountScope: 'organization' },
  ]);
  assert.equal(claude !== undefined && 'planTier' in claude, false);
  assert.equal(claude !== undefined && 'accountScope' in claude, false);
  assert.equal(copilot !== undefined && 'planTier' in copilot, false);
  assert.equal(copilot?.provider === 'copilot' && copilot.accountScope, 'organization'); // still used by Copilot
});

test('migrateAccounts: idempotent on an already migrated array', () => {
  const already = [defaultClaudeAccount('claude-abc')];
  assert.deepEqual(migrateAccounts(already, true), already);
});

test('migrateAccounts: invalid value → no account', () => {
  assert.deepEqual(migrateAccounts(undefined, false), []);
  assert.deepEqual(migrateAccounts('x', false), []);
});

test('nextAccountLabel: progressive numbering per provider', () => {
  const existing = [defaultClaudeAccount('a'), defaultClaudeAccount('b', 'Claude 2'), defaultCopilotAccount('c')];
  assert.equal(nextAccountLabel('claude', existing), 'Claude 3');
  assert.equal(nextAccountLabel('copilot', existing), 'GitHub Copilot 2');
  assert.equal(nextAccountLabel('claude', []), 'Claude');
});

test('enforceSingleLocalInsights: at most one Claude account with local insights', () => {
  const a = { ...defaultClaudeAccount('a'), localInsights: true };
  const b = { ...defaultClaudeAccount('b'), localInsights: true };
  const result = enforceSingleLocalInsights([a, defaultCopilotAccount('c'), b]);
  const flags = result.map((x) => x.provider === 'claude' && x.localInsights);
  assert.deepEqual(flags, [true, false, false]);
});

test('normalizeAccounts gives Copilot accounts a valid GitHub host', () => {
  const [kept, fixed, added] = normalizeAccounts([
    { id: 'a', provider: 'copilot', host: 'https://Acme.ghe.com/' },
    { id: 'b', provider: 'copilot', host: 'evil.com' },
    { id: 'c', provider: 'copilot' },
  ]);
  assert.equal(kept?.provider === 'copilot' ? kept.host : null, 'acme.ghe.com');
  assert.equal(fixed?.provider === 'copilot' ? fixed.host : null, 'github.com');
  assert.equal(added?.provider === 'copilot' ? added.host : null, 'github.com');
});

test('migrateTrayBadge: old off/critical choices and per-account current critical window', () => {
  assert.deepEqual(migrateTrayBadge('off', {}), { view: { mode: 'off' }, critical: true });
  assert.deepEqual(migrateTrayBadge('critical', {}), { view: { mode: 'auto' }, critical: true });
  const history = { lastGood: { a: { quotaWindows: [
    { id: '5h', used: 20, total: 100, unit: 'percentage' },
    { id: 'weekly', used: 270, total: 300, unit: 'count' },
  ] } } };
  assert.deepEqual(migrateTrayBadge('a', history), { view: { mode: 'manual', accountId: 'a', windowId: 'weekly' }, critical: true });
  assert.deepEqual(migrateTrayBadge('a', {}), { view: { mode: 'manual', accountId: 'a', windowId: null }, critical: true });
  assert.deepEqual(migrateTrayBadge('a', { lastGood: { a: { quotaWindows: [null, 2, { id: 'bad' }] } } }).view,
    { mode: 'manual', accountId: 'a', windowId: null });
});

test('migrateTrayBadge: new preferences are idempotent, including unavailable views', () => {
  for (const view of [{ mode: 'off' }, { mode: 'auto' }, { mode: 'manual', accountId: 'gone', windowId: 'missing' }]) {
    const setting = { view, critical: false };
    assert.deepEqual(migrateTrayBadge(setting, {}), setting);
  }
});

test('purgeClaudeSessions: Claude accounts lose session and last quotas, the rest stays (#140)', () => {
  const claude = { ...defaultClaudeAccount('c1'), enabled: true, localInsights: true,
    session: { sessionKey: 'sk', organizationId: 'org', capturedAt: '2026-10-01T00:00:00Z', expiresAt: null } };
  const copilot = defaultCopilotAccount('p1');
  const usage = { planTier: null, subscriptionRenewsAt: null, quotaWindows: [], lastUpdatedAt: 'x' };
  const lastGood = { c1: { ...usage, accountId: 'c1' }, p1: { ...usage, accountId: 'p1' } };
  const result = purgeClaudeSessions([claude, copilot], lastGood);
  assert.deepEqual(at(result.accounts, 0), { ...claude, session: { sessionKey: null, organizationId: null, capturedAt: null, expiresAt: null } });
  assert.equal(at(result.accounts, 1), copilot);
  assert.deepEqual(result.lastGood, { p1: lastGood.p1 });
});

test('purgeClaudeSessions: no lastGood stays undefined', () => {
  assert.equal(purgeClaudeSessions([defaultClaudeAccount('c1')], undefined).lastGood, undefined);
});

test('enforceSingleSignInAccounts: at most one enabled Codex account, the first kept (#178)', () => {
  const a = defaultCodexAccount('a');
  const b = defaultCodexAccount('b');
  const off = { ...defaultCodexAccount('off'), enabled: false };
  const result = enforceSingleSignInAccounts([off, a, defaultCopilotAccount('c'), b]);
  assert.deepEqual(result.map((x) => [x.id, x.enabled]), [['off', false], ['a', true], ['c', false], ['b', false]]);
});

test('enforceSingleSignInAccounts: one enabled Claude account too, each provider on its own (#180)', () => {
  const copilot = { ...defaultCopilotAccount('p'), enabled: true };
  const result = enforceSingleSignInAccounts([
    defaultClaudeAccount('c1'), defaultCodexAccount('x1'), defaultClaudeAccount('c2'), copilot, { ...copilot, id: 'p2' }, defaultCodexAccount('x2'),
  ]);
  assert.deepEqual(result.map((x) => [x.id, x.enabled]), [['c1', true], ['x1', true], ['c2', false], ['p', true], ['p2', true], ['x2', false]]);
});

test('enforceSingleSignInAccounts: the enabled Claude account with local insights stays enabled (#180)', () => {
  const result = normalizeAccounts([
    { id: 'a', provider: 'claude', enabled: true, localInsights: false },
    { id: 'b', provider: 'claude', enabled: true, localInsights: true },
    { id: 'c', provider: 'claude', enabled: false, localInsights: false },
  ]);
  assert.deepEqual(result.map((x) => [x.id, x.enabled, x.provider === 'claude' && x.localInsights]), [['a', false, false], ['b', true, true], ['c', false, false]]);
  // Insights on a disabled account do not take the place of an enabled one.
  const off = normalizeAccounts([
    { id: 'a', provider: 'claude', enabled: true },
    { id: 'b', provider: 'claude', enabled: false, localInsights: true },
  ]);
  assert.deepEqual(off.map((x) => [x.id, x.enabled]), [['a', true], ['b', false]]);
});

test('enforceSingleLocalInsights: an enabled account keeps the flag over a disabled one (#180)', () => {
  const result = normalizeAccounts([
    { id: 'a', provider: 'claude', enabled: false, localInsights: true },
    { id: 'b', provider: 'claude', enabled: true, localInsights: true },
  ]);
  assert.deepEqual(result.map((x) => [x.id, x.enabled, x.provider === 'claude' && x.localInsights]), [['a', false, false], ['b', true, true]]);
});

test('normalizeAccounts: Claude binary path kept only when absolute (#180)', () => {
  const pathOf = (binaryPath: unknown) => {
    const account = at(normalizeAccounts([{ id: 'c', provider: 'claude', binaryPath }]), 0);
    assert.ok(account.provider === 'claude');
    return account.binaryPath;
  };
  assert.equal(pathOf(undefined), null);
  assert.equal(pathOf('claude'), null);
  assert.equal(pathOf('  '), null);
  const abs = path.resolve('/opt/claude/bin/claude');
  assert.equal(pathOf(` ${abs} `), abs);
});

test('normalizeAccounts: two migrated Codex accounts → only the first stays enabled (#178)', () => {
  const result = normalizeAccounts([
    { id: 'x', provider: 'codex', enabled: true, session: { capturedAt: '2026-10-18T10:00:00Z' } },
    { id: 'y', provider: 'codex', enabled: true, session: { capturedAt: '2026-10-19T10:00:00Z' } },
  ]);
  assert.deepEqual(result.map((x) => [x.id, x.enabled]), [['x', true], ['y', false]]);
});

test('GLM (#391): defaults, display name, and a connected account keeps its plan level', () => {
  assert.equal(PROVIDER_DISPLAY_NAMES.glm, 'GLM (z.ai)');
  const fresh = defaultGlmAccount('glm-1');
  assert.equal(fresh.enabled, false);
  assert.equal(fresh.planLevel, null);
  assert.equal(fresh.label, 'GLM (z.ai)');
  assert.deepEqual(defaultAccountFor('glm', 'glm-1'), defaultGlmAccount('glm-1', 'GLM (z.ai)'));
  const [connected, unnamed, cleared, dropped] = normalizeAccounts([
    { id: 'glm-1', provider: 'glm', planLevel: 'lite' },
    { id: 'glm-2', provider: 'glm', planLevel: '' },
    { id: 'glm-3', provider: 'glm', planLevel: 42 },
    { id: 'x', provider: 'nope' },
  ]);
  // A saved account without a schedule gets the saved-schedule default, not a new account's (#440).
  const saved = (id: string) => ({ ...defaultGlmAccount(id), workSchedule: DEFAULT_WORK_SCHEDULE });
  assert.deepEqual(connected, { ...saved('glm-1'), planLevel: 'lite' });
  // Connected without a plan name (z.ai named none): kept as "", not read as never connected.
  assert.deepEqual(unnamed, { ...saved('glm-2'), planLevel: '' });
  assert.deepEqual(cleared, saved('glm-3'));
  assert.equal(dropped, undefined);
  // Never a sign-in provider: several GLM accounts stay enabled, one keyring entry each.
  const accounts = [defaultGlmAccount('glm-1'), defaultGlmAccount('glm-2')].map((a) => ({ ...a, enabled: true }));
  assert.deepEqual(enforceSingleSignInAccounts(accounts), accounts);
});

test('Mistral (#523): defaults, display name, and a connected account keeps its plan tier', () => {
  assert.equal(PROVIDER_DISPLAY_NAMES.mistral, 'Mistral');
  const fresh = defaultMistralAccount('mistral-1');
  assert.equal(fresh.enabled, false);
  assert.equal(fresh.planTier, null);
  assert.equal(fresh.label, 'Mistral');
  assert.deepEqual(defaultAccountFor('mistral', 'mistral-1'), defaultMistralAccount('mistral-1', 'Mistral'));
  const [connected, unnamed, cleared, dropped] = normalizeAccounts([
    { id: 'mistral-1', provider: 'mistral', planTier: 'INDIVIDUAL' },
    { id: 'mistral-2', provider: 'mistral', planTier: '' },
    { id: 'mistral-3', provider: 'mistral', planTier: 42 },
    { id: 'x', provider: 'nope' },
  ]);
  // A saved account without a schedule gets the saved-schedule default, not a new account's (#440).
  const saved = (id: string) => ({ ...defaultMistralAccount(id), workSchedule: DEFAULT_WORK_SCHEDULE });
  assert.deepEqual(connected, { ...saved('mistral-1'), planTier: 'INDIVIDUAL' });
  // Connected without a plan name (Mistral named none): kept as "", not read as never connected.
  assert.deepEqual(unnamed, { ...saved('mistral-2'), planTier: '' });
  assert.deepEqual(cleared, saved('mistral-3'));
  assert.equal(dropped, undefined);
  // Never a sign-in provider: several Mistral accounts stay enabled, one keyring entry each.
  const accounts = [defaultMistralAccount('mistral-1'), defaultMistralAccount('mistral-2')].map((a) => ({ ...a, enabled: true }));
  assert.deepEqual(enforceSingleSignInAccounts(accounts), accounts);
});

test('#440: a new account of every provider starts with the work schedule disabled, Mon–Fri ready', () => {
  for (const provider of ['claude', 'codex', 'copilot', 'glm', 'mistral'] as const) {
    const schedule = defaultAccountFor(provider, `${provider}-1`).workSchedule;
    assert.equal(schedule.enabled, false, provider);
    assert.deepEqual(schedule.days, { mon: 'full', tue: 'full', wed: 'full', thu: 'full', fri: 'full', sat: 'off', sun: 'off' }, provider);
    assert.equal(schedule.hoursPerDay, 8, provider);
  }
});

test('#440: an existing account keeps its saved schedule, enabled or not', () => {
  const on = { enabled: true, days: { mon: 'full', tue: 'full', wed: 'full', thu: 'full', fri: 'full', sat: 'off', sun: 'off' }, hoursPerDay: 8 };
  const [kept, missingEnabled] = normalizeAccounts([
    { id: 'glm-1', provider: 'glm', workSchedule: on },
    { id: 'glm-2', provider: 'glm', workSchedule: { days: on.days, hoursPerDay: 6 } },
  ]);
  assert.deepEqual(kept?.workSchedule, on);
  // A store written before the toggle existed paced on the working days: it keeps doing so.
  assert.equal(missingEnabled?.workSchedule.enabled, true);
});
