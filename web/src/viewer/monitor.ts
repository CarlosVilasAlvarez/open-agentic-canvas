// Plays a frame on the whole monitor without leaving the canvas: a browser gives the monitor only to
// the page that was clicked.

import { byId, create } from '../shared/dom.ts';
import { LEFT_FULL } from '../shared/messages.ts';

export const fullUrl = (id: string): string => `/play/${encodeURIComponent(id)}?full`;

class Monitor {
  private player: HTMLIFrameElement | null = null;
  private readonly covered = [byId('stage', HTMLElement), byId('bar', HTMLElement)];
  /** What opened it, to give the focus back. */
  private opener: HTMLElement | null = null;

  constructor() {
    document.addEventListener('fullscreenchange', () => {
      if (document.fullscreenElement === null) this.close();
    });
    window.addEventListener('message', ({ source, data }: MessageEvent<unknown>) => {
      if (data === LEFT_FULL && source === this.player?.contentWindow) this.close();
    });
  }

  open(link: HTMLAnchorElement): void {
    this.player?.remove();
    this.opener = link;
    const player = create('iframe');
    player.id = 'monitor';
    player.title = 'Play';
    player.src = link.href;
    player.addEventListener('load', () => {
      player.focus();
    });
    this.player = player;
    document.body.append(player);
    this.cover(true);
    // Without this, such as on an iPhone, the design still gets the whole window.
    if (document.fullscreenEnabled) void document.documentElement.requestFullscreen();
  }

  /** Keeps the keyboard out of the canvas while it is out of sight. */
  private cover(isCovered: boolean): void {
    for (const part of this.covered) part.inert = isCovered;
  }

  private close(): void {
    if (this.player === null) return;
    this.player.remove();
    this.player = null;
    this.cover(false);
    this.opener?.focus();
    if (document.fullscreenElement !== null) void document.exitFullscreen();
  }
}

/** The links with four corners. With a key held they open like any other link. */
export function playOnMonitor(links: HTMLElement): void {
  const monitor = new Monitor();
  links.addEventListener('click', (event) => {
    const link = event.target;
    if (event.ctrlKey || event.metaKey || event.shiftKey) return;
    if (link instanceof HTMLAnchorElement && link.classList.contains('monitor')) {
      event.preventDefault();
      monitor.open(link);
    }
  });
}
