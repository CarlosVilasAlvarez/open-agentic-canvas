import assert from 'node:assert/strict';
import { test } from 'node:test';

import { judge, motionProblems, smallPrint, spreads } from './rules.ts';
import type { Fact } from './rules.ts';
import type { Box, Moving } from './types.ts';

const box = (x: number, y: number, w: number, h: number): Box => ({ x, y, w, h });

const fact = (id: string, extra: Partial<Fact> = {}): Fact => ({
  id,
  tag: 'div',
  parent: -1,
  box: box(0, 0, 100, 100),
  textRects: [],
  visible: true,
  text: '',
  name: '',
  interactive: false,
  field: false,
  disabled: false,
  inline: false,
  bare: false,
  hasPlaceholder: false,
  layer: '',
  positioned: false,
  fontSize: 16,
  fontWeight: 400,
  heading: 0,
  image: false,
  decorative: false,
  inBar: false,
  ...extra,
});

const found = (elements: Fact[], touch = false): string[] =>
  judge({ width: 390, scrollWidth: 390, elements }, touch).map((p) => `${p.rule} ${p.id}`);

const text = (id: string, at: Box, extra: Partial<Fact> = {}): Fact =>
  fact(id, { box: at, textRects: [at], text: id, ...extra });

void test('a clean page has no problems', () => {
  assert.deepEqual(found([text('a', box(0, 0, 100, 20)), text('b', box(0, 30, 100, 20))]), []);
});

void test('clipped text says both sizes', () => {
  const [problem] = judge(
    {
      width: 390,
      scrollWidth: 390,
      elements: [fact('a', { clip: { axis: 'width', needs: 212, has: 180 } })],
    },
    false,
  );
  assert.equal(problem?.message, 'text needs 212 px of width, has 180 px');
});

void test('a page wider than the frame is one problem on the first element past it', () => {
  const wide = fact('wide', { box: box(0, 0, 500, 10) });
  const problems = judge({ width: 390, scrollWidth: 500, elements: [wide] }, false);
  assert.deepEqual(
    problems.map((p) => p.id),
    ['wide'],
  );
});

void test('overlapping texts are reported once', () => {
  const problems = found([text('a', box(0, 0, 100, 20)), text('b', box(50, 5, 100, 20))]);
  assert.deepEqual(problems, ['overlap b']);
});

void test('overlap leaves ancestors, layers, badges and identical boxes alone', () => {
  const under = text('a', box(0, 0, 100, 20), {
    interactive: true,
    name: 'a',
    box: box(0, 0, 100, 44),
  });
  const cases: Fact[] = [
    text('b', box(10, 5, 80, 10), { parent: 0 }),
    text('b', box(50, 5, 100, 20), { layer: 'menu' }),
    text('b', box(10, 5, 20, 20), { positioned: true }),
    text('b', box(0, 0, 100, 44)),
  ];
  for (const other of cases) {
    assert.deepEqual(found([under, other]), [], other.layer);
  }
});

void test('what an ancestor cuts off covers nothing', () => {
  const cut = text('a', box(0, 0, 100, 40), { window: box(0, 0, 100, 10) });
  assert.deepEqual(found([cut, text('b', box(0, 15, 100, 20))]), []);
});

void test('low contrast is named with its ratio, disabled controls are not', () => {
  const grey = { r: 170, g: 170, b: 170, a: 1 };
  const white = { r: 255, g: 255, b: 255, a: 1 };
  const low = text('a', box(0, 0, 90, 20), { paint: { text: grey, back: white } });
  const [problem] = judge({ width: 390, scrollWidth: 390, elements: [low] }, false);
  assert.equal(problem?.message, 'contrast 2.32:1 of #aaaaaa on #ffffff, needs 4.5:1');
  assert.deepEqual(found([{ ...low, disabled: true }]), []);
  assert.deepEqual(found([{ ...low, paint: { unknown: 'gradient' } }]), []);
  assert.deepEqual(found([{ ...low, paint: { unknown: 'image' } }]), ['contrast a']);
});

void test('small targets fail on touch, inline links do not', () => {
  const small = fact('a', { interactive: true, name: 'a', box: box(0, 0, 30, 30) });
  assert.deepEqual(found([small], true), ['touch-target a']);
  assert.deepEqual(found([small]), []);
  assert.deepEqual(found([{ ...small, inline: true }], true), []);
});

void test('small desktop targets are fine with room around them', () => {
  const tiny = (id: string, x: number): Fact =>
    fact(id, { interactive: true, name: id, box: box(x, 0, 16, 16) });
  assert.deepEqual(found([tiny('a', 0), tiny('b', 100)]), []);
  assert.deepEqual(found([tiny('a', 0), tiny('b', 18)]), ['touch-target a', 'touch-target b']);
});

void test('controls need a name, fields a label, empty controls content', () => {
  const at = box(0, 0, 50, 50);
  assert.deepEqual(found([fact('a', { interactive: true, box: at })]), ['missing-name a']);
  assert.deepEqual(found([fact('a', { interactive: true, bare: true, box: at })]), [
    'empty-element a',
  ]);
  assert.deepEqual(found([fact('a', { field: true, box: at })]), ['missing-label a']);
  assert.deepEqual(found([fact('a', { bare: true, box: at })]), []);
  assert.deepEqual(found([fact('a', { image: true, box: at })]), ['missing-name a']);
  assert.deepEqual(found([fact('a', { image: true, decorative: true, box: at })]), []);
});

void test('headings may not skip a level', () => {
  const heading = (id: string, level: number, y: number): Fact =>
    fact(id, { heading: level, box: box(0, y, 10, 10) });
  assert.deepEqual(found([heading('a', 1, 0), heading('b', 3, 20), heading('c', 2, 40)]), [
    'heading-order b',
  ]);
});

void test('broken images and tiny text', () => {
  const problems = found([
    fact('a', { brokenImage: 'x.png' }),
    text('b', box(200, 200, 40, 10), { fontSize: 9 }),
  ]);
  assert.deepEqual(problems, ['broken-image a', 'tiny-text b']);
});

void test('endless motion needs a reduced motion rule', () => {
  const spin: Moving = {
    id: 'a',
    name: 'spin',
    type: 'css animation',
    duration: 1000,
    delay: 0,
    easing: 'linear',
    iterations: -1,
    properties: [],
    keyframes: [],
  };
  assert.equal(motionProblems([spin], false).length, 1);
  assert.equal(motionProblems([spin], true).length, 0);
  assert.equal(motionProblems([{ ...spin, iterations: 2 }], false).length, 0);
});

const spreading = (...elements: Fact[]): string[] =>
  spreads({ width: 2560, scrollWidth: 2560, elements }).map((p) => `${p.rule} ${p.id}`);

void test('a page whose texts go to both edges of a large monitor is too wide', () => {
  const title = text('title', box(60, 200, 480, 90));
  assert.deepEqual(spreading(title, text('aside', box(2200, 200, 300, 20))), ['too-wide aside']);
  assert.deepEqual(spreading(title, text('aside', box(1600, 200, 300, 20))), []);
});

void test('the bar at the top and running text may use the whole monitor', () => {
  const title = text('title', box(60, 200, 480, 90));
  assert.deepEqual(spreading(title, text('link', box(2400, 20, 100, 20), { inBar: true })), []);
  const running = { window: box(0, 300, 2560, 40) };
  assert.deepEqual(spreading(title, text('band', box(0, 300, 5000, 40), running)), []);
});

const printed = (...elements: Fact[]): string[] =>
  smallPrint({ width: 794, scrollWidth: 794, elements }).map((p) => `${p.id}: ${p.message}`);

void test('on paper, running text is recommended at 12 pt and nothing is under 9 pt', () => {
  const lines = [box(0, 0, 300, 20), box(0, 20, 300, 20)];
  const body = (id: string, fontSize: number): Fact =>
    fact(id, { text: 'long', textRects: lines, fontSize });
  assert.deepEqual(printed(body('a', 16), text('label', box(0, 90, 50, 20), { fontSize: 12 })), []);
  assert.deepEqual(printed(body('a', 14), body('b', 13)), [
    'b: running text of 9.8 pt (2 in all under 12 pt)',
  ]);
  assert.deepEqual(printed(text('note', box(0, 90, 50, 20), { fontSize: 11 })), [
    'note: the smallest text is 8.3 pt, hard to read on paper',
  ]);
});
