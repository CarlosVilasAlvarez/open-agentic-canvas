# Security

To report a vulnerability, use **Report a vulnerability** in the Security tab of the repository on GitHub. Please don't open a public issue. Fixes are released only for the latest version.

## What to expect from `oac`

If any of these is not true, it is a vulnerability:

- The server listens only on `127.0.0.1` and rejects requests that come from other websites.
- Operations need a token that only the owner of the project can read.
- `oac` writes inside `design/`, and inside the project when you ask for an export or a handoff there. Symbolic links can't take it elsewhere.
- Code in a design runs in a sandbox. It can't call operations, read files or leave notes.
- If you share the port with `tailscale serve`, people in your tailnet can see the canvas and its history, including deleted designs. They can leave notes if Tailscale identifies them, and they can't run operations. Requests that arrive through Funnel can only look.

## What `oac` doesn't protect you from

Any program or user on your computer can open the canvas and leave a note, because notes don't need the token. Your agent receives them as quoted text and its guide tells it that they are only about the design, but a language model can still be persuaded by what it reads.

A design is code, like the rest of a repository. Read one that comes from someone else before you give it to your agent.
