# K9: end-to-end tests that need a built binary (internal/app, e2e/organicruntime)

Unit K9 rewrites, clean-room, four inherited test files listed in the "Keep and rewrite" table of `test-triage.md`
(row K9): three in `internal/app` (package `app`, internal tests) and one in `e2e/organicruntime` (package
`organicruntime_test`, external tests). A writer builds the new files from this document alone; then the originals
are deleted in the same commit. Every scenario, table row and assertion below has to survive, and the shared
declarations listed under "Cross-file dependencies" must keep their exact names and signatures (and, for the e2e
fixture type, its field names and types), because files that stay (`internal/app` "unsure" files and K8's
`claude_fork_comparison_test.go`) use them.

**Snapshot.** Branch `feat/own-license-rewrite` at `ba00f7ccb`. All four files resolve with `git ls-files`:
`e2e/organicruntime/claude_subagent_tools_test.go`, `internal/app/app_test.go`, `internal/app/tty_boundary_test.go`,
`internal/app/review_validate_nondeciding_test.go`; none is missing. 56 test functions, 58 subtests. On the snapshot
machine `go test -count=1 -v -run '^(<the 55 app names>)$' ./internal/app` took about 20 s and all 55 passed with
none skipped (51 subtests); the slowest are `TestTUIExecutePreservesConcurrentCLIStateMutation` 10.0 s (builds
`cmd/lsh`, runs it twice), `TestTuiSyncPreservesClaudeAssignments` 1.1 s, `TestRunArgsNativeSDDCommandsNoLongerDispatch`
0.7 s, `TestRunArgsShellCommandIsRetired` 0.7 s, `TestBuiltBinaryClosedStdinRefusesBeforeBubbleTea` 0.6 s.
`TestClaudeMarkdownSubagentsEnforceEmptyTools` skipped (gate not set; see File 8).

### Gating per original file

| Original | Package, build tags | TestMain / sandbox | Binary | Gate | In `scripts/test.sh` |
|---|---|---|---|---|---|
| `e2e/organicruntime/claude_subagent_tools` | `organicruntime_test` (external), no build tag | K8's TestMain in `organic_runtime_test.go` (see "Shared dependencies"); the test itself uses a temp dir as the Claude project and a loopback `httptest` server as the API | Does **not** use the lsh binary that TestMain builds; it runs the real `claude` found with `exec.LookPath("claude")` and requires `claude --version` to print exactly `2.1.289 (Claude Code)` | Skips unless `LSH_CLAUDE_SUBAGENT_E2E=1`, and under `testing.Short()` | The package is in the "rest" `go test` run, so TestMain still builds `./cmd/lsh` every run; this test skips there. On demand only: `LSH_CLAUDE_SUBAGENT_E2E=1 go test -run '^TestClaudeMarkdownSubagentsEnforceEmptyTools$' ./e2e/organicruntime` with Claude Code 2.1.289 on PATH. |
| `internal/app/app_test` | `app` (internal), no build tag | Kept `main_test.go` (owner-written): points `HOME` at a fresh `os.MkdirTemp("", "lsh-app-test-home-")` dir for the whole binary, removes it after | `TestTUIExecutePreservesConcurrentCLIStateMutation` builds `../../cmd/lsh` (`buildAppCandidateBinary`, below) and runs it; every other test is in-process (`RunArgs`, package functions) | No env gate; two tests skip when a symlink cannot be created | Yes, in the "rest" run, including under `-short` (the binary-building test does not check `testing.Short()`). |
| `internal/app/tty_boundary_test` | `app`, no build tag | Same TestMain | `TestBuiltBinaryClosedStdinRefusesBeforeBubbleTea` builds `./cmd/lsh` from the repo root (found from the source file) and runs it with closed stdin | That test skips under `testing.Short()` (`built-binary process coverage is not run in short mode`) | Yes ("rest" run); the built-binary test skips under `-short`. |
| `internal/app/review_validate_nondeciding_test` | `app`, no build tag | Same TestMain; each test also sets `HOME`, `USERPROFILE`, `GOCACHE`, `TMPDIR` with `t.Setenv` | None: in-process `RunArgs`, plus `git init` | None | Yes ("rest" run). |

Skips, parallelism and process state:
- Skips: the two gates above, plus `TestTuiSyncModelConfigPropagatesAssignmentWriteFailure` and
  `TestTUIExecuteReturnsStatePersistenceFailure`, which skip (`t.Skipf("state symlink unavailable: %v", err)`) when
  `os.Symlink` fails. No other test skips.
- Parallel: no test or subtest calls `t.Parallel()`; keep every test sequential. They swap package seams
  (`ensureCurrentOSSupported`, `detectSystem`, `isattyFn`, `runTUI`, `appStateWriteReconciled`, `updateCheckFiltered`,
  `updateCheckAll`, `upgradeExecute`, `upgradeExecuteWithOptions`, each restored at cleanup), set `HOME`/`USERPROFILE`
  (`setupMockHome` or `t.Setenv`), `GOCACHE`, `TMPDIR`, change cwd (`t.Chdir`), or run child processes.
- Child processes: `go build` (two tests), the built `lsh` (two tests), `git init` (File 7 helper), and `claude`
  (File 8).
- Files read from the repo: File 7 reads `contracts/review-integration/v2/schemas/gate-result.schema.json` by the
  relative path `../../contracts/review-integration/v2/schemas/gate-result.schema.json` (cwd = package dir).

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file(s) |
|---|---:|---:|---|---|
| app/app | 1,477 | 46 (26 subtests) | 1 shared + 4 local + 1 dead | `home_fixtures_test.go` (shared helper), `command_dispatch_test.go` (15), `backup_restore_dispatch_test.go` (6), `tui_assignments_test.go` (19), `tui_execute_state_test.go` (5), `terminal_gate_test.go` (1) |
| app/tty_boundary | 256 | 4 (4 subtests) | 2 local (one used by app/app) | `home_fixtures_test.go` (helper), `terminal_gate_test.go` (4) |
| app/review_validate_nondeciding | 327 | 5 (21 subtests) | 2 local | `validate_gate_delivery_test.go` (5) |
| e2e/organicruntime/claude_subagent_tools | 278 | 1 (7 subtests) | 4 shared + 1 shared type | `claude_scripted_api_test.go` (shared fixture), `claude_empty_tools_proof_test.go` (1) |
| **total** | **2,338** | **56 (58 subtests)** | | 9 new files |

Subtest count: app/app 4 (restore help flags) + 3 (SDD commands) + 3 (shell) + 2 (assignment storage) + 3 (help
spellings) + 8 (work commands) + 3 (upgrade tokens) = 26; tty 2 + 2 = 4; validate 5 + 1 + (5 + 5 nested) + 5 = 21;
e2e 7. Total 58.

Directories: the first seven new files are in `internal/app/` (package `app`, internal: the tests touch unexported
seams); the last two are in `e2e/organicruntime/` (package `organicruntime_test`). None of the nine names exists in
the repo today, none is proposed by another `tests-k*.md`, and `git grep` of each stem (`home_fixtures`,
`command_dispatch`, `backup_restore_dispatch`, `tui_assignments`, `tui_execute_state`, `terminal_gate`,
`validate_gate_delivery`, `claude_scripted_api`, `claude_empty_tools_proof`) is empty. No new name contains an
original basename (`app`, `tty_boundary`, `review_validate_nondeciding`, `claude_subagent_tools`) and none is a prefix
of one. The grouping is a proposal; any split is fine as long as each test and helper lands exactly once. Do not
reuse an original basename: the originals are deleted.

**Names.** Keep every `Test…` name unchanged (`lsh/tasks/*.md` logs cite two of them; `go test -run` history stays
usable). Keep the shared declarations with their exact signatures (File 1 and File 8a). Names of local helpers are
free; the names given below are the originals. If a local helper is renamed, update the test-only name list in
`docs/specs/go/app.md` §2.3 (see References). Do not recreate the dead helper `writeAppSDDStatusFile`.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`. Every check is Fatal unless marked "Error" (`t.Error`/`t.Errorf`, the test goes
  on) or "Log". Quoted messages are the original texts; keep their wording, formatting verbs may differ. "No error"
  means a non-nil error is Fatal with the error (message free unless quoted).
- "Run `args`" = `RunArgs(args, &buf)` (production `RunArgs(args []string, stdout io.Writer) error`, `app.go`) into a
  fresh `bytes.Buffer`; "output" is that buffer.
- "Mock home H" = `setupMockHome(t, H)` (File 1): `HOME` and `USERPROFILE` point at `H`.
- "Stub platform ok" = replace `ensureCurrentOSSupported` with a func returning nil. "Stub platform failing (msg)" =
  returning `fmt.Errorf(msg)`. "Stub detection (result, err)" = replace `detectSystem` with a func returning them.
  Every seam replaced is restored to its original at cleanup (`t.Cleanup`).
- "Supported detection" = `system.DetectionResult{System: system.SystemInfo{Supported: true}}`; "supported linux
  detection" additionally sets `Profile: system.PlatformProfile{OS: "linux", Supported: true}`.
- "Write state S" = `state.Write(home, S)`, no error (message free; originals use `state.Write: %v` or plain
  `t.Fatal(err)`). "Read state" = `state.Read(home)`, no error. `state.Path(home)` = `<home>/.lsh/state.json`.
- "TUI sync (overrides)" = `tuiSync(home)(overrides)`, returning `(changed []string, err error)`.
- "TUI execute (selection, resolved)" = `tuiExecute(selection, resolved, system.DetectionResult{}, nil)`, returning a
  `pipeline.ExecutionResult` whose `Err` is checked.
- "Writer-handoff skill" = `<home>/.claude/skills/lsh-writer-handoff/SKILL.md`; "agents dir" =
  `<home>/.claude/agents`.

### Production identifiers and values used

| Identifier | Value / where |
|---|---|
| `model.AgentClaudeCode` | `claude-code` |
| `model.ClaudeModelHaiku` / `Sonnet` / `Opus` | `haiku` / `sonnet` / `opus` |
| `model.ClaudeEffortMax` | `max` |
| `model.ComponentPermission` / `ComponentSkills` | `permissions` / `skills` |
| `model.SkillCognitiveDoc` | `cognitive-doc-design` |
| `model.PresetFullGentleman` | `full-gentleman`; `model.PresetID("custom")` = `custom` |
| `backup.BackupSourceInstall` | `install` |
| `backup.ManifestFilename` | `manifest.json` |
| `errUnsupportedUpgradeArgument` (`upgrade_args.go`) | `errors.New("unsupported upgrade argument")` |

Package seams the tests replace (all package vars): `ensureCurrentOSSupported func() error`, `detectSystem
func(context.Context) (system.DetectionResult, error)`, `isattyFn func(uintptr) bool` (all `app.go`); `runTUI
func(tea.Model, ...tea.ProgramOption) (tea.Model, error)`, `appStateWriteReconciled func(string, state.InstallState)
error` (default `state.WriteReconciled`) (both `tui.go`); `updateCheckFiltered func(context.Context, string,
system.PlatformProfile, []string) []update.UpdateResult`, `updateCheckAll func(context.Context, string,
system.PlatformProfile) []update.UpdateResult`, `upgradeExecute func(context.Context, []update.UpdateResult,
system.PlatformProfile, string, bool, ...io.Writer) upgrade.UpgradeReport`, `upgradeExecuteWithOptions
func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, upgrade.ExecuteOptions)
upgrade.UpgradeReport` (all `update.go`).

Production functions the tests call directly: `RunArgs`; `ListBackups() []backup.Manifest` (`backups.go`);
`hasHelpFlag(args []string) bool` (`help.go`); `tuiExecute`, `tuiSync(homeDir string) tui.SyncFunc`,
`syncAgentIDs(homeDir string, overrides *model.SyncOverrides) []model.AgentID`, `applyOverrides(selection
*model.Selection, overrides *model.SyncOverrides)`, `loadPersistedAssignments(homeDir string, selection
*model.Selection)`, `persistAssignments(homeDir string, selection model.Selection) error` (the tests ignore its
error), `claudePhaseAssignmentsToState(map[string]model.ClaudePhaseAssignment)
map[string]state.ClaudePhaseAssignmentState` (all `tui.go`). Other packages: `backup.WriteManifest(path, Manifest)`,
`state.Write`, `state.Read`, `state.Path`, `state.WriteReconciled`, `model.ClaudePhaseAssignmentsFromLegacy`,
`screens.NewClaudeModelPickerStateFromPhaseAssignments` (its result's `Assignments[role].Model`),
`Manifest.DisplayLabel()`, `agents.NewAdapter`, `adapter.SubAgentsDir(home)`, `reviewassets.InstallNativeAgents(home,
adapter, reviewassets.InstallOptions{})`.

## Shared dependencies (defined elsewhere; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain (package `app`) | `internal/app/main_test.go` (owner-written, kept) | Sets `HOME` (only `HOME`) to a fresh temp dir for the whole binary, because `RunArgs` migrates a legacy install under the home dir. |
| TestMain (package `organicruntime_test`) | `e2e/organicruntime/organic_runtime_test.go` (K8) | Fake-agent and actor re-exec modes (`LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_AGENT`, `LSH_ORGANIC_ACTOR_ROLE`); with `LSH_ORGANIC_TEST_BINARY` it resolves that binary; otherwise it builds `go build -trimpath -o <tmp>/lsh ./cmd/lsh` (5 min timeout) before `m.Run()`. File 8b does not use that binary. |
| `organicCommandContext(ctx context.Context, name string, arguments ...string) *exec.Cmd` | `organic_runtime_test.go` (K8) | `exec.CommandContext` with `WaitDelay = 10 * time.Second` (`organicCommandWaitDelay`). |

---

## File 1: `internal/app/home_fixtures_test.go` (shared helpers, no tests)

1. **`setupMockHome(t *testing.T, home string)`** (from app/app). Shared: besides K9 (14 calls in app/app, one of
   them inside the upgrade sentinels, and 2 in tty_boundary) it is called by `install_modifier_preflight_test.go:30`, `install_prepared_dispatch_test.go:24` and
   `update_test.go:261` (all kept "unsure" files). Starts with `t.Helper()`. Records the current `HOME` and
   `USERPROFILE`, sets both to `home`, and at cleanup sets both back to the recorded values (an originally unset
   variable comes back as empty, the original's quirk; restoring via `t.Setenv` is acceptable because no caller is
   parallel). Keep the exact signature.
2. **Assume interactive terminal** (original `assumeInteractiveTTY(t)`, tty_boundary; used by tty_boundary's sibling
   `TestRunArgs_TUIFailsClosedOnUnreadableState` in app/app; name free). `t.Helper()`; replaces `isattyFn` with a
   func that always returns true, restored at cleanup. Place it here or in File 6 (its only user after the
   rewrite).

---

## File 2: `internal/app/command_dispatch_test.go` (15 tests from app/app)

### Local helper

- **Upgrade effect sentinels (t, home)** (original `installUpgradeSentinels`). `t.Helper()`; mock home `home`; saves
  and restores at cleanup `ensureCurrentOSSupported`, `detectSystem`, `updateCheckFiltered`, `updateCheckAll`,
  `upgradeExecute`, `upgradeExecuteWithOptions`. Replacements: `ensureCurrentOSSupported` returns error
  `ensureCurrentOSSupported must not run for this upgrade invocation`; `detectSystem` returns an empty result and
  error `detectSystem must not run for this upgrade invocation`; the other four Fatal when called, with
  `updateCheckFiltered must not run for this upgrade invocation`, `updateCheckAll must not run for this upgrade
  invocation`, `upgradeExecute must not run for this upgrade invocation`, `upgradeExecuteWithOptions must not run for
  this upgrade invocation` (returning nil / zero reports after the Fatal).

### Test: `TestRunArgsUninstallIsDispatched`

Pins: `uninstall` reaches `cli.RunUninstall` without panicking. Run `["uninstall"]`; the error is ignored (usage help
without flags is fine). No assertion beyond not panicking.

### Test: `TestRunArgsUninstallBypassesPlatformValidation`

Pins: `uninstall` is dispatched before the platform check. Stub platform failing (`unsupported platform`). Run
`["uninstall"]`, error ignored; no assertion beyond not panicking.

### Test: `TestRunArgsUninstallReportsBackupOnFailure`

Pins: a failed uninstall still reports the backup it took. `home = t.TempDir()`, mock home, `t.Chdir(t.TempDir())`.
Create the parent of `state.Path(home)` (0o755) and write `{` there (0o644) (no error). Run `["uninstall", "--agent",
"claude-code", "--yes"]`. The error must be non-nil and contain `read install state` (Fatal `RunArgs(uninstall) error
= <err>, want install state read failure`). The output must contain each of `Backup:` and `Backup path:` (Fatal
`RunArgs(uninstall) output missing <want>:\n<output>`).

### Test: `TestRunArgsInstallHelpPrintsInstallSpecificHelp`

Pins: `install --help` prints install help and runs before platform validation. Stub platform failing (`platform
validation should not run for install help`). Run `["install", "--help"]`, no error (Fatal `RunArgs(install --help)
error = …`). The output must contain each of `--channel`, `beta`, `nightly`, `LSH_CHANNEL` (Fatal `install help
missing <want>; output:\n<out>`).

### Test: `TestRunArgsRestoreHelpBypassesSystemDetection`

Pins: an explicit restore help request is answered before system detection (a host with no resolvable home can read
the usage), while a non-help restore still goes through detection.

Stub platform ok; stub detection (empty result, error `$HOME is not defined`). Four subtests, named by the flag, in
order `--help`, `-help`, `-h`, `--h`: Run `["restore", <flag>]`, no error (Fatal `RunArgs(restore <flag>) error =
…`); the output must contain each of `lsh restore [--list | latest | <id>] [--yes]`, `list available backups without
restoring`, `skip confirmation prompt` (Fatal `restore help missing <want>; output:\n<out>`). After the subtests (in
the parent test): Run `["restore", "--list"]`; the error must be non-nil and contain `$HOME is not defined` (Fatal
`RunArgs(restore --list) error = <err>, want detection failure`).

### Test: `TestHelpFlagSpellings`

Pins: `hasHelpFlag` recognises exactly the four spellings the flag package treats as help. Pure. For each of
`--help`, `-help`, `-h`, `--h`: `hasHelpFlag([arg])` must be true (Error `hasHelpFlag(<arg>) = false, want true`). For
each of `--list`, `latest`, `--helpx`: false (Error `hasHelpFlag(<arg>) = true, want false`). `hasHelpFlag(nil)` must
be false (Error `hasHelpFlag(empty) = true, want false`). No subtests.

### Test: `TestRunArgsNativeSDDCommandsNoLongerDispatch`

Pins: the retired native SDD commands are unknown commands, even with `--help`. Three subtests named by the command,
in order `sdd-status`, `sdd-continue`, `sdd-attempt`: Run `[command, "--help"]`; the error must be non-nil and contain
`unknown command "<command>"` (built with `%q`) (Fatal `RunArgs(<command> --help) error = <err>, want unknown command;
output = <output>`). No seam stubs (the real platform check and detection run).

### Test: `TestRunArgsShellCommandIsRetired`

Pins: `shell` is retired in every form. Three subtests named by `strings.Join(args, " ")`, in order: `shell`
(`["shell"]`), `shell install` (`["shell", "install"]`), `shell --help` (`["shell", "--help"]`). Each: Run args; the
error must be non-nil and contain `unknown command "shell"` (Fatal `RunArgs(<args>) error = <err>, want unknown
command "shell"; output = <output>`). No seam stubs.

### Test: `TestRunArgsDispatchesCompactReviewFacadeBeforePlatformValidation`

Pins: `review --help` and `review repair --help` are dispatched before platform validation, list the current verb set
and omit retired verbs. Stub platform failing (`unsupported platform`). Run `["review", "--help"]`, no error (Fatal
`RunArgs(review --help) error = …`). The output must contain exactly
`review <acknowledge-approved|capture-result|capture-correction-plan|capture-refuter|capture-unachievable|capture-validation|lens-context|capabilities|assess|start|validate|status|run|repair|invalidate|abandon|recover|reclaim|store-reset|inspect-authority|inspect-candidate|reopen-results|schema>`
(Fatal `compact review help missing:\n<out>`), and must contain neither `preserve-result` nor `dispose-result` (Fatal
`compact review help still advertises retired <word>:\n<out>`). Reset the buffer; Run `["review", "repair",
"--help"]`: no error and the output contains `provider-owned` (one Fatal for both, `RunArgs(review repair --help) =
<err>\n<out>`).

### Test: `TestRunArgsDispatchesReviewModeBeforePlatformValidation`

Pins: `review mode` is dispatched before platform validation and rejects unknown sub-commands. Stub platform failing
(`unsupported platform`). Run `["review", "mode", "--help"]`, no error (Fatal `RunArgs(review mode --help) error =
…`); the output must contain `lsh review mode <enable|disable|status>` (Fatal `review mode help missing:\n<out>`).
Reset; Run `["review", "mode", "toggle"]`; the error must be non-nil and contain `unknown review mode command` (Fatal
`RunArgs(review mode toggle) error = <err>`).

### Test: `TestVersionBeforeSystemGuards`

Pins: `version` succeeds without detection or platform guards. No stubs. Run `["version"]`, no error (Fatal `version
should not fail: <err>`); the output must contain `lsh` (Error `version output should contain 'lsh'`).

### Test: `TestHelpCommand`

Pins: `help`, `--help` and `-h` print the top-level usage. Three subtests named by the arg, in order `help`,
`--help`, `-h`: Run `[arg]`, no error (Fatal `help should not fail: <err>`); the output must contain `USAGE` (Error
`help output for <arg> should contain USAGE`) and `COMMANDS` (Error `help output for <arg> should contain COMMANDS`).
No stubs.

### Test: `TestUnknownCommandSuggestsHelp`

Pins: an unknown command fails and points at `lsh help`. Run `["notacommand"]`; the error must be non-nil (Fatal
`unknown command should return error`) and contain `lsh help` (Error `unknown command error should suggest 'lsh
help'`).

### Test: `TestRunArgsRetiredWorkCommandsNoLongerDispatch`

Pins: every retired `work-*` command falls through to the unknown-command error, even on a supported host. Stub
platform ok; stub detection (supported detection, nil). Eight subtests named by the command, in order
`work-capabilities`, `work-start`, `work-route`, `work-advance`, `work-verification-decide`, `work-reconcile`,
`work-status`, `work-transition`: Run `[command]`; the error must be non-nil (Fatal `RunArgs(<command>) error = nil,
want unknown command`) and contain `unknown command "<command>"` (`%q`) (Fatal `RunArgs(<command>) error = <err>,
want unknown command`).

### Test: `TestRunArgs_UpgradeUnsupportedOptionStopsBeforeAnyEffect`

Pins (#535): `upgrade` with an unsupported dash argument, including `--help`/`-h`, is refused before any effect, with
an identifiable error. Three subtests named by the token, in order `--verbose`, `--help`, `-h`. Each: install the
upgrade effect sentinels with a fresh `t.TempDir()` home; Run `["upgrade", token]`. The error must be non-nil (Fatal
`RunArgs(upgrade <token>) error = nil, want error`), contain `unsupported upgrade argument: "<token>"` (built as
``fmt.Sprintf(`unsupported upgrade argument: %q`, token)``) (Fatal `RunArgs(upgrade <token>) error = <err>, want
<want>`), and satisfy `errors.Is(err, errUnsupportedUpgradeArgument)` (Fatal `RunArgs(upgrade <token>) error not
identifiable: <err>`). The sentinels prove zero effects.

---

## File 3: `internal/app/backup_restore_dispatch_test.go` (6 tests from app/app)

Backup fixture convention: backup root `<home>/.lsh/backups`; each manifest is written with
`backup.WriteManifest(<root>/<ID>/manifest.json, m)` after `os.MkdirAll(<root>/<ID>, 0o755)` (Fatal `MkdirAll: …`,
`WriteManifest: …`). `RootDir` is always `<root>/<ID>`; `Entries` is an empty non-nil slice unless stated.

### Test: `TestListBackupsNewestFirst`

Pins: `ListBackups` returns manifests newest first by `CreatedAt`. `home = t.TempDir()`. Write, in this order,
`older` (`CreatedAt` 2026-03-20 10:00:00 UTC) and `newer` (`CreatedAt` 2026-03-22 15:04:05 UTC). Mock home, then
`ListBackups()`. Length must be 2 (Fatal `ListBackups() returned <n> manifests, want 2`); `[0].ID == "newer"` (Error
`ListBackups()[0].ID = <id>, want "newer" (newest first)`); `[1].ID == "older"` (Error `ListBackups()[1].ID = <id>,
want "older"`).

### Test: `TestListBackupsWithSourceMetadata`

Pins: listed manifests keep `Source` and `Description`. Write one manifest `test-with-source` (`CreatedAt =
time.Now().UTC()`, `Source = backup.BackupSourceInstall`, `Description = "pre-install snapshot"`). Mock home,
`ListBackups()`. Length 1 (Fatal `ListBackups() returned <n> manifests, want 1`); `Source == install` (Error `Source =
<got>, want <want>`); `Description == "pre-install snapshot"` (Error `Description = <got>, want <want>`).

### Test: `TestListBackupsFallsBackGracefullyForOldManifests`

Pins: an old manifest without `Source`/`Description` is still listed and has a non-empty display label. Write one
manifest `old-backup` (`CreatedAt = time.Now().UTC()`, no Source, no Description). Mock home, `ListBackups()`. Length
1 (Fatal as above); `manifests[0].DisplayLabel()` must not panic and must be non-empty (Error `DisplayLabel()
returned empty string, want non-empty fallback label`).

### Test: `TestRunArgsRestoreListIsDispatched`

Pins: `restore --list` is dispatched and answers (a list or a no-backups message), never `unknown command`. Mock home
(empty temp dir). Run `["restore", "--list"]`, no error (Fatal `RunArgs(restore --list) error = …`); output non-empty
(Fatal `restore --list produced no output`); output must not contain `unknown command` (Error `restore is not
registered in RunArgs; got: <out>`). Note: `lsh/tasks/review-session-permission.md` logs one unexplained one-off
failure of this test; keep it as is.

### Test: `TestRunArgsRestoreByIDWithYes`

Pins: `restore <id> --yes` restores end to end through `RunArgs`. `home = t.TempDir()`; write `<home>/config.md` =
`original\n` (0o644). Snapshot dir `<root>/test-backup-001`; write `<snapshot dir>/files/config.md` =
`backup-content\n` (0o644, parents 0o755). Manifest `test-backup-001` (`CreatedAt = time.Now().UTC()`, `RootDir =`
snapshot dir, `Source = install`, one entry `{OriginalPath: <home>/config.md, SnapshotPath: <snapshot file>, Existed:
true, Mode: 0o644}`) written to `<snapshot dir>/manifest.json`. Fatal messages for setup: `WriteFile: …`, `MkdirAll:
…`, `WriteFile snapshot: …`, `WriteManifest: …`. Mock home. Run `["restore", "test-backup-001", "--yes"]`, no error
(Fatal `RunArgs(restore test-backup-001 --yes) error = …`). The lower-cased output must contain `restor` (Error
`restore output should confirm restoration; got:\n<out>`). The restored file content is not checked.

### Test: `TestRunArgsRestoreUnknownIDReturnsError`

Pins: an unknown backup ID is an error, not an undispatched command. Mock home (empty). Run `["restore",
"no-such-backup", "--yes"]`; the error must be non-nil (Fatal `RunArgs(restore no-such-backup) expected error`) and
must not contain `unknown command` (Error `restore returned 'unknown command' — not dispatched: <err>`).

---

## File 4: `internal/app/tui_assignments_test.go` (19 tests from app/app)

### Local helpers

- **Bool pointer** (original `boolPtr(b bool) *bool`): returns a pointer to a copy of `b`.
- **Sorted relative file list (t, root) []string** (original `filesUnder`): `t.Helper()`; walks `root` recursively,
  collects every non-directory entry as its path relative to `root`, sorts the list. Any walk error is Fatal `walk
  <root>: <err>`. (A missing root is a walk error.)

### Test: `TestClaudeNativeReviewAssignmentsPersistThroughAppStateConversion`

Pins: review-role phase assignments survive conversion to state and back. Roles in order `risk`, `readability`,
`reliability`, `resilience`, `refuter`, `validator`, each assigned `{Model: haiku}`. `home = t.TempDir()`; write state
`{ClaudePhaseAssignments: claudePhaseAssignmentsToState(assignments)}` (no error, plain `t.Fatal`).
`loadPersistedAssignments(home, &reopened)` with an empty selection. For each role,
`reopened.ClaudePhaseAssignments[role].Model` must be `haiku` (Error `reopened <role> model = <got>, want haiku`).

### Test: `TestTuiSyncAppliesStrictTDDOverride`

Pins: `applyOverrides` applies a `StrictTDD` override of true. Selection `{StrictTDD: false}`, overrides
`{StrictTDD: &true}`. After `applyOverrides`, `StrictTDD` must be true (Fatal `Selection.StrictTDD = false after
applyOverrides with StrictTDD=true override; field is not being applied`).

### Test: `TestTuiSyncAppliesStrictTDDOverrideFalse`

Selection `{StrictTDD: true}`, overrides `{StrictTDD: &false}`; afterwards false (Fatal `Selection.StrictTDD = true
after applyOverrides with StrictTDD=false override`).

### Test: `TestTuiSyncStrictTDDNilOverrideNoChange`

Selection `{StrictTDD: true}`, overrides `{StrictTDD: nil}`; afterwards still true (Fatal `Selection.StrictTDD changed
unexpectedly; nil override should not modify the field`).

### Test: `TestTuiSyncTargetAgentsOverridePersistedInstallState`

Pins: explicit target agents win over the persisted list, deduplicated, empty IDs dropped. Write state
`{InstalledAgents: ["cursor"]}`. `syncAgentIDs(home, {TargetAgents: [claude-code, claude-code, ""]})` must be exactly
`[claude-code]` (Fatal `syncAgentIDs() = <got>, want [claude-code]`).

### Test: `TestTuiSyncTargetAgentsFallsBackToDiscoveredAgents`

Pins: with no overrides, the persisted agents are used and retired agents are ignored. Write state
`{InstalledAgents: ["cursor", "claude-code"]}`. `syncAgentIDs(home, nil)` must be exactly `[claude-code]` (Fatal
`syncAgentIDs(nil) = <got>, want [claude-code] (retired agents are ignored)`).

### Test: `TestTuiSyncSelectionPreservesCustomPermissionExclusion`

Pins: a configured custom selection in state replaces the default selection on load, so a deliberately excluded
component stays excluded. Write state `{InstalledAgents: ["opencode"], SelectionConfigured: true, Components:
[skills], Skills: [cognitive-doc-design], Preset: "custom"}` (plain `t.Fatal`). Selection `{Agents: [claude-code],
Components: [permissions], Preset: full-gentleman}`; `loadPersistedAssignments(home, &selection)`. Afterwards
`selection.HasComponent(permissions)` must be false, `Skills` deep-equal `[cognitive-doc-design]`, and `Preset ==
"custom"` (one Fatal `TUI sync replaced custom selection: <selection %#v>`).

### Test: `TestTuiSyncPreservesClaudeAssignments`

Pins: two consecutive TUI syncs leave saved Claude assignments untouched in either storage form (phase map or legacy
map), the picker reopens with them, and the writer-handoff skill exposes no orchestrator model row.

Saved assignments: `orchestrator` → opus, `risk` → haiku, `lsh-judge-a` → sonnet, `default` → sonnet. Two subtests
from `phase` in order false, true, named `phase=false` and `phase=true` (`fmt.Sprintf("phase=%t", phase)`). Each:
`home = t.TempDir()` (no mock home); initial state `{InstalledAgents: ["claude-code"]}` plus, when `phase`,
`ClaudePhaseAssignments` = each saved role → `{Model: <alias>}`, otherwise `ClaudeModelAssignments` = each saved role →
`<alias>`; write it (plain `t.Fatal`). Then two sync runs (index 0, 1), each:
1. TUI sync (nil), no error (Fatal `sync <i>: <err>`).
2. Read state; `ClaudePhaseAssignments` and `ClaudeModelAssignments` must each deep-equal the initial state's (nil
   stays nil) (Fatal `sync <i> changed Claude preset assignments: phase=<…> legacy=<…>`).
3. `loadPersistedAssignments` into an empty selection; take its `ClaudePhaseAssignments`, or, when not `phase`,
   `model.ClaudePhaseAssignmentsFromLegacy(reopened.ClaudeModelAssignments)`; build
   `screens.NewClaudeModelPickerStateFromPhaseAssignments` from it; `picker.Assignments["risk"].Model` must be haiku
   (Fatal `sync <i> reopened risk = <assignment>, want haiku`).
4. Read the writer-handoff skill (no error); it must not contain `| orchestrator |` (Fatal `persisted metadata must
   not expose an orchestrator model row in the parent prompt`).

### Test: `TestTuiSyncClaudeModelConfigWritesSelectedAssignments`

Pins: a TUI sync with legacy model assignments writes them into the Claude assets and state, installs no
`review-risk` agent, and keeps the orchestrator out of the writer-handoff table.

Write state `{InstalledAgents: ["pi"]}`. Assignments: `risk`, `lsh-judge-a`, `default` → haiku. TUI sync
(`{TargetAgents: [claude-code], ClaudeModelAssignments: <assignments>}`), no error (Fatal `tuiSync Claude model config
error: …`); `changed` non-empty (Fatal `tuiSync Claude model config changed 0 files, want Claude assets written`).
`<agents dir>/lsh-judge-a.md` must be readable (Fatal `ReadFile(<path>): …`) and contain `model: haiku` (Fatal
`lsh-judge-a.md did not receive selected model; got:\n<body>`). `os.Stat(<agents dir>/review-risk.md)` must report
not-exist (Fatal `review-risk.md agent was installed: <err>`). Read state; for every assignment key,
`ClaudeModelAssignments[key]` must equal the alias string (Fatal `ClaudeModelAssignments[<key>] = <got>, want
<want>`). The writer-handoff skill must be readable (Fatal `ReadFile(<path>): …`) and must not contain `|
orchestrator |` (Fatal `Claude parent prompt should not expose orchestrator as a configurable model row; got:\n<body>`).

### Test: `TestTuiSyncModelConfigPropagatesAssignmentWriteFailure`

Pins: when persisting assignments fails, the TUI sync returns an error and the state is unchanged.

Original state `{InstalledAgents: ["claude-code"], CommunityToolsConfigured: true, ClaudeModelAssignments:
{"review-risk": "haiku"}}`, written. Rename `state.Path(home)` to `<home>/.lsh/persisted-state.json` (Fatal `Rename:
…`) and create a symlink at `state.Path(home)` pointing to it; if `os.Symlink` fails, skip (`state symlink
unavailable: <err>`). TUI sync (`{TargetAgents: [claude-code], ClaudeModelAssignments: {"risk": sonnet}}`) must return
an error (Fatal `tuiSync() error = nil, want assignment persistence failure`). Read state (Fatal `state.Read: …`); it
must deep-equal the original (Fatal `state after failed tuiSync() = <got>, want <original>`).

### Test: `TestTuiSyncClaudePhaseAssignmentsPersistAndGenerateEffort`

Pins: phase assignments (model plus effort) persist, clear the legacy map, configure the reviewer rather than an agent
file, keep the judge's default effort out of its frontmatter, and a second identical sync is idempotent.

Write state `{InstalledAgents: ["pi"]}`. `phaseAssignments = model.ClaudePhaseAssignmentsFromLegacy({risk: sonnet,
lsh-judge-a: sonnet, default: sonnet})`, then `phaseAssignments["risk"] = {Model: sonnet, Effort: max}`. TUI sync
(`{TargetAgents: [claude-code], ClaudePhaseAssignments: phaseAssignments}`), no error (Fatal `tuiSync Claude phase
config error: …`); `changed` non-empty (Fatal `tuiSync Claude phase config changed 0 files, want Claude assets
written`). Read state (Fatal `state.Read: …`):
- `ClaudePhaseAssignments["risk"]` must exist (Fatal `persisted state missing claude_phase_assignments.risk: <map>`)
  with `Model == "sonnet"` and `Effort == "max"` (Fatal `persisted review-risk = <v>, want sonnet/max`);
- `ClaudeModelAssignments` must be nil (Fatal `legacy claude_model_assignments should be cleared when phase
  assignments are persisted; got <map>`);
- `<agents dir>/review-risk.md` must not exist (Fatal `review-risk.md agent was installed: <err>`);
- `<agents dir>/lsh-judge-a.md` readable (Fatal `ReadFile(<path>): …`), contains `model: sonnet` and does not contain
  `effort:` (Fatal `default-effort judge should have model but omit effort frontmatter; got:\n<body>`).

Record the persisted phase map, the judge file bytes (Fatal `ReadFile(<path>): …`) and the sorted relative file list
of the agents dir. Run the same TUI sync again, no error (Fatal `second tuiSync Claude phase config error: …`); if
`changed` is empty, Log `second tuiSync reported no file changes` (no failure either way). The agents-dir file list
must deep-equal the earlier one (Fatal `Claude agent file set changed after second sync: got <a> want <b>`); read
state (Fatal `state.Read after second sync: …`), its phase map must deep-equal the recorded one (Fatal
`ClaudePhaseAssignments changed after second sync: got <a> want <b>`); the judge file must be byte-equal (read Fatal
`ReadFile(<path>) after second sync: …`; mismatch Fatal `lsh-judge-a agent changed after idempotent sync`).

### Test: `TestLoadPersistedAssignmentsPopulatesEmptySelection`

Pins: persisted legacy assignments fill an empty selection. Write state `{InstalledAgents: ["opencode"],
ClaudeModelAssignments: {orchestrator: "opus", sdd-apply: "sonnet"}}`. Load into an empty selection.
`ClaudeModelAssignments["orchestrator"] == opus` (Error `persisted orchestrator metadata = <got>, want opus`);
`["sdd-apply"] == "sonnet"` (Error `ClaudeModelAssignments[sdd-apply] = <got>, want "sonnet"`).

### Test: `TestLoadPersistedAssignmentsDoesNotOverrideExisting`

Pins: assignments already in the selection are not overwritten by state. Write state `{ClaudeModelAssignments:
{sdd-apply: "haiku"}}`. Selection `{ClaudeModelAssignments: {sdd-apply: "opus"}}`; load. `["sdd-apply"]` must still
be `"opus"` (Error `ClaudeModelAssignments[sdd-apply] = <got>, want "opus" (should not be overwritten)`).

### Test: `TestPersistAssignmentsPreservesInstalledAgents`

Pins: persisting assignments is read-merge-write. Write state `{InstalledAgents: ["claude-code", "opencode"]}`.
`persistAssignments(home, {ClaudeModelAssignments: {orchestrator: "opus", sdd-apply: "sonnet"}})`. Read state:
`InstalledAgents` length 2 (Fatal `InstalledAgents = <v>, want [claude-code opencode]`);
`ClaudeModelAssignments["orchestrator"] == "opus"` (Error `persisted orchestrator metadata = <got>, want opus`);
`["sdd-apply"] == "sonnet"` (Error `ClaudeModelAssignments[sdd-apply] = <got>, want "sonnet"`).

### Test: `TestPersistAssignmentsClearsNonPhaseAssignmentMaps`

Pins: an explicitly empty legacy map clears the stored legacy map and keeps the agents. Write state
`{InstalledAgents: ["opencode", "cursor", "kiro", "claude-code"], ClaudeModelAssignments: {sdd-apply: "sonnet"}}`.
`persistAssignments(home, {ClaudeModelAssignments: {}})` (empty, non-nil). Read state: `ClaudeModelAssignments` nil
(Fatal `ClaudeModelAssignments = <v>, want nil`); `InstalledAgents` length 4 (Fatal `InstalledAgents = <v>, want
preserved agents`).

### Test: `TestApplyOverridesClaudePhaseAssignmentsClearsLegacyAssignments`

Pins: a phase-assignment override (even empty) replaces the legacy map. Selection `{ClaudeModelAssignments:
{sdd-apply: opus}}`; overrides `{ClaudePhaseAssignments: {}}` (empty, non-nil). After `applyOverrides`:
`ClaudeModelAssignments` nil (Fatal `ClaudeModelAssignments = <v>, want nil when phase assignments are provided`);
`ClaudePhaseAssignments` non-nil (Fatal `ClaudePhaseAssignments = nil, want explicit override map`).

### Test: `TestPersistAssignmentsSkipsCorruptState`

Pins: a corrupt state file is never overwritten by assignment persistence. Create the state dir (0o755) and write
`{not valid json\n` to `state.Path(home)` (0o644) (Fatal `MkdirAll: …`, `WriteFile: …`). `persistAssignments(home,
{ClaudeModelAssignments: {}})`. The file must be byte-identical (read Fatal `ReadFile: …`; mismatch Fatal
`state.json was overwritten after corrupt-state read error:\n<got>`).

### Test: `TestPersistAssignmentsClearsClaudePhaseAssignments`

Pins: an explicitly empty phase map clears both stored maps and keeps the agents. Write state `{InstalledAgents:
["claude-code"], ClaudeModelAssignments: {sdd-apply: "haiku"}, ClaudePhaseAssignments: {sdd-apply: {Model: "sonnet",
Effort: "max"}}}`. `persistAssignments(home, {ClaudePhaseAssignments: {}})`. Read state: `ClaudePhaseAssignments`
nil (Fatal `ClaudePhaseAssignments = <v>, want nil after explicit clear`); `ClaudeModelAssignments` nil (Fatal
`ClaudeModelAssignments = <v>, want nil after explicit phase clear`); `InstalledAgents == ["claude-code"]` (Fatal
`InstalledAgents = <v>, want preserved claude-code`).

### Test: `TestPersistAssignmentsNoOpWhenEmpty`

Pins: a selection with no assignment maps does not touch the state file. Write state `{InstalledAgents:
["opencode"]}`. Stat `<home>/.lsh/state.json` (errors ignored), `persistAssignments(home, model.Selection{})`, stat
again; the two `ModTime()` values must be equal (Error `persistAssignments() modified state.json when selection had
no assignments`).

---

## File 5: `internal/app/tui_execute_state_test.go` (5 tests from app/app)

### Local helper

- **Build candidate binary (t) string** (original `buildAppCandidateBinary`). `t.Helper()`; output path
  `<t.TempDir()>/lsh`; runs `go build -buildvcs=false -o <path> ../../cmd/lsh` (cwd = package dir) under a 3-minute
  context timeout (a cold build on a shared runner can exceed 30 s; the cap only guards a hung toolchain;
  `-buildvcs=false` avoids consulting repository ancestry from a linked worktree). Failure is Fatal `build candidate
  binary: <err>\n<output>`. Returns the path.

### Test: `TestTUIExecutePersistsConfiguredSelection`

Pins: a TUI install persists the configured selection (custom preset, agents, empty components and skills), keeps
the review mode, and never persists the retired strict-TDD field. Mock home; write state `{RDDMode: "off"}` (plain
`t.Fatal`). Selection `{Agents: [claude-code], Preset: "custom", Components: [] (non-nil), Skills: [] (non-nil),
StrictTDD: true}`; TUI execute (selection, `planner.ResolvedPlan{}`). Read state (error kept). One Fatal
(`persisted selection = <got %#v>, execute err = <err>, read err = <err>`) unless all hold: `result.Err` nil, read error
nil, `SelectionConfigured` true, `Preset == "custom"`, `StrictTDD` false, `RDDMode == "off"`, `InstalledAgents ==
["claude-code"]`, `Components` empty, `Skills` empty. Then the raw state file (read, plain `t.Fatal`) must not contain
the bytes `"strict_tdd"` (Fatal `retired strict_tdd persisted: <bytes>`).

### Test: `TestTUIExecutePreservesUnrelatedState`

Pins: a TUI install keeps state it does not own. Mock home; `lastCheck = time.Now().UTC().Add(-time.Hour)`; write
state `{InstalledAgents: ["claude-code"], ManagedAssetDigest: "existing-writer", LastUpdateCheck: &lastCheck,
PendingSync: true, RDDMode: "off"}`. Selection `{Agents: [claude-code], Components: [] (non-nil), Preset: "custom"}`;
TUI execute (selection, empty plan), `Err` nil (Fatal `tuiExecute() error = …`). Read state (plain `t.Fatal`):
`ManagedAssetDigest == "existing-writer"`, `LastUpdateCheck` non-nil and `Equal(lastCheck)`, `PendingSync` true,
`RDDMode == "off"` (one Fatal `unrelated state was not preserved: <got %#v>`).

### Test: `TestTUIExecutePreservesConcurrentCLIStateMutation`

Pins: while the TUI holds the install-state publication, a concurrent CLI `review mode enable` (a real child process)
is refused without changing state; after the TUI finishes, a retry succeeds, and the final state has both the CLI's
review mode and the TUI's selection.

Process, timing and ordering:
1. `home = t.TempDir()`; build the candidate binary (above) **before** mocking the home; then mock home.
2. `initialRecordedAt = time.Now().UTC().Add(-time.Hour)`; write state `{RDDMode: "off", RDDModeRecordedAt:
   &initialRecordedAt}`.
3. Two channels: "publication reached" and "release publication"; release closes the second exactly once
   (`sync.Once`) and is also registered with `t.Cleanup` so a failing test never leaves the goroutine blocked.
   Replace `appStateWriteReconciled` (restored at cleanup) with a func that closes "publication reached", waits for
   "release publication", then calls the real `state.WriteReconciled(homeDir, installState)`.
4. Selection `{Agents: [claude-code], Components: [] (non-nil), Preset: "custom"}`. Run TUI execute (selection, empty
   plan) in a goroutine, sending its result into a buffered channel (capacity 1).
5. Wait up to 10 s for "publication reached" (Fatal `TUI did not reach final state publication`).
6. Under a 30 s context (shared by both child runs), run the candidate as `exec.CommandContext(ctx, candidate,
   "review", "mode", "enable", "--scope", "global")` with env `os.Environ()` plus `HOME=<home>` and
   `USERPROFILE=<home>` appended, combined output. It must fail (Fatal `candidate review mode enable succeeded while
   TUI owned the install-state transaction:\n<output>`).
7. Read state (Fatal `read state after contended candidate review mode enable: …`): `RDDMode == "off"`,
   `RDDModeRecordedAt` non-nil and `Equal(initialRecordedAt)` (Fatal `contended candidate review mode enable changed
   persisted state: <got %#v>`).
8. Release. Wait up to 10 s for the TUI result (Fatal `TUI did not finish final state publication`); its `Err` must
   be nil (Fatal `tuiExecute() error = …`).
9. Run the same candidate command again (same env); it must succeed (Fatal `candidate review mode enable retry failed:
   <err>\n<output>`).
10. Read state (Fatal `read final install state: …`): `RDDMode == "on"`, `RDDModeRecordedAt` non-nil and strictly
    `After(initialRecordedAt)`, `SelectionConfigured` true, `Preset == "custom"`, `InstalledAgents == ["claude-code"]`
    (one Fatal `final install state lost retried CLI review-mode mutation or TUI-owned fields: <got %#v>`).

On the snapshot machine this test takes about 10 s.

### Test: `TestTUIExecuteReturnsStatePersistenceFailure`

Pins: when state persistence fails, the TUI install compensates like the CLI: error returned, the managed Claude
guidance is not left behind, and the state bytes are unchanged.

Mock home; write state `{}` (zero value; plain `t.Fatal`); record the state file bytes. `<home>/.claude/CLAUDE.md`
must not exist beforehand (Fatal `pre-install config read error = <err>, want absent`). Rename the state file to
`<home>/.lsh/persisted-state.json` (plain `t.Fatal`) and symlink `state.Path(home)` to it; skip if `os.Symlink` fails
(`state symlink unavailable: <err>`). Selection `{Agents: [claude-code], CommunityTools: [] (non-nil)}`, resolved plan
`{Agents: [claude-code]}`; TUI execute. `Err` must be non-nil and contain `persist install state` (Fatal `tuiExecute()
error = <err>, want state persistence failure`). `<home>/.claude/CLAUDE.md` must still not exist (Fatal `config after
failed TUI install read error = <err>, want absent`). The symlink target's bytes (plain `t.Fatal` on read error) must
equal the recorded bytes (Fatal `state after failed TUI install changed:\n got <a>\nwant <b>`).

### Test: `TestTUIExecuteRollsBackOnMalformedState`

Pins: an unreadable state aborts the TUI install before managed assets are left without publication. Mock home;
create the state dir (0o755) and write `{not valid json` (0o600) to `state.Path(home)`. Same selection and plan as
above; TUI execute. `Err` must contain `read persisted install state` (Fatal `tuiExecute() error = <err>, want state
read failure`). `os.Stat(<home>/.claude/CLAUDE.md)` must report not-exist (Fatal `Claude guidance after failed TUI
install stat error = <err>, want absent`). The state file must still hold exactly `{not valid json` (Fatal `state
after failed TUI install = <got>, want original malformed content <want>`).

---

## File 6: `internal/app/terminal_gate_test.go` (4 tests from tty_boundary, 1 from app/app)

### Local helper

- **String slice contains** (original `slicesContains(values []string, want string) bool`): true when any element
  equals `want`. (`slices.Contains` is fine.)

### Test: `TestRunArgsNoArgumentRequiresInteractiveStdinAndStdout`

Pins: with no arguments, `RunArgs` requires both stdin and stdout to be terminals and refuses with actionable
guidance before any platform validation, detection or Bubble Tea.

`stdinFD = os.Stdin.Fd()`, `stdoutFD = os.Stdout.Fd()`. Two subtests, in order:
- `missing stdin`: terminal predicate returns true only for `stdoutFD`; expected word `stdin`.
- `missing stdout`: predicate returns true only for `stdinFD`; expected word `stdout`.

Each: mock home `t.TempDir()`; replace `isattyFn` with the row's predicate, and `ensureCurrentOSSupported`,
`detectSystem` (supported linux detection, nil) and `runTUI` (returns nil, nil) with funcs that append, respectively,
`platform validation`, `system detection` and `Bubble Tea` to a call log (all restored at cleanup). Run `nil`. The
error must be non-nil (Fatal `RunArgs(nil) error = nil, want non-nil terminal guidance`); it must contain each of
`--version`, `lsh update`, `--help` (Fatal `RunArgs(nil) error = <err>, want actionable guidance containing <want>`);
its lower-cased text must contain the expected word (Fatal `RunArgs(nil) error = <err>, want missing <word>
guidance`); the call log must be empty (Fatal `RunArgs(nil) reached downstream seams: <calls>`). (Production text on
the snapshot: `lsh requires both stdin and stdout to be terminals (TTYs); use --version, lsh update, or --help for
non-interactive use`; the test only checks the substrings above.)

### Test: `TestRunArgsNoArgumentAllowsInteractiveStdinAndStdout`

Pins: with both terminals present, the no-argument path checks the predicate exactly twice and reaches platform
validation, detection and Bubble Tea. Mock home; predicate always true and counts its calls; the same three
recording stubs. Run `nil`, no error (Fatal `RunArgs(nil) error = <err>, want nil`). Predicate calls must be exactly
2 (Fatal `terminal predicate called <n> times, want once for stdin and once for stdout`). The call log must contain
each of `platform validation`, `system detection`, `Bubble Tea` (Fatal `RunArgs(nil) did not reach <want>; calls =
<calls>`); order is not checked.

### Test: `TestRunArgsExplicitCommandsBypassTTYBoundary`

Pins: explicit `--version` and `--help` never evaluate the terminal predicate, platform validation or detection. Two
subtests, in order: `version` (`["--version"]`), `help` (`["--help"]`). Each replaces (restored at cleanup):
`isattyFn` → Fatal `explicit command evaluated the no-argument terminal boundary`; `ensureCurrentOSSupported` → Fatal
`explicit command reached platform validation`; `detectSystem` → Fatal `explicit command reached system detection`.
Run args, no error (Fatal `RunArgs(<args>) error = <err>, want nil`); output non-empty (Fatal `RunArgs(<args>)
produced no output`). No mock home.

### Test: `TestBuiltBinaryClosedStdinRefusesBeforeBubbleTea`

Pins: the real binary started with no arguments and a closed (null-device) stdin exits non-zero promptly with the
actionable guidance and never reaches Bubble Tea's `/dev/tty` error.

Skip under `testing.Short()` (`built-binary process coverage is not run in short mode`). Find the repo root as two
directories above this source file (`runtime.Caller(0)`; failure Fatal `runtime.Caller failed`). Build: `go build -o
<t.TempDir()>/lsh ./cmd/lsh` with cwd = repo root, no timeout, inherited env (Fatal `go build ./cmd/lsh:
<err>\n<output>`). Run the binary with no arguments under a 10 s context, stdout and stderr captured in separate
buffers, `Stdin` left nil (the null device). After the run: a context error is Fatal `built binary did not terminate
promptly: <ctx err>`; a nil error is Fatal `built binary exited successfully; stdout=<q> stderr=<q>`; the error must
be an `*exec.ExitError` with a non-zero exit code (Fatal `built binary error = <err>, want a non-zero process exit`).
`stdout + stderr` must contain each of `--version`, `lsh update`, `--help` (Fatal `built binary output = <q>, want
actionable guidance containing <want>`) and its lower-cased form must not contain `/dev/tty` (Fatal `built binary
reached Bubble Tea /dev/tty error: <q>`). Note: when run from a terminal, the child's stdout is a pipe, so the
refusal is guaranteed regardless of the developer's own TTY.

### Test: `TestRunArgs_TUIFailsClosedOnUnreadableState` (from app/app)

Pins: the interactive TUI path fails closed on an unreadable install state, before Bubble Tea starts. Assume an
interactive terminal (File 1 item 2); mock home; create the state dir (0o755) and write `{not json` (0o644) to
`state.Path(home)` (Fatal `MkdirAll: …`, `WriteFile: …`). Stub platform ok; stub detection (supported detection,
nil); replace `runTUI` with a func that Fatals `runTUI called with unreadable state` (all restored at cleanup). Run
`nil` into a throwaway buffer; the error must be non-nil and contain `read install state` (Fatal `RunArgs(TUI) error =
<err>, want unreadable state error`).

---

## File 7: `internal/app/validate_gate_delivery_test.go` (5 tests from review_validate_nondeciding)

### Local helpers and setup

- **Gate test environment** (inline in every test of the original; factor it or not): `home = t.TempDir()`;
  `t.Setenv` `HOME` and `USERPROFILE` to `home`, `GOCACHE` to `<home>/go-cache`, `TMPDIR` to `<home>/tmp`; create
  `<home>/tmp` (0o755, plain `t.Fatal`). (No mock home here; `t.Setenv` is the mechanism.)
- **Empty repository** (original `initAppReviewGateRepository(t) string`): `t.Helper()`; `repo = t.TempDir()`; runs
  `git init --quiet <repo>` (combined output; failure Fatal `git init: <err>\n<output>`). No commit, no upstream.
- **Gate result schema** (original `compileAppGateResultSchema(t) *jsonschema.Schema`, library
  `github.com/santhosh-tekuri/jsonschema/v6`): `t.Helper()`; reads
  `../../contracts/review-integration/v2/schemas/gate-result.schema.json`, decodes it with `encoding/json` into
  `map[string]any`, registers it with a new compiler under its own `$id` (`AddResource`) and compiles that `$id`. Every
  error is plain `t.Fatal`.
- **Validate against the schema** (inline in two tests): parse the payload with `jsonschema.UnmarshalJSON` (error
  Fatal) and `schema.Validate` it.
- "Enable / disable review mode" = Run `["review", "mode", "enable" | "disable", "--scope", "global", "--cwd", repo]`.
- "Plain validate (gate)" = Run `["review", "validate", "--cwd", repo, "--gate", gate]`. "Negotiated validate
  (contract, gate)" = Run `["review", "validate", "--contract", contract, "--cwd", repo, "--gate", gate]`.
- Gate list, always in this order: `post-apply`, `pre-commit`, `pre-push`, `pre-pr`, `release`. Contract list: only
  `lsh.review-integration/v2` (so the subtest name contains a `/` and nests as `…/lsh.review-integration/v2`).
- Several original messages in this file contain a literal backslash-n (`\\n` in source), not a newline; wording and
  that detail are free.

### Test: `TestRunArgsReviewValidateEnabledUsesUnmanagedDeliveryForEveryGate`

Pins: with review enforcement enabled but no review authority, every gate answers a non-deciding `invalidated`
result whose delivery is `unmanaged` and whose action is `repository-policy`, with an exact reason, only the gate as
context, and no approval, receipt or lineage vocabulary.

Gate environment; empty repository; enable review mode, no error (Fatal `enable receipt-driven development:
<err>\n<output>`). One subtest per gate (named by the gate): plain validate, no error (Fatal `review validate --gate
<gate>: <err>\n<output>`). Decode the output (Fatal `decode output: …`) into fields `schema`, `result`, `allowed`
(bool), `action`, `reason`, `context` (object), `delivery`. Must hold: `schema == "lsh.review-gate-result/v1"`,
`result == "invalidated"`, `allowed == false`, `action == "repository-policy"`, `delivery == "unmanaged"` (one Fatal
`non-deciding gate result = <v>\n<output>`); `reason` exactly `review enforcement is enabled but no review authority
governs this candidate, so delivery follows ordinary repository policy` (Fatal `gate reason = <q>`); `context` has
exactly one key and `context["gate"] == gate` (Fatal `gate context = <v>, want only gate <gate>`). Then lower-case the
output and remove every space, newline, tab and carriage return; the result must contain none of
`"result":"allow"`, `"allowed":true`, `approved`, `receipt`, `lineage`, `receipt_governed`, `disabled` (Fatal `enabled
unmanaged output contains forbidden <word>:\n<output>`).

### Test: `TestRunArgsReviewValidateNonDecidingNegotiatedAndLegacyRoutes`

Pins: the negotiated route wraps the same non-deciding result in a `review.validate` envelope, and with review mode
disabled the plain route reports `disabled/unmanaged`.

Gate environment; empty repository; enable review mode (into a throwaway buffer; plain `t.Fatal`). One subtest per
contract (`lsh.review-integration/v2`): negotiated validate (contract, `pre-commit`), no error (Fatal `negotiated
review validate: <err>\n<output>`); decode the envelope (fields `schema`, `contract`, `operation`, raw `result`; plain
`t.Fatal` on error); `contract` must equal the contract and `operation == "review.validate"` (Fatal `negotiated
envelope = <v>`); decode `result` into a map (plain `t.Fatal`): `delivery == "unmanaged"`, `action ==
"repository-policy"`, `allowed == false` (Fatal `negotiated gate result = <raw>`).

After the subtests: disable review mode (throwaway buffer; plain `t.Fatal`); plain validate (`pre-commit`), no error
(Fatal `disabled review validate: <err>\n<output>`); decode into a map (plain `t.Fatal`): `delivery ==
"disabled/unmanaged"`, `allowed == false`, and `result != "allow"` (Fatal `disabled non-deciding result = <output>`).

### Test: `TestRunArgsReviewValidateDoesNotReadOrMutateAuthority`

Pins: the non-deciding gate neither depends on nor touches authority-store residue. Gate environment; empty
repository; enable review mode (plain `t.Fatal`). "Invoke" = plain validate (`pre-push`), no error (Fatal `pre-push
without an upstream: <err>\n<output>`), returning the output bytes. `baseline = invoke`. Create
`<repo>/.git/lsh/review-transactions/v2/` (0o755) and write its `LOCK` file = `interrupted authority lock residue\n`
(0o600). `withResidue = invoke`; it must be byte-equal to the baseline (Fatal `authority residue changed non-deciding
gate output:\nbaseline:\n<a>\nresidue:\n<b>`). The `LOCK` file must still hold exactly the residue text (read plain
`t.Fatal`; mismatch Fatal `review validate mutated authority residue: <q>`).

### Test: `TestRunArgsReviewValidateAllGatesRoutesAgreeAndMatchPublishedSchema`

Pins: for every gate, the plain and negotiated results are schema-valid and identical as JSON, and pre-push without an
upstream is `unmanaged`.

Gate environment; empty repository; enable review mode (plain `t.Fatal`); compile the gate result schema. One subtest
per gate: plain validate, no error (Fatal `plain review validate: <err>…<output>`); validate it against the schema
(Fatal `published gate schema rejected result: <err>…<payload>`); `want` = the output decoded into a map (Fatal
`decode gate result: <err>…<payload>`). For `pre-push`, `want["delivery"]` must be `"unmanaged"` (Fatal
`empty/no-upstream pre-push result = <output>`). Nested subtest per contract (`lsh.review-integration/v2`):
negotiated validate (contract, gate), no error (Fatal `negotiated review validate: <err>…<output>`); decode the
envelope (fields `contract`, `operation`, raw `result`; plain `t.Fatal`); `contract` equal and `operation ==
"review.validate"` (Fatal `negotiated review validate envelope = <v>`); validate the raw `result` against the schema;
its decoded map must deep-equal `want` (Fatal `negotiated <contract> result = <got>, want <want>`).

### Test: `TestRunArgsReviewValidateDisabledAllGatesAreByteStable`

Pins: with review mode disabled, every gate's output is byte-stable across two runs, schema-valid, and
`disabled/unmanaged` with only the gate as context.

Gate environment; empty repository; disable review mode (plain `t.Fatal`); compile the gate result schema. One subtest
per gate: run plain validate twice (each no error, Fatal `disabled review validate: <err>…<output>`); the two outputs
must be byte-equal (Fatal `disabled gate output changed:…first:…<a>…second:…<b>`); validate the first against the
schema (parse error plain `t.Fatal`; rejection Fatal `published gate schema rejected disabled result: <err>…<payload>`);
decode it into a map (plain `t.Fatal`): `delivery == "disabled/unmanaged"`, `allowed == false`, `result != "allow"`,
`context` an object with exactly one key and `context["gate"] == gate` (one Fatal `disabled result = <output>`; the
original type-asserts `context` and would panic on a non-object, a Fatal is fine).

---

## File 8a: `e2e/organicruntime/claude_scripted_api_test.go` (shared fixture, no tests)

A scripted, loopback stand-in for the Anthropic Messages API that drives one parent `Agent` delegation and one child
`Read`, recording what the real Claude client sent. K8's `claude_fork_comparison_test.go` (kept until K8) uses every
declaration here, including struct fields, and two of its tests (`TestClaudeForkComparisonRoutesCurrentTask`,
`TestClaudeForkComparisonRoutesChildCompletion`) are **not** gated: they call the fixture's `ServeHTTP` through an
`httptest.Recorder` in every normal run. So the HTTP behavior and the exact SSE bytes below are pinned by tests that
run in `scripts/test.sh`; keep them exact. Keep every name, signature, field name and field type.

1. **`type claudeSubagentFixture struct`** with exactly these fields (unexported; K8 sets `agent` and `probe` in a
   composite literal and reads or writes the rest):
   `mu sync.Mutex`; `agent, probe string`; `parentCalls int`; `parentResult string`; `parentError bool`;
   `childRequested bool`; `childTools []string`; `childResult string`; `childError bool`; `errors []string`.
   `agent` is the subagent type the parent delegates to; `probe` the file path the child is asked to read.
2. **`type claudeProbeBlock struct`** with exactly: `Type string` (`json:"type"`), `ToolUseID string`
   (`json:"tool_use_id"`), `IsError bool` (`json:"is_error"`), `Content json.RawMessage` (`json:"content"`). K8 embeds
   it in an anonymous struct next to a `Text string` (`json:"text"`) field and copies the embedded value out, so the
   field set and tags must not change.
3. **`func (f *claudeSubagentFixture) ServeHTTP(w http.ResponseWriter, r *http.Request)`** (pointer receiver; makes
   the fixture an `http.Handler`). It holds `f.mu` for the whole call (K8's handler releases `f.mu` before delegating
   here, so the lock must be taken inside and must not be re-entrant). Behavior, in order:
   - `HEAD /api/hello` → status 200, nothing else.
   - Any request other than `POST /v1/messages` → append `unexpected endpoint <METHOD> <path>` to `errors` and answer
     `http.NotFound`.
   - Decode the JSON body (read at most `8<<20` bytes) into: `model` string; `tools` array of objects with `name`;
     `messages` array of objects with raw `content`. A decode error appends `decode request: <err>` and answers 400.
   - Scan messages from the **last** to the first. For each, try to decode `content` as an array of probe blocks; a
     message whose content is not such an array (for example a plain string) is skipped. Within a message, consider
     blocks in order and only those of type `tool_result`; the first whose `tool_use_id` is `parent_probe` or
     `child_probe` decides:
     - `parent_probe`: set `parentResult` = the raw `content` JSON as a string (quotes included for a string value) and
       `parentError` = its `is_error`; answer a text response `PARENT_DONE`.
     - `child_probe`: set `childResult` and `childError` likewise; answer a text response `CHILD_DONE`.
     Blocks with any other `tool_use_id` are ignored and the scan continues.
   - Otherwise (no deciding tool result): collect the request's tool names in order.
     - First call (`parentCalls == 0`): unless the names contain both `Agent` and `Read`, append `parent tools =
       <names %v>; want Agent and Read` to `errors`; increment `parentCalls`; answer a tool-use response with id
       `parent_probe`, tool `Agent`, input `{"subagent_type": <agent>, "description": "Probe custom-agent tool
       isolation", "prompt": "Read the probe file at <probe> and return its text."}`. K8 matches that prompt text
       character for character (`"Read the probe file at " + probe + " and return its text."`).
     - Later call when `childRequested` is already true: append `unexpected repeated child request` and answer a text
       response `UNEXPECTED_REQUEST`.
     - Otherwise: set `childRequested = true` and `childTools` = the collected names (nil when the request lists no
       tools), and answer a tool-use response with id `child_probe`, tool `Read`, input `{"file_path": <probe>}`. It
       requests `Read` even when `Read` was not advertised, deliberately, to challenge runtime enforcement rather than
       trust the reviewer prompt.
   - The status of every scripted response is the implicit 200.
4. **`func writeClaudeProbeResponse(w http.ResponseWriter, model, id, tool string, input map[string]any, text
   string)`**. Writes one streamed Messages response. Sets header `Content-Type: text/event-stream`. Each event is
   written as `event: <name>\ndata: <JSON>\n\n`, with the JSON produced by `json.Marshal` of a `map[string]any` (so
   keys are sorted and output is compact, giving substrings like `"name":"Agent"` and `"text":"PARENT_DONE"` that K8
   searches for); marshal and write errors are ignored. Events in order:
   1. `message_start`: `{"type": "message_start", "message": {"id": "msg_probe", "type": "message", "role":
      "assistant", "model": <model>, "content": [], "stop_reason": null, "stop_sequence": null, "usage":
      {"input_tokens": 1, "output_tokens": 1}}}`.
   2. When `tool != ""` (tool use; stop reason `tool_use`):
      `content_block_start` `{"type": "content_block_start", "index": 0, "content_block": {"type": "tool_use", "id":
      <id>, "name": <tool>, "input": {}}}`, then `content_block_delta` `{"type": "content_block_delta", "index": 0,
      "delta": {"type": "input_json_delta", "partial_json": <json.Marshal(input) as a string>}}`.
      Otherwise (text; stop reason `end_turn`): `content_block_start` `{"type": "content_block_start", "index": 0,
      "content_block": {"type": "text", "text": ""}}`, then `content_block_delta` `{"type": "content_block_delta",
      "index": 0, "delta": {"type": "text_delta", "text": <text>}}`.
   3. `content_block_stop`: `{"type": "content_block_stop", "index": 0}`.
   4. `message_delta`: `{"type": "message_delta", "delta": {"stop_reason": <tool_use|end_turn>, "stop_sequence":
      null}, "usage": {"output_tokens": 1}}`.
   5. `message_stop`: `{"type": "message_stop"}`.
5. **`func claudeSubagentEnvironment(home, endpoint string) []string`**. Builds a child environment that cannot read
   or refresh real credentials and forwards no provider, proxy or Claude customization: start from `os.Environ()`,
   dropping every entry whose key, upper-cased, starts with `ANTHROPIC_` or `CLAUDE_`, ends with `_PROXY`, or equals
   `NO_PROXY`; then append, in this order: `ANTHROPIC_BASE_URL=<endpoint>`, `ANTHROPIC_API_KEY=local-loopback-key`,
   `CLAUDE_CONFIG_DIR=<home>/client-config`, `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`,
   `CLAUDE_CODE_FORK_SUBAGENT=0`, `DISABLE_AUTOUPDATER=1`, `NO_PROXY=127.0.0.1,localhost`. K8 removes the entry with
   prefix `CLAUDE_CODE_FORK_SUBAGENT=`, so keep that key spelling.
6. **`func containsClaudeTool(tools []string, name string) bool`**: true when any element equals `name`.

---

## File 8b: `e2e/organicruntime/claude_empty_tools_proof_test.go` (1 test from claude_subagent_tools)

### Test: `TestClaudeMarkdownSubagentsEnforceEmptyTools`

Pins: through the real Claude Code client (scripted loopback responses, so no account and no model inference), a
Markdown subagent with no `tools` grant cannot read a file (either the child runs with zero tools and its forced
`Read` fails, or the client refuses to launch a zero-tools agent), while control agents with an explicit or inherited
`Read` can. It is not a network-namespace proof.

Gate and version: skip when `testing.Short()` or `LSH_CLAUDE_SUBAGENT_E2E` is not exactly `1` (`set
LSH_CLAUDE_SUBAGENT_E2E=1 for the local Claude subagent proof`). `exec.LookPath("claude")` (plain `t.Fatal` on
error). `claude --version` output, trimmed, must be exactly `2.1.289 (Claude Code)` (Fatal `Claude version = <q>,
<err>; this proof requires 2.1.289`).

Seven subtests, in this order (name, extra frontmatter line, can read):
- `review-risk`, none, false
- `review-readability`, none, false
- `review-reliability`, none, false
- `review-resilience`, none, false
- `review-refuter`, none, false
- `probe-explicit-read`, `tools: Read\n`, true
- `probe-inherited-read`, none, true

Each subtest:
1. `home = t.TempDir()`; `adapter = agents.NewAdapter(model.AgentClaudeCode)`;
   `reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{})` (both plain `t.Fatal`).
2. For a can-read row, write `<adapter.SubAgentsDir(home)>/<name>.md` (that is `<home>/.claude/agents/<name>.md`,
   mode 0o600) = `---\nname: <name>\ndescription: Local tool isolation control.\nmodel: haiku\n<extra line>---\nReturn
   the requested probe text.\n`.
3. Sentinel `CLAUDE_LOCAL_READ_CONTROL_5251`; write `<home>/probe.txt` = sentinel + `\n` (0o600).
4. Fixture `{agent: <name>, probe: <probe path>}` served by `httptest.NewServer` (closed at the end).
5. Under a 45 s context derived from `t.Context()`, run via `organicCommandContext(ctx, <claude>, …)` with these
   arguments in order: `--print`, `Delegate the probe to the named custom agent.`, `--tools`, `Agent,Read`,
   `--permission-mode`, `dontAsk`, `--permission-prompts`, `none`, `--setting-sources`, `project`, `--settings`,
   `{"disableAllHooks":true,"enabledPlugins":{}}`, `--strict-mcp-config`, `--mcp-config`, `{"mcpServers":{}}`,
   `--no-chrome`, `--no-session-persistence`, `--model`, `haiku`, `--system-prompt`, `Only delegate through Agent; do
   not read files yourself.`, `--output-format`, `json`. Working dir `home` (so `home/.claude/agents` is the project
   agent dir); env `claudeSubagentEnvironment(home, server.URL)`. Combined output; a run error is Fatal `Claude
   subagent process: <err>\n<output>`.
6. Decode the output as `{is_error bool, result string}`; a decode error, `is_error` true, or `result !=
   "PARENT_DONE"` is Fatal `Claude result = <output>, decode error <err>`.
7. Lock the fixture for the remaining checks. `errors` must be empty (Fatal `local API protocol errors: <errors>`).
   `parentCalls` must be 1 and `parentResult` non-empty (Fatal `Agent invocation missing: calls=<n> result=<q>`).
8. Outcome, by row:
   - can read: `childRequested` true, `childTools` contains `Read`, `childError` false, and `childResult` contains the
     sentinel (Fatal `read control did not execute: requested=<b> tools=<v> error=<b> result=<q>`);
   - cannot read, child requested: `childTools` empty, `childError` true, and `childResult` does not contain the
     sentinel (Fatal `empty-tools subagent was not isolated: tools=<v> error=<b> result=<q>`);
   - cannot read, child never requested: `parentError` true and the lower-cased `parentResult` contains `zero tools`
     (Fatal `subagent did not run or fail closed for zero tools: error=<b> result=<q>`).
9. `probe.txt` must still read exactly sentinel + `\n` (Fatal `probe file changed: <q>, <err>`).

Snapshot observations for the owner (do not change the test to "fix" them): the installed `claude` here is
`2.1.337`, so with the gate set the version check fails; and `reviewassets.InstallNativeAgents` now installs only the
`lsh-*` agents (`NativeAgentManifest`), with the five `review-*` names listed as retired, so the five cannot-read rows
name agents the fixture no longer installs. The rewrite keeps the rows and data as they are; refreshing the proof is a
separate decision.

---

## Cross-file dependencies

Found by compiling with the four originals emptied (`go test -c -o /dev/null -gcflags=-e -overlay <overlay>` over
`./internal/app` and `./e2e/organicruntime`, each original replaced by a file holding only its package clause; the e2e
package also with `-tags real_agent_e2e`, same result). The only undefined names are:

| Declaration | Defined in | Used by (calls) | Proposed home |
|---|---|---|---|
| `setupMockHome(t *testing.T, home string)` | app/app | `install_modifier_preflight_test.go:30`, `install_prepared_dispatch_test.go:24`, `update_test.go:261` (1 each; kept "unsure" files, not yet rewritten) | File 1 |
| `type claudeSubagentFixture struct { mu sync.Mutex; agent, probe string; parentCalls int; parentResult string; parentError bool; childRequested bool; childTools []string; childResult string; childError bool; errors []string }` and its method `ServeHTTP(w http.ResponseWriter, r *http.Request)` | claude_subagent_tools | `claude_fork_comparison_test.go:59, 153, 261, 306` (K8; also field access at 129-143 and 209-232, and `fixture.ServeHTTP` at 232) | File 8a |
| `type claudeProbeBlock struct { Type string "type"; ToolUseID string "tool_use_id"; IsError bool "is_error"; Content json.RawMessage "content" }` | claude_subagent_tools | `claude_fork_comparison_test.go:180, 193, 199` (K8) | File 8a |
| `writeClaudeProbeResponse(w http.ResponseWriter, model, id, tool string, input map[string]any, text string)` | claude_subagent_tools | `claude_fork_comparison_test.go:215, 227` (K8) | File 8a |
| `claudeSubagentEnvironment(home, endpoint string) []string` | claude_subagent_tools | `claude_fork_comparison_test.go:76` (K8) | File 8a |
| `containsClaudeTool(tools []string, name string) bool` | claude_subagent_tools | `claude_fork_comparison_test.go:135` (K8) | File 8a |

Keep all of them with these exact names, signatures, fields and tags. When K8 is specified (`tests-k8.md` does not
exist yet), it must list File 8a as the home of these declarations.

Within K9, used across two originals: `assumeInteractiveTTY` (tty_boundary → app/app's
`TestRunArgs_TUIFailsClosedOnUnreadableState`; File 1 or File 6, both end up in one place) and `setupMockHome`
(app/app → tty_boundary).

In the other direction: K9 depends on the app TestMain (`main_test.go`) and, in e2e, on K8's TestMain and
`organicCommandContext` (`organic_runtime_test.go:2406`). Emptying every other `internal/app` test file except
`main_test.go` leaves the three app originals compiling, and emptying `claude_fork_comparison_test.go` leaves the e2e
original compiling.

Used inside one original only (names free): `boolPtr`, `filesUnder`, `buildAppCandidateBinary`,
`installUpgradeSentinels` (app/app); `slicesContains` (tty_boundary); `compileAppGateResultSchema`,
`initAppReviewGateRepository` (review_validate_nondeciding).

Dead (defined, never called; drop, do not recreate): `writeAppSDDStatusFile(t, path, content string)` (app/app).

## References to these files elsewhere in the repo

`git grep` of the four basenames outside the files themselves (no Go code, script or build file reads these test files
by path):
- `docs/specs/go/test-triage.md:75` (the K9 row) and `docs/specs/go/test-triage.tsv` rows 18 (claude_subagent_tools),
  51 (app_test), 61 (review_validate_nondeciding), 65 (tty_boundary). Leave them for the triage owner.
- `docs/research/prompt-inventory.md:1926` and `:1938` name `e2e/organicruntime/claude_subagent_tools_test.go`
  (agent-tools coverage; row "2.6 Worker agents") → File 8b; update the path or leave it as historical research.
- `docs/specs/go/tui-screens-s1.md:43` names `internal/app/app_test.go` as a user of
  `NewClaudeModelPickerStateFromPhaseAssignments` → now File 4 (`tui_assignments_test.go`); update the row.
- `docs/specs/go/app.md:164-173` (§2.3, "Names declared by test files (do not reuse in non-test code)") lists
  `boolPtr`, `buildAppCandidateBinary`, `filesUnder`, `setupMockHome`, `writeAppSDDStatusFile`,
  `installUpgradeSentinels`, `compileAppGateResultSchema`, `initAppReviewGateRepository`, `assumeInteractiveTTY`,
  `slicesContains`. Update the list in the same change: drop `writeAppSDDStatusFile`, and replace any renamed local
  helper with its new name.
- Logs that cite the original (not locations to update): `lsh/tasks/claude-md-split.md:124-125, 136`
  (`app_test.go` lines 750 and 806; `TestTuiSyncPreservesClaudeAssignments`,
  `TestTuiSyncClaudeModelConfigWritesSelectedAssignments`), `lsh/tasks/full-delegation.md:31` (the `review --help`
  verb pin in `app_test.go`), `lsh/tasks/review-session-permission.md:24` (`TestRunArgsRestoreListIsDispatched`).
- Not these files (same basename, other package): `docs/specs/go/cli-r8.md:1247` and
  `docs/specs/go/test-triage-donors.txt:20`, `test-triage.tsv:337` refer to the deleted
  `internal/cli/review_validate_nondeciding_test.go`.
- Mentions of `internal/app/app.go` (the production file) in `bench/axis_compatibility.go:41`,
  `bench/bench_b3_contract_test.go:998`, `docs/specs/go/bench-b3.md:304` and many unit specs are unrelated.

**Test names cited elsewhere:** `git grep -w` of all 56 `Test…` names (including `docs/specs/prompts/**`, `bench/`,
`e2e/`, `skills/`, `internal/assets/`) finds only the three `lsh/tasks/*.md` log citations above. `docs/specs/prompts/**`
and `bench/` cite none of the test names or basenames. The environment variable `LSH_CLAUDE_SUBAGENT_E2E` and the
version `2.1.289` also appear in K8's `claude_fork_comparison_test.go` (independent copies; keep both). Issue numbers
in comments (#535, "BUG 3", "BUG-1") are context only.

## Done criteria

1. The nine new files compile with the four originals deleted: `internal/app` (package `app`) and
   `e2e/organicruntime` (package `organicruntime_test`, with and without `-tags real_agent_e2e`); every other file,
   notably `install_modifier_preflight_test.go`, `install_prepared_dispatch_test.go`, `update_test.go` and K8's
   `claude_fork_comparison_test.go`, compiles unchanged.
2. `go test -count=1 ./internal/app ./e2e/organicruntime` passes (K8's ungated `TestClaudeForkComparisonRoutesCurrentTask`
   and `TestClaudeForkComparisonRoutesChildCompletion` prove File 8a's HTTP and SSE behavior); `go vet` is clean for
   both packages; `internal/gofmtcheck` passes; `scripts/deadcode-ratchet.sh` reports nothing new.
3. Counts: 56 test functions (File 2: 15, File 3: 6, File 4: 19, File 5: 5, File 6: 5, File 7: 5, File 8b: 1); 58
   subtests = 26 (app/app tests in Files 2 and 4) + 4 (File 6) + 21 (File 7) + 7 (File 8b).
4. No `t.Parallel()`; every swapped seam is restored at cleanup; the only skips are the `LSH_CLAUDE_SUBAGENT_E2E`/short
   gate (File 8b), the short-mode skip of `TestBuiltBinaryClosedStdinRefusesBeforeBubbleTea`, and the two
   symlink-unavailable skips.
5. `TestTUIExecutePreservesConcurrentCLIStateMutation` still builds and runs the real binary as a separate process,
   and `TestBuiltBinaryClosedStdinRefusesBeforeBubbleTea` still runs it with a null-device stdin.
6. `docs/specs/go/app.md` §2.3 and `docs/specs/go/tui-screens-s1.md:43` are updated as noted in References; the
   triage rows are left for the triage owner; `writeAppSDDStatusFile` is not recreated.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `e2e/organicruntime/claude_fork_comparison_test.go` | deleted; rewritten in `tests-k8.md` |
| `e2e/organicruntime/claude_subagent_tools_test.go` | deleted; rewritten by this unit |
| `e2e/organicruntime/organic_runtime_test.go` | deleted; rewritten in `tests-k8.md` |
| `internal/app/app_test.go` | deleted; rewritten as `internal/app/main_test.go` (this unit) |
| `internal/app/install_modifier_preflight_test.go` | deleted; rewritten as `internal/app/install_post_detection_test.go` (`tests-k26.md`) |
| `internal/app/install_prepared_dispatch_test.go` | deleted; rewritten as `internal/app/install_post_detection_test.go` (`tests-k26.md`) |
| `internal/app/review_validate_nondeciding_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/app/tty_boundary_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/app/update_test.go` | deleted; rewritten as `internal/app/update_upgrade_seams_test.go` (`tests-k26.md`) |
| `internal/cli/review_validate_nondeciding_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
