// The prototype as the server of the tool gives it, kept up to date while the agent works.
import { PlayableError } from './playable.ts';
import type { Playable } from './playable.ts';
import type { Source } from './source.ts';

async function fetchPlayable(id: string): Promise<Playable> {
  const response = await fetch(`/view/flow/${encodeURIComponent(id)}`);
  if (!response.ok) {
    const { message = response.statusText } = (await response.json()) as { message?: string };
    throw new PlayableError(message);
  }
  return (await response.json()) as Playable;
}

/** Where a board of this flow is served. */
function renderUrl(playable: Playable, target: string, isFirst: boolean): string {
  const query = new URLSearchParams({ size: playable.size });
  if (playable.theme !== '') {
    query.set('theme', playable.theme);
  }
  if (isFirst && Object.keys(playable.state).length > 0) {
    query.set('state', JSON.stringify(playable.state));
  }
  return `/render/${encodeURIComponent(target)}?${query.toString()}`;
}

export function servedSource(): Source {
  const id = decodeURIComponent(location.pathname.replace(/^\/play\//, ''));
  return {
    hasCanvas: true,
    playable: () => fetchPlayable(id),
    board: (playable, target, isFirst) => ({ url: renderUrl(playable, target, isFirst) }),
    picture: ({ start, width }) =>
      `/view/thumb/${encodeURIComponent(start)}?w=${String(width > 640 ? 1280 : 640)}`,
    // A different flow starts from the beginning.
    follow: (playable, refresh) => {
      const known = JSON.stringify(playable);
      const events = new EventSource('/view/events');
      events.addEventListener('frames', refresh);
      events.addEventListener('canvas', () => {
        void fetchPlayable(id).then((fresh) => {
          if (JSON.stringify(fresh) !== known) {
            location.reload();
          }
        });
      });
    },
  };
}
