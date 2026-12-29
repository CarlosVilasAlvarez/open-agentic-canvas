import { movements } from './animations.ts';
import { readPage } from './facts.ts';
import { measureElements } from './measure.ts';
import { breakpoints, honoursReducedMotion } from './rules-css.ts';
import { judge, motionProblems, smallPrint, spreads } from './rules.ts';
import type { Measurement, Problem } from './types.ts';

interface Runtime {
  __oac?: { settle(): void };
}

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

/** The board stops requestAnimationFrame, but an observer still answers once after a layout. */
const laidOut = (): Promise<void> =>
  new Promise((done) => {
    const observer = new ResizeObserver(() => {
      observer.disconnect();
      done();
    });
    observer.observe(document.documentElement);
  });

async function checkResized(use: Use): Promise<Problem[]> {
  await laidOut();
  return check(use);
}

Object.assign(window, { oacInspect: { measure, check, checkResized, breakpoints } });
