// tests/docsImages.test.ts — the annotated USAGE images (HYP#435): the label layout
// of scripts/docs-images/layout.js and the per-language callout files.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';

// Compiled test: dist/tests/ → project root two levels up.
const ROOT = path.join(__dirname, '..', '..');
const DIR = path.join(ROOT, 'scripts', 'docs-images');

interface Placed { id: string; top: number; height: number; anchorY: number }
interface LayoutModule {
  layoutSide: (items: { id: string; anchorY: number; height: number }[], bounds: { top: number; bottom: number; gap: number }) => { labels: Placed[]; bottom: number };
}
// side is read from JSON, so any string: the test checks it.
interface Callout { id: string; name: string; text: string; target: string; side: string; anchor?: string }
interface CalloutFile { widget: Callout[]; tray: Callout[] }

const { layoutSide } = createRequire(__filename)(path.join(DIR, 'layout.js')) as LayoutModule;

function assertNoOverlap(labels: Placed[], gap: number): void {
  const sorted = [...labels].sort((a, b) => a.top - b.top);
  for (let i = 1; i < sorted.length; i++) {
    const prev = sorted[i - 1];
    const cur = sorted[i];
    if (!prev || !cur) continue;
    assert.ok(cur.top >= prev.top + prev.height + gap - 1e-9, `${cur.id} overlaps ${prev.id}`);
  }
}

test('layoutSide: a label alone is centred on its anchor', () => {
  const { labels } = layoutSide([{ id: 'a', anchorY: 200, height: 40 }], { top: 0, bottom: 500, gap: 8 });
  assert.equal(labels[0]?.top, 180);
});

test('layoutSide: crowded labels keep the order of their anchors and never overlap', () => {
  const items = [
    { id: 'c', anchorY: 104, height: 50 },
    { id: 'a', anchorY: 100, height: 50 },
    { id: 'b', anchorY: 102, height: 50 },
  ];
  const { labels } = layoutSide(items, { top: 0, bottom: 1000, gap: 8 });
  assert.deepEqual(labels.map((l) => l.id), ['a', 'b', 'c']);
  assertNoOverlap(labels, 8);
});

test('layoutSide: labels stay inside the bounds, pushed up from the bottom and down from the top', () => {
  const items = [
    { id: 'top', anchorY: 2, height: 40 },
    { id: 'low1', anchorY: 490, height: 40 },
    { id: 'low2', anchorY: 495, height: 40 },
  ];
  const { labels, bottom } = layoutSide(items, { top: 10, bottom: 500, gap: 8 });
  for (const l of labels) {
    assert.ok(l.top >= 10, `${l.id} above the top`);
    assert.ok(l.top + l.height <= 500, `${l.id} below the bottom`);
  }
  assertNoOverlap(labels, 8);
  assert.equal(bottom, 500);
});

test('layoutSide: labels that cannot fit grow the bottom instead of overlapping', () => {
  const items = Array.from({ length: 5 }, (_, i) => ({ id: `l${String(i)}`, anchorY: 50, height: 40 }));
  const { labels, bottom } = layoutSide(items, { top: 0, bottom: 100, gap: 10 });
  assertNoOverlap(labels, 10);
  assert.equal(bottom, 5 * 40 + 4 * 10);
  assert.ok(labels.every((l) => l.top + l.height <= bottom));
});

const callouts = (lang: string): CalloutFile =>
  JSON.parse(fs.readFileSync(path.join(DIR, `callouts.${lang}.json`), 'utf8')) as CalloutFile;

test('callouts: English and Italian name the same elements, in the same order, on the same side', () => {
  const shape = (f: CalloutFile) => ({
    widget: f.widget.map(({ id, target, side, anchor }) => ({ id, target, side, anchor })),
    tray: f.tray.map(({ id, target, side, anchor }) => ({ id, target, side, anchor })),
  });
  assert.deepEqual(shape(callouts('it')), shape(callouts('en')));
});

test('callouts: every widget callout points to an element of the widget, each one once', () => {
  const html = fs.readFileSync(path.join(ROOT, 'renderer', 'index.html'), 'utf8');
  const { widget } = callouts('en');
  assert.ok(widget.length > 0);
  for (const c of widget) {
    const id = /^#([\w-]+)$/.exec(c.target)?.[1];
    assert.ok(id, `${c.id}: the target must be an #id selector`);
    assert.ok(html.includes(`id="${id}"`), `${c.id}: no element #${id} in renderer/index.html`);
  }
  assert.equal(new Set(widget.map((c) => c.target)).size, widget.length);
});

test('callouts: every text, side and anchor is valid, in both languages', () => {
  for (const lang of ['en', 'it']) {
    for (const c of [...callouts(lang).widget, ...callouts(lang).tray]) {
      assert.ok(c.name.trim() && c.text.trim(), `${lang} ${c.id}: empty name or text`);
      assert.ok(c.side === 'left' || c.side === 'right', `${lang} ${c.id}: side`);
      assert.ok(c.anchor === undefined || c.anchor === 'below', `${lang} ${c.id}: anchor`);
    }
  }
});

// GitHub's heading anchor: lower case, punctuation dropped, spaces to hyphens.
const slug = (heading: string): string =>
  heading.trim().toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, '').replace(/\s/g, '-');

const LINK = /\[([^\]]+)\]\(#([^)]+)\)/g;

test('USAGE: each annotated image is followed by an index of its labels, every link resolving to a section (HYP#436)', () => {
  for (const lang of ['en', 'it']) {
    const file = lang === 'en' ? 'USAGE.md' : 'USAGE.it.md';
    const lines = fs.readFileSync(path.join(ROOT, 'docs', file), 'utf8').split('\n');
    const anchors = new Set(lines.filter((l) => /^#{1,6} /.test(l)).map((l) => slug(l.replace(/^#+ /, ''))));
    for (const l of lines) {
      for (const [, , anchor] of l.matchAll(LINK)) assert.ok(anchor && anchors.has(anchor), `${file}: #${String(anchor)} has no heading`);
    }
    for (const part of ['widget', 'tray'] as const) {
      const image = lines.findIndex((l) => l.includes(`screenshots/usage-${part}-${lang}.png`));
      assert.ok(image >= 0, `${file}: no ${part} image`);
      const index = lines.slice(image + 1).find((l) => l.trim() !== '') ?? '';
      const names = [...index.matchAll(LINK)].map(([, name]) => name);
      assert.deepEqual(names, callouts(lang)[part].map((c) => c.name), `${file}: the ${part} index must list the image's labels, in order`);
    }
  }
});
