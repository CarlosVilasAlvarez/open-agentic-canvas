// Run via `make test-unit`.

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { compare, lowerBaseline, measure } from './complexity.mjs';

const fn = (name, overrides = {}) => ({
  id: name,
  name,
  path: 'a.go',
  line: 1,
  own: 0,
  nestable: 0,
  width: 1,
  references: [],
  ...overrides,
});
const uses = (...names) => names.map((to) => ({ to, nesting: 0 }));
const measureAll = (functions, rest = {}) => {
  const measured = measure({ functions, outside: [], dynamic: [], ...rest });
  return Object.fromEntries(measured.map((entry) => [entry.name, entry]));
};

test('a helper that exchanges many values with its only user counts as part of it', () => {
  const { host, part } = measureAll([
    fn('host', { own: 10, references: uses('part') }),
    fn('part', { own: 9, width: 4 }),
  ]);

  assert.equal(host.complexity, 19);
  assert.equal(part.isFragment, true);
});

test('a helper with a narrow interface does not, but the total includes it', () => {
  const { host, part } = measureAll([
    fn('host', { own: 10, references: uses('part') }),
    fn('part', { own: 9, width: 3 }),
  ]);

  assert.equal(host.complexity, 10);
  assert.equal(host.total, 19);
  assert.equal(part.isFragment, false);
});

test('a helper in another directory counts only in the total', () => {
  const { host } = measureAll([
    fn('host', { own: 10, references: uses('part') }),
    fn('part', { own: 9, width: 4, path: 'b/b.go' }),
  ]);

  assert.deepEqual([host.complexity, host.total], [10, 19]);
});

test('a fragment costs what it would cost written back where it is used', () => {
  const { host } = measureAll([
    fn('host', { own: 3, references: [{ to: 'part', nesting: 2 }] }),
    fn('part', { own: 4, nestable: 3, width: 4 }),
  ]);

  assert.equal(host.complexity, 3 + 4 + 2 * 3);
});

test('fragments of fragments count too', () => {
  const { host } = measureAll([
    fn('host', { own: 6, references: uses('part') }),
    fn('part', { own: 6, width: 5, references: uses('smaller') }),
    fn('smaller', { own: 6, width: 5 }),
  ]);

  assert.equal(host.complexity, 18);
});

test('a helper with two users belongs to neither', () => {
  const { a, b } = measureAll([
    fn('a', { own: 5, references: uses('shared') }),
    fn('b', { own: 5, references: uses('shared') }),
    fn('shared', { own: 9, width: 6 }),
  ]);

  assert.deepEqual([a.complexity, a.total, b.total], [5, 5, 5]);
});

test('using a fragment twice from the same function does not make it shared', () => {
  const { host } = measureAll([
    fn('host', { own: 10, references: uses('part', 'part') }),
    fn('part', { own: 9, width: 4 }),
  ]);

  assert.equal(host.complexity, 19);
});

test('a function used outside any function, or through an interface, belongs to nobody', () => {
  const functions = [
    fn('host', { own: 10, references: uses('listed', 'T.Run') }),
    fn('listed', { own: 9, width: 4 }),
    fn('T.Run', { own: 9, width: 4 }),
  ];

  const { host } = measureAll(functions, {
    outside: [{ to: 'listed', path: 'a.go' }],
    dynamic: ['Run'],
  });

  assert.equal(host.total, 10);
});

test('recursion costs one and does not count as a user', () => {
  const { host, part } = measureAll([
    fn('host', { own: 2, references: uses('part') }),
    fn('part', { own: 3, width: 4, references: uses('part', 'part') }),
  ]);

  assert.deepEqual([part.complexity, host.complexity], [4, 6]);
});

test('mutually recursive helpers are counted once', () => {
  const { a } = measureAll([
    fn('a', { own: 2, references: uses('b') }),
    fn('b', { own: 3, width: 4, references: uses('a') }),
  ]);

  assert.equal(a.total, 5);
});

test('functions with the same name in a file get different keys', () => {
  const measured = measure({
    functions: [fn('x', { id: '1' }), fn('x', { id: '2' })],
    outside: [],
    dynamic: [],
  });

  assert.deepEqual(
    measured.map(({ key }) => key),
    ['a.go x', 'a.go x #2'],
  );
});

const entry = (complexity, total = complexity, overrides = {}) => ({
  key: 'a.go f',
  name: 'f',
  complexity,
  total,
  isFragment: false,
  ...overrides,
});
const names = (result) => Object.keys(result).filter((kind) => result[kind].length > 0);

test('a new function passes at the limit and fails over it', () => {
  assert.deepEqual(names(compare([entry(15)], {})), []);
  assert.deepEqual(names(compare([entry(16)], {})), ['over']);
});

test('a fragment over the limit is reported through its user only', () => {
  assert.deepEqual(names(compare([entry(16, 16, { isFragment: true })], {})), []);
});

const BASELINE = { 'a.go f': { complexity: 40, total: 50 } };

test('a function of the baseline may stay as it is, or use new helpers', () => {
  assert.deepEqual(names(compare([entry(40, 50)], BASELINE)), []);
  assert.deepEqual(names(compare([entry(40, 70)], BASELINE)), []);
});

test('a function of the baseline cannot grow', () => {
  assert.deepEqual(names(compare([entry(41, 51)], BASELINE)), ['grown']);
});

test('splitting a function of the baseline is no improvement', () => {
  const { moved } = compare([entry(8, 50)], BASELINE);

  assert.equal(moved.length, 1);
  assert.equal(moved[0].allowed, 25);
  assert.deepEqual(names(compare([entry(8, 26)], BASELINE)), ['moved']);
});

test('removing the excess takes a function out of the baseline', () => {
  const { improved } = compare([entry(8, 25)], BASELINE);

  assert.deepEqual(improved, [{ key: 'a.go f', entry: undefined }]);
  assert.deepEqual(lowerBaseline(BASELINE, improved), {});
});

test('a partial improvement lowers the entry', () => {
  const { improved } = compare([entry(30, 40)], BASELINE);

  assert.deepEqual(lowerBaseline(BASELINE, improved), {
    'a.go f': { complexity: 30, total: 40 },
  });
});

test('a function that no longer exists leaves the baseline', () => {
  assert.deepEqual(lowerBaseline(BASELINE, compare([], BASELINE).improved), {});
});
