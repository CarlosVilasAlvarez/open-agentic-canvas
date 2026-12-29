import assert from 'node:assert/strict';
import { test } from 'node:test';

import { hostMessage, readBoardMessage } from '../shared/messages.ts';

void test('a command goes in the envelope boards expect', () => {
  assert.deepEqual(hostMessage({ type: 'pause' }), { oac: 1, type: 'pause' });
});

void test('only complete board messages are read', () => {
  assert.equal(
    readBoardMessage({ oac: 1, type: 'go', board: 'a', transition: 'push' })?.type,
    'go',
  );
  assert.equal(readBoardMessage({ oac: 1, type: 'back' })?.type, 'back');
  for (const data of [
    null,
    'ready',
    { type: 'back' },
    { oac: 1, type: 'toString' },
    { oac: 1, type: 'height', height: '10' },
    { oac: 1, type: 'app', values: null },
    { oac: 1, type: 'height', height: NaN },
    { oac: 1, type: 'height', height: 1e9 },
    { oac: 1, type: 'go', board: 'a', transition: 'spin' },
  ]) {
    assert.equal(readBoardMessage(data), null);
  }
});
