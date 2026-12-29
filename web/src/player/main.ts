// The player: runs a flow by itself, and gives it to the person as soon as they touch it.
import { Clock } from '../shared/clock.ts';
import { byId, create } from '../shared/dom.ts';
import { keyOf, PLAYER_KEYS } from '../shared/messages.ts';
import type { FlowStep } from '../shared/messages.ts';
import { Curtain } from './curtain.ts';
import { Director } from './director.ts';
import type { Mode, Status } from './director.ts';
import { fitInPage, fitOnMonitor, fitToWidth, hasLiveWidth } from './fit.ts';
import { FullScreen, isInCanvas } from './full.ts';
import { Movement } from './movement.ts';
import { PlayableError } from './playable.ts';
import type { Playable } from './playable.ts';
import { Pointer } from './pointer.ts';
import { source } from './source.ts';
import { Theatre } from './theatre.ts';
import { LiveWidth } from './width.ts';

const device = byId('device', HTMLElement);
const stage = byId('stage', HTMLElement);
const caption = byId('caption', HTMLElement);

const PLAY_LABELS: Record<Mode, string> = {
  playing: 'Pause',
  paused: 'Play',
  taken: 'Continue',
  ended: 'Play again',
  failed: 'Try again',
};

function fit(playable: Playable, isFull: boolean, live: LiveWidth): void {
  const room = { width: stage.clientWidth, height: stage.clientHeight };
  const own = isFull ? fitOnMonitor : fitInPage;
  const fitted =
    live.chosen === undefined
      ? own(playable, room)
      : fitToWidth(live.chosen, playable, room, isFull);
  const { width, height } = fitted;
  const scale = live.heldScale ?? fitted.scale;
  live.place({ width, scale }, room.width);
  device.style.width = `${String(width)}px`;
  device.style.height = `${String(height)}px`;
  device.style.transform = `translate(-50%, -50%) scale(${String(scale)})`;
}

const describe = (step: FlowStep, position: number): string => {
  const [action, target] =
    Object.entries(step).find(([key]) => !['note', 'text'].includes(key)) ?? [];
  const doing = [action, typeof target === 'string' ? target : ''].join(' ').trim();
  return `${String(position + 1)}. ${step.note ?? doing}`;
};

function showSteps(steps: readonly FlowStep[], choose: (index: number) => void) {
  const buttons = steps.map((step, index) => {
    const button = create('button');
    button.type = 'button';
    button.title = describe(step, index);
    button.setAttribute('aria-label', button.title);
    button.addEventListener('click', () => {
      choose(index);
    });
    const item = create('li');
    item.append(button);
    byId('steps', HTMLOListElement).append(item);
    return button;
  });
  return (current: number): void => {
    for (const [index, button] of buttons.entries()) {
      button.className = index < current ? 'past' : index === current ? 'now' : '';
      if (index === current) button.setAttribute('aria-current', 'step');
      else button.removeAttribute('aria-current');
    }
  };
}

function leave(): void {
  if (source.hasCanvas) {
    location.href = '/';
  }
}

/** Whether the control that has the focus answers to the key itself. */
function answers({ key, target }: KeyboardEvent): boolean {
  if (target instanceof HTMLSelectElement) return key !== 'Escape';
  return target instanceof HTMLButtonElement && key === ' ';
}

async function open(): Promise<void> {
  const curtain = new Curtain(byId('curtain', HTMLElement));
  const playable = await source.playable();
  curtain.show(source.picture(playable));
  if (!source.hasCanvas) {
    byId('canvas', HTMLAnchorElement).remove();
  }
  document.title = playable.title;
  byId('title', HTMLElement).textContent = playable.title;
  document.body.classList.toggle('free', playable.steps.length === 0);
  const resize = (): void => {
    fit(playable, full.isOn, live);
  };
  const live = new LiveWidth(
    { edge: byId('edge', HTMLElement), list: byId('width', HTMLSelectElement) },
    playable.width,
    resize,
  );
  document.body.classList.toggle('picture', !hasLiveWidth(playable));
  const full = new FullScreen(byId('full', HTMLButtonElement), resize);
  new ResizeObserver(resize).observe(stage);
  if (new URLSearchParams(location.search).has('full')) {
    full.begin();
  }
  if (isInCanvas) {
    byId('canvas', HTMLAnchorElement).addEventListener('click', (event) => {
      event.preventDefault();
      full.leave();
    });
  }

  const movement = new Movement();
  const pointer = new Pointer(byId('pointer', HTMLElement), movement);
  const theatre = new Theatre(
    playable,
    device,
    { movement, pointer, source },
    {
      arrived: () => {
        curtain.lift();
      },
      touched: () => {
        director.takeOver();
      },
      key: (key) => {
        press(key);
      },
      error: (message) => {
        caption.textContent = message;
      },
    },
  );
  const play = byId('play', HTMLButtonElement);
  const speed = byId('speed', HTMLButtonElement);
  const mark = showSteps(playable.steps, (index) => void director.goTo(index));
  const clock = new Clock({
    now: () => performance.now(),
    setTimeout: (run, delay) => window.setTimeout(run, delay),
    clearTimeout: (timer) => {
      window.clearTimeout(timer);
    },
    requestAnimationFrame: (run) => window.requestAnimationFrame(run),
    reportError: (error) => {
      window.reportError(error);
    },
  });
  const director = new Director(playable.steps, theatre, clock, (status: Status) => {
    document.body.dataset.mode = status.mode;
    caption.textContent = status.note;
    play.textContent = PLAY_LABELS[status.mode];
    speed.textContent = `${String(director.speed)}×`;
    mark(status.index);
  });

  const actions: Record<string, () => void> = {
    ' ': () => void director.toggle(),
    ArrowLeft: () => void director.previous(),
    ArrowRight: () => void director.next(),
    r: () => void director.start(),
    f: () => {
      full.toggle();
    },
    Escape: () => {
      if (full.isOn) full.leave();
      else leave();
    },
  };
  const press = (key: string): void => {
    if (playable.steps.length > 0 || ['Escape', 'r', 'f'].includes(key)) {
      actions[key]?.();
    }
  };
  window.addEventListener('keydown', (event) => {
    const isForBrowser = event.ctrlKey || event.metaKey || event.altKey;
    if (PLAYER_KEYS.includes(keyOf(event)) && !isForBrowser && !answers(event)) {
      event.preventDefault();
      press(keyOf(event));
    }
  });
  const buttons = { restart: 'r', previous: 'ArrowLeft', play: ' ', next: 'ArrowRight' };
  for (const [name, key] of Object.entries(buttons)) {
    byId(name, HTMLButtonElement).addEventListener('click', actions[key] ?? leave);
  }
  speed.addEventListener('click', () => {
    director.changeSpeed();
  });
  source.follow(playable, () => {
    theatre.refresh();
  });
  await director.start();
}

open().catch((error: unknown) => {
  if (!(error instanceof PlayableError)) throw error;
  document.body.dataset.mode = 'failed';
  document.body.classList.add('missing');
  caption.textContent = `${error.message.charAt(0).toUpperCase()}${error.message.slice(1)}.`;
});
