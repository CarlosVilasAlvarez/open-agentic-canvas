// Turns the page into the plain data the rules judge.
import { paintOf, color } from './backdrop.ts';
import { addressed, boxOf, idOf, isVisible, ownText, parentsOf, textRects } from './dom.ts';
import { contains, intersection, shared } from './geometry.ts';
import { INTERACTIVE_ROLES, nameOf, roleOf } from './names.ts';
import type { Fact, PageFacts } from './rules.ts';
import type { Box } from './types.ts';

const HIDES = new Set(['hidden', 'clip']);
const BUTTONS = new Set(['button', 'hidden', 'image', 'reset', 'submit']);

const isField = (element: Element): boolean =>
  element.matches('select, textarea') ||
  (element instanceof HTMLInputElement && !BUTTONS.has(element.type));

const role = (element: Element): string =>
  roleOf(
    element.localName,
    element.getAttribute('type')?.toLowerCase() ?? '',
    element.getAttribute('role') ?? '',
    element.hasAttribute('href'),
  );

const isInteractive = (element: Element, as: string): boolean =>
  INTERACTIVE_ROLES.has(as) || element.matches('[data-on-click], input:not([type=hidden])');

function isInline(element: Element, style: CSSStyleDeclaration): boolean {
  const parent = element.parentElement;
  return style.display === 'inline' && parent !== null && ownText(parent) !== '';
}

const hasPseudo = (element: Element): boolean =>
  ['::before', '::after'].some(
    (pseudo) => !['none', 'normal'].includes(getComputedStyle(element, pseudo).content),
  );

const isBare = (element: Element, style: CSSStyleDeclaration): boolean =>
  element.children.length === 0 &&
  element.textContent.trim() === '' &&
  style.backgroundImage === 'none' &&
  !hasPseudo(element);

/** An ellipsis or a line clamp cuts on purpose. */
const truncates = (style: CSSStyleDeclaration): boolean =>
  style.textOverflow === 'ellipsis' ||
  !['', 'none'].includes(style.getPropertyValue('-webkit-line-clamp'));

function clipOf(element: Element, lines: Box[]): Fact['clip'] {
  const style = getComputedStyle(element);
  if (lines.length === 0 || truncates(style) || !(element instanceof HTMLElement)) return undefined;
  if (['auto', 'scroll'].includes(style.overflowX)) return undefined;
  const box = boxOf(element);
  const spill = Math.max(...lines.map((line) => line.x + line.w)) - (box.x + box.w);
  const widerThanBox = style.display !== 'inline' && spill > 1;
  const hidesWidth = HIDES.has(style.overflowX) && element.scrollWidth > element.clientWidth + 1;
  if (widerThanBox || hidesWidth) {
    const needs = Math.max(element.scrollWidth, box.w + spill);
    return { axis: 'width', needs, has: element.clientWidth || box.w };
  }
  if (HIDES.has(style.overflowY) && element.scrollHeight > element.clientHeight + 1) {
    return { axis: 'height', needs: element.scrollHeight, has: element.clientHeight };
  }
  return undefined;
}

/** Moved or floating things may be cut on purpose: carousels, drawers, decorations. */
const isPlaced = (style: CSSStyleDeclaration): boolean =>
  style.transform !== 'none' || ['absolute', 'fixed'].includes(style.position);

/** The nearest ancestor that hides what goes past it, and nothing that scrolls before it. */
function hider(element: Element): Element | null {
  for (let at = element; at.parentElement !== null; at = at.parentElement) {
    const style = getComputedStyle(at);
    if (isPlaced(style) || truncates(style)) return null;
    const up = at.parentElement;
    const overflow = getComputedStyle(up);
    const values = [overflow.overflowX, overflow.overflowY];
    if (values.some((value) => value === 'auto' || value === 'scroll')) return null;
    if (values.some((value) => HIDES.has(value)) && up !== document.documentElement) return up;
  }
  return null;
}

/** How much of an area its container does not let through, in the direction that loses most. */
function excess(outer: Box, area: Box): Pick<NonNullable<Fact['cut']>, 'axis' | 'px'> | null {
  const { w, h } = shared(outer, area);
  if (w <= 0 || h <= 0 || contains(outer, area, 1.5)) return null;
  const across = area.w - w;
  const down = area.h - h;
  return across >= down ? { px: across, axis: 'width' } : { px: down, axis: 'height' };
}

/** The body's own box says nothing about height: what hides there is the viewport. */
function outerBox(container: Element): Box | null {
  if (container !== document.body) return boxOf(container);
  if (!HIDES.has(getComputedStyle(container).overflowX)) return null;
  return { x: 0, y: 0, w: innerWidth, h: document.documentElement.scrollHeight };
}

const nameOfContainer = (container: Element): string =>
  container === document.body
    ? ''
    : (container.closest('[data-oid]')?.getAttribute('data-oid') ?? '');

function cutOf(element: Element, areas: Box[]): Fact['cut'] {
  const container = hider(element);
  const outer = container === null ? null : outerBox(container);
  if (container === null || outer === null || outer.w <= 1 || outer.h <= 1) return undefined;
  const lost = areas.map((area) => excess(outer, area)).find((found) => found !== null);
  return lost === undefined ? undefined : { by: nameOfContainer(container), ...lost };
}

/** The part of the page that hiding and scrolling ancestors leave to see. */
function windowOf(element: Element): Box | undefined {
  let seen: Box | undefined;
  for (let up = element.parentElement; up !== null && up !== document.body; up = up.parentElement) {
    const style = getComputedStyle(up);
    if ([style.overflowX, style.overflowY].some((value) => value !== 'visible')) {
      seen = seen === undefined ? boxOf(up) : intersection(seen, boxOf(up));
    }
  }
  return seen;
}

const isSurface = (element: Element, style: CSSStyleDeclaration): boolean =>
  element.matches('dialog, [role=dialog], [role=alertdialog], [aria-modal=true], [popover]') ||
  ['fixed', 'sticky'].includes(style.position) ||
  (style.position === 'absolute' && color(style.backgroundColor).a > 0.5);

function layerOf(element: Element): string {
  for (let up: Element | null = element; up !== null; up = up.parentElement) {
    if (isSurface(up, getComputedStyle(up))) return up.getAttribute('data-oid') ?? up.localName;
  }
  return '';
}

function headingLevel(element: Element, as: string): number {
  if (as !== 'heading') return 0;
  const tag = /^h([1-6])$/.exec(element.localName);
  return Number(element.getAttribute('aria-level') ?? tag?.[1] ?? 2);
}

function labelBoxOf(element: Element): Box | undefined {
  const label = (element as HTMLInputElement).labels?.[0];
  return label === undefined ? undefined : boxOf(label);
}

function brokenSource(element: Element): string | undefined {
  if (!(element instanceof HTMLImageElement) || !element.complete || element.naturalWidth > 0) {
    return undefined;
  }
  return element.getAttribute('src') ?? '(no src)';
}

function factOf(element: Element, parent: number): Fact {
  const style = getComputedStyle(element);
  const as = role(element);
  const text = ownText(element);
  const lines = textRects(element);
  const interactive = isInteractive(element, as);
  const visible = isVisible(element);
  const box = boxOf(element);
  const fact: Fact = {
    id: idOf(element),
    tag: element.localName,
    parent,
    box,
    textRects: lines,
    visible,
    text,
    name: nameOf(element, as),
    interactive,
    field: isField(element),
    disabled: element.closest(':disabled, [aria-disabled=true], [disabled]') !== null,
    inline: as === 'link' && isInline(element, style),
    bare: isBare(element, style),
    hasPlaceholder: element.hasAttribute('placeholder'),
    layer: layerOf(element),
    positioned: ['absolute', 'fixed'].includes(style.position),
    fontSize: parseFloat(style.fontSize),
    fontWeight: Number(style.fontWeight),
    heading: headingLevel(element, as),
    image: element.localName === 'img',
    inBar: element.closest('nav, header:has(nav)') !== null,
  };
  return { ...fact, ...geometryOf(element, fact) };
}

/** What takes comparing the element with its own box and with those around it. */
function geometryOf(element: Element, fact: Fact): Partial<Fact> {
  const areas = fact.interactive ? [fact.box] : fact.textRects;
  return {
    labelBox: fact.field ? labelBoxOf(element) : undefined,
    clip: fact.visible ? clipOf(element, fact.textRects) : undefined,
    cut: fact.visible ? cutOf(element, areas) : undefined,
    brokenImage: brokenSource(element),
    window: windowOf(element),
  };
}

export function readPage(): PageFacts {
  const elements = addressed();
  const parents = parentsOf(elements);
  const facts = elements.map((element, index) => factOf(element, parents[index] ?? -1));
  // Painting is read last: it scrolls the page to ask what is under each text.
  for (const [index, fact] of facts.entries()) {
    const element = elements[index];
    const line = fact.textRects[0];
    if (fact.visible && line !== undefined && element !== undefined) {
      fact.paint = paintOf(element, line);
    }
  }
  scrollTo(0, 0);
  const root = document.documentElement;
  return { width: root.clientWidth, scrollWidth: root.scrollWidth, elements: facts };
}
