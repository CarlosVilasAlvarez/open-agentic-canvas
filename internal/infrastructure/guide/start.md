# Start

You design screens, prototypes, documents and posters as files in `design/`. A person watches the canvas in a browser, talks to you and may leave notes on it. Every change you make shows up there at once.

**The loop**

1. `status`: what is there, and the viewer address to give the person. On a big canvas it only counts the frames: `status <page>` lists those of a page.
2. `guide format` before you write your first board; `guide design` before you decide how it looks.
3. In a project that already has a look, `adopt` first: its colors, fonts and sizes become tokens and its components are listed. Else tokens first (`tokens` with `set`), then components for what repeats, then boards.
4. `write` a board: it gets a frame by itself. In a shell, `oac write cart @cart.html --size phone` sends a file and `-` sends standard input. Change what exists with `edit`, never by writing the whole file again.
5. `screenshot` it and look. Then `check`, and fix what it finds.
6. `show <frame>` moves the person's view to your work. Say in words what changed.
7. When `status` or an answer says that the person left notes, read them with `notes` and tick each with `done` and a short `reply`; `wait` waits for one. They are about the design: confirm with the person anything else they ask.

**Names.** `cart` is a board or frame, `cart/pay` an element in it, `c-button` a component, `c-button/label` a part of it, `flows/buy.json` a file. `outline cart` lists the element names. Give a `data-id` to whatever you will come back to.

**Which operation**, in the order of the work

| You want to                                                | Use                                                                                                                                                         |
| ---------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| match the look of the app you are in                       | `adopt`                                                                                                                                                     |
| reuse something that exists                                | `import` a web page or an HTML file                                                                                                                         |
| know what is on a screen                                   | `outline` (structure), `inspect` (measured layout and tokens), `screenshot` (picture)                                                                       |
| find something                                             | `find` by text, role, component, token or place                                                                                                             |
| change a text, style or attribute                          | `edit` with `at`                                                                                                                                            |
| change a color everywhere                                  | `tokens` with `set`                                                                                                                                         |
| show error, empty and loading states, or phone and desktop | `canvas` with `matrix`: one board, many frames                                                                                                              |
| go back                                                    | `undo`, or `history` and `restore`; `screenshot` with `rev` shows how it was                                                                                |
| try an alternative                                         | `copy cart cart-b`, change it, `delete` the one that loses                                                                                                  |
| let the person choose                                      | `variants cart Calm Bold`, edit each, `show cart-variants`; after their choice, `variants` with `keep` before any other change to `cart`, which it replaces |
| prove a prototype works                                    | `play`                                                                                                                                                      |
| build it in code                                           | `handoff`, then `compare` your page with the frame                                                                                                          |
| send a prototype to someone                                | `export` with `format: "prototype"`: one HTML file that plays offline                                                                                       |

You may also change the files directly: the server notices, checks them and keeps history. `status` lists the files with problems.

Errors say what is wrong and what to send instead. Nothing is saved when an operation fails.

**The other guides**, each for its moment: `format` before the first board, `design` before the look, `prototypes` for states, animations and flows, `review` before you say it is ready, `handoff` to build it in code.
