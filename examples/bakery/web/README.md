# The bakery, built twice

This folder has the screens of `../design` as code, once in React with Tailwind (`react/`) and once in plain HTML, CSS and JavaScript (`html/`). Both were written using only the output of `oac handoff`, and `tokens.css` and `theme.css` are copied from it.

```bash
pnpm --dir examples/bakery/web build
```

To compare a screen with the design, serve `dist` on any port. The query in the address selects the screen and its state:

```bash
oac --project examples/bakery compare pay-declined 'http://127.0.0.1:4899/react/index.html?screen=pay&status=declined&email=ana@example.com'
```

The plain version matches every frame exactly. The React version matches at least 99.9% of the pixels in each frame.
