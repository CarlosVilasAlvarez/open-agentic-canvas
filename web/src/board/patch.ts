import type { Handlers, View } from './render.ts';

/** Runs what the design says for an event. */
export type Dispatch = (event: Event, handlers: Handlers) => void;

interface Mounted {
  readonly view: View;
  readonly node: Element | Text;
  readonly children: Mounted[];
}

/**
 * Keeps the page equal to the views. Only the difference with the previous views touches the page,
 * so running animations, focus, scroll and what a script of the design added stay as they are.
 */
export class Page {
  readonly #root: Element;
  readonly #dispatch: Dispatch;
  readonly #handlers = new WeakMap<EventTarget, Handlers>();
  readonly #listening = new WeakMap<EventTarget, Set<string>>();
  #mounted: Mounted[] = [];
  /** What to show next. Drawing can call back here: taking away a focused field makes it blur. */
  #next: readonly View[] | null = null;
  #isShowing = false;
  /** New elements that have not been told yet that they are here. */
  #arrived: Mounted[] = [];

  constructor(root: Element, dispatch: Dispatch) {
    this.#root = root;
    this.#dispatch = dispatch;
  }

  show(views: readonly View[]): void {
    this.#next = views;
    if (this.#isShowing) {
      return;
    }
    this.#isShowing = true;
    try {
      while (this.#next !== null) {
        const next: readonly View[] = this.#next;
        this.#next = null;
        this.#mounted = this.#patchChildren(this.#root, this.#mounted, next);
      }
    } finally {
      this.#isShowing = false;
    }
    // Only now, because what they do on load may change the state and draw again.
    this.#announce(this.#arrived.splice(0));
  }

  #mount(view: View): Mounted {
    if (view.kind === 'text') {
      return { view, node: document.createTextNode(view.text), children: [] };
    }
    const element = document.createElementNS(view.template.namespace, view.template.tag);
    const children = view.children.map((child) => this.#mount(child));
    element.append(...children.map(({ node }) => node));
    for (const [name, value] of view.attributes) {
      setAttribute(element, name, value);
    }
    this.#listen(element, view.handlers);
    return { view, node: element, children };
  }

  #patch(mounted: Mounted, view: View): Mounted {
    const { node, view: before } = mounted;
    if (view.kind === 'text' || before.kind === 'text' || node instanceof Text) {
      if (node instanceof Text && view.kind === 'text' && node.data !== view.text) {
        node.data = view.text;
      }
      return { ...mounted, view };
    }
    patchAttributes(node, before.attributes, view.attributes);
    this.#listen(node, view.handlers);
    const children = this.#patchChildren(node, mounted.children, view.children);
    if (node instanceof HTMLSelectElement && view.handlers.model !== null) {
      // The option for the value may have just arrived.
      syncField(node, 'value', view.attributes.get('value') ?? null);
    }
    return { view, node, children };
  }

  #patchChildren(parent: Element, before: readonly Mounted[], views: readonly View[]): Mounted[] {
    const known = new Map(
      before.map((mounted, index) => [identity(mounted.view), { mounted, index }]),
    );
    let furthest = -1;
    let previous: ChildNode | null = null;
    const after = views.map((view) => {
      const match = known.get(identity(view));
      known.delete(identity(view));
      const next = match === undefined ? this.#mount(view) : this.#patch(match.mounted, view);
      if (match === undefined || match.index < furthest) {
        parent.insertBefore(
          next.node,
          previous === null ? parent.firstChild : previous.nextSibling,
        );
      }
      if (match === undefined) {
        this.#arrived.push(next);
      }
      furthest = Math.max(furthest, match?.index ?? -1);
      previous = next.node;
      return next;
    });
    for (const { mounted } of known.values()) {
      mounted.node.remove();
    }
    return after;
  }

  #listen(element: Element, handlers: Handlers): void {
    this.#handlers.set(element, handlers);
    const names = new Set(handlers.events.keys());
    if (handlers.model !== null) {
      names.add('input');
    }
    const listening = this.#listening.get(element) ?? new Set();
    for (const name of names) {
      if (!listening.has(name)) {
        listening.add(name);
        element.addEventListener(name, this.#onEvent);
      }
    }
    if (listening.size > 0) {
      this.#listening.set(element, listening);
    }
  }

  readonly #onEvent = (event: Event): void => {
    const handlers = event.currentTarget && this.#handlers.get(event.currentTarget);
    if (handlers) {
      this.#dispatch(event, handlers);
    }
  };

  /** Tells the elements that just arrived with `data-on-load`. */
  #announce(mounted: readonly Mounted[]): void {
    for (const { view, node, children } of mounted) {
      this.#announce(children);
      if (view.kind === 'element' && view.handlers.events.has('load') && node.isConnected) {
        node.dispatchEvent(new Event('load'));
      }
    }
  }
}

/** Two views with the same identity are the same element at different times. */
const identity = (view: View): string =>
  view.kind === 'text' ? view.key : `${view.template.tag} ${view.key}`;

function patchAttributes(
  element: Element,
  before: ReadonlyMap<string, string>,
  after: ReadonlyMap<string, string>,
): void {
  for (const name of before.keys()) {
    if (!after.has(name)) {
      removeAttribute(element, name);
    }
  }
  for (const [name, value] of after) {
    if (before.get(name) !== value) {
      setAttribute(element, name, value);
    }
  }
}

const NAMESPACES: Readonly<Record<string, string>> = {
  'xlink:href': 'http://www.w3.org/1999/xlink',
  'xml:space': 'http://www.w3.org/XML/1998/namespace',
};

function setAttribute(element: Element, name: string, value: string): void {
  const namespace = NAMESPACES[name];
  if (namespace === undefined) {
    element.setAttribute(name, value);
  } else {
    element.setAttributeNS(namespace, name, value);
  }
  syncField(element, name, value);
}

function removeAttribute(element: Element, name: string): void {
  element.removeAttribute(name);
  syncField(element, name, null);
}

/** A field a person has used no longer follows its attributes, so its properties are set too. */
function syncField(element: Element, name: string, value: string | null): void {
  if (name === 'checked' && element instanceof HTMLInputElement) {
    element.checked = value !== null;
  } else if (name === 'value' && isField(element) && element.value !== value) {
    element.value = value ?? '';
  }
}

const isField = (
  element: Element,
): element is HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement =>
  element instanceof HTMLInputElement ||
  element instanceof HTMLTextAreaElement ||
  element instanceof HTMLSelectElement;
