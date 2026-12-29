import type { Action, Path } from '../expression/actions.ts';
import type { Environment, Segment } from '../expression/expression.ts';
import { format, truthy } from '../expression/values.ts';
import type { Value } from '../expression/values.ts';
import { Scope } from './scope.ts';
import { readPath } from './state.ts';
import { ADDRESS } from './template.ts';
import type { ElementTemplate, Template } from './template.ts';

/** An element as it should be now. */
export interface ElementView {
  readonly kind: 'element';
  readonly key: string;
  readonly template: ElementTemplate;
  readonly attributes: ReadonlyMap<string, string>;
  readonly children: readonly View[];
  readonly handlers: Handlers;
}

export interface TextView {
  readonly kind: 'text';
  readonly key: string;
  readonly text: string;
}

export type View = ElementView | TextView;

/** What an element does, with the names it sees. */
export interface Handlers {
  readonly events: ReadonlyMap<string, readonly Action[]>;
  readonly model: Path | null;
  readonly environment: Environment;
}

export const renderAll = (templates: readonly Template[], environment: Environment): View[] =>
  renderList(templates, new Scope(environment));

function renderList(templates: readonly Template[], scope: Scope): View[] {
  return templates.flatMap((template, index): View[] =>
    template.kind === 'text'
      ? [
          {
            kind: 'text',
            key: scope.identify(`#${String(index)}`),
            text: join(template.segments, scope.environment),
          },
        ]
      : occurrences(template, scope).map((entry) => renderElement(template, entry)),
  );
}

/** Where an element shows now: once, once per entry of its list, or nowhere. */
function occurrences(template: ElementTemplate, scope: Scope): Scope[] {
  const { repeat, condition } = template;
  const scopes = repeat === null ? [scope] : scope.repeat(repeat);
  return condition === null
    ? scopes
    : scopes.filter(({ environment }) => truthy(condition(environment)));
}

function renderElement(template: ElementTemplate, scope: Scope): View {
  const { events, model } = template;
  return {
    kind: 'element',
    key: scope.identify(template.address),
    template,
    attributes: renderAttributes(template, scope),
    children: renderList(template.children, scope),
    handlers: { events, model, environment: scope.environment },
  };
}

function renderAttributes(template: ElementTemplate, scope: Scope): Map<string, string> {
  const { environment } = scope;
  const attributes = new Map<string, string>();
  for (const { name, segments } of template.attributes) {
    const value = attributeValue(segments, environment);
    if (value !== null) {
      attributes.set(name, value);
    }
  }
  attributes.set(ADDRESS, scope.place(template.address));
  if (template.model !== null) {
    showModel(attributes, readPath(template.model, environment));
  }
  return attributes;
}

/** The text of an attribute, or null when its only expression says to leave it out. */
function attributeValue(segments: readonly Segment[], environment: Environment): string | null {
  const [only] = segments;
  if (segments.length !== 1 || only === undefined || typeof only === 'string') {
    return join(segments, environment);
  }
  const value = only.expression(environment);
  if (value === null || value === false) {
    return null;
  }
  return value === true ? '' : format(value);
}

/** Shows the bound value the way each kind of field needs it. */
function showModel(attributes: Map<string, string>, value: Value): void {
  const type = attributes.get('type');
  if (type !== 'checkbox' && type !== 'radio') {
    attributes.set('value', format(value));
    return;
  }
  const isOn = type === 'radio' ? attributes.get('value') === format(value) : truthy(value);
  attributes.delete('checked');
  if (isOn) {
    attributes.set('checked', '');
  }
}

const join = (segments: readonly Segment[], environment: Environment): string =>
  segments
    .map((segment) =>
      typeof segment === 'string' ? segment : format(segment.expression(environment)),
    )
    .join('');
