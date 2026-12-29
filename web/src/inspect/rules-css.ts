// The style rules of the page, flattened, to know which variables an element's styles come from and
// whether motion is turned down for those who ask.

export interface Rule {
  selector: string;
  style: CSSStyleDeclaration;
  /** The root of the @scope around the rule, empty when there is none. */
  scope: string;
}

interface Grouping {
  cssRules?: CSSRuleList;
  conditionText?: string;
  media?: MediaList;
  start?: string;
}

const applies = (rule: CSSRule): boolean =>
  !(rule instanceof CSSMediaRule) || matchMedia(rule.conditionText).matches;

function walk(
  rules: CSSRuleList,
  scope: string,
  visit: (rule: CSSRule, scope: string) => void,
): void {
  for (const rule of rules) {
    visit(rule, scope);
    const { cssRules, start } = rule as Grouping;
    if (cssRules !== undefined && applies(rule)) {
      walk(cssRules, start ?? scope, visit);
    }
  }
}

function eachRule(visit: (rule: CSSRule, scope: string) => void): void {
  for (const sheet of document.styleSheets) {
    walk(sheet.cssRules, '', visit);
  }
}

export function styleRules(): Rule[] {
  const found: Rule[] = [];
  eachRule((rule, scope) => {
    if (rule instanceof CSSStyleRule) {
      found.push({ selector: rule.selectorText, style: rule.style, scope });
    }
  });
  return found;
}

export function honoursReducedMotion(): boolean {
  let found = false;
  for (const sheet of document.styleSheets) {
    const scan = (rules: CSSRuleList): void => {
      for (const rule of rules) {
        found ||=
          rule instanceof CSSMediaRule && rule.conditionText.includes('prefers-reduced-motion');
        const inner = (rule as Grouping).cssRules;
        if (inner !== undefined) scan(inner);
      }
    };
    scan(sheet.cssRules);
  }
  return found;
}

const LENGTH = /([\d.]+)(px|em|rem)/g;
const FONT_SIZE = 16;

/** The widths in a condition of @media, in pixels. */
export const widthsIn = (condition: string): number[] =>
  condition
    .split(/\band\b|\bor\b|,/)
    .filter((part) => /\bwidth\b/.test(part))
    .flatMap((part) => [...part.matchAll(LENGTH)])
    .map(([, amount, unit]) => Math.round(Number(amount) * (unit === 'px' ? 1 : FONT_SIZE)));

/** The widths of the window at which the styles of the page change. */
export function breakpoints(): number[] {
  const found = new Set<number>();
  const scan = (rules: CSSRuleList): void => {
    for (const rule of rules) {
      if (rule instanceof CSSMediaRule) {
        for (const width of widthsIn(rule.conditionText)) found.add(width);
      }
      const inner = (rule as Grouping).cssRules;
      if (inner !== undefined) scan(inner);
    }
  };
  for (const sheet of document.styleSheets) scan(sheet.cssRules);
  return [...found].sort((a, b) => a - b);
}

function matches(element: Element, { selector, scope }: Rule): boolean {
  try {
    if (scope === '') return element.matches(selector);
    const scoped = selector.replaceAll(':scope', `:is(${scope})`);
    return element.closest(scope) !== null && element.matches(scoped);
  } catch {
    // A selector that only works inside its rule, such as a nested one, names no element here.
    return false;
  }
}

/** The declarations that may set a property, itself or through a shorthand. */
const WRITTEN_AS: Record<string, string[]> = {
  'background-color': ['background-color', 'background'],
  'background-image': ['background-image', 'background'],
  'border-radius': ['border-radius'],
  border: ['border', 'border-color', 'border-width'],
  color: ['color'],
  'font-family': ['font-family', 'font'],
  'font-size': ['font-size', 'font'],
  'font-weight': ['font-weight', 'font'],
  'line-height': ['line-height', 'font'],
  padding: ['padding', 'padding-top', 'padding-left', 'padding-block', 'padding-inline'],
  margin: ['margin', 'margin-top', 'margin-left', 'margin-block', 'margin-inline'],
};

export function variablesIn(value: string): string[] {
  return [...value.matchAll(/var\(\s*--([\w-]+)/g)].map((match) => match[1] ?? '');
}

export function usedVariables(
  element: Element,
  rules: readonly Rule[],
  properties: readonly string[],
): Record<string, string[]> {
  const declarations = [
    ...rules.filter((rule) => matches(element, rule)).map((rule) => rule.style),
    ...(element instanceof HTMLElement || element instanceof SVGElement ? [element.style] : []),
  ];
  const found: Record<string, string[]> = {};
  for (const property of properties) {
    const names = (WRITTEN_AS[property] ?? [property]).flatMap((written) =>
      declarations.flatMap((style) => variablesIn(style.getPropertyValue(written))),
    );
    if (names.length > 0) found[property] = [...new Set(names)];
  }
  return found;
}
