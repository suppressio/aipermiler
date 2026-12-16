// synthetic.js - the synthetic data of the annotated USAGE images (#435). It never
// reads the user's store or accounts: it starts from the core's own contract fixtures
// (gocore/contract/v1/service/, synthetic, each checked byte for byte against the
// service's answer by a Go test), mapped by the app's real code
// (dist/main/serviceSnapshot.js), and adds what they leave out: more accounts and
// Claude Code's local insights. The Claude account, the one shown, is over pace
// (snapshot-overpace.json): only then does the widget show the estimated autonomy.
'use strict';

const fs = require('node:fs');
const path = require('node:path');

const ROOT = path.join(__dirname, '..', '..');
const FIXTURES = path.join(ROOT, 'gocore', 'contract', 'v1', 'service');
const readFixture = (name) => JSON.parse(fs.readFileSync(path.join(FIXTURES, `${name}.json`), 'utf8'));
// The fixture's own moment: the days to each reset count from it.
const NOW = new Date('2026-11-04T14:55:00Z');

function localInsights() {
  return {
    computedAt: NOW.toISOString(),
    windowDays: 8,
    sessionsAnalyzed: 23,
    totalOutputTokens: 412000,
    highContextOutputTokens: 131840,
    longSessionOutputTokens: 70040,
    highContextSharePercent: 32,
    longSessionSharePercent: 17,
    topTools: [
      { name: 'Edit', sharePercent: 41 },
      { name: 'Bash', sharePercent: 27 },
      { name: 'Read', sharePercent: 19 },
    ],
    daily: [],
    firstSessionStartByDay: {},
  };
}

/**
 * The fixture for one provider: its windows renamed to the provider's real window ids
 * (so the widget shows their real names), the ones left out dropped from both the usage
 * and the pacing, and the critical window kept.
 */
function providerDoc(doc, ids, critical) {
  const copy = structuredClone(doc);
  const keep = copy.usage.quotaWindows.map((w, i) => (w.id in ids ? i : -1)).filter((i) => i >= 0);
  copy.usage.quotaWindows = keep.map((i) => ({ ...copy.usage.quotaWindows[i], id: ids[copy.usage.quotaWindows[i].id] }));
  copy.pacing.windows = keep.map((i) => ({ ...copy.pacing.windows[i], id: ids[copy.pacing.windows[i].id] }));
  copy.pacing.critical = copy.usage.quotaWindows.findIndex((w) => w.id === critical);
  return copy;
}

/** The UsageSnapshot the widget renders: three accounts, Claude's with local insights. */
function usageSnapshot() {
  const { parseServiceSnapshot, accountFromSnapshot } = require(path.join(ROOT, 'dist', 'main', 'serviceSnapshot.js'));
  const calm = readFixture('snapshot');
  const overpace = readFixture('snapshot-overpace');
  // A token yield on the Claude weekly window, as the service gives it with local insights.
  const weekly = overpace.pacing.windows.find((w) => w.id === 'weekly');
  if (!weekly) throw new Error('the over-pace fixture has no weekly window');
  weekly.tokenYield = { tokensPerPercent: 10300, trendPercent: 8, daysCompared: 6 };
  const account = (doc, identity, ids, critical) => {
    const read = parseServiceSnapshot(200, JSON.stringify(providerDoc(doc, ids, critical)), 'fake');
    return accountFromSnapshot(identity, read, undefined, NOW);
  };
  const claude = account(overpace, { accountId: 'a1', provider: 'claude', label: 'Claude Max' },
    { 'five-hour': 'five_hour', weekly: 'seven_day', premium: 'extra_usage' }, 'seven_day');
  claude.localInsights = localInsights();
  const codex = account(calm, { accountId: 'a2', provider: 'codex', label: 'Codex Plus' },
    { 'five-hour': 'codex-5h', weekly: 'codex-7d' }, 'codex-7d');
  const copilot = account(calm, { accountId: 'a3', provider: 'copilot', label: 'Copilot' },
    { premium: 'premium_interactions' }, 'premium_interactions');
  return { generatedAt: NOW.toISOString(), accounts: [claude, codex, copilot] };
}

/** The app settings the widget reads, in language: the defaults, animations off. */
function settings(language) {
  const { DEFAULTS } = require(path.join(ROOT, 'dist', 'store', 'defaults.js'));
  const s = structuredClone(DEFAULTS);
  s.ui.language = language;
  s.ui.animations = false;
  s.ui.compact = false;
  return s;
}

module.exports = { usageSnapshot, settings, NOW };
