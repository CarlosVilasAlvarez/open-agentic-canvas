//
// Finds copied code, also when the copy was adapted. Pure functions, no I/O:
// scripts/check-clones.mjs feeds them the tokens that cmd/tokens (Go) and
// scripts/clones-web.mjs (TypeScript) extract.
//
// Two fragments are a clone when they share MIN_TOKENS tokens in the same order:
//   - Names and literals are compared by shape, so renaming does not hide a copy. The names must
//     correspond, though: where one fragment says `exam`, the other always says `test`. Code that
//     only looks alike fails that (MIN_CONSISTENCY).
//   - Up to MAX_GAP tokens may differ between two equal runs, so small edits do not hide it.
//   - The functions of a file are read one after the other, so splitting the copy does not either.

export const MIN_TOKENS = 100;
/** Equal tokens in a row that start a match. */
export const MIN_RUN = 20;
export const MAX_GAP = 12;
export const MIN_CONSISTENCY = 0.85;

/**
 * Returns the clones between `files` (`{ path, functions: [{ name, tokens }] }`) and inside each
 * one, as `{ tokens, sides: [side, side] }` with `side` = `{ path, from, to, functions }`.
 */
export function findClones(files) {
  const sequences = files.map(({ path, functions }) => ({
    path,
    tokens: functions.flatMap(({ name, tokens }) => tokens.map((t) => ({ ...t, owner: name }))),
  }));
  return [...startsOfRuns(sequences).values()].flatMap(({ a, b, starts }) =>
    clonesBetween(sequences[a], sequences[b], starts),
  );
}

/** Where MIN_RUN tokens of a sequence equal those of another, for each pair that has any. */
function startsOfRuns(sequences) {
  const places = new Map();
  sequences.forEach(({ tokens }, sequence) => {
    for (let at = 0; at + MIN_RUN <= tokens.length; at += 1) {
      const run = tokens.slice(at, at + MIN_RUN).map(({ shape }) => shape);
      append(places, run.join(' '), { sequence, at });
    }
  });
  const pairs = new Map();
  for (const same of places.values()) {
    for (const [index, first] of same.entries()) {
      for (const second of same.slice(index + 1)) {
        const key = `${first.sequence} ${second.sequence}`;
        const pair = pairs.get(key) ?? { a: first.sequence, b: second.sequence, starts: [] };
        pair.starts.push({ at: first.at, shift: second.at - first.at });
        pairs.set(key, pair);
      }
    }
  }
  return pairs;
}

function append(map, key, value) {
  const values = map.get(key);
  if (values === undefined) {
    map.set(key, [value]);
  } else {
    values.push(value);
  }
}

function clonesBetween(a, b, starts) {
  const chains = chainsOf(runsOf(starts)).filter(({ tokens }) => tokens >= MIN_TOKENS);
  const taken = [];
  const clones = [];
  for (const { tokens, runs } of chains.sort((x, y) => y.tokens - x.tokens)) {
    const span = spanOf(runs);
    const repeatsItself = a === b && span.b.from < span.a.to;
    if (
      repeatsItself ||
      taken.some((other) => overlap(other.a, span.a) && overlap(other.b, span.b))
    ) {
      continue;
    }
    taken.push(span);
    if (consistency(a, b, runs) >= MIN_CONSISTENCY) {
      clones.push({ tokens, sides: [sideOf(a, span.a), sideOf(b, span.b)] });
    }
  }
  return clones;
}

/** Joins the starts that follow each other into maximal runs, `{ from, to, shift }`. */
function runsOf(starts) {
  const runs = [];
  for (const { at, shift } of starts.toSorted((x, y) => x.shift - y.shift || x.at - y.at)) {
    const last = runs.at(-1);
    if (last?.shift === shift && at + MIN_RUN === last.to + 1) {
      last.to += 1;
    } else {
      runs.push({ from: at, to: at + MIN_RUN, shift });
    }
  }
  return runs.sort((x, y) => x.from - y.from);
}

/** For each run, the longest chain of runs that ends in it. */
function chainsOf(runs) {
  const chains = [];
  for (const run of runs) {
    let best = { tokens: run.to - run.from, runs: [run] };
    for (const chain of chains) {
      const added = tokensAdded(chain.runs.at(-1), run);
      if (added > 0 && chain.tokens + added > best.tokens) {
        best = { tokens: chain.tokens + added, runs: [...chain.runs, run] };
      }
    }
    chains.push(best);
  }
  return chains;
}

/** The tokens `next` adds to a chain that ends in `last`; none if it cannot follow it. */
function tokensAdded(last, next) {
  const gaps = [next.from - last.to, next.from + next.shift - last.to - last.shift];
  const advances = next.from > last.from && next.from + next.shift > last.from + last.shift;
  return advances && Math.max(...gaps) <= MAX_GAP ? next.to - next.from + Math.min(0, ...gaps) : 0;
}

function spanOf(runs) {
  const first = runs[0];
  const last = runs.at(-1);
  return {
    a: { from: first.from, to: last.to },
    b: { from: first.from + first.shift, to: last.to + last.shift },
  };
}

function overlap(x, y) {
  return x.from < y.to && y.from < x.to;
}

/** The share of the names that always correspond to the same name on the other side. */
function consistency(a, b, runs) {
  const forward = new Map();
  const backward = new Map();
  let names = 0;
  for (const { from, to, shift } of runs) {
    for (let at = from; at < to; at += 1) {
      const name = a.tokens[at].name;
      if (name !== undefined) {
        const other = b.tokens[at + shift].name;
        names += 1;
        append(forward, name, other);
        append(backward, other, name);
      }
    }
  }
  return Math.min(mostFrequent(forward), mostFrequent(backward)) / names;
}

function mostFrequent(correspondences) {
  let total = 0;
  for (const names of correspondences.values()) {
    total += Math.max(
      ...Map.groupBy(names, (name) => name)
        .values()
        .map(({ length }) => length),
    );
  }
  return total;
}

function sideOf({ path, tokens }, { from, to }) {
  const covered = tokens.slice(from, to);
  return {
    path,
    from: covered[0].line,
    to: covered.at(-1).line,
    functions: [...new Set(covered.map(({ owner }) => owner))],
  };
}

const filesOf = ({ sides }) => [...new Set(sides.map(({ path }) => path))].sort().join(' | ');

/**
 * Compares the clones with the baseline, `{ [files]: tokens }`: what each pair of files already had
 * in common when the rule was introduced. It may stay or shrink. Returns:
 *   - `grown`: pairs of files that share more than that, `{ files, tokens, before, clones }`.
 *   - `improved`: baseline entries to lower or drop, `{ files, tokens }` (no tokens: drop it).
 */
export function compare(clones, baseline) {
  const current = Map.groupBy(clones, filesOf);
  const tokensOf = (files) =>
    (current.get(files) ?? []).reduce((total, { tokens }) => total + tokens, 0);
  const allowed = (files) => (Object.hasOwn(baseline, files) ? baseline[files] : 0);
  return {
    grown: [...current]
      .map(([files, of]) => ({
        files,
        tokens: tokensOf(files),
        before: allowed(files),
        clones: of,
      }))
      .filter(({ tokens, before }) => tokens > before),
    improved: Object.keys(baseline)
      .map((files) => ({ files, tokens: tokensOf(files) }))
      .filter(({ files, tokens }) => tokens < baseline[files]),
  };
}

/** Returns the baseline with the improvements applied. It never adds or raises an entry. */
export function lowerBaseline(baseline, improved) {
  const lowered = { ...baseline, ...Object.fromEntries(improved.map((i) => [i.files, i.tokens])) };
  return Object.fromEntries(Object.entries(lowered).filter(([, tokens]) => tokens > 0));
}
