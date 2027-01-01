// renderer/offerMark.ts — the offer mark of a quota window in the widget (#548):
// a small "2×" (or "up to 2×") next to the window's name, built from the offer the
// service's snapshot reports (pacing.windows[].offer), never from the provider's
// text. The factor goes through the Intl number helper, the end through the date
// helpers, both in the active language.

import type { Offer } from '../types/index';
import { formatDateShort, formatNumber, formatTime, t } from './i18n/index.js';

/** The short mark: "2×", or "up to 2×" for a provider's "up to N" (it counts as N). */
export function offerShortMark(offer: Offer): string {
  const factor = formatNumber(offer.factor);
  return offer.upTo ? t('widget.offer.markUpTo', { factor }) : t('widget.offer.mark', { factor });
}

function sameLocalDay(a: Date, b: Date): boolean {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
}

/**
 * The end clause: "until 4 Jan", with the time when the offer ends today or
 * tomorrow; null when it has no end (or the end is not a date).
 */
export function offerUntilText(offer: Offer, now: Date): string | null {
  if (offer.endsAt === null) return null;
  const end = new Date(offer.endsAt);
  if (Number.isNaN(end.getTime())) return null;
  if (sameLocalDay(end, now)) return t('widget.offer.untilToday', { time: formatTime(end) });
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  if (sameLocalDay(end, tomorrow)) return t('widget.offer.untilTomorrow', { date: formatDateShort(end, now), time: formatTime(end) });
  return t('widget.offer.until', { date: formatDateShort(end, now) });
}

/**
 * The mark of a window's name line: the short mark, plus the end clause when
 * there is room (the full view); the compact view shows the short mark only.
 * An "up to" offer with an end takes a comma ("up to 2×, until 4 Jan"): in
 * Italian "fino a 2× fino al 4 gen" would repeat "fino".
 */
export function offerMarkText(offer: Offer, now: Date, compact: boolean): string {
  const mark = offerShortMark(offer);
  const until = compact ? null : offerUntilText(offer, now);
  if (until === null) return mark;
  return `${mark}${offer.upTo ? ', ' : ' '}${until}`;
}

/** The tooltip of the mark: the offer's label, the whole mark with its end, and what it means for the budget. */
export function offerTooltip(offer: Offer, now: Date): string {
  return t('widget.offer.tooltip', {
    label: offer.label,
    mark: offerMarkText(offer, now, false),
    factor: formatNumber(offer.factor),
  });
}
