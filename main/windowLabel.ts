// main/windowLabel.ts — localized quota window labels.

import type { QuotaWindow } from '../types/index';
import { t } from './i18n/index';
import { en } from './i18n/en';
import type { MainMessageKey } from './i18n/en';

function isMessageKey(key: string): key is MainMessageKey { return key in en; }

// Known window ids have their own translation. A window the app has no translation
// for shows the provider's own label (window.label), never its id (#548): extra
// windows are normal rows with the name the provider gives them.
export function windowLabel(win: QuotaWindow): string {
  const key = `windows.${win.id}`;
  if (isMessageKey(key)) return t(key);
  return win.label;
}
