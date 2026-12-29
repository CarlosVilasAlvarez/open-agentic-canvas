// A numbered pin on every place the person left a note about, the same size at any zoom.

import { create } from '../shared/dom.ts';
import type { Note } from '../shared/notes.ts';
import type { Camera, Rect } from './camera.ts';
import { toScreen } from './camera.ts';
import { MIN_ZOOM_WITH_TITLES } from './labels.ts';
import { moveTo, onScreen } from './placing.ts';

/** The height of a pin. */
const PIN_PX = 28;

export class Pins {
  private readonly pins = new Map<number, HTMLButtonElement>();
  private notes: readonly Note[] = [];

  constructor(
    private readonly root: HTMLElement,
    private readonly open: (note: Note) => void,
  ) {}

  set(notes: readonly Note[]): void {
    this.notes = notes.filter(({ kind }) => kind === 'comment');
    const ids = new Set(this.notes.map(({ id }) => id));
    for (const [id, pin] of this.pins) {
      if (ids.has(id)) continue;
      pin.remove();
      this.pins.delete(id);
    }
    for (const note of this.notes) {
      const pin = this.pins.get(note.id) ?? this.add(note.id);
      pin.classList.toggle('done', note.done === true);
      pin.textContent = note.done ? '✓' : String(note.id);
      pin.setAttribute('aria-label', `Note ${String(note.id)}: ${note.text ?? ''}`);
    }
  }

  paint(camera: Camera, placed: (frame: string) => Rect | undefined): void {
    for (const note of this.notes) {
      const pin = this.pins.get(note.id);
      const frame = placed(note.frame);
      const at = onScreen(note, camera, frame);
      if (pin === undefined) continue;
      pin.hidden = at === null;
      if (at === null || frame === undefined) continue;
      // At the top of a frame it hangs, not to cover the title with its links to play.
      const covers = at.y - PIN_PX < toScreen(camera, frame).y;
      pin.classList.toggle('hanging', covers && camera.zoom >= MIN_ZOOM_WITH_TITLES);
      moveTo(pin, at);
    }
  }

  focus(id: number): void {
    this.pins.get(id)?.focus();
  }

  private add(id: number): HTMLButtonElement {
    const pin = create('button', 'pin');
    pin.type = 'button';
    pin.addEventListener('click', () => {
      const note = this.notes.find((one) => one.id === id);
      if (note !== undefined) this.open(note);
    });
    this.pins.set(id, pin);
    this.root.append(pin);
    return pin;
  }
}
