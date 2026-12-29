// The prototype as a shared file carries it: nothing is asked for and nothing changes.
import { sharedBoard } from './parts.ts';
import type { Shared } from './parts.ts';
import type { Source } from './source.ts';

export function sharedSource(text: string): Source {
  const shared = JSON.parse(text) as Shared;
  return {
    hasCanvas: false,
    playable: () => Promise.resolve(shared.playable),
    board: (_, target, isFirst) => ({ html: sharedBoard(shared, target, isFirst) }),
    picture: () => '',
    follow: () => undefined,
  };
}
