# Package `internal/cli`, unit C1 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags): `run.go`, `dryrun.go`,
`channel.go`, `install.go`. The rest of the package is not part of the unit
and must keep compiling against it; section 7 lists what it and the tests
rely on. Unit C2 (`sync.go`, `orchestrator_mode.go`, `install_state_lock.go`,
`scope.go`, `validate.go`, `retired_cleanup.go`, see `cli-c2.md`) reuses most
of this unit's steps and helpers, and this unit uses C2's scope, input
validation, lock and retired-cleanup steps; 7.1 and 7.2 list that mutual
seam explicitly.

## 1. Purpose

| Part | Entry points | What it does |
|---|---|---|
| `lsh install [flags]` | `ParseInstallFlags`, `PrintInstallHelp`, `PrepareInstall`, `RunPreparedInstall`, `RenderDryRun`, `RenderInstallManualActions` | validates the flags, then installs or previews the managed assets (persona, Engram, permissions, skills, native review agents, routing guidance, CodeGraph) with a backup, rollback, verification and the persisted install state |
| TUI install | `ExecuteTUIInstall`, `ResolveInstallProfile`, `SetCommandOutputStreaming` | the same pipeline for the TUI, with progress events and no state persistence |
| release channel | `InstallChannel`, `ResolveInstallChannel` | `stable` / `beta` (also used by `internal/update/upgrade`) |
| shared machinery | the step types, `runtimeState`, backup-target and path helpers, the test seams | used by sync (unit C2) |

`internal/app` dispatch for `install`: `PrepareInstall(args after the verb,
detection)` runs before anything else (an error is returned as is); then
`RunPreparedInstall`; on error it returns the error; on a dry run it prints
`RenderDryRun(result)` and a newline; otherwise it prints
`verify.RenderReport(result.Verify)` and `RenderInstallManualActions(result)`.
`install --help` prints `PrintInstallHelp`.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/planner` | `NewResolver(MVPGraph()).Resolve`, `ResolvedPlan` (`Agents`, `UnsupportedAgents`, `OrderedComponents`, `AddedDependencies`, `PlatformDecision`), `PlatformDecisionFromProfile`, `BuildReviewPayload`, `ReviewPayload.PlatformDecision` |
| `internal/pipeline` | `Step`, `StagePlan`, `ExecutionResult`, `ProgressFunc`, `NewOrchestrator`, `DefaultRollbackPolicy`, `WithFailurePolicy(ContinueOnError)`, `WithProgressFunc`, `WithTerminalCleanup`, `Orchestrator.Execute/Rollback` |
| `internal/backup` | `Snapshotter`, `NewSnapshotter`, `Manifest` (`RootDir`, `Entries[].OriginalPath`, `Pinned`, `Source`, `Description`, `CreatedByVersion`), `ComputeChecksum`, `DuplicateManifest`, `WriteManifest`, `ReadManifest`, `ManifestFilename`, `DeleteBackup`, `Prune`, `DefaultRetentionCount`, `RestoreService{Roots}.Restore`, `BackupSourceInstall` |
| `internal/verify` | `Check` (`Soft`), `RunChecks`, `BuildReport`, `Report`, `RenderReport`, `ReadyMessage`, `ReadyMessageForCommands`, `VerificationIssuesMessage`, `VerificationIssuesMessageForCommand` |
| `internal/state` | `Read`, `WriteReconciled`, `BackupsDir`, `InstallState` (`SetSelection`, `DropRetiredComponents`), `MergeAgents`, `ClaudePhaseAssignmentState` |
| `internal/agents`, `internal/agents/claude` | `NewAdapter`, `Adapter` (`Agent`, `MCPStrategy`, `MCPConfigPath`, `SystemPromptStrategy`, `SystemPromptFile`, `SupportsSystemPrompt`, `SupportsSkills`, `SkillsDir`, `SupportsOutputStyles`, `OutputStyleDir`, `SettingsPath`, `SubAgentsDir`); `UserConfigPath`, `RulePath`, `RuleEngram`, `RuleCommits` |
| `internal/components/engram` | `CallerBinary`, `ValidateCallerBinary`, `DownloadLatestBinary`, `VerifyVersion`, `VerifyVersionCommand`, `VerifyInstalled`, `ProbeProtocolFlag`, `ProbeProtocolFlagCommand`, `ParseSetupMode`, `ParseSetupStrict`, `SetupModeEnvVar`, `SetupStrictEnvVar`, `ShouldAttemptSetup`, `SetupAgentSlug`, `IsVerifiedSlimAdapter`, `InjectOptions`, `InjectWithOptions`, `InjectWorkspaceWithOptions` |
| `internal/components/persona` | `Inject`, `InjectForSync`, `InjectWorkspace`, `InjectForSyncWorkspace`, `ResourcePlanFor(...).OutputStylePaths` |
| `internal/components/permissions` | `Inject`, `TargetPath` |
| `internal/components/skills` | `Inject`, `DefaultSkills`, `DirectoryPaths`, `SupportFilePaths`, `RetiredSharedReferencePaths`, `SkillPathForAgent`, `IsSDDSkill` |
| `internal/components/reviewassets` | `NativeAgentsSupported`, `InstallNativeAgents`, `InstallOptions`, `InstallStatusLine`, `NativeAgentFileNames`, `OwnershipLedgerFilename`, `ThemesDir`, `ThemeFileNames`, `StatusLineSupported`, `StatusLineScriptPath`, `ReviewContractFor` |
| `internal/components/agentguidance` | `RoutingOptions`, `ReviewContractSource`, `InjectRoutingWithOptions`, `RoutingPathsWithOptions`, `ClaudeGlobalModulePaths`, `Result` |
| `internal/components/agenthooks` | `InstallRetainedClaudeHooks`, `RetireSkillRegistryHook` |
| `internal/components/communitytool` | `Install`, `InstallWithHome`, `InstallWithOptions`, `InstallOptions`, `RunnerFunc`, `DetectorFunc`, `Result`, `CodeGraphManagedPaths`, `CodeGraphGuidanceMarkdown` |
| `internal/components/retired` | `GGAPaths`, `Context7ConfigPath` |
| `internal/catalog` | `MVPSkills` |
| `internal/system` | `DetectionResult`, `DependencyReport`, `PlatformProfile`, `RenderDependencyReport`, `FormatMissingDepsMessage`, `AddToUserPath`, `EnsureCommandDir`, `EngramBinEnv`, `InstallHintForDep`, `IsHomebrewManagedPath`, `HomebrewManagedWarning` |
| standard library | `flag`, `os/exec`, `log` (non-fatal backup notices) |

## 2. Flags, help and channel

### 2.1 `InstallFlags` and `ParseInstallFlags(args)`

FlagSet `install`, `ContinueOnError`, output discarded:

| Flag | Field | Kind / usage |
|---|---|---|
| `-agent`, `-agents` | `Agents` | list, `comma-separated list` |
| `-component`, `-components` | `Components` | list |
| `-skill`, `-skills` | `Skills` | list |
| `-scope` | `Scope` | string, `install scope: global (default) or workspace — env: LSH_INSTALL_SCOPE` |
| `-channel` | `Channel` | string, `installChannelHelp` = `lsh channel: stable (default), beta, or nightly (alias for beta) — env: LSH_CHANNEL` |
| `-claude-orchestrator-modules` | `ClaudeOrchestratorModules` | bool, `global Claude only: install the orchestrator as a core plus on-demand modules` |
| `-force-community-tools` | `ForceCommunityTools` | bool, `reinstall the selected community tools at @latest and re-run their reconcile even when the installed CLI is current` |
| `-dry-run` | `DryRun` | bool, `preview plan without executing` |

`SDDMode` has no flag (always empty from the command line).

List flags (`registerListFlag(fs, name, *[]string)`, type `csvListFlag`):
every occurrence is split on commas, items trimmed, empty items dropped,
appended in order; aliases share the field. `String()` joins with commas
(empty for a nil target).

Errors, each with the zero `InstallFlags`: the flag package's own error text
unchanged (`flag provided but not defined: -bogus`, `flag: help requested`,
`invalid boolean value "maybe" for -dry-run: parse error`); a positional
argument: `unexpected install argument "<first>"`. No flag value is
validated here.

`ioDiscard` is a writer that accepts and drops everything.

### 2.2 `PrintInstallHelp(w)`

Writes exactly (ends with one newline):

```text
USAGE
  lsh install [flags]

FLAGS
  --agent, --agents <list>           Agents to install
  --component, --components <list>   Components to install
  --skill, --skills <list>           Skills to install (requires skills in the resolved plan)
  --scope global|workspace           Install scope (env: LSH_INSTALL_SCOPE)
  --channel stable|beta|nightly      Release channel; nightly is an alias for beta (env: LSH_CHANNEL)
  --force-community-tools            Reinstall the selected community tools at @latest and re-run their reconcile
                                     even when the installed CLI is already current and reconciled; nothing is uninstalled first
  --claude-orchestrator-modules      Global Claude only: redundant, lsh guidance already installs as ~/.claude/rules/lsh-*.md (always
                                     loaded) plus ~/.claude/skills/lsh-*/ (on demand); CLAUDE.md is left to you (see docs/rollback.md)
  --dry-run                          Preview plan without executing
  --help, -h                         Show this help

ISOLATED INSTALLS (absolute paths; all unset by default)
  LSH_HOME=<dir>               lsh state and backups instead of ~/.lsh
  LSH_ENGRAM_BIN=<file>        Use this Engram executable: no download, go install or PATH change,
                                     and dependency detection runs no git, curl, node, npm or go command

ORPHAN MODIFIERS
  Rerun lsh install with the required consumer added to your existing
  component list, or remove the modifier. Components are not added automatically.
```

### 2.3 Channel

`type InstallChannel string`; `ChannelStable = "stable"`, `ChannelBeta =
"beta"`; `channelEnvVar = "LSH_CHANNEL"`.

`ResolveInstallChannel(flag)`: the trimmed flag, else the trimmed
environment variable, else `stable`. Compared lower-cased: `stable` →
stable; `beta` or `nightly` → beta; anything else →
`unsupported channel "<trimmed value, original case>" (use stable, beta, or nightly)`.
`(InstallChannel).IsBeta()` is true only for the value `beta`.

## 3. Install

### 3.1 `PrepareInstall(args, detection)`

Reads and writes nothing. In order: `ParseInstallFlags`; C2's
`NormalizeInstallFlags(flags, detection)`; the planner resolution of the
selection (`planner.NewResolver(planner.MVPGraph()).Resolve`); C2's
`validateInstallModifierConsumers(flags, selection, resolved.OrderedComponents)`.
Any error is returned as is. The result `PreparedInstall` keeps the flags,
the input and the resolved plan in unexported fields (`flags`, `input`,
`resolved`) so dispatch runs exactly what was validated.

With the default detection (no agent configs found) the plan is: agents
`claude-code`; components in order `persona, engram, permissions, skills`;
no auto-added dependencies.

### 3.2 `RunPreparedInstall(prepared, detection)`, in order

1. Profile: `ResolveInstallProfile(detection)` (the detected profile, or
   `{OS: "darwin", Supported: true}` when its OS is empty); stored in
   `resolved.PlatformDecision` (`planner.PlatformDecisionFromProfile`).
2. Home: `osUserHomeDir()`; error `resolve user home directory: <cause>`.
3. Preflight state: `state.Read(home)`; an error other than "not exist" →
   `persist install state preflight: <cause>` (also for a dry run); nothing
   written.
4. Review payload (`planner.BuildReviewPayload`) and the preview plan
   `buildStagePlan` (3.3). For a dry run with the global scope, C2's
   `retiredGGACleanupStep` and `retiredContext7CleanupStep` are appended to
   the preview's apply steps when the state still lists `gga` / `context7`.
5. The result: `Selection`, `Resolved`, `Review`, `Plan`, `Dependencies`
   (`detection.Dependencies`), `DryRun`. A dry run returns here: nothing is
   printed or written.
6. `validateCallerEngramRuns(resolved.OrderedComponents)`: only when
   `LSH_ENGRAM_BIN` holds an absolute path (`engram.CallerBinary`) and
   `engram` is in the plan: `engram.ValidateCallerBinary()` (its error as is),
   then `verifyEngramVersionCommand(bin)`, error
   `LSH_ENGRAM_BIN=<bin> does not run: <cause>`. Nothing is written or
   printed before this check.
7. Global scope: prints to the process stderr exactly

   ```text
   WARNING: installing with --scope=global (default). Agent config files (system prompts, skills/, agents/, etc.)
   will be written to each selected agent's global config directory and will affect ALL workspaces for those agents on this machine.
   To install only into the current workspace, rerun with --scope=workspace.

   ```

   (the last line is empty: the text ends with two newlines).
8. Runtime: `newInstallRuntime(home, scope, channel, selection, resolved,
   profile)` (3.4); its error is returned. The force flag, the
   retired-cleanup flags (global scope and the state lists the component) and
   the module opt-in are set on it; the rollback snapshot and compatibility
   transaction are released when the function returns.
9. When `detection.Dependencies.AllPresent` is false, stderr gets
   `WARNING: missing dependencies: <MissingRequired joined by ", ">`, an
   empty line, `system.FormatMissingDepsMessage(deps)` and a newline.
10. `plan = installStagePlan(runtime)` (default `runtime.stagePlan()`, 3.5),
    stored in `Plan`; executed by a pipeline orchestrator with the default
    rollback policy (apply stops at the first failure and the applied steps
    are rolled back). Failure: `execute install pipeline: <cause>`.
11. Manual actions (native-review preserved files) and warnings are copied
    from the runtime state.
12. Verification: `runPostApplyVerification` (3.10), then
    `withPostInstallNotes` (3.11). Not ready →
    `post-apply verification failed:\n<verify.RenderReport>`; with a required
    rollback (always for file checks) the applied steps are rolled back and
    that error (joined with any rollback error) is returned. A failure of
    only soft checks (warnings) does not count.
13. New state: installed agents (selection agents as strings),
    `InstalledBinaryVersion = AppVersion`, community tools (`codegraph`) and
    `CommunityToolsConfigured = true`, legacy model assignments only when
    there are no phase assignments (`orchestrator` key dropped), phase
    assignments (`orchestrator` and invalid ones dropped, nil when empty),
    persona, and `SetSelection(selection)` (components, skills, preset,
    mode, `selection_configured`).
14. Writer identity: `deriveManagedAssetWriter()` (default
    `managedAssetDigest` from `review_asset_provenance.go`); error
    `derive managed asset writer identity: <cause>`, rolled back.
15. `persistInstallState(home, newState, agents, flags, writer)` (3.12);
    error `persist install state: <cause>`, rolled back, rollback error
    joined.
16. Returns the result and the verification error (nil when ready).

### 3.3 Preview plan

`buildStagePlan(selection, resolved)`: prepare `prepare:system-check`,
`prepare:check-dependencies`; apply `agent:<agent>` per resolved agent, then
`component:<component>` per resolved component, all no-op steps (`noopStep`,
`Run` returns nil). With no selected agents and no components, prepare is
nil. Default: 2 prepare, 5 apply steps.

### 3.4 Runtime

`newInstallRuntime(home, scope, channel, selection, resolved, profile)`:
creates C3's compatibility transaction for the resolved components (nil on
this platform; its error returned), creates `state.BackupsDir(home)` with
mode `0755` (error `create backup root directory "<dir>": <cause>`, after
releasing the transaction), takes the working directory as the workspace
(`os.Getwd`, error ignored) and returns an `installRuntime`.

`runtimeState` holds the run's manifest, the persistent snapshot it created,
a deferred prune root, the temporary rollback snapshot directory, native
review manual actions, warnings, the compatibility transaction and the cached
Engram version result (`engramVersionResolved`, `engramVersion`,
`engramVersionErr`). Methods (all safe on a nil receiver):

- `addWarnings(ws...)`: appends each non-blank warning not already present.
- `cleanupRollbackSnapshot()`: removes the temporary snapshot directory (a
  failure is logged as `backup: remove transaction snapshot: <err>` and the
  path kept).
- `finalizeSnapshot(discard)`: clears both pending values; when `discard` and
  a snapshot was created under the backup root and it is not pinned on disk
  (its stored manifest is re-read; an unreadable manifest counts as pinned and
  is logged), the snapshot is deleted (`backup.DeleteBackup`; a failure is
  logged and pruning then runs); otherwise, with a pending prune root,
  `backup.Prune(root, backup.DefaultRetentionCount)` (failure logged).
- `cleanupCompatibilityTransaction()`: closes and forgets the transaction
  (close error logged as `compatibility: close transaction: <err>`).
- `compatibilityChangedFiles()`: the transaction's changed files, or nil.

### 3.5 Install stage plan (`installRuntime.stagePlan()`)

Targets: `installBackupTargets` (3.7) plus the retired GGA paths, the
Context7 config path and the stale Engram rule path when those cleanups are
scheduled (not re-sorted).

Prepare, in order:

1. `checkDependenciesStep` `prepare:check-dependencies`: when a resolved
   component needs beta Engram from source (`betaEngramRequiresGo`: no caller
   binary, beta channel, component `engram`) and `cmdLookPath("go")` fails:

   ```text
   beta Engram requires Go; stopped before backup or component apply. Run `<system.InstallHintForDep("go", profile)>`, restart the terminal, then rerun your original `lsh install` command
   ```

   (on macOS the hint is `install go from https://go.dev/dl/`). Nothing is
   snapshotted or applied; the backup root directory exists but holds no
   snapshot.
2. `prepareBackupStep` `prepare:backup-snapshot` with the snapshot directory
   `<backup root>/<UTC now as 20060102150405.000000000>`, source
   `backup.BackupSourceInstall`, description `pre-install snapshot`,
   `appVersion: AppVersion`, no deferred prune (3.6).

Apply, in order:

1. `rollbackRestoreStep` `apply:rollback-restore`;
2. C2's `cleanup:retired:gga`, `cleanup:retired:context7`,
   `cleanup:retired:engram-rule` steps when scheduled (C2 2.10), without a
   changed-files accumulator;
3. `noopStep` `agent:<agent>` per resolved agent;
4. `componentApplyStep` `component:<component>` per resolved component except
   `sdd` (3.8);
5. `nativeReviewAgentStep` `agent:native-review:<agent>` per agent with
   native review support;
6. `agentRoutingGuidanceStep` `agent-guidance:<agent>` per agent with the
   selection's model and phase assignments and the module opt-in;
7. `communityToolInstallStep` `community-tool:<tool>` per selected community
   tool, carrying the force flag;
8. C3's `compatibilitySkillsRefreshStep` `component:compatibility-skills-refresh`
   when `skills` is resolved (no changed-files accumulator).

Default plan for Claude Code: prepare `prepare:check-dependencies`,
`prepare:backup-snapshot`; apply `apply:rollback-restore`,
`agent:claude-code`, `component:persona`, `component:engram`,
`component:permissions`, `component:skills`,
`agent:native-review:claude-code`, `agent-guidance:claude-code`,
`community-tool:codegraph`, `component:compatibility-skills-refresh`.

### 3.6 Backup and rollback steps

`prepareBackupStep.Run()`:

1. A target-resolution error fails with `resolve backup targets: <cause>`.
2. With a backup root: when the targets' checksum is not empty and equals
   the latest snapshot's (`backup.DuplicateManifest`; a lookup error is only
   logged) and that manifest's original paths are exactly the cleaned
   targets (`manifestTargetsMatch`), no new persistent snapshot is made:
   a temporary `lsh-rollback-*` directory is created in the system temp dir
   (error `create transaction snapshot directory: <cause>`), the snapshot is
   taken there (error `create transaction snapshot: <cause>`, the directory is
   removed), and it becomes the runtime manifest and rollback directory.
3. Otherwise the snapshot is created in the snapshot directory (error
   `create backup snapshot: <cause>`). With a source or version, the
   manifest's `Source`, `Description` and `CreatedByVersion` are set and the
   manifest rewritten (a failure is only logged). It becomes the runtime
   manifest; when its root directory is directly inside the backup root it is
   recorded as the created snapshot. Then retention: deferred (sync) or
   `backup.Prune` now (install; failure logged).

`rollbackRestoreStep`: `Run` does nothing; `Rollback` restores the runtime
manifest with `backup.RestoreService{Roots: rollbackRoots(home, ws)}` when it
has entries (else nil) and always releases the temporary snapshot directory
afterwards. `rollbackRoots(home, ws)` is `[home]`, plus `ws` when it is set
and differs from `home`.

Observable: a failed install restores every managed file it touched
(pre-existing files byte-identical, new files removed) and writes no state
file; the snapshot it took stays in `~/.lsh/backups` (one directory with
`manifest.json` and the archive). A successful install whose targets are
unchanged since the latest snapshot adds no snapshot directory.

### 3.7 Install backup targets

`installBackupTargets(home, ws, scope, selection, resolved, claudeModules)`
returns a sorted, de-duplicated list or an error: for every resolved
component except `sdd`, `componentPathsWithWorkspaceScoped` (below) and
`claudePromptMigrationBackupTargets`, and for `persona` every output-style
backup path; `routingGuidancePathsWithClaudeModules`; Claude Code's settings
file under `ResolveAgentConfigDir(scope, home, ws)`; for agents with native
review files the ledger and agent files in the sub-agent directory, the
theme files (global) and the status-line script and home settings (global,
when supported); `adapterSkillBackupTargets` (with `skills` selected: the
skill directory paths, error `enumerate <agent> skill backup targets: <cause>`,
and `skillSupportBackupTargets`); C3's compatibility skill files when the
shared directory exists; the CodeGraph managed paths when CodeGraph is
selected.

Path helpers (shared with sync):

- `componentInjectionDirScoped(home, ws, scope, adapter)` =
  `ResolveAgentConfigDir(scope, home, ws)`; `routingGuidanceDir` is the same.
- `componentPathDirScoped`: that directory for `engram`, `sdd`, `persona`,
  `skills`; the home for others. `componentPathDir` is the global-scope
  variant (unreachable, see 7.5).
- `claudeRulesDelivery(adapter, scope)`: global scope and Claude Code.
- `claudePromptMigrationBackupTargets(home, scope, adapters, component)`:
  for `engram` and `persona`, the home system prompt file (`CLAUDE.md`) of
  adapters with rules delivery and a system prompt; else nil.
- `componentPathsWithWorkspaceScoped(home, ws, scope, selection, adapters,
  component)`, per adapter:
  - `engram`: with separate MCP files, `claude.UserConfigPath(home)`
    (`~/.claude.json`) for global Claude, else the adapter's MCP config path
    for `engram`; then the Engram rule (rules delivery) or the system prompt
    (markdown-section prompts);
  - `skills`: each selected non-SDD skill's file path for the agent (when
    not empty) and, with any selected skill, the support files
    (enumeration errors drop them silently);
  - `persona`: the commits rule (rules delivery) or the system prompt file;
    with output styles, the written style file and the settings file;
  - `permissions`: `permissions.TargetPath(home, adapter)` when not empty.
- `skillSupportBackupTargets(targetDir, adapter, selection)`: the skills
  package support files (error
  `enumerate <agent> skill support backup targets: <cause>`) plus the retired
  shared references of the adapter's skills directory.
- `routingGuidancePaths(home, ws, scope, adapters)` = the module variant with
  `false`. Per adapter with a system prompt: the routing paths the guidance
  injector reports for its target directory and options; an adapter whose
  options or paths cannot be resolved contributes nothing.
- `routingGuidanceOptions(home, ws, adapter)` returns
  `RoutingOptions{ReviewContract: routingReviewContract}` (default
  `reviewassets.ReviewContractFor`).
  `scopedRoutingGuidanceOptions(home, ws, scope, adapter, _)`: for the global
  scope and Claude Code, `agentguidance.ClaudeGlobalModulePaths(home)` must
  succeed (error `detect installed Claude module pilot: <cause>`) and
  `ClaudeGlobalModules` is set — always, whatever the opt-in flag.

### 3.8 `componentApplyStep.Run()`

Adapters are resolved from the agents (`resolveAdapters` skips IDs without
an adapter). Target directory per adapter: `componentInjectionDirScoped`.

**`engram`.** The command is chosen first:

1. a caller binary (`LSH_ENGRAM_BIN`) is used as is;
2. else on the beta channel: `installBetaEngramFromMain()` — runs
   `go install github.com/Gentleman-Programming/engram/cmd/engram@main`
   through `runCommand`, resolves the bin directory from `goEnv("GOBIN",
   "GOPATH")` (GOBIN, else GOPATH/bin; neither →
   `go env returned empty GOBIN and GOPATH`; wrapped
   `resolve go install bin dir: <cause>`), prepends it to `PATH`
   (`osSetenv`) unless present, and uses `<bin dir>/engram`; failure →
   `install beta engram from main: <cause>`;
3. else an installed Engram (`resolveEngramInstalledPath`: `cmdLookPath("engram")`,
   then on macOS `/opt/homebrew/bin/engram` and `/usr/local/bin/engram` when
   `osStat` shows an executable regular file): a Homebrew-managed path prints
   `WARNING: <system.HomebrewManagedWarning("engram")> (<path>)` to stderr;
4. else download: `engramDownloadFn(profile)` (default
   `engram.DownloadLatestBinary(profile, false)`). On success its directory
   is added to the user PATH with `addUserPath` (failure only prints
   `WARNING: could not add <dir> to PATH: <err>` to stderr). On failure the
   error is `download engram binary: <cause>`: returned when the user
   selected `engram`; when Engram was only auto-added, stderr gets
   `WARNING: engram could not be installed: <err>` and
   ``Install it with `lsh install --agent <agents joined by ","> --components engram`.``,
   the failure is cached in the runtime state and the step succeeds without
   configuring Engram.

Then: setup mode and strictness from `LSH_ENGRAM_SETUP_MODE` /
`LSH_ENGRAM_SETUP_STRICT`; the version through `resolveEngramVersion(command)`
(`verifyEngramVersion()` for `""`/`engram`, else
`verifyEngramVersionCommand(command)`), cached with its error in the runtime
state (errors only mean "full protocol"). When any adapter will attempt
`engram setup` (`engram.ShouldAttemptSetup(mode, agent)`), the protocol flag
is probed once (`resolveEngramProtocolFlag`: `probeEngramProtocolFlag(ctx)`
for `engram`, else `probeEngramProtocolFlagCommand(ctx, command)`); support
means its output contains `--protocol`. Per setup slug
(`engram.SetupAgentSlug`), `computeSlugSlimVerdicts` gives slim only when
every adapter sharing the slug is a verified slim adapter for the version.
For each adapter: once per slug, `runCommand(command, "setup", slug
[, "--protocol=slim"|"--protocol=full"])` (the flag only when supported); a
setup failure is ignored unless strict (`engram setup for "<agent>": <cause>`).
Then `engram.InjectWorkspaceWithOptions` (workspace) or
`engram.InjectWithOptions` with the version; error
`inject engram for "<agent>": <cause>`.

Example: with `LSH_ENGRAM_BIN=/x/engram`, version `engram 1.15.0` and a
probe mentioning `--protocol`, the only command run is
`/x/engram setup claude-code --protocol=slim`.

**`persona`**: `injectInstallPersonaWorkspace` / `injectInstallPersona` with
the selection persona; warnings recorded; error
`inject persona for "<agent>": <cause>`.
**`permissions`**: `permissions.Inject(home, adapter)`; warnings; error
`inject permissions for "<agent>": <cause>`.
**`sdd`**: nothing. **`skills`**: `selectedSkillIDs` empty → nothing; else
`skills.Inject`; error `inject skills for "<agent>": <cause>`. Other:
`component "<c>" is not supported in install runtime`.

`selectedSkillIDs(selection)`: the selection's skills that
`catalog.MVPSkills()` still knows (nil when none survive), or
`skills.DefaultSkills()` when the selection names none.

### 3.9 Other steps

- `nativeReviewAgentStep.Run()`: `reviewassets.InstallNativeAgents(target,
  adapter, {ClaudeModelAssignments, ClaudePhaseAssignments,
  CodeGraphGuidanceMarkdown, SkipThemes: scope != global})` (error
  `install native review agents for "<agent>": <cause>`); global scope also
  `InstallStatusLine` (error `install status line for "<agent>": <cause>`);
  written files go to the changed-files accumulator when set; every skipped
  (preserved) path adds `nativeReviewPreservedAction(path)` to the runtime
  state:

  ```text
  Native review agent <path> was preserved, not updated: ownership cannot be verified (missing ledger entry or differing recorded hash). This does not mean you customized the file. Keeping it unchanged is valid. To opt into management, back up this file and verify the backup, remove only this warned file, then rerun your existing lsh install or lsh sync command with the same runtime, scope, and model choices. See docs/rollback.md for per-file recovery. lsh will not adopt or delete it automatically.
  ```

  The CodeGraph markdown is `communitytool.CodeGraphGuidanceMarkdown()` when
  CodeGraph is selected, else empty.
- `agentRoutingGuidanceStep.Run()`: adapter (error
  `create adapter for "<agent>": <cause>`); options via
  `scopedRoutingGuidanceOptions` before any write (its error as is). Unless
  `promptOnly`: the hook root is `ResolveAgentConfigDir(scope, home, ws)` for
  Claude Code (else home); `agenthooks.InstallRetainedClaudeHooks` (error
  `install retained Claude hooks for "<agent>": <cause>`) and
  `agenthooks.RetireSkillRegistryHook` (error
  `retire skill-registry hook for "<agent>": <cause>`), changed files
  recorded. Then, for adapters with a system prompt,
  `agentguidance.InjectRoutingWithOptions(routingGuidanceDir, agent, options
  + Claude model and phase assignments for Claude Code)` (error
  `inject routing guidance for "<agent>": <cause>`), changed files recorded.
- `communityToolInstallStep.Run()`: with the force flag
  `installCommunityToolWithOptions(tool, ws, {HomeDir, ForceCommunityTools:
  true}, runner, detector)`, else `installCommunityToolWithHome(tool, ws,
  home, runner, detector)`; the runner wraps `runCommand`, the detector
  `cmdLookPath`; error `install community tool "<tool>": <cause>`.
- `publishedGuidanceStep` is a struct type with fields only (no methods, no
  user).

### 3.10 Verification

`runPostApplyVerification(input)` (`postApplyVerificationInput{HomeDir,
WorkspaceDir, Scope, Selection, Resolved, State}`): one hard check per
unique, non-empty path of `componentPathsWithWorkspaceScoped` for every
resolved component, skipping `engram` when it was auto-added and its install
failed. Check ID `verify:file:<path>`, description `required file exists`,
error the `os.Stat` error. With `engram` resolved, `engramHealthChecks` adds
two soft checks:

- `verify:engram:binary`, `engram binary on PATH (restart shell if missing)`:
  `engram.VerifyInstalled()`; failure text
  ``<err>\nInstall it with `lsh install --agent <agents> --components engram`.\nIf engram was installed via `go install`, add it to PATH:\n  <engramPathGuidance($SHELL)>``;
- `verify:engram:version`, `engram version returns valid output`: passes
  when the binary check fails; else the cached version error when resolved,
  else `verifyEngramVersion()`.

### 3.11 Post-install notes

`withPostInstallNotes(report, resolved)` applies in order:

1. ready and final note exactly `verify.ReadyMessage`: the note becomes
   `verify.ReadyMessageForCommands` of the runnable commands of the resolved
   agents (`claude` for Claude Code), e.g.
   ``You're ready. Run `claude` and start building.``;
2. not ready, note exactly `verify.VerificationIssuesMessage`, at least one
   agent: ``Installation completed with verification issues. Run `lsh install --agent <a,b>` to retry the failed checks.``;
3. `withGoInstallPathNote`: with `engram` resolved and the go-install bin
   directory (`goInstallBinDir`: `$GOBIN`, else `$GOPATH/bin`, else
   `<home>/go/bin`, else `~/go/bin`) not an exact `PATH` entry
   (`isInPATH`), appends
   ``\n\nThe engram binary was installed to <dir> via `go install`.\nAdd it to your PATH: <guidance>``,
   where `engramPathGuidance(shell)` is, by substring of `$SHELL`: `fish` →
   `set -Ux fish_user_paths <dir> $fish_user_paths`; `zsh` →
   `echo 'export PATH="<dir>:$PATH"' >> ~/.zshrc && source ~/.zshrc`; `bash`
   → the same with `~/.bashrc`; otherwise
   `Add <dir> to your shell PATH and restart the terminal.`

### 3.12 Persisted install state

`persistInstallState(home, newState, agents, flags, writer)` runs under C2's
`withInstallStateLock`:

- with explicit `--agent` flags: `mergeExplicitAgentInstallState` — a missing
  state uses `newState` as is; another read error →
  `read existing install state to merge agents [<agents>]: <cause>`, wrapped
  `merge explicit agent install state: <cause>`; otherwise
  `state.MergeAgents(existing, agents)`, then non-nil legacy model
  assignments replace the stored ones, non-nil phase assignments replace them
  and clear the legacy ones; a state without a configured selection takes the
  new selection (components, skills, preset, mode); a configured one keeps
  its own, replacing components only with explicit `--component`, skills only
  with explicit `--skill`, mode only with a non-empty mode; a non-empty
  persona replaces the stored one;
- without `--agent`: the existing state (missing → empty; other errors
  returned as is) with `mergeFullInstallState`: installed agents, selection
  (`SelectionConfigured`, components, skills, preset, mode), `StrictTDD =
  false`, community tools and their flag, both assignment maps and the
  persona are taken from the new state; everything else (including
  `installed_binary_version`, `orchestrator_mode`, review mode) is kept from
  the existing state;
- then `ManagedAssetDigest = writer`, retired components dropped, and
  `state.WriteReconciled`.

After a default install in a fresh home `~/.lsh/state.json` holds exactly:
`installed_agents: ["claude-code"]`, `managed_asset_digest: "sha256:…"`,
`selection_configured: true`, `components: ["engram", "skills",
"permissions", "persona"]`, `preset: "full-gentleman"`,
`community_tools: ["codegraph"]`, `community_tools_configured: true`,
`persona: "neutral"`.

`claudeAliasesToStrings`, `claudeLegacyAssignmentsForState`,
`claudePhaseAssignmentsToState` and `communityToolIDsToStrings` (nil stays
nil) convert the selection maps and lists for the state.

### 3.13 Output

`RenderDryRun(result)` (no trailing newline):

```text
AI Gentle Stack dry-run
=====================
Agents: claude-code
Unsupported agents: none
Persona: neutral
Preset: full-gentleman
Components order: persona,engram,permissions,skills
Auto-added dependencies: none
Platform decision: os=darwin distro=n/a package-manager=n/a status=supported
Prepare steps: 2
Apply steps: 5
```

- ID lists are joined by `,` (`joinAgentIDs`, `joinComponentIDs`), `none`
  when empty; agents and components come from `Resolved`, persona and preset
  from `Selection`.
- `formatPlatformDecision` reads `Review.PlatformDecision`: `os=<OS, or
  unknown when blank> distro=n/a package-manager=n/a status=<supported|unsupported>`.
- Then C2's retired-cleanup lines for the plan's apply steps (with a state
  listing `gga` and `context7`: `Apply steps: 7` and the two lines).
- When the dependency report lists any dependency: an empty line and
  `system.RenderDependencyReport(deps)`.

`RenderInstallManualActions(result)`: with warnings
`\nWarnings:\n- <w1>\n- <w2>\n`; then, with manual actions,
`\nManual actions required:\n- <a1>\n- <a2>\n`; empty when both are empty.

## 4. TUI install

`ExecuteTUIInstall(home, selection, resolved, profile, onProgress)` builds
the install runtime for the global scope and stable channel (error →
`ExecutionResult{Err}` and a nil orchestrator), sets the retired cleanups
from a readable state, and executes `tuiInstallStagePlan(runtime)` (default
the runtime plan) with an orchestrator that continues after a failed apply
step (`ContinueOnError`), reports progress to `onProgress` and releases the
rollback snapshot only when the caller calls `Finish()` or `Rollback`. The
result's manual actions get the native-review actions. It prints no
warning, runs no verification and writes no state file; the caller persists
the selection (and rolls back through the returned orchestrator on
failure).

## 5. Commands and seams of the runtime

`executeCommand(name, args...)` (default `runCommand`) runs the command
after `system.EnsureCommandDir`. When `streamCommandOutput` is true (the
default) stdout and stderr are the process's; otherwise output is captured
and a failure with output is `<err>\noutput:\n<trimmed output>`.
`SetCommandOutputStreaming(enabled)` sets the flag and returns a function
that restores the previous value. `defaultGoEnv(keys...)` runs `go env
<keys>` (after `EnsureCommandDir`) and maps each key to its trimmed output
line.

`isExecutableFile(path)`: `osStat` succeeds, regular file, some execute bit.
`warnIfHomebrewManaged(tool, path)` prints the Homebrew warning and returns
true for a Homebrew-managed path.

## 6. Idempotence, files and environment

- A dry run and every refused install (flag, validation, corrupt state,
  caller Engram that does not run) write nothing; a corrupt state is refused
  also for a dry run.
- A successful install writes the managed files, one backup snapshot (none
  when the targets equal the latest snapshot), and the state file; running
  it again succeeds.
- A failed install leaves managed files as they were and no state file;
  its backup snapshot stays.
- The beta channel without Go and without a caller binary stops in prepare:
  no snapshot, no file other than the empty backup root directory.
- Environment: `HOME`; `LSH_INSTALL_SCOPE`, `LSH_CHANNEL`; `LSH_ENGRAM_BIN`
  (absolute path of a caller Engram); `LSH_ENGRAM_SETUP_MODE`,
  `LSH_ENGRAM_SETUP_STRICT`; `LSH_HOME`; `GOBIN`, `GOPATH`, `PATH`, `SHELL`
  for the PATH note; `PATH` may be extended by the beta flow.

## 7. Seam

### 7.1 Identifiers the unit defines and others use

Used by other packages (`internal/app`, `internal/update/upgrade`):

```go
type InstallResult struct {
	Selection     model.Selection
	Resolved      planner.ResolvedPlan
	Review        planner.ReviewPayload
	Plan          pipeline.StagePlan
	Execution     pipeline.ExecutionResult
	Verify        verify.Report
	Dependencies  system.DependencyReport
	ManualActions []string
	Warnings      []string
	DryRun        bool
}
type PreparedInstall struct {
	flags    InstallFlags
	input    InstallInput
	resolved planner.ResolvedPlan
}
func PrepareInstall(args []string, detection system.DetectionResult) (PreparedInstall, error)
func RunPreparedInstall(prepared PreparedInstall, detection system.DetectionResult) (InstallResult, error)
func ExecuteTUIInstall(homeDir string, selection model.Selection, resolved planner.ResolvedPlan, profile system.PlatformProfile, onProgress pipeline.ProgressFunc) (pipeline.ExecutionResult, *pipeline.Orchestrator)
func RenderDryRun(result InstallResult) string
func RenderInstallManualActions(result InstallResult) string
func ResolveInstallProfile(detection system.DetectionResult) system.PlatformProfile
func SetCommandOutputStreaming(enabled bool) func()
var AppVersion = "dev" // set by internal/app before any command

type InstallFlags struct {
	Agents                    []string
	Components                []string
	Skills                    []string
	SDDMode                   string
	Scope                     string
	Channel                   string
	DryRun                    bool
	ForceCommunityTools       bool
	ClaudeOrchestratorModules bool
}
func PrintInstallHelp(w io.Writer)
func ParseInstallFlags(args []string) (InstallFlags, error)

type InstallChannel string
const (
	ChannelStable InstallChannel = "stable"
	ChannelBeta   InstallChannel = "beta"
	channelEnvVar                = "LSH_CHANNEL"
)
func ResolveInstallChannel(flagValue string) (InstallChannel, error)
func (c InstallChannel) IsBeta() bool
const installChannelHelp = "lsh channel: stable (default), beta, or nightly (alias for beta) — env: LSH_CHANNEL"
```

Used by unit C2 (sync) — keep names, shapes and field names:

| Identifier | Shape |
|---|---|
| `osUserHomeDir` | `var osUserHomeDir = os.UserHomeDir` (also `restore.go`, `uninstall.go`, `review_asset_provenance.go`) |
| `cmdLookPath` | `var cmdLookPath = exec.LookPath` |
| `injectSyncPersona`, `injectSyncPersonaWorkspace` | `var … = persona.InjectForSync`, `persona.InjectForSyncWorkspace` (`func(dir string, adapter agents.Adapter, persona model.PersonaID) (persona.InjectionResult, error)`) |
| `deriveManagedAssetWriter` | `var deriveManagedAssetWriter = managedAssetDigest` (`func() (string, error)`) |
| `AppVersion` | above (also `doctor.go`, `uninstall.go`, `review_capabilities.go`, `review_defect_report.go`) |
| `runtimeState` | struct; C2 sets `compatibilityTransaction compatibilityRefreshTransaction` and `rollbackSnapshotDir string` and reads `nativeReviewActions []string`, `warnings []string`; tests also use `manifest backup.Manifest`, `engramVersionResolved bool`, `engramVersion string`, `engramVersionErr error`; further fields free (`createdSnapshot *backup.Manifest`, `pendingPruneRoot string` today) |
| `(*runtimeState).addWarnings(...string)`, `cleanupRollbackSnapshot()`, `finalizeSnapshot(discard bool)`, `cleanupCompatibilityTransaction()`, `compatibilityChangedFiles() []string` | pointer receivers, nil-safe |
| `prepareBackupStep` | `struct{ id string; snapshotter backup.Snapshotter; snapshotDir string; targets []string; targetErr error; state *runtimeState; backupRoot string; deferPrune bool; source backup.BackupSource; description string; appVersion string }`, value receivers `ID`, `Run`; C2 type-asserts the prepare step to `prepareBackupStep` and reads `targetErr` |
| `rollbackRestoreStep` | `struct{ id string; state *runtimeState; homeDir, workspaceDir string }`, value receivers `ID`, `Run`, `Rollback` |
| `nativeReviewAgentStep` | `struct{ id, homeDir, workspaceDir string; agent model.AgentID; scope InstallScope; selection model.Selection; changedFiles *[]string; state *runtimeState }`, value receivers `ID`, `Run` |
| `nativeReviewAgentSupported` | `func(model.AgentID) bool` |
| `agentRoutingGuidanceStep` | `struct{ claudeModels map[string]model.ClaudeModelAlias; claudePhases map[string]model.ClaudePhaseAssignment; promptOnly bool; id string; agent model.AgentID; homeDir, workspaceDir string; scope InstallScope; claudeModules bool; changedFiles *[]string }`, value receivers `ID`, `Run` |
| `resolveAdapters` | `func([]model.AgentID) []agents.Adapter` |
| `resolveEngramVersion` | `func(command string) (string, error)` |
| `rollbackPostApplyError` | `func(*pipeline.Orchestrator, pipeline.ExecutionResult, error) error`: rolls back and joins the cause with the rollback error |
| `componentInjectionDirScoped` | `func(homeDir, workspaceDir string, scope InstallScope, adapter agents.Adapter) string` |
| `componentPathsWithWorkspaceScoped` | `func(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter, component model.ComponentID) []string` |
| `claudePromptMigrationBackupTargets` | `func(homeDir string, scope InstallScope, adapters []agents.Adapter, component model.ComponentID) []string` |
| `claudeRulesDelivery` | `func(agents.Adapter, InstallScope) bool` |
| `routingGuidancePaths` | `func(homeDir, workspaceDir string, scope InstallScope, adapters []agents.Adapter) []string` |
| `skillSupportBackupTargets` | `func(targetDir string, adapter agents.Adapter, selection model.Selection) ([]string, error)` |
| `selectedSkillIDs` | `func(model.Selection) []model.SkillID` (also `compatibility_skills.go`) |
| `communityToolIDsToStrings` | `func([]model.CommunityToolID) []string` |
| `containsAgent` | `func([]model.AgentID, model.AgentID) bool` |
| `joinAgentIDs` | `func([]model.AgentID) string` |
| `registerListFlag` | `func(fs *flag.FlagSet, name string, values *[]string)` (also `uninstall.go`) |
| `InstallFlags`, `InstallChannel`, `ResolveInstallChannel` | above |

Unexported identifiers that test files use (same name, same shape;
**reassigned** ones are package variables tests overwrite and restore):

| Identifier | Shape |
|---|---|
| `runCommand` | `var runCommand = executeCommand` (`func(name string, args ...string) error`), **reassigned** |
| `osStat` | `var osStat = os.Stat`, **reassigned** |
| `streamCommandOutput` | `var streamCommandOutput = true`, **reassigned** |
| `goEnv` | `var goEnv = defaultGoEnv` (`func(keys ...string) (map[string]string, error)`), **reassigned** |
| `installCommunityToolWithHome` | `var … = communitytool.InstallWithHome`, **reassigned** (by `TestMain` too) |
| `installCommunityToolWithOptions` | `var … = communitytool.InstallWithOptions`, **reassigned** (by `TestMain` too) |
| `addUserPath` | `var addUserPath = system.AddToUserPath`, **reassigned** |
| `engramDownloadFn` | `var engramDownloadFn func(system.PlatformProfile) (string, error)`, **reassigned** (by `TestMain` too) |
| `verifyEngramVersion` | `var … = engram.VerifyVersion` (`func() (string, error)`), **reassigned** |
| `verifyEngramVersionCommand` | `var … = engram.VerifyVersionCommand` (`func(string) (string, error)`), **reassigned** |
| `probeEngramProtocolFlag` | `var … = engram.ProbeProtocolFlag` (`func(context.Context) (string, error)`), **reassigned** |
| `probeEngramProtocolFlagCommand` | `var … = engram.ProbeProtocolFlagCommand` (`func(context.Context, string) (string, error)`), **reassigned** |
| `osUserHomeDir`, `cmdLookPath`, `injectSyncPersona`, `AppVersion`, `deriveManagedAssetWriter` | above, **reassigned** |
| `installStagePlan`, `tuiInstallStagePlan` | `var … = func(runtime *installRuntime) pipeline.StagePlan`, **reassigned** |
| `routingReviewContract` | `var routingReviewContract agentguidance.ReviewContractSource = reviewassets.ReviewContractFor`, **reassigned** |
| `installRuntime` | struct; tests use `homeDir, workspaceDir string; scope InstallScope; selection model.Selection; resolved planner.ResolvedPlan; profile system.PlatformProfile; channel InstallChannel; backupRoot string; state *runtimeState; forceCommunityTools bool`; also has `progress pipeline.ProgressFunc`, `claudeOrchestratorModules`, `cleanupRetiredGGA`, `cleanupRetiredContext7 bool` |
| `(*installRuntime).stagePlan` | `func() pipeline.StagePlan` |
| `newInstallRuntime` | `func(homeDir string, scope InstallScope, channel InstallChannel, selection model.Selection, resolved planner.ResolvedPlan, profile system.PlatformProfile) (*installRuntime, error)` |
| `PreparedInstall` fields `input`, `resolved` | read by the C1 contract test |
| `componentApplyStep` | `struct{ id string; component model.ComponentID; homeDir, workspaceDir string; scope InstallScope; agents []model.AgentID; selection model.Selection; profile system.PlatformProfile; channel InstallChannel; state *runtimeState }`, value receivers `ID`, `Run` |
| `communityToolInstallStep` | `struct{ id string; tool model.CommunityToolID; workspaceDir, homeDir string; agents []model.AgentID; state *runtimeState; forceCommunityTools bool }`, value receivers `ID`, `Run` |
| `checkDependenciesStep` | `struct{ id string; profile system.PlatformProfile; homeDir string; selection model.Selection; resolved planner.ResolvedPlan; channel InstallChannel }`, value receivers `ID`, `Run` |
| `rollbackRoots` | `func(homeDir, workspaceDir string) []string` |
| `persistInstallState` | `func(homeDir string, newState state.InstallState, agentIDs []string, flags InstallFlags, writer string) error` |
| `mergeExplicitAgentInstallState` | `func(homeDir string, newState state.InstallState, agentIDs []string, flags InstallFlags) (state.InstallState, error)` |
| `withPostInstallNotes`, `withGoInstallPathNote` | `func(verify.Report, planner.ResolvedPlan) verify.Report` |
| `goInstallBinDir` | `func() string` |
| `isInPATH` | `func(dir string) bool` |
| `defaultGoEnv` | `func(keys ...string) (map[string]string, error)` |
| `executeCommand` | `func(name string, args ...string) error` |
| `isExecutableFile` | `func(path string) bool` |
| `resolveEngramInstalledPath` | `func(system.PlatformProfile) (string, bool)` |
| `computeSlugSlimVerdicts` | `func(agentIDs []model.AgentID, isSlim func(model.AgentID) bool) map[string]bool` |
| `installBackupTargets` | `func(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, resolved planner.ResolvedPlan, claudeModules bool) ([]string, error)` |
| `routingGuidanceOptions` | `func(homeDir, workspaceDir string, adapter agents.Adapter) agentguidance.RoutingOptions` |
| `nativeReviewCodeGraphGuidanceMarkdown` | `func(homeDir string, selected []model.CommunityToolID) string` |
| `nativeReviewPreservedAction` | `func(path string) string` |
| `engramHealthChecks` | `func(state *runtimeState, agentIDs []model.AgentID) []verify.Check` |
| `engramPathGuidance` | `func(shellPath string) string` |
| `installChannelHelp`, `channelEnvVar` | constants above |

Count: 82 top-level identifiers, 87 struct fields and 13 explicit method
uses reach outside the unit (type-checked scan of every file of the package,
tests included, plus `cli.` references in other packages). Every step type
implements `pipeline.Step` and the pipeline calls `ID`/`Run`/`Rollback`
through its interfaces. Every other name is internal and free to change, as
long as it does not collide with 7.2 or 7.4. Unused today and free to drop:
`installCommunityTool`, `injectInstallPersona`/`injectInstallPersonaWorkspace`
are used only inside the unit, `osSetenv` only by the beta flow.

### 7.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these. From unit C2 (shapes in `cli-c2.md` 6.1):
`InstallInput` (fields `Selection`, `Scope`, `Channel`, `DryRun`,
`ClaudeOrchestratorModules`), `NormalizeInstallFlags`,
`validateInstallModifierConsumers`, `InstallScope`, `ScopeGlobal`,
`ScopeWorkspace`, `ResolveAgentConfigDir`, `withInstallStateLock`,
`retiredGGAListed`, `retiredContext7Listed`, `retiredGGACleanupStep`,
`retiredContext7CleanupStep`, `retiredEngramRuleCleanupStep` (field
`homeDir`), `staleEngramRule`, `renderRetiredCleanup`, `syncFileSnapshot`.

From unit C3: `compatibilityRefreshTransaction` (methods `ChangedFiles`,
`Close`), `compatibilitySkillsRefreshStep` (fields `id`, `homeDir`,
`components`, `selection`, `transaction`, `anchored`),
`needsCompatibilitySkillsRefresh`, `compatibilitySkillsDir`,
`compatibilitySkillFiles`, `usesAnchoredCompatibilityTransaction`,
`newCompatibilityRefreshTransaction`.

From `review_asset_provenance.go`: `managedAssetDigest`
(`func() (string, error)`).

### 7.3 File names

Keep the four file names; no build constraints. The refusal baseline keys
`install.go` and `run.go` (7.5) and the deadcode baseline keys `run.go`.

### 7.4 Names declared by test files

Non-test code must not declare: `RunInstall` (a test helper in
`run_install_test.go`), `assertFileContains`, `assertFileNotContains`,
`assertNoDuplicatePaths`, `assertReviewAuthorityUnchanged`,
`assertSameManagedTree`, `backupTargets`, `commandRecorder`, `containsPath`,
`convergenceTestHome`, `embeddedSharedFileNames`, `engramInitCommandForTest`,
`errNotFound`, `failAfterPluginRegistrationStep`, `failingPersonaInstallStep`,
`failingPostApplyRollbackStep`, `installFakeCodeGraphMCP`, `installTestHome`,
`macOSDetectionResult`, `makeDetectionWithAgents`, `missingBinaryLookPath`,
`newTestInstallRuntime`, `noInputRead`, `pinGoCachesBeforeHomeIsolation`,
`readTextFile`, `routingCloseMarker`, `routingOpenMarker`,
`runInstallComponentSteps`, `runInstallInjectionSteps`, `setTestHome`,
`snapshotManagedTree`, `stringSliceContains`, `systemPromptFileFor`,
`verifyReportRequiresFile`, `windowsProfile`, `withCodeGraphLookPath`,
`writePiInstallFixture`, `TestMain` (in `protocol_probe_test.go`, which also
stubs `engramDownloadFn`, `verifyEngramVersion`, `probeEngramProtocolFlag`,
both community-tool installers and `claude.LookPathOverride`), every name
starting with `contractC1` … `contractC4`, and every `Test…` name.
`go vet ./internal/cli` reports any other collision.

### 7.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** freezes `internal/cli/run.go componentPathDir`
  (unreachable). A rewrite may drop it (the ratchet then only notes a stale
  entry) or keep it under that name; any other function only tests reach is
  a new unreachable function and fails the ratchet.
- **Refusal ratchet** (rule in `cli-c3.md` 5.5). Frozen literals that must
  stay in these files: `install.go` `unexpected install argument %q`;
  `run.go` `component %q is not supported in install runtime`,
  `go env returned empty GOBIN and GOPATH`,
  `post-apply verification failed:\n%s`. The beta-Go message names an `lsh`
  command (`lsh install`) and must keep doing so. `channel.go`'s
  `unsupported channel %q (use stable, beta, or nightly)` carries a
  `// refusal:by-design operator-knowledge: <reason>` marker on the line
  directly above it. No other literal refusal (without `%w`) exists in these
  files.
- **Runtime identity**: no literal spells `--agent claude-code`;
  `engramInstallCommand` and the failed-verification note insert agents with
  `%s` / concatenation.
- **Retired workflow text**: no literal matches `(?i)sdd|openspec` in these
  files (identifiers such as `ComponentSDD` are not literals).
- **Named review continuations**: none.
- `internal/gofmtcheck` requires gofmt-clean files.

## 8. Tests

Existing tests around the unit: `run_test.go`, `run_install_test.go`,
`run_integration_test.go`, `run_component_paths_test.go`,
`run_engram_download_test.go`, `run_community_tool_test.go`,
`run_preflight_test.go`, `run_state_test.go`, `run_notes_test.go`,
`run_path_guidance_test.go`, `run_failed_verification_note_test.go`,
`run_ready_agent_note_test.go`, `run_shared_asset_deployment_test.go`,
`dryrun_test.go`, `channel_test.go`, `install_test.go`,
`install_sync_convergence_test.go`, `beta_engram_preflight_test.go`,
`engram_offpath_test.go`, `nonbrew_test.go`, `protocol_*_test.go`,
`isolation_env_test.go`, `backup_metadata_test.go`, `dedup_prune_test.go`,
`rollback_roots_test.go`, `command_output_test.go`, `child_cwd_test.go`,
`claude_*_test.go`, and the sync tests of unit C2.

Added: `internal/cli/cli_c1_contract_test.go` (15 tests,
`TestContractC1…`). They drive `PrepareInstall` + `RunPreparedInstall` in a
temporary `HOME` with `cmdLookPath` failing, `osStat` finding nothing, every
command recorded instead of run, the Engram probes and download stubbed, an
Engram supplied through `LSH_ENGRAM_BIN` (a stand-in script that is never
executed), `GOBIN` on `PATH`, and stderr captured to a file.

### Not pinned by a test

- The Engram download, `go install`, Homebrew-path and real `engram setup`
  branches, and the auto-added-Engram warning (they need network, Go, a
  Homebrew layout or a plan where Engram is a dependency only).
- `executeCommand` and `defaultGoEnv` themselves (they run real programs).
- The verification-failure rollback, writer-identity and state-persistence
  failures after a successful apply.
- Workspace-scope installs (their writes land in the working directory; the
  workspace path is pinned through sync in C2).
- Native-review preserved-file actions (need a tampered ledger).
- The force-community-tools path (the installer is stubbed by `TestMain`).

## 9. Defects and oddities (pinned as-is)

1. **A full install does not record `installed_binary_version`**: the new
   state carries `AppVersion`, but `mergeFullInstallState` keeps the existing
   value (absent in a fresh home, `0.9.0` stays `0.9.0`), so the doctor's
   asset-version check cannot see the install; only a sync stamps it.
2. **An explicit-agent install keeps the stored selection**: with a
   configured selection and no `--component`, the stored components (for
   example only `skills`) stay persisted although all default components were
   applied.
3. **The PATH note claims `go install`** for any Engram in the plan when the
   go bin directory is not on `PATH`, also when Engram was downloaded,
   supplied through `LSH_ENGRAM_BIN` or already installed.
4. **The dependency warning prints even when nothing is missing** when the
   detection report says not all present (`WARNING: missing dependencies: `
   followed by an empty list).
5. **`--claude-orchestrator-modules` changes nothing**: the global Claude
   module delivery is always on; the flag only feeds validation.
6. **The dry-run preview adds only the GGA and Context7 cleanups**, never the
   stale-Engram-rule cleanup the real run may schedule, and its step counts
   come from the no-op preview plan, not the real plan.
7. **`formatPlatformDecision` reads the review payload, not
   `Resolved.PlatformDecision`**; a result built by hand with only the
   latter reports `os=unknown … status=unsupported`.
8. **A failed install keeps its backup snapshot**, and a successful one
   whose targets match the latest snapshot creates none.
9. **The channel is case-insensitive and its error quotes the trimmed value
   in its original case**, while the scope (C2) is case-sensitive.
10. **`publishedGuidanceStep` has fields but no methods and no user**;
    `componentPathDir` is unreachable (deadcode baseline).
11. **`ExecuteTUIInstall` continues after a failed apply step**
    (`ContinueOnError`) and leaves verification and state to the caller.
12. **`routingGuidancePaths` silently drops an agent whose routing options or
    paths cannot be resolved**, so such an agent's guidance files are not in
    the snapshot (the step itself then fails before writing).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/isolation_env_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/cli/backup_metadata_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/beta_engram_preflight_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/channel_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/child_cwd_test.go` | deleted; rewritten as `internal/cli/cli_regression_test.go` (`tests-k1.md`) |
| `internal/cli/command_output_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/dedup_prune_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/dryrun_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/install_sync_convergence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/isolation_env_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/nonbrew_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/rollback_roots_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_community_tool_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_engram_download_test.go` | deleted; rewritten as `internal/cli/install_engram_binary_test.go` (`tests-k24.md`) |
| `internal/cli/run_failed_verification_note_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_install_test.go` | deleted; rewritten as `internal/cli/install_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/run_integration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_notes_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_path_guidance_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_preflight_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_ready_agent_note_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_state_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/system/nonbrew_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/update/upgrade/nonbrew_test.go` | deleted; covered by `internal/update/upgrade/upgrade_contract_test.go` |
