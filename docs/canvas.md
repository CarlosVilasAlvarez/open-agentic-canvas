# Using the canvas

This page is for the person who looks at the designs. It follows the order of a normal session: open the canvas, look around, play a prototype, ask for changes, and send the result to someone.

You never edit anything here. You say what you want, on the canvas or in the chat with your agent, and the agent makes the change.

## Open it

Run this in the folder of the project and open the address it prints:

```bash
oac open
```

You don't have to start or stop anything else. Any `oac` command starts the server if it isn't running, and it exits after 30 minutes without use. The address of a project stays the same, so you can keep the tab open.

## Look around

The canvas has pages, a page has sections, and a section has frames. Each frame shows one screen at one size and in one state. The same screen often appears several times, for example on a phone, on a laptop and with an error.

| To                              | Do this                                         |
| ------------------------------- | ----------------------------------------------- |
| Move                            | Mouse wheel, drag, or arrow keys                |
| Zoom                            | Ctrl or ⌘ with the wheel, pinch, or `+` and `-` |
| See everything, or real size    | `0`, or `1`                                     |
| Go to the previous or next page | `[` or `]`                                      |

## Play a prototype

The triangle next to the name of a frame opens it on its own, and you can use it as if it were finished. The four corners next to it do the same on the full screen.

The **Flows** menu has the walkthroughs that the agent prepared. A flow plays by itself and explains each step. As soon as you click or type in it, it stops and you are in control.

| To                            | Do this                                                                    |
| ----------------------------- | -------------------------------------------------------------------------- |
| Pause or continue             | `Space`                                                                    |
| Change step                   | Left and right arrows                                                      |
| Start again                   | `R`                                                                        |
| Use the full screen           | `F`                                                                        |
| See the page at another width | Drag the right edge of the design, or choose one in the list at the bottom |

Try the widths between a phone and a laptop too. `oac check` looks for text that is cut and things that overlap there, but it can't tell whether the page looks good.

## Ask for a change

Press `N`, or **+ Note** on a phone or tablet, then click on the element, write, and press `Enter`. The note stays pinned there. You can see when the agent has read it, and its reply when it is done.

An agent that has finished its turn doesn't notice new notes. Tell it in the chat to read them.

## Choose between variants

Ask the agent for alternatives, for example "give me two more versions of this page". They appear together in a section. **Compare** shows them side by side or one over another, at the same size: the arrow keys change design and `S` switches between both views. When you know which one you want, press **Choose this one**.

Your choice reaches the agent as a note. It keeps that version under the original name and removes the others.

## Go back to an earlier version

The clock next to the name of a frame shows how it looked after each change. If there is no room for the clock, point at the name of the frame. **Ask to go back to this** sends the request to your agent. Nothing is lost by going back, because that is recorded as one more change.

## Send a prototype to someone

Ask the agent to export the prototype, or do it yourself with the name of the flow, which `oac status` lists:

```bash
oac export prototype order
```

This writes `exports/order.html`, a single file with the screens, fonts, pictures and player inside. It opens with a double click, offline, on a computer without `oac`. The order flow of the bakery takes 87 KB. We have tested it in Chromium only, and the preview of some mail apps may not run it, so ask people to open it in a browser. To export again over the same file, add `--overwrite`.

## See it on your phone

The server only answers on your own computer. To reach it from other devices of yours, share the port on your [Tailscale](https://tailscale.com) network.

First start the server on a port you choose. With `--idle 24h` it waits a day before it exits, instead of 30 minutes:

```bash
oac stop && oac serve --port 5599 --idle 24h
```

Leave it running, and share that port from another terminal:

```bash
tailscale serve --bg --https=5599 http://127.0.0.1:5599
```

Then open `https://<computer>.<tailnet>.ts.net:5599/`. Use a browser and the https address: the server answers nothing else under that name. The people signed in to your tailnet can look, play and leave notes, but not run operations. Don't use `tailscale funnel`, which would publish the canvas on the internet. [Security](../SECURITY.md#who-can-do-what) has the details.

`tailscale serve` keeps sharing the port until you turn it off:

```bash
tailscale serve --https=5599 off
```

## Settings

`oac` has no settings file. These environment variables change what it assumes:

| Variable       | Meaning                                                                  |
| -------------- | ------------------------------------------------------------------------ |
| `OAC_PROJECT`  | Project folder. By default, the nearest parent that contains `design/`   |
| `OAC_CHROMIUM` | Path of the browser, if `oac` can't find it                              |
| `OAC_PORT`     | Port of the server. By default, each project gets its own and it is kept |

The installer reads `OAC_VERSION` and `OAC_BIN_DIR`, set on the `sh` side of the pipe, to install a given version or in another folder. To uninstall, delete the `oac` file.

There is no telemetry and no account. `oac` connects to the internet to download the web fonts and images that a design links, and the pages you ask it to import.
