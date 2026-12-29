# Working with an agent

This page connects your agent to the canvas and then suggests what to ask it for. Before you start, [install a browser and `oac`](../README.md#get-started) and run `oac init` once in your project.

The agent doesn't open the browser itself. `oac` does, on the computer where it runs. If your agent works on a remote machine or in a container, that is where Chromium has to be.

## Which connection to use

- **MCP.** The operations appear as tools. This works with every agent below, and it is the one to choose if you are not sure.
- **Command line.** The agent runs `oac` in its shell, starting with `oac guide`. Nothing is added to its context until it uses the canvas. It doesn't work if the agent runs commands in a sandbox without network access, as Codex does by default.

## Claude Code

Claude Code works with both. To use MCP, run this in your project:

```bash
claude mcp add canvas -- oac mcp
```

## Codex CLI

Use MCP. In the shell, Codex would get the error `server.sandboxed`, but MCP servers run outside the sandbox.

```bash
codex mcp add canvas -- oac mcp
```

Codex asks for permission before each operation that changes something. With `codex exec` there is nobody to ask, so those operations are refused. To allow all of them, add the last line of this block to `~/.codex/config.toml`:

```toml
[mcp_servers.canvas]
command = "oac"
args = ["mcp"]
default_tools_approval_mode = "approve"
```

Codex uses the canvas of the folder where you start it.

## Antigravity CLI

Use MCP. Create `.agents/mcp_config.json` in your project with the content below, and accept when Antigravity asks whether you trust the workspace. It needs the full path of the project:

```json
{
  "mcpServers": {
    "canvas": {
      "command": "oac",
      "args": ["--project", "/full/path/to/project", "mcp"]
    }
  }
}
```

Antigravity asks for permission before each tool call. To allow all of them, use `/permissions` to add the rule `mcp(canvas/*)`. The Antigravity app and IDE read the same file.

## Other agents

Any agent that supports MCP can start the server with the command `oac mcp`. If you can't choose the folder where it starts, use `oac --project /full/path/to/project mcp`.

## Tell it that the design exists

Agents read a file of instructions when they start: `AGENTS.md` for Codex and Antigravity, `CLAUDE.md` for Claude Code. Add this to it:

```md
The design of this project is in `design/`. Work on it with the canvas tools, or with `oac` in the shell. Read their `guide` first.
```

## What to ask for

You don't need to know the operations. The agent reads its own guides, which explain how to write a design, what makes one good and how to check it. These requests make good use of the canvas:

- **Start from your product.** "Take the look of this project and design the settings page." The agent runs `adopt`, which reads your Tailwind theme or CSS variables, so that the design uses your colors, fonts and sizes.
- **Ask for the states.** "Show it empty, loading and with an error, on a phone and on a desktop." They are the part that tends to be missing when the code is written.
- **Ask for a flow.** "Make a flow where the card is declined." You can play it, and the agent can test it after each change.
- **Ask for alternatives.** "Give me two more versions of the header." You [choose on the canvas](canvas.md#choose-between-variants).
- **Bring what you have.** "Import http://localhost:3000/cart and improve it." It also reads HTML files.
- **Build it.** "Implement the cart from the design, then compare your page with it."

When you leave notes on the canvas, tell the agent to read them. It only notices new ones by itself while it is working.

## If it doesn't work

If the agent gets the error `browser.missing`, install Chromium or Chrome, or set `OAC_CHROMIUM` to its full path and restart the server with `oac stop`.

Run `oac screenshot <frame>` in the project, with the name of any frame that `oac status` lists. It uses the server and the browser, so if it works, the problem is in the configuration of the agent. Otherwise, the error says what to fix.

Desktop apps often don't read the `PATH` of your shell. If yours can't find `oac`, write its full path, which `command -v oac` prints, as the command.
