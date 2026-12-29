// The arithmetic of letting go of something that was moving.

/** Where the pointer was, in pixels, at a time in milliseconds. */
export interface Sample {
  readonly at: number;
  readonly time: number;
}

/** Only the end of a drag counts for how fast it was let go. */
const RECENT = 100;
/** How long, in milliseconds, a throw takes to lose about two thirds of its speed. */
const FADE = 325;

/** Pixels per millisecond at the moment of letting go. Nothing when the pointer had stopped. */
export function speedOf(samples: readonly Sample[], released: number): number {
  const recent = samples.filter(({ time }) => released - time <= RECENT);
  const [first, last] = [recent[0], recent.at(-1)];
  if (first === undefined || last === undefined || last.time === first.time) {
    return 0;
  }
  return (last.at - first.at) / (last.time - first.time);
}

/** How far something thrown goes in some milliseconds, and its speed after them. */
export function decay(speed: number, elapsed: number): { distance: number; speed: number } {
  const kept = Math.exp(-elapsed / FADE);
  return { distance: speed * FADE * (1 - kept), speed: speed * kept };
}
