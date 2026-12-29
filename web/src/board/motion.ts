import type { Clock } from '../shared/clock.ts';

const isFinite = (animation: Animation): boolean =>
  Number.isFinite(animation.effect?.getComputedTiming().endTime ?? 0);

const drawings = (): SVGSVGElement[] => [...document.querySelectorAll('svg')];

/** Pauses, slows down, finishes or steps everything that moves on the board. */
export class Motion {
  readonly #clock: Clock;
  readonly #paused = new Set<Animation>();
  /** When each animation started, while the board is stepped by hand. */
  readonly #started = new Map<Animation, number>();

  /** What moved when the board appeared. On a busy computer some end before anybody can ask. */
  #entrances: Animation[] = [];

  constructor(clock: Clock) {
    this.#clock = clock;
    for (const start of ['animationstart', 'transitionrun']) {
      document.addEventListener(start, () => {
        this.#applyRate();
      });
    }
  }

  /** Remembers what moves now that the board has appeared. */
  appeared(): void {
    this.#entrances = document.getAnimations();
  }

  /** Everything that moves, with the entrances that are over. */
  all(): Animation[] {
    const there = this.#entrances.filter(({ playState }) => playState !== 'idle');
    return [...new Set([...there, ...document.getAnimations()])];
  }

  pause(): void {
    this.#clock.pause();
    for (const animation of document.getAnimations()) {
      if (animation.playState === 'running') {
        animation.pause();
        this.#paused.add(animation);
      }
    }
    for (const drawing of drawings()) {
      drawing.pauseAnimations();
    }
  }

  resume(): void {
    this.#clock.resume();
    for (const animation of this.#paused) {
      animation.play();
    }
    this.#paused.clear();
    for (const drawing of drawings()) {
      drawing.unpauseAnimations();
    }
  }

  setRate(rate: number): void {
    this.#clock.setRate(rate);
    this.#applyRate();
  }

  #applyRate(): void {
    const { rate } = this.#clock;
    for (const animation of document.getAnimations()) {
      if (animation.playbackRate !== rate) {
        animation.updatePlaybackRate(rate);
      }
    }
  }

  /** Starts the animations of an element and what it holds again. */
  replay(element: Element): void {
    for (const animation of element.getAnimations({ subtree: true })) {
      animation.cancel();
      animation.play();
    }
    for (const drawing of element.querySelectorAll('svg')) {
      drawing.setCurrentTime(0);
    }
  }

  /** Waits until nothing with an end is moving, or for `limit` milliseconds. */
  async settled(limit: number): Promise<void> {
    const end = this.#clock.now() + limit;
    const isMoving = (): boolean =>
      document
        .getAnimations()
        .some((animation) => animation.playState === 'running' && isFinite(animation));
    while (isMoving() && this.#clock.now() < end) {
      await this.#clock.wait(16);
    }
  }

  /** Jumps to how the board looks once its entrances are over, and holds it there. */
  settle(): void {
    for (const animation of document.getAnimations()) {
      if (isFinite(animation)) {
        animation.finish();
      }
    }
    this.pause();
  }

  /**
   * Moves a board that has just loaded to the picture it shows after `milliseconds`, the same one
   * every time. Can be called again to go further.
   */
  advance(milliseconds: number): void {
    if (this.#clock.running) {
      this.#clock.pause();
      this.#hold();
    }
    this.#clock.advance(milliseconds, () => {
      this.#hold();
    });
    for (const drawing of drawings()) {
      drawing.pauseAnimations();
      drawing.setCurrentTime(this.#clock.now() / 1000);
    }
  }

  /** Puts every animation at the time of the clock. A new one starts now. */
  #hold(): void {
    const now = this.#clock.now();
    for (const animation of this.all()) {
      const started = this.#started.get(animation) ?? now;
      this.#started.set(animation, started);
      const end = Number(animation.effect?.getComputedTiming().endTime ?? 0);
      if (now - started >= end) {
        animation.finish();
      } else {
        animation.pause();
        animation.currentTime = now - started;
      }
    }
  }
}
