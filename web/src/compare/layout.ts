export interface Size {
  readonly width: number;
  readonly height: number;
}

export const GAP = 24;
/** Taller than this a design is a page, which scrolls: only its width has to fit. */
const TALLEST_SCREEN = 1400;
const SMALLEST = 0.2;

/** One scale for all, or the designs could not be compared. */
export function scaleFor(designs: readonly Size[], room: Size): number {
  const width = designs.reduce((sum, design) => sum + design.width, 0);
  const across = (room.width - GAP * (designs.length + 1)) / Math.max(1, width);
  const screens = designs.map(({ height }) => height).filter((height) => height <= TALLEST_SCREEN);
  const down =
    screens.length === designs.length ? (room.height - 2 * GAP) / Math.max(1, ...screens) : 1;
  return Math.max(SMALLEST, Math.min(1, across, down));
}

export const step = (from: number, by: number, count: number): number =>
  (from + by + count) % count;
