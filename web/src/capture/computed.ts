// The computed styles of an element that differ from what its tag and parent would give it, for
// pages whose style sheets cannot be read.

const PROPERTIES = (
  'display position top right bottom left float clear box-sizing flex-direction flex-wrap ' +
  'flex-grow flex-shrink flex-basis justify-content align-items align-self align-content order ' +
  'row-gap column-gap grid-template-columns grid-template-rows grid-template-areas ' +
  'grid-column grid-row grid-auto-flow margin-top margin-right margin-bottom margin-left ' +
  'padding-top padding-right padding-bottom padding-left width height min-width max-width ' +
  'min-height max-height overflow-x overflow-y z-index border-top border-right border-bottom ' +
  'border-left border-radius box-shadow outline background-color background-image ' +
  'background-size background-position background-repeat opacity transform color font-family ' +
  'font-size font-weight font-style line-height letter-spacing text-align text-transform ' +
  'text-decoration white-space vertical-align list-style object-fit fill stroke'
).split(' ');

const INHERITED = new Set(
  (
    'color font-family font-size font-weight font-style line-height letter-spacing text-align ' +
    'text-transform white-space list-style fill stroke'
  ).split(' '),
);

/** Properties whose computed value, not the measured one, says what the design meant. */
const AS_WRITTEN = new Set(
  'width height margin-top margin-right margin-bottom margin-left flex-basis'.split(' '),
);

function valueOf(element: Element, style: CSSStyleDeclaration, property: string): string {
  if (AS_WRITTEN.has(property)) {
    return element.computedStyleMap().get(property)?.toString() ?? '';
  }
  return style.getPropertyValue(property);
}

export class Defaults {
  readonly #frame = document.createElement('iframe');
  readonly #known = new Map<string, Map<string, string>>();

  constructor() {
    this.#frame.setAttribute('aria-hidden', 'true');
    this.#frame.style.cssText = 'position:fixed;left:-99999px;width:10px;height:10px';
    document.documentElement.append(this.#frame);
  }

  #of(element: Element): Map<string, string> {
    const key = `${element.namespaceURI ?? ''} ${element.localName}`;
    let known = this.#known.get(key);
    const view = this.#frame.contentDocument;
    if (known === undefined && view !== null) {
      const bare = view.createElementNS(element.namespaceURI, element.localName);
      view.body.append(bare);
      const style = view.defaultView?.getComputedStyle(bare);
      known = new Map(PROPERTIES.map((name) => [name, style ? valueOf(bare, style, name) : '']));
      this.#known.set(key, known);
      bare.remove();
    }
    return known ?? new Map<string, string>();
  }

  /** The style attribute that gives a bare element the look of this one. */
  styleOf(element: Element): string {
    const style = getComputedStyle(element);
    const parent = element.parentElement ? getComputedStyle(element.parentElement) : null;
    const usual = this.#of(element);
    const written: string[] = [];
    for (const property of PROPERTIES) {
      const value = valueOf(element, style, property);
      const inherited = INHERITED.has(property) && parent !== null;
      const expected = inherited ? parent.getPropertyValue(property) : usual.get(property);
      if (value !== '' && value !== expected) written.push(`${property}:${value}`);
    }
    return written.join(';');
  }

  close(): void {
    this.#frame.remove();
  }
}
