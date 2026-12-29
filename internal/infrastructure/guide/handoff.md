# From design to code

For React with Tailwind, or plain HTML and CSS. The design is already HTML and CSS, so its layout, tokens and animations carry over as they are.

1. `handoff cart` returns structure, tokens, states, links, animations and what changes between sizes. With `out` it writes a folder with `tokens.css`, a Tailwind theme, clean HTML, assets and a picture per frame. `out`, here and in `export`, is outside `design/`, and files that are there stay: name another path, or send `overwrite: true`.
2. Copy the tokens first. Never write a raw color or size that has a token.
3. A design component becomes one code component: its props are the props, each `values` list is a union type, slots are children.
4. `data-state` becomes state; computed values (`is`) are derived, not stored. `data-if` is a condition, `data-each` a list. Replace `wait(…)` with the real request and keep the same states around it.
5. Put the element name on what you build as `data-testid="pay"`: `compare` then matches elements one by one, and flows translate into tests step by step.
6. `compare` the frame with your page's address, at every size on the canvas. Fix what it lists, and stop when only text rendering differs.

Take exact values from `inspect cart/pay`, not from the picture.
