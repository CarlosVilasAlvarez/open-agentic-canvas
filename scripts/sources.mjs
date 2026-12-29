import { globSync } from 'node:fs';
import { resolve } from 'node:path';

export const ROOT = resolve(import.meta.dirname, '..');

const TEST_SOURCES = /(_test\.go|\.test\.ts)$|^(tests|internal\/testdoubles)\//;

export const isProduction = (path) => !TEST_SOURCES.test(path);

class MissingSourcesError extends Error {}

export function productionSources(pattern) {
  const matches = globSync(pattern, { cwd: ROOT, exclude: ['node_modules/**'] }).filter(
    isProduction,
  );
  if (matches.length === 0) {
    throw new MissingSourcesError(`no files match ${pattern}`);
  }
  return matches.sort();
}
