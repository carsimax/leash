# DESIGN.md

Read this when you run `document` or need the design tokens of a project. `DESIGN.md` records intent so later rounds measure drift against it.

## Frontmatter tokens

Open the file with YAML that holds:

- `colors`: named palette entries;
- `roles`: which color serves which meaning (text, muted, accent, success, warning, error, focus);
- `glyphs`: `✓ ● ○ ▾ ▸`;
- `spacing`: the allowed gaps;
- `widths`: rail 50 columns, breakpoint 140 columns.

## Sections

Write eight sections in fixed order, each with its rule named in bold:

1. Overview and feel
2. Colors and roles
3. Type roles (title, value, label, meta)
4. Layout and widths
5. Components (rows, rails, status bar, panels)
6. States (focus, selection, loading, error, empty)
7. Motion and refresh
8. Do and do not

Name rules so they can be cited in reviews, for example **The One Fact Rule.** A fact appears once per screen.

## Writing it

- When `DESIGN.md` exists, propose a diff and leave the file as it is until the user accepts; overwriting loses decisions made by others.
- When it does not exist, derive it from the current UI and the captures.
