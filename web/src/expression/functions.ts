import { equal, format, tidy, toNumber } from './values.ts';
import type { Value } from './values.ts';

interface BuiltIn {
  readonly min: number;
  readonly max: number;
  readonly call: (...args: Value[]) => Value;
}

const length = (value: Value): number => {
  if (typeof value === 'string') {
    return Array.from(value).length;
  }
  return value !== null && typeof value === 'object' ? Object.keys(value).length : 0;
};

// Halves go up, and the scaled value is tidied first so that 2.345 with two digits is one.
function halfUp(value: number, places: number): number | null {
  const scale = 10 ** places;
  const scaled = tidy(value * scale);
  return scaled === null ? null : Math.floor(scaled + 0.5) / scale;
}

const MAX_PLACES = 15;

function round(value: Value, digits: Value): Value {
  const places = Math.trunc(Math.min(Math.max(toNumber(digits), -MAX_PLACES), MAX_PLACES));
  const rounded = halfUp(toNumber(value), places);
  return rounded === null ? null : tidy(rounded);
}

const SYMBOLS: Readonly<Record<string, string>> = { EUR: '€', USD: '$', GBP: '£' };

// Written by hand, as in internal/domain/expr: Intl knows other currencies and throws on a bad one.
function money(amount: Value, currency: Value): Value {
  const value = toNumber(amount);
  if (Number.isNaN(value)) {
    return null;
  }
  const code = format(currency).toUpperCase();
  const symbol = Object.hasOwn(SYMBOLS, code) ? SYMBOLS[code] : `${code} `;
  const cents = halfUp(Math.abs(value), 2) ?? 0;
  const [whole = '', decimals = ''] = cents.toFixed(2).split('.');
  const sign = value < 0 && cents !== 0 ? '-' : '';
  return `${sign}${symbol ?? ''}${whole.replace(/\B(?=(\d{3})+$)/g, ',')}.${decimals}`;
}

const includes = (holder: Value, item: Value): Value =>
  Array.isArray(holder)
    ? holder.some((entry) => equal(entry, item))
    : typeof holder === 'string' && holder.includes(format(item));

/** The functions an expression can call. The same list as internal/domain/expr. */
export const FUNCTIONS: Readonly<Record<string, BuiltIn>> = {
  len: { min: 1, max: 1, call: (value = null) => length(value) },
  round: { min: 1, max: 2, call: (value = null, digits = 0) => round(value, digits) },
  money: { min: 2, max: 2, call: (amount = null, currency = null) => money(amount, currency) },
  upper: { min: 1, max: 1, call: (value = null) => format(value).toUpperCase() },
  lower: { min: 1, max: 1, call: (value = null) => format(value).toLowerCase() },
  includes: { min: 2, max: 2, call: (holder = null, item = null) => includes(holder, item) },
  min: { min: 2, max: 2, call: (a = null, b = null) => tidy(Math.min(toNumber(a), toNumber(b))) },
  max: { min: 2, max: 2, call: (a = null, b = null) => tidy(Math.max(toNumber(a), toNumber(b))) },
};
