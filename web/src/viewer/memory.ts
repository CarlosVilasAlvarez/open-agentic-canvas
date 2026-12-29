// Where the person was, kept for the tab: the page and the camera of each page.

import { type Camera, isCamera } from './camera.ts';

const key = (name: string): string => `oac:${name}`;

export function rememberPage(canvas: string, pageId: string): void {
  sessionStorage.setItem(key(canvas), pageId);
}

export function recallPage(canvas: string): string | null {
  return sessionStorage.getItem(key(canvas));
}

export function rememberCamera(canvas: string, pageId: string, camera: Camera): void {
  sessionStorage.setItem(key(`${canvas}:${pageId}`), JSON.stringify(camera));
}

export function recallCamera(canvas: string, pageId: string): Camera | null {
  const stored: unknown = JSON.parse(sessionStorage.getItem(key(`${canvas}:${pageId}`)) ?? 'null');
  return isCamera(stored) ? stored : null;
}
