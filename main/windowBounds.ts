// main/windowBounds.ts — what of the widget window's bounds is persisted (pure, no
// electron import, so the tests import it directly). Used by main/windows.ts.

/** The stored `ui.bounds`: x/y are missing until the user ever moved the window. */
export interface StoredBounds {
  x?: number;
  y?: number;
  width: number;
  height: number;
}

/** What `BrowserWindow.getNormalBounds()` returns: always with x/y. */
export interface LiveBounds {
  x: number;
  y: number;
  width: number;
  height: number;
}

/**
 * The bounds to store after a move/resize: in the compact view only the position
 * follows (the full size is kept for the way back, never overwritten by the fixed
 * compact one); in the full view everything does.
 */
export function boundsToPersist(live: LiveBounds, stored: StoredBounds, compact: boolean): StoredBounds {
  return compact
    ? { x: live.x, y: live.y, width: stored.width, height: stored.height }
    : { x: live.x, y: live.y, width: live.width, height: live.height };
}
