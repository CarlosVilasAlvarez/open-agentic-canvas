// One design running at its own size, drawn at the scale of the row.

import { create } from '../shared/dom.ts';
import { readBoardMessage } from '../shared/messages.ts';
import type { Design } from './data.ts';
import type { Size } from './layout.ts';

export class Screen {
  readonly box = create('figure');
  size: Size;
  private readonly paper = create('div', 'paper');
  private readonly frame = create('iframe');

  constructor(design: Design, grown: () => void) {
    this.size = { width: design.width, height: design.height };
    this.frame.setAttribute('sandbox', 'allow-scripts allow-forms');
    this.frame.title = design.name;
    this.frame.src = design.address;
    this.paper.append(this.frame);
    this.box.append(create('figcaption', '', design.name), this.paper);
    window.addEventListener('message', ({ source, data }: MessageEvent<unknown>) => {
      if (source === null || source !== this.frame.contentWindow) return;
      const message = readBoardMessage(data);
      if (message?.type !== 'ready' && message?.type !== 'height') return;
      this.box.classList.add('ready');
      if (message.height <= this.size.height) return;
      this.size = { ...this.size, height: message.height };
      grown();
    });
  }

  draw(scale: number): void {
    const { width, height } = this.size;
    this.paper.style.width = `${String(width * scale)}px`;
    this.paper.style.height = `${String(height * scale)}px`;
    this.frame.style.width = `${String(width)}px`;
    this.frame.style.height = `${String(height)}px`;
    this.frame.style.transform = `scale(${String(scale)})`;
  }
}
