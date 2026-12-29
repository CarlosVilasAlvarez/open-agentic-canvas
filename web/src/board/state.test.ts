import assert from 'node:assert/strict';
import { test } from 'node:test';

import { parseActions } from '../expression/actions.ts';
import type { Value } from '../expression/values.ts';
import { readPath, State } from './state.ts';

const pathOf = (source: string) => {
  const path = parseActions(`${source} = 0`)[0]?.path;
  assert.ok(path);
  return path;
};
const write = (state: State, path: string, value: Value) => {
  state.write(pathOf(path), value, state.read);
};

void test('starts from defaults, choices and what the frame sets', () => {
  const declared = { qty: 1, status: { values: ['idle', 'error'], default: 'idle' } };
  const state = new State(declared, { status: 'error', 'app.user': 'Ana' }, { user: null });
  assert.equal(state.read('qty'), 1);
  assert.equal(state.read('status'), 'error');
  assert.deepEqual(state.read('app'), { user: 'Ana' });
  assert.equal(state.read('nope'), null);
});

void test('computed values follow the others, and a circle has no value', () => {
  const state = new State(
    { qty: 2, total: { is: 'qty * 10' }, a: { is: 'b' }, b: { is: 'a' } },
    {},
    {},
  );
  write(state, 'qty', 3);
  assert.equal(state.read('total'), 30);
  assert.equal(state.read('a'), null);
});

void test('writes inside lists and objects, creating what is missing', () => {
  const state = new State({ items: [{ name: 'Mug' }], user: null }, {}, { cart: [] });
  write(state, 'items[0].name', 'Pen');
  write(state, 'user.address.city', 'Vigo');
  write(state, 'app.cart', ['x']);
  assert.equal(readPath(pathOf('items[0].name'), state.read), 'Pen');
  assert.equal(readPath(pathOf('user.address.city'), state.read), 'Vigo');
  assert.deepEqual(state.app, { cart: ['x'] });
});

void test('a new version of the design keeps the values it did not touch', () => {
  const state = new State({ qty: 1, step: 1, old: 1 }, {}, {});
  write(state, 'qty', 5);
  write(state, 'step', 5);
  state.declare({ qty: 1, step: 2 });
  assert.equal(state.read('qty'), 5);
  assert.equal(state.read('step'), 2);
  assert.equal(state.read('old'), null);
});

void test('state does not share objects with its declaration', () => {
  const declared = { items: ['a'] };
  const state = new State(declared, {}, {});
  write(state, 'items[0]', 'b');
  assert.deepEqual(declared.items, ['a']);
});

void test('writes through a position that arrives as text without replacing the entry', () => {
  const state = new State({ items: [{ name: 'Mug', price: 1 }], at: '0' }, {}, {});
  write(state, 'items[at].name', 'Pen');
  assert.deepEqual(state.read('items'), [{ name: 'Pen', price: 1 }]);
});
