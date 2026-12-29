// The camera in motion: at most one paint per animation frame, flights, and the two moments after
// it stops (text gets sharp again, then frames may go live).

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
  private flight: Flight | null = null;
  private frame = 0;
  private surveyed = 0;
  private moving = false;
  private sharpen = 0;
  private settle = 0;
  private drop = 0;
  private readonly reduced = window.matchMedia('(prefers-reduced-motion: reduce)');

  constructor(
    private readonly stage: Stage,
    private readonly world: HTMLElement,
    private readonly painted: (camera: Camera) => void,
    private readonly stopped: (camera: Camera) => void,
  ) {}

  /**
   * Puts the camera where a page starts. Nothing moves, so all is drawn sharp and runs at once. The
   * next `refresh` shows it.
   */
  place(camera: Camera): void {
    this.flight = null;
    this.camera = camera;
  }

  /** Moves the camera now, ending any flight. */
  set(camera: Camera): void {
    this.flight = null;
    this.move(camera);
  }

  /** Eases to a camera, or jumps when the person asks for reduced motion. */
  fly(to: Camera): void {
    if (this.reduced.matches) {
      this.set(to);
      return;
    }
    this.flight = { from: this.camera, to, start: performance.now() };
    this.schedule();
  }

  /** Surveys again after something other than the camera changed. */
  refresh(): void {
    const nextDrop = this.stage.survey(this.camera, this.viewport, !this.moving);
    window.clearTimeout(this.drop);
    if (nextDrop !== null) {
      this.drop = window.setTimeout(() => {
        this.refresh();
      }, nextDrop - performance.now());
    }
    this.painted(this.camera);
  }

  private move(camera: Camera): void {
    this.camera = camera;
    this.moving = true;
    this.world.classList.add('moving');
    window.clearTimeout(this.sharpen);
    window.clearTimeout(this.settle);
    this.sharpen = window.setTimeout(() => {
      this.world.classList.remove('moving');
    }, SHARPEN_AFTER_MS);
    this.settle = window.setTimeout(() => {
      this.moving = false;
      this.refresh();
      this.stopped(this.camera);
    }, STILL_AFTER_MS);
    this.schedule();
  }

  private schedule(): void {
    if (this.frame !== 0) return;
    this.frame = window.requestAnimationFrame((time) => {
      this.frame = 0;
      this.step(time);
    });
  }

  private step(time: number): void {
    if (this.flight !== null) this.advance(this.flight, time);
    if (time - this.surveyed >= SURVEY_EVERY_MS) {
      this.surveyed = time;
      this.refresh();
    } else {
      this.stage.paint(this.camera);
      this.painted(this.camera);
    }
  }

  private advance({ from, to, start }: Flight, time: number): void {
    const t = Math.min(1, Math.max(0, (time - start) / FLIGHT_MS));
    this.move(between(from, to, easeInOut(t), this.viewport));
    if (t === 1) this.flight = null;
  }
}
