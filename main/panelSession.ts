// main/panelSession.ts — checks the widget state the renderer asks to keep while its
// window is closed (HYP#138).

import type { PanelSession } from '../types/ipc';
import { isPlainRecord } from '../store/merge';

/** Narrows a value from the renderer; throws on anything that is not a PanelSession. */
export function requirePanelSession(value: unknown): PanelSession {
  const fail = (): never => { throw new Error('Panel session: invalid value'); };
  if (!isPlainRecord(value)) return fail();
  const { view, selection, closedSections } = value;
  if (typeof selection !== 'string' || !Array.isArray(closedSections)) return fail();
  const sections = closedSections.filter((id): id is string => typeof id === 'string');
  if (view === null) return { view, selection, closedSections: sections };
  if (!isPlainRecord(view)) return fail();
  const { accountId, windowId } = view;
  if (typeof accountId !== 'string' || (windowId !== null && typeof windowId !== 'string')) return fail();
  return { view: { accountId, windowId }, selection, closedSections: sections };
}
