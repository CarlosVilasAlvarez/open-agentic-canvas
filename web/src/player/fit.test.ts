import assert from 'node:assert/strict';
import { test } from 'node:test';

import { fitInPage, fitOnMonitor, fitToWidth, hasLiveWidth } from './fit.ts';

const monitor = { width: 2560, height: 1440 };

void test('in the page a design is shown whole and never enlarged', () => {
  const phone = { width: 390, height: 844 };
  assert.equal(fitInPage(phone, { width: 1000, height: 446 }).scale, 0.5);
  assert.equal(fitInPage(phone, monitor).scale, 1);
});

void test('in a wide window there is room for the edge that changes the width', () => {
  const page = { width: 1000, height: 100 };
  assert.equal(fitInPage(page, { width: 948, height: 900 }).scale, 0.9);
  assert.equal(fitInPage(page, { width: 524, height: 900 }).scale, 0.5);
});

void test('on the monitor a website is laid out at the size of the monitor', () => {
  const page = { width: 1440, height: 900, size: '1440xauto' };
  assert.deepEqual(fitOnMonitor(page, monitor), { ...monitor, scale: 1 });
});

void test('on the monitor a phone and a slide keep their layout and grow', () => {
  const phone = { width: 390, height: 720, size: '390x720' };
  assert.deepEqual(fitOnMonitor(phone, monitor), { width: 390, height: 720, scale: 2 });
  const slide = { width: 1920, height: 1080, size: 'wide' };
  assert.equal(fitOnMonitor(slide, monitor).width, 1920);
});

void test('a website on a small screen is scaled, not squeezed', () => {
  const page = { width: 1440, height: 900, size: 'desktop' };
  assert.deepEqual(fitOnMonitor(page, { width: 720, height: 900 }), {
    width: 1440,
    height: 900,
    scale: 0.5,
  });
});

void test('at a chosen width the page keeps its height, and the monitor gives all it has', () => {
  const page = { width: 1440, height: 900 };
  assert.deepEqual(fitToWidth(390, page, { width: 1000, height: 474 }, false), {
    width: 390,
    height: 900,
    scale: 0.5,
  });
  assert.deepEqual(fitToWidth(390, page, monitor, true), { width: 390, height: 1440, scale: 1 });
  assert.deepEqual(fitToWidth(3840, page, { width: 1920, height: 1000 }, true), {
    width: 3840,
    height: 2000,
    scale: 0.5,
  });
});

void test('a picture has only its own width', () => {
  assert.equal(hasLiveWidth({ size: 'social' }), false);
  assert.equal(hasLiveWidth({ size: '390xauto' }), true);
});
