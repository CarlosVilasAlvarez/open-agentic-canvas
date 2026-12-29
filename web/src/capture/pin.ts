// Readable names for the elements an agent will want to point at.

const NAMED = new Set(
  'header nav main footer aside section article form h1 h2 h3 h4 h5 h6 button a input select textarea img'.split(
    ' ',
  ),
);
const TELLING = ['aria-label', 'alt', 'placeholder', 'name', 'id'];

export const slug = (text: string): string =>
  text
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .split(/[^a-z0-9]+/)
    .filter((word) => word !== '')
    .slice(0, 4)
    .join('-')
    .slice(0, 32)
    .replace(/-+$/, '');

export class Names {
  /** `page` is the element that stands for the document. */
  readonly #taken = new Set(['page']);

  /** The name of an element worth naming, else ''. */
  pin(element: Element): string {
    if (!NAMED.has(element.localName)) return '';
    const hint =
      TELLING.map((name) => slug(element.getAttribute(name) ?? '')).find((found) => found !== '') ??
      slug(element.textContent);
    return this.claim(hint === '' ? element.localName : `${element.localName}-${hint}`);
  }

  claim(name: string): string {
    let candidate = name;
    for (let n = 2; this.#taken.has(candidate); n++) candidate = `${name}-${String(n)}`;
    this.#taken.add(candidate);
    return candidate;
  }
}
