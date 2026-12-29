import assert from 'node:assert/strict';
import { test } from 'node:test';

import { decay, speedOf } from './throw.ts';

void test('the speed of a throw is that of its last moments', () => {
  const samples = [
    { at: 0, time: 0 },
    { at: 500, time: 200 },
    { at: 520, time: 220 },
    { at: 560, time: 260 },
  ];
  assert.equal(speedOf(samples, 260), 1);
});

void test('letting go after standing still throws nothing', () => {
  const samples = [
    { at: 0, time: 0 },
    { at: 90, time: 30 },
  ];
  assert.equal(speedOf(samples, 400), 0);
  assert.equal(speedOf([], 0), 0);
});

void test('a throw goes equally far in one step or in many', () => {
  const whole = decay(2, 100);
  const half = decay(2, 50);
  const rest = decay(half.speed, 50);
  assert.ok(Math.abs(whole.distance - half.distance - rest.distance) < 1e-9);
  assert.ok(Math.abs(whole.speed - rest.speed) < 1e-9);
});
