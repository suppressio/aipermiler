import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

// style.css is copied next to the compiled test by scripts/copy-assets.js.
const css = readFileSync(new URL('./style.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

/** Property names declared in every `@keyframes` block, by animation name. */
function keyframeProperties(source: string): Map<string, Set<string>> {
  const result = new Map<string, Set<string>>();
  for (const match of source.matchAll(/@keyframes\s+([\w-]+)\s*\{/g)) {
    let depth = 1;
    let end = match.index + match[0].length;
    while (depth > 0 && end < source.length) {
      if (source[end] === '{') depth++;
      else if (source[end] === '}') depth--;
      end++;
    }
    const body = source.slice(match.index + match[0].length, end - 1);
    const props = new Set([...body.matchAll(/([\w-]+)\s*:/g)].map((m) => m[1] ?? ''));
    result.set(match[1] ?? '', props);
  }
  return result;
}

test('keyframes animate only opacity/transform, so the compositor never repaints text (#447)', () => {
  const keyframes = keyframeProperties(css);
  assert.ok(keyframes.has('alarm-pulse'));
  for (const [name, props] of keyframes) {
    assert.deepEqual([...props].filter((p) => p !== 'opacity' && p !== 'transform'), [], name);
  }
});
