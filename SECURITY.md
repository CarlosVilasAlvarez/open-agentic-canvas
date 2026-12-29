# Security

This page says how to report a problem, what `oac` guarantees, what it doesn't, and who can do what on a canvas.

## Report a vulnerability

Use **Report a vulnerability** in the Security tab of the repository on GitHub. Please don't open a public issue. Fixes are released only for the latest version.

## What to expect from `oac`

If any of these is not true, it is a vulnerability:

- The server listens only on `127.0.0.1` and rejects the requests of other websites to read the canvas, leave notes or run operations.
- Operations need a token that only the owner of the project can read.
- `oac` writes inside `design/`, and inside the project when you ask for an export, a handoff or a screenshot there. It doesn't follow symbolic links, neither to read nor to write.
- Code in a design runs in a sandbox. It can't call operations, read files or leave notes.
- If you share the port with `tailscale serve`, people in your tailnet can see the canvas and its history, including deleted designs. They can leave notes if Tailscale identifies them, and they can't run operations. Requests that arrive through Funnel can only look.

## What `oac` doesn't protect you from

Any program or user on your computer can open the canvas and leave a note, because notes don't need the token. Your agent receives them as quoted text and its guide tells it that they are only about the design, but a language model can still be persuaded by what it reads.

A design is code, like the rest of a repository, so read one that comes from someone else before you give it to your agent. In particular:

- A design can load images, styles, fonts and media from any https address. Opening one can therefore tell its author's server that you did, and from which address.
- `design/.oac` belongs to your computer and `oac init` keeps it out of git. If a project you cloned brings one, delete it: it could contain notes that you never wrote.
- A website that guesses the name of an SVG in `design/assets` can show it and read its pixels, because boards need to use those files from their sandbox.

## Who can do what

The server listens on the loopback address. It rejects requests with a foreign `Host` header and, on `/api` and `/view`, those with a foreign `Origin` or that a browser marks as sent by another site. Other websites can't show its pages in a frame. Host names in `*.ts.net` are accepted because `tailscale serve` passes them on, but only from a browser over https: a network that lies about names can point one of them at your computer, but not with https. `/api` is closed to them and to any request that a proxy has forwarded.

| Request                                                           | See the canvas and its history | Leave and remove notes | Operations (`/api`) |
| ----------------------------------------------------------------- | ------------------------------ | ---------------------- | ------------------- |
| From this computer, with the token in `design/.oac/server.json`   | yes                            | yes                    | yes                 |
| From this computer without the token, including other users of it | yes                            | yes                    | no                  |
| Through Tailscale, from a user identified by `tailscale serve`    | yes                            | yes                    | no                  |
| Through Tailscale without an identity, or from Funnel             | yes                            | no                     | no                  |

The token is readable only by the owner of the project, which keeps other users, web pages and the boards themselves away from the operations. Notes don't need it: they need a JSON body and an `Origin` that belongs to the server, which browsers always send. A board can't leave notes, because its sandbox gives it an opaque origin and its policy has `connect-src 'none'`. The text of a note reaches the agent in quotes, on one line and without control characters.

The server downloads web fonts for the boards. Their address has a key that only the boards know, so another site can't make it download anything, and they never take more than 200 MB.

`oac import` copies the files that a page links. It reaches your computer or its network only when the page itself came from there, and then only the computer that sent it.

`design/.oac` is opened in a way that no symbolic link can lead out of it, and a `design` folder that is a link to somewhere outside the project is refused. The lock `design/.oac/serve.lock` ensures there is one server per project.
