// Turns the page as it is now into the content of a board.
import { Assets } from './assets.ts';
import type { Asset } from './assets.ts';
import { Defaults } from './computed.ts';
import { mapUrls, PAGE } from './css.ts';
import { Names } from './pin.ts';
import { serialize } from './serialize.ts';
import type { Tree } from './serialize.ts';
import { readSheets } from './sheets.ts';

export interface Capture {
  html: string;
  css: string;
  imports: string[];
  assets: Asset[];
  title: string;
  height: number;
}

const DROPPED = new Set(
  'script noscript style link meta template base title source track param'.split(' '),
);
const BOXES = new Set('iframe video audio object embed canvas'.split(' '));
/** Attributes that run code or that a board would read as its own. */
const REFUSED =
  /^(on|data-on-|data-if$|data-each$|data-model$|data-state$|data-props$|data-id$|data-oid$|data-c$|data-transition$|nonce$|integrity$|srcset$|sizes$|crossorigin$|ping$)/;

export interface Walk {
  assets: Assets;
  names: Names;
  computed: Defaults | null;
}

const picture = (src: string, element: Element): Tree => {
  const { width, height } = element.getBoundingClientRect();
  return {
    tag: 'img',
    attributes: [
      ['src', src],
      ['width', String(Math.round(width))],
      ['height', String(Math.round(height))],
      ['alt', element.getAttribute('aria-label') ?? ''],
    ],
    children: [],
  };
};

/** What cannot be copied keeps its place: a picture of it, or an empty box of its size. */
function standIn(element: Element, walk: Walk): Tree | null {
  const { width, height } = element.getBoundingClientRect();
  if (width <= 2 || height <= 2) return null;
  const painted = element instanceof HTMLCanvasElement ? drawn(element) : '';
  const poster = element.getAttribute('poster') ?? '';
  const source = painted || poster;
  if (source !== '') return keepLook(element, picture(walk.assets.add(source), element), walk);
  const style = `display:inline-block;width:${String(Math.round(width))}px;height:${String(Math.round(height))}px;background:#e5e5e5`;
  return { tag: 'div', attributes: [['style', style]], children: [] };
}

function drawn(canvas: HTMLCanvasElement): string {
  try {
    return canvas.toDataURL();
  } catch {
    // A canvas with pictures of another site cannot be read.
    return '';
  }
}

function keepLook(element: Element, tree: Tree, walk: Walk): Tree {
  const style = walk.computed?.styleOf(element) ?? element.getAttribute('style') ?? '';
  const classes = element.getAttribute('class') ?? '';
  if (style !== '') tree.attributes.push(['style', style]);
  if (classes !== '') tree.attributes.push(['class', classes]);
  return tree;
}

type Rewrite = (element: Element, value: string, walk: Walk) => string;

/** The attributes that point at something, by tag and name. */
const REWRITES = new Map<string, Rewrite>([
  [
    'img src',
    (element, value, walk) => {
      const chosen = element instanceof HTMLImageElement ? element.currentSrc : '';
      return walk.assets.add(/^https?:|^data:/.test(chosen) ? chosen : value);
    },
  ],
  ['image href', (_, value, walk) => walk.assets.add(value)],
  [
    'a href',
    (_, value, walk) => (value.startsWith('javascript:') ? '#' : walk.assets.absolute(value)),
  ],
]);

function attributeValue(element: Element, name: string, value: string, walk: Walk): string {
  if (name === 'style') return mapUrls(value, (url) => walk.assets.add(url));
  return REWRITES.get(`${element.localName} ${name}`)?.(element, value, walk) ?? value;
}

function attributesOf(element: Element, walk: Walk): [string, string][] {
  const kept: [string, string][] = [];
  for (const { name, value } of element.attributes) {
    if (REFUSED.test(name) || (walk.computed !== null && name === 'style')) continue;
    kept.push([name, attributeValue(element, name, value, walk)]);
  }
  const look = walk.computed?.styleOf(element) ?? '';
  if (look !== '') kept.push(['style', mapUrls(look, (url) => walk.assets.add(url))]);
  return kept;
}

/** What a field holds now is part of how the page looks. */
function current(element: Element, tree: Tree): void {
  if (
    element instanceof HTMLInputElement &&
    !['password', 'file', 'hidden'].includes(element.type)
  ) {
    tree.attributes = tree.attributes.filter(([name]) => name !== 'value' && name !== 'checked');
    if (element.value !== '') tree.attributes.push(['value', element.value]);
    if (element.checked) tree.attributes.push(['checked', '']);
  }
  if (element instanceof HTMLTextAreaElement) tree.children = [element.value];
}

function isTracker(element: Element): boolean {
  if (element instanceof HTMLInputElement) return element.type === 'hidden';
  return element instanceof HTMLImageElement && element.complete && element.naturalWidth <= 1;
}

function copy(node: Node, walk: Walk): Tree | string | null {
  if (node.nodeType === Node.TEXT_NODE) return node.textContent ?? '';
  if (!(node instanceof Element)) return null;
  if (DROPPED.has(node.localName) || isTracker(node)) return null;
  if (BOXES.has(node.localName)) return standIn(node, walk);
  const tree: Tree = { tag: node.localName, attributes: attributesOf(node, walk), children: [] };
  const id = walk.names.pin(node);
  if (id !== '') tree.attributes.push(['data-id', id]);
  const from = node.shadowRoot ?? node;
  tree.children = [...from.childNodes].flatMap((child) => copy(child, walk) ?? []);
  current(node, tree);
  return tree;
}

/** The element that stands for <html> and <body>. */
function rootOf(walk: Walk): Tree {
  const { body, documentElement } = document;
  const classes = [PAGE, documentElement.className, body.className]
    .filter((c) => c !== '')
    .join(' ');
  const attributes: [string, string][] = [
    ['class', classes],
    ['data-id', 'page'],
  ];
  if (walk.computed !== null) attributes.push(['style', walk.computed.styleOf(body)]);
  const children = [...body.childNodes].flatMap((child) => copy(child, walk) ?? []);
  return { tag: 'div', attributes, children };
}

/** What <body> looked like, which a div does not get from the browser. */
function baseCss(): string {
  const style = getComputedStyle(document.body);
  const background = [document.documentElement, document.body]
    .map((element) => getComputedStyle(element).backgroundColor)
    .find((color) => color !== 'rgba(0, 0, 0, 0)');
  return (
    `.${PAGE}{display:flow-root;min-height:calc(100vh - ${style.marginTop} - ${style.marginBottom});` +
    `margin:${style.margin};padding:${style.padding};` +
    `font-family:${style.fontFamily};font-size:${style.fontSize};line-height:${style.lineHeight};` +
    `color:${style.color};background-color:${background ?? '#fff'}}` +
    `@layer oac-reset{:where(.${PAGE},.${PAGE} *,.${PAGE} ::before,.${PAGE} ::after){box-sizing:content-box}` +
    `:where(.${PAGE} :is(button,select,input[type=button],input[type=submit],input[type=checkbox],input[type=radio],input[type=search])){box-sizing:border-box}}`
  );
}

export function capture(): Capture {
  const assets = new Assets(location.href);
  const sheets = readSheets(assets);
  const walk: Walk = {
    assets,
    names: new Names(),
    computed: sheets.unreadable ? new Defaults() : null,
  };
  const root = rootOf(walk);
  walk.computed?.close();
  const own = walk.computed === null ? sheets.css : keyframes(sheets.css);
  return {
    html: serialize(root),
    css: baseCss() + own,
    imports: sheets.imports,
    assets: assets.list,
    title: document.title,
    height: Math.ceil(document.documentElement.scrollHeight),
  };
}

/** With the styles written on the elements, only what they cannot say is still needed. */
function keyframes(css: string): string {
  const parsed = new CSSStyleSheet();
  parsed.replaceSync(css);
  return [...parsed.cssRules]
    .filter((rule) => rule instanceof CSSKeyframesRule || rule instanceof CSSFontFaceRule)
    .map((rule) => rule.cssText)
    .join('');
}
