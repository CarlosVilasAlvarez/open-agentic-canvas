export interface Rule {
  selector: string;
  style: CSSStyleDeclaration;
  /** The root of the @scope around the rule, empty when there is none. */
  scope: string;
}

interface Grouping {
  cssRules?: CSSRuleList;
  start?: string;
}

interface Found {
  rule: CSSRule;
  scope: string;
}

const applies = (rule: CSSRule): boolean =>
  !(rule instanceof CSSMediaRule) || matchMedia(rule.conditionText).matches;

function* rulesIn(
  rules: CSSRuleList,
  enters: (rule: CSSRule) => boolean,
  scope: string,
): Generator<Found> {
  for (const rule of rules) {
    yield { rule, scope };
    const { cssRules, start } = rule as Grouping;
    if (cssRules !== undefined && enters(rule)) {
      yield* rulesIn(cssRules, enters, start ?? scope);
    }
  }
}

function allRules(enters: (rule: CSSRule) => boolean = () => true): Found[] {
  return [...document.styleSheets].flatMap((sheet) => {
    try {
      return [...rulesIn(sheet.cssRules, enters, '')];
    } catch {
      // The browser hides the rules of a linked sheet, such as that of a web font.
      return [];
    }
  });
}

export function styleRules(): Rule[] {
  return allRules(applies).flatMap(({ rule, scope }) =>
    rule instanceof CSSStyleRule ? [{ selector: rule.selectorText, style: rule.style, scope }] : [],
  );
}

export function honoursReducedMotion(): boolean {
  return allRules().some(
    ({ rule }) =>
      rule instanceof CSSMediaRule && rule.conditionText.includes('prefers-reduced-motion'),
  );
}

const LENGTH = /([\d.]+)(px|em|rem)/g;
const FONT_SIZE = 16;

export const widthsIn = (condition: string): number[] =>
  condition
    .split(/\band\b|\bor\b|,/)
    .filter((part) => /\bwidth\b/.test(part))
    .flatMap((part) => [...part.matchAll(LENGTH)])
    .map(([, amount, unit]) => Math.round(Number(amount) * (unit === 'px' ? 1 : FONT_SIZE)));

export function breakpoints(): number[] {
  const widths = allRules().flatMap(({ rule }) =>
    rule instanceof CSSMediaRule ? widthsIn(rule.conditionText) : [],
  );
  return [...new Set(widths)].sort((a, b) => a - b);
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
