import assert from 'node:assert/strict';
import { test } from 'node:test';

import { chosenIn, leaveNote, type Note, NoteError, progress } from './notes.ts';

const note = (given: Partial<Note>): Note => ({
  id: 1,
  kind: 'comment',
  frame: 'cart',
  x: 0,
  y: 0,
  ...given,
});

void test('a note says whether the agent has read it and what it answered', () => {
  assert.match(progress(note({})), /^Waiting/);
  assert.equal(progress(note({ seen: true })), 'Your agent has read it');
  assert.equal(progress(note({ seen: true, done: true })), 'Done');
  assert.equal(progress(note({ done: true, reply: 'Larger now' })), 'Done: Larger now');
});

void test('the choice of a section counts until the agent deals with it', () => {
  const choice = note({ kind: 'choice', frame: 'cart-b', section: 'v' });
  assert.equal(chosenIn([note({}), choice], 'v'), 'cart-b');
  assert.equal(chosenIn([choice], 'other'), undefined);
  assert.equal(chosenIn([{ ...choice, done: true }], 'v'), undefined);
});

void test('an answer that is not the server speaking is still told to the person', async (t) => {
  t.mock.method(globalThis, 'fetch', () =>
    Promise.resolve(new Response('<h1>502</h1>', { status: 502, statusText: 'Bad Gateway' })),
  );
  await assert.rejects(leaveNote({ kind: 'choice', frame: 'cart' }), {
    constructor: NoteError,
    message: 'Bad Gateway',
  });
});
