// Camera math. A world point p is on screen at p * zoom + (x, y).

export interface Point {
  x: number;
  y: number;
}

export interface Size {
  width: number;
  height: number;
}

export type Rect = Point & Size;

export interface Camera extends Point {
  zoom: number;
}

export interface Insets {
  top: number;
  side: number;
}

export const MIN_ZOOM = 0.02;
export const MAX_ZOOM = 4;

const clampZoom = (zoom: number): number => Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, zoom));

export function pan(camera: Camera, dx: number, dy: number): Camera {
  return { x: camera.x + dx, y: camera.y + dy, zoom: camera.zoom };
}

/** Zooms by a factor keeping the world point under `at` where it is. */
export function zoomAt(camera: Camera, at: Point, factor: number): Camera {
  const zoom = clampZoom(camera.zoom * factor);
  const ratio = zoom / camera.zoom;
  return { x: at.x - (at.x - camera.x) * ratio, y: at.y - (at.y - camera.y) * ratio, zoom };
}

export function toScreen(camera: Camera, rect: Rect): Rect {
  return {
    x: rect.x * camera.zoom + camera.x,
    y: rect.y * camera.zoom + camera.y,
    width: rect.width * camera.zoom,
    height: rect.height * camera.zoom,
  };
}

/** The camera that centres a world rectangle in the viewport, no closer than `maxZoom`. */
export function fit(rect: Rect, viewport: Size, insets: Insets, maxZoom = 1): Camera {
  const width = Math.max(1, viewport.width - 2 * insets.side);
  const height = Math.max(1, viewport.height - insets.top - insets.side);
  const scale = Math.min(width / Math.max(1, rect.width), height / Math.max(1, rect.height));
  const zoom = clampZoom(Math.min(maxZoom, scale));
  return {
    x: insets.side + width / 2 - (rect.x + rect.width / 2) * zoom,
    y: insets.top + height / 2 - (rect.y + rect.height / 2) * zoom,
    zoom,
  };
}

export const easeInOut = (t: number): number =>
  t < 0.5 ? 4 * t * t * t : 1 - (-2 * t + 2) ** 3 / 2;

/**
 * The camera a fraction `t` of the way from one to another: zoom changes geometrically and the
 * world point at the centre of the screen moves in a straight line.
 */
export function between(from: Camera, to: Camera, t: number, viewport: Size): Camera {
  const half = { x: viewport.width / 2, y: viewport.height / 2 };
  const centre = (camera: Camera): Point => ({
    x: (half.x - camera.x) / camera.zoom,
    y: (half.y - camera.y) / camera.zoom,
  });
  const a = centre(from);
  const b = centre(to);
  const zoom = from.zoom * (to.zoom / from.zoom) ** t;
  return {
    x: half.x - (a.x + (b.x - a.x) * t) * zoom,
    y: half.y - (a.y + (b.y - a.y) * t) * zoom,
    zoom,
  };
}

export function isCamera(value: unknown): value is Camera {
  if (typeof value !== 'object' || value === null) return false;
  const { x, y, zoom } = value as Record<string, unknown>;
  return [x, y, zoom].every(Number.isFinite) && (zoom as number) > 0;
}
