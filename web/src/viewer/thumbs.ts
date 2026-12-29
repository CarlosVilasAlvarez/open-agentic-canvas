// Which frame pictures to ask for.

import { MIN_LIVE_WIDTH } from './live.ts';
import type { Seen } from './visibility.ts';

/** The server makes these ahead of time. */
const PREPARED = 640;
/** The widest that the server makes. */
const WIDEST = 2000;

/**
 * Small pictures share a width. One of a frame that will run has the very pixels of the screen, so
 * that its letters do not turn from soft to sharp when the board itself takes its place.
 */
export function pictureWidth(screenWidth: number, { pixelRatio, still }: View): number {
  const runs = still && screenWidth >= MIN_LIVE_WIDTH;
  return runs ? Math.min(Math.round(screenWidth * pixelRatio), WIDEST) : PREPARED;
}

/** The picture a frame has or is getting: the build it shows and at what width. */
export interface Picture {
  hash: string;
  width: number;
}

export interface PictureRequest extends Picture {
  id: string;
}

export function thumbUrl({ id, hash, width }: PictureRequest): string {
  return `/view/thumb/${encodeURIComponent(id)}?w=${String(width)}&v=${encodeURIComponent(hash)}`;
}

export interface PictureState {
  hash: string;
  has: Picture | null;
  /** The hash whose picture could not be made: do not ask again for this build. */
  failed: string | null;
  loading: boolean;
}

export interface View {
  pixelRatio: number;
  /** While the view moves, only frames with no picture at all are loaded. */
  still: boolean;
}

/** The request a frame calls for: none or one. */
function wanted(seen: Seen, state: PictureState, view: View): PictureRequest[] {
  const { hash, has } = state;
  const width = pictureWidth(seen.screen.width, view);
  // While the view moves, a picture that is merely stale or small can wait.
  const isEnough = view.still ? has?.hash === hash && has.width >= width : has !== null;
  const useless = !seen.near || state.loading || state.failed === hash || isEnough;
  return useless ? [] : [{ id: seen.id, hash, width }];
}

/** Pictures to load now, those closest to the centre of the screen first. */
export function pictureRequests(
  seen: readonly Seen[],
  states: ReadonlyMap<string, PictureState>,
  view: View,
): PictureRequest[] {
  return [...seen]
    .sort((a, b) => a.distance - b.distance)
    .flatMap((one) => {
      const state = states.get(one.id);
      return state === undefined ? [] : wanted(one, state, view);
    });
}
