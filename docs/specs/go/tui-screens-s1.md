# Package `internal/tui/screens`, unit S1 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens`

Unit S1 is eight files of package `screens`: `welcome.go`, `detection.go`,
`dependency_tree.go`, `installing.go`, `complete.go`, `common.go`,
`claude_model_picker.go`, `backups.go`. The other eight files of the package
are unit S2 (`docs/specs/go/tui-screens-s2.md`). Both units compile into one
package, so the seam in section 2.3 lists by name what each side must
provide to the other.

## 1. Purpose

Pure functions that turn TUI state into the text of one screen: the welcome
menu (with its small-terminal fallbacks), system detection, the install
plan, install progress, the completion summary, the Claude model picker and
the backup management screens. The unit also owns the two row helpers every
screen of the package uses (option rows and checkbox rows), the generic
"operation running" screen, the word-wrap helper, and the model picker's
state type and key handling. No I/O and no goroutines. The only package
state is three read-only tables of the model picker.

Dependencies:

| Package | Used for |
|---|---|
| `github.com/charmbracelet/lipgloss` | `Style`, `Width`, `Height` (display width and row count of rendered text) |
| `github.com/rivo/uniseg` | grapheme clusters when a single word must be cut |
| `internal/tui/styles` | `Cursor`, `Tagline`, `TitleStyle`, `HeadingStyle`, `HelpStyle`, `SubtextStyle`, `SelectedStyle`, `UnselectedStyle`, `SuccessStyle`, `ErrorStyle`, `WarningStyle`, `FrameStyle`, `ProgressFilled`, `ProgressEmpty`, `PercentStyle` (see `docs/specs/go/tui-styles.md`) |
| `internal/update` | `UpdateResult`, `HasUpdates` |
| `internal/system` | `DetectionResult`, `SystemInfo`, `ToolStatus`, `ConfigState`, `DependencyReport`, `Dependency` |
| `internal/planner` | `ResolvedPlan` (`OrderedComponents`, `AddedDependencies`) |
| `internal/catalog` | `MVPComponents` (component descriptions) |
| `internal/model` | `Selection`, `ComponentID`, `ClaudeModelAlias` and its four values, `ClaudeEffort`, `ClaudeEffortDefault`, `ClaudePhaseAssignment`, `ClaudeDefaultAssignments`, `ClaudePhaseAssignmentsFromLegacy`, `ClaudeEffortsForModel`, `ClaudeEffortAllowedForModel` |
| `internal/backup` | `Manifest` (`ID`, `Description`, `CreatedByVersion`), `Manifest.DisplayLabel()` |

### Importers and the identifiers they use

| Importer | Identifiers of this unit |
|---|---|
| `internal/tui/model.go` | `WelcomeOptions`, `RenderWelcomeWithViewport`, `DetectionOptions`, `RenderDetection`, `DependencyTreeOptions`, `RenderDependencyTree`, `RenderInstalling`, `RenderComplete`, `CompletePayload`, `FailedStep`, `MissingDep`, `UpdateInfo`, `RenderOperationRunning`, `ClaudeModelPickerState`, `ClaudeModePhaseList`, `NewClaudeModelPickerStateFromPhaseAssignments`, `HandleClaudeModelPickerNav`, `RenderClaudeModelPicker`, `ClaudeModelPickerOptionCount`, `BackupMaxVisible`, `RenderBackups`, `RenderRestoreConfirm`, `RenderRestoreResult`, `RenderDeleteConfirm`, `RenderDeleteResult`, `RenderRenameBackup` |
| `internal/tui/progress.go` | `InstallProgress`, `ProgressItem` |
| `internal/app/command_dispatch_test.go`, tests in `internal/tui` | `NewClaudeModelPickerStateFromPhaseAssignments`, `ClaudeModelPickerOptionCount`, `WelcomeOptions` |
| `welcome_test.go` (package `screens_test`) | `WelcomeOptions`, `RenderWelcome` |

`.deadcode-baseline.txt` lists three functions of this unit with their file:
`claude_model_picker.go NewClaudeModelPickerStateFromAssignments`,
`welcome.go RenderWelcome` and `welcome.go RenderWelcomeWithWidth`. Keep them
in those files or the dead-code ratchet reports a change.

## 2. API

### 2.1 Exported API

```go
// common.go
func RenderOperationRunning(title, detail string, spinnerFrame int) string

// welcome.go
func WelcomeOptions(updateResults []update.UpdateResult, updateCheckDone bool) []string
func RenderWelcome(cursor int, version string, updateBanner string,
	updateResults []update.UpdateResult, updateCheckDone bool) string
func RenderWelcomeWithWidth(cursor int, version string, updateBanner string,
	updateResults []update.UpdateResult, updateCheckDone bool, width int) string
func RenderWelcomeWithViewport(cursor int, version string, updateBanner string,
	updateResults []update.UpdateResult, updateCheckDone bool, width int, height int) string

// detection.go
func DetectionOptions() []string // "Continue", "Back"
func RenderDetection(result system.DetectionResult, cursor int) string

// dependency_tree.go
func DependencyTreeOptions() []string // "Continue", "Back"
func RenderDependencyTree(plan planner.ResolvedPlan, selection model.Selection, cursor int) string

// installing.go
type ProgressItem struct {
	Label  string
	Status string
}
type InstallProgress struct {
	Percent     int
	CurrentStep string
	Items       []ProgressItem
	Logs        []string
	Done        bool
	Failed      bool
}
func RenderInstalling(progress InstallProgress, spinner string) string

// complete.go
type FailedStep struct {
	ID    string
	Error string
}
type MissingDep struct {
	Name        string
	InstallHint string
}
type UpdateInfo struct {
	Name             string
	InstalledVersion string
	LatestVersion    string
	UpdateHint       string
}
type CompletePayload struct {
	ConfiguredAgents    int
	InstalledComponents int
	FailedSteps         []FailedStep
	RollbackPerformed   bool
	RollbackComplete    bool
	MissingDeps         []MissingDep
	AvailableUpdates    []UpdateInfo
	ManualActions       []string
}
func RenderComplete(data CompletePayload) string

// claude_model_picker.go
type ClaudePickerMode int
const (
	ClaudeModePhaseList    ClaudePickerMode = 0
	ClaudeModeModelSelect  ClaudePickerMode = 1
	ClaudeModeEffortSelect ClaudePickerMode = 2
)
type ClaudeModelPickerState struct {
	Assignments   map[string]model.ClaudePhaseAssignment
	Mode          ClaudePickerMode
	SelectedPhase string
}
func NewClaudeModelPickerStateFromAssignments(assignments map[string]model.ClaudeModelAlias) ClaudeModelPickerState
func NewClaudeModelPickerStateFromPhaseAssignments(assignments map[string]model.ClaudePhaseAssignment) ClaudeModelPickerState
func HandleClaudeModelPickerNav(key string, state *ClaudeModelPickerState, cursor int) (handled bool, assignments map[string]model.ClaudePhaseAssignment)
func RenderClaudeModelPicker(state ClaudeModelPickerState, cursor int, height ...int) string
func ClaudeModelPickerOptionCount(state ClaudeModelPickerState) int

// backups.go
const BackupMaxVisible = 10 // untyped
func RenderBackups(backups []backup.Manifest, cursor int, scrollOffset int, pinErr error) string
func RenderRestoreConfirm(manifest backup.Manifest, cursor int) string
func RenderRestoreResult(manifest backup.Manifest, err error) string
func RenderDeleteConfirm(manifest backup.Manifest, cursor int) string
func RenderDeleteResult(manifest backup.Manifest, err error) string
func RenderRenameBackup(manifest backup.Manifest, inputText string, cursorPos int) string
```

`RenderWelcome` is `RenderWelcomeWithWidth` with width 0, which is
`RenderWelcomeWithViewport` with height 0. The struct types are plain data:
callers and tests build them with keyed and unkeyed literals, so field
names, types and order stay as listed. `BackupMaxVisible` is used in integer
arithmetic by `internal/tui/model.go`.

### 2.2 Text conventions used in section 3

- A screen is described as rows joined with a line feed (`\n`). Unless a
  section says otherwise the screen does **not** end with a line feed. An
  empty row is written `(blank)`.
- `Style(text)` means `styles.<Style>.Render(text)`. Text outside any
  `Style(...)` is written unstyled. Nesting is literal: the inner call's
  result is part of the outer call's argument.
- Three effects of `Render` are observable and must be kept: (1) a tab
  becomes four spaces; (2) `\r\n` becomes `\n`; (3) when the text holds more
  than one line, every line is padded on the right with spaces to the
  display width of the widest line. Effect 3 is visible in this unit: the
  wrapped key hints of the welcome fallbacks, a multi-line banner, and the
  defect of 3.7.
- `Cursor` is `styles.Cursor`, the two characters `▸ ` (U+25B8, space).
- The bullet in key-hint rows is `•` (U+2022) with a space on each side.
  Other non-ASCII characters: `✓` U+2713, `✗` U+2717, `−` U+2212 (minus
  sign), `↶` U+21B6, `·` U+00B7, `█` U+2588, `░` U+2591, `★` U+2605, `←`
  U+2190, `→` U+2192, `↑` U+2191, `↓` U+2193, `—` U+2014.
- `OPTIONS(list, cursor)` is `renderOptions` (3.1). It ends every row,
  including the last, with a line feed, so the row after an `OPTIONS` block
  starts on a new line without an extra separator.
- `LISTKEYS` = `Help("j/k: navigate • enter: select • esc: back")`.

### 2.3 Seam with unit S2, `internal/tui` and tests

Identifiers **this unit defines** that S2 or a test file uses. They must
exist with these signatures:

| Identifier | Signature | Used by | Contract |
|---|---|---|---|
| `renderOptions` | `func(options []string, cursor int) string` | S2 (`update_prompt.go`, `uninstall.go`, `review.go`, `review_mode.go`, `review_store_reset.go`); contract tests | 3.1 |
| `renderCheckbox` | `func(label string, checked bool, focused bool) string` | S2 (`uninstall.go`); contract tests | 3.1 |
| `wrapPlainLine` | `func(line string, width int) []string` | S2 (`upgrade.go`, manual hints); contract tests | 3.4 |
| `wrapWelcomeBanner` | `func(text string, width int) string` | `welcome_internal_test.go`; contract tests | 3.4 |
| `claudePhases` | `[]string` package variable | `claude_model_picker_test.go`; contract tests | The twelve role keys of 3.9 in display order. Tests range over it, index it and take its length. |
| `claudePhaseLabels` | `map[string]string` package variable | `claude_model_picker_test.go`; contract tests | Role key to display label (3.9), exactly twelve entries. |

The current files also define these unexported identifiers, all private to
the unit and free to disappear or change: `welcomeHelpText`,
`renderWelcomeText`, `renderWelcomeOptions`, `renderWelcomeMinimum`,
`renderWelcomeMinimumLabel`, `wrapWelcomeLine`, `welcomeContentWidth`,
`welcomeFrameStyle`, `hardWrapWord`, `componentDescriptions`, `countResults`,
`renderBar`, `maxErrorLines`, `renderCompleteSuccess`, `renderCompleteFailed`,
`renderManualActions`, `renderMissingDeps`, `renderAvailableUpdates`,
`claudeAliasOrder`, `copyPhaseAssignments`, `handlePhaseNav`,
`handleModelSelectNav`, `handleEffortSelectNav`, `renderPhaseList`,
`renderModelSelect`, `renderEffortSelect`, `effortSummary`, `effortLabel`,
`effortTag`, `aliasTag`.

Names S2 defines today and this unit must not declare: `spinnerFrames`,
`renderUpgradeReady`, `renderUpgradeResult`, `writeManualHint`,
`writeWrappedManualHintLine`, `renderUpgradeSyncConfirm`,
`renderUpgradeSyncResult`, `maxFilesToShow`, `renderChangedFiles`,
`renderSyncConfirm`, `renderSyncResult`, `uninstallEngramScopeOptions`,
`writeManualActions`, `hasEngramArtifacts`, `uninstallAgentLabels`,
`uninstallAgentLabel`, `uninstallComponentLabels`, `uninstallComponentLabel`,
`hasSelectedComponent`, `joinIDs`, `reviewStoreResetPresent`, and S2's
exported names.

Identifiers **this unit uses from S2**:

| Identifier | Signature | Contract |
|---|---|---|
| `SpinnerChar` | `func(frame int) string` | The spinner glyph for a frame number, cycling through ten glyphs starting with `⠋` (S2 spec, 3.1). Used by `RenderOperationRunning`. |

### Names declared by test files (do not reuse in non-test code)

Existing test files of this package: `stripANSI` (`upgrade_test.go`) and, in
the external test package `screens_test`, `containsOption` (`welcome_test.go`).
The contract tests declare `s1EscapeSequence`, `s1Text`, `s1Screen`,
`s1Expect`, `s1Boxed`, `s1ForceColor`, `s1WelcomeKeys`, `s1ListKeys`,
`s1MenuRows`, `s1Roles`, `s1RoleRow`, `s1DefaultRoleRows`, `s1PickerScreen`,
`s1Manifest`, `s1ManifestLabel`, `s1BackupKeys` and, for S2,
`s2EscapeSequence`, `s2Text`, `s2Screen`, `s2Expect`, `s2Boxed`, `s2Tool`,
`s2ReturnKeys`, `s2ListKeys`, `s2Manifest`, `s2ResetReport`. Every other
test-file declaration is a function named `Test...`.

## 3. Behavior

### 3.1 Row helpers (`common.go`)

`renderOptions(options, cursor)`: for each option in order, one row followed
by a line feed: `Selected(Cursor + option)` when its index equals `cursor`,
else `Unselected("  " + option)`. An empty list gives the empty string. A
cursor outside the list (negative included) marks nothing.

`renderCheckbox(label, checked, focused)`: the marker is `[x]` rendered with
`Success` when checked, else `[ ]` rendered with `Unselected`. The row is
`Selected(Cursor + MARKER + " " + label)` when focused, else
`Unselected("  " + MARKER + " " + label)`, followed by a line feed. The
styled marker is inside the outer style call.

### 3.2 `RenderOperationRunning(title, detail, spinnerFrame)`

```text
Title(title)
(blank)
Warning(SpinnerChar(spinnerFrame) + "  " + detail)
(blank)
Help("Please wait...")
```

Two spaces follow the spinner glyph.

### 3.3 Welcome screen

`WelcomeOptions(updateResults, updateCheckDone)` returns ten labels:

1. `Start installation`
2. the upgrade label
3. `Sync configs`
4. `Upgrade + Sync`
5. `Configure models`
6. `Manage backups`
7. `Reset review store`
8. `Receipt-Driven Development`
9. `Managed uninstall`
10. `Quit`

The upgrade label is `Upgrade tools` while `updateCheckDone` is false;
`Upgrade tools ★` when the check is done and
`update.HasUpdates(updateResults)` is true; `Upgrade tools (up to date)`
when the check is done and it is false (no results included).

`HELP` below is the text `j/k: navigate • enter: select • q: quit`
(39 columns).

`RenderWelcomeWithViewport(cursor, version, updateBanner, updateResults,
updateCheckDone, width, height)` returns one of three views. A width or
height of zero or less means "unknown" and never limits anything. A view
*fits* when its display width (`lipgloss.Width`) is at most `width` (if
known) and its row count (`lipgloss.Height`) is at most `height` (if known).

Selection:

1. When `width` is 1 or 2, the minimum view is returned at once.
2. Otherwise the full view is built; it is returned when it fits.
3. Otherwise the compact view is built; it is returned when it fits.
4. Otherwise the minimum view is returned.

**Full view.** Content, then framed:

```text
Subtext(styles.Tagline(version))
Warning(BANNER)                         only when updateBanner is not empty
Heading("Menu")
OPTIONS(WelcomeOptions(...), cursor)
Help(HELP)
```

`BANNER` is `wrapWelcomeBanner(updateBanner, width - 6)` when `width > 6`
and the unchanged banner otherwise (six is the frame's two border columns
plus four padding columns). A banner of several lines is one style call, so
its lines are padded to equal width.

The frame is `styles.FrameStyle.Render(content)` when the width is unknown
(the box is as wide as its widest row plus six), and
`styles.FrameStyle.Width(width - 2).Render(content)` when it is known: the
box is then exactly `width` columns wide, the text area is `width - 6`
columns, and rows wider than the text area are word-wrapped by the style
library (a wrapped option row continues at the left edge of the text area,
without its two-space indent). Without a banner and without wrapping the
full view is 17 rows high and, at unknown width, 45 columns wide.

**Compact view.** No version, no banner, no frame:

- Width unknown: `Heading("Menu")`, then `OPTIONS(options, cursor)`, then
  `Help(HELP)`: twelve rows.
- Width known: `Heading(W("Menu"))`, then for every option the text
  `prefix + label` (`prefix` is `Cursor` for the focused option and two
  spaces otherwise) is wrapped with `wrapPlainLine(text, width)` and **each
  resulting line** is its own row, `Selected(line)` for the focused option
  and `Unselected(line)` otherwise; then `Help(W(HELP))`. `W(text)` is the
  lines of `wrapPlainLine(text, width)` joined with line feeds, passed to
  the style in one call (so a wrapped help text is padded to its widest
  line). An option that wraps loses its indent, because wrapping drops
  leading spaces; a focused option keeps `▸` as its first word.

**Minimum view.** Two parts, a primary action and key hints.

- Primary label: `Start installation`; when the width is known and the
  label is wider than it, `Go`; when that is still wider (width 1), `>`.
- Primary rows: the label wrapped with `wrapPlainLine(label, width)` when
  the width is known, else the label as one row.
- Hint rows: `HELP` wrapped the same way.
- When the height is known and primary rows plus hint rows exceed it, the
  hints are replaced by `j/k, enter, q`, or by `q` when the width is known
  and that text is wider than it, wrapped the same way.
- When the height is known, the combined row list (primary rows first) is
  cut to `height` rows.
- Output: the remaining primary rows joined with line feeds in one style
  call, `Selected` when `cursor == 0` and `Unselected` otherwise; then, when
  any hint row remains, a line feed and the remaining hint rows joined with
  line feeds in one `Help` call.

The label is always `Start installation` whatever the cursor; only its style
follows the cursor.

Examples (version `1.2.3`, cursor 0, plain text):

| width, height | Result |
|---|---|
| 0, 0 | full view, natural width 45, 17 rows |
| 45, 17 | the same full view |
| 45, 16 | compact view, 12 rows, unwrapped |
| 0, 11 | `Start installation` / `j/k: navigate • enter: select • q: quit` |
| 0, 1 | `Start installation` |
| 20, 15 | compact view, 15 rows: `Receipt-Driven Development` on two rows without indent; hints `j/k: navigate •`, `enter: select • q:`, `quit`, each padded to 18 columns |
| 20, 4 | `Start installation` and the three hint rows above |
| 20, 3 | `Start installation` / `j/k, enter, q` |
| 17, 2 | `Go` / `j/k, enter, q` |
| 12, 2 | `Go` / `q` |
| 10, 6 | `Go` and five hint rows `j/k:`, `navigate •`, `enter:`, `select •`, `q: quit`, padded to 10 columns |
| 2, 2 | `Go` / `q` |
| 1, 1 | `>` |

### 3.4 Wrapping helpers

`wrapPlainLine(line, width)` returns the rows of one line of text:

- When the display width of `line` (`lipgloss.Width`) is at most `width`,
  the result is the line itself, unchanged, leading and trailing spaces
  included.
- Otherwise the line is split into words at runs of white space (leading,
  trailing and repeated spaces are dropped; a line of only white space
  yields one empty row). Words are placed greedily: a word joins the current
  row, after one space, when the row stays within `width`; otherwise it
  starts a new row.
- A word wider than `width` ends the current row (if any) and is cut into
  pieces of at most `width` display columns, never splitting a grapheme
  cluster; each piece is a row of its own, and the next word starts a new
  row even when the last piece is short. A single cluster wider than `width`
  gets a row to itself.

`wrapWelcomeBanner(text, width)`: with `width <= 0` the text is returned
unchanged. Otherwise the text is split at line feeds, each line goes through
`wrapPlainLine(line, width)`, and all rows are joined with line feeds. Empty
lines stay empty rows.

Examples: `("one two three", 12)` → `one two` / `three`;
`("one two three", 3)` → `one` / `two` / `thr` / `ee`;
`("abcdefghij tail", 4)` → `abcd` / `efgh` / `ij` / `tail`;
`("ab 你好世界 cd", 4)` → `ab` / `你好` / `世界` / `cd`;
`("  kept as is ", 13)` → unchanged.

### 3.5 `RenderDetection(result, cursor)`

```text
Title("System Detection")
(blank)
"  " + Heading("OS") + "  " + Unselected(System.OS + " (" + System.Arch + ")")
"  " + Heading("Shell") + "  " + Unselected(SHELL)
"  " + Heading("Supported") + "  " + (Success("Yes") when System.Supported, else Error("No"))
(blank)
[only when result.Tools is not empty:]
  Heading("Tools")
  "  " + Unselected(key) + ": " + (Success("found") when Installed, else Error("not found"))      one per map key, keys in ascending byte order
  (blank)
[only when result.Dependencies.Dependencies is not empty:]
  Heading("Dependencies")
  "  " + Unselected(dep.Name) + ": " + INDICATOR + SUFFIX                                            one per dependency, in order
  [only when Dependencies.MissingRequired is not empty:]
    (blank)
    Warning("Missing required: " + names joined with ", ")
  (blank)
[only when result.Configs is not empty:]
  Heading("Detected Configs")
  "  " + Unselected(config.Agent) + ": " + (Success("present") when Exists, else Error("missing"))  one per config, in order
  (blank)
OPTIONS(DetectionOptions(), cursor)
(blank)
LISTKEYS
```

`SHELL` is the last path element of `System.Shell` as `path/filepath.Base`
returns it (`/bin/zsh` → `zsh`; an empty shell → `.`). The tool row uses the
map key, not `ToolStatus.Name`. `INDICATOR`: for an installed dependency
`Success(Version)`, or `Success("found")` when the version is empty; for a
missing one `Error("NOT FOUND (required)")` when `Required`, else
`Error("not found")`. `SUFFIX` is `Subtext(" (optional)")` when the
dependency is not required, else nothing. `MissingOptional`, `AllPresent`,
`Path`, `IsDirectory`, `MinVersion` and `InstallHint` are not read.

### 3.6 `RenderDependencyTree(plan, selection, cursor)`

`selection` is accepted and never read.

With an empty `plan.OrderedComponents`:

```text
Title("Install Plan")
(blank)
Warning("No components selected yet.")
(blank)
(blank)
OPTIONS(DependencyTreeOptions(), cursor)
(blank)
LISTKEYS
```

Otherwise:

```text
Title("Install Plan")
(blank)
Heading("Components to install")
for each component i (1-based) of plan.OrderedComponents:
  "  " + Subtext("<i>.") + " " + Unselected(component ID) + " " + NOTE
  Subtext("     " + description)            only when catalog.MVPComponents() has a component with this ID
(blank)
OPTIONS(DependencyTreeOptions(), cursor)
(blank)
LISTKEYS
```

`NOTE` is `Warning("auto-dependency")` when the ID is in
`plan.AddedDependencies`, else `Success("included")`. The description row
has five spaces of indent inside the style call.

### 3.7 `RenderInstalling(progress, spinner)`

This screen **ends with a line feed**.

```text
Title("Installing")
(blank)
BAR + " " + Percent("<Percent>%")
Subtext("Current: " + CurrentStep)          only when CurrentStep is not empty
(blank)
"  " + ICON + " " + Unselected(LABEL)       one per item, in order
[only when Logs is not empty:]
  (blank)
  Heading("Logs")
  Subtext("  " + line)                      for each of the last five log entries, one row per line of the entry (split at line feeds)
[only when Done:]
  (blank)
  SUMMARY
  Help("Press Enter to continue.")
```

`BAR` is 30 cells: `ProgressFilled(f × "█") + ProgressEmpty((30 - f) × "░")`
where `f` is `Percent` limited to the range 0 to 100, times 30, divided by
100 with the remainder dropped (3 → 0, 4 → 1, 50 → 15, 99 → 29). The number
printed after the bar is the unlimited `Percent` (`250%`, `-20%`).

Items, by `Status`:

| Status | `ICON` | `LABEL` |
|---|---|---|
| `succeeded` | `Success("✓")` | `Label` |
| `skipped` | `Subtext("−")` | `Label + " (skipped)"` |
| `rolled-back` | `Subtext("↶")` | `Label + " (rolled back)"` |
| `failed` | `Error("✗")` | `Label` |
| `running` | `Warning(spinner)` | `Label` |
| any other | `Subtext("·")` | `Label` |

The caller's items are not modified. `SUMMARY`, first match, with `s`, `f`
and `k` the numbers of items with status `succeeded`, `failed` and
`skipped`:

1. `Failed`: `Warning("Completed with errors: <s> succeeded, <f> failed")`.
2. `k > 0`: `Subtext("Completed: <s> succeeded, <k> skipped\n")` with **no**
   separate row break after it. The line feed is inside the style call, so
   the style pads the empty second line to the width of the first; the
   result is the summary row followed by a row that starts with as many
   spaces as the summary is wide and continues with `Press Enter to
   continue.` (section 6).
3. otherwise: `Success("All <s> steps completed successfully.")`.

`Failed` without `Done` shows nothing extra.

### 3.8 `RenderComplete(data)`

Failure view when `data.FailedSteps` is not empty, else success view. Three
optional blocks are shared; each ends with its own blank row:

- `MISSING` (when `MissingDeps` is not empty):
  `Warning("Missing <n> dependency(ies):")`, then per dependency
  `"  " + Warning(Name) + "  " + Subtext(InstallHint)`, then `(blank)`.
- `UPDATES` (when `AvailableUpdates` is not empty):
  `Heading("Available Updates")`, then per update
  `Warning("  " + Name + " " + InstalledVersion + " -> " + LatestVersion)`
  followed, when `UpdateHint` is not empty, by `"  " + Subtext(UpdateHint)`
  on the same row; then `(blank)`. The arrow is the two ASCII characters
  `->`.
- `ACTIONS` (when `ManualActions` is not empty):
  `Warning("Manual actions required")`, then per action
  `"  " + Warning(action)`, then `(blank)`.

Success view:

```text
Success("Done! Your AI agents are ready.")
(blank)
"  " + Heading("Configured agents") + "  " + Success("<ConfiguredAgents>")
"  " + Heading("Installed components") + "  " + Success("<InstalledComponents>")
(blank)
MISSING
UPDATES
ACTIONS
Heading("Next steps")
Unselected("  1. Set your API keys")
Unselected("  2. Run your selected agent")
Unselected("  3. Describe a change; ODD keeps small work small")
(blank)
Help("Press Enter to exit.")
```

Failure view:

```text
Error("Installation completed with errors.")
(blank)
Heading("Failed steps")
for each failed step:
  "  " + Error("✗ " + ID)
  "    " + Subtext(line)                 one per line of Error (split at line feeds); at most 15 lines, then a row "    " + Subtext("... (truncated)") when there were more
(blank)
[only when RollbackPerformed:]
  Warning(ROLLBACK)
  (blank)
ACTIONS
MISSING
UPDATES
Heading("What to do")
Unselected("  1. Check the error messages above")
Unselected("  2. Fix the underlying issue (missing deps, permissions, etc.)")
Unselected("  3. Run lsh again to retry")
(blank)
Help("Press Enter to exit.")
```

`ROLLBACK` is `Rollback completed — previous configuration restored.` when
`RollbackComplete`, else `Rollback partially completed — manual recovery may
be required.`. An empty error text still produces one row of four spaces.
Exactly fifteen lines are shown in full without the truncation row. The
block order differs between the two views (missing, updates, actions on
success; actions, missing, updates on failure). The failure view shows
neither count; the success view ignores the rollback fields.

### 3.9 Claude model picker

Role table, in display order (`claudePhases` holds the keys,
`claudePhaseLabels` the labels):

| # | Key | Label |
|---|---|---|
| 0 | `lsh-explore` | `ODD Explorer` |
| 1 | `lsh-work` | `ODD Worker` |
| 2 | `lsh-verify` | `ODD Verify` |
| 3 | `lsh-judge-a` | `JD Judge A` |
| 4 | `lsh-judge-b` | `JD Judge B` |
| 5 | `lsh-fix` | `JD Fix Agent` |
| 6 | `risk` | `review Risk` |
| 7 | `readability` | `review Readability` |
| 8 | `reliability` | `review Reliability` |
| 9 | `resilience` | `review Resilience` |
| 10 | `refuter` | `review Refuter` |
| 11 | `validator` | `review Validator` |

Model order on the model list: `fable`, `opus`, `sonnet`, `haiku`
(`model.ClaudeModelFable`, `Opus`, `Sonnet`, `Haiku`). Effort lists come
from `model.ClaudeEffortsForModel` (today `default`, `low`, `medium`,
`high`, `xhigh`, `max` for every known model, and the default alone for an
unknown one). The default effort is the empty string and is displayed as the
word `default`.

**State.** `NewClaudeModelPickerStateFromPhaseAssignments(saved)` returns a
state in mode `ClaudeModePhaseList` with an empty `SelectedPhase` and a new
`Assignments` map: `model.ClaudeDefaultAssignments()` overlaid with the
saved entries. A saved entry whose key is one of the default table's keys
replaces the default only when `value.Valid()`; a saved entry under any
other key is copied as it is, valid or not. The input map is not modified.
`NewClaudeModelPickerStateFromAssignments(legacy)` is the same applied to
`model.ClaudePhaseAssignmentsFromLegacy(legacy)`.

`ClaudeModelPickerOptionCount(state)`: 5 in model mode (four models and
Back); in effort mode the number of efforts of the selected role's assigned
model plus one; 14 in every other mode (twelve roles, Confirm, Back).

**`HandleClaudeModelPickerNav(key, state, cursor)`** changes `*state` and
returns `(handled, assignments)`. `assignments` is non-nil only for Confirm.

| Mode | Key | Cursor | Effect | Returns |
|---|---|---|---|---|
| role list (and any unknown mode) | `enter` | 0 to 11 | `SelectedPhase` = that role's key, mode = model list | `true, nil` |
| | `enter` | 12 (Confirm) | none | `true`, a new map holding a copy of `state.Assignments` |
| | `enter` | 13 or more (Back) | none | `false, nil` |
| | any other key, `esc` included | any | none | `false, nil` |
| model list | `esc` | any | mode = role list | `true, nil` |
| | `enter` | 4 or more (Back) | mode = role list | `true, nil` |
| | `enter` | 0 to 3 | the selected role's model becomes that model; its effort is kept when `model.ClaudeEffortAllowedForModel` allows it for the new model and becomes the default effort otherwise; mode = effort list when the model has more than one effort, else role list | `true, nil` |
| | any other key | any | none | `false, nil` |
| effort list | `esc` | any | mode = model list | `true, nil` |
| | `enter` | at or past the number of efforts (Back) | mode = model list | `true, nil` |
| | `enter` | an effort index | the selected role's effort becomes that effort; mode = role list | `true, nil` |
| | any other key | any | none | `false, nil` |

The key strings are compared exactly (`"enter"`, `"esc"`). Changes are
written into the map `state.Assignments` refers to, so a copy of the state
struct sees them. `false, nil` on the role list tells the caller to do its
own navigation or leave the screen.

**`RenderClaudeModelPicker(state, cursor, height...)`** renders by mode.
Only the first `height` value is read, and only the role list uses it.

Role list (also for an unknown mode):

```text
Title("Claude Model Assignments")
(blank)
Subtext("Select a role to choose its model, then choose a supported effort level.")
(blank)
<visible rows>
(blank)
Help("j/k: navigate • enter: edit role / confirm • esc: back")
```

There are 14 rows: rows 0 to 11 are the roles, row 12 is `Confirm`, row 13
is `← Back`. A role row is `Selected(Cursor + TEXT)` when its index equals
`cursor`, else `Unselected("  " + TEXT)`, where `TEXT` is the label padded
with spaces on the right to 20 columns, a space, the model tag, a space, the
effort tag (for example `ODD Explorer         [haiku] [medium]`). Rows 12
and 13 are `OPTIONS` rows (`Selected(Cursor + label)` or
`Unselected("  " + label)`).

The assignment shown for a role: the state's entry for its key; when that
entry's model is not a valid alias (a missing entry included), the built-in
default for the role is shown instead, model and effort; then, when the
effort is not allowed for the model, the default effort is shown. The state
is not changed.

Tags: model `fable` → `Title("[fable]")`, `opus` → `Warning("[opus]")`,
`haiku` → `Subtext("[haiku]")`, anything else → `Success("[sonnet]")`.
Effort: the default → `Subtext("[default]")`, any other →
`Warning("[" + effort + "]")`.

Window: all 14 rows are visible when the height is 0 or less, or 20 or
more. Otherwise `v = max(1, height - 6)` rows are visible, starting at
`cursor - v + 1` limited to the range 0 to `14 - v`. So the cursor row is
the last visible row once the list has scrolled, a height of 19 shows 13
rows, and a height of 7 or less shows one row. There is no "more" marker.

Model list:

```text
Title("Select Claude model")
Subtext(LABEL + " — current " + MODEL)
(blank)
Selected(Cursor + ROW) or Unselected("  " + ROW)      one per model, in the order above
(blank)
OPTIONS(["← Back"], cursor - 4)
(blank)
Help("j/k: navigate • enter: select model • esc: back")
```

`LABEL` is the label of `state.SelectedPhase` and `MODEL` the model the
state holds for it, as stored (both empty for an unknown role). `ROW` is the
alias padded to 8 columns, a space, and the model's effort names joined
with `", "` (`fable    default, low, medium, high, xhigh, max`). There is
**no** blank row between the title and the subtitle.

Effort list:

```text
Title("Select Claude effort")
Subtext(LABEL + " — model " + MODEL)
(blank)
Selected(Cursor + NAME) or Unselected("  " + NAME)    one per effort of the role's model
(blank)
OPTIONS(["← Back"], cursor - number of efforts)
(blank)
Help("j/k: navigate • enter: select effort • esc: back to model")
```

### 3.10 Backup screens

`LABEL(m)` is `m.DisplayLabel()` (from `internal/backup`; for example
`install — 2026-03-22 15:04 (5 files)`, local time). `RESULTKEYS` is
`Help("enter: back to backups • esc: back")`.

**`RenderBackups(backups, cursor, scrollOffset, pinErr)`**

Empty list: `Title("Backup Management")`, `(blank)`,
`Warning("No backups found yet.")`, `(blank)`, `OPTIONS(["Back"], 0)`. This
screen ends with the line feed of the option row, has no key hints, always
marks `Back`, and ignores `cursor`, `scrollOffset` and `pinErr`.

Otherwise:

```text
Title("Backup Management")
(blank)
Subtext("  ↑ more")                         only when scrollOffset > 0
Selected(Cursor + ROW) or Unselected("  " + ROW)     for backups scrollOffset up to, not including, min(scrollOffset + 10, number of backups)
Subtext("  ↓ more")                         only when backups remain after the window
(blank)
OPTIONS(["Back"], cursor - number of backups)
(blank)
Help("j/k: navigate • enter: restore • r: rename • d: delete • p: pin/unpin • esc: back")
Error("pin error: " + pinErr.Error())       only when pinErr is not nil
```

`ROW` is `ID + "  (" + DETAIL + ")"`, where `DETAIL` is `LABEL(m)`, then
`"  [v" + CreatedByVersion + "]"` when that field is not empty, then
`"  — " + Description` when that field is not empty. A row is marked when
its index in the whole list equals `cursor`; the window does not follow the
cursor (the model owns scrolling). A scroll offset at or past the end shows
no rows; a negative one panics (section 6).

**`RenderRestoreConfirm(manifest, cursor)`**

```text
Title("Restore Backup")
(blank)
Heading("Backup: ") + Selected(manifest.ID)
Subtext(LABEL(manifest))
(blank)
Warning("This will overwrite your current configuration.")
(blank)
OPTIONS(["Restore", "Cancel"], cursor)
(blank)
LISTKEYS
```

**`RenderRestoreResult(manifest, err)`**

| | Rows |
|---|---|
| `err == nil` | `Title("Restore Result")`, `(blank)`, `Success("✓ Restore complete")`, `(blank)`, `Subtext("Restored: ") + Selected(ID)`, `Subtext(LABEL)`, `(blank)`, `Unselected("Your configuration has been restored from this backup.")`, `(blank)`, `RESULTKEYS` |
| `err != nil` | `Title("Restore Result")`, `(blank)`, `Error("✗ Restore failed")`, `(blank)`, `Subtext("Backup: ") + Selected(ID)`, `(blank)`, `Heading("Error:")`, `Error("  " + err.Error())`, `(blank)`, `Subtext("Your files were not modified.")`, `(blank)`, `RESULTKEYS` |

**`RenderDeleteConfirm(manifest, cursor)`**

```text
Title("Delete Backup")
(blank)
Heading("Backup: ") + Selected(manifest.ID)
Subtext(LABEL(manifest))
(blank)
Warning("Are you sure you want to permanently delete this backup?")
Warning("This action cannot be undone.")
(blank)
OPTIONS(["Delete", "Cancel"], cursor)
(blank)
LISTKEYS
```

**`RenderDeleteResult(manifest, err)`**: the restore result with these
texts: title `Delete Result`; success `✓ Backup deleted`, `Deleted: `,
`The backup has been permanently removed.`; failure `✗ Delete failed`,
`Backup: `, `Error:`, `The backup directory may still exist.`. Styles and
row layout are identical.

**`RenderRenameBackup(manifest, inputText, cursorPos)`**

```text
Title("Rename Backup")
(blank)
Heading("Backup: ") + Selected(manifest.ID)
Subtext(LABEL(manifest))
(blank)
[only when manifest.Description is not empty:]
  Subtext("Current description: ") + Unselected(manifest.Description)
  (blank)
Heading("New description:")
Unselected("  > ") + INPUT
(blank)
Help("enter: save • esc: cancel • ←/→: move cursor • backspace: delete")
```

`INPUT` is `inputText` written unstyled with `Selected("|")` inserted before
the rune at index `cursorPos` (counted in runes, not bytes), or appended
when `cursorPos` equals the number of runes. A `cursorPos` below zero or
above the number of runes draws no marker.

## 4. Data formats

None. The unit reads no file and writes none.

## 5. Tests and file placement

Characterization tests: `internal/tui/screens/screens_s1_contract_test.go`
(package `screens`, 33 test functions, all named `TestS1Contract...`). They
compare complete screens against expected strings after removing terminal
escape sequences with a regular expression, which is how the existing
`upgrade_test.go` reads output; under `go test` the styles emit no escape
sequences anyway, because standard output is not a terminal.
`TestS1ContractStyleAttribution` switches the colour profile to true colour
for its duration (the way `internal/tui/model_test.go` does) and compares
raw output against the same text composed from `internal/tui/styles`, which
pins which style wraps which piece without depending on the palette. Backup
expectations build their timestamps in the local time zone, so they do not
depend on the machine's zone.

Existing tests that exercise this unit and stay untouched: `welcome_test.go`
(package `screens_test`), `welcome_internal_test.go`, `backups_test.go`,
`claude_model_picker_test.go`, `complete_test.go`, `dependency_tree_test.go`,
`installing_skip_test.go`, `retired_workflow_text_test.go` (the complete
screen must not contain `sdd` or `openspec` in any letter case), and the
tests of `internal/tui` and `internal/app`.

### Not pinned by a test

- The full welcome view at widths between 3 and 29, where the frame's own
  word wrap cuts option labels inside words. One wrapped case (width 30) is
  pinned; the rest follows from `FrameStyle.Width(width - 2).Render`.
- `RenderBackups` with a negative scroll offset and the role-list handler
  with a negative cursor (both panic today).
- `wrapPlainLine` with a width of zero or less (no caller passes one).
- Tabs inside caller-supplied text.
- Colours themselves (the palette belongs to `internal/tui/styles`).

## 6. Defects and oddities (pinned as-is)

1. Install progress, summary with skipped steps: the line feed sits inside
   the style call, so the next row begins with padding as wide as the
   summary and the key hint follows on that same row
   (`TestS1ContractInstallingSkippedSummaryRunsIntoKeyHint`).
2. `RenderInstalling` ends with a line feed; the other screens do not,
   except the empty backup list, which ends with its option row's line feed
   and shows no key hints and no pin error.
3. Empty install plan: three line feeds follow the warning, so two blank
   rows precede the options, against one on the non-empty plan.
4. Detection: an empty shell is shown as `.`; the missing-required row is
   shown only when the dependency list itself is not empty; tool rows use
   the map key and ignore `ToolStatus.Name`.
5. `RenderDependencyTree` ignores its `selection` argument.
6. Welcome compact view: a wrapped option loses its two-space indent, and
   wrapped key hints carry trailing padding. The minimum view always names
   `Start installation`, whatever the cursor.
7. Welcome full view at a known width smaller than the menu: the frame wraps
   rows itself instead of falling back, as long as the result fits the
   height.
8. Complete screen: the optional blocks come in a different order on the
   success and the failure view, and a missing dependency without a hint
   leaves two trailing spaces on its row.
9. Model picker: on the role list `esc` and the Back row are reported as not
   handled; on the two sub-lists they are handled. The model list has no
   blank row under its title while the role list has one. A role row shows
   the built-in default for an invalid stored model without repairing the
   state, so Confirm returns the stored value, not the displayed one.
10. Model picker state copies share one assignment map.
11. `RenderBackups` does not keep the cursor inside the visible window and
    panics on a negative scroll offset; the role-list handler panics on a
    negative cursor with `enter`.
12. Rename screen: a cursor position outside the text draws no marker.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/upgrade_test.go` | deleted; rewritten as `internal/app/upgrade_command_report_test.go` (`tests-k26.md`) |
| `internal/tui/model_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/screens/backups_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/claude_model_picker_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/complete_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/dependency_tree_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/installing_skip_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/retired_workflow_text_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/tui/screens/retired_workflow_screens_test.go`, `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/upgrade_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/welcome_internal_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/welcome_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
