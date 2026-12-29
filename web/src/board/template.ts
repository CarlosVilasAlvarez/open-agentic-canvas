import { parseActions } from '../expression/actions.ts';
import type { Action, Path } from '../expression/actions.ts';
import { parseExpression, parseHoles, readRepeatHead } from '../expression/expression.ts';
import type { Expression, Segment } from '../expression/expression.ts';
import { ADDRESS } from '../shared/dom.ts';
import type { Repeat } from './scope.ts';

export interface ElementTemplate {
  readonly kind: 'element';
  readonly tag: string;
  readonly namespace: string | null;
  /** Without the position in a repeat. */
  readonly address: string;
  readonly attributes: readonly AttributeTemplate[];
  readonly events: ReadonlyMap<string, readonly Action[]>;
  readonly model: Path | null;
  readonly condition: Expression | null;
  readonly repeat: Repeat | null;
  readonly children: readonly Template[];
}

export interface TextTemplate {
  readonly kind: 'text';
  readonly segments: readonly Segment[];
}

export type Template = ElementTemplate | TextTemplate;

export interface AttributeTemplate {
  readonly name: string;
  readonly segments: readonly Segment[];
}

const EVENT = 'data-on-';
const OWN = new Set(['data-if', 'data-each', 'data-model']);

class RepeatError extends Error {}

export function readTemplates(parent: Node): Template[] {
  return [...parent.childNodes].flatMap((node): Template[] => {
    if (node instanceof Text) {
      return [{ kind: 'text', segments: parseHoles(node.data) }];
    }
    return node instanceof Element ? [readElement(node)] : [];
  });
}

function readElement(element: Element): ElementTemplate {
  const events = new Map<string, Action[]>();
  const attributes: AttributeTemplate[] = [];
  for (const { name, value } of element.attributes) {
    if (name.startsWith(EVENT)) {
      events.set(name.slice(EVENT.length), parseActions(value));
    } else if (!OWN.has(name)) {
      attributes.push({ name, segments: parseHoles(value) });
    }
  }
  const model = element.getAttribute('data-model');
  const condition = element.getAttribute('data-if');
  const repeat = element.getAttribute('data-each');
  return {
    kind: 'element',
    tag: element.localName,
    namespace: element.namespaceURI,
    address: element.getAttribute(ADDRESS) ?? '',
    attributes,
    events,
    model: model === null ? null : (parseActions(`${model} = null`)[0]?.path ?? null),
    condition: condition === null ? null : parseExpression(condition),
    repeat: repeat === null ? null : readRepeat(repeat),
    children: readTemplates(element),
  };
}

function readRepeat(source: string): Repeat {
  const head = readRepeatHead(source);
  if (head === null) {
    throw new RepeatError(`data-each="${source}" is not "item in list"`);
  }
  return { ...head, list: parseExpression(head.list) };
}
