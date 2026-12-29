// What GET /view/canvas and GET /view/events carry (docs/architecture.md, "Browser endpoints").

export interface Frame {
  id: string;
  board: string;
  title: string;
  width: number;
  height: number;
  auto: boolean;
  hash: string;
  theme: string;
}

export interface Section {
  id: string;
  title: string;
  note: string;
  /** The person is asked to pick one of the frames. */
  choose: boolean;
  frames: Frame[];
}

export interface Page {
  id: string;
  title: string;
  sections: Section[];
}

export interface Flow {
  id: string;
  title: string;
  start: string;
  steps: number;
}

export interface Canvas {
  title: string;
  rev: number;
  pages: Page[];
  flows: Flow[];
}

export interface FrameChange {
  id: string;
  hash: string;
  height: number;
}
