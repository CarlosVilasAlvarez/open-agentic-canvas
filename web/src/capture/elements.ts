// What is on a page, to compare it with another element by element.

export interface Seen {
  oid: string;
  testid: string;
  id: string;
  text: string;
  tag: string;
  box: { x: number; y: number; w: number; h: number };
  color: string;
  background: string;
  font: string;
}

const ownText = (element: Element): string =>
  [...element.childNodes]
    .filter((node) => node.nodeType === Node.TEXT_NODE)
    .map((node) => node.textContent ?? '')
    .join(' ')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, 80);

function see(element: Element): Seen | null {
  const rect = element.getBoundingClientRect();
  const style = getComputedStyle(element);
  if (rect.width === 0 || rect.height === 0 || style.visibility === 'hidden') return null;
  return {
    oid: element.getAttribute('data-oid') ?? '',
    testid: element.getAttribute('data-testid') ?? '',
    id: element.getAttribute('data-id') ?? element.id,
    text: ownText(element),
    tag: element.localName,
    box: {
      x: Math.round(rect.x + scrollX),
      y: Math.round(rect.y + scrollY),
      w: Math.round(rect.width),
      h: Math.round(rect.height),
    },
    color: style.color,
    background: style.backgroundColor,
    font: `${style.fontWeight} ${style.fontSize} ${style.fontFamily.split(',')[0] ?? ''}`,
  };
}

export const elements = (): Seen[] =>
  [...document.body.querySelectorAll('*')].flatMap((element) => see(element) ?? []);
