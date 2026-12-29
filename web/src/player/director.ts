import type { Clock } from '../shared/clock.ts';
import type { FlowStep } from '../shared/messages.ts';

/** Where the steps happen. */
export interface Stage {
  /** Goes back to the first screen, as if nothing had happened. */
  restart(): Promise<void>;
  /** Does a step and returns why it failed, or nothing. */
  perform(step: FlowStep): Promise<string>;
  pause(): void;
  resume(): void;
  setRate(rate: number): void;
  leavePointer(): void;
}

/** `taken` is when the person uses the prototype by hand. */
export type Mode = 'playing' | 'paused' | 'taken' | 'ended' | 'failed';

export interface Status {
  readonly mode: Mode;
  /** The step that is being done or comes next. */
  readonly index: number;
  readonly note: string;
}

const LEAD = 450;
const GAP = 350;
const FAST = 40;
const SPEEDS = [1, 2, 0.5];

/** How long it takes to read a note. */
export const readingTime = (note: string): number =>
  note === '' ? 0 : Math.max(1400, 500 + note.length * 50);

/** Plays the steps of a flow one after another, and lets the person hold, repeat and skip them. */
export class Director {
  readonly #steps: readonly FlowStep[];
  readonly #stage: Stage;
  readonly #clock: Clock;
  readonly #changed: (status: Status) => void;
  #mode: Mode = 'paused';
  #index = 0;
  #note = '';
  #speed = 0;
  /** Steps before this one are rushed through, and playing stops at `#until`. */
  #from = 0;
  #until = Infinity;
  /** The run under way. Starting another one leaves the old one without effect. */
  #run = 0;

  constructor(
    steps: readonly FlowStep[],
    stage: Stage,
    clock: Clock,
    changed: (status: Status) => void,
  ) {
    this.#steps = steps;
    this.#stage = stage;
    this.#clock = clock;
    this.#changed = changed;
  }

  get speed(): number {
    return SPEEDS[this.#speed] ?? 1;
  }

  get mode(): Mode {
    return this.#mode;
  }

  /** Plays from the start, or up to a step and stays there. */
  async start(from = 0, until = Infinity): Promise<void> {
    this.#run += 1;
    const run = this.#run;
    this.#from = Math.max(0, Math.min(from, this.#steps.length));
    this.#until = until;
    this.#index = 0;
    this.#note = '';
    this.#resume();
    this.#pace();
    this.#say(this.#steps.length === 0 ? 'taken' : 'playing');
    await this.#stage.restart();
    await this.#play(run);
  }

  /** Holds everything where it is, or goes on. */
  async toggle(): Promise<void> {
    if (this.#mode === 'playing') {
      this.#pause();
    } else if (this.#mode === 'paused') {
      await this.#continue(Infinity);
    } else {
      // The prototype is not where the steps left it, so they are done again up to here.
      await this.start(this.#mode === 'ended' ? 0 : this.#index);
    }
  }

  /** Where the person sees the prototype: while it rushes to a step, that one already counts. */
  get #place(): number {
    return Math.max(this.#index, this.#from);
  }

  /** Does the next step and stops. */
  async next(): Promise<void> {
    if (this.#mode === 'paused') {
      await this.#continue(this.#index + 1);
    } else if (this.#mode === 'playing') {
      await this.goTo(this.#place + 1);
    }
  }

  /** Goes back to before the last step. */
  previous(): Promise<void> {
    return this.start(this.#place - 1, Math.max(0, this.#place - 1));
  }

  /** Shows the prototype before a step, and keeps playing if it was. */
  goTo(index: number): Promise<void> {
    const isPlaying = this.#mode === 'playing' && this.#until === Infinity;
    return this.start(index, isPlaying ? Infinity : index);
  }

  /** Lets the person use the prototype from here. */
  takeOver(): void {
    if (this.#mode === 'taken') {
      return;
    }
    this.#run += 1;
    this.#resume();
    this.#stage.setRate(1);
    this.#stage.leavePointer();
    this.#note = '';
    this.#say('taken');
  }

  changeSpeed(): void {
    this.#speed = (this.#speed + 1) % SPEEDS.length;
    this.#pace();
    this.#say(this.#mode);
  }

  async #continue(until: number): Promise<void> {
    const isWaiting = this.#until <= this.#index;
    this.#until = until;
    this.#resume();
    this.#say('playing');
    if (isWaiting) {
      this.#run += 1;
      await this.#play(this.#run);
    }
  }

  async #play(run: number): Promise<void> {
    while (run === this.#run && this.#index < Math.min(this.#steps.length, this.#until)) {
      this.#pace();
      const failure = await this.#do(this.#steps[this.#index] ?? {}, run);
      if (run !== this.#run) {
        return;
      }
      if (failure !== '') {
        this.#note = failure;
        this.#say('failed');
        return;
      }
      this.#index += 1;
    }
    if (run === this.#run) {
      this.#pace();
      this.#finish();
    }
  }

  #finish(): void {
    if (this.#steps.length === 0) {
      return;
    }
    if (this.#index < this.#steps.length) {
      this.#pause();
    } else {
      this.#stage.leavePointer();
      this.#say('ended');
    }
  }

  async #do(step: FlowStep, run: number): Promise<string> {
    const { note = '' } = step;
    const isRushed = this.#index < this.#from;
    this.#note = note === '' && !isRushed ? this.#note : note;
    this.#say(this.#mode);
    const read = this.#clock.wait(isRushed ? 0 : readingTime(note));
    if (!isRushed) {
      await this.#clock.wait(LEAD);
    }
    const isOnlyNote = Object.keys(step).every((key) => key === 'note');
    // The person may have taken over, or started again, during the wait.
    const isSkipped = isOnlyNote || run !== this.#run;
    const failure = isSkipped ? '' : await this.#stage.perform(step);
    await read;
    if (!isRushed) {
      await this.#clock.wait(GAP);
    }
    return failure;
  }

  #pause(): void {
    this.#clock.pause();
    this.#stage.pause();
    this.#say('paused');
  }

  #resume(): void {
    this.#clock.resume();
    this.#stage.resume();
  }

  #pace(): void {
    const rate = this.#index < this.#from ? FAST : this.speed;
    this.#clock.setRate(rate);
    this.#stage.setRate(rate);
  }

  #say(mode: Mode): void {
    this.#mode = mode;
    this.#changed({ mode, index: this.#index, note: this.#note });
  }
}
