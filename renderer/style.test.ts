import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

// AGENTS.md: animations change only opacity/transform, which the compositor applies to an
// already painted layer. Anything else (color, text-shadow, filter…) repaints on every frame,
// in software here (HYP#447: the alarm blink cost ~130 ms of CPU every 10 s).
const ALLOWED = new Set(['opacity', 'transform', 'animation-timing-function']);

function keyframeBlocks(css: string): { name: string; body: string }[] {
  const blocks: { name: string; body: string }[] = [];
  const start = /@keyframes\s+([\w-]+)\s*\{/g;
  for (let match = start.exec(css); match; match = start.exec(css)) {
    let depth = 1;
    let index = start.lastIndex;
    while (depth > 0 && index < css.length) {
      if (css[index] === '{') depth++;
      else if (css[index] === '}') depth--;
      index++;
    }
    blocks.push({ name: match[1] ?? '', body: css.slice(start.lastIndex, index - 1) });
  }
  return blocks;
}

test('style.css: every @keyframes animates only opacity/transform', () => {
  const css = readFileSync(new URL('./style.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  const blocks = keyframeBlocks(css);
  assert.ok(blocks.length > 0);
  for (const { name, body } of blocks) {
    const properties = Array.from(body.matchAll(/([\w-]+)\s*:/g), (m) => m[1] ?? '');
    assert.ok(properties.length > 0, `@keyframes ${name} declares nothing`);
    for (const property of properties) assert.ok(ALLOWED.has(property), `@keyframes ${name} animates ${property}`);
  }
});

test('style.css: a stale main value (dimmed to show it is old) never takes part in the alarm blink', () => {
  const css = readFileSync(new URL('./style.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  const selectors = Array.from(css.matchAll(/([^{}]+)\{/g), (m) => m[1] ?? '').flatMap((list) => list.split(/,(?![^(]*\))/));
  const pulsed = selectors.filter((s) => s.includes('alarm-pulse') && s.includes('.severity-warning'));
  assert.ok(pulsed.length > 0);
  for (const selector of pulsed) assert.match(selector, /:not\([^)]*\.stale/, selector.trim());
});

test('style.css: the trend arrows are always shown and move only with the animations on (#477)', () => {
  const css = readFileSync(new URL('./style.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  const rules = Array.from(css.matchAll(/([^{}]+)\{([^{}]*)\}/g), (m) => ({ selector: (m[1] ?? '').trim(), body: m[2] ?? '' }))
    .filter(({ selector }) => selector.includes('.gauge-flow'));
  assert.ok(rules.length > 0);
  for (const { selector, body } of rules) {
    assert.doesNotMatch(body, /display:\s*none|visibility:\s*hidden/, `${selector} hides the arrows`);
  }
  const moving = rules.filter(({ body }) => /animation:(?!\s*none)/.test(body));
  assert.deepEqual(moving.map(({ selector }) => selector), ['.motion-effects .gauge-flow']);
});
