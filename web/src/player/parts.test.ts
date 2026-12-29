import assert from 'node:assert/strict';
import { test } from 'node:test';

import { assemble, sharedBoard } from './parts.ts';
import type { Shared } from './parts.ts';

const shared: Shared = {
  playable: {
    id: 'buy',
    title: 'Buy',
    start: 'cart-error',
    board: 'cart',
    width: 390,
    height: 844,
    size: '390x844',
    theme: '',
    state: {},
    steps: [],
    boards: { cart: 'Cart', done: 'Done' },
  },
  parts: ['<script>run</script>', 'data:font', '@font-face{src:url(__oac_part_1__)}'],
  start: '__oac_part_0__ failed',
  boards: { cart: '__oac_part_0__ cart __oac_part_2__', done: 'done' },
};

void test('a board is put together with the parts it names, also those inside a part', () => {
  assert.equal(
    sharedBoard(shared, 'cart', false),
    '<script>run</script> cart @font-face{src:url(data:font)}',
  );
});

void test('the first screen is the one of the frame it starts at', () => {
  assert.equal(sharedBoard(shared, 'cart-error', true), '<script>run</script> failed');
});

void test('without a document of its own the first screen is its board', () => {
  const plain: Shared = { ...shared, start: undefined };
  assert.match(sharedBoard(plain, 'cart-error', true), / cart /);
});

void test('a mark that no part stands for stays as it is', () => {
  assert.equal(
    assemble('__oac_part_9__ __oac_part_0__', ['__oac_part_0__']),
    '__oac_part_9__ __oac_part_0__',
  );
});
