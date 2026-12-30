import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

test('only Codex, GLM and Mistral omit the manual renewal field and its hint: their provider reports every reset', () => {
  const html = readFileSync(new URL('./settings.html', import.meta.url), 'utf8');
  for (const provider of ['codex', 'claude', 'copilot', 'glm', 'mistral']) {
    const template = html.match(new RegExp(`<template id="tpl-detail-${provider}">([\\s\\S]*?)</template>`))?.[1];
    assert.ok(template, `Missing ${provider} detail template`);
    for (const attribute of ['data-account-field="subscription.renewalRule.day"', 'data-role="renewal-hint"']) {
      assert.equal(template.includes(attribute), provider === 'claude' || provider === 'copilot', `${provider}: ${attribute}`);
    }
  }
});

test('GLM (#391): in the provider selector; the detail asks for the API key, keeps it out of the saved fields', () => {
  const html = readFileSync(new URL('./settings.html', import.meta.url), 'utf8');
  assert.match(html, /<option value="glm">GLM \(z\.ai\)<\/option>/);
  const template = html.match(/<template id="tpl-detail-glm">([\s\S]*?)<\/template>/)?.[1] ?? '';
  assert.match(template, /data-action="connect-glm"/);
  assert.match(template, /type="password"[^>]*data-role="api-key-input"/);
  // The key goes only through the connect action: nothing keyed by it is a saved account field.
  assert.deepEqual([...template.matchAll(/data-account-field="([^"]+)"/g)].map((m) => m[1]), ['label']);
  assert.match(template, /data-role="service-notice"/);
  assert.match(template, /data-role="schedule-slot"/);
});

test('Mistral (#523): in the provider selector; the detail asks for the API key, keeps it out of the saved fields', () => {
  const html = readFileSync(new URL('./settings.html', import.meta.url), 'utf8');
  assert.match(html, /<option value="mistral">Mistral<\/option>/);
  const template = html.match(/<template id="tpl-detail-mistral">([\s\S]*?)<\/template>/)?.[1] ?? '';
  assert.match(template, /data-action="connect-mistral"/);
  assert.match(template, /type="password"[^>]*data-role="api-key-input"/);
  // The key goes only through the connect action: nothing keyed by it is a saved account field.
  assert.deepEqual([...template.matchAll(/data-account-field="([^"]+)"/g)].map((m) => m[1]), ['label']);
  assert.match(template, /data-role="service-notice"/);
  assert.match(template, /data-role="schedule-slot"/);
});
