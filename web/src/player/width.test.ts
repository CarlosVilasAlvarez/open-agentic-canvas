import assert from 'node:assert/strict';
import { test } from 'node:test';

import { widthAfterDrag, widthAfterKey } from './width.ts';

void test('the edge follows the hand, whatever the scale', () => {
  assert.equal(widthAfterDrag(800, 50, 1), 900);
  assert.equal(widthAfterDrag(800, -50, 0.5), 600);
});

void test('a design is never narrower or wider than a screen can be', () => {
  assert.equal(widthAfterDrag(300, -500, 1), 280);
  assert.equal(widthAfterDrag(3000, 5000, 1), 3840);
});

void test('the arrows move the edge, further with shift, and other keys do nothing', () => {
  assert.equal(widthAfterKey('ArrowRight', false, 390), 400);
  assert.equal(widthAfterKey('ArrowLeft', true, 390), 290);
  assert.equal(widthAfterKey('Home', false, 390), 280);
  assert.equal(widthAfterKey('Tab', false, 390), undefined);
});
