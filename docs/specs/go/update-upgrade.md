# Package `internal/update/upgrade` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade`

Source files today: `executor.go`, `strategy.go`, `render.go`, `spinner.go`,
`types.go`. Package name `upgrade`.

## 1. Purpose

Acts on the results of `internal/update` (`docs/specs/go/update.md`): for
every tool with an update available it takes a backup of the lsh-managed
configuration files, then installs the new tool binary. Tools that cannot be
upgraded automatically are reported as skipped with a hint. The package also
renders the outcome as plain text and provides a small terminal spinner.

It upgrades **tool binaries only**. It never installs or syncs agent
configuration, and it never upgrades `lsh` itself.

```text
<home>/.lsh/backups/
  upgrade-20260302T101112Z/        pre-upgrade snapshot (UTC time of the run)
    manifest.json                  source "upgrade", description "pre-upgrade snapshot"
    snapshot.tar.gz
```

Dependencies:

| Package | Used for |
|---|---|
| `internal/update` | `UpdateResult`, `ToolInfo`, `InstallMethod`, `InstallBinary`, status constants, `LshManualUpdateHint` |
| `internal/backup` | `NewSnapshotter().Create`, `Manifest`, `WriteManifest`, `ManifestFilename`, `BackupSourceUpgrade`, `Prune`, `DefaultRetentionCount` |
| `internal/state` | `Path` |
| `internal/agents` | `NewDefaultRegistry`, `ReadSelectionScope` and its three modes, `DiscoverInstalled`, `Adapter` |
| `internal/agents/claude` | `UserConfigPath` |
| `internal/components/agentguidance` | `RoutingPathsWithOptions`, `RoutingOptions{ClaudeGlobalModules: true}` |
| `internal/components/skills` | `AllSkillIDs` |
| `internal/assets` | `FS`, `SharedSkillFileNames`, `SharedSkillDir` |
| `internal/components/engram` | `DownloadLatestBinary(profile, beta bool)` |
| `internal/cli` | `ResolveInstallChannel`, `ChannelStable`, `InstallChannel.IsBeta` |
| `internal/system` | `PlatformProfile`, `IsHomebrewManagedPath`, `HomebrewManagedWarning`, `AddToUserPath` |
| `internal/model` | `AgentID`, `AgentClaudeCode` |

Because this package imports `internal/cli`, `internal/cli` must never import
it (it does not today). It also must not import `internal/pipeline` or
`internal/planner`.

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/app/app.go` | `AppVersion` (assigned at startup), `Execute`, `ExecuteWithOptions` (both stored in package variables), `ExecuteOptions`, `NewSpinner`, `RenderUpgradeReport`, `UpgradeFailed`, `UpgradeReport` |
| `internal/tui/model.go` | `UpgradeReport` (also in the function type `UpgradeFunc`) |
| `internal/tui/screens/upgrade.go`, `upgrade_sync.go` | `UpgradeReport`, `UpgradeSucceeded`, `UpgradeFailed`, `UpgradeSkipped`; fields of `ToolUpgradeResult` |
| tests in `internal/app`, `internal/tui`, `internal/tui/screens` | keyed literals of `UpgradeReport` and `ToolUpgradeResult`, `ExecuteOptions`, the three statuses, `RenderUpgradeReport` |

`internal/app` stores `Execute` in a variable of type
`func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, ...io.Writer) UpgradeReport`
and `ExecuteWithOptions` in the matching type, and replaces both in tests.

## 2. Exported API

```go
type ToolUpgradeStatus string
const (
	UpgradeSucceeded ToolUpgradeStatus = "succeeded"
	UpgradeFailed    ToolUpgradeStatus = "failed"
	UpgradeSkipped   ToolUpgradeStatus = "skipped"
)

type ManualFallbackError struct{ Hint string }
func (e *ManualFallbackError) Error() string           // returns Hint
func AsManualFallback(err error) (string, bool)        // errors.As; ("", false) otherwise

type ToolUpgradeResult struct {
	ToolName      string
	OldVersion    string
	NewVersion    string
	Method        update.InstallMethod
	Status        ToolUpgradeStatus
	Err           error
	ManualHint    string
	ExitRequested bool
}

type UpgradeReport struct {
	BackupID      string
	BackupWarning string
	Results       []ToolUpgradeResult
	DryRun        bool
	ExitRequested bool
}

var AppVersion = "dev"

type ExecuteOptions struct {
	Progress          io.Writer
	BackupDiagnostics io.Writer
	SkipBackup        bool
}

func Execute(ctx context.Context, results []update.UpdateResult, profile system.PlatformProfile,
	homeDir string, dryRun bool, progress ...io.Writer) UpgradeReport
func ExecuteWithOptions(ctx context.Context, results []update.UpdateResult, profile system.PlatformProfile,
	homeDir string, dryRun bool, options ExecuteOptions) UpgradeReport

func RenderUpgradeReport(report UpgradeReport) string

type CLISpinner struct{ /* unexported fields */ }
func NewSpinner(w io.Writer, message string) *CLISpinner
func (s *CLISpinner) Finish(success bool)
func (s *CLISpinner) FinishSkipped()
```

`ManualFallbackError` has a pointer receiver; `AsManualFallback` finds it
through wrapping.

Message strings:

| Text | Where |
|---|---|
| `pre-upgrade backup failed — upgrade will run without a backup: <cause>` | `UpgradeReport.BackupWarning` |
| `backup created but metadata update failed: <cause>` | `UpgradeReport.BackupWarning` |
| `source build — upgrade manually or install a release binary from https://github.com/Gentleman-Programming/<repo>/releases` | `ManualHint` for a dev build |
| ``installed binary was found but its version could not be determined — check `<detect command>` and reinstall if it is a stale source/dev build`` | `ManualHint` for an unknown version; the detect command is `DetectCmd` joined with spaces, or the tool name when `DetectCmd` is empty |
| `upgrade "<name>": unsupported install method "<method>" — please update manually. See: https://github.com/Gentleman-Programming/<repo>` | `ManualHint` (through `ManualFallbackError`) |
| the text of `system.HomebrewManagedWarning(<name>)` | `ManualHint` for a Homebrew-managed tool |
| `download engram binary: <cause>` | `ToolUpgradeResult.Err`, stable channel (wraps the cause) |
| `install engram from main (beta): <cause>` | `ToolUpgradeResult.Err`, beta channel (wraps the cause) |
| `WARNING: unrecognized LSH_CHANNEL value (<cause>); defaulting to stable` | standard error |
| `WARNING: could not add <dir> to PATH: <cause>` | standard error |
| `backup: prune: <cause>` | standard `log` package |

The dashes above are em dashes (U+2014) and the arrows in progress and
report lines are U+2192.

Backup diagnostics lines (written to `ExecuteOptions.BackupDiagnostics`, each
with a newline; nothing is written when that writer is nil or `io.Discard`):

- `backup: default agent registry unavailable: <cause>`
- `backup: using configured state.json agent scope (<n> agents)`
- `backup: state.json does not define agent scope, falling back to filesystem detection (<n> agents)`
- `backup: state.json unreadable; skipping agent-specific backup paths`
- `backup: skipping Claude module paths: <cause>`
- `backup: skipping embedded path <path>: <cause>`
- `backup: failed to write upgrade metadata to manifest: <cause>`
- `backup: skipping unreadable path <path>: <cause>` and
  `backup: excluding directory <path> (matched exclude list)` (file
  enumeration helper only)

### Unexported identifiers the package's own tests use (must exist, same shape)

Package variables tests reassign and restore (`strategy_test.go`'s `TestMain`
sets `toolLookPath` and `engramDownloadFn` for the whole test binary):

| Variable | Type and default | Contract |
|---|---|---|
| `toolLookPath` | `func(file string) (string, error)`, default `exec.LookPath` | The only PATH lookup of a tool in the strategy step. |
| `engramDownloadFn` | `func(profile system.PlatformProfile) (string, error)`, default `engram.DownloadLatestBinary(profile, false)` | Stable-channel install; returns the installed binary path. |
| `engramBetaInstallFn` | same type, default `engram.DownloadLatestBinary(profile, true)` | Beta-channel install. |
| `snapshotCreator` | `func(snapshotDir string, paths []string) (backup.Manifest, error)`, default `backup.NewSnapshotter().Create` | The only way the executor takes the snapshot. |
| `execCommand` | `func(name string, arg ...string) *exec.Cmd`, default `exec.Command` | Reassigned by tests to prove no command runs. Non-test code never calls it; it must still exist. |

Functions tests call directly:

| Identifier | Signature | Contract |
|---|---|---|
| `runStrategy` | `func(ctx context.Context, r update.UpdateResult, profile system.PlatformProfile) (bool, error)` | 3.3; the boolean ("exit requested") is always false. |
| `engramBinaryUpgrade` | `func(profile system.PlatformProfile) error` | 3.3, the binary method. |
| `configPathsForBackup` | `func(homeDir string, diagnostics ...io.Writer) []string` | 3.2; unordered, deduplicated, cleaned paths. |
| `managedAgentBackupPaths` | `func(homeDir string, adapter agents.Adapter, diagnostics io.Writer) []string` | 3.2 per agent, in the order listed there. |
| `managedSkillBackupPaths` | `func(homeDir string, adapter agents.Adapter, diagnostics io.Writer) []string` | 3.2 skills part; nil when the adapter has no skills directory. |
| `enumerateFilesInDir` | `func(dir string, excludeDirNames map[string]bool, diagnostics ...io.Writer) ([]string, error)` | 3.6. Used **only** by tests. |

`.deadcode-baseline.txt` lists
`internal/update/upgrade/executor.go	enumerateFilesInDir`: keep the function
in `executor.go`, or move it and update the baseline with the ratchet script.

A package map `backupExcludeSubdirs` (directory names such as `projects`,
`cache`, `sessions`, `node_modules`) exists for that helper and is referenced
by no code and no test; it need not survive.

### Names declared by test files (do not reuse in non-test code)

All test files are in package `upgrade`: `TestMain`, `containsAny`,
`darwinProfile`, `makeResult`, `mockCmd`, `embeddedSharedFileNames`, and in
`upgrade_contract_test.go` everything prefixed `contract`/`newContract`.

## 3. Behavior

### 3.1 `Execute` and `ExecuteWithOptions`

`Execute(..., progress...)` is `ExecuteWithOptions` with
`ExecuteOptions{Progress: progress[0]}` when a first non-nil writer is given,
and zero options otherwise. Extra writers are ignored.

`ExecuteWithOptions`:

1. **Classify** the input by `Status`, keeping input order inside each group:
   `UpdateAvailable` → executable; `DevBuild` → dev builds; `VersionUnknown`
   → unknowns. Everything else (`UpToDate`, `NotInstalled`, `CheckFailed`,
   any other value) is dropped.
2. All three groups empty → return `UpgradeReport{DryRun: dryRun}` (nil
   `Results`). Nothing is written to progress, no backup, no strategy.
3. **Backup**, only when `!dryRun`, at least one executable tool, and
   `!options.SkipBackup`:
   1. Start a spinner on the progress writer with the message
      `Creating pre-upgrade backup`.
   2. Snapshot directory:
      `<homeDir>/.lsh/backups/upgrade-<now in UTC as 20060102T150405Z>`.
   3. Call `snapshotCreator(dir, <paths of 3.2>)`.
      - Error → spinner finishes as failure; `BackupWarning` = the
        "backup failed" text; `BackupID` stays empty. The upgrade continues.
      - Success → set on the returned manifest `Source = upgrade`,
        `Description = "pre-upgrade snapshot"`, `CreatedByVersion = AppVersion`
        and write it again to `<dir>/manifest.json`. `BackupID` = the
        manifest's `ID` in both outcomes of that write. If the write fails:
        diagnostics line, `BackupWarning` = the "metadata update failed"
        text, spinner finishes as skipped; otherwise spinner finishes as
        success.
   4. **Prune**: `backup.Prune(<homeDir>/.lsh/backups, 5)`, whether the
      snapshot succeeded or not. A prune error is logged and ignored.
   With `SkipBackup`, a dry run, or no executable tool, neither the snapshot
   nor the prune happens and the backups directory is not touched.
4. **Results**, in this order:
   1. each dev build: `Status = UpgradeSkipped`, the source-build hint;
   2. each unknown: `Status = UpgradeSkipped`, the unknown-version hint;
   3. each executable tool, one after another (not concurrently): start a
      spinner `Upgrading <name> via <method> (<installed> → <latest>)`, run
      3.3, then finish the spinner as success / skipped / failure matching
      the result status, and append the result.
   Every result carries `ToolName = Tool.Name`, `OldVersion = InstalledVersion`,
   `NewVersion = LatestVersion`, `Method = Tool.InstallMethod`.
5. A failed tool does not stop the following ones.
6. Return `BackupID`, `BackupWarning`, `Results`, `DryRun`.
   `UpgradeReport.ExitRequested` is set (and the loop ends early, after a
   success spinner) only when a succeeded result asks for an exit; no
   strategy does today, so it is always false.

Per executable tool:

- `dryRun` → `UpgradeSkipped`, no hint, no error; no lookup and no install.
- Strategy returns a `ManualFallbackError` (possibly wrapped) →
  `UpgradeSkipped`, `ManualHint` = its hint, `Err` nil.
- Strategy returns another error → `UpgradeFailed`, `Err` = that error.
- Strategy succeeds → `UpgradeSucceeded`.

A nil progress writer means no progress output. The clock is the wall clock;
there is no seam for it.

### 3.2 Paths in the pre-upgrade snapshot

Explicit files lsh may write; never a recursive copy of an agent directory.
Paths are listed whether or not they exist. The result is a set (cleaned,
deduplicated, blank entries dropped) in no particular order.

Always: `state.Path(homeDir)` (`<home>/.lsh/state.json`).

Agents whose files are added, decided by `agents.ReadSelectionScope(homeDir)`:

| Scope | Agents | Diagnostics line |
|---|---|---|
| configured (state lists agents, or records an empty selection) | exactly those | `using configured ... (<n> agents)` |
| filesystem fallback (no state file, or a state without a selection) | `agents.DiscoverInstalled(registry, homeDir)` | `... falling back to filesystem detection (<n> agents)` |
| unavailable (state unreadable) | none | `state.json unreadable; ...` |

If the default agent registry cannot be built, only the state path is
returned. An agent id without an adapter in the registry is skipped.

Per agent, in this order:

1. the system prompt file, when the adapter supports one
   (`~/.claude/CLAUDE.md`);
2. the settings path (`~/.claude/settings.json`);
3. when sub-agents are supported: `<SubAgentsDir>/<relative path>` for every
   file embedded under `adapter.EmbeddedSubAgentsDir()` (recursively);
4. when skills are supported and the skills directory is not empty:
   - for every id of `skills.AllSkillIDs()`, every file embedded under
     `skills/<id>` as `<SkillsDir>/<id>/<relative path>`;
   - every name of `assets.SharedSkillFileNames()` as
     `<SkillsDir>/_shared/<name>`;
5. for Claude Code: `claude.UserConfigPath(homeDir)` (`~/.claude.json`) and
   every path of
   `agentguidance.RoutingPathsWithOptions(homeDir, claude-code, {ClaudeGlobalModules: true})`
   (the rule module files and their ledger). An error from that call is a
   diagnostics line and contributes no paths.

An embedded directory that cannot be walked is a diagnostics line and
contributes nothing. Blank values are dropped.

Not included: the native-agent ownership ledger, themes, the status line
script, and any file an agent creates at run time.

### 3.3 Strategy for one tool

1. `toolLookPath(Tool.Name)`: when it succeeds and the path is
   Homebrew-managed (`system.IsHomebrewManagedPath`), return a
   `ManualFallbackError` with `system.HomebrewManagedWarning(Tool.Name)`.
   Nothing is installed and `brew` is never run.
2. By `Tool.InstallMethod`:
   - `binary` → the engram binary upgrade below (whatever the tool's name);
   - anything else, including empty → `ManualFallbackError` with the
     "unsupported install method" hint.

Engram binary upgrade:

1. Channel: `cli.ResolveInstallChannel("")`, which reads `LSH_CHANNEL`
   (trimmed, case-insensitive): unset/empty or `stable` → stable; `beta` or
   `nightly` → beta; anything else → an error, which is reported as the
   warning line on standard error and treated as stable.
2. Beta → `engramBetaInstallFn(profile)`; error →
   `install engram from main (beta): <cause>`. Stable →
   `engramDownloadFn(profile)`; error → `download engram binary: <cause>`.
3. `system.AddToUserPath(<directory of the returned binary path>)`, which
   prepends the directory to this process's `PATH` when it is not there yet.
   A failure is a warning line on standard error, not an error.

The context is accepted and not used by any strategy.

### 3.4 `RenderUpgradeReport(report)`

```text
Upgrade
=======

  Upgrades managed tool binaries only.
  Agent configs are preserved — no install or sync is performed.
  lsh is updated manually: git pull && go install ./cmd/lsh

  [ok] engram        1.0.0 → 1.1.0
  [!!] broken        FAILED: boom

  Config backup: upgrade-20260101T000000Z
  1 succeeded, 1 failed, 0 skipped.
```

- Title `Upgrade`, or `Upgrade (dry-run)` when `DryRun`; then a line of seven
  `=` (also seven for the dry-run title) and a blank line.
- The three preamble lines above (the third ends with
  `update.LshManualUpdateHint`) and a blank line.
- No results → `  No upgrades available. All managed tools are up to date.`
  and nothing more (backup id and warning are not printed).
- One line per result: two spaces, icon, space, tool name left-justified to
  12 columns, then by status:
  - succeeded: `  <old> → <new>`;
  - failed: `  FAILED: <error text>` (empty text when `Err` is nil, leaving a
    trailing space);
  - skipped: `  manual update required: <hint>` when `ManualHint` is set;
    else `  <old> → <new>  (dry-run)` in a dry run; else `  skipped`;
  - any other status: nothing after the padded name, **and no line break**.
- A blank line.
- `  Config backup: <BackupID>` when set; `  WARNING: <BackupWarning>` when
  set.
- Not a dry run: `  <s> succeeded, <f> failed, <k> skipped.`
- Dry run, with `pending` = skipped results without a hint and `manual` =
  skipped results with one:
  - `  <pending> upgrade(s) pending. Run without --dry-run to apply.` when
    `pending > 0`;
  - `  <manual> tool(s) require manual attention (see hints above).` when
    `manual > 0`;
  - `  No actionable upgrades found.` when nothing was skipped at all.

Icons: succeeded `[ok]`, failed `[!!]`, skipped `[--]`, anything else `[  ]`.
Every line ends with a newline except the unknown-status row noted above.

### 3.5 Spinner

`NewSpinner(w, message)` starts a background writer and returns at once. It
writes `  <frame> <message>...` immediately, then every 80 ms a carriage
return followed by the same text with the next frame. Frames, in order and
cycling: `⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏`.

`Finish(success)` and `FinishSkipped()` stop the background writer, wait for
it, and then write: carriage return, a run of spaces of length
`len(message) + 20` (byte length), carriage return, then
`  ✓ <message>`, `  ✗ <message>` or `  -- <message>` and a newline. After the
call returns nothing more is written. The first frame is always written, even
when the spinner is finished immediately. Writes are never concurrent with
each other.

A spinner must be finished exactly once; a second finish panics, and one
never finished keeps its goroutine.

### 3.6 `enumerateFilesInDir(dir, excludeDirNames, diagnostics...)` (test-only)

Lists files below `dir` (cleaned), walking in lexical order:

- regular files are included;
- a symlink to a file is included (as the link's path); a symlink to a
  directory and a broken symlink are skipped;
- a directory other than the root whose **lower-cased** base name is a true
  key of `excludeDirNames` is skipped with its whole subtree, at any depth,
  with the "excluding directory" diagnostics line. A file with such a name is
  not excluded. The root is never excluded;
- an unreadable entry, including a missing root, is a "skipping unreadable
  path" diagnostics line and the walk continues.

Diagnostics go to the first non-nil writer given, or nowhere. The error
result is nil in all of these cases.

## 4. Data formats

The snapshot directory and `manifest.json` are those of `internal/backup`
(`docs/specs/go/backup.md`). This package adds, on the manifest:

```json
{
  "id": "upgrade-20260302T101112Z",
  "source": "upgrade",
  "description": "pre-upgrade snapshot",
  "created_by_version": "5.3.0"
}
```

(other members as written by the snapshotter).

## 5. Tests and file placement

Existing internal tests: `executor_test.go`, `strategy_test.go` (with
`TestMain`), `nonbrew_test.go`, `symlink_test.go`, `spinner_test.go`,
`shared_asset_deployment_test.go`, `lsh_manual_test.go`.

Added: `upgrade_contract_test.go` (**internal** package `upgrade`, 15 tests).
It is internal because the install, lookup and snapshot steps are unexported
variables. Each test uses a temporary `HOME`, restores `PATH`, and replaces
the install functions, so nothing is downloaded and no real tool runs.

### Not pinned by a test

- The default bodies of `engramDownloadFn` and `engramBetaInstallFn` (real
  download or `go install`).
- The two warning lines on standard error and the `log` line for a prune
  failure.
- `ExitRequested` being true (no strategy can produce it).
- `backup: default agent registry unavailable`,
  `backup: skipping Claude module paths` and
  `backup: skipping embedded path` (need a broken registry or asset tree).
- The exact 80 ms cadence (only "advances through the first frames within
  300 ms" is pinned).
- Finishing a spinner twice.

## 6. Defects and oddities (pinned as-is)

1. **The package imports `internal/cli`** for the channel resolver, against
   its own stated import boundary.
2. **`binary` always means "install engram"**: a second tool registered with
   the binary method would get engram installed in its name.
3. **Hints and URLs point at upstream** (`Gentleman-Programming`).
4. **The unknown-status row of the report has no line break**, so it eats the
   blank line that separates the rows from the summary.
5. **The title underline is seven characters** for both titles.
6. **An empty report hides the backup id and warning.**
7. **A snapshot whose metadata rewrite failed still reports its id**, and the
   spinner shows it as skipped while the warning says it was created.
8. **Pruning runs even when the snapshot failed**, and can then remove an
   older backup without having added a new one.
9. **Two runs in the same second share a snapshot directory name.**
10. **`enumerateFilesInDir` is documented by its history as returning an
    error for a missing directory but returns nil**, and is unreachable from
    non-test code, as are `backupExcludeSubdirs` and `execCommand`.
11. **The context is ignored**: a started install cannot be cancelled.
12. **The spinner's clearing run is sized in bytes**, so messages with
    multi-byte characters (every "Upgrading" line has an arrow) clear two
    columns too many.
13. **The upgrade mutates the process `PATH`** as a side effect of a
    successful install.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/nonbrew_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/system/nonbrew_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/update/lsh_manual_test.go` | deleted; covered by `internal/update/update_contract_test.go` |
| `internal/update/upgrade/lsh_manual_test.go` | deleted; covered by `internal/update/upgrade/upgrade_contract_test.go` |
| `internal/update/upgrade/nonbrew_test.go` | deleted; covered by `internal/update/upgrade/upgrade_contract_test.go` |
| `internal/update/upgrade/shared_asset_deployment_test.go` | deleted; covered by `internal/update/upgrade/upgrade_contract_test.go` |
| `internal/update/upgrade/spinner_test.go` | deleted; covered by `internal/update/upgrade/upgrade_contract_test.go` |
| `internal/update/upgrade/strategy_test.go` | deleted; covered by `internal/update/upgrade/upgrade_contract_test.go` |
| `internal/update/upgrade/symlink_test.go` | deleted; covered by `internal/update/upgrade/upgrade_contract_test.go` |
