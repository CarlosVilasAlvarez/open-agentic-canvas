// What the mouse looks like where it works like a finger: the round mark that browsers use for touch,
// smaller and darker while it presses.

const HALF = 16;

function mark(radius: number, fill: number): string {
  const circle = (r: number, look: string): string =>
    `<circle cx="${String(HALF)}" cy="${String(HALF)}" r="${String(r)}" ${look}/>`;
  const side = String(HALF * 2);
  const svg =
    `<svg xmlns="http://www.w3.org/2000/svg" width="${side}" height="${side}">` +
    circle(radius, `fill="#000" fill-opacity="${String(fill)}" stroke="#fff" stroke-width="2"`) +
    circle(radius + 1.5, 'fill="none" stroke="#000" stroke-opacity="0.45"') +
    '</svg>';
  return `url("data:image/svg+xml,${encodeURIComponent(svg)}") ${String(HALF)} ${String(HALF)}`;
}

/** Text fields keep their own cursor: they are typed in with the computer's keyboard. */
const EVERYWHERE = '*:not(input, textarea, [contenteditable])';

function sheet(cursor: string): CSSStyleSheet {
  const style = new CSSStyleSheet();
  style.replaceSync(`${EVERYWHERE} { cursor: ${cursor} !important; }`);
  return style;
}

export class Finger {
  readonly #pressed = sheet(`${mark(9, 0.55)}, grabbing`);

  constructor() {
    this.#pressed.disabled = true;
    document.adoptedStyleSheets.push(sheet(`${mark(13, 0.3)}, grab`), this.#pressed);
  }

  press(isDown: boolean): void {
    this.#pressed.disabled = !isDown;
  }
}
