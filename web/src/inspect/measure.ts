// The measured tree of the page.
import {
  ADDRESS,
  addressed,
  boxOf,
  idOf,
  isVisible,
  ownText,
  parentsOf,
  textRects,
} from './dom.ts';
import { countLines, rounded } from './geometry.ts';
import { nameOf, roleOf } from './names.ts';
import { styleRules, usedVariables } from './rules-css.ts';
import type { Rule } from './rules-css.ts';
import { PROPERTIES, pickStyles } from './styles.ts';
import type { Read } from './styles.ts';
import type { Measured } from './types.ts';

const TEXT_LIMIT = 200;

function reader(element: Element): Read {
  const style = getComputedStyle(element);
  const values = new Map(PROPERTIES.map((name) => [name, style.getPropertyValue(name)]));
  return (property) => values.get(property) ?? style.getPropertyValue(property);
}

/** The nearest element above that has an address, or the body. */
const above = (element: Element): Element =>
  element.parentElement?.closest(`[${ADDRESS}]`) ?? document.body;

function measureOne(element: Element, rules: readonly Rule[]): Omit<Measured, 'parent'> {
  const role = roleOf(
    element.localName,
    element.getAttribute('type')?.toLowerCase() ?? '',
    element.getAttribute('role') ?? '',
    element.hasAttribute('href'),
  );
  const styles = pickStyles(reader(element), reader(above(element)));
  const vars = usedVariables(element, rules, Object.keys(styles));
  const component = element.getAttribute('data-c')?.split(' ')[0];
  const classes = [...element.classList];
  return {
    id: idOf(element),
    tag: element.localName,
    ...(component === undefined ? {} : { component }),
    role,
    name: nameOf(element, role).slice(0, TEXT_LIMIT),
    text: ownText(element).slice(0, TEXT_LIMIT),
    box: rounded(boxOf(element)),
    visible: isVisible(element),
    styles,
    ...(Object.keys(vars).length === 0 ? {} : { vars }),
    ...(classes.length === 0 ? {} : { classes }),
    lines: countLines(textRects(element)),
  };
}

export function measureElements(): Measured[] {
  const elements = addressed();
  const parents = parentsOf(elements);
  const rules = styleRules();
  return elements.map((element, index) => ({
    ...measureOne(element, rules),
    parent: parents[index] ?? -1,
  }));
}
