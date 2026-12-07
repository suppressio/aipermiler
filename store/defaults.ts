// store/defaults.ts — default values of AppSettings (schema in docs/ARCHITECTURE.md §1).
// Pure module (no electron/electron-store import): usable from tests too.

import type { AppSettings, WorkSchedule } from '../types/index';

// Work schedule that fills the missing fields of a saved one (each account has its own
// since 0.4.6 — it used to be one global setting, migrated by store/normalize.ts).
export const DEFAULT_WORK_SCHEDULE: WorkSchedule = {
  // True for a saved schedule without the field: stores written before the toggle existed
  // paced on the working days below, and keep doing so.
  enabled: true,
  days: {
    mon: 'full',
    tue: 'full',
    wed: 'full',
    thu: 'full',
    fri: 'full',
    sat: 'off',
    sun: 'off',
  },
  // Hours of a full working day: today's elapsed part = time since the first activity
  // of the day over these hours (budget.todayElapsedUnits). A single number, not a
  // start/end range (user feedback): the start of the day is inferred from the data.
  hoursPerDay: 8,
};

// Work schedule a new account starts from (#440): disabled, so pacing runs on calendar
// days until the user turns it on; the Mon–Fri days and hours are ready for that.
export const NEW_ACCOUNT_WORK_SCHEDULE: WorkSchedule = { ...DEFAULT_WORK_SCHEDULE, enabled: false };

export const DEFAULTS: AppSettings = {
  // Account registry (issue #4): starts empty, accounts are added from the table in
  // Settings. A legacy `{ claude, copilot }` store is converted by migrateAccounts() —
  // see store/migrate.ts.
  accounts: [],

  ui: {
    language: 'auto',
    windowStyle: 'filled',
    alwaysOnTop: false,
    // Compact view of the widget (percentage + instant gauge only).
    compact: false,
    animations: true,
    accentColor: '#2563eb',
    // x/y missing until the user moves the window (see main/windows.ts).
    bounds: { width: 360, height: 480 },
    chartRange: 'week',
    refreshIntervalMinutes: 30,
    notifications: 'all',
    trayBadge: { view: { mode: 'auto' }, critical: true },
  },

  history: {
    dailyUsage: [],
    retentionDays: 90,
    recentSamples: [],
  },

  advisorCache: { generatedAt: null, adviceText: null },

  meta: { notifiedToday: {}, paceNotices: {} },

  diagnostics: {
    // When an endpoint changes format, opens a pre-filled GitHub issue draft (structure
    // only, never real values) instead of failing silently — see services/_shape.ts and
    // diagnostics/githubIssue.ts. On by default: it publishes nothing on its own, it
    // always needs a manual confirmation in the browser.
    autoReportFormatDrift: true,
    reportedSignatures: {},
  },

  localInsightsCache: { claudeCode: null, countedByCore: false },

  updates: {
    // New-version check at startup and every 24h (issue #5, services/updates.ts): only
    // reads the GitHub Releases list, no automatic download.
    autoCheck: true,
    lastCheckedAt: null,
    lastError: null,
    available: null,
    notifiedVersion: null,
  },
};
