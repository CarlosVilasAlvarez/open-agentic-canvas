// Where everything goes, in world units: the frames of a section in one row, and sections in reading
// order, next to each other as long as the page then fills a screen better.

import type { Rect } from './camera.ts';

export const FRAME_GAP = 80;
export const SECTION_GAP = 120;
export const COLUMN_GAP = 240;
export const HEADING_HEIGHT = 80;
export const NOTE_LINE_HEIGHT = 40;
/** Room between a heading and its frames, where the frame titles sit. */
export const LABEL_ROOM = 96;

const NOTE_MIN_WIDTH = 600;
const NOTE_MAX_WIDTH = 1200;
const NOTE_CHAR_WIDTH = 14;
const HEADING_CHAR_WIDTH = 30;
/** Room for the link next to the title of a section to choose in. */
const COMPARE_WIDTH = 360;
/** The shape of the screen that a page should fill. */
const SCREEN_ASPECT = 1.6;

export interface SectionSizes {
  id: string;
  title: string;
  note: string;
  choose?: boolean;
  frames: readonly { id: string; width: number; height: number }[];
}

export interface PlacedSection {
  id: string;
  title: string;
  note: string;
  choose: boolean;
  left: number;
  top: number;
  noteWidth: number;
}

export interface PlacedFrame extends Rect {
  id: string;
}

export interface Layout {
  sections: PlacedSection[];
  frames: PlacedFrame[];
  bounds: Rect;
}

function noteLines(note: string, width: number): number {
  return note === '' ? 0 : Math.ceil((note.length * NOTE_CHAR_WIDTH) / width);
}

/** A section with its frames around its own corner. */
interface Block {
  section: PlacedSection;
  frames: PlacedFrame[];
  width: number;
  height: number;
}

function blockOf({ id, title, note, choose = false, frames }: SectionSizes): Block {
  const rowWidth = frames.reduce((sum, frame) => sum + frame.width + FRAME_GAP, -FRAME_GAP);
  const noteWidth = Math.min(NOTE_MAX_WIDTH, Math.max(NOTE_MIN_WIDTH, rowWidth));
  const headed = HEADING_HEIGHT + noteLines(note, noteWidth) * NOTE_LINE_HEIGHT;
  let x = 0;
  const placed = frames.map(({ id, width, height }) => {
    const frame = { id, x, y: headed + LABEL_ROOM, width, height };
    x += width + FRAME_GAP;
    return frame;
  });
  return {
    section: { id, title, note, choose, left: 0, top: 0, noteWidth },
    frames: placed,
    width: Math.max(
      rowWidth,
      title.length * HEADING_CHAR_WIDTH + (choose ? COMPARE_WIDTH : 0),
      note === '' ? 0 : noteWidth,
    ),
    height: placed.reduce((low, { y, height }) => Math.max(low, y + height), headed),
  };
}

interface Arrangement {
  corners: { left: number; top: number }[];
  width: number;
  height: number;
}

/** Puts blocks side by side in rows no wider than the limit, unless one alone is. */
function arrange(blocks: readonly Block[], limit: number): Arrangement {
  const corners: Arrangement['corners'] = [];
  let [left, top, width, height] = [0, 0, 0, 0];
  for (const block of blocks) {
    if (left > 0 && left + block.width > limit) {
      left = 0;
      top = height + SECTION_GAP;
    }
    corners.push({ left, top });
    width = Math.max(width, left + block.width);
    height = Math.max(height, top + block.height);
    left += block.width + COLUMN_GAP;
  }
  return { corners, width, height };
}

/** How large a page can be shown whole. */
const scaleOf = ({ width, height }: Arrangement) => 1 / Math.max(width / SCREEN_ASPECT, height);

/** The arrangement that is shown largest; of two alike, the one with fewer columns. */
function best(blocks: readonly Block[]): Arrangement {
  const widest = Math.max(0, ...blocks.map(({ width }) => width));
  let found = arrange(blocks, widest);
  let limit = 0;
  for (const { width } of blocks) {
    limit += width;
    const other = arrange(blocks, Math.max(widest, limit));
    if (scaleOf(other) > scaleOf(found)) found = other;
    limit += COLUMN_GAP;
  }
  return found;
}

export function layoutPage(sections: readonly SectionSizes[]): Layout {
  const blocks = sections.map(blockOf);
  const { corners, width, height } = best(blocks);
  const placed = blocks.map((block, i) => ({ block, ...(corners[i] ?? { left: 0, top: 0 }) }));
  return {
    sections: placed.map(({ block, left, top }) => ({ ...block.section, left, top })),
    frames: placed.flatMap(({ block, left, top }) =>
      block.frames.map((frame) => ({ ...frame, x: frame.x + left, y: frame.y + top })),
    ),
    bounds: { x: 0, y: 0, width, height },
  };
}
