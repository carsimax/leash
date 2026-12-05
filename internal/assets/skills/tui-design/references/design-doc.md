# DESIGN.md

`DESIGN.md` records design intent, so later rounds can measure drift against it instead of against memory.

## Writing rule

- If `DESIGN.md` exists, propose a diff and leave the file unchanged until the user accepts, because overwriting it loses decisions other people made.
- If it does not exist, derive it from the current UI and the captures.

## Frontmatter tokens

YAML at the top of `DESIGN.md`:

| Key | Holds |
|---|---|
| `colors` | the named palette entries |
| `roles` | which color serves text, muted, accent, success, warning, error and focus |
| `glyphs` | the glyph set, for example `✓ ● ○ ▾ ▸`; `harden` checks their width |
| `spacing` | the allowed gaps |
| `widths` | rail: 50 columns; breakpoint: 140 columns |

## Sections

Eight sections in this fixed order, so two design documents can be compared side by side:

1. Overview and feel.
2. Colors and roles.
3. Type roles.
4. Layout and widths.
5. Components: rows, rails, status bar, panels.
6. States: focus, selection, loading, error, empty.
7. Motion and refresh.
8. Do and do not.

Give each rule a citable name in bold, so a critique or a `polish` pass can point to it.

<example>
**One Fact Rule**: a fact appears once per screen.
</example>
