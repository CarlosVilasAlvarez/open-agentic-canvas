// Writes a captured tree as the strict HTML that boards are written in. Pure, so Node tests it.

export interface Tree {
  tag: string;
  attributes: [string, string][];
  children: (Tree | string)[];
}

const VOID = new Set('area base br col embed hr img input link meta source track wbr'.split(' '));
const BLOCKS = new Set(
  (
    'address article aside blockquote center details dialog dd div dl dt fieldset figcaption ' +
    'figure footer form h1 h2 h3 h4 h5 h6 header hgroup hr li main menu nav ol p pre search ' +
    'section summary table ul'
  ).split(' '),
);
/** Elements that hide an outer paragraph from a block inside them. */
const BARRIERS = new Set('button caption marquee math object svg table td template th'.split(' '));
const RENAMED: Record<string, string> = {
  html: 'div',
  head: 'div',
  body: 'div',
  slot: 'span',
  plaintext: 'div',
  xmp: 'div',
  listing: 'pre',
};
const NESTED: Record<string, string> = { a: 'span', button: 'span', form: 'div' };
const ATTRIBUTE = /^[A-Za-z_:@#][\w:.@#-]*$/;

const escapeText = (text: string): string =>
  text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');

/** Text of a page is never an expression of the board. */
export const literal = (text: string): string => text.replaceAll('{{', '{\u200b{');

const escapeAttribute = (value: string): string => escapeText(value).replaceAll('"', '&quot;');

const hasBlock = (node: Tree): boolean =>
  node.children.some(
    (child) =>
      typeof child !== 'string' &&
      (BLOCKS.has(child.tag) || (!BARRIERS.has(child.tag) && hasBlock(child))),
  );

function tagOf(node: Tree, open: ReadonlySet<string>): string {
  const tag = RENAMED[node.tag] ?? node.tag;
  if (!/^[A-Za-z][\w.-]*$/.test(tag)) return 'div';
  if (tag.startsWith('c-')) return `x-${tag}`;
  if (tag === 'p' && hasBlock(node)) return 'div';
  return (open.has(tag) ? NESTED[tag] : undefined) ?? tag;
}

/** A browser adds a tbody around rows of a table, so it is written. */
function withBody(tag: string, children: (Tree | string)[]): (Tree | string)[] {
  if (tag !== 'table' || !children.some((c) => typeof c !== 'string' && c.tag === 'tr')) {
    return children;
  }
  return [{ tag: 'tbody', attributes: [], children }];
}

export function serialize(node: Tree | string, open: ReadonlySet<string> = new Set()): string {
  if (typeof node === 'string') {
    return escapeText(literal(node));
  }
  const tag = tagOf(node, open);
  const attributes = node.attributes
    .filter(([name]) => ATTRIBUTE.test(name))
    .map(([name, value]) => ` ${name}="${escapeAttribute(literal(value))}"`)
    .join('');
  if (VOID.has(tag)) {
    return `<${tag}${attributes}>`;
  }
  const inside = new Set(open).add(tag);
  const children = withBody(tag, node.children)
    .map((child) => serialize(child, inside))
    .join('');
  return `<${tag}${attributes}>${children}</${tag}>`;
}
