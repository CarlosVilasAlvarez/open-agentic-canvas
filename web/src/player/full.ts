import { byId } from '../shared/dom.ts';
import { LEFT_FULL } from '../shared/messages.ts';
import { source } from './source.ts';

/** How long the controls stay in sight, for the person to learn where they are. */
const HINT = 2500;

/** On the canvas, which has asked for the monitor itself and takes this page away at the end. */
export const isInCanvas = source.hasCanvas && window.parent !== window;

/** The mode in which the design has the whole monitor. */
export class FullScreen {
  readonly #button: HTMLButtonElement;
  readonly #changed: () => void;
  #timer = 0;

  constructor(button: HTMLButtonElement, changed: () => void) {
    this.#button = button;
    this.#changed = changed;
    button.addEventListener('click', () => {
      this.toggle();
    });
    // A finger cannot rest over the edge that stays in sight: it touches it.
    byId('controls', HTMLElement).addEventListener('pointerdown', () => {
      if (this.isOn) this.#hint();
    });
    document.addEventListener('fullscreenchange', () => {
      this.#set(document.fullscreenElement !== null);
    });
  }

  get isOn(): boolean {
    return document.body.classList.contains('full');
  }

  toggle(): void {
    if (this.isOn) {
      this.leave();
      return;
    }
    // A browser without it, such as Safari on an iPhone, at least gives the design the whole window.
    this.#set(true);
    if (document.fullscreenEnabled) {
      void document.documentElement.requestFullscreen();
    }
  }

  /** Fills the window from the start: whoever opened this has the monitor, or cannot have it. */
  begin(): void {
    this.#set(true);
  }

  leave(): void {
    if (isInCanvas) {
      window.parent.postMessage(LEFT_FULL, location.origin);
    } else if (document.fullscreenElement === null) {
      this.#set(false);
    } else {
      void document.exitFullscreen();
    }
  }

  /** Shows the controls for a moment. */
  #hint(): void {
    document.body.classList.add('hint');
    window.clearTimeout(this.#timer);
    this.#timer = window.setTimeout(() => {
      document.body.classList.remove('hint');
    }, HINT);
  }

  #set(isOn: boolean): void {
    if (isOn === this.isOn) {
      return;
    }
    document.body.classList.toggle('full', isOn);
    this.#hint();
    const name = isOn ? 'Exit full screen' : 'Full screen';
    this.#button.setAttribute('aria-label', name);
    const text = this.#button.querySelector('span');
    if (text !== null) text.textContent = name;
    this.#changed();
  }
}
