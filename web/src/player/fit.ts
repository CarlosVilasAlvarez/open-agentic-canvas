import type { Playable } from './playable.ts';

export interface Box {
  readonly width: number;
  readonly height: number;
}

export interface Fit extends Box {
  readonly scale: number;
}

const WINDOW_WIDTH = 1024;
const PICTURES = ['wide', '1920x1080', 'social', '1200x630'];
const MARGIN = 24;
const EDGE = { width: 24, from: 720 };

export const hasLiveWidth = ({ size }: Pick<Playable, 'size'>): boolean => !PICTURES.includes(size);

export const isHandheld = ({ width }: Pick<Playable, 'width'>): boolean => width < WINDOW_WIDTH;

const scaleOf = (design: Box, room: Box): number =>
  Math.min(room.width / design.width, room.height / design.height);

export function fitInPage({ width, height }: Box, room: Box): Fit {
  const edge = room.width > EDGE.from ? EDGE.width : 0;
  const inner = { width: room.width - MARGIN - edge, height: room.height - MARGIN };
  return { width, height, scale: Math.min(1, scaleOf({ width, height }, inner)) };
}

export function fitOnMonitor(design: Pick<Playable, 'width' | 'height' | 'size'>, room: Box): Fit {
  const { width, height } = design;
  if (!isHandheld(design) && hasLiveWidth(design) && room.width >= WINDOW_WIDTH) {
    return { width: room.width, height: room.height, scale: 1 };
  }
  return { width, height, scale: scaleOf({ width, height }, room) };
}

export function fitToWidth(width: number, design: Box, room: Box, isFull: boolean): Fit {
  if (!isFull) {
    return fitInPage({ width, height: design.height }, room);
  }
  const scale = Math.min(1, room.width / width);
  return { width, height: room.height / scale, scale };
}
