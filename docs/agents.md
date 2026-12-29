# Connecting an agent

An agent can use the canvas in two ways:

- **MCP.** The operations appear as tools. This works with every agent below.
- **Command line.** The agent runs `oac` in its shell, starting with `oac guide`. Nothing is added to its context until it uses the canvas. It doesn't work if the agent runs commands in a sandbox without network access, as Codex does by default.

Run `oac init` once in your project before you start.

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

## Telling the agent about the design

Agents read a file of instructions when they start: `AGENTS.md` for Codex and Antigravity, `CLAUDE.md` for Claude Code. Add this to it:

```md
The design of this project is in `design/`. Work on it with the canvas tools, or with `oac` in the shell. Read their `guide` first.
```

## If it doesn't work

Run `oac status` in the project. If it prints the canvas, the problem is in the configuration of the agent. Otherwise, the error says what to fix.
