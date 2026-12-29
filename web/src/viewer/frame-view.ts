// One frame on the canvas: its box, its picture and, while live, its iframe.

import { type HostCommand, hostMessage } from '../shared/messages.ts';
import type { Point, Rect } from './camera.ts';
import type { Frame } from './data.ts';
import { create } from '../shared/dom.ts';
import type { LiveState } from './live.ts';
import type { Marked } from './pointing.ts';
import { type Picture, type PictureRequest, type PictureState, thumbUrl } from './thumbs.ts';

/** A board that takes longer to answer than this is busy: the place alone has to do. */
const ANSWER_MS = 600;

const renderUrl = (id: string): string => `/render/${encodeURIComponent(id)}`;

export class FrameView implements PictureState {
  readonly box = create('div', 'frame');
  frame: Frame;
  has: Picture | null = null;
  failed: string | null = null;
  live: LiveState | null = null;
  /** A picture is on its way. */
  fetching = false;
  private picture: HTMLImageElement | null = null;
  private iframe: HTMLIFrameElement | null = null;
  private ready = false;
  private asked = 0;
  private readonly questions = new Map<number, (marked: Marked) => void>();

  constructor(frame: Frame) {
    this.frame = frame;
    this.box.dataset.id = frame.id;
  }

  get hash(): string {
    return this.frame.hash;
  }

  /** No picture is wanted while one is on its way or a ready iframe covers it. */
  get loading(): boolean {
    return this.fetching || this.ready;
  }

  get isReady(): boolean {
    return this.ready;
  }

  update(frame: Frame): void {
    const changed = frame.hash !== this.frame.hash;
    this.frame = frame;
    if (changed && this.iframe !== null) void this.refresh(this.iframe);
  }

  place({ x, y, width, height }: Rect): void {
    const style = this.box.style;
    style.left = `${String(x)}px`;
    style.top = `${String(y)}px`;
    style.width = `${String(width)}px`;
    style.height = `${String(height)}px`;
  }

  /** Loads a picture and swaps it in once decoded, so the old one never flashes away. */
  async load(request: PictureRequest): Promise<void> {
    this.fetching = true;
    const image = new Image();
    image.alt = '';
    image.src = thumbUrl(request);
    try {
      await image.decode();
      if (this.picture === null) this.box.prepend(image);
      else this.picture.replaceWith(image);
      this.picture = image;
      this.has = { hash: request.hash, width: request.width };
    } catch (error) {
      // No browser on the server, or the build is gone: the frame is shown live instead.
      if (!(error instanceof DOMException)) throw error;
      this.failed = request.hash;
    } finally {
      this.fetching = false;
    }
  }

  mount(): void {
    const iframe = create('iframe');
    iframe.setAttribute('sandbox', 'allow-scripts allow-forms');
    iframe.title = this.frame.title || this.frame.id;
    iframe.tabIndex = -1;
    iframe.src = renderUrl(this.frame.id);
    this.iframe = iframe;
    this.live = { paused: false, offSince: null };
    this.box.append(iframe);
    this.box.classList.add('loading');
  }

  drop(): void {
    this.iframe?.remove();
    this.iframe = null;
    this.live = null;
    this.ready = false;
    this.box.classList.remove('ready', 'active', 'loading');
  }

  pause(now: number): void {
    if (this.live === null) return;
    this.live = { paused: true, offSince: this.live.offSince ?? now };
    this.send({ type: 'pause' });
  }

  resume(): void {
    if (this.live === null) return;
    this.live = { paused: false, offSince: null };
    this.send({ type: 'resume' });
  }

  markReady(): void {
    this.ready = true;
    this.box.classList.add('ready');
    this.box.classList.remove('loading');
    if (this.live?.paused) this.send({ type: 'pause' });
  }

  /** What is at a place of the board, or null while it does not run. */
  async ask(at: Point): Promise<Marked | null> {
    if (!this.ready) return null;
    const id = ++this.asked;
    const answer = new Promise<Marked>((resolve) => this.questions.set(id, resolve));
    this.send({ type: 'at', id, ...at });
    const late = new Promise<null>((resolve) => window.setTimeout(resolve, ANSWER_MS, null));
    const marked = await Promise.race([answer, late]);
    this.questions.delete(id);
    return marked;
  }

  answered(id: number, marked: Marked): void {
    this.questions.get(id)?.(marked);
  }

  owns(source: MessageEventSource): boolean {
    return this.iframe?.contentWindow === source;
  }

  private send(command: HostCommand): void {
    // The sandbox gives the board an opaque origin, which only '*' can address.
    this.iframe?.contentWindow?.postMessage(hostMessage(command), '*');
  }

  /** Brings a live board to the new build without reloading it, or reloads it if that fails. */
  private async refresh(iframe: HTMLIFrameElement): Promise<void> {
    const hash = this.frame.hash;
    const html = this.ready ? await fetchBuild(this.frame.id) : null;
    if (iframe !== this.iframe || hash !== this.frame.hash) return;
    if (html === null) iframe.src = renderUrl(this.frame.id);
    else this.send({ type: 'update', html });
  }
}

async function fetchBuild(id: string): Promise<string | null> {
  try {
    const response = await fetch(renderUrl(id));
    return response.ok ? await response.text() : null;
  } catch (error) {
    if (!(error instanceof TypeError)) throw error;
    return null;
  }
}
