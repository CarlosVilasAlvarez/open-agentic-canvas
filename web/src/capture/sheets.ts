// The page's own style sheets, without the rules that nothing uses.
import type { Assets } from './assets.ts';
import { atRest, forBoard, isFontService, mapUrls, selectors } from './css.ts';

export interface Sheets {
  css: string;
  imports: string[];
  /** A sheet could not be read, so the computed styles have to be written instead. */
  unreadable: boolean;
}

interface Walk {
  assets: Assets;
  found: Sheets;
}

function isUsed(selector: string): boolean {
  try {
    return document.querySelector(atRest(selector)) !== null;
  } catch {
    // A selector that cannot be asked about is kept.
    return true;
  }
}

function styleRule(rule: CSSStyleRule): string {
  const used = selectors(rule.selectorText).filter(isUsed);
  if (used.length === 0) return '';
  const written = used.map(forBoard).join(',');
  return written + rule.cssText.slice(rule.cssText.indexOf('{'));
}

function grouping(rule: CSSGroupingRule, walk: Walk, from: string): string {
  const inside = [...rule.cssRules].map((child) => write(child, walk, from)).join('');
  if (inside === '') return '';
  return `${rule.cssText.slice(0, rule.cssText.indexOf('{'))}{${inside}}`;
}

function write(rule: CSSRule, walk: Walk, from: string): string {
  if (rule instanceof CSSImportRule) {
    read(rule.styleSheet, walk, rule.href);
    return '';
  }
  if (rule instanceof CSSStyleRule) {
    return mapUrls(styleRule(rule), (url) => walk.assets.add(url, from));
  }
  if (rule instanceof CSSGroupingRule) {
    return grouping(rule, walk, from);
  }
  return mapUrls(rule.cssText, (url) => walk.assets.add(url, from));
}

function read(sheet: CSSStyleSheet | null, walk: Walk, href: string): void {
  const address = sheet?.href ?? walk.assets.absolute(href);
  if (address !== '' && isFontService(address)) {
    walk.found.imports.push(address);
    return;
  }
  try {
    for (const rule of sheet?.cssRules ?? []) {
      walk.found.css += write(rule, walk, sheet?.href ?? '');
    }
  } catch {
    walk.found.unreadable = true;
  }
}

export function readSheets(assets: Assets): Sheets {
  const walk: Walk = { assets, found: { css: '', imports: [], unreadable: false } };
  for (const sheet of [...document.styleSheets, ...document.adoptedStyleSheets]) {
    if (!sheet.disabled) read(sheet, walk, '');
  }
  return walk.found;
}
