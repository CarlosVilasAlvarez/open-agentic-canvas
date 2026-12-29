//
// The production code the checks in scripts/ look at. Tests and their doubles are out of scope.

import { globSync } from 'node:fs';

const TEST_SOURCES = [
  '**/*_test.go',
  '**/*.test.ts',
  'tests/**',
  'internal/testdoubles/**',
  'node_modules/**',
];

/** A production source pattern matches no file, so a check would pass without looking. */
class MissingSourcesError extends Error {}

/** Returns the production files that match `pattern`, relative to `root`. */
export function productionSources(root, pattern) {
  const matches = globSync(pattern, { cwd: root, exclude: TEST_SOURCES });
  if (matches.length === 0) {
    throw new MissingSourcesError(`no files match ${pattern}`);
  }
  return matches.sort();
}
