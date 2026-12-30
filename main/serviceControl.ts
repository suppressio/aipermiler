// main/serviceControl.ts — the core's per-user service commands (`aipermiler-core service
// status|install|start|stop|uninstall|autostart`, #371) as Settings → Service runs them
// (#372). Always the bundled core binary (never a PATH lookup), with execFile like every
// other core call. Electron never registers anything itself: the per-OS logic is the core's.

import { CoreOutputError, execFileRunner, parseDocument, type CoreRun, type CoreRunner } from './coreClient';
import type { ServiceAction, ServiceControlState } from '../types/ipc';

// install may first stop a core started outside the manager (up to 15 s), then waits
// up to 15 s for the API; stop and uninstall wait up to 15 s for the stop. The client
// timeouts sit above those, so the core always answers before it is killed.
const CORE_WAIT = '15s';
const ACTION_TIMEOUT_MS = 45_000;
const STATUS_TIMEOUT_MS = 20_000;
const QUIT_STOP_TIMEOUT_MS = 20_000;

/** A service command that ran and said no: the core's own reason. */
export class ServiceActionError extends Error {
  constructor(readonly code: 'timeout' | 'not_installed' | 'failed', message: string) {
    super(message);
    this.name = 'ServiceActionError';
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

// Exit 1 is a manager command that failed (systemctl, launchctl, reg) or the config
// folder: the error document's message says which. Exit 2 is a bug in our arguments.
function failure(run: CoreRun, doc: Record<string, unknown>): Error {
  const message = isRecord(doc.error) && typeof doc.error.message === 'string' ? doc.error.message : null;
  if (run.exitCode === 1 && message !== null) return new ServiceActionError('failed', message);
  if (run.exitCode === 2) return new CoreOutputError(`Core rejected the arguments${message === null ? '' : `: ${message}`}`);
  return new CoreOutputError(`Core exited with code ${String(run.exitCode)} without a matching document`);
}

/** `service status --json`: exit 0 running, 4 not running, the same document. */
export function parseServiceStatusRun(run: CoreRun): ServiceControlState {
  const doc = parseDocument(run.stdout);
  if ((run.exitCode !== 0 && run.exitCode !== 4) || 'error' in doc) throw failure(run, doc);
  const flags = ['installed', 'packaged', 'autostart', 'running', 'answering'] as const;
  if (typeof doc.manager !== 'string' || flags.some((f) => typeof doc[f] !== 'boolean') || (doc.version !== null && typeof doc.version !== 'string')) {
    throw new CoreOutputError('Core service status document: a field is missing or has the wrong type');
  }
  if ((run.exitCode === 0) !== (doc.running === true)) {
    throw new CoreOutputError('Core service status document: running does not match the exit code');
  }
  return {
    manager: doc.manager,
    installed: doc.installed === true,
    packaged: doc.packaged === true,
    autostart: doc.autostart === true,
    running: doc.running === true,
    answering: doc.answering === true,
    version: typeof doc.version === 'string' ? doc.version : null,
  };
}

export function serviceActionArgs(action: ServiceAction): string[] {
  switch (action) {
    case 'install':
    case 'start':
      return ['service', action, '--json', '--timeout', CORE_WAIT];
    case 'stop':
    case 'uninstall':
      return ['service', action, '--json'];
    case 'autostartOn':
      return ['service', 'autostart', 'on', '--json'];
    case 'autostartOff':
      return ['service', 'autostart', 'off', '--json'];
  }
}

/**
 * `{schemaVersion, status}` with exit 0; stop of a core that is not running (exit 4) is
 * a success too. Exit 5 (no answer or no stop in time) and 6 (nothing registered) are
 * ServiceActionError, so Settings can say it in plain words.
 */
export function parseServiceActionRun(run: CoreRun, action: ServiceAction): void {
  const doc = parseDocument(run.stdout);
  const ok = run.exitCode === 0 || (run.exitCode === 4 && action === 'stop');
  if (ok && typeof doc.status === 'string') return;
  if (run.exitCode === 5) throw new ServiceActionError('timeout', 'The service did not answer in time');
  if (run.exitCode === 6) throw new ServiceActionError('not_installed', 'The service is not installed');
  throw failure(run, doc);
}

export interface ServiceControlClient {
  status(): Promise<ServiceControlState>;
  // timeoutMs: the client's limit, for a caller that cannot wait the default.
  act(action: ServiceAction, timeoutMs?: number): Promise<void>;
}

export interface ServiceControlOptions {
  // Resolved on every call, as for the other core commands.
  binary: () => string;
  run?: CoreRunner;
}

export function createServiceControl(options: ServiceControlOptions): ServiceControlClient {
  const run = options.run ?? execFileRunner;
  return {
    async status() {
      return parseServiceStatusRun(await run(options.binary(), ['service', 'status', '--json'], null, STATUS_TIMEOUT_MS));
    },
    async act(action, timeoutMs = ACTION_TIMEOUT_MS) {
      parseServiceActionRun(await run(options.binary(), serviceActionArgs(action), null, timeoutMs), action);
    },
  };
}

/**
 * An AppImage runs from a temporary mount that goes away when the app quits: a core it
 * started detached would then crash (SIGBUS, seen on Linux) the moment it needs a page
 * of its binary. So a core this app started from an AppImage is stopped, with the
 * planned stop, before the app quits. Outside an AppImage the core is the user's
 * service and outlives the app.
 */
export function createQuitStopper(control: ServiceControlClient, isAppImage: () => boolean): {
  noteAction(action: ServiceAction, ok: boolean): void;
  pending(): boolean;
  stopIfStarted(): Promise<void>;
} {
  let started = false;
  let stopping: Promise<void> | null = null;
  return {
    // Every start counts, even one that failed or timed out: the core may be up anyway.
    noteAction(action, ok) {
      if (!isAppImage()) return;
      if (action === 'start') started = true;
      if (action === 'stop' && ok) started = false;
    },
    pending: () => started || stopping !== null,
    // One stop, shared by a second quit that arrives while it runs; capped so quitting
    // never waits the full action timeout (the core's own stop bound is 15 s).
    stopIfStarted() {
      if (stopping) return stopping;
      if (!started) return Promise.resolve();
      started = false;
      stopping = control.act('stop', QUIT_STOP_TIMEOUT_MS).finally(() => { stopping = null; });
      return stopping;
    },
  };
}

/**
 * AppImage auto-start (#490): at launch, when running as an AppImage, probe the
 * service and start the bundled core if it is down. The AppImage cannot install
 * the persistent service (temporary mount), so without this the user would press
 * Settings → Start at every launch. Outside an AppImage this does nothing.
 *
 * `service start` of an already-running service is a success (the Go CLI returns
 * once the API answers), so the probe-then-start race with a second instance is
 * harmless: both treat "already running" as success.
 *
 * Returns true when a start was attempted (for the quit stopper to track), false
 * when the service was already running or this is not an AppImage. Errors are
 * returned, not thrown, so the caller logs and continues.
 */
export async function appImageAutoStart(
  control: ServiceControlClient,
  isAppImage: boolean,
  quitStopper: { noteAction(action: ServiceAction, ok: boolean): void },
): Promise<{ started: boolean; error: Error | null }> {
  if (!isAppImage) return { started: false, error: null };
  try {
    const state = await control.status();
    if (state.running) return { started: false, error: null };
    await control.act('start');
    quitStopper.noteAction('start', true);
    return { started: true, error: null };
  } catch (err) {
    return { started: false, error: err instanceof Error ? err : new Error(String(err)) };
  }
}
