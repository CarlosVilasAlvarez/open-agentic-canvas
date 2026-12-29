//
// Judges the cognitive complexity of functions so that splitting one does not pass for
// simplifying it. Pure functions, no I/O: scripts/check-complexity.mjs feeds them the facts that
// cmd/complexity (Go) and scripts/complexity-web.mjs (TypeScript) measure.
//
// A function with a single user is that user's own helper. Two numbers follow from that:
//   - complexity: the function plus its helpers that are only fragments of it, those that live in
//     its directory and exchange FRAGMENT_WIDTH values or more with it. Written back where they
//     are used, nesting included. This is what LIMIT applies to.
//   - total: the function plus all its own helpers, and theirs, wherever they live. Splitting a function leaves it as
//     it was; only removing or sharing logic lowers it.

import { posix } from 'node:path';

export const LIMIT = 15;
export const FRAGMENT_WIDTH = 4;

/**
 * Returns `{ key, path, line, name, complexity, total, isFragment }` for each function. `key`
 * survives changes elsewhere in the file: it is the path and the name, not the line.
 */
export function measure({ functions, outside, dynamic }) {
  const byId = new Map(functions.map((fn) => [fn.id, fn]));
  const helpers = ownHelpers(functions, outside, new Set(dynamic));
  const isFragment = (fn, user) =>
    fn.width >= FRAGMENT_WIDTH && posix.dirname(fn.path) === posix.dirname(user.path);
  const inlined = (fn, nesting, include, visited) => {
    const path = new Set(visited).add(fn.id);
    const isRecursive = fn.references.some(({ to }) => to === fn.id);
    let sum = fn.own + (isRecursive ? 1 : 0) + nesting * fn.nestable;
    for (const [id, depth] of helpers.get(fn.id) ?? []) {
      const helper = byId.get(id);
      if (!path.has(id) && include(helper, fn)) {
        sum += inlined(helper, nesting + depth, include, path);
      }
    }
    return sum;
  };
  const fragments = new Set();
  for (const [user, own] of helpers) {
    for (const id of own.keys()) {
      if (isFragment(byId.get(id), byId.get(user))) {
        fragments.add(id);
      }
    }
  }
  const keys = uniqueKeys(functions);
  return functions.map((fn, index) => ({
    key: keys[index],
    path: fn.path,
    line: fn.line,
    name: fn.name,
    complexity: inlined(fn, 0, isFragment, new Set()),
    total: inlined(fn, 0, () => true, new Set()),
    isFragment: fragments.has(fn.id),
  }));
}

/** Maps each function to its own helpers, with the deepest nesting each one is used at. */
function ownHelpers(functions, outside, dynamic) {
  const shared = new Set(outside.map(({ to }) => to));
  const users = new Map();
  for (const { id, references } of functions) {
    for (const { to, nesting } of references.filter(({ to }) => to !== id)) {
      const of = users.get(to) ?? new Map();
      users.set(to, of.set(id, Math.max(nesting, of.get(id) ?? 0)));
    }
  }
  const helpers = new Map();
  for (const { id, name } of functions) {
    const of = users.get(id);
    const calledDynamically = name.includes('.') && dynamic.has(name.split('.').at(-1));
    if (of?.size !== 1 || shared.has(id) || calledDynamically) {
      continue;
    }
    const [[user, nesting]] = of;
    helpers.set(user, (helpers.get(user) ?? new Map()).set(id, nesting));
  }
  return helpers;
}

function uniqueKeys(functions) {
  const seen = new Map();
  return functions.map(({ path, name }) => {
    const key = `${path} ${name}`;
    const times = (seen.get(key) ?? 0) + 1;
    seen.set(key, times);
    return times === 1 ? key : `${key} #${times}`;
  });
}

/**
 * Compares the measured functions with the baseline, `{ [key]: { complexity, total } }`: the
 * functions that were over the limit when the rule was introduced. They may stay as they are or
 * improve. Returns:
 *   - `over`: over the limit and not in the baseline.
 *   - `grown`: more complex than the baseline says.
 *   - `moved`: less complex, but the complexity went to helpers instead of away.
 *   - `improved`: baseline entries to lower or drop, `{ key, entry }` (no entry: drop it).
 */
export function compare(measured, baseline) {
  const result = { over: [], grown: [], moved: [], improved: [] };
  const current = new Map(measured.map((fn) => [fn.key, fn]));
  for (const fn of measured) {
    if (fn.complexity > LIMIT && !fn.isFragment && !Object.hasOwn(baseline, fn.key)) {
      result.over.push(fn);
    }
  }
  for (const [key, before] of Object.entries(baseline)) {
    const fn = current.get(key);
    if (fn === undefined) {
      result.improved.push({ key });
    } else if (fn.complexity > before.complexity) {
      result.grown.push({ ...fn, before });
    } else if (fn.complexity < before.complexity) {
      const removed = before.complexity - Math.max(fn.complexity, LIMIT);
      const allowed = before.total - removed;
      if (fn.total > allowed) {
        result.moved.push({ ...fn, before, allowed });
      } else {
        result.improved.push({ key, entry: entryOf(fn) });
      }
    }
  }
  return result;
}

function entryOf({ complexity, total }) {
  return complexity > LIMIT ? { complexity, total } : undefined;
}

/** Returns the baseline with the improvements applied. It never adds or raises an entry. */
export function lowerBaseline(baseline, improved) {
  const lowered = { ...baseline };
  for (const { key, entry } of improved) {
    if (entry === undefined) {
      delete lowered[key];
    } else {
      lowered[key] = entry;
    }
  }
  return lowered;
}
