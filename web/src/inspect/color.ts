// Colors, alpha compositing and the WCAG contrast ratio.

/** Channels from 0 to 255, alpha from 0 to 1. */
export interface Color {
  r: number;
  g: number;
  b: number;
  a: number;
}

export const WHITE: Color = { r: 255, g: 255, b: 255, a: 1 };
export const CLEAR: Color = { r: 0, g: 0, b: 0, a: 0 };

const RGB = /^rgba?\(\s*([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)$/;
const SRGB = /^color\(srgb\s+([\d.e-]+)\s+([\d.e-]+)\s+([\d.e-]+)(?:\s*\/\s*([\d.]+%?))?\)$/;

const alpha = (text: string | undefined): number => {
  if (text === undefined) return 1;
  return text.endsWith('%') ? Number(text.slice(0, -1)) / 100 : Number(text);
};

/** Reads the forms a computed color usually takes, null for the others. */
export function parseColor(value: string): Color | null {
  if (value === 'transparent') return CLEAR;
  const rgb = RGB.exec(value);
  const match = rgb ?? SRGB.exec(value);
  if (match === null) return null;
  const scale = rgb === null ? 255 : 1;
  return {
    r: Number(match[1]) * scale,
    g: Number(match[2]) * scale,
    b: Number(match[3]) * scale,
    a: alpha(match[4]),
  };
}

export function over(top: Color, below: Color): Color {
  const a = top.a + below.a * (1 - top.a);
  if (a === 0) return CLEAR;
  const mix = (upper: number, lower: number): number =>
    (upper * top.a + lower * below.a * (1 - top.a)) / a;
  return { r: mix(top.r, below.r), g: mix(top.g, below.g), b: mix(top.b, below.b), a };
}

/** Something painted under a text, from the text's own element outwards. */
export interface Layer {
  color: Color;
  image: 'none' | 'image' | 'gradient';
  /** The layer's own opacity when it holds the text, the one of all its ancestors when not. */
  opacity: number;
  holdsText: boolean;
}

export type Painted = { text: Color; back: Color } | { unknown: 'image' | 'gradient' };

const faded = (color: Color, opacity: number): Color => ({ ...color, a: color.a * opacity });

/**
 * The colors a reader sees for a text and behind it. An element that holds the text fades both as
 * one group, so its opacity applies after what is inside it has been composed.
 */
export function compose(text: Color, layers: readonly Layer[]): Painted {
  let front = text;
  let back = CLEAR;
  for (const layer of layers) {
    if (layer.image !== 'none' && back.a < 0.9) {
      return { unknown: layer.image };
    }
    const color = layer.holdsText ? layer.color : faded(layer.color, layer.opacity);
    front = over(front, color);
    back = over(back, color);
    if (layer.holdsText) {
      front = faded(front, layer.opacity);
      back = faded(back, layer.opacity);
    }
  }
  return { text: over(front, WHITE), back: over(back, WHITE) };
}

function luminance({ r, g, b }: Color): number {
  const linear = (channel: number): number => {
    const c = channel / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b);
}

export function contrast(a: Color, b: Color): number {
  const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (light + 0.05) / (dark + 0.05);
}

export function hex({ r, g, b }: Color): string {
  const two = (channel: number): string => Math.round(channel).toString(16).padStart(2, '0');
  return `#${two(r)}${two(g)}${two(b)}`;
}
