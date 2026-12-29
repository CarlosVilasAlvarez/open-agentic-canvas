import { ADDRESS } from './template.ts';

/** A step or an action names an element that is not on the board. */
export class MissingElementError extends Error {
  constructor(name: string, board: string, near: readonly string[]) {
    const hint = near.length === 0 ? '' : `; there is ${near.join(', ')}`;
    super(`there is no element "${name}" on "${board}"${hint}`);
    this.name = 'MissingElementError';
  }
}

/** Finds an element by its name: the whole address, or its end when only one element has it. */
export function findElement(name: string, board: string): Element | null {
  const exact = document.querySelector(`[${ADDRESS}="${CSS.escape(`${board}/${name}`)}"]`);
  if (exact !== null) {
    return exact;
  }
  const endings = document.querySelectorAll(`[${ADDRESS}$="${CSS.escape(`/${name}`)}"]`);
  return endings.length === 1 ? (endings[0] ?? null) : null;
}

const MOST_NEAR = 6;

/** The elements whose name has the last word of the one that was asked for. */
function near(name: string, board: string): string[] {
  const word = name.slice(name.lastIndexOf('/') + 1).replace(/:\d+$/, '');
  return [...document.querySelectorAll(`[${ADDRESS}]`)]
    .map((element) => element.getAttribute(ADDRESS)?.slice(board.length + 1) ?? '')
    .filter((address) => word !== '' && address.includes(word))
    .slice(0, MOST_NEAR);
}

export function requireElement(name: string, board: string): Element {
  const element = findElement(name, board);
  if (element === null) {
    throw new MissingElementError(name, board, near(name, board));
  }
  return element;
}

export function isVisible(element: Element): boolean {
  const { width, height } = element.getBoundingClientRect();
  return width > 0 && height > 0 && element.checkVisibility({ visibilityProperty: true });
}
