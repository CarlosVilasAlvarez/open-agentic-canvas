// Keyboard shortcuts.

import type { Point } from './camera.ts';

export interface Shortcuts {
  zoomBy(factor: number): void;
  panBy(step: Point): void;
  fitAll(): void;
  actualSize(): void;
  turnPage(step: number): void;
  release(): void;
  toggleNote(): void;
  holdSpace(held: boolean): void;
}

const ZOOM_STEP = 1.25;
const PAN_PX = 80;

const KEYS: Record<string, (to: Shortcuts) => void> = {
  '+': (to) => {
    to.zoomBy(ZOOM_STEP);
  },
  '=': (to) => {
    to.zoomBy(ZOOM_STEP);
  },
  '-': (to) => {
    to.zoomBy(1 / ZOOM_STEP);
  },
  '0': (to) => {
    to.fitAll();
  },
  '1': (to) => {
    to.actualSize();
  },
  '[': (to) => {
    to.turnPage(-1);
  },
  ']': (to) => {
    to.turnPage(1);
  },
  ArrowLeft: (to) => {
    to.panBy({ x: PAN_PX, y: 0 });
  },
  ArrowRight: (to) => {
    to.panBy({ x: -PAN_PX, y: 0 });
  },
  ArrowUp: (to) => {
    to.panBy({ x: 0, y: PAN_PX });
  },
  ArrowDown: (to) => {
    to.panBy({ x: 0, y: -PAN_PX });
  },
  n: (to) => {
    to.toggleNote();
  },
  Escape: (to) => {
    to.release();
  },
};

export function bindKeys(shortcuts: Shortcuts): void {
  window.addEventListener('keydown', (event) => {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    // Whoever writes a note is not driving the canvas.
    if (event.target instanceof HTMLTextAreaElement && event.key !== 'Escape') return;
    // Space on a focused control keeps meaning "press it".
    if (
      event.key === ' ' &&
      !(event.target instanceof Element && event.target.closest('#bar, a, button'))
    ) {
      event.preventDefault();
      shortcuts.holdSpace(true);
      return;
    }
    const action = KEYS[event.key];
    if (action === undefined) return;
    event.preventDefault();
    action(shortcuts);
  });
  window.addEventListener('keyup', (event) => {
    if (event.key === ' ') shortcuts.holdSpace(false);
  });
  window.addEventListener('blur', () => {
    shortcuts.holdSpace(false);
  });
}
