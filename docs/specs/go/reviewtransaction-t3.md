# Package `internal/reviewtransaction`, unit T3 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`): `snapshot.go`,
`snapshot_temp_base_unix.go`, `git_identity_memo.go`, `git_process_unix.go`,
`bench_fixture.go`. Build constraints are in section 3.8. The rest of the
package is not part of the unit and must keep compiling against it; section 6
lists what it, `internal/cli`, `bench/` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

The unit is the package's only door to the `git` executable and the place
where a review candidate is frozen into a content-addressed snapshot.

| Part | File | What it does |
|---|---|---|
| Target and snapshot model | `snapshot.go` | `Target`, `Snapshot`, kinds, projections, strict snapshot decoding |
| Snapshot construction | `snapshot.go` | `SnapshotBuilder.Build` and its variants: base tree, candidate tree built in a private scratch index, changed paths, digests, identity |
| Snapshot checks | `snapshot.go` | evidence revalidation, live revalidation, corrected candidates, causality of a finding location, numstat with modes |
| Workspace inventory | `snapshot.go` | unignored untracked discovery, nested worktree exclusion, inventory digest, selection validation, dirty/clean probes |
| Repository resolution | `snapshot.go` | worktree root, Git directory selectors, bare-repository classification |
| Git runner | `snapshot.go` | `runGit` and its siblings: argv, environment, bounded capture, timeouts, error typing |
| Process tree | `git_process_unix.go` | own process group per child, group-wide `SIGKILL` |
| Scratch base check | `snapshot_temp_base_unix.go` | decides whether the process temp directory may hold the scratch index |
| Identity memo | `git_identity_memo.go` | per-operation cache of three read-only `rev-parse` probes |
| Bench crash hook | `bench_fixture.go` | `-tags bench_fixture` only: deterministic crash injection for `bench/` |

Dependencies on other packages: standard library and
`internal/pathidentity` (section 7).

## 2. Common rules

- `<lp(v)>` below means the length-prefixed encoding written by
  `writeLengthPrefixed`: the decimal byte length of `v` (`strconv.Itoa`),
  one NUL byte, the bytes of `v`, one NUL byte. Write errors are ignored.
- Every digest is the string `sha256:` followed by 64 lowercase hex digits.
- "Logical path" means a value accepted by `normalizeLogicalPath` (unit T4,
  `risk.go`): non-empty, no NUL, no backslash, not absolute, already equal to
  its `path.Clean` form, not `.`/`..`/`../…`. Its errors are
  `invalid logical path %q` and `logical path is not canonical: %q`.
- Every Git child is spawned through `gitCommandContext` and started through
  `gitProcessTreeStarter` (section 4.13); nothing else in the unit runs a
  process.
- Wrapping: messages listed with `%w` wrap their cause; every other error is
  returned raw unless stated.

## 3. Formats

### 3.1 Vocabulary

```go
type TargetKind string
type Projection string

const (
	TargetCurrentChanges       TargetKind = "current-changes"
	TargetBaseDiff             TargetKind = "base-diff"
	TargetBaseWorkspaceOverlay TargetKind = "base-workspace-overlay"
	TargetExactRevision        TargetKind = "commit-range"   // note: value differs from the Go name
	TargetFixDiff              TargetKind = "fix-diff"

	ProjectionWorkspace Projection = "workspace"
	ProjectionStaged    Projection = "staged"

	GeneratedPathInterpretationSummaryV1 = "generated-summary/v1" // untyped string constant
)
```

The canonical projection of a workspace snapshot is the empty string:
`canonicalProjection` maps `""` and `"workspace"` to `""`, `"staged"` to
`"staged"`, and anything else to `unsupported projection %q` (case
sensitive). A built `Snapshot` therefore never carries `"workspace"`.

### 3.2 `Target`

```go
type Target struct {
	Kind              TargetKind `json:"kind"`
	Projection        Projection `json:"projection,omitempty"`
	BaseRef           string     `json:"base_ref,omitempty"`
	Revision          string     `json:"revision,omitempty"`
	IntendedUntracked []string   `json:"intended_untracked"`
	LedgerIDs         []string   `json:"ledger_ids,omitempty"`
}
```

`IntendedUntracked` has no `omitempty`: nil encodes as `null`, empty as `[]`,
and nil versus empty is meaningful to the builder (an explicit list is
required by several kinds). Example: `Target{Kind: current-changes}` encodes
as `{"kind":"current-changes","intended_untracked":null}`.

`CanonicalTarget(t)`: when `Kind` is base-diff and `Projection` is staged,
returns `t` with `Projection` set to `"workspace"` (not `""`); otherwise `t`
unchanged.

### 3.3 `Snapshot`

```go
type Snapshot struct {
	Kind                        TargetKind `json:"kind"`
	Projection                  Projection `json:"projection,omitempty"`
	UnbornHead                  bool       `json:"unborn_head,omitempty"`
	GeneratedPathInterpretation string     `json:"generated_path_interpretation,omitempty"`
	BaseTree                    string     `json:"base_tree"`
	CandidateTree               string     `json:"candidate_tree"`
	PathsDigest                 string     `json:"paths_digest"`
	IntendedUntracked           []string   `json:"intended_untracked"`
	IntendedUntrackedProof      string     `json:"intended_untracked_proof"`
	LedgerIDs                   []string   `json:"ledger_ids,omitempty"`
	Paths                       []string   `json:"paths"`
	Identity                    string     `json:"identity"`
}
```

Field order, names and tags are persisted authority (compact state records,
receipts, CLI JSON). The zero value encodes exactly as
`{"kind":"","base_tree":"","candidate_tree":"","paths_digest":"","intended_untracked":null,"intended_untracked_proof":"","paths":null,"identity":""}`.

Field meaning:

| Field | Meaning |
|---|---|
| `Kind` | the target kind the snapshot was built for |
| `Projection` | `""` (workspace) or `"staged"` |
| `UnbornHead` | the base was the empty tree because `HEAD` names a branch with no commit (current-changes family only) |
| `GeneratedPathInterpretation` | `""` for a legacy authority, `generated-summary/v1` for every freshly built snapshot; not part of `Identity` |
| `BaseTree`, `CandidateTree` | full tree object IDs as Git printed them |
| `PathsDigest` | `digestPaths(Paths)` (3.4) |
| `IntendedUntracked` | canonical (sorted, unique) logical paths declared as intended new files; `[]` when none |
| `IntendedUntrackedProof` | side-band proof over those paths' candidate tree entries (3.4) |
| `LedgerIDs` | canonical (trimmed, sorted, unique) ledger IDs; `[]` after a build (the build always canonicalizes, giving a non-nil empty slice) |
| `Paths` | sorted logical paths that differ between the two trees; `[]` when none |
| `Identity` | content identity (3.4) |

`(*Snapshot).UnmarshalJSON(payload)`:

1. Decodes `payload` with a `json.Decoder` with `DisallowUnknownFields` into
   an alias type (so the method does not recurse). Errors are returned raw
   (for example `json: unknown field "extra"`).
2. Decodes once more: `io.EOF` is required. Another value →
   `multiple JSON values in snapshot`; any other error → that error (for
   example `invalid character 'x' looking for beginning of value`).
3. `validateGeneratedPathInterpretation`: only `""` and
   `generated-summary/v1` are accepted, else
   `unsupported generated path interpretation %q`.
4. Only then assigns the receiver: a refused payload leaves it unchanged.

Through `json.Unmarshal`, trailing data is rejected by `encoding/json` itself
before the method runs (`invalid character '{' after top-level value`), so
step 2 is reached only by direct calls or a streaming decoder.

### 3.4 Digests and identity

| Name | Bytes hashed |
|---|---|
| `digestPaths(paths)` | `lsh.paths/v1` NUL, then `<lp(p)>` per path in the given order |
| `hashCanonical(domain)` | `domain` NUL |
| empty intended-untracked proof | `lsh.intended-untracked/v1` NUL (equal to `hashCanonical("lsh.intended-untracked/v1")`) |
| intended-untracked proof (non-empty list) | `lsh.intended-untracked/v1` NUL, then per intended path in list order `<lp(path)><lp(entry)>` where `entry` is the complete `ls-tree -r -t -z` record of that path in the candidate tree including its trailing NUL |
| `intendedUntrackedInventoryDigest(paths)` | `<lp("lsh.intended-untracked-inventory/v1")>` (the domain is length-prefixed here, unlike the others), then `<lp(p)>` per path |
| `snapshotIdentityForProjection(kind, projection, base, candidate, pathsDigest, proof, intended, ledgerIDs)` | a domain line, then values, then `<lp(id)>` per ledger ID in the given order |

Identity domain line: `lsh.review-snapshot/base-workspace-overlay/v2` NUL
when `kind` is base-workspace-overlay (whatever the projection); else
`lsh.review-snapshot/v4` NUL when `projection == "staged"`; else
`lsh.review-snapshot/v3` NUL. Values: `<lp(kind)><lp(base)><lp(candidate)><lp(pathsDigest)>`,
or, when `projection == "staged"`,
`<lp(kind)><lp("staged")><lp(base)><lp(candidate)><lp(pathsDigest)>`.
`proof` and `intended` are accepted and ignored. A projection spelled
`"workspace"` hashes exactly like `""`.

- `snapshotIdentity(kind, base, candidate, digest, proof, intended, ledger)`
  = the same with projection `""` (dead code, see 6.5).
- `IdentityForComponents(kind, projection, base, candidate, digest)` = the
  same with no ledger IDs.

Frozen example (pinned by the contract test): kind current-changes,
projection `""`, base `a`×40, candidate `b`×40, paths digest
the SHA-256 of the single byte `d` (`sha256:18ac3e7343f016890c510e93f935261169d9e3f565436429830faf0934f4f8e4`),
no ledger → identity
`sha256:e4e5ea113b6ff8ee4207a54180322d92e157742aa47d79d8b41d20817a4e088e`.

### 3.5 Error types and sentinel errors

```go
var ErrGitCommandTimeout = errors.New("git command timed out")
var ErrGitOutputLimit = errors.New("git output exceeded deterministic byte limit")
var ErrGitInventoryDiagnostics = errors.New("git inventory produced diagnostics")
var ErrBareRepositoryHasNoWorkingTree = errors.New("review needs a working tree")
var errUnbornStagedCandidateEmpty = errors.New("unborn repository has no staged changes; stage the review candidate with git add")
var exactObjectPattern = regexp.MustCompile(`^[0-9a-fA-F]{40}(?:[0-9a-fA-F]{24})?$`) // SHA-1 or SHA-256 object ID, either case
const intendedUntrackedInventoryCommand = "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <runtime> --next-transition"
```

| Type (all pointer receivers) | Fields | `Error()` | Unwrap |
|---|---|---|---|
| `GitCommandTimeoutError` | `Args []string`, `Timeout time.Duration`, `Remote bool`, `Aggregate bool`, `Elapsed time.Duration`, `Cause error` | see below | `Unwrap() []error` → `[ErrGitCommandTimeout]` or `[ErrGitCommandTimeout, Cause]` |
| `GitCommandError` | `Args`, `ExitCode int`, `Remote bool`, `Cause error`, `Output string` | `git <Args joined by space> failed with exit code <ExitCode>`, plus `: <Output>` when `Output` is non-empty | `Unwrap() error` → `Cause` |
| `GitOutputLimitError` | `Args`, `Limit int`, `Actual int`, `Entries int` | `git <Args> output exceeds deterministic <Limit>-byte limit`, plus ` (<Entries> NUL-terminated entries)` when `Entries > 0` | → `ErrGitOutputLimit` |
| `GitProcessControlError` | `Args`, `Cause error` | `git <Args> subprocess start or process-tree control failed: <Cause>` (`%v`) | → `Cause` |
| `GitInventoryDiagnosticsError` | `Diagnostics string` | `git inventory produced diagnostics: <Diagnostics>` | → `ErrGitInventoryDiagnostics` |
| `BareRepositoryError` | `Path string` | ``review needs a working tree: <Path> is a bare repository, and a review candidate is a working-tree diff; run the same command again from a checkout, or point it at one with `--cwd <path-to-a-checkout>` `` (the backticks are part of the text; no trailing space) | → `ErrBareRepositoryHasNoWorkingTree` |
| `UntrackedScopeRefusalError` | `Cause error` | `Cause.Error()` (panics on nil `Cause`) | → `Cause` |
| `LocalGraftActiveError` | `Cause error` | `Cause.Error()` | → `Cause` |

`GitCommandTimeoutError.Error()`: scope word is `aggregate` when
`Aggregate`, else `remote` when `Remote`, else `local`. Text:
`git command timed out within <Timeout> <scope> budget`
(`time.Duration.String`), then `: git <Args joined>` when `Args` is
non-empty, then ` ran <Elapsed rounded to the millisecond> before cancellation`
when `Elapsed > 0`. Examples:
`git command timed out within 2s local budget`;
`git command timed out within 1s aggregate budget: git status ran 1.235s before cancellation`;
`git command timed out within 1s local budget ran 2ms before cancellation`
(no args, 1.5 ms rounded up).

`GitOutputLimitError.Actual` is the total number of bytes the stream
produced (0 only when nothing was measured); `Entries` counts NUL bytes in
the whole stream (stdout only; a stderr overflow always has 0).

`internal/cli` relies on: `errors.As` to `*GitCommandError` (reads
`ExitCode`, `Output`), `*GitCommandTimeoutError` (reads `Aggregate`),
`*GitProcessControlError` (calls `Error`), `*GitOutputLimitError` (reads
`Limit`, `Actual`), `*BareRepositoryError`. Keep all types distinguishable
by `errors.As`.

### 3.6 Git invocation shape

Every child is `git --no-replace-objects -C <repo> <args…>`: the program name
passed to `gitCommandContext` is `"git"` (resolved through `PATH` by
`exec`), `<repo>` is the string the caller passed (not cleaned), and
`<args…>` are the caller's arguments unchanged. `Cmd.Dir` is not set (the
child inherits the process working directory; `-C` does the selection).

Stdin: when the caller's `stdin` is nil, `Cmd.Stdin` stays nil (the child
reads `/dev/null`); a non-nil slice, even empty, becomes a
`bytes.Reader` over it.

Environment (`sanitizedGitEnvironmentForRun(environment, extra, isolate)`,
called with `os.Environ()` at call time). Names are compared after
`strings.ToUpper` of the part before the first `=` (an entry without `=` is
its own name). Order of kept entries is preserved; duplicates are kept.

- Ordinary (`isolate == false`): drop every entry whose name is one of
  `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_CEILING_DIRECTORIES`,
  `GIT_COMMON_DIR`, `GIT_DIR`, `GIT_DISCOVERY_ACROSS_FILESYSTEM`,
  `GIT_GRAFT_FILE`, `GIT_IMPLICIT_WORK_TREE`, `GIT_INDEX_FILE`,
  `GIT_INTERNAL_SUPER_PREFIX`, `GIT_ICASE_PATHSPECS`, `GIT_NAMESPACE`,
  `GIT_LITERAL_PATHSPECS`, `GIT_GLOB_PATHSPECS`, `GIT_NOGLOB_PATHSPECS`,
  `GIT_NO_REPLACE_OBJECTS`, `GIT_OBJECT_DIRECTORY`, `GIT_PREFIX`,
  `GIT_QUARANTINE_PATH`, `GIT_REPLACE_REF_BASE`, `GIT_SHALLOW_FILE`,
  `GIT_WORK_TREE`; every name starting with `GIT_TRACE`; and `LC_ALL`.
  Everything else stays (`HOME`, `GIT_CONFIG_*`, `GIT_SSH_COMMAND`,
  `GIT_ASKPASS`, `LANG`, `LC_CTYPE`, …).
- Isolated (`isolate == true`): keep only entries named `COMSPEC`, `PATH`,
  `PATHEXT`, `SYSTEMDRIVE`, `SYSTEMROOT`, `TEMP`, `TMP`, `TMPDIR`, `WINDIR`
  (any letter case, so `Path=` also stays). `HOME` and every `GIT_*` name
  are dropped.
- Then append `LC_ALL=C`, then the caller's `extra` entries in order. A later
  duplicate wins inside `exec`, so `extra` can override `LC_ALL` or re-add a
  stripped name such as `GIT_INDEX_FILE`.

Isolation does not set `GIT_CONFIG_NOSYSTEM`; callers that need a fully
isolated configuration pass it in `extra` (the immutable-tree view of
`frozen_candidate_context.go` does).

Example (ordinary) with environment `HOME=/h PATH=/bin GIT_DIR=/d
git_work_tree=/w GIT_TRACE=1 LC_ALL=fr_FR LANG=C.UTF-8 NOEQUALS` and extra
`GIT_INDEX_FILE=/tmp/i`: `HOME=/h PATH=/bin LANG=C.UTF-8 NOEQUALS LC_ALL=C
GIT_INDEX_FILE=/tmp/i`.

### 3.7 Limits and budgets

| Name | Kind | Value |
|---|---|---|
| `defaultGitOutputLimit` | untyped const | `8 << 20` (8 MiB) |
| `defaultGitInventoryLimit` | untyped const | `64 << 20` (64 MiB) |
| `defaultGitStderrLimit` | untyped const | `64 << 10` (64 KiB) |
| `LocalGitCommandTimeout` | `var time.Duration` | `120 * time.Second` |
| `RemoteGitCommandTimeout` | `var time.Duration` | `180 * time.Second` |
| `gitCommandWaitDelay` | `var time.Duration` | `time.Second` |
| `StagingCommandTimeoutFloor` | `var time.Duration` | `LocalGitCommandTimeout`, copied at package initialization (120 s); later changes to `LocalGitCommandTimeout` do not move it |
| `StagingCommandTimeoutPerTrackedPath` | `var time.Duration` | `25 * time.Millisecond` |
| `StagingCommandTimeoutCeiling` | `var time.Duration` | `10 * time.Minute` |
| `gitCommandContext` | `var func(ctx context.Context, name string, arg ...string) *exec.Cmd` | `exec.CommandContext` |
| `gitProcessTreeStarter` | `var func(command *exec.Cmd) (func() error, error)` | `startGitProcessTree` |

All of these are test seams; production never reassigns them. They are not
synchronized: tests that change them run serially.

`stagingCommandTimeout(trackedPaths)`: start from the floor; if
`trackedPaths × perPath` is larger, use it; then, when the ceiling is
positive and the budget exceeds it, use the ceiling (so a ceiling below the
floor wins; a ceiling of 0 disables clamping).

### 3.8 Build constraints

- `bench_fixture.go` starts with `//go:build bench_fixture` and is linked
  only into binaries built with `-tags bench_fixture`.
- `snapshot_temp_base_unix.go` and `git_process_unix.go` carry no
  `//go:build` line (`_unix` is not a file-name constraint); they use
  `syscall.Stat_t`, `SysProcAttr.Setpgid` and `syscall.Kill` and therefore
  compile only on Unix. `snapshot.go` and `git_identity_memo.go` carry none
  either. Like the rest of the package (T12 3.9) the unit builds only on
  Darwin. Keep it that way.

## 4. Behavior

### 4.1 Git runner family

All runners funnel into one engine,
`runGitCapturedRangeWithTimeout(ctx, repo, extraEnv, stdin, outputOffset, outputLimit, isolateConfig, rejectStderr, rejectOverflow, timeoutOverride, args...) ([]byte, int, error)`.

| Function | Signature | Engine parameters |
|---|---|---|
| `runGit` | `(ctx, repo string, extraEnv []string, stdin []byte, args ...string) ([]byte, error)` | 8 MiB limit, ordinary env, stderr allowed, overflow rejected, standard timeout; consults the identity memo (4.4) |
| `runGitInventory` | `(ctx, repo, args...)` | = `runGitInventoryWithEnv(ctx, repo, nil, args...)` |
| `runGitInventoryWithEnv` | `(ctx, repo, extraEnv, args...)` | 64 MiB limit, ordinary env, stdin nil, **any stderr byte refused**, overflow rejected |
| `runGitIsolated` | `(ctx, repo, extraEnv, stdin, args...)` | 8 MiB, **isolated env**, stderr allowed, overflow rejected |
| `runGitLimited` | `(ctx, repo, extraEnv, stdin, outputLimit int, args...)` | `outputLimit <= 0` → returns `(nil, &GitOutputLimitError{Args: copy, Limit: outputLimit})` without spawning anything (`Actual` 0); else caller's limit, **isolated env**, stderr allowed, overflow rejected |
| `runGitCaptured` | `(ctx, repo, extraEnv, stdin, outputLimit int, isolateConfig, rejectStderr bool, args...)` | as given, offset 0, overflow rejected, standard timeout; drops the byte count |
| `runGitCapturedRange` | `(…, outputOffset, outputLimit int, isolateConfig, rejectStderr, rejectOverflow bool, args...) ([]byte, int, error)` | as given, standard timeout |
| `runGitDiscardOutput` | `(ctx, repo, extraEnv, stdin, timeout time.Duration, args...) error` | 8 MiB buffers, ordinary env, stderr allowed, **overflow ignored**, `timeout` overrides the budget when positive |

Production callers always pass offset 0 (only the engine supports another).

Engine steps, in order:

1. If `ctx` carries an identity memo, `memo.invalidateFor(args)` now and
   again (deferred) when the engine returns (4.4).
2. `remote := len(args) > 0 && args[0] == "ls-remote"`.
3. Budget: `timeoutOverride` when positive; else `RemoteGitCommandTimeout`
   when remote; else `LocalGitCommandTimeout`. All read at call time.
4. `commandContext, cancel := context.WithTimeout(ctx, budget)`; `cancel`
   deferred.
5. `command := gitCommandContext(commandContext, "git", "--no-replace-objects", "-C", repo, args...)`;
   then `command.Cancel = nil` (exec's own context handling never signals
   the child), `command.WaitDelay = gitCommandWaitDelay`, `command.Env` per
   3.6, `command.Stdin` per 3.6.
6. `outputLimit <= 0` → 8 MiB. Stdout goes to a `boundedGitOutput{offset,
   limit: outputLimit}`, stderr to a `boundedGitOutput{limit: 64 KiB}`
   (4.2).
7. `started := time.Now()`; `release, startErr := gitProcessTreeStarter(command)`.
8. When `startErr == nil`: register `context.AfterFunc(commandContext, …)`
   that calls `release()` (error ignored) and then closes a `released`
   channel; call `command.Wait()`; then, if the after-func is successfully
   stopped (it had not started), call `release()` once more synchronously;
   otherwise block until `released` is closed. So `release` (a group-wide
   `SIGKILL`) runs after every started command, successful or not, and the
   engine never returns while the after-func is still running.
9. When the result is an error, `release` is non-nil and the process was
   never waited (`ProcessState == nil`, i.e. the starter returned a release
   together with an error): call `release()`.
10. When the result is an error, the process exists and was never waited:
    `command.Process.Kill()` then `command.Wait()` (reap).
11. `exec.ErrWaitDelay` while `commandContext.Err()` is nil is cleared to
    success: the leader exited normally but a descendant kept a pipe open
    past `WaitDelay`; the captured output is used and step 8 has already
    killed the descendant.
12. Overflow (`gitOutputOverflow`, only when `rejectOverflow`): stdout
    overflow first, then stderr; one → that `*GitOutputLimitError`; two →
    `errors.Join(stdoutErr, stderrErr)`; none → nil. The stdout error
    carries the caller's limit, `Actual` = stream total, `Entries` = NUL
    count; the stderr one the 64 KiB limit, its total, no entries.
13. Error classification when the wait/start result is an error (first
    match wins), each joined with the overflow error
    (`errors.Join(err, overflow)`) when there is one:
    1. `commandContext.Err() != nil` → `&GitCommandTimeoutError{Args: copy,
       Timeout: budget, Remote: remote, Aggregate: ctx.Err() != nil,
       Elapsed: time.Since(started), Cause: ctx.Err() when aggregate else
       commandContext.Err()}`. This wins over a start failure too (a context
       already done makes `exec` refuse to start; that is reported as an
       aggregate timeout, with `Cause` `context.Canceled` or
       `context.DeadlineExceeded`). The original wait error is dropped.
    2. `startErr != nil` → `&GitProcessControlError{Args: copy, Cause: startErr}`.
    3. Otherwise `&GitCommandError{Args: copy, ExitCode: exitErr.ExitCode()
       when the error is an *exec.ExitError else -1, Remote: remote, Cause:
       the wait error, Output: strings.TrimSpace(captured stderr)}`.
    The output slice is nil and the count 0 for every error.
14. On success: an overflow error → returned alone (nil output); else when
    `rejectStderr` and any stderr byte was captured →
    `&GitInventoryDiagnosticsError{Diagnostics: strings.TrimSpace(stderr)}`;
    else `(retained stdout bytes, total stdout bytes, nil)`. Empty stdout
    yields a nil slice.

Timing facts that follow: `Aggregate` is true whenever the caller's context
is done (cancelled or past its own deadline) by the time classification
runs; `Timeout` always reports the per-command budget, never the caller's
deadline; a child that exits 0 before the budget fires succeeds even if the
context expires right after.

### 4.2 `boundedGitOutput`

```go
type boundedGitOutput struct {
	buffer   bytes.Buffer
	offset   int
	limit    int
	exceeded bool
	total    int
	entries  int
}
```

`Write(payload)` always returns `(len(payload), nil)` (the child is drained,
never sees a write error). It adds the length to `total` and the number of
NUL bytes in the payload to `entries`; ignores bytes whose stream position is
below `offset`; appends the rest to `buffer` up to `limit` retained bytes in
total; sets `exceeded` when any byte past `offset` could not be retained.
Exactly `limit` bytes do not set `exceeded`; an empty write changes nothing.
`Bytes()` returns the buffer's bytes (nil when nothing was retained).

Example: offset 3, limit 4, writes `ab`, `cd\0efgh`, `ij\0` → retained
`d\0ef`, total 12, entries 2, exceeded.

`joinGitOutputOverflow(err, overflow)`: `err` when `overflow` is nil, else
`errors.Join(err, overflow)`.

### 4.3 Process tree (`git_process_unix.go`)

`startGitProcessTree(command *exec.Cmd) (func() error, error)`:

1. Replaces `command.SysProcAttr` with `&syscall.SysProcAttr{Setpgid: true}`
   (any previous attributes, such as `Setsid`, are discarded): the child
   becomes leader of a new process group whose ID is its PID, and every
   descendant that does not leave the group stays in it.
2. `command.Start()`; error → `(nil, err)` (no release function).
3. Returns `release = func() error { return syscall.Kill(-pid, syscall.SIGKILL) }`
   with the leader's PID captured at call time of `release`
   (`command.Process.Pid`). The release sends `SIGKILL` to the whole group,
   with no grace signal. It may be called any number of times; once the
   group is empty it returns `ESRCH` (callers ignore the result).

Kill and reap order for a command that outlives its budget: at the deadline
the engine's after-func sends the group `SIGKILL`; `exec`'s own watcher sends
nothing (its `Cancel` is nil) but starts the `WaitDelay` timer; `Wait`
returns once the leader is reaped and the pipes are drained (descendants in
the group died with it). If a descendant escaped the group and still holds a
pipe, `exec` kills the leader after `WaitDelay` and closes the pipes, and
`Wait` returns. The engine then waits for its after-func to finish and
classifies the timeout. A descendant that escaped the group (`setsid`) is not
killed.

### 4.4 Identity memo (`git_identity_memo.go`)

```go
type gitIdentityMemo struct {
	mu      sync.Mutex
	answers map[string][]byte
}
type gitIdentityMemoKey struct{}
```

- `WithGitIdentityMemo(ctx)`: when `ctx` already carries a memo under
  `gitIdentityMemoKey{}`, returns `ctx` itself (same value); otherwise
  `context.WithValue(ctx, gitIdentityMemoKey{}, &gitIdentityMemo{answers: map[string][]byte{}})`.
  Lifetime: the context. There is no package-level memo; a context without
  one never caches. `internal/cli` installs one at the entry of every review
  command it runs (the files listed in 6.1) and the guard signal handler.
- `gitIdentityMemoFrom(ctx)` returns the memo or nil.
- Key (`gitIdentityProbeKey(repo, args)`): non-empty only when `args[0] ==
  "rev-parse"` and the remaining arguments joined by one space are exactly
  `--show-toplevel`, `--show-toplevel --git-common-dir --git-dir` or
  `--show-object-format`. Then `filepath.Abs(repo)` (error → no key) and the
  key is `filepath.Clean(abs)` NUL `args joined by NUL` NUL `the ordinary
  sanitized environment (3.6) of os.Environ() with no extra, joined by NUL`.
  So two spellings of one directory that clean to the same path share a
  key; a change in any variable Git would receive changes the key, while a
  change in a stripped variable (`GIT_DIR`, `GIT_TRACE…`, `LC_ALL`) does not.
  Symlinked spellings are different keys.
- Use: only `runGit`, and only when `extraEnv == nil` and `stdin == nil`
  (an empty non-nil slice bypasses it). A hit returns a copy of the stored
  bytes without spawning. A miss runs the engine and stores a copy of the
  output only on success. Failures are never stored. `rev-parse --git-dir`
  and `rev-parse --git-common-dir` alone are not memoized.
- Invalidation (`invalidateFor(args)`): when `args[0]` is one of `init`,
  `clone`, `worktree`, `submodule`, `config`, `clean`, `checkout`,
  `switch`, `reset`, `restore`, `rm`, `mv`, every stored answer is cleared,
  before the command runs and again after it returns. Every runner of 4.1
  does this (not only `runGit`). Only `args[0]` is inspected, so a command
  preceded by global options (`-c …`) does not invalidate.
- `load` and `store` hold the mutex and copy the bytes in and out; the memo
  is safe for concurrent use.

### 4.5 Repository resolution

`canonicalRepositoryPath(path)`: `filepath.Abs`, `filepath.EvalSymlinks`
(errors raw, so a missing path gives an `fs.ErrNotExist` error),
`filepath.Clean`.

`resolveGitDirectory(ctx, repo, selector)`:

1. `selector` must be `--show-toplevel`, `--git-common-dir` or `--git-dir`,
   else `unsupported Git directory selector %q` (no Git run).
2. `runGit(ctx, repo, nil, nil, "rev-parse", selector)`. On error:
   `--show-toplevel` → `bareRepositoryFailure(ctx, repo, err)`; others →
   raw.
3. `canonicalGitDirectory(repo, output)`.

`bareRepositoryFailure(ctx, repo, err)`: nil `err` → nil; runs `rev-parse
--is-bare-repository`; when that succeeds and its trimmed output is exactly
`true` → `&BareRepositoryError{Path: repo}` (the path as passed); otherwise
the original `err` unchanged.

`canonicalGitDirectory(repo, output)`:

1. Empty output or any NUL → `Git directory output is empty or contains NUL`.
2. Strip one trailing `\n`, and after it one `\r`. The rest must be
   non-empty, contain no CR or LF, not be blank and not start with `--`,
   else `Git directory output is not exactly one valid path record`.
3. `root := canonicalRepositoryPath(repo)` (error raw).
4. A relative record is joined to `root`; if `filepath.Rel(root, joined)`
   fails, is `..`, starts with `../` or is absolute →
   `relative Git directory escapes the repository root`.
5. `canonicalRepositoryPath` of the directory (error raw); `os.Stat` error
   or not a directory → `Git directory output is not a directory`.
6. Returns the cleaned canonical path.

`SnapshotBuilder.ResolveRepositoryRoot(ctx)`: blank `Repo` (after
`TrimSpace`) → `snapshot repository path is required`;
`canonicalRepositoryPath(Repo)`; `resolveGitDirectory(abs, "--show-toplevel")`;
`pathidentity.Contains(root, abs)` false → `resolved repository root does
not contain the requested path`. Returns the canonical root. Any directory
inside the worktree is accepted.

`SnapshotBuilder.repositoryRoot(ctx)`: `ResolveRepositoryRoot`, then
`abs := canonicalRepositoryPath(Repo)`; unless
`pathidentity.SameDirectory(root, abs)` → `snapshot repo %s is not the
repository root %s` (abs, root). Returns the root. Every builder operation
below except the inventory functions requires `Repo` to be the root itself;
it then replaces `Repo` with that canonical root on its local copy.

### 4.6 Building a snapshot

`SnapshotBuilder` is `struct { Repo string; unbornHead bool }` (value
receivers except `buildCurrentChanges`, which sets `unbornHead` on the
caller's local copy).

`Build(ctx, target)`:

1. When `Kind` is base-diff, `Projection` staged and `IntendedUntracked` is
   non-empty → `staged projection does not accept intended-untracked paths`
   (before any Git call, even with an empty `Repo`).
2. `build(ctx, CanonicalTarget(target), false)`.

`BuildStagedWorkspaceOverlayRecovery(ctx, target)`: requires kind
base-workspace-overlay, projection staged, `IntendedUntracked` non-nil and
empty, and no ledger IDs, else `staged workspace-overlay recovery requires an
explicit empty intended_untracked list and no ledger IDs`; then
`build(ctx, target, true)`.

`BuildStoredSnapshot(ctx, target)`: starts the status phase
`StatusPhaseSnapshotConstruction` (`StartStatusPhase`, stopped on return);
overlay with staged projection → the recovery builder; else `Build`.

`build(ctx, target, allowStagedIntended)`, in order:

1. `repositoryRoot` (4.5); error raw.
2. `canonicalProjection(target.Projection)`.
3. Staged is accepted only for current-changes, base-diff and fix-diff, and
   for base-workspace-overlay when `allowStagedIntended`; else `staged
   projection is only supported for current-changes, base-diff, and fix-diff
   targets`.
4. `canonicalStrings(target.LedgerIDs, "ledger id")` (4.11) for every kind.
5. Per kind:

| Kind | Checks (in order, exact texts) | Trees |
|---|---|---|
| current-changes | nil list → `current-changes requires an explicit intended_untracked list`; `canonicalPaths`; staged with paths → `staged projection does not accept intended-untracked paths` | base, candidate and proof from `buildCurrentChanges(intended, allowStagedIntended, projection)` |
| base-diff | blank `BaseRef` → `base-diff requires base_ref`; contains `..` → `base-diff base_ref must be one revision, not a range`; `canonicalPaths` (nil accepted → `[]`); staged with paths → the staged refusal | base = `resolveTree(BaseRef)`; staged (unreachable through `Build`, see 9): candidate = `HEAD` tree and the proof over it; workspace: candidate and proof from `buildHeadWithIntended(intended)` |
| base-workspace-overlay | blank or `..` `BaseRef` → `base-workspace-overlay requires one base_ref revision`; (staged without recovery) or nil list → `base-workspace-overlay requires workspace projection and explicit intended_untracked`; `canonicalPaths` | base = `resolveTree(BaseRef)`; candidate and proof from `buildCurrentChanges` (its base discarded) |
| commit-range | — | `resolveExactRevision(Revision)`; proof = `hashCanonical("lsh.intended-untracked/v1")`; `IntendedUntracked` of the target is ignored and the snapshot gets `[]` |
| fix-diff | blank `BaseRef` or no ledger IDs → `fix-diff requires base_ref and ledger_ids`; nil list → `fix-diff requires an explicit intended_untracked list`; `canonicalPaths`; staged with paths → the staged refusal | candidate and proof from `buildCurrentChanges(intended, false, projection)` first, then base = `resolveTree(BaseRef)` |
| other | `unsupported target kind %q` | |

6. Blank base tree → `base tree empty after resolving target <kind>; review
   the repository state and rerun with a valid base_ref`; blank candidate →
   `candidate tree empty after building target <kind>; the working tree or
   staged index may be corrupted` (defensive; `%s` of the kind).
7. `paths := changedPaths(base, candidate)`; `PathsDigest := digestPaths`;
   identity per 3.4 with the canonical projection and ledger IDs.
8. Returns the snapshot with `GeneratedPathInterpretation` =
   `generated-summary/v1`, `UnbornHead` from step 5, and the canonical lists.

`resolveTree(rev)`: `rev-parse --verify <TrimSpace(rev)>^{tree}` via
`runGit`; trimmed output.

`changedPaths(base, candidate)`: `diff-tree --no-commit-id --name-only -r -z
--no-renames --ignore-submodules=none <base> <candidate>` via `runGit`; each
non-empty NUL record through `normalizeLogicalPath` (error raw); sorted;
non-nil (`[]` when nothing differs).

#### 4.6.1 `buildCurrentChanges(intended, allowStagedIntended, projection)` (pointer receiver)

1. `resolveCurrentChangesBase` → base tree and unborn flag; sets
   `builder.unbornHead`.
2. `rev-parse --git-path index` (`runGit`); error → `locate real index: %w`.
   Trimmed; a relative answer is joined to `Repo`.
3. `readSnapshotIndex(indexPath)`: open, `Stat`, `ReadAll`, `Stat`; sizes,
   modification times and the byte count must agree, else `real index
   changed while being copied`. A missing index (`os.ErrNotExist`) is
   remembered; any other error → `read real index: %w`.
4. With intended paths: `ls-files --cached -z --` through the inventory
   runner; a tracked intended path → `intended-untracked path %q is already
   tracked` unless `allowStagedIntended` (then it is counted); some but not
   all staged → `intended-untracked paths must be either all untracked or
   all staged`.
5. When none was staged: `rejectIgnoredIntended(intended)`.
6. Every intended path is `os.Lstat`ed below `Repo`: error →
   `intended-untracked path %q: %w`; a directory → `intended-untracked path
   %q must name a file or symlink, not a directory`.
7. Scratch index: `createSnapshotIndex(filepath.Dir(indexPath))` (4.7); the
   returned file is closed at once, its name used, and the cleanup deferred.
   Extra environment for every scratch command: `GIT_INDEX_FILE=<name>`.
8. Missing real index: remove the scratch file, then `read-tree --empty`.
   Otherwise write the real index bytes over the scratch file
   (`os.WriteFile`, `0600` for a new file) and set its access and
   modification times to the real index's modification time (keeps Git's
   racily-clean detection honest).
9. `ls-files --cached -z` with the scratch environment, inventory runner.
10. Workspace projection only: when that listing is non-empty,
    `runGitDiscardOutput(scratch env, stagingCommandTimeout(number of NUL
    bytes in the listing), "add", "-u", "--", ".")`; then, with intended
    paths, `addIntendedPathspecs`.
11. `write-tree` with the scratch environment; trimmed output is the
    candidate.
12. Unborn, staged and candidate equal to the base (empty tree) →
    `errUnbornStagedCandidateEmpty`.
13. `allowStagedIntended` with a workspace projection (unreachable today):
    `diff --cached --quiet <candidate> --` against the real index; any error
    → `staged tree does not exactly match the complete reviewed candidate`.
14. Proof: `untrackedProof(candidate, intended)`.

The real index is never written. Git does write blob and tree objects into
the repository object store (`add`, `write-tree`).

#### 4.6.2 `resolveCurrentChangesBase(projection)` (projection unused)

1. `resolveTree("HEAD")` succeeds → `(tree, false, nil)`.
2. `symbolic-ref --quiet HEAD` fails → the `HEAD` error.
3. The trimmed ref must start with `refs/heads/` and name a branch, else the
   `HEAD` error.
4. `show-ref --verify --quiet -- <ref>`: success (the branch exists, so the
   failure was real) → the `HEAD` error; a `*GitCommandError` with exit code
   1 → unborn; any other error → that error.
5. Unborn: `emptyTree()` = `mktree` with empty (non-nil) stdin → `(empty
   tree, true, nil)`.

#### 4.6.3 `buildHeadWithIntended(intended)` (base-diff, workspace)

1. With intended paths: `listTreeEntries(HEAD)`; count intended paths
   present (directory entries count too, `-t`). A count other than 0 or all
   → `intended-untracked paths must transition into HEAD all-or-none`.
2. Count 0 → `rejectIgnoredIntended`.
3. `resolveGitDirectory("--git-dir")`; `createSnapshotIndex(gitDir)`; close;
   `GIT_INDEX_FILE` scratch env; `read-tree HEAD`; when paths exist and none
   is in `HEAD`, `addIntendedPathspecs`; `write-tree` → candidate; proof
   over the candidate.

#### 4.6.4 `resolveExactRevision(revision)`

1. Trimmed; empty or containing `...` → `commit-range requires one exact
   commit or A..B range`.
2. `rejectActiveLocalGraft` (before any parsing of the value).
3. Contains `..`: split on `..` must give two parts that both match
   `exactObjectPattern`, else `commit-range endpoints must be full
   hexadecimal commit IDs`; base = tree of the first, candidate = tree of
   the second (no ancestry check).
4. Otherwise it must match `exactObjectPattern`, else `commit-range revision
   must be a full hexadecimal commit ID`; `rev-parse --verify
   <rev>^{commit}`; candidate = its tree; `rev-list --parents -n 1
   <commit>`: with a parent, base = the first parent's tree; a root commit
   gets the empty tree from `mktree` with empty stdin.

`rejectActiveLocalGraft`: `resolveGitDirectory("--git-common-dir")`; reads
`<common>/info/grafts`; missing → nil; other read error → `read
repository-local Git graft file %s: %w`; content with an effective line →
`&LocalGraftActiveError{Cause: …}` whose text is
``repository-local Git graft file <path> is active; it can substitute an
arbitrary parent for a commit's true one, so an exact-revision snapshot
cannot be trusted while it exists -- remove it (`rm <path>`) or delete its
offending lines before deriving one``. `activeGraftFileContent`: split on
`\n`, strip one `\r`, trim; blank lines and lines starting with `#` are
ignored; any other line is effective.

#### 4.6.5 Intended-path helpers

- `rejectIgnoredIntended(intended)`: empty → nil. Stdin = every path
  followed by one NUL; `check-ignore -z --stdin --no-index` via `runGit`.
  Exit code 1 (`*GitCommandError`) → nil; other error → raw. The first path
  in canonical order present in the NUL-separated output →
  `intended-untracked path %q is ignored`.
- `addIntendedPathspecs(ctx, repo, env, intended)`: empty → nil, no Git.
  Else `add --pathspec-from-file=- --pathspec-file-nul` via `runGit` with
  `env` and stdin `nulJoinedPathspecs(intended)`. Paths never travel in
  argv.
- `literalPathspec(p)` = `:(literal)` + p; `literalPathspecs` maps a slice
  (non-nil result); `nulJoinedPathspecs` joins the literal pathspecs with
  NUL separators and no trailing NUL (nil for an empty list).
- `untrackedProof(candidate, intended)`: 3.4. A path missing from the
  candidate tree → `intended-untracked path %q is absent from candidate
  tree`. No Git call for an empty list.
- `listTreeEntries(ctx, repo, tree)`: `ls-tree -r -t -z <tree>` via the
  inventory runner, then `parseTreeEntries`.
- `parseTreeEntries(output)`: non-empty output not ending in NUL →
  `unexpected unterminated tree entry`; each non-empty record must contain a
  tab, else `unexpected tree entry %q`; map key = text after the first tab;
  value = the record plus its NUL. Empty output → empty non-nil map.
- `nulSeparatedPathSet(output)`: set of the non-empty NUL-separated records.

### 4.7 Scratch index location

`snapshotTempBaseSafe(path)` (`snapshot_temp_base_unix.go`) walks from
`path` up to the root, inclusive. Each component must: `os.Lstat` without
error, be a directory (a symlink is not), not be refused by `rarPathUnsafe`
(a symlink), be owned by UID 0 or the effective UID, and either have no
group/other write bit (`perm & 0o022 == 0`) or have the sticky bit. Any
failure → false; reaching the root → true. A missing path is false.

`createSnapshotIndex(gitDir) (*os.File, func(), error)`:

1. `base := filepath.Abs(os.TempDir())` (follows `$TMPDIR`, not resolved).
   When that succeeds and `snapshotTempBaseSafe(base)`:
   1. `os.MkdirTemp(base, ".lsh-review-index-*")` (mode `0700`); on failure
      fall through to step 2 silently.
   2. `validatePrivateRARDirectory(directory)` then
      `createPrivateRARTempFile(directory)` (unit T14: a new `0600` regular
      file `.rar-<32 lowercase hex>` opened `O_EXCL|O_NOFOLLOW`). Success →
      the file and cleanup `os.RemoveAll(directory)` (errors ignored; it
      also removes Git's `<file>.lock` if left).
   3. Failure → `os.Remove(directory)`; if that fails → `errors.Join(cause,
      removeErr)` with no fallback; else fall through.
2. Fallback: `os.CreateTemp(gitDir, ".lsh-review-index-*")` (`0600`, the
   `*` replaced by random digits); error raw; cleanup `os.Remove(file)`
   (errors ignored).

On macOS the default `$TMPDIR` (`/var/folders/…`) has the symlink `/var` as
an ancestor, so ordinary runs use the fallback in the Git directory; a
resolved `$TMPDIR` qualifies. The scratch file and directory are always
removed by the deferred cleanup, also when a later Git step fails.

### 4.8 Validation of an existing snapshot

`ValidateEvidence(ctx, snapshot)`:

1. `validateGeneratedPathInterpretation`.
2. `repositoryRoot`.
3. `changedPaths(base, candidate)`, `untrackedProof(candidate, snapshot.IntendedUntracked)`,
   `digestPaths`, `canonicalProjection(snapshot.Projection)`, identity with
   the snapshot's own kind and ledger IDs.
4. Any difference in paths, digest, proof or identity → `snapshot paths,
   digests, or identity do not match Git tree evidence`.

`BuildCorrectedCandidate(ctx, initial, correction)`:

1. `correction` must be fix-diff, have `initial`'s projection, its base must
   equal `initial`'s candidate, its candidate must differ from its base, and
   its intended list must equal `initial`'s; else `corrected candidate
   requires an exact fix over the reviewed snapshot`.
2. `ValidateEvidence(initial)`, `ValidateEvidence(correction)`,
   `repositoryRoot`.
3. Result = `initial` with `UnbornHead`, `CandidateTree` and
   `IntendedUntrackedProof` from `correction`, `Paths` =
   `changedPaths(initial.BaseTree, correction.CandidateTree)`, its digest,
   and the identity recomputed with `initial`'s kind, projection and ledger
   IDs. `ValidateEvidence(result)`; returned.

`ValidateLiveSnapshot(ctx, expected)`:

1. `ValidateEvidence` error → `validate frozen snapshot Git evidence: %w`.
2. Target: kind, projection, a non-nil copy of the intended list, a copy of
   the ledger IDs; base-diff, overlay and fix-diff get `BaseRef =
   expected.BaseTree`; current-changes none; other kinds → `unsupported live
   snapshot target kind %q`.
3. `BuildStoredSnapshot` error → `rebuild live snapshot target: %w`.
4. The rebuilt `GeneratedPathInterpretation` is replaced by `expected`'s.
   `UnbornHead` differs or `snapshotsEqual` (unit T12, `store.go`) is false
   → `live repository snapshot no longer matches frozen target: expected
   <expected identity>, got <live identity>`.

`rebuildCurrentSnapshotEvidence(ctx, repo, snapshot)`: blank `repo` →
`repository evidence is required for invalidation`; current-changes (no
base ref), base-diff and overlay (`BaseRef = BaseTree`) only, else
`invalidation supports only live current-changes or base-diff snapshots`;
intended list copied (nil becomes `[]`), ledger IDs not copied;
`BuildStoredSnapshot` with `SnapshotBuilder{Repo: repo}` (error raw);
interpretation carried over; `snapshotsEqual` false → `live repository
snapshot no longer matches the reviewing authority: expected %s, got %s`.
`UnbornHead` is not compared here.

`RebuildCommittedBaseDiffCorrectionCandidate(ctx, repo, state CompactState)`:

1. `state.Validate()` → `validate committed correction authority: %w`.
2. Eligible only when `state.State == StateCorrectionRequired`,
   `ProposedCorrectionLines != nil`, `!CorrectionAttemptConsumed()` and the
   initial snapshot is base-diff, else `committed correction reconstruction
   is not eligible`.
3. `WorktreeClean` (error raw); dirty → `committed correction reconstruction
   requires a clean worktree`.
4. `canonicalProjection(initial.Projection)`; `live := BuildStoredSnapshot(base-diff,
   that projection, BaseRef initial.BaseTree, intended copy)` (error raw).
5. `ValidateEvidence(live)` → `validate rebuilt committed correction: %w`.
6. `UnbornHead`, `BaseTree`, `Projection`, intended list and proof must
   equal the initial snapshot's, else `committed correction reconstruction
   does not match frozen authority`.
7. `admitCorrectionScope(live.Paths, state.GenesisPaths)` (unit T4) →
   `committed correction exceeds frozen genesis paths: %w`.
8. `fix := Build(fix-diff, projection, BaseRef state.CurrentSnapshot.CandidateTree,
   intended (non-nil copy), ledger state.FixFindingIDs)` → `rebuild
   committed correction delta: %w`.
9. `fix.CandidateTree != live.CandidateTree` → `%w: rebuilt committed
   correction candidate changed while measuring` wrapping
   `ErrConcurrentUpdate`.
10. `compactCorrectionRemainingBudget(state)` → `derive rebuilt committed
    correction remaining budget: %w`; `ChangedLines(fix)` (unit T4) →
    `measure rebuilt committed correction: %w`; above the budget →
    `rebuild committed correction: %w` wrapping
    `&CorrectionBudgetExceededError{Actual, Remaining}`.
11. Returns `live` (the base-diff snapshot, not the fix).

### 4.9 Causality of a finding location

`CandidateLocationSupportsCausality(ctx, snapshot, location, causality)`:
`ValidateEvidence` (error → `(false, false, err)`); `parseFindingLocation`
(unit T1; error returned); then `candidateFindingSupportsCausality` with
`Repo` as given (not replaced by the root).

`candidateFindingSupportsCausality(snapshot, finding, causality)` returns
`(supported, degraded, err)`:

1. Path not in `snapshot.Paths`, or `findingLocationHasPositiveLines` false
   → `(false, false, nil)`.
2. `CausalBehaviorActivated`: `ls-tree -z <candidate> -- :(literal)<path>`;
   error or empty → `(false, false, err)`; then `show <candidate>:<path>`;
   line count = number of `\n`, plus one when the content is non-empty and
   does not end with `\n`; `EndLine <= count` → `(true, false, nil)`, else
   `(false, false, nil)`.
3. Causalities other than introduced and worsened → `(false, false, nil)`.
4. `diff --unified=0 --no-renames --no-ext-diff --no-textconv <base>
   <candidate> -- :(literal)<path>`; hunk headers
   `^@@ -a(,b)? +c(,d)? @@` (multi-line mode). No hunk and a whole line
   starting `Binary files ` and ending ` differ` (after trimming `\r`) →
   `(false, true, nil)`. A hunk on the new side with count `d` (default 1)
   supports the finding when `d > 0` and `c <= StartLine` and `EndLine <
   c + d` → `(true, false, nil)`. No hunk and blank output → `(false, true,
   nil)`. Otherwise `(false, false, nil)`.

`diffReportsBinaryContent(output)` is the whole-line binary marker test
above.

### 4.10 Diff statistics

`DiffStats(ctx, snapshot) ([]DiffStat, error)`:

1. `repositoryRoot`; `isolatedImmutableTreeGit(ctx, root)` (unit T8,
   `frozen_candidate_context.go`) gives an isolation environment and a
   cleanup (deferred; its error ignored).
2. `diff --numstat -z --no-renames --no-ext-diff --no-textconv
   --ignore-submodules=none <base> <candidate> --` through
   `runGitIsolated` with that environment. Each non-empty NUL record splits
   on tab into exactly 3 fields, else `unexpected immutable diff stat %q`;
   path through `normalizeLogicalPath`; duplicate → `duplicate immutable
   diff stat path %q`; `-`/`-` → `Binary`; else additions and deletions
   parsed (`parse additions for %q: %w`, `parse deletions for %q: %w`);
   `Generated` = `isGeneratedGoldenPath`.
3. `diff --raw -z --no-ext-diff --no-textconv --no-renames
   --ignore-submodules=none <base> <candidate> --` (same runner and
   environment) → `parseRawDiffModes`.
4. For each `snapshot.Paths` entry, in order: missing numstat → `immutable
   snapshot path %q is missing from tree diff stats`; missing raw → `…is
   missing from raw tree diff`; `OldMode`/`NewMode` from the raw record;
   `ModeOnly` = same object IDs and different modes.
5. Either map larger than the path list → `immutable tree diff contains
   paths outside the review snapshot`.

`parseRawDiffModes(payload) (map[string]rawDiffModes, error)` with
`rawDiffModes{status CandidatePathStatus; oldMode, newMode, oldObject,
newObject string}`: records split on NUL; empty records skipped; a header
must have exactly 5 whitespace fields, a 7-byte first field starting with
`:`, and a following non-empty path record, else `unexpected immutable raw
diff record %q`; the status must be one byte among `A`, `D`, `M`, `T`, else
`unexpected immutable raw diff status %q`; both modes must pass
`validRawGitMode` (exactly six octal digits), else `unexpected immutable raw
diff modes %q and %q`; path through `normalizeLogicalPath`; duplicate →
`duplicate immutable raw diff path %q`.

`isGeneratedGoldenPath(p)`: with `/` prepended to `p` (after
`filepath.ToSlash` and removing one leading `./`), true when it contains
`/testdata/golden/` and ends in `.golden`.

### 4.11 Canonical lists

- `canonicalPaths(values)`: each through `normalizeLogicalPath` (error raw);
  sorted; a duplicate → `duplicate intended-untracked path %q` (used for
  every path list, whatever its role). Nil input → empty non-nil slice.
- `canonicalStrings(values, label)`: each `TrimSpace`d; empty or containing
  NUL → `<label> must be non-empty`; sorted; duplicate → `duplicate <label>
  %q`. Nil → empty non-nil slice.
- `pathsAreSubset(paths, genesis)`: `paths` must already be canonical, else
  `snapshot paths must be canonical`; `genesis` too, else `genesis snapshot
  paths must be canonical`; each path outside `genesis` → `correction path
  %q is outside immutable genesis scope`.

### 4.12 Workspace inventory and state probes

- `DiscoverUnignoredUntracked(ctx)`: `ResolveRepositoryRoot` (any directory
  inside); `ls-files --others --exclude-standard -z` at the root via
  `runGit`. Records ending in `/` are nested repositories Git refused to
  enter; others are paths. With nested repositories,
  `excludeRegisteredNestedWorktrees`. Then `canonicalPaths`; its error is
  wrapped as `&UntrackedScopeRefusalError{Cause: err}`.
- `excludeRegisteredNestedWorktrees(ctx, root, nested)`:
  `linkedWorktreeDirectories` (`worktree list --porcelain`; every line
  `worktree <path>` with a non-empty path); each nested record without its
  trailing `/` must be a logical path, else
  `&UntrackedScopeRefusalError{Cause: "untracked nested repository directory
  %q is not addressable as review scope: %w; add it to .gitignore or move it
  outside this repository"}`; it is excluded when
  `pathidentity.SameDirectory(root/path, registered)` holds for a registered
  worktree; otherwise `&UntrackedScopeRefusalError{Cause: "untracked
  directory %q holds another Git repository that is not a linked worktree of
  this one, so it cannot enter the review candidate: add it to .gitignore,
  move it outside this repository, or register it as a linked worktree"}`.
  (Listing worktrees clears the identity memo, 4.4.)
- `IntendedUntrackedInventory(ctx)`: status phase snapshot construction;
  `DiscoverUnignoredUntracked`; returns paths and
  `intendedUntrackedInventoryDigest(paths)`.
- `ValidateIntendedUntrackedSelection(ctx, expectedDigest, selected)`:
  inventory; digest mismatch → ``untracked inventory changed; rerun `<intendedUntrackedInventoryCommand>` before selecting paths``;
  `canonicalPaths(selected)`; a path not in the inventory →
  ``intended-untracked path %q is not in the current eligible inventory; rerun `<intendedUntrackedInventoryCommand>` ``
  (no trailing space after the closing backtick); returns the canonical
  selection.
- `StillUntracked(ctx, declared)`: empty → `[]string{}` with no Git call;
  `ResolveRepositoryRoot`; `ls-files --cached -z --` (inventory runner);
  returns the declared entries not tracked, in their given order, not
  canonicalized.
- `HasDirtyTrackedChanges(ctx)`: `ResolveRepositoryRoot`; `diff
  --name-only -z HEAD --`; true when the output is non-empty.
- `WorktreeClean(ctx)`: `ResolveRepositoryRoot`; `status --porcelain=v1 -z
  --untracked-files=all`; true when empty.

### 4.13 Complete list of Git commands

All run as in 3.6 with `<repo>` the builder's (root) directory unless
stated. "scratch" = extra env `GIT_INDEX_FILE=<scratch index>`.

| Arguments | Runner | Extra env | Stdin | Site |
|---|---|---|---|---|
| `rev-parse --show-toplevel` / `--git-dir` / `--git-common-dir` | `runGit` | — | — | `resolveGitDirectory` |
| `rev-parse --is-bare-repository` | `runGit` | — | — | `bareRepositoryFailure` |
| `rev-parse --verify <rev>^{tree}` | `runGit` | — | — | `resolveTree` |
| `rev-parse --verify <rev>^{commit}` | `runGit` | — | — | exact revision |
| `rev-list --parents -n 1 <commit>` | `runGit` | — | — | exact revision |
| `mktree` | `runGit` | — | empty | empty tree |
| `symbolic-ref --quiet HEAD` | `runGit` | — | — | unborn detection |
| `show-ref --verify --quiet -- <ref>` | `runGit` | — | — | unborn detection |
| `rev-parse --git-path index` | `runGit` | — | — | current changes |
| `ls-files --cached -z --` | inventory | — | — | current changes, `StillUntracked` |
| `read-tree --empty` / `read-tree HEAD` | `runGit` | scratch | — | scratch index |
| `ls-files --cached -z` | inventory | scratch | — | current changes |
| `add -u -- .` | `runGitDiscardOutput`, staging budget | scratch | — | workspace projection |
| `add --pathspec-from-file=- --pathspec-file-nul` | `runGit` | scratch | NUL-joined literal pathspecs | intended paths |
| `write-tree` | `runGit` | scratch | — | candidate tree |
| `diff --cached --quiet <tree> --` | `runGit` | — | — | recovery check (unreachable) |
| `check-ignore -z --stdin --no-index` | `runGit` | — | NUL-terminated paths | ignored intended paths |
| `ls-tree -r -t -z <tree>` | inventory | — | — | tree entries |
| `diff-tree --no-commit-id --name-only -r -z --no-renames --ignore-submodules=none <a> <b>` | `runGit` | — | — | changed paths |
| `ls-tree -z <tree> -- :(literal)<path>`, `show <tree>:<path>`, `diff --unified=0 --no-renames --no-ext-diff --no-textconv <a> <b> -- :(literal)<path>` | `runGit` | — | — | causality |
| `diff --numstat …`, `diff --raw …` (4.10) | `runGitIsolated` | isolation | — | `DiffStats` |
| `ls-files --others --exclude-standard -z` | `runGit` | — | — | discovery |
| `worktree list --porcelain` | `runGit` | — | — | nested worktrees |
| `diff --name-only -z HEAD --` | `runGit` | — | — | dirty probe |
| `status --porcelain=v1 -z --untracked-files=all` | `runGit` | — | — | clean probe |

### 4.14 Bench crash hook (`bench_fixture.go`, `-tags bench_fixture` only)

- `var benchCrashAtPhaseFired bool` (false at process start).
- `init()` captures the current `compactReclaimPhaseHook` (the default,
  which returns `ctx.Err()`) and replaces it with a wrapper. On each call
  the wrapper reads `LSH_BENCH_CRASH_AT_PHASE` from the environment; when it
  is non-empty, the flag is still false, it contains `:`, the part before
  the first `:` equals the phase argument and the rest equals
  `record.LineageID`, it sets the flag and returns
  `fmt.Errorf("bench_fixture: deterministic crash injected at phase %q for lineage %q", phase, lineage)`.
  In every other case it delegates to the captured hook.
- It fires at most once per process. Phases reported by
  `compact_reclaim.go` are `prepared`, `renamed`, `committed`.
- `bench/` contract: `bench/runner.go` passes `LSH_BENCH_CRASH_AT_PHASE` to
  the product subprocess; `bench/axis_damaged_store_closure.go` uses phases
  `prepared` and `committed` and requires the product's stderr to contain
  the literal prefix `bench_fixture: deterministic crash injected` with a
  non-zero exit. A binary without the tag ignores the variable. Keep the
  variable name, the `<phase>:<lineage_id>` format, the once-per-process
  rule and the message prefix.

### 4.15 Failure and cancellation summary

| Operation | What a failed or cancelled run leaves | Processes |
|---|---|---|
| any runner | nothing of its own | every started child's process group is sent `SIGKILL` after `Wait`; a child that started but could not be controlled is killed and reaped |
| scratch index builds | scratch file or private directory removed (deferred); new loose objects may stay in the object store | as above |
| `buildCurrentChanges` | real index untouched | |
| `DiffStats` | isolation directory removed by its cleanup | |
| timeout | nothing; the error names the per-command budget | group killed at the deadline, leader killed by `exec` after `WaitDelay` if pipes stay open |

## 5. Package variables

Section 3.7 (budgets and seams), plus `benchCrashAtPhaseFired` (tagged
builds only) and the regular expression `exactObjectPattern`. The hunk
regular expression of 4.9 is compiled on every call.

## 6. Seam

Lists built mechanically by type-checking the module
(`golang.org/x/tools/go/packages`, all packages with tests, once without and
once with `-tags bench_fixture`) and recording every identifier whose object
is declared in a unit file and used from a file outside the unit (136 before
`rt_t3_contract_test.go`, fields and methods counted individually; 171
after), and the reverse (47; 50 with the tag). Methods reached only through
an interface (`Error`, `Unwrap`, `UnmarshalJSON`, `Write`) do not show up
as uses but must keep their receivers and behavior. `Context` is
`context.Context`, `Duration` is `time.Duration`, `Cmd` is `exec.Cmd`.

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit**:

| Identifier | Used in |
|---|---|
| types `Target` (all six fields), `TargetKind`, `Projection`, constants `TargetCurrentChanges`, `TargetBaseDiff`, `TargetBaseWorkspaceOverlay`, `ProjectionWorkspace`, `ProjectionStaged` | `internal/cli` (`review_assess`, `review_capabilities`, `review_consent_contract`, `review_facade`, `review_facade_new_lineage`, `review_intended_untracked`, `review_last_event_closure`, `review_next_transition`, `review_start_contract`, `review_start_target_evidence`, `review_status_contract`); `compact.go`, `compact_store.go`, `gate.go`, `target_status.go`, `target_status_projection.go`, `targeted_validation_request.go`, `transaction.go`, `acknowledged_predecessor.go`, `compact_target_relation.go` |
| `TargetExactRevision`, `Target.Revision` | `compact.go`, `compact_store.go` |
| `TargetFixDiff`, `Target.LedgerIDs` | `compact.go`, `compact_store.go`, `corrected_inspection.go`, `targeted_validation_request.go`, `transaction.go`; `internal/cli/review_facade_new_lineage.go` (ledger) |
| `GeneratedPathInterpretationSummaryV1` | `frozen_candidate_context.go` |
| type `Snapshot` and every field | about 40 files in this package and `internal/cli` (`review_artifact`, `review_consent_contract`, `review_facade*`, `review_inspect_candidate`, `review_last_event_closure`, `review_lens_context`, `review_next_transition`, `review_provider*`, `review_start_*`, …); `UnbornHead` in `compact.go`, `corrected_inspection.go`, `store.go`, `targeted_validation_request.go`; `GeneratedPathInterpretation` in `acknowledged_predecessor.go`, `corrected_inspection.go`, `frozen_candidate_context.go`, `store.go` |
| type `SnapshotBuilder`, field `Repo` | about 30 files of the package and `internal/cli` |
| `(SnapshotBuilder).Build` | `internal/cli/review_assess.go`, `review_facade.go`; `compact_store.go`, `target_status.go`, `targeted_validation_request.go` |
| `.BuildStoredSnapshot` | `internal/cli/review_facade.go`; `compact_store.go`, `target_status.go` |
| `.BuildStagedWorkspaceOverlayRecovery`, `.StillUntracked`, `.ValidateLiveSnapshot` | `internal/cli/review_facade.go` |
| `.BuildCorrectedCandidate` | `internal/cli/review_last_event_closure.go`, `review_provider_roles.go` |
| `.CandidateLocationSupportsCausality` | `internal/cli/review_artifact.go`, `review_facade.go`; `compact_store.go` |
| `.DiffStats` | `risk.go` |
| `.HasDirtyTrackedChanges` | `internal/cli/review_assess.go`, `review_facade.go` |
| `.IntendedUntrackedInventory` | `internal/cli/review_facade.go`, `review_intended_untracked.go` |
| `.ValidateIntendedUntrackedSelection` | `internal/cli/review_intended_untracked.go` |
| `.ResolveRepositoryRoot` | `internal/cli` (`review_artifact`, `review_capture_unachievable`, `review_facade`, `review_inspect_authority`, `review_kill_switch`, `review_provider_role_capture`, `review_repair`, `review_stop_hook`); `authority_disposition_execute.go`, `authority_disposition_plan.go`, `authority_repair.go`, `compact_inspect.go`, `repository_bootstrap.go`, `repository_locator.go` |
| `.ValidateEvidence` | `compact_recovered_evidence.go`, `compact_store.go`, `corrected_inspection.go`, `frozen_candidate_context.go`, `target_status.go`, `targeted_validation_request.go` |
| `.changedPaths(ctx, base, candidate string) ([]string, error)` | `acknowledged_predecessor.go`, `compact_store.go`, `corrected_inspection.go`, `target_status.go`, `targeted_validation_request.go` |
| `.repositoryRoot(ctx) (string, error)` | `acknowledged_predecessor.go`, `compact_store.go`, `frozen_candidate_context.go`, `risk.go`, `store.go` |
| `.resolveTree(ctx, revision string) (string, error)` | `acknowledged_predecessor.go` |
| `.untrackedProof(ctx, candidateTree string, intended []string) (string, error)` | `corrected_inspection.go` |
| `CanonicalTarget(Target) Target` | `internal/cli/review_facade_new_lineage.go`, `compact.go` |
| `IdentityForComponents(kind TargetKind, projection Projection, baseTree, candidateTree, pathsDigest string) string` | `internal/cli/review_start_target_evidence.go`, `acknowledged_predecessor.go` |
| `RebuildCommittedBaseDiffCorrectionCandidate(ctx, repo string, state CompactState) (Snapshot, error)` | `target_status.go` |
| `WithGitIdentityMemo(ctx Context) Context` | `internal/cli` (`guard_signal`, `review_abandon`, `review_artifact`, `review_assess`, `review_capture_unachievable`, `review_correction_plan_capture`, `review_facade`, `review_inspect_authority`, `review_last_event_closure`, `review_lens_context`, `review_mode`, `review_provider_role_capture`, `review_reclaim`, `review_reopen_results`, `review_session_permission`, `review_stop_hook`, `review_store_reset`) |
| type `BareRepositoryError` | `internal/cli/review_mode.go`, `rdd_mode.go` |
| type `GitCommandError`, fields `ExitCode` (`internal/cli/review_incident.go`, `frozen_candidate_context.go`, `repository_bootstrap.go`, `risk.go`), `Output` (`internal/cli/review_incident.go`), `Args` (`repository_bootstrap.go`) | also `internal/cli/review_operation_contract.go`, `compact_store.go` |
| type `GitCommandTimeoutError`, field `Aggregate` | `internal/cli/review_operation_contract.go`; type also `compact_store.go` |
| type `GitProcessControlError`, `(*GitProcessControlError).Error` | `internal/cli/review_operation_contract.go`; type also `compact_store.go` |
| type `GitOutputLimitError`, fields `Limit`, `Actual` | `internal/cli/review_facade.go`; type also `risk.go` |
| `LocalGitCommandTimeout`, `gitCommandContext`, `gitCommandWaitDelay`, `gitProcessTreeStarter`, `sanitizedGitEnvironmentForRun(environment, extra []string, isolateConfig bool) []string` | `risk.go` (its own `cat-file blob` runner reuses these: same seam, same environment rules, same process tree, `GIT_NO_LAZY_FETCH=1`, isolated) |
| `runGit` | `compact_store.go`, `frozen_candidate_context.go`, `gate.go`, `repository_locator.go`, `risk.go`, `target_status.go` |
| `runGitCaptured` | `risk.go` |
| `runGitIsolated` | `repository_bootstrap.go`, `risk.go` |
| `runGitLimited` | `artifact_admission.go`, `frozen_candidate_context.go` |
| `resolveGitDirectory(ctx, repo, selector string) (string, error)`, `bareRepositoryFailure(ctx, repo string, err error) error`, `canonicalGitDirectory(repo string, output []byte) (string, error)` | `repository_locator.go` |
| `canonicalRepositoryPath(path string) (string, error)` | `repository_bootstrap.go` |
| `canonicalPaths(values []string) ([]string, error)` | `artifact_admission.go`, `compact.go`, `compact_reviewer_capture.go`, `compact_target_relation.go`, `correction_scope.go`, `frozen_candidate_context.go` |
| `canonicalStrings(values []string, label string) ([]string, error)` | `artifact_admission.go`, `compact.go`, `targeted_validation_request.go` |
| `canonicalProjection(Projection) (Projection, error)` | `compact.go`, `corrected_inspection.go`, `targeted_validation_request.go`, `transaction.go` |
| `digestPaths([]string) string` | `acknowledged_predecessor.go`, `compact.go`, `compact_target_relation.go`, `corrected_inspection.go`, `targeted_validation_request.go` |
| `snapshotIdentityForProjection(kind TargetKind, projection Projection, baseTree, candidateTree, pathsDigest, proof string, intended, ledgerIDs []string) string` | `compact.go`, `compact_store.go`, `corrected_inspection.go`, `targeted_validation_request.go` |
| `writeLengthPrefixed(writer byteWriter, value []byte)` (`byteWriter` = `interface{ Write([]byte) (int, error) }`) | `compact_store.go`, `transaction.go` |
| `pathsAreSubset(paths, genesis []string) error` | `compact.go`, `compact_store.go`, `compact_target_relation.go` |
| `rebuildCurrentSnapshotEvidence(ctx, repo string, snapshot Snapshot) error` | `compact_store.go` |
| `isGeneratedGoldenPath(string) bool` | `frozen_candidate_context.go`, `risk.go` |
| `literalPathspec(string) string` | `risk.go` |
| `parseRawDiffModes([]byte) (map[string]rawDiffModes, error)`, `validRawGitMode(string) bool`, `rawDiffModes` fields `status`, `oldMode`, `newMode`, `oldObject`, `newObject` | `frozen_candidate_context.go` |
| `compactReclaimPhaseHook` wrapper, the variable `LSH_BENCH_CRASH_AT_PHASE` and the message prefix (tagged builds) | `bench/runner.go`, `bench/axis_damaged_store_closure.go` (by text, not by import) |

**Used only by existing tests** (besides the names above):
`defaultGitOutputLimit`, `defaultGitInventoryLimit`, `defaultGitStderrLimit`,
`ErrGitCommandTimeout`, `ErrGitOutputLimit`, `ErrGitInventoryDiagnostics`,
`RemoteGitCommandTimeout`, `StagingCommandTimeoutFloor`,
`StagingCommandTimeoutPerTrackedPath`, `StagingCommandTimeoutCeiling`, types
`GitInventoryDiagnosticsError` (field `Diagnostics`),
`LocalGraftActiveError`, `boundedGitOutput` (fields `exceeded`, `limit`,
`total`), fields `GitCommandError.Remote`, `GitCommandTimeoutError.Args`,
`.Elapsed`, `.Remote`, `.Timeout`, `GitOutputLimitError.Args`, `.Entries`,
`GitProcessControlError.Args`, `.Cause`, `(*GitCommandTimeoutError).Error`,
and:

```go
func activeGraftFileContent(content []byte) bool
func addIntendedPathspecs(ctx Context, repo string, env []string, intended []string) error
func gitOutputOverflow(args []string, outputLimit int, stdout *boundedGitOutput, stderr *boundedGitOutput, rejectOverflow bool) error
func hashCanonical(domain string) string
func listTreeEntries(ctx Context, repo string, tree string) (map[string][]byte, error)
func literalPathspecs(logicalPaths []string) []string
func nulJoinedPathspecs(logicalPaths []string) []byte
func nulSeparatedPathSet(output []byte) map[string]struct{}
func parseTreeEntries(output []byte) (map[string][]byte, error)
func runGitInventoryWithEnv(ctx Context, repo string, extraEnv []string, args ...string) ([]byte, error)
func stagingCommandTimeout(trackedPaths int) Duration
func (SnapshotBuilder) DiscoverUnignoredUntracked(ctx Context) ([]string, error)
func (SnapshotBuilder) build(ctx Context, target Target, allowStagedIntended bool) (Snapshot, error)
func (SnapshotBuilder) resolveCurrentChangesBase(ctx Context, projection Projection) (string, bool, error)
```

**Additionally used by `rt_t3_contract_test.go`** (35 more, 171 in total):
`intendedUntrackedInventoryCommand`, type `UntrackedScopeRefusalError`,
`ErrBareRepositoryHasNoWorkingTree`, `errUnbornStagedCandidateEmpty`,
`exactObjectPattern`, fields `BareRepositoryError.Path`,
`GitCommandError.Cause`, `GitCommandTimeoutError.Cause`,
`LocalGraftActiveError.Cause`, `UntrackedScopeRefusalError.Cause`,
`boundedGitOutput.entries`, `boundedGitOutput.offset`, the `Unwrap` methods
of all eight error types, `(*Snapshot).UnmarshalJSON`,
`(*boundedGitOutput).Bytes`, `(*boundedGitOutput).Write`,
`(SnapshotBuilder).WorktreeClean`, and:

```go
func createSnapshotIndex(gitDir string) (*os.File, func(), error)
func diffReportsBinaryContent(output []byte) bool
func gitIdentityMemoFrom(ctx Context) *gitIdentityMemo
func gitIdentityProbeKey(repo string, args []string) string
func intendedUntrackedInventoryDigest(paths []string) string
func joinGitOutputOverflow(err, overflow error) error
func runGitDiscardOutput(ctx Context, repo string, extraEnv []string, stdin []byte, timeout Duration, args ...string) error
func runGitInventory(ctx Context, repo string, args ...string) ([]byte, error)
func snapshotIdentity(kind TargetKind, baseTree, candidateTree, pathsDigest, proof string, intended, ledgerIDs []string) string
func snapshotTempBaseSafe(path string) bool
func startGitProcessTree(command *exec.Cmd) (func() error, error)
```

The contract test also reads `compactReclaimPhaseHook` and
`CompactReclaimRecord.LineageID` (defined elsewhere) through a child
`go test -tags bench_fixture` run.

Every other name declared in the unit (`runGitCapturedRange`,
`runGitCapturedRangeWithTimeout`, `readSnapshotIndex`,
`buildCurrentChanges`, `buildHeadWithIntended`, `emptyTree`,
`resolveExactRevision`, `rejectActiveLocalGraft`, `rejectIgnoredIntended`,
`excludeRegisteredNestedWorktrees`, `linkedWorktreeDirectories`,
`candidateFindingSupportsCausality`, `validateGeneratedPathInterpretation`,
`gitIdentityMemo` and its methods, `gitIdentityMemoKey`, `byteWriter`, the
`SnapshotBuilder.unbornHead` field, `benchCrashAtPhaseFired`) is internal and
may be restructured, subject to 6.5. `runGitCapturedRange` must keep
supporting a non-zero offset only if a caller needs it (none does).

### 6.2 Identifiers the unit uses from the rest of the package (47; 50 tagged)

Do not redefine these. `CausalDisposition`, `CausalBehaviorActivated`,
`CausalIntroduced`, `CausalWorsened`, `equalStrings`, `stringIndex`
(`transaction.go`); `CompactState` and its fields `CurrentSnapshot`,
`FixFindingIDs`, `GenesisPaths`, `InitialSnapshot`,
`ProposedCorrectionLines`, `State`, methods `Validate`,
`CorrectionAttemptConsumed`, `StateCorrectionRequired`,
`CorrectionBudgetExceededError` (`Actual`, `Remaining`), `findingLocation`
(`Path`, `StartLine`, `EndLine`), `parseFindingLocation`,
`findingLocationHasPositiveLines` (`compact.go`); `ErrConcurrentUpdate`,
`snapshotsEqual` (`store.go`); `StartStatusPhase`,
`StatusPhaseSnapshotConstruction` (`status_phase_timings.go`);
`CandidatePathStatus`, `isolatedImmutableTreeGit`
(`frozen_candidate_context.go`); `DiffStat` (fields `Path`, `Additions`,
`Deletions`, `Binary`, `Generated`, `ModeOnly`, `OldMode`, `NewMode`),
`normalizeLogicalPath`, `(SnapshotBuilder).ChangedLines` (`risk.go`);
`admitCorrectionScope` (`correction_scope.go`);
`compactCorrectionRemainingBudget` (`compact_store.go`);
`createPrivateRARTempFile`, `validatePrivateRARDirectory`
(`rar_path_safety.go`); `rarPathUnsafe` (`rar_path_safety_unix.go`). Tagged
builds add `compactReclaimPhaseHook`, `CompactReclaimRecord` and its field
`LineageID` (`compact_reclaim.go`).

### 6.3 File names

Keep the five names: `.refusal-ratchet-baseline.txt` and
`.deadcode-baseline.txt` key entries by file path, the guard-population
markers are found by file, the partition plan names them, comments in
`bench/` name `bench_fixture.go`, and the build tag lives in that file.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT3…`), and the helper names listed
there. In this unit's area the existing tests declare `initSnapshotRepo`,
`initUnbornSnapshotRepo`, `snapshotRepoTemplate`, `snapshotRepoTemplateDir`,
`snapshotRepoTemplateErr`, `snapshotRepoTemplateOnce`, `runSnapshotGit`,
`gitSnapshot`, `gitSnapshotSucceeds`, `gitSnapshotEmptyTree`,
`gitSnapshotInput`, `gitSnapshotWithoutLocalEnv`, `writeSnapshotFile`,
`requireSnapshotGit`, `requireMergeTreeWriteTree`,
`classifyMergeTreeWriteTreeProbe`, `mergeTreeProbeOnce`,
`mergeTreeProbeErr`, `mergeTreeWriteTree`, `installLargeStderrGitAddShim`,
`legacyPreCutSnapshotIdentityForTest`,
`buildHeadIntendedCandidateTreeOldStyle`, `buildEmptyIndexCandidateTree`,
`countGitInvocations`, `probeCount`, `gitOutputLimitDetails`,
`canonicalTempDir`. The T3 contract test declares only `contractT3…` names
and `TestContractT3…` functions (including the two helper processes
`TestContractT3GitHelper` and `TestContractT3BenchFixtureHelper`, which do
nothing in an ordinary run). Non-test code must not declare any of them.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): one entry,
  `internal/reviewtransaction/snapshot.go snapshotIdentity`. Keep that
  function in `snapshot.go` under that name (or remove both the function and
  the entry with `scripts/deadcode-ratchet.sh --update`; the contract test
  calls it, so it would have to go too). Every other function must stay
  reachable from `cmd/lsh`. `bench_fixture.go` is outside the untagged
  analysis.
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today, each
  needing an `errors.New`/`fmt.Errorf` site (or `errors.New` sentinel) with
  exactly this literal in `snapshot.go`: `%s must be non-empty`, `Git
  directory output is empty or contains NUL`, `Git directory output is not
  a directory`, `Git directory output is not exactly one valid path
  record`, `base-diff base_ref must be one revision, not a range`,
  `base-diff requires base_ref`, `base-workspace-overlay requires one
  base_ref revision`, `base-workspace-overlay requires workspace projection
  and explicit intended_untracked`, `commit-range endpoints must be full
  hexadecimal commit IDs`, `commit-range requires one exact commit or A..B
  range`, `commit-range revision must be a full hexadecimal commit ID`,
  `correction path %q is outside immutable genesis scope`, `current-changes
  requires an explicit intended_untracked list`, `duplicate %s %q`,
  `duplicate immutable diff stat path %q`, `duplicate immutable raw diff
  path %q`, `duplicate intended-untracked path %q`, `fix-diff requires an
  explicit intended_untracked list`, `fix-diff requires base_ref and
  ledger_ids`, `genesis snapshot paths must be canonical`, `git command
  timed out`, `git output exceeded deterministic byte limit`, `immutable
  snapshot path %q is missing from raw tree diff`, `immutable snapshot path
  %q is missing from tree diff stats`, `immutable tree diff contains paths
  outside the review snapshot`, `intended-untracked path %q is absent from
  candidate tree`, `intended-untracked path %q is already tracked`,
  `intended-untracked path %q is ignored`, `intended-untracked path %q must
  name a file or symlink, not a directory`, `intended-untracked paths must
  be either all untracked or all staged`, `intended-untracked paths must
  transition into HEAD all-or-none`, `invalidation supports only live
  current-changes or base-diff snapshots`, `live repository snapshot no
  longer matches frozen target: expected %s, got %s`, `live repository
  snapshot no longer matches the reviewing authority: expected %s, got %s`,
  `real index changed while being copied`, `relative Git directory escapes
  the repository root`, `repository evidence is required for invalidation`,
  `resolved repository root does not contain the requested path`, `review
  needs a working tree`, `snapshot paths must be canonical`, `snapshot
  paths, digests, or identity do not match Git tree evidence`, `snapshot
  repo %s is not the repository root %s`, `snapshot repository path is
  required`, `staged projection does not accept intended-untracked paths`,
  `staged projection is only supported for current-changes, base-diff, and
  fix-diff targets`, `staged tree does not exactly match the complete
  reviewed candidate`, `staged workspace-overlay recovery requires an
  explicit empty intended_untracked list and no ledger IDs`, `unborn
  repository has no staged changes; stage the review candidate with git
  add`, `unexpected immutable diff stat %q`, `unexpected immutable raw diff
  modes %q and %q`, `unexpected immutable raw diff record %q`, `unexpected
  immutable raw diff status %q`, `unsupported Git directory selector %q`,
  `unsupported live snapshot target kind %q`, `unsupported projection %q`,
  `unsupported target kind %q` (56 entries; no other unit file has one).

  By-design markers (`// refusal:by-design world-action: <reason>`), trailing
  on the line of the return unless stated:
  - `snapshot.go`: `multiple JSON values in snapshot`; both empty-tree
    guards of `build`; `corrected candidate requires an exact fix over the
    reviewed snapshot`; the unregistered nested repository refusal of
    `excludeRegisteredNestedWorktrees`; the three
    `RebuildCommittedBaseDiffCorrectionCandidate` refusals (`…is not
    eligible`, `…requires a clean worktree`, `…does not match frozen
    authority`); the `LocalGraftActiveError` return of
    `rejectActiveLocalGraft`; both `parseTreeEntries` refusals;
    `unsupported generated path interpretation %q`; and, on the line above
    the declaration, `ErrGitInventoryDiagnostics`.
  - `bench_fixture.go`: on the line above the `fmt.Errorf` of the crash.

  Outside the ratchet: `%w` messages (`locate real index: %w`, `read real
  index: %w`, `intended-untracked path %q: %w`, `parse additions/deletions
  for %q: %w`, the `RebuildCommitted…` wraps, `read repository-local Git
  graft file %s: %w`, the not-addressable nested repository message, the
  `ValidateLiveSnapshot` wraps), `Sprintf` texts of the error types, and the
  two inventory messages built by string concatenation.
- **Guard population** (`internal/cli/guard_population_test.go`): the
  markers must stay directly above their `if`/`return`, with these families
  (unique in the scanned packages):
  - `snapshot_temp_base_unix.go`: `snapshot-temp-ancestor-shape fail-closed`
    above the `Lstat`/directory/`rarPathUnsafe` check,
    `snapshot-temp-ancestor-owner too-loose` above the owner check,
    `snapshot-temp-ancestor-write too-loose` above the write-bit check;
  - `snapshot.go`: `nested-worktree-scope too-tight` above the `if
    !excluded` of `excludeRegisteredNestedWorktrees`.
- **Named continuations** (`internal/cli/review_named_continuation_test.go`
  scans this package's string literals): `intendedUntrackedInventoryCommand`
  names `lsh review status` with `--cwd`, `--contract`, `--agent` and
  `--next-transition`; those flags must stay valid for that verb. The
  `--cwd <path-to-a-checkout>` hint of `BareRepositoryError` names no verb.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| `internal/pathidentity` | `SameDirectory`, `Contains` (case-insensitive and alias-aware directory identity) |
| `syscall` | `SysProcAttr{Setpgid}`, `Kill`, `SIGKILL`, `Stat_t` |
| standard library | `bytes`, `context`, `crypto/sha256`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io`, `os`, `os/exec`, `path/filepath`, `regexp`, `sort`, `strconv`, `strings`, `sync`, `time` |
| external program | `git` from `PATH` |

## 8. Tests

Existing tests around the unit: `snapshot_test.go` (builders, projections,
racy-clean copy, large intended sets over stdin, graft refusal, unborn
`HEAD`, identity invariance and domain separation, numstat and modes,
staging budget bounds), `snapshot_inventory_test.go`,
`snapshot_nested_worktree_test.go`, `snapshot_blank_tree_refusal_test.go`,
`git_output_test.go` (bounded capture, overflow typing, inventory
diagnostics, `GIT_TRACE` stripping), `git_timeout_test.go` (local and
remote budgets, aggregate deadline, typed exit, descendant containment after
leader exit), `git_budget_test.go`, `git_process_control_test.go` (start and
tree-control failures, expired context wins), `git_identity_memo_test.go`
(one probe per directory and selector, no sharing across operations, no
caching of failures, invalidation by `init` and `worktree add`, keying by
directory and environment), `git_authority_path_test.go`,
`projection_compatibility_test.go`, `fixture_identity_helpers_test.go`, and in
`internal/cli` the r2, r4 and r6 contract tests and
`review_failure_envelope_test.go`.

Added: `internal/reviewtransaction/rt_t3_contract_test.go` (22 tests plus
two helper-process functions, `TestContractT3…`). It pins every constant,
limit, budget and seam default; every error text and unwrap chain; the
`Snapshot` and `Target` JSON shapes, strict decoding (unknown field,
trailing value, interpretation, receiver untouched); every digest and
identity domain against an independent computation plus one frozen literal;
the canonical-list helpers, tree-entry and raw-diff parsers, golden and
binary-marker predicates; the environment sanitizer in both modes; bounded
output with offset, limit, totals and entries, and overflow joining; the
exact argv, `Dir`, `Cancel`, `WaitDelay`, process-group request, stdin and
environment of every runner; `runGitLimited`'s short-circuit and isolation;
failure typing (exit code, trimmed stderr, remote flag), discard-mode
overflow tolerance, inventory stderr refusal; cancellation as aggregate
timeout with elapsed time, the timeout override, a done context never
starting the child; success when the leader exits but a descendant holds the
pipe, and that descendant's death; `startGitProcessTree` (attribute
replacement, group membership, `SIGKILL` of leader and descendant, `ESRCH`
afterwards, start failure); the identity memo (idempotent install, exact
selector set, bypass rules, copies, key format, environment in the key,
the twelve invalidating commands through another runner, failures not
stored); the staging budget with a ceiling of 0 and below the floor and the
floor captured at initialization; the scratch base check table and both
scratch locations with modes and cleanup; `Build` refusals in check order,
the subdirectory refusal, a clean snapshot field by field, the root commit
exact revision, evidence tampering, clean/dirty probes, `StillUntracked`,
the inventory selection messages, bare-repository classification, the graft
refusal text; and the bench hook through child `go test` runs with and
without `-tags bench_fixture` (skipped with `-short`).

### Not pinned by a test

- A process group whose leader PID is reused between `Wait` and the final
  `release` (theoretical; see 9.6).
- The `exec` `WaitDelay` kill of a leader whose descendant escaped the group
  with `setsid` (would leave a stray process on the machine).
- `readSnapshotIndex` detecting a concurrent rewrite of the real index
  (needs a writer racing the copy).
- `createSnapshotIndex` failing after `MkdirTemp` with a non-removable
  directory (the joined-error path).
- The defensive empty-tree guards and the unreachable staged base-diff and
  recovery `diff --cached` branches of `build`/`buildCurrentChanges`
  (`snapshot_blank_tree_refusal_test.go` covers the guards through stubs).
- `RebuildCommittedBaseDiffCorrectionCandidate` beyond what
  `target_status_test.go` exercises (budget overrun, concurrent change).
- The causality hunk arithmetic beyond the binary-marker test.
- Windows-only environment names (`COMSPEC`, `PATHEXT`, …) other than as
  table entries; the package does not build there.

## 9. Defects and oddities (pinned as-is)

1. **`TargetExactRevision` is spelled `commit-range`** on the wire.
2. **`CanonicalTarget` writes `"workspace"`** while every built snapshot
   carries `""` for the same projection; both hash alike.
3. **The staged base-diff branch of `build` is unreachable**: `Build`
   canonicalizes it away first, and the recovery builder accepts only the
   overlay kind. Likewise the `diff --cached --quiet` recovery check needs a
   workspace projection with `allowStagedIntended`, which never occurs.
4. **Commit-range ignores `IntendedUntracked`** and always stores `[]`, and
   a range `A..B` is not checked for ancestry.
5. **The graft check runs before the revision is parsed**, so a malformed
   revision in a repository with an active graft reports the graft.
6. **`release` runs after every command**, even a successful one, as a
   group-wide `SIGKILL` to the old leader PID; `ESRCH` is ignored.
7. **A done caller context is reported as a timeout** (`Aggregate`) with
   the per-command budget as `Timeout`, even for a plain cancellation or a
   context already done before start.
8. **`runGitLimited` and `runGitIsolated` drop `HOME`** and all `GIT_*`
   variables but do not set `GIT_CONFIG_NOSYSTEM`.
9. **The identity memo keys on the directory spelling** (cleaned, not
   resolved) and is cleared by `worktree list`, `config` reads and every
   other listed verb regardless of sub-command; `rev-parse --git-dir` alone
   is never memoized while the combined selector is.
10. **`StagingCommandTimeoutFloor` is a copy** of the local budget taken at
    initialization.
11. **On macOS the default `$TMPDIR` never qualifies** as a scratch base
    (`/var` is a symlink), so the scratch index normally lives in the Git
    directory.
12. **`UnmarshalJSON`'s trailing-value refusal is unreachable through
    `json.Unmarshal`**, which rejects trailing data with its own message.
13. **`canonicalPaths` always says `intended-untracked path`** in its
    duplicate message, whatever list it canonicalizes.
14. **`ValidateEvidence` trusts the stored kind and ledger IDs** and only
    proves that they reproduce the stored identity.
15. **`StillUntracked` returns entries in declared order** without
    canonicalization, unlike every other path list of the unit.
16. **`rebuildCurrentSnapshotEvidence` does not compare `UnbornHead`**
    while `ValidateLiveSnapshot` does.
17. **The hunk regular expression is compiled per call** in
    `candidateFindingSupportsCausality`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/guard_population_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/reviewtransaction/git_authority_path_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/git_budget_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/git_identity_memo_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/git_output_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/git_process_control_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/git_timeout_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/projection_compatibility_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/snapshot_inventory_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/snapshot_nested_worktree_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/snapshot_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/target_status_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
