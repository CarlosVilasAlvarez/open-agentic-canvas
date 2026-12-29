// Which computed styles are worth telling: those that are neither the initial value nor the one
// inherited from the parent.

export type Read = (property: string) => string;

/** Properties that children inherit: told only where they change. */
const INHERITED: Record<string, string> = {
  color: '',
  'font-family': '',
  'font-size': '16px',
  'font-weight': '400',
  'line-height': 'normal',
  'letter-spacing': 'normal',
  'text-align': 'start',
};

/** Properties with an initial value that says nothing. */
const INITIAL: Record<string, string[]> = {
  'flex-direction': ['row'],
  'flex-wrap': ['nowrap'],
  'justify-content': ['normal'],
  'align-items': ['normal'],
  gap: ['normal', 'normal normal', '0px'],
  'grid-template-columns': ['none'],
  'flex-grow': ['0'],
  'min-width': ['auto', '0px'],
  'max-width': ['none'],
  'min-height': ['auto', '0px'],
  'max-height': ['none'],
  padding: ['0px'],
  margin: ['0px'],
  'background-color': ['rgba(0, 0, 0, 0)', 'transparent'],
  'background-image': ['none'],
  'border-radius': ['0px'],
  'box-shadow': ['none'],
  opacity: ['1'],
  overflow: ['visible', 'clip'],
  transform: ['none', 'matrix(1, 0, 0, 1, 0, 0)'],
  'z-index': ['auto'],
};

export const PROPERTIES: readonly string[] = [
  'display',
  'position',
  'top',
  'right',
  'bottom',
  'left',
  'border-top-width',
  'border-top-style',
  'border-top-color',
  'border-bottom-width',
  'border-bottom-style',
  'border-bottom-color',
  'border-left-width',
  'border-left-style',
  'border-left-color',
  'border-right-width',
  'border-right-style',
  'border-right-color',
  ...Object.keys(INITIAL),
  ...Object.keys(INHERITED),
];

const isFlexOrGrid = (display: string): boolean => /flex|grid/.test(display);
const CONTAINER_ONLY = new Set([
  'flex-direction',
  'flex-wrap',
  'justify-content',
  'align-items',
  'gap',
  'grid-template-columns',
]);

function borders(read: Read, out: Record<string, string>): void {
  const sides = ['top', 'right', 'bottom', 'left'].map((side) =>
    ['', 'none'].includes(read(`border-${side}-style`)) || read(`border-${side}-width`) === '0px'
      ? ''
      : `${read(`border-${side}-width`)} ${read(`border-${side}-style`)} ${read(`border-${side}-color`)}`,
  );
  if (sides.every((side) => side === sides[0])) {
    if (sides[0]) out.border = sides[0];
    return;
  }
  for (const [index, side] of ['top', 'right', 'bottom', 'left'].entries()) {
    const value = sides[index];
    if (value) out[`border-${side}`] = value;
  }
}

function position(read: Read, out: Record<string, string>): void {
  const value = read('position');
  if (value === 'static') return;
  out.position = value;
  const inset = ['top', 'right', 'bottom', 'left']
    .map((side) => ({ side, offset: read(side) }))
    .filter(({ offset }) => offset !== 'auto' && offset !== '')
    // A box that is only positioned for its children has no offsets to speak of.
    .filter(({ offset }) => value !== 'relative' || offset !== '0px');
  if (inset.length > 0) out.inset = inset.map(({ side, offset }) => `${side} ${offset}`).join(' ');
}

/** `parent` is null when there is nothing above, so inherited values are compared with the initial ones. */
export function pickStyles(read: Read, parent: Read | null): Record<string, string> {
  const out: Record<string, string> = {};
  const display = read('display');
  if (display !== 'block' && display !== 'inline') out.display = display;
  position(read, out);
  for (const [property, initial] of Object.entries(INITIAL)) {
    const value = read(property);
    const skipped = CONTAINER_ONLY.has(property) && !isFlexOrGrid(display);
    if (value !== '' && !initial.includes(value) && !skipped) out[property] = value;
  }
  for (const [property, initial] of Object.entries(INHERITED)) {
    const value = read(property);
    const inherited = parent === null ? initial : parent(property);
    if (value !== '' && value !== inherited) out[property] = value;
  }
  borders(read, out);
  return out;
}
