// What oacInspect answers. The Go side (internal/application/rendering) reads exactly these.

export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** One element of the measured tree, in document order. */
export interface Measured {
  id: string;
  /** Index of the nearest measured ancestor, -1 for a root. */
  parent: number;
  tag: string;
  component?: string;
  role: string;
  name: string;
  text: string;
  box: Box;
  visible: boolean;
  styles: Record<string, string>;
  /** The variables the matching rules use for a style, so that a value can be named by its token. */
  vars?: Record<string, string[]>;
  classes?: string[];
  lines: number;
}

export interface Moving {
  id: string;
  name: string;
  type: 'css animation' | 'transition' | 'svg' | 'script';
  duration: number;
  delay: number;
  easing: string;
  /** -1 is forever. */
  iterations: number;
  properties: string[];
  keyframes: Record<string, string | number>[];
}

export interface Measurement {
  width: number;
  height: number;
  elements: Measured[];
  animations: Moving[];
}

export type Severity = 'error' | 'warning';

export interface Problem {
  rule: string;
  severity: Severity;
  id: string;
  message: string;
  fix: string;
}
