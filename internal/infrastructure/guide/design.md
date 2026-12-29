# Design

What separates a design from a filled template, in the order in which you decide it. Defaults, not laws: the person's own direction wins.

## Decide

- **Decide the one thing.** Each screen has one job and one main action. Say it in a sentence before you draw. Remove what does not serve it.
- **One bold direction.** Name it in a few words (a gig poster, a ship's log) and say what someone will remember tomorrow. Then push it: scale, asymmetry, overlap, one strong colour. Timid and evenly spread is forgotten.
- **Take the look from the subject.** Its materials, tools and places. Not from what is common: gradients on text, glows, cards inside cards, an icon over every heading, pills everywhere, three equal boxes.
- **Not from your habits either.** A cream background, a serif display face and a clay or brick accent: only if the brief or the brand asks for it.

## Say

- **Real content.** Real names, prices, dates and lengths, in the language of the product. Try the longest name and the empty list. Never lorem ipsum, never invented numbers presented as facts.
- **The theme is for the look, not the voice.** Texts say what a person of that trade would say to a customer, out loud, without blushing. No verses, puns or winks at the theme, least of all where someone books, pays, asks or reads a price: there, show the options and let them act.
- **Words are design.** Buttons say what they do ("Pay €24", not "Submit"). Sentences, not slogans.

## Set the look

- **Type from the subject too.** Pick one or two families for its character and load them from Google Fonts (`guide format`, Fonts). Not what this computer has installed: elsewhere it falls back to Times or Arial.
- **Hierarchy by size, weight and space**, in that order; color last. Two or three text sizes per screen do most of the work.
- **Few tokens.** One accent. Neutrals with a slight tint of it. Spacing from one scale. If a value is used three times, it is a token.
- **Group by nearness.** More space between groups than inside them. Lines and boxes only when space is not enough.

## Fit every screen

- **Phone first, then what width gives you**: columns, side by side, more in view. A wide phone screen is not a desktop design.
- **Then a large monitor.** Backgrounds fill the width; what is read does not. The content of every section, the bar at the top included, sits in one centred container (`max-width: 1280px; margin-inline: auto`, plus the side padding), so that all of them share the same edges. Without it a page made at 1440 falls apart at 2560: title at one edge, picture at the other, nothing between. Tools that live from width (a table, a board, a map) may use it all.
- **And every width between.** People resize windows and hold tablets both ways. Columns in `fr` with `minmax(0, 1fr)`, not in pixels; big type with `min(144px, 11vw)`; `flex-wrap` on rows; a breakpoint where the content stops fitting, not where a device ends. `check` tries from 320 to 2560 px.
- **Navigation on a phone**: one icon button of 48 px (three lines, with `aria-label`) that opens the links across the whole width, large, in the display face, one per row with a line between. It closes when one is chosen. Not the desktop row squeezed in, nor a small boxed word.
- **No painted phone**: no fake status bar, clock or keyboard. The real one draws them.
- **Paper** is read at another distance: 12 pt (16px) for running text, never under 9 pt (12px) for captions.
- **Touch** targets of 44 px, text of 16 px or more in fields, contrast of 4.5 to 1.

## Bring it to life

- **Every state exists**: empty, loading, error, long, done. Each says what happened and what to do next.
- **Movement explains**: where something came from, that it was received. 150 to 400 ms, easing out, and still under `prefers-reduced-motion`.

## Look at it

Before you show it, take the screenshot at phone and desktop size, and a page also with `size: "2560xauto"`; look at it as the person will, and remove one thing.
