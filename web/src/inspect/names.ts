const BY_TAG: Record<string, string> = {
  a: 'link',
  article: 'article',
  aside: 'complementary',
  button: 'button',
  dialog: 'dialog',
  footer: 'contentinfo',
  form: 'form',
  header: 'banner',
  h1: 'heading',
  h2: 'heading',
  h3: 'heading',
  h4: 'heading',
  h5: 'heading',
  h6: 'heading',
  img: 'img',
  li: 'listitem',
  main: 'main',
  nav: 'navigation',
  ol: 'list',
  select: 'combobox',
  summary: 'button',
  table: 'table',
  textarea: 'textbox',
  ul: 'list',
};

const BY_INPUT: Record<string, string> = {
  button: 'button',
  checkbox: 'checkbox',
  image: 'button',
  radio: 'radio',
  range: 'slider',
  reset: 'button',
  search: 'searchbox',
  submit: 'button',
};

export function roleOf(tag: string, type: string, explicit: string, hasHref: boolean): string {
  if (explicit !== '') return explicit.split(' ')[0] ?? '';
  if (tag === 'input') return type === 'hidden' ? '' : (BY_INPUT[type] ?? 'textbox');
  if (tag === 'a' && !hasHref) return '';
  return BY_TAG[tag] ?? '';
}

export const elementRole = (element: Element): string =>
  roleOf(
    element.localName,
    element.getAttribute('type')?.toLowerCase() ?? '',
    element.getAttribute('role') ?? '',
    element.hasAttribute('href'),
  );

export const INTERACTIVE_ROLES: ReadonlySet<string> = new Set([
  'button',
  'checkbox',
  'combobox',
  'link',
  'menuitem',
  'option',
  'radio',
  'searchbox',
  'slider',
  'switch',
  'tab',
  'textbox',
]);

const NAMED_BY_CONTENT: ReadonlySet<string> = new Set([
  'button',
  'checkbox',
  'heading',
  'link',
  'menuitem',
  'option',
  'radio',
  'switch',
  'tab',
]);

const tidy = (text: string): string => text.replace(/\s+/g, ' ').trim();

function contentText(element: Element): string {
  const parts: string[] = [];
  for (const node of element.childNodes) {
    if (node instanceof Text) {
      parts.push(node.data);
    } else if (node instanceof Element && node.getAttribute('aria-hidden') !== 'true') {
      parts.push(
        node.getAttribute('aria-label') ??
          node.getAttribute('alt') ??
          (node.matches('svg')
            ? (node.querySelector('title')?.textContent ?? '')
            : contentText(node)),
      );
    }
  }
  return tidy(parts.join(' '));
}

const referenced = (element: Element): string =>
  tidy(
    (element.getAttribute('aria-labelledby') ?? '')
      .split(/\s+/)
      .map((id) => (id === '' ? '' : (document.getElementById(id)?.textContent ?? '')))
      .join(' '),
  );

const labelText = (element: Element): string =>
  'labels' in element
    ? tidy([...((element as HTMLInputElement).labels ?? [])].map(contentText).join(' '))
    : '';

const DEFAULT_VALUES: Record<string, string> = { submit: 'Submit', reset: 'Reset' };

function ownValue(element: Element, role: string): string {
  if (element instanceof HTMLInputElement && role === 'button') {
    return element.value || (DEFAULT_VALUES[element.type] ?? element.getAttribute('alt') ?? '');
  }
  if (element instanceof HTMLImageElement) return element.alt;
  return '';
}

export function nameOf(element: Element, role: string): string {
  return (
    referenced(element) ||
    tidy(element.getAttribute('aria-label') ?? '') ||
    labelText(element) ||
    ownValue(element, role) ||
    (NAMED_BY_CONTENT.has(role) ? contentText(element) : '') ||
    tidy(element.getAttribute('title') ?? '')
  );
}
