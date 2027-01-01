// main/serviceSettings.ts — the Settings window's accounts and core settings through the
// core's service (#337, part of #181; docs/CORE-CLI.md "Service", Settings #284). The
// service is the only writer of `store.json`: Electron reads `GET /api/v1/settings`,
// writes `PUT /api/v1/settings`, and never writes the file itself. With no usable service
// the calls fail with ServiceUnusableError and Settings shows the accounts read-only
// (owner decisions D1/D3 on #181: a message, no CLI fallback, no start button).
//
// The mapping AppSettings ↔ service document is pure and tested against the service
// fixtures (gocore/contract/v1/service/settings.json, error-invalid-settings.json).
// Fields only Electron knows stay in Electron's settings file and are merged by account id: the
// Copilot OAuth App `clientId`, the connected `username`, Claude's old session fields
// and the partitions. The UI-only sections (`ui`, `updates`, `diagnostics`) never reach
// the service.

import type { AccountConfig, DayStatus, NotificationLevel, Offer, ProviderId, WorkScheduleDays } from '../types/index';
import type { CoreSettingsFieldError } from '../types/ipc';
import { defaultAccountFor, normalizeAccounts } from '../store/migrate';
import { DEFAULT_GITHUB_HOST } from '../services/githubHost';
import { ServiceUnusableError, connectService, serviceRequest, type FetchLike } from './serviceClient';

export interface ServiceSchedule {
  enabled: boolean;
  // Seven weights, Sunday first: 0, 0.5 or 1.
  days: number[];
  hoursPerDay: number;
}

/** An account of the service's settings document (optional fields omitted when unset, as Go's omitempty). */
export interface ServiceAccount {
  id: string;
  provider: ProviderId;
  label: string;
  enabled: boolean;
  // 0 = none.
  renewalDay: number;
  schedule: ServiceSchedule;
  host?: string;
  scope?: 'personal' | 'organization';
  manualQuota?: number;
  binaryPath?: string;
  localInsights?: boolean;
  authMethod?: 'pat' | 'oauth';
  // The account's manual offers (#545, #548), omitted when there are none; edited
  // in Settings and saved with the same document.
  offers?: Offer[];
}

const NOTIFICATION_LEVELS: readonly NotificationLevel[] = ['off', 'excess', 'all'];

export interface ServiceGlobalSettings {
  refreshIntervalMinutes: number;
  retentionDays: number;
  // No longer used since HYP#68: sent back as read, for a service older than the level,
  // which still requires it.
  notificationThresholdPercent: number;
  notifications: NotificationLevel;
}

export interface ServiceSettingsDocument {
  schemaVersion: 1;
  settings: ServiceGlobalSettings;
  accounts: ServiceAccount[];
}

// The store's days are Sunday first; WorkScheduleDays is keyed by name.
const WEEKDAYS = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'] as const satisfies readonly (keyof WorkScheduleDays)[];
const PROVIDERS: readonly ProviderId[] = ['claude', 'codex', 'copilot', 'glm', 'mistral'];

const WEIGHT: Record<DayStatus, number> = { full: 1, half: 0.5, off: 0 };

function statusOf(weight: number): DayStatus {
  return weight === 1 ? 'full' : weight === 0.5 ? 'half' : 'off';
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function parseJson(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return undefined;
  }
}

const isNumber = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);

// --- AppSettings → service document --------------------------------------------------

/** An app account as the service stores it: only the fields the core knows. */
export function toServiceAccount(account: AccountConfig): ServiceAccount {
  const rule = account.subscription.renewalRule;
  const day = rule.type === 'dayOfMonth' && typeof rule.day === 'number' && Number.isInteger(rule.day) ? rule.day : 0;
  const out: ServiceAccount = {
    id: account.id,
    provider: account.provider,
    label: account.label,
    enabled: account.enabled,
    renewalDay: day,
    schedule: {
      enabled: account.workSchedule.enabled,
      days: WEEKDAYS.map((name) => WEIGHT[account.workSchedule.days[name]]),
      hoursPerDay: account.workSchedule.hoursPerDay,
    },
  };
  // The manual offers entered in Settings (#548), omitted when there are none like the core.
  if (account.offers.length > 0) out.offers = account.offers;
  switch (account.provider) {
    case 'copilot':
      // github.com is the core's own default: omitted like an unset host.
      if (account.host !== DEFAULT_GITHUB_HOST) out.host = account.host;
      out.scope = account.accountScope;
      if (account.manualQuota !== 0) out.manualQuota = account.manualQuota;
      out.authMethod = account.authMethod;
      break;
    case 'claude':
      if (account.binaryPath) out.binaryPath = account.binaryPath;
      if (account.localInsights) out.localInsights = true;
      break;
    case 'codex':
      if (account.binaryPath) out.binaryPath = account.binaryPath;
      break;
    // GLM has the common fields only: its key is in the keyring (#390) and the plan
    // level is Electron's own (#391).
    case 'glm':
      break;
    // Mistral too: the key is in the keyring (#525) and the plan tier is Electron's own (#523).
    case 'mistral':
      break;
  }
  return out;
}

/** The core's part of the Settings form: accounts and the three global settings. */
export interface CoreSettingsInput {
  accounts: AccountConfig[];
  refreshIntervalMinutes: number;
  notifications: NotificationLevel;
  // Not in the form: kept as the service holds it.
  retentionDays: number;
  notificationThresholdPercent: number;
}

export function toServiceDocument(input: CoreSettingsInput): ServiceSettingsDocument {
  return {
    schemaVersion: 1,
    settings: {
      refreshIntervalMinutes: input.refreshIntervalMinutes,
      retentionDays: input.retentionDays,
      notificationThresholdPercent: input.notificationThresholdPercent,
      notifications: input.notifications,
    },
    accounts: input.accounts.map(toServiceAccount),
  };
}

// --- service document → AppSettings ----------------------------------------------------

/**
 * A service account as an app account: the core's fields from the service, the fields
 * only Electron keeps (Copilot `username` and OAuth `clientId`, partitions) from the
 * local account with the same id, else the provider's defaults. A provider change for
 * the same id (the service refuses one) starts from the defaults.
 */
export function fromServiceAccount(source: ServiceAccount, local: AccountConfig | undefined): AccountConfig {
  const base = local?.provider === source.provider ? structuredClone(local) : defaultAccountFor(source.provider, source.id, source.label);
  const days = Object.fromEntries(WEEKDAYS.map((name, i) => [name, statusOf(source.schedule.days[i] ?? 0)])) as unknown as WorkScheduleDays;
  const common = {
    label: source.label,
    enabled: source.enabled,
    // No renewal day (0): the field stays empty in Settings and is sent back as 0.
    subscription: { renewalRule: source.renewalDay > 0 ? { type: 'dayOfMonth' as const, day: source.renewalDay } : { type: 'dayOfMonth' as const } },
    workSchedule: { enabled: source.schedule.enabled, days, hoursPerDay: source.schedule.hoursPerDay },
    // The manual offers of the service's account (#548), edited in Settings.
    offers: source.offers ?? [],
  };
  switch (base.provider) {
    case 'copilot':
      return {
        ...base,
        ...common,
        host: source.host ?? DEFAULT_GITHUB_HOST,
        accountScope: source.scope ?? 'personal',
        manualQuota: source.manualQuota ?? 0,
        authMethod: source.authMethod ?? base.authMethod,
      };
    case 'claude':
      return { ...base, ...common, binaryPath: source.binaryPath ?? null, localInsights: source.localInsights === true };
    case 'codex':
      return { ...base, ...common, binaryPath: source.binaryPath ?? null };
    case 'glm':
      return { ...base, ...common };
    case 'mistral':
      return { ...base, ...common };
  }
}

/** The accounts Settings shows: the service's, in its order, with the local fields merged by id. */
export function accountsFromService(doc: ServiceSettingsDocument, local: readonly AccountConfig[]): AccountConfig[] {
  return doc.accounts.map((a) => fromServiceAccount(a, local.find((l) => l.id === a.id)));
}

/**
 * Electron's own copy of the accounts after a read or write through the service, for
 * the widget and its timers until they read the service (#341): every service account
 * updated or added, normalized as the store is. An account the service does not have is
 * kept: before the v0.7 migration script ran, Electron's file is its only source
 * (docs/UPGRADE-TO-0.7.md), so nothing is ever dropped from it here; Settings removes an
 * account explicitly (accounts:remove).
 */
export function mirrorAccounts(local: readonly AccountConfig[], fromService: readonly AccountConfig[]): AccountConfig[] {
  const byId = new Map(fromService.map((a) => [a.id, a]));
  const merged = local.map((a) => byId.get(a.id) ?? a);
  for (const a of fromService) {
    if (!local.some((l) => l.id === a.id)) merged.push(a);
  }
  return normalizeAccounts(merged);
}

/**
 * The accounts of a Settings patch after normalizeAccounts, which gives an empty renewal
 * day the store default (1): an account whose raw patch has no day keeps none, so the
 * service's 0 survives a save.
 */
export function keepNoRenewalDay(raw: readonly unknown[], normalized: AccountConfig[]): AccountConfig[] {
  const noDay = new Set<string>();
  for (const r of raw) {
    if (!isRecord(r) || typeof r.id !== 'string') continue;
    const rule = isRecord(r.subscription) ? r.subscription.renewalRule : undefined;
    if (!isRecord(rule) || typeof rule.day !== 'number') noDay.add(r.id);
  }
  return normalized.map((a) => (noDay.has(a.id) ? { ...a, subscription: { renewalRule: { type: 'dayOfMonth' } } } : a));
}

/** A service account with the connection fields of Electron's copy: enabled, Copilot authentication and host. */
export function withConnectionFields(account: ServiceAccount, cfg: AccountConfig): ServiceAccount {
  const out: ServiceAccount = { ...account, enabled: cfg.enabled };
  if (cfg.provider === 'copilot') {
    out.authMethod = cfg.authMethod;
    if (cfg.host === DEFAULT_GITHUB_HOST) delete out.host;
    else out.host = cfg.host;
  }
  return out;
}

/** A service account with the connection fields of Electron's copy, in the whole document; null when the service lacks it. */
export function connectionDocument(doc: ServiceSettingsDocument, id: string, cfg: AccountConfig): ServiceSettingsDocument | null {
  if (!doc.accounts.some((a) => a.id === id)) return null;
  return { ...doc, accounts: doc.accounts.map((a) => (a.id === id ? withConnectionFields(a, cfg) : a)) };
}

/**
 * Electron's copy has an account the service lacks: v0.6.x data the migration script
 * would move (docs/UPGRADE-TO-0.7.md). Until then Electron's file is the script's source
 * and its global settings must not be overwritten with the service's.
 */
export function hasUnmigratedAccounts(local: readonly { id: string }[], service: readonly { id: string }[]): boolean {
  return local.some((a) => !service.some((s) => s.id === a.id));
}

/**
 * The upgrade notice of Settings, until dismissed: with the service up, when Electron's
 * copy has an account the service lacks; with it down (`service` null, as the migration
 * script needs it), when Electron's copy has any account.
 */
export function showUpgradeNotice(input: { dismissed: boolean; local: readonly { id: string }[]; service: readonly { id: string }[] | null }): boolean {
  if (input.dismissed) return false;
  return input.service === null ? input.local.length > 0 : hasUnmigratedAccounts(input.local, input.service);
}

/**
 * Whether a load with the service up settles the upgrade notice for good: Electron's copy
 * has no account the service lacks, so nothing is left to migrate (a finished migration,
 * or a fresh install that never had v0.6.x accounts).
 */
export function settlesUpgradeNotice(local: readonly { id: string }[], service: readonly { id: string }[]): boolean {
  return !hasUnmigratedAccounts(local, service);
}

/**
 * Whether a Settings save may copy the core globals into Electron's store (read by the
 * widget until #341): not while Electron's file is still the migration script's source,
 * unless the user dismissed the upgrade notice and is done with the old file.
 */
export function mayCopyCoreGlobals(input: { dismissed: boolean; local: readonly { id: string }[]; service: readonly { id: string }[] }): boolean {
  return input.dismissed || !hasUnmigratedAccounts(input.local, input.service);
}

/**
 * The accounts a Settings save sends: those of the patch the service has now (`known`,
 * from a fresh GET), then the service's accounts missing from the patch. An account of
 * the patch the service lacks (removed by another client, or only in Electron's copy)
 * is dropped: accounts are created only by accounts:add, removed only by accounts:remove.
 */
export function accountsToSave(patch: readonly AccountConfig[], known: readonly AccountConfig[]): AccountConfig[] {
  const out = patch.filter((a) => known.some((k) => k.id === a.id));
  for (const a of known) {
    if (!out.some((m) => m.id === a.id)) out.push(a);
  }
  return out;
}

/**
 * The accounts a save sends, with the manual offers pruned of the ones that ended
 * more than the history's retention ago (#548): until then they stay, because the
 * pacing of the days they covered still reads them (D-3.40 records the factor
 * timeline only at a read, and a save can land before the first read after the
 * offer ended). `now` is the save's moment.
 */
export function pruneEndedOffers(accounts: readonly AccountConfig[], retentionDays: number, now: Date): AccountConfig[] {
  const cutoff = now.getTime() - retentionDays * 24 * 60 * 60 * 1000;
  return accounts.map((a) => {
    const kept = a.offers.filter((o) => {
      if (o.endsAt === null) return true;
      const end = new Date(o.endsAt);
      return Number.isNaN(end.getTime()) || end.getTime() >= cutoff;
    });
    return kept.length === a.offers.length ? a : { ...a, offers: kept };
  });
}

// --- parsing -----------------------------------------------------------------------------

function parseAccount(raw: unknown): ServiceAccount | null {
  if (!isRecord(raw) || typeof raw.id !== 'string' || raw.id === '' || typeof raw.label !== 'string' || typeof raw.enabled !== 'boolean'
    || !isNumber(raw.renewalDay)) return null;
  const provider = PROVIDERS.find((p) => p === raw.provider);
  const s = raw.schedule;
  if (provider === undefined || !isRecord(s) || typeof s.enabled !== 'boolean' || !isNumber(s.hoursPerDay)
    || !Array.isArray(s.days) || s.days.length !== 7 || !s.days.every(isNumber)) return null;
  const out: ServiceAccount = {
    id: raw.id,
    provider,
    label: raw.label,
    enabled: raw.enabled,
    renewalDay: raw.renewalDay,
    schedule: { enabled: s.enabled, days: s.days, hoursPerDay: s.hoursPerDay },
  };
  if (typeof raw.host === 'string' && raw.host !== '') out.host = raw.host;
  if (raw.scope === 'personal' || raw.scope === 'organization') out.scope = raw.scope;
  if (isNumber(raw.manualQuota)) out.manualQuota = raw.manualQuota;
  if (typeof raw.binaryPath === 'string' && raw.binaryPath !== '') out.binaryPath = raw.binaryPath;
  if (raw.localInsights === true) out.localInsights = true;
  if (raw.authMethod === 'pat' || raw.authMethod === 'oauth') out.authMethod = raw.authMethod;
  if (raw.offers !== undefined) {
    if (!Array.isArray(raw.offers)) return null;
    const offers: Offer[] = [];
    for (const rawOffer of raw.offers) {
      const offer = parseOffer(rawOffer);
      if (offer === null) return null;
      offers.push(offer);
    }
    out.offers = offers;
  }
  return out;
}

// One offer of a settings account. Type checks only (#545 review): the core is the
// validator (label length in characters, factor maximum, window ids, dates), and a
// stricter client would refuse a whole document the core accepts. null when the
// shapes are wrong.
function parseOffer(raw: unknown): Offer | null {
  if (!isRecord(raw)) return null;
  const { label, factor, upTo, windows, startsAt, endsAt, source } = raw;
  if (typeof label !== 'string') return null;
  if (!isNumber(factor) || factor <= 0) return null;
  if (typeof upTo !== 'boolean') return null;
  if (!Array.isArray(windows) || !windows.every((w) => typeof w === 'string')) return null;
  if (startsAt !== null && typeof startsAt !== 'string') return null;
  if (endsAt !== null && typeof endsAt !== 'string') return null;
  if (source !== 'provider' && source !== 'manual') return null;
  return { label, factor, upTo, windows, startsAt, endsAt, source };
}

/** `GET`/`PUT /api/v1/settings` answer → document; anything else is a malformed service. */
export function parseSettingsDocument(body: string): ServiceSettingsDocument {
  const doc = parseJson(body);
  const malformed = (): ServiceUnusableError => new ServiceUnusableError('malformed', 'Service settings document is not readable');
  if (!isRecord(doc) || doc.schemaVersion !== 1 || !isRecord(doc.settings) || !Array.isArray(doc.accounts)) throw malformed();
  const { refreshIntervalMinutes, retentionDays, notificationThresholdPercent } = doc.settings;
  if (!isNumber(refreshIntervalMinutes) || !isNumber(retentionDays) || !isNumber(notificationThresholdPercent)) throw malformed();
  // A service older than the level (HYP#68) sends none: All, as the core reads it.
  const notifications = NOTIFICATION_LEVELS.find((level) => isRecord(doc.settings) && level === doc.settings.notifications) ?? 'all';
  const accounts: ServiceAccount[] = [];
  for (const raw of doc.accounts) {
    const account = parseAccount(raw);
    if (!account) throw malformed();
    accounts.push(account);
  }
  return { schemaVersion: 1, settings: { refreshIntervalMinutes, retentionDays, notificationThresholdPercent, notifications }, accounts };
}

/** The service refused the settings (400 `invalid_settings`): the message starts with the field's JSON path. */
export class ServiceSettingsInvalidError extends Error {
  readonly path: string | null;

  constructor(path: string | null, message: string) {
    super(message);
    this.name = 'ServiceSettingsInvalidError';
    this.path = path;
  }
}

/** The JSON path that starts an `invalid_settings` message (`accounts[1].renewalDay: …`), or null. */
export function invalidSettingsPath(message: string): string | null {
  const m = /^([A-Za-z][A-Za-z0-9]*(?:\[\d+\])?(?:\.[A-Za-z][A-Za-z0-9]*(?:\[\d+\])?)*): /.exec(message);
  return m?.[1] ?? null;
}

function parseInvalidSettings(body: string): ServiceSettingsInvalidError | null {
  const doc = parseJson(body);
  if (!isRecord(doc) || !isRecord(doc.error) || doc.error.reason !== 'invalid_settings' || typeof doc.error.message !== 'string') return null;
  return new ServiceSettingsInvalidError(invalidSettingsPath(doc.error.message), doc.error.message);
}

// Service document field → Settings form field (data-field under accounts.<i>. or the global path).
const ACCOUNT_FIELDS: Record<string, string> = {
  label: 'label',
  enabled: 'enabled',
  renewalDay: 'subscription.renewalRule.day',
  'schedule.enabled': 'workSchedule.enabled',
  'schedule.hoursPerDay': 'workSchedule.hoursPerDay',
  host: 'host',
  scope: 'accountScope',
  manualQuota: 'manualQuota',
  binaryPath: 'binaryPath',
  localInsights: 'localInsights',
  authMethod: 'authMethod',
  // The whole offers list (e.g. "at most 20 offers") marks the block's first input.
  offers: 'offers.0.label',
};
const GLOBAL_FIELDS: Record<string, string> = {
  'settings.refreshIntervalMinutes': 'ui.refreshIntervalMinutes',
  'settings.notifications': 'ui.notifications',
};

// An offers field path (`offers[2].factor`) as the form's data-field path (`offers.2.factor`).
function offerFieldPath(rest: string): string | null {
  const m = /^offers\[(\d+)\]\.([A-Za-z]+)$/.exec(rest);
  if (m === null) return null;
  const index = m[1];
  const field = m[2];
  if (index === undefined || field === undefined) return null;
  return `offers.${index}.${field}`;
}

/**
 * The Settings field a service validation error is about, from its JSON path and the
 * accounts sent in that order: `accounts[i].<field>` names the account by id. Any other
 * path (another form, a field with no input) gives null: Settings shows the message on
 * its own.
 */
export function fieldOfInvalidSettings(path: string | null, sent: readonly { id: string }[]): CoreSettingsFieldError['field'] {
  if (path === null) return null;
  const global = GLOBAL_FIELDS[path];
  if (global) return { accountId: null, path: global };
  const m = /^accounts\[(\d+)\]\.(.+)$/.exec(path);
  if (m === null) return null;
  const id = sent[Number(m[1])]?.id;
  const rest = m[2];
  if (id === undefined || rest === undefined) return null;
  const field = ACCOUNT_FIELDS[rest] ?? offerFieldPath(rest);
  if (field === null) return null;
  return { accountId: id, path: field };
}

/** A settings answer → its document; ServiceUnusableError or ServiceSettingsInvalidError otherwise. */
export function parseSettingsAnswer(status: number, body: string): ServiceSettingsDocument {
  if (status === 200) return parseSettingsDocument(body);
  if (status === 401) throw new ServiceUnusableError('unauthorized', 'Service refused the token');
  if (status === 400 || status === 413) {
    const invalid = parseInvalidSettings(body);
    if (invalid) throw invalid;
    throw new ServiceUnusableError('rejected', `Service refused the settings (${String(status)})`);
  }
  // 503 `unavailable`: the store cannot be written; nothing changed.
  throw new ServiceUnusableError('failed', `Service answered ${String(status)}`);
}

// --- client ----------------------------------------------------------------------------

export interface ServiceSettingsClient {
  get(): Promise<ServiceSettingsDocument>;
  /** Replaces settings and accounts, all or nothing; answers like get(). */
  put(doc: ServiceSettingsDocument): Promise<ServiceSettingsDocument>;
}

export interface ServiceSettingsClientOptions {
  // Resolved on every call: a service started or stopped later is found then.
  configDir: () => string;
  fetch?: FetchLike;
  timeouts?: { healthMs: number; settingsMs: number };
}

export function createServiceSettingsClient(options: ServiceSettingsClientOptions): ServiceSettingsClient {
  const fetchImpl: FetchLike = options.fetch ?? ((url, init) => fetch(url, init));
  const timeouts = options.timeouts ?? { healthMs: 2000, settingsMs: 10000 };
  const call = async (method: 'GET' | 'PUT', body?: ServiceSettingsDocument): Promise<ServiceSettingsDocument> => {
    const endpoint = await connectService(fetchImpl, options.configDir, timeouts.healthMs);
    const answer = await serviceRequest(fetchImpl, endpoint, method, '/api/v1/settings', timeouts.settingsMs, body);
    return parseSettingsAnswer(answer.status, answer.body);
  };
  return {
    get: () => call('GET'),
    put: (doc) => call('PUT', doc),
  };
}
