#!/usr/bin/env node

import { copyFileSync, existsSync, mkdirSync, rmSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { build } from 'esbuild';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const SOURCES = join(ROOT, 'web/src');
const DIST = join(ROOT, 'internal/infrastructure/webassets/dist');
const ICON = join(SOURCES, 'shared/icon.svg');
const NAMES = ['board', 'capture', 'inspect', 'viewer', 'player', 'compare'];
const TARGET = ['chrome120', 'firefox121', 'safari17'];

const bundle = (entry, outfile) =>
  build({
    entryPoints: [entry],
    outfile,
    bundle: true,
    minify: true,
    target: TARGET,
    format: 'iife',
    logLevel: 'warning',
  });

async function output(source, target, make) {
  if (existsSync(source)) {
    await make(source, target);
  } else {
    rmSync(target, { force: true });
  }
}

const outputs = NAMES.flatMap((name) => {
  const from = (file) => join(SOURCES, name, file);
  const to = (extension) => join(DIST, `${name}.${extension}`);
  return [
    output(from('main.ts'), to('js'), bundle),
    output(from(`${name}.css`), to('css'), bundle),
    output(from('index.html'), to('html'), copyFileSync),
    existsSync(from('index.html')) && output(ICON, to('svg'), copyFileSync),
  ];
});

mkdirSync(DIST, { recursive: true });
await Promise.all(outputs);
