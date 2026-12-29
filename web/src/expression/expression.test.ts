import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { parseActions } from './actions.ts';
import { parseExpression, parseHoles, readRepeatHead } from './expression.ts';
import { ExpressionError } from './scanner.ts';
import type { Value } from './values.ts';

interface Cases {
  env: Record<string, Value>;
  values: [string, Value][];
  invalid: string[];
  holes: [string, ['text' | 'expr', string][]][];
  actions: [string, { do: string; path?: string; args?: number }[]][];
  invalidActions: string[];
  repeats: [string, [string, string | null, string] | null][];
}

const file = new URL('../../../testdata/expressions.json', import.meta.url);
const cases = JSON.parse(readFileSync(file, 'utf8')) as Cases;
const environment = (name: string): Value => cases.env[name] ?? null;

for (const [source, expected] of cases.values) {
  void test(`evaluates ${source}`, () => {
    assert.deepEqual(parseExpression(source)(environment), expected);
  });
}

for (const source of cases.invalid) {
  void test(`rejects "${source}"`, () => {
    assert.throws(() => parseExpression(source), ExpressionError);
  });
}

for (const [text, expected] of cases.holes) {
  void test(`splits ${text}`, () => {
    const segments = parseHoles(text).map((segment) =>
      typeof segment === 'string' ? ['text', segment] : ['expr', segment.source],
    );
    assert.deepEqual(segments, expected);
  });
}

for (const [source, expected] of cases.actions) {
  void test(`reads the actions of ${source}`, () => {
    const actions = parseActions(source).map((action) => {
      const path = action.do === 'set' ? { path: action.path?.source } : {};
      const count = action.args.length + (action.path === null ? 0 : 1);
      return { do: action.do, ...path, ...(action.do === 'set' ? {} : { args: count }) };
    });
    assert.deepEqual(actions, expected);
  });
}

for (const source of cases.invalidActions) {
  void test(`rejects the actions "${source}"`, () => {
    assert.throws(() => parseActions(source), ExpressionError);
  });
}

for (const [source, expected] of cases.repeats) {
  void test(`reads the repeat ${source}`, () => {
    const repeat = readRepeatHead(source);
    assert.deepEqual(repeat && [repeat.item, repeat.index, repeat.list.trim()], expected);
  });
}
