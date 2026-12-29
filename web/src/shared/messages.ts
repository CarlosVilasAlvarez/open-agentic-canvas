// The contract is "Messages between host and board" in docs/protocol.md.

/**
 * The `name` of the iframe: no scroll bar in the hand, one in a window. Unnamed is a picture on
 * the canvas, without one.
 */
export type Place = 'hand' | 'window';

export type StateValue =
  null | boolean | number | string | StateValue[] | { [name: string]: StateValue };

export const TRANSITIONS = ['push', 'fade', 'modal', 'none'] as const;

export type Transition = (typeof TRANSITIONS)[number];

/** As written in flows/<flow>.json. */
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

export const PLAYER_KEYS: readonly string[] = [' ', 'ArrowLeft', 'ArrowRight', 'Escape', 'r', 'f'];

export const keyOf = ({ key }: KeyboardEvent): string =>
  key.length === 1 ? key.toLowerCase() : key;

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
      /** `element` is its address, empty for none. */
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

export function hostMessage(command: HostCommand): HostMessage {
  return { oac: 1, ...command };
}

/** Design code can post anything. The caller still checks that the source is its own frame. */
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
