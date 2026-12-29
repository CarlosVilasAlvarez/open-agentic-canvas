# Performance

An agent calls `oac` hundreds of times while it designs, and the person is watching the result. Both notice latency, so each common action has a time budget, and `make bench` fails if one is exceeded.

The benchmark builds the real binary and runs it on a canvas with 100 frames of 50 boards. It repeats each action between 20 and 200 times and compares the 90th percentile with the budget. The server start is measured once.

| Action                                            | Budget | Median  | 90th percentile |
| ------------------------------------------------- | ------ | ------- | --------------- |
| `status` over HTTP                                | 5 ms   | 0.97 ms | 1.76 ms         |
| `outline`, `read` and `find` over HTTP            | 5 ms   | 0.41 ms | 0.49 ms         |
| `edit`, saved to disk and history                 | 10 ms  | 2.3 ms  | 4.1 ms          |
| From an edit to the event that updates the viewer | 20 ms  | 2.9 ms  | 6.2 ms          |
| Building a frame for the browser                  | 5 ms   | 0.08 ms | 0.12 ms         |
| `screenshot`, browser already running             | 150 ms | 102 ms  | 118 ms          |
| Any command, from the shell                       | 30 ms  | 3.9 ms  | 4.8 ms          |
| Starting the server                               | 500 ms | 35 ms   |                 |

Measured in December 2026 on an Intel Core i5-14500T with Linux 6.12. For the row with three operations, the figures are those of the slowest one, `find`. The first screenshot after 5 minutes without any takes longer because Chromium has to start.

## Where the time is saved

The design is kept in memory as an immutable snapshot, and reads take no locks. An operation goes to the disk only to compare file sizes and dates, in case someone has just saved a file by hand. Anything derived from a file, such as its parsed tree or the built document, is cached by the hash of its content. An edit therefore reparses one file and rebuilds only the frames that use it.

`check` opens each board at about 15 widths, which takes about half a second the first time, with four boards at once. The result is kept until the board changes. On a canvas with 258 frames, the first check took a minute and the second one a second. If a client gives up before the end, the boards already checked are kept, and the next call goes on from there.

Chromium stays running and its pages are reused. Without that, starting the browser would dominate every screenshot.

On the canvas, frames are pictures until you get close. At most 12 frames run as live pages at once, and panning or zooming changes a single CSS transform. When someone opens the viewer, the server draws the missing pictures in the background.
