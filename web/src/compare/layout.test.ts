import assert from 'node:assert/strict';
import { test } from 'node:test';

import { GAP, scaleFor, step } from './layout.ts';

const phone = { width: 390, height: 844 };
const page = { width: 1440, height: 5000 };

void test('screens fit whole, at the same scale', () => {
  const room = { width: 1200, height: 600 };
  assert.equal(scaleFor([phone, phone], room), (600 - 2 * GAP) / 844);
});

void test('long pages fit in width only, and scroll', () => {
  assert.equal(scaleFor([page, page], { width: 1512, height: 600 }), (1512 - 3 * GAP) / 2880);
});

void test('nothing is shown larger than it is, nor too small to see', () => {
  assert.equal(scaleFor([phone], { width: 3000, height: 3000 }), 1);
  assert.equal(scaleFor([page, page, page], { width: 390, height: 700 }), 0.2);
});

void test('the arrows go round', () => {
  assert.equal(step(2, 1, 3), 0);
  assert.equal(step(0, -1, 3), 2);
});
