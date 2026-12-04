# Terminal craft

Read this first for any terminal UI task. Contents: medium, hierarchy, density, color roles, IDE vocabulary, refuse list, verification.

## Medium

A terminal is a character grid. Every element sits on cells, uses foreground and background colors plus attributes (bold, dim, underline, reverse) and box-drawing glyphs. Design inside that grid; a mockup that needs pixels, shadows or fonts cannot ship.

## Hierarchy

Build hierarchy from position, weight and color contrast, in that order. Use the four type roles: title, value, label and meta. Indentation and alignment carry structure; boxes do not.

## Density

Aim for the density of an IDE: many facts, little padding. Each row must carry information. Group related facts on one row and separate groups with one blank row at most.

## Color roles

Assign color by meaning: text, muted, accent, success, warning, error, focus. Use no more than a few hues. Check both dark and light backgrounds, and keep the strongest color for the item that needs action.

## IDE vocabulary

Use names and shapes developers already know: a sidebar or rail, tabs, a status bar, a breadcrumb, a command palette, a gutter, a problems list. Familiar patterns cost no learning time.

## Refuse list

Decline these because each costs rows or attention without informing:

1. blank rows used as separators everywhere
2. nested boxes as hierarchy
3. the same fact shown twice
4. decorative borders around single items
5. ASCII-art banners
6. rainbow color without role meaning
7. emoji as status indicators
8. spinners that move when nothing is loading
9. truncation that hides the distinguishing part of a name
10. layouts that need a wide terminal to be usable
11. hardcoded colors that ignore the theme

## Verification

- Capture at 180x50, 140 columns and 80x24.
- The primary fact is visible at 80x24.
- Each color maps to one role.
- No fact appears twice on a screen.
- Focus and selection are visible without color alone.
- Long names, empty lists and narrow widths render without breaking the layout.
