import { Clock } from '../shared/clock.ts';

type Callback = string | ((...args: unknown[]) => void);

/** Puts the page on a clock of ours. Must run before any script of the design. */
export function installClock(page: Window & typeof globalThis): Clock {
  const RealDate = page.Date;
  const clock = new Clock({
    now: page.performance.now.bind(page.performance),
    setTimeout: page.setTimeout.bind(page),
    clearTimeout: page.clearTimeout.bind(page),
    requestAnimationFrame: page.requestAnimationFrame.bind(page),
    reportError: page.reportError.bind(page),
  });
  const startDate = RealDate.now() - clock.now();
  const dateNow = (): number => Math.round(startDate + clock.now());
  const timer =
    (every: boolean) =>
    (callback: Callback, delay = 0, ...args: unknown[]): number =>
      clock.setTimer(
        () => {
          if (typeof callback === 'function') {
            callback(...args);
          }
        },
        delay,
        every,
      );
  const clear = (id?: number): void => {
    clock.clearTimer(id ?? 0);
  };

  // Not a subclass: `Date()` without `new` is also valid.
  const BoardDate = new Proxy(RealDate, {
    construct: (target, parts, called) =>
      Reflect.construct(target, parts.length === 0 ? [dateNow()] : parts, called) as Date,
    apply: () => new RealDate(dateNow()).toString(),
    get: (target, name, receiver) =>
      name === 'now' ? dateNow : (Reflect.get(target, name, receiver) as unknown),
  });
  RealDate.prototype.constructor = BoardDate;

  Object.defineProperty(page.performance, 'now', { value: () => clock.now() });
  Object.assign(page, {
    Date: BoardDate,
    setTimeout: timer(false),
    setInterval: timer(true),
    clearTimeout: clear,
    clearInterval: clear,
    requestAnimationFrame: (run: FrameRequestCallback) => clock.requestFrame(run),
    cancelAnimationFrame: (id: number) => {
      clock.cancelFrame(id);
    },
  });
  return clock;
}
