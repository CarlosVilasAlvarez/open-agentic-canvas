<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.svg">
  <img src="docs/logo.svg" alt="" width="96">
</picture>

# open-agentic-canvas

A local design canvas for coding agents. Ask your agent for a design and watch it appear in your browser.

You don't draw, edit files or type commands. The agent sets up the canvas, designs, checks its own work in a real browser, plays the prototype to prove that it works, and turns it into code when you say so. You look, and you say what to change.

![A canvas with a landing page for the city of Vigo: at midday and at night on a desktop, and at every hour on a phone](docs/canvas.webp)

That is the [Vigo example](examples/vigo): one page, drawn once and shown at several hours and sizes. You can play each of them.

The designs are plain HTML and JSON files in your repository. `oac`, a single binary for Linux, macOS and WSL, shows them on your computer and gives your agent the operations to work on them. Any agent that uses MCP or runs commands can do it, such as Codex, Claude Code or Antigravity.

> [!IMPORTANT]
> The source is public, but the [licence](#licence) allows noncommercial use only, and it does not allow changed versions or redistribution.

## Get started

Open your agent in the folder of your project and paste this:

```text
Set up the design canvas by following
https://raw.githubusercontent.com/CarlosVilasAlvarez/open-agentic-canvas/main/docs/setup.md
Then design a landing page for my city, for desktop and phone, and give me the address of the canvas.
```

Change the last sentence to whatever you want to see. The agent installs `oac`, creates the canvas in your project, connects itself and starts to design. It may ask for your permission to run commands. If your computer has no Chromium or Chrome, it gives you the command that installs one, because that usually needs your password.

If you would rather do it yourself, the [same page](docs/setup.md) has the commands.

## What you do, and what your agent does

| You                                                                    | Your agent                                                                              |
| ---------------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| Say what you want, in your own words                                   | Writes the screens, their states and the prototype                                      |
| Look at the canvas while it changes                                    | Takes screenshots and fixes what is cut, overlaps or can't be read, from 320 to 2560 px |
| Play the prototype, or let it play by itself                           | Plays every flow from start to finish before it tells you that it is ready              |
| Click on something, write what you'd change and tell the agent to look | Reads the note, makes the change and answers on the canvas                              |
| Choose between versions                                                | Keeps the one you chose and removes the others                                          |
| Say "build it"                                                         | Writes the code and compares the finished page with the design                          |

You can always go back, because every change is kept.

## What happens behind the canvas

You never see this part unless you want to. These are the commands that the agent runs, here on the Vigo example.

**It draws.** A design is a folder of small files called `design/`, and every element in it has a name. To change the summary of the page, the agent names it and says what is different:

```console
$ oac edit vigo --changes '[{"at": "summary", "style": {"color": "#c9c4bb"}}]'
rev 2: boards/vigo.html
```

**It checks what it drew.** An agent that only edits HTML can't tell whether the result looks right. `oac` measures the page in Chromium and answers in text, also for the widths and states that the canvas doesn't show. That grey was a mistake, and the agent finds out before you do:

```console
$ oac check midday
1 error, 0 warnings in 1 frame, from 320 to 2560 px wide
midday
  error contrast vigo/summary: contrast 1.36:1 of #c9c4bb on #e4e4e3, needs 4.5:1 → Use a darker or lighter text color, or change the background
```

**It plays the prototype.** A flow is a list of steps that runs in a real browser. The address is the one it gives you, to watch it or take over:

```console
$ oac play visit
Plan a visit to Vigo: all 11 steps work, ends on vigo
watch: http://127.0.0.1:4934/play/visit
```

**It listens.** When you press `N` on the canvas, click on something and write, the agent gets your words with the name of the element:

```console
$ oac notes
what the person says on the canvas:
1. vigo/title in the frame midday: "A little smaller, so that the model stands out"
when each is dealt with: notes {"done":[1],"reply":"what you did"}
```

**It builds.** `oac handoff` gives the agent the layout, tokens (the named colors, sizes and fonts of the design), states and flows, for React with Tailwind or plain HTML. `oac compare` then finds where the finished page differs from the design. The [bakery example](examples/bakery/web) is a small shop built both ways.

## When not to use it

- You want to draw. There are no shapes or handles to drag, and Figma or [Penpot](https://penpot.app) will serve you better.
- Your designs are in Figma. `oac import` reads web pages and HTML files, but not Figma files.
- Several agents have to design at the same time. Operations run one at a time, but an agent that rewrites a whole file from an old copy still loses what another one changed in it.
- You need it at work. See the licence below.

## Where to go next

| If you want to                                                                   | Read                                                                                                               |
| -------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| Look at designs, comment on them, choose between variants or send one to someone | [Using the canvas](docs/canvas.md)                                                                                 |
| Install it yourself, or see what your agent will run                             | [Setting up](docs/setup.md)                                                                                        |
| Connect another agent, and know what to ask it for                               | [Working with an agent](docs/agents.md)                                                                            |
| Write designs or scripts by hand                                                 | [Operations](docs/operations.md) and the [design format](internal/infrastructure/guide/format.md)                  |
| Know what it can access, or share it on a network                                | [Security](SECURITY.md)                                                                                            |
| Read the code                                                                    | [Architecture](docs/architecture.md), then the [protocol](docs/protocol.md) and [performance](docs/performance.md) |
| Report a problem                                                                 | [Contributing](CONTRIBUTING.md)                                                                                    |

## Licence

[PolyForm Strict 1.0.0](LICENSE.md). You may use `oac` for any noncommercial purpose, including personal projects, research, and work for charities, schools and public institutions. You may not use it commercially, modify it, build on it or redistribute it. This makes it source-available software; it doesn't meet the open source definition. For other uses, ask for a separate licence.

Your designs belong to you, and so does the code generated from them. A prototype exported as a single file contains the player, which you may pass on unchanged for noncommercial purposes.

Third-party software in the binary is listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). This project is not affiliated with Anthropic, OpenAI or Google.
