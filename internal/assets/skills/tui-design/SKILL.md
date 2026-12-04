---
name: tui-design
description: "Trigger: terminal UI design, TUI redesign, IDE in a terminal, sidebar or status bar polish, critique TUI. Refine terminal UIs, proven by before/after PNGs."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.0"
---

## Activation Contract

Use this skill when you design, critique or polish a terminal UI. The target feel is an IDE inside a terminal: dense, calm and developer-first, with no retro costume. Web UIs are out of scope.

## Hard Rules

- Judge from rendered output: capture a PNG before and after each change, because code alone hides alignment, density and color problems.
- Read `references/terminal-craft.md` before any other reference; it holds the vocabulary the rest assumes.
- Prefer familiar IDE vocabulary over invention. The brand lives in the palette, the density and one signature move.
- Every row costs the reader attention: leave out blank rows and nested boxes used as hierarchy.
- Show each fact once per screen.
- Run one command on one target at a time, and skip polish on a look that is about to be replaced.
- Render paths do no I/O; caches are keyed on style, width and theme.
- Express mockups in what a terminal can draw: a character grid, foreground and background colors, attributes and box-drawing glyphs.

## Decision Gates

| Need | Command (see `references/commands.md`) |
|---|---|
| Record design intent | `document` |
| Plan a new screen or change | `shape` |
| Score the current UI | `critique` |
| Reduce noise or restructure | `distill`, `layout`, `quieter` |
| Fix type roles or color | `typeset`, `colorize`, `bolder` |
| Handle edge cases and sizes | `harden`, `adapt` |
| Final pass | `polish` |

## Execution Steps

1. Write or read `DESIGN.md` (`references/design-doc.md`).
2. Capture the current screen at 180x50, at 140 columns (the layout breakpoint) and at 80x24, following `references/visual-loop.md`.
3. Run the command the gate chose and apply its fixes.
4. Capture again and compare. Repeat for at most three rounds.
5. Finish with `polish` and the focused tests for the code you touched.

## Output Contract

Report:

- the target screen and the command run;
- paths of the before and after PNGs;
- fixes tagged P0 to P3;
- open items;
- checks run.

## References

- `NOTICE.md`: attribution for the methodology this skill is inspired by.
- `references/terminal-craft.md`
- `references/commands.md`
- `references/critique.md`
- `references/design-doc.md`
- `references/visual-loop.md`
