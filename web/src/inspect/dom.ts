// Reading the page: the elements that have an address, where they are and what they say.
import type { Box } from './types.ts';

export const ADDRESS = 'data-oid';

export const addressed = (): Element[] => [...document.body.querySelectorAll(`[${ADDRESS}]`)];

export const idOf = (element: Element): string => element.getAttribute(ADDRESS) ?? '';

/** The index of the nearest ancestor that is in the list, -1 when there is none. */
export function parentsOf(elements: readonly Element[]): number[] {
  const index = new Map(elements.map((element, position) => [element, position]));
  return elements.map((element) => {
    for (let up = element.parentElement; up !== null; up = up.parentElement) {
      const at = index.get(up);
      if (at !== undefined) return at;
    }
    return -1;
  });
}

export const toBox = ({ x, y, width, height }: DOMRect): Box => ({
  x: x + scrollX,
  y: y + scrollY,
  w: width,
  h: height,
});

export const boxOf = (element: Element): Box => toBox(element.getBoundingClientRect());

const textNodes = (element: Element): Text[] =>
  [...element.childNodes].filter(
    (node): node is Text => node instanceof Text && node.data.trim() !== '',
  );

export const ownText = (element: Element): string =>
  textNodes(element)
    .map((node) => node.data)
    .join(' ')
    .replace(/\s+/g, ' ')
    .trim();

export function textRects(element: Element): Box[] {
  return textNodes(element).flatMap((node) => {
    const range = document.createRange();
    range.selectNodeContents(node);
    return [...range.getClientRects()].filter((rect) => rect.width > 0).map(toBox);
  });
}

export function isVisible(element: Element): boolean {
  const { width, height } = element.getBoundingClientRect();
  return (
    width > 1 &&
    height > 1 &&
    element.checkVisibility({ opacityProperty: true, visibilityProperty: true })
  );
}
