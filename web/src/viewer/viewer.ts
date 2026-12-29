// Which page is shown and where the camera goes: the glue between the data, the stage and the bar.

import { type BoardMessage, readBoardMessage } from '../shared/messages.ts';
import { Bar } from './bar.ts';
import { type Camera, fit, type Insets, pan, type Point, type Rect, zoomAt } from './camera.ts';
import type { Canvas, FrameChange, Page } from './data.ts';
import { byId } from '../shared/dom.ts';
import type { FrameView } from './frame-view.ts';
import { Gestures } from './gestures.ts';
import { LABEL_ROOM } from './layout.ts';
import { see } from './visibility.ts';
import { recallCamera, recallPage, rememberCamera, rememberPage } from './memory.ts';
import { applyChanges, findFrame, frameOfBoard, pageOfFrame } from './model.ts';
import { playOnMonitor } from './monitor.ts';
import { Motion } from './motion.ts';
import { Notes, type NotesHost } from './notes.ts';
import { Stage } from './stage.ts';
import { hashName, resolveTarget, type Target } from './target.ts';

const INSETS: Insets = { top: 72, side: 32 };

export class Viewer {
  private canvas: Canvas | null = null;
  private pageId = '';
  /** Whether the camera has been set from real content of the current page. */
  private framed = false;
  /** The frame to make active as soon as it runs: where a prototype just navigated to. */
  private activateNext: string | null = null;
  private readonly trail: string[] = [];
  private readonly root = byId('stage', HTMLElement);
  private readonly empty = byId('empty', HTMLParagraphElement);
  private readonly bar: Bar;
  private readonly stage: Stage;
  private readonly motion: Motion;
  private readonly gestures: Gestures;
  private readonly notes: Notes;

  constructor() {
    const world = byId('world', HTMLDivElement);
    this.stage = new Stage(
      world,
      byId('labels', HTMLDivElement),
      () => {
        this.motion.refresh();
      },
      (frame) => void this.notes.choose(frame),
    );
    this.bar = new Bar({
      openPage: (id) => {
        this.openPage(id);
      },
      fitAll: () => {
        this.fitAll();
      },
      actualSize: () => {
        this.actualSize();
      },
    });
    this.motion = new Motion(
      this.stage,
      world,
      (camera) => {
        this.bar.showZoom(camera.zoom);
        this.notes.paint();
      },
      (camera) => {
        this.remember(camera);
      },
    );
    this.gestures = new Gestures(this.root, this.motion, {
      click: (id, at) => {
        if (this.notes.isPointing) void this.notes.write(id, at);
        else this.activate(id);
      },
      hover: (id) => {
        this.stage.hover(id);
      },
    });
    this.notes = new Notes(this.root, this.notesHost());
    this.watchWindow();
    this.watchTitles();
    playOnMonitor(byId('labels', HTMLDivElement));
  }

  setCanvas(canvas: Canvas): void {
    const first = this.canvas === null;
    this.canvas = canvas;
    const wanted = first ? recallPage(canvas.title) : this.pageId;
    const page = canvas.pages.find(({ id }) => id === wanted) ?? canvas.pages[0];
    if (first || page?.id !== this.pageId) {
      this.enterPage(page?.id ?? '');
      if (first) this.followHash();
    } else {
      this.redraw();
    }
  }

  applyFrames(changes: readonly FrameChange[]): void {
    if (this.canvas === null) return;
    this.canvas = applyChanges(this.canvas, changes);
    this.redraw();
  }

  /** Flies to a page, a frame or the frame of a "frame/element". */
  show(name: string): void {
    const target = this.canvas === null ? null : resolveTarget(this.canvas, name);
    if (target !== null) this.goTo(target);
  }

  setOffline(offline: boolean): void {
    byId('offline', HTMLParagraphElement).hidden = !offline;
  }

  zoomBy(factor: number): void {
    const { width, height } = this.motion.viewport;
    this.motion.set(zoomAt(this.motion.camera, { x: width / 2, y: height / 2 }, factor));
  }

  actualSize(): void {
    this.zoomBy(1 / this.motion.camera.zoom);
  }

  panBy({ x, y }: Point): void {
    this.motion.set(pan(this.motion.camera, x, y));
  }

  fitAll(): void {
    this.motion.fly(this.cameraFor(this.stage.layout.bounds));
  }

  turnPage(step: number): void {
    const pages = this.canvas?.pages ?? [];
    const next = pages[pages.findIndex(({ id }) => id === this.pageId) + step];
    if (next !== undefined) this.openPage(next.id);
  }

  toggleNote(): void {
    this.notes.point(!this.notes.isPointing);
  }

  refetchNotes(): void {
    void this.notes.refetch();
  }

  release(): void {
    this.bar.closeMenu();
    if (this.notes.dismiss()) return;
    this.activate(null);
  }

  holdSpace(held: boolean): void {
    this.gestures.holdSpace(held);
  }

  private notesHost(): NotesHost {
    const { motion, stage } = this;
    return {
      get camera() {
        return motion.camera;
      },
      viewport: motion.viewport,
      placed: (frame) => stage.placed(frame),
      ask: async (frame, at) => (await stage.view(frame)?.ask(at)) ?? null,
      exists: (frame) => this.canvas !== null && findFrame(this.canvas, frame) !== undefined,
      show: (frame) => {
        this.show(frame);
      },
      noted: () => {
        this.bar.showNotes(this.notes.openCount, this.notes.entries());
        this.redraw();
      },
    };
  }

  private get page(): Page | undefined {
    return this.canvas?.pages.find(({ id }) => id === this.pageId);
  }

  private cameraFor(rect: Rect): Camera {
    return fit(rect, this.motion.viewport, INSETS);
  }

  private remember(camera: Camera): void {
    if (this.canvas !== null && this.framed) {
      rememberCamera(this.canvas.title, this.pageId, camera);
    }
  }

  private openPage(id: string): void {
    if (id === this.pageId) return;
    // A deep link left in the address would pull a reload back to it.
    history.replaceState(null, '', location.pathname + location.search);
    this.enterPage(id);
  }

  private enterPage(id: string): void {
    this.remember(this.motion.camera);
    this.pageId = id;
    this.framed = false;
    this.activate(null);
    if (this.canvas !== null) rememberPage(this.canvas.title, id);
    this.redraw();
  }

  private redraw(): void {
    if (this.canvas === null) return;
    this.stage.show(this.page, (section) => this.notes.chosenIn(section));
    this.bar.render(this.canvas, this.pageId);
    const hasFrames = this.stage.layout.frames.length > 0;
    this.empty.hidden = hasFrames;
    if (hasFrames && !this.framed) {
      this.framed = true;
      this.motion.place(this.lastCamera() ?? this.cameraFor(this.stage.layout.bounds));
    }
    this.motion.refresh();
  }

  /** Where the person left this page, unless nothing would be in sight there. */
  private lastCamera(): Camera | null {
    const stored = recallCamera(this.canvas?.title ?? '', this.pageId);
    if (stored === null) return null;
    const seen = see(this.stage.layout.frames, stored, this.motion.viewport);
    return seen.some(({ onScreen }) => onScreen) ? stored : null;
  }

  private followHash(): void {
    this.show(hashName(location.hash));
  }

  private goTo({ pageId, frameId, sectionId }: Target): void {
    this.openPage(pageId);
    if (frameId !== null) this.zoomToFrame(frameId);
    else if (sectionId === undefined) this.fitAll();
    else this.zoomToSection(sectionId);
  }

  private zoomToSection(id: string): void {
    const section = this.page?.sections.find((one) => one.id === id);
    const frames = section?.frames.flatMap(({ id }) => this.stage.placed(id) ?? []) ?? [];
    const heading = this.stage.layout.sections.find((one) => one.id === id);
    if (heading === undefined || frames.length === 0) return;
    const right = Math.max(...frames.map(({ x, width }) => x + width));
    const bottom = Math.max(...frames.map(({ y, height }) => y + height));
    const { left: x, top: y } = heading;
    this.motion.fly(this.cameraFor({ x, y, width: right - x, height: bottom - y }));
  }

  private zoomToFrame(id: string): void {
    const frame = this.stage.placed(id);
    if (frame === undefined) return;
    const titled = { ...frame, y: frame.y - LABEL_ROOM, height: frame.height + LABEL_ROOM };
    this.motion.fly(this.cameraFor(titled));
  }

  private activate(id: string | null): void {
    this.activateNext = null;
    this.stage.activate(id, this.motion.camera.zoom);
  }

  /** A prototype navigated: go to the frame that shows its destination, if there is one. */
  private travel(frameId: string): void {
    const page = this.canvas === null ? undefined : pageOfFrame(this.canvas, frameId);
    if (page === undefined) return;
    this.goTo({ pageId: page.id, frameId });
    if (!this.stage.activate(frameId, this.motion.camera.zoom)) this.activateNext = frameId;
  }

  private heard(view: FrameView, message: BoardMessage): void {
    if (message.type === 'ready') {
      view.markReady();
      this.resize(view, message.height);
      if (this.activateNext === view.frame.id) this.activate(view.frame.id);
    } else if (message.type === 'height') {
      this.resize(view, message.height);
    } else if (message.type === 'at') {
      view.answered(message.id, message);
    } else if (message.type === 'go') {
      this.follow(view.frame.id, message.board);
    } else if (message.type === 'back') {
      const previous = this.trail.pop();
      if (previous !== undefined) this.travel(previous);
    }
  }

  private follow(from: string, board: string): void {
    if (this.canvas === null) return;
    const to = frameOfBoard(this.canvas, board, this.pageId);
    if (to === undefined) return;
    this.trail.push(from);
    this.travel(to.id);
  }

  private resize(view: FrameView, height: number): void {
    const frame = this.canvas === null ? undefined : findFrame(this.canvas, view.frame.id);
    if (!frame?.auto || frame.height === height) return;
    this.applyFrames([{ id: frame.id, hash: frame.hash, height }]);
  }

  private watchWindow(): void {
    new ResizeObserver(() => {
      this.motion.viewport.width = this.root.clientWidth;
      this.motion.viewport.height = this.root.clientHeight;
      this.motion.refresh();
    }).observe(this.root);
    window.addEventListener('hashchange', () => {
      this.followHash();
    });
    window.addEventListener('message', (event) => {
      const view = event.source === null ? undefined : this.stage.viewOf(event.source);
      const message = readBoardMessage(event.data);
      if (view !== undefined && message !== null) this.heard(view, message);
    });
  }

  private watchTitles(): void {
    const labels = byId('labels', HTMLDivElement);
    const labelId = (target: EventTarget | null): string | null =>
      target instanceof HTMLElement ? (target.parentElement?.dataset.id ?? null) : null;
    const titleId = (target: EventTarget | null): string | null =>
      target instanceof HTMLButtonElement && target.className === 'name' ? labelId(target) : null;
    const zoomOn = (event: Event): void => {
      const id = titleId(event.target);
      if (id !== null) this.zoomToFrame(id);
    };
    labels.addEventListener('dblclick', zoomOn);
    labels.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' && titleId(event.target) !== null) {
        event.preventDefault();
        zoomOn(event);
      }
    });
    // Keyboard focus only: a mouse press would move the title away before the double click.
    labels.addEventListener('focusin', (event) => {
      const id = labelId(event.target);
      if (
        id !== null &&
        event.target instanceof Element &&
        event.target.matches(':focus-visible')
      ) {
        this.bringIntoView(id);
      }
    });
  }

  private bringIntoView(id: string): void {
    const frame = this.stage.placed(id);
    if (frame === undefined) return;
    const { x, y, zoom } = this.motion.camera;
    const left = frame.x * zoom + x;
    const top = frame.y * zoom + y;
    const { width, height } = this.motion.viewport;
    const visible =
      left >= 0 && top >= INSETS.top && left + frame.width * zoom <= width && top <= height / 2;
    if (!visible) this.zoomToFrame(id);
  }
}
