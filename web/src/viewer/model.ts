// Pure queries and updates over the canvas document.

import type { Canvas, Frame, FrameChange, Page } from './data.ts';

export function framesOf(page: Page): Frame[] {
  return page.sections.flatMap((section) => section.frames);
}

export function pageOfFrame(canvas: Canvas, frameId: string): Page | undefined {
  return canvas.pages.find((page) => framesOf(page).some((frame) => frame.id === frameId));
}

export function findFrame(canvas: Canvas, frameId: string): Frame | undefined {
  return canvas.pages.flatMap(framesOf).find((frame) => frame.id === frameId);
}

/** The frame that shows a board: one on the preferred page if there is one, else the first. */
export function frameOfBoard(canvas: Canvas, board: string, pageId: string): Frame | undefined {
  const preferred = canvas.pages.filter((page) => page.id === pageId);
  return [...preferred, ...canvas.pages].flatMap(framesOf).find((frame) => frame.board === board);
}

/** The canvas with the reported hashes and, for auto-height frames, heights applied. */
export function applyChanges(canvas: Canvas, changes: readonly FrameChange[]): Canvas {
  const byId = new Map(changes.map((change) => [change.id, change]));
  const apply = (frame: Frame): Frame => {
    const change = byId.get(frame.id);
    if (change === undefined) return frame;
    const height = frame.auto && change.height > 0 ? change.height : frame.height;
    return { ...frame, hash: change.hash, height };
  };
  return {
    ...canvas,
    pages: canvas.pages.map((page) => ({
      ...page,
      sections: page.sections.map((section) => ({
        ...section,
        frames: section.frames.map(apply),
      })),
    })),
  };
}
