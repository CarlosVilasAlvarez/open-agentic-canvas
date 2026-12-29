# The design format

What an agent writes. Everything lives in `design/` inside the project that uses the tool:

```
design/
  canvas.json              what is on the canvas: pages > sections > frames
  tokens.json              design tokens, text styles, themes
  styles.css               optional, included in every board (web fonts, resets)
  app.json                 optional, state shared by every board of a prototype
  boards/<board>.html      one screen, page, poster or document
  components/<name>.html   reusable pieces, used as <c-name>
  flows/<flow>.json        scripted walkthroughs that Play runs
  assets/**                images, fonts, icons
  .oac/                    private: history, caches, server info (ignores itself in git)
```

Names are `[a-z0-9][a-z0-9-]*`. A **board** is a source. A **frame** shows a board on the canvas at one size, state and theme, so one board can be on the canvas many times without copies.

This guide goes from the inside out: a board, what makes it react (state), the pieces it shares with others (components, tokens), its place on the canvas, and the flows that play it.

## Boards

A board is an HTML fragment, not a document. The tool adds the head, tokens, styles and runtime.

```html
<script type="application/json" data-state>
  {
    "qty": 1,
    "price": 24,
    "total": { "is": "qty * price" },
    "status": { "values": ["idle", "sending", "error"], "default": "idle" }
  }
</script>
<style>
  .cart {
    padding: var(--space-4);
    display: grid;
    gap: var(--space-4);
  }
</style>
<main class="cart">
  <h1 class="text-title">Your cart</h1>
  <p data-id="total">Total {{money(total, 'EUR')}}</p>
  <p data-if="status == 'error'" role="alert">The card was declined.</p>
  <c-button
    data-id="pay"
    label="Pay"
    data-on-click="status = 'sending'; wait(800); go('receipt')"
  ></c-button>
</main>
```

- Markup is strict: every non-void element is closed, attributes are quoted (bare boolean attributes are fine), tags are lowercase. `<br>`, `<img ...>` and SVG `<path .../>` are fine.
- What a browser would rearrange is refused: a `<div>` or text directly in a table (rows go in `<tbody>`, content in `<td>`), a cell or row outside its row or table, an `<li>`, `<option>` or heading directly inside another, and HTML inside `<svg>` without a `<foreignObject>`.
- Plain `<script>` works for anything the attributes below cannot say. It runs in a sandbox: `fetch` and WebSocket are blocked, while images, styles, fonts and media load from the design or from https. It can use `oac.state`, `oac.go(board, transition)`, `oac.on('change', fn)`.
- Link assets by relative path: `assets/logo.svg`.

### Addresses

Every element has an address: `board/element`, for example `cart/pay`. The element part is its `data-id`, or a name derived from its tag and text (`cart/h1-your-cart`) when it has none. Names are unique in the board, so nesting does not matter. Inside a component: `cart/pay/label`. In a repeat, the position goes last, also for what is inside: `cart/row:0`, `cart/label:0`. A frame id works in place of the board: `cart-error/pay`. Give a `data-id` to what matters; editing an element through the API pins the derived name.

## State and behaviour

| Write                                              | Meaning                                                                   |
| -------------------------------------------------- | ------------------------------------------------------------------------- |
| `{{expr}}` in text or an attribute                 | shows a value, updates when it changes                                    |
| `data-if="expr"`                                   | present only while true                                                   |
| `data-each="item in items"` / `"item, i in items"` | repeats the element                                                       |
| `data-model="email"`                               | two-way binding of an input                                               |
| `data-on-<event>="actions"`                        | runs actions: `click`, `input`, `change`, `submit`, `load`, any DOM event |
| `href="board:receipt"` + `data-transition`         | navigates on click                                                        |

State declarations: a plain initial value, `{"default": v, "values": [...]}` for a choice, or `{"is": "expr"}` for a computed value. Names that start with `app.` are shared by all boards and declared in `app.json` without the prefix.

**Expressions**: numbers, `'text'` or `"text"`, `true`, `false`, `null`, names and paths (`item.name`, `items[0]`), `! - + - * / %`, `== != < <= > >=`, `&& ||`, `a ? b : c`, parentheses, and `len(x)`, `round(x, digits)`, `money(x, 'EUR')`, `upper(s)`, `lower(s)`, `includes(list, x)`, `min(a, b)`, `max(a, b)`. `+` joins when either side is text. A missing name is `null`. Comparison with `==` is strict, except that a number equals its text (`3 == '3'`, not `3 == '3.0'`). Names may use letters of any language (`año`), numbers may have an exponent (`1e3`), `\n` and `\t` in a text are a line break and a tab, and a list takes a number as index (`items[0]`, not `items['0']`). `money` writes the symbol of EUR, USD and GBP, and the code of any other currency. One expression has at most 10,000 parts, nested at most 200 deep.

**Actions**, separated by `;`: `name = expr` (paths allowed), `toggle(name)`, `push(list, value)`, `remove(list, index)`, `go('board', 'transition')`, `back()`, `wait(ms)`, `scroll('element')`, `focus('element')`, `replay('element')` (restarts its animations), `stop(condition)` (skips the actions after it when true).

**Transitions**: `push` (default at phone size), `fade` (default otherwise), `modal`, `none`. `back()` reverses the one that got here.

**Animation**: write CSS `@keyframes`, `transition` and SVG animation as usual. The player can pause, step and slow down all of it, and also `requestAnimationFrame`, `setTimeout` and `Date` in scripts.

## Components

`components/button.html`, used as `<c-button label="Pay" variant="quiet"></c-button>`:

```html
<script type="application/json" data-props>
  {
    "label": "Button",
    "variant": { "values": ["primary", "quiet"], "default": "primary" },
    "disabled": false
  }
</script>
<style>
  .button {
    font: var(--text-body);
    background: var(--color-ink);
  }
  .button.quiet {
    background: none;
  }
</style>
<button class="button {{variant}}" disabled="{{disabled}}">
  <slot name="icon"></slot><span data-id="label">{{label}}</span><slot></slot>
</button>
```

- Exactly one root element. Its styles apply only inside the component; a selector may start with the theme (`[data-theme="dark"] .button`).
- A prop's type is the type of its default. A bare attribute (`disabled`) is `true`. Lists and objects are JSON in the attribute.
- `class`, `style`, `slot`, `data-*` and `aria-*` on the instance go to the root element; any other attribute must be a prop.
- `{{...}}`, `data-if` and `data-each` that only name props are resolved when the board is built; the rest stay live. An expression or an action may mix props and state (`watered[key] = !watered[key]`, where `key` is a prop), except props that are lists or objects.
- A component without a `<slot>` takes no children: use its props.
- Components may make at most 50,000 elements or 8 MiB in one board.
- Children fill `<slot>`; a child with `slot="icon"` fills `<slot name="icon">`. Content inside `<slot>` is the default.
- An attribute whose whole value is a false or null expression is left out (`disabled="{{disabled}}"`).

## Tokens

```json
{
  "color": { "ink": "#17191e", "paper": "#ffffff", "accent": "#2456e6" },
  "space": { "2": "8px", "4": "16px" },
  "radius": { "control": "8px" },
  "font": { "ui": "'Archivo', sans-serif" },
  "text": {
    "title": {
      "font": "{font.ui}",
      "size": "28px",
      "weight": 700,
      "line": 1.2,
      "spacing": "-0.01em"
    }
  },
  "themes": { "dark": { "color": { "ink": "#f4f5f2", "paper": "#111316" } } }
}
```

Each value becomes a CSS variable named after its path: `var(--color-ink)`. `{group.name}` refers to another token, through at most 64 of them. A value closes its quotes, parentheses and comments, and two entries cannot give the same variable (`color.ink.2` and `color.ink-2`). Each entry of `text` becomes a class `.text-title` and a `font` shorthand `var(--text-title)`. `themes` override values; a frame picks one with `theme`.

### Fonts

Load families from Google Fonts at the top of `styles.css`, then name them in the `font` tokens with a fallback:

```css
@import url('https://fonts.googleapis.com/css2?family=Archivo:wght@400;700&family=Spectral:ital,wght@0,500;1,500&display=swap');
```

- `+` for spaces in a name, `:wght@400;700` for the weights you use, `:ital,wght@0,400;1,400` for italics, `:wght@400..700` for a range of a variable font, `&family=` for another family. The browser fakes a weight that you did not list or that the family does not have.
- The files are kept on this computer after the first use.
- For a font of the project, put the file in `assets/` and write `@font-face` in `styles.css`.

## The canvas

```json
{
  "title": "Shop",
  "pages": [
    {
      "id": "checkout",
      "title": "Checkout",
      "sections": [
        {
          "id": "cart",
          "title": "Cart",
          "note": "Paying from the cart.",
          "frames": [
            { "id": "cart", "board": "cart", "size": "phone" },
            {
              "id": "cart-error",
              "board": "cart",
              "size": "phone",
              "state": { "status": "error" },
              "title": "Card declined"
            },
            { "id": "cart-desktop", "board": "cart", "size": "desktop", "theme": "dark" }
          ]
        }
      ]
    }
  ]
}
```

There are no coordinates: sections stack, frames sit in a row in order. Sizes: `phone` 390x844, `phone-small` 360x640, `tablet` 820x1180, `laptop` 1280x800, `desktop` 1440x900, `wide` 1920x1080, `page` 1280xauto, `a4` 794x1123, `a4-flow` 794xauto, `letter` 816x1056, `letter-flow` 816xauto, `square` 1080x1080, `story` 1080x1920, `social` 1200x630, or `<width>x<height>` / `<width>xauto`. `auto` grows with the content.

A section with `"choose": true` asks the person to pick one of its frames; the pick arrives in `notes`. `variants` makes such a section, and its `keep` ends only those.

## Flows

```json
{
  "title": "Buy one item",
  "start": "cart",
  "size": "phone",
  "steps": [
    { "note": "The cart shows the total." },
    { "tap": "pay", "note": "Pay with the saved card." },
    { "expect": "receipt" },
    { "type": "email", "text": "ana@example.com" },
    { "press": "Enter" },
    { "scroll": "summary" },
    { "wait": 600 },
    { "set": { "status": "error" } },
    { "expect": "alert", "text": "declined" },
    { "go": "cart" }
  ]
}
```

`start` is a frame or a board. Each step has at most one action. Targets are element names on the current board. `expect` with a board name waits for that board to open; with an element name waits until it is visible (and contains `text`, if given). A flow plays in the browser with a visible pointer and also runs headless as a test.
