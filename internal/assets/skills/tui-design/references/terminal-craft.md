# Terminal craft

The shared vocabulary for every TUI task. The other references use these terms, sizes and roles without repeating them.

Contents: medium, hierarchy, density, color roles, IDE vocabulary, refuse list, verification checklist.

## Medium

A terminal is a grid of cells. Each cell has a foreground color, a background color and attributes (bold, dim, underline, reverse); lines and corners come from box-drawing glyphs. A mockup that needs pixels, shadows or a particular font cannot ship, so design in cells from the start.

## Hierarchy

Build hierarchy from three tools, in this priority: position first, then weight, then color contrast. Reach for the next tool only when the previous one is not enough.

Text has four type roles:

| Role | Carries |
|---|---|
| title | the name of a screen or group |
| value | the data the reader came for |
| label | what a value is |
| meta | secondary detail: counts, timestamps, hints |

Structure comes from indentation and alignment, not from boxes.

## Density

Aim for IDE density: many facts, little padding.

- Every row carries information.
- Related facts share a row.
- At most one blank row separates two groups.
- A fact appears once per screen; a second copy costs a row and makes the reader check whether the two agree.

## Color roles

Assign color by meaning, never by decoration. The seven roles: text, muted, accent, success, warning, error, focus.

- Use few hues; each color maps to one role, the same on every screen.
- Check every role on a dark and on a light background.
- Reserve the strongest color for the one item that needs action.

## IDE vocabulary

Use the patterns developers already know, because a familiar pattern costs no learning: sidebar or rail, tabs, status bar, breadcrumb, command palette, gutter, problems list.

## Refuse list

Decline each of these, because each spends rows or attention without informing. When a request asks for one, offer the alternative.

| Pattern | Alternative |
|---|---|
| Blank rows as separators everywhere | one blank row between groups, alignment inside them |
| Nested boxes as hierarchy | indentation and type roles |
| The same fact twice | keep it where the reader looks first |
| Decorative borders around single items | no border |
| ASCII-art banners | a one-row title |
| Rainbow color without role meaning | the seven color roles |
| Emoji as status indicators | a single-width glyph plus a color role |
| Spinners that move when nothing loads | motion only while work is in progress |
| Truncation that hides the distinguishing part of a name | truncate the shared part and keep the part that differs |
| Layouts usable only on a wide terminal | a layout that holds at 80x24 |
| Hardcoded colors that ignore the theme | palette roles |

## Verification checklist

Run this on the captures, not on the code:

- [ ] Captures exist at 180x50, at 140 columns (the layout breakpoint) and at 80x24.
- [ ] The primary fact is visible at 80x24.
- [ ] Each color maps to one role.
- [ ] No fact appears twice.
- [ ] Focus and selection are visible without relying on color alone.
- [ ] Long names, empty lists and narrow widths do not break the layout.
