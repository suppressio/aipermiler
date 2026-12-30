// main/coreRequests.test.ts — the provider flags handed to the core.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { binaryPathChanged, claudeUsageRequest, codexUsageRequest, copilotAccountFlags, copilotUsageRequest, glmAccountFlags, glmUsageRequest, mistralAccountFlags, mistralUsageRequest } from './coreRequests';
import { defaultClaudeAccount, defaultCodexAccount, defaultCopilotAccount, defaultGlmAccount, defaultMistralAccount } from '../store/migrate';

test('Copilot: account and host on every command; scope, and the manual quota only for the personal scope', () => {
  const personal = { ...defaultCopilotAccount('copilot-1'), host: 'acme.ghe.com', manualQuota: 300 };
  assert.deepEqual(copilotAccountFlags(personal), ['--account', 'copilot-1', '--host', 'acme.ghe.com']);
  assert.deepEqual(copilotUsageRequest({ ...personal, accountScope: 'personal' }), {
    provider: 'copilot',
    flags: ['--account', 'copilot-1', '--host', 'acme.ghe.com', '--scope', 'personal', '--manual-quota', '300'],
  });
  assert.deepEqual(copilotUsageRequest({ ...personal, accountScope: 'organization' }).flags, ['--account', 'copilot-1', '--host', 'acme.ghe.com', '--scope', 'organization']);
});

test('Copilot: a token of an earlier version never reaches the flags', () => {
  const legacy = { ...defaultCopilotAccount('copilot-1'), credentials: { token: 'synthetic-legacy-token', username: 'octo' } };
  assert.ok(!copilotUsageRequest(legacy).flags.some((f) => f.includes('synthetic-legacy-token')));
});

test('Codex: the binary path only when set', () => {
  assert.deepEqual(codexUsageRequest(defaultCodexAccount('cx')), { provider: 'codex', flags: [] });
  const bin = path.resolve('opt', 'codex');
  assert.deepEqual(codexUsageRequest({ ...defaultCodexAccount('cx'), binaryPath: bin }).flags, ['--codex-bin', bin]);
});

test('claudeUsageRequest: auto-detection by default, --claude-bin when a path is set (#180)', () => {
  assert.deepEqual(claudeUsageRequest(defaultClaudeAccount('cl')), { provider: 'claude', flags: [] });
  const bin = path.resolve('/opt/claude/bin/claude');
  assert.deepEqual(claudeUsageRequest({ ...defaultClaudeAccount('cl'), binaryPath: bin }).flags, ['--claude-bin', bin]);
});

test('binaryPathChanged: a kept Claude or Codex account with a new path re-reads (#242)', () => {
  const claude = defaultClaudeAccount('cl');
  const codex = defaultCodexAccount('cx');
  const copilot = defaultCopilotAccount('cp');
  const bin = path.resolve('opt', 'claude');
  assert.equal(binaryPathChanged([claude, codex, copilot], [claude, codex, copilot]), false);
  assert.equal(binaryPathChanged([claude], [{ ...claude, binaryPath: bin }]), true);
  assert.equal(binaryPathChanged([{ ...claude, binaryPath: bin }], [claude]), true);
  assert.equal(binaryPathChanged([codex], [{ ...codex, binaryPath: bin }]), true);
  // A new account or another field changing is not a path change.
  assert.equal(binaryPathChanged([], [{ ...claude, binaryPath: bin }]), false);
  assert.equal(binaryPathChanged([claude], [{ ...claude, label: 'Work' }]), false);
});

test('GLM: the account only on every command, never the API key (#391)', () => {
  const glm = { ...defaultGlmAccount('glm-1'), planLevel: 'lite' };
  assert.deepEqual(glmAccountFlags(glm), ['--account', 'glm-1']);
  assert.deepEqual(glmUsageRequest(glm), { provider: 'glm', flags: ['--account', 'glm-1'] });
});

test('binaryPathChanged: a GLM account has no binary path, so it never counts (#391)', () => {
  const claude = defaultClaudeAccount('cl');
  const glm = defaultGlmAccount('glm-1');
  const bin = path.resolve('opt', 'claude');
  assert.equal(binaryPathChanged([claude, glm], [claude, glm]), false);
  assert.equal(binaryPathChanged([claude, glm], [{ ...claude, binaryPath: bin }, glm]), true);
});

test('Mistral (#523): the account only on every command, never the API key', () => {
  const mistral = { ...defaultMistralAccount('mistral-1'), planTier: 'INDIVIDUAL' };
  assert.deepEqual(mistralAccountFlags(mistral), ['--account', 'mistral-1']);
  assert.deepEqual(mistralUsageRequest(mistral), { provider: 'mistral', flags: ['--account', 'mistral-1'] });
});

test('binaryPathChanged: a Mistral account has no binary path, so it never counts (#523)', () => {
  const claude = defaultClaudeAccount('cl');
  const mistral = defaultMistralAccount('mistral-1');
  const bin = path.resolve('opt', 'claude');
  assert.equal(binaryPathChanged([claude, mistral], [claude, mistral]), false);
  assert.equal(binaryPathChanged([claude, mistral], [{ ...claude, binaryPath: bin }, mistral]), true);
});
