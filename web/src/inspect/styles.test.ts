import assert from 'node:assert/strict';
import { test } from 'node:test';

import { countLines } from './geometry.ts';
import { roleOf } from './names.ts';
import { pickStyles } from './styles.ts';
import type { Read } from './styles.ts';

const read =
  (values: Record<string, string>): Read =>
  (property) =>
    values[property] ??
    (property === 'display' ? 'block' : property === 'position' ? 'static' : '');

void test('keeps what differs from the initial value and from the parent', () => {
  const parent = read({ color: 'rgb(0, 0, 0)', 'font-size': '16px' });
  const own = read({
    color: 'rgb(0, 0, 0)',
    'font-size': '24px',
    padding: '8px',
    margin: '0px',
    display: 'flex',
    'justify-content': 'center',
  });
  assert.deepEqual(pickStyles(own, parent), {
    display: 'flex',
    padding: '8px',
    'justify-content': 'center',
    'font-size': '24px',
  });
});

void test('joins equal borders', () => {
  const sides: Record<string, string> = {};
  for (const side of ['top', 'right', 'bottom', 'left']) {
    sides[`border-${side}-width`] = '1px';
    sides[`border-${side}-style`] = 'solid';
    sides[`border-${side}-color`] = 'rgb(1, 2, 3)';
  }
  assert.equal(pickStyles(read(sides), null).border, '1px solid rgb(1, 2, 3)');
});

void test('roles follow the tag unless the element says otherwise', () => {
  assert.equal(roleOf('input', 'checkbox', '', false), 'checkbox');
  assert.equal(roleOf('input', '', '', false), 'textbox');
  assert.equal(roleOf('a', '', '', false), '');
  assert.equal(roleOf('div', '', 'tab', false), 'tab');
});

void test('counts lines of text', () => {
  const line = (y: number): { x: number; y: number; w: number; h: number } => ({
    x: 0,
    y,
    w: 10,
    h: 18,
  });
  assert.equal(countLines([line(0), line(1), line(22)]), 2);
});
