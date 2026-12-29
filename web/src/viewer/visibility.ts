// Which frames are on screen or near it, and how big they are there.

import { type Camera, type Rect, type Size, toScreen } from './camera.ts';
import type { PlacedFrame } from './layout.ts';

export interface Seen {
  id: string;
  screen: Rect;
  onScreen: boolean;
  /** Within one viewport of the screen. */
  near: boolean;
  /** Distance from its centre to the centre of the screen, in screen pixels. */
  distance: number;
}

function overlaps(rect: Rect, viewport: Size, margin: number): boolean {
  return (
    rect.x < viewport.width * (1 + margin) &&
    rect.x + rect.width > -viewport.width * margin &&
    rect.y < viewport.height * (1 + margin) &&
    rect.y + rect.height > -viewport.height * margin
  );
}

export function see(frames: readonly PlacedFrame[], camera: Camera, viewport: Size): Seen[] {
  return frames.map((frame) => {
    const screen = toScreen(camera, frame);
    return {
      id: frame.id,
      screen,
      onScreen: overlaps(screen, viewport, 0),
      near: overlaps(screen, viewport, 1),
      distance: Math.hypot(
        screen.x + screen.width / 2 - viewport.width / 2,
        screen.y + screen.height / 2 - viewport.height / 2,
      ),
    };
  });
}
