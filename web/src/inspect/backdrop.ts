// What is painted behind a text, as layers that color.ts composes.
import { CLEAR, compose, parseColor } from './color.ts';
import type { Color, Layer, Painted } from './color.ts';
import type { Box } from './types.ts';

let canvas: CanvasRenderingContext2D | null = null;

/** Any CSS color: the usual forms are read, the others painted on a canvas and read back. */
export function color(value: string): Color {
  const parsed = parseColor(value);
  if (parsed !== null) return parsed;
  canvas ??= document.createElement('canvas').getContext('2d', { willReadFrequently: true });
  if (canvas === null) return CLEAR;
  canvas.clearRect(0, 0, 1, 1);
  canvas.fillStyle = value;
  canvas.fillRect(0, 0, 1, 1);
  const [r = 0, g = 0, b = 0, a = 0] = canvas.getImageData(0, 0, 1, 1).data;
  return { r, g, b, a: a / 255 };
}

function imageOf(element: Element, style: CSSStyleDeclaration): Layer['image'] {
  if (element.matches('img, video, canvas, image')) return 'image';
  const background = style.backgroundImage;
  if (background === 'none') return 'none';
  return background.includes('url(') ? 'image' : 'gradient';
}

function opacityOf(element: Element): number {
  let opacity = 1;
  for (let up: Element | null = element; up !== null; up = up.parentElement) {
    opacity *= Number(getComputedStyle(up).opacity);
  }
  return opacity;
}

function layer(element: Element, text: Element): Layer {
  const style = getComputedStyle(element);
  const holdsText = element.contains(text);
  return {
    color: color(style.backgroundColor),
    image: imageOf(element, style),
    opacity: holdsText ? Number(style.opacity) : opacityOf(element),
    holdsText,
  };
}

const ancestry = (element: Element): Element[] => {
  const chain: Element[] = [];
  for (let up: Element | null = element; up !== null; up = up.parentElement) chain.push(up);
  return chain;
};

/**
 * The elements from the text downwards, in paint order. A point can only be asked about inside the
 * viewport, so the page is scrolled there; where the text cannot be hit, its ancestors stand in.
 */
function stack(element: Element, at: Box): Element[] {
  scrollTo(at.x + at.w / 2 - innerWidth / 2, at.y + at.h / 2 - innerHeight / 2);
  const hit = document.elementsFromPoint(at.x + at.w / 2 - scrollX, at.y + at.h / 2 - scrollY);
  const from = hit.indexOf(element);
  if (from < 0) return ancestry(element);
  const below = hit.slice(from);
  return [...below, ...ancestry(element).filter((up) => !below.includes(up))];
}

export function paintOf(element: Element, line: Box): Painted {
  const style = getComputedStyle(element);
  const clipped = style.getPropertyValue('background-clip').includes('text');
  if (clipped) return { unknown: 'gradient' };
  const layers = stack(element, line).map((under) => layer(under, element));
  return compose(color(style.color), layers);
}
