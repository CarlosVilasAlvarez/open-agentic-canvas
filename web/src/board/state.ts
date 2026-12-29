import type { Path } from '../expression/actions.ts';
import { resolveSteps } from '../expression/actions.ts';
import { parseExpression } from '../expression/expression.ts';
import type { Environment, Expression } from '../expression/expression.ts';
import { format, member, toNumber } from '../expression/values.ts';
import type { Value } from '../expression/values.ts';

export type Values = Record<string, Value>;

interface Declaration {
  /** What the design file says, to notice when it changes. */
  readonly written: string;
  readonly initial: Value;
  readonly computed: Expression | null;
}

const copy = (value: Value): Value => structuredClone(value);

function declare(written: Value): Declaration {
  const source = JSON.stringify(written);
  if (written !== null && typeof written === 'object' && !Array.isArray(written)) {
    const { is, default: initial } = written;
    if (typeof is === 'string') {
      return { written: source, initial: null, computed: parseExpression(is) };
    }
    if (initial !== undefined) {
      return { written: source, initial, computed: null };
    }
  }
  return { written: source, initial: written, computed: null };
}

const changes = (before: Values, after: Values): Values =>
  Object.fromEntries(
    Object.entries(after).filter(
      ([name, value]) => JSON.stringify(before[name]) !== JSON.stringify(value),
    ),
  );

/** The state of a board, and of the prototype under the name `app`. */
export class State {
  #declarations = new Map<string, Declaration>();
  readonly #values = new Map<string, Value>();
  readonly #app: Values = {};
  readonly #computing = new Set<string>();

  constructor(declared: Values, set: Values, app: Values) {
    for (const [name, value] of Object.entries(app)) {
      this.#app[name] = copy(declare(value).initial);
    }
    this.declare(declared);
    this.assign(set);
  }

  /** Takes new declarations. A value whose declaration did not change stays as it is. */
  declare(declared: Values): void {
    const next = new Map(Object.entries(declared).map(([name, value]) => [name, declare(value)]));
    for (const [name, declaration] of next) {
      if (this.#declarations.get(name)?.written !== declaration.written) {
        this.#values.set(name, copy(declaration.initial));
      }
    }
    for (const name of [...this.#values.keys()].filter((known) => !next.has(known))) {
      this.#values.delete(name);
    }
    this.#declarations = next;
  }

  /** Sets values by name; `app.cart` names a shared one. */
  assign(values: Values): void {
    for (const [name, value] of Object.entries(values)) {
      if (name.startsWith('app.')) {
        this.#app[name.slice(4)] = copy(value);
      } else {
        this.#values.set(name, copy(value));
      }
    }
  }

  /** Takes what the files now say where they changed, and leaves the rest as the person has it. */
  follow(before: { set: Values; app: Values }, after: { set: Values; app: Values }): void {
    this.assign(changes(before.set, after.set));
    for (const [name, value] of Object.entries(changes(before.app, after.app))) {
      this.#app[name] = copy(declare(value).initial);
    }
    for (const name of Object.keys(before.set).filter((known) => !(known in after.set))) {
      if (this.#declarations.has(name)) {
        this.#values.set(name, copy(this.#declarations.get(name)?.initial ?? null));
      }
    }
  }

  assignApp(values: Values): void {
    Object.assign(this.#app, copy(values));
  }

  get app(): Values {
    return this.#app;
  }

  readonly read: Environment = (name) => {
    if (name === 'app') {
      return this.#app;
    }
    const computed = this.#declarations.get(name)?.computed;
    if (!computed) {
      return this.#values.get(name) ?? null;
    }
    // A computed value that depends on itself has no value.
    if (this.#computing.has(name)) {
      return null;
    }
    this.#computing.add(name);
    try {
      return computed(this.read);
    } finally {
      this.#computing.delete(name);
    }
  };

  /** Changes the place `path` points to. `environment` also knows the names of a repeat. */
  write(path: Path, value: Value, environment: Environment): void {
    const steps = resolveSteps(path, environment);
    const last = steps.pop();
    if (last === undefined) {
      this.#values.set(path.root, value);
      return;
    }
    let holder = environment(path.root);
    if (holder === null) {
      holder = {};
      this.#values.set(path.root, holder);
    }
    for (const each of steps) {
      // A field sends a position as text, which a list only takes as a number.
      const step = Array.isArray(holder) ? toNumber(each) : each;
      let next = member(holder, step);
      if (next === null || typeof next !== 'object') {
        next = {};
        place(holder, step, next);
      }
      holder = next;
    }
    place(holder, last, value);
  }
}

function place(holder: Value, name: Value, value: Value): void {
  if (Array.isArray(holder)) {
    holder[toNumber(name)] = value;
  } else if (holder !== null && typeof holder === 'object') {
    holder[format(name)] = value;
  }
}

/** Reads the place `path` points to. */
export const readPath = (path: Path, environment: Environment): Value =>
  resolveSteps(path, environment).reduce(member, environment(path.root));
