import { between, type Camera, easeInOut, type Size } from './camera.ts';
import type { Stage } from './stage.ts';

const SHARPEN_AFTER_MS = 150;
const STILL_AFTER_MS = 200;
const SURVEY_EVERY_MS = 100;
const FLIGHT_MS = 320;

interface Flight {
  from: Camera;
  to: Camera;
  start: number;
}

export class Motion {
  camera: Camera = { x: 0, y: 0, zoom: 1 };
  readonly viewport: Size = { width: window.innerWidth, height: window.innerHeight };
  #flight: Flight | null = null;
  #frame = 0;
  #surveyed = 0;
  #moving = false;
  #sharpen = 0;
  #settle = 0;
  #drop = 0;
  readonly #reduced = window.matchMedia('(prefers-reduced-motion: reduce)');
  readonly #stage: Stage;
  readonly #world: HTMLElement;
  readonly #painted: (camera: Camera) => void;
  readonly #stopped: (camera: Camera) => void;

  constructor(
    stage: Stage,
    world: HTMLElement,
    painted: (camera: Camera) => void,
    stopped: (camera: Camera) => void,
  ) {
    this.#stage = stage;
    this.#world = world;
    this.#painted = painted;
    this.#stopped = stopped;
  }

  /** Does not paint: the next `refresh` does. */
  place(camera: Camera): void {
    this.#flight = null;
    this.camera = camera;
  }

  set(camera: Camera): void {
    this.#flight = null;
    this.#move(camera);
  }

  fly(to: Camera): void {
    if (this.#reduced.matches) {
      this.set(to);
      return;
    }
    this.#flight = { from: this.camera, to, start: performance.now() };
    this.#schedule();
  }

  refresh(): void {
    const nextDrop = this.#stage.survey(this.camera, this.viewport, !this.#moving);
    window.clearTimeout(this.#drop);
    if (nextDrop !== null) {
      this.#drop = window.setTimeout(() => {
        this.refresh();
      }, nextDrop - performance.now());
    }
    this.#painted(this.camera);
  }

  #move(camera: Camera): void {
    this.camera = camera;
    this.#moving = true;
    this.#world.classList.add('moving');
    window.clearTimeout(this.#sharpen);
    window.clearTimeout(this.#settle);
    this.#sharpen = window.setTimeout(() => {
      this.#world.classList.remove('moving');
    }, SHARPEN_AFTER_MS);
    this.#settle = window.setTimeout(() => {
      this.#moving = false;
      this.refresh();
      this.#stopped(this.camera);
    }, STILL_AFTER_MS);
    this.#schedule();
  }

  #schedule(): void {
    if (this.#frame !== 0) return;
    this.#frame = window.requestAnimationFrame((time) => {
      this.#frame = 0;
      this.#step(time);
    });
  }

  #step(time: number): void {
    if (this.#flight !== null) this.#advance(this.#flight, time);
    if (time - this.#surveyed >= SURVEY_EVERY_MS) {
      this.#surveyed = time;
      this.refresh();
    } else {
      this.#stage.paint(this.camera);
      this.#painted(this.camera);
    }
  }

  #advance({ from, to, start }: Flight, time: number): void {
    const t = Math.min(1, Math.max(0, (time - start) / FLIGHT_MS));
    this.#move(between(from, to, easeInOut(t), this.viewport));
    if (t === 1) this.#flight = null;
  }
}
