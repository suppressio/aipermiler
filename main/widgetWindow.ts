// main/widgetWindow.ts — lifecycle of the widget (main) window (HYP#138): every close
// DESTROYS the BrowserWindow, every open creates it again if missing; the app itself
// stays alive in the tray. Pure orchestration over an injected window factory, so the
// tests run it without Electron (see widgetWindow.test.ts).

import type { BrowserWindow } from 'electron';
import type { SettingsStore } from '../store/index';
import { createMainWindow, flushMainWindowBounds } from './windows';

export interface WidgetWindowHooks {
  /** A new window was created and is about to be shown (e.g. start the cursor poll). */
  onOpen: (win: BrowserWindow) => void;
  /** The window was destroyed, by close() or from outside (e.g. stop the cursor poll). */
  onClosed: (win: BrowserWindow) => void;
}

export class WidgetWindowManager {
  private win: BrowserWindow | null = null;

  constructor(
    private readonly store: SettingsStore,
    private readonly hooks: WidgetWindowHooks,
  ) {}

  /** The live window, or null when the widget is closed (destroyed or never opened). */
  get(): BrowserWindow | null {
    return this.win !== null && !this.win.isDestroyed() ? this.win : null;
  }

  /**
   * Opens the widget: shows and focuses the existing window, or creates a new one with
   * the stored position, size, skin, compact state and always-on-top.
   */
  open(): BrowserWindow {
    const existing = this.get();
    if (existing) {
      // show() alone leaves a minimized window in the taskbar.
      if (existing.isMinimized()) existing.restore();
      existing.show();
      existing.focus();
      return existing;
    }
    const win = createMainWindow(this.store);
    this.win = win;
    // Any destruction (close() below, the OS close shortcut, a crash) ends here.
    win.on('closed', () => {
      if (this.win === win) {
        this.win = null;
        this.hooks.onClosed(win);
      }
    });
    this.hooks.onOpen(win);
    return win;
  }

  /**
   * Closes the widget by destroying its window: the renderer process and its GPU work
   * go away with it, the app keeps running in the tray. The pending debounced bounds
   * write is flushed first, so the last position/size is never lost (destroy() does not
   * emit 'close', where windows.ts flushes on the OS close path).
   */
  close(): void {
    const win = this.win;
    if (!win || win.isDestroyed()) {
      this.win = null;
      return;
    }
    this.win = null;
    // A failed write of the settings must not leave a window nobody owns.
    try {
      flushMainWindowBounds(win, this.store);
    } catch (err) {
      console.error('[widget] bounds not saved:', err);
    }
    this.hooks.onClosed(win);
    win.destroy();
  }

  /** Tray click / tray menu entry: open when closed or minimized, close (destroy) when open. */
  toggle(): void {
    const win = this.get();
    if (win && !win.isMinimized()) this.close();
    else this.open();
  }
}
