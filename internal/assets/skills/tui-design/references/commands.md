# Design commands

Each command has one target and one kind of change. Run it, capture the result (see `visual-loop.md`), and stay within its rules; a need outside them is another command. Terms, capture sizes, type roles and color roles are defined in `terminal-craft.md`.

Contents: shape, distill, layout, typeset, quieter, bolder, colorize, clarify, harden, adapt, polish, document.

## shape

Plan before building. Ask two or three questions: who uses the screen, what decision it supports, what must be visible at 80x24. The output is a design brief; write no code.

## distill

Remove what does not earn its row: repeated facts, decorative borders, labels the data already implies. Keep each remaining fact where the reader looks first.

## layout

Fix structure and spacing. Align columns, use one rail width, and take every gap from the spacing scale in `DESIGN.md`. Check the 140-column breakpoint and the 80x24 floor.

## typeset

Assign the four type roles. Roles differ by weight or color, never by decoration. Wrap prose at 60 to 80 columns.

## quieter

For a screen that is loud. Demote the color and bold that mark routine states, so the strongest color is left for the one thing that needs action.

## bolder

For a screen where the key signal is lost. Strengthen the focus row, the active item or the error, and nothing else.

## colorize

Color by role. Map each color to a palette meaning, keep the mapping consistent across screens, and check contrast on dark and light backgrounds.

## clarify

Rewrite labels, empty states and error text so they say what happened and what to do next, in plain words.

## harden

Cover the edge cases: long names, empty lists, missing data, unicode width (glyphs whose width varies by font, including the tokens in `DESIGN.md`), narrow terminals, slow loads.

## adapt

Make the screen hold across sizes. Define what collapses or hides at each breakpoint; the primary fact stays visible at 80x24.

## polish

The final pass. Classify each remaining difference:

| Class | Meaning | Action |
|---|---|---|
| drift | departs from `DESIGN.md` | fix |
| defect | broken or misleading | fix |
| taste | a preference | list as an open item |

## document

Write or update `DESIGN.md` from the shipped UI, following `design-doc.md`.
