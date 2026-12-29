#!/usr/bin/env node
//
// Verifies that production code silences no lint or type check: no `//nolint`,
// `eslint-disable`, `@ts-ignore`, explicit `any`, `as unknown as`, `@public` (hides an export
// from knip), ... The rule is zero, so the check needs no baseline. Tests and their doubles are out of scope.
// The detection lives in scripts/suppressions.mjs.
//
// Plain Node ESM, no dependencies besides the root devDependencies. Run from the
// repo root via `make lint`.

import { readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { productionSources } from './sources.mjs';
import { findSuppressions } from './suppressions.mjs';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');

const PRODUCTION_SOURCES = ['cmd/**/*.go', 'internal/**/*.go', 'web/src/**/*.ts'];

const paths = PRODUCTION_SOURCES.flatMap((pattern) => productionSources(ROOT, pattern));
const suppressions = paths.flatMap((path) =>
  findSuppressions(path, readFileSync(join(ROOT, path), 'utf8')),
);

if (suppressions.length > 0) {
  console.error('Production code must not silence lint, type or dead code checks:');
  for (const { key, path, line, text } of suppressions) {
    console.error(`  ${path}:${line}  ${key}\n    ${text}`);
  }
  console.error(
    'Fix the cause instead. If there is truly no other way, ask the human; do not work around this check.',
  );
  process.exit(1);
}

console.log(`suppressions: none in ${paths.length} production files`);
