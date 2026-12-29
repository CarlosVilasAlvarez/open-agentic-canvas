import { create } from '../shared/dom.ts';
import { hostMessage, readBoardMessage } from '../shared/messages.ts';
import type { BoardEvent, FlowStep, HostCommand, Place, Transition } from '../shared/messages.ts';
import type { Content } from './source.ts';

/** One board of the prototype, in its own sandboxed page. */
export class Screen {
  readonly box = create('div', 'screen waiting');
  readonly board: string;
  /** How it came in. Going back plays it in reverse. */
  readonly transition: Transition;
  readonly ready: Promise<void>;
  readonly #content: Content;
  readonly #iframe = create('iframe');
  readonly #steps = new Map<number, (failure: string) => void>();
  #ids = 0;
  #becomeReady: () => void = () => undefined;

  constructor(
    board: string,
    title: string,
    content: Content,
    { transition, place }: { transition: Transition; place: Place },
  ) {
    this.board = board;
    this.transition = transition;
    this.#content = content;
    this.ready = new Promise((resolve) => {
      this.#becomeReady = resolve;
    });
    this.#iframe.setAttribute('sandbox', 'allow-scripts allow-forms');
    this.#iframe.name = place;
    this.#iframe.title = title;
    if ('url' in content) {
      this.#iframe.src = content.url;
    } else {
      this.#iframe.srcdoc = content.html;
    }
    this.box.append(this.#iframe);
  }

  /** Reads a message when it comes from this board, and handles what only concerns this screen. */
  read({ source, data }: MessageEvent<unknown>): BoardEvent | null {
    const message = source === this.#iframe.contentWindow ? readBoardMessage(data) : null;
    if (message?.type === 'ready') {
      this.#becomeReady();
      this.#finishAll();
    } else if (message?.type === 'done') {
      this.#steps.get(message.id)?.(message.ok ? '' : message.message);
      this.#steps.delete(message.id);
    }
    return message;
  }

  send(command: HostCommand): void {
    // The sandbox gives the board an opaque origin, which only '*' can address.
    this.#iframe.contentWindow?.postMessage(hostMessage(command), '*');
  }

  /** Does a step and returns why it failed, or nothing. */
  perform(step: FlowStep): Promise<string> {
    this.#ids += 1;
    const id = this.#ids;
    return new Promise((resolve) => {
      this.#steps.set(id, resolve);
      this.send({ type: 'do', id, step });
    });
  }

  show(): void {
    this.box.classList.remove('waiting', 'resting');
  }

  /** Leaves the screen out of sight, as it is, for when the person comes back. */
  rest(): void {
    this.box.classList.add('resting');
    this.send({ type: 'pause' });
    this.#finishAll();
  }

  close(): void {
    this.box.remove();
    this.#becomeReady();
    this.#finishAll();
  }

  /** Brings the screen to the newest build of its board. */
  async refresh(): Promise<void> {
    if (!('url' in this.#content)) {
      return;
    }
    const response = await fetch(this.#content.url);
    if (response.ok) {
      this.send({ type: 'update', html: await response.text() });
    }
  }

  /** The board left or loaded again: its steps will not answer. */
  #finishAll(): void {
    for (const finish of this.#steps.values()) {
      finish('');
    }
    this.#steps.clear();
  }
}
