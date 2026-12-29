import { sharedSource } from './shared.ts';
import { servedSource } from './served.ts';
import type { Playable } from './playable.ts';

export type Content = { readonly url: string } | { readonly html: string };

export interface Source {
  readonly hasCanvas: boolean;
  playable(): Promise<Playable>;
  /** Only the first screen gets the state of the flow. */
  board(playable: Playable, target: string, isFirst: boolean): Content;
  /** '' for none. */
  picture(playable: Playable): string;
  follow(playable: Playable, refresh: () => void): void;
}

const embedded = document.getElementById('oac-shared');

export const source: Source =
  embedded === null ? servedSource() : sharedSource(embedded.textContent);
