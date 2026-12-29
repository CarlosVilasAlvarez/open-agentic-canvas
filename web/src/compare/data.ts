// What is compared: the frames of a section, or how one frame has been over time.

import { chosenIn, type NewNote, type Note } from '../shared/notes.ts';
import type { Canvas, Frame } from '../viewer/data.ts';

export interface Design {
  readonly name: string;
  /** When and why, for a design of the past. */
  readonly detail: string;
  readonly address: string;
  readonly thumb: string;
  readonly width: number;
  readonly height: number;
  /** What to tell the agent when this one is picked, null for the design as it is. */
  readonly note: NewNote | null;
}

export interface Subject {
  readonly title: string;
  readonly back: string;
  readonly designs: readonly Design[];
  /** The one always beside the picked one, or null to show them all together. */
  readonly fixed: number | null;
  readonly picked: number;
  readonly ask: string;
  readonly asked: string;
  /** Which one the person has asked for already. */
  chosen(notes: readonly Note[]): number;
}

interface History {
  frame: Frame;
  looks: {
    rev: number;
    time: string;
    summary: string;
    hash: string;
    width: number;
    height: number;
  }[];
}

/** There is nothing to compare, and why. */
export class NothingError extends Error {}

const THUMB_WIDTH = 240;

async function get(address: string): Promise<Response> {
  let response: Response;
  try {
    response = await fetch(address);
  } catch (error) {
    if (!(error instanceof TypeError)) throw error;
    throw new NothingError('The canvas server does not answer.');
  }
  if (!response.ok) throw new NothingError('There is no such design on the canvas.');
  return response;
}

export async function fetchSubject(path: string): Promise<Subject> {
  const [, kind = '', name = ''] = path.split('/');
  return kind === 'history' ? fetchHistory(name) : fetchSection(decodeURIComponent(name));
}

async function fetchSection(id: string): Promise<Subject> {
  const canvas = (await (await get('/view/canvas')).json()) as Canvas;
  const section = canvas.pages.flatMap(({ sections }) => sections).find((one) => one.id === id);
  const frames = section?.frames.filter(({ hash }) => hash !== '') ?? [];
  if (frames.length === 0) throw new NothingError('There is nothing to compare here.');
  return {
    title: section?.title ?? id,
    back: `/#${encodeURIComponent(id)}`,
    designs: frames.map((frame) => ({
      name: frame.title || frame.id,
      detail: '',
      address: `/render/${encodeURIComponent(frame.id)}`,
      thumb: thumbOf(frame.id, frame.hash),
      width: frame.width,
      height: frame.height,
      note: { kind: 'choice', frame: frame.id },
    })),
    fixed: null,
    picked: 0,
    ask: 'Choose this one',
    asked: 'Chosen',
    chosen: (notes) => {
      const frame = chosenIn(notes, id);
      return frames.findIndex((one) => one.id === frame);
    },
  };
}

async function fetchHistory(encoded: string): Promise<Subject> {
  const { frame, looks } = (await (await get(`/view/history/${encoded}`)).json()) as History;
  if (looks.length === 0) throw new NothingError('This design has no history yet.');
  const when = new Intl.DateTimeFormat('en', {
    day: 'numeric',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  });
  return {
    title: `${frame.title || frame.id} over time`,
    back: `/#${encoded}`,
    designs: looks.map((look, index) => ({
      name: index === 0 ? 'Now' : when.format(new Date(look.time)),
      detail: look.summary,
      address: `/render/at/${String(look.rev)}/${encoded}`,
      thumb: `${thumbOf(frame.id, look.hash)}&rev=${String(look.rev)}`,
      width: look.width,
      height: look.height,
      note: index === 0 ? null : { kind: 'return', frame: frame.id, rev: look.rev },
    })),
    fixed: 0,
    picked: Math.min(1, looks.length - 1),
    ask: 'Ask to go back to this',
    asked: 'Asked',
    chosen: (notes) => {
      const wanted = notes.find(
        (note) => note.kind === 'return' && !note.done && note.frame === frame.id,
      );
      return looks.findIndex(({ rev }) => rev === wanted?.rev);
    },
  };
}

const thumbOf = (id: string, hash: string): string =>
  `/view/thumb/${encodeURIComponent(id)}?w=${String(THUMB_WIDTH)}&v=${encodeURIComponent(hash)}`;
