# open-agentic-canvas

`oac` is a design canvas that your coding agent draws on and you watch in a browser. The agent writes screens, prototypes, documents and posters as HTML files in your repository. You see them side by side, play the prototypes, and leave notes on whatever should change.

![The canvas with the bakery example: seven frames in two sections](docs/canvas.webp)

It works with Claude Code, Codex, Antigravity and any other agent that can run a command or use MCP. Everything runs on your computer, from a single binary.

> [!IMPORTANT]
> The source is public, but the [licence](#licence) allows noncommercial use only, and it does not allow changed versions or redistribution.

## What the agent sees

A design is a folder of small text files, so an agent could edit them directly. What it lacks is a way to know whether the result looks right. `oac` gives it a browser that answers in text.

This is the payment screen of the [bakery example](examples/bakery). Every element has a name:

```console
$ oac outline pay
main-page  main
  back  a "Change the order"  [click back()]
  title  h1 "Pay and collect tomorrow"
  lines  ul
  ...
    pay  c-button "Pay"  [if status != 'sending']
```

The agent changes the heading by that name, and `check` measures the page in Chromium:

```console
$ oac edit pay --changes '[{"at": "title", "text": "Pay now, collect tomorrow", "style": {"color": "#c3cbdb"}}]'
rev 2: boards/pay.html

$ oac check pay
1 error, 0 warnings
pay, pay-sending, pay-declined
  error contrast pay/title: contrast 1.44:1 of #c3cbdb on #eef1f6, needs 3:1 → Use a darker or lighter text color, or change the background
```

Prototypes are tested in the same way. A flow is a list of steps, and `play` runs them in a real browser:

```console
$ oac play order
Order bread for tomorrow: all 9 steps work, ends on ready
watch: http://127.0.0.1:5378/play/order
```

There are 27 operations. They also take screenshots, find elements, start from your project's Tailwind theme or CSS variables, export to PDF and PNG, and write the handoff that turns a design into React or plain HTML. [docs/operations.md](docs/operations.md) describes them all.

## Install

You need Linux, macOS or WSL, and Chromium or Chrome. On macOS, Edge works too.

```bash
curl -fsSL https://raw.githubusercontent.com/NemetonCollective/open-agentic-canvas/main/install.sh | sh
```

The [script](install.sh) downloads the latest release, verifies its checksum and puts `oac` in `~/.local/bin`. It doesn't use `sudo` or edit your shell profile. Set `OAC_VERSION` or `OAC_BIN_DIR` on the `sh` side of the pipe to choose a version or another folder. To uninstall, delete the file.

To build from source, install Go, Node and pnpm at the versions in `mise.toml` (`mise install` does it if you use [mise](https://mise.jdx.dev)), and run:

```bash
make setup && make install
```

## Getting started

Create the `design/` folder in your project and print the address of the canvas:

```bash
oac init
```

```bash
oac open
```

Then [connect your agent](docs/agents.md). For Claude Code that is one command:

```bash
claude mcp add canvas -- oac mcp
```

Now ask for something:

> Design a booking page for a hairdresser, on a phone and on a laptop, and a flow that plays the booking.

To look around first, run `oac open` in `examples/bakery`. That example also has the finished code in `web/`, built from the handoff in React and in plain HTML.

You don't have to start or stop the server. Any `oac` command starts it, and it exits after 30 minutes without use.

## On the canvas

| Action                          | How                                                                     |
| ------------------------------- | ----------------------------------------------------------------------- |
| Move                            | Mouse wheel, drag, or arrow keys                                        |
| Zoom                            | Ctrl or ⌘ with the wheel, pinch, `+` and `-`                            |
| Fit everything, or actual size  | `0`, or `1`                                                             |
| Switch page                     | `[` and `]`                                                             |
| Play a frame, or full screen    | The icons next to its name; flows are in the **Flows** menu             |
| Leave a note                    | `N`, click on the element, type, `Enter`                                |
| Pick a variant                  | **Choose** next to its name, or **Compare** to see them side by side    |
| See earlier versions of a frame | The clock icon next to its name; **Ask to go back to this** requests it |

While a prototype plays, `Space` pauses it, the left and right arrows change step, `R` restarts and `F` is full screen. Drag the right edge of the design to change its width and see how the page adapts.

You can't draw on the canvas. Notes, choices and requests to go back are messages for the agent, which makes the change. An agent that has already finished its turn won't notice them, so tell it to read your notes.

## Sending a prototype to someone

```bash
oac export prototype order
```

This writes `exports/order.html`, a single file with the screens, fonts, pictures and player inside. The bakery order flow takes 87 KB. It opens with a double click, offline, on a computer without `oac`. We have tested it in Chromium only.

## Viewing from another device

The server listens on `127.0.0.1`. To reach it from your phone, share the port on your [Tailscale](https://tailscale.com) network. For a canvas on port 5599:

```bash
tailscale serve --bg --https=5599 http://127.0.0.1:5599
```

Then open `https://<computer>.<tailnet>.ts.net:5599/`. People signed in to your tailnet can look, play and leave notes. They can't run operations. Don't use `tailscale funnel`, which would publish the canvas on the internet.

## When not to use it

- You want to draw. There are no shapes or handles to drag, and Figma or [Penpot](https://penpot.app) will serve you better.
- Your designs are in Figma. `oac import` reads web pages and HTML files, but not Figma files.
- Several agents have to design at the same time. Their changes are applied one after another and never overwrite each other, but nothing helps them agree on a design.
- You need it at work. See the licence below.

## Configuration

| Variable       | Meaning                                                                  |
| -------------- | ------------------------------------------------------------------------ |
| `OAC_PROJECT`  | Project folder. By default, the nearest parent that contains `design/`   |
| `OAC_CHROMIUM` | Path of the browser, if `oac` can't find it                              |
| `OAC_PORT`     | Port of the server. By default, each project gets its own and it is kept |

There is no telemetry and no account. `oac` connects to the internet to download the web fonts and images that a design links, and the pages you ask it to import.

## Documentation

- [Connecting an agent](docs/agents.md)
- [Operations](docs/operations.md), the reference for the command line, MCP and HTTP
- [The design format](internal/infrastructure/guide/format.md), which is also what `oac guide format` prints
- [Architecture](docs/architecture.md), if you want to read the code
- [Performance](docs/performance.md), with the budgets and how they are measured
- [Security](SECURITY.md) and [contributing](CONTRIBUTING.md)

## Licence

[PolyForm Strict 1.0.0](LICENSE). You may use `oac` for any noncommercial purpose, including personal projects, research, and work for charities, schools and public institutions. You may not use it commercially, modify it, build on it or redistribute it. This makes it source-available software; it doesn't meet the open source definition. For other uses, ask for a separate licence.

Your designs belong to you, and so does the code generated from them. A prototype exported as a single file contains the player, which you may pass on unchanged for noncommercial purposes.

Third-party software in the binary is listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). This project is not affiliated with Anthropic, OpenAI or Google.
