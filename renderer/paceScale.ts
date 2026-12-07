// renderer/paceScale.ts — two-sided pace colour scale (HYP#65, epic HYP#63,
// docs/PACING.md §3.18): a value is coloured by its distance from the ideal, in both
// directions, instead of by how much of the quota is used. Neutral on the ideal; over
// it orange, then red; under it blue, then violet; full colour FULL_COLOUR_POINTS away.
// Colour is never the only signal: values and texts stay as they are.

import { applySeverity } from './severity.js';

/** Distance from the ideal (quota points) at which the colour is full. */
export const FULL_COLOUR_POINTS = 5;

/**
 * The colour of a value: `side` null on the ideal; `near` (0-1) is how much of the
 * first colour (orange, blue) is mixed over the neutral text, `far` (0-1) how much of
 * the second (red, violet) over the first. Both reach 1 at FULL_COLOUR_POINTS, the
 * first one half way.
 */
export interface PaceTone {
  side: 'over' | 'under' | null;
  near: number;
  far: number;
}

const usable = (n: number | null | undefined): n is number => n !== null && n !== undefined && !Number.isNaN(n);

/** The tone of `value` against `ideal`, null when either is missing (no colour). */
export function paceTone(value: number | null | undefined, ideal: number | null | undefined): PaceTone | null {
  if (!usable(value) || !usable(ideal)) return null;
  const d = value - ideal;
  if (d === 0) return { side: null, near: 0, far: 0 };
  const k = Math.min(1, Math.abs(d) / FULL_COLOUR_POINTS);
  return { side: d > 0 ? 'over' : 'under', near: Math.min(1, 2 * k), far: Math.max(0, 2 * k - 1) };
}

/**
 * The tone of a value extrapolated from the period average, the Pace (D-3.30) and the
 * Projection (D-3.9), against their ideal of 100: none while the estimate is preliminary
 * (fewer than 2 working units, §3.13), where one heavy hour would read as an alarm.
 */
export function extrapolatedTone(value: number | null | undefined, preliminary: boolean): PaceTone | null {
  return preliminary ? null : paceTone(value, 100);
}

/** The line under the Pace: why it is missing, that it is preliminary, or what it means. */
export function paceHintKey(
  pacePercent: number | null,
  negligible: boolean,
  preliminary: boolean,
): 'widget.metric.paceNegligible' | 'widget.metric.preliminary' | 'widget.metric.paceHint' | null {
  // The pace is null below NEGLIGIBLE_UTILIZATION on a paced window: say why.
  if (negligible) return 'widget.metric.paceNegligible';
  if (pacePercent === null) return null;
  return preliminary ? 'widget.metric.preliminary' : 'widget.metric.paceHint';
}

/** Where the ideal marker sits on a 0-100 bar (percent of its width), null to hide it. */
export function markerPosition(ideal: number | null | undefined): number | null {
  if (!usable(ideal)) return null;
  return Math.max(0, Math.min(100, ideal));
}

const CLASSES = ['pace-over', 'pace-under', 'pace-neutral'] as const;

/**
 * Paints an element with a tone (renderer/style.css, `.pace-*`): text colour, or the
 * background of a bar fill; null removes it. Full red also takes the warning class, so the alarm glow and
 * pulse of red values (#125) keep working.
 */
export function applyPaceTone(el: HTMLElement, tone: PaceTone | null): void {
  el.classList.remove(...CLASSES);
  el.style.removeProperty('--pace-near');
  el.style.removeProperty('--pace-far');
  applySeverity(el, tone?.side === 'over' && tone.far >= 1 ? 'warning' : 'none');
  if (!tone) return;
  if (!tone.side) {
    el.classList.add('pace-neutral'); // on the ideal: a bar fill turns neutral too
    return;
  }
  el.classList.add(tone.side === 'over' ? 'pace-over' : 'pace-under');
  el.style.setProperty('--pace-near', `${String(Math.round(tone.near * 100))}%`);
  el.style.setProperty('--pace-far', `${String(Math.round(tone.far * 100))}%`);
}
