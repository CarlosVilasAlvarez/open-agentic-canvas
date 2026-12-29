// Run via `make test-unit`.

import assert from 'node:assert/strict';
import { test } from 'node:test';

import ts from 'typescript';

import { measureProgram } from './complexity-web.mjs';

/** Measures one module per entry of `sources` and returns its functions by name. */
function measureSources(sources) {
  const options = {
    target: ts.ScriptTarget.ESNext,
    module: ts.ModuleKind.ESNext,
    moduleResolution: ts.ModuleResolutionKind.Bundler,
    jsx: ts.JsxEmit.Preserve,
    strict: true,
    noLib: true,
    types: [],
  };
  const host = ts.createCompilerHost(options);
  const files = new Map(
    Object.entries(sources).map(([path, text]) => [
      `/${path}`,
      ts.createSourceFile(`/${path}`, text, options.target, true),
    ]),
  );
  host.getSourceFile = (path) => files.get(path);
  host.fileExists = (path) => files.has(path);
  host.readFile = (path) => files.get(path)?.text;
  const program = ts.createProgram([...files.keys()], options, host);
  const facts = measureProgram(program, [...files.values()], (file) => file.fileName.slice(1));
  const nameOf = new Map(facts.functions.map(({ id, name }) => [id, name]));
  return {
    ...Object.fromEntries(
      facts.functions.map((fn) => [
        fn.name,
        { ...fn, uses: fn.references.map(({ to, nesting }) => [nameOf.get(to), nesting]) },
      ]),
    ),
    outside: facts.outside.map(({ to }) => nameOf.get(to)),
  };
}

const COMPLEXITY_CASES = [
  ['no structure', 'return a;', 0],
  ['if', 'if (a) b();', 1],
  ['if else', 'if (a) b(); else b();', 2],
  ['else if chain', 'if (a) b(); else if (c) b(); else b();', 3],
  ['nested if', 'if (a) { if (c) b(); }', 3],
  ['nested in else', 'if (a) b(); else { if (c) b(); }', 4],
  ['loops', 'for (;;) b(); while (a) b(); do b(); while (a); for (const x of a) b();', 4],
  ['nested loops', 'for (const x of a) for (const y in x) if (y) b();', 6],
  ['switch counts once', 'switch (a) { case 1: b(); break; case 2: b(); }', 1],
  ['ternary', 'return a ? (c ? 1 : 2) : 3;', 3],
  ['catch', 'try { b(); } catch { if (a) b(); } finally { b(); }', 3],
  ['labelled jump', 'x: for (;;) { continue x; }', 2],
  ['same operator', 'return a && b && c;', 1],
  ['mixed operators', 'return a && b || c;', 2],
  ['operators in parentheses', 'return a || (b && c) || a;', 2],
  ['closure goes one level deeper', 'b(() => { if (a) c(); });', 2],
  ['default parameters of a closure', 'b((x = a && c) => x);', 1],
  ['optional chaining and ?? are free', 'return a?.b ?? c;', 0],
];

for (const [name, body, expected] of COMPLEXITY_CASES) {
  test(`complexity: ${name}`, () => {
    const { f } = measureSources({ 'a.ts': `export function f(a, b, c) { ${body} }` });
    assert.equal(f.own, expected);
  });
}

test('counts the structures that nesting makes more expensive', () => {
  const { f } = measureSources({
    'a.ts': 'function f(a) { if (a) {} else if (a) {} else {} for (;;) a(a && a); }',
  });
  assert.equal(f.nestable, 2);
});

test('follows references across files, aliases and JSX, with their nesting', () => {
  const { Page, outside } = measureSources({
    'row.tsx': 'export function Row() { return null; }\nexport const helper = () => 1;',
    'page.tsx': `import { Row as Line, helper } from './row';
      export function Page({ rows }) {
        helper();
        return rows ? <Line></Line> : null;
      }
      export const table = { helper };`,
  });

  assert.deepEqual(Page.uses, [
    ['helper', 0],
    ['Row', 1],
  ]);
  assert.deepEqual(outside, ['helper']);
});

test('names a function after what it is assigned to', () => {
  const { Row } = measureSources({
    'a.ts': 'declare function memo(f: unknown): unknown;\nexport const Row = memo(() => 1);',
  });
  assert.equal(Row.own, 0);
});

const WIDTH_CASES = [
  ['parameters and result', 'function f(a: number, b: number): number { return a; }', 3],
  ['no result', 'function f(a: number): void {}', 1],
  ['destructured object', 'function f({ a, b, c }: any): void {}', 3],
  ['several values returned', 'function f() { return { a: 1, b: 2, c: 3 }; }', 3],
  [
    'private object type',
    'type P = { a: number; b: number; c: number };\nfunction f(p: P): void { p.a; p.b; p.a; }\nexport {};',
    2,
  ],
  [
    'private object taken apart in the body',
    'interface P { a: number; b: number }\nfunction f(p: P): void { const { a, b: x } = p; }\nexport {};',
    2,
  ],
  [
    'exported type',
    'export type P = { a: number; b: number };\nfunction f(p: P): void { p.a; p.b; }',
    1,
  ],
  ['component', 'function F({ a, b }: any) { return { a, b }; }', 2],
];

for (const [name, source, expected] of WIDTH_CASES) {
  test(`width: ${name}`, () => {
    const { f, F } = measureSources({ 'a.ts': source });
    assert.equal((f ?? F).width, expected);
  });
}
