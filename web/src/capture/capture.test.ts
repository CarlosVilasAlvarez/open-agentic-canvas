import assert from 'node:assert/strict';
import { test } from 'node:test';

import { Assets } from './assets.ts';
import { atRest, forBoard, isFontService, mapUrls, selectors } from './css.ts';
import { slug } from './pin.ts';
import { serialize } from './serialize.ts';
import type { Tree } from './serialize.ts';

const el = (
  tag: string,
  children: (Tree | string)[] = [],
  attributes: [string, string][] = [],
): Tree => ({
  tag,
  attributes,
  children,
});

void test('writes strict HTML that a browser would not rewrite', () => {
  const tree = el('p', [
    el('div', ['a < b {{x}}']),
    el('a', [el('a', ['in'])]),
    el('table', [el('tr')]),
    el('br'),
    el('c-card'),
  ]);
  assert.equal(
    serialize(tree),
    '<div><div>a &lt; b {\u200b{x}}</div><a><span>in</span></a><table><tbody><tr></tr></tbody></table><br><x-c-card></x-c-card></div>',
  );
  assert.equal(
    serialize(
      el(
        'i',
        [],
        [
          ['title', '"'],
          ['a b', 'x'],
        ],
      ),
    ),
    '<i title="&quot;"></i>',
  );
});

void test('splits selector lists and finds what a selector is at rest', () => {
  assert.deepEqual(selectors('a:not(.b, .c), [d=","] , e'), ['a:not(.b, .c)', '[d=","]', 'e']);
  assert.equal(atRest('a:hover::before'), 'a');
  assert.equal(atRest('.x > :focus'), '.x > *');
  assert.equal(atRest('::selection'), '*');
});

void test('points document rules at the page element', () => {
  assert.equal(forBoard('html body .a'), '.oac-page .a');
  assert.equal(forBoard(':root'), '.oac-page');
  assert.equal(forBoard('.body tbody'), '.body tbody');
});

void test('rewrites urls and keeps fragments', () => {
  assert.equal(
    mapUrls("a{b:url('x.png') url(#c) url( y )}", (url) => `z-${url}`),
    'a{b:url("z-x.png") url(#c) url("z-y")}',
  );
  assert.equal(isFontService('https://fonts.googleapis.com/css2?x'), true);
  assert.equal(isFontService('https://example.com/a.css'), false);
});

void test('gives every url one placeholder', () => {
  const assets = new Assets('https://example.com/a/b.html');
  assert.equal(assets.add('c.png'), assets.add('https://example.com/a/c.png'));
  assert.equal(new Assets('about:blank').absolute('c.png'), 'c.png');
});

void test('names elements from their words', () => {
  assert.equal(slug('  Añadir al carrito, ahora mismo ya '), 'anadir-al-carrito-ahora');
});
