// Makes a mouse work like a finger on boards the size of a phone or tablet: no scroll bars, and
// dragging scrolls, with a throw at the end. Real touches keep the browser's own scrolling.
import type { Clock } from '../shared/clock.ts';
import { Finger } from './finger.ts';
import { decay, type Sample, speedOf } from './throw.ts';

/** How far the mouse moves before a press becomes a drag. */
const SLACK = 6;

const LOOK = `
* { scrollbar-width: none !important; }
html { user-select: none; -webkit-user-select: none; }
input, textarea, [contenteditable] { user-select: text; -webkit-user-select: text; }`;

/** What a drag has to leave alone: they use it themselves. */
const OWN_DRAG = 'input, textarea, select, [contenteditable], [draggable="true"]';

type Axis = 'x' | 'y';
type Point = Readonly<Record<Axis, number>>;

const pointOf = ({ clientX, clientY }: PointerEvent): Point => ({ x: clientX, y: clientY });

interface Drag {
  readonly pointer: number;
  readonly from: Element;
  readonly start: Point;
  axis: Axis;
  /** The box that moves, once it is known that this is a drag. */
  box: Element | null;
  samples: Sample[];
}

/** What each axis is called in the DOM. */
const AXES = {
  x: {
    at: 'scrollLeft',
    seen: 'clientWidth',
    whole: 'scrollWidth',
    overflow: 'overflowX',
    side: 'left',
    /** The values of `touch-action` that keep the browser from scrolling this way. */
    refusals: ['none', 'pan-y'],
  },
  y: {
    at: 'scrollTop',
    seen: 'clientHeight',
    whole: 'scrollHeight',
    overflow: 'overflowY',
    side: 'top',
    refusals: ['none', 'pan-x'],
  },
} as const;

/** Whether a box has somewhere to go. `delta` is how far the content would scroll. */
function canScroll(box: Element, axis: Axis, delta: number): boolean {
  const { at, seen, whole } = AXES[axis];
  return delta < 0 ? box[at] > 0 : box[at] + box[seen] < box[whole] - 1;
}

/** The element and what holds it, from the inside out. The page itself is the last. */
function* boxesAround(element: Element): Generator<Element> {
  for (let box: Element | null = element; box !== null; box = box.parentElement) {
    yield box;
  }
}

/** The closest box that can move that way, as with a finger. */
function boxFor(from: Element, axis: Axis, delta: number): Element | null {
  const { overflow, refusals } = AXES[axis];
  const boxes = [...boxesAround(from)];
  if (boxes.some((box) => refusals.some((one) => one === getComputedStyle(box).touchAction))) {
    return null;
  }
  const mayMove = (box: Element): boolean =>
    box === document.scrollingElement || /auto|scroll/.test(getComputedStyle(box)[overflow]);
  return boxes.find((box) => mayMove(box) && canScroll(box, axis, delta)) ?? null;
}

function moveBy(box: Element, axis: Axis, delta: number): void {
  box.scrollBy({ [AXES[axis].side]: delta, behavior: 'instant' });
}

export class Touch {
  readonly #clock: Clock;
  #drag: Drag | null = null;
  /** The throw under way. Another press stops it. */
  #throw = 0;
  #finger: Finger | null = null;

  constructor(clock: Clock) {
    this.#clock = clock;
  }

  start(): void {
    if (this.#finger !== null) {
      return;
    }
    const look = new CSSStyleSheet();
    look.replaceSync(LOOK);
    document.adoptedStyleSheets.push(look);
    this.#finger = new Finger();
    window.addEventListener('pointerdown', this.#press, true);
    window.addEventListener('pointermove', this.#move, true);
    window.addEventListener('pointerup', this.#release, true);
    window.addEventListener('pointercancel', this.#release, true);
    window.addEventListener('dragstart', this.#keepPictures, true);
  }

  readonly #press = (event: PointerEvent): void => {
    this.#throw += 1;
    this.#drag = null;
    const { target, button, pointerType, pointerId } = event;
    if (pointerType !== 'mouse' || button !== 0 || !(target instanceof Element)) {
      return;
    }
    this.#finger?.press(true);
    if (target.closest(OWN_DRAG) === null) {
      this.#drag = {
        pointer: pointerId,
        from: target,
        start: pointOf(event),
        axis: 'y',
        box: null,
        samples: [],
      };
    }
  };

  readonly #move = (event: PointerEvent): void => {
    const drag = this.#drag;
    if (drag?.pointer !== event.pointerId || (drag.box === null && !this.#begin(drag, event))) {
      return;
    }
    const at = pointOf(event)[drag.axis];
    const last = drag.samples.at(-1);
    if (drag.box !== null && last !== undefined) {
      moveBy(drag.box, drag.axis, last.at - at);
    }
    drag.samples = [...drag.samples.slice(-9), { at, time: event.timeStamp }];
  };

  /** Turns a press into a drag when it has gone far enough and something can move. */
  #begin(drag: Drag, event: PointerEvent): boolean {
    const now = pointOf(event);
    const moved: Point = { x: now.x - drag.start.x, y: now.y - drag.start.y };
    if (Math.hypot(moved.x, moved.y) < SLACK) {
      return false;
    }
    drag.axis = Math.abs(moved.x) > Math.abs(moved.y) ? 'x' : 'y';
    drag.box = boxFor(drag.from, drag.axis, -moved[drag.axis]);
    if (drag.box === null) {
      this.#drag = null;
      return false;
    }
    // Keeps the drag alive outside the screen.
    drag.from.setPointerCapture(event.pointerId);
    return true;
  }

  readonly #release = (event: PointerEvent): void => {
    this.#finger?.press(false);
    const drag = this.#drag;
    this.#drag = null;
    if (drag?.pointer !== event.pointerId || drag.box === null) {
      return;
    }
    this.#swallowClick();
    void this.#fling(drag.box, drag.axis, -speedOf(drag.samples, event.timeStamp));
  };

  /** A drag that ends over a button does not press it. */
  #swallowClick(): void {
    const swallow = (event: Event): void => {
      event.preventDefault();
      event.stopImmediatePropagation();
    };
    window.addEventListener('click', swallow, { capture: true, once: true });
    // The click comes right after the release, or not at all.
    void this.#clock.wait(0).then(() => {
      window.removeEventListener('click', swallow, true);
    });
  }

  async #fling(box: Element, axis: Axis, speed: number): Promise<void> {
    this.#throw += 1;
    const current = this.#throw;
    let before = this.#clock.now();
    let left = speed;
    while (current === this.#throw && Math.abs(left) > 0.02 && canScroll(box, axis, left)) {
      await new Promise((resolve) => this.#clock.requestFrame(resolve));
      const now = this.#clock.now();
      const { distance, speed: next } = decay(left, now - before);
      moveBy(box, axis, distance);
      [before, left] = [now, next];
    }
  }

  readonly #keepPictures = (event: DragEvent): void => {
    if (event.target instanceof Element && event.target.closest('[draggable="true"]') === null) {
      event.preventDefault();
    }
  };
}
