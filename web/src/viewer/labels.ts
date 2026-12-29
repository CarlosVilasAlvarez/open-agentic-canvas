// Frame titles with their links to play, in a screen-space layer so they keep their size at any zoom.
// Every frame has one in the document, in reading order, so Tab reaches them all; those far away are
// parked. Too far out for titles, the frame under the pointer still shows its Play button.

import type { Camera, Rect } from './camera.ts';
import { toScreen } from './camera.ts';
import type { Frame } from './data.ts';
import { create } from '../shared/dom.ts';
import type { PlacedFrame } from './layout.ts';
import { fullUrl } from './monitor.ts';

/** Narrower frames than this on screen have no room for a title. */
const TINY_PX = 56;
/** Further out, titles would cover the section headings. */
export const MIN_ZOOM_WITH_TITLES = 0.25;
const PARKED = 'translate3d(-30000px, 0, 0)';

export class Labels {
  private readonly labels = new Map<string, Label>();
  private placedAt: Camera | null = null;
  private hot: string | null = null;

  constructor(
    private readonly root: HTMLElement,
    private readonly choose: (frame: string) => void,
  ) {}

  /**
   * Creates, updates and orders one label per frame. The choices are the frames that the person may
   * pick, each with whether it is the picked one.
   */
  set(frames: readonly Frame[], choices: ReadonlyMap<string, boolean>): void {
    const ids = new Set(frames.map((frame) => frame.id));
    for (const [id, label] of this.labels) {
      if (ids.has(id)) continue;
      label.root.remove();
      this.labels.delete(id);
    }
    frames.forEach((frame, index) => {
      const label = this.labels.get(frame.id) ?? this.add(frame.id);
      describe(label, frame, choices.get(frame.id));
      // Only out-of-place labels move: moving one would take its focus away.
      const current = this.root.children[index];
      if (current !== label.root) this.root.insertBefore(label.root, current ?? null);
    });
    this.invalidate();
  }

  /** The next `paint` places every label again. */
  invalidate(): void {
    this.placedAt = null;
  }

  /**
   * While only panning, moves the whole layer; otherwise places the labels near the screen. Widths
   * need layout, so they are only fitted once the view is still.
   */
  paint(camera: Camera, frames: readonly PlacedFrame[], near: ReadonlySet<string>): void {
    const base = this.placedAt;
    if (base?.zoom === camera.zoom) {
      this.root.style.transform = `translate3d(${String(camera.x - base.x)}px, ${String(camera.y - base.y)}px, 0)`;
      return;
    }
    this.placedAt = camera;
    this.root.style.transform = '';
    const titled = camera.zoom >= MIN_ZOOM_WITH_TITLES;
    for (const frame of frames) {
      const screen = near.has(frame.id) ? toScreen(camera, frame) : null;
      const bare = screen === null || !titled || screen.width < TINY_PX;
      this.labels.get(frame.id)?.root.classList.toggle('bare', bare);
      this.move(frame.id, bare && frame.id !== this.hot ? null : screen);
    }
  }

  fitWidths(camera: Camera, frames: readonly PlacedFrame[], near: ReadonlySet<string>): void {
    for (const frame of frames) {
      const label = this.labels.get(frame.id);
      if (label !== undefined && near.has(frame.id)) {
        label.root.style.width = `${String(Math.round(frame.width * camera.zoom))}px`;
      }
    }
  }

  /** The frame under the pointer. Returns whether it is another one. */
  setHot(id: string | null): boolean {
    if (id === this.hot) return false;
    this.hot = id;
    this.invalidate();
    return true;
  }

  private move(id: string, screen: Rect | null): void {
    const style = this.labels.get(id)?.root.style;
    if (style === undefined) return;
    const transform =
      screen === null ? PARKED : `translate3d(${String(screen.x)}px, ${String(screen.y)}px, 0)`;
    if (style.transform !== transform) style.transform = transform;
  }

  private add(id: string): Label {
    const root = create('div', 'label');
    root.dataset.id = id;
    const name = create('button', 'name');
    name.type = 'button';
    const pick = create('button', 'choose');
    pick.type = 'button';
    pick.addEventListener('click', () => {
      this.choose(id);
    });
    const play = create('a');
    play.href = `/play/${encodeURIComponent(id)}`;
    const monitor = create('a', 'monitor');
    monitor.href = fullUrl(id);
    const past = create('a', 'past');
    past.href = `/history/${encodeURIComponent(id)}`;
    const size = create('span');
    root.append(play, monitor, name, pick, past, size);
    root.style.transform = PARKED;
    const label = { root, parts: { play, monitor, name, pick, past, size } };
    this.labels.set(id, label);
    return label;
  }
}

interface Parts {
  play: HTMLAnchorElement;
  monitor: HTMLAnchorElement;
  name: HTMLButtonElement;
  pick: HTMLButtonElement;
  past: HTMLAnchorElement;
  size: HTMLSpanElement;
}

interface Label {
  root: HTMLDivElement;
  parts: Parts;
}

function describe(
  { root: label, parts }: Label,
  frame: Frame,
  isChosen: boolean | undefined,
): void {
  const { play, monitor, name, pick, past, size } = parts;
  label.classList.toggle('offered', isChosen !== undefined);
  // Among variants the name matters more than the full screen, which gives way when there is no room.
  const before = isChosen === undefined ? play : pick;
  if (before.nextElementSibling !== monitor) before.after(monitor);
  pick.hidden = isChosen === undefined;
  pick.disabled = isChosen === true;
  name.textContent = frame.title || frame.id;
  name.title = name.textContent;
  pick.textContent = isChosen ? 'Chosen' : 'Choose';
  pick.setAttribute('aria-label', `${pick.textContent} ${name.textContent}`);
  size.textContent = `${String(frame.width)} × ${String(frame.height)}`;
  for (const [link, title] of [
    [play, `Play ${name.textContent}`],
    [monitor, `Play ${name.textContent} on the full screen`],
    [past, `How ${name.textContent} was before`],
  ] as const) {
    link.title = title;
    link.setAttribute('aria-label', title);
    // A frame that could not be built has nothing to play.
    link.hidden = frame.hash === '';
  }
}
