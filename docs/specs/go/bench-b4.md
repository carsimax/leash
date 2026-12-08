# Module `bench`, unit B4: behavior specification

Module: `github.com/gentleman-programming/gentle-ai/bench` (its own `go.mod`
inside `bench/`), `package main`. Nothing below depends on the module path.

Files of this unit (no build constraints): `journeys_edge.go`,
`journeys_review_recovery.go`, `journeys_zero_delta.go`,
`journeys_stop_hook.go`, `journeys_lens_context_budget.go`,
`journeys_wave5.go`, `journeys_issue3772.go`, `journeys_issue3776.go`,
`journeys_issue3813.go`. The rest of the package (B1 to B3, B5 to B8, see
`docs/specs/go/bench-partition.md`) is not part of the unit and must keep
compiling against it; section 5 lists that seam.

## 1. Purpose

The unit holds the edge-case journeys (repository shapes, candidate content,
git mid-operation states, lifecycle and contract edges), the recovery,
zero-delta, lens-budget, wave-five, stop-hook and issue 3772/3776/3813
journeys, and the git helpers, authority types and capabilities that later
journey files reuse.

| Surface | Entry points | What it does |
|---|---|---|
| journey constructors | `edgeJourneys`, `reviewRecoveryJourneys`, `zeroDeltaJourneys`, `lensContextBudgetJourneys`, `waveFiveJourneys`, `issue3772Journeys`, `issue3776Journeys`, `issue3813Journeys`, `stopHookJourneys` | the journeys B3's `Journeys()` concatenates |
| git helpers | `gitOut`, `gitExpectFailure`, `gitDir`, `gitCommonDir` | read git's answer back for fixture proofs |
| fixtures | `stageProse`, `linkedWorktree`, `detachedHead`, `bareRepository`, `awkwardPath`, `submoduleCandidate`, `symlinkCandidate`, `modeOnlyChange`, `pureRename`, `deletionOnly`, `emptyFile`, `noTrailingNewline`, `crlfContent`, `divergeOnProse`, `resolveConflict`, `requireMidOperationMarker`, `mergeInProgress`, `rebaseInProgress`, `cherryPickInProgress`, `nonsenseGlobalMode`, `oversizedLensContextCandidate`, `nonGitReviewModeCWD` | build and prove one edge case each |
| argv builders | `scratchArgs`, `productArgsFor`, `recoveryInvalidateHealthyApproved` | argument vectors with `--cwd` last |
| types | `globalModeRecord`, `gateDenial`, `authorityHead`, `authorityDiscardedWork`, `authorityEntry`, `recoveryGateResult` | JSON subsets the drives decode |
| composites | `recoverScopeChangeRoundTrip`, `finalizeAsFailedVerification`, `recoverEscalated`, `recoveryWalkIntoGuardRails`, `recoveryProveApprovalSurvived`, `requireZeroPathBaseDiffStop`, `stopOversizedLensContextReview`, `issue3813RunTTY` | multi-invocation steps |
| checks | `renderAbandonAuthorization`, `recoveryPostApplyAllows`, `assertStderrContains`, `requirePrePRMultiSegmentDenialNamesRunnableNextStep`, `issue3772ModeStatus`, `issue3813ModeStatus`, `welcomeTTYExchange`, `issue3813NoTTYInput` | After checks, renderers and TTY exchanges |
| capabilities | 6 `*Capability` vars | the CLI surface each step declares |

Dependencies: standard library only (`bufio`, `bytes`, `encoding/json`,
`errors`, `fmt`, `io`, `os`, `os/exec`, `path/filepath`, `strings`).
Everything else comes from B1, B2, B3, B5 and B6 (5.2). The TTY journeys
(3776, 3813) run through B2's `journeyRun.runTTY` (pty runner).

### 1.1 Constants

| Name | Value |
|---|---|
| `prePRMultiSegmentFirst` | `wave-five-pre-pr-multi-segment-first` |
| `prePRMultiSegmentSecond` | `wave-five-pre-pr-multi-segment-second` |
| `prePRMultiSegmentThird` | `wave-five-pre-pr-multi-segment-third` |
| `lensContextBudgetCandidatePaths` | `2` (untyped integer constant) |

The three lineage names are untyped string constants.

### 1.2 Capability declarations

Every one is a `*Capability` with `Verb` and `Flags` only (`Probe` nil).

| Var | Verb | Flags (in order) |
|---|---|---|
| `startContractCapability` | `review start` | `--cwd --contract` |
| `recoverCapability` | `review recover` | `--cwd --predecessor-lineage --expected-predecessor-revision --successor-lineage --disposition` |
| `finalizeFailedCapability` | `review finalize` | `--cwd --evidence --failed` |
| `finalizeCorrectionCapability` | `review finalize` | `--cwd --correction-lines` |
| `statusOnlyCapability` | `review status` | `--cwd` |
| `recoveryInvalidateCapability` | `review invalidate` | `--cwd --lineage --expected-revision --gate` |

## 2. Formats

### 2.1 Authority inventory (`authorityHead`)

The subset of plain `review status` JSON the recovery and abandon drives read.
Unknown fields are ignored; field names and tags are a contract (B3, B5 and
B7 use them).

```go
type authorityHead struct {
	Status  string           `json:"status"`
	Entries []authorityEntry `json:"entries"`
}

type authorityDiscardedWork struct {
	CapturedLensResults    []string `json:"captured_lens_results"`
	FindingsPresent        bool     `json:"findings_present"`
	EvidenceRecordsPresent bool     `json:"evidence_records_present"`
}

type authorityEntry struct {
	LineageID        string                 `json:"lineage_id"`
	State            string                 `json:"state"`
	Revision         string                 `json:"revision"`
	SnapshotIdentity string                 `json:"snapshot_identity"`
	DiscardedWork    authorityDiscardedWork `json:"discarded_work"`
}
```

Field order matters for `%+v` messages (3.5) and for `encoding/json` output
(no `omitempty` anywhere).

### 2.2 Abandon authorization (`renderAbandonAuthorization`)

`renderAbandonAuthorization(entry, actor, reason)` returns nine lines joined
by `\n`, with no trailing newline:

```text
lsh.review-abandon-authorization/v2
lineage=<LineageID>
revision=<Revision>
snapshot_identity=<SnapshotIdentity>
reason=<reason>
captured_lens_results=<CapturedLensResults joined by ",">
findings_present=<true|false>
evidence_records_present=<true|false>
actor=<actor>
```

`State` is not rendered. A zero entry renders empty values and `false`.

### 2.3 Gate denial (`gateDenial`)

```go
type gateDenial struct {
	Result  string `json:"result"`
	Context struct {
		ScopeChange struct {
			PredecessorLineageID  string   `json:"predecessor_lineage_id"`
			PredecessorRevision   string   `json:"predecessor_revision"`
			RecoveryOperation     string   `json:"recovery_operation"`
			RecoveryRequiredInput []string `json:"recovery_required_inputs"`
		} `json:"scope_change"`
	} `json:"context"`
}
```

B5 reads `Result`, `Context.ScopeChange.PredecessorLineageID` and
`PredecessorRevision` through field selectors; the nested types are anonymous
structs, and a named type with identical fields would also do.

### 2.4 Global mode record (`globalModeRecord`)

```go
type globalModeRecord struct {
	InstalledAgents any    `json:"installed_agents"`
	RDDMode         string `json:"rdd_mode"`
	RDDModeRecorded string `json:"rdd_mode_recorded_at"`
}
```

### 2.5 Recovery gate result (`recoveryGateResult`)

`{Result string "result"; Allowed bool "allowed"}`.

### 2.6 Mode status JSON (read by 3772 and 3813 checks)

Decoded from the trimmed stdout into an anonymous struct:
`operation`, `scope`, and `status` with `effective`, `source`, `global`
(3813 also `clone_local`).

### 2.7 Stop-hook stdin payloads (j125), byte-exact

| Name | Payload |
|---|---|
| session start | `{"session_id":"bench-stop-hook","hook_event_name":"SessionStart","source":"startup"}` |
| stop | `{"session_id":"bench-stop-hook","cwd":"","hook_event_name":"Stop","stop_hook_active":false}` |
| stop, active | `{"session_id":"bench-stop-hook","cwd":"","hook_event_name":"Stop","stop_hook_active":true}` |

The payloads' `cwd` is empty on purpose: `Step.Stdin` is a literal, and the
sandbox path reaches the hook through `--cwd` instead.

## 3. Behavior

### 3.1 Git helpers

- `gitOut(sandbox, dir, args...) (string, error)`: runs `git <args>` in `dir`
  with `sandbox.env()` (B2) in which the `GIT_TRACE=` entry is replaced by an
  empty `GIT_TRACE=` (untraced, like `Sandbox.git`). It captures stdout and
  stderr. Success: stdout with every trailing `\n` removed (nothing else is
  trimmed; a `\r` or leading space stays). Failure (including a missing
  `dir`): the **untrimmed** stdout and
  `git <args joined by " ">: <exec error>: <full stderr>` (the exec error is
  wrapped with `%w`).
- `gitExpectFailure(sandbox, dir, args...)`: runs `gitOut`; when it succeeds,
  returns `git <args joined by " "> succeeded but the fixture needs it to conflict`;
  otherwise nil (the failure detail is discarded).
- `gitDir(sandbox, dir)`: `gitOut` of `rev-parse --absolute-git-dir` (for a
  linked worktree, the per-worktree directory).
- `gitCommonDir(sandbox, dir)`: `gitOut` of
  `rev-parse --path-format=absolute --git-common-dir`.

### 3.2 Fixtures

Git work goes through B2's `Sandbox.git` (untraced; error
`git <args>: <err>: <stderr>`), files through `Sandbox.write` (creates parent
directories, mode 0644), and repositories through `Sandbox.initRepo` (branch
`main`, bench identity, `.gitignore` = `.claude/\n.lsh/\n`). `baseRepo` is
B3's: `initRepo(Repo)`, `README.md` = `# demo\n\nhello\n`, `add -A`,
`commit -qm initial`. Every fixture returns the first error. "Proof" checks
read git's state back and fail with the exact message given; they are what
keeps a fixture from passing while testing nothing.

**`stageProse(repo, name)`** returns a fixture that writes
`<repo>/docs/<name>.md` = `# <name>\n\nplain prose, no executable content.\n`
and runs `add -A` in `repo`. An empty `repo` means the sandbox's current
`Repo`, but it is resolved **once**: the first call stores that path in the
builder, and every later call of the same builder uses it, whatever sandbox
it is given (7.1).

**`linkedWorktree`**: `baseRepo`; with `main = Repo` and
`worktree = Home/demo-worktree`, runs `worktree add -q -b feature <worktree>`
in `main`. Proofs, in order:
1. `<worktree>/.git` must not be a directory (stat errors are returned):
   `fixture claims a linked worktree but .git is a directory`.
2. With `gitDir(worktree)`, `gitCommonDir(worktree)` and `gitDir(main)`
   (errors returned): equal worktree git dir and common dir fail with
   `fixture claims a linked worktree but git dir and common dir are both %q`;
   a common dir other than main's git dir fails with
   `fixture claims a shared store but common dir %q is not the main git dir %q`.
3. `rev-parse --abbrev-ref HEAD` in both trees (errors returned); equal
   values fail with `fixture claims two heads but both worktrees are on %q`.

Then `Scratch["main"] = main`, `Scratch["worktree"] = worktree`,
`Repo = worktree`.

**`detachedHead`**: `baseRepo`; `README.md` = `# demo\n\nhello\n\nsecond\n`;
`add -A`; `commit -qm second`; `checkout -q --detach HEAD`. Proofs:
`gitOut(symbolic-ref -q HEAD)` succeeding fails with
`fixture claims a detached HEAD but HEAD is still a symbolic ref`;
`rev-parse --abbrev-ref HEAD` (error returned) other than `HEAD` fails with
`fixture claims a detached HEAD but the branch reads %q`. Then
`stageProse(Repo, "detached")`.

**`bareRepository`**: `bare = Home/bare.git`; `MkdirAll(bare, 0755)`;
`init --bare -q <bare>` run in `Home`. Proof: `rev-parse --is-bare-repository`
in `bare` (error returned) other than `true` fails with
`fixture claims a bare repository but --is-bare-repository says %q`. Then
`Repo = bare`. No commit, no refs.

**`awkwardPath`**: `repo = Home/demo repo ñ 日本 dir`; `initRepo(repo)`;
`README.md` = `# demo\n\nhello\n`; `add -A`; `commit -qm initial`. Proof:
`rev-parse --show-toplevel` (error returned) must equal `repo` exactly, else
`fixture claims path %q but git reports %q` (repo, toplevel). Only then
`Repo = repo`; then `docs/ünïcödé.md` = `# unicode\n\nplain prose, no executable content.\n`
and `add -A`. git reports a resolved path, so the proof fails when the
sandbox root sits under a symlink (7.2).

**`submoduleCandidate`**: `baseRepo`; `sub = Home/sub`; `initRepo(sub)`;
`sub/sub.txt` = `sub\n`; `add -A` and `commit -qm "sub initial"` in `sub`;
then in `Repo`: `-c protocol.file.allow=always submodule add -q <sub> vendor/sub`.
Proof: `ls-files -s vendor/sub` (error returned) must start with `160000 `,
else `fixture claims a gitlink but the index entry is %q`.

**`symlinkCandidate`**: `baseRepo`; `os.Symlink("README.md", Repo/LINK.md)`;
`add -A`. Proof: `ls-files -s LINK.md` must start with `120000 `, else
`fixture claims a symlink but the index entry is %q`.

**`modeOnlyChange`**: `baseRepo`; `tool.sh` = `#!/bin/sh\necho hi\n`;
`add -A`; `commit -qm "add tool"`; `before` = `ls-files -s tool.sh`;
`os.Chmod(tool.sh, 0755)`; `add -A`; `after` = `ls-files -s tool.sh`.
Proofs: `before` must start with `100644 ` and `after` with `100755 `, else
`fixture claims a mode-only change but the index went %q -> %q`;
`diff --cached --numstat` must start with `0\t0\t`, else
`fixture claims a mode-only change but the diff is %q`.

**`pureRename`**: `baseRepo`; `docs/guide.md` =
`# guide\n\nprose line one.\nprose line two.\n`; `add -A`;
`commit -qm "add guide"`; `mv docs/guide.md docs/handbook.md`. Proof:
`diff --cached -M --summary` must contain `rename `, else
`fixture claims a pure rename but the summary is %q`.

**`deletionOnly`**: `baseRepo`; `docs/old.md` = `# old\n\nplain prose.\n`;
`add -A`; `commit -qm "add old"`; `rm -q docs/old.md`. Proof:
`diff --cached --name-status` must equal `D\tdocs/old.md`, else
`fixture claims a deletion-only change but the staged diff is %q`.

**`emptyFile`**: `baseRepo`; `EMPTY` = empty; `add -A`. Proofs: the file's
size must be 0 (`fixture claims an empty file but it holds %d bytes`);
`ls-files -s EMPTY` must contain `e69de29bb2d1d6434b8b29ae775ad8c2e48c5391`
(`fixture claims an empty blob but the index entry is %q`).

**`noTrailingNewline`**: `baseRepo`; `docs/nonewline.md` =
`# nonewline\n\nlast line without a terminator`; `add -A`. Proofs: the file
read back must be non-empty and not end in `\n`
(`fixture claims no trailing newline but the file ends with one`);
`diff --cached` must contain `\ No newline at end of file`
(`fixture claims no trailing newline but git's diff does not mark one`).

**`crlfContent`**: `baseRepo`; `docs/crlf.md` =
`# crlf\r\n\r\nplain prose with carriage returns.\r\n`; `add -A`. Proof:
`cat-file -p :docs/crlf.md` must contain `\r\n`, else
`fixture claims CRLF content but the staged blob carries no carriage return`.

**`divergeOnProse`**: `baseRepo`; `docs/shared.md` = `# shared\n\nshared prose.\n`;
`add -A`; `commit -qm "shared base"`; `checkout -q -b other`; file =
`# shared\n\nother side prose.\n`; `add -A`; `commit -qm "other side"`;
`checkout -q main`; file = `# shared\n\nmain side prose.\n`; `add -A`;
`commit -qm "main side"`.

**`resolveConflict`**: `docs/shared.md` =
`# shared\n\nresolved prose combining both sides.\n`; `add docs/shared.md`.

**`requireMidOperationMarker(sandbox, marker, operation)`**: stats
`<gitDir(Repo)>/<marker>` (gitDir error returned); a stat error fails with
`fixture claims a <operation> in progress but <marker> is absent: <stat error>`
(wrapped).

**`mergeInProgress`**: `divergeOnProse`; `gitExpectFailure(merge other)`;
marker `MERGE_HEAD` (`merge`); `resolveConflict`; the same marker check again.

**`rebaseInProgress`**: `divergeOnProse`; `gitExpectFailure(rebase other)`;
`gitDir(Repo)`; unless `rebase-merge` or `rebase-apply` exists there as a
directory, fails with
`fixture claims a rebase in progress but neither rebase-merge nor rebase-apply exists`;
`resolveConflict` (no re-check).

**`cherryPickInProgress`**: like the merge with `cherry-pick other`, marker
`CHERRY_PICK_HEAD` (`cherry-pick`), checked before and after resolving.

**`nonsenseGlobalMode`**: `baseRepo`; `stageProse(Repo, "nonsense")`; writes
`Home/.lsh/state.json` = `json.MarshalIndent` (two-space indent) of
`globalModeRecord{RDDMode: "sometimes", RDDModeRecorded: "2026-01-01T00:00:00Z"}`
plus `\n`, which is exactly

```text
{
  "installed_agents": null,
  "rdd_mode": "sometimes",
  "rdd_mode_recorded_at": "2026-01-01T00:00:00Z"
}
```

Proof: the file is read back and decoded (failure:
`fixture claims a readable record but it does not parse: <err>`, wrapped);
`rdd_mode` other than `sometimes` fails with
`fixture claims the value "sometimes" but read back %q`.

**`oversizedLensContextCandidate`**: for index 0 and 1
(`lensContextBudgetCandidatePaths`), writes `Repo/candidate/bulk-<index %02d>.txt`
with `oversized evidence line\n` repeated 100000 times (2,400,000 bytes) and
runs `add -- <absolute path>`.

**`nonGitReviewModeCWD`**: `MkdirAll(Root/not-a-git-repo, 0755)`, then
`Repo` = that directory (repeatable).

### 3.3 Argument builders

- `productArgsFor(r, parts...)`: a new slice of `parts` followed by
  `--cwd <r.sandbox.Repo>`; the caller's slice is untouched.
- `scratchArgs(key, parts...)`: an `Args` builder. A key missing from
  `Scratch` fails with `no scratch repository named %q`; otherwise a new
  slice of `parts` plus `--cwd <Scratch[key]>`.
- `recoveryInvalidateHealthyApproved(sandbox)`: when `Lineage` or `Revision`
  is blank after trimming, fails with
  `no lineage recorded to invalidate: lineage %q revision %q` (the untrimmed
  values); else
  `review invalidate --lineage <Lineage> --expected-revision <Revision> --gate post-apply --cwd <Repo>`.

### 3.4 Composites and checks

All counted invocations below are non-model runs (`modelRun` false) through
B2's `journeyRun.run` in `Repo` unless stated. "Ignored" means the result is
not inspected.

**`recoverScopeChangeRoundTrip(successor)`** returns a composite that:
1. runs `review validate --gate pre-commit --cwd <Repo>` and decodes its
   trimmed stdout as `gateDenial`; failure:
   `parse gate denial: <json error> (stderr: <firstLine(stderr)>)` (wrapped);
2. fails with `gate result %q named no recoverable predecessor` (the result)
   when the predecessor lineage or revision is empty, before any other run;
3. runs, ignoring each result:
   `review recover --predecessor-lineage <lineage> --expected-predecessor-revision <revision> --successor-lineage <successor> --disposition scope_changed --cwd <Repo>`,
   `review finalize --cwd <Repo>`, and
   `review validate --gate pre-commit --cwd <Repo>`; returns nil.

**`finalizeAsFailedVerification(r)`**: B3's `writeScratch` of
`failed-verification.txt` with `go build ./... ok\ngo test ./... FAIL\n2 packages failed\n`
(write error returned before any run); runs
`review finalize --evidence <path> --failed=true --cwd <Repo>`, ignored;
returns nil.

**`recoverEscalated(r)`**:
1. runs `review status --cwd <Repo>`; trimmed stdout decoded as
   `authorityHead` (failure `parse review status: <err> (stderr: <firstLine>)`);
   no entries: `review status listed no authority to recover`; the **first**
   entry's state other than `escalated`:
   `expected an escalated lineage, got state %q`.
2. runs the recovery
   `review recover --predecessor-lineage <lineage> --expected-predecessor-revision <revision> --successor-lineage review-after-escalation --disposition escalated --cwd <Repo>` (ignored);
3. writes `Repo/docs/escalated.md` =
   `# escalated\n\nplain prose, no executable content.\nthe failure the verification named is fixed.\n`
   and runs `add -A` (errors returned);
4. runs the same recovery again, `review finalize --cwd <Repo>` and
   `review validate --gate pre-commit --cwd <Repo>` (all ignored); nil.

**`recoveryPostApplyAllows(sandbox) bool`**: one uncounted, untraced B2
`readBack` of `review validate --cwd <Repo> --gate post-apply` (note the
order); true only when the trimmed stdout decodes as `recoveryGateResult`
with `allowed` true and `result` `allow`.

**`recoveryWalkIntoGuardRails(r)`**:
1. runs `review status --cwd <Repo>`, decoded as `authorityHead`
   (failure as in `recoverEscalated`); unless there is exactly one entry and
   its state is `approved`: `expected exactly one approved lineage, got %+v`
   of the entries slice;
2. `recoveryPostApplyAllows` false:
   `fixture claims healthy approved authority but its post-apply gate does not allow`;
3. runs (ignored) the recovery with successor `review-unwanted-successor`
   and disposition `scope_changed`, then the same with `invalidated`
   (argv shape as in `recoverScopeChangeRoundTrip`);
4. `recoveryPostApplyAllows` false:
   `two refused operations left the approved authority no longer allowing`.

**`recoveryProveApprovalSurvived(r)`**: `recoveryPostApplyAllows` false fails
with `a refused invalidation left the approved authority no longer allowing`.

**`assertStderrContains(substr)`**: an After check; stderr without `substr`
fails with `expected stderr to contain %q, got: <stderr>`.

**`requireZeroPathBaseDiffStop(run)`**: `base` = `gitOut(rev-parse HEAD)` in
`Repo` (error returned, nothing run); then B3's
`readStatusForContract(run, reviewContractV2, "--base-ref", base, "--committed-only")`
(error returned). It passes only when base tree equals current candidate
tree, there are no projection paths, kind is `stop`, reason code is
`empty_base_diff_bootstrap_required`, execute operation and command are
empty, there are no collect inputs and the authority lineage is empty; else
`zero-path committed base-diff status = %#v` of the whole envelope.

**`stopOversizedLensContextReview(r)`**:
1. `readStatusForContract(r, reviewContractV2)` (no selectors; error
   returned). Unless kind is `execute` and the execute operation is
   `review.start`: `oversized candidate START transition = %+v` of
   `NextTransition`.
2. B3's `printedCommandArguments(Execute.Command)` (error returned
   unchanged). Every word exactly `--consent=relay` is replaced by
   `--consent=granted`; none: `oversized candidate START did not request consent: %q`
   of the command.
3. runs the edited argv as printed (no `--cwd` added). Exit 0:
   `oversized candidate START succeeded and left authority STATUS could only refuse: <firstLine(stdout)>`.
   Stdout + stderr without `lens_context_budget_exceeded`:
   `oversized candidate START refused without naming its budget: <firstLine(stderr)>`.
4. a second `readStatusForContract(r, reviewContractV2)`; unless the
   authority lineage is empty, kind is `execute` and the operation is
   `review.start`: `refused oversized candidate STATUS = authority=%+v transition=%+v`.

**`requirePrePRMultiSegmentDenialNamesRunnableNextStep(_, observation)`**:
exit 0: `multi-segment pre-PR delivery unexpectedly allowed without composition:\n<stdout>`;
trimmed stdout decoded as B5's `waveGateResult` (failure
`parse multi-segment pre-PR denial: <err> (stderr: <firstLine(stderr)>)`);
`allowed` true or result other than `invalidated`:
`multi-segment pre-PR delivery = %+v, want a denied (invalidated) result`
of the gate; nil denial or code other than `receipt_ambiguous`:
`multi-segment pre-PR denial code = %+v, want receipt_ambiguous` of the
denial pointer; a reason without `lsh review start`:
`multi-segment pre-PR denial reason = %q, want it to name the runnable next step (lsh review start)`.

**`issue3772ModeStatus(operation, source, global)`**: an After check.
Nonzero exit: `review mode <operation> exited <code>: <firstLine(stderr, stdout)>`;
trimmed stdout not mode JSON: `parse review mode <operation> JSON: <err>`
(wrapped). It fails when the operation differs, **or** (only when
`operation` is `status`) the scope is not `both`, or `effective`, `source`
or `global` differ from `global`, `source`, `global`, with
`review mode %s = operation=%q scope=%q effective=%q source=%q global=%q, want operation=%q source=%q global/effective=%q`
(operation, the five read values, then operation, source, global).

**`issue3813ModeStatus(operation, source, global)`**: an After-shaped check.
Nonzero exit: `review mode <operation> outside Git exited <code>: <firstLine(stderr, stdout)>`;
decode failure: `parse review mode <operation> JSON: <err>`. Scope is not
checked. A differing operation, effective, source or global, or a non-empty
`clone_local`, fails with
`review mode %s outside Git = operation=%q effective=%q source=%q global=%q clone=%q, want operation=%q source=%q global/effective=%q and unset clone`.
Then `Lstat(Repo/.git)` must report not-exist, else
`review mode %s created Git metadata in non-Git cwd: %v` (the Lstat error,
`<nil>` when `.git` exists). Then `filepath.Clean(Home)` must have
`filepath.Clean(Root)` as a **string** prefix, else
`journey HOME %s is outside sandbox root %s`.

**`issue3813RunTTY(operation, source, global, args...)`**: a composite that
runs `args` (no `--cwd`) through B2's `runTTY` with `issue3813NoTTYInput`
(returns nil at once), returns runTTY's error if any, else
`issue3813ModeStatus(operation, source, global)(sandbox, observation)`.

**`welcomeTTYExchange(reader, writer)`**: reads one byte at a time,
accumulating the screen; a read error fails with
`read Welcome TUI before its stable menu: <err>; output: %q` (wrapped, the
screen so far). As soon as the screen contains both `Start installation` and
`q: quit` it writes `q` and returns the write error; it reads nothing past
the completing byte and never closes the writer.

The j120 composite runs `runTTY(nil, false, welcomeTTYExchange)` (no
arguments, in `Repo`), returns runTTY's error if any, and fails with
`Welcome TUI exited %d: <trimmed stderr>` on a nonzero exit code (7.6).

### 3.5 Journeys

Notation: one line per step, `name | Requires | Args (for Repo /R, Lineage
L, Revision V, Scratch main=/M) | markers`. Markers: `fixture=`, `composite=`
or `after=` naming the function the field references directly; `closure`
means a builder call or inline function as described; `abort` =
`AbortOnBlock`; `bydesign=<Shape>/<NextAction>` = a `ByDesignDeclaration`
with B1's `ByDesignOperatorKnowledge` (`operator-knowledge`); `stdin=` the
literal `Stdin`. No step sets `Skip`, `DeadEnd` or `ModelRun`. Requires
names a capability by its flags; the vars are B3's (`startCapability`
`[--cwd]`, `finalizeCapability` `[--cwd]`, `finalizeResultsCapability`,
`finalizeEvidenceCapability`, `captureResultCapability`,
`captureEvidenceCapability`, `validateCapability` `[--cwd --gate]`,
`modeCapability` `[--cwd --json]`, `statusCapability`, `abandonCapability`),
B5's `startNamedCapability` `[--cwd --lineage]`, B6's
`frozenLineageStatusCapability`, or this unit's (1.2). Every `Args` is B3's
`productArgs(...)` (parts then `--cwd <Repo>`) unless stated. The exact
tables are `contractB4Declarations` in the contract test.

Reusable blocks:

- **start**: `review start | startCapability | review start --cwd /R | after=rememberLineage`
- **finalize**: `review finalize | finalizeCapability | review finalize --cwd /R | after=rememberLineage`
- **pre-commit**: `gate pre-commit | validateCapability | review validate --gate pre-commit --cwd /R`
- **post-apply**: `gate post-apply | validateCapability | review validate --gate post-apply --cwd /R`
- **short cycle** (fixture F): F, start, finalize, pre-commit.
- **full cycle** (fixture F): F, start,
  `capture every lens | captureResultCapability | composite=captureAllLenses`,
  `finalize with captured results | finalizeResultsCapability | review finalize --captured-results=true --cwd /R`,
  `capture final evidence | captureEvidenceCapability | composite=captureFinalEvidence`,
  `finalize with captured evidence | finalizeEvidenceCapability | review finalize --captured-evidence=true --cwd /R`,
  post-apply.

Every journey carries an inline `Review`; for the core corpus B3's map
overrides it (`bench-b3.md` 3.2). All are `opted-in` except j31, j119, j120,
j122 (`untouched`).

**`edgeJourneys()`** (22 journeys, in this order):

1. `j15-linked-worktree` — Title `Linked worktree shares the review store: both trees review, approve and gate independently`;
   Source `shape 1 (asymmetric comparison) + shape 5 (two sources of truth about repository identity)`.
   Steps: `fixture: linked worktree proven linked` (fixture=linkedWorktree);
   `fixture: stage docs in the linked worktree` (inline: `stageProse(Scratch["worktree"], "worktree")`);
   `review start in the linked worktree` (start block, renamed);
   `review finalize in the linked worktree` (finalize block, renamed);
   `gate post-apply in the linked worktree` (post-apply block, renamed);
   `fixture: stage docs in the main worktree` (inline: `stageProse(Scratch["main"], "main")`);
   `review start in the main worktree` (startCapability, `scratchArgs("main", "review", "start")`, no After);
   `review finalize in the main worktree` (finalizeCapability, `scratchArgs("main", "review", "finalize")`);
   `gate pre-commit in the main worktree` (validateCapability, `scratchArgs("main", "review", "validate", "--gate", "pre-commit")`);
   `gate pre-commit in the linked worktree again` (pre-commit block, renamed).
2. `j16-detached-head` — `Detached HEAD: the whole cycle works with no branch at all`;
   `shape 3 (a guard gated on HEAD being a branch, which is not its own precondition)`;
   short cycle with `fixture: detached HEAD with staged docs` (detachedHead).
3. `j17-bare-repository` — `Bare repository: a refusal that must name what to do instead`;
   `shape 4 (a refusal naming nothing runnable) + shape 2 (a shape error read as a state error)`.
   `fixture: bare repository proven bare` (bareRepository);
   `review start in a bare repository | startCapability | review start --cwd /R | abort bydesign=operator-knowledge/run the same command again from a checkout`.
4. `j18-space-and-non-ascii-path` — `Repository path with spaces and non-ASCII: the whole cycle works`;
   `shape 1 (one operand path-canonicalized, the other not)`; short cycle with
   `fixture: repository behind a space/non-ASCII path` (awkwardPath).
5. `j19-submodule-gitlink` — `Gitlink in the candidate: a tree entry with no blob behind it`;
   `shape 1 (comparing a 160000 entry as if it had content)`; full cycle with
   `fixture: submodule staged as a gitlink` (submoduleCandidate).
6. `j20-symlink-candidate` — `Symlink in the candidate: mode 120000 whose blob is a path`;
   `shape 1 (link target read as file content on one side only)`; full cycle with
   `fixture: symlink proven recorded as a symlink` (symlinkCandidate).
7. `j21-mode-only-change` — `Mode-only change 100644 to 100755: identical blob on both sides`;
   `shape 1 (a content-only comparison sees no change at all)`; full cycle with
   `fixture: mode bit proven flipped, zero lines changed` (modeOnlyChange).
8. `j22-pure-rename` — `Pure rename: every byte identical, only the path moved`;
   `shape 1 (a rename read as one deletion plus one creation)`; short cycle with
   `fixture: rename proven detected by git` (pureRename).
9. `j23-deletion-only` — `Deletion-only candidate: nothing added anywhere`;
   `shape 1 (a candidate whose new side is empty)`; short cycle with
   `fixture: deletion proven to be the whole staged diff` (deletionOnly).
10. `j24-empty-file` — `Empty file: zero bytes, zero changed lines`;
    `shape 4 (a message describing content that is not there)`; full cycle with
    `fixture: empty blob proven empty` (emptyFile).
11. `j25-no-trailing-newline` — `File with no trailing newline: the last line has no terminator`;
    `shape 1 (one side line-terminated, the other not)`; short cycle with
    `fixture: missing terminator proven by git's own marker` (noTrailingNewline).
12. `j26-crlf-content` — `CRLF content: carriage returns survive into the staged blob`;
    `shape 1 (line endings normalized on one operand only)`; short cycle with
    `fixture: CRLF proven present in the staged blob` (crlfContent).
13. `j27-merge-in-progress` — `Merge in progress: review a conflict resolution before the merge commit exists`;
    `shape 3 (a guard gated on a clean git state rather than on its own precondition)`;
    short cycle with `fixture: MERGE_HEAD proven present after resolving` (mergeInProgress).
14. `j28-rebase-in-progress` — `Rebase in progress: detached HEAD plus a rebase state directory`;
    `shape 3 (a guard gated on a clean git state)`; short cycle with
    `fixture: rebase state directory proven present` (rebaseInProgress).
15. `j29-cherry-pick-in-progress` — `Cherry-pick in progress: CHERRY_PICK_HEAD present throughout`;
    `shape 3 (a guard gated on a clean git state)`; short cycle with
    `fixture: CHERRY_PICK_HEAD proven present after resolving` (cherryPickInProgress).
16. `j30-kill-switch-flipped-mid-review` — `Kill switch flipped between START and FINALIZE: the documented answer is that FINALIZE is refused`;
    `shape 3 (the mutate guard sits behind the start path) + shape 5 (rdd_mode.go documents a rejection the code never issues)`.
    `fixture: repo` (baseRepo); `fixture: stage docs` (`stageProse("", "flipped")`);
    `review start with reviews on` (start block); `mode disable mid-review | modeCapability | review mode disable --json --cwd /R`;
    `mode status confirms off | modeCapability | review mode status --json --cwd /R`;
    `review finalize while reviews are off` (finalize block);
    `review status while reviews are off | statusOnlyCapability | review status --cwd /R`;
    `gate pre-commit while reviews are off` (pre-commit block).
17. `j31-nonsense-mode-value` (untouched) — `Kill-switch record readable but holding a value that is not on/off`;
    `shape 2 (a correctable input read as terminal) + shape 4 (a refusal naming nothing runnable)`.
    `fixture: readable record holding "sometimes"` (nonsenseGlobalMode);
    `mode status with a nonsense value | modeCapability | review mode status --json --cwd /R`;
    `review start with a nonsense value | startCapability | review start --cwd /R | abort`.
18. `j32-recovery-of-a-recovery` — `Recovery of a recovery: the named continuation has to work twice`;
    `shape 4 (guide flow 9 step 7 — the message named a recovery that landed you back at the same denial)` (an em dash, U+2014).
    `fixture: repo` (baseRepo); `fixture: stage first docs` (`stageProse("", "one")`); start; finalize;
    `fixture: widen the candidate scope` (`stageProse("", "two")`);
    `first recovery, following exactly what the gate named | recoverCapability | recoverScopeChangeRoundTrip("review-successor-one")`;
    `fixture: widen the candidate scope again` (`stageProse("", "three")`);
    `second recovery, of the successor the first one created | recoverCapability | recoverScopeChangeRoundTrip("review-successor-two")`.
19. `j33-escalate-then-recover` — `Escalate on a failed verification, then recover once the candidate is fixed`;
    `shape 2 (an escalation is recoverable, not terminal) + shape 4 (the refusal must say the candidate has to change)`.
    `fixture: repo`; `fixture: stage docs` (`stageProse("", "escalated")`); start;
    `finalize binding a FAILED verification | finalizeFailedCapability | composite=finalizeAsFailedVerification`;
    `gate pre-commit on an escalated lineage | validateCapability | review validate --gate pre-commit --cwd /R | bydesign=operator-knowledge/change the candidate and review the fix as a successor`;
    `recover before and after fixing the candidate | recoverCapability | composite=recoverEscalated`.
20. `j34-abandon-then-start-again` — `Abandon a non-terminal lineage, then start a fresh review of the same candidate`;
    `shape 2 (an abandoned lineage must not poison the repository permanently)`.
    `fixture: repo`; `fixture: stage high-risk code` (B3 stageAuthCode); start;
    `abandon a non-terminal lineage with its V2 discarded-work binding | abandonCapability | composite=abandonNonTerminalLineage` (B3);
    `review start again after the abandonment` (startCapability, `review start`, After rememberLineage);
    `fresh active lineage remains abandonable instead of reusing the quarantined authority | abandonCapability | composite=abandonNonTerminalLineage`.
21. `j35-correction-budget-exactly-zero` — `Correction budget of exactly zero: forecasting a correction against it`;
    `shape 3 (the budget check sitting behind a different precondition) + shape 4 (guide flow 17 promises spent/remaining/total)`.
    `fixture: mode-only change, zero changed lines` (modeOnlyChange);
    `review start reporting correction_budget 0` (start, renamed); capture every lens; finalize with captured results;
    `forecast one correction line against a budget of zero | finalizeCorrectionCapability | review finalize --correction-lines 1 --cwd /R`;
    capture final evidence; finalize with captured evidence (no gate).
22. `j36-contract-right-name-wrong-version` — `Negotiated contract with the right name and a version this build does not have`;
    `shape 2 (a correctable request read as terminal) + shape 4 (the continuation must be runnable, not a category)`.
    `fixture: repo`; `fixture: stage docs` (`stageProse("", "contract")`);
    `review start with contract version v2 | startContractCapability | review start --contract lsh.review-integration/v2 --cwd /R | abort`.

**`reviewRecoveryJourneys()`**: one journey,
`j43-recovery-guard-rails-as-an-operator-meets-them` — Title
`Three correct refusals around healthy approved authority, and the one exit that works`;
Source `shape 4 (a correct refusal that names nothing runnable) + community deadlock report`.
`fixture: repo`; `fixture: stage docs` (`stageProse("", "healthy")`); start (named `review start`); finalize (named `review finalize`);
`walk into the recovery guard rails | recoverCapability | composite=recoveryWalkIntoGuardRails`;
`invalidate the healthy approved authority | recoveryInvalidateCapability | Args recoveryInvalidateHealthyApproved`;
`the refused invalidation changed nothing | (none) | composite=recoveryProveApprovalSurvived`;
`fixture: change the candidate, which is what all three asked for` (`stageProse("", "changed")`);
`recover, following exactly what the gate then names | recoverCapability | recoverScopeChangeRoundTrip("review-guardrail-successor")`.

**`zeroDeltaJourneys()`**:

1. `j72-direct-review-start-refuses-empty-candidate` — Title
   ``Direct (non-negotiated) `review start` on a clean, fully-committed worktree refuses instead of minting a zero-delta receipt``;
   Source ``issue #2586: a plain `review start` (no --contract) on a clean worktree used to create a lineage and finalize an approved receipt that inspected nothing; the empty-candidate refusal was previously negotiated-route-only``.
   `fixture: repo` (baseRepo);
   `direct review start on a clean worktree refuses, naming --base-ref | startCapability | review start --cwd /R | after=assertStderrContains("--base-ref") abort`.
2. `j101-zero-path-base-diff-stops-before-start` — Title
   `Committed-only STATUS stops an empty base-diff instead of offering a START that preflight rejects`;
   Source `issue #3102: #1641's authorized empty-root bootstrap reaches a base-diff whose selected base can equal the candidate; STATUS must return typed STOP, not fresh_target_ready`.
   `fixture: root-commit repository` (baseRepo);
   `committed-only STATUS with the root as base returns the empty-root bootstrap STOP | statusCapability | composite=requireZeroPathBaseDiffStop`.

**`lensContextBudgetJourneys()`**: `j102-status-stops-oversized-lens-context` —
Title `An unrepresentable immutable reviewer context is refused by START instead of becoming a dead lineage`;
Source `issues #2773 and #3367: a frozen candidate whose complete reviewer evidence exceeds the native budget must be refused before any authority is created`.
`fixture: repository` (baseRepo);
`fixture: staged reviewer evidence beyond the byte budget` (oversizedLensContextCandidate);
`clear any clone-local review override (a clone may only ever assert off) | modeCapability | review mode enable --scope clone --json --cwd /R`;
`negotiated START refuses the oversized frozen reviewer context without persisting authority | frozenLineageStatusCapability | composite=stopOversizedLensContextReview`.

**`waveFiveJourneys()`**: `j61-pre-pr-multi-segment-delivery-denies-without-composition` —
Title `Pre-PR multi-segment delivery composition used to rescue now denies, naming a runnable next step`;
Source `Wave 5 Slice 5 (design decision 1: DELETED edges: EvaluateCompactPrePRChain)`.
`fixture: repo with remote` (B3 baseRepoWithRemote); then for each segment
`first`/`second`/`third` with lineage constant `prePRMultiSegment<Seg>` and
marker word `one`/`two`/`three`:
`fixture: stage <seg> segment` (B3 `stageDocs("wave-five-segment-<word>")`);
`review <seg> segment | startNamedCapability | review start --lineage <lineage> --cwd /R`;
`approve <seg> segment | finalizeCapability | review finalize --lineage <lineage> --cwd /R`;
`fixture: commit <seg> segment` (B3 `commitStaged("docs: wave five segment <word>")`);
then `three delivered segments deny without composition | validateCapability | review validate --gate pre-pr --base-ref origin/main --cwd /R | after=requirePrePRMultiSegmentDenialNamesRunnableNextStep`.
No step has an After before the last.

**`issue3772Journeys()`**: `j119-global-review-mode-status-reports-persisted-source` (untouched) —
Title `#3772: global review mode status reports persisted source across fresh processes`;
Source `#3772: status must truthfully expose the persisted global source after enable and disable`.
`fixture: repository` (baseRepo); then four `modeCapability` steps:
`enable global review mode` (`review mode enable --scope global --json`, After `issue3772ModeStatus("enable", "global", "on")`);
`fresh status reports enabled global source` (`review mode status --json`, `("status", "global", "on")`);
`disable global review mode` (`review mode disable --scope global --json`, `("disable", "global", "off")`);
`fresh status reports disabled global source` (`review mode status --json`, `("status", "global", "off")`).

**`issue3776Journeys()`**: `j120-welcome-tui-runs-under-a-real-tty` (untouched) —
Title `#3776: Welcome TUI renders its stable menu under a real TTY and q exits`;
Source `#3776: PTY-backed benchmark smoke journey`.
`fixture: repository` (baseRepo);
`Welcome TUI renders its menu and quits` (no Requires; the inline TTY composite of 3.4).

**`issue3813Journeys()`**: `j122-global-review-mode-from-non-git-cwd` (untouched) —
Title `#3813: global review mode works from a non-Git cwd`;
Source `#3813: global scope has no repository dimension and must not fail after writing isolated HOME state`.
`fixture: non-Git working directory` (nonGitReviewModeCWD); then, no Requires:
`enable global review mode outside Git through a PTY` = `issue3813RunTTY("enable", "global", "on", "review", "mode", "enable", "--scope", "global", "--json")`;
`fresh status reports enabled global source outside Git through a PTY` = `issue3813RunTTY("status", "global", "on", "review", "mode", "status", "--json")`;
`disable global review mode outside Git through a PTY` = `issue3813RunTTY("disable", "global", "off", "review", "mode", "disable", "--scope", "global", "--json")`.

**`stopHookJourneys()`**: `j125-claude-code-stop-hook-reminds-once-per-candidate` —
Title `Claude Code Stop hook reminds once per session and candidate`;
Source `#4064: the hook hands the agent the STATUS preflight route instead of letting it report completion silently`.
Every non-fixture step has no Requires, Args `review stop-hook --agent claude-code --cwd <Repo>`, a stdin payload (2.7) and an inline After:

1. `fixture: repo` (baseRepo).
2. `SessionStart baselines the clean repository silently` — stdin session start; After: nonzero exit
   `stop-hook exited %d, want 0: <stderr>`; non-blank stdout `expected empty stdout on SessionStart, got: <stdout>`.
3. `fixture: stage high-risk code` (B3 stageAuthCode).
4. `an unreviewed candidate blocks with the STATUS preflight route` — stdin stop; After: the same exit message; stdout without
   `"decision":"block"` → `stdout missing "\"decision\":\"block\"": <stdout>`; without `lsh review start` →
   `stdout missing "lsh review start": <stdout>`.
5. `the same session and candidate is reminded only once` — stdin stop; silent check with
   `expected empty stdout on the repeat reminder, got: <stdout>`.
6. `an active Stop hook never reminds` — stdin stop, active; silent check with
   `expected empty stdout while stop_hook_active is true, got: <stdout>`.

Each constructor builds a fresh slice on every call.

### 3.6 Fixture outcomes

Running every fixture step of a journey in a fresh B2 sandbox (resolved root)
leaves (pinned in full by `contractB4FixtureStates`):

| Journey | Repo (under Root) | Branch | Log (newest first) | Staged status |
|---|---|---|---|---|
| j15 | `home/demo-worktree` | `feature` | `initial` | `A  docs/worktree.md`; main tree has `A  docs/main.md`; Scratch `main`, `worktree` |
| j16 | `home/demo` | detached | `second`, `initial` | `A  docs/detached.md` |
| j17 | `home/bare.git` | bare, no refs | — | — |
| j18 | `home/demo repo ñ 日本 dir` | `main` | `initial` | `A  docs/ünïcödé.md` |
| j19 | `home/demo` | `main` | `initial` | `A  .gitmodules`, `A  vendor/sub` (mode 160000) |
| j20 | `home/demo` | `main` | `initial` | `A  LINK.md` (mode 120000, `->README.md`) |
| j21, j35 | `home/demo` | `main` | `add tool`, `initial` | `M  tool.sh` (100755) |
| j22 | `home/demo` | `main` | `add guide`, `initial` | `R  docs/guide.md -> docs/handbook.md` |
| j23 | `home/demo` | `main` | `add old`, `initial` | `D  docs/old.md` |
| j24 | `home/demo` | `main` | `initial` | `A  EMPTY` |
| j25, j26 | `home/demo` | `main` | `initial` | `A  docs/nonewline.md` / `A  docs/crlf.md` |
| j27 | `home/demo` | `main` | `main side`, `shared base`, `initial` | `M  docs/shared.md`, `MERGE_HEAD` present |
| j28 | `home/demo` | detached | `other side`, `shared base`, `initial` | `M  docs/shared.md`, `rebase-merge` present |
| j29 | `home/demo` | `main` | `main side`, `shared base`, `initial` | `M  docs/shared.md`, `CHERRY_PICK_HEAD` present |
| j30, j31, j33, j36 | `home/demo` | `main` | `initial` | `A  docs/flipped.md` / `nonsense.md` / `escalated.md` / `contract.md` |
| j32 | `home/demo` | `main` | `initial` | `A  docs/one.md`, `three.md`, `two.md` |
| j34, j125 | `home/demo` | `main` | `initial` | `A  internal/auth/session.go` |
| j43 | `home/demo` | `main` | `initial` | `A  docs/changed.md`, `A  docs/healthy.md` |
| j61 | `home/demo` | `main` | the three `docs: wave five segment …` commits, `initial` | clean |
| j72, j101, j119, j120 | `home/demo` | `main` | `initial` | clean |
| j102 | `home/demo` | `main` | `initial` | `A  candidate/bulk-00.txt`, `A  candidate/bulk-01.txt` |
| j122 | `not-a-git-repo` (empty, not git) | — | — | — |

j31 also leaves `Home/.lsh/state.json` (3.2).

## 4. Invariants

- Every journey of the unit passes B2's `validateCorpus`; IDs are unique
  across the corpus (`journeys_id_collision_test.go`).
- Of the 31 journeys, 11 survive B6's retirement map into `Journeys()`: j17,
  j31, j34, j36, j72, j101, j102, j119, j120, j122, j125 (B3's manifest pins
  their order).
- Each fixture proves its edge case from git's own answer before the journey
  trusts it.
- Recovery inputs are read from the product's own output (denial, status),
  never remembered from earlier steps.
- Gate reads inside the guard-rail walk are uncounted read-backs, so only the
  operator's invocations are measured.
- No status read, recovery or TTY run here is a model run.

## 5. Seam

Built mechanically with `go/types` (`golang.org/x/tools/go/packages`,
`Tests: true`, run inside `bench/`; scratch program under
`/private/tmp/claude-501/s/834082834942/b4-spec/`), counting identifiers
declared in the nine unit files and used in other files of the module (tests
included, `bench_b4_contract_test.go` not yet present). **38 identifiers flow
out, 93 flow in.** Fields of anonymous structs count separately.

### 5.1 Identifiers the unit defines and others use

```go
// journeys_edge.go
func gitOut(sandbox *Sandbox, dir string, args ...string) (string, error)
func gitCommonDir(sandbox *Sandbox, dir string) (string, error)
func stageProse(repo, name string) func(*Sandbox) error
func linkedWorktree(sandbox *Sandbox) error
type gateDenial struct { Result; Context struct { ScopeChange struct { PredecessorLineageID; PredecessorRevision; ... } } }
func productArgsFor(r *journeyRun, parts ...string) []string
func finalizeAsFailedVerification(r *journeyRun) error
type authorityHead struct { Status string; Entries []authorityEntry }
type authorityDiscardedWork struct { CapturedLensResults []string; FindingsPresent, EvidenceRecordsPresent bool }
type authorityEntry struct { LineageID, State, Revision, SnapshotIdentity string; DiscardedWork authorityDiscardedWork }
func renderAbandonAuthorization(entry authorityEntry, actor, reason string) string
var recoverCapability, finalizeFailedCapability, finalizeCorrectionCapability, statusOnlyCapability *Capability
func edgeJourneys() []Journey

// the other eight files: their constructors
func reviewRecoveryJourneys() []Journey
func zeroDeltaJourneys() []Journey
func lensContextBudgetJourneys() []Journey
func waveFiveJourneys() []Journey
func issue3772Journeys() []Journey
func issue3776Journeys() []Journey
func issue3813Journeys() []Journey
func stopHookJourneys() []Journey
```

Users by unit:

- **B1, B2**: none.
- **B3** (16; `journeys.go`, `axis_compatibility.go`): the nine
  constructors (`Journeys()`), `gitOut` (compat base), `productArgsFor`
  (parse-refusal argv), `authorityHead`/`Entries`,
  `authorityEntry.LineageID`/`Revision`, `renderAbandonAuthorization`
  (`abandonNonTerminalLineage`).
- **B5** (15; `journeys_wave1.go`, `journeys_wave3.go`): `gateDenial` with
  `Result`, `Context`, `ScopeChange`, `PredecessorLineageID`,
  `PredecessorRevision`; `authorityHead`/`Entries`/`authorityEntry.LineageID`;
  `recoverCapability`, `finalizeCorrectionCapability`, `statusOnlyCapability`;
  `linkedWorktree` (`linkedWorktreeWithRemote`); `gitOut`; `productArgsFor`.
- **B6** (4): `gitOut`, `productArgsFor`, `recoverCapability`,
  `finalizeCorrectionCapability`.
- **B7** (15; `store_record.go`, `journeys_issue1800/2879/2995.go`):
  `authorityEntry` with every field, `authorityDiscardedWork` with every
  field, `renderAbandonAuthorization`, `gitCommonDir` (its only user),
  `gitOut`, `productArgsFor`, `stageProse`.
- **B8** (4; `journeys_issue_2031.go` and others): `finalizeAsFailedVerification`
  and `finalizeFailedCapability` (j-2031), `gitOut`, `productArgsFor`.
- **Tests**: `journeys_id_collision_test.go` (the nine constructors, mapped
  to their **file names**), `journeys_review_authority_test.go`
  (`reviewRecoveryJourneys`), `bench_b3_contract_test.go` (`authorityHead`,
  `renderAbandonAuthorization`).

Not used outside the unit: `gitDir`, `gitExpectFailure`, `globalModeRecord`,
`startContractCapability`, `recoveryInvalidateCapability`, `scratchArgs`,
every other fixture, composite and check of 3.2 to 3.4, the constants of
1.1, and `recoveryGateResult`. **`bench_b4_contract_test.go` refers to all of
these** (and to every name in 5.1): keep the names and signatures or update
that test in the same change. The partition's earlier note that `gitDir`,
`globalModeRecord` and `startContractCapability` are reused by later units
was wrong.

### 5.2 Identifiers the unit uses from the rest of the module (93)

- **B1** (9; `classify.go`, `metrics.go`): `Observation` (`ExitCode`,
  `Stdout`, `Stderr`), `ByDesignDeclaration` (`Shape`, `NextAction`),
  `ByDesignOperatorKnowledge`, `firstLine`.
- **B2** (37; `runner.go`): `Sandbox` (`Home`, `Lineage`, `Repo`,
  `Revision`, `Root`, `Scratch`; methods `env`, `git`, `initRepo`, `write`,
  `readBack`), `journeyRun` (`sandbox`; `run`, `runTTY`), `Journey` (`ID`,
  `Title`, `Source`, `Review`, `Steps`), `Step` (`Name`, `Fixture`,
  `Requires`, `Args`, `Stdin`, `Composite`, `After`, `ByDesign`,
  `AbortOnBlock`), `Capability` (`Verb`, `Flags`), `reviewOptedIn`,
  `reviewUntouched`.
- **B3** (37; `journeys.go`, `journeys_review_helpers.go`): the capability
  vars `abandonCapability`, `captureEvidenceCapability`,
  `captureResultCapability`, `finalizeCapability`,
  `finalizeEvidenceCapability`, `finalizeResultsCapability`,
  `modeCapability`, `startCapability`, `statusCapability`,
  `validateCapability`; `statusEnvelope` (`Authority.LineageID`,
  `Projection.BaseTree`/`CurrentCandidateTree`/`Paths`,
  `NextTransition.Kind`/`ReasonCode`/`Collect.Inputs`/`Execute.Operation`/`Command`);
  `baseRepo`, `baseRepoWithRemote`, `stageDocs`, `stageAuthCode`,
  `commitStaged`, `productArgs`, `rememberLineage`,
  `abandonNonTerminalLineage`, `captureAllLenses`, `captureFinalEvidence`,
  `writeScratch`, `readStatusForContract`, `printedCommandArguments`.
- **B5** (9; `journeys_wave1.go`): `reviewContractV2`,
  `startNamedCapability`, `waveGateResult` (`Result`, `Allowed`, `Reason`,
  `Context`, `Context.Denial`, `Denial.Code`).
- **B6** (1): `frozenLineageStatusCapability`.

### 5.3 File names and build tags

No file carries a build constraint. `journeys_id_collision_test.go` maps each
constructor to its file name (`journeys_edge.go`, `journeys_review_recovery.go`,
`journeys_stop_hook.go`, `journeys_wave5.go`, `journeys_zero_delta.go`,
`journeys_lens_context_budget.go`, `journeys_issue3772.go`,
`journeys_issue3776.go`, `journeys_issue3813.go`) for its messages, and
`TestJourneySourcesCoverTheWholeCorpus` requires every constructor to be
listed: keep the file-to-constructor mapping or update that test with it.

### 5.4 Names declared by test files

Non-test code must not declare names starting with `contractB4`, nor the
lists of `bench-b1.md` to `bench-b3.md` 5.4.

### 5.5 Documents and other modules

- `docs/testing/organic-review-testing-guide.md` is named in a comment of
  `edgeJourneys` as the home of cases the bench cannot build; nothing reads
  it from this unit.
- The partition (`bench-partition.md`) lists the unit; its B4 row reflects
  5.1.

## 6. Tests

Existing tests that cover B4:

| Test file | What of B4 | Superseded by the contract test? |
|---|---|---|
| `journeys_review_authority_test.go` | `TestReviewRecoveryGuardRailsPreserved`: j43's ID and step names | Yes, that test. Keep `TestRetiredSDDSourceAbsent` (not B4) and the portable authority tests (B5/B6 driven pins). |
| `journeys_id_collision_test.go` | IDs of the nine constructors unique across files | No: corpus-wide. |
| `report_test.go`, `report_dead_end_test.go` | use `j17-bare-repository` only as a literal ID in report fixtures | No: B1/B2 report tests. |
| `bench_b3_contract_test.go` | `authorityHead` and `renderAbandonAuthorization` through j14's abandon drive | No: B3's pin; B4 pins the bytes directly. |
| `journeys_manifest_test.go` | the live IDs in the manifest | No: corpus-wide. |

Added: `bench/bench_b4_contract_test.go`, 26 tests (`TestContractB4…`). A
scripted shell stand-in replaces the binary: it answers the n-th process
start (counted or not) with a scripted stdout, stderr and exit code, records
its working directory, and can read one byte of terminal input, so argv,
order, cwd, counting, read-backs and model-run marks are observed through
`journeyRun`'s accumulator, and the TTY journeys run on a real pty through
B2's runner. Coverage: constants and the six capabilities; which journeys are
live; every journey of the nine constructors field by field with each `Args`
evaluated and the function each Fixture, Composite and After references;
which steps record the lineage; every journey's fixtures run against real git
with the repository, index modes, mid-operation markers and file contents
pinned; the linked-worktree topology; the global mode record bytes; the
oversized candidate; the `stageProse` binding oddity; the awkward-path proof
under a symlinked root; `gitOut` (trim, env, untraced, failure text and
stdout), `gitDir`, `gitCommonDir`, `gitExpectFailure`,
`requireMidOperationMarker`; `productArgsFor`, `scratchArgs`, the invalidate
builder; the authority, denial and mode-record JSON and the abandon
authorization bytes; every composite and check of 3.4 with each message;
the welcome exchange and both TTY journeys.

### Not pinned by a test

- Real journeys against a built `lsh` (the partition's per-unit driven run:
  `lsh-bench run --binary <lsh> --only <ids>` with the eleven live IDs).
- Proof failures that need a misbehaving git or filesystem (the messages of
  `linkedWorktree`, `detachedHead`, `bareRepository`, `submoduleCandidate`,
  `symlinkCandidate`, `modeOnlyChange`, `pureRename`, `deletionOnly`,
  `emptyFile`, `noTrailingNewline`, `crlfContent`, `rebaseInProgress`,
  `nonsenseGlobalMode`): specified in 3.2, never triggered. Fixture write
  failures likewise.
- The `%+v` text of `waveGateResult` when `Denial` is non-nil (it prints a
  pointer address, 7.7).
- `welcomeTTYExchange`'s write-error path, and the TTY composites'
  exit-code messages (unreachable through B2's runner, 7.6).
- How B2 delivers `Step.Stdin` and the pty transcript framing (B2's spec).
- `journeys_issue3776`'s Welcome screen text itself (only the two marker
  strings matter).

## 7. Defects and oddities (pinned as-is)

1. **`stageProse("", name)` binds its first repository.** The builder
   stores the sandbox's `Repo` into its own `repo` on the first call, so a
   reused builder keeps writing into the first sandbox. Every journey builds
   fresh values, so no run notices today.
2. **`awkwardPath`'s proof needs a resolved root.** git reports a resolved
   toplevel and the fixture compares it with the unresolved path, so under a
   symlinked root (macOS `/var` → `/private/var`) it fails; `Repo` is not
   moved when it does.
3. **`gitOut` re-implements B2's untraced environment**, trims only
   trailing `\n`, and returns the untrimmed stdout on failure.
4. **Most of the unit is dead data.** 20 of its 31 journeys (j15, j16,
   j18–j30, j32, j33, j35, j43, j61; 18 of the 22 edge journeys) are removed
   by B6's retirement map, so most fixtures and the recovery composites run
   only in tests.
5. **Capability declarations do not match the argv.** j61's `approve`
   steps declare `finalizeCapability` (`--cwd`) but pass `--lineage`; j102
   declares B6's eight-flag `frozenLineageStatusCapability` for a status read
   that uses `--contract` and `--next-transition` only; j43's
   `the refused invalidation changed nothing` and the TTY and stop-hook steps
   declare nothing.
6. **The TTY composites' exit-code checks are unreachable on a nonzero
   exit**: B2's `runTTY` already returns `exit status <n>` as its error, which
   the composites return first.
7. **`%+v` of `waveGateResult` prints the `Denial` pointer's address** when
   the denial is present, so that message is not reproducible.
8. **`issue3772ModeStatus` checks the scope only for `status`**
   (`&&` binds tighter than `||`); `issue3813ModeStatus` never checks it.
9. **`issue3813ModeStatus`'s HOME check is a string prefix test**
   (`/a/rootless` passes under `/a/root`), and its `.git` message prints
   `<nil>` when `.git` exists.
10. **The consent rewrite recognizes only the exact `--consent=relay`
    word**, and rewrites every occurrence; `--consent relay` fails as "did
    not request consent".
11. **Recovery drives ignore the results of their recover, finalize and
    validate runs**; `recoverEscalated` checks only the first entry while
    `recoveryWalkIntoGuardRails` demands exactly one.
12. **The guard-rail read-back puts `--cwd` before `--gate`**, unlike every
    `productArgsFor` argv.
13. **`requireZeroPathBaseDiffStop` prints the whole envelope with `%#v`**,
    including B3's unexported `rawJSON` field.
14. **`rebaseInProgress` does not re-check its marker after resolving**,
    unlike merge and cherry-pick; it accepts either rebase backend.
15. **`nonsenseGlobalMode` writes `"installed_agents": null`**, a field the
    fixture otherwise never sets.
16. **The lens-budget fixture writes 4.8 MB** (two 2.4 MB files).
17. **`edgeJourneys`' comment says "reproducible on Linux"**; the fork is
    macOS-only and the fixtures run there.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `bench/journeys_id_collision_test.go` | deleted; rewritten as `bench/corpus_integrity_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_manifest_test.go` | deleted; rewritten as `bench/corpus_manifest_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_review_authority_test.go` | deleted; rewritten as `bench/driven_authority_journeys_test.go` (`bench-tests-t1.md`) |
| `bench/report_dead_end_test.go` | deleted; its tests are covered by the bench contract tests (`bench-tests-t1.md`) |

It also names 2 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestRetiredSDDSourceAbsent`, `TestReviewRecoveryGuardRailsPreserved`.
