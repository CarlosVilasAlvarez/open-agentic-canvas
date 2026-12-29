import type { Environment, Expression } from '../expression/expression.ts';
import { format, member } from '../expression/values.ts';
import type { Value } from '../expression/values.ts';

export interface Repeat {
  readonly item: string;
  readonly index: string | null;
  readonly list: Expression;
}

export class Scope {
  readonly environment: Environment;
  readonly #position: string;
  readonly #identity: string;

  constructor(environment: Environment, position = '', identity = '') {
    this.environment = environment;
    this.#position = position;
    this.#identity = identity;
  }

  place(address: string): string {
    return address + this.#position;
  }

  identify(key: string): string {
    return key + this.#identity;
  }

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
      const id = taken.has(own) ? `${own}#${String(at)}` : own;
      taken.add(id);
      return new Scope(environment, `${this.#position}:${String(at)}`, `${this.#identity}:${id}`);
    });
  }
}
