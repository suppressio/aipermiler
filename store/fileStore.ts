// store/fileStore.ts — Electron's own settings file (HYP#463): plain JSON, owner-only,
// written atomically. Replaces electron-store, whose encryption used a key committed in
// this repository and held no secret any more.
//
// Every read and write starts from the file, as electron-store did: the app has no
// single-instance lock, and two instances must see and keep each other's writes. Plain
// JSON makes that cheap (electron-store ran PBKDF2 on every get). Memory holds the last
// good contents, used only when the file cannot be read after opening; the next write
// then replaces it.
//
// Pure module (no electron import): store/index.ts gives it the path in userData.
// A file electron-store 8 wrote (encrypted) is read once at opening and rewritten as
// plain JSON; one that cannot be read is renamed `<file>.unreadable-<time>` and the app
// starts from the defaults, never a crash.

import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';

/** Keys one level down, `'ui.bounds'`: the dotted form main.ts uses to set one field. */
type DottedKey<T> = {
  [K in keyof T & string]: T[K] extends readonly unknown[] ? never : T[K] extends object ? `${K}.${keyof T[K] & string}` : never;
}[keyof T & string];
type DottedValue<T, P> = P extends `${infer K}.${infer S}`
  ? K extends keyof T ? S extends keyof T[K] ? T[K][S] : never : never
  : never;

export interface FileStore<T extends object> {
  readonly path: string;
  /** A copy: changing it changes nothing until it is set. */
  get<K extends keyof T>(key: K): T[K];
  set<K extends keyof T>(key: K, value: T[K]): void;
  set<P extends DottedKey<T>>(key: P, value: DottedValue<T, P>): void;
  /** The whole settings, a copy; assigning it rewrites the file. */
  store: T;
}

export interface OpenOptions<T> {
  file: string;
  /** The key electron-store 8 encrypted the file with, for the one-time read. */
  legacyKey: string;
  /** Brings whatever the file holds (undefined when there is none) to the settings shape. */
  normalize: (raw: unknown) => T;
  warn: (message: string) => void;
}

const OWNER_ONLY = 0o600;

export function openFileStore<T extends object>(options: OpenOptions<T>): FileStore<T> {
  const { file } = options;
  const read = readFile(options);
  let data = options.normalize(read.raw);
  if (!read.plain || JSON.stringify(data) !== JSON.stringify(read.raw)) writeFile(file, data);

  // What the file holds now, normalized; the last good contents when it cannot be read.
  // A fresh object every time: callers may change it.
  const current = (): T => {
    try {
      data = options.normalize(JSON.parse(fs.readFileSync(file, 'utf8')));
    } catch { /* keep the last good contents */ }
    return structuredClone(data);
  };

  return {
    path: file,
    get: (key) => current()[key],
    set(key: string, value: unknown) {
      const next = current() as Record<string, unknown>;
      const dot = key.indexOf('.');
      if (dot < 0) {
        next[key] = structuredClone(value);
      } else {
        const head = key.slice(0, dot);
        next[head] = { ...(next[head] as Record<string, unknown>), [key.slice(dot + 1)]: structuredClone(value) };
      }
      writeFile(file, next);
      data = next as T;
    },
    get store() {
      return current();
    },
    set store(value: T) {
      const next = structuredClone(value);
      writeFile(file, next);
      data = next;
    },
  };
}

/** `plain`: the file is already plain JSON (or missing), so it is rewritten only if normalization changed it. */
function readFile(options: OpenOptions<unknown>): { raw: unknown; plain: boolean } {
  let bytes: Buffer;
  try {
    bytes = fs.readFileSync(options.file);
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return { raw: undefined, plain: false };
    throw error;
  }
  // JSON first: a plain file can have ':' at byte 16 too ('{\n\t"diagnostics":').
  try {
    return { raw: JSON.parse(bytes.toString('utf8')) as unknown, plain: true };
  } catch { /* not plain JSON: maybe the encrypted file of electron-store 8 */ }
  const legacy = decryptElectronStore8(bytes, options.legacyKey);
  if (legacy !== undefined) return { raw: legacy, plain: false };
  const aside = `${options.file}.unreadable-${new Date().toISOString().replace(/[:.]/g, '-')}`;
  fs.renameSync(options.file, aside);
  // The file name only: the warning can reach the diagnostic report, which carries no paths.
  options.warn(`[store] the settings file could not be read; kept aside as ${path.basename(aside)}, starting from the defaults`);
  return { raw: undefined, plain: false };
}

/**
 * The file electron-store 8 (conf 10) wrote with an encryptionKey: 16-byte IV, ':',
 * AES-256-CBC, key PBKDF2-SHA512 salted with iv.toString(). The result counts only if
 * it parses as JSON: a wrong key can still pass the padding check. undefined when it
 * is not such a file. scripts/migrate-core-store reads the same format on its own.
 */
export function decryptElectronStore8(bytes: Buffer, key: string): unknown {
  if (bytes.length <= 17 || bytes[16] !== 0x3a) return undefined;
  const iv = bytes.subarray(0, 16);
  try {
    const password = crypto.pbkdf2Sync(key, iv.toString(), 10000, 32, 'sha512');
    const decipher = crypto.createDecipheriv('aes-256-cbc', password, iv);
    return JSON.parse(Buffer.concat([decipher.update(bytes.subarray(17)), decipher.final()]).toString('utf8')) as unknown;
  } catch {
    return undefined;
  }
}

// A temporary file in the same folder, owner-only, flushed to disk, then renamed over the
// old one: a crash or a power cut mid-write leaves the old file whole. The temporary name
// carries the pid, so two instances never share it. Windows can refuse the rename for a
// moment while another process (an antivirus, the indexer) holds the file: a few short
// retries. Whatever fails, no temporary file is left behind.
function writeFile(file: string, value: unknown): void {
  const temp = `${file}.tmp-${String(process.pid)}`;
  try {
    const fd = fs.openSync(temp, 'w', OWNER_ONLY);
    try {
      fs.writeFileSync(fd, `${JSON.stringify(value, null, '\t')}\n`);
      fs.fsyncSync(fd);
    } finally {
      fs.closeSync(fd);
    }
    fs.chmodSync(temp, OWNER_ONLY);
    renameWithRetries(temp, file);
  } catch (error) {
    fs.rmSync(temp, { force: true });
    throw error;
  }
}

function renameWithRetries(from: string, to: string): void {
  for (let attempt = 0; ; attempt++) {
    try {
      fs.renameSync(from, to);
      return;
    } catch (error) {
      const code = (error as NodeJS.ErrnoException).code;
      if (attempt >= 5 || (code !== 'EPERM' && code !== 'EACCES' && code !== 'EBUSY')) throw error;
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 20);
    }
  }
}
