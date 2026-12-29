import type { Environment, Expression } from '../expression/expression.ts';
import { format, member } from '../expression/values.ts';
import type { Value } from '../expression/values.ts';

/** `data-each="item, index in list"`. */
export interface Repeat {
  readonly item: string;
  readonly index: string | null;
  readonly list: Expression;
}

/** The names an element sees and where it is in the repeats around it. */
export class Scope {
  readonly environment: Environment;
  readonly #position: string;
  readonly #identity: string;

  constructor(environment: Environment, position = '', identity = '') {
    this.environment = environment;
    this.#position = position;
    this.#identity = identity;
  }

  /** The address of this occurrence of an element: `cart/row:0`. */
  place(address: string): string {
    return address + this.#position;
  }

  /** Tells occurrences apart by the id of their list entry, when it has one. */
  identify(key: string): string {
    return key + this.#identity;
  }

  /** One scope per entry of the list. */
  repeat({ item, index, list }: Repeat): Scope[] {
    const entries = list(this.environment);
    if (!Array.isArray(entries)) {
      return [];
    }
    const taken = new Set<string>();
    return entries.map((entry, at) => {
      const names = new Map<string | null, Value>([
        [index, at],
        [item, entry],
      ]);
      const environment: Environment = (name) =>
        names.has(name) ? (names.get(name) ?? null) : this.environment(name);
      const own = format(member(entry, 'id')) || String(at);
      // Two entries with the same id are still two.
      const id = taken.has(own) ? `${own}#${String(at)}` : own;
      taken.add(id);
      return new Scope(environment, `${this.#position}:${String(at)}`, `${this.#identity}:${id}`);
    });
  }
}
