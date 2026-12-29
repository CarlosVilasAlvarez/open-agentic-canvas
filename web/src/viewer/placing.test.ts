import assert from 'node:assert/strict';
import { test } from 'node:test';

import { beside, onScreen } from './placing.ts';

const camera = { x: 10, y: 20, zoom: 0.5 };
const frame = { x: 100, y: 200, width: 390, height: 844 };

void test('a pin stays on its place of the frame at any zoom', () => {
  assert.deepEqual(onScreen({ frame: 'cart', x: 40, y: 60 }, camera, frame), { x: 80, y: 150 });
});

void test('a pin does not leave a frame that has become smaller', () => {
  assert.deepEqual(onScreen({ frame: 'cart', x: 900, y: 9000 }, camera, frame), {
    x: 10 + (100 + 390) / 2,
    y: 20 + (200 + 844) / 2,
  });
});

void test('a note of another page has no place on this one', () => {
  assert.equal(onScreen({ frame: 'cart', x: 0, y: 0 }, camera, undefined), null);
});

const card = { width: 280, height: 160 };
const room = { width: 1000, height: 700 };

void test('the card goes to the right of the pin, level with it', () => {
  assert.deepEqual(beside({ x: 300, y: 200 }, card, room), { x: 336, y: 200 });
});

void test('without room on the right it goes to the left', () => {
  assert.deepEqual(beside({ x: 900, y: 200 }, card, room), { x: 610, y: 200 });
});

void test('it never leaves the screen, however small this is', () => {
  assert.deepEqual(beside({ x: 200, y: 690 }, card, { width: 320, height: 700 }), {
    x: 10,
    y: 530,
  });
  assert.deepEqual(beside({ x: -50, y: -50 }, card, room), { x: 10, y: 10 });
});
