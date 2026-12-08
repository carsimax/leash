# K26: app dispatch, agentguidance module transaction, TestMains and testenv test files

Unit K26 replaces ten inherited test files that `test-triage.md` lists as `unsure` ("Unsure: decide before deleting"):

- five `internal/app` files (`install_modifier_preflight`, `install_prepared_dispatch`, `parity`, `update`, `upgrade`).
  `app.md` ("Not pinned by the contract test") says they are the only check of everything after system detection.
- two `internal/components/agentguidance` files (`orchestrator_module_install`, `orchestrator_module_transaction`).
  `components-agentguidance.md` ("Not pinned by a contract test") names them as the only check of the module plan and
  core transaction internals (3.8, 3.9), the preflight window and both rollback outcomes.
- two `TestMain` files (`internal/components/persona/main_test.go`, `internal/components/uninstall/main_test.go`).
  They are package scaffolding and safety-critical: they run before every test of their binary, contract tests
  included.
- `internal/testenv/isolate_test.go`.

No test here is COVERED. A writer rewrites every test function, both `TestMain`s and every helper below clean-room from
this document, and the ten originals are deleted in the same commit.

These files are not in scope and stay as they are (owner-written or already rewritten). The tests below depend on them:

- `internal/app/main_test.go` (`TestMain`, owner).
- `internal/app/home_fixtures_test.go` (K9: `setupMockHome`, `k9*`).
- `internal/components/uninstall/helpers_test.go` (owner).
- `internal/components/agentguidance/orchestrator_module_legacy_test.go` (owner: the module plan entry points and
  `buildClaudeTestModules`).
- `internal/testenv/isolate.go` (owner).

**Snapshot.** Branch `feat/own-license-rewrite` at `b4b49a905`, Go 1.27.3 on darwin/arm64. All 41 test functions in
scope pass today: 29 in `internal/app` (51 `=== RUN` lines, about 4.4 s; the slow ones run real detection and, for
`upgrade`, a real release check over the network), 11 in `internal/components/agentguidance` (45 `=== RUN` lines, about
0.6 s) and 1 in `internal/testenv`:

```
go test -count=1 -run '^(TestRunArgsOrphanInstallModifiersBeforeSelfUpdate|TestRunArgsPreparedInstallPreservesValidDispatch|TestInstallDefaultsMatchTUIModelDefaults|TestInstallPlannerParityWithTUISelection|TestGuardRejectsNonMacOS|TestGuardAcceptsDarwin|TestRunArgsNoCommandLaunchesTUI|TestRunArgsUnknownCommandReturnsError|TestRunArgsSyncDryRunIsDispatchedAndPrintsReport|TestRunArgsSyncUnknownFlagReturnsError|TestRunArgsSyncNoAgentsIsNoOp|TestMacOSDefaultProfileFallbackWhenDetectionEmpty|TestGuardFlowMacOSProfileExplicitlyPasses|TestRunUpdate_ReturnsErrorWhenChecksFail|TestRunUpgrade_ReturnsErrorBeforeExecutingWhenAllChecksFail|TestPartialUpdateChecks|TestRunUpgrade_DryRunDoesNotRestartAfterLshUpgrade|TestTUIUpgrade_DoesNotRestartBeforeModelCanRenderReport|TestRunUpgrade_ForwardsParsedArgsOnceWithoutReparsing|TestRunUpgrade_DryRunDoesNotPrintDoctorAdvisory|TestRunUpgrade_NonLshUpgradeDoesNotPrintDoctorAdvisory|TestRunUpgradeLshIsManualOnly|TestRunArgs_UpgradeDryRun|TestRunArgs_UpgradeNoArgs|TestRunArgs_UpgradeToolFilter|TestRunArgs_UpgradeOutput_BinariesOnly|TestRenderUpgradeReport_Empty|TestRenderUpgradeReport_DryRun|TestRenderUpgradeReport_PerToolSemantics_Deterministic)$' ./internal/app
go test -count=1 -run '^(TestAssertModuleFileNativePermissions|TestOrchestratorModuleInstall.*|TestOrchestratorCoreTransaction.*)$' ./internal/components/agentguidance
go test -count=1 ./internal/testenv ./internal/components/persona ./internal/components/uninstall
```

(No other test in agentguidance matches the two `TestOrchestrator…` prefixes.)

**Build constraints.** None of the ten files has a `//go:build` line. Several agentguidance tests depend on POSIX
permission bits and symlinks; the repository is macOS-only, so no tag is needed. One assertion was guarded by
`runtime.GOOS != "windows"`. The guard can be dropped, which is a no-op on macOS.

**Packages.** Every file is in the internal package of its directory (`app`, `agentguidance`, `persona`, `uninstall`),
except `isolate_test.go`, which is the external package `testenv_test`. A `TestMain` in the internal package governs
the whole test binary, so the external contract tests `persona_test` and `uninstall_test` run under it too.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Subtests | Proposed new file |
|---|---:|---:|---:|---|
| `app/install_modifier_preflight` | 72 | 1 | 4 | `app/install_post_detection_test.go` |
| `app/install_prepared_dispatch` | 41 | 1 | 4 | `app/install_post_detection_test.go` (same file) |
| `app/parity` | 210 | 11 | 0 | `app/install_post_detection_test.go` (A3, A4, A12; `runInstallForParity`) and `app/platform_guard_dispatch_test.go` (A5 to A11, A13) |
| `app/update` | 365 | 9 | 8 | `app/update_upgrade_seams_test.go` |
| `app/upgrade` | 273 | 7 | 6 | `app/upgrade_command_report_test.go` |
| `agentguidance/orchestrator_module_install` | 491 | 8 | 34 | `agentguidance/module_plan_lifecycle_test.go` |
| `agentguidance/orchestrator_module_transaction` | 130 | 3 | 0 | `agentguidance/module_core_publication_test.go` |
| `persona/main` | 18 | 0 (`TestMain`) | 0 | `persona/testmain_test.go` |
| `uninstall/main` | 18 | 0 (`TestMain`) | 0 | `uninstall/testmain_test.go` |
| `testenv/isolate` | 24 | 1 | 0 | `testenv/isolate_unset_test.go` (package `testenv_test`) |
| **total** | **1,642** | **41** | **56** | 9 new files |

None of the new names exists in its package, and no document names them (`ls`, `git grep` checked). Other documents
mention `testmain_test.go`, but always for other packages (`reviewtransaction`, `update`, `update/upgrade`,
`communitytool`, `cli`). The `testmain_test.go` name follows the convention set by K0 and K24.

**Test function names.** Reuse the 41 original names. No document or Go file cites any of them (see "References"), so
renaming is allowed but gains nothing. Watch for collisions in `internal/app`, where K9 added many `TestRunArgs…`
tests; `go vet` reports a duplicate. Keep the two `TestMain`s named `TestMain`.

## Shared declarations

**Overlay compile.** Each package was compiled with the originals replaced by a bare package clause:

```
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/app                         # 5 files emptied
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/components/agentguidance    # 2 files emptied
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/components/persona
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/components/uninstall
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/testenv
```

All five compile cleanly. **No kept file uses any declaration of the ten originals.** `git grep` on every helper name
confirms that no Go file outside the ten mentions them.

**Helpers declared in the originals.** Recreate each one in the new file that uses it. Nothing outside the unit depends
on the names, but `app.md` §2.3 lists three of them; keeping the names avoids editing it.

| Name and signature | Original | Users |
|---|---|---|
| `runInstallForParity(args []string, detection system.DetectionResult) (cli.InstallResult, error)` | `parity` | A4, A12 |
| `renderUpgradeReportForTest(results []upgrade.ToolUpgradeResult, dryRun bool) string` | `upgrade` | U5, U6, U7 |
| `envContains(values []string, needle string) bool` | `update` | **none (dead)** |
| `moduleInstallFixture(t) (base, configDir, dir string, modules []orchestratorModule)` | `orchestrator_module_install` | every M test except M1; not the T tests |
| `writeModuleTestFile(t, path, content string, mode fs.FileMode)` | same | M1 to M8, T fixture |
| `moduleLedgerJSON(files map[string]string) string` | same | M2 to M8, T fixture and T1 |
| `moduleHashes(modules []orchestratorModule) map[string]string` | same | M2, M3, M5, M7, T1 |
| `assertModuleFile(t, path, want string, mode fs.FileMode)` | same | M1 to M3, M5 to M8, T1, T3 |
| `snapshotModuleTree(t, root string) map[string]string` | same | M2, M4, M6, M7, T2 |
| `runModuleInstall(t, configDir string, modules []orchestratorModule) *orchestratorModuleInstall` | same | M2, M3, M6 |
| `coreTransactionUserCore` (const), `errCoreTransactionInjected` (var), `coreTransactionFixture` (type with methods `merge`, `mergedCore`), `newCoreTransactionFixture(t)` | `orchestrator_module_transaction` | T1 to T3 |

The T file uses `writeModuleTestFile`, `moduleLedgerJSON`, `moduleHashes`, `assertModuleFile` and
`snapshotModuleTree`, which are declared in the install file. Both new agentguidance files are in the same package, so
the helpers may stay in the M file.

**Dead helpers.** One: `envContains` (`update_test.go:175`), which nothing calls. Do not recreate it, and remove it from
`app.md` §2.3 (see "References"). There is also one dead assertion: in A1 the counter `updates` is never incremented,
so `self-update calls = %d, want 0` can never fail. It is a leftover from upstream self-update; see A1.

**Helpers the tests reuse (kept elsewhere; do not recreate).**

| Name | Defined in | Behavior relied on |
|---|---|---|
| `setupMockHome(t *testing.T, home string)` | `app/home_fixtures_test.go` (K9) | sets `HOME` and `USERPROFILE` to `home` with `os.Setenv`; restores both prior values in `t.Cleanup`. Used here by A1, A2 and D6 (one call each). K9 has 14 other calls, so it does not become dead |
| app `TestMain` | `app/main_test.go` (owner) | `os.MkdirTemp("", "lsh-app-test-home-")` becomes `HOME` for the whole binary before `m.Run`; removed afterwards. It does **not** call `testenv.Isolate` and does not set `USERPROFILE` |
| `prepareOrchestratorModuleInstall(configDir string, modules []orchestratorModule) (*orchestratorModuleInstall, error)` | `agentguidance/orchestrator_module_legacy_test.go` | the observed variant with a no-op observer |
| `prepareObservedOrchestratorModuleInstall(configDir string, modules []orchestratorModule, observed func(path string)) (*orchestratorModuleInstall, error)` | same | validates the module list (`no orchestrator modules to install`; `invalid orchestrator module %q (%s)` for an unknown name, a file that is not `orchestrator-<name>.md`, blank content or a duplicate), then calls production `prepareDesiredOrchestratorModules` |
| `commitObservedOrchestratorCoreAt(configDir, corePath string, merge guidanceMerge, modules []orchestratorModule, published func() error) (Result, error)` | same | calls production `commitPreparedOrchestratorCoreAt` with a prepare closure over `prepareOrchestratorModuleInstall` |
| `orchestratorModule{name, file, content string}`, `orchestratorModuleBundle{core string; modules []orchestratorModule}` | same | types |
| `buildClaudeTestModules(*testing.T) orchestratorModuleBundle` | same | returns `legacyModuleBundle("~/.claude/lsh/orchestrator")`: five modules in the order `delegation`, `verification`, `maintenance`, `writer`, `skills`, each with file `orchestrator-<name>.md` and content `# Legacy <name> module\n\nlegacy body\n`. The core is `# Legacy orchestrator core\n` followed by one ``\nOn demand: read `<dir>/<file>`.\n`` line per module |

**Production names the tests touch** (all in non-test files; they must stay reachable):

- `internal/app`:
  - `RunArgs(args []string, stdout io.Writer) error`.
  - The seams `detectSystem`, `ensureCurrentOSSupported` (`app.go`), `runTUI` (`tui.go`), and `updateCheckAll`,
    `updateCheckFiltered`, `upgradeExecute`, `upgradeExecuteWithOptions` (`update.go`).
  - `runUpdate(ctx, currentVersion string, profile system.PlatformProfile, stdout io.Writer) error`.
  - `runUpgrade(ctx, args upgradeArgs, detection system.DetectionResult, stdout io.Writer) error`.
  - `upgradeArgs{dryRun, noBackup bool; toolFilter []string}`.
  - `tuiUpgrade(profile, homeDir) tui.UpgradeFunc`.
- `cli.ParseInstallFlags`, `cli.NormalizeInstallFlags`, `cli.PrepareInstall`, `cli.RunPreparedInstall`,
  `cli.InstallResult{Selection, Resolved, Review}`.
- `tui.NewModel(detection, version, ...state.InstallState)`.
- `planner.NewResolver`, `planner.MVPGraph`, `planner.PlatformDecision`, `planner.BuildReviewPayload`.
- `system.EnsureSupportedOS`, `system.EnsureSupportedPlatform`, `system.ErrUnsupportedOS`.
- `state.Write`, `state.Read`, `state.InstallState`.
- `update.UpdateResult`, `update.ToolInfo`, and the statuses `update.UpToDate` = `up-to-date`, `update.UpdateAvailable`
  = `update-available` and `update.CheckFailed` = `check-failed`. Also `update.InstallBinary` = `binary`.
- `upgrade.UpgradeReport{DryRun, Results}`,
  `upgrade.ToolUpgradeResult{ToolName, OldVersion, NewVersion, Status, ManualHint, Err}`,
  `upgrade.UpgradeSucceeded`/`UpgradeSkipped`/`UpgradeFailed`, `upgrade.ExecuteOptions{SkipBackup, …}` and
  `upgrade.RenderUpgradeReport`.
- agentguidance:
  - `orchestratorModuleInstall`: fields `writes`, `retire`, `writeLedger`; methods `stage()`, `finalize()`,
    `restore()`.
  - `orchestratorModuleLedger{Version int; Files map[string]string}`, which serializes to `version` and `files`.
  - `orchestratorModuleLedgerName` = `.lsh-orchestrator-module-ownership.json`.
  - `orchestratorModuleNames` = `delegation`, `verification`, `maintenance`, `tracking`, `memory`, `writer`,
    `prompts`, `skills`.
  - `orchestratorModuleFile(name)` = `orchestrator-<name>.md`.
  - `injectOrchestratorSection(existing, orchestrator string) string`.
  - `Result{Changed bool; Files []string}`.
  - `promptFileMode` = `0o644`.
- `managedownership.Hash([]byte) string`.
- `testenv.Isolate()`.

---

## File 1: `internal/app/install_post_detection_test.go` (package `app`)

Theme: `install` after system detection. Flags that the prepared plan rejects fail before anything runs, valid flags
reach the plan, and the CLI defaults and plan match the TUI's. Holds A1, A2, A3, A4, A12 and `runInstallForParity`.

### Helper

- **`runInstallForParity(args, detection)`**: runs the same prepared-plan path as production dispatch. It calls
  `cli.PrepareInstall(args, detection)`; on error it returns a zero `cli.InstallResult` and that error. Otherwise it
  returns `cli.RunPreparedInstall(prepared, detection)`.

### A1. Orphan install modifiers fail before any effect (from `TestRunArgsOrphanInstallModifiersBeforeSelfUpdate`)

The test pins that `--skill` or `--skills` without the `skills` component in the resolved plan is refused after
detection. The refusal prints nothing to stdout and leaves the install state byte-for-byte unchanged, in a real run
and in a dry run.

Rows (the error is identical for both):

| Row | Extra args |
|---|---|
| `skill` | `--skill go-testing` |
| `skills` | `--skills go-testing` |

Expected error, exact: `--skill/--skills requires component skills in the resolved install plan; rerun lsh install
with --component skills added to your existing component list, or remove --skill/--skills` (one line).

Each row runs twice as subtests named `<row>/real` and `<row>/dry-run`, in that order. That makes 4 subtests:
`skill/real`, `skill/dry-run`, `skills/real`, `skills/dry-run`. Each subtest:

1. Make a fresh `t.TempDir()` the home with `setupMockHome`.
2. Write the state with `state.Write(home, …)`: `InstalledAgents` `["claude-code"]`, `Persona` `custom`,
   `LastUpdateCheck` pointing at `2026-01-01 00:00:00 UTC`. Read it back with `state.Read(home)`; that read value is
   the baseline. Either error is fatal.
3. Replace `ensureCurrentOSSupported` with one that returns nil, and `detectSystem` with one that returns a detection
   whose `System` is `Supported: true` with profile `{OS: "windows", Supported: true}` and no error. Restore both in
   `t.Cleanup`. (The `windows` profile is deliberate: the platform decision is not what refuses.)
4. Call `RunArgs` with `install --agent claude-code --component permissions <row args>`, plus `--dry-run` in the
   dry-run variant, and a fresh buffer.

Assertions:

- The error is non-nil and its text equals the expected error exactly (`error = %v, want %q`).
- Stdout is empty (`stdout = %q, want empty`).
- The original asserts `self-update calls = %d, want 0` on a counter nothing increments. Self-update no longer exists
  (no `lsh` self-upgrade), so the rewrite may drop it. If kept, comment that it guards against a reintroduced
  self-update seam.
- `state.Read(home)` succeeds and deep-equals the baseline (`rejection changed state: before=%+v after=%+v`).

### A2. Valid install flags reach the prepared plan (from `TestRunArgsPreparedInstallPreservesValidDispatch`)

The test pins that `RunArgs install … --dry-run` dispatches through the prepared plan and prints the resolved component
order.

| Subtest | Extra args | Expected line |
|---|---|---|
| `implicit persona` | `--component permissions` | `Components order: permissions` |
| `persona` | `--component persona` | `Components order: persona` |
| `skill` | `--component skills --skill go-testing` | `Components order: skills` |
| `skills alias` | `--components skills --skills go-testing` | `Components order: skills` |

Each subtest uses a fresh `t.TempDir()` as home (`setupMockHome`) and the same `ensureCurrentOSSupported` and
`detectSystem` replacements as A1 (Windows profile, supported), restored in cleanup. It calls `RunArgs` with
`install --agent claude-code --dry-run <extra args>`, and must get no error (fatal with the error). The output must
contain `Components order: <components>\n`, including the trailing newline (`unexpected plan output: %q`).

### A3. CLI install defaults equal the TUI model defaults (from `TestInstallDefaultsMatchTUIModelDefaults`)

Detection: `Configs` holds one entry, `{Agent: "claude-code", Exists: true, IsDirectory: true}`. The test parses no
flags with `cli.ParseInstallFlags(nil)` (fatal `ParseInstallFlags() error = %v`), then normalizes them against that
detection with `cli.NormalizeInstallFlags` (fatal `NormalizeInstallFlags() error = %v`). It builds
`tui.NewModel(detection, "dev")`. The normalized input's `Selection` must deep-equal the model's `Selection`
(`selection mismatch\ncli=%#v\ntui=%#v`). `tui-model.md` cites this pairing.

### A4. The CLI dry-run plan equals the plan built from the TUI selection (from `TestInstallPlannerParityWithTUISelection`)

Detection is the zero `system.DetectionResult`. The test builds `tui.NewModel(detection, "dev")` and calls
`runInstallForParity(["--dry-run"], detection)` (fatal `RunInstall() error = %v`). Assertions:

1. `result.Selection` deep-equals `model.Selection` (`selection mismatch\ncli=%#v\ntui=%#v`).
2. The expected resolution is `planner.NewResolver(planner.MVPGraph()).Resolve(model.Selection)` (fatal
   `Resolve() error = %v`) with its `PlatformDecision` overwritten to `{OS: "darwin", Supported: true}`.
   `result.Resolved` must deep-equal it (`resolved mismatch\ncli=%#v\ntui=%#v`).
3. `result.Review` deep-equals `planner.BuildReviewPayload(model.Selection, <expected resolution>)`
   (`review mismatch\ncli=%#v\ntui=%#v`).

The process `HOME` is the app `TestMain`'s temporary directory. A dry run writes nothing.

### A12. An empty detection falls back to a supported macOS decision (from `TestMacOSDefaultProfileFallbackWhenDetectionEmpty`)

The test calls `runInstallForParity(["--dry-run"], <zero detection>)` (fatal `RunInstall() error = %v`).
`result.Resolved.PlatformDecision.OS` is `darwin` (`default platform decision OS = %q, want darwin`), and `.Supported`
is true (`default platform decision Supported = false, want true`).

## File 2: `internal/app/platform_guard_dispatch_test.go` (package `app`)

Theme: the platform guard and command dispatch after detection: unknown command, no command, and `sync` wiring. Holds
A5 to A11 and A13. These tests use the real `ensureCurrentOSSupported` and `detectSystem` (except A7 for `runTUI`), so
they run on the macOS host under the app `TestMain`'s temporary `HOME`.

### A5. The guard refuses every non-macOS OS (from `TestGuardRejectsNonMacOS`)

For each of `linux`, `windows`, `freebsd` (fatal on the first failure), `system.EnsureSupportedOS(goos)` returns an
error (`expected error for %s`) for which `errors.Is(err, system.ErrUnsupportedOS)` holds
(`expected ErrUnsupportedOS, got %v`).

### A6. The guard accepts darwin (from `TestGuardAcceptsDarwin`)

`system.EnsureSupportedOS("darwin")` returns nil (`expected darwin to be accepted, got %v`).

### A13. A supported macOS profile passes the platform guard (from `TestGuardFlowMacOSProfileExplicitlyPasses`)

`system.EnsureSupportedPlatform(system.PlatformProfile{OS: "darwin", Supported: true})` returns nil
(`macOS profile should pass guard, got %v`).

### A7. No command goes to the terminal gate or the TUI (from `TestRunArgsNoCommandLaunchesTUI`)

The test replaces `runTUI` with a function that returns `nil, errors.New("mock TUI error: no TTY")` and restores it in
`t.Cleanup`. It then calls `RunArgs(nil, buf)`. A nil error passes. Otherwise the message must contain `TTY`, `tty` or
`mock TUI` (`RunArgs(nil) unexpected error = %v; want TTY-related error or nil`).

What really happens: under `go test`, stdin and stdout are not terminals, so `RunArgs` returns the terminal-gate
refusal (`lsh requires both stdin and stdout to be terminals (TTYs); use --version, lsh update, or --help for
non-interactive use`), which contains `TTY`. On a real terminal the mocked `runTUI` is reached instead. K9's
`terminal_gate_test.go` pins the gate itself exactly; this test only pins that no-argument dispatch never blocks on a
real Bubbletea program. Keep the `runTUI` stub, because without it a run from a terminal would open a real TUI.

### A8. An unknown command is refused after detection (from `TestRunArgsUnknownCommandReturnsError`)

`RunArgs(["bogus"], buf)` returns an error (`RunArgs(bogus) expected error`) whose text contains `unknown command
"bogus"` (`RunArgs(bogus) error = %v`).

### A9. `sync --dry-run` is dispatched and prints its report (from `TestRunArgsSyncDryRunIsDispatchedAndPrintsReport`)

`RunArgs(["sync", "--agents", "claude-code", "--dry-run"], buf)` succeeds (fatal `RunArgs(sync --dry-run) error = %v`).
The output is not empty (fatal `RunArgs(sync --dry-run) produced no output`) and contains at least one of `sync`,
`Sync`, `agent`, `Agent` (`t.Errorf`: `sync --dry-run output should mention sync or agents; got:\n%s`).

### A10. An unknown `sync` flag is a parse error, not an unknown command (from `TestRunArgsSyncUnknownFlagReturnsError`)

`RunArgs(["sync", "--this-flag-does-not-exist"], buf)` returns an error (`RunArgs(sync --unknown) expected error`)
whose text is not exactly `unknown command "sync"` (`sync command is not registered in app.go dispatch`).

### A11. `sync` with only claude-code as a dry run completes (from `TestRunArgsSyncNoAgentsIsNoOp`)

Despite its name, this test runs the same command as A9: `sync --agents claude-code --dry-run`. It must return no
error (`RunArgs(sync --dry-run): %v`) and non-empty output (`sync --dry-run should produce output, got empty string`).
It overlaps A9. Keep it under its name, or fold it into A9 and record the fold; it adds no coverage.

## File 3: `internal/app/update_upgrade_seams_test.go` (package `app`)

Theme: `runUpdate`, `runUpgrade` and `tuiUpgrade` through the four update seams. Each test saves every seam it
replaces and restores them in `t.Cleanup`. Recurring literals: the check-failure error is `update check failed for:
<comma-separated failed tool names>`, which `runUpdate` and `runUpgrade` return only when every check failed. A failed
upgrade yields one joined error per tool, `upgrade failed for "<tool>": <err>`.

### D1. `update` with every check failed is an error and never claims "up to date" (from `TestRunUpdate_ReturnsErrorWhenChecksFail`)

`updateCheckAll` returns one result, tool `engram` with status `CheckFailed`. The test calls
`runUpdate(ctx, "1.0.0", {OS: "darwin"}, buf)`. Assertions:

- The error is non-nil (`runUpdate() error = nil, want non-nil`) and contains `update check failed for: engram`
  (`runUpdate() error = %v, want update check failure`).
- The output does not contain `All tools are up to date!` (`runUpdate() output incorrectly claimed tools are up to
  date:\n%s`).
- The output contains `Update check incomplete` (`runUpdate() output missing incomplete check warning:\n%s`).

### D2. `upgrade` with every check failed stops before executing (from `TestRunUpgrade_ReturnsErrorBeforeExecutingWhenAllChecksFail`)

Seams: `updateCheckFiltered` returns `engram` with `CheckFailed`. Both `upgradeExecute` and `upgradeExecuteWithOptions`
set a `called` flag and return an empty report. The test calls `runUpgrade(ctx, upgradeArgs{noBackup: true},
<detection with profile {OS: "darwin", Supported: true}>, buf)`. Issue #535 context: `runUpgrade` takes the structured
`upgradeArgs` parsed once in `RunArgs`, not raw arguments. Assertions:

- The error is non-nil (`runUpgrade() error = nil, want non-nil`) and contains `update check failed for: engram`
  (`runUpgrade() error = %v, want update check failure`).
- `called` is false (`runUpgrade() executed upgrades despite failed checks`).
- The output contains `Update Check` (`runUpgrade() output missing check report:\n%s`).
- The output does not contain `All tools are up to date!` (`runUpgrade() output incorrectly claimed tools are up to
  date:\n%s`).
- The output does not contain `Upgrade\n` (`runUpgrade() should stop before rendering upgrade report:\n%s`).

### D3. Partial checks keep the healthy results and never upgrade blindly (from `TestPartialUpdateChecks`)

The outer loop runs over the healthy status (`update-available`, then `up-to-date`); the inner loop runs over the
command (`update`, `upgrade`, `dry-run`, `upgrade-failure`). That gives 8 subtests named `<status>/<command>`, in this
order:

- `update-available/update`, `update-available/upgrade`, `update-available/dry-run`, `update-available/upgrade-failure`
- `up-to-date/update`, `up-to-date/upgrade`, `up-to-date/dry-run`, `up-to-date/upgrade-failure`

Setup per subtest:

1. Create a fresh `t.TempDir()` as `home` and set `HOME` and `USERPROFILE` to it with `t.Setenv`.
2. The results are two entries: `engram` with `CheckFailed`, and `gga` with installed `1.0.0`, latest `2.0.0` and the
   healthy status.
3. Both `updateCheckAll` and `updateCheckFiltered` return these results.
4. `upgradeExecuteWithOptions` counts its calls and checks its arguments, and fails fatally when any is wrong, printing
   `executor arguments = %v, %q, %v, %+v`. The checks: the results deep-equal the injected ones, the home is `home`,
   `dryRun` is true exactly for `dry-run`, and `opts.SkipBackup` is true.
5. For `upgrade-failure` the executor returns a report with one result: tool `gga`, `UpgradeFailed`, error
   `upgrade failure`. Otherwise it returns an empty report.

Action, with profile `{OS: "darwin", Supported: true}`:

- `update` calls `runUpdate(ctx, "1.0.0", profile, out)`.
- Every other command calls `runUpgrade(ctx, upgradeArgs{dryRun: <command is dry-run>, noBackup: true},
  <detection with that profile>, out)`.

Assertions:

- `upgrade-failure`: the error is non-nil and contains `upgrade failed for "gga"` (`error = %v, want actual upgrade
  failure`). Every other command: no error (`partial checks returned error: %v`).
- Executor calls: 0 for `update`, 1 otherwise (`executor calls = %d, want %d`).
- The output contains `[!!] engram`, `check failed` and `gga`; the first one missing fails with `missing %q in
  output:\n%s`.
- With `update-available` the output contains `1 update(s) available. 1 check(s) failed.` (`missing mixed
  summary:\n%s`).
- With `up-to-date` it contains `Update check incomplete` (`missing partial warning:\n%s`).
- It never contains `All tools are up to date!` (`misleading output:\n%s`).

Behind this: one failed check does not make the command an error and does not hide the other tools' rows. `upgrade`
still renders the check table when any check failed, and still hands every result to the executor.

### D4. A dry-run upgrade never mentions a restart (from `TestRunUpgrade_DryRunDoesNotRestartAfterLshUpgrade`)

`updateCheckFiltered` returns `lsh` with `UpdateAvailable`. `upgradeExecuteWithOptions` returns `{DryRun: true}` with
one result: `lsh`, new version `1.36.2`, `UpgradeSucceeded`. The test calls `runUpgrade(ctx, upgradeArgs{dryRun:
true}, <darwin supported>, buf)` and expects no error (`runUpgrade() error = %v`). The output must not contain
`restarting` (`dry-run output should not mention restart:\n%s`).

### D5. The TUI upgrade returns its report without side effects (from `TestTUIUpgrade_DoesNotRestartBeforeModelCanRenderReport`)

`upgradeExecute` returns a report with one result: `lsh`, new version `1.36.2`, `UpgradeSucceeded`. The test calls
`tuiUpgrade({OS: "darwin"}, os.TempDir())(ctx, nil)`. The report must have exactly one result, named `lsh`
(`tuiUpgrade() report = %#v`). The pinned behavior: the function hands the report back for the model to render, and
does not exit or restart first.

### D6. `runUpgrade` forwards the parsed arguments once (from `TestRunUpgrade_ForwardsParsedArgsOnceWithoutReparsing`)

Issue #535: `runUpgrade` reads the structured `upgradeArgs` and does not reparse raw CLI args.

- `updateCheckFiltered` counts its calls, records its filters and returns `lsh` with `UpToDate`.
- `upgradeExecuteWithOptions` counts its calls, records `dryRun` and `opts.SkipBackup`, and returns an empty report.
- A fresh `t.TempDir()` becomes the home through `setupMockHome`.

The test calls `runUpgrade(ctx, upgradeArgs{dryRun: true, noBackup: true, toolFilter: ["engram", "gga"]},
<darwin supported>, buf)`. Assertions, in order:

1. No error (`runUpgrade() error = %v, want nil`).
2. Check calls = 1 (`updateCheckFiltered called %d times, want exactly 1`).
3. The filters deep-equal `["engram", "gga"]` (`updateCheckFiltered filters = %#v, want [engram gga] forwarded once`).
4. Executor calls = 1 (`upgradeExecuteWithOptions called %d times, want exactly 1`).
5. `dryRun` is true (`t.Errorf`: `upgradeExecuteWithOptions dryRun = false, want true (forwarded once)`).
6. `SkipBackup` is true (`t.Errorf`: `upgradeExecuteWithOptions SkipBackup = false, want true (forwarded once)`).

### D7. A dry-run upgrade prints no doctor advisory (from `TestRunUpgrade_DryRunDoesNotPrintDoctorAdvisory`)

Seams as in D4: an `lsh` update available, and a dry-run report in which `lsh` 1.36.2 succeeded. The test calls
`runUpgrade(ctx, upgradeArgs{dryRun: true}, <darwin supported>, buf)` and expects no error. The output must not contain
`lsh doctor` (`dry-run output must NOT mention 'lsh doctor' advisory:\n%s`).

### D8. Upgrading a tool other than lsh prints no post-upgrade advisory (from `TestRunUpgrade_NonLshUpgradeDoesNotPrintDoctorAdvisory`)

`updateCheckFiltered` returns `engram` with install method `InstallBinary`, installed `0.5.0`, latest `0.5.1`, status
`UpdateAvailable`. `upgradeExecuteWithOptions` returns a non-dry-run report with one result: `engram`, `0.5.0` to
`0.5.1`, `UpgradeSucceeded`. The test calls `runUpgrade(ctx, upgradeArgs{}, <darwin supported>, buf)` and expects no
error. The output must not contain `ecosystem health after upgrade` (`non-lsh upgrade must NOT print post-upgrade
doctor advisory:\n%s`).

### D9. `upgrade lsh` is manual only (from `TestRunUpgradeLshIsManualOnly`)

lsh is a fork that is updated by hand. This test replaces no seam: it uses the real check and executor. It sets `HOME`
and `USERPROFILE` to a fresh `t.TempDir()` with `t.Setenv`, then calls `runUpgrade(ctx, upgradeArgs{toolFilter:
["lsh"], dryRun: true}, <detection with profile {OS: "linux", Supported: true}>, buf)`.

The check registry holds only `engram`, so the filter selects no tool and nothing touches the network. The call returns
no error (`runUpgrade() error = %v`), and the output contains `git pull && go install ./cmd/lsh` (`runUpgrade() output
missing manual hint:\n%s`).

## File 4: `internal/app/upgrade_command_report_test.go` (package `app`)

Theme: `lsh upgrade` dispatched through `RunArgs` with the real seams, and the rendered upgrade report.

### Helper

- **`renderUpgradeReportForTest(results, dryRun)`**: returns
  `upgrade.RenderUpgradeReport(upgrade.UpgradeReport{Results: results, DryRun: dryRun})`.

### Sandboxing of U1 to U4 (read before writing them)

U1 to U4 call `RunArgs` with no seam replaced. Each one runs:

- the real platform gate and detection;
- the real `update.CheckFiltered` for `engram`, which runs `engram version` from the real `PATH` (or
  `<HOME>/.local/bin/engram`) and fetches the latest `Gentleman-Programming/engram` release from GitHub over the
  network;
- for U2 and U3 (no `--dry-run`), the real `upgrade.ExecuteWithOptions`.

The only isolation is the app `TestMain`'s temporary `HOME`. A failed network check is accepted; see each test.

**Hazard.** Suppose the network is up and the `engram` on the developer's `PATH` is older than the latest release (U2
and U3 only). The real executor then downloads engram and installs it into `/usr/local/bin` when that directory exists
and is writable, or else into `<temporary HOME>/.local/bin`. It also prepends that directory to the process `PATH`.

The first case writes outside any sandbox. Today's rewrite must keep the same coverage, so the faithful spec below
keeps the real calls. **Optional hardening, a behavior change for the owner to approve:** for U2 and U3, replace
`upgradeExecuteWithOptions` with a stub that records the call and returns an empty report, or add `--dry-run`. The
dispatch assertions (the command is registered and reaches `runUpgrade`) do not need a real executor. Do not take this
option silently; record it in the commit if taken.

### U1. `upgrade --dry-run` reports a dry run or no upgrades and runs no install or sync (from `TestRunArgs_UpgradeDryRun`)

The test calls `RunArgs(["upgrade", "--dry-run"], buf)`. An error passes only when it contains `update check failed`
(otherwise fatal `RunArgs(upgrade --dry-run) error = %v`). The output must contain at least one of these strings:

- `dry`, `Dry`;
- `no upgrade`, `No upgrade`;
- `up to date`, `Up to date`;
- `Update check incomplete`;
- `0 upgrade`.

Otherwise the test logs `upgrade --dry-run output:\n%s` and reports, with `t.Errorf`, `output should mention dry-run
or no upgrades available`. The output must also contain none of `Installing`, `syncing`, `Syncing` (`t.Errorf`:
`upgrade must not invoke install or sync pipelines; got: %s`). Observed output today:

```
Upgrade (dry-run)
  Upgrades managed tool binaries only.
  lsh is updated manually: git pull && go install ./cmd/lsh
  No upgrades available. All managed tools are up to date.
```

(The `Checking for updates` spinner text is also written to the buffer.)

### U2. `upgrade` with no arguments is registered (from `TestRunArgs_UpgradeNoArgs`)

The test calls `RunArgs(["upgrade"], buf)`. An error containing `unknown command` is fatal (`upgrade command is not
registered: %v`). Any other error is logged (`upgrade got non-fatal error (likely network): %v`) and passes. Nothing
about the output is asserted. See the hazard above.

### U3. `upgrade engram` filters to engram (from `TestRunArgs_UpgradeToolFilter`)

The test calls `RunArgs(["upgrade", "engram"], buf)`, with the same error rule as U2; the log line is `upgrade engram
got non-fatal error (likely network/not installed): %v`. It then deletes every occurrence of the fixed hint `lsh is
updated manually: git pull && go install ./cmd/lsh` from the output. When the rest contains `lsh` and does not
contain `engram`, it reports with `t.Errorf`: `filtering to engram should not show lsh in output; got: %s`. This is a
soft check: engram may not be installed. See the hazard above.

### U4. The upgrade output never suggests install or sync (from `TestRunArgs_UpgradeOutput_BinariesOnly`)

The test calls `RunArgs(["upgrade", "--dry-run"], buf)` with the same error rule as U1 (fatal `upgrade --dry-run: %v`).
It logs the output (`upgrade --dry-run output:\n%s`). For each of `Running install`, `Syncing agent`, `pipeline`
present in the output, it reports with `t.Errorf`: `output must not contain %q — upgrade should not invoke
install/sync: %s`.

### U5. The empty report still renders (from `TestRenderUpgradeReport_Empty`)

`renderUpgradeReportForTest(nil, false)` is not empty (`t.Errorf`: `RenderUpgradeReport with empty results should
still produce some output`). It contains one of `upgrade`, `Upgrade`, `up to date`, `Up to date` (`t.Errorf`: `empty
upgrade report should mention 'upgrade' or 'up to date', got: %q`).

### U6. The dry-run report says so (from `TestRenderUpgradeReport_DryRun`)

`renderUpgradeReportForTest(nil, true)` contains `dry` or `Dry` (`t.Errorf`: `dry-run report should mention dry-run,
got: %q`).

### U7. Per-tool report semantics (from `TestRenderUpgradeReport_PerToolSemantics_Deterministic`)

This is a table test with one subtest per row. Each subtest renders the row, logs it (`output:\n%s`) and checks it with
`t.Errorf`:

- each wanted string missing fails with `output must contain %q\nfull output:\n%s`;
- each forbidden string present fails with `output must NOT contain %q\nfull output:\n%s`.

Rows are listed in this order; "dry" is false unless stated.

1. **`succeeded tool shows old→new version`** (the name contains the `→` character)
   - Results: `engram`, `0.3.0` to `0.4.0`, `UpgradeSucceeded`.
   - Must contain: `engram`, `0.3.0`, `0.4.0`, `[ok]`.
   - Must not contain: `FAILED`, `manual update required`.
2. **`dev-build skipped shows skipped status not failure`**
   - Results: `lsh`, `dev` to `1.0.0`, `UpgradeSkipped`, hint `source build — upgrade manually or install a release
     binary`.
   - Must contain: `lsh`, `[--]`, `source build`.
   - Must not contain: `[!!]`, `FAILED`.
3. **`manual fallback shows hint not failure`**
   - Results: `lsh`, `1.0.0` to `1.5.0`, `UpgradeSkipped`, hint
     `Download from https://github.com/Gentleman-Programming/gentle-ai/releases`.
   - Must contain: `lsh`, `manual update required`, `github.com`, `[--]`.
   - Must not contain: `[!!]`, `FAILED`.
4. **`real failure shows error details`**
   - Results: `gga`, `1.0.0` to `2.0.0`, `UpgradeFailed`, error `install.sh failed for gga: exit status 1`.
   - Must contain: `gga`, `FAILED`, `exit status 1`, `[!!]`.
   - Must not contain: `manual update required`.
5. **`dry-run shows pending upgrades`** (dry run)
   - Results: `engram`, `0.3.0` to `0.4.0`, `UpgradeSkipped`.
   - Must contain: `dry`, `engram`, `0.3.0`, `0.4.0`.
   - Must not contain: `FAILED`.
6. **`mixed: success + skip + manual in same report`**
   - Results, in order:
     - `engram`, `0.3.0` to `0.4.0`, succeeded;
     - `lsh`, `dev` to `1.5.0`, skipped, hint `source build — upgrade manually`;
     - `gga`, `1.0.0` to `2.0.0`, skipped, hint
       `Download from https://github.com/Gentleman-Programming/gga/releases`.
   - Must contain: `engram`, `[ok]`, `lsh`, `[--]`, `gga`, `1 succeeded`, `2 skipped`.
   - Must not contain: `FAILED`, `[!!]`.

Note: every rendered report carries the line `lsh is updated manually: git pull && go install ./cmd/lsh`, so `lsh` is
always present. Rows 2, 3 and 6 still pass on that line alone. Do not strengthen them silently.

## File 5: `internal/components/agentguidance/module_plan_lifecycle_test.go` (package `agentguidance`)

Theme: the orchestrator module plan lifecycle (prepare, stage, finalize, restore) under a temporary Claude config
directory. Nothing here wires the plan into a public install. Production now uses the plan only to retire an old
module install. The plan entry points live in the owner-written `orchestrator_module_legacy_test.go` and are reused,
not recreated.

### Helpers (exact behavior)

- **`moduleInstallFixture(t)`**: a helper.
  - It takes `buildClaudeTestModules(t).modules`. It fails fatally unless there are exactly 5 modules with
    `modules[3].name == "writer"` and `modules[4].name == "skills"`, printing `Claude bundle modules = %d, want
    delegation, verification, maintenance, writer, skills`.
  - It returns `base` = a fresh `t.TempDir()`, `configDir` = `<base>/claude`, `dir` = `<configDir>/lsh/orchestrator`,
    and the modules.
  - It creates nothing on disk; `configDir` does not exist yet.
- **`writeModuleTestFile(t, path, content, mode)`**: a helper. It creates the parent directories with `0o755`, writes
  the exact bytes with `mode`, then calls `os.Chmod(path, mode)` so the umask cannot change the mode. Any error is
  fatal.
- **`moduleLedgerJSON(files)`**: returns `json.MarshalIndent(orchestratorModuleLedger{Version: 1, Files: files}, "",
  "  ")` plus a trailing `\n`, and panics on a marshal error. This is the exact byte form finalize writes: `version`
  then `files`, two-space indent, keys sorted.
- **`moduleHashes(modules)`**: returns a map from each `module.file` to `managedownership.Hash([]byte(module.content))`.
- **`assertModuleFile(t, path, want, mode)`**: a helper. It reads the file (fatal `read %s: %v`) and `Lstat`s it
  (fatal `stat %s: %v`). The content must equal `want` and `info.Mode()` (the full mode, not only the permission bits)
  must equal `mode`, else it fails with `%s = %q mode %v, want %q mode %v`.
- **`snapshotModuleTree(t, root)`**: a helper. It walks `root` without following symlinks and returns a map from every
  path, `root` included, to:
  - for a symlink, `info.Mode().String()` + ` -> ` + the link target;
  - for a regular file, the mode string + a space + the file's bytes;
  - for anything else, the mode string alone.
  Any walk, `Lstat`, readlink or read error is fatal (`snapshot %s: %v`).
- **`runModuleInstall(t, configDir, modules)`**: a helper. It runs `prepareOrchestratorModuleInstall`, then `stage()`,
  then `finalize()`, failing fatally with `prepare: %v`, `stage: %v` or `finalize: %v`, and returns the plan.

Recurring values: `ledger` = `<dir>/.lsh-orchestrator-module-ownership.json`; `module(name)` =
`<dir>/orchestrator-<name>.md`.

### M1. The file assertion sees the native mode (from `TestAssertModuleFileNativePermissions`)

This test checks the helper itself. The subtests are `private writable` (`0o600`), `shared writable` (`0o644`),
`executable` (`0o755`) and `read only` (`0o444`). Each one writes `<fresh temp>/module.md` = `module content\n` with
the mode and asserts it with `assertModuleFile` at the same mode.

### M2. Prepare writes nothing; stage writes modules; finalize writes the ledger; a rerun is a no-op (from `TestOrchestratorModuleInstallStagesThenFinalizesLedger`)

Two subtests, `real config dir` and `symlinked config dir`, run in that order. The symlinked variant creates
`<base>/real-claude` (`0o755`) and makes `configDir` a symlink to it. A symlinked config root is accepted, unlike a
symlinked `lsh` or module directory (see M4). Steps and assertions:

1. Prepare succeeds (`prepare: %v`).
2. Calling `finalize()` before `stage()` fails (`finalize before stage succeeded`).
3. `<configDir>/lsh` does not exist (`prepare or early finalize created directories: %v`).
4. `stage()` succeeds (`stage: %v`).
5. The ledger does not exist yet (`ledger exists before finalize: %v`).
6. Every module file exists with its content at mode `0o644`.
7. Both `<configDir>/lsh` and the module directory are real directories (`created directory %s = %v (%v), want real
   directory`) whose permission bits have nothing outside `0o700` (`created directory %s mode = %v, want private
   directory`).
8. `finalize()` succeeds; the ledger equals `moduleLedgerJSON(moduleHashes(modules))` at `0o644`.
9. The test snapshots `base`, runs `runModuleInstall` again and checks:
   - the second plan has no `writes`, no `retire` and `writeLedger` false (`repeated plan writes=%d retire=%d
     ledger=%v, want no mutation`);
   - a new snapshot of `base` deep-equals the first (`repeated install changed the tree:\nbefore %v\nafter  %v`).

### M3. An owned old module is updated in place; an identical one is adopted; modes are kept (from `TestOrchestratorModuleInstallUpdatesOwnedAndAdoptsIdentical`)

Let `last` be the index of the last module. Setup:

- `owned` = the file of module `last-1` (`orchestrator-writer.md`) = `previous release\n` at `0o600`.
- `identical` = the file of module `last` (`orchestrator-skills.md`) = its exact module content at `0o640`.
- The ledger (`0o600`) owns only `orchestrator-writer.md` with the hash of `previous release\n`.

`runModuleInstall` then runs. Assertions:

- `len(install.writes)` = `len(modules) - 1` = 4: the owned update plus the three absent modules; the identical file is
  adopted, not written (`writes = %d, want %d (owned update and new modules)`).
- `owned` holds the new content and keeps mode `0o600`.
- `identical` keeps its content and mode `0o640`.
- The ledger equals `moduleLedgerJSON(moduleHashes(modules))` and keeps mode `0o600`.

### M4. Every rejected preflight writes nothing (from `TestOrchestratorModuleInstallRejectsBeforeAnyWrite`)

Each subtest builds the fixture into a mutable record (`base`, `configDir`, `dir`, plus a `slices.Clone` of the
modules), applies the row's arrangement, and snapshots `base`. It then calls `prepareOrchestratorModuleInstall` with
the record's `configDir` and modules. The error must be non-nil and contain the expected fragment, and the plan must be
nil (`prepare = %v, %v; want nil plan and error containing %q`). A new snapshot must deep-equal the first
(`rejected prepare changed the tree:\nbefore %v\nafter  %v`).

Local helpers: `ledger(body)` writes `body` to the ledger path at `0o644`; `link(target, path)` creates the parents of
`path` with `0o755` and then the symlink.

| Subtest | Arrangement | Error contains |
|---|---|---|
| `modified owned module` | `module(writer)` = `user edit\n`; ledger owns `orchestrator-writer.md` with the hash of `released\n` | `modified or not owned` |
| `unowned module` | `module(skills)` = `user file\n`, no ledger | `modified or not owned` |
| `header-only module` | `module(writer)` = the first line of `modules[0].content` including its newline (`# Legacy delegation module\n`) | `modified or not owned` |
| `module directory` | `module(writer)` is a directory | `not a regular file` |
| `module symlink` | `<base>/outside.md` = `modules[0].content`; `module(writer)` links to it | `not a regular file` |
| `unused known module symlink` | `<base>/outside.md` = `user memory\n`; `module(memory)` links to it (memory is known but not in the bundle) | `not a regular file` |
| `ledger symlink` | `<base>/ledger.json` = `moduleLedgerJSON({})`; the ledger path links to it | `ownership ledger is not a regular file` |
| `malformed ledger` | ledger = `{` | `decode ownership ledger` |
| `ledger version` | ledger = `{"version":2,"files":{}}` | `unsupported ownership ledger` |
| `ledger unknown name` | ledger = `{"version":1,"files":{"notes.md":"` + 64 × `a` + `"}}` | `invalid ownership ledger entry` |
| `ledger bad hash` | ledger = `{"version":1,"files":{"orchestrator-writer.md":"ABC"}}` | `invalid ownership ledger entry` |
| `module dir symlink` | `<base>/elsewhere` directory (`0o755`); `dir` links to it | `not a real directory` |
| `module parent file` | `<configDir>/lsh` is a regular file (`not a directory\n`) | `not a real directory` |
| `module dir file` | `dir` is a regular file (`not a directory\n`) | `not a real directory` |
| `relative config dir` | `configDir` = `claude` | `not absolute` |
| `no modules` | modules = nil | `no orchestrator modules` |
| `unknown module` | `modules[0]` renamed to name `notes`, file `orchestrator-notes.md` | `invalid orchestrator module` |
| `mismatched file` | `modules[0].file` = `modules[1].file` | `invalid orchestrator module` |
| `empty content` | `modules[0].content` = ` \n` | `invalid orchestrator module` |
| `duplicate module` | `modules[0]` appended again | `invalid orchestrator module` |

20 rows, in this order.

### M5. Finalize retires only owned, unedited modules that the bundle no longer wants (from `TestOrchestratorModuleInstallRetiresOnlyOwnedUnusedAfterFinalize`)

Setup (all files `0o644`):

- `module(memory)` = `owned old memory\n`.
- `module(tracking)` = `user edited tracking\n`.
- `module(prompts)` = `user prompts\n`.
- `<dir>/notes.md` = `user notes\n`.
- The ledger owns:
  - `orchestrator-memory.md` with the hash of `owned old memory\n` (matches the file);
  - `orchestrator-tracking.md` with the hash of `released tracking\n` (edited since);
  - `orchestrator-verification.md` with the hash of `already gone\n` (the file is absent; verification is wanted, so it
    is simply written).

Steps and assertions:

1. Prepare and stage succeed.
2. After stage, `module(memory)` still holds `owned old memory\n` at `0o644`, because retirement waits for finalize.
3. Finalize succeeds.
4. `module(memory)` no longer exists (`owned unused %s module survived finalize: %v`).
5. `tracking`, `prompts` and `notes.md` keep their bytes at `0o644`.
6. The ledger equals `moduleLedgerJSON(moduleHashes(modules))` at `0o644`; the stale entries are gone.

### M6. Restore undoes stage and finalize (from `TestOrchestratorModuleInstallRestoreUndoesStageAndFinalize`)

Three subtests, in order:

- **`existing tree`**
  - Setup: `modules[0].file` = `previous release\n` (`0o600`); `orchestrator-memory.md` = `owned old memory\n`
    (`0o644`); the ledger (`0o600`) owns both with matching hashes.
  - Snapshot `base`, run `runModuleInstall`, then `restore()` (`restore: %v`).
  - The new snapshot deep-equals the old one: contents, modes and the retired memory file are all back (`restore did
    not reinstate before-images:\nbefore %v\nafter  %v`).
- **`fresh tree`**
  - Run `runModuleInstall` on an empty fixture, then `restore()`.
  - The module directory still exists and is empty (`restore left %v (%v), want an empty module directory`).
    Directories are not journaled: restore removes the created files only.
- **`failed stage`**
  - Setup: `owned` = `modules[0].file` = `previous release\n` (`0o600`); the ledger (`0o644`) owns it; save the ledger
    body.
  - Prepare succeeds. Then, after prepare, write `late` = `modules[1].file` = `user file created after preflight\n`
    (`0o644`).
  - `stage()` must fail with an error containing `mutation journal conflict` (`stage = %v, want a journal conflict on
    %s`).
  - `restore()` succeeds.
  - `owned` is back to `previous release\n` at `0o600`; `late` keeps the user's bytes at `0o644`; the ledger is
    unchanged at `0o644`.

### M7. Ownership is decided on the captured bytes, not on the bytes checked first (from `TestOrchestratorModuleInstallClassifiesCapturedBytes`)

This test covers the preflight window. It calls `prepareObservedOrchestratorModuleInstall` with an observer that the
plan calls for each path after checking it and before the journal captures it. When the observed path equals the row's
target, the observer writes the edit to the target at `0o644` and then snapshots `base` as `edited`.

- The edit is `user edit inside the preflight window\n`, except when the target is the ledger: then it is
  `moduleLedgerJSON({})`.
- `ownedLedger(file)` = `moduleLedgerJSON({file: Hash("previous release\n")})`.

| Subtest | Target | Arrangement (files `0o644`) | Expected prepare error |
|---|---|---|---|
| `owned module` | `orchestrator-writer.md` | writer = `previous release\n`; ledger = `ownedLedger(writer)` | `modified or not owned` |
| `absent module` | `orchestrator-writer.md` | nothing | `modified or not owned` |
| `identical module` | `orchestrator-writer.md` | `modules[0].file` (delegation) = its exact content | `modified or not owned` |
| `ledger` | the ledger | writer = `previous release\n`; ledger = `ownedLedger(writer)` | `changed during preflight` |
| `owned unused module` | `orchestrator-memory.md` | memory = `previous release\n`; ledger = `ownedLedger(memory)` | none (plan proceeds) |

The rows run in this order.

- **Rows with an expected error.** The error must be non-nil and contain the fragment, and the plan must be nil
  (`prepare plan=%t err=%v; want nil plan and error containing %q`). A fresh snapshot of `base` must deep-equal
  `edited` (`rejected prepare changed the edited tree:\nedited %v\nafter  %v`). This also proves the observer fired:
  otherwise `edited` stays nil and the comparison fails.
- **`owned unused module`.** Prepare, stage and finalize all succeed. The memory file keeps the edit at `0o644`: it is
  never retired, because the captured bytes are no longer owned. The ledger equals
  `moduleLedgerJSON(moduleHashes(modules))` at `0o644`, so memory is no longer owned.

### M8. Stage refuses an adopted module edited after prepare (from `TestOrchestratorModuleInstallStageRejectsEditedAdoption`)

1. `adopted` = `modules[0].file` holding its exact content (`0o644`). Prepare succeeds.
2. Overwrite `adopted` with `user edit after prepare\n`.
3. `stage()` fails with an error containing `mutation journal conflict` (`stage = %v, want a journal conflict on the
   edited adopted module`).
4. `adopted` keeps the user's bytes at `0o644`.

## File 6: `internal/components/agentguidance/module_core_publication_test.go` (package `agentguidance`)

Theme: the core and module transaction. The order is: stage the modules, publish the merged `CLAUDE.md`, call the
`published` hook, then finalize (retire and ledger). On failure the core is restored before the modules.

### Fixture

- **`coreTransactionUserCore`** (exact): `# My rules\n\nprefix text\n\n<!-- lsh:orchestrator -->\nold monolith\n<!--
  /lsh:orchestrator -->\n\nsuffix text\n`.
- **`errCoreTransactionInjected`** = `errors.New("injected failure after core publication")`.
- **`newCoreTransactionFixture(t)`**: a helper. It returns a record with `configDir`, `corePath`, `ledgerPath`,
  `ledger` (the ledger body), `unusedPath` and `bundle`:
  1. `bundle` = `buildClaudeTestModules(t)`.
  2. `configDir` = `<fresh temp>/claude`; the module dir is `<configDir>/lsh/orchestrator`; `corePath` =
     `<configDir>/CLAUDE.md`, written with `coreTransactionUserCore` at `0o600`.
  3. `referenced` = `bundle.modules[0].file` (`orchestrator-delegation.md`).
  4. `unused` = the file of the first name in `orchestratorModuleNames` that the bundle does not contain
     (`orchestrator-tracking.md`).
  5. `<dir>/<referenced>` = `old referenced\n` and `unusedPath` = `old unused\n`, both `0o644`.
  6. `ledger` = `moduleLedgerJSON` of both with the hashes of those bytes, written to `ledgerPath` at `0o644`.
- **`merge(existing)`** = `injectOrchestratorSection(existing, bundle.core)`; **`mergedCore()`** =
  `merge(coreTransactionUserCore)`.

The entry point is `commitObservedOrchestratorCoreAt(configDir, corePath, f.merge, bundle.modules, published)`.

### T1. The core is published first, then the modules are finalized (from `TestOrchestratorCoreTransactionPublishesCoreThenFinalizesModules`)

The `published` hook asserts three things and returns nil:

- the core already equals `mergedCore()` at `0o600`;
- the ledger still equals the old body at `0o644`;
- `unusedPath` still holds `old unused\n` at `0o644`.

After the call, the error is nil, `result.Changed` is true, and `result.Files` contains `corePath` (`commit = %+v, %v;
want changed core`).

The merged core:

- starts with `# My rules\n\nprefix text\n\n<!-- lsh:orchestrator -->\n`;
- ends with `<!-- /lsh:orchestrator -->\n\nsuffix text\n`;
- does not contain `old monolith`;
- contains `strings.TrimSpace(bundle.core)`.

Any violation fails with `merged core does not replace the managed block in place:\n%s`. On disk:

- the core equals it at `0o600`;
- every bundle module holds its content at `0o644`;
- the ledger equals `moduleLedgerJSON(moduleHashes(bundle.modules))` at `0o644`;
- `unusedPath` no longer exists (`unused owned module after finalize: %v, want retired`).

### T2. A failure after publication restores everything (from `TestOrchestratorCoreTransactionRestoresCoreThenModules`)

The test snapshots `configDir` first. The hook asserts that the core equals `mergedCore()` at `0o600`, then returns
`errCoreTransactionInjected`. Afterwards `errors.Is(err, errCoreTransactionInjected)` holds and `result.Changed` is
false (`commit = %+v, %v; want unchanged result with the injected error`). A new snapshot deep-equals the first:
contents, modes, and the old ledger and unused module are all back (`config dir after rollback:\n%v\nwant:\n%v`).

### T3. A concurrent core edit blocks the core restore and keeps the modules (from `TestOrchestratorCoreTransactionKeepsModulesWhenCoreRestoreConflicts`)

The hook overwrites the core with `user edit during install\n` (mode `0o600`, plain `os.WriteFile`) and returns
`errCoreTransactionInjected`. Afterwards:

- `errors.Is(err, errCoreTransactionInjected)` holds, the error text contains `mutation journal conflict`, and
  `result.Changed` is true (`commit = %+v, %v; want changed result joining the injected error and the core conflict`).
- The core keeps the user's edit at `0o600`.
- Every bundle module still holds its new content at `0o644`: the concurrent core may reference them.
- The ledger still equals the old body at `0o644`, and `unusedPath` still holds `old unused\n` at `0o644`. Both stay
  for the core that was replaced; finalize never ran.

## File 7 and File 8: `TestMain` of `persona` and `uninstall` (`testmain_test.go`, internal package)

Both files are identical apart from the package clause (`package persona`, `package uninstall`) and the comment. Each
declares `func TestMain(m *testing.M)`, which does exactly this, in this order:

1. Call `testenv.Isolate()`, before any test and before anything else. It unsets (removes, not empties)
   `XDG_CONFIG_HOME`, `LSH_HOME` and `LSH_ENGRAM_BIN` for the whole process, in that order. It panics with
   `testenv.Isolate: unsetenv <KEY>: <err>` if an unset fails; let the panic propagate.
2. Run `m.Run()`.
3. Call `os.Exit` with the code `m.Run` returned.

Nothing else happens:

- it does not set `HOME` or `USERPROFILE`, create a temp directory or change the working directory;
- there is no cleanup after `m.Run`;
- there are no flags.

The only imports are `os`, `testing` and `internal/testenv`. Because the function lives in the internal package, it
also governs the external contract tests (`persona_test`, `uninstall_test`) in the same binary. Do not move it to an
external file without checking that.

**The comments must change.** The original comments justify the call with `OPENCODE_CONFIG_DIR` and the OpenCode
adapter (persona), and with `PI_CODING_AGENT_DIR`, `OPENCODE_CONFIG_DIR` and `pi.NewAdapter()` (uninstall). None of
these exist any more; `testenv.Isolate` does not touch them. Write the real reason:

- An inherited `LSH_HOME` would redirect `state.Read` and `state.Write` (which the uninstall service and its tests
  call) and the backup root into the developer's real state.
- `LSH_ENGRAM_BIN` would point the code at a real Engram binary.
- `XDG_CONFIG_HOME` can redirect config resolution away from the test's temporary home.

Tests that need one of these variables set it after isolation with `t.Setenv`.

## File 9: `internal/testenv/isolate_unset_test.go` (package `testenv_test`)

### I1. Isolate removes the inherited overrides (from `TestIsolateUnsetsKnownAgentRuntimeDirOverrides`)

1. For each of `XDG_CONFIG_HOME`, `LSH_HOME`, `LSH_ENGRAM_BIN`, set the variable with `t.Setenv` to its own fresh
   `t.TempDir()`. `t.Setenv` restores the prior value, or the unset state, at cleanup.
2. Call `testenv.Isolate()`.
3. For each of the three, in that order, `os.LookupEnv` must report the variable absent, not merely empty (`Isolate()
   left %s = %q, want unset`, fatal).

Because of `t.Setenv`, the test cannot call `t.Parallel`. The package has no `TestMain`.

---

## Test counts

Counted by rereading each original against this document:

| Original file | Test functions | Subtests |
|---|---:|---:|
| `app/install_modifier_preflight` | 1 (A1) | 4 |
| `app/install_prepared_dispatch` | 1 (A2) | 4 |
| `app/parity` | 11 (A3 to A13) | 0 |
| `app/update` | 9 (D1 to D9) | 8 (D3) |
| `app/upgrade` | 7 (U1 to U7) | 6 (U7) |
| `agentguidance/orchestrator_module_install` | 8 (M1 to M8) | 34 (M1 4, M2 2, M4 20, M6 3, M7 5) |
| `agentguidance/orchestrator_module_transaction` | 3 (T1 to T3) | 0 |
| `persona/main`, `uninstall/main` | 0 (one `TestMain` each) | 0 |
| `testenv/isolate` | 1 (I1) | 0 |
| **total** | **41** | **56** |

In `internal/app`: 29 functions + 22 subtests = 51 `=== RUN` lines. In agentguidance: 11 + 34 = 45. Both match the
observed runs.

## References elsewhere

Found with `git grep` on the ten basenames, every helper name and all 41 test names.

**No Go file mentions any of them.** In particular:

- the agentguidance behavior checklist (`behavior_checklist_test.go`) and the installed-contract tests
  (`installed_contract_test.go`, `installed_code_contract_test.go`) name none of them;
- `.deadcode-baseline.txt` and `.refusal-ratchet-baseline.txt` name nothing here.

The one similar Go name, `TestRenderUpgradeReport_DryRunManualHintNotCountedAsPending` in
`internal/update/upgrade/executor_test.go`, is a different test.

| Where | What it says | Action |
|---|---|---|
| `docs/specs/go/test-triage.md:97` | `persona/main`, `uninstall/main`, `testenv/isolate` as scaffolding | update to the new names (or mark resolved by K26) |
| `docs/specs/go/test-triage.md:104-106` | `agentguidance/orchestrator_module_{install,transaction}`; `app/{update, upgrade, parity, install_modifier_preflight, install_prepared_dispatch}` as only-checks | same |
| `docs/specs/go/test-triage.tsv:56, 57, 60, 66, 68, 377, 378, 422, 446, 625` | one row per original | update the paths |
| `docs/specs/go/app.md:164-171` (§2.3) | test-declared names `setupMockHome`, `runInstallForParity`, `envContains`, `renderUpgradeReportForTest` | drop `envContains` (dead, not recreated); the rest keep their names |
| `docs/specs/go/app.md:637-642` | "Everything after system detection … The existing internal tests cover them" | still true; optionally name the new files |
| `docs/specs/go/tui-model.md:61, 980` | `internal/app/parity_test.go` checks `NewModel(detection, "dev")` against the CLI selection | point to `install_post_detection_test.go` (A3, A4) |
| `docs/specs/go/tests-k9.md:140, 927, 987` | `setupMockHome` callers `install_modifier_preflight_test.go:30`, `install_prepared_dispatch_test.go:24`, `update_test.go:261` ("kept 'unsure' files, not yet rewritten") | point to `install_post_detection_test.go` (A1, A2) and `update_upgrade_seams_test.go` (D6) |
| `docs/specs/go/components-agentguidance.md:736-739` | the module plan and core transaction internals are covered by `orchestrator_module_install_test.go` and `orchestrator_module_transaction_test.go` | point to `module_plan_lifecycle_test.go` and `module_core_publication_test.go` |
| `docs/specs/go/managedownership.md:24, 213` | the two agentguidance files use `managedownership.Hash` | update the file names |
| `docs/specs/go/components-persona.md:104-107, 318` | `TestMain` calls `testenv.Isolate()` (unsets `XDG_CONFIG_HOME`, `LSH_HOME`, `LSH_ENGRAM_BIN`); `main_test.go` among the internal tests | name unchanged; update the file name at 318 |
| `docs/specs/go/components-uninstall.md:136` | `TestMain` (calls `testenv.Isolate()`) among the test-declared names | name unchanged; no edit needed |
| `docs/specs/go/tests-k0.md:562`, `tests-k24.md:51-52`, `tests-k10.md:92`, `components-communitytool.md:202` | describe `testenv.Isolate()` for other packages' `TestMain`s | unaffected (`isolate.go` is not in scope) |

**Test names other files cite:** none. No document or Go file cites any of the 41 test names.

## Notes for the writer

- The `internal/app` tests replace package seams (`detectSystem`, `ensureCurrentOSSupported`, `runTUI`, the four update
  seams) and environment variables (`setupMockHome`, `t.Setenv`), so none may call `t.Parallel`. Restore every seam in
  `t.Cleanup`; K9's `k9Swap(t, &seam, value)` in `home_fixtures_test.go` does exactly that and may be reused.
- `internal/app` has no `testenv.Isolate` (its owner `TestMain` sets only `HOME`). A1 writes install state through
  `state.Write(home, …)`, which honors `LSH_HOME`. An inherited `LSH_HOME` would therefore send A1's fixture into the
  real state folder. This is not a regression of this unit; `tests-k1.md:46` already notes that the app `TestMain` does not isolate. Do not add `Isolate` to the
  owner file without approval.
- U1 to U4 and A7 to A11 depend on the host: real detection, and for U1 to U4 the network and the `engram` on `PATH`.
  Keep the accepted-error rules exactly as written, or they become flaky offline. Read the U-section hazard before
  writing U2 and U3.
- The agentguidance tests use only temporary directories and the reused legacy-test entry points. Do not re-implement
  the plan in the test files; `components-agentguidance.md` 3.8 and 3.9 describe the production behavior they pin.
- Mode assertions compare `info.Mode()` in full. A file the test writes at `0o640` or `0o600` must keep that exact mode
  after an update; that is the behavior pinned by M3 and M6.

## Owner decision (2026-12-07)

The owner resolved the upgrade hazard and the missing isolation:

- All four `RunArgs` upgrade tests replace `updateCheckFiltered` with a fixed engram `UpdateAvailable` answer, so none reaches the network. `TestRunArgs_UpgradeNoArgs` and `TestRunArgs_UpgradeToolFilter` also replace `upgradeExecuteWithOptions` with a recorder. The first asserts exactly one call that is not a dry run. The second asserts that the check filter is exactly `[engram]` and that the executor is called once. Both now fail on any error instead of logging it. The two dry-run tests keep the real executor, whose dry-run path returns before it downloads anything.
- The app `TestMain` calls `testenv.Isolate()` before it sets `HOME`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/install_modifier_preflight_test.go` | deleted; rewritten as `internal/app/install_post_detection_test.go` (this unit) |
| `internal/app/install_prepared_dispatch_test.go` | deleted; rewritten as `internal/app/install_post_detection_test.go` (this unit) |
| `internal/app/parity_test.go` | deleted; rewritten as `internal/app/install_post_detection_test.go`, `internal/app/platform_guard_dispatch_test.go` (this unit) |
| `internal/app/update_test.go` | deleted; rewritten as `internal/app/update_upgrade_seams_test.go` (this unit) |
| `internal/components/agentguidance/orchestrator_module_install_test.go` | deleted; rewritten as `internal/components/agentguidance/module_plan_lifecycle_test.go` (this unit) |
| `internal/components/agentguidance/orchestrator_module_transaction_test.go` | deleted; rewritten as `internal/components/agentguidance/module_core_publication_test.go` (this unit) |
| `internal/components/persona/main_test.go` | deleted; rewritten as `internal/components/persona/testmain_test.go` (this unit) |
| `internal/components/uninstall/main_test.go` | deleted; rewritten as `internal/components/uninstall/testmain_test.go` (this unit) |
| `internal/testenv/isolate_test.go` | deleted; rewritten as `internal/testenv/isolate_unset_test.go` (this unit) |
