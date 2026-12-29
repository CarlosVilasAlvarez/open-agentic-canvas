import type { Action } from '../expression/actions.ts';
import type { Environment } from '../expression/expression.ts';
import { format, toNumber, truthy } from '../expression/values.ts';
import type { Value } from '../expression/values.ts';
import { TRANSITIONS } from '../shared/messages.ts';
import type { FlowStep, Transition } from '../shared/messages.ts';
import type { Clock } from '../shared/clock.ts';
import { requireElement } from './find.ts';
import { Motion } from './motion.ts';
import { Page } from './patch.ts';
import { renderAll } from './render.ts';
import type { Handlers } from './render.ts';
import { readPath, State } from './state.ts';
import type { Values } from './state.ts';
import { perform, scrollTo, WATCHING } from './steps.ts';
import type { Pace } from './steps.ts';
import { readTemplates } from './template.ts';
import type { Template } from './template.ts';

/** What the server writes into the document for the runtime. */
export interface Boot {
  readonly board: string;
  readonly state: Values;
  readonly set: Values;
  readonly app: Values;
}

/** Where the board tells what happens outside of it. */
export interface Outside {
  go(board: string, transition: Transition): void;
  back(): void;
  app(values: Values): void;
  point(x: number, y: number, kind: string): void;
  error(message: string): void;
}

const LINK = 'board:';

const isTransition = (name: string): name is Transition =>
  TRANSITIONS.some((known) => known === name);

/** A running board: its state, its page and what it does on events. */
export class Board {
  readonly motion: Motion;
  #boot: Boot;
  readonly #clock: Clock;
  readonly #outside: Outside;
  readonly #state: State;
  readonly #page: Page;
  readonly #listeners = new Set<() => void>();
  #templates: readonly Template[];

  constructor(boot: Boot, clock: Clock, outside: Outside) {
    this.#boot = boot;
    this.#clock = clock;
    this.#outside = outside;
    this.motion = new Motion(clock);
    this.#state = new State(boot.state, boot.set, boot.app);
    this.#templates = readTemplates(document.body);
    document.body.replaceChildren();
    this.#page = new Page(document.body, (event, handlers) => {
      this.#onEvent(event, handlers);
    });
    // A form of the design may act on submit, but it never loads another page.
    document.addEventListener('submit', (event) => {
      event.preventDefault();
    });
    document.addEventListener('click', (event) => {
      this.#onLink(event);
    });
  }

  get name(): string {
    return this.#boot.board;
  }

  show(): void {
    this.#page.show(renderAll(this.#templates, this.#state.read));
  }

  /** Shows a new version of the design and keeps the state it still declares. */
  update(templates: readonly Template[], boot: Boot): void {
    this.#templates = templates;
    this.#state.declare(boot.state);
    this.#state.follow(this.#boot, boot);
    this.#boot = boot;
    this.changed();
  }

  read(name: string): Value {
    return this.#state.read(name);
  }

  set(values: Values): void {
    this.#state.assign(values);
    this.changed();
  }

  setApp(values: Values): void {
    this.#state.assignApp(values);
    this.changed();
  }

  onChange(listener: () => void): void {
    this.#listeners.add(listener);
  }

  /** Redraws after the state changed. */
  changed(): void {
    this.show();
    for (const listener of this.#listeners) {
      listener();
    }
  }

  go(board: string, transition = ''): void {
    const usual = innerWidth < 700 ? 'push' : 'fade';
    this.#outside.go(board, isTransition(transition) ? transition : usual);
  }

  back(): void {
    this.#outside.back();
  }

  perform(step: FlowStep, pace: Pace): Promise<void> {
    return perform(
      step,
      {
        board: this.name,
        clock: this.#clock,
        point: (x, y, kind) => {
          this.#outside.point(x, y, kind);
        },
        set: (values) => {
          this.set(values);
        },
        settled: () => this.motion.settled(1500),
      },
      pace,
    );
  }

  #onEvent(event: Event, { events, model, environment }: Handlers): void {
    if (model !== null && event.type === 'input' && event.target === event.currentTarget) {
      this.#state.write(model, fieldValue(event.currentTarget), environment);
      this.#afterWrite(model.root);
    }
    const actions = events.get(event.type);
    if (actions !== undefined) {
      this.#run(actions, environment).catch((error: unknown) => {
        this.#outside.error(error instanceof Error ? error.message : String(error));
      });
    }
  }

  async #run(actions: readonly Action[], environment: Environment): Promise<void> {
    for (const action of actions) {
      if (action.do === 'stop') {
        if (action.args.some((condition) => truthy(condition(environment)))) {
          return;
        }
      } else if (action.path === null) {
        await this.#act(action, environment);
      } else {
        this.#change(action, environment);
        this.#afterWrite(action.path.root);
      }
    }
  }

  /** Does an action that changes the state. */
  #change({ do: name, path, args }: Action, environment: Environment): void {
    if (path === null) {
      return;
    }
    const [value = null, index = null] = args.map((argument) => argument(environment));
    const current = readPath(path, environment);
    const list = Array.isArray(current) ? current : [];
    if (name === 'set') {
      this.#state.write(path, value, environment);
    } else if (name === 'toggle') {
      this.#state.write(path, !truthy(current), environment);
    } else if (name === 'push') {
      this.#state.write(path, [...list, structuredClone(value)], environment);
    } else {
      const at = toNumber(index ?? value);
      this.#state.write(
        path,
        list.filter((_, position) => position !== at),
        environment,
      );
    }
  }

  #afterWrite(root: string): void {
    this.changed();
    if (root === 'app') {
      this.#outside.app(this.#state.app);
    }
  }

  /** Does an action that moves the board or leaves it. */
  async #act({ do: name, args }: Action, environment: Environment): Promise<void> {
    const [target = '', detail = ''] = args.map((argument) => format(argument(environment)));
    if (name === 'go') {
      this.go(target, detail);
    } else if (name === 'back') {
      this.back();
    } else if (name === 'wait') {
      await this.#clock.wait(Number(target));
    } else {
      const element = requireElement(target, this.name);
      if (name === 'scroll') {
        await scrollTo(element, this.#clock, WATCHING.scroll);
      } else if (name === 'replay') {
        this.motion.replay(element);
      } else if (element instanceof HTMLElement) {
        element.focus();
      }
    }
  }

  /** A board has nowhere to navigate to: links move the prototype, or do nothing. */
  #onLink(event: MouseEvent): void {
    const link = event.target instanceof Element ? event.target.closest('a[href]') : null;
    const href = link?.getAttribute('href') ?? '#';
    if (link === null) {
      return;
    }
    if (href.startsWith('#') && href !== '#') {
      toAnchor(event, href);
      return;
    }
    const isHandled = event.defaultPrevented;
    event.preventDefault();
    if (href.startsWith(LINK) && !isHandled) {
      this.go(href.slice(LINK.length), link.getAttribute('data-transition') ?? '');
    }
  }
}

/**
 * In a shared file the board is written into its frame, where the browser resolves `#part` against
 * the file around it and would load that one inside the board.
 */
function toAnchor(event: MouseEvent, anchor: string): void {
  if (location.href.startsWith('about:srcdoc') && !event.defaultPrevented) {
    event.preventDefault();
    location.hash = anchor;
  }
}

function fieldValue(field: EventTarget | null): Value {
  if (field instanceof HTMLInputElement) {
    if (field.type === 'checkbox') {
      return field.checked;
    }
    return field.type === 'number' || field.type === 'range'
      ? field.valueAsNumber || 0
      : field.value;
  }
  const hasValue = field instanceof HTMLTextAreaElement || field instanceof HTMLSelectElement;
  return hasValue ? field.value : null;
}
