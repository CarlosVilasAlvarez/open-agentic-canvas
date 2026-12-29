import type { FlowStep, StateValue } from '../shared/messages.ts';

export interface Playable {
  readonly id: string;
  readonly title: string;
  /** The frame or board where it starts, and its board. */
  readonly start: string;
  readonly board: string;
  readonly width: number;
  readonly height: number;
  readonly size: string;
  readonly theme: string;
  readonly state: Record<string, StateValue>;
  readonly steps: readonly FlowStep[];
  readonly boards: Record<string, string>;
}

/** Its message is shown to the person. */
export class PlayableError extends Error {}
