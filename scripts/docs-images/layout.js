// layout.js - places the labels of one side of an annotated image (#435): each label
// as close as it can to the height of the element it points to, in the order of
// those elements, never overlapping, inside [top, bottom]. Pure, so it is tested
// (tests/docsImages.test.ts).
'use strict';

/**
 * @param {{ id: string, anchorY: number, height: number }[]} items labels with the y of
 *   the point they lead to and their own height
 * @param {{ top: number, bottom: number, gap: number }} bounds the free band and the
 *   space between two labels
 * @returns {{ labels: { id: string, top: number, height: number, anchorY: number }[], bottom: number }}
 *   the labels with their top, in anchor order, and the bottom actually used: larger
 *   than bounds.bottom only when the labels do not fit, so the image grows instead
 */
function layoutSide(items, bounds) {
  const { top, gap } = bounds;
  const labels = [...items]
    .sort((a, b) => a.anchorY - b.anchorY)
    .map((item) => ({ id: item.id, height: item.height, anchorY: item.anchorY, top: item.anchorY - item.height / 2 }));
  const needed = labels.reduce((sum, l) => sum + l.height, 0) + Math.max(0, labels.length - 1) * gap;
  const bottom = Math.max(bounds.bottom, top + needed);

  // Down: no label above the top or over the one before.
  let floor = top;
  for (const label of labels) {
    label.top = Math.max(label.top, floor);
    floor = label.top + label.height + gap;
  }
  // Up: no label below the bottom or over the one after.
  let ceiling = bottom;
  for (let i = labels.length - 1; i >= 0; i--) {
    const label = labels[i];
    label.top = Math.min(label.top, ceiling - label.height);
    ceiling = label.top - gap;
  }
  return { labels, bottom };
}

module.exports = { layoutSide };
