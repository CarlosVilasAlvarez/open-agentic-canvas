#!/usr/bin/env node
//
// Verifies that each runtime version is pinned once: mise.toml decides them and go.mod,
// .nvmrc and package.json must mirror it. Run from the repo root via `make lint`.

import { readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const read = (path) => readFileSync(join(ROOT, path), 'utf8');
const pinned = Object.fromEntries(
  [...read('mise.toml').matchAll(/^([\w-]+) = "([^"]+)"$/gm)].map(([, tool, version]) => [
    tool,
    version,
  ]),
);
const manifest = JSON.parse(read('package.json'));
const mirrors = [
  ['go.mod', /^go (\S+)$/m.exec(read('go.mod'))?.[1], pinned.go],
  ['.nvmrc', read('.nvmrc').trim(), pinned.node],
  ['package.json engines.node', manifest.engines.node, pinned.node],
  ['package.json packageManager', manifest.packageManager, `pnpm@${pinned.pnpm}`],
];
const wrong = mirrors.filter(([, actual, expected]) => actual !== expected);

for (const [where, actual, expected] of wrong) {
  console.error(`${where} says ${actual}, mise.toml pins ${expected}`);
}
if (wrong.length > 0) {
  process.exit(1);
}
console.log('pins: go, node and pnpm match mise.toml');
