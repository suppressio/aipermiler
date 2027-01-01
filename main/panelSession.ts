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

/**
 * The session after a look at the tray selection: a panel click overrides a Manual
 * selection only until that changes, also while no window is open to notice.
 */
export function withSelection(session: PanelSession | null, selection: unknown): PanelSession | null {
  if (session === null || session.overrides === null || session.overrides === JSON.stringify(selection)) return session;
  return { ...session, overrides: null };
}
