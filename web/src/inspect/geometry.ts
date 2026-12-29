// Arithmetic on boxes in document coordinates.
import type { Box } from './types.ts';

export const round = (value: number): number => Math.round(value * 10) / 10;

export const rounded = ({ x, y, w, h }: Box): Box => ({
  x: round(x),
  y: round(y),
  w: round(w),
  h: round(h),
});

export const right = (box: Box): number => box.x + box.w;
export const bottom = (box: Box): number => box.y + box.h;

/** How much two boxes share in each direction, 0 when they do not meet. */
export function shared(a: Box, b: Box): { w: number; h: number } {
  return {
    w: Math.max(0, Math.min(right(a), right(b)) - Math.max(a.x, b.x)),
    h: Math.max(0, Math.min(bottom(a), bottom(b)) - Math.max(a.y, b.y)),
  };
}

export function intersection(a: Box, b: Box): Box {
  const { w, h } = shared(a, b);
  return { x: Math.max(a.x, b.x), y: Math.max(a.y, b.y), w, h };
}

export const contains = (outer: Box, inner: Box, slack = 1): boolean =>
  inner.x >= outer.x - slack &&
  inner.y >= outer.y - slack &&
  right(inner) <= right(outer) + slack &&
  bottom(inner) <= bottom(outer) + slack;

export const sameBox = (a: Box, b: Box): boolean => contains(a, b, 0.5) && contains(b, a, 0.5);

export function union(a: Box, b: Box): Box {
  const x = Math.min(a.x, b.x);
  const y = Math.min(a.y, b.y);
  return { x, y, w: Math.max(right(a), right(b)) - x, h: Math.max(bottom(a), bottom(b)) - y };
}

/** Whether a circle of this diameter around the middle of a box reaches another box. */
export function circleMeets(box: Box, diameter: number, other: Box): boolean {
  const cx = box.x + box.w / 2;
  const cy = box.y + box.h / 2;
  const dx = Math.max(other.x - cx, 0, cx - right(other));
  const dy = Math.max(other.y - cy, 0, cy - bottom(other));
  return dx * dx + dy * dy < (diameter / 2) ** 2;
}

/** Counts the lines that rectangles of text sit on. */
export function countLines(rects: readonly Box[]): number {
  const tops: number[] = [];
  for (const rect of rects) {
    if (!tops.some((top) => Math.abs(top - rect.y) < rect.h / 2)) {
      tops.push(rect.y);
    }
  }
  return tops.length;
}
