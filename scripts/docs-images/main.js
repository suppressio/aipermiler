// main.js - the annotated images of docs/USAGE.md (#435): the widget and the tray
// badge, in English and Italian, with a label beside each element and a line to it.
//
//   npm run docs:images
//   (headless Linux: npm run build, then xvfb-run -a npx electron --no-sandbox scripts/docs-images/main.js)
//
// The widget is the built renderer (dist/renderer/index.html) with a fake preload and
// synthetic data (synthetic.js): the script never reads the user's store or accounts.
// The texts are only in callouts.<lang>.json; each label points to the element its
// selector finds in the rendered page, so a moved element moves its line. Writes
// docs/screenshots/usage-widget-<lang>.png and usage-tray-<lang>.png.
'use strict';

const { app, BrowserWindow, ipcMain, nativeImage } = require('electron');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { layoutSide } = require('./layout.js');
const { usageSnapshot, settings } = require('./synthetic.js');

const ROOT = path.join(__dirname, '..', '..');
const OUT = path.join(ROOT, 'docs', 'screenshots');
const LANGUAGES = ['en', 'it'];
const LABEL_WIDTH = 230;
const SIDE = 260; // label column, line included
const PAD = 28;
const GAP = 10;
// Twice the CSS pixels: sharp on high-density screens and when GitHub scales it.
app.commandLine.appendSwitch('force-device-scale-factor', '2');

// The pages in a temporary folder, removed at exit. Electron's userData in one fixed
// folder, reused by every run: Chromium's network process writes there after exit.
const TMP = fs.mkdtempSync(path.join(os.tmpdir(), 'aipermiler-docs-images-'));
app.setPath('userData', path.join(os.tmpdir(), 'aipermiler-docs-images-userdata'));
process.on('exit', () => { fs.rmSync(TMP, { recursive: true, force: true }); });
// An in-memory session: no cache on disk.
const PARTITION = 'docs-images';

// close(), not destroy(): after destroy() the next window's page fails to load (ERR_FAILED).
function closeWindow(win) {
  return new Promise((resolve) => { win.once('closed', resolve); win.close(); });
}

// A page as a temporary file: the widget image makes it too long for a data: URL.
let pages = 0;
async function loadPage(win, html) {
  pages += 1;
  const file = path.join(TMP, `page-${String(pages)}.html`);
  fs.writeFileSync(file, html);
  await win.loadFile(file);
}

const sleep = (ms) => new Promise((resolve) => { setTimeout(resolve, ms); });
const escapeHtml = (text) => text.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);

let current = null; // what the fake preload of the widget gets
ipcMain.on('docs-images:data', (event) => { event.returnValue = current; });

/** The widget in language, fully expanded: its PNG and the rect of every target. */
async function captureWidget(language, targets) {
  const s = settings(language);
  current = { settings: s, snapshot: usageSnapshot() };
  const { width, height } = s.ui.bounds;
  const win = new BrowserWindow({
    show: false, width, height, useContentSize: true,
    webPreferences: { preload: path.join(__dirname, 'preload.js'), contextIsolation: true, sandbox: false, partition: PARTITION },
  });
  try {
    await win.loadFile(path.join(ROOT, 'dist', 'renderer', 'index.html'));
    await waitFor(win, `document.documentElement.dataset.docsImagesRendered === 'true'`);
    // Everything visible: the insights open, the window as tall as its content. Again
    // until nothing scrolls: a taller window can wrap the text differently.
    await win.webContents.executeJavaScript(`(() => { const d = document.getElementById('local-insights'); if (d) d.open = true; })()`);
    // A scrollbar kept at the exact fit also counts: a few more pixels drop it.
    for (let pass = 0; pass < 8; pass++) {
      await sleep(200);
      const extra = await win.webContents.executeJavaScript(`(() => {
        const app = document.getElementById('app');
        const scrollbar = app.offsetWidth > app.clientWidth;
        return Math.max(app.scrollHeight - app.clientHeight, scrollbar ? 4 : 0);
      })()`);
      if (extra <= 0) break;
      win.setContentSize(width, win.getContentSize()[1] + extra);
    }
    await sleep(400);
    const rects = await win.webContents.executeJavaScript(`(${measure.toString()})(${JSON.stringify(targets)})`);
    const image = await win.webContents.capturePage();
    const size = win.getContentSize();
    return { dataUrl: image.toDataURL(), width: size[0], height: size[1], rects };
  } finally {
    await closeWindow(win);
  }
}

// Runs in the page: the box of each selector's content (its text where it has
// some, so a centred value is pointed at, not its empty margins).
function measure(selectors) {
  const out = {};
  for (const selector of selectors) {
    const el = document.querySelector(selector);
    if (!el) continue;
    const range = document.createRange();
    range.selectNodeContents(el);
    let r = range.getBoundingClientRect();
    if (r.width === 0 || r.height === 0) r = el.getBoundingClientRect();
    if (r.width === 0 || r.height === 0) continue;
    out[selector] = { left: r.left, top: r.top, width: r.width, height: r.height };
  }
  return out;
}

async function waitFor(win, condition, timeoutMs = 10000) {
  const end = Date.now() + timeoutMs;
  while (Date.now() < end) {
    if (await win.webContents.executeJavaScript(condition)) return;
    await sleep(100);
  }
  throw new Error(`timed out waiting for ${condition}`);
}

/** The tray badges as an HTML strip, one per state, with the ids the callouts target. */
function trayCentre() {
  const { badgeColour, renderBadge, BADGE_SIZE, ALERT_RGB } = require(path.join(ROOT, 'dist', 'main', 'trayBadge.js'));
  const states = [
    { id: 'badge-on-pace', percent: 40, colour: badgeColour({ percent: 40, ideal: 40, stale: false }) },
    { id: 'badge-ahead', percent: 49, colour: badgeColour({ percent: 49, ideal: 46, stale: false }) },
    { id: 'badge-behind', percent: 37, colour: badgeColour({ percent: 37, ideal: 40, stale: false }) },
    { id: 'badge-stale', percent: 40, colour: badgeColour({ percent: 40, ideal: 40, stale: true }) },
    { id: 'badge-alert', percent: 95, colour: ALERT_RGB, alert: true },
  ];
  const scale = 3;
  const cells = states.map((s) => {
    const rgba = renderBadge(s.percent, s.colour, s.alert === true);
    const bgra = Buffer.alloc(rgba.length);
    for (let i = 0; i < rgba.length; i += 4) {
      bgra[i] = rgba[i + 2]; bgra[i + 1] = rgba[i + 1]; bgra[i + 2] = rgba[i]; bgra[i + 3] = rgba[i + 3];
    }
    const url = nativeImage.createFromBitmap(bgra, { width: BADGE_SIZE, height: BADGE_SIZE }).toDataURL();
    const side = BADGE_SIZE * scale;
    return `<img id="${s.id}" src="${url}" style="width:${side}px;height:${side}px;image-rendering:pixelated;display:block">`;
  });
  const width = 200;
  const height = cells.length * (BADGE_SIZE * scale + 24) + 24;
  const html = `<div style="width:${width}px;height:${height}px;display:flex;flex-direction:column;align-items:center;justify-content:space-around;background:#2b2f36;border-radius:14px">${cells.join('')}</div>`;
  return { html, width, height };
}

/** The widget image with an invisible box over each target, so one page measures both kinds. */
function widgetCentre(widget) {
  const boxes = Object.entries(widget.rects).map(([selector, r], i) =>
    `<div data-target="${escapeHtml(selector)}" id="t${String(i)}" style="position:absolute;left:${r.left}px;top:${r.top}px;width:${r.width}px;height:${r.height}px"></div>`);
  const html = `<div style="position:relative;width:${widget.width}px;height:${widget.height}px;border-radius:12px;overflow:hidden;box-shadow:0 6px 24px rgba(0,0,0,.18)">` +
    `<img src="${widget.dataUrl}" style="width:${widget.width}px;height:${widget.height}px;display:block">${boxes.join('')}</div>`;
  return { html, width: widget.width, height: widget.height };
}

const STYLE = `
  * { box-sizing: border-box; }
  body { margin: 0; background: #f4f5f7; font-family: "Noto Sans", "Segoe UI", system-ui, sans-serif; color: #1d2330; }
  .label { position: absolute; width: ${LABEL_WIDTH}px; font-size: 13px; line-height: 1.3; }
  .label b { display: block; font-size: 14px; }
  .label span { color: #5b6472; }
  .left { text-align: right; }
`;

/**
 * The annotated image: centre in the middle, the callouts' labels on both sides, a line
 * from each label to its target. Two passes: the first measures the labels and the
 * targets, layout.js places the labels, the second draws and is captured.
 */
async function compose(centre, callouts, targetOf, file) {
  const width = SIDE + PAD + centre.width + PAD + SIDE;
  const centreLeft = SIDE + PAD;
  const labelHtml = (c, style) =>
    `<div class="label ${c.side}" data-id="${escapeHtml(c.id)}" style="${style}"><b>${escapeHtml(c.name)}</b><span>${escapeHtml(c.text)}</span></div>`;
  const page = (body, height) => `<!DOCTYPE html><html><head><meta charset="utf-8"><style>${STYLE}</style></head>` +
    `<body style="width:${width}px;height:${height}px;position:relative">${body}</body></html>`;
  const centreAt = (top) => `<div style="position:absolute;left:${centreLeft}px;top:${top}px">${centre.html}</div>`;

  const win = new BrowserWindow({ show: false, width, height: centre.height + 2 * PAD, useContentSize: true, webPreferences: { partition: PARTITION } });
  try {
    // Pass 1: label heights, and where each target is in the page.
    const measuring = callouts.map((c) => labelHtml(c, 'position:relative;margin-bottom:4px')).join('');
    await loadPage(win, page(centreAt(PAD) + `<div id="measure" style="position:absolute;left:0;top:0;visibility:hidden">${measuring}</div>`, centre.height + 2 * PAD));
    const measured = await win.webContents.executeJavaScript(`(() => {
      const heights = {};
      for (const el of document.querySelectorAll('#measure .label')) heights[el.dataset.id] = el.getBoundingClientRect().height;
      const targets = {};
      for (const el of document.querySelectorAll('[id]')) { const r = el.getBoundingClientRect(); targets['#' + el.id] = { left: r.left, top: r.top, width: r.width, height: r.height }; }
      return { heights, targets };
    })()`);

    const anchors = new Map();
    for (const c of callouts) {
      const r = measured.targets[targetOf(c)];
      if (!r) throw new Error(`${file}: no element for callout "${c.id}" (${c.target})`);
      // Just outside the element: on the label's side, or under it ("anchor": "below",
      // for a button between other buttons). The dot never covers what it names.
      anchors.set(c.id, c.anchor === 'below'
        ? { x: r.left + r.width / 2, y: r.top + r.height + 5, below: true }
        : { x: c.side === 'left' ? r.left - 6 : r.left + r.width + 6, y: r.top + r.height / 2, below: false });
    }
    let bottom = centre.height + PAD;
    const placed = new Map();
    for (const side of ['left', 'right']) {
      const items = callouts.filter((c) => c.side === side).map((c) => ({ id: c.id, anchorY: anchors.get(c.id).y, height: measured.heights[c.id] }));
      const result = layoutSide(items, { top: PAD, bottom: centre.height + PAD, gap: GAP });
      bottom = Math.max(bottom, result.bottom);
      for (const l of result.labels) placed.set(l.id, l);
    }
    const height = bottom + PAD;

    // Pass 2: the labels where layout.js put them, and the lines.
    const labels = [];
    const lines = [];
    for (const c of callouts) {
      const l = placed.get(c.id);
      const a = anchors.get(c.id);
      const left = c.side === 'left' ? PAD / 2 : width - PAD / 2 - LABEL_WIDTH;
      labels.push(labelHtml(c, `left:${left}px;top:${l.top}px`));
      const y = l.top + 10; // beside the name
      const fromX = c.side === 'left' ? left + LABEL_WIDTH + 6 : left - 6;
      const elbowX = c.side === 'left' ? centreLeft - 10 : centreLeft + centre.width + 10;
      // Under the element the line comes in level, so it crosses none of its neighbours.
      const points = a.below ? `${fromX},${y} ${elbowX},${y} ${elbowX},${a.y} ${a.x},${a.y}` : `${fromX},${y} ${elbowX},${y} ${a.x},${a.y}`;
      lines.push(`<polyline points="${points}" fill="none" stroke="#3b6fe0" stroke-width="1.4"/>` +
        `<circle cx="${a.x}" cy="${a.y}" r="3.2" fill="#3b6fe0" stroke="#fff" stroke-width="1.2"/>`);
    }
    const svg = `<svg width="${width}" height="${height}" style="position:absolute;left:0;top:0">${lines.join('')}</svg>`;
    win.setContentSize(width, Math.ceil(height));
    await loadPage(win, page(centreAt(PAD) + labels.join('') + svg, height));
    await sleep(300);
    const image = await win.webContents.capturePage();
    fs.writeFileSync(file, image.toPNG());
    console.log(`wrote ${path.relative(ROOT, file)}`);
  } finally {
    await closeWindow(win);
  }
}

async function run() {
  for (const language of LANGUAGES) {
    const callouts = JSON.parse(fs.readFileSync(path.join(__dirname, `callouts.${language}.json`), 'utf8'));
    const widget = await captureWidget(language, callouts.widget.map((c) => c.target));
    const missing = callouts.widget.filter((c) => !widget.rects[c.target]);
    if (missing.length > 0) throw new Error(`not shown in the widget: ${missing.map((c) => c.target).join(', ')}`);
    // In the composed page the widget's targets are the boxes t0, t1...: map them back.
    const boxIds = new Map(Object.keys(widget.rects).map((selector, i) => [selector, `#t${String(i)}`]));
    await compose(widgetCentre(widget), callouts.widget, (c) => boxIds.get(c.target), path.join(OUT, `usage-widget-${language}.png`));
    await compose(trayCentre(), callouts.tray, (c) => c.target, path.join(OUT, `usage-tray-${language}.png`));
  }
}

app.whenReady()
  .then(run)
  .then(() => { app.quit(); })
  .catch((err) => {
    console.error(err);
    app.exit(1);
  });
