// store/index.ts — Electron's own settings (UI, notification bookkeeping, caches, the
// mirror of the service's accounts): aipermiler-config.json in userData, a plain
// owner-only JSON file (store/fileStore.ts, HYP#463). It holds no secret: the Copilot
// token and the old claude.ai/chatgpt.com sessions moved to the OS keyring or were
// deleted (main.ts purgeStored*). Accounts, history and the core settings are the
// service's (store.json).
//
// Until HYP#463 electron-store wrote this file encrypted with the development key below;
// it is kept only to read such a file once, then the file is rewritten as plain JSON.
// scripts/migrate-core-store (#311) reads both forms.
//
// Normalization at opening (store/normalize.ts): brings the file back to the AppSettings
// shape — missing fields, wrong types, legacy `{ claude, copilot }` account schema →
// `AccountConfig[]` (issue #4). From here on the AppSettings types tell the truth and no
// read needs a fallback. The file is rewritten only when something really changed.

import path from 'node:path';
import { app } from 'electron';
import type { AppSettings } from '../types/index';
import { openFileStore, type FileStore } from './fileStore';
import { normalizeSettings } from './normalize';
import { DEFAULTS } from './defaults';

export { DEFAULTS };
export type SettingsStore = FileStore<AppSettings>;

// Warnings from opening the file. This module runs before main.ts captures the console
// for the diagnostic report, so main.ts logs them once it does.
export const openingWarnings: string[] = [];

const store: SettingsStore = openFileStore<AppSettings>({
  file: path.join(app.getPath('userData'), 'aipermiler-config.json'),
  legacyKey: 'dev-only-placeholder-change-before-release',
  normalize: (raw) => normalizeSettings(raw, DEFAULTS),
  warn: (message) => { openingWarnings.push(message); },
});

export default store;
