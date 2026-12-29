import type { Playable } from './playable.ts';

/** Written by internal/application/delivering. Marks in a board stand for `parts`. */
export interface Shared {
  readonly playable: Playable;
  readonly parts: readonly string[];
  /** Absent when the first screen is just its board. */
  readonly start?: string;
  readonly boards: Record<string, string>;
}

const MARK = /__oac_part_(\d+)__/g;

/** A part only holds earlier ones, so this always ends. */
export function assemble(text: string, parts: readonly string[], below = parts.length): string {
  return text.replace(MARK, (mark, digits) => {
    const at = Number(digits);
    return at < below ? assemble(parts[at] ?? '', parts, at) : mark;
  });
}

export function sharedBoard(shared: Shared, target: string, isFirst: boolean): string {
  const start = isFirst ? shared.start : undefined;
  const found = start ?? shared.boards[isFirst ? shared.playable.board : target] ?? '';
  return assemble(found, shared.parts);
}
