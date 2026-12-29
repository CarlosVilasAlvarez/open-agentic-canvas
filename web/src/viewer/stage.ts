// The world: section headings and frames. It decides what is in the document, what is loaded and
// what is live, from the camera alone, without ever reading layout.

import type { Camera, Size } from './camera.ts';
import type { Page, Section } from './data.ts';
import { create } from '../shared/dom.ts';
import { FrameView } from './frame-view.ts';
import { Labels } from './labels.ts';
import { type Layout, layoutPage, type PlacedFrame, type PlacedSection } from './layout.ts';
import { type LiveState, planLive } from './live.ts';
import { framesOf } from './model.ts';
import { pictureRequests } from './thumbs.ts';
import { see, type Seen } from './visibility.ts';

/** Above this many frames, only those near the screen stay in the document. */
const WINDOW_ABOVE = 60;
/** Pictures asked for at once, which leaves connections free for live frames. */
const MAX_LOADING = 4;

export class Stage {
  layout: Layout = layoutPage([]);
  private readonly views = new Map<string, FrameView>();
  private readonly labels: Labels;
  private headings: HTMLElement[] = [];
  private near = new Set<string>();
  private active: string | null = null;

  constructor(
    private readonly world: HTMLElement,
    labelRoot: HTMLElement,
    /** Something finished that may call for another survey. */
    private readonly changed: () => void,
    choose: (frame: string) => void,
  ) {
    this.labels = new Labels(labelRoot, choose);
  }

  /** Reconciles by id with the page to show: iframes of frames that stay are not remounted. */
  show(page: Page | undefined, chosenIn: (section: string) => string | undefined): void {
    this.layout = layoutPage(page?.sections ?? []);
    const frames = page === undefined ? [] : framesOf(page);
    const ids = new Set(frames.map((frame) => frame.id));
    for (const [id, view] of this.views) {
      if (ids.has(id)) continue;
      view.box.remove();
      view.drop();
      this.views.delete(id);
    }
    for (const frame of frames) {
      const view = this.views.get(frame.id);
      if (view === undefined) this.views.set(frame.id, new FrameView(frame));
      else view.update(frame);
    }
    for (const placed of this.layout.frames) this.views.get(placed.id)?.place(placed);
    for (const heading of this.headings) heading.remove();
    this.headings = this.layout.sections.map(heading);
    this.world.append(...this.headings);
    this.labels.set(frames, choicesOf(page?.sections ?? [], chosenIn));
  }

  view(id: string): FrameView | undefined {
    return this.views.get(id);
  }

  viewOf(source: MessageEventSource): FrameView | undefined {
    return [...this.views.values()].find((view) => view.owns(source));
  }

  placed(id: string): PlacedFrame | undefined {
    return this.layout.frames.find((frame) => frame.id === id);
  }

  /** One animation frame's worth of work: two transforms and the labels. */
  paint(camera: Camera): void {
    const { x, y, zoom } = camera;
    this.world.style.transform = `translate3d(${String(x)}px, ${String(y)}px, 0) scale(${String(zoom)})`;
    this.labels.paint(camera, this.layout.frames, this.near);
  }

  /** Releases the active frame and, if the given one is running, makes it the active one. */
  activate(id: string | null, zoom: number): boolean {
    if (this.active !== null) this.views.get(this.active)?.box.classList.remove('active');
    const view = id === null ? undefined : this.views.get(id);
    this.active = null;
    if (!view?.isReady) return false;
    this.active = view.frame.id;
    view.box.style.setProperty('--zoom', String(zoom));
    view.box.classList.add('active');
    return true;
  }

  hover(id: string | null): void {
    if (this.labels.setHot(id)) this.changed();
  }

  /** Returns when an off-screen iframe is next due to be dropped, or null. */
  survey(camera: Camera, viewport: Size, still: boolean): number | null {
    const seen = see(this.layout.frames, camera, viewport);
    this.window(seen);
    const nextDrop = this.runLive(seen, still);
    this.loadPictures(seen, still);
    if (still) {
      this.labels.invalidate();
      this.labels.fitWidths(camera, this.layout.frames, this.near);
      if (this.active !== null) this.activate(this.active, camera.zoom);
    }
    this.paint(camera);
    return nextDrop;
  }

  private window(seen: readonly Seen[]): void {
    const all = seen.length <= WINDOW_ABOVE;
    const near = new Set(seen.filter((one) => one.near).map((one) => one.id));
    if (near.size !== this.near.size || [...near].some((id) => !this.near.has(id))) {
      this.labels.invalidate();
    }
    this.near = near;
    for (const [id, view] of this.views) {
      const wanted = all || near.has(id) || view.live !== null;
      if (wanted && !view.box.isConnected) this.world.append(view.box);
      else if (!wanted) view.box.remove();
    }
  }

  private runLive(seen: readonly Seen[], still: boolean): number | null {
    const mounted = new Map<string, LiveState>();
    const pictureless = new Set<string>();
    for (const [id, view] of this.views) {
      if (view.live !== null) mounted.set(id, view.live);
      if (view.failed === view.hash) pictureless.add(id);
    }
    const now = performance.now();
    const plan = planLive({ seen, mounted, pictureless, still, now });
    for (const id of plan.drop) this.views.get(id)?.drop();
    for (const id of plan.pause) this.views.get(id)?.pause(now);
    for (const id of plan.resume) this.views.get(id)?.resume();
    for (const id of plan.mount) this.views.get(id)?.mount();
    return plan.nextDrop;
  }

  private loadPictures(seen: readonly Seen[], still: boolean): void {
    const requests = pictureRequests(seen, this.views, {
      pixelRatio: window.devicePixelRatio,
      still,
    });
    const busy = [...this.views.values()].filter((view) => view.fetching).length;
    for (const request of requests.slice(0, Math.max(0, MAX_LOADING - busy))) {
      void this.views.get(request.id)?.load(request).then(this.changed);
    }
  }
}

/** The frames to choose from, each with whether it is the chosen one. */
function choicesOf(
  sections: readonly Section[],
  chosenIn: (section: string) => string | undefined,
): Map<string, boolean> {
  const asking = sections.filter(({ choose }) => choose);
  return new Map(
    asking.flatMap(({ id, frames }) => {
      const chosen = chosenIn(id);
      return frames.map((frame) => [frame.id, frame.id === chosen]);
    }),
  );
}

function heading(section: PlacedSection): HTMLElement {
  const element = create('div', 'heading');
  element.style.left = `${String(section.left)}px`;
  element.style.top = `${String(section.top)}px`;
  const title = create('h2', '', section.title);
  if (section.choose) {
    const compare = create('a', '', 'Compare');
    compare.href = `/compare/${encodeURIComponent(section.id)}`;
    title.append(compare);
  }
  element.append(title);
  if (section.note !== '') {
    const note = create('p', '', section.note);
    note.style.width = `${String(section.noteWidth)}px`;
    element.append(note);
  }
  return element;
}
