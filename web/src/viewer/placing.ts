// Where pins and cards go on the screen.

import type { Note } from '../shared/notes.ts';
import { type Camera, type Point, type Rect, type Size, toScreen } from './camera.ts';

/** Past the pin, which stands to the right of its place. */
const GAP = 36;
const LEFT_GAP = 10;
const EDGE = 10;

export type Place = Pick<Note, 'frame' | 'x' | 'y'>;

/** Where a place of a frame is on the screen, or null when its frame is not on this page. */
export function onScreen(place: Place, camera: Camera, frame: Rect | undefined): Point | null {
  if (frame === undefined) return null;
  const { x, y } = toScreen(camera, {
    x: frame.x + Math.min(place.x, frame.width),
    y: frame.y + Math.min(place.y, frame.height),
    width: 0,
    height: 0,
  });
  return { x, y };
}

export const moveTo = (element: HTMLElement, { x, y }: Point): void => {
  element.style.transform = `translate3d(${String(Math.round(x))}px, ${String(Math.round(y))}px, 0)`;
};

/** Beside the place, on the side with room, and always whole on the screen. */
export function beside(at: Point, card: Size, room: Size): Point {
  const right = at.x + GAP;
  const fits = right + card.width + EDGE <= room.width;
  const x = fits ? right : at.x - LEFT_GAP - card.width;
  const most = { x: room.width - card.width - EDGE, y: room.height - card.height - EDGE };
  return { x: Math.max(EDGE, Math.min(x, most.x)), y: Math.max(EDGE, Math.min(at.y, most.y)) };
}
