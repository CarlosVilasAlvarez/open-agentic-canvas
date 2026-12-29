# Operations

This is the reference for everything an agent can do. The same 27 operations are available from the command line, over HTTP and as MCP tools, with the same input and output.

The page starts with what they share: how to call them, how to name things and how errors work. The operations come after that, in the order in which a design is usually made.

## Calling an operation

```console
$ oac find --role button --in pay
pay/pay  button "Pay"
```

Over HTTP, the same request needs the address and the token of the running server, which changes on every start. Both are in `design/.oac/server.json`, a file that only the owner of the project can read. The command line and `oac mcp` read it for you.

```bash
curl -s "$URL/api/find" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -H 'Accept: text/plain' -d '{"role": "button", "in": "pay"}'
```

- **Command line.** `oac <operation> [positional] --field value`. It prints compact text, or JSON with `--json`. A value of `-` reads standard input and `@file` reads a file. `oac help <operation>` lists the fields.
- **HTTP.** `POST /api/<operation>` with a JSON body. It returns JSON, or the compact text with `Accept: text/plain`. Operations that only read also accept `GET`, with the fields in the query. `GET /api?full=1` returns the JSON schema of every input.
- **MCP.** Each operation is a tool of the server `oac mcp`. It returns the compact text, and pictures as images.

## Words used here

- A **board** is one screen or document, an HTML file in `design/boards/`.
- A **frame** shows a board on the canvas at one size and in one state. Several frames can show the same board.
- A **component** is a piece that boards share, in `design/components/`. It is written `<c-button>`.
- A **flow** is a list of steps through the boards, in `design/flows/`.
- **Tokens** are the named colors, sizes and fonts of the design, in `design/tokens.json`.

## Targets

Most operations take a `target`:

| Target                          | Meaning                           |
| ------------------------------- | --------------------------------- |
| `cart`                          | A frame, or a board               |
| `cart/pay`                      | An element of that frame or board |
| `c-button`                      | A component                       |
| `c-button/label`                | An element of the component       |
| `flows/buy.json`, `tokens.json` | A file, by its path in `design/`  |

`outline` lists the names of the elements. If a name is wrong, the error suggests the closest ones.

## Errors

An error has a code that doesn't change between versions, a message, and usually a fix:

```console
$ oac edit pay --changes '[{"at": "pya", "text": "Pay now"}]'
element.missing: there is no element "pya" in boards/pay.html
fix: Closest names: pay, path, span
```

Over HTTP this is `{ "code", "message", "fix" }` with status 400, 401, 403, 404, 405, 409, 413, 415, 500 or 503. When an operation fails, nothing has been saved.

Operations that change the design run one at a time, in the order they arrive. If a file was saved by hand while an operation was working on it, the operation answers `design.changed` (409) and leaves that file alone. Read it again and retry.

## Finding your way

In all the tables, fields with `?` are optional and `[]` marks a list.

| Operation | Input                                                                      | What it does                                                                                                                                                   |
| --------- | -------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `guide`   | `topic?`                                                                   | Prints a guide: start, format, design, prototypes, review or handoff                                                                                           |
| `status`  | `page?`                                                                    | Lists pages, frames, boards, components, flows, problems and the number of open notes. With more than 60 frames it only counts them, and `page` lists one page |
| `outline` | `target`, `depth?`                                                         | Prints the tree of a board or component, with one line per element: name, tag, text and bindings                                                               |
| `read`    | `target`                                                                   | Returns the source of a file or of one element                                                                                                                 |
| `find`    | `text?`, `role?`, `tag?`, `component?`, `token?`, `area?`, `in?`, `limit?` | Lists the elements that match every condition. `area` is a part of the frame, such as `top right`                                                              |

## Starting from something that exists

| Operation | Input                                                                         | What it does                                                                            |
| --------- | ----------------------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| `adopt`   | `from?[]`, `replace?`                                                         | Turns the colors, fonts and sizes of your project into tokens, and lists its components |
| `import`  | `from`, `as?`, `width?`, `size?`, `title?`, `section?`, `page?`, `overwrite?` | Turns a web page or an HTML file into a board                                           |

### What `adopt` looks for

Without `from`, it searches the project for:

- The CSS theme: the style sheet with `@theme`, `@tailwind` or `@import "tailwindcss"`, or otherwise the one with most variables, and the local style sheets it imports.
- `tailwind.config.{js,cjs,mjs,ts}`. The file is parsed and never executed, so values computed in code are listed in a note instead. It is ignored in a Tailwind 4 project that doesn't load it with `@config`.
- Design tokens in the W3C format, in `*.tokens.json` or `tokens*.json`.
- Components under `components/` or `ui/`, which are listed with their variants and props.

It skips `node_modules`, hidden folders, build output and `design/` itself, and it doesn't follow symbolic links. Tokens get the names of Tailwind 4, such as `--color-primary` or `--radius-lg`, with their value in each theme.

### What `import` replaces

`import` replaces a board with the same name only with `overwrite: true`. From a local file, it copies only images, fonts, media and style sheets that are in the same folder or below.

## Changing the design

| Operation | Input                                                                               | What it does                                                                                                                                                         |
| --------- | ----------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `write`   | `target`, `content`, or `files[]`; `size?`, `section?`, `page?`, `title?`, `place?` | Creates or replaces files. A new board also gets a frame, unless `place` is false                                                                                    |
| `edit`    | `target`, `changes[]`                                                               | Changes elements or text in one file. If one change fails, none is applied                                                                                           |
| `canvas`  | `changes[]`                                                                         | Adds, moves and removes frames, sections and pages. `matrix` shows a board in several states and sizes. `choose` on a section lets the person pick one of its frames |
| `tokens`  | `set?`, `rename?`, `import?`                                                        | Reads or changes tokens. Renaming one updates every use                                                                                                              |
| `rename`  | `target`, `to`                                                                      | Renames a board, component, flow or element, and every reference to it                                                                                               |
| `copy`    | `target`, `to`, `size?`, `section?`                                                 | Copies a board, component or flow                                                                                                                                    |
| `delete`  | `targets[]`, `force?`                                                               | Deletes files, and the frames of deleted boards. `force` deletes a component that is still used                                                                      |

### The changes of `edit`

Each change names an element with `at` and says what to do with it. Several can go in the same change.

| Field                                  | Effect                                                            |
| -------------------------------------- | ----------------------------------------------------------------- |
| `text`                                 | Replaces the text                                                 |
| `attrs`, `style`                       | Sets attributes or CSS properties. `null` removes one             |
| `class`                                | Replaces the classes, or adds and removes with `"+big -small"`    |
| `html`                                 | Replaces the element                                              |
| `before`, `after`, `prepend`, `append` | Inserts HTML next to the element or inside it                     |
| `move`                                 | Moves it: `{"before": name}`, `{"after": name}`, `{"into": name}` |
| `remove`                               | Deletes it when `true`                                            |

To edit any text file without element names, use `find` and `replace`. The text must occur exactly once, unless you add `"all": true`.

### The changes of `canvas`

Each change has an `op` and its fields:

| `op`                                            | Fields                                                                                   |
| ----------------------------------------------- | ---------------------------------------------------------------------------------------- |
| `add-frame`                                     | `board`, `size`, `state?`, `theme?`, `title?`, `id?`, `section?`, `page?`, `after?`      |
| `matrix`                                        | `board`, `sizes[]`, `states?[]` as `{"name", "state"}`, `themes?[]`, `section?`, `page?` |
| `update-frame`                                  | `id`, `size?`, `state?`, `theme?`, `title?`                                              |
| `move-frame`                                    | `id`, `section?`, `page?`, `after?`, `first?`                                            |
| `add-section`                                   | `title`, `id?`, `note?`, `choose?`, `page?`, `after?`                                    |
| `update-section`                                | `id`, `title?`, `note?`, `choose?`                                                       |
| `move-section`                                  | `id`, `page?`, `after?`, `first?`                                                        |
| `add-page`                                      | `title`, `id?`                                                                           |
| `update-page`                                   | `id`, `title`                                                                            |
| `remove-frame`, `remove-section`, `remove-page` | `id`                                                                                     |
| `set-title`                                     | `title`, the one of the whole canvas                                                     |

### The fields of `write` and `tokens`

- `write` takes several files at once with `"files": [{"target": "cart", "content": "<main>…</main>"}]`.
- `tokens` takes `"set": {"color.ink": "#111"}`, where `null` deletes, `"rename": {"from": "color.ink", "to": "color.text"}` and `"import": {"path": "theme.css"}`. Instead of `path`, an import can have the text itself in `css` or `json`. With `"merge": false` it replaces all the tokens.

### What the others refuse

- `write` requires `content`, to avoid emptying a file by mistake. `canvas.json` must keep at least one page.
- `rename` stops if it can't read a file that might contain the old name.
- `tokens` doesn't replace a group with a single value unless the same call deletes the group with `null`.

## Going back

Every change is a numbered revision, whether an operation made it or someone edited a file by hand. Going back is a change too, so nothing is lost by it. The history of a frame starts again when its board is renamed.

| Operation | Input                       | What it does                                                                                            |
| --------- | --------------------------- | ------------------------------------------------------------------------------------------------------- |
| `history` | `rev?`, `target?`, `limit?` | Lists the latest revisions, or shows the diff of one                                                    |
| `undo`    |                             | Undoes the last change. A second `undo` goes one further back. To redo, `restore` the revision you want |
| `restore` | `rev`, `targets?`           | Brings the whole design, or some files, back to a revision                                              |

## Looking and testing

| Operation    | Input                                                                                  | What it does                                                                                                                                                                                                      |
| ------------ | -------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `screenshot` | `target`, `scale?`, `size?`, `theme?`, `state?`, `rev?`, `at?[]`, `out?`, `overwrite?` | Takes a picture of a frame or element. `rev` draws it as it was after a revision, and `at` at given moments of its animations                                                                                     |
| `inspect`    | `target`, `size?`, `theme?`, `state?`, `depth?`                                        | Returns the measured layout and styles, with the tokens they come from                                                                                                                                            |
| `check`      | `target?`                                                                              | Reports problems a person would notice: overflow, overlaps, contrast, touch targets, missing names, broken links and raw values that should be tokens. It also looks at the widths and states that no frame shows |
| `play`       | `flow?` or `start` and `steps[]`, `size?`, `pictures?`                                 | Runs a flow in Chromium and reports the step that fails                                                                                                                                                           |

### The steps of `play`

A step has one action, a `note` that explains it, or both:

| Step                                      | Effect                                                         |
| ----------------------------------------- | -------------------------------------------------------------- |
| `{"tap": "pay"}`                          | Taps an element                                                |
| `{"type": "email", "text": "ana@a.test"}` | Writes in a field                                              |
| `{"press": "Enter"}`                      | Presses a key                                                  |
| `{"scroll": "total"}`                     | Scrolls until the element is in sight                          |
| `{"expect": "receipt"}`                   | Fails unless that board or element shows, with `text` if given |
| `{"go": "receipt"}`                       | Opens a board                                                  |
| `{"wait": 300}`                           | Waits that many milliseconds                                   |
| `{"set": {"status": "error"}}`            | Changes the declared state                                     |

### Where `check` looks

A canvas shows a board at two or three sizes, but people open it at any width. `check` therefore opens each board once per state and resizes it, stopping at common device widths and on both sides of every `@media` breakpoint. A problem that no frame shows comes with its place:

```console
$ oac check
1 error, 0 warnings in 2 frames, from 320 to 2560 px wide
landing
  error text-clipped landing/title: between 701 and 1024 px wide: text needs 280 px of width, has 44 px → Let it wrap, give the box more width or shorten the text
```

- **Widths.** They go from 320 px up to the largest kind of device among the frames of the board: 480 px if they are all phones, 1023 px with a tablet, and 2560 px with a computer. A board written without a `size` gets a desktop frame, so it is checked at all of them. If no frame shows a phone or a tablet, what fails only there is a warning.
- **States.** `check` also tries each value in the `values` of a state, the opposite of each `true` or `false`, and an empty list where the board changes that list. It tries them one at a time, not in combination.
- **Large monitors.** The warning `too-wide` means that at 2560 px the text spreads over more than 1920 px, usually because a section has no maximum width. Navigation bars are not counted.
- **Paper.** On `a4` and `letter`, `small-print` recommends 12 pt (16px) for running text and 9 pt (12px) for the rest.

Posters and other pictures, such as `square` or `1080x1350`, are only checked at their own size. So is any other fixed size that isn't a preset, unless it has the shape of a phone. With the name of a frame, `check` looks at that frame's state only.

## Working with the person

| Operation  | Input                                               | What it does                                                                   |
| ---------- | --------------------------------------------------- | ------------------------------------------------------------------------------ |
| `show`     | `target`                                            | Moves the person's view to a frame or section                                  |
| `notes`    | `done?[]`, `reply?`, `all?`, `wait?`                | Reads what the person left on the canvas, and marks notes as done              |
| `variants` | `target` and `labels[]`, or `keep` (with `target?`) | Makes copies of a board for the person to choose from, or keeps the chosen one |

### Notes

The person clicks on an element and writes, picks a frame, or asks for an earlier version. `notes` returns all of it:

```console
$ oac notes
what the person says on the canvas:
1. cart/pay: "Larger"
2. cart-b: chooses it among those of section cart-variants. Keep it with variants {"keep":"cart-b"}
when each is dealt with: notes {"done":[1,2],"reply":"what you did"}
```

| Field   | Effect                                                                                                    |
| ------- | --------------------------------------------------------------------------------------------------------- |
| `done`  | Marks notes as done, by number. They must have been read before                                           |
| `reply` | A short answer that the person sees next to the note. Needs `done`                                        |
| `all`   | Includes the notes already done                                                                           |
| `wait`  | If there are no open notes, waits up to this many seconds, 300 at most. Some MCP clients give up after 60 |

Reading a note marks it as read, and the person can see that. A new choice in the same section replaces the previous one, and so does a new request to go back for the same frame. A note can have 2000 characters, and the canvas holds 500 notes.

While a note is unread, the text output of the other operations ends with a reminder, so an agent in the middle of its work finds out. `undo` and `restore` don't affect notes. [Who can leave them](../SECURITY.md#who-can-do-what) depends on where the person connects from.

### Variants

`{"target": "cart", "labels": ["Calm", "Bold"]}` copies the board `cart` to `cart-b` and `cart-c`, and shows them next to the original in a new section, `cart-variants`. Edit each copy, then use `show cart-variants`. Calling it again adds more copies.

When the person has chosen, `{"keep": "cart-b"}` gives `cart` the content of that variant and deletes the copies and the section. Anything changed in `cart` after the copies were made is replaced too, so do this first. The board keeps its name, so links and flows still work. `undo` reverses it.

## Taking the design out

| Operation | Input                                                | What it does                                                                                  |
| --------- | ---------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| `export`  | `format`, `targets?`, `out?`, `scale?`, `overwrite?` | Writes HTML, PDF, PNG, WebP, JPEG or ZIP, or a `prototype` in one HTML file                   |
| `handoff` | `targets?`, `out?`, `format?`, `overwrite?`          | Writes what a developer needs to build the design: layout, tokens, states, flows and pictures |
| `compare` | `target`, `with`, `mask?`, `size?`, `threshold?`     | Shows where a built page, or a picture, differs from a frame                                  |

`export` and `handoff` never write inside `design/`. They replace a file only with `overwrite: true`.

### A prototype in one file

`oac export prototype order` writes `exports/order.html`, with the player and every board that can be reached from the start. The page works offline and its content security policy blocks the network. If a script decides at run time which board to open, the file includes all the boards on that canvas page and the output says so. The same happens with images whose name is computed at run time, which can't be included.
