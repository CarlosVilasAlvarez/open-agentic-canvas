// The card next to a pin: to write a note, or to read one and what the agent answered.

import { create } from '../shared/dom.ts';
import { leaveNote, type Note, NoteError, progress, removeNote } from '../shared/notes.ts';
import type { Point, Size } from './camera.ts';
import { beside, moveTo, type Place } from './placing.ts';

/** With a finger, the keyboard takes the lower part of the screen. */
const WRITING_ROOM = 0.32;

export class NoteCard {
  /** What the card is about, or null while it is closed. */
  place: Place | null = null;
  /** The note it shows, or 0. */
  private reading = 0;
  private readonly box = create('div', 'card');
  private readonly isTouch = window.matchMedia('(hover: none)');
  private size: Size = { width: 0, height: 0 };
  /** What had the focus when the card opened, to give it back. */
  private opener: Element | null = null;

  constructor(
    root: HTMLElement,
    private readonly closed: () => void,
  ) {
    this.box.hidden = true;
    this.box.setAttribute('role', 'dialog');
    root.append(this.box);
  }

  write(place: Place & { element: string }): void {
    const field = create('textarea');
    field.placeholder = 'What should change here?';
    field.setAttribute('aria-label', 'Note for your agent');
    field.maxLength = 2000;
    field.rows = 3;
    // Pointing somewhere else takes along what is being written.
    const draft = this.place === null ? null : this.box.querySelector('textarea');
    field.value = draft?.value ?? '';
    const send = button('Send', 'main');
    const trouble = create('p', 'trouble');
    trouble.setAttribute('role', 'alert');
    const submit = async (): Promise<void> => {
      if (field.value.trim() === '' || send.disabled) return;
      send.disabled = true;
      try {
        await leaveNote({ kind: 'comment', ...place, text: field.value });
        this.close();
      } catch (error) {
        if (!(error instanceof NoteError)) throw error;
        // What was written stays, to send it again.
        trouble.textContent = `${error.message}.`;
        send.disabled = false;
        this.measure();
      }
    };
    send.addEventListener('click', () => void submit());
    field.addEventListener('keydown', (event) => {
      if (event.key !== 'Enter' || event.shiftKey || event.isComposing) return;
      event.preventDefault();
      void submit();
    });
    this.open(place, `New note on ${place.element || place.frame}`, [
      create('h3', '', place.element || place.frame),
      field,
      trouble,
      actions(send, this.closing('Cancel')),
    ]);
    field.focus({ preventScroll: true });
  }

  /** Shows again a note that changed while it is being read. */
  follow(notes: readonly Note[]): void {
    const note = notes.find(({ id }) => id === this.reading);
    if (note !== undefined) this.read(note);
    else if (this.reading !== 0) this.close();
  }

  read(note: Note): void {
    const hadFocus = this.reading !== note.id || this.box.contains(document.activeElement);
    const remove = button('Remove');
    const trouble = create('p', 'trouble');
    trouble.setAttribute('role', 'alert');
    const forget = async (): Promise<void> => {
      try {
        await removeNote(note.id);
        this.close();
      } catch (error) {
        if (!(error instanceof NoteError)) throw error;
        trouble.textContent = `${error.message}.`;
        this.measure();
      }
    };
    remove.addEventListener('click', () => void forget());
    const close = this.closing('Close');
    this.open(note, `Note ${String(note.id)}`, [
      create('h3', '', note.element ?? note.frame),
      create('p', 'said', note.text),
      create('p', note.done ? 'progress done' : 'progress', progress(note)),
      trouble,
      actions(close, remove),
    ]);
    this.reading = note.id;
    if (hadFocus) close.focus({ preventScroll: true });
  }

  close(): void {
    if (this.place === null) return;
    this.place = null;
    this.reading = 0;
    this.box.hidden = true;
    this.closed();
    // Back to the pin it was opened from, when it is still there.
    if (this.opener instanceof HTMLElement && this.opener.isConnected)
      this.opener.focus({ preventScroll: true });
  }

  paint(at: Point | null, room: Size): void {
    if (this.place === null) return;
    this.box.classList.toggle('away', at === null);
    if (at === null) return;
    const limit = this.isTouch.matches
      ? room.height * WRITING_ROOM + this.size.height
      : room.height;
    moveTo(
      this.box,
      beside(at, this.size, { width: room.width, height: Math.min(limit, room.height) }),
    );
  }

  private open(place: Place, name: string, content: HTMLElement[]): void {
    if (!this.box.contains(document.activeElement)) this.opener = document.activeElement;
    this.place = place;
    this.reading = 0;
    this.box.setAttribute('aria-label', name);
    this.box.replaceChildren(...content);
    this.box.hidden = false;
    this.measure();
  }

  private measure(): void {
    this.size = { width: this.box.offsetWidth, height: this.box.offsetHeight };
  }

  /** A button that closes the card. */
  private closing(text: string): HTMLButtonElement {
    const made = button(text);
    made.addEventListener('click', () => {
      this.close();
    });
    return made;
  }
}

function actions(...buttons: HTMLButtonElement[]): HTMLElement {
  const row = create('div', 'actions');
  row.append(...buttons);
  return row;
}

function button(text: string, className = ''): HTMLButtonElement {
  const made = create('button', className, text);
  made.type = 'button';
  return made;
}
