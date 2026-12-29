import { globSync } from 'node:fs';

const TEST_SOURCES = [
  '**/*_test.go',
  '**/*.test.ts',
  'tests/**',
  'internal/testdoubles/**',
  'node_modules/**',
];

class MissingSourcesError extends Error {}

export function productionSources(root, pattern) {
  const matches = globSync(pattern, { cwd: root, exclude: TEST_SOURCES });
  if (matches.length === 0) {
    throw new MissingSourcesError(`no files match ${pattern}`);
  }
  return matches.sort();
}
