import type { Canvas } from './data.ts';
import { byId, create } from '../shared/dom.ts';
import { playUrl } from './monitor.ts';

export interface BarEvents {
  openPage(id: string): void;
  fitAll(): void;
  actualSize(): void;
}

const MOST_TABS = 6;

interface Entry {
  readonly id: string;
  readonly title: string;
}

class Menu {
  readonly #root: HTMLDetailsElement;
  readonly name: HTMLElement;
  readonly #list = create('ul');

  constructor(id: string) {
    this.#root = byId(id, HTMLDetailsElement);
    this.name = create('summary', '', this.#root.title);
    this.#root.replaceChildren(this.name, this.#list);
    window.addEventListener('pointerdown', (event) => {
      if (event.target instanceof Node && !this.#root.contains(event.target)) this.close();
    });
  }

  show(entries: readonly HTMLElement[]): void {
    this.#root.hidden = entries.length === 0;
    this.#list.replaceChildren(
      ...entries.map((entry) => {
        const item = create('li');
        item.append(entry);
        return item;
      }),
    );
  }

  close(): void {
    this.#root.open = false;
  }
}

export class Bar {
  readonly #title = byId('title', HTMLHeadingElement);
  readonly #tabs = byId('tabs', HTMLElement);
  readonly #pages = new Menu('pages');
  readonly #flows = new Menu('flows');
  readonly #notes = new Menu('notes');
  readonly #zoom = byId('zoom', HTMLButtonElement);
  /** Rebuilding the same lists would take away the focus of the person. */
  #listed = '';
  #buttons = new Map<string, HTMLButtonElement>();
  readonly #events: BarEvents;

  constructor(events: BarEvents) {
    this.#events = events;
    this.#zoom.addEventListener('click', () => {
      events.actualSize();
    });
    byId('fit', HTMLButtonElement).addEventListener('click', () => {
      events.fitAll();
    });
  }

  render(canvas: Canvas, pageId: string): void {
    document.title = canvas.title;
    this.#title.textContent = canvas.title;
    this.#list(
      canvas.pages.map(({ id, title }) => ({ id, title: title || id })),
      canvas.flows.map(({ id, title }) => ({ id, title: title || id })),
    );
    for (const [id, tab] of this.#buttons) {
      if (id === pageId) tab.setAttribute('aria-current', 'page');
      else tab.removeAttribute('aria-current');
    }
    this.#pages.name.textContent = this.#buttons.get(pageId)?.textContent ?? '';
  }

  #list(pages: readonly Entry[], flows: readonly Entry[]): void {
    const listed = JSON.stringify([pages, flows]);
    if (listed === this.#listed) return;
    this.#listed = listed;
    this.#buttons = new Map(pages.map((page) => [page.id, this.#tab(page)]));
    const tabs = [...this.#buttons.values()];
    const isMenu = tabs.length > MOST_TABS;
    this.#tabs.hidden = isMenu || tabs.length < 2;
    this.#tabs.replaceChildren(...(isMenu ? [] : tabs));
    this.#pages.show(isMenu ? tabs : []);
    this.#flows.show(flows.map(flowLink));
  }

  showNotes(open: number, entries: readonly HTMLElement[]): void {
    this.#notes.name.textContent = open === 0 ? 'Notes' : `Notes ${String(open)}`;
    for (const entry of entries) {
      entry.addEventListener('click', () => {
        this.#notes.close();
      });
    }
    this.#notes.show(entries);
  }

  showZoom(zoom: number): void {
    const text = `${String(Math.round(zoom * 100))}%`;
    if (this.#zoom.textContent !== text) this.#zoom.textContent = text;
  }

  closeMenu(): void {
    this.#pages.close();
    this.#flows.close();
    this.#notes.close();
  }

  #tab({ id, title }: Entry): HTMLButtonElement {
    const button = create('button', '', title);
    button.type = 'button';
    button.addEventListener('click', () => {
      this.#events.openPage(id);
    });
    return button;
  }
}

function flowLink({ id, title }: Entry): HTMLAnchorElement {
  const link = create('a', '', title);
  link.href = playUrl(id);
  return link;
}
