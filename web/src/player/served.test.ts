import assert from 'node:assert/strict';
import { test } from 'node:test';

import { PlayableError } from './playable.ts';
import { servedSource } from './served.ts';

Object.assign(globalThis, { location: { pathname: '/play/buy' } });

const answering = (response: () => Promise<Response>) => {
  test.mock.method(globalThis, 'fetch', response);
  return servedSource().playable();
};

void test('says what the server says when there is no such flow', async () => {
  const body = JSON.stringify({ message: 'there is no flow "buy"' });
  await assert.rejects(
    answering(() => Promise.resolve(new Response(body, { status: 404 }))),
    { constructor: PlayableError, message: 'there is no flow "buy"' },
  );
});

void test('an error page that is not JSON still has a message for the person', async () => {
  const page = { status: 502, statusText: 'Bad Gateway' };
  await assert.rejects(
    answering(() => Promise.resolve(new Response('<h1>502</h1>', page))),
    { constructor: PlayableError, message: 'Bad Gateway' },
  );
  await assert.rejects(
    answering(() => Promise.resolve(new Response('', { status: 500 }))),
    { constructor: PlayableError, message: 'the server answered 500' },
  );
});

void test('a server that does not answer is told to the person', async () => {
  await assert.rejects(
    answering(() => Promise.reject(new TypeError('fetch failed'))),
    { constructor: PlayableError, message: 'the canvas server does not answer' },
  );
});
