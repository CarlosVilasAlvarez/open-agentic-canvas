import assert from 'node:assert/strict';
import { test } from 'node:test';

import type { Canvas, Frame } from './data.ts';
import { applyChanges, findFrame, frameOfBoard } from './model.ts';
import { hashName, resolveTarget } from './target.ts';

const frame = (id: string, board: string, auto = false): Frame => ({
  id,
  board,
  title: id,
  width: 390,
  height: 844,
  auto,
  hash: 'h1',
  theme: '',
});

const page = (id: string, ...frames: Frame[]) => ({
  id,
  title: id,
  sections: [{ id: 's', title: 's', note: '', choose: false, frames }],
});

const canvas: Canvas = {
  title: 'Shop',
  rev: 1,
  flows: [],
  pages: [page('one', frame('cart', 'cart')), page('two', frame('pay', 'cart', true))],
};

void test('a name resolves to a frame, the frame of an element, or a page', () => {
  assert.deepEqual(resolveTarget(canvas, 'pay'), { pageId: 'two', frameId: 'pay' });
  assert.deepEqual(resolveTarget(canvas, 'pay/total'), { pageId: 'two', frameId: 'pay' });
  assert.deepEqual(resolveTarget(canvas, 'two'), { pageId: 'two', frameId: null });
  assert.equal(resolveTarget(canvas, 'nope'), null);
});

void test('a hash loses its mark, and a badly encoded one names nothing', () => {
  assert.equal(hashName('#cart%2Ftotal'), 'cart/total');
  assert.equal(hashName('#%'), '');
});

void test('a board is found on the current page first', () => {
  assert.equal(frameOfBoard(canvas, 'cart', 'two')?.id, 'pay');
  assert.equal(frameOfBoard(canvas, 'cart', 'one')?.id, 'cart');
  assert.equal(frameOfBoard(canvas, 'none', 'one'), undefined);
});

void test('changes update hashes, and heights only of auto frames', () => {
  const next = applyChanges(canvas, [
    { id: 'cart', hash: 'h2', height: 999 },
    { id: 'pay', hash: 'h3', height: 999 },
  ]);
  assert.equal(findFrame(next, 'cart')?.height, 844);
  assert.equal(findFrame(next, 'cart')?.hash, 'h2');
  assert.equal(findFrame(next, 'pay')?.height, 999);
});
