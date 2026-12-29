// Everything that moves on the page: CSS, script and SVG animations.
import { ADDRESS } from './dom.ts';
import type { Moving } from './types.ts';

/** The runtime of the board, which knows the entrances that are over. */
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

/** "2s", "300ms" and "0:02" are not all SVG allows, but what designs write. */
export function svgMilliseconds(value: string | null): number {
  const match = /^\s*([\d.]+)\s*(ms|s|min)?\s*$/.exec(value ?? '');
  if (match === null) return 0;
  const factor = { ms: 1, s: 1000, min: 60000 }[match[2] ?? 's'] ?? 1000;
  return Number(match[1]) * factor;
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
