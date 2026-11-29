// renderer/serviceSection.test.ts — Settings → Service (#372): the core's service state
// mapped to the section's text, buttons and toggle, and to the not-running banner.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { coreDraftDirty, mergeAfterServiceChange, serviceBanner, serviceView, type ServiceView } from './serviceSection.js';
import { setLocale } from './i18n/index.js';
import type { ServiceControl, ServiceControlState } from '../types/ipc';

const base: ServiceControlState = { manager: 'systemd', installed: false, packaged: false, autostart: false, running: false, answering: false, version: null };
const ok = (state: Partial<ServiceControlState>, canInstall = true): ServiceControl => ({ ok: true, state: { ...base, ...state }, canInstall });

// Shown buttons, "!" before a disabled one, then the toggle.
function shape(view: ServiceView): string {
  const buttons = (['install', 'start', 'stop', 'uninstall'] as const)
    .filter((b) => !view[b].hidden)
    .map((b) => (view[b].disabled ? `!${b}` : b));
  const toggle = view.autostart.hidden ? '' : ` toggle:${view.autostart.checked ? 'on' : 'off'}${view.autostart.disabled ? '!' : ''}`;
  return buttons.join(',') + toggle;
}

test('each state shows only the actions that apply', () => {
  setLocale('en');
  const cases: [string, ServiceControl, string][] = [
    ['not installed, stopped', ok({}), 'install,start'],
    ['not installed, started by hand', ok({ running: true, answering: true, version: '1.0' }), 'install,stop'],
    ['installed, stopped', ok({ installed: true, autostart: true }), 'start,uninstall toggle:on'],
    ['installed, running, no autostart', ok({ installed: true, running: true, answering: true, version: '1.0' }), 'stop,uninstall toggle:off'],
    ['starting or stopping', ok({ installed: true, autostart: true, running: true }), '!stop,!uninstall toggle:on!'],
    ['AppImage', ok({}, false), '!install,start'],
    ['status unreadable', { ok: false, error: 'boom', canInstall: true }, ''],
  ];
  for (const [name, control, want] of cases) {
    assert.equal(shape(serviceView(control, false)), want, name);
  }
});

test('while an action runs every control is disabled', () => {
  setLocale('en');
  assert.equal(shape(serviceView(ok({ installed: true, autostart: true }), true)), '!start,!uninstall toggle:on!');
});

test('the status line and the hints, in plain words', () => {
  setLocale('en');
  assert.equal(serviceView(ok({}), false).status, 'Not installed, not running.');
  assert.equal(serviceView(ok({ installed: true, running: true, answering: true, version: '0.7.0' }), false).status, 'Installed and running (version 0.7.0).');
  assert.equal(serviceView(ok({ running: true, answering: true, version: '0.7.0' }), false).status, 'Running (version 0.7.0), but not installed: it will not start at the next login.');
  assert.equal(serviceView({ ok: false, error: 'The core is missing.', canInstall: true }, false).status, 'Cannot read the service state: The core is missing.');
  assert.match(serviceView(ok({}, false), false).hint ?? '', /AppImage/);
  assert.match(serviceView(ok({ installed: true, packaged: true }), false).hint ?? '', /\.deb package/);
  assert.equal(serviceView(ok({ installed: true }), false).hint, null);
});

test('banner: not running offers Install (or Start), no internal code, no terminal command', () => {
  setLocale('en');
  const notRunning = serviceBanner('not_running', ok({}));
  assert.equal(notRunning.action, 'install');
  assert.doesNotMatch(notRunning.text, /not_running|aipermiler-core serve|`/);
  assert.equal(serviceBanner('not_running', ok({ installed: true })).action, 'start');
  assert.equal(serviceBanner('unreachable', ok({}, false)).action, 'start');
  // A service that runs but cannot be used: starting it again would not help.
  const unusable = serviceBanner('incompatible', ok({ running: true, answering: true, version: '9' }));
  assert.equal(unusable.action, null);
  assert.doesNotMatch(unusable.text, /incompatible/);
  // Status unknown: still the plain text, the action from the section if any.
  assert.equal(serviceBanner('not_running', { ok: false, error: 'x', canInstall: true }).action, null);
});

test('every text has both languages', () => {
  for (const locale of ['en', 'it'] as const) {
    setLocale(locale);
    const views = [
      serviceView(ok({}), false), serviceView(ok({ running: true, answering: true, version: '1' }), false),
      serviceView(ok({ installed: true, packaged: true, running: true }), false), serviceView(ok({}, false), false),
      serviceView({ ok: false, error: 'e', canInstall: true }, false),
    ];
    const texts = [
      ...views.flatMap((v) => [v.status, v.hint ?? '']),
      serviceBanner('not_running', ok({})).text, serviceBanner('incompatible', ok({ running: true })).text,
    ];
    for (const text of texts) assert.ok(!text.includes('settings.') && !text.includes('{'), `${locale}: ${text}`);
  }
});

test('after a start or stop: accounts and core settings from the service, the rest of the draft kept', () => {
  const saved = { accounts: [{ id: 'a', label: 'Old' }], ui: { refreshIntervalMinutes: 30, notificationThresholdPercent: 80, language: 'en' }, updates: { autoCheck: true } };
  const draft = { accounts: [{ id: 'a', label: 'Edited' }], ui: { refreshIntervalMinutes: 15, notificationThresholdPercent: 80, language: 'it' }, updates: { autoCheck: false } };
  const fresh = { accounts: [{ id: 'a', label: 'From service' }], ui: { refreshIntervalMinutes: 60, notificationThresholdPercent: 90, language: 'en' }, updates: { autoCheck: true } };
  assert.deepEqual(mergeAfterServiceChange(draft, fresh), {
    accounts: [{ id: 'a', label: 'From service' }],
    ui: { refreshIntervalMinutes: 60, notificationThresholdPercent: 90, language: 'it' },
    updates: { autoCheck: false },
  });
  assert.equal(coreDraftDirty(draft, saved), true);
  assert.equal(coreDraftDirty({ ...draft, accounts: saved.accounts, ui: { ...draft.ui, refreshIntervalMinutes: 30 } }, saved), false, 'only Electron sections changed');
});
