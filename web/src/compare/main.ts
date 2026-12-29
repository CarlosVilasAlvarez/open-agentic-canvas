// The pages /compare/{section} and /history/{frame}: designs beside each other, or one at a time in
// the same place, where a change jumps out. The person picks one and the agent is told.

import { byId, create } from '../shared/dom.ts';
import { fetchNotes, leaveNote, type Note, NoteError } from '../shared/notes.ts';
import { type Design, fetchSubject, NothingError, type Subject } from './data.ts';
import { scaleFor, step } from './layout.ts';
import { Screen } from './screen.ts';

/** On a narrower window two designs beside each other are too small to see. */
const ROOM_FOR_TWO = 720;

/** What stays when the page starts again because the agent changed something. */
interface Kept {
  picked: number;
  isSide: boolean;
}

class Comparison {
  private readonly stage = byId('stage', HTMLElement);
  private readonly shown = byId('shown', HTMLDivElement);
  private readonly strip = byId('strip', HTMLOListElement);
  private readonly ask = byId('ask', HTMLButtonElement);
  private readonly told = byId('told', HTMLParagraphElement);
  private readonly sideButton = byId('side', HTMLButtonElement);
  private readonly oneButton = byId('one', HTMLButtonElement);
  /** Those that have been shown stay, so that going back to one is instant. */
  private readonly screens = new Map<number, Screen>();
  private readonly entries: HTMLButtonElement[];
  private notes: readonly Note[] = [];
  private isSide = window.innerWidth >= ROOM_FOR_TWO;
  private picked: number;

  constructor(private readonly subject: Subject) {
    const kept = window.history.state as Kept | null;
    this.picked = Math.min(kept?.picked ?? subject.picked, subject.designs.length - 1);
    this.isSide = kept?.isSide ?? this.isSide;
    document.title = subject.title;
    byId('title', HTMLHeadingElement).textContent = subject.title;
    byId('canvas', HTMLAnchorElement).href = subject.back;
    byId('modes', HTMLDivElement).hidden = subject.designs.length < 2;
    this.entries = subject.designs.map((design, index) => this.entry(design, index));
    this.strip.hidden = subject.designs.length < 2;
    this.strip.replaceChildren(
      ...this.entries.map((entry) => {
        const item = create('li');
        item.append(entry);
        return item;
      }),
    );
    this.listen();
    this.render();
    void this.refetchNotes();
  }

  private listen(): void {
    this.sideButton.addEventListener('click', () => {
      this.arrange(true);
    });
    this.oneButton.addEventListener('click', () => {
      this.arrange(false);
    });
    this.ask.addEventListener('click', () => void this.tell());
    new ResizeObserver(() => {
      this.draw();
    }).observe(this.stage);
    window.addEventListener('keydown', (event) => {
      if (event.ctrlKey || event.metaKey || event.altKey) return;
      this.press(event.key);
    });
    const events = new EventSource('/view/events');
    events.addEventListener('notes', () => void this.refetchNotes());
    for (const kind of ['frames', 'canvas'] as const) {
      events.addEventListener(kind, () => void this.followChanges());
    }
  }

  /** Starts again when the designs are others, with the same one picked. */
  private async followChanges(): Promise<void> {
    const pictures = ({ designs }: Subject): string => designs.map(({ thumb }) => thumb).join(' ');
    try {
      const now = await fetchSubject(window.location.pathname);
      if (pictures(now) === pictures(this.subject)) return;
    } catch (error) {
      if (!(error instanceof NothingError)) throw error;
    }
    const kept: Kept = { picked: this.picked, isSide: this.isSide };
    window.history.replaceState(kept, '');
    window.location.reload();
  }

  private press(key: string): void {
    const { length } = this.subject.designs;
    const number = Number(key);
    if (key === 'ArrowRight') this.pick(step(this.picked, 1, length));
    else if (key === 'ArrowLeft') this.pick(step(this.picked, -1, length));
    else if (key === 's' || key === 'S') this.arrange(!this.isSide);
    else if (key === 'Escape') window.location.href = this.subject.back;
    else if (number >= 1 && number <= length) this.pick(number - 1);
  }

  private arrange(isSide: boolean): void {
    this.isSide = isSide;
    this.render();
  }

  private pick(index: number): void {
    this.picked = index;
    this.render();
    this.entries[index]?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }

  /** The designs on the stage, in the order they are shown. */
  private visible(): number[] {
    const { designs, fixed } = this.subject;
    if (!this.isSide) return [this.picked];
    if (fixed === null) return designs.map((_, index) => index);
    return this.picked === fixed ? [fixed] : [this.picked, fixed];
  }

  private render(): void {
    const visible = this.visible();
    visible.forEach((index, order) => {
      this.screenOf(index)?.box.style.setProperty('order', String(order));
    });
    for (const [index, { box }] of this.screens) {
      box.classList.toggle('away', !visible.includes(index));
      box.classList.toggle('picked', this.subject.fixed === null && index === this.picked);
    }
    this.entries.forEach((entry, index) => {
      entry.setAttribute('aria-current', String(index === this.picked));
    });
    this.sideButton.setAttribute('aria-pressed', String(this.isSide));
    this.oneButton.setAttribute('aria-pressed', String(!this.isSide));
    this.showAsk();
    this.draw();
  }

  private showAsk(): void {
    const { designs, ask, asked } = this.subject;
    const design = designs[this.picked];
    const chosen = this.subject.chosen(this.notes);
    byId('act', HTMLDivElement).hidden = design === undefined || designs.length < 2;
    this.ask.hidden = design?.note === null;
    this.ask.disabled = chosen === this.picked;
    this.ask.textContent = this.ask.disabled ? asked : ask;
    this.told.textContent = this.ask.disabled
      ? 'Your agent is told. If it is not working now, tell it to read your notes.'
      : [design?.name, design?.detail].filter(Boolean).join(': ');
  }

  private screenOf(index: number): Screen | undefined {
    const known = this.screens.get(index);
    const design = this.subject.designs[index];
    if (known !== undefined || design === undefined) return known;
    const screen = new Screen(design, () => {
      this.draw();
    });
    this.screens.set(index, screen);
    this.shown.append(screen.box);
    return screen;
  }

  private draw(): void {
    const screens = this.visible().flatMap((index) => this.screenOf(index) ?? []);
    const room = { width: this.stage.clientWidth, height: this.stage.clientHeight - CAPTION };
    const scale = scaleFor(
      screens.map(({ size }) => size),
      room,
    );
    for (const screen of screens) screen.draw(scale);
  }

  private entry(design: Design, index: number): HTMLButtonElement {
    const entry = create('button');
    entry.type = 'button';
    const picture = create('img');
    picture.alt = '';
    picture.loading = 'lazy';
    picture.src = design.thumb;
    entry.append(picture, create('strong', '', design.name), create('span', '', design.detail));
    if (design.detail !== '') entry.title = design.detail;
    entry.addEventListener('click', () => {
      this.pick(index);
    });
    return entry;
  }

  private async tell(): Promise<void> {
    const note = this.subject.designs[this.picked]?.note;
    if (note === undefined || note === null) return;
    this.ask.disabled = true;
    try {
      await leaveNote(note);
      await this.refetchNotes();
    } catch (error) {
      if (!(error instanceof NoteError)) throw error;
      this.told.textContent = `${error.message}.`;
      this.ask.disabled = false;
    }
  }

  private async refetchNotes(): Promise<void> {
    try {
      this.notes = await fetchNotes();
      this.showAsk();
    } catch (error) {
      // A server without notes can still compare.
      if (!(error instanceof NoteError)) throw error;
    }
  }
}

/** The height of the name over a design. */
const CAPTION = 28;

async function start(): Promise<void> {
  try {
    new Comparison(await fetchSubject(window.location.pathname));
  } catch (error) {
    if (!(error instanceof NothingError)) throw error;
    const message = byId('message', HTMLParagraphElement);
    message.textContent = error.message;
    message.hidden = false;
  }
}

void start();
