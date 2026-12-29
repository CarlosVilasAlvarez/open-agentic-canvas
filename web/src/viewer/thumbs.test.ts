import assert from 'node:assert/strict';
import { test } from 'node:test';

import { pictureRequests, pictureWidth, type PictureState, thumbUrl } from './thumbs.ts';
import { see } from './visibility.ts';

const viewport = { width: 1000, height: 800 };
const frames = [
  { id: 'far', x: 5000, y: 0, width: 390, height: 844 },
  { id: 'side', x: 600, y: 0, width: 390, height: 844 },
  { id: 'centre', x: 300, y: 0, width: 390, height: 844 },
];
const seen = see(frames, { x: 0, y: 0, zoom: 1 }, viewport);
const states = (state: PictureState) => new Map(frames.map((frame) => [frame.id, state]));
const still = { pixelRatio: 1, still: true };
const fresh = (): PictureState => ({ hash: 'h2', has: null, failed: null, loading: false });

void test('small pictures, and those of a moving view, share a width', () => {
  assert.equal(pictureWidth(100, still), 640);
  assert.equal(pictureWidth(239, { pixelRatio: 2, still: true }), 640);
  assert.equal(pictureWidth(900, { pixelRatio: 2, still: false }), 640);
});

void test('the picture of a frame that will run has the pixels of the screen, up to 2000', () => {
  assert.equal(pictureWidth(390, still), 390);
  assert.equal(pictureWidth(652.4, { pixelRatio: 2, still: true }), 1305);
  assert.equal(pictureWidth(3000, { pixelRatio: 2, still: true }), 2000);
});

void test('only frames near the screen are asked for, the centre first', () => {
  const requests = pictureRequests(seen, states(fresh()), still);
  assert.deepEqual(
    requests.map((r) => [r.id, r.width]),
    [
      ['centre', 390],
      ['side', 390],
    ],
  );
});

void test('a picture is replaced only when stale or too small', () => {
  const ask = (state: Partial<PictureState>) =>
    pictureRequests(seen, states({ ...fresh(), ...state }), still).length;
  assert.equal(ask({ has: { hash: 'h2', width: 1280 } }), 0);
  assert.equal(ask({ has: { hash: 'h2', width: 320 } }), 2);
  assert.equal(ask({ has: { hash: 'h1', width: 1280 } }), 2);
  assert.equal(ask({ failed: 'h2' }), 0);
  assert.equal(ask({ loading: true }), 0);
});

void test('while the view moves, only missing pictures are loaded', () => {
  const ask = (state: Partial<PictureState>) =>
    pictureRequests(seen, states({ ...fresh(), ...state }), { pixelRatio: 1, still: false }).length;
  assert.equal(ask({}), 2);
  assert.equal(ask({ has: { hash: 'h2', width: 160 } }), 0);
});

void test('the address names the frame, the width and the build', () => {
  assert.equal(thumbUrl({ id: 'cart', hash: 'ab', width: 320 }), '/view/thumb/cart?w=320&v=ab');
});
