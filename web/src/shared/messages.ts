// Messages between a host page (viewer, player) and a board in a sandboxed iframe.
// The contract is "Messages between host and board" in docs/protocol.md.

/**
 * Where a board is shown, as the `name` of its iframe, because it changes the layout from the start:
 * in the hand (no scroll bar, the mouse scrolls like a finger) or in a window (with its scroll bar).
 * Without a name it is a picture on the canvas, and has no scroll bar.
 */
export type Place = 'hand' | 'window';

export type StateValue =
  null | boolean | number | string | StateValue[] | { [name: string]: StateValue };

export const TRANSITIONS = ['push', 'fade', 'modal', 'none'] as const;

export type Transition = (typeof TRANSITIONS)[number];

/** One step of a flow, as written in flows/<flow>.json (guide/format.md). */
export interface FlowStep {
  note?: string;
  tap?: string;
  type?: string;
  text?: string;
  press?: string;
  scroll?: string;
  wait?: number;
  set?: Record<string, StateValue>;
  expect?: string;
  go?: string;
}

export type HostCommand =
  | { type: 'update'; html: string }
  | { type: 'pause' }
  | { type: 'resume' }
  | { type: 'speed'; rate: number }
  | { type: 'do'; id: number; step: FlowStep }
  | { type: 'set'; values: Record<string, StateValue> }
  | { type: 'app'; values: Record<string, StateValue> }
  | { type: 'at'; id: number; x: number; y: number };

/** The keys that drive the player while it drives the board. */
export const PLAYER_KEYS: readonly string[] = [' ', 'ArrowLeft', 'ArrowRight', 'Escape', 'r', 'f'];

/** The key of an event, ignoring Shift and Caps Lock. */
export const keyOf = ({ key }: KeyboardEvent): string =>
  key.length === 1 ? key.toLowerCase() : key;

/** What the player tells the canvas that shows it on the whole monitor: the person is done. */
export const LEFT_FULL = 'oac:left-full';

export type HostMessage = { oac: 1 } & HostCommand;

export type BoardEvent =
  | { type: 'ready'; board: string; height: number }
  | { type: 'height'; height: number }
  | { type: 'go'; board: string; transition: Transition }
  | { type: 'back' }
  | { type: 'app'; values: Record<string, StateValue> }
  | { type: 'done'; id: number; ok: boolean; message: string }
  | { type: 'pointer'; x: number; y: number; kind: string }
  | {
      /** The element at a place that the host asked about: its address, empty for none, and its box. */
      type: 'at';
      id: number;
      element: string;
      x: number;
      y: number;
      width: number;
      height: number;
    }
  | { type: 'touched' }
  | { type: 'key'; key: string }
  | { type: 'error'; message: string };

export type BoardMessage = { oac: 1 } & BoardEvent;

type Field = 'string' | 'number' | 'boolean' | 'object';

// The fields each board message must carry, with their types.
const BOARD_FIELDS: Record<BoardEvent['type'], Record<string, Field>> = {
  ready: { board: 'string', height: 'number' },
  height: { height: 'number' },
  go: { board: 'string', transition: 'string' },
  back: {},
  app: { values: 'object' },
  done: { id: 'number', ok: 'boolean', message: 'string' },
  pointer: { x: 'number', y: 'number', kind: 'string' },
  at: {
    id: 'number',
    element: 'string',
    x: 'number',
    y: 'number',
    width: 'number',
    height: 'number',
  },
  touched: {},
  key: { key: 'string' },
  error: { message: 'string' },
};

/** The largest side of a frame (internal/domain/canvas), and more than any place or number needs. */
const MOST = 40_000;

const isField = (value: unknown, kind: Field): boolean =>
  typeof value === 'number'
    ? kind === 'number' && Math.abs(value) <= MOST
    : typeof value === kind && value !== null;

function isBoardType(type: unknown): type is BoardEvent['type'] {
  return typeof type === 'string' && Object.hasOwn(BOARD_FIELDS, type);
}

/** Wraps a command in the envelope every board expects. */
export function hostMessage(command: HostCommand): HostMessage {
  return { oac: 1, ...command };
}

/**
 * The message a board sent, or null when the data is not one. Design code can post anything, so a
 * host reads every message through this. The caller still checks that the source is its own frame.
 */
export function readBoardMessage(data: unknown): BoardMessage | null {
  if (typeof data !== 'object' || data === null) return null;
  const record = data as Record<string, unknown>;
  const type = record.type;
  if (record.oac !== 1 || !isBoardType(type)) return null;
  const isComplete = Object.entries(BOARD_FIELDS[type]).every(([name, kind]) =>
    isField(record[name], kind),
  );
  const isKnown = type !== 'go' || TRANSITIONS.some((known) => known === record.transition);
  return isComplete && isKnown ? (data as BoardMessage) : null;
}
