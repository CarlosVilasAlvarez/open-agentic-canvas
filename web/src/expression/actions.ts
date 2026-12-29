import { readArguments, readExpression } from './expression.ts';
import type { Environment, Expression } from './expression.ts';
import { Scanner } from './scanner.ts';
import type { Value } from './values.ts';

/** A place in the state: `items[0].name` is a root and the steps that follow it. */
export interface Path {
  readonly source: string;
  readonly root: string;
  readonly steps: readonly Expression[];
}

export type ActionName =
  | 'set'
  | 'toggle'
  | 'push'
  | 'remove'
  | 'go'
  | 'back'
  | 'wait'
  | 'scroll'
  | 'focus'
  | 'replay'
  | 'stop';

export interface Action {
  readonly do: ActionName;
  /** What `set`, `toggle`, `push` and `remove` change. */
  readonly path: Path | null;
  /** The arguments, or the new value of `set`. */
  readonly args: readonly Expression[];
}

interface Shape {
  readonly min: number;
  readonly max: number;
  readonly changes: boolean;
}

const CALLS: Readonly<Record<Exclude<ActionName, 'set'>, Shape>> = {
  toggle: { min: 1, max: 1, changes: true },
  push: { min: 2, max: 2, changes: true },
  remove: { min: 2, max: 2, changes: true },
  go: { min: 1, max: 2, changes: false },
  back: { min: 0, max: 0, changes: false },
  wait: { min: 1, max: 1, changes: false },
  scroll: { min: 1, max: 1, changes: false },
  focus: { min: 1, max: 1, changes: false },
  replay: { min: 1, max: 1, changes: false },
  stop: { min: 1, max: 1, changes: false },
};

const isCall = (name: string): name is keyof typeof CALLS => Object.hasOwn(CALLS, name);

/** Parses `qty = qty + 1; go('receipt')`. */
export function parseActions(source: string): Action[] {
  const scanner = new Scanner(source);
  const actions: Action[] = [];
  while (!scanner.isAtEnd()) {
    actions.push(readAction(scanner));
    if (!scanner.isAtEnd()) {
      scanner.expect(';');
    }
  }
  return actions;
}

function readAction(scanner: Scanner): Action {
  const from = scanner.token.at;
  const name = scanner.name();
  if (scanner.accept('(') !== null) {
    return isCall(name)
      ? readCall(scanner, name)
      : scanner.fail(`one of the actions ${Object.keys(CALLS).join(', ')}`);
  }
  const path = readSteps(scanner, name, from);
  scanner.expect('=');
  return { do: 'set', path, args: [readExpression(scanner)] };
}

function readCall(scanner: Scanner, name: keyof typeof CALLS): Action {
  const { min, max, changes } = CALLS[name];
  const from = scanner.token.at;
  const path = changes ? readSteps(scanner, scanner.name(), from) : null;
  if (path !== null && max > 1) {
    scanner.expect(',');
  }
  const args = readArguments(scanner);
  const count = args.length + (path === null ? 0 : 1);
  if (count < min || count > max) {
    return scanner.fail(`${String(min)} arguments for ${name}()`);
  }
  return { do: name, path, args };
}

function readSteps(scanner: Scanner, root: string, from: number): Path {
  const steps: Expression[] = [];
  for (;;) {
    if (scanner.accept('.') !== null) {
      const name = scanner.name();
      steps.push(() => name);
    } else if (scanner.accept('[') !== null) {
      steps.push(readExpression(scanner));
      scanner.expect(']');
    } else {
      return { source: scanner.source.slice(from, scanner.token.at).trim(), root, steps };
    }
  }
}

/** The names and indexes a path goes through after its root. */
export const resolveSteps = (path: Path, environment: Environment): Value[] =>
  path.steps.map((step) => step(environment));
