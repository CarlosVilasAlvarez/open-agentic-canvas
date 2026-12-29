// Which frames run as live iframes.

import type { Seen } from './visibility.ts';

export const MAX_LIVE = 12;
export const MIN_LIVE_WIDTH = 240;
export const DROP_AFTER_MS = 10_000;

/** A mounted iframe: whether it is paused and since when it has been off screen. */
export interface LiveState {
  paused: boolean;
  offSince: number | null;
}

export interface LiveInput {
  seen: readonly Seen[];
  mounted: ReadonlyMap<string, LiveState>;
  /** Frames with no picture: they are live at any size, there is nothing else to show. */
  pictureless: ReadonlySet<string>;
  /** The view has stopped moving, so iframes may be mounted. */
  still: boolean;
  now: number;
}

export interface LivePlan {
  mount: string[];
  pause: string[];
  resume: string[];
  drop: string[];
  /** When the next off-screen iframe is due to be dropped, or null. */
  nextDrop: number | null;
}

function chosen({ seen, pictureless }: LiveInput): string[] {
  return seen
    .filter((one) => one.onScreen)
    .filter((one) => one.screen.width >= MIN_LIVE_WIDTH || pictureless.has(one.id))
    .sort((a, b) => a.distance - b.distance)
    .slice(0, MAX_LIVE)
    .map((one) => one.id);
}

function planOffScreen(plan: LivePlan, id: string, state: LiveState, now: number): void {
  const due = (state.offSince ?? now) + DROP_AFTER_MS;
  if (due <= now) {
    plan.drop.push(id);
    return;
  }
  if (!state.paused) plan.pause.push(id);
  plan.nextDrop = Math.min(plan.nextDrop ?? due, due);
}

/** Drops the farthest on-screen iframes nobody chose until no more than MAX_LIVE are on screen. */
function trim(plan: LivePlan, input: LiveInput, wanted: ReadonlySet<string>): void {
  const onScreen = input.seen.filter((one) => one.onScreen && input.mounted.has(one.id));
  const excess = onScreen.length + plan.mount.length - MAX_LIVE;
  if (excess <= 0) return;
  const spare = onScreen
    .filter((one) => !wanted.has(one.id))
    .sort((a, b) => b.distance - a.distance);
  plan.drop.push(...spare.slice(0, excess).map((one) => one.id));
}

export function planLive(input: LiveInput): LivePlan {
  const plan: LivePlan = { mount: [], pause: [], resume: [], drop: [], nextDrop: null };
  const onScreen = new Set(input.seen.filter((one) => one.onScreen).map((one) => one.id));
  for (const [id, state] of input.mounted) {
    if (!onScreen.has(id)) planOffScreen(plan, id, state, input.now);
    else if (state.paused) plan.resume.push(id);
  }
  if (input.still) {
    const wanted = chosen(input);
    plan.mount = wanted.filter((id) => !input.mounted.has(id));
    trim(plan, input, new Set(wanted));
  }
  return plan;
}
