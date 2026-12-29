// The width of the design, changed by the person while they use it.
const NARROWEST = 280;
const WIDEST = 3840;
/** How far an arrow key moves the edge, and with the shift key. */
const STEP = 10;
const LEAP = 100;
/** The design takes this long to get its new scale, as in the styles. */
const SETTLING = 200;

export interface WidthParts {
  /** The edge that is dragged, and the list of usual widths. */
  readonly edge: HTMLElement;
  readonly list: HTMLSelectElement;
}

const within = (width: number): number => Math.round(Math.min(WIDEST, Math.max(NARROWEST, width)));

/** The width after a key on the edge, or nothing when that key does not move it. */
export function widthAfterKey(key: string, isShifted: boolean, width: number): number | undefined {
  const by = isShifted ? LEAP : STEP;
  const widths: Record<string, number> = {
    ArrowLeft: width - by,
    ArrowRight: width + by,
    Home: NARROWEST,
    End: WIDEST,
  };
  const next = widths[key];
  return next === undefined ? undefined : within(next);
}

/** The design stays centred, so each pixel of the hand adds one on both sides. */
export const widthAfterDrag = (width: number, moved: number, scale: number): number =>
  within(width + (2 * moved) / scale);

/** Lets the person make the design wider and narrower, by its edge or from a list. */
export class LiveWidth {
  readonly #parts: WidthParts;
  readonly #own: number;
  readonly #changed: () => void;
  readonly #custom: HTMLOptionElement;
  #chosen: number | undefined;
  #scale = 1;
  #held: number | undefined;

  constructor(parts: WidthParts, own: number, changed: () => void) {
    this.#parts = parts;
    this.#own = own;
    this.#changed = changed;
    this.#custom = new Option();
    this.#custom.hidden = true;
    parts.list.append(this.#custom);
    const [first] = parts.list.options;
    if (first !== undefined) first.textContent = `Own width, ${String(own)}`;
    parts.list.addEventListener('change', () => {
      this.#choose(parts.list.value === '' ? undefined : Number(parts.list.value));
    });
    this.#listenToKeys();
    this.#listenToDrag();
    this.#tell();
  }

  /** The width the person chose, or nothing while the design has its own. */
  get chosen(): number | undefined {
    return this.#chosen;
  }

  /** While the edge is dragged the design keeps its scale, or the edge would not follow the hand. */
  get heldScale(): number | undefined {
    return this.#held;
  }

  /** Puts the edge where the design ends. */
  place(shown: { readonly width: number; readonly scale: number }, room: number): void {
    const { edge } = this.#parts;
    this.#scale = shown.scale;
    const outside = (shown.width * shown.scale) / 2;
    const at = Math.min(outside, room / 2 - edge.offsetWidth);
    edge.style.transform = `translate(${String(at)}px, -50%)`;
  }

  #choose(width: number | undefined): void {
    this.#chosen = width;
    this.#tell();
    this.#changed();
  }

  #tell(): void {
    const { edge, list } = this.#parts;
    const width = this.#chosen ?? this.#own;
    const name = `${String(width)} px`;
    edge.setAttribute('aria-valuenow', String(width));
    edge.setAttribute('aria-valuetext', name);
    edge.dataset.width = name;
    if (this.#chosen === undefined) {
      list.value = '';
      return;
    }
    list.value = String(width);
    if (list.value === '' || list.selectedOptions[0] === this.#custom) {
      this.#custom.value = String(width);
      this.#custom.textContent = name;
      this.#custom.selected = true;
    }
  }

  #listenToKeys(): void {
    const { edge } = this.#parts;
    edge.setAttribute('aria-valuemin', String(NARROWEST));
    edge.setAttribute('aria-valuemax', String(WIDEST));
    edge.addEventListener('keydown', (event) => {
      const next = widthAfterKey(event.key, event.shiftKey, this.#chosen ?? this.#own);
      if (next !== undefined) {
        // The arrows also change the step of the flow.
        event.stopPropagation();
        event.preventDefault();
        this.#choose(next);
      }
    });
    edge.addEventListener('dblclick', () => {
      this.#choose(undefined);
    });
  }

  #listenToDrag(): void {
    const { edge } = this.#parts;
    let from = 0;
    let before = 0;
    edge.addEventListener('pointerdown', (event) => {
      if (!event.isPrimary || event.button !== 0) return;
      edge.setPointerCapture(event.pointerId);
      from = event.clientX;
      before = this.#chosen ?? this.#own;
      this.#held = this.#scale;
      document.body.classList.remove('settling');
      document.body.classList.add('resizing');
    });
    edge.addEventListener('pointermove', (event) => {
      if (this.#held === undefined || event.clientX === from) return;
      this.#choose(widthAfterDrag(before, event.clientX - from, this.#held));
    });
    edge.addEventListener('lostpointercapture', () => {
      this.#held = undefined;
      document.body.classList.replace('resizing', 'settling');
      this.#changed();
      // Not for longer: with a new size of the window nothing should lag behind.
      window.setTimeout(() => {
        document.body.classList.remove('settling');
      }, SETTLING);
    });
  }
}
