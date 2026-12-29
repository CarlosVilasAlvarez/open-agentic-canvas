import { create } from '../shared/dom.ts';

/** Milliseconds. A curtain lifted sooner would only flash. */
const AT_ONCE = 120;

/** The picture never comes into focus: it is softer than the screen and would be seen to change. */
export class Curtain {
  readonly #box: HTMLElement;
  readonly #since = performance.now();

  constructor(box: HTMLElement) {
    this.#box = box;
  }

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
