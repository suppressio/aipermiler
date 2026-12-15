// preload.js - a fake bridge for the annotated USAGE images (#435): the widget gets
// synthetic settings and one usage snapshot from the script's main process, and
// every action does nothing. Same window.aipermiler shape as the app's preload.ts.
'use strict';

const { contextBridge, ipcRenderer } = require('electron');

const data = ipcRenderer.sendSync('docs-images:data');
const noop = () => undefined;
const resolved = (value) => () => Promise.resolve(value);
const never = () => () => undefined;
let onUsage = null;

contextBridge.exposeInMainWorld('aipermiler', {
  getView: resolved({ selection: data.settings.ui.trayBadge, shown: null, entries: [] }),
  onViewUpdate: never(),
  getSettings: resolved(data.settings),
  setSettings: resolved(data.settings),
  onUsageUpdate: (callback) => { onUsage = callback; return noop; },
  onUsageRefreshing: never(),
  onSettingsUpdate: never(),
  onWindowHoverChanged: never(),
  // The widget asks for a refresh at startup: the answer is the synthetic snapshot,
  // and the attribute tells the script the widget has rendered it (renderSnapshot is synchronous).
  requestUsageRefresh: () => {
    setTimeout(() => {
      if (!onUsage) throw new Error('the widget asked for a refresh before listening for usage');
      onUsage(data.snapshot);
      document.documentElement.dataset.docsImagesRendered = 'true';
    }, 0);
  },
  openSettingsWindow: noop,
  setAlwaysOnTop: resolved(false),
  setCompact: resolved(false),
  setWindowStyle: resolved(data.settings.ui.windowStyle),
  minimizeWindow: noop,
  closeWindow: noop,
});
