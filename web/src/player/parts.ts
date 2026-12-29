// What a shared file of a prototype carries in itself, and how a board is put together from it.
import type { Playable } from './playable.ts';

/**
 * The data of a shared file, written by internal/application/delivering. A board is a document with
 * marks where `parts` go: the runtime, the assets and the fonts are in the file only once.
 */
export interface Shared {
  readonly playable: Playable;
  readonly parts: readonly string[];
  /** The first screen, when it is not just its board. */
  readonly start?: string;
  readonly boards: Record<string, string>;
}

const MARK = /__oac_part_(\d+)__/g;

/** Puts the parts in their places. A part only holds earlier ones, so this always ends. */
export function assemble(text: string, parts: readonly string[], below = parts.length): string {
  return text.replace(MARK, (mark, digits) => {
    const at = Number(digits);
    return at < below ? assemble(parts[at] ?? '', parts, at) : mark;
  });
}

/** The document of a screen of a shared file. */
export function sharedBoard(shared: Shared, target: string, isFirst: boolean): string {
  const start = isFirst ? shared.start : undefined;
  const found = start ?? shared.boards[isFirst ? shared.playable.board : target] ?? '';
  return assemble(found, shared.parts);
}
