import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  COLUMN_GAP,
  FRAME_GAP,
  HEADING_HEIGHT,
  LABEL_ROOM,
  layoutPage,
  SECTION_GAP,
} from './layout.ts';

const section = (id: string, note: string, ...sizes: [number, number][]) => ({
  id,
  title: id,
  note,
  frames: sizes.map(([width, height], i) => ({ id: `${id}-${String(i)}`, width, height })),
});

void test('frames of a section sit in one row with a gap', () => {
  const { frames } = layoutPage([section('a', '', [390, 844], [1440, 900], [390, 844])]);
  assert.deepEqual(
    frames.map((f) => [f.x, f.y]),
    [
      [0, HEADING_HEIGHT + LABEL_ROOM],
      [390 + FRAME_GAP, HEADING_HEIGHT + LABEL_ROOM],
      [390 + 1440 + 2 * FRAME_GAP, HEADING_HEIGHT + LABEL_ROOM],
    ],
  );
});

void test('a section that would make the page too wide starts below the tallest frame above', () => {
  const layout = layoutPage([
    section('a', '', [2000, 300], [100, 500]),
    section('b', '', [2000, 100]),
  ]);
  assert.equal(layout.sections[1]?.top, HEADING_HEIGHT + LABEL_ROOM + 500 + SECTION_GAP);
});

void test('a note pushes its frames down', () => {
  const plain = layoutPage([section('a', '', [100, 100])]).frames[0];
  const noted = layoutPage([section('a', 'Why this exists.', [100, 100])]).frames[0];
  assert.ok((noted?.y ?? 0) > (plain?.y ?? 0));
});

void test('bounds cover every row, and an empty page has none', () => {
  const { bounds } = layoutPage([section('a', '', [2000, 100]), section('b', '', [1000, 100])]);
  assert.equal(bounds.width, 2000);
  assert.deepEqual(layoutPage([]).bounds, { x: 0, y: 0, width: 0, height: 0 });
});

void test('tall sections sit next to each other, in order, to fill a screen', () => {
  const phones = (id: string) => section(id, '', [390, 844], [390, 844]);
  const { sections, frames } = layoutPage(['a', 'b', 'c', 'd', 'e', 'f'].map(phones));
  const tops = sections.map(({ top }) => top);
  assert.deepEqual(
    tops.map((top) => (top === tops[0] ? 1 : 2)),
    [1, 1, 1, 2, 2, 2],
  );
  assert.equal(sections[1]?.left, 390 * 2 + FRAME_GAP + COLUMN_GAP);
  assert.equal(frames[2]?.x, sections[1].left);
});
