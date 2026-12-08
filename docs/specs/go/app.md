# Package `internal/app` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/app`

Source files today: `app.go`, `help.go`, `isolation_env.go`,
`upgrade_args.go`, `version.go`. Package name `app`.

## 1. Purpose

The command dispatcher of the `lsh` binary. It owns almost no behavior of its
own: it decides **which** command runs, **in which order** the startup checks
happen, and wires the interactive TUI to the same operations the CLI uses.

1. `RunArgs` — parse the first argument, answer the commands that need no
   system detection, then validate the environment and platform, then
   dispatch `install`, `sync`, `update`, `upgrade`, `restore`, `doctor`, or
   start the TUI when there are no arguments.
2. Global help text and the version line.
3. `skill-registry refresh|list` argument handling and output.
4. `upgrade` argument parsing.
5. The closures the TUI calls to install, sync, upgrade, restore, uninstall
   and reset the review store, including persisting the user's selection.
6. `ListBackups` for the TUI's backup screen.
7. Version resolution for `cmd/lsh`.

Dependencies:

| Package | Used for |
|---|---|
| `internal/cli` | `AppVersion` (assigned), `ExitError`, `RunUninstall`, `RenderUninstallReport`, `RunCodeGraph`, `RunGuard`, `RunStatusline`, `RunSession`, `RunOrchestratorMode`, `RunReview`, `RunReviewMode`, `RunReviewConsent`, `PrintInstallHelp`, `PrintSyncHelp`, `RunRestore`, `PrepareInstall`, `PreparedInstall`, `RunPreparedInstall`, `RenderDryRun`, `RenderInstallManualActions`, `ResolveInstallProfile`, `RunSync`, `RenderSyncReport`, `PartialSyncError`, `RunDoctor`, `SetCommandOutputStreaming`, `ExecuteTUIInstall`, `StandaloneRestoreRoots`, `SyncFlags`, `BuildSyncSelection`, `RestorePersistedSelection`, `RunSyncWithSelection`, `DiscoverAgents`, `RunUninstallWithSelection`, `RunUninstallWithSelectionAndEngramScope` |
| `internal/update` | `CheckAll`, `CheckFiltered`, `RenderCLI`, `CheckFailures`, `HasCheckFailures`, `UpdateResult` |
| `internal/update/upgrade` | `AppVersion` (assigned), `Execute`, `ExecuteWithOptions`, `ExecuteOptions`, `NewSpinner`, `RenderUpgradeReport`, `UpgradeReport`, `UpgradeFailed` |
| `internal/system` | `EnsureCurrentOSSupported`, `Detect`, `EnsureSupportedPlatform`, `DetectionResult`, `PlatformProfile` |
| `internal/tui` | `NewModel` and the model's function fields, `UpgradeFunc`, `SyncFunc`, `SyncDetailedFunc`, `UninstallFunc`, `UninstallWithEngramScopeFunc` |
| `internal/backup` | `Manifest`, `ManifestFilename`, `ReadManifest`, `DeleteBackup`, `RenameBackup`, `TogglePin`, `RestoreService`, `BackupRootFn` (assigned) |
| `internal/state` | `Read`, `Write`, `WriteReconciled`, `InstallState`, `ClaudePhaseAssignmentState`, `BackupsDir`, `HomeEnv`, `ValidateHomeEnv` |
| `internal/statecoord` | `WithLock` |
| `internal/components/retired` | `MigrateLegacyPrefix` |
| `internal/components/engram` | `ValidateCallerBinary` |
| `internal/components/uninstall` | `Result` |
| `internal/skillregistry` | `RefreshSkip`, `SkipNone`, `EnsureATLIgnored`, `Regenerate`, `List`, `ScopeForPath` |
| `internal/reviewtransaction` | `SurveyReviewStore`, `ResetReviewStore`, `StoreResetRequest`, `StoreResetReport` |
| `internal/verify` | `RenderReport` |
| `internal/model`, `internal/planner`, `internal/pipeline` | selection, plan and execution types |
| `github.com/charmbracelet/bubbletea`, `github.com/mattn/go-isatty` | TUI program, terminal detection |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `cmd/lsh/main.go` | `DefaultVersion`, `ResolveVersion`, `Version` (assigned), `Run` |
| `internal/app/documented_invocation_test.go` (external test package) | `RunArgs` |

## 2. Exported API

```go
var Version = "dev"
const DefaultVersion = "1.0.2"

func Run() error
func RunArgs(args []string, stdout io.Writer) error
func ResolveVersion(ldflagsVersion string) string
func ListBackups() []backup.Manifest
```

Error messages built in this package (cause wrapped with `%w` where a cause
is shown):

| Message | From |
|---|---|
| `lsh requires both stdin and stdout to be terminals (TTYs); use --version, lsh update, or --help for non-interactive use` | `RunArgs` with no arguments outside a terminal |
| `migrate legacy gentle-ai install to lsh: <cause>` | startup migration |
| `usage: lsh orchestrator mode <full-delegation|status> [--json]` | `orchestrator` without `mode` |
| `usage: lsh skill-registry <refresh|list> [flags]` | `skill-registry` alone |
| `unknown skill-registry command "<arg>" (want refresh or list)` | `skill-registry <other>` |
| `--cwd requires a value` | `skill-registry refresh|list --cwd` as last argument |
| `unknown skill-registry refresh argument "<arg>"` | `skill-registry refresh` |
| `unknown skill-registry list argument "<arg>"` | `skill-registry list` |
| `resolve cwd: <cause>` | `skill-registry` |
| `resolve home directory: <cause>` | `skill-registry`, `upgrade` |
| `unsupported upgrade argument: "<arg>"` (wraps the sentinel in 2.1) | `upgrade` |
| `detect system: <cause>` | detection |
| `resolve user home directory: <cause>` | TUI start, TUI install |
| `read install state: <cause>` | TUI start |
| `unknown command "<arg>" — run 'lsh help' for available commands` (em dash U+2014) | dispatch |
| `update check failed for: <tool>, <tool>` | `update`, `upgrade` |
| `upgrade failed for "<tool>": <cause>` (one per failed tool, combined with `errors.Join`) | `upgrade` |
| `read persisted install state: <cause>` | TUI install |
| `persist install state: <cause>` | TUI install |
| `persist model assignments: <cause>` | TUI sync |
| `resolve workspace directory: <cause>` | TUI uninstall |

All arguments in quotes are printed with `%q`.

Messages written to standard error (not returned):

| Message | When |
|---|---|
| ``lsh: migrated the legacy gentle-ai install (<n> paths); run `lsh sync` to refresh managed assets`` + newline | the startup migration changed `n > 0` paths |
| the `Message` of a `*cli.ExitError`, plus newline | `Run`, when the message is not empty |

### 2.1 Unexported identifiers the package's own tests use (must exist, same shape)

Package-level variables tests **reassign** (each test restores the original):

| Variable | Type | Default | Contract |
|---|---|---|---|
| `updateCheckAll` | `func(ctx context.Context, currentVersion string, profile system.PlatformProfile) []update.UpdateResult` | `update.CheckAll` | The check `runUpdate` runs. |
| `updateCheckFiltered` | `func(ctx context.Context, currentVersion string, profile system.PlatformProfile, toolNames []string) []update.UpdateResult` | `update.CheckFiltered` | The check `runUpgrade` runs. |
| `upgradeExecute` | `func(ctx context.Context, results []update.UpdateResult, profile system.PlatformProfile, homeDir string, dryRun bool, progress ...io.Writer) upgrade.UpgradeReport` | `upgrade.Execute` | Used by the TUI upgrade closure, called without progress writers and with `dryRun == false`. |
| `upgradeExecuteWithOptions` | `func(ctx context.Context, results []update.UpdateResult, profile system.PlatformProfile, homeDir string, dryRun bool, options upgrade.ExecuteOptions) upgrade.UpgradeReport` | `upgrade.ExecuteWithOptions` | Used by `runUpgrade`. |
| `ensureCurrentOSSupported` | `func() error` | `system.EnsureCurrentOSSupported` | Platform gate. |
| `detectSystem` | `func(context.Context) (system.DetectionResult, error)` | `system.Detect` | System detection. |
| `runTUI` | `func(m tea.Model, opts ...tea.ProgramOption) (tea.Model, error)` | builds a Bubble Tea program from the model and options and runs it | TUI entry. |
| `appStateWriteReconciled` | `func(homeDir string, installState state.InstallState) error` | `state.WriteReconciled` | The state write of the TUI install. |
| `isattyFn` | `func(fd uintptr) bool` | true for a native terminal or a Cygwin/MSYS2 terminal | Terminal test for the no-argument gate. |
| `buildInfoReader` | `func() (*debug.BuildInfo, bool)` | `debug.ReadBuildInfo` | Used by `ResolveVersion`. |

`appUserHomeDir` (`func() (string, error)`, default `os.UserHomeDir`) exists
beside them and is used by the TUI install; no test reassigns it today.

Functions, types and values tests call or read directly:

| Identifier | Shape |
|---|---|
| `printHelp` | `func printHelp(w io.Writer, version string)` |
| `hasHelpFlag` | `func hasHelpFlag(args []string) bool` |
| `runSkillRegistryRefresh`, `runSkillRegistryList` | `func(args []string, stdout io.Writer) error` |
| `runUpdate` | `func runUpdate(ctx context.Context, currentVersion string, profile system.PlatformProfile, stdout io.Writer) error` |
| `runUpgrade` | `func runUpgrade(ctx context.Context, args upgradeArgs, detection system.DetectionResult, stdout io.Writer) error` |
| `upgradeArgs` | `struct { dryRun bool; noBackup bool; toolFilter []string }` (tests build it with keyed fields and compare the fields) |
| `parseUpgradeArgs` | `func parseUpgradeArgs(args []string) (upgradeArgs, error)` |
| `errUnsupportedUpgradeArgument` | `var errUnsupportedUpgradeArgument = errors.New("unsupported upgrade argument")`, matched with `errors.Is` |
| `tuiExecute` | `func tuiExecute(selection model.Selection, resolved planner.ResolvedPlan, detection system.DetectionResult, onProgress pipeline.ProgressFunc) pipeline.ExecutionResult` |
| `tuiUpgrade` | `func tuiUpgrade(profile system.PlatformProfile, homeDir string) tui.UpgradeFunc` |
| `tuiSync` | `func tuiSync(homeDir string) tui.SyncFunc` |
| `syncAgentIDs` | `func syncAgentIDs(homeDir string, overrides *model.SyncOverrides) []model.AgentID` |
| `applyOverrides` | `func applyOverrides(selection *model.Selection, overrides *model.SyncOverrides)` |
| `loadPersistedAssignments` | `func loadPersistedAssignments(homeDir string, selection *model.Selection)` |
| `persistAssignments` | `func persistAssignments(homeDir string, selection model.Selection) error` |
| `claudePhaseAssignmentsToState` | `func claudePhaseAssignmentsToState(m map[string]model.ClaudePhaseAssignment) map[string]state.ClaudePhaseAssignmentState` |
| `applyStateHome` | `func applyStateHome()` |

### 2.2 Source layout a test reads

`documented_invocation_test.go` opens the file **`app.go`** in this directory
and extracts the commands that need no system detection from its text: it
takes everything between the first occurrence of the comment text
`// Platform-independent commands` and the first later occurrence of
`ensureCurrentOSSupported(`, and collects every `case "<verb>"` label
(lower-case letters and hyphens) in between. So:

- the dispatcher must live in a file named `app.go`;
- that comment must precede a `switch` whose `case` labels are string
  literals naming exactly the commands of section 3.3;
- the first call `ensureCurrentOSSupported(` in the file must come after
  that switch;
- no other `case "<lower-case-word>"` label may sit between the two anchors
  unless it is such a command. Labels starting with `-` (`"--version"`) are
  ignored by the extraction.

### 2.3 Names declared by test files (do not reuse in non-test code)

Internal package (`app`): `setupMockHome`, every name starting with `k9`
(the helpers of the end-to-end unit K9, such as `k9Swap`, `k9Run`,
`k9BuildCandidate`, `k9GateSchema` and `k9Envelope`),
`runInstallForParity`, `registryCommandResult`, `registryCommand`,
`assertRegistryCommand`, `registryFixture`, `registryRead`, `registryRow`,
`registryList`, `setFakeHome`, `filesystemRoot`, `writeSkillFile`,
`holdCanonicalInstallStateLock`, `envContains`, `equalUpgradeArgs`, `renderUpgradeReportForTest`, and
`TestMain` (which points `HOME` at a temporary directory for the whole test
binary).

External package (`app_test`): `componentPackages`,
`architectureComponentTree`, `diffPackages`, `repositoryMapReferences`,
`componentRef`, `retiredDocTerms`, `retirementNote`, `historicalBanner`,
`livingDocs`, `isHistoricalDoc`, `documentedInvocation`,
`inlineInvocationRegexp`, `extractInvocations`,
`collectDocumentedInvocations`, `collectInstalledPromptInvocations`,
`placeholderRegexp`, `optionalWordRegexp`,
`documentedRuntimeAgentIDPlaceholder`, `documentedRuntimeAgentID`,
`wordNeedsShell`, `platformIndependentVerbs`,
`documentedInvocationExecutionExclusions`, `invocationTier`,
`classifyWords`, `isParseRejection`, `nonRetryableStop`,
`findNonRetryableStop`, `newDocumentedInvocationSandbox`,
`registrySurfaceViolation`, `documentedInvocationKnownFailures`,
`rawAgentBindingRegexp`, `agentFlagValues`, `goldenOwners`, and everything
prefixed `contract` in `app_contract_test.go`.

`.deadcode-baseline.txt` names nothing in this package.

## 3. Behavior

### 3.1 `Run`

`Run()` calls `RunArgs(os.Args[1:], os.Stdout)`.

- When the returned error is (or wraps) a `*cli.ExitError`: print its
  `Message` and a newline to standard error when the message is not empty,
  then end the process with `os.Exit(exit.Code)`. `Run` does not return.
- Otherwise return the error (nil on success). Printing it is the caller's
  job (`cmd/lsh`).

### 3.2 `RunArgs`: startup order

The order below is contract; each step can end the call.

1. **Terminal gate.** No arguments and standard input or standard output is
   not a terminal (`isattyFn` on the two file descriptors) → the
   "requires both stdin and stdout" error. Nothing else has happened yet.
2. **Version propagation.** `cli.AppVersion = Version` and
   `upgrade.AppVersion = Version`.
3. **Legacy migration.** When `os.UserHomeDir()` succeeds, call
   `retired.MigrateLegacyPrefix(home)`. An error ends **every** command,
   including `version` and `help`, with
   `migrate legacy gentle-ai install to lsh: <cause>`. When it changed at
   least one path, print the notice of section 2 to standard error and go on.
   (That function does nothing when `LSH_HOME` is set.) A home directory that
   cannot be resolved skips this step silently.
4. **Commands that need no detection** (3.3).
5. **Upgrade arguments.** For `upgrade`, parse `args[1:]` (3.6); an error is
   returned here, before any environment or platform check.
6. **Isolation variables.** `state.ValidateHomeEnv()`, then
   `engram.ValidateCallerBinary()`; the first error is returned as is (for
   example `LSH_HOME must be an absolute path, got "rel"`). Then, when
   `LSH_HOME` is not empty, set `backup.BackupRootFn` to a function returning
   `state.BackupsDir("")` and nil, so backup deletion checks follow the
   isolated state folder.
7. **Platform gate.** `ensureCurrentOSSupported()`; its error is returned.
8. **Detection.** `detectSystem(context.Background())`; an error becomes
   `detect system: <cause>`. A result whose `System.Supported` is false
   returns `system.EnsureSupportedPlatform(result.System.Profile)`.
9. **Install preflight.** For `install`, `cli.PrepareInstall(args[1:], result)`;
   its error is returned before anything is written.
10. **No arguments → TUI** (3.8). **Otherwise dispatch** (3.4).

The install profile (`cli.ResolveInstallProfile(result)`) is computed at most
once per call and only when a branch needs it.

### 3.3 Commands answered before detection

Only `args[0]` selects the command; later arguments are ignored unless
stated.

| `args[0]` | Behavior |
|---|---|
| `version`, `--version`, `-v` | Write `lsh <Version>` and a newline to `stdout`; nil. |
| `help`, `--help`, `-h` | Write the global help (4.1) with `Version`; nil. |
| `uninstall` | `cli.RunUninstall(args[1:], stdout)`; when the result's manifest has a non-empty `ID`, write `cli.RenderUninstallReport(result)` and a newline to `stdout` (also when the command failed); return the command's error. |
| `skill-registry` | 3.5. |
| `codegraph` | `cli.RunCodeGraph(args[1:], stdout)`. |
| `guard` | `cli.RunGuard(args[1:], stdout)`. |
| `statusline` | `cli.RunStatusline(args[1:], stdout)`. |
| `session` | `cli.RunSession(args[1:], stdout)`. |
| `orchestrator` | `args[1] == "mode"` → `cli.RunOrchestratorMode(args[2:], stdout)`; anything else, or no second argument → the usage error. |
| `review` | `args[1] == "mode"` → `cli.RunReviewMode(args[2:], stdout)`; `args[1] == "consent"` → `cli.RunReviewConsent(args[2:], stdout)`; otherwise `cli.RunReview(args[1:], stdout)`. The first two are routed here so they stay reachable when review itself is switched off. |
| `install` | Only when a help flag is among `args[1:]`: `cli.PrintInstallHelp(stdout)`; nil. Otherwise falls through to the full startup. |
| `sync` | Only with a help flag: `cli.PrintSyncHelp(stdout)`; nil. Otherwise falls through. |
| `restore` | Only with a help flag: `cli.RunRestore([]string{"--help"}, stdout)`. Otherwise falls through. |

A **help flag** is any argument equal to `--help`, `-help`, `-h` or `--h`,
anywhere in the list. `help`, `--helpful`, `-H` and an empty list are not.

### 3.4 Commands dispatched after detection

| `args[0]` | Behavior |
|---|---|
| `update` | `results = updateCheckAll(ctx, Version, profile)`; write `update.RenderCLI(results)`; return the check error (3.7). |
| `upgrade` | 3.6 with the arguments parsed in step 5. |
| `install` | `cli.RunPreparedInstall(prepared, result)`; error returned as is. A dry run writes `cli.RenderDryRun(installResult)` and a newline. A real run writes `verify.RenderReport(installResult.Verify)` then `cli.RenderInstallManualActions(installResult)`, with no added newline. |
| `sync` | `cli.RunSync(args[1:])`. An error that is not a `*cli.PartialSyncError` is returned with nothing printed. Otherwise write `cli.RenderSyncReport(result)` and a newline, then return the error (nil, or the partial error so the exit status is non-zero). |
| `restore` | `cli.RunRestore(args[1:], stdout)`. |
| `doctor` | `cli.RunDoctor(context.Background(), stdout)`. |
| anything else | `unknown command "<arg>" — run 'lsh help' for available commands`. |

An unknown command is therefore reported only after the environment,
platform and detection steps succeeded.

### 3.5 `skill-registry`

`skill-registry` with no further argument → the usage error; a first argument
other than `refresh` or `list` (case-sensitive; `--help` included) → the
"unknown skill-registry command" error.

Both subcommands scan their arguments left to right and stop at the first
problem; `--cwd` consumes the next argument.

**Directories.** The working directory is the `--cwd` value, or the process
working directory when the flag is absent or empty; it is made absolute
(`filepath.Abs`), so `--cwd .` and no flag mean the same project. The home
directory is `os.UserHomeDir()`.

**`refresh`** — flags: `--force` / `-f`, `--quiet` / `-q`, `--no-gitignore`,
`--cwd <dir>`. Anything else →
`unknown skill-registry refresh argument "<arg>"`.

1. `reason = skillregistry.RefreshSkip(cwd, home)`. When it is not
   `SkipNone`, nothing is created and the call succeeds; unless `--quiet`,
   write one line:

   ```text
   Skill registry refresh skipped (<reason>): <cwd> is not a project root; run it from a project directory (one containing .git or .atl), or create the project first.
   ```

   Reasons today: `filesystem-root`, `home-directory`, `no-project-marker`.
2. Unless `--no-gitignore`: `skillregistry.EnsureATLIgnored(cwd)`; its error
   is returned.
3. `skillregistry.Regenerate(cwd, home, force)`; its error is returned.
4. Unless `--quiet`, write one line:
   - regenerated: `Skill registry refreshed (<count> skills): <registry path>`;
   - not regenerated: `Skill registry up to date (<reason>): <registry path>`.

**`list`** — flags: `--json`, `--cwd <dir>`. Anything else →
`unknown skill-registry list argument "<arg>"`. Never writes a file.

- Entries come from `skillregistry.List(cwd, home)`, in the order it returns
  them.
- Plain output: one line per entry, `<name>`, tab, `<scope>`, tab, `<path>`,
  newline, where scope is `skillregistry.ScopeForPath(cwd, path)`. With no
  entries: `No skills found.` and a newline.
- `--json`: a JSON array indented by two spaces followed by a newline; each
  element has the members `name`, `scope`, `description`, `path`, in that
  order. With no entries the output is `[]` and a newline (never `null`).

```json
[
  {
    "name": "contract-skill",
    "scope": "project",
    "description": "a skill for the contract test",
    "path": "/work/project/skills/contract-skill/SKILL.md"
  }
]
```

### 3.6 `upgrade`

**Argument parsing** (`parseUpgradeArgs`), one left-to-right pass:

- `--` (exactly) ends option recognition; every later argument, including
  ones starting with a dash, is a tool filter;
- before it: `--dry-run` or `-n` sets `dryRun`; `--no-backup` sets
  `noBackup`; any other argument starting with `-` (including `-`, `--help`
  and `-h`) → the zero value and
  `unsupported upgrade argument: "<arg>"` wrapping
  `errUnsupportedUpgradeArgument`; an argument without a leading dash is a
  tool filter;
- filters keep their order and are not validated or deduplicated; with none,
  `toolFilter` is nil.

| Arguments | `dryRun` | `noBackup` | `toolFilter` |
|---|---|---|---|
| none | false | false | nil |
| `--dry-run engram` | true | false | `[engram]` |
| `engram -n --no-backup` | true | true | `[engram]` |
| `-- --dry-run -x` | false | false | `[--dry-run -x]` |
| `engram --yes` | error naming `"--yes"` | | |

**Execution** (`runUpgrade`), after detection:

1. Home directory from `os.UserHomeDir()` (`resolve home directory: ...`).
2. Profile = `cli.ResolveInstallProfile(detection)`.
3. Start `upgrade.NewSpinner(stdout, "Checking for updates")`; run
   `updateCheckFiltered(ctx, Version, profile, toolFilter)` exactly once;
   finish the spinner with success = no check failures.
4. When any check failed, write `update.RenderCLI(results)`.
5. When the check error (3.7) is not nil, return it; nothing is executed.
6. `report = upgradeExecuteWithOptions(ctx, results, profile, homeDir, dryRun, upgrade.ExecuteOptions{Progress: stdout, BackupDiagnostics: stdout, SkipBackup: noBackup})`,
   exactly once.
7. Write `upgrade.RenderUpgradeReport(report)`.
8. Return the join of `upgrade failed for "<tool>": <cause>` for every result
   whose status is `upgrade.UpgradeFailed` and whose error is not nil; nil
   when there is none. Skipped and manual results are not errors.

The parsed arguments are used as they are; the raw argument list is never
looked at again.

### 3.7 Check error

Given update results, with `failed = update.CheckFailures(results)`:

- no failures → nil;
- some but not all results failed → nil (a failed tool does not invalidate
  the others);
- every result failed (and there is at least one) →
  `update check failed for: <names joined by ", ">`.

### 3.8 TUI start

Reached with no arguments after steps 1–9.

1. Home directory (`resolve user home directory: ...`).
2. `state.Read(home)`: a missing file is fine (zero state); any other error →
   `read install state: <cause>` and the TUI does not start.
3. Build `tui.NewModel(result, Version, installedState)` and set:

   | Field | Value |
   |---|---|
   | `ExecuteFn` | the TUI install (3.9) |
   | `RestoreFn` | restore with `cli.StandaloneRestoreRoots(manifest)` as the roots of a `backup.RestoreService`; a roots error is returned as is |
   | `DeleteBackupFn`, `RenameBackupFn`, `TogglePinFn` | `backup.DeleteBackup`, `backup.RenameBackup`, `backup.TogglePin` |
   | `ListBackupsFn` | `ListBackups` |
   | `Backups` | `ListBackups()` at start |
   | `UpgradeFn` | `upgradeExecute(ctx, results, profile, home, false)` |
   | `SyncFn` | TUI sync (3.10), files and error only |
   | `SyncDetailedFn` | TUI sync (3.10) with manual actions |
   | `UninstallFn` | `cli.RunUninstallWithSelection(home, <working directory>, agents, components)` |
   | `UninstallWithEngramScopeFn` | `cli.RunUninstallWithSelectionAndEngramScope(home, <working directory>, agents, components, scope)` |
   | `ReviewStoreResetSurveyFn` | `reviewtransaction.SurveyReviewStore(ctx, <working directory>, StoreResetRequest{})` |
   | `ReviewStoreResetFn` | `reviewtransaction.ResetReviewStore(ctx, <working directory>, StoreResetRequest{})` |

   The working directory is read **when the closure is called**, not when it
   is built; failing to read it is `resolve workspace directory: <cause>` for
   the uninstall closures and the bare error for the review store closures.
   The reset request is always the zero value: the TUI never includes
   in-flight or adapter reviews.
4. `runTUI(model, tea.WithAltScreen())`; its error is returned, the final
   model is discarded.

### 3.9 TUI install (`tuiExecute`)

1. Turn command output streaming off (`cli.SetCommandOutputStreaming(false)`)
   and restore the previous setting when done.
2. Home directory from `appUserHomeDir()`; failure → a result whose `Err` is
   `resolve user home directory: <cause>`.
3. Profile from `cli.ResolveInstallProfile(detection)`; set
   `resolved.PlatformDecision = planner.PlatformDecisionFromProfile(profile)`.
4. `cli.ExecuteTUIInstall(home, selection, resolved, profile, onProgress)`
   returns the execution result and an orchestrator; when the orchestrator is
   not nil its `Finish()` runs at the very end.
5. When the execution succeeded, persist the selection under
   `statecoord.WithLock(home, ...)`:
   - read the state; a missing file is a zero state; another read error is
     `read persisted install state: <cause>`;
   - set `InstalledAgents` (the selection's agent ids as strings, in order),
     `CommunityTools` (ids as strings; nil stays nil),
     `CommunityToolsConfigured = true`, `ClaudePhaseAssignments` (valid
     entries only, 3.11), `ClaudeModelAssignments` (the legacy aliases as
     strings, but nil when there is any phase assignment), `Persona`, and
     call `installState.SetSelection(selection)`; every other field of the
     state read is kept;
   - write with `appStateWriteReconciled`; failure →
     `persist install state: <cause>`.
6. When persisting failed: the result's `Err` becomes that error, the
   orchestrator (when present) rolls the install back with
   `Rollback(execResult)`, and a rollback error is joined to it.

### 3.10 TUI sync

Agents (`syncAgentIDs`): when the overrides are nil or name no target agents,
`cli.DiscoverAgents(home)`; otherwise the overrides' target agents in order,
with empty ids and repeats dropped.

Then:

1. `selection = cli.BuildSyncSelection(cli.SyncFlags{}, agents)`.
2. Load persisted choices (`loadPersistedAssignments`): when the state can be
   read, apply `cli.RestorePersistedSelection(&selection, state, cli.SyncFlags{})`;
   then, if the selection has no phase assignments and the state has some,
   take the state's **valid** ones; then, if the selection has neither kind
   and the state has legacy aliases, take those. An unreadable state changes
   nothing.
3. Apply overrides (`applyOverrides`; nil is a no-op): a non-nil legacy map
   replaces the selection's; a non-nil phase map replaces the selection's and
   **clears** the legacy map; a non-empty `SDDMode` and a non-nil `StrictTDD`
   replace theirs.
4. `cli.RunSyncWithSelection(home, selection)`. An error that is not a
   `*cli.PartialSyncError` → nil files, nil actions and the error.
5. Persist the assignments used (`persistAssignments`); failure → nil, nil
   and `persist model assignments: <cause>`.
6. Return the changed files, the manual actions and the error from step 4.

`SyncFn` returns the files and that error (a partial sync is an error here).
`SyncDetailedFn` turns a partial sync into success: each skipped agent's
`Action()` text is appended to the manual actions and the error is nil.

`persistAssignments(home, selection)`:

- both maps nil → nothing is read or written;
- otherwise, under the install-state lock: read the state; a missing file
  starts from a zero state; **any other read error returns nil without
  writing** (an unreadable state is never overwritten);
- legacy map non-nil → stored as strings, or cleared when empty;
- phase map non-nil → stored (valid entries) or cleared when empty, and the
  legacy map in the state is cleared in both cases;
- write with `state.Write`. All other state fields are kept.

### 3.11 Assignment conversion

`claudePhaseAssignmentsToState(m)`: nil for an empty or nil map; otherwise a
map with one `{Model, Effort}` string pair per **valid** assignment
(`model.ClaudePhaseAssignment.Valid()`); invalid entries are dropped, so the
result can be an empty non-nil map.

### 3.12 `ListBackups`

1. Home from `os.UserHomeDir()`; failure → nil.
2. Read the directory `state.BackupsDir(home)` (`<home>/.lsh/backups`, or
   `<LSH_HOME>/backups` when that variable is set); failure, including a
   missing directory → nil.
3. For each **directory** entry, read
   `<entry>/manifest.json` (`backup.ManifestFilename`) with
   `backup.ReadManifest`; entries that are not directories, lack the file or
   fail to parse are skipped silently. Only one level is scanned.
4. Return the manifests sorted by `CreatedAt`, newest first. An existing but
   empty directory gives an empty, non-nil slice.

### 3.13 `ResolveVersion`

- Any argument other than the exact string `dev` is returned unchanged
  (including the empty string, `v1.2.3` with its `v`, and `(devel)`).
- `dev` → ask `buildInfoReader()`: not available → `dev`; main module
  version empty or `(devel)` → `dev`; otherwise that version with one leading
  `v` removed (`v1.8.3` → `1.8.3`).

## 4. Text formats

### 4.1 Global help

`printHelp(w, version)` writes exactly this text, with `<version>` replaced
by the argument. The first line contains an em dash (U+2014). There is no
trailing blank line after the last line. The contract test pins the SHA-256
of the output for the version `9.8.7-contract`
(`a49cdc8426ea5729d178c9121d086877c9b178ed821a444dd7c1ab2b259933d5`).

```text
lsh — leash: a managed Claude Code setup (<version>)

USAGE
  lsh                     Launch interactive TUI
  lsh <command> [flags]

COMMANDS
  install      Configure AI coding agents on this machine
  uninstall    Remove lsh managed files from this machine
  sync         Sync agent configs and skills to current version
  codegraph init --cwd <project-root>
               Initialize a project's CodeGraph index; codegraph [init] --help shows local help
  skill-registry refresh [--force] [--quiet] [--no-gitignore] [--cwd <project>]
               Rescan disk skills and update the shared index only when bytes change
  skill-registry list [--json] [--cwd <project>]
               List the same disk skill winners without writing
  guard pre-tool
               Claude Code PreToolUse safety and ODD admission hook: reads the hook JSON
               on stdin, prints a deny or ask decision or nothing (asks before a Write/Edit/MultiEdit
               that guts a feature document in lsh/tasks or odd/tasks); installed by 'install' and 'sync'
  guard post-tool
               Claude Code PostToolUse hook: exploration budget, context backstop, context-tier warnings
               (35% and 25% remaining, from the statusline bridge) and
               commit-slice notices as additional context (primary session only), plus an advisory
               injection scan of Read, WebFetch and WebSearch content (all sessions, never blocks)
  guard prompt
               Claude Code UserPromptSubmit hook: resets the per-turn budget and adds the
               receipt-driven development status line
  guard floor [--cwd <repo>] [--base-ref <ref>] [--json]
               Read-only detector of weakened checks in the working-tree diff against the base ref
               (skipped or deleted tests, removed assertions, silenced linters, unfinished stand-ins);
               exit 0 clean, 1 findings, 2 could not run
  statusline --segment
               Prints one statusline segment (ODD phase, receipt-driven mode, session cost) from Claude
               Code's statusLine JSON on stdin; append it to your own statusline script
  session start
               Claude Code SessionStart hook: creates a private per-session TMPDIR, sweeps scratch of
               ended sessions and adds the project skill registry and the open ODD features as context; after a compaction
               it resets the context-tier warnings; installed by 'install' and 'sync'
  session end
               Claude Code SessionEnd hook: removes the session's scratch directory
  review start [--cwd <repo>] [--base-ref <ref>] [--focus <risk|resilience|readability|reliability>] [--locale <en|es>]
  review capture-result --lineage <id> --target <id> --lens <lens> --order <n> --input <review.json>
               Admit one reviewer result; the final capture closes and burns its review
  review capture-correction-plan --lineage <id> --target <id> --expected-revision <rev> --request-hash <hash> --correction-lines <n>
               Capture the positive bounded correction forecast before editing
  review capture-refuter --lineage <id> --target <id> --expected-revision <rev> --input <refuter.json>
               Admit the provider-bound refuter result when STATUS requests it
  review capture-validation --lineage <id> --target <id> --expected-revision <rev> --request-hash <hash> --input <validator.json>
               Admit targeted validator evidence; a passing capture closes and burns its review
  review inspect-candidate --repository-context <handle> --expected-revision <rev> --lineage <id> --target <id> --lens <lens> --order <n> --operation <operation>
               Read one bounded immutable candidate view through provider authority
  review validate --gate <gate> [--cwd <repo>]
               Validate delivery-gate syntax; ordinary repository policy decides delivery
  review status [--cwd <repo>]
               Read-only inventory of compact-v2 authority
  review repair --preflight [--cwd <repo>]
               Classify the complete authority inventory before provider-owned repair
  review consent <status|revoke> [--cwd <repo>]
               Report or revoke the remembered 'Review and allow this session' answer;
               revoke clears it for every session in this repository
  review mode <enable|disable|status> [--cwd <repo>] [--scope <global|clone>]
               User-owned kill switch; off wins, no clone inherits an override,
               status never mutates, and re-enabling applies to future candidates only
               'review start' asks per candidate before a review that would do work;
               accepting covers that candidate only, unless you choose 'Review and allow this
               session', which remembers the answer for the current Claude Code session and repository,
               'not now' applies to that candidate only and persists nothing, turning reviews
               off for good needs a deliberate 'lsh review mode disable', and a session
               without a terminal reviews the change and says so instead of asking

  orchestrator mode <full-delegation|status> [--json]
               Show or confirm the Claude orchestrator workflow; full delegation is the only
               mode and sends every repository edit to a writer. Setting it runs sync to
               re-render the guidance

  update       Check for available updates
  upgrade      Apply updates to managed tools
  restore      Restore a config backup
  doctor       Run ecosystem health diagnostics (bounded tool version probes)
  version      Print version

FLAGS
  --help, -h    Show global help; every review subcommand also supports help

Run 'lsh help' for this message.
Documentation: https://github.com/Gentleman-Programming/gentle-ai
```

Existing tests additionally require that the help never mentions retired
commands (see `help_test.go` for the lists) and that the `COMMANDS` heading
starts at column 0.

## 5. Tests and file placement

Existing tests: 21 files. Internal-package tests drive `RunArgs` through the
variables of 2.1 and cover dispatch, the TTY gate, update and upgrade flows,
the TUI closures, state persistence under the lock, and `skill-registry`
through a child process. Three external tests (`docs_inventory_test.go`,
`docs_retired_terms_test.go`, `documented_provenance_test.go`) scan the
repository's documentation, and `documented_invocation_test.go` runs every
documented `lsh ...` invocation in process; they are sensitive to changes
under `docs/`, including these specifications.

Added: `app_contract_test.go` (external package `app_test`, 10 tests),
limited to what the exported API reaches without the injection variables:
version and help output, usage errors, the order of the upgrade-argument,
isolation and migration steps, the no-argument refusal, `skill-registry`
output, and `ListBackups`.

### Not pinned by the contract test

- Everything after system detection (unknown command, `install`, `sync`,
  `update`, `upgrade` execution, `restore`, `doctor`) and the TUI wiring:
  they need `detectSystem`, `ensureCurrentOSSupported` or `runTUI` replaced,
  which only the internal tests can do. The existing internal tests cover
  them.
- `Run`'s exit-code handling: it ends the process; `cmd/lsh`'s contract test
  covers it through a child process.
- `resolve cwd`, `resolve home directory` and `resolve workspace directory`
  failures: they need a deleted working directory or an unset home.
- `ResolveVersion("dev")` against real build information: the existing
  internal test covers it through `buildInfoReader`.

## 6. Defects and oddities (pinned as-is)

1. **A failed legacy migration blocks every command**, including `version`
   and `help`, until the damaged legacy file is fixed or `LSH_HOME` is set.
2. **The help text's documentation link points at the upstream project**
   (`https://github.com/Gentleman-Programming/gentle-ai`), not at this fork.
3. **`upgrade --help` is an error** (`unsupported upgrade argument: "--help"`)
   while `install`, `sync` and `restore` answer `--help`.
4. **`skill-registry --help` and `skill-registry refresh --help` are errors**
   too, and `orchestrator --help` is the usage error.
5. **`help` and `version` ignore extra arguments** (`lsh help install` prints
   the global help).
6. **An unknown command is reported only after the environment and platform
   checks**, so on an unsupported platform or with a bad `LSH_HOME` a typo
   reports that problem instead.
7. **The legacy migration runs before the isolation variables are
   validated**, and on every invocation of every command.
8. **`ListBackups` hides every failure**: an unreadable backups directory and
   a corrupt manifest both look like "no backup".
9. **`ListBackups` sorts with a hand-written quadratic exchange sort**; the
   order of manifests with equal creation times is whatever that produces
   from directory order.
10. **`persistAssignments` silently skips the write when the state file is
    unreadable**, reporting success.
11. **`SyncFn` and `SyncDetailedFn` disagree on a partial sync**: the first
    reports it as an error, the second as success with manual actions.
12. **`uninstall` prints its report even when it failed**, as long as a
    backup manifest was created.
13. **`isolation` side effect is global**: with `LSH_HOME` set, `RunArgs`
    reassigns `backup.BackupRootFn` for the rest of the process.
14. **`Version` starts as `dev`** and is only correct after `cmd/lsh` assigns
    it; `RunArgs` copies it into two other packages' variables on each call.
15. **`appUserHomeDir` is an injection point nothing uses.**

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/docs_inventory_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/app/app_contract_test.go`, `internal/app/app_regression_test.go`, `internal/app/backup_restore_dispatch_test.go`, `internal/app/command_dispatch_test.go` and 13 more in `internal/app/` |
| `internal/app/documented_provenance_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/app/app_contract_test.go`, `internal/app/app_regression_test.go`, `internal/app/backup_restore_dispatch_test.go`, `internal/app/command_dispatch_test.go` and 13 more in `internal/app/` |
| `internal/app/help_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
