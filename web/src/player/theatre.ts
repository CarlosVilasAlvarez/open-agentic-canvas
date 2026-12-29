import type { BoardEvent, FlowStep, StateValue, Transition } from '../shared/messages.ts';
import type { Stage } from './director.ts';
import { isHandheld } from './fit.ts';
import type { Movement } from './movement.ts';
import type { Playable } from './playable.ts';
import type { Pointer } from './pointer.ts';
import { Screen } from './screen.ts';
import type { Content, Source } from './source.ts';
import { cross } from './transitions.ts';

const ARRIVAL_LIMIT = 5000;
/** The screens kept for going back. A prototype can go round for ever. */
const MOST_SCREENS = 8;

/**
 * A board in a frame that was out of sight learns that it can be seen with the next picture that
 * is drawn. A step sent before that finds nothing visible.
 */
const drawn = (): Promise<unknown> =>
  new Promise((resolve) => {
    requestAnimationFrame(() => requestAnimationFrame(resolve));
  });

/** What the person does, for the player to follow. */
export interface Audience {
  /** The first screen can be seen. */
  arrived(): void;
  touched(): void;
  key(key: string): void;
  error(message: string): void;
}

/** The screens of a prototype, stacked in the order they were opened. */
export class Theatre implements Stage {
  readonly #playable: Playable;
  readonly #device: HTMLElement;
  readonly #movement: Movement;
  readonly #pointer: Pointer;
  readonly #source: Source;
  readonly #audience: Audience;
  #screens: Screen[] = [];
  #app: Record<string, StateValue> = {};
  /** Screens of before a restart, in sight until the first one is ready. */
  #leaving: Screen[] = [];
  #rate = 1;
  #isPaused = false;
  /** The navigation under way. Screens change one after another. */
  #moving: Promise<void> = Promise.resolve();

  constructor(
    playable: Playable,
    device: HTMLElement,
    tools: { movement: Movement; pointer: Pointer; source: Source },
    audience: Audience,
  ) {
    this.#playable = playable;
    this.#device = device;
    this.#movement = tools.movement;
    this.#pointer = tools.pointer;
    this.#source = tools.source;
    this.#audience = audience;
    window.addEventListener('message', (event: MessageEvent<unknown>) => {
      for (const screen of this.#screens) {
        const message = screen.read(event);
        if (message !== null) {
          this.#hear(screen, message);
        }
      }
    });
  }

  get #top(): Screen | undefined {
    return this.#screens.at(-1);
  }

  /** Starts again from the first screen, without anything left of before. */
  async restart(): Promise<void> {
    this.#leaving.push(...this.#screens);
    this.#app = {};
    this.#pointer.hide();
    const { start, board } = this.#playable;
    const first = this.#load(board, this.#source.board(this.#playable, start, true), 'none');
    this.#screens = [first];
    this.#moving = this.#arrive(first).then(() => {
      if (this.#leaving.includes(first)) {
        return;
      }
      this.#audience.arrived();
      for (const screen of this.#leaving.splice(0)) {
        screen.close();
      }
    });
    await this.#moving;
  }

  /** Does a step and returns why it failed, or nothing. */
  async perform(step: FlowStep): Promise<string> {
    await this.#moving;
    const { go, expect = '' } = step;
    if (go !== undefined) {
      return this.#go(go, 'fade');
    }
    if (Object.hasOwn(this.#playable.boards, expect)) {
      return this.#expectBoard(expect);
    }
    const failure = (await this.#top?.perform(step)) ?? '';
    await this.#moving;
    return failure;
  }

  pause(): void {
    this.#isPaused = true;
    this.#movement.pause();
    this.#top?.send({ type: 'pause' });
  }

  resume(): void {
    this.#isPaused = false;
    this.#movement.resume();
    this.#top?.send({ type: 'resume' });
  }

  setRate(rate: number): void {
    this.#rate = rate;
    this.#movement.setRate(rate);
    this.#top?.send({ type: 'speed', rate });
  }

  leavePointer(): void {
    this.#pointer.hide();
  }

  refresh(): void {
    for (const screen of this.#screens) {
      void screen.refresh();
    }
  }

  #load(board: string, content: Content, transition: Transition): Screen {
    const title = this.#playable.boards[board] ?? board;
    const screen = new Screen(board, title, content, {
      transition,
      place: isHandheld(this.#playable) ? 'hand' : 'window',
    });
    this.#device.append(screen.box);
    return screen;
  }

  async #arrive(screen: Screen): Promise<void> {
    await screen.ready;
    this.#prepare(screen);
    screen.show();
    await drawn();
  }

  /** Brings a screen to the time and the shared state of the prototype. */
  #prepare(screen: Screen): void {
    screen.send({ type: 'speed', rate: this.#rate });
    if (Object.keys(this.#app).length > 0) {
      screen.send({ type: 'app', values: this.#app });
    }
    if (this.#isPaused || screen !== this.#top) {
      screen.send({ type: 'pause' });
    }
  }

  async #go(board: string, transition: Transition): Promise<string> {
    if (!Object.hasOwn(this.#playable.boards, board)) {
      return `There is no board "${board}" to go to`;
    }
    await this.#move(() => this.#open(board, transition));
    return '';
  }

  /** Navigates after what is under way, unless the prototype starts again before. */
  #move(navigate: () => Promise<void>): Promise<void> {
    const [first] = this.#screens;
    this.#moving = this.#moving.then(() =>
      first !== undefined && this.#leaving.includes(first) ? undefined : navigate(),
    );
    return this.#moving;
  }

  async #open(board: string, transition: Transition): Promise<void> {
    const under = this.#top;
    const content = this.#source.board(this.#playable, board, false);
    const over = this.#load(board, content, transition);
    this.#screens.push(over);
    await this.#arrive(over);
    if (under !== undefined) {
      await cross(this.#movement, { over: over.box, under: under.box }, transition, false);
      under.rest();
    }
    if (this.#screens.length > MOST_SCREENS) {
      this.#screens.shift()?.close();
    }
  }

  async #back(): Promise<void> {
    const over = this.#screens.pop();
    const under = this.#top;
    if (over === undefined || under === undefined) {
      if (over !== undefined) {
        this.#screens.push(over);
      }
      return;
    }
    under.send({ type: 'resume' });
    await this.#arrive(under);
    await cross(this.#movement, { over: over.box, under: under.box }, over.transition, true);
    over.close();
  }

  async #expectBoard(board: string): Promise<string> {
    const end = performance.now() + ARRIVAL_LIMIT;
    while (this.#top?.board !== board) {
      if (performance.now() > end) {
        return `Expected the board "${board}", but "${this.#top?.board ?? ''}" is open`;
      }
      await new Promise((resolve) => setTimeout(resolve, 30));
    }
    await this.#moving;
    return '';
  }

  #hear(screen: Screen, message: BoardEvent): void {
    switch (message.type) {
      case 'ready':
        // Also when the board loads again because its scripts changed.
        this.#prepare(screen);
        break;
      case 'go':
        // Only the screen in front can move the prototype: a covered one may still run a timer.
        if (screen === this.#top) {
          void this.#go(message.board, message.transition).then((failure) => {
            if (failure !== '') this.#audience.error(failure);
          });
        }
        break;
      case 'back':
        void this.#move(() => this.#back());
        break;
      case 'app':
        this.#app = message.values;
        break;
      case 'pointer':
        void this.#pointer.moveTo(message.x, message.y);
        break;
      case 'touched':
        this.#audience.touched();
        break;
      case 'key':
        this.#audience.key(message.key);
        break;
      case 'error':
        this.#audience.error(message.message);
        break;
      default:
    }
  }
}
