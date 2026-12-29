# The bakery, built twice

This folder has the three app screens of `../design` as code, once in React with Tailwind (`react/`) and once in plain HTML, CSS and JavaScript (`html/`). The poster and the price list are designs for paper, so they are not built. Both versions were written using only the output of `oac handoff`, and `tokens.css` and `theme.css` are copied from it.

Run `make setup` once in the root of the repository, and then:

```bash
pnpm --dir examples/bakery/web build
```

To compare a screen with the design, serve `dist` on any port, for example with `python3 -m http.server 4899 --directory examples/bakery/web/dist`. The query in the address selects the screen and its state:

```bash
oac --project examples/bakery compare pay-declined 'http://127.0.0.1:4899/react/index.html?screen=pay&status=declined&email=ana@example.com'
```

| Frame                      | Query                                               |
| -------------------------- | --------------------------------------------------- |
| `breads`, `breads-desktop` | none                                                |
| `breads-dark`              | `?theme=dark`                                       |
| `pay`                      | `?screen=pay`                                       |
| `pay-sending`              | `?screen=pay&status=sending&email=ana@example.com`  |
| `pay-declined`             | `?screen=pay&status=declined&email=ana@example.com` |
| `ready`                    | `?screen=ready`                                     |

The plain version matches every frame exactly, except for a few pixels of the turning spinner in `pay-sending`. The React version matches at least 99.9% of the pixels in each frame.
