# K1: regression tests, clean-room rewrite spec

Unit K1 of `test-triage.md` ("Keep and rewrite" table) replaces ten inherited regression test files. A writer who
never sees the originals rebuilds every scenario, regression and assertion from this document alone; then the
originals are deleted in the same commit.

**Snapshot.** Branch `feat/own-license-rewrite` at `151e0f744`. Originals (2,130 lines, 46 test functions):

| Original | Lines | Tests | Package (clause) | Proposed new file |
|---|---:|---:|---|---|
| `internal/agents/claude/adapter_test.go` | 212 | 6 | `claude` (internal) | `internal/agents/claude/adapter_regression_test.go` |
| `internal/app/state_lock_test.go` | 62 | 1 | `app` (internal) | `internal/app/app_regression_test.go` (both app files) |
| `internal/app/upgrade_args_test.go` | 141 | 1 (14 rows) | `app` (internal) | same file as above |
| `internal/backup/restore_test.go` | 836 | 16 | `backup` (internal) | `internal/backup/restore_regression_test.go` |
| `internal/cli/child_cwd_test.go` | 100 | 5 (1 is a child-process hook) | `cli` (internal) | `internal/cli/cli_regression_test.go` (all five cli files) |
| `internal/cli/doctor_engram_timeout_test.go` | 78 | 2 | `cli` | same |
| `internal/cli/install_state_lock_test.go` | 133 | 5 | `cli` | same |
| `internal/cli/review_abandon_disabled_test.go` | 274 | 6 | `cli` | same |
| `internal/cli/review_subject_boundary_regression_test.go` | 136 | 3 | `cli` | same |
| `internal/tui/installer_failure_reproduction_test.go` | 158 | 1 | `tui` (internal) | `internal/tui/installer_rollback_regression_test.go` |

All proposed names are free in the tree today. Every new file must stay in the **internal** test package (plain
`package X`, not `X_test`): each one touches unexported identifiers. If the cli file grows past comfort, it may be
split, for example `cli_regression_cwd_test.go`, `cli_regression_state_lock_test.go`,
`cli_regression_review_test.go` (also free); the content below does not change.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf` (stop the test); "Error" means `t.Error`/`t.Errorf` (record and continue). The
  originals mix both; keep the same severity where this spec says "Error", because later assertions in the same
  test still run.
- Every setup step that can fail (`os.WriteFile`, `os.MkdirAll`, `os.Symlink`, git, store loads) is fatal on error
  unless stated otherwise.
- Test function names may change except where this spec says **keep the name**. Declarations that other kept files
  use must keep name and signature (see "Cross-file dependencies").
- "K0 helper" means a helper defined in a K0 file (`internal/cli/testhelpers_test.go`,
  `internal/tui/testhelpers_test.go`); `docs/specs/go/tests-k0.md` specifies them. "Kept-file helper" means a helper
  in another kept test file of the same package; it stays and can be called.
- No test in this unit calls `t.Parallel`; several cannot (they use `t.Setenv`, `t.Chdir` or swap package vars).

## TestMain and sandbox per package

| Package | TestMain | Effect the K1 tests rely on |
|---|---|---|
| `internal/agents/claude` | none | Nothing; every test uses `t.TempDir()` or fixed fake paths and never reads HOME. |
| `internal/app` | `main_test.go` (kept) | `os.MkdirTemp("", "lsh-app-test-home-")` becomes HOME for the process; removed after `m.Run`. No `testenv.Isolate`, no USERPROFILE. The K1 app tests pass explicit homes, so this is only a safety net. |
| `internal/backup` | none | Tests swap the package vars `UserHomeDirFn` and `BackupRootFn` themselves and restore them with `t.Cleanup`. Without an override, `UserHomeDirFn` is `os.UserHomeDir` (the real home): the tests that do not override it either pass explicit `Roots` or expect an error anyway. |
| `internal/cli` | `protocol_probe_test.go` (kept, triage `unsure`) | `testenv.Isolate()` first; a stand-in branch when `LSH_TEST_CLI_STANDIN=1` (not used here); unsets `LSH_CHANNEL`; pins `GOPATH`/`GOCACHE`; HOME and USERPROFILE = `os.MkdirTemp("", "lsh-cli-test-home-*")`; stubs engram download/version/protocol probes and the codegraph installers; sets `claude.LookPathOverride` to "present". The child process of the deleted-cwd tests re-runs this same TestMain (it creates its own temp HOME). Tests that call `reviewModeHome`/`reviewEnabledHome` move HOME again per test with `t.Setenv`. |
| `internal/tui` | none | No HOME access in the K1 test. |

---

## internal/agents/claude: `adapter_regression_test.go`

Pins lsh#5006 (F5): the OAuth-bearing `~/.claude.json` always ends at mode 0600 after a merge, plus the adapter's
detection, sub-agent, install-command and slash-command surface. Entry points: `UserConfigPath(home)`,
`MergeUserConfig(home, overlay)` (returns three values; only the error is checked), `filemerge.MergeJSONObjects`,
the unexported adapter fields `lookPath`, `statPath` and type `statResult{isDir bool; err error}`,
`(*Adapter).Detect`, `NewAdapter()`. Helpers: none.

### 1. MergeUserConfig forces 0600 when content changes (lsh#5006 F5)

- Setup: `home = t.TempDir()`; write `UserConfigPath(home)` with bytes `{"already":"set"}` + `"\n"`, mode 0644.
- Step: `MergeUserConfig(home, []byte(`{"added":"value"}`))`; fatal on error.
- Assert: `os.Stat(UserConfigPath(home)).Mode().Perm() == 0o600` (fatal otherwise). Original name
  `TestMergeUserConfigForcesOAuthFileTo0600OnContentChange`.

### 2. MergeUserConfig forces 0600 on a byte-identical no-op merge

- Setup: `overlay = {"already":"set"}` (no newline); `canonical = filemerge.MergeJSONObjects(nil, overlay)` (fatal on
  error); write `canonical` to `UserConfigPath(home)` with mode 0644.
- Step: `MergeUserConfig(home, overlay)`; fatal on error.
- Assert: file bytes equal `canonical` exactly (content unchanged); mode perm is `0o600`. Original name
  `TestMergeUserConfigForcesOAuthFileTo0600OnIdenticalContent`.

### 3. Detect (table, 3 rows, one subtest each)

Each row builds `&Adapter{lookPath: func(string) → (row.path, row.err), statPath: func(string) → row.stat}` and calls
`Detect(context.Background(), "/tmp/home")`, which returns `(installed, binaryPath, configPath, configFound, err)`.
First assert `(err != nil) == wantErr` (fatal); if `wantErr`, stop the row. Otherwise assert each of the four values
(fatal on mismatch).

| Row name | lookPath returns | statPath returns | installed | binaryPath | configPath | configFound | wantErr |
|---|---|---|---|---|---|---|---|
| `binary and config directory found` | `"/usr/local/bin/claude"`, nil | `{isDir: true}` | true | `/usr/local/bin/claude` | `filepath.Join("/tmp/home", ".claude")` | true | false |
| `binary missing and config missing` | `""`, `errors.New("missing")` | `{err: os.ErrNotExist}` | false | `""` | `filepath.Join("/tmp/home", ".claude")` | false | false |
| `stat error bubbles up` | `"/usr/local/bin/claude"`, nil | `{err: errors.New("permission denied")}` | n/a | n/a | n/a | n/a | true |

### 4. Sub-agent capability

`a = NewAdapter()`. Error (not fatal) on each mismatch: `a.SupportsSubAgents() == true`;
`a.SubAgentsDir("/home/test") == filepath.Join("/home/test", ".claude", "agents")`;
`a.EmbeddedSubAgentsDir() == "claude/agents"`.

### 5. InstallCommand (table, 1 row)

Row `darwin profile uses npm without sudo`: `a.InstallCommand(system.PlatformProfile{OS: "darwin"})` must return no
error (fatal) and, by `reflect.DeepEqual`, exactly
`[["npm", "install", "-g", "--ignore-scripts", "@anthropic-ai/claude-code@latest"]]` (fatal).

### 6. Slash commands

`a = NewAdapter()`: `a.SupportsSlashCommands()` is true (fatal); `a.CommandsDir("/home/u") ==
filepath.Join("/home/u", ".claude", "commands")` (fatal).

---

## internal/app: `app_regression_test.go`

### Local helper: `holdCanonicalInstallStateLock(t, home) *reviewtransaction.AuthorityFileLock`

Defined locally today; no other test file uses it (only `docs/specs/go/app.md` names it), so the name is free.
Behavior: `t.Helper()`; `lockPath = statecoord.LockPath(home)` (fatal `install state lock path: …`);
`reviewtransaction.AcquireAuthorityFileLock(lockPath)` (fatal `acquire install state lock for contention: …`);
return the held lock. The lock is the same non-blocking, non-reentrant file lock production takes, so a later write
site in the same process fails fast while it is held.

### 1. persistAssignments re-reads the latest state under the lock (#1809, site 2)

- `home = t.TempDir()`; `held = holdCanonicalInstallStateLock(t, home)`.
- `selection = model.Selection{ClaudeModelAssignments: {"sdd-strong": model.ClaudeModelSonnet}}` (`"sonnet"`).
- `persistAssignments(home, selection)` must return an error whose text contains `acquire install state lock`
  (fatal if nil or otherwise).
- While still held: `state.Write(home, state.InstallState{RDDMode: "on", Persona: "concurrent"})` (simulates a
  concurrent writer; `state.Write` itself does not take the lock). Then `held.Release()`.
- `persistAssignments(home, selection)` returns nil.
- `state.Read(home)`: `ClaudeModelAssignments["sdd-strong"] == "sonnet"` (fatal `assignments were not persisted`),
  and `RDDMode == "on"` and `Persona == "concurrent"` (fatal: the concurrent writer's state was clobbered).

Original name `TestPersistAssignmentsReReadsLatestStateUnderLock`.

### Local helper: `equalUpgradeArgs(a, b upgradeArgs) bool`

No other user. True when `dryRun` and `noBackup` match and the `toolFilter` slices are element-wise equal, treating
nil and empty as equal. May be replaced by any equivalent comparison.

### 2. parseUpgradeArgs table (#535)

Single-pass, delimiter-aware parser for the arguments after `upgrade`. Entry point
`parseUpgradeArgs(args []string) (upgradeArgs, error)`; struct fields `dryRun`, `noBackup`, `toolFilter []string`;
sentinel `errUnsupportedUpgradeArgument`. One subtest per row.

- Success rows: error must be nil (fatal); result must equal `want` under `equalUpgradeArgs` (fatal).
- Error rows: error must be non-nil (fatal), its text must contain the exact token (fatal), and
  `errors.Is(err, errUnsupportedUpgradeArgument)` must hold (fatal). Stop the row after these.

| # | Row name | args | Result |
|---|---|---|---|
| 1 | empty args parses to zero state | `nil` | `{}` |
| 2 | dry-run long flag sets dry-run only | `--dry-run` | `{dryRun}` |
| 3 | dry-run short alias -n sets dry-run only | `-n` | `{dryRun}` |
| 4 | no-backup flag sets noBackup only | `--no-backup` | `{noBackup}` |
| 5 | all supported flags set together | `--dry-run -n --no-backup` | `{dryRun, noBackup}` |
| 6 | positional filters are preserved in order | `tool-a tool-b` | `{toolFilter: [tool-a, tool-b]}` |
| 7 | supported flags and filters preserved together (spec scenario) | `--dry-run -n --no-backup tool-a tool-b` | `{dryRun, noBackup, toolFilter: [tool-a, tool-b]}` |
| 8 | delimiter preserves trailing dash-prefixed filters | `--dry-run -- --not-a-flag` | `{dryRun, toolFilter: [--not-a-flag]}` |
| 9 | unsupported long option rejected with exact token | `--verbose` | error containing `unsupported upgrade argument: "--verbose"` |
| 10 | unsupported short option rejected with exact token | `-x` | error containing `unsupported upgrade argument: "-x"` |
| 11 | unsupported option rejected before any effect (first unsupported wins) | `--dry-run --bogus tool-a` | error containing `unsupported upgrade argument: "--bogus"` |
| 12 | unsupported option after positional filter still rejected | `tool-a --no-such-flag` | error containing `unsupported upgrade argument: "--no-such-flag"` |
| 13 | help long flag rejected as unsupported with exact token | `--help` | error containing `unsupported upgrade argument: "--help"` |
| 14 | help short flag rejected as unsupported with exact token | `-h` | error containing `unsupported upgrade argument: "-h"` |

(The tokens are the double-quoted argument, as `%q` renders it.)

---

## internal/backup: `restore_regression_test.go`

Pins issue #2451 (restore scope containment via `RestoreService.Roots`), lsh#5006 F5 (restore forces the recorded
mode), PR #2021 review findings (path-kind classification, symlink collisions, ancestor-symlink escape), and the
BKUP-T30/T31/T32 compressed/uncompressed restore cases. Entry points: `RestoreService{Roots []string}.Restore(Manifest)`,
`Manifest{RootDir, Compressed, Entries}`, `ManifestEntry{OriginalPath, SnapshotPath, Existed, Mode, Kind, LinkTarget}`,
`PathKindRegularFile`, `PathKindSymlinkDirectory`, `Snapshotter{now: func() time.Time}.Create(backupDir, paths)`
(unexported `now` field: set it to a function returning `time.Now()`), `isPathUnderRoot(path, root) bool`, and the
package vars `UserHomeDirFn` and `BackupRootFn` (both `func() (string, error)`).

**Override pattern** ("override HOME" below): save the current var(s), register a `t.Cleanup` that restores them,
then set them to return the given directory. These vars are process-global: no parallelism.

**macOS path note.** `t.TempDir()` returns an unresolved `/var/folders/...` path (a symlink to `/private/var/...`).
The tests use those unresolved spellings throughout; test 12 asserts the error contains them as given. Do not resolve
them.

### 1. Restores an existing file and removes a created one (lsh#5006 F5)

- `home = t.TempDir()`; override `UserHomeDirFn` and `BackupRootFn` to `home`.
- `originalPath = home/config/settings.json` = `"new\n"` (0644). `removedPath = home/config/extra.json` =
  `"temporary\n"` (0644). Snapshot `home/backup/files/settings.json` = `"old\n"` (0600).
- Manifest entries (no RootDir, not compressed): `{originalPath, SnapshotPath: snapshot, Existed: true, Mode: 0o600}`
  and `{removedPath, Existed: false, Kind: PathKindRegularFile}` (Kind must be explicit: an empty Kind is a legacy
  unknown kind that is preserved, not deleted).
- `RestoreService{}.Restore` returns nil.
- Assert: `originalPath` reads `"old\n"`; its mode perm is `0o600` (the recorded mode wins over the current 0644);
  `os.Stat(removedPath)` is not-exist.

### 2. Missing snapshot fails

`tmp = t.TempDir()`; override both vars to `tmp`. One entry `{OriginalPath: tmp/out.json, SnapshotPath:
tmp/missing.json (does not exist), Existed: true, Mode: 0o644}`. `RestoreService{}.Restore` must return an error.

### 3. Compressed backup restores (BKUP-T31)

- `home`; override only `UserHomeDirFn`. `src = home/config/settings.json` = `"original content\n"` (0644).
- `manifest = Snapshotter{now}.Create(home/backup, [src])`; fatal on error; `manifest.Compressed` must be true (fatal).
- Overwrite `src` with `"modified content\n"`. `RestoreService{}.Restore(manifest)` nil.
- Assert `src` reads `"original content\n"`.

### 4. Uncompressed (legacy) backup restores (BKUP-T30)

- `home`; override both vars. `home/config/app.json` = `"modified\n"` (0644); snapshot
  `home/backup/files/app.json` = `"original\n"` (0600).
- Manifest `{Compressed: false, Entries: [{app.json, snapshot, Existed: true, Mode: 0o600}]}`; Restore nil.
- Assert `app.json` reads `"original\n"`.

### 5. Compressed backup with two files

- `home`; override `UserHomeDirFn`. `home/config/a.json` = `"content-a\n"`, `home/config/b.json` = `"content-b\n"`
  (0644).
- `Create(home/backup, [a, b])` (Compressed not asserted). Overwrite a with `"dirty-a\n"`, b with `"dirty-b\n"`.
- Restore nil; a reads `"content-a\n"`, b reads `"content-b\n"`.

### 6. Compressed manifest with missing archive fails

- `home`; no override. Create directory `home/backup-no-archive` (0755) without `snapshot.tar.gz`.
- Manifest `{RootDir: that dir, Compressed: true, Entries: [{OriginalPath: home/config/settings.json, SnapshotPath:
  "files/config/settings.json", Existed: true, Mode: 0o644}]}`.
- `RestoreService{}.Restore` must return an error.

### 7. Compressed restore removes created files (BKUP-T32)

- `home`; override `UserHomeDirFn`. `home/config/kept.json` = `"data\n"`; `Create(home/backup, [kept])`.
- Write `home/config/extra.json` = `"should be removed\n"`; append entry `{OriginalPath: extra, Existed: false, Kind:
  PathKindRegularFile}`.
- Restore nil; `os.Stat(extra)` is not-exist.

### 8. Workspace root restores and removes without error (#2451 property 1)

- `home = t.TempDir()`, `workspace = t.TempDir()`; override only `BackupRootFn` to `home`.
- `workspace/.claude/settings.json` = `"modified\n"` (0644); snapshot `home/backup/files/settings.json` =
  `"original\n"` (0600). Created file `workspace/.config/opencode/opencode.json` = `"written by the failed install\n"`.
- Manifest `{RootDir: home/backup, Entries: [{settings, snapshot, Existed: true, Mode: 0o600}, {opencode.json,
  Existed: false, Kind: PathKindRegularFile}]}`.
- `RestoreService{Roots: [home, workspace]}.Restore` nil (fatal message says no error is wanted for a
  workspace-scoped rollback).
- Assert settings reads `"original\n"`; opencode.json is not-exist.

### 9. Home-only root unchanged (#2451 property 2)

`home`; override `BackupRootFn`. `home/config/settings.json` = `"modified\n"`; snapshot `home/backup/files/settings.json`
= `"original\n"` (0600). One entry `{Existed: true, Mode: 0o600}`. `RestoreService{Roots: [home]}` Restore nil;
file reads `"original\n"`.

### 10. Traversal escaping the root is refused (#2451 property 3a)

- `parent = t.TempDir()`; create `parent/workspace` and `parent/secret`.
- `escaping = filepath.Join(workspace, "..", "secret", "payload.json")` (note `filepath.Join` cleans it to
  `parent/secret/payload.json`).
- One entry `{OriginalPath: escaping, Existed: false}` (no Kind). `RestoreService{Roots: [workspace]}` Restore must
  fail with text containing `invalid OriginalPath`. No var override.

### 11. Symlink escaping the root is refused (#2451 property 3b)

- `workspace`, `outside` = two `t.TempDir()`. `outside/secret.json` = `"outside\n"` (0644). Symlink
  `workspace/link -> outside` (absolute target).
- Entry `{OriginalPath: workspace/link/secret.json, Existed: false}`. `Roots: [workspace]` Restore must fail with
  `invalid OriginalPath`.
- `outside/secret.json` still reads `"outside\n"`.

### 12. Refusal names the validated roots (#2451 property 4), 2 subtests

- `implicit home root`: `home = t.TempDir()`; override `UserHomeDirFn` to `home` (inside the subtest, with cleanup).
  Entry `{OriginalPath: <another t.TempDir()>/outside.json, Existed: false}`. `RestoreService{}.Restore` must fail
  and the error text must contain `home`.
- `explicit home and workspace roots`: `home`, `workspace`, outside path as above; no override.
  `RestoreService{Roots: [home, workspace]}` must fail and the text must contain both `home` and `workspace`.

### 13. isPathUnderRoot fails closed on an ancestor symlink (PR #2021 review)

- `root`, `outside` = two `t.TempDir()`. Symlink `root/foo -> outside`.
- `leaf = root/foo/subdir/newfile.json`; precondition (fatal): `os.Lstat(leaf)` is not-exist.
- `isPathUnderRoot(leaf, root)` must be false (Error).
- Sanity: `isPathUnderRoot(root/bar/newfile.json, root)` must be true (Error). `root/bar` does not exist.

### 14. Symlink entry over a regular file is refused (PR #2021)

- `home`; regular file `home/link_dir` = `"regular file, not a symlink"` (no newline, 0644).
- Entry `{OriginalPath: link_dir, Existed: true, Kind: PathKindSymlinkDirectory, LinkTarget: "../somewhere_safe"}`.
- `RestoreService{Roots: [home]}` Restore must fail; text must contain both `symlink-directory` and `refusing`.
- `link_dir` still reads `"regular file, not a symlink"`.

### 15. Symlink entry whose target disagrees is refused, not redirected (PR #2021)

- `home`; directory `home/on_disk_target`; symlink `home/link_dir -> "on_disk_target"` (relative target).
- Entry `{OriginalPath: link_dir, Existed: true, Kind: PathKindSymlinkDirectory, LinkTarget: "../somewhere_else"}`.
- `Roots: [home]` Restore must fail; text must contain both `redirect` and `../somewhere_else`.
- `os.Readlink(link_dir)` is still exactly `on_disk_target`.

### 16. Compressed restore with mixed entry kinds (PR #2021)

- `home`; override `UserHomeDirFn`. Source tree under `src = home/source`: directory `.config/sub`; file
  `.config/app.json` = `"original app.json\n"` (0644); symlink `.config/link_to_sub -> "sub"` (relative).
- `manifest = Snapshotter{now}.Create(home/backup-mixed-entries, [app.json, .config/sub, .config/link_to_sub])`;
  `Compressed` must be true (fatal).
- Create `home/restore_root/created_by_sync` = `"created-by-sync content\n"`; append entry `{OriginalPath: it,
  SnapshotPath: "files/created_by_sync", Existed: false, Mode: 0o644, Kind: PathKindRegularFile}`.
- `RestoreService{}.Restore` nil. Then (stat/read errors fatal, mismatches Error):
  1. `app.json` reads `"original app.json\n"`;
  2. `os.Stat(.config/sub).IsDir()` is true;
  3. `os.Lstat(link_to_sub)` has `ModeSymlink`, and `os.Readlink` returns `sub` (its error is ignored);
  4. `os.Lstat(created_by_sync)` is not-exist.

---

## internal/cli: `cli_regression_test.go`

### A. Deleted working directory (issue #2148), from `child_cwd_test.go`

A Node.js child resolves its cwd at bootstrap and crashes with ENOENT `uv_cwd` when the parent sits in a deleted
directory. Each command-running entry point must give the child an existing directory (production does it through
`system.EnsureCommandDir`). The tests re-execute the test binary as the child.

**Hook test `TestHelperProcessGetwd` (keep the name: the argv below selects it by exact pattern, and
`docs/specs/go/system.md` cites it).** When `LSH_WANT_GETWD_HELPER` is not `"1"`, return immediately (it is then a
no-op passing test). Otherwise call `os.Getwd()`; on error print `getwd failed: <err>` plus newline to stderr and
`os.Exit(1)`; on success print `child working directory is valid` plus newline to stdout and `os.Exit(0)`. The child
runs the package TestMain first (new temp HOME), which does not need a valid cwd.

**Local helper `helperGetwdArgv(t) []string`** (no other user): `t.Helper()`; `exe = os.Executable()` (fatal
`resolve test binary: …`); `t.Setenv("LSH_WANT_GETWD_HELPER", "1")` so the child inherits it; return
`[exe, "-test.run=^TestHelperProcessGetwd$"]`.

**Local helper `chdirIntoDeletedDir(t)`** (no other user): `t.Helper()`; `gone = t.TempDir()/gone`;
`os.Mkdir(gone, 0o755)`; `t.Chdir(gone)` (restores the original cwd at test end); `os.Remove(gone)`. Afterwards the
process cwd no longer exists.

Order in every test: build argv first (resolves the binary while the cwd is valid), then (where stated) resolve
home, then `chdirIntoDeletedDir`, then the call. Each call must return nil (fatal with the entry point name).

| Test | Entry point | Notes |
|---|---|---|
| `TestExecuteCommandSurvivesDeletedWorkingDirectory` | `executeCommand(argv[0], argv[1:]...)` | |
| `TestCodeGraphInitSurvivesDeletedWorkingDirectory` | package var `codeGraphInit(argv[0], argv[1:]...)` (default `runDetachedCommand`) | |
| `TestCodeGraphHomeRunnerSurvivesDeletedWorkingDirectory` | `codeGraphHomeRunner{homeDir: home}.Run(argv[0], argv[1:]...)` | `home = os.UserHomeDir()` before the chdir (the TestMain sandbox home); `t.Skipf("no home directory available: …")` if it fails. Because `homeDir` equals the current HOME, the runner keeps the inherited environment, so the child sees `LSH_WANT_GETWD_HELPER=1`. |
| `TestDefaultGoEnvSurvivesDeletedWorkingDirectory` | `defaultGoEnv("GOBIN")` | No argv. `t.Skip("requires the real go toolchain")` under `testing.Short()`; `t.Skipf("go toolchain not on PATH: …")` when `exec.LookPath("go")` fails. Only the error is checked. |

### B. Engram deadline reported as a deadline (#3068), from `doctor_engram_timeout_test.go`

Helpers: K0 `setStdioProbeForTest(t, err)` (replaces `engramProbeStdioFn` so every stdio probe returns `err`, restored
on cleanup) and K0 `doctorStdioConfig(t) (home, agents)` (fresh temp home with `.claude.json` =
`{"mcpServers":{"engram":{"command":"engram","args":["mcp","--tools=agent"]}}}`, mode 0600; agents
`["claude-code"]`; does not set HOME). Both tests first `t.Setenv(engramHealthEnvVar, "")` (the const is
`ENGRAM_BASE_URL`), so the stdio path is taken. Entry point:
`checkEngramReachable(context.Background(), home, agents) CheckResult`.

1. **Deadline** (`TestEngramDeadlineIsReportedAsADeadline`): probe error is exactly `context.DeadlineExceeded`.
   Assert, all fatal: `Status == CheckStatusFail`; `Detail` does **not** contain `handshake failed`; `Detail`
   contains `did not answer within`; `Remedy != nil`; `Remedy.Description` does **not** contain
   `command and arguments`; `Remedy.Description` contains `timeout`.
2. **Non-deadline failure keeps its remedy** (`TestEngramNonDeadlineFailureKeepsItsRemedy`): probe error is a value
   of a local error type (original names `errStdioProbeTest` of type `errProbeAnsweredWrong struct{}`; no other
   user, names free) whose `Error()` returns `engram mcp exited without answering initialize`. It must not match
   `context.DeadlineExceeded`. Assert, fatal: `Status == CheckStatusFail`; `Detail` contains `handshake failed`;
   `Remedy != nil` and `Remedy.Description` contains `command and arguments`.

### C. Install-state lock (#3926 and lost-update re-reads), from `install_state_lock_test.go`

**Local helper `mustInstallStateLockPath(t, home) string`** (no other test user; `docs/specs/go/cli-c2.md` names
it): `t.Helper()`; return `statecoord.LockPath(home)`, fatal `install state lock path: …` on error.
`statecoord.LockPath` is `state.Path(EvalSymlinks(home)) + ".lock"` and fails when home does not resolve. The lock
(`reviewtransaction.AcquireAuthorityFileLock`) is non-blocking and non-reentrant: a production write in the same
process fails fast while the test holds it.

Constant writer digest in this section: `sha256:current-writer`.

1. **Sync persistence re-reads after contention.** `home = t.TempDir()`; acquire the lock at
   `mustInstallStateLockPath(home)`. `persistSyncManagedAssetState(home, model.Selection{}, digest)` must fail with
   text containing `acquire install state lock`. While held, `state.Write(home, InstallState{Persona:
   "concurrent"})`; release. `persistSyncManagedAssetState(home, Selection{CommunityTools: [model.CommunityToolCodeGraph]},
   digest)` nil. `state.Read(home)` with no error and: `Persona == "concurrent"`, `ManagedAssetDigest == digest`,
   `CommunityToolsConfigured == true`, `CommunityTools == ["codegraph"]` (length 1). One fatal check for all.
2. **Corrupt latest state is refused.** `state.Write(home, InstallState{})`, then overwrite `state.Path(home)` with
   `{not valid json` + `"\n"` (0644). `persistSyncManagedAssetState(home, Selection{}, digest)` must fail with text
   containing ``run `lsh install` `` (that is, the literal `run`, space, backtick, `lsh install`, backtick).
3. **Install persistence merges explicit agents from the latest state.** Acquire the lock; while held,
   `state.Write(home, InstallState{InstalledAgents: ["claude-code"], Persona: "concurrent"})`; release (no contention
   assertion here). `persistInstallState(home, InstallState{InstalledAgents: ["codex"]}, ["codex"],
   InstallFlags{Agents: ["codex"]}, digest)` nil. Read: no error, `InstalledAgents == ["claude-code", "codex"]` in
   that order, `Persona == "concurrent"`, `ManagedAssetDigest == digest`.
4. **Symlinked home accepted (#3926 RED-first).** `real = t.TempDir()`; `link = <another t.TempDir()>/home-link`,
   symlink `link -> real`; `t.Setenv` HOME and USERPROFILE to `link`.
   `RunReviewMode(["enable", "--cwd", <fresh t.TempDir()>, "--scope", "global", "--json"], &buf)` nil (fatal shows the
   output). `state.Read(real)` (the unresolved real temp dir) succeeds with `RDDMode == "on"`
   (`reviewtransaction.RDDModeOn`) and `RDDModeRecordedAt != nil`. Regression: the `O_NOFOLLOW` walk was handed the
   unresolved path and failed with "not a directory".
5. **Lock path is stable across state-directory creation.** `real = t.TempDir()`; `resolvedReal =
   filepath.EvalSymlinks(real)`; `link` as in 4. `before = mustInstallStateLockPath(link)`;
   `os.MkdirAll(filepath.Dir(state.Path(real)), 0o755)`; `after = mustInstallStateLockPath(link)`; fatal unless
   `after == before` and `after == state.Path(resolvedReal) + ".lock"`. Then `statecoord.LockPath(real/missing-home)`
   must return an error (fail closed).

### D. Abandon while the kill switch is disabled (#2528, #3124), from `review_abandon_disabled_test.go`

Helpers from K0 (`internal/cli/testhelpers_test.go`): `reviewModeHome`, `reviewEnabledHome`, `initReviewCLIRepo`
(repo with one commit `base` holding `tracked.txt` = `base\n`, identity `Test <test@example.com>`),
`runReviewCLIGit`, `disableReviewForClone` (runs `RunReviewMode(["disable", "--cwd", repo, "--scope", "clone",
"--json"])` and requires effective mode `off`), `reviewCLIAuthorityRoot` (`<git-common-dir>/lsh/review-transactions`),
`snapshotAuthorityTree`, `decodeStrictReviewJSON`. Kept-file helpers: `atomicStartV2(t, repo, lineage)` and
`atomicCompactStartStore(t, repo, lineage)` (`review_atomic_start_integration_test.go`),
`writeReviewStartCandidate(t, repo, path, contents, mode)` (`review_start_contract_test.go`; writes and stages an
untracked path).

**Local helpers that other kept files use: keep these four names and signatures exactly.**

- `pristineReviewingCLIFixture(t, repo) (revision, snapshotIdentity string)`. `t.Helper()`. Write `repo/stale.go` =
  `package stale\n` (0644); `git add stale.go`; `git commit -qm "stale baseline"`. Overwrite `stale.go` with
  `package stale\n\nvar Value = true\n`. `started = atomicStartV2(t, repo, "abandon-stale-reviewing")`;
  `store = atomicCompactStartStore(t, repo, started.LineageID)`; `record = store.Load()` (fatal). Remove `stale.go`
  from the worktree (the lineage is now stale against the live tree). Return `record.Revision` and
  `record.State.InitialSnapshot.Identity`. Shape: a review started, no lens captured, gone stale (#2528).
- `abandonBindingFromInventory(t, repo, lineage, revision, snapshotIdentity, actor, reason string) string`.
  `t.Helper()`. `report = reviewtransaction.InventoryAuthority(context.Background(), repo)` (fatal). For the first
  entry with `LineageID == lineage` and non-nil `DiscardedWork`, return
  `reviewtransaction.RenderCompactAbandonAuthorization(lineage, revision, snapshotIdentity, actor, reason,
  *entry.DiscardedWork)`. If none, fatal `review status publishes no abandoned-work summary for "<lineage>"`.
- `staleReviewingAbandonBinding(t, repo, revision, snapshotIdentity string) string`: the above with lineage
  `abandon-stale-reviewing`, actor `maintainer@example.com`, reason
  `reviewtransaction.CompactAbandonReasonOperatorDisposition` (`operator_disposition`).
- `staleReviewingAbandonArgs(repo, revision, authorization string) []string` (no `t`): exactly
  `["abandon", "--cwd", repo, "--lineage", "abandon-stale-reviewing", "--expected-revision", revision, "--reason",
  "operator_disposition", "--actor", "maintainer@example.com", "--maintainer-authorization", authorization]`.

**Local helper `breakForeignCompactSnapshotIdentity(t, repo, lineage)`** (no other test user; `cli-r8.md` names it).
`t.Helper()`. `store = reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)`;
`statePath = store.StatePath()`; read its bytes; `loaded = store.Load()` must succeed (fatal `fixture lineage "<l>"
does not load before it is broken`). `retired = "sha256:" + 64 × "c"`. Replace every occurrence of
`loaded.State.InitialSnapshot.Identity` in the file text with `retired`; fatal if nothing changed. Write back (0644).
`store.Load()` must now fail (fatal if it loads) and its text must contain `identity does not match its metadata`.
(Validation runs before the checksum comparison, so this is the typed semantic error a released binary reports for a
record it cannot read, #3124.)

Paths used below: `entryDir = reviewCLIAuthorityRoot(repo)/v2/abandon-stale-reviewing`;
`statePath = entryDir/review-state.json`. Entry point `RunReview(args, w)`; result type `ReviewAbandonResult`.

1. **Abandon succeeds while disabled (#2528).** `reviewEnabledHome`; `repo = initReviewCLIRepo`;
   `(rev, snap) = pristineReviewingCLIFixture`; `disableReviewForClone(repo)`. Then compute the binding (after
   disabling: inventory must work while disabled) and run `RunReview(staleReviewingAbandonArgs(repo, rev, binding),
   &out)`: nil (fatal shows output). Strict-decode `out` into `ReviewAbandonResult`; fatal unless `Operation ==
   "review/abandon"`, `Record.LineageID == "abandon-stale-reviewing"`, `Record.Status ==
   reviewtransaction.CompactReclaimCommitted` (`committed`), `Record.Abandonment != nil` and
   `Record.Abandonment.Schema == reviewtransaction.CompactAbandonAuthorizationSchema`
   (`lsh.review-abandon-authorization/v2`). `os.Stat(entryDir)` is not-exist. `os.Stat(Record.QuarantinePath +
   "/reclaim-record.json")` succeeds (audit record).
2. **Still requires the exact binding.** Same setup up to the fixture; read `statePath` bytes (before disabling); then
   `disableReviewForClone`. Wrong binding = `staleReviewingAbandonBinding(t, repo, snap, rev)` (revision and snapshot
   identity swapped). `RunReview(staleReviewingAbandonArgs(repo, rev, wrong), discard)` must fail with text
   containing `exact maintainer authorization binding`. `statePath` bytes unchanged (and readable).
3. **Keeps eligibility and revision checks.** Same setup; read `statePath`; disable. Correct binding
   `staleReviewingAbandonBinding(t, repo, rev, snap)`, but args use revision `"sha256:" + 64 × "0"`. Error must satisfy
   `errors.Is(err, reviewtransaction.ErrConcurrentUpdate)`. `statePath` bytes unchanged.
4. **START stays refused while disabled.** `reviewModeHome` (review not enabled globally); `repo`; write
   `candidate.go` = `package candidate\n` (0644); `git add candidate.go`; `disableReviewForClone`. `before =
   snapshotAuthorityTree(reviewCLIAuthorityRoot(repo))`. `RunReviewFacadeStart(["--cwd", repo, "--lineage",
   "review-disabled-start"], &out)` must fail with `errors.Is(err, reviewtransaction.ErrRDDDisabled)`. `after`
   snapshot equals `before` (fatal prints both).
5. **Boolean flag help has no value placeholder (#2528 help half).** Table with one row `{verb: "start", boolean:
   "committed-only"}`: `RunReview(["start", "--help"], &out)` nil (fatal). Error (not fatal) if the help contains
   `--committed-only <value>`; Error if it does not contain `--committed-only`; Error if it does not contain
   `--cwd <value>`. Then `RunReview(["start", "--committed-only", "true"], discard)` must fail with text containing
   `not a separate value` (fatal). No HOME setup: runs under the TestMain sandbox.
6. **An unrelated unloadable lineage does not block abandon (#3124).** `reviewEnabledHome`; `repo`;
   `writeReviewStartCandidate(repo, "foreign.go", "package foreign\n", 0o644)`; `foreign = atomicStartV2(t, repo,
   "abandon-foreign-active")`; `git commit -qm "foreign active candidate"`;
   `breakForeignCompactSnapshotIdentity(repo, foreign.LineageID)`. Then `(rev, snap) = pristineReviewingCLIFixture`;
   binding; `RunReview(staleReviewingAbandonArgs(...), &out)` nil. Strict-decode `ReviewAbandonResult`:
   `Record.Status == committed` and `Record.LineageID == "abandon-stale-reviewing"`. Finally
   `CompactAuthoritativeStore(ctx, repo, foreign.LineageID)` (fatal on error) and its `Load()` must still fail
   (fatal `the unrelated lineage became readable…`): nothing was silently repaired.

Original names: `TestReviewAbandonSucceedsWhileKillSwitchDisabled`,
`TestReviewAbandonWhileDisabledStillRequiresTheExactBinding`,
`TestReviewAbandonWhileDisabledKeepsEligibilityAndRevisionChecks`, `TestReviewStartStaysRefusedWhileKillSwitchDisabled`,
`TestReviewStartBooleanFlagHelpDoesNotSuggestSeparateValue`,
`TestReviewAbandonOfAPristineLineageIgnoresAnUnrelatedUnloadableLineage`.

### E. Capture subject boundary, from `review_subject_boundary_regression_test.go`

Named regression (no issue number in the file or the triage). Pins how `capture-result` treats the host-supplied
`--subject-hash` and the reviewer output's own `subject_hash` echo. Helpers: K0 `reviewEnabledHome`,
`writeReviewerOutputWithOptionalEcho(t, result, echo)` (writes `{inspection, findings, evidence}` plus
`subject_hash` only when `echo != ""` to `<t.TempDir()>/result.json`), `writeReviewCLIJSON`,
`decodeCaptureRefusalEnvelope(t, err, out)` (requires a non-nil `*ReviewIntegrationFailureError`, a non-empty stdout
envelope that strictly decodes and matches it; returns the `ReviewIntegrationFailure`), `decodeStrictReviewJSON`.
Kept-file helpers: `newArtifactReview(t, high bool)` and `admittedReviewerResultForTest(t, repo, record, lens,
order)` (`review_artifact_test.go`), `explicitFrozenReviewingStatus(t, repo, lineage)`
(`review_frozen_status_test.go`). All three tests call `newArtifactReview(t, true)` (candidate
`service-token.ts` = `candidate\n`, high risk, so at least two selected lenses), take `lens =
record.State.SelectedLenses[0]` and `result = admittedReviewerResultForTest(..., lens, 0)` (completed inspection over
every frozen path, empty findings, evidence `["inspection: reviewed every frozen candidate path"]`, bound subject
hash).

Base args: `["capture-result", "--cwd", repo, "--lineage", started.LineageID, "--target", started.TargetIdentity,
"--lens", lens, "--order", "0", "--input", input]`. "Status unchanged" means: `before =
explicitFrozenReviewingStatus(repo, lineage)` taken just before `RunReview`, `after` just after, and
`reflect.DeepEqual(before, after)`, reported with Error (not fatal).

1. **Explicit empty or malformed `--subject-hash` refuses without consuming the slot.** `reviewEnabledHome` once in
   the parent; one subtest per row, each with its own fresh review:

   | Row | Extra args |
   |---|---|
   | `separate empty value` | `--subject-hash`, `""` |
   | `inline empty value` | `--subject-hash=` |
   | `malformed value` | `--subject-hash=not-a-hash` |

   Input = `writeReviewerOutputWithOptionalEcho(result, result.SubjectHash)` (correct echo). Status unchanged; `err`
   non-nil (fatal); `failure = decodeCaptureRefusalEnvelope`. Fatal unless all hold: `Code ==
   "capture_binding_mismatch"`, `Phase == "preflight"`, `MutationOutcome == ReviewMutationNotStarted`
   (`not_started`), `NextAction == "review.status"`, `RetrySafe == true`, `LineageID == started.LineageID`, `Cause ==`
   the exact string below, and `err.Error()` starts with it:

   `review capture subject hash does not match the provider-owned authority; refresh the binding with lsh review status --cwd <repo> --contract <same-contract> --next-transition`

   (`<repo>` and `<same-contract>` are literal text.)
2. **Missing inspection status keeps its refusal.** `reviewEnabledHome`; one review. Input at `<t.TempDir()>/result.json`
   via `writeReviewCLIJSON` of the object `{"inspection": {"paths": result.Inspection.Paths}, "findings":
   result.Findings, "evidence": result.Evidence}` (no inspection `status`, no `subject_hash`). Args = base +
   `--subject-hash result.SubjectHash --preflight`. Status unchanged; `failure = decodeCaptureRefusalEnvelope`; fatal
   unless `Code == "invalid_request"`, `Phase == "preflight"`, `MutationOutcome == not_started`, `Cause ==
   "reviewer artifact admission incomplete: reviewer did not report completed candidate inspection"`, and
   `err.Error()` equals that cause + ` [invalid_request]` exactly.
3. **Manual subject echo boundary (no `--subject-hash`).** `reviewEnabledHome` once; subtests:

   | Row | Input file | Expected decision |
   |---|---|---|
   | `foreign echo` | `result` with `SubjectHash` set to the subject hash of `admittedReviewerResultForTest(..., SelectedLenses[1], 1)`, whole struct written with `writeReviewCLIJSON` to `<t.TempDir()>/result.json` | `binding_mismatch` |
   | `present but empty echo` | `result` with `SubjectHash = ""`, whole struct written the same way (the `subject_hash` key is present with `""`: the struct tag has no omitempty) | `incomplete` |
   | `omitted echo` | `writeReviewerOutputWithOptionalEcho(result, "")` (no `subject_hash` key) | `completed` |

   Save `boundHash = result.SubjectHash` before any change. Args = base only.
   - Rejected rows: status unchanged (Error); `failure = decodeCaptureRefusalEnvelope`; with `prefix = "reviewer
     artifact admission " + decision + ":"`, fatal unless `Phase == "preflight"`, `Code == "invalid_request"`,
     `MutationOutcome == not_started`, `Cause` starts with prefix and `err.Error()` starts with prefix.
   - `omitted echo`: `err` nil (fatal); strict-decode stdout into `reviewResultArtifact`; fatal unless `Schema ==
     reviewResultArtifactSchema` (`lsh.review-result-artifact/v2`), `AdmissionDecision == completed`, `LineageID ==
     started.LineageID`, `Lens == lens`, `SelectedOrder == 0`, `SubjectHash == boundHash`. (No status comparison in
     this row.)

---

## internal/tui: `installer_rollback_regression_test.go`

Reproduces #4509: a failed install whose rollback succeeds must return control to the user, without installing tools
or touching user configuration. Entry points: `pipeline.StagePlan{Prepare, Apply}`, `pipeline.NewOrchestrator(
pipeline.DefaultRollbackPolicy(), pipeline.WithFailurePolicy(pipeline.ContinueOnError),
pipeline.WithProgressFunc(f))`, `(*Orchestrator).Execute(plan)`, `Model.Update`, `Model.View`, and the unexported
model members `pipelineRunning`, `progressRun`, `installRunID`, `nextProgressCommand()`, `progressRun.complete(result)`.
Helper: K0 `installingModel(labels, runID)` (`internal/tui/testhelpers_test.go`).

**Local step types** (only `tui-model.md` names them; free to rename): a step with `ID()` returning its id and
`Run()` that appends its id to a shared `order` slice and returns its configured error; and a rollback-capable
variant (same `ID`/`Run`, plus `Rollback()` that appends the id to a shared `rolledBack` slice and returns nil).

**Data.** The 22 labels, in this order:

1. `prepare:check-dependencies`
2. `prepare:backup-snapshot`
3. `apply:rollback-restore`
4. `opencode:background-activation`
5. `agent:claude-code`
6. `agent:hermes`
7. `agent:opencode`
8. `community-tool:codegraph`
9. `opencode-plugin:sdd-engram-plugin`
10. `opencode-plugin:sub-agent-statusline`
11. `component:context7`
12. `component:persona`
13. `component:engram`
14. `component:gga`
15. `component:opencode-gentle-logo`
16. `component:permissions`
17. `component:sdd`
18. `component:skills`
19. `agent-guidance:claude-code`
20. `agent-guidance:hermes`
21. `agent-guidance:opencode`
22. `component:compatibility-skills-refresh`

Expected rollback order (`rollbackIDs`): `component:compatibility-skills-refresh`, `opencode:background-activation`,
`apply:rollback-restore` (reverse of their apply order). The failure is `errors.New("controlled CodeGraph probe
failure")`, returned only by `community-tool:codegraph`.

**Plan.** Labels 1-2 go to `Prepare` as plain steps. Labels 3-22 go to `Apply` in order; `apply:rollback-restore`,
`opencode:background-activation` and `component:compatibility-skills-refresh` are rollback-capable, the rest plain.

**Steps and assertions** (fatal unless marked Error):

1. `runID = 1`; `m = installingModel(labels, 1)`; precondition: `m.pipelineRunning`, `m.progressRun != nil`,
   `m.installRunID == 1`.
2. Set `m.ExecuteFn` to a function that panics with `executor must not restart after completion` (having an
   executor disables the manual development fallback; any restart would panic).
3. Build the orchestrator with the progress func: for each event, `m.Update(StepProgressMsg{RunID: 1, StepID:
   event.StepID, Status: event.Status, Err: event.Err})` and store the returned model back into `m` (type-assert to
   `Model`). Execute the plan synchronously.
4. `errors.Is(result.Err, failure)` and `result.Apply.Success == false`.
5. `order` equals all 22 labels in order (ContinueOnError runs every independent step).
6. `result.Rollback.Success == true` and `rolledBack` equals `rollbackIDs`.
7. Still active: `m.pipelineRunning` and `m.progressRun != nil`.
8. `m.progressRun.complete(result)`; `msg = m.nextProgressCommand()()` must be a `PipelineDoneMsg` with `RunID == 1`.
9. `next, cmd = m.Update(msg)`; `m = next`: `!m.pipelineRunning`, `m.progressRun == nil`, `cmd == nil`,
   `errors.Is(m.Execution.Err, failure)`, the logs joined with `\n` contain `pipeline completed with errors`.
10. `len(m.Progress.Items) == 22 + 3 == 25`.
11. (`t.Logf` of percent and rollback rows: diagnostic only.) Error unless `m.Progress.Percent() == 100` and
    `m.Progress.Done()`.
12. `view = m.View()`: for each rollback id, Error unless the view contains `↶ <id> (rolled back)` and does not
    contain `· <id>`. Error unless it contains `Completed with errors:` and `Press Enter to continue.` and does not
    contain `completed successfully`.
13. `next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})`; `m = next`: fatal unless `cmd == nil`,
    `!m.pipelineRunning`, `m.progressRun == nil`, `m.installRunID == 1`. `order` and `rolledBack` unchanged (fatal).
    Error unless `m.Screen == ScreenComplete`. Error unless `m.View()` contains `Installation completed with errors.`
    and `controlled CodeGraph probe failure`.

---

## Cross-file dependencies

Declarations in these files that another **kept** test file uses (the writer must keep the name and signature):

| Declaration | Defined in | Used by |
|---|---|---|
| `pristineReviewingCLIFixture` | `review_abandon_disabled_test.go` | `internal/cli/review_abandon_test.go:113`, `internal/cli/review_status_lineage_test.go:152` |
| `abandonBindingFromInventory` | same | `internal/cli/review_abandon_test.go:66` |
| `staleReviewingAbandonBinding` | same | `internal/cli/review_abandon_test.go:126`, `internal/cli/review_status_lineage_test.go:153` |
| `staleReviewingAbandonArgs` | same | `internal/cli/review_abandon_test.go:127`, `internal/cli/review_status_lineage_test.go:153` |
| `TestHelperProcessGetwd` | `child_cwd_test.go` | only its own argv pattern (keep it in step); cited by `docs/specs/go/system.md` |

No other declaration from the ten files is used outside its own file. The K1 files in turn depend on kept-file
helpers that later units rewrite (`atomicStartV2`, `atomicCompactStartStore` in K12
`review_atomic_start_integration`; `writeReviewStartCandidate` in K11 `review_start_contract`; `newArtifactReview`,
`admittedReviewerResultForTest` in K15 `review_artifact`; `explicitFrozenReviewingStatus` in K14
`review_frozen_status`): those units must keep these names.

## References to these files elsewhere

Docs and specs that cite the files, their helpers or test names (update the file names when the originals go):

- `docs/specs/go/test-triage.md:67` (K1 row) and `docs/specs/go/test-triage.tsv` rows 44, 64, 67, 85, 96, 107, 122,
  147, 324, 628.
- `docs/specs/go/agents-claude.md:129`, `:464-468` (`adapter_test.go`, its test names, `lookPath`/`statPath`/`statResult`).
- `docs/specs/go/app.md:170-171` (`holdCanonicalInstallStateLock`, `equalUpgradeArgs`).
- `docs/specs/go/statecoord.md:29`, `:138` (`internal/app/state_lock_test.go`, `internal/cli/install_state_lock_test.go`).
- `docs/specs/go/backup.md:182-183` (`Snapshotter.now`, `isPathUnderRoot` used by `restore_test.go`), `:886-896`
  (all 16 test names).
- `docs/specs/go/cli-c1.md:868`, `docs/specs/go/cli-c3.md:620-623`, `:683`, `:687` (`child_cwd_test.go`,
  `doctor_engram_timeout_test.go`, `helperGetwdArgv`, `chdirIntoDeletedDir`, `errStdioProbeTest`,
  `errProbeAnsweredWrong`).
- `docs/specs/go/cli-c2.md:952`, `:1007` (`mustInstallStateLockPath`, `install_state_lock_test.go`);
  `docs/specs/go/large-packages-partition.md:26` (`install_state_lock` in C2).
- `docs/specs/go/cli-r8.md:1107-1139`, `:1248` (the abandon helpers, `review_abandon_disabled_test.go`).
- `docs/specs/go/system.md:178-181`, `:652-654` (`TestHelperProcessGetwd`, `LSH_WANT_GETWD_HELPER`,
  `helperGetwdArgv`, `chdirIntoDeletedDir`).
- `docs/specs/go/tui-model.md:872`, `:877`, `:946-947`, `:977` (`installer_failure_reproduction_test.go`, its step
  types).
- `docs/specs/go/tests-k0.md:424`, `:443`, `:495`, `:545`, `:550`, `:647`, `:700-707` (K0 helper user lists naming
  these files).
- In code: a comment in `internal/app/state_lock_test.go:15` names `internal/cli/install_state_lock_test.go` (goes
  away with the file).
- `lsh/tasks/installer-trim.md:39` names a `child_cwd_test.go` that was the **tui** one, already removed; unrelated
  to `internal/cli/child_cwd_test.go`.

No `go:embed`, golden file, script or test reads any of these files by path.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/agents/claude/adapter_test.go` | deleted; rewritten as `internal/agents/claude/adapter_regression_test.go` (this unit) |
| `internal/app/state_lock_test.go` | deleted; rewritten as `internal/app/app_regression_test.go` (this unit) |
| `internal/app/upgrade_args_test.go` | deleted; rewritten by this unit |
| `internal/backup/restore_test.go` | deleted; rewritten as `internal/backup/restore_regression_test.go` (this unit) |
| `internal/cli/child_cwd_test.go` | deleted; rewritten as `internal/cli/cli_regression_test.go` (this unit) |
| `internal/cli/doctor_engram_timeout_test.go` | deleted; rewritten by this unit |
| `internal/cli/install_state_lock_test.go` | deleted; rewritten by this unit |
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/restore_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_abandon_disabled_test.go` | deleted; rewritten by this unit |
| `internal/cli/review_abandon_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_atomic_start_integration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_frozen_status_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_lineage_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_subject_boundary_regression_test.go` | deleted; rewritten by this unit |
| `internal/tui/installer_failure_reproduction_test.go` | deleted; rewritten as `internal/tui/installer_rollback_regression_test.go` (this unit) |
| `internal/tui/restore_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
