import type { Transition } from '../shared/messages.ts';
import type { Movement } from './movement.ts';

interface Motion {
  /** The screen on top, from out of sight to in place. */
  readonly over: Keyframe[];
  /** The screen under it, from in place to covered. */
  readonly under: Keyframe[];
  readonly duration: number;
}

const still: Keyframe[] = [{ transform: 'none' }, { transform: 'none' }];

const MOTIONS: Record<Transition, Motion> = {
  push: {
    over: [{ transform: 'translateX(100%)' }, { transform: 'none' }],
    under: [{ transform: 'none' }, { transform: 'translateX(-28%)' }],
    duration: 380,
  },
  modal: {
    over: [{ transform: 'translateY(100%)' }, { transform: 'none' }],
    under: [{ filter: 'none' }, { filter: 'brightness(0.7)' }],
    duration: 420,
  },
  fade: { over: [{ opacity: 0 }, { opacity: 1 }], under: still, duration: 220 },
  none: { over: still, under: still, duration: 0 },
};

const EASING = 'cubic-bezier(0.32, 0.72, 0, 1)';

/** Moves a screen over another one, or back off it. */
export async function cross(
  movement: Movement,
  { over, under }: { over: Element; under: Element },
  transition: Transition,
  isBack: boolean,
): Promise<void> {
  const isCalm = matchMedia('(prefers-reduced-motion: reduce)').matches && transition !== 'none';
  const motion = MOTIONS[isCalm ? 'fade' : transition];
  const timing: KeyframeAnimationOptions = {
    duration: motion.duration,
    easing: EASING,
    direction: isBack ? 'reverse' : 'normal',
  };
  await Promise.all([
    movement.run(over, motion.over, timing),
    movement.run(under, motion.under, timing),
  ]);
  for (const element of [over, under]) {
    for (const animation of element.getAnimations()) {
      animation.cancel();
    }
  }
}
