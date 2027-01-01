// types/index.ts — types shared by the main process (Node) and the renderer (browser).
// Type declarations only: no runtime code, so it is safe to import (with
// `import type`) from both contexts without any real coupling. The renderer build
// (tsconfig.renderer.json) compiles this file too, so it must stay runtime-free: its
// emitted ES module would overwrite the CommonJS one of the main build.
// IPC channels and the preload bridge live in ./ipc.ts.

// Id of an account INSTANCE (e.g. 'claude', 'copilot' for accounts migrated from
// the two-slot schema, a generated id for those added later) — no longer the provider
// name: with N accounts (issue #4) two Claude accounts have different ids.
export type AccountId = string;
export type ProviderId = 'claude' | 'copilot' | 'codex' | 'glm' | 'mistral';
export type AccountScope = 'personal' | 'organization';
export type DayStatus = 'full' | 'half' | 'off';
export type WindowStyle = 'filled' | 'filled-dark' | 'transparent-digital';
export type ChartRange = 'week' | 'month';

/** Level of the pace notifications (docs/PACING.md §3.17, HYP#68), a core setting. */
export type NotificationLevel = 'off' | 'excess' | 'all';

/**
 * The quota runs out before the reset at the current pace (D-3.31): the step
 * (0 from a projection of 115, 1 from 125, …) and when it runs out (D-3.32): the
 * local day of a day-based window, the instant of a rolling-hours one.
 */
export interface PaceOveruse {
  step: number;
  projection: number;
  runsOutDay: string | null;
  runsOutAt: string | null;
}

/** What was notified for one window and period (main/paceNotices.ts). */
export interface PaceNoticeEntry {
  step?: number;
  day?: string;
  underuse?: boolean;
  almostOut?: boolean;
}

/** A good part of the quota would go unused (D-3.33): percentages of the quota. */
export interface PaceUnderuse {
  unused: number;
  left: number;
}
// 'auto' follows the system language (Italian for it-*, English otherwise).
export type LanguageSetting = 'auto' | 'en' | 'it';

export interface RenewalRule {
  type: 'dayOfMonth' | 'rrule';
  day?: number;
  rrule?: string;
}

export interface WorkScheduleDays {
  mon: DayStatus;
  tue: DayStatus;
  wed: DayStatus;
  thu: DayStatus;
  fri: DayStatus;
  sat: DayStatus;
  sun: DayStatus;
}

export interface WorkSchedule {
  // When false, pacing ignores `days` and treats every calendar day as a full
  // working day (see pacing/quotaperiod Schedule.DayUnit) — meant for a personal account, where limiting
  // to specific days/hours of the week makes no sense, unlike a company account (user
  // feedback).
  enabled: boolean;
  days: WorkScheduleDays;
  // Hours of a full working day: today's elapsed part is the span worked today, from
  // the day's samples, over these hours (pacing/pace.TodayActivity),
  // and the sustainable %/h is spread over remaining working hours.
  hoursPerDay: number;
}

/** A single quota window (see docs/ARCHITECTURE.md §0). */
export interface QuotaWindow {
  id: string;
  label: string;
  periodType: 'rolling-hours' | 'rolling-days' | 'billing-cycle';
  // Hours (rolling-hours), days (rolling-days) or months (billing-cycle); null when
  // unknown — such a window gets no pacing (see budget.hasPacing).
  periodLength: number | null;
  unit: 'percentage' | 'count';
  used: number;
  total: number | null;
  resetsAt: Date | string | null;
}

/** Where an offer comes from: the provider's read or the user's manual entry (#545). */
export type OfferSource = 'provider' | 'manual';

/**
 * A quota multiplier in force over some windows for a time span (#358, #545):
 * with factor 2 the same work moves the percentage half as fast. `startsAt` is
 * inclusive, `endsAt` exclusive; `upTo` marks a provider's "up to N" (counts as N).
 */
export interface Offer {
  label: string;
  factor: number;
  upTo: boolean;
  windows: string[];
  startsAt: Date | string | null;
  endsAt: Date | string | null;
  source: OfferSource;
}

/** Raw usage of an account: contract v1 of the Go core (docs/CORE-CLI.md, main/coreClient.ts). */
export interface RawAccountUsage {
  planTier: string | null;
  subscriptionRenewsAt: Date | string | null;
  quotaWindows: QuotaWindow[];
  // The provider's offers of the read; absent (not []) when there are none (#545).
  offers?: Offer[];
}

export interface DailyUsagePoint {
  date: string;
  accountId: AccountId;
  windowId: string;
  used: number;
  // Consumption at the start of the day (see pacing/history.Record). Missing on
  // points recorded before it existed.
  dayStartUsed?: number;
  meta?: Record<string, unknown>;
}

/** Today's budget vs today's consumption, quota percentage points (pacing/outlook.TodayBudget). */
export interface TodayBudget {
  budget: number;
  usedToday: number;
}

/**
 * The remaining quota spread over the working units from today on (perUnit, % per
 * full working day) next to the even share of the whole period (idealPerUnit) — see
 * pacing/outlook.Redistribute.
 */
export interface Redistribution {
  perUnit: number;
  idealPerUnit: number;
  unitsLeft: number;
}

/**
 * Raw sample with a precise timestamp (not a calendar date), used only by the
 * instant consumption gauge (see pacing/pace.InstantPace). Unlike DailyUsagePoint,
 * every successful refresh appends a point here, while DailyUsagePoint keeps one value
 * per day (overwritten on every refresh).
 */
export interface RecentUsageSample {
  timestamp: string;
  accountId: AccountId;
  windowId: string;
  used: number;
}

/**
 * Star rating over a moving window of days. Since HYP#67 (D-3.22, the core's snapshot)
 * it is the consistency: `avgRatio` carries the mean daily distance from the share
 * (0 on the ideal every day, 1 at most), not budget.ts's ideal/actual ratio any more.
 */
export interface EfficiencyRating {
  stars: number;
  avgRatio: number;
}

/** Consumption of one day vs the ideal share — see pacing/advice.Deltas. */
export interface DailyDelta {
  date: string;
  delta: number | null;
  idealShare: number | null;
}

/**
 * One slot of the daily chart — see pacing/advice.Chart:
 * - `delta`: that day's consumption (null: no data, reset in between, or a day to come);
 * - `fullShare`: the even share of a full working day (100 / working units of the
 *   period), null without pacing or outside the current period; `dayUnit` (1/0.5/0) says how much of it is a working
 *   share that day — the thin bar, coloured for the working part, grey for the rest;
 * - `budget`: the moving budget (dashed line) — for a past day what was available that
 *   morning, for today today's budget, for a day to come the remaining quota
 *   redistributed; null when unknown (other period, no pacing);
 * - `upcoming`: a day after today;
 * - `overBudget`: the day used more than its limit — the moving budget, or the even
 *   share of the day where that is unknown (bar colour, streak under budget).
 */
export interface ChartDay {
  date: string;
  delta: number | null;
  fullShare: number | null;
  dayUnit: number;
  budget: number | null;
  upcoming: boolean;
  overBudget: boolean;
}

/** Daily consumption statistics — see pacing/advice.Summarize. */
export interface DeltaStats {
  peak: number | null;
  avg: number | null;
  streakUnderBudget: number | null;
}

/** Short verdict of a window — see pacing/outlook.Judge. */
export interface WindowVerdict {
  kind: 'exhausted' | 'at-risk' | 'behind' | 'on-track' | 'ahead' | 'no-pacing';
  autonomyWorkingDays?: number;
  projectedUsage?: number;
  // From the redistribution (pacing/outlook.Judge), when the verdict rests on it.
  perUnit?: number;
  idealPerUnit?: number;
  // At risk because the current pace (% per working day) is well above `perUnit`.
  pacePerUnit?: number;
  // Rolling-hours windows: hours of autonomy at the instant pace (pacing/outlook.HourlyOutlook).
  autonomyHours?: number;
}

/**
 * A window of a few hours (rolling-hours) read in hours, not working days — see
 * pacing/outlook.HourlyOutlook.
 */
export interface HourlyOutlook {
  hoursLeft: number;
  projectedAtReset: number;
  // Hours to 100% at the instant pace; null when nothing is being consumed.
  autonomyHours: number | null;
}

/**
 * Daily tip as data (see pacing/advice.TipCandidates): a message key plus the
 * numbers it states; the renderer renders it in the active language.
 */
export interface DailyTip {
  // 'unused' replaced 'rating' (HYP#67): the tip under the ideal rests on the projection.
  key: 'none' | 'autonomy' | 'unused' | 'nearReset' | 'nearResetToday' | 'cause';
  params: Record<string, number>;
}

/**
 * Metrics computed for ONE quota window (mapped from the core's snapshot by main/serviceSnapshot.ts).
 * An account can have several active windows at the same time (e.g. Claude: standard
 * limit + one-off extra credit) — the widget lists them separately instead of
 * flattening them to a single "critical window".
 */
export interface QuotaWindowSnapshot {
  window: QuotaWindow;
  // The offer in force now for this window, from the service's pacing snapshot
  // (`pacing.windows[].offer`, #548); null when none is, and always null without
  // a service (the raw CLI read has no pacing). The widget shows its mark.
  offer: Offer | null;
  dailyHistory: DailyUsagePoint[];
  // Daily consumption vs budget (widget chart, pacing/advice.Chart) and related statistics.
  chart: ChartDay[];
  deltaStats: DeltaStats;
  verdict: WindowVerdict;
  efficiencyIndex: number | null;
  // The actual period-average pace as a share of the ideal (π, D-3.30, the core's
  // snapshot): 100 on the ideal, over 100 faster. Shown in place of the efficiency
  // index since HYP#67.
  pacePercent: number | null;
  projectedUsage: number | null;
  daysUntilReset: number | null;
  workingDaysUntilReset: number | null;
  estimatedAutonomyWorkingDays: number | null;
  // Today's budget and consumption (pacing/outlook.TodayBudget), null without pacing.
  todayBudget: TodayBudget | null;
  // Today's consumption well above today's budget (PACE_ALERT_RATIO, from the core's
  // snapshot): the pace notification.
  paceAlert: boolean;
  // The pace notifications (docs/PACING.md §3.17, HYP#68), from the core's snapshot.
  overuse: PaceOveruse | null;
  underuse: PaceUnderuse | null;
  // 98 ≤ used < 100 (D-3.34): the last warning before the quota ends.
  almostOut: boolean;
  // The remaining quota per working day vs the even share (pacing/outlook.Redistribute),
  // null without pacing or on rolling-hours windows. Drives the verdict.
  redistribution: Redistribution | null;
  // Rolling-hours windows only (null otherwise): the reading in hours that replaces the
  // working-day metrics there (pacing/outlook.HourlyOutlook).
  hourly: HourlyOutlook | null;
  // Fewer than 2 working units elapsed in the period: projection and autonomy rest on
  // too little data and are shown as a preliminary estimate.
  preliminary: boolean;
  // Instant consumption (%/h, from recent samples) and sustainable hourly pace to
  // reach exactly 100% at the reset — see pacing/pace.InstantPace /
  // pacing/pace.Ceiling.
  instantRate: number | null;
  // The gauge's reference: the target T of D-3.13 from the core (never above the
  // ceiling, never rising because the reset is near, #72).
  sustainableRate: number | null;
  // The ceiling C of D-3.12: the fastest pace that does not exhaust the quota before the
  // reset. A limit, not a target: the gauge label shows it apart when it is above T (#72).
  ceiling: number | null;
  // Where the used quota would be now at the even share (x*, D-3.29, the core's
  // snapshot): the ideal of the main value's colour and the marker on its bar (#65).
  // null without a known period or with the reset passed.
  idealUsed: number | null;
  // The instant trend (D-3.28, the core's snapshot): the gauge arrows (#304). null when
  // it cannot be measured, also while the last read failed.
  trend: 'accelerating' | 'slowing-down' | 'steady' | null;
  // Star efficiency rating over the last days (see pacing/advice.Rate).
  efficiencyRating: EfficiencyRating | null;
  // "Tip of the day": derived from real facts about this window's data, never a
  // generic sentence — see pacing/advice.TipCandidates.
  dailyTip: DailyTip;
  // Only for the Claude account with local insights enabled (null otherwise) — see pacing/insights.TokenYield.
  tokenYield: TokenYield | null;
}

/** Usage share (by token volume) of a single tool/MCP server — counted by the Go core (gocore/internal/insights). */
export interface ToolUsageShare {
  name: string;
  sharePercent: number;
}

/**
 * Behavioural insights computed from LOCAL Claude Code sessions (CLI/VS Code
 * extension, same source — see docs/RESEARCH.md §5), not from the claude.ai account.
 * Claude only: Copilot has no equivalent local source. Cross-window (not tied to a
 * specific QuotaWindow): lives on AccountSnapshot, not on QuotaWindowSnapshot. Shares
 * are weighted by token volume (output_tokens), not by turn count — consistent with
 * the "% of your usage" of the VS Code panel that inspired it. Never computed from real
 * message content, only from structural fields (usage, tool names) — counted by the Go
 * core (`aipermiler-core insights claude`, gocore/internal/insights, #298).
 */
export interface ClaudeLocalInsights {
  computedAt: string;
  windowDays: number;
  sessionsAnalyzed: number;
  totalOutputTokens: number;
  highContextOutputTokens: number;
  longSessionOutputTokens: number;
  highContextSharePercent: number | null;
  longSessionSharePercent: number | null;
  topTools: ToolUsageShare[];
  // Output tokens per local day of each response (subagents included, #298).
  daily: LocalDailyTokens[];
  // Earliest main-session start (ISO) per local day — start of the working day.
  firstSessionStartByDay: Record<string, string>;
}

export interface LocalDailyTokens {
  date: string;
  outputTokens: number;
  highContextOutputTokens: number;
}

/** "Yield": output tokens per 1% of quota used — see pacing/insights.TokenYield. */
export interface TokenYield {
  tokensPerPercent: number;
  // % change of the yield between the second and the first half of the compared days (null when not computable).
  trendPercent: number | null;
  daysCompared: number;
}

/** Observed link between high-consumption days and large context — see pacing/insights.ConsumptionCause. */
export interface ConsumptionCause {
  highDaysHighContextPercent: number;
  lowDaysHighContextPercent: number;
  daysCompared: number;
}

/** Enriched snapshot sent to the renderer via IPC (see main.ts). */
export interface AccountSnapshot extends RawAccountUsage {
  accountId: AccountId;
  provider: ProviderId;
  label: string;
  windows: QuotaWindowSnapshot[];
  // Present only on the Claude account with `localInsights: true` in Settings (at most
  // one) — see main.ts/computeLocalInsightsIfNeeded.
  localInsights?: ClaudeLocalInsights | null;
  // Fields derived from the most critical window (budget.pickCriticalWindow), kept for
  // compatibility (default widget view) — see also
  // QuotaWindowSnapshot in `windows` for the account's other windows.
  criticalWindow: QuotaWindow | null;
  dailyHistory: DailyUsagePoint[];
  efficiencyIndex: number | null;
  projectedUsage: number | null;
  daysUntilReset: number | null;
  workingDaysUntilReset: number | null;
  estimatedAutonomyWorkingDays: number | null;
  lastUpdatedAt?: string;
  stale?: boolean;
  lastError?: string;
  // A state of the account the user has to act on (e.g. "sign in with Codex", #178),
  // shown in place of an error; never set together with lastError.
  notice?: string;
  // The core's service restarted and has not read the account yet (#182): a neutral
  // "refreshing" state, neither an error nor a notice; the last data stays shown.
  refreshing?: boolean;
  // No core service runs (#341, owner decision D1 on #181): the raw values the CLI read,
  // no pacing, and the widget says the service is not running.
  serviceDown?: boolean;
}

/**
 * Why an account's usage was read through the CLI instead of the core's service (#182,
 * main/serviceClient.ts): no service, nobody listening at its port, token refused,
 * another contract version, an account the service does not serve, a read it refused
 * (400), a failing or malformed answer.
 */
export type UsageSourceReason = 'not_running' | 'unreachable' | 'unauthorized' | 'incompatible' | 'unknown_account' | 'rejected' | 'failed' | 'malformed';

/** Where an account's last usage read came from (Settings → Diagnostics, diagnostic report). */
export interface UsageSourceStatus {
  label: string;
  source: 'service' | 'cli';
  // Only for 'cli'.
  reason: UsageSourceReason | null;
}

export interface UsageSnapshot {
  generatedAt: string;
  // One item per enabled and connected account, in the same order as
  // AppSettings.accounts.
  accounts: AccountSnapshot[];
}

/**
 * Part common to every account, independent of the provider (issue #4): the
 * provider-specific part lives in the interfaces extending it, discriminated on
 * `provider`.
 */
export interface AccountConfigBase {
  id: AccountId;
  provider: ProviderId;
  label: string;
  enabled: boolean;
  subscription: { renewalRule: RenewalRule };
  // Per account (it used to be one global setting): e.g. a personal account without
  // constraints next to a company one paced on working days.
  workSchedule: WorkSchedule;
  // The manual quota offers entered by hand in Settings (#358, #548): the service
  // is their only writer (they live in its store.json), Electron mirrors them here.
  offers: Offer[];
}

export interface ClaudeAccountSettings extends AccountConfigBase {
  provider: 'claude';
  // authMethod and session are kept so stores of earlier versions stay valid; since
  // #140 the app no longer signs in to claude.ai and the session is always empty.
  authMethod: 'password' | 'google' | 'sso';
  session: {
    sessionKey: string | null;
    organizationId: string | null;
    capturedAt: string | null;
    expiresAt: string | null;
  };
  // Dedicated Electron partition (`persist:account-<id>`) that held the claude.ai
  // cookies before #140; still cleared on disconnect/removal.
  partition: string;
  // Claude Code sessions of THIS machine attributed to this account (opt-in, at most
  // one Claude account at a time) — counted by the Go core (`aipermiler-core insights claude`).
  localInsights: boolean;
  // Absolute path of the claude binary, or null to let the core find it (PATH,
  // ~/.local/bin, npm, VS Code extension; docs/CORE-CLI.md). Quotas are read by the core
  // through the user's own Claude Code sign-in (#147, #180), never a stored session.
  binaryPath: string | null;
}

export interface CopilotAccountSettings extends AccountConfigBase {
  provider: 'copilot';
  // Chooses which connection panel to show in Settings (PAT vs OAuth) and is updated
  // automatically from the method used for the last successful connection — see
  // renderer/settings.ts (applyAccountDetailState) and main.ts (accounts:connectCopilot*).
  authMethod: 'pat' | 'oauth';
  // Personal plan or company (organization) seat: chooses which endpoints are read
  // (`aipermiler-core usage copilot --scope`, gocore/internal/copilot).
  accountScope: AccountScope;
  // "github.com" or a GitHub Enterprise Cloud tenant with data residency
  // ("<tenant>.ghe.com"), where company seats live — see services/githubHost.ts.
  host: string;
  // Since #179 the token lives in the core's OS keyring (entry copilot/<id>), never in
  // the store: `token` only holds one of an earlier version until main.ts
  // (moveCopilotTokensToKeyring) hands it over; `username` marks a connected account.
  credentials: { token: string | null; username: string | null };
  // Client ID of a GitHub OAuth App registered by the user (not a secret — see
  // renderer/settings.ts): alternative to the PAT, registered on the account's host.
  oauthApp: { clientId: string | null };
  manualQuota: number;
  experimentalWarningAcknowledged: boolean;
}

export interface CodexAccountSettings extends AccountConfigBase {
  provider: 'codex';
  // Electron partition (`persist:account-<id>`) that held the chatgpt.com cookies
  // before #178; cleared once at startup (main.ts purgeStoredCodexSessions).
  partition: string;
  // Absolute path of the codex binary, or null to let the core find it (CLI on PATH,
  // npm global, VS Code extension; docs/CORE-CLI.md). Usage is read through the
  // user's own Codex sign-in by the core (#148), never through a stored session.
  binaryPath: string | null;
}

export type AccountConfig = ClaudeAccountSettings | CopilotAccountSettings | CodexAccountSettings | GlmAccountSettings | MistralAccountSettings;

export interface GlmAccountSettings extends AccountConfigBase {
  provider: 'glm';
  // The plan z.ai answered when the key was checked ("lite"), set at connect and the
  // mark of a connected account (#391): null until connected, an empty string when z.ai
  // named no plan (connected all the same: the key is stored). The API key itself lives
  // in the core's OS keyring (entry glm/<id>, #390), never in the store: it goes to the
  // core's service in the request body of `accounts:connectGlm` and is not read back.
  planLevel: string | null;
}

export interface MistralAccountSettings extends AccountConfigBase {
  provider: 'mistral';
  // The plan name Mistral answered when the key was checked (the subscription's
  // plan_name, e.g. "INDIVIDUAL"), set at connect and the mark of a connected account
  // (#523): null until connected, an empty string when Mistral named no plan (connected
  // all the same: the key is stored). The API key itself lives in the core's OS keyring
  // (entry mistral/<id>), never in the store: it goes to the core's service in the
  // request body of `accounts:connectMistral` and is not read back.
  planTier: string | null;
}

export interface UsageView {
  accountId: AccountId;
  windowId: string;
}

/** A null Manual window exists only until an uncached legacy account preference resolves. */
export type TrayBadgeChoice = { mode: 'off' } | { mode: 'auto' }
  | { mode: 'manual'; accountId: AccountId; windowId: string | null };

export interface TrayBadgeSettings {
  view: TrayBadgeChoice;
  critical: boolean;
}

export interface TrayBadgeEntry {
  view: TrayBadgeChoice;
  checked: boolean;
  enabled: boolean;
  accountLabel?: string;
  provider?: ProviderId;
  window?: QuotaWindow;
}

export interface TrayViewState {
  selection: TrayBadgeSettings;
  shown: UsageView | null;
  entries: TrayBadgeEntry[];
}

export interface UiSettings {
  language: LanguageSetting;
  windowStyle: WindowStyle;
  alwaysOnTop: boolean;
  compact: boolean;
  animations: boolean;
  accentColor: string;
  bounds: { x?: number; y?: number; width: number; height: number };
  chartRange: ChartRange;
  refreshIntervalMinutes: number;
  // The core's notification level (HYP#68), copied like the refresh interval.
  notifications: NotificationLevel;
  trayBadge: TrayBadgeSettings;
}

export interface HistorySettings {
  dailyUsage: DailyUsagePoint[];
  retentionDays: number;
  // Buffer of closely spaced samples (append-only, pruned by age, not by days) used
  // only by the instant consumption gauge — see RecentUsageSample above.
  recentSamples: RecentUsageSample[];
  // Chiave = AccountId.
  lastGood?: Record<AccountId, RawAccountUsage & { accountId: AccountId; lastUpdatedAt: string }>;
}

/**
 * Automatic "format drift" report (see services/_shape.ts, main.ts,
 * diagnostics/githubIssue.ts): when a service no longer recognizes an endpoint
 * format, the app opens a pre-filled GitHub issue draft (never real values, only
 * structure) and deduplicates it by signature so it is not reopened on every refresh;
 * a signature is forgotten 24 hours after its draft (#259).
 */
export interface DiagnosticsSettings {
  autoReportFormatDrift: boolean;
  reportedSignatures: Record<string, string>; // signature -> ISO timestamp of the last draft opened, expired entries dropped on write
}

/** New version available — see services/updates.ts (issue #5). */
export interface UpdateInfo {
  version: string;
  publishedAt: string | null;
  releaseUrl: string;
  // Package for the current OS; when none fits (e.g. Intel Mac), the release page.
  downloadUrl: string;
  assetName: string | null;
}

export interface UpdateSettings {
  autoCheck: boolean;
  lastCheckedAt: string | null;
  lastError: string | null;
  available: UpdateInfo | null;
  // Version already announced with a system notification: not repeated on every check.
  notifiedVersion: string | null;
}

export interface AppSettings {
  // Registry of N accounts (issue #4) — previously two fixed slots `{ claude, copilot }`,
  // converted at startup by store/normalize.ts → store/migrate.ts.
  accounts: AccountConfig[];
  ui: UiSettings;
  history: HistorySettings;
  advisorCache: { generatedAt: string | null; adviceText: string | null };
  meta: {
    notifiedToday: Record<string, boolean>;
    // What the pace notifications already said, per account, window and reset
    // (main/paceNotices.ts, HYP#68).
    paceNotices: Record<string, PaceNoticeEntry>;
    // One-off removal of the claude.ai sessions stored by earlier versions (#140, see
    // main.ts, purgeStoredClaudeSessions).
    claudeSessionsPurged?: boolean;
    // One-off removal of the chatgpt.com cookies stored before Codex moved to the core
    // (#178, main.ts purgeStoredCodexSessions).
    codexSessionsPurged?: boolean;
    // The Settings notice linking the v0.7 migration guide was dismissed (#337).
    upgradeNoticeDismissed?: boolean;
  };
  diagnostics: DiagnosticsSettings;
  updates: UpdateSettings;
  // App-managed cache (not a user setting), same pattern as advisorCache: avoids
  // rescanning all local Claude Code sessions on every 30-minute refresh — see main.ts
  // LOCAL_INSIGHTS_RECOMPUTE_INTERVAL_MS.
  // countedByCore: written from the Go core (#299); false for a cache of the Agent SDK reader, never shown (#301).
  localInsightsCache: { claudeCode: ClaudeLocalInsights | null; countedByCore: boolean };
}
