// main/coreClient.ts — the Electron side of the Go core CLI (#177, approach on #176).
// For each read the main process runs the bundled `aipermiler` binary with execFile
// (no shell, no console window on Windows), `--json` and a timeout, and parses one
// document of contract v1 (docs/CORE-CLI.md). Secrets go on stdin, never in argv:
// the argument list is visible in the process list. No port and no lifecycle: the
// core is not a child that lives with the app, it runs and exits.
//
// The parser is checked against the language-neutral fixtures in gocore/contract/v1/,
// the same files the Go tests reproduce byte for byte (coreClient.test.ts).

import { execFile, spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { FormatDriftError } from '../services/_shape';
import type { ClaudeLocalInsights, LocalDailyTokens, Offer, QuotaWindow, RawAccountUsage, ToolUsageShare } from '../types/index';

/** Contract version this client understands (docs/CORE-CLI.md, "Versioning"). */
export const CORE_SCHEMA_VERSION = 1;
// The core's own deadline for a fetch: only a guard against a hung read, never a
// guess at how long one takes (a Claude read on a loaded Windows needs well over
// 25 s, #266). The client's is a little longer, so that the core answers with its
// `timeout` document before the client has to kill it: the Claude probe may take up
// to 7 s past its deadline to leave (`/exit`, then the kill).
export const CORE_FETCH_TIMEOUT_SECONDS = 120;
const CLIENT_TIMEOUT_MS = (CORE_FETCH_TIMEOUT_SECONDS + 15) * 1000;
const VERSION_TIMEOUT_MS = 5000;
// `login` waits for the user in the browser: the core's deadline, and the client's.
export const CORE_LOGIN_TIMEOUT_SECONDS = 300;
const LOGIN_CLIENT_TIMEOUT_MS = (CORE_LOGIN_TIMEOUT_SECONDS + 15) * 1000;
// One document is a few KB; anything this large is not a contract document.
const MAX_OUTPUT_BYTES = 1024 * 1024;

export type CoreErrorCode = 'signed_out' | 'not_ready' | 'timeout' | 'format_drift' | 'unavailable';
const ERROR_CODES: readonly CoreErrorCode[] = ['signed_out', 'not_ready', 'timeout', 'format_drift', 'unavailable'];

/** The core binary is missing or cannot be started (not installed, wrong path, not executable). */
export class CoreBinaryError extends Error {
  constructor(message: string, options?: ErrorOptions) {
    super(message, options);
    this.name = 'CoreBinaryError';
  }
}

/** The core did not exit within the client timeout and was killed. */
export class CoreTimeoutError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'CoreTimeoutError';
  }
}

/**
 * The core answered something that is not a valid v1 document, or a document that
 * does not match its exit code, or a usage error (exit 2: a bug in the arguments this
 * client built). Never shown with the raw output, which could hold provider data.
 */
export class CoreOutputError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'CoreOutputError';
  }
}

/** A provider error reported by the core with one of the stable codes. */
export class CoreProviderError extends Error {
  readonly code: CoreErrorCode;
  // The provider id the core answered for: the same code reads differently per provider
  // (signed_out is "sign in with Codex" for Codex).
  readonly provider: string;
  // A known case inside the code (docs/CORE-CLI.md, error `reason`), e.g.
  // 'enterprise_managed_seat'; null when the core gave none.
  readonly reason: string | null;

  constructor(code: CoreErrorCode, message: string, provider: string, reason: string | null = null) {
    super(message);
    this.name = 'CoreProviderError';
    this.code = code;
    this.provider = provider;
    this.reason = reason;
  }
}

export interface CoreStaleReason {
  code: CoreErrorCode;
  message: string;
  // A known case inside the code, as for errors (e.g. the service's `not_read_yet`, #182).
  reason: string | null;
}

/** A successful usage document: the provider data, with the stale mark when it gave last known values. */
export interface CoreUsageResult {
  usage: RawAccountUsage;
  fetchedAt: string;
  stale: boolean;
  staleReason: CoreStaleReason | null;
}

export interface CoreVersion {
  name: string;
  version: string;
  os: string;
  arch: string;
}

// ---------------------------------------------------------------------------
// Binary location
// ---------------------------------------------------------------------------

// `aipermiler-core` (owner decision 1 on #152, #373): distinct from the app's own
// `aipermiler` command, which opens the window.
export function coreBinaryName(platform: NodeJS.Platform): string {
  return platform === 'win32' ? 'aipermiler-core.exe' : 'aipermiler-core';
}

// The .deb packages' core (#373, #386): in /usr/bin, not in the app's resources.
export const LINUX_PACKAGED_CORE = '/usr/bin/aipermiler-core';

// The macOS installer's core component (#375): /usr/local/bin is in every user's PATH.
export const MAC_PACKAGED_CORE = '/usr/local/bin/aipermiler-core';

export interface CoreBinaryLocation {
  env: NodeJS.ProcessEnv;
  isPackaged: boolean;
  // process.resourcesPath: electron-builder `extraResources` put the binary in <resources>/core/.
  resourcesPath: string;
  // app.getAppPath(): the repository root in development, where scripts/build-core.js writes core-bin/.
  appPath: string;
  platform: NodeJS.Platform;
  // Whether a file exists (tests replace it); fs.existsSync by default.
  exists?: (file: string) => boolean;
}

/**
 * AIPERMILER_CORE_BIN (absolute) wins, for development against a core built elsewhere;
 * otherwise the packaged copy, or core-bin/ of the repository in development. A packaged
 * Linux app without a bundled core (the complete .deb, #386) runs
 * /usr/bin/aipermiler-core, a macOS one /usr/local/bin/aipermiler-core (#375), a Windows
 * one the installer's core component in
 * %LOCALAPPDATA%\Programs\aipermiler-core (#374): fixed paths, never a PATH lookup
 * (decision 6 on #152).
 */
export function resolveCoreBinary(location: CoreBinaryLocation): string {
  const override = location.env.AIPERMILER_CORE_BIN?.trim();
  if (override) {
    if (!path.isAbsolute(override)) throw new CoreBinaryError('AIPERMILER_CORE_BIN must be an absolute path');
    return override;
  }
  const name = coreBinaryName(location.platform);
  if (!location.isPackaged) return path.join(location.appPath, 'core-bin', name);
  const bundled = path.join(location.resourcesPath, 'core', name);
  const exists = location.exists ?? fs.existsSync;
  if (exists(bundled)) return bundled;
  if (location.platform === 'linux') return LINUX_PACKAGED_CORE;
  if (location.platform === 'darwin') return MAC_PACKAGED_CORE;
  if (location.platform === 'win32') {
    // The installer's core component (#374), outside the app's folder so the app can
    // be removed without it: a fixed folder under the user's local app data.
    const localAppData = location.env.LOCALAPPDATA;
    if (!localAppData) throw new CoreBinaryError('%LOCALAPPDATA% is not set: cannot locate the installed core');
    return path.join(localAppData, 'Programs', 'aipermiler-core', 'aipermiler-core.exe');
  }
  return bundled;
}

// ---------------------------------------------------------------------------
// Running the binary
// ---------------------------------------------------------------------------

export interface CoreRun {
  exitCode: number;
  stdout: string;
}

export type CoreRunner = (binary: string, args: string[], stdin: string | null, timeoutMs: number) => Promise<CoreRun>;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/**
 * execFile without a shell. stdin is always closed (with the secret written first when
 * there is one), so the core never waits on it. A non-zero exit is a normal result here:
 * the document on stdout says what happened.
 */
export const execFileRunner: CoreRunner = (binary, args, stdin, timeoutMs) =>
  new Promise((resolve, reject) => {
    const child = execFile(binary, args, {
      encoding: 'utf8',
      timeout: timeoutMs,
      maxBuffer: MAX_OUTPUT_BYTES,
      windowsHide: true,
      shell: false,
    }, (error, stdout) => {
      if (!error) {
        resolve({ exitCode: 0, stdout });
        return;
      }
      const details = error as NodeJS.ErrnoException & { killed?: boolean; signal?: NodeJS.Signals | null; code?: unknown };
      if (typeof details.code === 'string' && ['ENOENT', 'EACCES', 'EPERM', 'ENOEXEC', 'UNKNOWN'].includes(details.code)) {
        reject(new CoreBinaryError(`Core binary cannot be started (${details.code})`, { cause: error }));
        return;
      }
      if (details.code === 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER') {
        reject(new CoreOutputError('Core output exceeds the size limit'));
        return;
      }
      if (details.killed === true) {
        reject(new CoreTimeoutError(`Core did not answer within ${String(Math.round(timeoutMs / 1000))} s`));
        return;
      }
      if (typeof details.code === 'number') {
        resolve({ exitCode: details.code, stdout });
        return;
      }
      reject(new CoreOutputError(`Core ended abnormally${details.signal ? ` (${details.signal})` : ''}`));
    });
    // A failed spawn surfaces in the callback; the stream error (EPIPE) must not crash the app.
    child.stdin?.on('error', () => { /* reported by the callback */ });
    child.stdin?.end(stdin ?? '');
  });

/** Like CoreRunner, calling onLine with each stdout line as soon as it is complete. */
export type CoreStreamRunner = (binary: string, args: string[], stdin: string | null, timeoutMs: number, onLine: (line: string) => void) => Promise<CoreRun>;

/**
 * spawn without a shell, for `login`: its first document (the URL to open) must reach
 * the app while the core is still waiting for the browser. Same errors as
 * execFileRunner; the output cap and the timeout kill the core.
 */
export const spawnStreamRunner: CoreStreamRunner = (binary, args, stdin, timeoutMs, onLine) =>
  new Promise((resolve, reject) => {
    let settled = false;
    const finish = (action: () => void): void => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      action();
    };
    const child = spawn(binary, args, { windowsHide: true, shell: false, stdio: ['pipe', 'pipe', 'ignore'] });
    let stdout = '';
    let pending = '';
    const timer = setTimeout(() => {
      child.kill();
      finish(() => { reject(new CoreTimeoutError(`Core did not answer within ${String(Math.round(timeoutMs / 1000))} s`)); });
    }, timeoutMs);
    child.stdout.setEncoding('utf8');
    child.stdout.on('data', (chunk: string) => {
      stdout += chunk;
      if (stdout.length > MAX_OUTPUT_BYTES) {
        child.kill();
        finish(() => { reject(new CoreOutputError('Core output exceeds the size limit')); });
        return;
      }
      pending += chunk;
      let newline = pending.indexOf('\n');
      while (newline !== -1) {
        const line = pending.slice(0, newline);
        pending = pending.slice(newline + 1);
        if (line.trim() !== '') onLine(line);
        newline = pending.indexOf('\n');
      }
    });
    child.on('error', (error: NodeJS.ErrnoException) => {
      finish(() => { reject(new CoreBinaryError(`Core binary cannot be started (${error.code ?? 'error'})`, { cause: error })); });
    });
    child.on('close', (code, signal) => {
      if (code === null) {
        finish(() => { reject(new CoreOutputError(`Core ended abnormally${signal ? ` (${signal})` : ''}`)); });
        return;
      }
      finish(() => { resolve({ exitCode: code, stdout }); });
    });
    child.stdin.on('error', () => { /* reported by close/error */ });
    child.stdin.end(stdin ?? '');
  });

// ---------------------------------------------------------------------------
// Parsing contract v1
// ---------------------------------------------------------------------------

export function parseDocument(stdout: string): Record<string, unknown> {
  let parsed: unknown;
  try {
    parsed = JSON.parse(stdout);
  } catch {
    // The parser message can quote the output: never forwarded.
    throw new CoreOutputError('Core output is not a JSON document');
  }
  if (!isRecord(parsed)) throw new CoreOutputError('Core output is not a JSON object');
  if (parsed.schemaVersion !== CORE_SCHEMA_VERSION) {
    throw new CoreOutputError(`Core document has an unsupported schema version (expected ${String(CORE_SCHEMA_VERSION)})`);
  }
  return parsed;
}

function nullableString(value: unknown, field: string): string | null {
  if (value === null || typeof value === 'string') return value;
  throw new CoreOutputError(`Core document: ${field} must be a string or null`);
}

function nullableNumber(value: unknown, field: string): number | null {
  if (value === null || (typeof value === 'number' && Number.isFinite(value))) return value;
  throw new CoreOutputError(`Core document: ${field} must be a number or null`);
}

function parseWindow(value: unknown, index: number): QuotaWindow {
  const field = `usage.quotaWindows[${String(index)}]`;
  if (!isRecord(value)) throw new CoreOutputError(`Core document: ${field} must be an object`);
  const { id, label, periodType, unit, used } = value;
  if (typeof id !== 'string' || typeof label !== 'string') throw new CoreOutputError(`Core document: ${field} needs a string id and label`);
  if (periodType !== 'rolling-hours' && periodType !== 'rolling-days' && periodType !== 'billing-cycle') {
    throw new CoreOutputError(`Core document: ${field}.periodType is not a known period`);
  }
  if (unit !== 'percentage' && unit !== 'count') throw new CoreOutputError(`Core document: ${field}.unit is not a known unit`);
  if (typeof used !== 'number' || !Number.isFinite(used)) throw new CoreOutputError(`Core document: ${field}.used must be a number`);
  return {
    id,
    label,
    periodType,
    periodLength: nullableNumber(value.periodLength, `${field}.periodLength`),
    unit,
    used,
    total: nullableNumber(value.total, `${field}.total`),
    resetsAt: nullableString(value.resetsAt, `${field}.resetsAt`),
  };
}

function parseOffer(value: unknown, index: number): Offer {
  const field = `usage.offers[${String(index)}]`;
  if (!isRecord(value)) throw new CoreOutputError(`Core document: ${field} must be an object`);
  const { label, factor, upTo, windows, startsAt, endsAt, source } = value;
  if (typeof label !== 'string' || label === '') throw new CoreOutputError(`Core document: ${field}.label must be a non-empty string`);
  if (typeof factor !== 'number' || !Number.isFinite(factor) || factor <= 0) {
    throw new CoreOutputError(`Core document: ${field}.factor must be a finite number over 0`);
  }
  if (typeof upTo !== 'boolean') throw new CoreOutputError(`Core document: ${field}.upTo must be a boolean`);
  if (!Array.isArray(windows) || windows.length === 0 || !windows.every((w) => typeof w === 'string' && w !== '')) {
    throw new CoreOutputError(`Core document: ${field}.windows must be a non-empty array of window ids`);
  }
  if (source !== 'provider' && source !== 'manual') throw new CoreOutputError(`Core document: ${field}.source must be provider or manual`);
  return {
    label,
    factor,
    upTo,
    windows: windows as string[],
    startsAt: nullableString(startsAt, `${field}.startsAt`),
    endsAt: nullableString(endsAt, `${field}.endsAt`),
    source,
  };
}

function parseUsage(value: unknown): RawAccountUsage {
  if (!isRecord(value)) throw new CoreOutputError('Core document: usage must be an object');
  if (!Array.isArray(value.quotaWindows)) throw new CoreOutputError('Core document: usage.quotaWindows must be an array');
  const usage: RawAccountUsage = {
    planTier: nullableString(value.planTier, 'usage.planTier'),
    subscriptionRenewsAt: nullableString(value.subscriptionRenewsAt, 'usage.subscriptionRenewsAt'),
    quotaWindows: value.quotaWindows.map((w: unknown, i) => parseWindow(w, i)),
  };
  // Absent (not []) when the core sends no offers (#545).
  if (value.offers !== undefined) {
    if (!Array.isArray(value.offers)) throw new CoreOutputError('Core document: usage.offers must be an array');
    usage.offers = value.offers.map((o: unknown, i) => parseOffer(o, i));
  }
  return usage;
}

// A client that sees an unknown error code treats it as `unavailable` (docs/CORE-CLI.md).
function errorCode(value: unknown): CoreErrorCode {
  return ERROR_CODES.find((code) => code === value) ?? 'unavailable';
}

/** The error of a contract v1 error document: FormatDriftError, or CoreProviderError with its code and reason. */
export function providerError(doc: Record<string, unknown>, provider: string): Error {
  const error = doc.error;
  if (!isRecord(error) || typeof error.message !== 'string') throw new CoreOutputError('Core document: error needs a code and a message');
  const code = errorCode(error.code);
  if (code === 'format_drift') {
    // Same path as a TypeScript service's drift: main.ts opens the report draft (shape only).
    return new FormatDriftError(error.message, typeof error.endpoint === 'string' ? error.endpoint : 'core', error.shape ?? null);
  }
  return new CoreProviderError(code, error.message, provider, typeof error.reason === 'string' ? error.reason : null);
}

/**
 * Reads the result of `aipermiler-core usage <provider> --json`: the usage on exit 0, the
 * provider error (thrown) on exit 1. Anything else — a usage error (exit 2), a document
 * that contradicts its exit code, an unknown exit code — is a CoreOutputError.
 */
export function parseUsageRun(run: CoreRun, provider: string): CoreUsageResult {
  const doc = parseDocument(run.stdout);
  if (run.exitCode === 2) {
    const message = isRecord(doc.error) && typeof doc.error.message === 'string' ? `: ${doc.error.message}` : '';
    throw new CoreOutputError(`Core rejected the arguments${message}`);
  }
  if (doc.provider !== provider) throw new CoreOutputError(`Core document is for another provider (expected ${provider})`);
  if (run.exitCode === 1 && 'error' in doc) throw providerError(doc, provider);
  if (run.exitCode !== 0 || 'error' in doc) {
    throw new CoreOutputError(`Core exited with code ${String(run.exitCode)} without a matching document`);
  }
  if (typeof doc.fetchedAt !== 'string' || typeof doc.stale !== 'boolean') {
    throw new CoreOutputError('Core document: fetchedAt and stale are required');
  }
  let staleReason: CoreStaleReason | null = null;
  if (doc.stale) {
    const reason = doc.staleReason;
    if (!isRecord(reason) || typeof reason.message !== 'string') throw new CoreOutputError('Core document: a stale result needs a staleReason');
    staleReason = { code: errorCode(reason.code), message: reason.message, reason: typeof reason.reason === 'string' ? reason.reason : null };
  }
  return { usage: parseUsage(doc.usage), fetchedAt: doc.fetchedAt, stale: doc.stale, staleReason };
}

/**
 * The usage of a fresh result. A stale one (the provider gave last known values)
 * becomes the error of its reason: the app keeps and shows its own last data as stale
 * with that reason, the same path as a failed read, instead of storing old values as
 * a fresh sample.
 */
export function requireFresh(result: CoreUsageResult, provider: string): RawAccountUsage {
  if (!result.stale) return result.usage;
  const reason = result.staleReason ?? { code: 'unavailable', message: 'Core returned stale values', reason: null };
  throw new CoreProviderError(reason.code, reason.message, provider, reason.reason);
}

export function parseVersionRun(run: CoreRun): CoreVersion {
  if (run.exitCode !== 0) throw new CoreOutputError(`Core version check exited with code ${String(run.exitCode)}`);
  const doc = parseDocument(run.stdout);
  const { name, version, os, arch } = doc;
  if (typeof name !== 'string' || typeof version !== 'string' || typeof os !== 'string' || typeof arch !== 'string') {
    throw new CoreOutputError('Core version document is incomplete');
  }
  return { name, version, os, arch };
}

function requireNumber(value: unknown, field: string): number {
  if (typeof value === 'number' && Number.isFinite(value)) return value;
  throw new CoreOutputError(`Core document: ${field} must be a number`);
}

function requireArray(value: unknown, field: string): unknown[] {
  if (Array.isArray(value)) return value;
  throw new CoreOutputError(`Core document: ${field} must be an array`);
}

function parseToolShare(value: unknown, index: number): ToolUsageShare {
  const field = `insights.topTools[${String(index)}]`;
  if (!isRecord(value) || typeof value.name !== 'string') throw new CoreOutputError(`Core document: ${field} needs a string name`);
  return { name: value.name, sharePercent: requireNumber(value.sharePercent, `${field}.sharePercent`) };
}

function parseDailyTokens(value: unknown, index: number): LocalDailyTokens {
  const field = `insights.daily[${String(index)}]`;
  if (!isRecord(value) || typeof value.date !== 'string') throw new CoreOutputError(`Core document: ${field} needs a string date`);
  return {
    date: value.date,
    outputTokens: requireNumber(value.outputTokens, `${field}.outputTokens`),
    highContextOutputTokens: requireNumber(value.highContextOutputTokens, `${field}.highContextOutputTokens`),
  };
}

function parseInsights(value: unknown): ClaudeLocalInsights {
  if (!isRecord(value)) throw new CoreOutputError('Core document: insights must be an object or null');
  if (typeof value.computedAt !== 'string') throw new CoreOutputError('Core document: insights.computedAt must be a string');
  const starts = value.firstSessionStartByDay;
  if (!isRecord(starts) || !Object.values(starts).every((at) => typeof at === 'string')) {
    throw new CoreOutputError('Core document: insights.firstSessionStartByDay must map days to strings');
  }
  return {
    computedAt: value.computedAt,
    windowDays: requireNumber(value.windowDays, 'insights.windowDays'),
    sessionsAnalyzed: requireNumber(value.sessionsAnalyzed, 'insights.sessionsAnalyzed'),
    totalOutputTokens: requireNumber(value.totalOutputTokens, 'insights.totalOutputTokens'),
    highContextOutputTokens: requireNumber(value.highContextOutputTokens, 'insights.highContextOutputTokens'),
    longSessionOutputTokens: requireNumber(value.longSessionOutputTokens, 'insights.longSessionOutputTokens'),
    highContextSharePercent: nullableNumber(value.highContextSharePercent, 'insights.highContextSharePercent'),
    longSessionSharePercent: nullableNumber(value.longSessionSharePercent, 'insights.longSessionSharePercent'),
    topTools: requireArray(value.topTools, 'insights.topTools').map((t, i) => parseToolShare(t, i)),
    daily: requireArray(value.daily, 'insights.daily').map((d, i) => parseDailyTokens(d, i)),
    firstSessionStartByDay: starts as Record<string, string>,
  };
}

/**
 * Reads the result of `aipermiler-core insights claude --json` (#298): the insights on exit 0
 * (null when the window has no output tokens), the error on exit 1 (`format_drift`
 * becomes the FormatDriftError of the drift report), like usage.
 */
export function parseInsightsRun(run: CoreRun): ClaudeLocalInsights | null {
  const doc = accountDocument(run, 'claude');
  return doc.insights === null ? null : parseInsights(doc.insights);
}

// Account commands (token set/delete, login, raw): exit 0 → their document, exit 1 →
// the provider error, exit 2 → our bug, like usage.
function accountDocument(run: CoreRun, provider: string): Record<string, unknown> {
  const doc = parseDocument(run.stdout);
  if (run.exitCode === 2) {
    const message = isRecord(doc.error) && typeof doc.error.message === 'string' ? `: ${doc.error.message}` : '';
    throw new CoreOutputError(`Core rejected the arguments${message}`);
  }
  if (doc.provider !== provider) throw new CoreOutputError(`Core document is for another provider (expected ${provider})`);
  if (run.exitCode === 1 && 'error' in doc) throw providerError(doc, provider);
  if (run.exitCode !== 0 || 'error' in doc) throw new CoreOutputError(`Core exited with code ${String(run.exitCode)} without a matching document`);
  return doc;
}

/** The provider user name of `token set` / `login` ("" with --no-verify). */
export function parseConnectedRun(run: CoreRun, provider: string): string {
  const doc = accountDocument(run, provider);
  if (typeof doc.username !== 'string') throw new CoreOutputError('Core document: username is required');
  return doc.username;
}

export function parseDeletedRun(run: CoreRun, provider: string): void {
  if (accountDocument(run, provider).deleted !== true) throw new CoreOutputError('Core document: deleted is required');
}

export interface CoreRawResponse {
  endpointLabel: string;
  response: unknown;
}

export function parseRawRun(run: CoreRun, provider: string): CoreRawResponse {
  const doc = accountDocument(run, provider);
  if (typeof doc.endpoint !== 'string' || !('response' in doc)) throw new CoreOutputError('Core document: endpoint and response are required');
  return { endpointLabel: doc.endpoint, response: doc.response };
}

/**
 * `login --json` prints the authorize event, then the result: the event's URL, or null
 * for a line that is not one (the result, or a document this version does not know).
 */
export function authorizeUrlOf(line: string, provider: string): string | null {
  let doc: unknown;
  try {
    doc = JSON.parse(line);
  } catch {
    return null;
  }
  if (!isRecord(doc) || doc.schemaVersion !== CORE_SCHEMA_VERSION || doc.provider !== provider || doc.event !== 'authorize') return null;
  return typeof doc.url === 'string' ? doc.url : null;
}

/** The result of `login`: the last line of its output. */
export function parseLoginRun(run: CoreRun, provider: string): string {
  const lines = run.stdout.split('\n').filter((line) => line.trim() !== '');
  return parseConnectedRun({ exitCode: run.exitCode, stdout: lines.at(-1) ?? '' }, provider);
}

// ---------------------------------------------------------------------------
// Client
// ---------------------------------------------------------------------------

export interface CoreUsageRequest {
  provider: string;
  // Account parameters as provider flags (e.g. ['--codex-bin', path]). Never secrets.
  flags: string[];
  // Written on stdin with --secret-stdin, only for providers that accept one.
  secret?: string;
}

export interface CoreAccountRequest {
  provider: string;
  // Account parameters as provider flags (e.g. ['--account', id, '--host', host]). Never secrets.
  flags: string[];
}

export interface CoreClient {
  usage(request: CoreUsageRequest): Promise<CoreUsageResult>;
  version(): Promise<CoreVersion>;
  /** Stores a token (on stdin) in the core's keyring; returns the user name ("" when verify is false). */
  tokenSet(request: CoreAccountRequest & { token: string; verify: boolean }): Promise<string>;
  tokenDelete(request: CoreAccountRequest): Promise<void>;
  /**
   * OAuth sign-in through the core: onAuthorize gets the URL to open as soon as the
   * core listens; resolves with the user name once the token is stored.
   */
  login(request: CoreAccountRequest & { clientSecret: string; onAuthorize: (url: string) => void }): Promise<string>;
  raw(request: CoreAccountRequest): Promise<CoreRawResponse>;
  /** Claude Code local insights over the last `windowDays` days (#298), null when there are none. */
  insights(windowDays: number): Promise<ClaudeLocalInsights | null>;
}

export interface CoreClientOptions {
  // Resolved on every call: a missing binary is an error of that read, not of startup.
  binary: () => string;
  run?: CoreRunner;
  stream?: CoreStreamRunner;
  timeoutMs?: number;
}

export function createCoreClient(options: CoreClientOptions): CoreClient {
  const run = options.run ?? execFileRunner;
  const stream = options.stream ?? spawnStreamRunner;
  const timeout = ['--timeout', `${String(CORE_FETCH_TIMEOUT_SECONDS)}s`];
  const timeoutMs = options.timeoutMs ?? CLIENT_TIMEOUT_MS;
  return {
    async usage(request) {
      const args = ['usage', request.provider, '--json', '--timeout', `${String(CORE_FETCH_TIMEOUT_SECONDS)}s`, ...request.flags];
      const secret = request.secret ?? null;
      if (secret !== null) args.push('--secret-stdin');
      return parseUsageRun(await run(options.binary(), args, secret, timeoutMs), request.provider);
    },
    async version() {
      return parseVersionRun(await run(options.binary(), ['version', '--json'], null, Math.min(timeoutMs, VERSION_TIMEOUT_MS)));
    },
    async tokenSet(request) {
      const args = ['token', 'set', request.provider, '--json', ...timeout, ...request.flags, ...(request.verify ? [] : ['--no-verify'])];
      return parseConnectedRun(await run(options.binary(), args, request.token, timeoutMs), request.provider);
    },
    async tokenDelete(request) {
      const args = ['token', 'delete', request.provider, '--json', ...timeout, ...request.flags];
      parseDeletedRun(await run(options.binary(), args, null, timeoutMs), request.provider);
    },
    async login(request) {
      const args = ['login', request.provider, '--json', '--timeout', `${String(CORE_LOGIN_TIMEOUT_SECONDS)}s`, ...request.flags];
      const result = await stream(options.binary(), args, request.clientSecret, LOGIN_CLIENT_TIMEOUT_MS, (line) => {
        const url = authorizeUrlOf(line, request.provider);
        if (url !== null) request.onAuthorize(url);
      });
      return parseLoginRun(result, request.provider);
    },
    async raw(request) {
      const args = ['raw', request.provider, '--json', ...timeout, ...request.flags];
      return parseRawRun(await run(options.binary(), args, null, timeoutMs), request.provider);
    },
    async insights(windowDays) {
      const args = ['insights', 'claude', '--json', '--days', String(windowDays), ...timeout];
      return parseInsightsRun(await run(options.binary(), args, null, timeoutMs));
    },
  };
}
