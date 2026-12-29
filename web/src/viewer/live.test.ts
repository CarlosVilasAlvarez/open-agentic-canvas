import assert from 'node:assert/strict';
import { test } from 'node:test';

import { DROP_AFTER_MS, type LiveInput, type LiveState, MAX_LIVE, planLive } from './live.ts';
import type { Seen } from './visibility.ts';

const seen = (id: string, distance: number, width = 300, onScreen = true): Seen => ({
  id,
  screen: { x: 0, y: 0, width, height: width * 2 },
  onScreen,
  near: true,
  distance,
});

const input = (over: Partial<LiveInput>): LiveInput => ({
  seen: [],
  mounted: new Map(),
  pictureless: new Set(),
  still: true,
  now: 1000,
  ...over,
});

const running: LiveState = { paused: false, offSince: null };

void test('mounts big enough frames on screen, the closest first and at most twelve', () => {
  const many = Array.from({ length: 20 }, (_, i) => seen(`f${String(i)}`, 20 - i));
  const plan = planLive(input({ seen: [...many, seen('small', 0, 100)] }));
  assert.equal(plan.mount.length, MAX_LIVE);
  assert.equal(plan.mount[0], 'f19');
  assert.ok(!plan.mount.includes('small'));
});

void test('a frame without a picture is live at any size', () => {
  const plan = planLive(input({ seen: [seen('a', 0, 100)], pictureless: new Set(['a']) }));
  assert.deepEqual(plan.mount, ['a']);
});

void test('nothing is mounted while the view moves', () => {
  assert.deepEqual(planLive(input({ seen: [seen('a', 0)], still: false })).mount, []);
});

void test('pauses a frame as it leaves and resumes it when it is back', () => {
  const gone = planLive(
    input({ seen: [seen('a', 0, 300, false)], mounted: new Map([['a', running]]), still: false }),
  );
  assert.deepEqual(gone.pause, ['a']);
  assert.equal(gone.nextDrop, 1000 + DROP_AFTER_MS);
  const back = planLive(
    input({ seen: [seen('a', 0)], mounted: new Map([['a', { paused: true, offSince: 500 }]]) }),
  );
  assert.deepEqual(back.resume, ['a']);
});

void test('drops a frame that has been off screen for ten seconds', () => {
  const plan = planLive(
    input({
      seen: [seen('a', 0, 300, false)],
      mounted: new Map([['a', { paused: true, offSince: 1000 }]]),
      now: 1000 + DROP_AFTER_MS,
    }),
  );
  assert.deepEqual(plan.drop, ['a']);
  assert.equal(plan.nextDrop, null);
});

void test('makes room by dropping the farthest frame nobody chose', () => {
  const chosen = Array.from({ length: MAX_LIVE }, (_, i) => seen(`c${String(i)}`, i));
  const old = [seen('old-near', 100, 100), seen('old-far', 200, 100)];
  const mounted = new Map(old.map((one) => [one.id, running]));
  const plan = planLive(input({ seen: [...chosen, ...old], mounted }));
  assert.deepEqual(plan.drop, ['old-far', 'old-near']);
});
