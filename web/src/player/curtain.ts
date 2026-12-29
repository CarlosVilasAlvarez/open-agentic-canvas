import { create } from '../shared/dom.ts';

/** Shown before this many milliseconds, a screen needs no curtain: it would only flash. */
const AT_ONCE = 120;

/**
 * What is seen until the first screen is ready: its picture out of focus, with light passing over
 * it. It never comes into focus: its letters would be softer than the real ones, and be seen to
 * change. It just gives way to the screen, which is already sharp underneath.
 */
export class Curtain {
  readonly #box: HTMLElement;
  readonly #since = performance.now();

  constructor(box: HTMLElement) {
    this.#box = box;
  }

  /** `address` is that of the picture, or empty when there is none. */
  show(address: string): void {
    if (address === '') {
      return;
    }
    const picture = create('img');
    picture.alt = '';
    picture.addEventListener('load', () => {
      picture.classList.add('loaded');
    });
    picture.src = address;
    this.#box.append(picture);
  }

  lift(): void {
    if (performance.now() - this.#since < AT_ONCE) {
      this.#box.remove();
      return;
    }
    this.#box.classList.add('lifted');
    this.#box.addEventListener('transitionend', ({ target }) => {
      if (target === this.#box) this.#box.remove();
    });
  }
}
