// main/i18n/index.ts — main-process translations. Same model as renderer/i18n
// (typed flat dictionaries, `{name}` placeholders, no library); kept as a separate
// copy because main and renderer are separate TypeScript projects (CommonJS vs ES
// modules) — resolveLocale must stay identical to renderer/i18n/index.ts.

import { en, type MainMessageKey } from './en';
import { it } from './it';
import type { LanguageSetting } from '../../types/index';

export type Locale = 'en' | 'it';
export type { MainMessageKey };

const DICTIONARIES: Record<Locale, Record<MainMessageKey, string>> = { en, it };

let currentLocale: Locale = 'en';

/** 'auto' → Italian for any Italian system locale (it, it-IT, it-CH…), English otherwise. */
export function resolveLocale(setting: LanguageSetting, systemLocale: string): Locale {
  if (setting === 'en' || setting === 'it') return setting;
  return systemLocale.toLowerCase().startsWith('it') ? 'it' : 'en';
}

export function setLocale(locale: Locale): void {
  currentLocale = locale;
}

export function getLocale(): Locale {
  return currentLocale;
}

export function interpolate(template: string, params: Record<string, string | number>): string {
  return template.replace(/\{(\w+)\}/g, (match, name: string) => {
    const value = params[name];
    return value === undefined ? match : String(value);
  });
}

export function t(key: MainMessageKey, params: Record<string, string | number> = {}): string {
  return interpolate(DICTIONARIES[currentLocale][key], params);
}

/** Number in the active locale (e.g. 10.3 → "10,3" in Italian), at most `digits` decimals. */
export function formatNumber(value: number, digits = 1): string {
  return new Intl.NumberFormat(currentLocale, { maximumFractionDigits: digits }).format(value);
}

/** A day in the active locale, with its weekday ("Thu 6 Nov", "gio 6 nov"). */
export function formatDay(day: Date): string {
  return new Intl.DateTimeFormat(currentLocale, { weekday: 'short', day: 'numeric', month: 'short' }).format(day);
}

/** A time of day in the active locale ("14:05"). */
export function formatTime(at: Date): string {
  return new Intl.DateTimeFormat(currentLocale, { hour: '2-digit', minute: '2-digit' }).format(at);
}

export const dictionaries: Readonly<Record<Locale, Readonly<Record<MainMessageKey, string>>>> = DICTIONARIES;
