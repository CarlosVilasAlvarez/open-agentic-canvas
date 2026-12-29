// Run via `make test-unit`.

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { compare, findClones, lowerBaseline, MAX_GAP, MIN_TOKENS } from './clones.mjs';

/** Tokens no other call repeats, unless it gets the same `seed`. Every fourth one is a name. */
const code = (seed, length, rename = (name) => name) =>
  Array.from({ length }, (_, index) =>
    index % 4 === 0
      ? { shape: 'name', name: rename(`${seed}${index % 12}`), line: index + 1 }
      : { shape: `${seed}-${index}`, line: index + 1 },
  );
/** Tokens that equal no other, so they never lengthen a match. */
const noise = (length) =>
  Array.from({ length }, (_, index) => ({ shape: `noise-${index}`, line: 1 }));
const file = (path, ...functions) => ({
  path,
  functions: functions.map((tokens, index) => ({ name: `f${index}`, tokens })),
});

test('a copy is found, with its place in both files', () => {
  const [clone, ...others] = findClones([
    file('a.go', [...code('x', 30), ...code('copied', 120)]),
    file('b.go', [...code('copied', 120), ...code('y', 30)]),
  ]);

  assert.deepEqual(others, []);
  assert.equal(clone.tokens, 120);
  assert.deepEqual(clone.sides, [
    { path: 'a.go', from: 1, to: 120, functions: ['f0'] },
    { path: 'b.go', from: 1, to: 120, functions: ['f0'] },
  ]);
});

test('code shorter than the limit is not a clone', () => {
  const shared = code('copied', MIN_TOKENS - 1);

  assert.deepEqual(findClones([file('a.go', shared), file('b.go', shared)]), []);
});

test('renaming does not hide a copy', () => {
  const renamed = code('copied', 120, (name) => `exam${name}`);

  assert.equal(findClones([file('a.go', code('copied', 120)), file('b.go', renamed)]).length, 1);
});

test('code that only looks alike is not a copy: its names do not correspond', () => {
  let next = 0;
  const unrelated = code('copied', 120, () => `name${(next += 1)}`);

  assert.deepEqual(findClones([file('a.go', code('copied', 120)), file('b.go', unrelated)]), []);
});

test('small edits do not hide a copy', () => {
  const copied = code('copied', 120);
  const edited = [
    ...copied.slice(0, 40),
    ...noise(MAX_GAP),
    ...copied.slice(40, 80),
    ...copied.slice(85),
  ];

  const [clone] = findClones([file('a.go', copied), file('b.go', edited)]);

  assert.equal(clone.tokens, 115);
});

test('code that differs in more than that is not joined', () => {
  const copied = code('copied', 120);
  const edited = [...copied.slice(0, 60), ...noise(MAX_GAP + 1), ...copied.slice(60)];

  assert.deepEqual(findClones([file('a.go', copied), file('b.go', edited)]), []);
});

test('splitting the copy into functions does not hide it', () => {
  const copied = code('copied', 120);
  const header = () => code('header', 5);
  const split = [
    copied.slice(0, 40),
    [...header(), ...copied.slice(40, 80)],
    [...header(), ...copied.slice(80)],
  ];

  const [clone] = findClones([file('a.go', copied), file('b.go', ...split)]);

  assert.equal(clone.tokens, 120);
  assert.deepEqual(clone.sides[1].functions, ['f0', 'f1', 'f2']);
});

test('a copy inside the same file is found', () => {
  const copied = code('copied', 120);

  const clones = findClones([file('a.go', copied, code('other', 50), copied)]);

  assert.deepEqual(
    clones.map(({ sides }) => sides.map(({ functions }) => functions)),
    [[['f0'], ['f2']]],
  );
});

test('a list of similar lines is not a copy of itself', () => {
  const line = code('line', 12);

  assert.deepEqual(findClones([file('a.go', Array.from({ length: 12 }, () => line).flat())]), []);
});

const clone = (tokens, ...paths) => ({ tokens, sides: paths.map((path) => ({ path })) });

test('a new copy fails and the known ones may stay', () => {
  const result = compare([clone(120, 'a', 'b'), clone(150, 'a', 'c')], { 'a | b': 120 });

  assert.deepEqual(
    result.grown.map(({ files, before }) => [files, before]),
    [['a | c', 0]],
  );
  assert.deepEqual(result.improved, []);
});

test('the copies between two files count together, in any order', () => {
  const clones = [clone(120, 'a', 'b'), clone(110, 'b', 'a')];

  assert.deepEqual(compare(clones, { 'a | b': 230 }), { grown: [], improved: [] });
  assert.equal(compare(clones, { 'a | b': 229 }).grown[0].tokens, 230);
});

test('copies inside one file have the file as their key', () => {
  assert.equal(compare([clone(120, 'a', 'a')], {}).grown[0].files, 'a');
});

test('the baseline only goes down', () => {
  const baseline = { 'a | b': 300, 'a | c': 120, d: 100 };
  const { improved } = compare([clone(200, 'a', 'b'), clone(500, 'd', 'd')], baseline);

  assert.deepEqual(lowerBaseline(baseline, improved), { 'a | b': 200, d: 100 });
});
