# Protocol of the browser pages

This is the reference for the traffic between the server, the pages a person opens and the boards inside them. Read [the architecture](architecture.md) first. To control the canvas from a script, use [the operations](operations.md) instead, because everything on this page may change in any version.

## The pages

| Page                                     | What a person does there                                                                |
| ---------------------------------------- | --------------------------------------------------------------------------------------- |
| `/`                                      | Looks at the canvas, leaves notes, and picks a frame in the sections that have `choose` |
| `/play/{flow or frame}`                  | Plays a flow or uses a board, at any width                                              |
| `/compare/{section}`, `/history/{frame}` | Compares designs, picks one, or asks to go back to an earlier version                   |

## The built document

The document that `board.Build` returns loads `/_oac/board.js` first in the head and carries this JSON in `<script type="application/json" id="oac-boot">`:

```json
{
  "board": "cart",
  "frame": "cart-error",
  "state": {},
  "set": { "status": "error" },
  "app": {},
  "size": "phone"
}
```

`state` is what the board declares, `set` the values that the frame gives, and `app` the state shared by all boards.

A prototype exported as one file uses the same documents and the same player. The page carries them in `<script type="application/json" id="oac-shared">` and shows each board through `srcdoc`, and a content security policy blocks the network.

## Endpoints for the browser

| Endpoint                                         | Returns                                                                                                                                      |
| ------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /` , `GET /play/{flow or frame}`            | viewer, player (`?full` fills the window)                                                                                                    |
| `GET /compare/{section}`, `GET /history/{frame}` | the page that compares designs                                                                                                               |
| `GET /_oac/{file}`                               | bundles                                                                                                                                      |
| `GET /render/{frame}`                            | the built document, `ETag` = hash. `?size=&theme=&state=<JSON>` override; a board id works too                                               |
| `GET /render/at/{rev}/{frame}`                   | the same as it was after a revision, with its assets under `/render/at/{rev}/assets/`                                                        |
| `GET /assets/{path}`                             | design assets; a sandboxed board may use fonts and SVG masks, nothing else is shared across origins                                          |
| `GET /_fonts/{key}/{css or files}/{path}`        | web fonts, downloaded once and kept in `design/.oac/fonts`; the key, new in each run, is in the boards that link them                        |
| `GET /view/canvas`                               | what the viewer draws (below)                                                                                                                |
| `GET /view/flow/{id}`                            | a flow, frame or board, resolved for the player (below)                                                                                      |
| `GET /view/thumb/{frame}?w=<px>&v=<hash>`        | WebP picture of the frame; `&rev=` as it was                                                                                                 |
| `GET /view/history/{frame}`                      | `{"frame", "looks": [{"rev","time","summary","hash","width","height"}]}`, newest first                                                       |
| `GET /view/notes`                                | `{"notes": [...]}`, all of them                                                                                                              |
| `POST /view/notes`                               | leaves a note (below), answers 201 with it                                                                                                   |
| `DELETE /view/notes/{id}`                        | 204                                                                                                                                          |
| `GET /health`                                    | `{ok, version, pid, project}`                                                                                                                |
| `GET /view/events`                               | server-sent events: `canvas` (redraw from `/view/canvas`), `frames` `{"frames":[{"id","hash","height"}]}`, `show` `{"target"}`, `notes` `{}` |

```json
{ "title": "Shop", "rev": 12,
  "pages": [ { "id", "title", "sections": [ { "id", "title", "note", "choose",
    "frames": [ { "id", "board", "title", "width": 390, "height": 844, "auto": false, "hash": "…", "theme": "" } ] } ] } ],
  "flows": [ { "id", "title", "start", "steps": 7 } ] }
```

A note is sent as JSON, with an `Origin` that belongs to the server:

| `kind`    | Fields                                                                                                                                           |
| --------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| `comment` | `frame`, `text`, `x` and `y` in pixels of the frame, `element?` as a full address such as `cart/pay`. Without it, the server looks what is there |
| `choice`  | `frame`, `text?`. The section must have `choose`                                                                                                 |
| `return`  | `frame`, `rev`, `text?`                                                                                                                          |

It comes back with `id` and `time`, plus `section` in a choice, and `seen`, `done` and `reply` once the agent has dealt with it.

`/view/flow/{id}` returns `{ id, title, start, board, width, height, size, theme, state, steps, boards }`: `board` is the board of `start`, `size` goes back in `/render` addresses, and `boards` maps every board to its title. For a frame or board, `steps` is empty.

## Messages between a page and its boards

Each board runs in `<iframe sandbox="allow-scripts allow-forms">`, so the page and the board can only talk through `postMessage`. The `name` of the iframe tells the board where it is: `hand` for a phone or tablet in the player, where the mouse scrolls like a finger and there are no scroll bars; `window` for larger designs; and no name on the canvas. Until the board says `ready`, the page shows its picture.

All messages have the form `{ oac: 1, type, ... }`. From the page to the board:

| Message                        | Effect                                                        |
| ------------------------------ | ------------------------------------------------------------- |
| `update {html}`                | Patches the page to a new build, keeping state and scroll     |
| `pause`, `resume`              | Stops and continues animations and timers                     |
| `speed {rate}`                 | Changes how fast time passes                                  |
| `do {id, step}`                | Performs one step of a flow and answers with `done`           |
| `set {values}`, `app {values}` | Changes the state of the board, or the state all boards share |
| `at {id, x, y}`                | Asks which element is at a point                              |

From the board to the page:

| Message                                 | Meaning                                                              |
| --------------------------------------- | -------------------------------------------------------------------- |
| `ready {board, height}`                 | The first picture is complete, fonts included                        |
| `height {height}`                       | The content grew or shrank                                           |
| `go {board, transition}`, `back`        | The person or a step followed a link                                 |
| `app {values}`                          | The shared state changed                                             |
| `done {id, ok, message}`                | The step finished, or why it couldn't                                |
| `pointer {x, y, kind}`                  | A step is about to act at this point, so the player can show it      |
| `touched`                               | Someone used the board by hand, and the player gives them control    |
| `key {key}`                             | A key meant for the player was pressed while the board had the focus |
| `at {id, element, x, y, width, height}` | The answer to `at`                                                   |
| `error {message}`                       | A script or expression failed                                        |
