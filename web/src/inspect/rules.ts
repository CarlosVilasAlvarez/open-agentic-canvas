// The checks, on plain data that facts.ts reads from the page. Each one is written to stay silent
// in doubt: an agent acts on every line.
import { contrast, hex } from './color.ts';
import type { Painted } from './color.ts';
import { circleMeets, contains, intersection, right, sameBox, shared, union } from './geometry.ts';
import type { Box, Moving, Problem, Severity } from './types.ts';

export interface Fact {
  id: string;
  tag: string;
  /** Index of the nearest element above that has an address, -1 for a root. */
  parent: number;
  box: Box;
  textRects: Box[];
  visible: boolean;
  text: string;
  name: string;
  /** A control a person operates. */
  interactive: boolean;
  /** A form field, which needs a label. */
  field: boolean;
  disabled: boolean;
  /** A link inside a sentence. */
  inline: boolean;
  /** Nothing in it: no text, no children, no picture. */
  bare: boolean;
  /** What a label adds to the area of a field. */
  labelBox?: Box;
  hasPlaceholder: boolean;
  /** The surface it floats on: fixed bars, dialogs, painted absolute boxes. Empty for the page. */
  layer: string;
  positioned: boolean;
  fontSize: number;
  fontWeight: number;
  heading: number;
  paint?: Painted;
  /** Set for a text that does not fit its own box. */
  clip?: { axis: 'width' | 'height'; needs: number; has: number };
  /** Set for content cut by an ancestor that hides what goes past it. */
  cut?: { by: string; px: number; axis: 'width' | 'height' };
  brokenImage?: string;
  image: boolean;
  /** In the bar with the navigation, which may use the whole width. */
  inBar: boolean;
  /** What the ancestors that hide or scroll let through, absent when nothing does. */
  window?: Box;
}

export interface PageFacts {
  width: number;
  scrollWidth: number;
  elements: Fact[];
}

const problem = (
  rule: string,
  severity: Severity,
  id: string,
  message: string,
  fix: string,
): Problem => ({ rule, severity, id, message, fix });

const px = (value: number): string => `${String(Math.round(value))} px`;

function textClipped(fact: Fact): Problem[] {
  if (fact.clip === undefined) return [];
  const { axis, needs, has } = fact.clip;
  return [
    problem(
      'text-clipped',
      'error',
      fact.id,
      `text needs ${px(needs)} of ${axis}, has ${px(has)}`,
      axis === 'width'
        ? 'Let it wrap, give the box more width or shorten the text'
        : 'Let the box grow with its content or shorten the text',
    ),
  ];
}

function cutContent(fact: Fact): Problem[] {
  if (fact.cut === undefined) return [];
  const { by, px: amount, axis } = fact.cut;
  return [
    problem(
      'content-overflow',
      'error',
      fact.id,
      `${px(amount)} of its ${axis} are cut off by ${by === '' ? 'the frame' : by}`,
      'Make it fit, or let that container grow or scroll',
    ),
  ];
}

function pageOverflow({ width, scrollWidth, elements }: PageFacts): Problem[] {
  if (scrollWidth <= width + 1) return [];
  const widest = elements.find((fact) => fact.visible && right(fact.box) > width + 1);
  return [
    problem(
      'content-overflow',
      'error',
      widest?.id ?? elements[0]?.id ?? '',
      `the page is ${px(scrollWidth)} wide, the frame ${px(width)}: it scrolls sideways`,
      'Use max-width: 100%, flex-wrap or min-width: 0 so it fits the width',
    ),
  ];
}

const isThing = (fact: Fact): boolean =>
  fact.visible && (fact.textRects.length > 0 || fact.interactive || fact.image);

/** A control takes its whole box, a text only its lines; what is cut off takes no room. */
function areas(fact: Fact): Box[] {
  const whole = fact.interactive || fact.image ? [fact.box] : fact.textRects;
  const { window: seen } = fact;
  return seen === undefined ? whole : whole.map((area) => intersection(area, seen));
}

function isAbove(elements: readonly Fact[], ancestor: number, of: number): boolean {
  for (let at = elements[of]?.parent ?? -1; at >= 0; at = elements[at]?.parent ?? -1) {
    if (at === ancestor) return true;
  }
  return false;
}

/** A badge, or an icon inside a field, is placed over another on purpose. */
const placedInside = (a: Fact, b: Fact): boolean =>
  (a.positioned || b.positioned) && (contains(a.box, b.box) || contains(b.box, a.box));

const collide = (a: Box, b: Box): boolean => {
  const { w, h } = shared(a, b);
  return w > 2 && h > Math.max(2, Math.min(a.h, b.h) * 0.25);
};

function meant(a: Fact, b: Fact): boolean {
  const pictures =
    !a.interactive && !b.interactive && a.textRects.length + b.textRects.length === 0;
  return pictures || a.layer !== b.layer || sameBox(a.box, b.box) || placedInside(a, b);
}

function covered(a: Fact, b: Fact): boolean {
  return !meant(a, b) && areas(a).some((one) => areas(b).some((other) => collide(one, other)));
}

function overlaps({ elements }: PageFacts): Problem[] {
  const things = elements.map((fact, index) => ({ fact, index })).filter((t) => isThing(t.fact));
  const found: Problem[] = [];
  for (const [position, { fact: first, index: i }] of things.entries()) {
    for (const { fact: second, index: j } of things.slice(position + 1)) {
      if (!covered(first, second) || isAbove(elements, i, j) || isAbove(elements, j, i)) {
        continue;
      }
      const { w, h } = shared(first.box, second.box);
      found.push(
        problem(
          'overlap',
          'error',
          second.id,
          `covers or is covered by ${first.id} (${px(w)} x ${px(h)} shared)`,
          'Give them their own room: check margins, fixed heights and positions',
        ),
      );
    }
  }
  return found;
}

function contrastOf(fact: Fact): Problem[] {
  const paint = fact.paint;
  if (paint === undefined || fact.disabled || !fact.visible) return [];
  if ('unknown' in paint) {
    return paint.unknown === 'image'
      ? [
          problem(
            'contrast',
            'warning',
            fact.id,
            'text is over an image with nothing behind it',
            'Add a solid or translucent backdrop under the text',
          ),
        ]
      : [];
  }
  const large = fact.fontSize >= 24 || (fact.fontSize >= 18.66 && fact.fontWeight >= 700);
  const needed = large ? 3 : 4.5;
  const ratio = contrast(paint.text, paint.back);
  if (ratio >= needed) return [];
  return [
    problem(
      'contrast',
      'error',
      fact.id,
      `contrast ${ratio.toFixed(2)}:1 of ${hex(paint.text)} on ${hex(paint.back)}, needs ${String(needed)}:1`,
      'Use a darker or lighter text color, or change the background',
    ),
  ];
}

const reach = (fact: Fact): Box =>
  fact.labelBox === undefined ? fact.box : union(fact.box, fact.labelBox);

const isTarget = (fact: Fact): boolean => fact.visible && fact.interactive && !fact.disabled;

/** WCAG accepts a small target if a 24 px circle around it touches no other target. */
const hasRoom = (fact: Fact, targets: readonly Fact[]): boolean =>
  targets.every((other) => other === fact || !circleMeets(reach(fact), 24, reach(other)));

function touchTargets({ elements }: PageFacts, touch: boolean): Problem[] {
  const needed = touch ? 44 : 24;
  const targets = elements.filter(isTarget);
  return targets.flatMap((fact) => {
    const { w, h } = reach(fact);
    const small = Math.round(w) < needed || Math.round(h) < needed;
    if (!small || fact.inline || (!touch && hasRoom(fact, targets))) return [];
    const severity = touch && Math.min(w, h) < 24 ? 'error' : 'warning';
    const message = `target is ${String(Math.round(w))}x${String(Math.round(h))} px, needs ${String(needed)}x${String(needed)}`;
    return [
      problem(
        'touch-target',
        severity,
        fact.id,
        message,
        'Add padding or min-width and min-height',
      ),
    ];
  });
}

function emptiness(fact: Fact): Problem[] {
  if (!fact.visible || fact.field) return [];
  if (fact.interactive && fact.bare) {
    return [
      problem(
        'empty-element',
        'error',
        fact.id,
        'a control with nothing in it',
        'Give it a label or an icon with aria-label',
      ),
    ];
  }
  if ((fact.interactive || fact.image) && fact.name === '') {
    return [
      problem(
        'missing-name',
        'error',
        fact.id,
        `<${fact.tag}> has no accessible name`,
        fact.image
          ? 'Add alt text, or alt="" when it is decoration'
          : 'Add text or an aria-label attribute',
      ),
    ];
  }
  return [];
}

function labels(fact: Fact): Problem[] {
  if (!fact.visible || !fact.field || fact.name !== '') return [];
  return [
    problem(
      'missing-label',
      fact.hasPlaceholder ? 'warning' : 'error',
      fact.id,
      fact.hasPlaceholder ? 'only a placeholder says what the field is' : 'field has no label',
      'Wrap it in <label> with visible text, or add aria-label',
    ),
  ];
}

function headings({ elements }: PageFacts): Problem[] {
  let last = 0;
  return elements.flatMap((fact) => {
    if (!fact.visible || fact.heading === 0) return [];
    const previous = last;
    last = fact.heading;
    if (previous === 0 || fact.heading <= previous + 1) return [];
    return [
      problem(
        'heading-order',
        'warning',
        fact.id,
        `heading level ${String(fact.heading)} follows level ${String(previous)}`,
        `Use h${String(previous + 1)}, and a class for the size`,
      ),
    ];
  });
}

function images(fact: Fact): Problem[] {
  if (fact.brokenImage === undefined) return [];
  return [
    problem(
      'broken-image',
      'error',
      fact.id,
      `the image ${fact.brokenImage} does not load`,
      'Point src at a file in design/assets, such as assets/logo.svg',
    ),
  ];
}

function tiny(fact: Fact): Problem[] {
  if (!fact.visible || fact.text === '' || fact.fontSize >= 11) return [];
  return [
    problem(
      'tiny-text',
      'warning',
      fact.id,
      `text is ${String(Math.round(fact.fontSize * 10) / 10)} px, the smallest readable is 11 px`,
      'Set font-size to at least 11px',
    ),
  ];
}

const LONG = 5000;

const isLong = ({ iterations, duration, delay }: Moving): boolean =>
  iterations === -1 || delay + duration * iterations > LONG;

export function motionProblems(animations: readonly Moving[], honoured: boolean): Problem[] {
  if (honoured) return [];
  const moving = new Map(animations.filter(isLong).map((animation) => [animation.id, animation]));
  return [...moving.values()].map((animation) =>
    problem(
      'reduced-motion',
      'warning',
      animation.id,
      animation.iterations === -1
        ? `${animation.name} never stops`
        : `${animation.name} runs longer than 5 s`,
      'Add @media (prefers-reduced-motion: reduce) { ... { animation: none } }',
    ),
  );
}

/** The widest that the texts of a page may reach across a large monitor. */
const WIDEST = 1920;

/** A page whose texts go to both edges of a large monitor, with a hole between them. */
export function spreads({ width, elements }: PageFacts): Problem[] {
  const lines = elements
    .filter((fact) => fact.visible && !fact.inBar)
    .flatMap((fact) =>
      fact.textRects
        // What is cut moves on purpose, such as a band of running text.
        .filter((line) => fact.window === undefined || contains(fact.window, line))
        .map((line) => ({ id: fact.id, line })),
    );
  const from = Math.min(...lines.map(({ line }) => line.x));
  const last = lines.reduce<(typeof lines)[number] | undefined>(
    (far, one) => (far === undefined || right(one.line) > right(far.line) ? one : far),
    undefined,
  );
  if (last === undefined || right(last.line) - from <= WIDEST) return [];
  return [
    problem(
      'too-wide',
      'warning',
      last.id,
      `on a monitor of ${px(width)} the content spreads over ${px(right(last.line) - from)}`,
      'Let the backgrounds fill the width and put the content of every section in a centred container: max-width of about 1280px, margin-inline: auto',
    ),
  ];
}

/** 12 pt and 9 pt on paper, where a CSS pixel is 1/96 of an inch. */
const PAPER_BODY = 16;
const PAPER_SMALLEST = 12;

const points = (size: number): string => `${String(Math.round(size * 7.5) / 10)} pt`;

/** Text to print. It recommends one size for what is read in lines, once for the whole page. */
export function smallPrint({ elements }: PageFacts): Problem[] {
  const written = elements.filter((fact) => fact.visible && fact.text !== '');
  const bySize = [...written].sort((a, b) => a.fontSize - b.fontSize);
  const smallest = bySize[0];
  const smallBody = bySize.filter(
    ({ textRects, fontSize }) =>
      new Set(textRects.map(({ y }) => y)).size > 1 && fontSize < PAPER_BODY,
  );
  const body = smallBody[0];
  return [
    ...(smallest === undefined || smallest.fontSize >= PAPER_SMALLEST
      ? []
      : [
          problem(
            'small-print',
            'warning',
            smallest.id,
            `the smallest text is ${points(smallest.fontSize)}, hard to read on paper`,
            'Set captions and notes to 9 pt (12px) or more',
          ),
        ]),
    ...(body === undefined
      ? []
      : [
          problem(
            'small-print',
            'warning',
            body.id,
            `running text of ${points(body.fontSize)} (${String(smallBody.length)} in all under 12 pt)`,
            'Recommended: 12 pt (16px) for what is read in lines',
          ),
        ]),
  ];
}

const PER_ELEMENT = [textClipped, cutContent, contrastOf, emptiness, labels, images, tiny];

/** Everything wrong with the page, apart from motion. */
export function judge(page: PageFacts, touch: boolean): Problem[] {
  return [
    ...pageOverflow(page),
    ...page.elements.flatMap((fact) => PER_ELEMENT.flatMap((rule) => rule(fact))),
    ...overlaps(page),
    ...touchTargets(page, touch),
    ...headings(page),
  ];
}
