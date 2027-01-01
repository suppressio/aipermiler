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

// The offers block of every account detail (#548): one generic template, English
// default text in every data-i18n element, no "up to" checkbox in the manual form
// (it only changed the mark's wording; a new manual offer has upTo false).
test('the offers template carries English default text and no up-to checkbox (#548)', () => {
  const html = readFileSync(new URL('./settings.html', import.meta.url), 'utf8');
  const offers = html.match(/<template id="tpl-offers">([\s\S]*?)<\/template>/)?.[1];
  assert.ok(offers, 'missing tpl-offers');
  // Every data-i18n element has English default text in the markup (AGENTS.md).
  for (const m of offers.matchAll(/<(\w+)([^>]*data-i18n="[^"]+"[^>]*)>([^<]*)<\/\1>/g)) {
    const text = m[3];
    const attrs = m[2];
    assert.ok(text !== undefined && text.trim().length > 0, `empty default text for ${String(attrs).trim()}`);
  }
  // The open state is not hard-coded: settings.ts derives it from the offers (#548 review).
  assert.doesNotMatch(offers, /<details[^>]*\bopen\b/);
  const row = html.match(/<template id="tpl-offer-row">([\s\S]*?)<\/template>/)?.[1];
  assert.ok(row, 'missing tpl-offer-row');
  assert.doesNotMatch(row, /data-offer-field="upTo"/);
  assert.match(row, /data-offer-field="factor"/);
  assert.match(row, /data-offer-field="startsAt"/);
  assert.match(row, /data-offer-field="endsAt"/);
});
