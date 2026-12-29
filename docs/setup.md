# Setting up

This page is for the agent that sets up the canvas, and for anyone who wants to do it by hand. The four steps take a minute, and each one says how to know that it worked.

If you are an agent: run the commands in the folder of the person's project. Don't use `sudo` yourself. When a step needs it, show the command to the person and continue when they have run it.

## 1. A browser

`oac` uses Chromium or Chrome to take screenshots, measure pages and test prototypes. It runs without a window, so a server without a screen works too. If one is installed, go to the next step.

| System | Command                                                                                                                                    |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------ |
| macOS  | `brew install --cask google-chrome`, or the [download](https://www.google.com/chrome/). Edge also works                                    |
| Debian | `sudo apt install chromium`                                                                                                                |
| Ubuntu | The `.deb` file from the [Chrome download page](https://www.google.com/chrome/). We haven't tested the `chromium` package, which is a snap |
| Fedora | `sudo dnf install chromium`                                                                                                                |
| Arch   | `sudo pacman -S chromium`                                                                                                                  |
| WSL    | As in the Linux distribution you use. The browser of Windows doesn't count                                                                 |

In a container, Chromium needs a normal user and `docker run --security-opt seccomp=unconfined`, because Docker blocks its sandbox by default.

If the browser is in an unusual place, set `OAC_CHROMIUM` to its full path.

## 2. The program

```bash
curl -fsSL https://raw.githubusercontent.com/CarlosVilasAlvarez/open-agentic-canvas/main/install.sh | sh
```

The [script](../install.sh) downloads the latest release, verifies its checksum and puts `oac` in `~/.local/bin`. It doesn't use `sudo` or edit your shell profile. You can also [build it from source](../CONTRIBUTING.md#build-and-check).

`oac version` should answer. If the shell can't find it, `~/.local/bin` is not in the `PATH`: use the full path, `~/.local/bin/oac`, here and in step 4.

## 3. The canvas

In the folder of the project:

```bash
oac init
```

Then `oac doctor` starts the browser and the server, and says what is missing and how to fix it:

```console
$ oac doctor
ok: oac v0.1.0 on linux/amd64
problem: browser, no Chromium or Chrome was found on this computer. The canvas works without it, but oac needs one to take screenshots, check designs and play flows
  fix: To install it, run `sudo apt install chromium`. Then try again. If you have one in an unusual place, set OAC_CHROMIUM to its full path
ok: canvas, at http://127.0.0.1:5173/
```

The last line has the address of the canvas. It stays the same for each project.

## 4. The agent

For Claude Code:

```bash
claude mcp add canvas -- oac mcp
```

[Codex, Antigravity and other agents](agents.md#which-connection-to-use) are set up in a similar way.

An agent that has just added the connection sees the tools the next time it starts. Until then it can do the same from the shell: `oac guide` explains how to design, and `oac --help` lists the operations. Codex runs its shell without network access, so it has to be started again.

## Look around first

The repository has two finished designs. Clone it and run `oac open` in `examples/vigo` or `examples/bakery`.
