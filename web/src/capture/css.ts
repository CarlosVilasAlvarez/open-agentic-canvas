// Text work on the rules of a captured page. Pure, so Node tests it.

/** The class of the element that stands for <html> and <body> in a board. */
export const PAGE = 'oac-page';

/** Splits a selector list at the commas that are not inside brackets or strings. */
export function selectors(list: string): string[] {
  const parts: string[] = [];
  let depth = 0;
  let quote = '';
  let from = 0;
  for (let at = 0; at < list.length; at++) {
    const char = list.charAt(at);
    if (quote !== '') {
      if (char === '\\') at++;
      else if (char === quote) quote = '';
    } else if (char === '"' || char === "'") quote = char;
    else if (char === '(' || char === '[') depth++;
    else if (char === ')' || char === ']') depth--;
    else if (char === ',' && depth === 0) {
      parts.push(list.slice(from, at).trim());
      from = at + 1;
    }
  }
  parts.push(list.slice(from).trim());
  return parts.filter((part) => part !== '');
}

const STATEFUL =
  /::?(?:-[\w-]+|hover|focus-visible|focus-within|focus|active|visited|link|target|checked|disabled|enabled|placeholder-shown|autofill|before|after|first-line|first-letter|placeholder|selection|marker|backdrop)(?:\([^)]*\))?/g;

/** What a selector matches when no one is touching the page, to know whether it is used. */
export function atRest(selector: string): string {
  return selector
    .replace(STATEFUL, '')
    .trim()
    .replace(/([>+~])$/, '$1 *')
    .replace(/^([>+~])/, '* $1')
    .replace(/^$/, '*');
}

const ROOTS = /(^|[\s>+~(,])(?:html|body|:root)(?![\w-])/g;
const TWICE = new RegExp(`\\.${PAGE}(?:\\s*>?\\s*\\.${PAGE})+`, 'g');

/** Points rules about the document at the element that stands for it. */
export function forBoard(selector: string): string {
  return selector.replace(ROOTS, `$1.${PAGE}`).replace(TWICE, `.${PAGE}`);
}

/** Calls back for every url() of a piece of CSS and writes what it answers. */
export function mapUrls(css: string, map: (url: string) => string): string {
  return css.replace(
    /url\(\s*(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)'|([^)\s]*))\s*\)/g,
    (found, double?: string, single?: string, bare?: string) => {
      const url = double ?? single ?? bare ?? '';
      return url === '' || url.startsWith('#') ? found : `url("${map(url)}")`;
    },
  );
}

/** Style sheets of font services are linked, not copied. */
export const isFontService = (href: string): boolean =>
  /^https:\/\/(fonts\.googleapis\.com|fonts\.bunny\.net|use\.typekit\.net|api\.fontshare\.com)\//.test(
    href,
  );
