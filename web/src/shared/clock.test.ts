import assert from 'node:assert/strict';
import { test } from 'node:test';

import { Clock } from './clock.ts';

/** A page whose time only moves by hand. */
class FakePage {
  time = 0;
  timers = new Map<number, { run: () => void; due: number }>();
  frames: ((time: number) => void)[] = [];
  errors: unknown[] = [];
  #ids = 0;

  now(): number {
    return this.time;
  }

  setTimeout(run: () => void, delay: number): number {
    this.#ids += 1;
    this.timers.set(this.#ids, { run, due: this.time + delay });
    return this.#ids;
  }

  clearTimeout(id: number): void {
    this.timers.delete(id);
  }

  reportError(error: unknown): void {
    this.errors.push(error);
  }

  requestAnimationFrame(run: (time: number) => void): number {
    this.frames.push(run);
    return 0;
  }

  pass(milliseconds: number): void {
    this.time += milliseconds;
    for (const [id, { run, due }] of [...this.timers]) {
      if (due <= this.time && this.timers.delete(id)) {
        run();
      }
    }
    for (const run of this.frames.splice(0)) {
      run(this.time);
    }
  }
}

const setUp = () => {
  const page = new FakePage();
  const clock = new Clock(page);
  const log: string[] = [];
  return { page, clock, log, note: (text: string) => () => log.push(text) };
};

void test('runs timers in order at their time', () => {
  const { page, clock, log, note } = setUp();
  clock.setTimer(note('late'), 200);
  clock.setTimer(note('early'), 100);
  page.pass(100);
  assert.deepEqual(log, ['early']);
  page.pass(100);
  assert.deepEqual(log, ['early', 'late']);
});

void test('a pause holds timers, frames and the time', () => {
  const { page, clock, log, note } = setUp();
  clock.setTimer(note('timer'), 100);
  page.pass(40);
  clock.pause();
  clock.requestFrame(note('frame'));
  page.pass(1000);
  assert.deepEqual(log, []);
  assert.equal(clock.now(), 40);
  clock.resume();
  page.pass(60);
  assert.deepEqual(log, ['timer', 'frame']);
});

void test('half speed takes twice as long', () => {
  const { page, clock, log, note } = setUp();
  clock.setRate(0.5);
  clock.setTimer(note('timer'), 100);
  page.pass(150);
  assert.deepEqual(log, []);
  page.pass(50);
  assert.deepEqual(log, ['timer']);
});

void test('an interval repeats until it is cleared', () => {
  const { page, clock, log, note } = setUp();
  const id = clock.setTimer(note('tick'), 50, true);
  page.pass(50);
  page.pass(50);
  clock.clearTimer(id);
  page.pass(50);
  assert.deepEqual(log, ['tick', 'tick']);
});

void test('advance steps a paused clock frame by frame', () => {
  const { clock, log, note } = setUp();
  clock.pause();
  clock.setTimer(note('timer'), 30);
  clock.requestFrame(note('frame'));
  let ticks = 0;
  clock.advance(50, () => {
    ticks += 1;
  });
  assert.deepEqual(log, ['frame', 'timer']);
  assert.equal(ticks, 3);
  assert.equal(clock.now(), 50);
});

void test('a callback that fails is reported and does not stop the others', () => {
  const { page, clock, log, note } = setUp();
  const fail = () => {
    throw new RangeError('no');
  };
  clock.setTimer(fail, 10);
  clock.setTimer(note('timer'), 10, true);
  clock.requestFrame(fail);
  clock.requestFrame(note('frame'));
  page.pass(10);
  page.pass(10);
  assert.deepEqual(log.sort(), ['frame', 'timer', 'timer']);
  assert.equal(page.errors.length, 2);
});
