import type { Movement } from './movement.ts';

const TRAVEL = 400;
const PRESS = 260;

/** The finger of the player: it shows where a step acts. */
export class Pointer {
  readonly #element: HTMLElement;
  readonly #movement: Movement;
  #at: { x: number; y: number } | null = null;

  constructor(element: HTMLElement, movement: Movement) {
    this.#element = element;
    this.#movement = movement;
  }

  /** Travels to a point of the design and presses there. */
  async moveTo(x: number, y: number): Promise<void> {
    const from = this.#at ?? { x: x + 40, y: y + 60 };
    this.#at = { x, y };
    this.#element.hidden = false;
    const place = (point: { x: number; y: number }, scale: number) =>
      `translate(${String(point.x)}px, ${String(point.y)}px) scale(${String(scale)})`;
    const easing = 'cubic-bezier(0.3, 0, 0.2, 1)';
    const travel = [{ transform: place(from, 1) }, { transform: place({ x, y }, 1) }];
    await this.#movement.run(this.#element, travel, { duration: TRAVEL, easing });
    if (this.#at.x === x && this.#at.y === y) {
      const press = [1, 0.7, 1].map((scale) => ({ transform: place({ x, y }, scale) }));
      await this.#movement.run(this.#element, press, { duration: PRESS });
    }
  }

  hide(): void {
    this.#at = null;
    this.#element.hidden = true;
  }
}
