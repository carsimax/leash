# Package `internal/tui/styles` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles`

Source file today: `styles.go`. Package name `styles`.

## 1. Purpose

The colour palette and the ready-made text and box styles every TUI screen
uses, plus two small presentation helpers (the list cursor and the version
tagline). No state, no I/O.

Dependency: `github.com/charmbracelet/lipgloss` (`AdaptiveColor`, `Style`,
`NewStyle`, `DoubleBorder`, `NormalBorder`).

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/tui/screens/*.go` (16 files) | `Cursor`, `Tagline`, `TitleStyle`, `HeadingStyle`, `HelpStyle`, `SubtextStyle`, `SelectedStyle`, `UnselectedStyle`, `SuccessStyle`, `ErrorStyle`, `WarningStyle`, `FrameStyle`, `ProgressFilled`, `ProgressEmpty`, `PercentStyle` |
| `internal/tui/model_test.go` | `SelectedStyle`, `UnselectedStyle` |

Screens call `.Render(...)` on the styles and concatenate `Cursor` as a
string prefix, so the styles must stay `lipgloss.Style` values and `Cursor` a
string constant. `PanelStyle` and the `Color*` variables have no importer
today besides tests.

## 2. Exported API

```go
var (
	ColorBase     = lipgloss.AdaptiveColor{Dark: "#6B675E", Light: "#B1ADA1"}
	ColorSurface  = lipgloss.AdaptiveColor{Dark: "#6B675E", Light: "#B1ADA1"}
	ColorOverlay  = lipgloss.AdaptiveColor{Dark: "#6B675E", Light: "#B1ADA1"}
	ColorText     = lipgloss.AdaptiveColor{Dark: "#F4F3EE", Light: "#1F1E1D"}
	ColorSubtext  = lipgloss.AdaptiveColor{Dark: "#B1ADA1", Light: "#6B675E"}
	ColorLavender = lipgloss.AdaptiveColor{Dark: "#C15F3C", Light: "#C15F3C"}
	ColorGreen    = lipgloss.AdaptiveColor{Dark: "#8FB573", Light: "#4E7A3A"}
	ColorPeach    = lipgloss.AdaptiveColor{Dark: "#D97757", Light: "#A84F31"}
	ColorRed      = lipgloss.AdaptiveColor{Dark: "#E07A5F", Light: "#B23A2E"}
	ColorBlue     = lipgloss.AdaptiveColor{Dark: "#8FA8C8", Light: "#3E5F8A"}
	ColorMauve    = lipgloss.AdaptiveColor{Dark: "#D97757", Light: "#A84F31"}
	ColorYellow   = lipgloss.AdaptiveColor{Dark: "#E9B872", Light: "#9A6A12"}
	ColorTeal     = lipgloss.AdaptiveColor{Dark: "#8FB573", Light: "#4E7A3A"}
)

const Cursor = "▸ " // U+25B8 followed by one space

func Tagline(version string) string

var (
	TitleStyle, HeadingStyle, HelpStyle, SubtextStyle, SelectedStyle,
	UnselectedStyle, SuccessStyle, ErrorStyle, WarningStyle,
	FrameStyle, PanelStyle, ProgressFilled, ProgressEmpty, PercentStyle lipgloss.Style
)
```

The colour variables have the concrete type `lipgloss.AdaptiveColor` (tests
read their `Dark` and `Light` fields). No errors, no unexported identifier a
test depends on.

### Names declared by test files

Internal package: only `TestPaletteIsAdaptiveClaude`. External package
(`styles_test`): the `TestContract…` functions in `styles_contract_test.go`.

`.deadcode-baseline.txt` names nothing in this package.

## 3. Behavior

### 3.1 Palette

The thirteen values in section 2 are the palette: each has a colour for dark
terminal backgrounds and one for light ones, as upper-case `#RRGGBB`. The
names are historical slots, not descriptions: `ColorLavender` is the accent
(a terracotta, identical in both modes), `ColorMauve` equals `ColorPeach`,
`ColorTeal` equals `ColorGreen`, and `ColorBase`, `ColorSurface` and
`ColorOverlay` are the same grey pair.

### 3.2 `Cursor`

The prefix of the focused list item: the character U+25B8 (small black
right-pointing triangle) and one space.

### 3.3 `Tagline(version)`

Returns the text shown as the welcome screen title:

- when the first byte of `version` is an ASCII digit `0`–`9`: `v` + `version`;
- otherwise `version` unchanged.

| Input | Output |
|---|---|
| `1.2.3` | `v1.2.3` |
| `0` | `v0` |
| `9-rc1` | `v9-rc1` |
| `dev` | `dev` |
| `v1.2.3` | `v1.2.3` |
| `(devel)` | `(devel)` |
| empty | empty |
| ` 1.2.3` (leading space) | unchanged |
| `-1` | `-1` |
| `١` (a non-ASCII digit) | unchanged |

### 3.4 Text styles

Each is a fresh `lipgloss.NewStyle()` with only a foreground colour and,
where marked, bold. No background, padding, border, italic or underline.

| Style | Foreground | Bold |
|---|---|---|
| `TitleStyle` | `ColorLavender` | yes |
| `HeadingStyle` | `ColorMauve` | yes |
| `HelpStyle` | `ColorSubtext` | no |
| `SubtextStyle` | `ColorSubtext` | no |
| `SelectedStyle` | `ColorLavender` | yes |
| `UnselectedStyle` | `ColorText` | no |
| `SuccessStyle` | `ColorGreen` | no |
| `ErrorStyle` | `ColorRed` | no |
| `WarningStyle` | `ColorYellow` | no |
| `ProgressFilled` | `ColorGreen` | no |
| `ProgressEmpty` | `ColorOverlay` | no |
| `PercentStyle` | `ColorPeach` | yes |

### 3.5 Box styles

No text colour or weight; a border on all four sides and padding.

| Style | Border | Border colour | Padding (top, right, bottom, left) |
|---|---|---|---|
| `FrameStyle` | `lipgloss.DoubleBorder()` | `ColorLavender` | 1, 2, 1, 2 |
| `PanelStyle` | `lipgloss.NormalBorder()` | `ColorOverlay` | 0, 1, 0, 1 |

The styles capture the colour **values** at package initialisation:
reassigning a `Color*` variable later does not change an existing style.

## 4. File formats

None.

## 5. Tests and file placement

Existing test: `styles_test.go` (internal package) checks three palette
entries.

Added: `styles_contract_test.go` (external package `styles_test`, 5 tests):
every palette value, `Cursor`, the `Tagline` table, and the colour, weight,
border and padding of every style through `lipgloss` getters.

### Not pinned by a test

- Rendered escape sequences: they depend on the terminal colour profile the
  test process detects, so the tests read style properties instead.

## 6. Defects and oddities (pinned as-is)

1. **Colour names do not match the colours** (3.1): `ColorLavender` is
   terracotta, and three pairs of names share one value.
2. **`ColorBlue`, `ColorTeal`, `ColorBase`, `ColorSurface` and `PanelStyle`
   are unused** outside this package and its tests.
3. **`HelpStyle` and `SubtextStyle` are identical**, as are `TitleStyle` and
   `SelectedStyle`, and `SuccessStyle` and `ProgressFilled`.
4. **`Tagline` decides on the first byte only**: `9lives` becomes `v9lives`,
   and a version with a leading space is left without the prefix.
5. **Everything is an exported mutable variable**; any package can restyle
   the TUI by assignment.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/tui/model_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/styles/styles_test.go` | deleted; covered by `internal/tui/styles/styles_contract_test.go` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestPaletteIsAdaptiveClaude`.
