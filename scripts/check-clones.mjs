#!/usr/bin/env node
//
// Verifies that production code does not copy itself: no two fragments with 100 tokens in common,
// renamed, slightly edited or split copies included. The rules live in scripts/clones.mjs.
//
// What was already copied when the rule was introduced is in clones-baseline.json, by pair of
// files. It can only shrink: `--update` (`make clones-baseline`) records improvements and refuses
// anything else. Tests and their doubles are out of scope.
//
// Needs go on the PATH. Run from the repo root via `make lint`.

import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { compare, findClones, lowerBaseline, MIN_TOKENS } from './clones.mjs';
import { tokenize } from './clones-web.mjs';
import { productionSources } from './sources.mjs';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const BASELINE = join(ROOT, 'clones-baseline.json');
const GO_SOURCES = ['cmd/**/*.go', 'internal/**/*.go'];
const WEB_SOURCES = ['web/src/**/*.ts'];
const MAX_OUTPUT_BYTES = 256 * 1024 * 1024;

function tokenizeGo() {
  const paths = GO_SOURCES.flatMap((pattern) => productionSources(ROOT, pattern)).map((path) =>
    join(ROOT, path),
  );
  const output = execFileSync('go', ['run', './cmd/tokens', ...paths], {
    cwd: ROOT,
    encoding: 'utf8',
    maxBuffer: MAX_OUTPUT_BYTES,
    stdio: ['ignore', 'pipe', 'inherit'],
  });
  return JSON.parse(output).map((file) => ({ ...file, path: file.path.slice(ROOT.length + 1) }));
}

function tokenizeWeb() {
  return WEB_SOURCES.flatMap((pattern) => productionSources(ROOT, pattern)).map((path) =>
    tokenize(path, readFileSync(join(ROOT, path), 'utf8')),
  );
}

const describe = ({ path, from, to, functions }) =>
  `${path}:${from}-${to}  ${functions.join(', ')}`;

const files = [...tokenizeGo(), ...tokenizeWeb()];
const baseline = JSON.parse(readFileSync(BASELINE, 'utf8'));
const { grown, improved } = compare(findClones(files), baseline);

if (grown.length > 0) {
  console.error('This code is a copy:');
  for (const { tokens, before, clones } of grown) {
    console.error(
      `  ${tokens} tokens in common${before > 0 ? `, they were ${before}` : ''} (the limit is ${MIN_TOKENS}):`,
    );
    for (const { sides } of clones) {
      console.error(`    ${describe(sides[0])}\n    ${describe(sides[1])}\n`);
    }
  }
  console.error(
    "Reuse what exists: extract what both share and call it from both places. Renaming, reordering or splitting the copy is not a fix. Adding or raising an entry of clones-baseline.json is the human's decision.",
  );
  process.exit(1);
}

if (process.argv.includes('--update')) {
  writeFileSync(BASELINE, `${JSON.stringify(lowerBaseline(baseline, improved), null, 2)}\n`);
  console.log(`clones: ${improved.length} baseline entries lowered or dropped`);
} else if (improved.length > 0) {
  console.error('These files share less code than before:');
  for (const { files: pair } of improved) {
    console.error(`  ${pair}`);
  }
  console.error('Run `make clones-baseline` and commit the result, so it cannot come back.');
  process.exit(1);
} else {
  const known = Object.keys(baseline).length;
  console.log(
    `clones: ${files.length} files, none copies another besides the ${known} pairs in the baseline`,
  );
}
