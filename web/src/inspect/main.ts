// Injected into a page that shows a built board, to measure it and to find what is wrong with it.
import { movements } from './animations.ts';
import { readPage } from './facts.ts';
import { measureElements } from './measure.ts';
import { breakpoints, honoursReducedMotion } from './rules-css.ts';
import { judge, motionProblems, smallPrint, spreads } from './rules.ts';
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

/** How the page is used: held in the hand, printed, or on a large monitor. */
interface Use {
  touch?: boolean;
  paper?: boolean;
  monitor?: boolean;
}

function check({ touch = false, paper = false, monitor = false }: Use = {}): Problem[] {
  const animations = movements();
  settle();
  const page = readPage();
  return [
    ...judge(page, touch),
    ...(paper ? smallPrint(page) : []),
    ...(monitor ? spreads(page) : []),
    ...motionProblems(animations, honoursReducedMotion()),
  ];
}

/**
 * Resolves once the page has been laid out again. The board stops its own clock, and with it
 * requestAnimationFrame, but not an observer, which always answers its first time.
 */
const laidOut = (): Promise<void> =>
  new Promise((done) => {
    const observer = new ResizeObserver(() => {
      observer.disconnect();
      done();
    });
    observer.observe(document.documentElement);
  });

/** Checks a page whose window has just changed size, once its scripts have had time to follow. */
async function checkResized(use: Use): Promise<Problem[]> {
  await laidOut();
  return check(use);
}

Object.assign(window, { oacInspect: { measure, check, checkResized, breakpoints } });
