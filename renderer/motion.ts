export function motionState(enabled: boolean, reduced: boolean, visible: boolean): { effects: boolean; rotateRefresh: boolean } {
  return { effects: enabled && !reduced && visible, rotateRefresh: !enabled && !reduced && visible };
}

// No interval or animation runs between pulses; stopping also cancels a pulse in progress.
export function createAlarmPulse(show: (active: boolean) => void): { setActive(active: boolean): void } {
  let active = false;
  let next: ReturnType<typeof setTimeout> | undefined;
  let end: ReturnType<typeof setTimeout> | undefined;
  const schedule = (): void => {
    next = setTimeout(() => {
      show(true);
      end = setTimeout(() => { end = undefined; show(false); }, 1500);
      schedule();
    }, 10000);
  };
  return {
    setActive(value): void {
      if (value === active) return;
      active = value;
      if (active) schedule();
      else {
        if (end !== undefined) show(false);
        clearTimeout(next);
        clearTimeout(end);
        next = undefined;
        end = undefined;
      }
    },
  };
}

/** Elements whose text the alarm blink copies into a pre-painted layer (style.css, `data-pulse-text`). */
export const PULSE_TEXT_SELECTOR = '#app .severity-warning, .window-row-verdict, .current-label';

/**
 * The text a pulse layer repeats: only a plain-text element. An odometer mid-roll holds its digit
 * strips as child elements, laid out unlike the final text: no copy then, the value only dims.
 */
export function pulseText(element: { childElementCount: number; textContent: string | null }): string {
  return element.childElementCount === 0 ? element.textContent ?? '' : '';
}
