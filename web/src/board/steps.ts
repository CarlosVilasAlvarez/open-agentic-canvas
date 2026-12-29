import type { FlowStep } from '../shared/messages.ts';
import type { Clock } from '../shared/clock.ts';
import { findElement, isVisible, requireElement } from './find.ts';

/** A flow step the board could not do. */
export class StepError extends Error {}

/** What performing a step needs from the board. */
export interface Stage {
  readonly board: string;
  readonly clock: Clock;
  /** Shows a pointer where the step acts. */
  point(x: number, y: number, kind: string): void;
  set(values: NonNullable<FlowStep['set']>): void;
  settled(): Promise<void>;
}

export interface Pace {
  /** How long the pointer takes to arrive. */
  readonly travel: number;
  readonly key: number;
  readonly scroll: number;
}

export const WATCHING: Pace = { travel: 420, key: 55, scroll: 450 };
export const TESTING: Pace = { travel: 0, key: 0, scroll: 0 };

const EXPECT_LIMIT = 5000;
const POLL = 50;

type Performer = (step: FlowStep, stage: Stage, pace: Pace) => Promise<void> | void;

const PERFORMERS: readonly [keyof FlowStep, Performer][] = [
  ['tap', ({ tap: name = '' }, stage, pace) => tap(name, stage, pace)],
  ['type', ({ type: name = '', text = '' }, stage, pace) => type(name, text, stage, pace)],
  [
    'press',
    ({ press: key = '' }) => {
      press(key);
    },
  ],
  [
    'scroll',
    ({ scroll: name = '' }, { board, clock }, { scroll }) =>
      scrollTo(requireElement(name, board), clock, scroll),
  ],
  ['expect', ({ expect: name = '', text = '' }, stage) => expect(name, text, stage)],
  ['wait', ({ wait = 0 }, { clock }) => clock.wait(wait)],
  [
    'set',
    ({ set = {} }, stage) => {
      stage.set(set);
    },
  ],
];

/** Does one step of a flow the way a person would. Throws a StepError when it cannot. */
export async function perform(step: FlowStep, stage: Stage, pace: Pace): Promise<void> {
  const [, act] = PERFORMERS.find(([name]) => step[name] !== undefined) ?? [];
  await act?.(step, stage, pace);
  await stage.settled();
}

async function tap(name: string, stage: Stage, pace: Pace): Promise<void> {
  const element = requireElement(name, stage.board);
  const { x, y } = await reach(element, stage, pace);
  const top = document.elementFromPoint(x, y);
  if (
    top === null ||
    !(element.contains(top) || top.contains(element) || isLabelOf(top, element))
  ) {
    const cover = top?.getAttribute('data-oid') ?? top?.localName ?? 'nothing';
    throw new StepError(`"${name}" cannot be tapped: "${cover}" is on top of it`);
  }
  const at = { bubbles: true, cancelable: true, composed: true, clientX: x, clientY: y };
  for (const kind of ['pointerdown', 'mousedown']) {
    element.dispatchEvent(
      kind.startsWith('p') ? new PointerEvent(kind, at) : new MouseEvent(kind, at),
    );
  }
  if (element instanceof HTMLElement || element instanceof SVGElement) {
    element.focus({ preventScroll: true });
  }
  for (const kind of ['pointerup', 'mouseup']) {
    element.dispatchEvent(
      kind.startsWith('p') ? new PointerEvent(kind, at) : new MouseEvent(kind, at),
    );
  }
  if (element instanceof HTMLElement) {
    element.click();
  } else {
    element.dispatchEvent(new MouseEvent('click', at));
  }
}

const isLabelOf = (top: Element, element: Element): boolean =>
  element instanceof HTMLInputElement && [...(element.labels ?? [])].some((l) => l.contains(top));

/** Brings an element into view and moves the pointer to its middle. */
async function reach(element: Element, stage: Stage, pace: Pace) {
  if (!isVisible(element)) {
    throw new StepError(`"${element.getAttribute('data-oid') ?? ''}" is not visible`);
  }
  await scrollTo(element, stage.clock, pace.scroll);
  const { left, top, width, height } = element.getBoundingClientRect();
  const [x, y] = [left + width / 2, top + height / 2];
  stage.point(x, y, 'tap');
  await stage.clock.wait(pace.travel);
  return { x, y };
}

async function type(name: string, text: string, stage: Stage, pace: Pace): Promise<void> {
  const field = requireElement(name, stage.board);
  if (!(field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement)) {
    throw new StepError(`"${name}" is a <${field.localName}>, not a field to type in`);
  }
  await reach(field, stage, pace);
  field.focus({ preventScroll: true });
  field.value = '';
  for (const character of text) {
    field.value += character;
    field.dispatchEvent(new InputEvent('input', { bubbles: true, data: character }));
    if (pace.key > 0) {
      await stage.clock.wait(pace.key);
    }
  }
  field.dispatchEvent(new Event('change', { bubbles: true }));
}

function press(key: string): void {
  const target = document.activeElement ?? document.body;
  const init = { key, bubbles: true, cancelable: true };
  const isAllowed = target.dispatchEvent(new KeyboardEvent('keydown', init));
  target.dispatchEvent(new KeyboardEvent('keyup', init));
  if (!isAllowed || key !== 'Enter') {
    return;
  }
  if (target instanceof HTMLInputElement) {
    target.form?.requestSubmit();
  } else if (target instanceof HTMLButtonElement || target instanceof HTMLAnchorElement) {
    target.click();
  }
}

const eased = (progress: number): number => 1 - (1 - progress) ** 3;

/** Scrolls every box around the element until it shows, on the clock of the board. */
export async function scrollTo(element: Element, clock: Clock, duration: number): Promise<void> {
  const boxes = scrollersOf(element).map((box) => ({ box, from: [box.scrollLeft, box.scrollTop] }));
  element.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'instant' });
  const moves = boxes
    .map(({ box, from: [x = 0, y = 0] }) => ({
      box,
      x,
      y,
      dx: box.scrollLeft - x,
      dy: box.scrollTop - y,
    }))
    .filter(({ dx, dy }) => dx !== 0 || dy !== 0);
  if (moves.length === 0 || duration === 0) {
    return;
  }
  const start = clock.now();
  for (let progress = 0; progress < 1;) {
    progress = Math.min(1, (clock.now() - start) / duration);
    for (const { box, x, y, dx, dy } of moves) {
      box.scrollTo({
        left: x + dx * eased(progress),
        top: y + dy * eased(progress),
        behavior: 'instant',
      });
    }
    await new Promise((resolve) => clock.requestFrame(resolve));
  }
}

function scrollersOf(element: Element): Element[] {
  const boxes: Element[] = [];
  for (let box = element.parentElement; box !== null; box = box.parentElement) {
    if (box.scrollHeight > box.clientHeight || box.scrollWidth > box.clientWidth) {
      boxes.push(box);
    }
  }
  const page = document.scrollingElement;
  return page === null || boxes.includes(page) ? boxes : [...boxes, page];
}

async function expect(name: string, text: string, { board, clock }: Stage): Promise<void> {
  const end = clock.now() + EXPECT_LIMIT;
  for (;;) {
    const element = findElement(name, board);
    const found = element !== null && isVisible(element);
    if (found && (element.textContent.includes(text) || valueOf(element).includes(text))) {
      return;
    }
    if (clock.now() >= end) {
      const problem = found
        ? `says "${element.textContent.trim()}", not "${text}"`
        : 'did not show up';
      throw new StepError(`"${name}" ${problem} within ${String(EXPECT_LIMIT / 1000)} s`);
    }
    await clock.wait(POLL);
  }
}

const valueOf = (element: Element): string =>
  element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement
    ? element.value
    : '';
