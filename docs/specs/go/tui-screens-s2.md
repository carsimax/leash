# Package `internal/tui/screens`, unit S2 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens`

Unit S2 is eight files of package `screens`: `upgrade.go`, `upgrade_sync.go`,
`sync_screen.go`, `update_prompt.go`, `uninstall.go`, `review.go`,
`review_mode.go`, `review_store_reset.go`. The other eight files of the
package are unit S1 (`docs/specs/go/tui-screens-s1.md`). Both units compile
into one package, so the seam in section 2.3 lists by name what each side
must provide to the other.

## 1. Purpose

Pure functions that turn TUI state into the text of one screen: the tool
upgrade screen, the combined upgrade-and-sync screen, the sync screen, the
start-up update prompt, the five uninstall screens, the install review
screen, the receipt-driven-development switch screen and the two review
store reset screens. They also return the option lists the TUI model uses to
count cursor positions. No I/O, no package state that changes, no goroutines.
Every function returns a `string` (or a small value) and never writes to a
terminal.

Dependencies:

| Package | Used for |
|---|---|
| `internal/tui/styles` | `TitleStyle`, `HeadingStyle`, `HelpStyle`, `SubtextStyle`, `SelectedStyle`, `UnselectedStyle`, `SuccessStyle`, `ErrorStyle`, `WarningStyle`, `FrameStyle` (see `docs/specs/go/tui-styles.md`) |
| `internal/update` | `UpdateResult`, `ToolInfo.Name`, statuses `UpdateAvailable`, `UpToDate`, `NotInstalled`, `DevBuild` |
| `internal/update/upgrade` | `UpgradeReport` (`Results`, `BackupWarning`), `ToolUpgradeResult` (`ToolName`, `OldVersion`, `NewVersion`, `Status`, `Err`, `ManualHint`), `UpgradeSucceeded`, `UpgradeFailed`, `UpgradeSkipped` |
| `internal/catalog` | `AllAgents`, `MVPComponents`, types `Agent`, `Component` |
| `internal/components/uninstall` | `Result` (`Manifest`, `ChangedFiles`, `RemovedFiles`, `RemovedDirectories`, `ManualActions`, `AgentsRemovedFromState`) |
| `internal/backup` | `Manifest.ID`, `Manifest.DisplayLabel()` (through `uninstall.Result.Manifest`) |
| `internal/model` | `UninstallMode` and its four values, `EngramUninstallScope` and its two values, `AgentID`, `ComponentID`, `ComponentEngram`, `ComponentSkills` |
| `internal/planner` | `ReviewPayload` (`Agents`, `UnsupportedAgents`, `Persona`, `Preset`, `Components`, `AddedDependencies`, `Skills`), `ComponentAction.ID` |
| `internal/reviewtransaction` | `RDDModeStatus` (`Schema`, `Global`), `RDDModeOn`, `StoreResetReport`, `StoreResetEntry`, `StoreResetLineage`, `StoreResetUnrestoredAdminDir` |

### Importers and the identifiers they use

| Importer | Identifiers of this unit |
|---|---|
| `internal/tui/model.go` | `SpinnerChar`, `RenderUpgradeWithWidth`, `RenderUpgradeSyncWithWidth`, `RenderSync`, `RenderUpdatePrompt`, `UpdatePromptOptions`, `RenderUninstallMode`, `RenderUninstall`, `RenderUninstallComponents`, `RenderUninstallEngramScope`, `RenderUninstallConfirm`, `RenderUninstallResult`, `UninstallModeOptions`, `UninstallAgentOptions`, `UninstallComponentOptions`, `RenderReview`, `ReviewOptions`, `RenderReviewMode`, `ReviewModeOptions`, `RenderReviewStoreResetConfirm`, `RenderReviewStoreResetResult`, `ReviewStoreResetConfirmOptions`, `ReviewStoreResetConfirmOptionCount`, `ReviewStoreResetConfirmDefaultCursor` |
| tests in `internal/tui` | `UninstallAgentOptions`, `UninstallComponentOptions`, `UninstallModeOptions`, `RenderReviewStoreResetConfirm`, `RenderReviewStoreResetResult`, `ReviewStoreResetConfirmOptions` |
| tests in this package | `RenderUpgrade`, `RenderUpgradeSync` and the rest of the exported API |

`RenderUpgrade` and `RenderUpgradeSync` have no caller outside tests.
`.deadcode-baseline.txt` lists them as `internal/tui/screens/upgrade.go
RenderUpgrade` and `internal/tui/screens/upgrade_sync.go RenderUpgradeSync`:
keep both functions in those files or the dead-code ratchet reports a change.

## 2. API

### 2.1 Exported API

```go
// upgrade.go
func SpinnerChar(frame int) string
func RenderUpgrade(results []update.UpdateResult, report *upgrade.UpgradeReport, upgradeErr error,
	operationRunning bool, updateCheckDone bool, cursor int, spinnerFrame int) string
func RenderUpgradeWithWidth(results []update.UpdateResult, report *upgrade.UpgradeReport, upgradeErr error,
	operationRunning bool, updateCheckDone bool, cursor int, spinnerFrame int, width int) string

// upgrade_sync.go
func RenderUpgradeSync(results []update.UpdateResult, upgradeReport *upgrade.UpgradeReport, syncFiles []string,
	upgradeErr error, syncErr error, operationRunning bool, updateCheckDone bool, cursor int, spinnerFrame int) string
func RenderUpgradeSyncWithWidth(results []update.UpdateResult, upgradeReport *upgrade.UpgradeReport, syncFiles []string,
	upgradeErr error, syncErr error, operationRunning bool, updateCheckDone bool, cursor int, spinnerFrame int, width int) string

// sync_screen.go
func RenderSync(files []string, syncErr error, operationRunning bool, hasSyncRun bool, spinnerFrame int,
	manualActions ...[]string) string

// update_prompt.go
func UpdatePromptOptions() []string
func RenderUpdatePrompt(results []update.UpdateResult, cursor int, spinnerFrame int, updateCheckDone bool) string

// uninstall.go
type UninstallModeOption struct {
	Mode        model.UninstallMode
	Label       string
	Description string
}
type UninstallEngramScopeOption struct {
	Scope       model.EngramUninstallScope
	Label       string
	Description string
}
func UninstallModeOptions() []UninstallModeOption
func UninstallAgentOptions() []catalog.Agent         // catalog.AllAgents()
func UninstallComponentOptions() []catalog.Component // catalog.MVPComponents()
func RenderUninstallMode(cursor int) string
func RenderUninstall(selected []model.AgentID, cursor int) string
func RenderUninstallComponents(selected []model.ComponentID, cursor int) string
func RenderUninstallEngramScope(engramProjectScopeAvailable bool, selectedEngramScope model.EngramUninstallScope, cursor int) string
func RenderUninstallConfirm(mode model.UninstallMode, selected []model.AgentID, components []model.ComponentID,
	engramScope model.EngramUninstallScope, engramProjectScopeAvailable bool, cursor int,
	operationRunning bool, spinnerFrame int) string
func RenderUninstallResult(result componentuninstall.Result, err error, mode model.UninstallMode,
	engramScope model.EngramUninstallScope, engramProjectScopeAvailable bool, syncFiles []string, syncErr error) string

// review.go
func ReviewOptions() []string
func RenderReview(payload planner.ReviewPayload, cursor int, reviewMode string) string

// review_mode.go
func ReviewModeOptions(status reviewtransaction.RDDModeStatus, err error) []string
func RenderReviewMode(status reviewtransaction.RDDModeStatus, err error, cursor int) string

// review_store_reset.go
func ReviewStoreResetConfirmOptions(report reviewtransaction.StoreResetReport, surveyErr error) []string
func ReviewStoreResetConfirmOptionCount(report reviewtransaction.StoreResetReport, surveyErr error) int
func ReviewStoreResetConfirmDefaultCursor(report reviewtransaction.StoreResetReport, surveyErr error) int
func RenderReviewStoreResetConfirm(report reviewtransaction.StoreResetReport, surveyErr error, cursor int) string
func RenderReviewStoreResetResult(report reviewtransaction.StoreResetReport, err error) string
func ReviewStoreResetBytes(bytes int64) string
```

`componentuninstall` is the import name the current file gives
`internal/components/uninstall`.

The `cursor` parameter of `RenderUpgrade`, `RenderUpgradeWithWidth`,
`RenderUpgradeSync` and `RenderUpgradeSyncWithWidth` is accepted and never
read. `RenderUpgrade` is `RenderUpgradeWithWidth` with width 0 and
`RenderUpgradeSync` is `RenderUpgradeSyncWithWidth` with width 0.

Fixed lists (every call returns a fresh slice):

| Function | Value, in order |
|---|---|
| `UpdatePromptOptions()` | `"Update now"`, `"View changes"`, `"Keep current version"` |
| `ReviewOptions()` | `"Install"`, `"Back"` |
| `UninstallModeOptions()` | see below |

| `Mode` | `Label` | `Description` |
|---|---|---|
| `model.UninstallModePartial` | `Partial Uninstall` | `Select specific agents and components to remove` |
| `model.UninstallModeFull` | `Full Uninstall` | `Remove all lsh managed configuration from all agents` |
| `model.UninstallModeFullRemove` | `Full Uninstall & Remove Binary` | `Remove all configuration AND delete the lsh binary itself` |
| `model.UninstallModeCleanInstall` | `Full Uninstall + Clean Install` | `Remove all configuration, then re-sync all managed assets from scratch` |

### 2.2 Text conventions used in section 3

- A screen is described as rows. Rows are joined with a line feed (`\n`);
  unless a section says otherwise the screen does **not** end with a line
  feed. An empty row is written `(blank)`.
- `Style(text)` means `styles.<Style>.Render(text)`. Text outside any
  `Style(...)` is written to the output unstyled. Nesting is literal: in
  `Subtext("a  " + Subtext("b"))` the inner call is evaluated first and its
  result is part of the outer call's argument.
- Three effects of `Render` are observable and must be kept, because the
  text passed in can come from the caller: (1) a tab becomes four spaces;
  (2) `\r\n` becomes `\n`; (3) when the text holds more than one line, every
  line is padded on the right with spaces to the display width of the widest
  line. All calls below pass single-line literals unless stated, so effect 3
  only shows for caller-supplied multi-line text (an error message, a hint, a
  file path).
- `Cursor` is `styles.Cursor`, the two characters `▸ ` (U+25B8, space).
- The bullet in key-hint rows is `•` (U+2022) with one space on each side.
  Other non-ASCII characters used: `✓` U+2713, `✗` U+2717, `⚠` U+26A0,
  `→` U+2192, `↑` U+2191, `—` U+2014, `★` is not used in this unit.
- `OPTIONS(list, cursor)` is S1's `renderOptions(list, cursor)`: one row per
  entry, `Selected(Cursor + entry)` for the entry whose index equals `cursor`
  and `Unselected("  " + entry)` for the others, **each followed by a line
  feed**. A cursor outside the list marks nothing. In the row layouts below an
  `OPTIONS` block therefore supplies its own row breaks, and the row after it
  starts on a new line without an extra separator.
- `CHECKBOX(label, checked, focused)` is S1's `renderCheckbox`: the row
  `[x] label` or `[ ] label` with the prefix `Cursor` when focused and two
  spaces otherwise, followed by a line feed (exact styling in the S1 spec).
- `SPIN(frame)` is `SpinnerChar(frame)`.
- Return-key row `RETURN` = `Help("enter: return • esc: back • q: quit")`.
- List-key row `LISTKEYS` = `Help("j/k: navigate • enter: select • esc: back")`.

### 2.3 Seam with unit S1, `internal/tui` and tests

Identifiers **this unit defines** that the other unit or a test file uses:

| Identifier | Signature | Used by | Contract |
|---|---|---|---|
| `SpinnerChar` | `func(frame int) string` (exported) | S1 `common.go` (`RenderOperationRunning`), `internal/tui/model.go` | 3.1 |
| `maxFilesToShow` | untyped constant `15` | `sync_screen_test.go`, `upgrade_sync_test.go`, `screens_s2_contract_test.go` | The most file rows a changed-file list shows (3.4). Tests use it in integer arithmetic and as a loop bound, so it must stay an untyped integer constant. |

No other unexported identifier of this unit is referenced outside the unit.
The current files also define these unexported helpers, all private to the
unit and free to disappear or change: `spinnerFrames`, `renderUpgradeReady`,
`renderUpgradeResult`, `writeManualHint`, `writeWrappedManualHintLine`,
`renderUpgradeSyncConfirm`, `renderUpgradeSyncResult`, `renderChangedFiles`,
`renderSyncConfirm`, `renderSyncResult`, `uninstallEngramScopeOptions`,
`writeManualActions`, `hasEngramArtifacts`, `uninstallAgentLabels`,
`uninstallAgentLabel`, `uninstallComponentLabels`, `uninstallComponentLabel`,
`hasSelectedComponent`, `joinIDs`, `reviewStoreResetPresent`. Do not reuse a
name S1 defines (list in the S1 spec, section 2.3).

Identifiers **this unit uses from S1**:

| Identifier | Signature | Contract |
|---|---|---|
| `renderOptions` | `func(options []string, cursor int) string` | `OPTIONS` above. Used by the update prompt, all uninstall screens, the review screen, the review mode screen and the reset confirmation. |
| `renderCheckbox` | `func(label string, checked bool, focused bool) string` | `CHECKBOX` above. Used by the uninstall agent, component and scope screens. |
| `wrapPlainLine` | `func(line string, width int) []string` | Word wrap of one line to a display width (S1 spec, 3.4). Used for manual hints (3.2). |

### Names declared by test files (do not reuse in non-test code)

Existing test files of this package: `stripANSI` (`upgrade_test.go`) and, in
the external test package `screens_test`, `containsOption` (`welcome_test.go`).
The contract tests declare `s2EscapeSequence`, `s2Text`, `s2Screen`,
`s2Expect`, `s2Boxed`, `s2Tool`, `s2ReturnKeys`, `s2ListKeys`, `s2Manifest`,
`s2ResetReport` and, for S1, `s1EscapeSequence`, `s1Text`, `s1Screen`,
`s1Expect`, `s1Boxed`, `s1ForceColor`, `s1WelcomeKeys`, `s1ListKeys`,
`s1MenuRows`, `s1Roles`, `s1RoleRow`, `s1DefaultRoleRows`, `s1PickerScreen`,
`s1Manifest`, `s1ManifestLabel`, `s1BackupKeys`. Every other test-file
declaration is a function named `Test...`.

## 3. Behavior

### 3.1 `SpinnerChar(frame)`

Returns one of ten one-character strings, chosen by `frame` modulo 10:

| 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 |
|---|---|---|---|---|---|---|---|---|---|
| `⠋` | `⠙` | `⠹` | `⠸` | `⠼` | `⠴` | `⠦` | `⠧` | `⠇` | `⠏` |

(U+280B, U+2819, U+2839, U+2838, U+283C, U+2834, U+2826, U+2827, U+2807,
U+280F.) A negative frame panics today (section 6).

### 3.2 `RenderUpgradeWithWidth`

The first two rows are always `Title("Upgrade Tools")` and `(blank)`. What
follows is the first matching state:

| # | Condition | Rest of the screen |
|---|---|---|
| 1 | `operationRunning` and `report == nil` | `Warning(SPIN + "  Upgrading tools...")`, `(blank)`, `Help("Please wait...")` |
| 2 | `updateCheckDone` is false | `Warning(SPIN + "  Checking for updates...")`, `(blank)`, `Help("Fetching latest version info...")` |
| 3 | `report != nil` | the report (below) |
| 4 | `upgradeErr != nil` | `Error("✗ Upgrade failed: " + upgradeErr.Error())`, `(blank)`, `RETURN` |
| 5 | otherwise | the tool list (below) |

`SPIN` is followed by two spaces. State 2 hides a report and an error.

**Tool list (state 5).** One row per entry of `results`, in order, by
`Status`:

| Status | Row |
|---|---|
| `update.UpdateAvailable` | `"  " + Warning("↑") + "  " + Tool.Name + "  " + Subtext(InstalledVersion) + " → " + Success(LatestVersion)` |
| `update.UpToDate` | `"  " + Selected(Tool.Name) + "  " + Success("✓ up to date")`, then `"  " + Subtext(InstalledVersion)` only when `InstalledVersion` is not empty |
| `update.NotInstalled` | `"  " + Subtext(Tool.Name + "  " + Subtext("(not installed)"))` |
| `update.DevBuild` | `"  " + Subtext(Tool.Name + "  " + Subtext("(dev build — skip)"))` |
| any other | `"  " + Subtext(Tool.Name + "  " + Subtext("(unknown)"))` |

Then, when at least one entry is `UpdateAvailable`: `(blank)`,
`Heading("Press enter to upgrade all")`, `(blank)`,
`Help("enter: upgrade • esc: back • q: quit")`. Otherwise: `(blank)`,
`Success("✓ All tools are up to date")`, `(blank)`,
`Help("esc: back • q: quit")`. With no results the screen is the title,
two blank rows, the success row, a blank row and the help row.

**Report (state 3).** When `report.Results` is empty: `"  " +
Success("✓ All tools are up to date")`, `(blank)`, `RETURN`; the backup
warning is not shown in that case. Otherwise one block per result, by
`Status`:

| Status | Block |
|---|---|
| `upgrade.UpgradeSucceeded` | row `"  " + Success("✓") + "  " + ToolName + "  " + Subtext(OldVersion) + " → " + Success(NewVersion)` |
| `upgrade.UpgradeFailed` | row `"  " + Error("✗") + "  " + Error(ToolName)`; when `Err != nil` a second row `"     " + Subtext(Err.Error())` (five spaces) |
| `upgrade.UpgradeSkipped` | row `"  " + Subtext("-") + "  " + Subtext(ToolName + "  " + Subtext("(skipped)"))` (hyphen-minus, two spaces before the parenthesis); when `ManualHint` is not empty, the hint rows below |
| any other | one empty row; the result is not counted |

After the blocks: `(blank)`; then the summary row when at least one result
was counted: `Heading("Summary: ")` followed by the present parts joined with
two spaces, in this order: `Success("<n> upgraded")`, `Error("<n> failed")`,
`Subtext("<n> skipped")` (a part is present when its count is above zero);
then, when `report.BackupWarning` is not empty, a row
`Warning("⚠ Backup warning: " + BackupWarning)`; then `(blank)` and `RETURN`.
When no result was counted there is no summary row, and the blank row before
it is followed directly by the warning row or the closing blank row.

**Manual hint rows** (shared with 3.3). Inputs: the hint text and `width`.
The base indent is five spaces and the command indent is seven spaces.

- Split rule: when the hint contains `": "` and `width - 5 > 0` and the
  hint's length in runes is greater than `width - 5`, the hint is split at
  the first `": "`. The part up to and including the colon is laid out with
  the base indent, and the part after the space with the command indent.
  Otherwise the whole hint is laid out with the base indent.
- Layout of one part with an indent of `n` spaces: when `width <= 0` or
  `width - n <= 0` the part is one row, `indent + Subtext(part)`. Otherwise
  the part is wrapped with `wrapPlainLine(part, width - n)` and every
  resulting line is a row `indent + Subtext(line)`.

So with an unknown width (0) a hint is always one row with five spaces of
indent, however long it is.

### 3.3 `RenderUpgradeSyncWithWidth`

Rows one and two: `Title("Upgrade + Sync")`, `(blank)`. Then the first
matching state. "Upgrade outcome present" means `upgradeReport != nil` or
`upgradeErr != nil`.

| # | Condition | Rest of the screen |
|---|---|---|
| 1 | running, no upgrade outcome | `Warning(SPIN + "  Checking for updates...")` when `updateCheckDone` is false, else `Warning(SPIN + "  Upgrading tools...")`; `(blank)`; `Help("Please wait...")` |
| 2 | running, upgrade outcome present | `Error("✗ Upgrade failed")` when `upgradeErr != nil`, else `Success("✓ Upgrade complete")`; `(blank)`; `Warning(SPIN + "  Syncing configurations...")`; `(blank)`; `Help("Please wait...")` |
| 3 | not running, upgrade outcome present | combined result (below); `updateCheckDone` is not consulted |
| 4 | otherwise | confirmation (below) |

**Confirmation (state 4).** When `updateCheckDone` is false:
`Warning(SPIN + "  Checking for updates...")`, `(blank)`,
`Help("Waiting for version check to complete...")`. Otherwise:

```text
Unselected("This will perform two operations in sequence:")
(blank)
"  " + Warning("1.") + " " + Heading("Upgrade tools")
"     " + Subtext("Updates lsh and engram to latest versions")
(blank)
"  " + Warning("2.") + " " + Heading("Sync configurations")
"     " + Subtext("Re-applies dotfile configs to all detected agents")
(blank)
[only when results is not empty:]
  Warning("Updates available — tools will be upgraded")              when any result is UpdateAvailable
  Subtext("All tools are already up to date (sync will still run)")  otherwise
  (blank)
Heading("Press enter to begin")
(blank)
Help("enter: confirm • esc: back • q: quit")
```

`syncFiles` and `syncErr` are ignored in states 1, 2 and 4.

**Combined result (state 3).**

```text
Heading("Upgrade Results")
(blank)
<upgrade section>
(blank)
Heading("Sync Results")
(blank)
<sync section>
(blank)
RETURN
```

Upgrade section:

- `upgradeErr != nil`: one row `Error("✗ Upgrade failed: " + upgradeErr.Error())`
  (no indent). The report is not shown even when present.
- Otherwise (a report): when `Results` is empty, a row `"  " +
  Success("✓ All tools are up to date")`. Then one block per result, as in
  3.2 except for the skipped row, which here is `"  " + Subtext("-") + "  " +
  Subtext(ToolName + " (skipped)")` (one space before the parenthesis, one
  style call). Hint rows follow the same rules as 3.2. A result with any
  other status is one empty row and is not counted. Then, when any result
  was counted, a row of two spaces followed by the same parts as the 3.2
  summary joined with two spaces (no `Summary:` label). Then, when
  `BackupWarning` is not empty, a row `"  " + Warning("⚠ " + BackupWarning)`;
  unlike 3.2 this row also appears for an empty result list.

Sync section:

- `syncErr != nil`: row `"  " + Error("✗ Sync failed: " + syncErr.Error())`.
- else no `syncFiles`: row `"  " + Subtext("No files needed updating")`.
- else: row `"  " + Success("✓") + "  " + Heading("<n> file(s)") + " synchronized"`
  (the word `synchronized` is unstyled), then the changed-file list (3.4),
  then one extra `(blank)`. With files there are therefore two blank rows
  before `RETURN`; in the other two cases there is one.

### 3.4 `RenderSync` and the changed-file list

**Changed-file list** (used here and in 3.3): for each file, in order, a row
`Subtext("  - " + file)`. At most `maxFilesToShow` (15) files are listed;
when there are more, the fifteen rows are followed by one row
`Subtext("  ...and <k> more")` where `k` is the number of files not listed.
Exactly fifteen files produce no overflow row.

`RenderSync` rows one and two: `Title("Sync Configurations")`, `(blank)`.
Then the first matching state:

1. `operationRunning`: `Warning(SPIN + "  Syncing configurations...")`,
   `(blank)`, `Help("Please wait...")`.
2. `hasSyncRun`: the result, then possibly manual actions.
3. otherwise the confirmation:

```text
Unselected("Sync will re-apply your dotfile configurations")
Unselected("to all detected AI agents on this machine.")
(blank)
Subtext("This operation:")
Subtext("  • Reads your current agent selections")
Subtext("  • Re-writes agent config files from templates")
Subtext("  • Does not modify your global dotfiles")
(blank)
Heading("Press enter to sync")
(blank)
Help("enter: confirm • esc: back • q: quit")
```

Result (state 2), by case:

| Case | Rows |
|---|---|
| `syncErr != nil` | `Error("✗ Sync failed")`, `(blank)`, `Subtext(syncErr.Error())`, `(blank)`, `Help("Check your configuration and try again.")`, `(blank)`, `RETURN` |
| no files | `Success("✓ Sync complete")`, `(blank)`, `Subtext("No agents detected or no files needed updating.")`, `(blank)`, `RETURN` |
| files | `Success("✓ Sync complete")`, `(blank)`, `Heading("<n> file(s)") + " " + Unselected("synchronized")`, the changed-file list, `(blank)`, `(blank)`, `RETURN` |

Manual actions: only the first variadic argument is read. When `syncErr` is
nil and that list is not empty, the result is followed by `(blank)`,
`Warning("Manual actions required:")` and one row `"- " + action` (unstyled)
per action. These rows come **after** the key-hint row.

### 3.5 `RenderUpdatePrompt`

Rows one and two: `Title("Update Available")`, `(blank)`.

- `updateCheckDone` false: `Warning(SPIN + "  Checking for updates...")`,
  `(blank)`, `Help("Please wait...")`. Not framed.
- No entry of `results` has status `UpdateAvailable`:
  `Success("✓ All tools are up to date")`, `(blank)`,
  `Help("c / enter: continue • q: quit")`. Not framed.
- Otherwise the following content, wrapped in `styles.FrameStyle.Render`
  (double-line border, one blank row above and below the content, two blank
  columns on each side, every content row padded to the widest one):

```text
Title("Update Available")
(blank)
Heading("New versions available:")
(blank)
"  " + Warning("↑") + "  " + Tool.Name + "  " + Subtext(InstalledVersion) + " → " + Success(LatestVersion)   one per UpdateAvailable result, in order
(blank)
[only when a release URL was found:]
  Subtext("Release notes: " + url)
  (blank)
OPTIONS(UpdatePromptOptions(), cursor)
(blank)
Help("↑/↓: move • enter: confirm (default: keep) • u: update • v: view changes • c: keep • q: quit")
```

The release URL is the `ReleaseURL` of the first `UpdateAvailable` result
whose `ReleaseURL` is not empty; results with another status never supply
it. The key-hint row is 92 columns wide, so the frame is at least 98 columns
wide; it is not adapted to the terminal width.

### 3.6 Uninstall screens

**`RenderUninstallMode(cursor)`**

```text
Title("Uninstall Mode Selection")
(blank)
Subtext("Choose how you want to uninstall lsh:")
(blank)
for each entry i of UninstallModeOptions():
  Selected("▸ " + Label)  when i == cursor, else  Unselected("  " + Label)
  Subtext("  " + Description)
  Error("  ⚠ WARNING: This cannot be undone without reinstalling")   only for UninstallModeFullRemove
  (blank)
OPTIONS(["Back"], cursor - 4)
(blank)
LISTKEYS
```

`Back` is marked when `cursor` is 4.

**`RenderUninstall(selected, cursor)`** — agent list. `n` is the number of
agents from `UninstallAgentOptions()`.

```text
Title("Uninstall Managed Configs")
(blank)
Help("Use j/k to move, space to toggle, enter to continue.")
(blank)
Subtext("Select the agents whose lsh managed configuration should be removed.")
(blank)
CHECKBOX(agent.Name, agent.ID is in selected, i == cursor)      one per agent
(blank)
<actions, relative cursor r = cursor - n>
(blank)
Help("space: toggle • enter: confirm • esc: back")
```

Actions when `selected` is empty (its length, not the number of ticked
rows, decides): the Continue row is `Selected(Cursor + Subtext("Continue") +
" " + Help("(select at least one agent)"))` when `r == 0`, else
`Subtext("  Continue")`; then `OPTIONS(["Back"], r - 1)`. Actions otherwise:
`OPTIONS(["Continue", "Back"], r)`. An ID in `selected` that is not a
catalog agent ticks nothing but still counts as a selection.

**`RenderUninstallComponents(selected, cursor)`** — same shape with
`UninstallComponentOptions()`:

```text
Title("Uninstall Managed Components")
(blank)
Help("Use j/k to move, space to toggle, enter to continue.")
(blank)
Subtext("Select which lsh managed components should be removed from the selected agents.")
(blank)
for each component:
  CHECKBOX(component.Name, component.ID is in selected, i == cursor)
  Subtext("    " + component.Description)
(blank)
<actions as above, with the hint "(select at least one component)">
(blank)
Help("space: toggle • enter: continue • esc: back")
```

**`RenderUninstallEngramScope(available, selectedScope, cursor)`**

```text
Title("Uninstall Scope Selection")
(blank)
Help("Use j/k to move, space to toggle/select, enter to continue.")
(blank)
[only when available is true:]
  Subtext("Select Engram cleanup scope:")
  CHECKBOX("Project-only cleanup", selectedScope == EngramUninstallScopeProject, cursor == 0)
  Subtext("    Delete only .engram/ in the current project")
  CHECKBOX("Global cleanup", selectedScope == EngramUninstallScopeGlobal, cursor == 1)
  Subtext("    Remove global Engram MCP/system prompt integration")
(blank)
OPTIONS(["Continue", "Back"], cursor - d)      d = 2 when available, else 0
(blank)
Help("space: toggle/select • enter: continue • esc: back")
```

When the project scope is not available no scope row is drawn at all, so the
screen holds only the two actions.

**`RenderUninstallConfirm(...)`**. Rows one and two:
`Title("Confirm Uninstall")`, `(blank)`.

- `operationRunning`: `Warning(SPIN + "  Removing managed configuration...")`,
  `(blank)`, `Help("Please wait...")`. Nothing else.
- Mode `partial` with an empty `selected`: `Warning("No agents selected.")`,
  `(blank)`, `Help("enter: back • esc: back")`. Nothing else.
- Otherwise: the mode block, the Engram block, `(blank)`, the workspace
  block, then

```text
Warning("A backup snapshot will be created before any file is modified.")
(blank)
OPTIONS(["Uninstall", "Cancel"], cursor)
(blank)
LISTKEYS
```

Mode block:

| Mode | Rows |
|---|---|
| `partial` | `Subtext("Mode: Partial Uninstall")`, `(blank)`, `Subtext("Agents:")`, one `Unselected("  • " + name)` per selected agent, `(blank)`, `Subtext("Components:")`, one `Unselected("  • " + name)` per entry of `components` |
| `full` | `Subtext("Mode: Full Uninstall")`, `(blank)`, `Unselected("This will remove all lsh managed configuration from all supported agents.")` |
| `full-remove` | `Error("Mode: Full Uninstall & Remove Binary")`, `(blank)`, `Unselected("This will remove all lsh managed configuration from all agents")`, `Error("AND delete the lsh binary itself.")`, `(blank)`, `Error("⚠ WARNING: This action cannot be undone without reinstalling!")` |
| `clean-install` | `Success("Mode: Full Uninstall + Clean Install")`, `(blank)`, `Unselected("This will remove all lsh managed configuration from all agents")`, `Success("and immediately re-sync all managed assets from scratch.")`, `(blank)`, `Subtext("Use this to fix broken configurations or reset to a clean state.")` |
| any other | nothing |

An agent's name is the `Name` of the catalog agent with that ID, or the ID
itself when the catalog has none; the same rule gives a component's name.

Engram block, only when `components` contains `model.ComponentEngram`:
`(blank)`, `Subtext("Engram cleanup scope:")`, then when `engramScope` is
`project` **and** `engramProjectScopeAvailable` is true:
`Unselected("  • Project-only")`,
`Subtext("  • Deletes .engram/ in the current project only")`; in every
other case `Unselected("  • Global")`,
`Subtext("  • Removes global Engram MCP/system prompt configuration")`.

Workspace block, only when the mode is `full` or `full-remove`, or
`components` contains `model.ComponentSkills`:

```text
Warning("⚠ Workspace Assets Warning:")
Subtext("  Removing Skills will delete workspace-scoped files like:")
Subtext("  • .engram/ (persistent memory context)")
Subtext("  • Skills directories")
(blank)
Error("  If you commit these deletions, ALL collaborators will lose this context!")
(blank)
```

**`RenderUninstallResult(...)`**. Rows one and two:
`Title("Uninstall Result")`, `(blank)`. The screen always ends with
`(blank)`, `RETURN`.

Failure (`err != nil`):

```text
Error("✗ Uninstall failed")
(blank)
Heading("Error:")
Error("  " + err.Error())
(blank)
[only when result.Manifest.ID is not empty:]
  Subtext("Backup created before failure: ") + Selected(Manifest.ID)
  Subtext(Manifest.DisplayLabel())
<manual cleanup block>
```

Without a manifest ID the row after the error's blank row is empty, so the
screen shows three blank rows before `RETURN`. `mode`, the scope arguments
and the sync arguments are ignored on failure.

Success:

```text
Success("✓ Uninstall complete")
(blank)
[only when result.Manifest.ID is not empty:]
  Subtext("Backup: ") + Selected(Manifest.ID)
  Subtext(Manifest.DisplayLabel())
  (blank)
Unselected("Rewritten files: <len(ChangedFiles)>")
Unselected("Deleted files: <len(RemovedFiles)>")
Unselected("Deleted directories: <len(RemovedDirectories)>")
[only when AgentsRemovedFromState is not empty:]
  Unselected("Updated state.json: " + agent names joined with ", ")
<manual cleanup block>
[only when the result holds Engram artifacts:]
  (blank)
  Unselected("Engram scope: Project-only (.engram/ removed from current workspace)")   when engramScope is project and the project scope is available
  Unselected("Engram scope: Global (MCP/system prompt integration removed)")           otherwise
[only when mode is clean-install:]
  (blank)
  when syncErr != nil:
    Error("✗ Clean install sync failed")
    Error("  " + syncErr.Error())
    (blank)
    Warning("You can run 'lsh sync' manually to retry.")
  otherwise:
    Success("✓ Clean install sync complete")
    Unselected("Synced files: <len(syncFiles)>")
```

Manual cleanup block, only when `result.ManualActions` is not empty:
`(blank)`, `Warning("Manual cleanup required:")`, one
`Unselected("  • " + action)` per action.

"Holds Engram artifacts" is true when any path in `ChangedFiles` or
`RemovedFiles` contains the substring `engram`, or any path in
`RemovedDirectories` contains the substring `.engram`. The match is
case-sensitive.

### 3.7 `RenderReview(payload, cursor, reviewMode)`

```text
Title("Review and Confirm")
(blank)
"  " + Heading("Agents") + "  " + Unselected(IDS(payload.Agents))
"  " + Heading("Persona") + "  " + Unselected(payload.Persona)
"  " + Heading("Preset") + "  " + Unselected(payload.Preset)
"  " + Heading("Receipt-Driven Development") + "  " + Unselected(reviewMode)     only when reviewMode is not empty
(blank)
[only when payload.Components is not empty:]
  Heading("Components")
  "  " + Unselected(component.ID) + " " + BADGE        one per component, in order
  [only when payload.Skills is not empty:]
    Heading("  Skills")
    "    " + Subtext(skill)                            one per skill, in order
  (blank)
[only when payload.UnsupportedAgents is not empty:]
  Warning("Unsupported agents: " + IDS(payload.UnsupportedAgents))
  (blank)
OPTIONS(ReviewOptions(), cursor)
(blank)
Help("enter: install • esc: back")
```

`IDS(list)` is the IDs joined with `", "`, or the word `none` for an empty
list. `BADGE` is `Warning("auto-dependency")` when the component's ID is in
`payload.AddedDependencies`, else `Subtext("selected")`; the `Action` field
of the component is not read. Skills are listed only inside the components
block, so a payload with skills and no components shows no skills. The
fields `StrictTDD`, `HasSDD` and `PlatformDecision` are not read.

### 3.8 Review mode

`ReviewModeOptions(status, err)`:

| Condition (first match) | Result |
|---|---|
| `err != nil` and `status.Schema == ""` | `["Back"]` |
| `status.Global == reviewtransaction.RDDModeOn` | `["Disable globally", "Back"]` |
| otherwise | `["Enable globally", "Back"]` |

`RenderReviewMode(status, err, cursor)`:

```text
Title("Receipt-Driven Development")
(blank)
Subtext("review runs a bounded review before delivery and records review evidence.")
Subtext("Delivery remains governed by repository policy, including required checks and branch protection.")
(blank)
[only when status.Schema is not empty:]
  Heading(STATE)
  Subtext("Individual clones can override this global setting.")
  (blank)
  (blank)
  Subtext(QUESTION)
  (blank)
[only when err != nil:]
  Error("✗ Could not load or update review mode")
  (blank)
  Error("  " + err.Error())
  (blank)
OPTIONS(ReviewModeOptions(status, err), cursor)
(blank)
LISTKEYS
```

When `status.Global` is `RDDModeOn`: `STATE` is
`review is currently ENABLED globally.` and `QUESTION` is
`Do you want to disable review globally?`. Otherwise `STATE` is
`review is currently DISABLED globally.` and `QUESTION` is
`Do you want to enable review globally?`. Only `Schema` and `Global` are
read.

### 3.9 Review store reset

"Present entries" of a list are its entries with `Present == true`, in
order.

`ReviewStoreResetConfirmOptions(report, surveyErr)` returns `["Back"]` when
`surveyErr != nil`, or `report.InFlight` is not empty, or `report.Removable`
has no present entry; otherwise `["Delete permanently", "Cancel"]`.
`ReviewStoreResetConfirmOptionCount` is the length of that list.
`ReviewStoreResetConfirmDefaultCursor` is 1 when the list has two entries
(the cursor rests on `Cancel`) and 0 otherwise.

`ReviewStoreResetBytes(bytes)`: below 1024 (negative values included) the
result is the integer followed by ` B`. Otherwise the value is divided by
1024 until it is below 1024 or the unit is `TB`, and printed with one
decimal and a space before the unit: `KB`, `MB`, `GB`, `TB`. Examples:
`0` → `0 B`, `1023` → `1023 B`, `1024` → `1.0 KB`, `1536` → `1.5 KB`,
`1048575` → `1024.0 KB`, `1048576` → `1.0 MB`, `1<<40` → `1.0 TB`,
`1<<50` → `1024.0 TB`, `-5` → `-5 B`.

**`RenderReviewStoreResetConfirm(report, surveyErr, cursor)`**. Rows one and
two: `Title("Reset Review Store")`, `(blank)`. `OPTS` is
`OPTIONS(ReviewStoreResetConfirmOptions(report, surveyErr), cursor)` and
`BACKKEYS` is `Help("enter: back • esc: back")`. First matching case:

1. `surveyErr != nil`:
   `Error("✗ Could not read the review store")`, `(blank)`,
   `Error("  " + surveyErr.Error())`, `(blank)`, `OPTS`, `(blank)`, `BACKKEYS`.
2. Otherwise the row `Heading("Store: ") + Selected(report.StoreRoot)` and
   `(blank)` come first, then:
   - no present removable entry:
     `Success("This clone holds no review lineage state. Nothing to remove.")`,
     `(blank)`, `OPTS`, `(blank)`, `BACKKEYS`. This case wins over open
     reviews.
   - otherwise the survey:

```text
Heading("Would remove:")
Unselected(fmt "  %-32s %6d files  %10s" with Name, Files, ReviewStoreResetBytes(Bytes))    one per present removable entry
Subtext(fmt "  %-32s %19s" with "total", ReviewStoreResetBytes(sum of those Bytes))
(blank)
[only when report.Preserved has a present entry:]
  Heading("Preserved:")
  Subtext(fmt "  %-32s %10s  %s" with Name, ReviewStoreResetBytes(Bytes), Reason)           one per present preserved entry
  (blank)
<closing block>
```

The formats are Go `fmt` verbs: the name is left-aligned and padded to 32
columns (a longer name is not cut and pushes the rest right), the file
count is right-aligned in 6, the size right-aligned in 10 (19 on the total
row).

Closing block when `report.InFlight` is not empty:

```text
Warning("<n> review(s) have not reached a terminal state:")
Warning("  " + LineageID + " (" + LABEL + ")")        one per in-flight lineage
(blank)
Unselected("Finish or abandon them first. To remove them anyway, run:")
Selected("  lsh review store-reset --cwd " + report.Repository + " --confirm --include-in-flight")
(blank)
OPTS
(blank)
BACKKEYS
```

`LABEL` is `"unreadable: " + Unreadable` when `Unreadable` is not empty,
else the lineage's `State` as text.

Closing block otherwise:

```text
Warning("Permanently delete " + ReviewStoreResetBytes(total) + " of review state for this clone?")
Warning("This action cannot be undone. Nothing is copied aside.")
(blank)
OPTS
(blank)
LISTKEYS
```

**`RenderReviewStoreResetResult(report, err)`**. Rows one and two:
`Title("Reset Review Store")`, `(blank)`. The screen ends with
`Help("enter: back to menu • esc: back")`. `FREED` is
`Unselected("Freed " + ReviewStoreResetBytes(report.RemovedBytes) + " across <RemovedFiles> file(s).")`.

| Case (first match) | Rows between the title block and the key hints |
|---|---|
| `err != nil`, `RemovedFiles == 0` and no `UnrestoredAdminDirs` | `Error("✗ Nothing was removed")`, `(blank)`, `Error("  " + err.Error())`, `(blank)` |
| `err != nil` | partial block below |
| `err == nil` | `Success("✓ Review store reset")`, `(blank)`, `FREED`, `Subtext("The receipt-driven-development kill switch was not changed.")`, `(blank)` |

Partial block:

```text
Warning("⚠ Partially removed")
(blank)
FREED
(blank)
Heading("Not removed:")
Error("  " + Name + ": " + Skipped)          one per entry of report.Removable whose Skipped is not empty (Present is not consulted)
[only when report.Residue is not empty:]
  (blank)
  Warning("Staging directory left behind: " + Residue)
  Subtext("Those bytes are not reclaimed until it is deleted.")
[only when report.UnrestoredAdminDirs is not empty:]
  (blank)
  Error("Worktree registrations moved aside and not put back:")
  for each directory:
    Error("  " + Original)
    Subtext("    now at " + Staged)
  Subtext("Move each one back before using those candidate views again.")
```

After the partial block: when it ended with the unrestored-directories
part, one `(blank)` and the key hints; otherwise **two** blank rows and the
key hints (section 6).

## 4. Data formats

None. The unit reads no file and writes none.

## 5. Tests and file placement

Characterization tests: `internal/tui/screens/screens_s2_contract_test.go`
(package `screens`, 35 test functions, all named `TestS2Contract...`). They
compare complete screens against expected strings after removing terminal
escape sequences with a regular expression, which is how the existing
`upgrade_test.go` reads output; under `go test` the styles emit no escape
sequences anyway, because standard output is not a terminal.
`TestS2ContractStyleAttribution` switches the colour profile to true colour
for its duration (the way `internal/tui/model_test.go` does) and compares
raw output against the same text composed from `internal/tui/styles`, which
pins which style wraps which piece without depending on the palette.

Existing tests that exercise this unit and stay untouched: `upgrade_test.go`,
`upgrade_sync_test.go`, `sync_screen_test.go`, `uninstall_result_test.go`,
`review_test.go`, `retired_workflow_text_test.go` (fails when the complete
screen, the Engram scope screen or the uninstall confirmation contains
`sdd` or `openspec` in any letter case), and in `internal/tui`:
`model_test.go`, `navigation_safety_test.go`, `review_mode_test.go`,
`review_store_reset_test.go`.

Keep the file names: `sync_screen.go` is deliberately not `sync.go`, and the
dead-code baseline names `upgrade.go` and `upgrade_sync.go`.

### Not pinned by a test

- `SpinnerChar` with a negative frame (panics today).
- Tabs and multi-line text inside caller-supplied strings (errors, hints,
  file names): the padding and tab rules of 2.2 follow from the style
  library and are not exercised with such input in this unit's tests.
- Colours themselves (the palette belongs to `internal/tui/styles`).
- The uninstall agent screen with more than one catalog agent in mixed
  ticked and unticked state; the catalog holds one agent today, so the tests
  build expectations from `catalog.AllAgents()`.

## 6. Defects and oddities (pinned as-is)

1. `SpinnerChar` indexes with `frame % 10`, so a negative frame panics.
2. The `cursor` parameter of the four upgrade functions is never read.
3. Upgrade report (3.2) and combined result (3.3): a result whose status is
   not one of the three known values produces an empty row and is left out
   of the counts.
4. The skipped row differs between the two screens: `name  (skipped)` with
   two spaces and a nested style call on the upgrade screen,
   `name (skipped)` with one space on the upgrade-and-sync screen. The
   summary is `Summary: ...` on the first and an indented, unlabelled row on
   the second. The backup warning reads `⚠ Backup warning: <text>` on the
   first and `  ⚠ <text>` on the second, and only the second shows it for an
   empty result list.
5. On the sync screen the manual actions are appended after the key-hint
   row, unstyled, and only the first variadic list is read.
6. With a changed-file list, the sync result and the combined result show
   two blank rows before the key hints (the list ends its last row and the
   screen then adds a blank row of its own).
7. The update prompt frame ignores the terminal width (at least 98 columns).
8. Uninstall agent and component screens decide between the disabled and the
   enabled Continue row by the length of `selected`, so an ID outside the
   catalog enables Continue while no row is ticked.
9. The Engram scope screen draws no scope rows when the project scope is
   unavailable, although a single global option exists in the option list.
10. The workspace-assets warning is shown for `full` and `full-remove` but
    not for `clean-install`, which removes the same files.
11. A failed uninstall without a backup manifest leaves three blank rows
    between the error text and the key hints.
12. Engram artifact detection is a case-sensitive substring test, `engram`
    for files and `.engram` for directories, so a removed directory named
    `engram` does not count.
13. The review screen lists skills only when components are present and
    takes the badge from `AddedDependencies`, never from the component's
    `Action`.
14. `ReviewStoreResetBytes` rounds up across a unit boundary
    (`1048575` → `1024.0 KB`) and stops at `TB` (`1<<50` → `1024.0 TB`).
15. The reset confirmation shows "nothing to remove" even when open reviews
    exist, if no removable entry is present.
16. The partial reset result has two blank rows before the key hints unless
    it ends with the unrestored-directories part, and lists skipped entries
    regardless of `Present`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/planner/review_test.go` | deleted; covered by `internal/planner/planner_contract_test.go` |
| `internal/tui/model_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/navigation_safety_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/review_mode_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/review_store_reset_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/screens/retired_workflow_text_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/tui/screens/retired_workflow_screens_test.go`, `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/review_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/sync_screen_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/uninstall_result_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/upgrade_sync_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/upgrade_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
| `internal/tui/screens/welcome_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
