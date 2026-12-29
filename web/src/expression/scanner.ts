/** An expression or action the language does not allow. */
export class ExpressionError extends Error {
  constructor(source: string, position: number, expected: string) {
    super(`"${source}": expected ${expected} at ${String(position + 1)}`);
    this.name = 'ExpressionError';
  }
}

interface Token {
  readonly kind: 'number' | 'text' | 'name' | 'sign' | 'end';
  readonly value: string;
  readonly at: number;
}

const TOKEN =
  /\s*(?:(\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|('(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*")|([\p{L}_$][\p{L}\p{N}_$]*)|(==|!=|<=|>=|&&|\|\||[-+*/%!<>?:()[\].,;=]))/uy;

const ESCAPED: Readonly<Record<string, string>> = { n: '\n', t: '\t' };

// Any other backslash stays as written, as in internal/domain/expr.
const unescape = (literal: string): string =>
  literal.slice(1, -1).replace(/\\([\\'"nt])/g, (_, after: string) => ESCAPED[after] ?? after);

function tokenize(source: string): Token[] {
  const tokens: Token[] = [];
  const end = source.trimEnd().length;
  TOKEN.lastIndex = 0;
  while (TOKEN.lastIndex < end) {
    const at = TOKEN.lastIndex;
    const match = TOKEN.exec(source);
    if (match === null) {
      throw new ExpressionError(source, at, 'a value, a name or an operator');
    }
    const [whole, number, text, name, sign] = match;
    const start = at + whole.length - whole.trimStart().length;
    if (number !== undefined) {
      tokens.push({ kind: 'number', value: number, at: start });
    } else if (text !== undefined) {
      tokens.push({ kind: 'text', value: unescape(text), at: start });
    } else if (name !== undefined) {
      tokens.push({ kind: 'name', value: name, at: start });
    } else {
      tokens.push({ kind: 'sign', value: sign ?? '', at: start });
    }
  }
  tokens.push({ kind: 'end', value: '', at: end });
  return tokens;
}

/** Reads the tokens of one source from left to right. */
export class Scanner {
  readonly source: string;
  readonly #tokens: Token[];
  #next = 0;

  constructor(source: string) {
    this.source = source;
    this.#tokens = tokenize(source);
  }

  get token(): Token {
    return this.#tokens[this.#next] ?? { kind: 'end', value: '', at: this.source.length };
  }

  isAtEnd(): boolean {
    return this.token.kind === 'end';
  }

  take(): Token {
    const token = this.token;
    this.#next += 1;
    return token;
  }

  /** Takes the next token when it is one of these signs. */
  accept(...signs: string[]): string | null {
    const { kind, value } = this.token;
    if (kind !== 'sign' || !signs.includes(value)) {
      return null;
    }
    this.#next += 1;
    return value;
  }

  expect(sign: string): void {
    if (this.accept(sign) === null) {
      this.fail(`"${sign}"`);
    }
  }

  name(): string {
    if (this.token.kind !== 'name') {
      this.fail('a name');
    }
    return this.take().value;
  }

  fail(expected: string): never {
    throw new ExpressionError(this.source, this.token.at, expected);
  }
}
