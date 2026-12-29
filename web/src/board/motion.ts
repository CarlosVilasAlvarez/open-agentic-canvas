import type { Clock } from '../shared/clock.ts';

const isFinite = (animation: Animation): boolean =>
  Number.isFinite(animation.effect?.getComputedTiming().endTime ?? 0);

const drawings = (): SVGSVGElement[] => [...document.querySelectorAll('svg')];

export class Motion {
  readonly #clock: Clock;
  readonly #paused = new Set<Animation>();
  readonly #started = new Map<Animation, number>();

  /** Kept because on a busy computer some entrances end before anybody can ask. */
  #entrances: Animation[] = [];

  constructor(clock: Clock) {
    this.#clock = clock;
    for (const start of ['animationstart', 'transitionrun']) {
      document.addEventListener(start, () => {
        this.#applyRate();
      });
    }
  }

  appeared(): void {
    this.#entrances = document.getAnimations();
  }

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

  replay(element: Element): void {
    for (const animation of element.getAnimations({ subtree: true })) {
      animation.cancel();
      animation.play();
    }
    for (const drawing of element.querySelectorAll('svg')) {
      drawing.setCurrentTime(0);
    }
  }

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

  settle(): void {
    for (const animation of document.getAnimations()) {
      if (isFinite(animation)) {
        animation.finish();
      }
    }
    this.pause();
  }

  /** Adds to earlier calls, and gives the same picture every time. */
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
