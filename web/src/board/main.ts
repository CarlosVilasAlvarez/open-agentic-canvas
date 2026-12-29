// The runtime inside every board. It is the first script of the document: it takes over the clock,
// then waits for `boot`, which the document calls when its body is complete and before the scripts
// of the design run.
import type { Value } from '../expression/values.ts';
import { keyOf, PLAYER_KEYS } from '../shared/messages.ts';
import type { BoardEvent, FlowStep, HostCommand, HostMessage, Place } from '../shared/messages.ts';
import { Board } from './board.ts';
import type { Boot } from './board.ts';
import { installClock } from './install-clock.ts';
import type { Values } from './state.ts';
import { TESTING, WATCHING } from './steps.ts';
import { ADDRESS, readTemplates } from './template.ts';
import { Touch } from './touch.ts';

const clock = installClock(window);
const isHosted = window.parent !== window;
/** Time runs this much faster while the server plays a flow. */
const TEST_RATE = 8;
/** A board without its fonts is better than none. */
const FONTS_LIMIT = 4000;
/** Time for the browser to draw with a font that has just arrived. */
const FRAMES = 40;
/** What the board asked from outside since the last step while no host was there, for tests. */
const unheard: BoardEvent[] = [];

function tell(event: BoardEvent): void {
  if (isHosted) {
    window.parent.postMessage({ oac: 1, ...event }, '*');
  } else {
    unheard.push(event);
  }
}

const messageOf = (error: unknown): string =>
  error instanceof Error ? error.message : String(error);

const readBoot = (root: ParentNode): Boot =>
  JSON.parse(root.querySelector('#oac-boot')?.textContent ?? '{}') as Boot;

const designScripts = (root: ParentNode): string =>
  [...root.querySelectorAll('script[data-design]')].map((script) => script.outerHTML).join('');

const heightNow = (): number => Math.ceil(document.documentElement.getBoundingClientRect().height);

/** Scripts are not part of the picture: drawing one again would run it again. */
function dropScripts(body: HTMLElement): void {
  for (const script of body.querySelectorAll('script')) {
    script.remove();
  }
}

function start(): void {
  dropScripts(document.body);
  const board = new Board(readBoot(document), clock, {
    go: (to, transition) => {
      tell({ type: 'go', board: to, transition });
    },
    back: () => {
      tell({ type: 'back' });
    },
    app: (values) => {
      tell({ type: 'app', values });
    },
    point: (x, y, kind) => {
      tell({ type: 'pointer', x, y, kind });
    },
    error: (message) => {
      tell({ type: 'error', message });
    },
  });
  expose(board);
  try {
    board.show();
  } catch (error) {
    tell({ type: 'error', message: messageOf(error) });
    throw error;
  } finally {
    document.documentElement.removeAttribute('data-oac-loading');
  }
  if (isHosted) {
    connect(board);
  } else {
    board.motion.appeared();
  }
}

/** What scripts of the design and the server's own browser can use. */
function expose(board: Board): void {
  const state = new Proxy<Values>(
    {},
    {
      get: (_, name) => board.read(String(name)),
      set: (_, name, value: Value) => {
        board.set({ [String(name)]: value });
        return true;
      },
    },
  );
  Object.assign(window, {
    oac: {
      state,
      /** Sets several values and draws once. */
      set: (values: Values) => {
        board.set(values);
      },
      go: (to: string, transition?: string) => {
        board.go(to, transition);
      },
      back: () => {
        board.back();
      },
      on: (name: string, listener: () => void) => {
        if (name === 'change') {
          board.onChange(listener);
        }
      },
    },
    __oac: {
      settle: () => {
        board.motion.settle();
      },
      movements: () => board.motion.all(),
      advance: (milliseconds: number) => {
        board.motion.advance(milliseconds);
      },
      setApp: (values: Values) => {
        board.setApp(values);
      },
      perform: async (step: FlowStep) => {
        board.motion.setRate(TEST_RATE);
        const failure = await board.perform(step, TESTING).then(() => '', messageOf);
        return { failure, events: unheard.splice(0) };
      },
    },
  });
}

/** The host is doing steps here. Keys then belong to the player, until a person takes over. */
let isDriven = false;

/** Tells the host that a person, not a step, used the board. */
function notice(event: Event): void {
  if (!event.isTrusted) {
    return;
  }
  if (isDriven && event instanceof KeyboardEvent && PLAYER_KEYS.includes(keyOf(event))) {
    event.preventDefault();
    event.stopImmediatePropagation();
    tell({ type: 'key', key: keyOf(event) });
    return;
  }
  isDriven = false;
  tell({ type: 'touched' });
}

function connect(board: Board): void {
  settleIn(window.name);
  window.addEventListener('message', ({ source, data }: MessageEvent<HostMessage>) => {
    if (source === window.parent) {
      obey(board, data);
    }
  });
  for (const kind of ['pointerdown', 'keydown', 'wheel']) {
    window.addEventListener(kind, notice, { capture: true, passive: false });
  }
  void announce(board);
}

/** Takes the scroll bars away where there are none, before anything is measured. */
function settleIn(place: string): void {
  if (place === ('hand' satisfies Place)) {
    new Touch(clock).start();
  } else if (place !== ('window' satisfies Place)) {
    const look = new CSSStyleSheet();
    look.replaceSync('html { scrollbar-width: none !important; }');
    document.adoptedStyleSheets.push(look);
  }
}

/**
 * Says that the board can be seen, once its fonts are in place: before that, its text has another
 * shape and its height is another. Nothing moves meanwhile, so no entrance is missed.
 */
async function announce(board: Board): Promise<void> {
  board.motion.pause();
  await Promise.race([fontsInPlace(), elapsed(FONTS_LIMIT)]);
  board.motion.resume();
  tell({ type: 'ready', board: board.name, height: heightNow() });
  new ResizeObserver(() => {
    tell({ type: 'height', height: heightNow() });
  }).observe(document.documentElement);
}

/** Text in one font can make the browser want another, so it is over when nothing moves any more. */
async function fontsInPlace(): Promise<void> {
  // Asking for the layout is what makes the browser want the fonts.
  let [before, now] = [NaN, heightNow()];
  while (document.fonts.size > 0 && (before !== now || document.fonts.status === 'loading')) {
    await document.fonts.ready;
    await elapsed(FRAMES);
    [before, now] = [now, heightNow()];
  }
}

/** Real time, while the clock of the board stands still. */
const elapsed = (milliseconds: number): Promise<void> =>
  new Promise((resolve) => {
    AbortSignal.timeout(milliseconds).addEventListener('abort', () => {
      resolve();
    });
  });

function obey(board: Board, command: HostCommand): void {
  switch (command.type) {
    case 'update':
      update(board, command.html);
      break;
    case 'pause':
      board.motion.pause();
      break;
    case 'resume':
      board.motion.resume();
      break;
    case 'speed':
      board.motion.setRate(command.rate);
      break;
    case 'set':
      board.set(command.values);
      break;
    case 'app':
      board.setApp(command.values);
      break;
    case 'at':
      tell({ type: 'at', id: command.id, ...elementAt(command.x, command.y) });
      break;
    case 'do':
      isDriven = true;
      board.perform(command.step, WATCHING).then(
        () => {
          tell({ type: 'done', id: command.id, ok: true, message: '' });
        },
        (error: unknown) => {
          tell({ type: 'done', id: command.id, ok: false, message: messageOf(error) });
        },
      );
  }
}

/** What is drawn at a place of the window, for a person who points at it. */
function elementAt(left: number, top: number) {
  const found = document.elementFromPoint(left, top)?.closest(`[${ADDRESS}]`);
  const { x, y, width, height } = found?.getBoundingClientRect() ?? new DOMRect();
  return { element: found?.getAttribute(ADDRESS) ?? '', x, y, width, height };
}

/** Takes a new build of the board without loading the page again, unless its scripts changed. */
function update(board: Board, html: string): void {
  const next = new DOMParser().parseFromString(html, 'text/html');
  if (designScripts(next) !== designScripts(document)) {
    location.reload();
    return;
  }
  const { theme = '' } = next.documentElement.dataset;
  document.documentElement.setAttribute('data-theme', theme);
  const styles = [...document.head.querySelectorAll('style')];
  for (const [index, style] of next.head.querySelectorAll('style').entries()) {
    const current = styles[index];
    if (current && current.textContent !== style.textContent) {
      current.textContent = style.textContent;
    }
  }
  const boot = readBoot(next);
  dropScripts(next.body);
  board.update(readTemplates(next.body), boot);
}

Object.assign(window, { oacBoot: start });
