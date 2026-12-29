import assert from 'node:assert/strict';
import { test } from 'node:test';

import { between, fit, isCamera, MAX_ZOOM, pan, toScreen, zoomAt } from './camera.ts';

const viewport = { width: 1000, height: 800 };
const insets = { top: 0, side: 0 };

void test('zooming keeps the point under the pointer in place', () => {
  const before = { x: 40, y: -20, zoom: 0.5 };
  const after = zoomAt(before, { x: 300, y: 200 }, 2);
  assert.equal((300 - after.x) / after.zoom, (300 - before.x) / before.zoom);
  assert.equal((200 - after.y) / after.zoom, (200 - before.y) / before.zoom);
});

void test('zoom is clamped and panning moves in screen pixels', () => {
  assert.equal(zoomAt({ x: 0, y: 0, zoom: 1 }, { x: 0, y: 0 }, 100).zoom, MAX_ZOOM);
  assert.deepEqual(pan({ x: 1, y: 2, zoom: 3 }, 10, 20), { x: 11, y: 22, zoom: 3 });
});

void test('fit centres a rectangle without enlarging it past 100%', () => {
  const small = fit({ x: 0, y: 0, width: 100, height: 100 }, viewport, insets);
  assert.deepEqual(small, { x: 450, y: 350, zoom: 1 });
  const big = fit({ x: 0, y: 0, width: 4000, height: 800 }, viewport, insets);
  assert.equal(big.zoom, 0.25);
  assert.equal(toScreen(big, { x: 0, y: 0, width: 4000, height: 800 }).width, 1000);
});

void test('a flight starts and ends on its two cameras', () => {
  const from = { x: 0, y: 0, zoom: 1 };
  const to = { x: -300, y: 100, zoom: 0.25 };
  assert.deepEqual(between(from, to, 0, viewport), from);
  assert.deepEqual(between(from, to, 1, viewport), to);
});

void test('only a finite camera with a positive zoom is restored', () => {
  assert.ok(isCamera({ x: 1, y: 2, zoom: 1 }));
  assert.ok(!isCamera({ x: 1, y: 2, zoom: 0 }));
  assert.ok(!isCamera({ x: 1, y: 'a', zoom: 1 }));
  assert.ok(!isCamera(null));
});
