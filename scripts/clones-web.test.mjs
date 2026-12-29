// Run via `make test-unit`.

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { tokenize } from './clones-web.mjs';

/** The shapes of the tokens of each function of `source`, by name. */
const shapesOf = (source) =>
  Object.fromEntries(
    tokenize('a.tsx', source).functions.map(({ name, tokens }) => [
      name,
      tokens.map(({ shape }) => shape).join(' '),
    ]),
  );

test('names, literals, comments and separators do not change the shape', () => {
  const { first, second } = shapesOf(`
    function first() { const total = 1; print(total, 'a'); }
    function second() {
      /** Another comment. */
      const sum = 2
      show(sum, 'b')
    }`);

  assert.equal(first, 'function name ( ) { const name = literal name ( name literal ) }');
  assert.equal(second, first);
});

test('a token keeps its name and line', () => {
  const [{ tokens }] = tokenize('a.ts', 'function f() {\n  a();\n  b();\n}').functions;

  assert.deepEqual(
    tokens.find(({ name }) => name === 'b'),
    { shape: 'name', name: 'b', line: 3 },
  );
});

test('templates are compared word by word', () => {
  const { f } = shapesOf('function f() { const a = `one two ${b} three`; go(a); }');

  assert.match(f, /` one two \$ \{ name \} three `/);
});

test('functions that only delegate are left out', () => {
  const source = `
    const arrow = (x) => run(x);
    const result = () => { return run(1); };
    const empty = () => {};
    const markup = () => <a href="b">c</a>;
    const closure = () => run(() => { a(); b(); });
    const logic = () => { a(); b(); };`;

  assert.deepEqual(Object.keys(shapesOf(source)), ['markup', 'closure', 'logic']);
});

test('plain fields are left out and computed ones are not', () => {
  const { plain, computed } = shapesOf(`
    function plain() { a(); b({ x, y: z.w, v: null }); }
    function computed() { a(); b({ x: f(y) }); }`);

  assert.equal(plain, 'function name ( ) { name ( ) name ( { } ) }');
  assert.match(computed, /\{ name : name \( name \) \}/);
});
