# Architecture

This document is for people who want to read or change the code. It starts with the path that one edit follows, then lists the packages, the rules that hold between them and the reasons behind the design.

Two companion pages have the details: the [protocol](protocol.md) between the server, the browser pages and the boards, and [who can do what](../SECURITY.md#who-can-do-what).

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
cmd/
  oac/          entrypoint
  tokens/       the Go tokens in which scripts/check-clones.mjs looks for copied code
  complexity/   the cognitive complexity of the Go code, for scripts/check-complexity.mjs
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
  slug/         names made from free text, numbered when they repeat
  words/        how alike two names are, to suggest the one that was meant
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
  rendering/    screenshot, inspect, check, thumbnails; trial/ plans the sizes and states to check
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
internal/testdoubles/  fakes and builders for unit tests
tests/
  integration/  the program against real files, servers and Chromium
  performance/  the times that `make bench` holds it to
  testkit/      builds oac, writes designs and serves boards for both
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
