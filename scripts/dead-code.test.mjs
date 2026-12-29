import assert from 'node:assert/strict';
import { test } from 'node:test';

import { findDeadFunctions, parseUnreachable } from './dead-code.mjs';

const fn = (name, pkg = 'api/internal/a') => ({ package: pkg, name, path: 'a.go', line: 1 });

const reported = (name, overrides = {}) => ({
  Name: name,
  Position: { File: 'internal/a/a.go', Line: 7, Col: 6 },
  Generated: false,
  Marker: false,
  ...overrides,
});

test('reads one entry per unreachable function', () => {
  const json = JSON.stringify([{ Name: 'a', Path: 'api/internal/a', Funcs: [reported('T.Run')] }]);

  assert.deepEqual(parseUnreachable(json), [
    { package: 'api/internal/a', name: 'T.Run', path: 'internal/a/a.go', line: 7 },
  ]);
});

test('leaves out marker methods and generated code', () => {
  const funcs = [reported('T.marker', { Marker: true }), reported('Gen', { Generated: true })];

  assert.deepEqual(parseUnreachable(JSON.stringify([{ Path: 'api/a', Funcs: funcs }])), []);
});

test('reads an empty report', () => {
  assert.deepEqual(parseUnreachable('null'), []);
  assert.deepEqual(parseUnreachable('[]'), []);
});

test('reports a function nothing reaches', () => {
  const dead = findDeadFunctions({
    unreachableFromBinaries: [fn('Dead')],
    unreachableFromIntegration: [fn('Dead')],
    integrationPackages: ['api/internal/a'],
  });

  assert.deepEqual(dead, [fn('Dead')]);
});

test('accepts a function only the integration tests reach', () => {
  const dead = findDeadFunctions({
    unreachableFromBinaries: [fn('WithClock')],
    unreachableFromIntegration: [],
    integrationPackages: ['api/internal/a'],
  });

  assert.deepEqual(dead, []);
});

test('accepts a function only the binaries reach', () => {
  const dead = findDeadFunctions({
    unreachableFromBinaries: [],
    unreachableFromIntegration: [fn('Main')],
    integrationPackages: ['api/internal/a'],
  });

  assert.deepEqual(dead, []);
});

test('reports a function of a package the integration tests never load', () => {
  const dead = findDeadFunctions({
    unreachableFromBinaries: [fn('Orphan', 'api/internal/orphan')],
    unreachableFromIntegration: [],
    integrationPackages: ['api/internal/a'],
  });

  assert.deepEqual(dead, [fn('Orphan', 'api/internal/orphan')]);
});

test('tells apart functions with the same name in different packages', () => {
  const dead = findDeadFunctions({
    unreachableFromBinaries: [fn('Run', 'api/internal/a'), fn('Run', 'api/internal/b')],
    unreachableFromIntegration: [fn('Run', 'api/internal/b')],
    integrationPackages: ['api/internal/a', 'api/internal/b'],
  });

  assert.deepEqual(dead, [fn('Run', 'api/internal/b')]);
});
