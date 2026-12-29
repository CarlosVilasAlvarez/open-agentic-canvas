// What the person says to the agent on the canvas: pins, the card to write and read, and the list.

import { byId, create } from '../shared/dom.ts';
import { chosenIn, fetchNotes, leaveNote, type Note, NoteError } from '../shared/notes.ts';
import type { Point, Rect, Size } from './camera.ts';
import { NoteCard } from './note-card.ts';
import { Pins } from './pins.ts';
import { onScreen } from './placing.ts';
import { Pointing, type PointingHost } from './pointing.ts';

export interface NotesHost extends PointingHost {
  readonly viewport: Size;
  /** Whether a frame is on some page of the canvas. */
  exists(frame: string): boolean;
  /** Goes to a frame, on whatever page it is. */
  show(frame: string): void;
  /** Called with the new notes, to draw again what depends on them. */
  noted(notes: readonly Note[]): void;
}

/** How long a message stays. */
const TOLD_MS = 6000;

export class Notes {
  private notes: readonly Note[] = [];
  private readonly button = byId('note', HTMLButtonElement);
  private readonly message = byId('told', HTMLParagraphElement);
  private readonly pins: Pins;
  private readonly card: NoteCard;
  private readonly pointing: Pointing;
  private timer = 0;

  constructor(
    stage: HTMLElement,
    private readonly host: NotesHost,
  ) {
    const layer = byId('notes-layer', HTMLDivElement);
    this.pointing = new Pointing(stage, layer, host);
    this.pins = new Pins(layer, (note) => {
      this.open(note);
    });
    this.card = new NoteCard(layer, () => {
      this.point(false);
      this.button.focus({ preventScroll: true });
    });
    this.button.addEventListener('click', () => {
      this.point(!this.pointing.on);
    });
  }

  get isPointing(): boolean {
    return this.pointing.on;
  }

  /** Starts or ends pointing at what a note is about. */
  point(isOn: boolean): void {
    if (isOn) this.card.close();
    this.pointing.set(isOn);
    this.button.setAttribute('aria-pressed', String(isOn));
    if (isOn) this.tell('Point at what should change');
    else this.message.hidden = true;
  }

  /** Closes the card, or ends pointing. Returns whether there was something to close. */
  dismiss(): boolean {
    const isOpen = this.card.place !== null || this.pointing.on;
    this.card.close();
    this.point(false);
    return isOpen;
  }

  async write(frame: string | null, at: Point): Promise<void> {
    if (frame === null) return;
    const pointed = await this.pointing.at(frame, at);
    // Pointing may have been called off while the board was asked.
    if (pointed === null || !this.pointing.on) return;
    this.pointing.held = true;
    this.message.hidden = true;
    this.card.write(pointed);
    this.paint();
  }

  async refetch(): Promise<void> {
    try {
      this.set(await fetchNotes());
    } catch (error) {
      // The canvas already tells that the server is not there.
      if (!(error instanceof NoteError)) throw error;
    }
  }

  async choose(frame: string): Promise<void> {
    try {
      await leaveNote({ kind: 'choice', frame });
      this.tell('Chosen. Your agent is told; if it is not working now, tell it to read your notes');
    } catch (error) {
      if (!(error instanceof NoteError)) throw error;
      this.tell(`${error.message}.`);
    }
  }

  chosenIn(section: string): string | undefined {
    return chosenIn(this.notes, section);
  }

  paint(): void {
    const { camera, viewport } = this.host;
    const placed = (frame: string): Rect | undefined => this.host.placed(frame);
    this.pins.paint(camera, placed);
    const { place } = this.card;
    if (place === null) return;
    // A note of a frame that was renamed or deleted still has to be read and removed.
    const nowhere = this.host.exists(place.frame)
      ? null
      : { x: viewport.width / 2, y: viewport.height / 3 };
    this.card.paint(onScreen(place, camera, placed(place.frame)) ?? nowhere, viewport);
  }

  /** The entries of the list of notes: the open ones first, the newest on top. */
  entries(): HTMLElement[] {
    const ordered = [...this.notes].reverse();
    return [...ordered.filter(({ done }) => !done), ...ordered.filter(({ done }) => done)].map(
      (note) => this.entry(note),
    );
  }

  get openCount(): number {
    return this.notes.filter(({ done }) => !done).length;
  }

  private entry(note: Note): HTMLElement {
    const entry = create('button', note.done ? 'done' : '');
    entry.type = 'button';
    entry.append(create('strong', '', about(note)), create('span', '', saying(note)));
    entry.addEventListener('click', () => {
      this.host.show(note.frame);
      this.open(note);
    });
    return entry;
  }

  private open(note: Note): void {
    this.point(false);
    this.card.read(note);
    this.paint();
  }

  private set(notes: readonly Note[]): void {
    this.notes = notes;
    this.pins.set(notes);
    this.card.follow(notes);
    this.host.noted(notes);
    this.paint();
  }

  private tell(text: string): void {
    this.message.textContent = text;
    this.message.hidden = false;
    window.clearTimeout(this.timer);
    this.timer = window.setTimeout(() => {
      this.message.hidden = true;
    }, TOLD_MS);
  }
}

const about = ({ kind, element, frame, rev = 0 }: Note): string =>
  ({
    comment: element ?? frame,
    choice: `${frame} chosen`,
    return: `${frame} back to ${String(rev)}`,
  })[kind];

const saying = ({ done, reply, text, seen }: Note): string => {
  if (done) return `✓ ${reply ?? 'Done'}`;
  return text ?? (seen ? 'Your agent has read it' : 'Waiting for your agent');
};
