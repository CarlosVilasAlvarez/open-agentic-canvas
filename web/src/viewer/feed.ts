import type { Canvas, FrameChange } from './data.ts';

const RETRY_MS = 2000;

export interface FeedEvents {
  canvas(canvas: Canvas): void;
  frames(changes: FrameChange[]): void;
  show(target: string): void;
  notes(): void;
  offline(offline: boolean): void;
}

class CanvasRequestError extends Error {}

export class Feed {
  #fetching = false;
  #stale = false;
  #connected = false;
  readonly #events: FeedEvents;

  constructor(events: FeedEvents) {
    this.#events = events;
    void this.#refetch();
    this.#connect();
  }

  /** Requests made during a fetch are folded into one more. */
  async #refetch(): Promise<void> {
    this.#stale = true;
    if (this.#fetching) return;
    this.#fetching = true;
    while (this.#stale) {
      this.#stale = false;
      await this.#fetchOnce();
    }
    this.#fetching = false;
  }

  async #fetchOnce(): Promise<void> {
    try {
      const response = await fetch('/view/canvas');
      if (!response.ok) throw new CanvasRequestError(`/view/canvas: ${String(response.status)}`);
      this.#events.canvas((await response.json()) as Canvas);
      this.#events.notes();
      this.#events.offline(false);
    } catch (error) {
      const expected = [CanvasRequestError, TypeError, SyntaxError].some((k) => error instanceof k);
      if (!expected) throw error;
      this.#events.offline(true);
      window.setTimeout(() => void this.#refetch(), RETRY_MS);
    }
  }

  #connect(): void {
    const source = new EventSource('/view/events');
    source.addEventListener('open', () => {
      // Whatever happened while disconnected was missed.
      if (this.#connected) void this.#refetch();
      this.#connected = true;
    });
    source.addEventListener('canvas', () => void this.#refetch());
    source.addEventListener('frames', (event: MessageEvent<string>) => {
      this.#events.frames((JSON.parse(event.data) as { frames: FrameChange[] }).frames);
    });
    source.addEventListener('notes', () => {
      this.#events.notes();
    });
    source.addEventListener('show', (event: MessageEvent<string>) => {
      this.#events.show((JSON.parse(event.data) as { target: string }).target);
    });
    source.addEventListener('error', () => {
      this.#events.offline(true);
      // The browser reconnects by itself unless it gave up on the stream.
      if (source.readyState !== EventSource.CLOSED) return;
      this.#connected = true;
      window.setTimeout(() => {
        this.#connect();
      }, RETRY_MS);
    });
  }
}
