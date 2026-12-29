// Where the player takes what it plays from: the server of the tool, or the file it is in when a
// prototype was exported to be shared.
import { sharedSource } from './shared.ts';
import { servedSource } from './served.ts';
import type { Playable } from './playable.ts';

/** What a frame is filled with: an address of the server, or the document itself. */
export type Content = { readonly url: string } | { readonly html: string };

export interface Source {
  /** Whether there is a canvas to go back to. */
  readonly hasCanvas: boolean;
  playable(): Promise<Playable>;
  /** A frame or board of the prototype. Only the first screen gets the state of the flow. */
  board(playable: Playable, target: string, isFirst: boolean): Content;
  /** A picture of the first screen to show while it gets ready, or nothing. */
  picture(playable: Playable): string;
  /** Watches for changes of the design; `refresh` brings the open screens up to date. */
  follow(playable: Playable, refresh: () => void): void;
}

const embedded = document.getElementById('oac-shared');

export const source: Source =
  embedded === null ? servedSource() : sharedSource(embedded.textContent);
