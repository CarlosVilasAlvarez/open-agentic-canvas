/**
 * The time a board lives in. It replaces the timers, animation frames and dates of the page before
 * any design code runs, so the host can pause, slow down or step everything that moves.
 *
 * It is `live` (follows real time at a rate), or `manual` (moves only through `advance`).
 */

interface Timer {
  readonly id: number;
  readonly run: () => void;
  readonly every: number | null;
  due: number;
}

type Frame = (time: number) => void;

const FRAME_MS = 1000 / 60;

/** The parts of the page the clock replaces. */
export interface Native {
  now(): number;
  setTimeout(run: () => void, delay: number): number;
  clearTimeout(id: number): void;
  requestAnimationFrame(run: Frame): number;
  /** Says that a callback failed, the way the page itself would. */
  reportError(error: unknown): void;
}

export class Clock {
  readonly #native: Native;
  readonly #timers = new Map<number, Timer>();
  readonly #frames = new Map<number, Frame>();
  #ids = 0;
  #rate = 1;
  #running = true;
  /** Board time at the real time `#since`. */
  #base: number;
  #since: number;
  #wake: number | null = null;
  #framePending = false;

  constructor(native: Native) {
    this.#native = native;
    this.#base = native.now();
    this.#since = this.#base;
  }

  now(): number {
    return this.#running
      ? this.#base + (this.#native.now() - this.#since) * this.#rate
      : this.#base;
  }

  get rate(): number {
    return this.#rate;
  }

  get running(): boolean {
    return this.#running;
  }

  setRate(rate: number): void {
    this.#rebase();
    this.#rate = rate;
    this.#schedule();
  }

  pause(): void {
    this.#rebase();
    this.#running = false;
    this.#schedule();
  }

  resume(): void {
    this.#rebase();
    this.#running = true;
    this.#schedule();
    this.#requestFrame();
  }

  /** Moves a paused clock forward one frame at a time and calls `tick` after each. */
  advance(milliseconds: number, tick: () => void): void {
    const end = this.#base + milliseconds;
    while (this.#base < end) {
      this.#base = Math.min(end, this.#base + FRAME_MS);
      this.#runTimers();
      this.#runFrames();
      tick();
    }
  }

  setTimer(run: () => void, delay: number, every = false): number {
    const wait = Math.max(0, delay || 0);
    this.#ids += 1;
    const timer = { id: this.#ids, run, every: every ? Math.max(4, wait) : null };
    this.#timers.set(timer.id, { ...timer, due: this.now() + wait });
    this.#schedule();
    return timer.id;
  }

  clearTimer(id: number): void {
    this.#timers.delete(id);
  }

  requestFrame(run: Frame): number {
    this.#ids += 1;
    this.#frames.set(this.#ids, run);
    this.#requestFrame();
    return this.#ids;
  }

  cancelFrame(id: number): void {
    this.#frames.delete(id);
  }

  wait(milliseconds: number): Promise<void> {
    return new Promise((resolve) => {
      this.setTimer(resolve, milliseconds);
    });
  }

  #rebase(): void {
    this.#base = this.now();
    this.#since = this.#native.now();
  }

  /** Asks for one real timer, for the earliest of ours. */
  #schedule(): void {
    if (this.#wake !== null) {
      this.#native.clearTimeout(this.#wake);
      this.#wake = null;
    }
    if (!this.#running || this.#timers.size === 0) {
      return;
    }
    const next = Math.min(...[...this.#timers.values()].map(({ due }) => due));
    this.#wake = this.#native.setTimeout(
      () => {
        this.#wake = null;
        this.#runTimers();
        this.#schedule();
      },
      Math.max(0, (next - this.now()) / this.#rate),
    );
  }

  #runTimers(): void {
    const now = this.now();
    const due = [...this.#timers.values()]
      .filter((timer) => timer.due <= now + 0.5)
      .sort((a, b) => a.due - b.due);
    for (const timer of due) {
      if (!this.#timers.has(timer.id)) {
        continue;
      }
      if (timer.every === null) {
        this.#timers.delete(timer.id);
      } else {
        timer.due = Math.max(timer.due + timer.every, now);
      }
      this.#call(timer.run);
    }
  }

  /** One callback that fails does not stop the others, nor the clock. */
  #call(run: () => void): void {
    try {
      run();
    } catch (error) {
      this.#native.reportError(error);
    }
  }

  #requestFrame(): void {
    if (this.#framePending || !this.#running || this.#frames.size === 0) {
      return;
    }
    this.#framePending = true;
    this.#native.requestAnimationFrame(() => {
      this.#framePending = false;
      if (this.#running) {
        this.#runFrames();
      }
    });
  }

  #runFrames(): void {
    const frames = [...this.#frames.values()];
    this.#frames.clear();
    const now = this.now();
    for (const run of frames) {
      this.#call(() => {
        run(now);
      });
    }
    this.#requestFrame();
  }
}
