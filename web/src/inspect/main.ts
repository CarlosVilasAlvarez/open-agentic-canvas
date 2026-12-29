// Injected into a page that shows a built board, to measure it and to find what is wrong with it.
import { movements } from './animations.ts';
import { readPage } from './facts.ts';
import { measureElements } from './measure.ts';
import { honoursReducedMotion } from './rules-css.ts';
import { judge, motionProblems, spreads } from './rules.ts';
import type { Measurement, Problem } from './types.ts';

interface Runtime {
  __oac?: { settle(): void };
}

/** Ends entrances, so that the page is measured as it stays. */
const settle = (): void => {
  (window as Runtime).__oac?.settle();
};

function measure(): Measurement {
  const animations = movements();
  settle();
  const root = document.documentElement;
  return {
    width: root.scrollWidth,
    height: root.scrollHeight,
    elements: measureElements(),
    animations,
  };
}

function check({ touch = false }: { touch?: boolean } = {}): Problem[] {
  const animations = movements();
  settle();
  return [...judge(readPage(), touch), ...motionProblems(animations, honoursReducedMotion())];
}

/** For a page shown at the width of a large monitor. */
function spread(): Problem[] {
  settle();
  return spreads(readPage());
}

Object.assign(window, { oacInspect: { measure, check, spread } });
