export const ADDRESS = 'data-oid';

export class MissingElementError extends Error {}

export function byId<T extends HTMLElement>(id: string, type: new () => T): T {
  const found = document.getElementById(id);
  if (!(found instanceof type)) throw new MissingElementError(`index.html has no #${id}`);
  return found;
}

export function selfAndAncestors(element: Element): Element[] {
  const chain: Element[] = [];
  for (let up: Element | null = element; up !== null; up = up.parentElement) chain.push(up);
  return chain;
}

export function create<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  className = '',
  text = '',
): HTMLElementTagNameMap[K] {
  const element = document.createElement(tag);
  if (className !== '') element.className = className;
  if (text !== '') element.textContent = text;
  return element;
}
