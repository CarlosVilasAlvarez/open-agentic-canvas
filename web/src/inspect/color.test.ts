import assert from 'node:assert/strict';
import { test } from 'node:test';

import { CLEAR, compose, contrast, hex, over, parseColor, WHITE } from './color.ts';
import type { Color, Layer } from './color.ts';

const black: Color = { r: 0, g: 0, b: 0, a: 1 };
const layer = (value: string, extra: Partial<Layer> = {}): Layer => ({
  color: parseColor(value) ?? CLEAR,
  image: 'none',
  opacity: 1,
  holdsText: true,
  ...extra,
});

void test('parses the forms of computed colors', () => {
  assert.deepEqual(parseColor('rgb(1, 2, 3)'), { r: 1, g: 2, b: 3, a: 1 });
  assert.deepEqual(parseColor('rgba(1, 2, 3, 0.5)'), { r: 1, g: 2, b: 3, a: 0.5 });
  assert.deepEqual(parseColor('color(srgb 1 0 0 / 50%)'), { r: 255, g: 0, b: 0, a: 0.5 });
  assert.equal(parseColor('transparent')?.a, 0);
  assert.equal(parseColor('oklch(0.5 0.1 20)'), null);
});

void test('contrast of black on white is 21', () => {
  assert.equal(Math.round(contrast(black, WHITE)), 21);
});

void test('a half transparent black over white is grey', () => {
  assert.equal(hex(over({ ...black, a: 0.5 }, WHITE)), '#808080');
});

void test('composes backgrounds through ancestors', () => {
  const painted = compose(black, [layer('rgba(0, 0, 0, 0)'), layer('rgb(255, 0, 0)')]);
  assert.ok('back' in painted);
  assert.equal(hex(painted.back), '#ff0000');
});

void test('opacity of a holder fades text and background together', () => {
  const painted = compose(black, [
    layer('rgb(0, 0, 255)', { opacity: 0.5 }),
    layer('rgb(255, 255, 255)'),
  ]);
  assert.ok('back' in painted);
  assert.equal(hex(painted.back), '#8080ff');
  assert.equal(hex(painted.text), '#808080');
});

void test('an image with nothing before it is unknown, a backdrop hides it', () => {
  const image = layer('rgba(0, 0, 0, 0)', { image: 'image' });
  assert.deepEqual(compose(black, [image]), { unknown: 'image' });
  assert.ok('back' in compose(black, [layer('rgb(255, 255, 255)'), image]));
});
