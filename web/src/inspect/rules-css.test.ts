import assert from 'node:assert/strict';
import { test } from 'node:test';

import { widthsIn } from './rules-css.ts';

void test('the widths of a media condition are read in pixels', () => {
  assert.deepEqual(widthsIn('(max-width: 700px)'), [700]);
  assert.deepEqual(widthsIn('screen and (min-width: 48em) and (max-width: 60rem)'), [768, 960]);
  assert.deepEqual(widthsIn('(600px <= width < 900px)'), [600, 900]);
  assert.deepEqual(widthsIn('(min-height: 500px) and (prefers-reduced-motion: reduce)'), []);
});
