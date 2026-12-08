# Package `internal/cli`, unit C2 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags): `sync.go`,
`orchestrator_mode.go`, `install_state_lock.go`, `scope.go`, `validate.go`,
`retired_cleanup.go`. The rest of the package is not part of the unit and must
keep compiling against it; section 6 lists what it and the tests rely on.
Unit C1 (`run.go`, `dryrun.go`, `channel.go`, `install.go`, see `cli-c1.md`)
shares most of its machinery with this unit in both directions; 6.1 and 6.2
list that mutual seam explicitly.

## 1. Purpose

| Part | Entry points | What it does |
|---|---|---|
| `lsh sync [flags]` | `ParseSyncFlags`, `PrintSyncHelp`, `RunSync`, `RenderSyncReport` | re-applies the managed assets (persona, Engram, skills, optionally permissions, native review agents, routing guidance, CodeGraph guidance) for the selected agents, with a backup, a rollback and a verification, and reports what changed |
| programmatic sync | `RunSyncWithSelection`, `RunSyncWithSelectionScope`, `BuildSyncSelection`, `RestorePersistedSelection`, `DiscoverAgents` | the same sync for the TUI, without flag parsing |
| `lsh orchestrator mode <full-delegation\|status> [--json]` | `RunOrchestratorMode`, `ReadOrchestratorMode`, `SetOrchestratorMode` | shows or confirms the orchestrator mode stored in the install state |
| install scope | `InstallScope`, `ResolveInstallScope`, `ResolveAgentConfigDir` | the `global` / `workspace` scope of install and sync |
| install input | `InstallInput`, `NormalizeInstallFlags` and validators | turns parsed install flags into a validated selection (used by unit C1) |
| retired components | the three cleanup steps and `renderRetiredCleanup` | removes, once, what retired components (`gga`, `context7`) and a stale Engram rule left behind |
| state lock | `withInstallStateLock` | serializes read-modify-write cycles of the install state |

`internal/app` dispatches `sync` to `RunSync` and prints `RenderSyncReport`
(also on a `*PartialSyncError`, whose error it still returns), and
`orchestrator mode …` to `RunOrchestratorMode(args after "mode", stdout)`.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/pipeline` | `Step`, `StagePlan`, `ExecutionResult`, `NewOrchestrator`, `DefaultRollbackPolicy`, `Orchestrator.Execute`/`Rollback` |
| `internal/backup` | `NewSnapshotter`, `BackupSourceSync` (through C1's `prepareBackupStep`) |
| `internal/planner` | `MVPGraph`, `Graph.Has`, `NewResolver(...).Resolve` (component order) |
| `internal/verify` | `Check`, `RunChecks`, `BuildReport`, `Report`, `RenderReport`, `CheckStatusWarning`, `VerificationIssuesMessage`, `VerificationIssuesMessageForCommand` |
| `internal/state` | `Read`, `Write`, `WriteReconciled`, `Path`, `BackupsDir`, `InstallState` (fields `Persona`, `PersonaPresent`, `OrchestratorMode`, `CommunityTools`, `CommunityToolsConfigured`, `SelectionConfigured`, `ClaudeModelAssignments`, `ClaudePhaseAssignments`, `InstalledBinaryVersion`, `ManagedAssetDigest`, `LastSyncedAt`; methods `RestoreSelection`, `ListsComponent`, `DropRetiredComponents`, `EffectiveOrchestratorMode`), `OrchestratorModeFullDelegation` (`"full-delegation"`) |
| `internal/statecoord` | `WithLock` |
| `internal/agents` | `ReadSelectionScope` and its modes, `NewDefaultRegistry`, `DiscoverInstalled`, `Adapter` methods (`Agent`, `SupportsSkills`, `SkillsDir`, `SupportsSystemPrompt`, `SystemPromptFile`, `SupportsOutputStyles`, `OutputStyleDir`, `SettingsPath`, `SubAgentsDir`) |
| `internal/agents/claude` | `RulePath`, `RuleEngram`, `RuleCommits`, `RuleCodeGraph`, `RemoveRule` |
| `internal/components/engram` | `InjectOptions`, `InjectWithOptions`, `InjectWorkspaceWithOptions`, `ClaudeEngramConfigured` |
| `internal/components/skills` | `Inject`, `DirectoryPaths` |
| `internal/components/permissions` | `Inject` |
| `internal/components/persona` | `ResourcePlanFor(...).OutputStylePaths(dir)` (`.Write`, `.Backup`) |
| `internal/components/reviewassets` | `NativeAgentFileNames`, `OwnershipLedgerFilename`, `ThemesDir`, `ThemeFileNames`, `StatusLineSupported`, `StatusLineScriptPath` |
| `internal/components/communitytool` | `CodeGraphManagedPaths`, `HasAnyCodeGraphGuidance`, `HasManagedCodeGraphGuidance`, `DetectStatus`, `DetectorFunc`, `RefreshCodeGraphGuidanceIfConfigured`, `InjectCodeGraphGuidance`, `CleanLegacyCodeGraphGuidance`, `RemoveClaudeCodeGraphRule`, `Runner`, `AvailabilityAvailable` |
| `internal/components/retired` | `GGAPaths`, `RemoveGGA`, `Context7ConfigPath`, `RemoveContext7` |
| `internal/components/filemerge` | `WriteFileAtomicMode` |
| `internal/catalog` | `AllAgents`, `MVPComponents`, `MVPSkills` |
| `internal/model` | IDs, `Selection` (`HasCommunityTool`), `DefaultComponents`, `ClaudePhaseAssignment.Valid` |
| `internal/system` | `DetectionResult` (`Configs[].Agent/.Exists`), `EnsureCommandDir` |
| standard library | `flag`, `encoding/json`, `os/exec` (the CodeGraph runner) |

## 2. `lsh sync`

### 2.1 Flags and help

`ParseSyncFlags(args)` uses a `flag.FlagSet` named `sync` with
`ContinueOnError`:

| Flag | Kind | Usage text |
|---|---|---|
| `-agent`, `-agents` | list | `comma-separated list` |
| `-skill`, `-skills` | list | `comma-separated list` |
| `-strict-tdd` | bool | `retired: ODD uses applicable test-first development by default` |
| `-include-permissions` | bool | `include permissions component in sync` |
| `-scope` | string, default empty | `sync scope: global (default) or workspace — env: LSH_INSTALL_SCOPE` |
| `-dry-run` | bool | `preview plan without executing` |

A list flag (C1's `registerListFlag`) splits each occurrence on commas, trims
every item, drops empty items and appends to the field; repeated and aliased
flags accumulate in order (`--agents " a, ,b" --agent c` gives `a b c`).

Errors, each with the zero `SyncFlags`:

1. A parse error (unknown flag, bad value, `-h`/`-help`): the flag package's
   error text, then ` — run ` + backticked `lsh sync --help` + ` for the
   supported flags:`, a newline and the FlagSet's own usage block (from
   `Usage of sync:`, trailing newlines removed). Without a usage block the
   message ends after `flags`. Example (exact):

   ```text
   flag provided but not defined: -bogus — run `lsh sync --help` for the supported flags:
   Usage of sync:
     -agent value
       	comma-separated list
     -agents value
       	comma-separated list
     -dry-run
       	preview plan without executing
     -include-permissions
       	include permissions component in sync
     -scope string
       	sync scope: global (default) or workspace — env: LSH_INSTALL_SCOPE
     -skill value
       	comma-separated list
     -skills value
       	comma-separated list
     -strict-tdd
       	retired: ODD uses applicable test-first development by default
   ```

   (each flag line has two leading spaces, each usage line four spaces and a
   tab). `-h` starts with `flag: help requested`; a bad boolean with
   `invalid boolean value "maybe" for -dry-run: parse error`.
2. `-strict-tdd` given in any form (also `=false`):

   ```text
   --strict-tdd is retired: ODD uses applicable test-first development by default; rerun `lsh sync` without --strict-tdd (retain any other flags)
   ```
3. A positional argument `<a>` (first one named):

   ```text
   unexpected sync argument "<a>" — pass agents with the --agent <a> flag, not a positional argument
   ```

Otherwise the flags are returned. Three unexported booleans record whether
`-skill/-skills`, `-strict-tdd` and `-include-permissions` were given
explicitly (any value); `RestorePersistedSelection` reads them. `-scope` is
not validated here.

`PrintSyncHelp(w)` writes exactly (ends with one newline; `internal/app`
prints it for `sync --help`):

```text
USAGE
  lsh sync [flags]

FLAGS
  --agent, --agents <list>           Agents to sync
  --skill, --skills <list>           Skills to sync
  --strict-tdd                       Retired (rejected); applicable test-first ODD is default
  --include-permissions              Include permissions component
  --scope global|workspace           Sync scope (env: LSH_INSTALL_SCOPE)
                                     workspace refreshes only workspace-scoped files and never mutates global state, backups, plugins, or routing guidance; components managed only globally are skipped
  --dry-run                          Preview plan without executing
  --help, -h                         Show this help
```

### 2.2 Selection

`BuildSyncSelection(flags, agentIDs)` returns a selection with `Agents =
agentIDs`, components `persona, engram, skills` (+ `permissions` when
`IncludePermissions`), `SDDMode = flags.SDDMode`, `Skills` = the flag skills
as IDs (nil when none), `Preset = full-gentleman`, and nothing else (persona
empty, community tools nil).

`RestorePersistedSelection(selection, persisted, flags)`:

- does nothing unless `persisted.SelectionConfigured`;
- otherwise `persisted.RestoreSelection(selection)` replaces the selection's
  components, skills, preset and mode with the stored ones;
- if skills were given explicitly, the caller's skills are put back and
  `skills` is moved to the end of the component list (added if missing);
- if `-include-permissions` was given explicitly, `permissions` is removed and,
  when its value is true, appended at the end.

`installOrderedComponents(components)` orders the components as the install
planner would (the planner's resolution of the known ones, keeping only those
given), then appends unknown ones in their original order; a planner error
returns the input unchanged. With the default set the order is `persona,
engram, skills[, permissions]` (persona first because it rewrites whole
prompt files).

`DiscoverAgents(home)`: with a stored selection (`agents.ReadSelectionScope`
configured) the stored agents that have an adapter, even none; with an
unreadable state `nil`; with no state file the agents the default registry
discovers on disk (an empty home discovers none). A registry error gives
`nil`.

`asAgentIDs(values)` accepts only IDs of `catalog.AllAgents()`; the first
unknown value fails with
`unsupported agent "<v>" (valid: <sorted IDs joined by ", ">)`, today
`unsupported agent "cluade" (valid: claude-code)`.

### 2.3 `RunSync(args)`, in order

1. `ParseSyncFlags`; its error is returned as is.
2. Scope: `ResolveInstallScope(flags.Scope)` (3.1); error returned as is.
3. Home: `osUserHomeDir()` (C1's seam); error
   `resolve user home directory: <cause>`.
4. Agents: `asAgentIDs(flags.Agents)` when given (error returned as is, zero
   result), else `DiscoverAgents(home)`; then de-duplicated (first wins).
5. `selection = BuildSyncSelection(flags, agents)`.
6. `state.Read(home)` once; `validatePersistedSyncState` (2.6). On error the
   result carries `Agents` and `Selection` and the error is returned; nothing
   is written.
7. `RestorePersistedSelection`, then `restorePersistedCommunityTools` (2.7).
8. Model assignments: when the selection has no phase assignments and the
   state has some, they are copied except the key `orchestrator` and except
   invalid ones (`model.ClaudePhaseAssignment.Valid`). Then, when the
   selection has neither phase nor legacy assignments and the state has
   legacy ones, those are copied except `orchestrator`.
9. Persona: `applyResolvedPersona` with the stored persona (2.6).
10. Dry run (`-dry-run`): result `{Agents, Selection, DryRun: true}`; the
    zero-agent rule (2.5) may end it as a no-op; otherwise the sync runtime is
    built (2.4), the retired-cleanup flags are set (global scope only), the
    stage plan is built and stored in `Plan`; when the plan's backup step
    carries a target-resolution error the run fails with
    `resolve backup targets: <cause>`. Nothing is executed or written (a
    workspace dry run creates and removes its temporary snapshot directory).
11. Otherwise `runSyncWithSelectionScope` (2.5) with the state read in 6; the
    result is passed through `finishPartialSync` with no extra skipped agents
    and `DryRun` is false.

`finishPartialSync(result, err, skipped)` prepends `skipped` to
`result.SkippedAgents`; when `err` is nil and the list is not empty, the
error becomes `&PartialSyncError{Skipped: result.SkippedAgents}`.

### 2.4 Runtime and stage plan

`newSyncRuntimeWithScope(home, selection, scope)`: the workspace directory is
the process working directory (`os.Getwd`, error ignored); the backup root is
`state.BackupsDir(home)`. For the workspace scope a temporary directory
`lsh-rollback-*` is created in the system temp dir (error
`create workspace sync snapshot directory: <cause>`), used as the rollback
snapshot directory, and the backup root is empty. For the global scope the
compatibility transaction of unit C3 is created (on this platform always
nil). The runtime records home, workspace, scope, selection, the agents of
the selection, the backup root, a `runtimeState` and accumulators.

`syncRuntime.stagePlan()` (called through the variable `syncStagePlan` on
the real path):

- Targets: `syncBackupTargetsScoped` (2.8). When the GGA cleanup is on, the
  `retired.GGAPaths(home)` are added; with the Context7 cleanup
  `retired.Context7ConfigPath(home)`; when `staleEngramRule` holds (2.10) the
  Engram rule path. The list is re-sorted after each addition and stored as
  the runtime's managed paths.
- Prepare: one C1 `prepareBackupStep` with ID `prepare:backup-snapshot`, the
  snapshot directory `<backup root>/<UTC now as 20060102150405.000000000>`
  (the workspace scope uses its temp directory), the targets and their
  resolution error, `deferPrune: true`, source `backup.BackupSourceSync`,
  description `pre-sync snapshot`, `appVersion: AppVersion`.
- Apply, in order:
  1. C1 `rollbackRestoreStep` `apply:rollback-restore` (restores the snapshot
     on rollback);
  2. `cleanup:retired:gga`, `cleanup:retired:context7`,
     `cleanup:retired:engram-rule` when on (2.10), each recording removed
     paths as changed files;
  3. one `componentSyncStep` per component in `installOrderedComponents`
     order, ID `sync:component:<component>` (2.9);
  4. global scope and `skills` selected: C3's `compatibilitySkillsRefreshStep`
     with ID `sync:compatibility-skills-refresh`, the selection's components,
     the changed-files accumulator, the runtime transaction and
     `anchored: usesAnchoredCompatibilityTransaction()`;
  5. per agent with native review support (`nativeReviewAgentSupported`):
     C1's `nativeReviewAgentStep` `sync:agent:native-review:<agent>`, with the
     changed-files accumulator and the runtime state;
  6. per agent: C1's `agentRoutingGuidanceStep`
     `sync:agent-guidance:<agent>` with the selection's model and phase
     assignments, `promptOnly` true for Claude Code under the workspace scope,
     no module opt-in, and the changed-files accumulator;
  7. global scope with CodeGraph selected: `codeGraphGuidanceSyncStep`
     `sync:community-tool:codegraph-guidance` (2.11), with
     `guidanceBeforeSync = communitytool.HasAnyCodeGraphGuidance(home)`
     evaluated while the plan is built; global scope without CodeGraph:
     `codeGraphRuleCleanupSyncStep`
     `sync:community-tool:codegraph-rule-cleanup`.

For one Claude Code agent in a fresh home the plan is
`prepare:backup-snapshot`; `apply:rollback-restore`,
`sync:component:persona`, `sync:component:engram`, `sync:component:skills`,
`sync:compatibility-skills-refresh`, `sync:agent:native-review:claude-code`,
`sync:agent-guidance:claude-code`,
`sync:community-tool:codegraph-rule-cleanup` (1 prepare, 8 apply steps).

### 2.5 `runSyncWithSelectionScope(home, selection, scope, persisted, readErr)`

1. `validatePersistedSyncState(persisted, readErr)`; error returned with
   `{Agents, Selection}`.
2. `restorePersistedCommunityTools`; persona resolved when empty
   (`applyResolvedPersona` with the stored persona).
3. Zero-agent rule (`zeroAgentSyncNoOp`): with agents, continue. Without
   agents: workspace scope → `NoOp: true`, done; global scope → C3's
   `compatibilitySkillsRefreshable(home, selection)` (its error is
   returned); refreshable → continue (only the shared skills directory is
   refreshed); otherwise `NoOp: true`, done. Nothing is written in the
   no-op cases.
4. Runtime (2.4); its error returned. Deferred, in this order of release:
   snapshot finalization (`finalizeSnapshot(discard)`), rollback-snapshot
   cleanup, compatibility-transaction cleanup.
5. GGA and Context7 cleanups are on only for the global scope and only when
   the state still lists the component (`retiredGGAListed`,
   `retiredContext7Listed`).
6. `plan = syncStagePlan(runtime)`; stored in `Plan`.
7. Pre-sync snapshot of the managed paths (`snapshotSyncFiles`, 2.12); its
   error is returned.
8. A pipeline orchestrator with the default rollback policy executes the
   plan; the compatibility transaction's changed files are read. A failed
   execution returns `execute sync pipeline: <cause>` (the pipeline already
   rolled back the applied steps, so every managed file is as before; the
   state file is not touched).
9. Manual actions: native-review preserved-file actions, then workspace skip
   notices; skipped agents; warnings (deduplicated, blank ones dropped).
10. Changed files: `compareChangedSyncFiles(candidates, before)` (by default
    `changedSyncFiles`): of the de-duplicated candidate paths, those whose
    content differs from the snapshot, that did not exist before, or that
    existed and are now gone. An error (`compare managed sync file "<p>": <cause>`)
    rolls back (`rollbackPostApplyError`) and is returned. The compatibility
    changes are appended and the list de-duplicated; `FilesChanged` is its
    length; `NoOp` is true when it is 0. `ChangedFiles` is nil when nothing
    changed.
11. Verification (2.13), then `withFailedSyncVerificationNote`. When not
    ready the error is `post-sync verification failed:\n<verify.RenderReport>`;
    when the report requires a rollback (always, for these checks) the
    applied steps are rolled back and that error (joined with any rollback
    error) is returned.
12. Writer identity: `deriveManagedAssetWriter()` (C1's seam); error
    `derive managed asset writer identity: <cause>`, rolled back.
13. Global scope only: `persistSyncManagedAssetState` (2.14); error
    `persist sync managed asset state: <cause>`, the applied steps are rolled
    back and a rollback error is joined.
14. The new snapshot is discarded when the run was a no-op without a
    verification error; otherwise deferred retention pruning runs. Returns
    the result and the verification error (nil when ready).

`RunSyncWithSelection(home, selection)` is
`RunSyncWithSelectionScope(home, selection, ScopeGlobal)`.
`RunSyncWithSelectionScope(home, selection, scope)`:

1. the scope must be `global` or `workspace`, else
   `unsupported scope "<s>" (valid: global, workspace)` with a zero result;
2. a non-empty persona is validated before anything else: blank →
   `validate selected persona: whitespace-only persona is not valid`; unknown →
   `validate selected persona: unsupported persona "<p>"`; both with
   `{Agents, Selection}`; a valid one is normalized (`gentleman`, `custom` →
   `neutral`);
3. `state.Read(home)`: an error other than "not exist" →
   `read persisted installation state: <cause>` with `{Agents, Selection}`;
4. `runSyncWithSelectionScope`, then `finishPartialSync` with no extra
   skipped agents.

The programmatic path does not restore the stored selection or model
assignments (the TUI does that itself before calling).

### 2.6 Persisted state rules

`validatePersistedSyncState(persisted, readErr)`:

| Condition | Result |
|---|---|
| read error "not exist" | ok (fresh home) |
| other read error | `read persisted installation state: <cause>` (for example `… unexpected end of JSON input`) |
| persona key present with `""` | `validate persisted persona: explicitly empty persona is not valid` |
| persona absent | ok |
| persona of blanks only | `validate persisted persona: whitespace-only persona is not valid` |
| persona not normalizable | `validate persisted persona: unsupported persona "<p>"` |
| otherwise | ok |

`normalizePersona(v)`: after trimming, `""`, `neutral`, `gentleman`, `custom`
→ `neutral`; anything else → `unsupported persona "<v>"` (the untrimmed
value). `applyResolvedPersona(selection, stored)`: keeps a non-empty
selection persona; else the normalized stored persona; else `neutral`.

### 2.7 Community tools

`restorePersistedCommunityTools(home, selection, persisted)`: a non-nil
selection list is kept. Otherwise, when the state has
`CommunityToolsConfigured`, the stored names that are `codegraph` (others
dropped; the result is an empty, non-nil list when none). Otherwise, when
`communitytool.HasManagedCodeGraphGuidance(home)`, `[codegraph]`. Otherwise
nil (so a sync in a home with no record of CodeGraph treats it as
deselected and removes the CodeGraph rule).

### 2.8 Backup targets

`syncBackupTargetsScoped(home, workspace, scope, selection, adapters)` returns
a sorted, de-duplicated list (or an error). Under the workspace scope, every
per-component adapter list is first filtered by `workspaceScopedAdapters`
(drops agents whose writes for the component are global-only: every agent for
`permissions`), and at the end every path under the home but not under the
workspace (`pathUnderHomeOnly`) is dropped. Sources, for each selected
component except `sdd`:

- `syncComponentPathsWithWorkspaceScoped`: for `persona`,
  `syncPersonaPathsWithWorkspaceScoped` (per adapter with a system prompt:
  the Claude commits rule under the injection dir when C1's
  `claudeRulesDelivery` holds, else the system prompt file; plus, with output
  styles, the persona plan's written style file and the settings file); for
  others C1's `componentPathsWithWorkspaceScoped`;
- C1's `claudePromptMigrationBackupTargets`;
- for `persona`, every output-style backup path of the persona plan.

Then: C1's `routingGuidancePaths`; the home settings file of Claude Code
(global scope only); for agents with native review files, the sub-agent
directory's ownership ledger and each agent file, the theme files (global
scope), and the status-line script plus home settings (global scope, when
supported); the adapter skill targets (with `skills` selected: the skills'
directory paths via `skills.DirectoryPaths(dir, selectedSkillIDs, "")` —
error `enumerate <agent> skill backup targets: <cause>` — and C1's
`skillSupportBackupTargets`); under the global scope, the compatibility
skill files of C3 when the shared directory exists; the CodeGraph managed
paths when CodeGraph is selected (global), else the Claude CodeGraph rule
path (global).

`pathUnder(path, dir)`: `filepath.Rel` succeeds and the result is not `..`
or a `../` path. `pathUnderHomeOnly(path, home, ws)`: not under `ws` and under
`home`.

### 2.9 Component steps

`componentSyncStep.Run()` resolves adapters for its agents (unknown IDs are
skipped). Under the workspace scope, for each adapter whose writes for the
component are global-only it records the manual action
`workspace scope skipped <component> for <agent>: managed only in the global scope`
and drops it. Per component, each adapter's target is C1's
`componentInjectionDirScoped`:

| Component | Action | Error |
|---|---|---|
| `engram` | version from C1's `resolveEngramVersion("engram")` (error ignored, empty version → full protocol section); `engram.InjectWorkspaceWithOptions` (workspace) or `engram.InjectWithOptions` (global) with that version; no binary install, no `engram setup` | `sync engram for "<agent>": <cause>` |
| `sdd` | nothing (legacy state stays readable) | — |
| `skills` | `selectedSkillIDs` empty → nothing; else `skills.Inject` | `sync skills for "<agent>": <cause>` |
| `permissions` | `permissions.Inject(home, adapter)`; warnings recorded | `sync permissions for "<agent>": <cause>` |
| `persona` | `injectSyncPersonaWorkspace` (workspace) or `injectSyncPersona` (global) — C1's seams — with the selection persona; warnings recorded | `sync persona for "<agent>": <cause>` |
| other | — | `component "<c>" is not supported in sync runtime` |

A changed result appends its files to the changed-files accumulator.

### 2.10 Retired cleanup

| Step | ID | Scheduled when | Action |
|---|---|---|---|
| `retiredGGACleanupStep{homeDir, changedFiles}` | `cleanup:retired:gga` | global scope, state lists `gga` | `retired.RemoveGGA(home)`; removed paths appended even on error; error returned as is |
| `retiredContext7CleanupStep{homeDir, changedFiles}` | `cleanup:retired:context7` | global scope, state lists `context7` | `retired.RemoveContext7(home)` (a user-edited entry stays) |
| `retiredEngramRuleCleanupStep{homeDir, changedFiles}` | `cleanup:retired:engram-rule` | `staleEngramRule` | `claude.RemoveRule(home, RuleEngram)`; the rule path is appended only when removed |

`staleEngramRule(home, scope, components, agents)` is true only for the
global scope, without `engram` in the components, with Claude Code among the
agents, when `<home>/.claude/rules/lsh-engram.md` exists and
`engram.ClaudeEngramConfigured(home)` is false. The paths of every scheduled
cleanup are backup targets, so a failed run restores them. None of the
steps has a `Rollback`.

`renderRetiredCleanup(b, plan)` writes, for each apply step with one of the
three IDs, in plan order:

```text
Retired cleanup: gga (removes the files leash managed for it, once; step cleanup:retired:gga)
Retired cleanup: context7 (removes the MCP entry leash installed in ~/.claude.json, once; step cleanup:retired:context7)
Retired cleanup: engram rule (removes ~/.claude/rules/lsh-engram.md while engram is not configured; step cleanup:retired:engram-rule)
```

### 2.11 CodeGraph steps and runner

`codeGraphGuidanceSyncStep` (pointer receivers; `ID`, `Run`, `Rollback`):
`Run` snapshots `communitytool.CodeGraphManagedPaths(home)` (error returned),
detects the CodeGraph CLI with C1's `cmdLookPath`, calls
`RefreshCodeGraphGuidanceIfConfigured(home, detector)`; when that reports
not configured, guidance existed before the sync and the CLI is available, it
injects the guidance (`InjectCodeGraphGuidance`) and counts as configured.
Errors: `sync CodeGraph guidance: <cause>`. When still not configured,
`CleanLegacyCodeGraphGuidance(home)` runs (error
`sync legacy CodeGraph guidance cleanup: <cause>`). Changed files are
appended. On any error the snapshot is restored and its error joined.
`Rollback` restores the snapshot.

`codeGraphRuleCleanupSyncStep` (pointer receivers): snapshots the Claude
CodeGraph rule path, removes it with `RemoveClaudeCodeGraphRule(home)` (error
`sync CodeGraph rule cleanup: <cause>` joined with a restore), appends the
path when removed. `Rollback` restores the snapshot.

`codeGraphHomeRunner{homeDir}.Run(name, args...)` runs the command (after
`system.EnsureCommandDir`) with combined output captured. When `homeDir`
differs (cleaned) from the real home, the environment is the process
environment with `HOME=<homeDir>` and `XDG_CONFIG_HOME=<homeDir>/.config`
replacing any previous values. On failure with output the error is
`<run error>: <trimmed output>`, else the run error.

### 2.12 Sync file snapshots

`syncFileSnapshot{exists, data, mode, symlink, linkTarget, targetPath, targetExists}`.

`snapshotSyncFiles(paths)` (paths de-duplicated, blanks dropped, map keyed
by path): a missing path → zero snapshot; a regular file → content and
permission bits; a symlink → its link text, the resolved final target
(relative links resolved against the link's directory, chains followed;
a cycle fails with `symlink cycle at "<p>"`) and, when the target exists, its
content and mode. Errors: `inspect managed sync file "<p>": <cause>`,
`read managed sync symlink "<p>": <cause>`,
`resolve managed sync symlink target for "<p>": <cause>`,
`snapshot managed sync symlink target "<t>": <cause>`,
`snapshot managed sync file "<p>": <cause>`.

`restoreSyncFiles(snapshots)` puts every path back, collecting all errors
(`errors.Join`): a path that did not exist is removed; a file is rewritten
through `writeSyncFileAtomic` (default `filemerge.WriteFileAtomicMode`) with
its old mode (mode `0600` when the recorded permission bits are 0) and then
chmod'ed to the recorded mode; a symlink gets its target rewritten (or
removed when it did not exist) and the link recreated with the old link
text. Errors: `remove newly created sync file "<p>": <cause>`,
`restore sync symlink target "<t>": <cause>`,
`restore sync symlink target mode "<t>": <cause>`,
`remove newly created sync symlink target "<t>": <cause>`,
`replace managed sync symlink "<p>": <cause>`,
`restore managed sync symlink "<p>": <cause>`,
`restore sync file "<p>": <cause>`, `restore sync file mode "<p>": <cause>`.

`dedupPaths(paths)`: nil for an empty input; otherwise first-seen order with
blank and repeated paths dropped.

### 2.13 Verification

`runPostSyncVerificationWithState(home, ws, scope, selection, state)` builds
one check per path, for each selected component except `sdd` (workspace:
global-only adapters dropped and home-only paths skipped): the sync paths of
2.8 (`engram` uses C1's `componentPathsWithWorkspaceScoped`). Each check has
ID `verify:sync:file:<path>`, description `synced file exists`, and fails with
the `os.Stat` error. The report is `verify.BuildReport` of the results.

`withFailedSyncVerificationNote(report)`: only when not ready and the final
note is exactly `verify.VerificationIssuesMessage`, the note becomes
``Installation completed with verification issues. Run `lsh sync` to retry the failed checks.``

### 2.14 State written by a sync

`persistSyncManagedAssetState(home, selection, writer)` runs under
`withInstallStateLock`: reads the latest state (missing → empty; other error →
`read install state for managed asset provenance: <cause>; run ` + backticked
`lsh install` + ` to rewrite <state path>`), sets `InstalledBinaryVersion =
AppVersion`, `ManagedAssetDigest = writer`, drops retired components, records
the selection's community tools (and `CommunityToolsConfigured`) only when the
state had none configured and the selection's list is not nil, sets
`LastSyncedAt` to now (UTC), and writes it with `state.WriteReconciled`
(error `persist managed asset provenance: <cause>`). After a first sync in a
fresh home `~/.lsh/state.json` holds only `installed_binary_version`,
`managed_asset_digest` (`sha256:…`) and `last_synced_at`. A workspace sync
never writes the state.

### 2.15 Report

`RenderSyncReport(result)` returns lines without the final newline.

No-op (`NoOp`):

```text
lsh sync — no managed sync actions needed
No agents were discovered or specified. Nothing to sync.
```

(the second line when there are no agents); with agents:
`Agents: <ids joined by ",">` then
`All managed assets are already up to date. No files changed.` when there
are no manual actions, else
`No managed files changed; review the manual actions below.` Then skipped
agents, warnings, manual actions (below).

Dry run (`DryRun`, checked after `NoOp`): `lsh sync — dry-run`,
`Agents: <ids or none>`, `Managed components: <c1, c2>` (only when there are
components; joined by `, `), `Prepare steps: <n>`, `Apply steps: <n>`, the
retired-cleanup lines (2.10), one `Would stop: <s>` per `DryRunStops`,
warnings.

Executed: `lsh sync — managed sync executed`,
`Agents synced: <ids or none>`, skipped agents,
`Managed components synced: <c1, c2>` (when any),
`Sync actions executed: <FilesChanged> files changed`, one `  - <path>` per
changed file, then — when verification is not ready — an empty line,
`Post-sync verification:` and `verify.RenderReport`; warnings; manual
actions.

- Skipped agents (when any): `Agents skipped: <a, b (part)>` then one
  `- <Action()>` line each.
- Warnings: `WARNING: <w>` per result warning, then `WARNING: <check error>`
  per verification check with status warning.
- Manual actions (when any): `Manual actions required:` then `- <action>`.

Exact examples (`$H` is the home):

```text
lsh sync — dry-run
Agents: claude-code
Managed components: persona, engram, skills
Prepare steps: 1
Apply steps: 8
```

```text
lsh sync — no managed sync actions needed
Agents: claude-code
All managed assets are already up to date. No files changed.
```

```text
lsh sync — managed sync executed
Agents synced: claude-code
Managed components synced: persona, engram, skills
Sync actions executed: 57 files changed
  - $H/.claude/rules/lsh-commits.md
  …
```

`SyncSkippedAgent.Action()`: with a part
``<agent> <part> were skipped: <reason>; then re-run `lsh sync` ``, else
``<agent> was skipped: <reason>; then re-run `lsh sync` `` (no trailing
space; the backticks are part of the text). `PartialSyncError.Error()`:
`partial sync: the other selected agents were synced; ` + the actions joined
by `; `.

### 2.16 Idempotence and files

- A second sync with current assets changes no file, reports the no-op text
  above, `FilesChanged == 0`, `ChangedFiles == nil`, and deletes the snapshot
  it created, so `~/.lsh/backups` keeps exactly one snapshot after two syncs.
  The state file is still rewritten (new `last_synced_at`).
- A sync with no agents in a fresh home writes nothing at all.
- A dry run writes nothing.
- A refused sync (bad flag, unknown agent, bad scope, unusable state) writes
  nothing.
- A failed apply step (for example a step appended through `syncStagePlan`)
  returns `execute sync pipeline: <cause>`, leaves every managed file and the
  state file byte-identical to before, and reports no changed files.
- A workspace sync writes only under the working directory
  (`.claude/CLAUDE.md`, `.claude/mcp/engram.json`, `.claude/settings.json`,
  `.claude/agents/…`, `.claude/skills/…`, `.claude/output-styles/…`), never
  rules, themes or the status line, and nothing under the home: no state, no
  backup (its snapshot lives in a temporary directory removed at the end).
  With `-include-permissions` the result is a no-op carrying the manual
  action `workspace scope skipped permissions for claude-code: managed only in the global scope`.

## 3. Scope, install input, orchestrator mode, lock

### 3.1 Scope

`type InstallScope string`; `ScopeGlobal = "global"`, `ScopeWorkspace =
"workspace"`; `scopeEnvVar = "LSH_INSTALL_SCOPE"`.

`ResolveInstallScope(flag)`: the trimmed flag, else the trimmed environment
variable, else `global`. The value must be exactly `global` or `workspace`
(case-sensitive, `parseInstallScope`), else
`unsupported scope "<value>" (valid: global, workspace)`.

`ResolveAgentConfigDir(scope, home, ws)`: `ws` for the workspace scope when
`ws` is not blank, else `home`.

### 3.2 `NormalizeInstallFlags(flags, detection)`

Returns `InstallInput{Selection, Scope, Channel, DryRun,
ClaudeOrchestratorModules}`, in this order of checks:

1. Agents: `asAgentIDs(flags.Agents)` when given, else the detected agents
   (`defaultAgentsFromDetection`: configs that exist with agent
   `claude-code`, else every catalog agent); de-duplicated.
2. Fixed: persona `neutral`, preset `full-gentleman`, community tools
   `[codegraph]`.
3. Components (`normalizeComponents`): none → `model.DefaultComponents()`
   (`engram, skills, permissions, persona`); otherwise every value must be a
   catalog MVP component (`unsupported component "<v>"`), de-duplicated in
   order.
4. Skills (`normalizeSkills`): none → nil; otherwise each must be a catalog
   MVP skill (`unsupported skill "<v>"`), de-duplicated.
5. SDD mode (`normalizeSDDMode`): blank → empty; `single` or `multi`; else
   `unsupported sdd-mode "<v>" (valid: single, multi)` (unreachable from the
   command line: no flag sets it).
6. Scope (3.1).
7. With `ClaudeOrchestratorModules`: a non-global scope fails with
   `--claude-orchestrator-modules requires --scope global, got "<scope>"; rerun lsh install --agent <agents> --scope global --claude-orchestrator-modules`;
   a selection without Claude Code fails with
   `--claude-orchestrator-modules requires the claude-code agent in the selection; rerun lsh install --agent <agents> --scope global --claude-orchestrator-modules`.
   `<agents>` is the selected agents plus `claude-code` when missing, joined
   by commas.
8. Channel: C1's `ResolveInstallChannel(flags.Channel)`.

`validateInstallModifierConsumers(flags, selection, components)` (called by
C1's `PrepareInstall` with the resolved component order): when skills were
given explicitly and `skills` is not among the components:

```text
--skill/--skills requires component skills in the resolved install plan; rerun lsh install with --component skills added to your existing component list, or remove --skill/--skills
```

`unique(items)` is a generic first-seen de-duplication
(`func unique[T comparable](items []T) []T`, never nil).

### 3.3 `lsh orchestrator mode`

`RunOrchestratorMode(args, stdout)`:

- No argument, or a first argument `help`, `-h`, `--help` (anything after it
  ignored): prints two lines and returns nil:

  ```text
  Usage: lsh orchestrator mode <full-delegation|status> [--json]
  Shows or confirms the Claude orchestrator workflow. Full delegation is the only mode: the parent session never implements and every repository edit goes to an lsh-work writer. A mode the state holds from an older release is read as full delegation. Setting the mode replaces any such stored value and runs 'lsh sync' so the installed guidance is re-rendered; status is read-only.
  ```
- The operation must be `full-delegation` or `status`. `organic`:

  ```text
  orchestrator mode "organic" was removed: full delegation is the only mode; use full-delegation or status (run `lsh orchestrator mode status` to see the current one)
  ```

  anything else (case-sensitive):

  ```text
  unknown orchestrator mode "<op>"; use full-delegation or status (run `lsh orchestrator mode status` to see the current one)
  ```
- Every further argument must be `--json` (repeats allowed), else

  ```text
  unexpected orchestrator mode argument "<arg>"; run `lsh orchestrator mode status` to see the current mode
  ```
- Home from `os.UserHomeDir()` (directly, not the C1 seam); error
  `resolve user home directory: <cause>`.
- `full-delegation`: `SetOrchestratorMode(home, "full-delegation")` (error
  returned as is); when it changed the state, `orchestratorModeSync()` runs
  (default: `RunSync(nil)`, result ignored); its error is
  `orchestrator mode saved but the sync failed; run 'lsh sync' to re-render: <cause>`
  (the mode stays saved, nothing printed).
- Then `ReadOrchestratorMode(home)` (error returned) and output:
  - `--json`: `json.MarshalIndent(result, "", "  ")` and a newline, with
    `OrchestratorModeResult{Schema: "lsh.orchestrator-mode/v1", Operation,
    Mode: <effective>, Stored, Default: Stored == "", Changed}` and JSON keys
    `schema`, `operation`, `mode`, `stored`, `default`, `changed`;
  - `status`: `orchestrator mode: <effective> (default|set)`;
  - changed: `orchestrator mode: <effective>; guidance re-rendered`;
  - otherwise: `orchestrator mode already <effective>; nothing to do`.

`ReadOrchestratorMode(home)`: reads the state (missing is fine; other errors
`read orchestrator mode: <cause>`); `stored` is the stored mode when it is
`full-delegation`, else `""` (a retired `organic` reads as the default);
`effective` is always `full-delegation`.

`SetOrchestratorMode(home, mode)` under `withInstallStateLock`: reads the
state (missing → empty; other error `read orchestrator mode: <cause>`); when
the stored mode is empty or already `mode`, nothing changes (`false`);
otherwise stores `mode` with `state.Write` (error
`persist orchestrator mode: <cause>`) and returns `true`. A lock failure is
returned as is (`acquire install state lock: …`) with `false`, and the state
is untouched.

### 3.4 Lock

`withInstallStateLock(home, operation)` is `statecoord.WithLock(home,
operation)`: one non-blocking attempt on the lock file
`<resolved home>/.lsh/state.json.lock` (the same lock the review engine
takes), not reentrant; contention or a missing home fails with
`acquire install state lock: <cause>` and the operation does not run. The
empty lock file stays on disk after release. Users: `SetOrchestratorMode`,
`persistSyncManagedAssetState`, C1's `persistInstallState`, and
`review_mode.go`.

## 4. Environment

| Variable | Effect |
|---|---|
| `HOME` | home directory (through C1's `osUserHomeDir` for sync, `os.UserHomeDir` for the mode command) |
| `LSH_INSTALL_SCOPE` | default scope (3.1) |
| `LSH_HOME` | relocates `~/.lsh` (state, lock, backups) through `internal/state` |
| `XDG_CONFIG_HOME` | overridden for CodeGraph commands run for another home (2.11) |

## 5. Edge cases (summary)

- Duplicate agents are collapsed before anything else.
- A stored selection with no agents is authoritative: discovery returns none
  and the sync is a no-op (unless the shared skills directory needs a
  refresh).
- An unreadable state stops discovery (no agents) and then the sync itself.
- The stored persona `gentleman` or `custom` reads as `neutral`.
- The scope flag is validated by `RunSync`, not by `ParseSyncFlags`.

## 6. Seam

### 6.1 Identifiers the unit defines and others use

Used by other packages (`internal/app`, `internal/tui`, `internal/update`):
`SyncFlags`, `PartialSyncError` (field `Skipped`), `SyncSkippedAgent`
(method `Action`), `SyncResult` (fields `ChangedFiles`, `ManualActions`),
`ParseSyncFlags` (indirectly), `PrintSyncHelp`, `BuildSyncSelection`,
`RestorePersistedSelection`, `DiscoverAgents`, `RunSync`,
`RunSyncWithSelection`, `RenderSyncReport`, `RunOrchestratorMode`,
`NormalizeInstallFlags` (app parity test). Exact shapes:

```go
type SyncFlags struct {
	Agents             []string
	Skills             []string
	SDDMode            string
	StrictTDD          bool
	IncludePermissions bool
	Scope              string
	DryRun             bool
	// plus three unexported booleans: explicit -skill/-skills,
	// -strict-tdd, -include-permissions (2.1); names are free
}
type SyncResult struct {
	Agents        []model.AgentID
	Selection     model.Selection
	Plan          pipeline.StagePlan
	Execution     pipeline.ExecutionResult
	Verify        verify.Report
	DryRun        bool
	NoOp          bool
	FilesChanged  int
	ChangedFiles  []string
	ManualActions []string
	Warnings      []string
	DryRunStops   []string
	SkippedAgents []SyncSkippedAgent
}
type SyncSkippedAgent struct {
	Agent  model.AgentID
	Part   string
	Reason string
}
func (s SyncSkippedAgent) Action() string
type PartialSyncError struct{ Skipped []SyncSkippedAgent }
func (e *PartialSyncError) Error() string // pointer receiver; callers use errors.As with *PartialSyncError

func ParseSyncFlags(args []string) (SyncFlags, error)
func PrintSyncHelp(w io.Writer)
func BuildSyncSelection(flags SyncFlags, agentIDs []model.AgentID) model.Selection
func RestorePersistedSelection(selection *model.Selection, persisted state.InstallState, flags SyncFlags)
func DiscoverAgents(homeDir string) []model.AgentID
func RunSync(args []string) (SyncResult, error)
func RunSyncWithSelection(homeDir string, selection model.Selection) (SyncResult, error)
func RunSyncWithSelectionScope(homeDir string, selection model.Selection, scope InstallScope) (SyncResult, error)
func RenderSyncReport(result SyncResult) string

const OrchestratorModeSchema = "lsh.orchestrator-mode/v1"
type OrchestratorModeResult struct {
	Schema    string `json:"schema"`
	Operation string `json:"operation"`
	Mode      string `json:"mode"`
	Stored    string `json:"stored"`
	Default   bool   `json:"default"`
	Changed   bool   `json:"changed"`
}
func RunOrchestratorMode(args []string, stdout io.Writer) error
func ReadOrchestratorMode(home string) (stored, effective string, err error)
func SetOrchestratorMode(home, mode string) (bool, error)

type InstallScope string
const (
	ScopeGlobal    InstallScope = "global"
	ScopeWorkspace InstallScope = "workspace"
	scopeEnvVar                 = "LSH_INSTALL_SCOPE"
)
func ResolveInstallScope(flagValue string) (InstallScope, error)
func ResolveAgentConfigDir(scope InstallScope, homeDir, workspaceDir string) string

type InstallInput struct {
	Selection                 model.Selection
	Scope                     InstallScope
	Channel                   InstallChannel
	DryRun                    bool
	ClaudeOrchestratorModules bool
}
func NormalizeInstallFlags(flags InstallFlags, detection system.DetectionResult) (InstallInput, error)
```

Used by unit C1 (`run.go`, `dryrun.go`):

| Identifier | Shape | Use in C1 |
|---|---|---|
| `InstallInput`, `NormalizeInstallFlags` | above | `PrepareInstall` |
| `validateInstallModifierConsumers` | `func(flags InstallFlags, selection model.Selection, components []model.ComponentID) error` | `PrepareInstall` |
| `InstallScope`, `ScopeGlobal`, `ScopeWorkspace`, `ResolveAgentConfigDir` | above | everywhere in install |
| `withInstallStateLock` | `func(homeDir string, operation func() error) error` | `persistInstallState` (also `review_mode.go`) |
| `retiredGGAListed`, `retiredContext7Listed` | `func(state.InstallState) bool` | install plan |
| `retiredGGACleanupStep`, `retiredContext7CleanupStep`, `retiredEngramRuleCleanupStep` | `struct{ homeDir string; changedFiles *[]string }`, value receivers `ID() string`, `Run() error` | install appends them with only `homeDir` |
| `staleEngramRule` | `func(homeDir string, scope InstallScope, components []model.ComponentID, agentIDs []model.AgentID) bool` | install plan |
| `renderRetiredCleanup` | `func(b *strings.Builder, plan pipeline.StagePlan)` | `RenderDryRun` |
| `syncFileSnapshot` | the struct of 2.12 | field type of C1's `publishedGuidanceStep` |

Unexported identifiers that test files use (same name, same shape):

| Identifier | Shape | Notes |
|---|---|---|
| `syncRuntime` | struct with at least `homeDir, workspaceDir string; scope InstallScope; selection model.Selection; agentIDs []model.AgentID; backupRoot string; state *runtimeState; managedPaths []string; changedFiles []string` | tests build it with keyed literals and read these fields |
| `(*syncRuntime).stagePlan` | `func() pipeline.StagePlan` | |
| `newSyncRuntimeWithScope` | `func(homeDir string, selection model.Selection, scope InstallScope) (*syncRuntime, error)` | |
| `syncStagePlan` | `var syncStagePlan = func(runtime *syncRuntime) pipeline.StagePlan` | **reassigned** to add failing steps |
| `compareChangedSyncFiles` | `var compareChangedSyncFiles = changedSyncFiles` (`func([]string, map[string]syncFileSnapshot) ([]string, error)`) | **reassigned** |
| `writeSyncFileAtomic` | `var writeSyncFileAtomic = filemerge.WriteFileAtomicMode` | **reassigned** |
| `orchestratorModeSync` | `var orchestratorModeSync = func() error` | **reassigned** |
| `syncBackupTargetsScoped` | `func(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter) ([]string, error)` | |
| `syncPersonaPathsWithWorkspaceScoped` | `func(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter) []string` | |
| `pathUnder`, `pathUnderHomeOnly` | `func(path, dir string) bool`, `func(path, homeDir, workspaceDir string) bool` | |
| `componentSyncStep` | struct with at least `id string; component model.ComponentID; homeDir, workspaceDir string; scope InstallScope; agents []model.AgentID; selection model.Selection; changedFiles *[]string; skipped *[]string; state *runtimeState`; value receivers `ID`, `Run` | tests use `id, component, homeDir, agents, selection, changedFiles` and a nil `state` (must not panic: `runtimeState.addWarnings` is nil-safe) |
| `codeGraphGuidanceSyncStep` | struct with at least `id, homeDir string; runner communitytool.Runner; changedFiles *[]string; guidanceBeforeSync bool`; pointer receivers `ID`, `Run`, `Rollback` | |
| `codeGraphRuleCleanupSyncStep` | pointer receivers `ID`, `Run`, `Rollback` | |
| `codeGraphHomeRunner` | `struct{ homeDir string }`, `Run(name string, args ...string) error` | |
| `syncFileSnapshot` | struct of 2.12; tests read and build `exists, data, mode, symlink, linkTarget, targetPath, targetExists` | |
| `snapshotSyncFiles`, `restoreSyncFiles`, `dedupPaths` | `func([]string) (map[string]syncFileSnapshot, error)`, `func(map[string]syncFileSnapshot) error`, `func([]string) []string` | |
| `runSyncWithSelectionScope` | `func(homeDir string, selection model.Selection, scope InstallScope, persistedState state.InstallState, persistedStateErr error) (SyncResult, error)` | |
| `restorePersistedCommunityTools` | `func(homeDir string, selection *model.Selection, persisted state.InstallState)` | |
| `runPostSyncVerificationWithState` | `func(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, state *runtimeState) verify.Report` | |
| `withFailedSyncVerificationNote` | `func(verify.Report) verify.Report` | |
| `persistSyncManagedAssetState` | `func(homeDir string, selection model.Selection, writer string) error` | |
| `asAgentIDs` | `func([]string) ([]model.AgentID, error)` | |
| `normalizePersona` | `func(string) (model.PersonaID, error)` | |
| `normalizeComponents` | `func([]string) ([]model.ComponentID, error)` | |
| `normalizeSDDMode` | `func(string) (model.SDDModeID, error)` | |
| `defaultAgentsFromDetection` | `func(system.DetectionResult) []model.AgentID` | |
| `retiredGGAStepID`, `retiredContext7StepID` | constants `"cleanup:retired:gga"`, `"cleanup:retired:context7"` (and `retiredEngramRuleStepID = "cleanup:retired:engram-rule"`) | |

Count: 64 top-level identifiers, 65 struct fields and 7 explicit method uses
reach outside the unit (scanned with the type checker over every file of the
package, tests included, plus `cli.` references in other packages). Every
step type also implements `pipeline.Step` (`ID() string`, `Run() error`) and,
where stated, `pipeline.RollbackStep` (`Rollback() error`); the pipeline calls
them through those interfaces. Every other name in these files is internal
and free to change, as long as it does not collide with 6.2 or 6.4.

### 6.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these. From unit C1 (the mutual seam; shapes in `cli-c1.md`):

- `run.go` variables: `osUserHomeDir`, `cmdLookPath`, `injectSyncPersona`,
  `injectSyncPersonaWorkspace`, `deriveManagedAssetWriter`, `AppVersion`.
- `run.go` types used with keyed literals: `runtimeState` (fields
  `compatibilityTransaction`, `rollbackSnapshotDir`, `nativeReviewActions`,
  `warnings`; methods `addWarnings`, `cleanupCompatibilityTransaction`,
  `cleanupRollbackSnapshot`, `compatibilityChangedFiles`,
  `finalizeSnapshot`), `prepareBackupStep` (all eleven fields: `id`,
  `snapshotter`, `snapshotDir`, `targets`, `targetErr`, `state`,
  `backupRoot`, `deferPrune`, `source`, `description`, `appVersion`),
  `rollbackRestoreStep` (`id`, `state`, `homeDir`, `workspaceDir`),
  `nativeReviewAgentStep` (`id`, `agent`, `homeDir`, `workspaceDir`, `scope`,
  `selection`, `changedFiles`, `state`), `agentRoutingGuidanceStep`
  (`claudeModels`, `claudePhases`, `promptOnly`, `id`, `agent`, `homeDir`,
  `workspaceDir`, `scope`, `changedFiles`).
- `run.go` functions: `resolveAdapters`, `resolveEngramVersion`,
  `rollbackPostApplyError`, `nativeReviewAgentSupported`,
  `componentInjectionDirScoped`, `componentPathsWithWorkspaceScoped`,
  `claudePromptMigrationBackupTargets`, `claudeRulesDelivery`,
  `routingGuidancePaths`, `skillSupportBackupTargets`, `selectedSkillIDs`,
  `communityToolIDsToStrings`, `containsAgent`.
- `dryrun.go`: `joinAgentIDs`. `install.go`: `InstallFlags` (fields
  `Agents`, `Components`, `Skills`, `SDDMode`, `Scope`, `Channel`, `DryRun`,
  `ClaudeOrchestratorModules`), `registerListFlag`. `channel.go`:
  `InstallChannel`, `ResolveInstallChannel`.

From unit C3: `compatibilitySkillsRefreshStep` (all seven fields),
`needsCompatibilitySkillsRefresh`, `compatibilitySkillsDir`,
`compatibilitySkillsRefreshable`, `compatibilitySkillFiles`,
`usesAnchoredCompatibilityTransaction`, `newCompatibilityRefreshTransaction`.

### 6.3 File names

Keep the six file names; none has a build constraint.
`.refusal-ratchet-baseline.txt` keys entries by file (6.5), and
`retired_workflow_text_test.go` keys its allowlist by `internal/cli/validate.go`.

### 6.4 Names declared by test files

Non-test code must not declare: `assertCodeGraphRuleHoldsLatestGuidance`,
`backupHolds`, `backupTestTime`, `containsAny`, `countBackups`,
`engramDeselectedSelection`, `engramEntryJSON`, `failingSyncStep`,
`hasStepID`, `isolateSyncHome`, `managedContext7Entry`,
`markerMigrationFailureStep`, `mustInstallStateLockPath`, `mustWriteFile`,
`orchestratorModeHome`, `pathExists`, `planHasStep`, `readClaudeJSON`,
`retiredCleanupHome`, `retiredGGAFiles`, `runOrchestratorMode`,
`runSyncComponentSteps`, `runSyncInjectionSteps`, `seedRetiredContext7Home`,
`seedRetiredGGAHome`, `seedStaleEngramRule`, `setSyncTestHome`,
`snapshotTree`, `staleEngramRuleBody`, `stateListsContext7`,
`syncWithSettings`, `writeLegacyOrganicState`, every name starting with
`contractC1`, `contractC2`, `contractC3`, `contractC4`, and every `Test…`
name (the package's test files declare about 850 top-level names in all;
`go vet ./internal/cli` reports any collision).

### 6.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** names no function of these files. Every
  function must stay reachable from `cmd/lsh`.
- **Refusal ratchet** (`refusal_resolution_ratchet_test.go`, rule as in
  `cli-c3.md` 5.5). For this unit:
  - frozen in the baseline, must stay these literals in these files:
    `scope.go` `unsupported scope %q (valid: global, workspace)`;
    `sync.go` `component %q is not supported in sync runtime`,
    `post-sync verification failed:\n%s`, `symlink cycle at %q`,
    `unexpected sync argument %q — pass agents with the --agent %s flag, not a positional argument`;
    `validate.go` `unsupported agent %q (valid: %s)`,
    `unsupported component %q`, `unsupported persona %q`,
    `unsupported sdd-mode %q (valid: single, multi)`,
    `unsupported skill %q`;
  - name an `lsh` command and must keep doing so: the `--strict-tdd`
    message, the three orchestrator-mode errors, both
    `--claude-orchestrator-modules` errors and the orphan-modifier error
    (`rerun lsh install …`);
  - carry a `// refusal:by-design operator-knowledge: <reason>` marker on the
    same line today: the two `validate persisted persona: …` literals and
    `validate selected persona: whitespace-only persona is not valid`.
- **Guard-population marker**: `sync.go` has one, directly above the first
  `if` of `validatePersistedSyncState`:
  `guard:population persisted-sync-state-integrity fail-closed: <claim>`. It
  must keep the grammar and stay directly above an `if`, `switch` or
  `return`.
- **Retired workflow text** (`retired_workflow_text_test.go`): no string
  literal may match `(?i)sdd|openspec`, except the allowlisted
  `unsupported sdd-mode %q (valid: single, multi)` in `validate.go`, which
  must still appear there.
- **Runtime identity** (`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`):
  no literal may spell `--agent claude-code`; the modules errors build the
  agent list with `%s`.
- **Named review continuations**: no `lsh review <verb>` literal here.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Tests

Existing tests around the unit: `sync_test.go`, `sync_scope_test.go`,
`sync_noop_backup_test.go`, `sync_jsonc_comments_test.go`,
`sync_agent_selection_scope_test.go`, `sync_engram_rule_test.go`,
`sync_claude_jsonc_settings_test.go`, `sync_permissions_workspace_test.go`,
`sync_failed_verification_note_test.go`, `orchestrator_mode_test.go`,
`install_state_lock_test.go`, `scope_test.go`, `validate_test.go`,
`retired_cleanup_test.go`, `retired_context7_test.go`, and many install tests
of unit C1.

Added: `internal/cli/cli_c2_contract_test.go` (20 tests,
`TestContractC2…`). They drive `RunSync`, `RunSyncWithSelectionScope`,
`RunOrchestratorMode` and the exported helpers in a temporary `HOME`, with
`cmdLookPath` failing every lookup and the package `TestMain` stubs for
Engram; a workspace sync runs in a temporary working directory
(`t.Chdir`).

### Not pinned by a test

- The CodeGraph guidance refresh with a configured, available CLI and the
  CodeGraph runner (they run the external `codegraph` binary).
- The GGA, Context7 and Engram-rule removals themselves (only their
  scheduling and dry-run lines are pinned); they belong to
  `internal/components/retired` and `internal/agents/claude`.
- Symlinked managed files in `snapshotSyncFiles` / `restoreSyncFiles` and
  their error branches (need a failing filesystem).
- The verification-failure path (every managed file exists after a
  successful apply).
- `persistSyncManagedAssetState` failures and writer-identity failures.
- `--claude-orchestrator-modules` without Claude Code: unreachable, the
  catalog has only Claude Code and an empty agent list defaults to it.

## 8. Defects and oddities (pinned as-is)

1. **`PartialSyncError` is never produced**: nothing appends to the skipped
   agents, so `finishPartialSync` always gets an empty list; the type, the
   report section and the TUI handling are dead paths kept for the API.
2. **`DryRunStops` is never filled**; the `Would stop:` lines cannot appear.
3. **A no-op sync still rewrites the state file** (new `last_synced_at`,
   version and digest), although it reports that nothing changed.
4. **`orchestrator mode full-delegation` leaves an empty lock file**
   (`~/.lsh/state.json.lock`) even when nothing changes; any locked state
   write does.
5. **`help` and `-h` accept trailing arguments** (`orchestrator mode help
   extra` prints the help), and the mode command uses `os.UserHomeDir`
   instead of the package seam.
6. **`-strict-tdd=false` is also rejected** (any explicit use).
7. **The scope is case-sensitive** (`Global` is rejected) while the channel
   (C1) is not.
8. **The state is read twice without a lock in between**: the selection and
   persona come from the read at the start, while
   `persistSyncManagedAssetState` re-reads the state under the lock, so a
   change made meanwhile by another process is kept, but the sync applied
   the older selection.
9. **A stored selection restores only components, skills, preset and mode**;
   explicit `--skill` moves `skills` to the end of the component list, which
   changes nothing because components run in planner order.
10. **`codeGraphHomeRunner` appends the overridden variables in map order**,
    so the order of `HOME` and `XDG_CONFIG_HOME` in the child environment is
    not stable.
11. **`unsupported persona %q` quotes the untrimmed value** while the check
    trims it.
12. **`normalizeSDDMode` is unreachable from the command line** (no flag
    assigns `SDDMode`; the retired-workflow allowlist records it).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/install_state_lock_test.go` | deleted; rewritten in `tests-k1.md` |
| `internal/cli/orchestrator_mode_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/refusal_resolution_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/retired_cleanup_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/retired_context7_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/retired_workflow_text_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/scope_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_agent_selection_scope_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_claude_jsonc_settings_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_engram_rule_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_failed_verification_note_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_jsonc_comments_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_noop_backup_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_permissions_workspace_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_scope_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/validate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
