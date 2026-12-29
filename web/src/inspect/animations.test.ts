import assert from 'node:assert/strict';
import { test } from 'node:test';

import { svgMilliseconds } from './animations.ts';

void test('the clock values of SVG are read in milliseconds', () => {
  const values: [string, number][] = [
    ['0:02', 2000],
    ['00:01:30', 90_000],
    ['1:00:00.5', 3_600_500],
    ['02:30.25', 150_250],
    ['1.5s', 1500],
    ['200ms', 200],
    ['2min', 120_000],
    ['1h', 3_600_000],
    [' 3 ', 3000],
    ['.5s', 500],
  ];
  for (const [value, milliseconds] of values) {
    assert.equal(svgMilliseconds(value), milliseconds, value);
  }
});

void test('what is not a clock value counts as nothing', () => {
  for (const value of [null, '', 'indefinite', 'click+2s', '1:75', '1.2.3s']) {
    assert.equal(svgMilliseconds(value), 0, String(value));
  }
});
