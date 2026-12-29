// Deep links (#<page or frame>) and `show` targets (page, frame or frame/element).

import type { Canvas } from './data.ts';
import { findFrame, pageOfFrame } from './model.ts';

export interface Target {
  pageId: string;
  /** A frame, or else a section, of the page; none for the whole page. */
  frameId: string | null;
  sectionId?: string;
}

/** The target a name points at, or null when the canvas has no such frame or page. */
export function resolveTarget(canvas: Canvas, name: string): Target | null {
  const id = name.split('/', 1)[0] ?? '';
  const frame = findFrame(canvas, id);
  if (frame !== undefined) {
    const page = pageOfFrame(canvas, frame.id);
    return page === undefined ? null : { pageId: page.id, frameId: frame.id };
  }
  const holder = canvas.pages.find((page) => page.sections.some((section) => section.id === id));
  if (holder !== undefined) return { pageId: holder.id, frameId: null, sectionId: id };
  return canvas.pages.some((page) => page.id === id) ? { pageId: id, frameId: null } : null;
}

/** The name in a URL hash, or '' when there is none or it is not well encoded. */
export function hashName(hash: string): string {
  const raw = hash.replace(/^#/, '');
  try {
    return decodeURIComponent(raw);
  } catch (error) {
    if (error instanceof URIError) return '';
    throw error;
  }
}
