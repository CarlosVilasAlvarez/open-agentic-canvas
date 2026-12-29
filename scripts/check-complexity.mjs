#!/usr/bin/env node
//
// Verifies that no function of the production code is too complex to follow: cognitive complexity
// of 15 at most, counting the helpers that are only fragments of it, so splitting a function is
// not a way around the limit. The rules live in scripts/complexity.mjs.
//
// The functions that were over the limit when the rule was introduced are in
// complexity-baseline.json. They can only improve: `--update` (`make complexity-baseline`) records
// improvements and refuses anything else. Tests and their doubles are out of scope.
//
// Needs go on the PATH. Run from the repo root via `make lint`.

import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import ts from 'typescript';

import { measureProgram } from './complexity-web.mjs';
import { compare, FRAGMENT_WIDTH, LIMIT, lowerBaseline, measure } from './complexity.mjs';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const BASELINE = join(ROOT, 'complexity-baseline.json');
const WEB = 'web';
const TEST_SUPPORT = /^(tests|internal\/testdoubles)\//;
const MAX_OUTPUT_BYTES = 64 * 1024 * 1024;

/** The measured code has no function, so the check would pass without looking. */
class MissingSourcesError extends Error {}

/** The TypeScript configuration of the web app cannot be read. */
class WebConfigError extends Error {}

function measureGo() {
  const facts = JSON.parse(
    execFileSync('go', ['run', './cmd/complexity'], {
      cwd: ROOT,
      encoding: 'utf8',
      maxBuffer: MAX_OUTPUT_BYTES,
      stdio: ['ignore', 'pipe', 'inherit'],
    }),
  );
  const inProduction = (entries) =>
    entries
      .map((entry) => ({ ...entry, path: relative(ROOT, entry.path) }))
      .filter(({ path }) => !TEST_SUPPORT.test(path));
  return measure({
    ...facts,
    functions: inProduction(facts.functions),
    outside: inProduction(facts.outside),
  });
}

function measureWeb() {
  const config = ts.getParsedCommandLineOfConfigFile(
    join(ROOT, WEB, 'tsconfig.json'),
    {},
    {
      ...ts.sys,
      onUnRecoverableConfigFileDiagnostic: ({ messageText }) => {
        throw new WebConfigError(ts.flattenDiagnosticMessageText(messageText, '\n'));
      },
    },
  );
  const program = ts.createProgram(config.fileNames, config.options);
  const pathOf = (file) => relative(ROOT, file.fileName);
  const files = program
    .getSourceFiles()
    .filter((file) => pathOf(file).startsWith(`${WEB}/src/`) && !pathOf(file).endsWith('.test.ts'));
  return measure(measureProgram(program, files, pathOf));
}

const describe = ({ path, line, name }) => `  ${path}:${line}  ${name}`;

function report({ over, grown, moved }) {
  for (const fn of over) {
    console.error(`${describe(fn)}: complexity ${fn.complexity}, the limit is ${LIMIT}`);
  }
  for (const fn of grown) {
    console.error(`${describe(fn)}: complexity ${fn.complexity}, it was ${fn.before.complexity}`);
  }
  for (const fn of moved) {
    console.error(
      `${describe(fn)}: complexity moved to helpers, not removed: with them it is ${fn.total} (it was ${fn.before.total}) and must be ${fn.allowed} at most`,
    );
  }
}

const measured = [measureGo(), measureWeb()].flatMap((functions) => {
  if (functions.length === 0) {
    throw new MissingSourcesError('no functions to measure');
  }
  return functions;
});
const baseline = JSON.parse(readFileSync(BASELINE, 'utf8'));
const result = compare(measured, baseline);

if (result.over.length + result.grown.length + result.moved.length > 0) {
  console.error('These functions are too complex to follow:');
  report(result);
  console.error(
    `Simplify the logic: return early, flatten nesting, use a table, reuse what exists. Splitting alone does not count: a helper with a single user that exchanges ${FRAGMENT_WIDTH} values or more with it is measured as part of it. Adding or raising an entry of complexity-baseline.json is the human's decision.`,
  );
  process.exit(1);
}

if (process.argv.includes('--update')) {
  const lowered = lowerBaseline(baseline, result.improved);
  writeFileSync(BASELINE, `${JSON.stringify(lowered, null, 2)}\n`);
  console.log(`complexity: ${result.improved.length} baseline entries lowered or dropped`);
} else if (result.improved.length > 0) {
  console.error('These functions improved, or no longer exist:');
  for (const { key } of result.improved) {
    console.error(`  ${key}`);
  }
  console.error('Run `make complexity-baseline` and commit the result, so they cannot go back.');
  process.exit(1);
} else {
  const known = Object.keys(baseline).length;
  console.log(
    `complexity: ${measured.length} functions, none over ${LIMIT} besides the ${known} in the baseline`,
  );
}
