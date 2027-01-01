// main/windowLabel.ts — localized quota window labels.

import type { QuotaWindow } from '../types/index';
import { t } from './i18n/index';
import { en } from './i18n/en';
import type { MainMessageKey } from './i18n/en';

function isMessageKey(key: string): key is MainMessageKey { return key in en; }

// Duration windows of Codex and Claude name their length in the id ("codex-2d",
// "claude-3h"), not only 5h/7d/30d: they get the translated "{n}-hour/day limit".
const DURATION_WINDOW = /^(?:codex|claude)-(\d+)([hd])$/;

// Known window ids have their own translation. Any other window shows the provider's
// own label (window.label), never its id (#548): extra windows are normal rows with
// the name the provider gives them.
export function windowLabel(win: QuotaWindow): string {
  const key = `windows.${win.id}`;
  if (isMessageKey(key)) return t(key);
  const duration = DURATION_WINDOW.exec(win.id);
  if (duration) {
    return t(duration[2] === 'h' ? 'windows.codexHours' : 'windows.codexDays', { n: Number(duration[1]) });
  }
  return win.label;
}
