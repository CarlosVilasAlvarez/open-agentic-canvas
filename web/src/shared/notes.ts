// What the person says to the agent (docs/protocol.md, "Browser endpoints").

export interface Note {
  readonly id: number;
  readonly kind: 'comment' | 'choice' | 'return';
  readonly frame: string;
  readonly element?: string;
  readonly x: number;
  readonly y: number;
  readonly text?: string;
  readonly section?: string;
  readonly rev?: number;
  readonly seen?: boolean;
  readonly done?: boolean;
  readonly reply?: string;
}

export type NewNote = Pick<Note, 'kind' | 'frame'> &
  Partial<Pick<Note, 'element' | 'x' | 'y' | 'text' | 'rev'>>;

/** The server did not take a note. Its message is for the person. */
export class NoteError extends Error {}

const ADDRESS = '/view/notes';

async function ask(address: string, request?: RequestInit): Promise<Response> {
  let response: Response;
  try {
    response = await fetch(address, request);
  } catch (error) {
    if (!(error instanceof TypeError)) throw error;
    throw new NoteError('The canvas server does not answer');
  }
  if (!response.ok) {
    const message = await whyNot(response);
    throw new NoteError(message.charAt(0).toUpperCase() + message.slice(1));
  }
  return response;
}

/** The message of an error response. A proxy in front of the server may not answer in JSON. */
async function whyNot(response: Response): Promise<string> {
  try {
    const { message = response.statusText } = (await response.json()) as { message?: string };
    return message;
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
    return response.statusText;
  }
}

export async function fetchNotes(): Promise<Note[]> {
  const response = await ask(ADDRESS);
  return ((await response.json()) as { notes: Note[] }).notes;
}

export async function leaveNote(note: NewNote): Promise<Note> {
  const response = await ask(ADDRESS, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(note),
  });
  return (await response.json()) as Note;
}

export async function removeNote(id: number): Promise<void> {
  await ask(`${ADDRESS}/${String(id)}`, { method: 'DELETE' });
}

/** What the person is told about where a note is. */
export function progress(note: Note): string {
  if (note.done) return note.reply ? `Done: ${note.reply}` : 'Done';
  return note.seen
    ? 'Your agent has read it'
    : 'Waiting for your agent. If it is not working now, tell it to read your notes';
}

/** The frame chosen in a section, until the agent has dealt with it. */
export const chosenIn = (notes: readonly Note[], section: string): string | undefined =>
  notes.find((note) => note.kind === 'choice' && !note.done && note.section === section)?.frame;
