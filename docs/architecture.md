# Architecture

This document is for people who want to read or change the code. It starts with the path that one edit follows, then lists the packages and the rules that hold between them. The protocols between the server and the browser pages are at the end.

## Overview

`oac` is one Go binary. `oac serve` keeps the design of one project in memory, serves the operations to agents and the canvas to people, and runs a headless Chromium to measure and draw. The command line and `oac mcp` are small clients of that server, and start it when it isn't running.

```mermaid
flowchart LR
  agent(["Agent"]) -- "HTTP / command line / MCP" --> ops["operation registry"]
  human(["Person"]) -- "browser" --> viewer["viewer, player, compare"]
  viewer -- "notes" --> features
  subgraph oac
    ops --> features["reading · adopting · editing · rendering · prototyping · delivering · noting"]
    features --> ws["workspace: snapshot in memory"]
    ws -- "events" --> viewer
  end
  ws <-- "read, atomic write, watch" --> files[("design/")]
  features -- "debugging pipe" --> chromium["Chromium"]
```

## What happens in an edit

Suppose an agent runs `oac edit pay --changes '[{"at": "title", "text": "Pay now"}]'`.

1. The command line reads the port and token from `design/.oac/server.json` and sends `POST /api/edit`.
2. `http` checks where the request comes from, asks the workspace to take in any file that was just saved by hand, and looks up `edit` in the registry of `operations`.
3. `editing` parses `boards/pay.html` with `markup`, which keeps the position of every element in the source. It finds `title` and changes only those characters, so the rest of the file keeps its formatting.
4. `workspace.Commit` builds the next snapshot and refuses it if the new file can't be parsed, or if someone saved that file in the meantime. It then writes the file, appends a revision to the history and publishes an event.
5. `http` turns the event into a server-sent event with the frames whose document changed. The viewer fetches those documents and patches the live pages, which keep their state and scroll position.

Reading the code in that order is a good introduction: `internal/infrastructure/http/api.go`, `internal/application/editing/edit.go`, `internal/application/workspace/workspace.go`, `web/src/viewer/feed.ts`.

## Code map

```
cmd/oac/                               entrypoint
internal/domain/
  fault/        the one error type: Kind, Code, Message, Fix
  markup/       strict HTML fragments with source positions, and text edits on them
  expr/         expressions and actions
  stylesheet/   finds declarations, variables and raw values in CSS
  tokens/       tokens.json: CSS output, lookup by value, import from CSS or DTCG
  jsliteral/    reads the literal parts of JavaScript and TypeScript without running them
  tailwind/     reads the theme of a tailwind.config as CSS variables
  uikit/        reads the variants and props of a project's UI components
  canvas/       canvas.json: pages, sections, frames, sizes
  flow/         flow files
  words/        singular, plural and list wording
  jsonfile/     strict JSON files with positions in their errors
  pixels/       compares two pictures
  board/        addresses, components, and building a frame into an HTML document
  textdiff/     line diff
internal/application/
  ports/        ports several features share (Clock, Browser)
  workspace/    the project in memory: Snapshot, Commit, history, events
  reading/      status, outline, read, find, history
  adopting/     adopt: the look of the project as tokens, and its components
  editing/      write, edit, canvas, tokens, rename, copy, delete, undo, restore
  rendering/    screenshot, inspect, check, thumbnails
  prototyping/  play
  delivering/   export, handoff, import, compare
  noting/       notes of the person: leave, remove, read, tick
internal/infrastructure/
  app/          composition root
  disk/         files, watcher and history on disk
  chromium/     the browser over its debugging pipe
  operations/   the registry: one definition per operation
  http/         operations API, viewer endpoints, security
  cli/          command line
  mcp/          MCP over stdio
  guide/        the guides an agent can read
  webassets/    embedded bundles
  webfonts/     copies of the web fonts that boards link
internal/testdoubles/
web/src/
  expression/   the same language as internal/domain/expr (both run testdata/expressions.json)
  board/        runtime inside every board: state, events, clock, animations
  capture/      copies a web page, and lists its elements to compare
  inspect/      measures a board: boxes, styles, problems
  viewer/       the canvas
  player/       flows and prototypes
  compare/      variants side by side, and how a frame was before
  shared/       what the pages have in common: messages, notes, clock
```

## Rules that hold across the code

The linter enforces the first two, and a test the fourth.

- **Dependencies point inwards.** `domain` imports the standard library and itself. `application` imports `domain`. Only `infrastructure` knows about HTTP, files or Chromium.
- **Features don't import each other.** What two of them need goes to `workspace`, `ports` or the domain. The exceptions are wired in `internal/infrastructure/app/serve.go`, through an interface.
- **An operation is defined once.** The HTTP endpoint, the command line flags, the MCP tool and the help text all come from the same definition in `operations`.
- **`expr` and `web/src/expression` are the same language.** Go uses it to validate and TypeScript to run. Both pass the cases in `testdata/expressions.json`.
- **Errors tell the agent what to do.** They are `fault.Error` values with a stable code, a message and, when there is one, the fix. Anything else is reported as `internal`, without details.
- **Nothing is half saved.** An operation either commits all its files or none. If the history can't be written, the files are put back.

## Decisions

**Plain files, and a snapshot in memory.** A design has to be reviewable in a pull request and editable without the tool, so the files in `design/` are the only source of truth. The server reads them all at the start, which is affordable because they are small. Queries run against the snapshot, and a database would only add a second copy to keep in sync. Changes made directly on disk arrive through a file watcher. Since the watcher waits for a burst of writes to end, each operation also compares sizes and dates before it runs.

**The history is separate from git.** An agent makes many small changes between two commits, and the person may want any of them back. Revisions are kept in `design/.oac/history`, as a log and one compressed object per distinct content, and git ignores that folder. The history can rebuild the design after any revision: `restore`, `screenshot` with `rev` and the page `/history/{frame}` rely on this. That page lists the revisions in which the frame looked different, up to 40, searching the last 1000.

**Notes are kept out of the history.** They live in `design/.oac/notes.json`. If they were part of the design, undoing a change would also delete the request that caused it.

**People can't edit on the canvas.** You ask for a change instead of making it, and the agent stays responsible for the result. Notes, choices and requests to go back exist so that asking is quick and points at the exact element. Someone who does want to make a change can edit the files.

**One document for everything.** `board.Build` expands the components, gives each element an address (`data-oid`) and returns a complete HTML document. The viewer shows it, the player plays it, Chromium measures it and `export` writes it. There is no second renderer whose output could drift from the first. The hash of the document is the cache key for pictures and measurements.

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

## Who can do what

The server listens on the loopback address. It rejects requests with a foreign `Host` header and, on `/api` and `/view`, those with a foreign `Origin`. Host names in `*.ts.net` are accepted because `tailscale serve` passes them on, but `/api` is closed to them.

| Request                                                           | See the canvas and its history | Leave and remove notes | Operations (`/api`) |
| ----------------------------------------------------------------- | ------------------------------ | ---------------------- | ------------------- |
| From this computer, with the token in `design/.oac/server.json`   | yes                            | yes                    | yes                 |
| From this computer without the token, including other users of it | yes                            | yes                    | no                  |
| Through Tailscale, from a user identified by `tailscale serve`    | yes                            | yes                    | no                  |
| Through Tailscale without an identity, or from Funnel             | yes                            | no                     | no                  |

The token is readable only by the owner of the project, which keeps other users, web pages and the boards themselves away from the operations. Notes don't need it: they need a JSON body and an `Origin` that belongs to the server, which browsers always send. A board can't leave notes, because its sandbox gives it an opaque origin and its policy has `connect-src 'none'`. The text of a note reaches the agent in quotes, on one line and without control characters.

`design/.oac` is opened in a way that no symbolic link can lead out of it, and a `design` folder that is a link to somewhere outside the project is refused. The lock `design/.oac/serve.lock` ensures there is one server per project.

## Endpoints for the browser

Agents should use [the operations](operations.md). These endpoints serve our own pages and may change in any version.

| Endpoint                                         | Returns                                                                                                                                      |
| ------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /` , `GET /play/{flow or frame}`            | viewer, player (`?full` fills the window)                                                                                                    |
| `GET /compare/{section}`, `GET /history/{frame}` | the page that compares designs                                                                                                               |
| `GET /_oac/{file}`                               | bundles                                                                                                                                      |
| `GET /render/{frame}`                            | the built document, `ETag` = hash. `?size=&theme=&state=<JSON>` override; a board id works too                                               |
| `GET /render/at/{rev}/{frame}`                   | the same as it was after a revision, with its assets under `/render/at/{rev}/assets/`                                                        |
| `GET /assets/{path}`                             | design assets; a sandboxed board may use fonts and SVG masks, nothing else is shared across origins                                          |
| `GET /_fonts/{css or files}/{path}`              | web fonts, downloaded once and kept in `design/.oac/fonts`                                                                                   |
| `GET /view/canvas`                               | what the viewer draws (below)                                                                                                                |
| `GET /view/flow/{id}`                            | a flow, frame or board, resolved for the player (below)                                                                                      |
| `GET /view/thumb/{frame}?w=<px>&v=<hash>`        | WebP picture of the frame; `&rev=` as it was                                                                                                 |
| `GET /view/history/{frame}`                      | `{"frame", "looks": [{"rev","time","summary","hash","width","height"}]}`, newest first                                                       |
| `GET /view/notes`                                | `{"notes": [...]}`, all of them                                                                                                              |
| `POST /view/notes`                               | takes `{"kind": "comment"\|"choice"\|"return", "frame", "element", "x", "y", "text", "rev"}`, answers 201 with the note                      |
| `DELETE /view/notes/{id}`                        | 204                                                                                                                                          |
| `GET /health`                                    | `{ok, version, pid, project}`                                                                                                                |
| `GET /view/events`                               | server-sent events: `canvas` (redraw from `/view/canvas`), `frames` `{"frames":[{"id","hash","height"}]}`, `show` `{"target"}`, `notes` `{}` |

```json
{ "title": "Shop", "rev": 12,
  "pages": [ { "id", "title", "sections": [ { "id", "title", "note", "choose",
    "frames": [ { "id", "board", "title", "width": 390, "height": 844, "auto": false, "hash": "…", "theme": "" } ] } ] } ],
  "flows": [ { "id", "title", "start", "steps": 7 } ] }
```

`/view/flow/{id}` returns `{ id, title, start, board, width, height, size, theme, state, steps, boards }`: `board` is the board of `start`, `size` goes back in `/render` addresses, and `boards` maps every board to its title. A frame or board has no steps.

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
