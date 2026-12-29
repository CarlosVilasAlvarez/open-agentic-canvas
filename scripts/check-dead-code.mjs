#!/usr/bin/env node
//
// Verifies that the Go code has no dead functions: each one must be reachable from a binary
// (cmd/*) or from the integration tests, which drive the app through a few seams of its own
// (`app.With*`, `RunOnce`, ...). A function only its unit tests call is dead. Test support
// packages are out of scope. The rule is zero, so the check needs no baseline.
//
// The decision lives in scripts/dead-code.mjs. The web app has the same rule, checked by knip
// (knip.json). Needs go on the PATH. Run from the repo root via `make lint`.

import { execFileSync } from 'node:child_process';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { findDeadFunctions, parseUnreachable } from './dead-code.mjs';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const DEADCODE = 'golang.org/x/tools/cmd/deadcode@v0.54.0';
const INTEGRATION = ['-test', '-tags', 'integration', './tests/...'];
const TEST_SUPPORT = /^internal\/testdoubles\//;
const MAX_OUTPUT_BYTES = 64 * 1024 * 1024;

const go = (...args) =>
  execFileSync('go', args, {
    cwd: ROOT,
    encoding: 'utf8',
    maxBuffer: MAX_OUTPUT_BYTES,
    stdio: ['ignore', 'pipe', 'inherit'],
  });
const unreachable = (...args) => parseUnreachable(go('run', DEADCODE, '-json', ...args));

const dead = findDeadFunctions({
  unreachableFromBinaries: unreachable('./...'),
  unreachableFromIntegration: unreachable(...INTEGRATION),
  integrationPackages: go('list', '-deps', ...INTEGRATION).split('\n'),
}).filter(({ path }) => !TEST_SUPPORT.test(path));

if (dead.length > 0) {
  console.error('Nothing in production reaches these functions:');
  for (const { path, line, name } of dead) {
    console.error(`  ${path}:${line}  ${name}`);
  }
  console.error(
    'Delete them with the tests that only cover them. A helper only its own package tests use belongs in a _test.go file.',
  );
  process.exit(1);
}

console.log('dead code: no unreachable functions');
