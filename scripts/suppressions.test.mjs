// Run via `make test-unit`.

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { findSuppressions, SuppressionParseError } from './suppressions.mjs';

const keysOf = (path, source) => findSuppressions(path, source).map((entry) => entry.key);

const GO_CASES = [
  ['bare nolint', 'x := 1 //nolint', ['nolint (all linters)']],
  ['nolint with space', 'x := 1 // nolint', ['nolint (all linters)']],
  ['nolint all', 'x := 1 //nolint:all', ['nolint (all linters)']],
  ['one linter', 'x := 1 //nolint:revive', ['nolint:revive']],
  ['several linters', 'x := 1 //nolint:a,b // why', ['nolint:a', 'nolint:b']],
  ['space after colon', 'x := 1 //nolint: a', ['nolint:a']],
  ['space after comma', 'x := 1 //nolint:a, b // why', ['nolint:a', 'nolint:b']],
  ['extra slashes', 'x := 1 ////nolint:a', ['nolint:a']],
  ['no colon', 'x := 1 //nolint a', ['nolint (all linters)']],
  ['explanation only', 'x := 1 //nolint // why', ['nolint (all linters)']],
  ['prose nolintfoo', '// nolintfoo', []],
  ['prose mention', '// see nolint docs', []],
  [
    'lint:ignore',
    '//lint:ignore SA1000,ST1003 reason',
    ['lint:ignore SA1000', 'lint:ignore ST1003'],
  ],
  ['lint:file-ignore', '//lint:file-ignore U1000 reason', ['lint:file-ignore U1000']],
  ['nosec rules', 'x() // #nosec G101 G102 -- why', ['nosec G101', 'nosec G102']],
  ['bare nosec', 'x() // #nosec', ['nosec (all rules)']],
  ['nosec in block', 'x() /* #nosec G104 */', ['nosec G104']],
  ['revive bare', '//revive:disable', ['revive:disable (all rules)']],
  ['revive rule', '//revive:disable:exported', ['revive:disable exported']],
  ['revive line', '//revive:disable-line:var-naming', ['revive:disable-line var-naming']],
  ['revive next line', '//revive:disable-next-line', ['revive:disable-next-line (all rules)']],
  ['revive enable', '//revive:enable', []],
  ['in string', 'a := "//nolint:foo #nosec"', []],
  ['in raw string', 'a := `\n//nolint\n// #nosec`', []],
  ['in rune then comment', "a := '\"' //nolint:x", ['nolint:x']],
  ['after string', 'a := "x" // nolint:y', ['nolint:y']],
];

for (const [name, source, expected] of GO_CASES) {
  test(`go: ${name}`, () => {
    assert.deepEqual(keysOf('a.go', `package a\n${source}\n`), expected);
  });
}

test('go: reports 1-based line and trimmed text', () => {
  const [found] = findSuppressions('a.go', 'package a\n\n\tx() //nolint:a\n');
  assert.deepEqual(found, { key: 'nolint:a', path: 'a.go', line: 3, text: 'x() //nolint:a' });
});

const TS_CASES = [
  ['disable-next-line', '// eslint-disable-next-line a/b\nf();', ['eslint-disable-next-line a/b']],
  ['disable-line', 'f(); // eslint-disable-line', ['eslint-disable-line (all rules)']],
  [
    'several rules',
    '// eslint-disable-next-line a, b',
    ['eslint-disable-next-line a', 'eslint-disable-next-line b'],
  ],
  [
    'description stripped',
    '// eslint-disable-next-line a -- because b',
    ['eslint-disable-next-line a'],
  ],
  [
    'description only',
    '// eslint-disable-next-line -- because',
    ['eslint-disable-next-line (all rules)'],
  ],
  ['block disable', '/* eslint-disable a */', ['eslint-disable a']],
  ['bare block disable', '/* eslint-disable */', ['eslint-disable (all rules)']],
  [
    'multi-line rule list',
    '/* eslint-disable\n  a,\n  b\n*/',
    ['eslint-disable a', 'eslint-disable b'],
  ],
  ['line comment plain disable is no directive', '// eslint-disable a', []],
  ['multi-line next-line', '/* eslint-disable-next-line\n a\n*/', ['eslint-disable-next-line a']],
  ['multi-line block disable-line is no directive', '/* eslint-disable-line\na */', []],
  ['eslint-enable', '/* eslint-enable */', []],
  [
    'inline config off',
    '/* eslint a: "off", b: 0, c: "error", d/e: [0, "x"], f: [2] */',
    ['eslint inline off a', 'eslint inline off b', 'eslint inline off d/e'],
  ],
  ['@ts-ignore', '// @ts-ignore\nf();', ['@ts-ignore']],
  ['@ts-expect-error in block', '/* @ts-expect-error */', ['@ts-expect-error']],
  ['@ts-nocheck with stars', '/**\n * @ts-nocheck\n */', ['@ts-nocheck']],
  ['@ts-ignore on the last line', '/* why\n * @ts-ignore */\nf();', ['@ts-ignore']],
  ['@ts-ignore with a suffix', '// @ts-ignored\nf();', ['@ts-ignore']],
  ['@ts- mid-comment', '// see @ts-ignore docs', []],
  ['knip @public', '/** @public */\nexport const a = 1;', ['@public']],
  ['knip tag in a line comment', '// @internal\nexport const a = 1;', ['@internal']],
  ['knip tag mid-comment', '/**\n * Kept.\n * why: @beta\n */\nexport const a = 1;', ['@beta']],
  ['several knip tags', '/** @alias @public @alias */\nexport const a = 1;', ['@alias', '@public']],
  ['longer tag is no knip tag', '/** @publicApi @internals */', []],
  ['knip tag in string', 'const a = "@public";', []],
  ['decorator is no knip tag', '@internal\nclass A {}', []],
  ['explicit any', 'let a: any;', ['any']],
  ['any in prose', '// any value works\n/* any */\nlet a = 1;', []],
  ['any inside generics', 'let a: Array<any>;', ['any']],
  ['as unknown as', 'const a = b as unknown as string;', ['as unknown as']],
  ['angle assertion', 'const a = <string>(<unknown>b);', ['as unknown as']],
  ['as any as reports only any', 'const a = b as any as string;', ['any']],
  ['single assertion', 'const a = b as unknown;', []],
  ['directive in string', 'const a = "// eslint-disable-next-line a @ts-ignore";', []],
  ['directive in template', 'const a = `\n// eslint-disable\n@ts-ignore`;', []],
  ['directive in regex', 'const a = /\\/\\/ eslint-disable/;', []],
];

for (const [name, source, expected] of TS_CASES) {
  test(`ts: ${name}`, () => {
    assert.deepEqual(keysOf('a.ts', source).sort(), [...expected].sort());
  });
}

test('tsx: directive in JSX text is not reported, in a JSX comment it is', () => {
  const source = 'const a = <p>// eslint-disable-next-line a @ts-ignore</p>;';
  assert.deepEqual(keysOf('a.tsx', source), []);
  assert.deepEqual(keysOf('a.jsx', 'const a = <p>{/* eslint-disable-next-line a */}</p>;'), [
    'eslint-disable-next-line a',
  ]);
});

test('ts: angle assertions parse in .ts but JSX parses in .tsx', () => {
  assert.deepEqual(keysOf('a.mts', 'const a = <any>b;'), ['any']);
  assert.deepEqual(keysOf('a.js', 'const a = <p/>; // eslint-disable-line x'), [
    'eslint-disable-line x',
  ]);
});

test('ts: reports the line of the suppression', () => {
  const [found] = findSuppressions('a.ts', 'const a = 1;\n  let b: any;\n');
  assert.deepEqual(found, { key: 'any', path: 'a.ts', line: 2, text: 'let b: any;' });
});

test('unsupported extensions yield nothing', () => {
  assert.deepEqual(findSuppressions('a.md', '//nolint\n// eslint-disable'), []);
});

test('an unparsable file throws a named error that names the path', () => {
  assert.throws(
    () => findSuppressions('src/broken.ts', 'const = ;'),
    (error) => error instanceof SuppressionParseError && error.message.includes('src/broken.ts'),
  );
});
