/** What a state value, a prop or an expression can hold: anything JSON can. */
export type Value = null | boolean | number | string | Value[] | { [name: string]: Value };

export const truthy = (value: Value): boolean => Boolean(value);

/** Drops the noise of binary fractions: 0.1 + 0.2 is 0.3. */
export function tidy(value: number): number | null {
  return Number.isFinite(value) ? Number(value.toPrecision(12)) : null;
}

// What strconv.ParseFloat takes of the texts a design holds.
const DECIMAL = /^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/;

export function toNumber(value: Value): number {
  if (value === null) {
    return 0;
  }
  if (typeof value === 'string') {
    return DECIMAL.test(value.trim()) ? Number(value) : Number.NaN;
  }
  return typeof value === 'object' ? Number.NaN : Number(value);
}

/** How `{{value}}` reads on the screen. */
export function format(value: Value): string {
  if (value === null) {
    return '';
  }
  if (typeof value === 'number') {
    return String(tidy(value) ?? '');
  }
  return typeof value === 'object' ? JSON.stringify(value) : String(value);
}

/** The value of `name` in `holder`, null when there is none. A list only takes a number. */
export function member(holder: Value, name: Value): Value {
  if (Array.isArray(holder)) {
    return typeof name === 'number' ? (holder[name] ?? null) : null;
  }
  if (holder === null || typeof holder !== 'object' || name === null) {
    return null;
  }
  const key = format(name);
  return Object.hasOwn(holder, key) ? (holder[key] ?? null) : null;
}

/** Strict, except that a number equals its text. */
export function equal(a: Value, b: Value): boolean {
  if (typeof a === 'number' && typeof b === 'string') {
    return format(a) === b;
  }
  if (typeof a === 'string' && typeof b === 'number') {
    return equal(b, a);
  }
  if (a !== null && b !== null && typeof a === 'object' && typeof b === 'object') {
    return sameContent(a, b);
  }
  return a === b;
}

type Container = Value[] | Record<string, Value>;

// Nothing is converted inside lists and objects.
function sameContent(a: Container, b: Container): boolean {
  const keys = Object.keys(a);
  if (Array.isArray(a) !== Array.isArray(b) || keys.length !== Object.keys(b).length) {
    return false;
  }
  const left = a as Record<string, Value>;
  const right = b as Record<string, Value>;
  return keys.every((key) => {
    const one = left[key] ?? null;
    const other = right[key] ?? null;
    return Object.hasOwn(b, key) && typeof one === typeof other && equal(one, other);
  });
}
