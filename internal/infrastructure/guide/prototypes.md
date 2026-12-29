# Prototypes

**States, not copies.** Declare what can change in `data-state`, show it with `data-if`, `data-each` and `{{ }}`, change it with `data-on-…`. The same board then plays, and also appears on the canvas in each state:

```json
{
  "changes": [
    {
      "op": "matrix",
      "board": "cart",
      "sizes": ["phone", "desktop"],
      "states": [{}, { "name": "error", "state": { "status": "error" } }]
    }
  ]
}
```

**A request that can fail**

```html
<form
  data-on-submit="status = 'sending'; wait(900); status = card == 'bad' ? 'error' : 'idle'; stop(card == 'bad'); go('receipt')"
></form>
```

`stop(condition)` leaves out the actions after it. Declare `card` as a state so that a flow can choose the bad path.

**Between boards**: `go('receipt')`, `back()`, or a link with `href="board:receipt"`. Phones push, larger sizes fade; give another as `go('menu', 'modal')`. What several boards share goes in `app.json` and is read as `app.name`.

**Animations**: plain CSS, SVG or scripts. Entrances: put the hidden state in the first keyframe with `both`, never in the element's own style. `replay('id')` runs one again. Look at moments with `screenshot` and `"at": [0, 200, 400]`.

**Flows** are what the person plays and what proves the prototype: write one per thing a user comes to do, and one per way it fails. Notes appear as captions; use them to say why, not what.

```json
{
  "start": "cart",
  "steps": [
    { "note": "The total is in sight before paying." },
    { "tap": "pay" },
    { "expect": "receipt" },
    { "expect": "total", "text": "€24" }
  ]
}
```

A step does one thing, and `set` takes only state that the board or `app.json` declares. A step names an element like any address does: `monstera/water` is the part `water` of the component `monstera`. In a repeat the position goes last: `row/remove:1` is on the second row.

`play buy` runs it headless and says which step fails. Give the person `/play/buy`: it plays by itself with a pointer, they can pause, step and change speed, and as soon as they touch it, it is theirs. `/play/cart` gives a board to use freely. To send a prototype to someone who has no `oac`, `export` with `format: "prototype"` writes it as one HTML file that plays offline. On phones and tablets the mouse is a finger: a round mark that drags to scroll. F, or the four corners beside a frame's title, gives the design the whole monitor: from 1024 px wide it is laid out at the size of that monitor, so check it at 1920 and 2560 too.
