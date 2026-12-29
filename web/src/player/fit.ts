// How big a design is shown.
import type { Playable } from './playable.ts';

export interface Box {
  readonly width: number;
  readonly height: number;
}

/** The size the design is laid out at, and how much that is scaled. */
export interface Fit extends Box {
  readonly scale: number;
}

/** Designs this wide are used with a mouse in a window; narrower ones, by touch. */
const WINDOW_WIDTH = 1024;
/** Sizes of pictures rather than windows. They are always shown whole. */
const PICTURES = ['wide', '1920x1080', 'social', '1200x630'];
const MARGIN = 24;
/** Room for the edge that changes the width, in the windows that have it. */
const EDGE = { width: 24, from: 720 };

/** Whether a design is a page or an app, which people open at any width, and not a picture. */
export const hasLiveWidth = ({ size }: Pick<Playable, 'size'>): boolean => !PICTURES.includes(size);

export const isHandheld = ({ width }: Pick<Playable, 'width'>): boolean => width < WINDOW_WIDTH;

const scaleOf = (design: Box, room: Box): number =>
  Math.min(room.width / design.width, room.height / design.height);

/** In the page: the whole screen of the design, never enlarged. */
export function fitInPage({ width, height }: Box, room: Box): Fit {
  const edge = room.width > EDGE.from ? EDGE.width : 0;
  const inner = { width: room.width - MARGIN - edge, height: room.height - MARGIN };
  return { width, height, scale: Math.min(1, scaleOf({ width, height }, inner)) };
}

/**
 * On the whole monitor: a website or an app takes the size of the monitor, as it will in the
 * browser of whoever uses it. A phone, or a picture, is enlarged as far as it goes.
 */
export function fitOnMonitor(design: Pick<Playable, 'width' | 'height' | 'size'>, room: Box): Fit {
  const { width, height } = design;
  if (!isHandheld(design) && hasLiveWidth(design) && room.width >= WINDOW_WIDTH) {
    return { width: room.width, height: room.height, scale: 1 };
  }
  return { width, height, scale: scaleOf({ width, height }, room) };
}

/**
 * At the width the person chose. In the page the design keeps its height; on the monitor it takes
 * all there is, as a window would.
 */
export function fitToWidth(width: number, design: Box, room: Box, isFull: boolean): Fit {
  if (!isFull) {
    return fitInPage({ width, height: design.height }, room);
  }
  const scale = Math.min(1, room.width / width);
  return { width, height: room.height / scale, scale };
}
