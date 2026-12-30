import { test } from 'node:test';
import assert from 'node:assert/strict';
import { accountNoticeKey } from './accountNotice';
import { CoreProviderError } from './coreClient';

test('accountNoticeKey: signed out is a notice for every provider', () => {
  assert.equal(accountNoticeKey(new CoreProviderError('signed_out', 'x', 'codex')), 'error.codexSignedOut');
  assert.equal(accountNoticeKey(new CoreProviderError('signed_out', 'x', 'copilot', 'token_rejected')), 'error.copilotSignedOut');
  assert.equal(accountNoticeKey(new CoreProviderError('signed_out', 'x', 'claude')), 'error.claudeSignedOut');
  // GLM (#391): a missing or rejected plan key.
  assert.equal(accountNoticeKey(new CoreProviderError('signed_out', 'x', 'glm', 'not_connected')), 'error.glmSignedOut');
  assert.equal(accountNoticeKey(new CoreProviderError('signed_out', 'x', 'glm', 'token_rejected')), 'error.glmSignedOut');
  assert.equal(accountNoticeKey(new CoreProviderError('unavailable', 'x', 'glm', 'keyring_unavailable')), null);
  // Mistral (#523): a missing or rejected API key.
  assert.equal(accountNoticeKey(new CoreProviderError('signed_out', 'x', 'mistral', 'not_connected')), 'error.mistralSignedOut');
  assert.equal(accountNoticeKey(new CoreProviderError('signed_out', 'x', 'mistral', 'token_rejected')), 'error.mistralSignedOut');
  assert.equal(accountNoticeKey(new CoreProviderError('unavailable', 'x', 'mistral', 'keyring_unavailable')), null);
});

test('accountNoticeKey: Claude states with what to do (#180)', () => {
  assert.equal(accountNoticeKey(new CoreProviderError('not_ready', 'x', 'claude')), 'error.claudeNotReady');
  assert.equal(accountNoticeKey(new CoreProviderError('unavailable', 'x', 'claude', 'not_installed')), 'error.claudeNotInstalled');
  assert.equal(accountNoticeKey(new CoreProviderError('unavailable', 'x', 'codex', 'not_installed')), 'error.codexNotInstalled');
  assert.equal(accountNoticeKey(new CoreProviderError('unavailable', 'x', 'claude', 'no_subscription')), 'error.claudeNoSubscription');
  assert.equal(accountNoticeKey(new CoreProviderError('unavailable', 'x', 'claude', 'api_key_question')), 'error.claudeApiKeyQuestion');
  assert.equal(accountNoticeKey(new CoreProviderError('unavailable', 'x', 'claude', 'usage_credits')), 'error.claudeUsageCredits');
});

test('accountNoticeKey: real failures stay errors', () => {
  assert.equal(accountNoticeKey(new CoreProviderError('unavailable', 'x', 'claude')), null);
  assert.equal(accountNoticeKey(new CoreProviderError('unavailable', 'x', 'claude', 'something_new')), null);
  assert.equal(accountNoticeKey(new CoreProviderError('timeout', 'x', 'claude')), null);
  assert.equal(accountNoticeKey(new CoreProviderError('not_ready', 'x', 'codex')), null);
  assert.equal(accountNoticeKey(new Error('x')), null);
});
