<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.svg">
  <img src="docs/logo.svg" alt="" width="96">
</picture>

# open-agentic-canvas

`oac` is a design canvas that your coding agent draws on and you watch in a browser. The agent writes screens, prototypes, documents and posters as HTML files in your repository. You see them side by side, play the prototypes, and leave notes on whatever should change.

It is made for people who already build software with an agent such as Claude Code, Codex or Antigravity, and who want to see and correct a design before it becomes code. Everything runs on your computer (Linux, macOS or WSL), from a single binary.

![The canvas with the bakery example: seven frames in two sections](docs/canvas.webp)

> [!IMPORTANT]
> The source is public, but the [licence](#licence) allows noncommercial use only, and it does not allow changed versions or redistribution.

## How it works

Suppose you ask your agent for a small shop that takes bread orders for the next day. This is what happens, taken from the [bakery example](examples/bakery).

**1. The agent draws.** A design is a folder of small HTML and JSON files called `design/`, and every element in it has a name. The agent changes the heading of the payment screen like this, and you see the change in the browser at once:

```console
$ oac edit pay --changes '[{"at": "title", "text": "Pay now, collect tomorrow", "style": {"color": "#c3cbdb"}}]'
rev 2: boards/pay.html
```

**2. It checks its own work.** An agent that only edits HTML can't tell whether the result looks right. `oac` measures the page in Chromium and answers in text. It also tries the widths and states that the canvas doesn't show, so a page that breaks on a tablet is found before you see it. Here, the new color is too light:

```console
$ oac check pay
1 error, 0 warnings in 3 frames, from 320 to 480 px wide, and 1 state that no frame shows: pay with card = "bad"
pay, pay-sending, pay-declined
  error contrast pay/title: contrast 1.44:1 of #c3cbdb on #eef1f6, needs 3:1 → Use a darker or lighter text color, or change the background
```

Prototypes are tested in the same way. A flow is a list of steps, and `play` runs them in a real browser:

```console
$ oac play order
Order bread for tomorrow: all 9 steps work, ends on ready
watch: http://127.0.0.1:5378/play/order
```

**3. You look, play and comment.** You open that address and watch the order being placed, or take over and place it yourself. If something should change, press `N`, click on it and write a note. The agent reads it together with the name of the element:

```console
$ oac notes
what the person says on the canvas:
2. pay/pay: "Say how much it is"
when each is dealt with: notes {"done":[2],"reply":"what you did"}
```

**4. The design becomes code.** `oac handoff` gives the agent the layout, tokens (the named colors, sizes and fonts of the design), states and flows to build it in React with Tailwind or in plain HTML. `oac compare` then finds where the finished page differs from the design. The bakery is [built both ways](examples/bakery/web).

## Get started

**1. Install Chromium or Chrome**, if you don't have it. The agent needs it to take screenshots, measure pages and test prototypes. `oac` runs it in the background without a window, so a server without a screen works too.

| System | Command                                                                                                                                    |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------ |
| macOS  | `brew install --cask google-chrome`, or the [download](https://www.google.com/chrome/). Edge also works                                    |
| Debian | `sudo apt install chromium`                                                                                                                |
| Ubuntu | The `.deb` file from the [Chrome download page](https://www.google.com/chrome/). We haven't tested the `chromium` package, which is a snap |
| Fedora | `sudo dnf install chromium`                                                                                                                |
| Arch   | `sudo pacman -S chromium`                                                                                                                  |
| WSL    | As in the Linux distribution you use. The browser of Windows doesn't count                                                                 |

In a container, Chromium needs a normal user and `docker run --security-opt seccomp=unconfined`, because Docker blocks its sandbox by default.

If yours is in an unusual place, set `OAC_CHROMIUM` to its full path.

**2. Install `oac`.**

```bash
curl -fsSL https://raw.githubusercontent.com/CarlosVilasAlvarez/open-agentic-canvas/main/install.sh | sh
```

The [script](install.sh) downloads the latest release, verifies its checksum and puts `oac` in `~/.local/bin`. It doesn't use `sudo` or edit your shell profile. You can also [build it from source](CONTRIBUTING.md#build-and-check).

**3. Create the canvas.** In the folder of your project:

```bash
oac init
```

If something is missing, `oac doctor` finds out what and tells you how to fix it:

```console
$ oac doctor
ok: oac v0.1.0 on linux/amd64
problem: browser, no Chromium or Chrome was found on this computer. The canvas works without it, but oac needs one to take screenshots, check designs and play flows
  fix: To install it, run `sudo apt install chromium`. Then try again. If you have one in an unusual place, set OAC_CHROMIUM to its full path
ok: canvas, at http://127.0.0.1:5173/
```

**4. Connect your agent.** For Claude Code:

```bash
claude mcp add canvas -- oac mcp
```

[Codex, Antigravity and other agents](docs/agents.md) are set up in a similar way.

**5. Open the canvas and ask for something.** This prints the address to open in your browser:

```bash
oac open
```

Then tell your agent what you want, for example:

> Design a booking page for a hairdresser, on a phone and on a laptop, and a flow that plays the booking.

If you would rather look around first, clone this repository and run `oac open` in `examples/bakery`.

## When not to use it

- You want to draw. There are no shapes or handles to drag, and Figma or [Penpot](https://penpot.app) will serve you better.
- Your designs are in Figma. `oac import` reads web pages and HTML files, but not Figma files.
- Several agents have to design at the same time. Operations run one at a time, but an agent that rewrites a whole file from an old copy still loses what another one changed in it.
- You need it at work. See the licence below.

## Where to go next

| If you want to                                                                   | Read                                                                                                               |
| -------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| Look at designs, comment on them, choose between variants or send one to someone | [Using the canvas](docs/canvas.md)                                                                                 |
| Connect an agent, and know what to ask it for                                    | [Working with an agent](docs/agents.md)                                                                            |
| Write designs or scripts yourself                                                | [Operations](docs/operations.md) and the [design format](internal/infrastructure/guide/format.md)                  |
| Know what it can access, or share it on a network                                | [Security](SECURITY.md)                                                                                            |
| Read the code                                                                    | [Architecture](docs/architecture.md), then the [protocol](docs/protocol.md) and [performance](docs/performance.md) |
| Report a problem                                                                 | [Contributing](CONTRIBUTING.md)                                                                                    |

## Licence

[PolyForm Strict 1.0.0](LICENSE). You may use `oac` for any noncommercial purpose, including personal projects, research, and work for charities, schools and public institutions. You may not use it commercially, modify it, build on it or redistribute it. This makes it source-available software; it doesn't meet the open source definition. For other uses, ask for a separate licence.

Your designs belong to you, and so does the code generated from them. A prototype exported as a single file contains the player, which you may pass on unchanged for noncommercial purposes.

Third-party software in the binary is listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). This project is not affiliated with Anthropic, OpenAI or Google.
