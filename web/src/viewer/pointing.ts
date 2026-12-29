import { create } from '../shared/dom.ts';
import { type Camera, type Point, type Rect, toScreen } from './camera.ts';
import { frameAt } from './gestures.ts';
import { moveTo } from './placing.ts';

/** In pixels of the frame. */
export interface Marked extends Rect {
  element: string;
}

export interface PointingHost {
  readonly camera: Camera;
  placed(frame: string): Rect | undefined;
  /** Null when that frame cannot tell. */
  ask(frame: string, at: Point): Promise<Marked | null>;
}

export interface Pointed {
  readonly frame: string;
  readonly x: number;
  readonly y: number;
  readonly element: string;
}

export class Pointing {
  #isOn = false;
  held = false;
  readonly #outline = create('div', 'outline');
  readonly #name = create('span');
  /** Only the latest is asked about while an answer is on its way. */
  #next: PointerEvent | null = null;
  #asking = false;
  readonly #stage: HTMLElement;
  readonly #host: PointingHost;

  constructor(stage: HTMLElement, layer: HTMLElement, host: PointingHost) {
    this.#stage = stage;
    this.#host = host;
    this.#outline.hidden = true;
    this.#outline.append(this.#name);
    layer.append(this.#outline);
    stage.addEventListener('pointermove', (event) => {
      this.#next = event;
      if (this.#isOn && !this.held && !this.#asking) void this.#follow();
    });
    stage.addEventListener('pointerleave', () => {
      if (!this.held) this.hide();
    });
  }

  get on(): boolean {
    return this.#isOn;
  }

  set(isOn: boolean): void {
    this.#isOn = isOn;
    this.held = false;
    this.#stage.classList.toggle('noting', isOn);
    if (!isOn) this.hide();
  }

  hide(): void {
    this.#next = null;
    this.#outline.hidden = true;
  }

  async at(frame: string, screen: Point): Promise<Pointed | null> {
    const box = this.#host.placed(frame);
    if (box === undefined) return null;
    const { x, y, zoom } = this.#host.camera;
    const at = { x: (screen.x - x) / zoom - box.x, y: (screen.y - y) / zoom - box.y };
    const marked = await this.#host.ask(frame, at);
    if (marked !== null && this.#isOn) this.#show(box, marked);
    return { frame, ...at, element: marked?.element ?? '' };
  }

  async #follow(): Promise<void> {
    this.#asking = true;
    while (this.#next !== null) {
      const { target, clientX, clientY } = this.#next;
      this.#next = null;
      const frame = frameAt(target);
      const found = frame === null ? null : await this.at(frame, { x: clientX, y: clientY });
      if (!this.on || !found?.element) this.#outline.hidden = true;
    }
    this.#asking = false;
  }

  #show(frame: Rect, marked: Marked): void {
    if (marked.element === '') return;
    const box = toScreen(this.#host.camera, {
      ...marked,
      x: frame.x + marked.x,
      y: frame.y + marked.y,
    });
    moveTo(this.#outline, box);
    this.#outline.style.width = `${String(Math.round(box.width))}px`;
    this.#outline.style.height = `${String(Math.round(box.height))}px`;
    this.#name.textContent = marked.element;
    this.#outline.hidden = false;
  }
}
