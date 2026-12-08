# K25: reviewtransaction scaffolding and only-check test files

Unit K25 replaces eight inherited files of `internal/reviewtransaction` that `test-triage.md` lists as `unsure`
("Unsure: decide before deleting"): three are package scaffolding that the contract tests compile against
(`canonical_temp_dir`, `transaction`, `rar_path_safety_export_unix`), and five hold the only check of a path that the
T3, T4, T13 and R5 specs leave unpinned (`snapshot_empty_tree_guard`, `risk_process_boundary`, `store_reset`, and the two
`review_mode_*_cli_unix` files). No test here is COVERED: every test function and every helper below is rewritten
clean-room from this document, and the eight originals are deleted in the same commit.

**Snapshot.** Branch `feat/own-license-rewrite` at `f2fe1755c`, Go 1.27 on darwin/arm64. All 46 test functions in scope
pass today (84 `=== RUN` lines with subtests, about 8 s):

```
go test -count=1 -run '^(<the 46 names below>)$' ./internal/reviewtransaction
```

**Build constraints.** None of the eight files carries a `//go:build` line, and `_unix` is not a GOOS or GOARCH value,
so the `_unix` suffix constrains nothing: all eight compile on every platform. Keep it that way. In particular, the
export file must not gain a `unix` tag unless `rt_t14_contract_test.go` gains the same one, because rt_t14 calls the
exports with no constraint of its own. The repository is macOS-only, so no tag is needed. Several tests depend on POSIX
permission bits (`chmod`, `0o555`, `0o700`, `0o777`) and on `sh`; one skips under root (see S10).

**Packages.** Two files are the external test package `reviewtransaction_test` (the two `review_mode_*_cli_unix` files).
They import `internal/cli` and `internal/reviewtransaction`. The other six are the internal package `reviewtransaction`.
The external package reaches unexported seams only through the two test-only exports (see "Shared declarations").

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Subtests | Proposed new file |
|---|---:|---:|---:|---|
| `canonical_temp_dir` | 25 | 0 | 0 | `fixture_identity_helpers_test.go` |
| `transaction` | 13 | 0 | 0 | `fixture_identity_helpers_test.go` (same file) |
| `rar_path_safety_export_unix` | 40 | 0 | 0 | `rar_private_seam_export_test.go` |
| `review_mode_disable_guidance_cli_unix` | 130 | 2 | 0 | `review_mode_private_directory_cli_test.go` |
| `review_mode_private_mode_capability_cli_unix` | 135 | 4 | 0 | `review_mode_private_directory_cli_test.go` (same file) |
| `risk_process_boundary` | 375 | 9 | 28 | `risk_spawn_signal_test.go` |
| `snapshot_empty_tree_guard` | 190 | 5 | 6 | `snapshot_blank_tree_refusal_test.go` |
| `store_reset` | 1,077 | 26 | 4 | `store_reset_fixtures_test.go` (helpers) and `store_reset_behavior_test.go` (tests) |
| **total** | **1,985** | **46** | **38** | 7 new files |

None of the seven proposed names exists in the package or is named by any file in the repository (`ls`, `git grep`
checked). The files that merge two originals stay in one package each (`fixture_identity_helpers_test.go` is internal;
`review_mode_private_directory_cli_test.go` is external, `package reviewtransaction_test`).

Test function names: reusing the original names is the safe choice, because one is cited by a document (see
"References"). Do not introduce names that collide with existing tests in the package; `go vet` reports a collision.
The test in B5 re-executes the test binary with `-test.run=^<its own name>$`, so that pattern must match whatever name
the rewritten test carries.

## Shared declarations

**Overlay compile.** The package was compiled with the eight originals replaced by a bare package clause (the two
external files by `package reviewtransaction_test`):

```
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/reviewtransaction
```

It reports 156 `undefined` errors, all listed below. Emptying only the two external files compiles cleanly; emptying
only `review_mode_disable_guidance_cli_unix_test.go` breaks the other external file (5 sites).

| Declaration | Original file | Users outside the eight (call sites per file) |
|---|---|---|
| `func canonicalTempDir(t *testing.T) string` | `canonical_temp_dir` | `rt_t12_contract` 20, `rt_t13_contract` 13, `rt_t3_contract` 7, `rt_t6_contract` 3, `rt_t2_contract` 1, `testmain` 1 (`initSnapshotRepo`, which nearly every test here uses): 45 sites in 6 files |
| `func hash(char string) string` | `transaction` | `rt_t12_contract` 14, `compact_testfixtures` 7, `role_authority` 6, `store_compact_record` 6, `correction_targeted_request` 5, `compat_correction_budget` 4, `correction_escalation_accounting` 4, `recovery_scope` 4, `store_shared_fixtures` 4, `store_target_status` 3, `compat_repository_context` 2, `rt_t8_contract` 2, `recovery_edge_inspection` 1: 62 sites in 13 files |
| `func tree(char string) string` | `transaction` | `rt_t8_contract` 12 |
| `func SetRARPrivateDirectoryPrimitivesForTest(mkdir func(string, fs.FileMode) error, chmod func(string, fs.FileMode) error) func()` | `rar_path_safety_export_unix` | `rt_t14_contract` 2; external file 2 (disable) + 3 (capability) |
| `func SetRARPrivateModeProbeForTest(ineffective func(string) bool) func()` | `rar_path_safety_export_unix` | `rt_t14_contract` 1; external capability file 2 |
| `func writeStoreResetFile(t *testing.T, path, contents string)` | `store_reset` | `rt_t13_contract` 19 |
| `func storeResetLshRoot(t *testing.T, repo string) string` | `store_reset` | `rt_t13_contract` 2 |
| `func seedStoreResetLineage(t *testing.T, repo, lineage string, state State)` | `store_reset` | `rt_t13_contract` 1 |
| `func seedStoreResetLineageAt(t *testing.T, root, lineage string, state State)` | `store_reset` | `rt_t13_contract` 3 |
| `func stubStoreResetRename(t *testing.T, rename func(oldpath, newpath string) error)` | `store_reset` | `rt_t13_contract` 1 |
| `func stubStoreResetAcquireLease(t *testing.T, acquire func(ctx context.Context, repo string) (*MaintenanceLock, error))` | `store_reset` | `rt_t13_contract` 3 |
| `func stubStoreResetRemoveTree(t *testing.T, remove func(path string) error)` | `store_reset` | `rt_t13_contract` 4 |
| `func storeResetEntryByName(t *testing.T, entries []StoreResetEntry, name string) StoreResetEntry` | `store_reset` | `rt_t13_contract` 1 |

Every one of these must be redefined with the exact name and signature (rt_t13, rt_t14 and the specs cite them; see
"References"). Behavior and exact values:

- **`canonicalTempDir`**: marks itself a helper, creates `t.TempDir()`, resolves it with `filepath.EvalSymlinks` and
  returns the resolved path; a resolution error is fatal. Reason (state it in a comment): on Darwin the temp directory
  sits under `/var/folders` and `/var` is a symlink to `/private/var`, and the store lock's no-follow walk refuses any
  path with a symlinked ancestor, so every fixture that takes a store lock must start from the resolved spelling, as
  production callers do.
- **`hash(char)`**: returns `sha256:` followed by `char` repeated 64 times. `hash("a")` = `sha256:` + 64 `a`. For a
  multi-character argument the result is the argument repeated 64 times (not a valid digest; some callers rely on that).
- **`tree(char)`**: returns `char` repeated 40 times (no prefix). `tree("a")` = 40 `a`.
- **`SetRARPrivateDirectoryPrimitivesForTest(mkdir, chmod)`**: lives in the internal package (non-`_test` symbol names
  but a `_test.go` file, so it exists only in test binaries). It saves the current values of the package variables
  `rarPrivateDirectoryMkdir` and `rarPrivateDirectoryChmod` (defaults `os.Mkdir` and
  `repairPrivateRARDirectoryNoFollow`), replaces each one whose argument is non-nil, and returns a function that
  restores both saved values. A nil argument keeps that primitive.
- **`SetRARPrivateModeProbeForTest(ineffective)`**: same contract for the package variable
  `rarPOSIXPrivateModeIneffective` (default `posixPrivateModeIneffective`): saves it, replaces it when the argument is
  non-nil, returns the restore function. Document both as test-only: the production build must offer no way to change
  how the owner-only RAR directory is created.
- **`writeStoreResetFile(t, path, contents)`**: creates every parent of `path` with mode `0o755`, then writes `contents`
  as the file's exact bytes with mode `0o644`; either error is fatal. Fixtures are written directly to disk on purpose:
  the reset has to work against a store the normal writers can no longer open. rt_t13 relies on the exact byte counts
  (for example `"12345"`, `"ab"`, an empty file) and on the `0o755` directory mode (its make-writable check expects
  `0o755` after `storeResetMakeWritable`).
- **`storeResetLshRoot(t, repo)`**: calls `reviewAuthorityRoot(context.Background(), repo)` (which returns the
  authority directory `<git-common-dir>/lsh/review-transactions`, creating nothing) and returns its parent,
  `<git-common-dir>/lsh`; an error is fatal. It must not create the directory (S2 checks that it does not exist).
- **`seedStoreResetLineage(t, repo, lineage, state)`**: resolves the root with `storeResetLshRoot` and delegates to
  `seedStoreResetLineageAt`.
- **`seedStoreResetLineageAt(t, root, lineage, state)`**: writes, through `writeStoreResetFile`, the file
  `<root>/review-transactions/v2/<lineage>/review-state.json` with exactly these bytes (one line, then `\n`):

  ```
  {"schema":"lsh.review-state-record/v2","revision":"sha256:00","state":{"schema":"lsh.review-state/v2","lineage_id":"<lineage>","state":"<state>"}}
  ```

  It takes an already resolved root so that a caller inside a timed window does not pay for the Git call that resolves
  it.
- **`stubStoreResetRename`, `stubStoreResetAcquireLease`, `stubStoreResetRemoveTree`**: each saves the current value of
  the package seam (`storeResetRename`, default `os.Rename`; `storeResetAcquireLease`, default
  `AcquireReviewMaintenanceExclusive`; `storeResetRemoveTree`, default `os.RemoveAll`), installs the given function and
  restores the saved value in `t.Cleanup`.
- **`storeResetEntryByName(t, entries, name)`**: returns the first entry whose `Name` equals `name`; when none does it
  fails with `no entry named %q in %#v` (name, entries).

**Helpers used only inside the eight** (recreate them in the new files; no other file uses them):

| Name and signature | Original | Users |
|---|---|---|
| `seedStoreResetKillSwitch(t, repo string) (current, legacy string)` | `store_reset` | 2 tests (S1, S7) |
| `seedStoreResetCandidateView(t, repo, name string) (view, admin string)` | `store_reset` | 6 tests |
| `ignoreRequestedDirectoryMode(name string, _ fs.FileMode) error` | disable file | 2 tests (C1, C2) |
| `repairCommandFrom(t, message string) string` | disable file | C2, C5 |
| `initReviewModeGuidanceRepo(t) string` | disable file | all 6 CLI tests |
| `precreateWorldAccessibleSwitchRoot(t, repo string)` | capability file | C3 to C6 |
| `capabilityRefusalChecks(t, err error) string` | capability file | C3, C4 |
| `buildIssue1438Wrapper(lines int) string` | `risk_process_boundary` | R2, R9 |
| `paddedPolicyModule(header []string, lines int) string` | `risk_process_boundary` | `buildIssue1438Wrapper`, R2 |
| `assertProcessBoundaryHigh(t, repo, path string)` | `risk_process_boundary` | R4, R5, R6 |
| `assertProcessBoundaryMedium(t, repo string)` | `risk_process_boundary` | R4, R5 |

Their behavior is given with the tests that use them. Names are free to change, but keeping them avoids touching
`reviewtransaction-t4.md:1042-1044` and `reviewtransaction-t13.md:846-850`, which list them.

**Helpers the tests reuse (kept elsewhere; do not recreate).**

| Name | Defined in | Notes |
|---|---|---|
| `initSnapshotRepo(t) string` | `testmain_test.go` | copies a cached template repo into `canonicalTempDir(t)`: `git init`, `maintenance.auto false`, user `Snapshot Test` / `snapshot@example.com`, `core.autocrlf false`, one commit `base` with `tracked.txt` = `base\n` and `deleted.txt` = `delete me\n` |
| `writeSnapshotFile(t, repo, name, content string)` | `testmain_test.go` | parents `0o755`, file `0o644` |
| `gitSnapshot(t, repo string, args ...string) string` | `testmain_test.go` | runs `git -C <repo> <args>`, fatal on failure, returns combined output |

**Dead helpers.** None. Every declaration in the eight files has at least one caller. After the rewrite no helper
becomes dead either, as long as the two `store_reset`-only fixtures above move with the tests that use them.

**Production names the tests touch** (all in non-test files; listed so the writer knows what must stay reachable):
`gitCommandContext` (`snapshot.go`, `exec.CommandContext`), `processBoundaryScanByteLimit` (`risk.go`, `int64`, default
`8 << 20`), `RiskReasonProcessBoundary` = `process_boundary`, `RiskReasonProcessScanLimit` = `process_scan_limit`,
`SignalShellProcess` = `shell_process`, `RiskHigh`/`RiskMedium`/`RiskLow`, `SnapshotBuilder.resolveTree`,
`storeResetStagingPrefix` = `.store-reset-`, `StoreResetReportSchema` = `lsh.review-store-reset/v1`,
`StoreResetPreview` = `preview`, `StoreResetApplied` = `reset`, `storeResetLockTimeout` (= `maintenanceLockTimeout` +
`storeResetIdentitySlack`), `maintenanceLockTimeout` (2 s), `storeResetIdentitySlack` (8 s), `storeResetUsage(path)
(files int, bytes int64)`, `storeResetFreedBytes(staged, residual int64) int64`, `acquireMaintenanceLock(ctx, path,
mode)`, `maintenanceShared`, `maintenanceExclusive`, `AcquireReviewMaintenanceExclusive(ctx, repo)`,
`maintenanceLockPathForStoreLock(path) (string, error)`, `MaintenanceLock.Release()`, `PrivateModeIneffectiveError`,
`cli.RunReviewMode(args []string, out io.Writer) error`.

---

## File 1: `fixture_identity_helpers_test.go` (package `reviewtransaction`)

Holds `canonicalTempDir`, `hash` and `tree` exactly as specified under "Shared declarations". No tests. Replaces
`canonical_temp_dir_test.go` and `transaction_test.go`. Its comment should keep the cross-reference to the lock tests
that show the refusal of a raw temp path: `TestAcquireLocalStoreLockRefusesARawAliasedDirectory` and
`TestSecureOpenLockParentRefusesASymlinkedAncestor` (the original comment names them; neither exists in the package
today, so naming them is optional; if kept, name the current rt_t13 lock tests instead).

## File 2: `rar_private_seam_export_test.go` (package `reviewtransaction`)

Holds `SetRARPrivateDirectoryPrimitivesForTest` and `SetRARPrivateModeProbeForTest` exactly as specified above. No
tests. The only import is `io/fs`.

## File 3: `review_mode_private_directory_cli_test.go` (package `reviewtransaction_test`)

Theme: the `lsh review mode` CLI over a clone-local switch directory that cannot be made owner-only, read exactly as an
operator reads it. A file comment should say why it lives here rather than in `internal/cli`: the primitives that
reproduce a mount ignoring the requested mode are unexported, and only a test binary of this package can swap them
(through File 2) without giving the production build a way to change how a security boundary is created.

Every test calls `cli.RunReviewMode` with a fresh `bytes.Buffer` and restores every seam it swaps with `defer` of the
returned restore function.

### Helpers

- **`initReviewModeGuidanceRepo(t) string`**: sets `HOME` and `USERPROFILE` (with `t.Setenv`) to one fresh
  `t.TempDir()`; creates the repo as `filepath.EvalSymlinks(t.TempDir())` (error fatal); runs in it `git -C <repo> init
  -q`, `config user.email test@example.com`, `config user.name Test`; writes `tracked.txt` = `base\n` (mode `0o644`);
  runs `add tracked.txt` and `commit -qm base`. A failing Git command is fatal with `git %v: %v: %s` (args, error,
  combined output). Returns the repo path.
- **`ignoreRequestedDirectoryMode(name, mode)`**: stands in for a mount (WSL DrvFS, exFAT, SMB without POSIX
  extensions) whose `mkdir(2)` accepts a mode and ignores it: always calls `os.Mkdir(name, 0o755)` and returns its
  error.
- **`repairCommandFrom(t, message) string`**: returns the text between the first backtick in `message` and the next
  one. No backtick: fatal `refusal %q prints no repair command`. No closing backtick: fatal `refusal %q prints an
  unterminated repair command`.
- **`precreateWorldAccessibleSwitchRoot(t, repo)`**: reproduces the field trigger (the switch root already exists and
  the mount reports `0777` everywhere): `os.MkdirAll(<repo>/.git/lsh/review-mode/rar-authority, 0o755)`, then
  `os.Chmod` of that directory to `0o777`; errors fatal.
- **`capabilityRefusalChecks(t, err) string`**: `err` must be non-nil (fatal `command must refuse on a mount that
  cannot represent private modes`). Its text must contain neither `chmod 700` nor `chmod 600` (fatal `refusal suggests
  a chmod the mount cannot ever honor: %s`), and must contain both `cannot be made private` and `metadata` (fatal
  `refusal %q does not name the capability or a real continuation (%q)` with the missing word). Returns the text.

### C1. A disable that the mkdir mode does not stick to still succeeds (from `TestReviewModeDisableCloneSucceedsWhenTheMkdirModeDoesNotStick`)

Setup: `initReviewModeGuidanceRepo`; swap only the mkdir primitive to `ignoreRequestedDirectoryMode` (chmod argument
nil, so the real descriptor chmod repairs each directory).

Run `disable --cwd <repo> --scope clone --json`: no error (`review mode disable --scope clone = %v\n%s`), and the output
contains `"clone_local": "off"` (`review mode disable did not persist the clone-local override:\n%s`). Then run
`status --cwd <repo> --json`: no error (`review mode status = %v\n%s`), output contains `"effective": "off"` (`review
mode did not stay off after disable:\n%s`).

### C2. The printed repair is runnable and the operator loop terminates (from `TestReviewModeDisableCloneRefusalPrintsARunnableRepair`)

Regression for #3285, where the printed repair named a directory the failing command had just deleted, so running it
failed with `chmod: cannot access '...': No such file or directory`.

Setup: `initReviewModeGuidanceRepo`; swap mkdir to `ignoreRequestedDirectoryMode` and chmod to a function that does
nothing and returns nil (so the product cannot repair anything itself).

Loop with a bound of 12 attempts, counting from 1. Each attempt runs `disable --cwd <repo> --scope clone --json` with a
fresh buffer:

- On success the output must contain `"clone_local": "off"` (`review mode disable reported success without persisting
  the override:\n%s`), and the test ends.
- On failure at attempt 12: fatal `the printed repair never let review mode disable through after %d attempts; last
  refusal: %v`.
- On any other failure: extract the repair with `repairCommandFrom`; it must start with `chmod 700 ` (`refusal printed
  %q, want a chmod 700 repair: %v`); run it as `sh -c <repair>`; it must exit zero (`printed repair %q is not runnable:
  %v\n%s\nrefusal: %v` with combined output and the refusal).

Observed today (not asserted): five refusals, one per directory level, then success on attempt 6. The refusal reads
``the clone-local review mode path "<dir>" is unsafe; run `chmod 700 '<dir>'`, then rerun the original command``, with
`<dir>` walking `.git/lsh`, `…/review-mode`, `…/rar-authority`, `…/v1`, `…/v1/rdd-mode`.

### C3. STATUS on a mount without private modes prints the capability refusal (from `TestReviewModeStatusOnIneffectivePrivateModeMountPrintsCapabilityRefusal`)

Setup: `initReviewModeGuidanceRepo`, `precreateWorldAccessibleSwitchRoot`; swap chmod to a no-op returning nil (mkdir
nil, kept); swap the private-mode probe to one that always returns true.

Run `status --cwd <repo>` (no `--json`); pass the returned error to `capabilityRefusalChecks`.

### C4. DISABLE on such a mount fails with the typed continuation, the same way every time (from `TestReviewModeDisableCloneOnIneffectivePrivateModeMountNamesTypedContinuation`)

Same setup as C3. Run `disable --cwd <repo> --scope clone` (no `--json`); the error must pass `capabilityRefusalChecks`.
Run the same command again with a fresh buffer: the second error must be non-nil and its text must equal the first
one's exactly (`repeated refusal is not stable: first %v, then %v`). Purpose: a retry must not change state or the
answer.

### C5. A capable filesystem keeps the repairable refusal (from `TestReviewModeDisableCloneStillRefusesRepairablyOnCapableFilesystem`)

Setup: `initReviewModeGuidanceRepo`, `precreateWorldAccessibleSwitchRoot`; swap chmod to a no-op returning nil; do
**not** swap the probe (the real probe sees the real filesystem, which persists modes).

Run `disable --cwd <repo> --scope clone`. It must fail (`review mode disable --scope clone must refuse while the switch
root is world-accessible:\n%s`). The error must **not** unwrap with `errors.As` to
`*reviewtransaction.PrivateModeIneffectiveError` (`capable filesystem produced a capability refusal: %v`). The repair
extracted with `repairCommandFrom` must start with `chmod 700 ` (`refusal printed %q, want the runnable chmod 700 repair:
%v`). This is the refusal C2's loop relies on; the capability refusal must never replace it.

### C6. STATUS on a capable filesystem repairs the leaf and resolves (from `TestReviewModeStatusStillRepairsOnCapableFilesystem`)

Setup: `initReviewModeGuidanceRepo`, `precreateWorldAccessibleSwitchRoot`; no seam swapped.

Run `status --cwd <repo>`: no error (`review mode status = %v\n%s`); output contains `clone-local: unset` (`status did
not resolve the repaired clone-local source:\n%s`). Then `os.Lstat` of `<repo>/.git/lsh/review-mode/rar-authority` must
succeed and report permission bits exactly `0o700` (`switch root leaf = %v (%v), want it repaired to 0700 by the read
walk`). The read walk repairs a repairable wrong-mode leaf (#3416).

---

## File 4: `risk_spawn_signal_test.go` (package `reviewtransaction`)

Theme: the process-boundary risk signal. A changed file that adds a process-spawn construct makes `AssessSnapshotRisk`
high with reason `process_boundary`; the scan is bounded, batched, content-based, independent of the user's diff
configuration, and fails closed.

Common procedure ("build and assess"): `SnapshotBuilder{Repo: repo}.Build(context.Background(), Target{Kind:
TargetCurrentChanges, IntendedUntracked: <list>})`, then `SnapshotBuilder{Repo: repo}.AssessSnapshotRisk(
context.Background(), snapshot)`. Errors are fatal (`t.Fatal(err)`) unless stated. "The process-boundary reason for P"
means `RiskReason{Code: RiskReasonCode("process_boundary"), Signal: SignalShellProcess, Path: P}`.

### Helpers

- **`paddedPolicyModule(header, lines) string`**: copies `header`, then appends lines `# policy line NNN` (three-digit,
  zero-padded, numbered from the line's 1-based position, so the first padding line after a 9-line header is `# policy
  line 010`) until there are `lines` lines; keeps exactly the first `lines` lines, joins them with `\n` and adds a
  final `\n`. The padding never contains a spawn construct.
- **`buildIssue1438Wrapper(lines) string`**: `paddedPolicyModule` over this 9-line header (the issue #1438 reproduction:
  an executable Python module wrapping `subprocess.run` with one network-capable read-only Git command):

  ```
  """Executable module wrapping subprocess.run with argv/cwd/timeout/env policy."""
  import subprocess

  def run_command(argv, cwd, timeout, env):
      completed = subprocess.run(argv, cwd=cwd, timeout=timeout, env=env, capture_output=True, check=True)
      return completed.stdout, completed.stderr

  def ls_remote(url):
      return run_command(["git", "ls-remote", url], cwd=None, timeout=30, env={})
  ```

  (Lines 3 and 7 are empty; the indented lines use four spaces.)
- **`assertProcessBoundaryHigh(t, repo, path)`**: build and assess with `IntendedUntracked: []string{}` (tracked
  changes only); the level must be `RiskHigh` and the reasons must equal exactly one element, the process-boundary
  reason for `path` (`AssessSnapshotRisk() = %#v, want high with %#v`).
- **`assertProcessBoundaryMedium(t, repo)`**: build and assess the same way; the level must be `RiskMedium`
  (`assessment = %#v, want medium`) and no reason may have code `RiskReasonProcessBoundary` (`unexpected process
  boundary: %#v`).

### R1. Inspection is batched and bounded, and an exhausted cap fails closed (from `TestProcessBoundaryInspectionIsBatchedAndBounded`)

Setup: `initSnapshotRepo`; write `tools/a.py` and `tools/b.py`, each `import subprocess\nsubprocess.run(argv)\n` (39
bytes). Build with both as intended-untracked (errors ignored).

Then wrap `gitCommandContext` with a counter that increments when the fourth argument (`args[3]`, because the runner
prepends `--no-replace-objects -C <repo>`) is `ls-tree`, `grep` or `show`, and delegates to the original. Assess once
(result ignored). The count must be at most 4 (`source inspection used %d Git subprocesses, want at most 4`).

Then set `processBoundaryScanByteLimit` to 16 and register a cleanup that restores the original `gitCommandContext` and
sets the limit back to `8 << 20`. Assess again (error ignored): level `RiskHigh`, at least one reason, and the first
reason's code `process_scan_limit` (`cap exhaustion assessment = %#v, want explicit high-risk process_scan_limit`).

### R2. The issue #1438 wrapper classifies high from content, not size (from `TestAssessSnapshotRiskClassifiesUntrackedSubprocessWrapperHigh`)

Setup: `initSnapshotRepo`; write four untracked files:

| Path | Content |
|---|---|
| `tools/procwrap/runner.py` | `buildIssue1438Wrapper(200)` |
| `tools/procwrap/policy.py` | `paddedPolicyModule` with header `"""Argv, cwd, timeout, and environment policy tables."""`, 80 lines |
| `tools/procwrap/errors.py` | `paddedPolicyModule` with header `"""Process output and error policy."""`, 30 lines |
| `tools/procwrap/__init__.py` | `paddedPolicyModule` with header `"""Package marker."""`, 8 lines |

Build with intended-untracked `tools/procwrap/__init__.py`, `tools/procwrap/errors.py`, `tools/procwrap/policy.py`,
`tools/procwrap/runner.py` (that order), and assess. Assertions:

- `ChangedLines` = 318 (`ChangedLines = %d, want the 318-line reproduction`);
- level `RiskHigh` (`AssessSnapshotRisk() level = %q with reasons %#v, want %q from the process-boundary content
  signal`);
- reasons equal exactly `[process-boundary reason for tools/procwrap/runner.py]` (`Reasons = %#v, want %#v`);
- `DominantLens` is empty (`DominantLens = %q, want empty for high risk`).

### R3. The signal is detected across the supported languages (from `TestAssessSnapshotRiskDetectsProcessBoundaryAcrossSupportedLanguages`)

One subtest per row, each with a fresh `initSnapshotRepo`, writing the file untracked, building with it as the only
intended-untracked path and assessing. Each requires level `RiskHigh` and reasons equal to exactly the process-boundary
reason for the path (`AssessSnapshotRisk(%s) = %#v, want high with %#v`).

| Subtest | Path | Content |
|---|---|---|
| `Go exec` | `tools/runner.go` | `package tools\n\nfunc run() { exec(command) }\n` |
| `Python subprocess` | `tools/runner.py` | `import subprocess\n\nsubprocess.run(argv)\n` |
| `Ruby exec` | `tools/runner.rb` | `exec(command)\n` |
| `Rust exec` | `tools/runner.rs` | `exec(command);\n` |
| `C sharp Exec` | `tools/runner.cs` | `Exec(command);\n` |
| `TypeScript exec` | `tools/runner.ts` | `exec(command);\n` |

### R4. Tracked edits: an added spawn counts, a deletion does not (from `TestAssessSnapshotRiskDetectsProcessBoundaryInTrackedEdits`)

Two subtests, each with a fresh `initSnapshotRepo`:

- `modification adds a spawn construct`: write `tools/runner.go` = `package tools\n\nfunc Run() error {\n\treturn
  nil\n}\n`, `git add -- tools/runner.go`, `git commit -m "neutral runner"`; overwrite it with `package
  tools\n\nimport "os/exec"\n\nfunc Run() error {\n\treturn exec.Command("git", "status").Run()\n}\n`;
  `assertProcessBoundaryHigh(repo, "tools/runner.go")`.
- `deletion of a spawning module does not add a boundary`: write `tools/runner.py` = `import subprocess\n\ndef
  run(argv):\n    return subprocess.run(argv)\n`, add, `git commit -m "spawning runner"`, then `git rm --
  tools/runner.py`; `assertProcessBoundaryMedium(repo)`.

### R5. Only added or edited spawn lines count (from `TestProcessBoundaryChangedLines`)

One subtest per row, each with a fresh `initSnapshotRepo`: write the path with `before`, `git add -- <path>`, `git
commit -m base`, overwrite with `after`; then `assertProcessBoundaryHigh(repo, path)` when High is yes, otherwise
`assertProcessBoundaryMedium(repo)`.

| Subtest | Path | Before | After | High |
|---|---|---|---|---|
| `unchanged spawn` | `tools/runner.go` | `package tools\nfunc run() { exec.Command("git") }\nvar x = 1\n` | `package tools\nfunc run() { exec.Command("git") }\nvar x = 2\n` | no |
| `added shell spawn` | `tools/runner.ts` | `const x = 1;\n` | `const x = 1;\nexecSync(cmd, { shell: true });\n` | yes |
| `edited spawn` | `tools/runner.go` | `package tools\nfunc run() { exec.Command("git") }\n` | `package tools\nfunc run() { exec.Command("sh") }\n` | yes |
| `removed spawn` | `tools/runner.go` | `package tools\nfunc run() { exec.Command("git") }\n` | `package tools\n` | no |
| `Go test` | `tools/foo_test.go` | `package tools\n` | `package tools\nfunc run() { exec.Command("git") }\n` | no |
| `TS test` | `tools/runner.test.ts` | `const x = 1;\n` | `const x = 1;\nexecSync(cmd, { shell: true });\n` | no |
| `shebang retained` | `tools/runner.py` | `#!/usr/bin/env python3\nx = 1\n` | `#!/usr/bin/env python3\nx = 2\n` | yes |
| `added line whose text starts with ++` | `tools/runner.go` | `package tools\n` | `package tools\n++counter++; exec.Command("sh")\n` | yes |

The last row is a regression for a diff parser that treated any line starting with `+++` as a file header instead of
tracking the first `@@` hunk marker of each file section: the added line's diff form is `+++counter++; …` and must be
scanned.

### R6. The diff scan ignores the user's diff presentation settings (from `TestProcessBoundaryDiffScanIgnoresUserDiffPresentation`)

Cited by `reviewtransaction-t4.md:1145`; keep this name.

One subtest per row, each with a fresh `initSnapshotRepo`: write `.gitattributes` with the row's attributes and
`tools/runner.go` = `package tools\n`; `git add -- .gitattributes tools/runner.go`; `git commit -m base`; then run `git
config <key> <value>` for each config pair in order; overwrite `tools/runner.go` with `package tools\nfunc run() {
exec.Command("sh") }\n`; `assertProcessBoundaryHigh(repo, "tools/runner.go")`.

| Subtest | `.gitattributes` | Config |
|---|---|---|
| `noprefix` | `*.go diff=hide\n` | `diff.noprefix` = `true` |
| `mnemonic prefix` | `*.go diff=hide\n` | `diff.mnemonicPrefix` = `true` |
| `custom prefixes` | `*.go diff=hide\n` | `diff.srcPrefix` = `old/`, then `diff.dstPrefix` = `new/` |
| `textconv hides content` | `*.go diff=hide\n` | `diff.hide.textconv` = `true` |
| `binary attribute` | `*.go binary\n` | none |
| `no-diff attribute` | `*.go -diff\n` | none |

Meaning: custom prefixes must not turn every change into a scan-limit high, a textconv driver must not hide the
committed bytes, and a `binary` or `-diff` attribute must not collapse the patch to "Binary files differ".

### R7. Diff output over the limit fails closed (from `TestProcessBoundaryDiffScanFailsClosedOnOutputLimit`)

The blobs are tiny but the diff output (headers plus markers) exceeds the limit; the scan must report the same
`process_scan_limit` reason as the blob scan instead of returning an error.

Setup: `initSnapshotRepo`; write `tools/f.go` = `x=1\n`, add, `git commit -m base`, overwrite with `x=2\n`. Save
`processBoundaryScanByteLimit`, set it to 20, restore the saved value in `t.Cleanup`. Build with `IntendedUntracked:
[]string{}` (error fatal). Assess: the error must be nil (`AssessSnapshotRisk() error = %v, want fail-closed
process_scan_limit instead of an error`); level `RiskHigh`, exactly one reason, its code `RiskReasonProcessScanLimit`
(`assessment = %#v, want high with a single process_scan_limit reason`).

### R8. Negatives and documented conservatism (from `TestAssessSnapshotRiskProcessBoundaryNegativesAndDocumentedConservatism`)

One subtest per row, each with a fresh `initSnapshotRepo`, writing the file untracked, building with it as the only
intended-untracked path and assessing. The level must equal the expected level (`AssessSnapshotRisk() = %q with reasons
%#v, want %q`).

| Subtest | Path | Content | Level |
|---|---|---|---|
| `neutral module without spawn constructs stays medium` | `tools/helper.py` | `def subprocess_helper(value):\n    return value\n` | medium |
| `subprocess prefix near-miss stays medium` | `tools/runner.py` | `def run(argv):\n    return subprocessing.run(argv)\n` | medium |
| `exec prefix near-miss stays medium` | `tools/runner.ts` | `function run(command) {\n  return executor.run(command);\n}\n` | medium |
| `fixture directories stay outside semantic content scanning` | `fixtures/runner.py` | `import subprocess\n\ndef run(argv):\n    return subprocess.run(argv)\n` | medium |
| `documentation mentioning subprocess stays low` | `docs/spawning.md` | `Call subprocess.run with an explicit argv list.\n` | low |
| `comment-only mention stays medium` | `tools/notes.py` | `# This module will wrap subprocess.run in a follow-up.\nVALUE = 1\n` | medium |

The near-miss rows show the token must stand alone (`subprocessing`, `executor` do not match). The comment-only row
follows the dangerous-sink rule: a line that is only a comment describes a spawn; a pattern inside a string or after
code still counts.

### R9. The assessment is deterministic (from `TestAssessSnapshotRiskProcessBoundaryIsDeterministic`)

Setup: `initSnapshotRepo`; write `tools/procwrap/runner.py` = `buildIssue1438Wrapper(120)`; build with it as the only
intended-untracked path. Assess twice on the same snapshot; both assessments must be `reflect.DeepEqual` (`same
immutable snapshot produced different assessments:\n%#v\n%#v`).

---

## File 5: `snapshot_blank_tree_refusal_test.go` (package `reviewtransaction`)

Theme: `SnapshotBuilder.Build` never returns a snapshot with an empty base or candidate tree; it refuses instead.
Regression guard for "start-candidate-context-failure". Every test starts from `initSnapshotRepo` and a builder
`SnapshotBuilder{Repo: repo}`, and passes `t.Context()`.

### B1. An unresolvable base ref is refused (from `TestSnapshotBuilderBuildRefusesUnresolvableBaseTree`)

Build with `Target{Kind: TargetBaseDiff, BaseRef: "refs/heads/nonexistent-that-does-not-exist", Projection:
ProjectionWorkspace}`. The error must be non-nil (fatal `Build with unresolvable base_ref = nil error, want error`).
Soft check, logged only (`t.Logf`, never a failure): the message should contain `base_ref` or `nonexistent` (`error
should reference the unresolvable ref: %q`). Hard check: the returned snapshot's `BaseTree` is empty (`t.Errorf`:
`BaseTree = %q on error, want empty`).

### B2. An unresolvable candidate revision is refused (from `TestSnapshotBuilderBuildRejectsEmptyCandidateTree`)

Build with `Target{Kind: TargetExactRevision, Revision: <"deadbeef" eight times, 64 hex characters>, Projection:
ProjectionWorkspace}`. The error must be non-nil (fatal `Build with nonexistent revision = nil error, want error`).
Soft check, logged only: the message should contain `revision` or `deadbeef` (`error should mention the bad revision:
%q`).

### B3. A successful build has both trees (from `TestSnapshotBuilderBuildSnapshotNonEmptyOnSuccess`)

Two subtests, each with a fresh repo:

- `base-diff`: build `Target{Kind: TargetBaseDiff, BaseRef: "HEAD", Projection: ProjectionWorkspace}`; no error (fatal
  `Build error = %v`); `BaseTree` and `CandidateTree` non-empty (`t.Error`: `BaseTree is empty on success`,
  `CandidateTree is empty on success`) and each at least 7 characters long (`t.Errorf`: `BaseTree too short: %q`,
  `CandidateTree too short: %q`).
- `current-changes`: write `new.txt` = `new\n`; build `Target{Kind: TargetCurrentChanges, IntendedUntracked:
  ["new.txt"]}`; no error; both trees non-empty (same messages; no length check).

### B4. The base-workspace overlay refuses an unresolvable base (from `TestSnapshotBuilderBuildBaseWorkspaceOverlayRejectsEmptyBase`)

Build `Target{Kind: TargetBaseWorkspaceOverlay, BaseRef: "refs/heads/does-not-exist-either", Projection:
ProjectionWorkspace, IntendedUntracked: []string{}}`. The error must be non-nil (fatal `Build(TargetBaseWorkspaceOverlay)
with bad base_ref = nil, want error`). Soft check, logged only: message should contain `base_ref` or `does-not-exist`
(`error should mention base_ref: %q`). Hard check: `BaseTree` empty (`BaseTree = %q on error, want empty`).

### B5. Blank Git output trips the field-specific guard (from `TestBlankTreeGuardsExerciseEmptyGitOutput`)

This test proves the defensive guards fire when exactly one tree command succeeds but prints nothing (the T3 spec names
it as their cover, through the seam).

**Helper-process mode.** The test doubles as a stand-in Git: when the process arguments have at least 3 elements and
the second-to-last is `--blank-tree-output`, it prints the last argument to stdout without a newline and exits 0. This
check must run first in the test function, before any `t` call. The stand-in is the test binary itself (`os.Args[0]`),
launched with `-test.run=^<this test's name>$`, `--`, `--blank-tree-output`, `<value>`. Control goes through argv
because the Git runner replaces the command's environment.

Setup: `initSnapshotRepo`, the builder; resolve a concrete base tree with `builder.resolveTree(t.Context(), "HEAD")`;
an error or an empty result is fatal (`resolve valid base: %q, %v`). Using a concrete tree id as the base keeps the
candidate injection from also hitting the base.

Subtests, named `<field>/<output>`, for each field and each output:

| Field | Intercepted Git arguments (after the runner's `--no-replace-objects -C <repo>`) | Expected error, exactly |
|---|---|---|
| `base` | `rev-parse --verify <baseTree>^{tree}` | `base tree empty after resolving target base-diff; review the repository state and rerun with a valid base_ref` |
| `candidate` | `write-tree` | `candidate tree empty after building target base-diff; the working tree or staged index may be corrupted` |

| Output | Value |
|---|---|
| `empty` | `` (empty string) |
| `whitespace` | ` \t\r\n` (space, tab, carriage return, newline) |

So the subtests are `base/empty`, `base/whitespace`, `candidate/empty`, `candidate/whitespace`. Each saves
`gitCommandContext` and restores it in `t.Cleanup`, then installs a wrapper: when the program name is `git`, there are
at least 3 arguments, and the arguments from index 3 on equal the field's argument list exactly, it counts the call and
returns `exec.CommandContext(ctx, os.Args[0], "-test.run=^…$", "--", "--blank-tree-output", <value>)`; any other call
goes to the saved original. Then build `Target{Kind: TargetBaseDiff, BaseRef: <baseTree>, Projection:
ProjectionWorkspace}`. Assertions: the interception count is exactly 1, the error is non-nil, and its text equals the
expected error exactly (one fatal: `%s guard: intercepted %d, error %v; want %q`); the returned snapshot has both
`BaseTree` and `CandidateTree` empty (`blank tree refusal returned partial snapshot: %#v`).

---

## File 6: `store_reset_fixtures_test.go` (package `reviewtransaction`)

Holds the eight shared helpers (`writeStoreResetFile`, `storeResetLshRoot`, `seedStoreResetLineage`,
`seedStoreResetLineageAt`, `stubStoreResetRename`, `stubStoreResetAcquireLease`, `stubStoreResetRemoveTree`,
`storeResetEntryByName`) exactly as specified under "Shared declarations", plus the two used only by File 7:

- **`seedStoreResetKillSwitch(t, repo) (current, legacy string)`**: with `root = storeResetLshRoot(repo)`, writes the
  clone-scoped kill switch into the current location and into the pre-#2882 mirror that still-installed builds read:
  - current: `<root>/review-mode/rar-authority/v1/rdd-mode/gen-0000000001.json`
  - legacy: `<root>/review-transactions/rar-authority/v1/rdd-mode/gen-0000000001.json`

  Both files get exactly `{"schema":"lsh.review-mode-override/v1","mode":"off"}` followed by `\n`. Returns the two paths.
- **`seedStoreResetCandidateView(t, repo, name) (view, admin string)`**: with `root = storeResetLshRoot(repo)`,
  `view = <root>/candidate-views/<name>` and `admin = <dir(root)>/worktrees/<name>` (`dir(root)` is the Git common
  dir), writes three files linked as Git links a worktree:
  - `<view>/README.md` = `checkout\n` (9 bytes);
  - `<view>/.git` = `gitdir: <admin>\n`;
  - `<admin>/gitdir` = `<view>/.git\n` (the joined path, then a newline).

  Returns `view` and `admin`.

## File 7: `store_reset_behavior_test.go` (package `reviewtransaction`)

Theme: `SurveyReviewStore` (preview, no mutation) and `ResetReviewStore` (staged removal under the exclusive
maintenance lease) over the review store root `<git-common-dir>/lsh`. Every test except S26 (and the constant half of
S25) starts from `initSnapshotRepo`, and every call to the entry points passes `context.Background()`. `root` means
`storeResetLshRoot(repo)`. "Not exist" means `os.Lstat` returns an error satisfying `errors.Is(err, os.ErrNotExist)`. Category names are the report's `Name` values:
`candidate-views`, `review-transactions/v2`, `review-transactions/quarantine`, `review-transactions/effect-markers`,
`reviews` (removable), `sdd-runtime`, `defect-reports`, `review-artifacts`, `reviews` when withheld (preserved).

### S1. The survey names and measures every category and changes nothing (from `TestSurveyReviewStoreReportsEveryCategoryWithoutMutating`)

Setup: lineage `review-settled` in `StateApproved`; `<root>/candidate-views/1a09d6f9/README.md` = `checkout\n`;
`<root>/reviews/IDENTITY` = `{}\n`; the kill switch (`seedStoreResetKillSwitch`).

Call `SurveyReviewStore(ctx, repo, StoreResetRequest{})`: no error (`survey: %v`). Assertions:

- `Operation` = `StoreResetPreview` (`operation = %q, want %q`); `Schema` = `StoreResetReportSchema` (`schema = %q`);
- for `candidate-views` and `review-transactions/v2` (found with `storeResetEntryByName` in `Removable`): `Present`
  true, `Files` > 0, `Bytes` > 0 (`removable %q = %#v, want a present non-empty category`), and `Removed` false
  (`survey reported %q as removed`);
- `RemovedFiles` = 0 and `RemovedBytes` = 0 (`survey reported removals: %d files / %d bytes`);
- these still exist (`os.Stat`, `survey mutated the store: %v`): `<root>/candidate-views/1a09d6f9/README.md`,
  `<root>/reviews/IDENTITY`, `<root>/review-transactions/v2/review-settled/review-state.json`.

### S2. The survey creates nothing on a clean clone (from `TestSurveyReviewStoreCreatesNoStateOnACleanClone`)

No seeding. Survey with an empty request: no error. `RemovedFiles` = 0 and `InFlight` empty (`clean clone report =
%#v`); no `Removable` entry is `Present` (`clean clone reported %q present`); `<root>` does not exist (`survey created
review state: %v`).

### S3. Reset refuses while lineages are in flight and removes nothing (from `TestResetReviewStoreRefusesWhileLineagesAreInFlight`)

Setup: `review-settled` approved, `review-active` in `StateReviewing`, `review-correcting` in
`StateCorrectionRequired`.

`ResetReviewStore(ctx, repo, StoreResetRequest{})`. The error must unwrap with `errors.As` to `*StoreResetInFlightError`
(`reset with in-flight lineages = %v, want a typed refusal`). Assertions:

- `Lineages` has exactly 2 entries (`refusal listed %#v, want both in-flight lineages`);
- the error text contains `review-active` and `review-correcting` (`refusal does not name %q: %v`), does not contain
  `review-settled` (`refusal named a settled lineage: %v`), and contains `--include-in-flight` (`refusal does not name
  the override flag: %v`);
- the report's `RemovedFiles` and `RemovedBytes` are 0 (`refused reset still removed %d files`);
- all three `review-state.json` files still exist (`refused reset removed %q: %v`): a refusal removes nothing, not even
  settled lineages.

### S4. An unreadable lineage counts as in flight (from `TestResetReviewStoreUnreadableLineageCountsAsInFlight`)

Setup: write `<root>/review-transactions/v2/review-damaged/review-state.json` = `{not json\n`. Reset with an empty
request: typed `*StoreResetInFlightError` (`reset over an unreadable record = %v, want a typed refusal`), exactly one
lineage, and its `Unreadable` field non-empty (`unreadable lineage = %#v, want it reported as unreadable`). It fails
closed: a record it cannot parse might be an open review.

### S5. Settled lineages are removed without an override (from `TestResetReviewStoreRemovesSettledLineagesWithoutAnOverride`)

Setup: lineages `review-approved` (approved), `review-escalated` (`StateEscalated`), `review-invalidated`
(`StateInvalidated`); `<root>/review-transactions/quarantine/review-old-1/reclaim-record.json` = `{}\n`;
`<root>/review-transactions/effect-markers/v1/marker.json` = `{}\n`; `<root>/candidate-views/abc/file.txt` =
`checkout\n`.

Reset with an empty request: no error (`reset: %v`). `Complete` true (`reset reported incomplete: %#v`); `Operation` =
`StoreResetApplied` (`operation = %q`); `RemovedFiles` > 0 and `RemovedBytes` > 0 (`reset removed nothing: %#v`); the
`Removable` entries `review-transactions/v2`, `review-transactions/quarantine`, `review-transactions/effect-markers`,
`candidate-views` all have `Removed` true (`category %q was not removed: %#v`); `<root>/review-transactions/v2`,
`<root>/review-transactions/quarantine` and `<root>/candidate-views` do not exist (`%s survived the reset: %v`).

### S6. The override removes in-flight lineages and still names them (from `TestResetReviewStoreOverrideRemovesInFlightLineages`)

Setup: `review-active` in `StateReviewing`. Reset with `StoreResetRequest{IncludeInFlight: true}`: no error (`override
reset: %v`); `InFlight` has exactly 1 entry (`override report still has to name what it destroyed: %#v`);
`<root>/review-transactions/v2` does not exist (`override reset kept the in-flight lineage: %v`).

### S7. The kill switch survives in both locations (from `TestResetReviewStorePreservesTheKillSwitchInBothLocations`)

The regression the allowlist exists for: the pre-#2882 mirror lives inside `review-transactions/`, so removing that
directory wholesale would switch reviews back on for a user who turned them off.

Setup: `seedStoreResetKillSwitch` (keep both paths), lineage `review-approved` approved. Reset with an empty request: no
error. Each of the two files must still be readable (`reset destroyed the kill switch at %s: %v`) and contain
`"mode":"off"` (`kill switch at %s changed: %s`).

### S8. Everything the command does not own is preserved or reported (from `TestResetReviewStorePreservesEverythingItDoesNotOwn`)

Setup: lineage `review-approved` approved; three preserved files, each `keep me\n`:

| Category | Path |
|---|---|
| `sdd-runtime` | `<root>/sdd-runtime/v1/some-change/HEAD` |
| `defect-reports` | `<root>/defect-reports/operation-outcome-unknown-00ff.md` |
| `review-artifacts` | `<root>/review-artifacts/issue-1107/notes.md` |

plus two unrecognized files, each `{}\n`: `<root>/some-future-feature/state.json` and
`<root>/review-transactions/v3/state.json`.

Reset with an empty request: no error. Each preserved file still exists (`reset removed preserved category %q: %v`) and
its `Preserved` entry has a non-empty `Reason` (`preserved category %q carries no reason`); both unrecognized files
still exist (`reset removed an unrecognized path %s: %v`); `Unrecognized` has entries `some-future-feature` and
`review-transactions/v3`, each `Present` (`unrecognized path %q was not reported`).

### S9. Candidate views go with their worktree admin directories; other worktrees stay (from `TestResetReviewStoreRemovesCandidateViewWorktreeAdminDirs`)

Setup, written by hand (not with `seedStoreResetCandidateView`, same shape): `commonDir = dir(root)`, view
`<root>/candidate-views/1a09d6f9`, admin `<commonDir>/worktrees/1a09d6f9`; files `<view>/README.md` = `checkout\n`,
`<view>/.git` = `gitdir: <admin>\n`, `<admin>/gitdir` = `<view>/.git\n`. A foreign worktree: `<commonDir>/worktrees/
alans-branch/gitdir` = `<filepath.Join(repo, "..", "alans-branch", ".git")>\n`.

Reset with an empty request: no error. The view does not exist (`candidate view survived: %v`); the admin directory
does not exist (`candidate view admin directory survived: %v`); `<commonDir>/worktrees/alans-branch/gitdir` still exists
(`reset pruned an unrelated worktree: %v`).

### S10. Read-only candidate views are removed (from `TestResetReviewStoreRemovesReadOnlyCandidateViews`)

Skips when `os.Getuid() == 0` (`root ignores the permission bits this test depends on`). Setup: view
`<root>/candidate-views/read-only-view`, file `<view>/nested/file.txt` = `frozen\n`; chmod `<view>/nested`, then
`<view>`, to `0o555`, each with a cleanup that chmods it back to `0o755` (ignoring errors). The adapter writes views
this way, and a plain `RemoveAll` fails on them.

Reset with an empty request: no error (`reset over a read-only candidate view: %v`); `Complete` true (`reset reported
incomplete: %#v`, printing `Removable`); the view does not exist (`read-only candidate view survived: %v`).

### S11. A partial failure is reported honestly (from `TestResetReviewStoreReportsPartialFailureHonestly`)

Setup: lineage `review-approved` approved; `<root>/reviews/IDENTITY` = `{}\n`. Stub the rename seam: when the base name
of the source is `reviews`, return `simulated rename failure`; otherwise `os.Rename`.

Reset with `StoreResetRequest{IncludeAdapterReviews: true}`. The error must be non-nil (fatal `a partial reset reported
success`). Assertions:

- `Complete` false (`a partial reset reported Complete: %#v`);
- the `Removable` entry `reviews`: `Removed` false (`the failed category counted as removed: %#v`), and `Skipped`
  non-empty and containing `simulated rename failure` (`the failed category does not carry its reason: %#v`);
- the entry `review-transactions/v2`: `Removed` true, and the report's `RemovedBytes` equals that entry's `Bytes`
  exactly (`partial reset byte accounting = %d, want %d`); only what went away is counted;
- `<root>/reviews/IDENTITY` still exists (`the failed category was destroyed anyway: %v`).

### S12. No staging residue after success (from `TestResetReviewStoreLeavesNoStagingResidue`)

Setup: lineage `review-approved` approved. Reset with an empty request: no error. No entry of `<root>` has a name
starting with `storeResetStagingPrefix` (`.store-reset-`) (`reset left staging residue %q`).

### S13. Lineages are classified under the maintenance lease, a real race (from `TestResetReviewStoreClassifiesLineagesUnderTheMaintenanceLease`)

A live review holds the shared side of the maintenance lease before opening a per-lineage store. A reset that decides
what is in flight before it wins the exclusive lease decides from a picture another process can still change, and
because removal renames whole categories, a review started inside that window would be destroyed by a run that
reported none open. The lease seam is used only as a barrier: it fires at the one point both a correct and an incorrect
ordering pass through, so the new lineage is created strictly after anything decided without the lease and strictly
before the lease is free.

Setup: resolve `root` first; `seedStoreResetLineageAt(root, "review-approved", StateApproved)`. Hold the shared lease:
`acquireMaintenanceLock(ctx, <root>/REVIEW-MAINTENANCE.lock, maintenanceShared)` (fatal `hold the shared maintenance
lease: %v`); a deferred function releases it if still held. Capture the current lease seam value, then stub the seam
with a function that closes a channel `asked` and then calls the captured function.

Run `ResetReviewStore(ctx, repo, StoreResetRequest{})` in a goroutine that sends its report and error on a buffered
channel. Wait for `asked`. Then create `review-active` in `StateReviewing` with `seedStoreResetLineageAt(root, …)`,
mark the lease not held and release it (fatal `release the shared maintenance lease: %v`). Wait for the result for at
most 60 s (fatal `reset never returned`).

Assertions: the error unwraps to `*StoreResetInFlightError` (`reset racing a review that started before the lease = %v,
want a typed refusal`); `Lineages` has exactly one entry and its `LineageID` is `review-active` (`refusal named %#v,
want the lineage created inside the window`); `RemovedFiles` and `RemovedBytes` are 0 (`the refused reset removed %d
file(s)`); both `review-state.json` files (`review-approved`, `review-active`) still exist (`the reset destroyed %q:
%v`).

### S14. A refusal hands the lease back (from `TestResetReviewStoreReleasesTheLeaseAfterRefusing`)

Setup: `review-active` in `StateReviewing`. Reset with an empty request must fail (fatal `reset with an in-flight
lineage reported success`). Then, with a 10 s timeout context, `AcquireReviewMaintenanceExclusive(ctx, repo)` must
succeed (`the refusal kept the maintenance lease: %v`) and its `Release()` must return nil.

### S15. A category that cannot move gets its worktree registrations back (from `TestResetReviewStoreRestoresWorktreeAdminDirsWhenTheCategoryCannotMove`)

All-or-nothing for the one category that is more than files: detaching a worktree registration cannot be undone by
deletion, so a failed move must leave both the checkout and its registration in place, because the report calls the
category skipped, meaning untouched.

Setup: `seedStoreResetCandidateView(repo, "1a09d6f9")`. Stub rename: source base name `candidate-views` returns
`simulated rename failure`; otherwise `os.Rename`.

Reset with an empty request. The error unwraps to `*StoreResetIncompleteError` (`reset over an unmovable category = %v,
want a typed incomplete run`). The `Removable` entry `candidate-views`: `Removed` false (`the unmovable category counted
as removed: %#v`); `Skipped` contains `simulated rename failure` (`the unmovable category does not carry its reason:
%#v`) and does not contain `could not be restored` (`the restore itself failed: %#v`). `<view>/README.md` exists (`the
skipped candidate view lost its contents: %v`); `<admin>/gitdir` is readable (`the skipped candidate view lost its
worktree registration: %v`) and, trimmed of surrounding whitespace, equals `<view>/.git` (`restored gitdir = %q, want
%q`). No entry of `<root>` starts with `.store-reset-` (`the failed run left staging residue %q`).

### S16. A half-finished staging step puts back what it detached (from `TestResetReviewStoreRestoresWorktreeAdminDirsWhenStagingHalfSucceeds`)

Setup: candidate views `view-a` and `view-b`. Stub rename: destination base name `worktrees-view-b` (the staged name of
`view-b`'s admin directory) returns `simulated staging failure`; otherwise `os.Rename`.

Reset with an empty request: typed `*StoreResetIncompleteError` (`reset over a half-staged category = %v, want a typed
incomplete run`). Entry `candidate-views`: `Removed` false and `Skipped` contains `simulated staging failure` (one
check: `the half-staged category = %#v`). For both views: `<view>/README.md` exists (`candidate view %s lost its
contents: %v`), `<admin>/gitdir` is readable (`candidate view %s lost its worktree registration: %v`) and trims to
`<view>/.git` (`restored gitdir for %s = %q, want %q`).

### S17. A registration that cannot be restored is kept and reported (from `TestResetReviewStoreKeepsWorktreeAdminDirsItCouldNotRestore`)

The category is skipped, but its admin directories were already moved into the staging directory about to be deleted,
and moving one back can itself fail. Deleting staging would then destroy the registration of a checkout still on disk
and reported as spared. The bytes must survive and the report must point at them.

Setup: views `view-a` (keep view and admin) and `view-b` (keep admin). Stub rename: destination base name
`worktrees-view-b` returns `simulated staging failure`; source base name `worktrees-view-a` returns `simulated restore
failure`; otherwise `os.Rename`.

Reset with an empty request. Assertions:

- typed `*StoreResetIncompleteError` (`reset over an unrestorable registration = %v, want a typed incomplete run`);
- entry `candidate-views`: `Removed` false and `Skipped` contains `could not be restored` (`the skipped category does
  not admit the failed restore: %#v`);
- `UnrestoredAdminDirs` has exactly 1 element (`unrestored registrations = %#v, want exactly the one that failed`); its
  `Original` equals `view-a`'s admin path (`unrestored registration names %q, want %q`); `Residue` is non-empty and the
  element's `Staged` starts with `Residue` (`staged registration %q is not reported under residue %q`);
- `<Staged>/gitdir` is readable (`the unrestored registration was destroyed with the staging directory: %v`) and trims
  to `<view-a>/.git` (`stranded gitdir = %q, want %q`);
- `view-b`'s `<admin>/gitdir` exists (`the restorable registration was not put back: %v`); `<view-a>/README.md` exists
  (`the skipped candidate view lost its contents: %v`);
- `Complete` false (`a run that stranded a registration reported Complete: %#v`);
- `Residue` starts with `<root>/.store-reset-` (`residue %q is not the staging directory under %q`).

### S18. Staging is still cleared around an unrestorable registration (from `TestResetReviewStoreStillClearsStagingAroundAnUnrestorableRegistration`)

Keeping what could not be restored must not turn into keeping everything.

Setup: lineage `review-approved` approved; views `view-a` and `view-b`; the same rename stub as S17.

Reset with an empty request: the error must be non-nil (fatal `a run that stranded a registration reported success`).
`<root>/review-transactions/v2` does not exist (`the removable category survived: %v`). `os.ReadDir(report.Residue)`
succeeds (`read the kept staging directory: %v`) and lists exactly one entry, named `worktrees-view-a` (otherwise fatal
`staging kept %v, want only the registration that could not be restored` with the listed names).

### S19. Freed bytes are never negative when deletion fails (from `TestResetReviewStoreNeverReportsNegativeFreedBytes`)

The admin directories move into staging with their category, so their bytes count on both sides of the subtraction;
counting them only on the residual side once made a failed deletion print a negative size.

Setup: view `view-a`; stub the remove-tree seam to always return `simulated device failure` (nothing is unlinked).

Reset with an empty request: typed `*StoreResetIncompleteError` (`reset whose staging survived = %v, want a typed
incomplete run`); `RemovedBytes` not negative (`freed bytes = %d, want never less than nothing`) and exactly 0 (`freed
bytes = %d, want 0: nothing left the disk`); `Residue` non-empty and `Complete` false (one check: `a run whose staging
survived = residue %q complete %v`).

### S20. Admin directory bytes count as freed on success (from `TestResetReviewStoreCountsWorktreeAdminBytesAsFreed`)

Setup: view `view-a`, keep `view` and `admin`. Measure `_, viewBytes := storeResetUsage(view)` and `_, adminBytes :=
storeResetUsage(admin)` before the reset; `adminBytes` must be non-zero (fatal `the fixture registration is empty; the
assertion below would prove nothing`).

Reset with an empty request: no error. `RemovedBytes` equals `viewBytes + adminBytes` exactly (`freed bytes = %d, want
%d (candidate view %d + its registration %d)`). With the fixture bytes: `viewBytes` = 9 (`README.md`) + `len("gitdir: "
+ admin + "\n")`, `adminBytes` = `len(view + "/.git\n")`; the test computes them rather than hard-coding, because the
paths contain the temp directory.

### S21. The default survey withholds the adapter review store (from `TestSurveyReviewStoreWithholdsTheAdapterReviewStore`)

`reviews/` is written by a host adapter. The exclusive lease does not cover it (`maintenanceLockPathForStoreLock`
returns no lease path under it) and lineage classification reads only `review-transactions/v2`, so a default run that
removed it could destroy a live review while reporting none open.

Setup: `<root>/reviews/IDENTITY` = `{}\n`. Survey with an empty request: no error. No `Removable` entry is named
`reviews` (`a default survey offers to remove the adapter review store: %#v`). The `Preserved` entry `reviews` is
`Present` with `Files` > 0 (`the withheld category was not measured: %#v`), and its `Reason` contains
`--include-adapter-reviews` (`the withheld category does not name its override: %q`). Finally
`maintenanceLockPathForStoreLock(<root>/reviews/graph-v1/objects/aa)` returns no error (`resolve a lease path under the
adapter review store: %v`) and an empty path (`the maintenance lease covers %q after all; the withholding reason is
stale`).

### S22. A default reset spares the adapter review store and is still complete (from `TestResetReviewStoreSparesTheAdapterReviewStoreByDefault`)

Setup: lineage `review-approved` approved; `<root>/reviews/IDENTITY` = `{}\n`;
`<root>/reviews/graph-v1/objects/aa/record.json` = `{}\n`. Reset with an empty request: no error; `Complete` true
(`sparing an opt-in category made the run incomplete: %#v`); both `reviews` files still exist (`a default reset
destroyed the adapter review store at %s: %v`); `<root>/review-transactions/v2` does not exist (`sparing reviews/ also
spared the categories this command does cover: %v`).

### S23. The opt-in removes the adapter review store (from `TestResetReviewStoreRemovesTheAdapterReviewStoreWhenAsked`)

Setup: `<root>/reviews/IDENTITY` = `{}\n`. Reset with `StoreResetRequest{IncludeAdapterReviews: true}`: no error
(`opted-in reset: %v`); `Removable` entry `reviews` has `Removed` true (`the opted-in category was not removed: %#v`);
`<root>/reviews` does not exist (`the opted-in category survived: %v`).

### S24. A refusal is reported as a preview, not an attempt (from `TestResetReviewStoreRefusalIsNotReportedAsAnAttempt`)

The refusal returns before any staging directory exists; labelling it `reset` would describe a removal that tried and
failed every category.

Setup: `review-active` in `StateReviewing`. Reset with an empty request: typed `*StoreResetInFlightError` (`reset with
an in-flight lineage = %v, want a typed refusal`); `Operation` = `StoreResetPreview` (`refused run reported operation
%q, want %q`); every `Removable` entry has empty `Skipped` and `Removed` false (`a refusal reported per-category
outcomes: %#v`).

### S25. The lease deadline tracks the real bound (from `TestResetReviewStoreLeaseDeadlineTracksTheRealBound`)

`storeResetLockTimeout` is only the context deadline of the acquisition; the acquisition applies the shorter
`maintenanceLockTimeout` internally, and that is what a contended lease expires on.

Constant checks (no repo): `storeResetLockTimeout` equals `maintenanceLockTimeout + storeResetIdentitySlack`
(`storeResetLockTimeout = %s, want the real lease bound %s plus its documented identity slack %s`), and is strictly
greater than `maintenanceLockTimeout` (`storeResetLockTimeout = %s must exceed the lease bound %s, or a slow identity
probe cancels an uncontended lease`). Today: 2 s + 8 s = 10 s.

Behavior: `initSnapshotRepo`, resolve `root`, `seedStoreResetLineageAt(root, "review-approved", StateApproved)`. With a
context of timeout `storeResetLockTimeout`, hold the exclusive lease `acquireMaintenanceLock(ctx,
<root>/REVIEW-MAINTENANCE.lock, maintenanceExclusive)` (fatal `hold the exclusive maintenance lease: %v`), released by a
deferred call. Time `ResetReviewStore(context.Background(), repo, StoreResetRequest{})`: it must fail (fatal
`a reset that never won the lease reported success`); the elapsed time must be strictly less than
`storeResetLockTimeout` (`contended reset waited %s, so the context deadline bounded it, not the lease bound %s`);
`<root>/review-transactions/v2/review-approved/review-state.json` still exists (`a reset that never won the lease still
removed state: %v`).

### S26. The freed-bytes clamp (from `TestReviewStoreResetFreedBytesNeverGoesNegative`)

Table, one subtest per row, calling `storeResetFreedBytes(staged, residual)` (`storeResetFreedBytes(%d, %d) = %d, want
%d`):

| Subtest | Staged | Residual | Want |
|---|---:|---:|---:|
| `everything went away` | 4096 | 0 | 4096 |
| `some of it survived` | 4096 | 1024 | 3072 |
| `all of it survived` | 4096 | 4096 | 0 |
| `more survived than was staged` | 4096 | 8192 | 0 |

The two counts are taken at different moments on a tree other processes can touch, so the difference can invert; the
printed value must never be negative.

---

## Test counts

Checked by rereading each original against this document:

| Original file | Test functions | Subtests |
|---|---:|---:|
| `review_mode_disable_guidance_cli_unix` | 2 (C1, C2) | 0 |
| `review_mode_private_mode_capability_cli_unix` | 4 (C3 to C6) | 0 |
| `risk_process_boundary` | 9 (R1 to R9) | 28 (R3 6, R4 2, R5 8, R6 6, R8 6) |
| `snapshot_empty_tree_guard` | 5 (B1 to B5) | 6 (B3 2, B5 4) |
| `store_reset` | 26 (S1 to S26) | 4 (S26) |
| **total** | **46** | **38** |

46 test functions and 38 subtests give the 84 `=== RUN` lines observed.

## References elsewhere

Found with `git grep` on the basenames, every helper name and every test name. No Go file outside the eight mentions
any of them except through the compile-time uses listed under "Shared declarations".

| Where | What it says | Action |
|---|---|---|
| `docs/specs/go/test-triage.md:100` | lists `reviewtransaction/{canonical_temp_dir, transaction, rar_path_safety_export_unix}` as scaffolding | update to the new names (or mark resolved by K25) |
| `docs/specs/go/test-triage.md:104-105` | lists `store_reset`, `snapshot_empty_tree_guard`, `risk_process_boundary` and `review_mode_*_cli_unix` as only-checks | same |
| `docs/specs/go/test-triage.tsv:497, 564, 578, 579, 586, 591, 600, 604` | one row per original | update the paths |
| `docs/specs/go/tests-k0.md:113` | `canonicalTempDir(t)` in "kept file `canonical_temp_dir_test.go`" | point to `fixture_identity_helpers_test.go` |
| `docs/specs/go/tests-k0.md:166` | `hash(char)` in `transaction_test.go` | same |
| `docs/specs/go/tests-k0.md:712-715` | `initSnapshotRepo`, `writeSnapshotFile`, `gitSnapshot` users include `risk_process_boundary`, `snapshot_empty_tree_guard`, `store_reset` | rename the users |
| `docs/specs/go/tests-k7.md:40`, `tests-k20.md:44`, `tests-k21.md:46`, `tests-k22.md:37` | `hash` defined in `transaction_test.go` (kept) | point to the new file |
| `docs/specs/go/tests-k20.md:27` | "No file named `store_*_test.go` exists … except `store_reset_test.go`" | now `store_reset_fixtures_test.go` and `store_reset_behavior_test.go` |
| `docs/specs/go/reviewtransaction-t2.md:1200`, `t3.md:1199`, `t6.md:1359`, `t12.md:825` | contract tests reuse `canonicalTempDir` | name unchanged; no edit needed |
| `docs/specs/go/reviewtransaction-t3.md:1311, 1320, 1365` | `snapshot_empty_tree_guard_test.go`, `canonical_temp_dir_test.go`; "covers the guards through stubs" | update file names |
| `docs/specs/go/reviewtransaction-t4.md:925, 1098, 1141` | `risk_process_boundary_test.go` as a cover (the last for a `+++`/` b/` header case) | update file name |
| `docs/specs/go/reviewtransaction-t4.md:1042-1044` | lists `buildIssue1438Wrapper`, `paddedPolicyModule`, `assertProcessBoundaryMedium`, `assertProcessBoundaryHigh` as test-only names | keep the names or update the list |
| `docs/specs/go/reviewtransaction-t4.md:1145` | test name `TestProcessBoundaryDiffScanIgnoresUserDiffPresentation` | keep the name (R6) |
| `docs/specs/go/reviewtransaction-t6.md:1356` | `hash` and `tree` in `transaction_test.go` | update file name |
| `docs/specs/go/reviewtransaction-t13.md:846-850` | the ten `store_reset` helper names; "Non-test code must not declare any of them" | names unchanged |
| `docs/specs/go/reviewtransaction-t13.md:902, 944` | `store_reset_test.go` as a cover; "`storeResetStagedAdminBytes`, the residual accounting … (covered by `store_reset_test.go` through the seams only)" | update file name (S17 to S20 are that cover) |
| `docs/specs/go/reviewtransaction-t14.md:787-790` | the two exports "declared in `rar_path_safety_export_unix_test.go`, called from the external test package" | update file name; note rt_t14 (internal package) calls them too |
| `docs/specs/go/reviewtransaction-t14.md:885`, `reviewtransaction-t5.md:497` | the export names in a test-only name list | names unchanged |
| `internal/reviewtransaction/canonical_temp_dir_test.go:13-14` (comment) | names `TestAcquireLocalStoreLockRefusesARawAliasedDirectory`, `TestSecureOpenLockParentRefusesASymlinkedAncestor` | neither test exists any more (`git grep` finds only this comment); see File 1 |

`cli-r8.md:1251`, `tui-model.md`, `tui-screens-s2.md` and `test-triage.tsv:322, 634` name `review_store_reset_test.go`
in `internal/cli` and `internal/tui`: different files, unaffected.

**Test names other files cite:** only `TestProcessBoundaryDiffScanIgnoresUserDiffPresentation`
(`reviewtransaction-t4.md:1145`, `test-triage.tsv:586`). No Go file cites any of the 46 test names.

## Notes for the writer

- The rename stubs in S11 and S15 to S18 key on production staging names: the category directory's base name
  (`reviews`, `candidate-views`) as the rename source, and `worktrees-<view>` as the staged name of a view's admin
  directory (rename destination when staging, source when restoring). If the production naming changes, these tests
  must follow it.
- S13 and S25 hold real file locks; S25 takes about `maintenanceLockTimeout` (2 s) to run.
- C1 to C6 set `HOME` with `t.Setenv`, so none of them may call `t.Parallel`.
- Do not hard-code temp paths or byte totals that include them (S20 measures them).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_store_reset_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/tui/review_store_reset_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |

It also names 2 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAcquireLocalStoreLockRefusesARawAliasedDirectory`, `TestSecureOpenLockParentRefusesASymlinkedAncestor`.
