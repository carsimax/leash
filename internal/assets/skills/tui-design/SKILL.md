---
name: tui-design
description: "Trigger: redesign, critique or polish a terminal UI (TUI) layout, sidebar, status bar, terminal interface. Designs TUIs with screenshots as proof."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# TUI Design

Produces a terminal interface that feels like an IDE in a terminal (dense, calm, built for developers, no retro styling), with a rendered capture before and after every change as the evidence.

## Activation Contract

Applies to designing, critiquing or polishing a terminal UI. Web interfaces are out of scope, and so are defects with no design question, such as a crash.

## Hard Rules

- Judge rendered output: capture the screen before and after each change, because reading code does not reveal alignment, density or color problems. `references/visual-loop.md` says how to capture.
- Read `references/terminal-craft.md` before any other reference, because it defines the vocabulary, sizes and roles the others use.
- Prefer familiar IDE patterns to invention. Brand identity comes from the palette, the density and one signature move: a single distinctive visual element that identifies the product.
- Rows are costly: express hierarchy with position, weight and alignment, not with blank rows or nested boxes.
- Show each fact once per screen.
- Run one command on one target at a time, and skip polishing a look that is about to be replaced, so each capture shows the effect of one kind of change.
- Keep I/O out of render paths and key render caches on style, width and theme. Render functions run on every frame, so I/O there causes stutter and stale captures.
- Draw mockups only with what a terminal can draw: a character grid, foreground and background colors, attributes, box-drawing glyphs.

## Decision Gates

| Need | Command |
|---|---|
| Record design intent | `document` |
| Plan a new screen or change | `shape` |
| Score the current UI | `critique` |
| Reduce noise or restructure | `distill`, `layout`, `quieter` |
| Fix type roles or color | `typeset`, `colorize`, `bolder` |
| Fix labels, empty states or error text | `clarify` |
| Edge cases and sizes | `harden`, `adapt` |
| Final pass | `polish` |

## Execution Steps

1. Read the project's `DESIGN.md`; if there is none, write it with `document`.
2. Capture the current screen at the three sizes: 180x50, 140 columns (the layout breakpoint) and 80x24.
3. Run the chosen command and apply its fixes.
4. Capture again and compare with the first captures. Repeat steps 3 and 4 for at most three rounds, stopping sooner when no P0, P1 or P2 issue remains.
5. Finish with `polish`, then run the focused tests for the code touched.

## Output Contract

Report the target screen and the command run, the paths of the before and after captures, the fixes tagged P0 to P3, the open items, and the checks run with their results.

## References

- `references/terminal-craft.md`: read first, for every TUI task.
- `references/commands.md`: read when the table above names a command, before running it.
- `references/critique.md`: read when `critique` runs, and for the P0 to P3 definitions.
- `references/design-doc.md`: read for `document`, or when the project's design tokens are needed.
- `references/visual-loop.md`: read before capturing a screen.
- `NOTICE.md`: attribution; nothing to act on.
