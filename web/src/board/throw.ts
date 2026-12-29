/** Pixels and milliseconds. */
export interface Sample {
  readonly at: number;
  readonly time: number;
}

const RECENT = 100;
/** The time constant of the slowing down, in milliseconds. */
const FADE = 325;

/** Pixels per millisecond. */
export function speedOf(samples: readonly Sample[], released: number): number {
  const recent = samples.filter(({ time }) => released - time <= RECENT);
  const [first, last] = [recent[0], recent.at(-1)];
  if (first === undefined || last === undefined || last.time === first.time) {
    return 0;
  }
  return (last.at - first.at) / (last.time - first.time);
}

export function decay(speed: number, elapsed: number): { distance: number; speed: number } {
  const kept = Math.exp(-elapsed / FADE);
  return { distance: speed * FADE * (1 - kept), speed: speed * kept };
}
