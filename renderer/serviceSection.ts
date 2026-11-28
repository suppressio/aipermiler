// renderer/serviceSection.ts — Settings → Service (#372): the core's per-user service
// (#371) as the section shows it: one status line, only the buttons that apply, the
// "start at login" toggle once it is installed. Also the banner shown while the
// service cannot be used: plain words, and Install or Start in place of a command.

import { t } from './i18n/index.js';
import type { UsageSourceReason } from '../types/index';
import type { ServiceAction, ServiceControl } from '../types/ipc';

export interface ControlState {
  hidden: boolean;
  disabled: boolean;
}

export interface ServiceView {
  status: string;
  hint: string | null;
  install: ControlState;
  start: ControlState;
  stop: ControlState;
  uninstall: ControlState;
  autostart: ControlState & { checked: boolean };
}

const HIDDEN: ControlState = { hidden: true, disabled: true };

/** `busy`: an action runs; every control waits for it. */
export function serviceView(control: ServiceControl, busy: boolean): ServiceView {
  if (!control.ok) {
    return {
      status: t('settings.serviceCard.unknown', { error: control.error }),
      hint: null,
      install: HIDDEN, start: HIDDEN, stop: HIDDEN, uninstall: HIDDEN,
      autostart: { ...HIDDEN, checked: false },
    };
  }
  const s = control.state;
  // Holding the lock without answering: a core starting or stopping. Wait for it.
  const transient = s.running && !s.answering;
  const locked = busy || transient;
  const version = s.version ?? '?';
  const status = transient ? t('settings.serviceCard.transient')
    : s.installed && s.running ? t('settings.serviceCard.installedRunning', { version })
    : s.installed ? t('settings.serviceCard.installedStopped')
    : s.running ? t('settings.serviceCard.runningNotInstalled', { version })
    : t('settings.serviceCard.notInstalled');
  const hint = !s.installed && !control.canInstall ? t('settings.serviceCard.appImage')
    : s.packaged ? t('settings.serviceCard.packaged')
    : null;
  return {
    status,
    hint,
    install: { hidden: s.installed, disabled: locked || !control.canInstall },
    start: { hidden: s.running, disabled: locked },
    stop: { hidden: !s.running, disabled: locked },
    uninstall: { hidden: !s.installed, disabled: locked },
    autostart: { hidden: !s.installed, disabled: locked, checked: s.autostart },
  };
}

export interface ServiceBanner {
  text: string;
  // The one action that would make the service usable, or null when none would.
  action: Extract<ServiceAction, 'install' | 'start'> | null;
}

/**
 * The banner above the form while the settings cannot go through the service. A service
 * that runs but refuses this app (another version, a wrong token) is not fixed by
 * starting it: then no action, and a text that says so.
 */
export function serviceBanner(reason: UsageSourceReason, control: ServiceControl): ServiceBanner {
  if (reason === 'incompatible' || reason === 'unauthorized') {
    return { text: t('settings.service.unusable'), action: null };
  }
  const text = t('settings.service.unavailable');
  if (!control.ok || control.state.running) return { text, action: null };
  return { text, action: !control.state.installed && control.canInstall ? 'install' : 'start' };
}

// The core's part of the settings: the accounts and two fields inside `ui` (#337).
interface CoreShaped {
  accounts: unknown;
  ui: { refreshIntervalMinutes: number; notificationThresholdPercent: number };
}

/**
 * After a start or a stop the settings are read again from where they now live. The
 * accounts and the core settings come from there (the service, or Electron's read-only
 * copy); every other section keeps the unsaved draft.
 */
export function mergeAfterServiceChange<T extends CoreShaped>(draft: T, fresh: T): T {
  const merged = { ...draft, accounts: fresh.accounts };
  merged.ui = { ...draft.ui, refreshIntervalMinutes: fresh.ui.refreshIntervalMinutes, notificationThresholdPercent: fresh.ui.notificationThresholdPercent };
  return merged;
}

/** Unsaved changes to the accounts or the core settings, which a stop would discard. */
export function coreDraftDirty<T extends CoreShaped>(draft: T, saved: T): boolean {
  return JSON.stringify(draft.accounts) !== JSON.stringify(saved.accounts)
    || draft.ui.refreshIntervalMinutes !== saved.ui.refreshIntervalMinutes
    || draft.ui.notificationThresholdPercent !== saved.ui.notificationThresholdPercent;
}
