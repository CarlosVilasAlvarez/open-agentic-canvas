import { ADDRESS } from './dom.ts';
import type { Moving } from './types.ts';

/** The runtime of the board also knows the entrances that are over. */
type Runtime = Window & { __oac?: { movements(): Animation[] } };

const owner = (element: Element | null | undefined): string =>
  element?.closest(`[${ADDRESS}]`)?.getAttribute(ADDRESS) ?? '';

const SKIPPED = new Set(['offset', 'computedOffset', 'easing', 'composite']);

function kindOf(animation: Animation): Pick<Moving, 'type' | 'name'> {
  if (animation instanceof CSSAnimation) {
    return { type: 'css animation', name: animation.animationName };
  }
  if (animation instanceof CSSTransition) {
    return { type: 'transition', name: animation.transitionProperty };
  }
  return { type: 'script', name: animation.id || 'animation' };
}

function easingOf(animation: Animation, effect: KeyframeEffect): string {
  const own = effect.getTiming().easing ?? 'linear';
  const first = effect.getKeyframes()[0]?.easing;
  return animation instanceof CSSAnimation && typeof first === 'string' ? first : own;
}

function fromAnimation(animation: Animation): Moving[] {
  const { effect } = animation;
  if (!(effect instanceof KeyframeEffect)) return [];
  const timing = effect.getTiming();
  const iterations = timing.iterations ?? 1;
  const keyframes = effect.getKeyframes().map((frame) => {
    const kept: Record<string, string | number> = { offset: frame.computedOffset };
    for (const [key, value] of Object.entries(frame)) {
      if (!SKIPPED.has(key) && value !== null && value !== undefined) {
        kept[key] = value;
      }
    }
    return kept;
  });
  return [
    {
      ...kindOf(animation),
      id: owner(effect.target),
      duration: Number(timing.duration) || 0,
      delay: timing.delay ?? 0,
      easing: easingOf(animation, effect),
      iterations: Number.isFinite(iterations) ? iterations : -1,
      properties: [...new Set(keyframes.flatMap(Object.keys))].filter((key) => key !== 'offset'),
      keyframes,
    },
  ];
}

const TIMECOUNT = /^(\d+(?:\.\d*)?|\.\d+)\s*(h|min|s|ms)?$/;
const CLOCK = /^(?:(\d+):)?([0-5]?\d):([0-5]\d(?:\.\d+)?)$/;
const MILLISECONDS: Record<string, number> = { h: 3_600_000, min: 60_000, s: 1000, ms: 1 };

/** 0 when `value` is not a clock value of SVG, such as "indefinite". */
export function svgMilliseconds(value: string | null): number {
  const text = (value ?? '').trim();
  const clock = CLOCK.exec(text);
  if (clock !== null) {
    const [, hours = 0, minutes, seconds] = clock;
    return ((Number(hours) * 60 + Number(minutes)) * 60 + Number(seconds)) * 1000;
  }
  const [, count = 0, unit = 's'] = TIMECOUNT.exec(text) ?? [];
  return Number(count) * (MILLISECONDS[unit] ?? 0);
}

function fromSvg(element: Element): Moving {
  const attribute = element.getAttribute('attributeName') ?? element.localName;
  const repeat = element.getAttribute('repeatCount');
  return {
    id: owner(element),
    name: attribute,
    type: 'svg',
    duration: svgMilliseconds(element.getAttribute('dur')),
    delay: svgMilliseconds(element.getAttribute('begin')),
    easing: element.getAttribute('calcMode') ?? 'linear',
    iterations: repeat === 'indefinite' ? -1 : Number(repeat ?? 1),
    properties: [attribute],
    keyframes: [],
  };
}

export function movements(): Moving[] {
  const drawn = document.querySelectorAll('animate, animateTransform, animateMotion');
  const { __oac: board } = window as Runtime;
  const moving = board?.movements() ?? document.getAnimations();
  return [...moving.flatMap(fromAnimation), ...[...drawn].map(fromSvg)].filter(
    (moving) => moving.id !== '',
  );
}
