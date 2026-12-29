import assert from 'node:assert/strict';
import { test } from 'node:test';

import { Clock } from '../shared/clock.ts';
import type { FlowStep } from '../shared/messages.ts';
import { Director, readingTime } from './director.ts';
import type { Stage, Status } from './director.ts';

/** A stage that writes down what it is told, and a clock moved by the test. */
function setUp(steps: FlowStep[], failures: Record<string, string> = {}) {
  const log: string[] = [];
  const stage: Stage = {
    restart: () => {
      log.push('restart');
      return Promise.resolve();
    },
    perform: ({ tap = '' }) => {
      log.push(tap);
      return Promise.resolve(failures[tap] ?? '');
    },
    pause: () => log.push('pause'),
    resume: () => undefined,
    setRate: () => undefined,
    leavePointer: () => undefined,
  };
  let now = 0;
  const pending = new Map<number, { run: () => void; due: number }>();
  let ids = 0;
  const clock = new Clock({
    now: () => now,
    setTimeout: (run, delay) => {
      ids += 1;
      pending.set(ids, { run, due: now + delay });
      return ids;
    },
    clearTimeout: (id) => pending.delete(id),
    requestAnimationFrame: () => 0,
    reportError: (error) => {
      throw error;
    },
  });
  const flush = () => new Promise((resolve) => setImmediate(resolve));
  const pass = async (milliseconds: number) => {
    for (const end = now + milliseconds; now < end; now += 10) {
      for (const [id, { run, due }] of [...pending]) {
        if (due <= now && pending.delete(id)) run();
      }
      await flush();
    }
  };
  const seen: Status[] = [];
  const director = new Director(steps, stage, clock, (status) => seen.push(status));
  return { director, log, pass, status: () => seen.at(-1) };
}

const steps: FlowStep[] = [{ note: 'Look' }, { tap: 'a' }, { tap: 'b', note: 'Then b' }];

void test('plays every step and ends', async () => {
  const { director, log, pass, status } = setUp(steps);
  void director.start();
  await pass(20);
  assert.deepEqual(status(), { mode: 'playing', index: 0, note: 'Look' });
  await pass(10_000);
  assert.deepEqual(log, ['restart', 'a', 'b']);
  assert.equal(status()?.mode, 'ended');
});

void test('holds in the middle of a step and goes on from there', async () => {
  const { director, log, pass, status } = setUp(steps);
  void director.start();
  await pass(100);
  void director.toggle();
  await pass(10_000);
  assert.deepEqual([status()?.mode, status()?.index], ['paused', 0]);
  void director.toggle();
  await pass(10_000);
  assert.deepEqual(log, ['restart', 'pause', 'a', 'b']);
});

void test('steps forward one at a time while paused', async () => {
  const { director, log, pass, status } = setUp(steps);
  void director.start(1, 1);
  await pass(100);
  assert.deepEqual([status()?.mode, status()?.index], ['paused', 1]);
  void director.next();
  await pass(5000);
  assert.deepEqual([status()?.mode, status()?.index], ['paused', 2]);
  assert.deepEqual(
    log.filter((entry) => entry !== 'pause'),
    ['restart', 'a'],
  );
  void director.next();
  await pass(5000);
  assert.equal(status()?.mode, 'ended');
});

void test('goes back by doing the steps before again, quickly', async () => {
  const { director, log, pass, status } = setUp(steps);
  void director.start();
  await pass(10_000);
  void director.previous();
  await pass(200);
  assert.deepEqual([status()?.mode, status()?.index], ['paused', 2]);
  assert.deepEqual(log.slice(-3), ['restart', 'a', 'pause']);
});

void test('stops where a step fails and says why', async () => {
  const { director, log, pass, status } = setUp(steps, { a: '"a" is not visible' });
  void director.start();
  await pass(10_000);
  assert.deepEqual(status(), { mode: 'failed', index: 1, note: '"a" is not visible' });
  assert.ok(!log.includes('b'));
});

void test('gives the prototype to the person, and takes it back where it was', async () => {
  const { director, log, pass, status } = setUp(steps);
  void director.start();
  await pass(2700);
  director.takeOver();
  const index = status()?.index;
  await pass(10_000);
  assert.equal(status()?.mode, 'taken');
  assert.ok(!log.includes('b'));
  void director.toggle();
  await pass(100);
  assert.deepEqual([status()?.mode, status()?.index], ['playing', index]);
  assert.equal(log.filter((entry) => entry === 'restart').length, 2);
});

void test('a prototype without steps belongs to the person at once', async () => {
  const { director, pass, status } = setUp([]);
  void director.start();
  await pass(100);
  assert.equal(status()?.mode, 'taken');
});

void test('longer notes stay longer', () => {
  assert.equal(readingTime(''), 0);
  assert.ok(readingTime('x'.repeat(100)) > readingTime('short'));
});

void test('two quick goes back are two steps back', async () => {
  const { director, pass, status } = setUp(steps);
  void director.start();
  await pass(10_000);
  void director.previous();
  void director.previous();
  await pass(1000);
  assert.deepEqual([status()?.mode, status()?.index], ['paused', 1]);
  void director.previous();
  void director.next();
  await pass(10_000);
  assert.deepEqual([status()?.mode, status()?.index], ['paused', 1]);
});
