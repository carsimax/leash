# Design commands

Read this when the gate in `SKILL.md` names a command. Each command has one target and one kind of change. Run it, capture the result, and stop at its rules.

## shape

Plan before building.

- Ask two or three questions: who uses the screen, what decision it supports, what must be visible at 80x24.
- Output a design brief and no code.

## distill

Remove what does not earn its row.

- Drop repeated facts, decorative borders and labels the data already implies.
- Keep the fact where the reader looks first.

## layout

Fix structure and spacing.

- Align columns, set one rail width, and keep spacing on the scale in `DESIGN.md`.
- Check the 140-column breakpoint and the 80x24 floor.

## typeset

Assign type roles using four: title, value, label and meta.

- A role differs by weight or color, never by decoration.
- Wrap prose at 60 to 80 columns.

## quieter

Lower the volume of loud screens.

- Demote color and bold that mark routine states.
- Reserve the strongest color for the single thing that needs action.

## bolder

Raise the volume where the key signal is lost.

- Strengthen the focus row, the active item or the error, and nothing else.

## colorize

Assign color by role.

- Map each color to a meaning in the palette and keep it consistent across screens.
- Check contrast on dark and light backgrounds.

## clarify

Rewrite labels, empty states and error text.

- Say what happened and what to do next in plain words.

## harden

Cover edge cases.

- Long names, empty lists, missing data, unicode width, narrow terminals and slow loads.

## adapt

Make the layout hold across sizes.

- Define what collapses or hides at each breakpoint; the primary fact stays visible at 80x24.

## polish

Final pass.

- Classify each remaining difference as drift (departure from `DESIGN.md`), defect, or taste.
- Fix drift and defects; list taste items as open.

## document

Write or update `DESIGN.md` from the shipped UI (see `design-doc.md`).
