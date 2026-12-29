// The floating top bar: title, page tabs, the flows to play and the zoom level.

import type { Canvas } from './data.ts';
import { byId, create } from '../shared/dom.ts';

export interface BarEvents {
  openPage(id: string): void;
  fitAll(): void;
  actualSize(): void;
}

/** More pages than this are listed in a menu, as they would not fit side by side. */
const MOST_TABS = 6;

interface Entry {
  readonly id: string;
  readonly title: string;
}

/** A list that opens below its name. */
class Menu {
  private readonly root: HTMLDetailsElement;
  readonly name: HTMLElement;
  private readonly list = create('ul');

  constructor(id: string) {
    this.root = byId(id, HTMLDetailsElement);
    this.name = create('summary', '', this.root.title);
    this.root.replaceChildren(this.name, this.list);
    window.addEventListener('pointerdown', (event) => {
      if (event.target instanceof Node && !this.root.contains(event.target)) this.close();
    });
  }

  show(entries: readonly HTMLElement[]): void {
    this.root.hidden = entries.length === 0;
    this.list.replaceChildren(
      ...entries.map((entry) => {
        const item = create('li');
        item.append(entry);
        return item;
      }),
    );
  }

  close(): void {
    this.root.open = false;
  }
}

export class Bar {
  private readonly title = byId('title', HTMLHeadingElement);
  private readonly tabs = byId('tabs', HTMLElement);
  private readonly pages = new Menu('pages');
  private readonly flows = new Menu('flows');
  private readonly notes = new Menu('notes');
  private readonly zoom = byId('zoom', HTMLButtonElement);
  /** What the lists show, to leave them alone, with the focus of the person, while it is the same. */
  private listed = '';
  private buttons = new Map<string, HTMLButtonElement>();

  constructor(private readonly events: BarEvents) {
    this.zoom.addEventListener('click', () => {
      events.actualSize();
    });
    byId('fit', HTMLButtonElement).addEventListener('click', () => {
      events.fitAll();
    });
  }

  render(canvas: Canvas, pageId: string): void {
    document.title = canvas.title;
    this.title.textContent = canvas.title;
    this.list(
      canvas.pages.map(({ id, title }) => ({ id, title: title || id })),
      canvas.flows.map(({ id, title }) => ({ id, title: title || id })),
    );
    for (const [id, tab] of this.buttons) {
      if (id === pageId) tab.setAttribute('aria-current', 'page');
      else tab.removeAttribute('aria-current');
    }
    this.pages.name.textContent = this.buttons.get(pageId)?.textContent ?? '';
  }

  private list(pages: readonly Entry[], flows: readonly Entry[]): void {
    const listed = JSON.stringify([pages, flows]);
    if (listed === this.listed) return;
    this.listed = listed;
    this.buttons = new Map(pages.map((page) => [page.id, this.tab(page)]));
    const tabs = [...this.buttons.values()];
    const isMenu = tabs.length > MOST_TABS;
    this.tabs.hidden = isMenu || tabs.length < 2;
    this.tabs.replaceChildren(...(isMenu ? [] : tabs));
    this.pages.show(isMenu ? tabs : []);
    this.flows.show(flows.map(flowLink));
  }

  showNotes(open: number, entries: readonly HTMLElement[]): void {
    this.notes.name.textContent = open === 0 ? 'Notes' : `Notes ${String(open)}`;
    for (const entry of entries) {
      entry.addEventListener('click', () => {
        this.notes.close();
      });
    }
    this.notes.show(entries);
  }

  showZoom(zoom: number): void {
    const text = `${String(Math.round(zoom * 100))}%`;
    if (this.zoom.textContent !== text) this.zoom.textContent = text;
  }

  closeMenu(): void {
    this.pages.close();
    this.flows.close();
    this.notes.close();
  }

  private tab({ id, title }: Entry): HTMLButtonElement {
    const button = create('button', '', title);
    button.type = 'button';
    button.addEventListener('click', () => {
      this.events.openPage(id);
    });
    return button;
  }
}

function flowLink({ id, title }: Entry): HTMLAnchorElement {
  const link = create('a', '', title);
  link.href = `/play/${encodeURIComponent(id)}`;
  return link;
}
