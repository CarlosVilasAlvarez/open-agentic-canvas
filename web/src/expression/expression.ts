import { FUNCTIONS } from './functions.ts';
import { Scanner } from './scanner.ts';
import { equal, format, member, tidy, toNumber, truthy } from './values.ts';
import type { Value } from './values.ts';

/** Looks a root name up. A missing name is null. */
export type Environment = (name: string) => Value;
export type Expression = (environment: Environment) => Value;

type Binary = (a: Value, b: Value) => Value;

const arithmetic =
  (compute: (a: number, b: number) => number): Binary =>
  (a, b) =>
    tidy(compute(toNumber(a), toNumber(b)));

const comparison =
  (test: (order: number) => boolean): Binary =>
  (a, b) => {
    if (typeof a === 'string' && typeof b === 'string') {
      return test(a < b ? -1 : Number(a > b));
    }
    const difference = toNumber(a) - toNumber(b);
    return !Number.isNaN(difference) && test(difference);
  };

const plus: Binary = (a, b) =>
  typeof a === 'string' || typeof b === 'string'
    ? format(a) + format(b)
    : tidy(toNumber(a) + toNumber(b));

/** The binary operators from the loosest to the tightest. */
const LEVELS: Readonly<Record<string, Binary>>[] = [
  { '==': equal, '!=': (a, b) => !equal(a, b) },
  {
    '<': comparison((order) => order < 0),
    '<=': comparison((order) => order <= 0),
    '>': comparison((order) => order > 0),
    '>=': comparison((order) => order >= 0),
  },
  { '+': plus, '-': arithmetic((a, b) => a - b) },
  {
    '*': arithmetic((a, b) => a * b),
    '/': arithmetic((a, b) => a / b),
    '%': arithmetic((a, b) => a % b),
  },
];

const CONSTANTS: Readonly<Record<string, Value>> = { true: true, false: false, null: null };

export function parseExpression(source: string): Expression {
  const scanner = new Scanner(source);
  const expression = readExpression(scanner);
  if (!scanner.isAtEnd()) {
    scanner.fail('the end');
  }
  return expression;
}

/** Reads one expression and leaves the scanner after it. */
export function readExpression(scanner: Scanner): Expression {
  const test = readOr(scanner);
  if (scanner.accept('?') === null) {
    return test;
  }
  const yes = readExpression(scanner);
  scanner.expect(':');
  const no = readExpression(scanner);
  return (environment) => (truthy(test(environment)) ? yes(environment) : no(environment));
}

function readOr(scanner: Scanner): Expression {
  let left = readAnd(scanner);
  while (scanner.accept('||') !== null) {
    const [a, b] = [left, readAnd(scanner)];
    left = (environment) => {
      const value = a(environment);
      return truthy(value) ? value : b(environment);
    };
  }
  return left;
}

function readAnd(scanner: Scanner): Expression {
  let left = readBinary(scanner, 0);
  while (scanner.accept('&&') !== null) {
    const [a, b] = [left, readBinary(scanner, 0)];
    left = (environment) => {
      const value = a(environment);
      return truthy(value) ? b(environment) : value;
    };
  }
  return left;
}

function readBinary(scanner: Scanner, level: number): Expression {
  const operators = LEVELS[level];
  if (operators === undefined) {
    return readUnary(scanner);
  }
  let left = readBinary(scanner, level + 1);
  for (;;) {
    const operator = scanner.accept(...Object.keys(operators));
    const apply = operator === null ? undefined : operators[operator];
    if (apply === undefined) {
      return left;
    }
    const [a, b] = [left, readBinary(scanner, level + 1)];
    left = (environment) => apply(a(environment), b(environment));
  }
}

function readUnary(scanner: Scanner): Expression {
  const sign = scanner.accept('!', '-');
  if (sign === null) {
    return readPath(scanner);
  }
  const operand = readUnary(scanner);
  return sign === '!'
    ? (environment) => !truthy(operand(environment))
    : (environment) => tidy(-toNumber(operand(environment)));
}

function readPath(scanner: Scanner): Expression {
  let holder = readPrimary(scanner);
  for (;;) {
    const from = holder;
    if (scanner.accept('.') !== null) {
      const name = scanner.name();
      holder = (environment) => member(from(environment), name);
    } else if (scanner.accept('[') !== null) {
      const index = readExpression(scanner);
      scanner.expect(']');
      holder = (environment) => member(from(environment), index(environment));
    } else {
      return holder;
    }
  }
}

function readPrimary(scanner: Scanner): Expression {
  if (scanner.accept('(') !== null) {
    const inner = readExpression(scanner);
    scanner.expect(')');
    return inner;
  }
  const { kind, value } = scanner.token;
  if (kind === 'number' || kind === 'text') {
    scanner.take();
    const literal = kind === 'number' ? Number(value) : value;
    return () => literal;
  }
  if (kind !== 'name') {
    return scanner.fail('a value');
  }
  scanner.take();
  if (scanner.accept('(') !== null) {
    return readCall(scanner, value);
  }
  const constant = Object.hasOwn(CONSTANTS, value) ? CONSTANTS[value] : undefined;
  return constant === undefined ? (environment) => environment(value) : () => constant;
}

function readCall(scanner: Scanner, name: string): Expression {
  const known = Object.hasOwn(FUNCTIONS, name) ? FUNCTIONS[name] : undefined;
  if (known === undefined) {
    return scanner.fail(`one of the functions ${Object.keys(FUNCTIONS).join(', ')}`);
  }
  const args = readArguments(scanner);
  if (args.length < known.min || args.length > known.max) {
    return scanner.fail(`${String(known.min)} arguments for ${name}()`);
  }
  return (environment) => known.call(...args.map((argument) => argument(environment)));
}

/** Reads `a, b)` after an opening parenthesis. */
export function readArguments(scanner: Scanner): Expression[] {
  const args: Expression[] = [];
  if (scanner.accept(')') !== null) {
    return args;
  }
  do {
    args.push(readExpression(scanner));
  } while (scanner.accept(',') !== null);
  scanner.expect(')');
  return args;
}

// The same as repeatPattern in internal/domain/board.
const NAME = String.raw`([\p{L}_$][\p{L}\p{N}_$]*)`;
const REPEAT = new RegExp(String.raw`^\s*${NAME}(?:\s*,\s*${NAME})?(?:\s+|\s*,\s*)in\b(.*)$`, 'su');

/** Takes `item, index in list` apart, the list still as written. Null when it is not that. */
export function readRepeatHead(
  source: string,
): { item: string; index: string | null; list: string } | null {
  const [, item, index, list] = REPEAT.exec(source) ?? [];
  return item === undefined || list === undefined ? null : { item, index: index ?? null, list };
}

/** A piece of text around or inside `{{ }}`. */
export type Segment = string | { readonly source: string; readonly expression: Expression };

const HOLE = /\{\{((?:'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|(?!\}\})[\s\S])*)\}\}/g;

/** Splits `Total {{qty}}` into its text and its expressions. */
export function parseHoles(text: string): Segment[] {
  const segments: Segment[] = [];
  let from = 0;
  for (const match of text.matchAll(HOLE)) {
    if (match.index > from) {
      segments.push(text.slice(from, match.index));
    }
    const source = (match[1] ?? '').trim();
    segments.push({ source, expression: parseExpression(source) });
    from = match.index + match[0].length;
  }
  if (from < text.length) {
    segments.push(text.slice(from));
  }
  return segments;
}
