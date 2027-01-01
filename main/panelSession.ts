// main/panelSession.ts — checks the widget state the renderer asks to keep while its
// window is closed (HYP#138).

import type { PanelSession } from '../types/ipc';
import { isPlainRecord } from '../store/merge';

/** Narrows a value from the renderer; null for anything that is not a PanelSession. */
export function toPanelSession(value: unknown): PanelSession | null {
  if (!isPlainRecord(value)) return null;
  const { view, overrides, closedSections } = value;
  if ((overrides !== null && typeof overrides !== 'string') || !Array.isArray(closedSections)) return null;
  const sections = closedSections.filter((id): id is string => typeof id === 'string');
  if (view === null) return { view, overrides, closedSections: sections };
  if (!isPlainRecord(view)) return null;
  const { accountId, windowId } = view;
  if (typeof accountId !== 'string' || (windowId !== null && typeof windowId !== 'string')) return null;
  return { view: { accountId, windowId }, overrides, closedSections: sections };
}
