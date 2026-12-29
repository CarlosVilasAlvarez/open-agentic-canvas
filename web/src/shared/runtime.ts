export interface BoardRuntime {
  settle(): void;
  /** Also the entrances that are over. */
  movements(): Animation[];
}

export const boardRuntime = (): BoardRuntime | undefined =>
  (window as Window & { __oac?: BoardRuntime }).__oac;
