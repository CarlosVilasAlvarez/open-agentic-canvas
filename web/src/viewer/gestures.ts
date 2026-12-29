// Pointer, wheel and touch on the stage: pan, zoom at the pointer, and plain clicks.

import { pan, type Point, zoomAt } from './camera.ts';
import type { Motion } from './motion.ts';

const CLICK_SLOP = 4;
const LINE_PX = 16;
const WHEEL_STEP_MAX = 50;
const ZOOM_PER_PX = 0.01;

export interface StageEvents {
  /** A press that did not drag, on a frame or on the empty canvas. */
  click(frameId: string | null, at: Point): void;
  hover(frameId: string | null): void;
}

interface Press {
  start: Point;
  frameId: string | null;
  dragged: boolean;
}

export const frameAt = (target: EventTarget | null): string | null =>
  target instanceof Element
    ? (target.closest<HTMLElement>('.frame, .label')?.dataset.id ?? null)
    : null;

export class Gestures {
  private readonly pointers = new Map<number, Point>();
  private press: Press | null = null;
  private spaceHeld = false;
  private scale = 1;

  constructor(
    private readonly stage: HTMLElement,
    private readonly motion: Motion,
    private readonly events: StageEvents,
  ) {
    stage.addEventListener(
      'wheel',
      (event) => {
        this.wheel(event);
      },
      { passive: false },
    );
    stage.addEventListener('pointerdown', (event) => {
      this.down(event);
    });
    stage.addEventListener('pointermove', (event) => {
      this.move(event);
    });
    for (const type of ['pointerup', 'pointercancel'] as const) {
      stage.addEventListener(type, (event) => {
        this.up(event);
      });
    }
    stage.addEventListener('pointerover', (event) => {
      events.hover(frameAt(event.target));
    });
    this.pinchOnSafari();
  }

  holdSpace(held: boolean): void {
    this.spaceHeld = held;
    this.stage.classList.toggle('grab', held);
  }

  private wheel(event: WheelEvent): void {
    const isZoom = event.ctrlKey || event.metaKey;
    // A long note scrolls inside its card.
    const inNote =
      event.target instanceof Element && event.target.closest('.card :is(.said, textarea)');
    if (inNote && !isZoom) return;
    event.preventDefault();
    const unit = event.deltaMode === WheelEvent.DOM_DELTA_PIXEL ? 1 : LINE_PX;
    const dx = event.deltaX * unit;
    const dy = event.deltaY * unit;
    if (isZoom) {
      const step = Math.max(-WHEEL_STEP_MAX, Math.min(WHEEL_STEP_MAX, dy));
      const at = { x: event.clientX, y: event.clientY };
      this.motion.set(zoomAt(this.motion.camera, at, Math.exp(-step * ZOOM_PER_PX)));
    } else {
      // Shift turns a vertical wheel sideways where the browser has not already done it.
      const sideways = event.shiftKey && dx === 0;
      this.motion.set(pan(this.motion.camera, sideways ? -dy : -dx, sideways ? 0 : -dy));
    }
  }

  private down(event: PointerEvent): void {
    const onControl =
      event.target instanceof Element && event.target.closest('.label, .heading a, .pin, .card');
    if (event.button === 2 || onControl) return;
    // Stops the middle button's autoscroll.
    if (event.button === 1) event.preventDefault();
    this.stage.setPointerCapture(event.pointerId);
    const start = { x: event.clientX, y: event.clientY };
    this.pointers.set(event.pointerId, start);
    const panOnly = event.button !== 0 || this.spaceHeld || this.pointers.size > 1;
    this.press = { start, frameId: frameAt(event.target), dragged: panOnly };
  }

  private move(event: PointerEvent): void {
    const last = this.pointers.get(event.pointerId);
    if (last === undefined || this.press === null) return;
    const now = { x: event.clientX, y: event.clientY };
    const { start } = this.press;
    this.press.dragged ||= Math.hypot(now.x - start.x, now.y - start.y) > CLICK_SLOP;
    if (!this.press.dragged) return;
    this.stage.classList.add('dragging');
    const other = [...this.pointers].find(([id]) => id !== event.pointerId)?.[1];
    this.pointers.set(event.pointerId, now);
    if (other === undefined) {
      this.motion.set(pan(this.motion.camera, now.x - last.x, now.y - last.y));
    } else {
      this.pinch(last, now, other);
    }
  }

  /** Two fingers: the midpoint drags the canvas and their distance zooms it. */
  private pinch(last: Point, now: Point, other: Point): void {
    const before = Math.hypot(last.x - other.x, last.y - other.y);
    const after = Math.hypot(now.x - other.x, now.y - other.y);
    const middle = { x: (now.x + other.x) / 2, y: (now.y + other.y) / 2 };
    const moved = pan(this.motion.camera, (now.x - last.x) / 2, (now.y - last.y) / 2);
    this.motion.set(zoomAt(moved, middle, before === 0 ? 1 : after / before));
  }

  private up(event: PointerEvent): void {
    if (!this.pointers.delete(event.pointerId) || this.pointers.size > 0) return;
    this.stage.classList.remove('dragging');
    if (this.press !== null && !this.press.dragged && event.type === 'pointerup') {
      this.events.click(this.press.frameId, this.press.start);
    }
    this.press = null;
  }

  /** Safari reports a trackpad pinch as gesture events instead of ctrl+wheel. */
  private pinchOnSafari(): void {
    this.stage.addEventListener('gesturestart', (event) => {
      event.preventDefault();
      this.scale = 1;
    });
    this.stage.addEventListener('gesturechange', (event) => {
      event.preventDefault();
      // On touch screens the pointer events already handle the pinch.
      if (this.pointers.size > 0 || !('scale' in event)) return;
      const scale = Number(event.scale);
      // Safari's own kind of event, which is not a MouseEvent but has its place.
      const at = {
        x: 'clientX' in event ? Number(event.clientX) : innerWidth / 2,
        y: 'clientY' in event ? Number(event.clientY) : innerHeight / 2,
      };
      this.motion.set(zoomAt(this.motion.camera, at, scale / this.scale));
      this.scale = scale;
    });
  }
}
