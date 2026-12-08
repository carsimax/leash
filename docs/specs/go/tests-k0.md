# K0: shared test scaffolding moved out of covered files

Unit K0 rewrites, clean-room, the TestMain functions and test helpers that live in inherited test files marked
`covered` in `test-triage.tsv` but that kept test files (keep categories, `unsure`, and the branch's own
`*_contract_test.go`) still need. A writer builds the new files from this document alone. Then the covered files
can be deleted without breaking compilation or removing a sandbox.

**Snapshot.** Branch `feat/own-license-rewrite` at `0e5a2680d`, rechecked unchanged at `d89458eaf`. Covered set: the 406 rows of
`docs/specs/go/test-triage.tsv` with category `covered`. Recompute before acting (see "Method").

## Summary

| Package | TestMains | Helpers (direct + closure) | Source lines today | New file(s) | Est. new lines |
|---|---:|---:|---:|---|---:|
| internal/cli | 0 | 42 (40 + 2) | 613 | `internal/cli/testhelpers_test.go` | 650 |
| internal/reviewtransaction | 1 | 40 (33 + 7) | 841 | `internal/reviewtransaction/testmain_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go` | 150 + 720 |
| internal/components/communitytool | 1 | 0 (helper-process mode dropped) | 36 | `internal/components/communitytool/testmain_test.go` | 30 |
| internal/components/engram | 0 (dropped, see below) | 1 | 9 | `internal/components/engram/testhelpers_test.go` | 10 |
| internal/update | 1 | 0 | 17 | `internal/update/testmain_test.go` | 25 |
| internal/update/upgrade | 1 | 0 | 25 | `internal/update/upgrade/testmain_test.go` | 35 |
| internal/components/uninstall | 0 | 1 type + 1 method | 10 | `internal/components/uninstall/snapshotter_stub_test.go` | 20 |
| internal/managedownership (package `managedownership_test`) | 0 | 3 | 12 | `internal/managedownership/ledger_helpers_test.go` | 25 |
| internal/tui | 0 | 1 | 6 | `internal/tui/testhelpers_test.go` | 15 |
| **total** | **4 kept + 1 dropped** | **89** | **1,569** | 10 files | **about 1,680** |

"Direct" means used by a kept test file of the same package. "Closure" means used only by another K0 helper, so it
has to move too. All proposed file names are free in the tree today.

## Method

Mechanical, with `go/packages` and `go/types` over every test package variant (`Tests: true`, default build tags on
darwin). The scratch analyzer is in `/private/tmp/claude-501/s/395677239974/k0-spec/` (`main.go`, input
`covered.txt`, output `donors2.tsv`). It does three things:

1. It records every package-level object (func, method, type, var, const) declared in a covered file.
2. It resolves every identifier use in every test file through `TypesInfo.Uses`. A use from a non-covered file of an
   object declared in a covered file makes that object a direct donor.
3. It follows references inside donor declarations to other covered-file objects, plus methods attached to donor
   types, to get the closure.

Cross-check: `go vet -overlay` with each covered file replaced by a bare `package` clause reports only names that
are in this set. Run `go build ./k0 && ./k0 <repo> covered.txt` from the scratch folder to recompute.

No covered file has a `func init()`, a `var _ =` initializer, a `//go:build` constraint or a GOOS file suffix, so
the TestMains below are the only process-wide setup that gets lost.

**Stale entries in `test-triage-donors.txt`.** `claudeAdapter` in `permissions`, `persona`, `reviewassets` and
`skills`, and `snapshotTree` in `reviewassets`, are no longer needed: every remaining user of them is itself
covered. Only `engram`'s `claudeAdapter` survives. The old list also left out the closure items marked "closure"
below.

## Conventions for every helper

- Every helper that takes `t *testing.T` calls `t.Helper()` first and fails with `t.Fatal`/`t.Fatalf` (never
  `panic`, never a returned error) unless this document says otherwise.
- "Users" lists kept test files without the `_test.go` suffix. `(C)` marks a branch contract test. Long lists are
  given as counts here and in full in the appendix.
- Keep each identifier name and signature exactly: about 300 call sites depend on them. Bodies and comments are
  free.
- Marked **[replaceable]**: an existing contract helper (or the standard library) already does the same thing.
  Recreating it is still the low-risk path, because rewriting call sites belongs to the K units, not to K0.

---

## internal/reviewtransaction (package `reviewtransaction`)

### File `testmain_test.go`: TestMain, repository template, git and file helpers

#### TestMain (from `snapshot_test.go:30-47`)

The process-wide sandbox for the whole package, the `rt_t1` to `rt_t14` contract tests included.

- Before `m.Run`: create a directory with `os.MkdirTemp("", "lsh-reviewtransaction-test-home-*")`, then
  `os.Setenv("HOME", dir)` and `os.Setenv("USERPROFILE", dir)`. Any error panics.
- After `m.Run`: if the repository template directory (below) was created, remove it; remove the temporary home;
  then `os.Exit(code)`.
- It does not call `testenv.Isolate()`, does not touch `XDG_CONFIG_HOME`, `GIT_CONFIG_*` or `LSH_HOME`, and sets
  no flags. **Optional hardening, a behavior change for the owner to approve:** also call `testenv.Isolate()`
  first, so that an exported `XDG_CONFIG_HOME` cannot point git at the developer's `$XDG_CONFIG_HOME/git/config`.
- The original declares more package vars next to the template vars (merge-tree probe state). Kept files do not
  use them; do not recreate them.

**Without it:** every `git` subprocess in the package reads the developer's `~/.gitconfig` (signing, hooks,
template dir, default branch), and production code that resolves the home directory (review-mode state under
`~/.lsh`) reads and writes the real one.

#### Template state (closure; from `snapshot_test.go:22-24`)

Three package vars: a `sync.Once`, the template directory path (string, empty until built) and the build error.
TestMain reads the path for cleanup.

#### `snapshotRepoTemplate() (string, error)` (closure)

Builds once per process (guarded by the `sync.Once`) a committed git repository that every `initSnapshotRepo`
copies:

1. `os.MkdirTemp("", "lsh-snapshot-repo-*")`. This directory is not symlink-resolved.
2. Run, in order, through `runSnapshotGit`: `init`; `config --local maintenance.auto false`;
   `config user.email snapshot@example.com`; `config user.name "Snapshot Test"`; `config core.autocrlf false`.
3. Write `tracked.txt` = `base\n` and `deleted.txt` = `delete me\n` (mode 0644).
4. `add -- tracked.txt deleted.txt`, then `commit -m base`.

On any failure it removes the directory and stores a wrapped error (`create template directory: …`,
`write <name> fixture: …`, or the git error). It returns the cached path and the cached error on every call. The
default branch name comes from git's own default, because HOME is the empty sandbox.

#### `initSnapshotRepo(t *testing.T) string`

Users: 37 kept files, including contract tests `rt_t1`, `rt_t2`, `rt_t3`, `rt_t4`, `rt_t6`, `rt_t8`, `rt_t12`,
`rt_t13`. Closure for 7 fixtures.

Gets the template (on error `t.Fatalf("snapshot repo template: %v")`), creates the destination with
`canonicalTempDir(t)` (kept file `fixture_identity_helpers_test.go`: a symlink-resolved `t.TempDir()`), and copies the
whole template, `.git` included, with `os.CopyFS(dest, os.DirFS(template))`. Returns the canonical path. Result:
a clean worktree with one commit holding `tracked.txt` and `deleted.txt`, identity `Snapshot Test
<snapshot@example.com>` in local config.

#### `runSnapshotGit(repo string, args ...string) error`

Users: `rt_t12_contract` (C). Closure for the template and `initRepositoryIdentityLeaseWorktree`.

Runs `git -C <repo> <args…>` with combined output. No `t`: on failure it returns
`fmt.Errorf("git %v: %w\n%s", args, err, output)`; on success nil. Output is discarded.

#### `gitSnapshot(t *testing.T, repo string, args ...string) string`

Users: 9 kept files, contract tests `rt_t3`, `rt_t4`, `rt_t8`.

Runs `git -C <repo> <args…>` with combined output, fails with `git <args>: <err>\n<output>`, and returns the
output **untrimmed** (callers trim). Near `contractT11Git` (rt_t11), but that one trims and uses `cmd.Dir`, so it
is not a drop-in replacement.

#### `gitSnapshotEmptyTree(t *testing.T, repo string) string`

Users: `rt_t3_contract` (C). Runs `git -C <repo> mktree` with empty stdin and returns the trimmed object id of
the empty tree; fails with `git mktree: <err>\n<output>`.

#### `requireSnapshotGit(t *testing.T)`

Users: 8 kept files, contract tests `rt_t3`, `rt_t4`, `rt_t6`, `rt_t8`, `rt_t12`. Skips the test with
`uses real git commands` when `testing.Short()`; otherwise does nothing.

#### `writeSnapshotFile(t *testing.T, repo, name, content string)`

Users: 23 kept files, contract tests `rt_t4`, `rt_t8`. Creates `filepath.Join(repo, name)`'s parent with
`MkdirAll(…, 0o755)` and writes `content` with mode 0644; fails with `MkdirAll(<path>): …` or
`WriteFile(<path>): …`. **[replaceable]** by `contractT10Write` (rt_t10), which has the same effect (it takes a
full path, so callers would join first).

#### `commitSnapshotFile(t *testing.T, repo, name, content string)`

Users: `rt_t8_contract` (C). `writeSnapshotFile`, then `git add <name>`, then `git commit -qm "update <name>"`
through `gitSnapshot`.

#### `initRepositoryIdentityLeaseWorktree(t *testing.T) (primary, linked string)`

Users: `rt_t12_contract` (C). `requireSnapshotGit`; `primary := initSnapshotRepo(t)`;
`linked := <t.TempDir()>/linked` (not canonicalized); `runSnapshotGit(primary, "worktree", "add", "-b",
"identity-lease-linked", linked, "HEAD")`, with `t.Fatal` on error; registers a cleanup that runs `worktree remove
--force <linked>` and ignores its error. Returns both paths.

### File `compact_testfixtures_test.go`: compact-store fixtures

Shared dependencies that stay where they are (kept files or production): `newCompactTestState`,
`newCompactTestStateWithIntended` (`compact_store_test.go`), `captureCompactLens` (`compact_active_authority_test.go`),
`hash(char)` (`fixture_identity_helpers_test.go`: `sha256:` plus 64 copies of the character), `canonicalTempDir`, and production
`supportedLenses`, `isSevereSeverity`, `makeCompactRecord`, `deriveCompactCapturePhaseRevision`,
`reviewAuthorityRoot`, `prepareCompactTerminalConsumption`, `compactPolicyContentHash`,
`compactRecoveredEvidenceReferences`, `compactProviderReviewerResult`, `compactAdmittedRefuterValue`, and the
`CompactStore` fields `repo` and `Dir`.

#### Atomic start

- `compactAtomicRequestForState(t, ctx context.Context, repo string, state CompactState) CompactAtomicStartRequest`
  (closure). Opens `OpenRepositoryIdentityLease(ctx, repo)` (fatal on error). Builds a selector `Target` from
  `state.InitialSnapshot`: same `Kind` and `Projection`, copies of `IntendedUntracked` and `LedgerIDs` (an empty list becomes nil, which the store's idempotent replay depends on), and
  `BaseRef = BaseTree` only when the kind is `TargetBaseDiff`, `TargetBaseWorkspaceOverlay` or `TargetFixDiff`.
  Returns the request with `State: state` and a binding of: lineage = `state.LineageID`, worktree identity =
  `lease.Identity().RepositoryRef`, target identity = the snapshot identity, the selector, `PolicyHash`,
  `Tier = RiskLevel`, a copy of `SelectedLenses` (empty becomes nil), `OriginalChangedLines`, `CorrectionBudget`,
  `CorrectionBudgetPolicy`.
- `compactAtomicStartFixture(t, repo, lineage string) CompactAtomicStartRequest`. Users: `rt_t2_contract` (C).
  `newCompactTestState(t, repo, lineage)`, then the same request as above with `context.Background()`, lineage
  taken from the argument. It can call the function above.
- `createAtomicCompactAuthority(t, ctx, repo string, state CompactState) (CompactAtomicStartResult, error)`. Users:
  `authority_disposition_execute`, `compact_abandon`, `compact_scope_recovery`. Opens
  `CompactAuthoritativeStore(ctx, repo, state.LineageID)`. A store error is **returned**, not fatal. Then returns
  `store.CreateOrReplayAtomicStart(ctx, compactAtomicRequestForState(…))` as is.
- `compactAtomicStartStore(t, repo, lineage string) CompactStore`. Users: `rt_t2_contract` (C).
  `CompactAuthoritativeStore(context.Background(), repo, lineage)`, fatal on error.

#### Reviewing authorities

- `startReviewingCompactAuthority(t, repo string, state CompactState) (CompactState, CompactStore)`. Users: 9 kept
  files, including `rt_t8_contract` (C). `createAtomicCompactAuthority` with `context.Background()` (fatal on
  error); fatal with `fresh fixture start for lineage %q replayed existing authority` when `Replayed`; opens the
  authoritative store; returns `started.Record.State` and the store.
- `startReviewingCompactFixture(t, repo string, state CompactState) (CompactState, CompactStore)`. Users:
  `compact_forged_authorization`, `selectorless_committed_correction_binding`. Sets `state.CapturePhaseRevision`
  from `deriveCompactCapturePhaseRevision(state)`, opens the store with `t.Context()`, writes the first record with
  `store.Replace("", "review/start", state)`, returns the updated state and the store. No atomic worktree binding.
- `newCompactFixtureStateForTarget(t, repo, lineage string, target Target) CompactState`. Users:
  `compact_scope_recovery`, `compact_store`, `selectorless_committed_correction_binding`. Builds the snapshot with
  `SnapshotBuilder{Repo: repo}.Build(ctx, target)`, classifies with `ClassifySnapshotRisk` (risk and changed lines),
  picks lenses (none for low, `[LensReliability]` for medium, a copy of `supportedLenses` for high), and returns
  `NewCompactState(Start{lineage, ModeOrdinaryBounded, Generation 1, snapshot, PolicyHash hash("1"), risk, lenses,
  &lines})`.
- `startReviewingFixtureLineage(t, repo, lineage, content string) string`. Users: `compact_scoped_walks`. Writes
  `<lineage>.txt` with `content` (writeSnapshotFile), builds the state for `Target{Kind: TargetCurrentChanges,
  IntendedUntracked: [<lineage>.txt]}`, starts it with `startReviewingCompactAuthority`, returns `lineage`.
- `newUnachievableLensFixtureState(t, repo, lineage string) CompactState`. Users: `rt_t8_contract` (C). Snapshot of
  `TargetCurrentChanges` with an empty non-nil `IntendedUntracked`; the changed-line count from
  `ClassifySnapshotRisk` (its risk is ignored); `NewCompactState` with `RiskHigh` forced, every supported lens,
  generation 1, `PolicyHash hash("1")`, `ModeOrdinaryBounded`.

#### Capture and completion

- `compactReviewViewClassifications(view CompactReviewView) []FindingEvidence` (closure). For each finding in
  `view.Findings`, in order, append `view.Classifications[finding.ID]` when present. Returns a non-nil slice.
- `captureAndCompleteCompactReview(t, store CompactStore, state CompactState, input CompactReviewInput)
  (CompactState, CompactRecord)`. Users: 6 kept files. Preconditions (fatal): state is `StateReviewing` and
  `len(input.LensResults) == len(state.SelectedLenses)`; classification finding ids are unique; each result's lens
  matches the selected lens at that position. For each result, every finding with severe severity
  (`isSevereSeverity`) must have a classification (fatal otherwise) and gets that classification's `Class` as
  `EvidenceClass` and its `Causality` as `CausalDisposition`. The findings are copied, then captured with
  `captureCompactLens(t, store, state, order, findings...)`. Then the record is reloaded. If
  `input.RefuterOutcomes` is not empty, it captures them with `store.CaptureAdmittedRefuterResult` (expected revision =
  the state's capture-phase revision, target = initial snapshot identity, request hash `hash("f")`, payload = JSON
  of the admitted refuter value with those results), then reloads again. Finally it calls `state.CompleteReview` with
  the lens results and refuter outcomes from `state.CompactReviewView()` and the classifications from the helper
  above. It returns the completed state **in memory, not persisted** and the last loaded record (its revision is the
  one to `Replace` against).
- `compactLensCaptureRequest(t, store, state CompactState, order int, findings ...Finding)
  CompactAdmittedReviewerResultRequest`. Users: `compact_active_authority`, `compact_causality`,
  `compact_result_reopen`. Frozen context from `SnapshotBuilder{Repo: store.repo}.FrozenCandidateContext(t.Context(),
  state.InitialSnapshot)`; lens = `SelectedLenses[order]`; subject from `NewArtifactSubject(state,
  state.CapturePhaseRevision, frozen, lens, order, "")`; result = that lens, a copy of the findings (non-nil) and
  evidence `["inspected the complete frozen candidate scope"]`; candidate-causal ids are the severe findings whose
  disposition is introduced, behavior-activated or worsened; inspection is completed over a copy of the snapshot
  paths. The raw payload is the JSON of the provider reviewer result (subject hash, inspection, lens, findings,
  evidence) plus `\n`. The request carries the expected revision, target identity, frozen context, subject,
  inspection, result, causal ids and raw payload. It does not submit anything.
- `captureAdmittedCorrectionFinding(t, store, state CompactState, finding Finding) LensResult`. Users:
  `targeted_validation_request`; closure for `accountingRecoveryReferenceFixture`. The same construction for lens
  position 0 with exactly `[finding]` and causal ids `[finding.ID]`. It submits through
  `store.CaptureAdmittedReviewerResult(t.Context(), …)` (fatal on error) and returns `capture.LensResult`.
- `compactReviewerCaptureFixture` (type, closure): unexported struct with fields `store CompactStore`,
  `state CompactState` and `request CompactAdmittedReviewerResultRequest`. Users read those field names.
- `newCompactReviewerCaptureFixture(t, lineage string) compactReviewerCaptureFixture`. Users: 6 kept files,
  including `rt_t7_contract` (C). It starts from `initSnapshotRepo`. It writes `internal/a.go` and `internal/b.go`,
  each `package internal\n\nfunc Value() int { return 1 }\n`, adds and commits them (`add -- …`,
  `commit -m "add go fixture"`), then rewrites both with `return 2` and leaves them uncommitted. It builds the state
  with `newCompactTestState` and requires exactly one selected lens, `LensReliability` (fatal `fixture lenses = %v`).
  It persists the state with `store.Replace("", "review/start", state)`. The prepared request (not submitted) has
  lens position 0, findings `[]`, evidence `["inspected internal/a.go:1 against the complete frozen candidate"]`, a
  completed inspection over the snapshot paths, causal ids `[]` and the raw payload built as above.

#### Lifecycle fixtures

- `correctionRequiredCompactAuthority(t, repo, lineage string) (CompactState, CompactStore, CompactRecord)`. Users:
  `compact_scope_recovery`, `rt_t1_contract` (C). Writes `tracked.txt` = `base\none\ntwo\nthree\nwrong\n`,
  builds `newCompactTestState` (fatal if no lens), starts it with `startReviewingCompactFixture`. It gives every lens
  an empty result with evidence `["reviewed"]`, except the first lens, which gets one finding: id `R3-001`, location
  `tracked.txt:5`, severity `CRITICAL`, claim `wrong value`, proof `candidate-only failure`. The finding is
  classified deterministic, introduced, with proof `changed hunk`. It completes through
  `captureAndCompleteCompactReview`, requires `StateCorrectionRequired`, persists with
  `Replace(record.Revision, "review/complete-review", state)`, and reloads. Returns the state, the store and the
  reloaded record.
- `escalatedCompactAuthorityFixture(t, repo, lineage string) (CompactState, CompactStore, CompactRecord)`. Users:
  `status`. The same shape, with `tracked.txt` = `base\none\ntwo\nthree\nfour\n`. The finding's claim is
  `reviewer evidence remains inconclusive` with proof `candidate inspection was inconclusive`, classified
  insufficient, causality unknown, proof `insufficient evidence`. It requires `StateEscalated`.
- `persistHistoricalFailedValidatorAuthority(t, lineage string) (repo string, CompactState, CompactRecord)`. Users:
  `target_status`. It writes an on-disk shape the current code no longer produces:
  1. Run `initSnapshotRepo`, then `correctionRequiredCompactAuthority`, then `BeginCorrection(1)`.
  2. Write `tracked.txt` = `…fixed\n`, then build a `TargetFixDiff` snapshot (base = the current candidate tree,
     the initial intended-untracked list, the ledger = `FixFindingIDs`).
  3. Set one correction attempt: that snapshot, proposed and actual lines 1, the fix-delta hash. Its original
     criteria are passed with evidence `hash("6")`; its correction regression is not passed, with evidence
     `hash("7")`.
  4. Set state `CorrectionRequired`, current snapshot = fix, cumulative lines 1, proposed and actual lines nil,
     `FixDeltaHash = EmptyFixDeltaHash`, original criteria and correction regression nil.
  5. `Validate()`, then `makeCompactRecord`, then overwrite `store.StatePath()` (0644) directly.
- `receiptFreeLastEventClosedCompactState(t, repo, lineage string, intended []string) CompactState`. Users:
  `target_status`. `newCompactTestStateWithIntended`, start through `startReviewingCompactAuthority`, empty results
  for every lens, complete through `captureAndCompleteCompactReview`, then `CloseCleanReviewOnLastEvent()`. It
  returns the closed state without persisting it, and writes no receipt.
- `approvedCompactAcknowledgementFixture(t, lineage string) (repo, authorityBase string, CompactStore,
  ApprovedCompactAcknowledgement)`. Users: `rt_t8_contract` (C). `initSnapshotRepo`; the base from
  `reviewAuthorityRoot(ctx, repo)` (first return value); start a `newCompactTestState` through the atomic start;
  empty results; complete; `CloseCleanReviewOnLastEvent`; then `CommitApprovedCompactAcknowledgement(ctx, store,
  record.Revision, "review/complete-review", state)`.
- `acknowledgedPredecessorFixture(t) (repo, baseCommit string)`. Users: `rt_t8_contract` (C). It runs
  `requireSnapshotGit` and `initSnapshotRepo`, records HEAD as the base commit, then commits `feature.go` =
  `package feature\n\nfunc Run() {}\n` with message `feature`. The acknowledged snapshot is
  `buildCommittedRange(base)`. Through `reviewAuthorityRoot` it writes the terminal consumption fact with
  `prepareCompactTerminalConsumption(base, root, record)`, where the record holds only lineage
  `review-0123456789abcdef` and current snapshot = the acknowledged snapshot. It then asserts that
  `CompactTargetConsumed(ctx, repo, identity)` is true (fatal otherwise). No authority directory remains.
- `buildCommittedRange(t, repo, baseCommit string) Snapshot`. Users: `rt_t8_contract` (C).
  `SnapshotBuilder{Repo}.BuildStoredSnapshot(ctx, Target{Kind: TargetBaseDiff, BaseRef: baseCommit})`.
- `admittedArtifactFixture(t) (ArtifactSubject, FrozenCandidateContext, ArtifactAdmissionRequest)`. Users:
  `rt_t7_contract` (C). It runs `requireSnapshotGit` and `initSnapshotRepo`, then makes two commits:
  - Commit `add admission fixtures`: `internal/a.go` = `package internal\n\nconst value = 1\n`,
    `internal/secret.go` = `package internal\n`, `secret.go` = `package secret\n`.
  - Commit `candidate`: `a.go` changed to `value = 2`, and a new `internal/b.go` = `package internal\n`.

  Both commits use `add -A --` and `commit -m`. The snapshot is `TargetExactRevision` at HEAD. It builds the frozen
  context and a state with lineage `review-artifact-subject`, lenses `[reliability, readability]` and that initial
  snapshot. The subject is `NewArtifactSubject(state, "sha256:"+64×"2", context, LensReliability, 0, "")`. The
  request holds:
  - the expected subject, the frozen context, and the canonical hash = the subject hash;
  - a completed inspection of `internal/a.go`, `internal/b.go`;
  - a reliability result with finding `R3-001` (lens `reliability`, location `internal/a.go:7`, severity
    `WARNING`, claim `the candidate loses the retry error`, proof `diff: internal/a.go:7`) and evidence
    `inspection: internal/a.go:7 and internal/b.go:1` and `test: go test ./internal/reviewtransaction`;
  - raw payload `review complete\n{"subject_hash":"<hash>"}`;
  - canonical payload `{"findings":[],"evidence":["inspection"]}\n`.
- `accountingRecoveryReferenceFixture(t) (CompactState, CompactRecoveredEvidence, TargetedValidationRequest)`.
  Users: `rt_t8_contract` (C). It builds an escalated predecessor whose actual correction lines (2) exceed the
  native count (1):
  1. Repo with `tracked.txt` = `base\nwrong\n`; state `newCompactTestState(…, "accounting-reference-predecessor")`.
  2. Frozen policy content `frozen accounting recovery policy`, with its content hash as `PolicyHash`; correction
     budget 1; budget policy `""`.
  3. Set the capture-phase revision, then seed it with `writeCompactFixtureRecord`.
  4. Capture finding `R3-001` (reliability, `tracked.txt:2`, CRITICAL, claim `wrong value`, proof
     `changed hunk causes failure`, deterministic, introduced) with `captureAdmittedCorrectionFinding`. Reload.
  5. `CompleteReview` with the view's lens results and that one classification. Replace with
     `review/complete-review`. `BeginCorrection(1)`. Replace with `review/begin-fix`.
  6. Write `tracked.txt` = `base\nfixed\n` and build a `TargetFixDiff` snapshot (initial projection, base = current
     candidate tree, initial intended-untracked list, ledger = fix finding ids). Build the targeted validation request
     with `BuildTargetedValidationRequestFromSnapshot`. Capture `{"outcome":"passed"}` with
     `CaptureAdmittedTargetedValidatorResult`. Reload.
  7. `CompleteCorrection(fix, 1, …)`: the ledger ids; empty fix-caused findings and follow-ups; original criteria and
     regression both passed with evidence `hash("2")` and `hash("3")` and the fix-delta hash; the request hash; the
     fix identity.
  8. In memory only: state `Escalated`, `CorrectionAttempts[0].ActualLines = 2`, cumulative lines 2, actual lines
     pointer 2. Then `Validate()`.

  It returns that state, the recovered evidence (schema `CompactRecoveredEvidenceSchema`, relation changed-scope,
  path relation same, the predecessor's initial target identity, native correction lines 1, the references from
  `compactRecoveredEvidenceReferences`) and the request.
- `cloneCompactRecoveredEvidence(value) CompactRecoveredEvidence`. Users: `rt_t8_contract` (C). Copies the value
  with a fresh copy of `AdmittedRoleReferences`. A nil slice comes back nil.

#### Raw record writes

- `writeCompactFixtureRecord(t, store CompactStore, state CompactState) CompactRecord`. Users: 9 kept files.
  `makeCompactRecord(state)`, `MkdirAll(store.Dir, 0o755)`, write the payload to `store.StatePath()` (0644), and
  return the record. It does not go through the store's locking.
- `persistSemanticallyInvalidCompactState(t, store CompactStore)`. Users: `compact_scoped_walks`. Reads
  `StatePath()`, replaces the first `"state": "reviewing",` with `"state": "invalidated",` (fatal when nothing
  changed) and writes it back (0644). The checksum then fails too, but semantic validation runs first.
- `truncateCompactStateFile(t, store CompactStore) []byte`. Users: `compact_abandon`. Overwrites `StatePath()`
  (0644) with the first half (`len/2`) of its bytes and returns the bytes written.

---

## internal/cli (package `cli`)

### File `testhelpers_test.go`

The package already has its sandbox: `protocol_probe_test.go` (kept, `unsure` scaffolding) holds `TestMain`. It
runs `testenv.Isolate`, unsets `LSH_CHANNEL`, sets HOME and USERPROFILE to a temporary directory, and stubs the
engram download. K0 adds no TestMain here.

#### Repository and git

- `canonicalReviewCLITempDir(t) string`. Users: `review_atomic_start_integration`; closure. Returns
  `filepath.EvalSymlinks(t.TempDir())`, fatal on error. **[replaceable]** by `contractC3Dir` (cli_c3) or
  `contractC4Dir` (cli_c4), which are identical.
- `runReviewCLIGit(t, repo string, args ...string) string`. Users: 57 kept files, including `cli_r3_contract` (C).
  Runs `git -C <repo> <args…>` with combined output and returns it **untrimmed**; fails with
  `git <args>: <err>: <output>`. The contract `contractR*Git` helpers differ: they trim, inject `-c` identities or
  return nothing. Not a drop-in.
- `initReviewCLIRepo(t) string`. Users: 81 kept files, including `cli_r3_contract` and `cli_r7_contract` (C). In
  `canonicalReviewCLITempDir`: `init -q`; `config user.email test@example.com`; `config user.name Test`;
  `config core.autocrlf false`; write `tracked.txt` = `base\n` (0644); `add tracked.txt`; `commit -qm base`. Returns
  the canonical path. `contractR9Repo` (cli_r9) builds the same tree but sets the identity per command rather than in
  local config, so later plain `git commit` calls by users would fail. Not a drop-in.
- `configureCLIReviewPublicationRemote(t, repo, branch string)`. Users: `review_unborn`. `clone --bare <repo>
  <t.TempDir()>/origin.git` (run with `-C repo`), `remote add origin <that path>`,
  `config branch.<branch>.remote origin`, `config branch.<branch>.merge refs/heads/<branch>`.
- `reviewCLIAuthorityRoot(t, repo) string`. Users: 13 kept files. `rev-parse --path-format=absolute
  --git-common-dir`, trimmed and `filepath.Clean`ed, joined with `lsh/review-transactions`.
- `reviewCLICompactStoreDir(repo, lineage string) string`. Users: `review_committed_correction`. Pure:
  `<repo>/.git/lsh/review-transactions/v2/<lineage>`.
- `reviewDefectReportDir(t, repo) string`. Users: `review_start_empty_candidate`. `rev-parse --git-common-dir`
  trimmed, made absolute against `repo` if relative (no symlink resolution), joined with
  `lsh/<reviewDefectReportDirName>` (production constant, `defect-reports`).

#### JSON files and records

- `writeReviewCLIJSON(t, path string, value any)`. Users: 14 kept files. `json.MarshalIndent(value, "", "  ")`
  plus a trailing newline, written with mode 0644.
- `readReviewOperationFile(t, path) []byte`. Users: `review_inspect_candidate`. `os.ReadFile`, fatal on error.
- `writeReconcileCLIRecord(t, repo string, state reviewtransaction.CompactState) string`. Users: `review_abandon`,
  `review_frozen_manifest_binding`, `review_repair_transition`. Revision from
  `reviewtransaction.CompactRevisionForState(state)`; record
  `{Schema: "lsh.review-state-record/v2", Revision, State}` indented with two spaces plus newline, written to
  `<reviewCLIAuthorityRoot>/v2/<LineageID>/review-state.json` (directories 0755, file 0644). It bypasses the
  product's write path. Returns the revision.
- `newInspectCLIState(t, builder reviewtransaction.SnapshotBuilder, lineage string, generation int, snapshot
  reviewtransaction.Snapshot) reviewtransaction.CompactState`. Users: `review_repair_transition`; closure. Risk and
  lines from `builder.ClassifySnapshotRisk`. Policy hash `sha256:` plus the hex SHA-256 of
  `inspect-authority-policy-<lineage>`. `NewCompactState` with `ModeOrdinaryBounded`, that generation, the
  snapshot, the risk, empty non-nil lenses and `&lines`.
- `writeInspectCLIRecoveryPair(t, repo, prefix string, unchanged bool, authorization string)`. Users:
  `review_repair`. It seeds an escalated predecessor and its recovered successor:
  1. Write `docs/<prefix>.md` = `predecessor\n`.
  2. Snapshot `TargetCurrentChanges` with that path as intended-untracked. Predecessor =
     `newInspectCLIState(…, "<prefix>-predecessor", 1, …)` with state set to `StateEscalated`, persisted with
     `writeReconcileCLIRecord`.
  3. Unless `unchanged`, rewrite the file to `successor\n`. Build a second snapshot the same way. Successor =
     `newInspectCLIState(…, "<prefix>-successor", 2, …)`.
  4. Set the successor's `Recovery`: predecessor lineage and revision, disposition `RecoveryEscalated`, reason
     `retry`, actor `maintainer@example.com`, recovered at 2026-07-21 12:00:00 UTC, maintainer authorization =
     `authorization`.
  5. When `authorization` is empty, use instead the newline-joined text `lsh.review-recovery-authorization/v1`,
     `predecessor_lineage=<id>`, `predecessor_revision=<rev>`, `target_identity=<successor initial identity>`,
     `actor=maintainer@example.com`, `reason=retry`.
  6. Persist the successor with `writeReconcileCLIRecord` and delete `docs/<prefix>.md`.
- `writeReviewerOutputWithOptionalEcho(t, result facadeReviewerResult, echo string) string`. Users:
  `review_binding_mismatch_recapture`, `review_subject_boundary_regression`. Writes, with `writeReviewCLIJSON`, a
  map `{inspection, findings, evidence}` from `result`, plus `subject_hash: echo` only when `echo` is not empty, to
  `<t.TempDir()>/result.json`. Returns the path.
- `admissibleOpaqueReviewerResult(t, binding []string, evidence string) string`. Users:
  `review_slot_conflict_classification`. Runs `RunReviewCaptureResult(binding + "--preflight")` (fatal
  `capture preflight failed: …`) and decodes the output into `reviewCapturePreflightResult` with plain
  `json.Unmarshal`. It writes `<t.TempDir()>/reviewer-result.json` as a `facadeReviewerResult`: the preflight's
  subject hash, a completed inspection over the paths of `ChangedPathManifest` in order, empty findings and
  `[evidence]`. Returns the path.

#### Strict decoding and assertions

- `decodeStrictReviewJSON(t, payload []byte, target any)`. Users: 61 kept files. Decodes one JSON value with
  unknown fields disallowed; `t.Fatal(err)` on error. Trailing data after the first value is not checked.
- `decodeReviewIntegrationFailure(t, payload []byte) ReviewIntegrationFailure`. Users: 14 kept files, including
  `review_start_contract` (kept e2e, not a branch contract test). Strict decode (unknown fields refused), then
  `failure.Validate()`; fatal messages `decode failure envelope %q: …` and `validate failure envelope: …\n<payload>`.
  `contractR1DecodeFailure` (cli_r1) is weaker (no strictness, no validation). Not a replacement.
- `decodeCaptureRefusalEnvelope(t, err error, output []byte) ReviewIntegrationFailure`. Users:
  `review_asset_provenance`, `review_binding_mismatch_recapture`, `review_subject_boundary_regression`. Fatal when:
  `err` is nil; `err` is not a `*ReviewIntegrationFailureError` (`errors.As`); trimmed stdout is empty. Otherwise it
  decodes stdout strictly. It also fails when the code or operation differs from the typed error's failure, or when
  the schema or contract is not `ReviewIntegrationFailureSchemaV2` / `ReviewIntegrationContractV2`. Returns the
  decoded failure.
- `decodeReviewModeResult(t, payload) ReviewModeResult`. Users: `review_consent_relay`; closure. Plain
  `json.Unmarshal`, fatal `decode review mode result: …`.
- `assertDisabledUnmanagedGate(t, runErr error, payload []byte) ReviewValidateResult`. Users:
  `review_candidate_decline_downgrade`. Fatal when `runErr` is non-nil or is a `ReviewGateDeniedError`. It decodes
  the payload strictly into `ReviewValidateResult` and requires, failing otherwise:
  - `Delivery == reviewtransaction.RDDDeliveryDisabledUnmanaged`;
  - not `Allowed`, and `Result` not `GateAllow`;
  - `Context.Denial == nil`;
  - `Reason == reviewDisabledUnmanagedReason`, a production constant.

  Returns the result.
- `assertEnabledUnmanagedGatePayload(t, payload []byte, gate reviewtransaction.GateKind)`. Users: `review_unborn`.
  Decodes leniently into a local struct (schema, result, allowed, action, context map, delivery). It requires schema
  `ReviewValidateSchema`, result `GateInvalidated`, not allowed, action `reviewDeliveryPolicyAction`, delivery
  `RDDDeliveryUnmanaged`, and a context with exactly one key, `gate`, equal to `gate`. Then it lowercases the payload
  and strips spaces, newlines, tabs and carriage returns. The result must contain none of: `"result":"allow"`,
  `"allowed":true`, `approved`, `receipt`, `lineage`, `receipt_governed`, `disabled`.
- `assertReviewConsentPrompt(t, prompt, reason string) string`. Users: `review_negotiated_stderr_silence`.
  - The prompt must contain `reason`, `takes a little longer`, `result safer`, `1) Review this change`,
    `2) Skip this time` and `lsh review mode disable`.
  - It must have exactly two lines that match the numbered-choice pattern (closure var
    `reviewConsentChoicePattern`: multiline, optional leading whitespace, digits, `)`, one whitespace).
  - It must contain none of `Never ask again`, `never ask again`, `3)`, `lsh.`, `sha256:`, `lineage`, `schema`,
    `contract`, `lens`.

  Returns the prompt.
- `withoutReplayRuntimeIdentity(t, arguments []string) []string`. Users: `review_start_evidence`. Fatal when any
  argument equals `--agent` or contains `reviewUndeclaredRuntimeIdentitySlot`; returns a copy of the slice.
- `containsString(values []string, want string) bool`. Users: `review_intended_untracked`. Exact membership.
  **[replaceable]** by `contractC3Contains` (cli_c3, identical) or `slices.Contains`.
- `reviewShellWords(t, line string) []string`. Users: `review_selector_transition`. A POSIX-like word splitter for
  the quoting `reviewTransitionShellWord` produces:
  - Words are separated by space, tab or newline. Single quotes enclose literal text. Outside quotes, a backslash
    escapes the next rune.
  - A quote or a backslash starts a word even when it is empty, so `''` gives an empty word.
  - Unclosed quoting or a trailing backslash is fatal (`printed command does not close its quoting: %q`).
  - Returns a non-nil slice.

#### Review commands, mode and seams

- `reviewModeHome(t) string`. Users: 9 kept files; closure. `t.TempDir()` set as both HOME and USERPROFILE with
  `t.Setenv`, so callers cannot be parallel. Returns it. `contractR5Home` (cli_r5) does the same and also clears
  `LSH_HOME`, `CI` and the git email variables. That is close, but not identical.
- `reviewEnabledHome(t) string`. Users: 85 kept files, including `cli_r7_contract` (C). `reviewModeHome`, then
  `state.Write(home, state.InstallState{RDDMode: string(reviewtransaction.RDDModeOn), RDDModeRecordedAt: &now})` with
  UTC now; fatal `enable review mode for this test: …`. This turns receipt-driven review on globally for the
  sandboxed home.
- `disableReviewForClone(t, repo)`. Users: `review_abandon_disabled`, `review_candidate_decline_downgrade`. Runs
  `RunReviewMode(["disable", "--cwd", repo, "--scope", "clone", "--json"])` into a buffer (fatal with the output on
  error), decodes it with `decodeReviewModeResult` and requires `Status.Effective == reviewtransaction.RDDModeOff`.
- `enableReviewStopHookRDD(t, repo)`. Users: `review_due_single_truth`. `RunReviewMode(["enable", "--cwd", repo,
  "--scope", "global"])` to `io.Discard`, fatal on error. **Writes the global review mode under the current HOME.**
- `stubReviewConsole(t, interactive bool, answer string) *bytes.Buffer`. Users: 5 kept files. Replaces the package
  seam `reviewConsole` with a function returning `reviewConsentSession{Interactive: interactive, Input:
  strings.NewReader(answer), Output: buf}`, restored at cleanup. Each call gets a fresh reader over the same answer
  (`TestReviewConsentNotNowIsNotPersisted` needs the answer on its second start). Returns `buf`.
- `recordingProviderAdapter(t, answers ...func() ([]byte, error)) *[][]byte`. Users: `review_last_event_closure`.
  Replaces the seam `reviewProviderAdapterFor` (restored at cleanup). For an agent other than `model.AgentClaudeCode`
  it returns the error `unexpected runtime`. Otherwise it returns a `providerTestAdapterFunc` (kept file
  `review_test_helpers_test.go`). On each call that function appends `invocation.Prompt()` to the shared slice. It is
  fatal when called more times than there are answers, and otherwise returns the n-th answer's result. Returns the
  pointer to the prompt slice.
- `startFacadeReviewResult(t, repo, lineage string) ReviewFacadeStartResult`. Users: `review_repair_issue2995`.
  `RunReviewFacadeStart(["--cwd", repo, "--lineage", lineage])` (fatal with the output on error) and a strict decode.
- `startReviewOperationFixture(t, repo, lineage string) ReviewFacadeStartResult`. Users: `review_low_risk_lifecycle`.
  The same through `runLegacyFacadeStartForTestBytes(t, ["--cwd", repo, "--lineage", lineage])` (kept file
  `review_legacy_start_test_helper_test.go`), `t.Fatal(err)` on error, then a strict decode.
- `runtimeBudgetRolePromptRequest(content string) reviewProviderRefuterRequest`. Users: `review_lens_context`.
  Pure. Schema `lsh.review-provider-refuter-request/v1`, lineage `lineage`, authority version `revision`, target
  and snapshot identity `target`, empty non-nil claims, one evidence `{Path: "path.txt", Content: content}`.

#### Stop hook

- `reviewStopHookTestPayload(t, sessionID, cwd string, stopHookActive bool, extra map[string]any) string`. Users:
  `review_boundary_advancement`, `review_due_single_truth`, `review_next_transition_terminal`. JSON object with
  `session_id`, `transcript_path` = `/tmp/does-not-matter.jsonl`, `cwd`, `hook_event_name` = `Stop`,
  `stop_hook_active`, then every `extra` key (overriding). Returns the marshaled string.
- `stageReviewStopHookCandidate(t, repo)`. Users: `review_due_single_truth`. Writes `tracked.txt` = `changed\n`
  (0644), then `writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 1;\n", 0o644)` (kept
  e2e file `review_start_contract_test.go`). That makes a high-risk candidate.
- `reviewStopHookStateFile(home, sessionID string) string`. Users: `review_due_single_truth`. Pure:
  `<home>/.lsh/review-stop-hook/v1/<sessionID>.json`.

#### Trees

- `snapshotAuthorityTree(t, root string) string`. Users: 6 kept files. Returns `""` when `root` does not exist.
  Otherwise it walks every non-directory entry, reading symlinks through with `os.ReadFile`. It sorts by relative
  path and concatenates, per file: relative path, newline, bytes, then `\n---\n`. A walk or read error is fatal
  (`walk <root>: …`).
- `snapshotTree(t, root string) map[string]string`. Users: `claude_module_lifecycle` (a file this branch changed).
  The map key is the root-relative path (native separators; the root itself is `.`). The value is
  `dir:<perm octal>` for a directory, `symlink:<target>` for a symlink (not followed), and `<perm octal>:<hex
  sha256>` for anything else. Any error is fatal (`snapshot tree %q: …`). `contractC2Tree` and `contractR8Snapshot`
  record less (no modes, no directories). Not a replacement.

#### Doctor

- `setStdioProbeForTest(t, err error)`. Users: `doctor_engram_timeout` (K1). Replaces `engramProbeStdioFn` with a
  function `(ctx, timeout, command, args...) error` that returns `err`, restored at cleanup.
- `writeDoctorEngramConfig(t, homeDir, command string, args []string) string` (closure). Writes
  `<homeDir>/.claude.json` (0600) = `{"mcpServers":{"engram":{"command":<command>,"args":[<args>]}}}`, with each
  string JSON-quoted Go-style (`%q`) and no whitespace. Returns the path.
- `doctorStdioConfig(t) (homeDir string, agents []string)`. Users: `doctor_engram_timeout`. A fresh `t.TempDir()`
  with that file for command `engram`, args `mcp`, `--tools=agent`. Returns the directory and `["claude-code"]`. It
  does not set HOME.

---

## internal/components/communitytool (package `communitytool`)

### File `testmain_test.go`

#### TestMain (from `tool_test.go:24-41`)

- First `testenv.Isolate()`: unsets `XDG_CONFIG_HOME`, `LSH_HOME` and `LSH_ENGRAM_BIN`, and panics on failure.
- Then it stubs three package seams for the whole process:
  - `codeGraphPackageLookPath`: `npm` resolves to `/bin/npm`; every other name fails with `not found`.
  - `codeGraphPnpmGlobalBin`: returns `/bin`, nil.
  - `codeGraphCLIUsable`: always true.
- Then `os.Exit(m.Run())`. No teardown.
- **Dropped:** the original also re-executes as a fake codegraph MCP server when `LSH_CODEGRAPH_TEST_HELPER` is set
  (`runCodeGraphTestHelper`: a line-based JSON-RPC responder for ids 1 and 2, with stall modes). Nothing kept sets
  that variable, because the contract test has its own `contractHelper`. Leave it out.

Kept user: `communitytool_contract_test.go`, whose contract tests override the first two seams per test but rely
on these defaults otherwise. **Without it:** the package-manager lookup uses the real PATH, and the pnpm seam runs
the real `pnpm bin -g`.

## internal/update (package `update`)

### File `testmain_test.go`

#### TestMain (from `check_test.go:21-37`)

- `os.Unsetenv("LSH_CHANNEL")`, and panic on error.
- `ghLookPath` = a function that always returns `""` and `exec.ErrNotFound`.
- `os.Setenv("GITHUB_TOKEN", "local-test-token")` and `os.Setenv("GH_TOKEN", "")`, and panic on error.
- `code := m.Run()`, then `testsupport.Cleanup()` (removes binaries built by `testsupport.Build`; the kept contract
  test builds none, so keeping it is harmless and future-proof), then `os.Exit(code)`.

Kept user: `update_contract_test.go`. **Without it:** the token chain can ask the developer's real `gh` CLI for a
token and forward an ambient `GITHUB_TOKEN`/`GH_TOKEN`.

## internal/update/upgrade (package `upgrade`)

### File `testmain_test.go`

#### TestMain (from `strategy_test.go:15-39`)

- `testenv.Isolate()`, then `os.Unsetenv("LSH_CHANNEL")`, and panic on error.
- `toolLookPath` = always `""` and `exec.ErrNotFound`.
- Create a scratch directory `os.MkdirTemp("", "upgrade-test-engram-*")` (panic on error). Set `engramDownloadFn`
  to return `<scratch>/engram`, nil, for any platform profile. Nothing is written there; the download is never real.
- `code := m.Run()`, remove the scratch directory, `os.Exit(code)`.

Kept users: `executor_test.go`, `upgrade_contract_test.go`. **Without it:** an engram upgrade test could download
the live release and install it over the developer's `~/.local/bin/engram`, and tool detection would read the real
PATH.

## internal/components/engram (package `engram`)

### TestMain (`download_test.go:21-28`): drop

It only implements a fake `go` binary: when `LSH_FAKE_GO=1`, it writes `GONOSUMDB`, `GOPRIVATE` and `GONOPROXY` to
`$GO_ENV_RECORD` and exits. Only `download_test.go` itself (covered) sets `LSH_FAKE_GO`, and the TestMain sets no
sandbox. Kept tests lose nothing. Do not recreate it.

### File `testhelpers_test.go`

- `claudeAdapter() agents.Adapter`. Users: `startup_resolution` (K4 source-scan). Returns `claude.NewAdapter()`.
  Trivial: the contract test already calls `claude.NewAdapter()` inline.

## internal/components/uninstall (package `uninstall`)

### File `snapshotter_stub_test.go`

- `type stubSnapshotter struct{}` with method `Create(snapshotDir string, paths []string) (backup.Manifest, error)`.
  Users: `rules` (`rules_test.go`, changed on this branch, which sets `svc.snapshotter = stubSnapshotter{}`). `Create`
  ignores `paths`, runs `os.MkdirAll(snapshotDir, 0o755)` (and returns that error with an empty manifest), and
  otherwise returns `backup.Manifest{ID: "snapshot-001", CreatedAt: time.Now().UTC()}`. It satisfies
  `uninstall.Snapshotter`. The owner-written `helpers_test.go` is an alternative home.

## internal/managedownership (external package `managedownership_test`)

### File `ledger_helpers_test.go`

Users of all three: `ledger_contract_test.go` (C).

- `const abcHash`: the lowercase hex SHA-256 of `abc`,
  `ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad`. The contract test slices it, so it must be an
  untyped string constant.
- `emptyLedger() managedownership.Ledger`: `{Version: managedownership.Version, Files: map[string]string{}}`, with a
  non-nil empty map (compared with `reflect.DeepEqual`).
- `writeLedger(t, body string) string`: writes `body` to `<t.TempDir()>/ledger.json` (0644) and returns the path.

## internal/tui (package `tui`)

### File `testhelpers_test.go`

- `installingModel(labels []string, runID uint64) Model`. Users: `installer_failure_reproduction` (K1). Starts from
  `NewModel(system.DetectionResult{}, "dev")`, then sets:
  - `Screen = ScreenInstalling`;
  - `pipelineRunning = (runID != 0)`;
  - `installRunID = runID`;
  - `progressRun = newInstallProgressRun()`;
  - `Progress = NewProgressState(labels)`.

  Returns the model. The sibling `updateModel` in the same file is not used by kept tests.

---

## Home and credential exposure without a TestMain

| Helper or setup | What it touches | Safe because |
|---|---|---|
| reviewtransaction git helpers (`snapshotRepoTemplate`, `initSnapshotRepo`, `gitSnapshot`, `runSnapshotGit`, `gitSnapshotEmptyTree`) and every fixture built on them | git reads `$HOME/.gitconfig` and, when set, `$XDG_CONFIG_HOME/git/config` | the reviewtransaction TestMain moves HOME. XDG is **not** cleared today |
| cli `runReviewCLIGit`, `initReviewCLIRepo`, `configureCLIReviewPublicationRemote`, `reviewCLIAuthorityRoot`, `reviewDefectReportDir` | same git config reads | the kept cli TestMain (`protocol_probe_test.go`) |
| cli `enableReviewStopHookRDD` | writes global review mode under `$HOME/.lsh` | the cli TestMain, plus callers that use `reviewModeHome` or `reviewEnabledHome` |
| cli `reviewEnabledHome`, `reviewModeHome` | set HOME per test with `t.Setenv` | self-contained |
| cli `stubReviewConsole`, `recordingProviderAdapter`, `setStdioProbeForTest` | replace package seams | restored at cleanup. Not parallel-safe |
| update TestMain | `gh` CLI token, ambient `GITHUB_TOKEN`/`GH_TOKEN` | only this TestMain |
| upgrade TestMain | the live engram download into `~/.local/bin`, PATH lookup | only this TestMain |
| communitytool TestMain | the real npm/pnpm through PATH, `pnpm bin -g` | only this TestMain |

Every other helper writes only under `t.TempDir()` or under a repository it was given.

## Risks

1. **Duplicate declarations during the move.** A new file cannot coexist with its donor: the same identifier, or a
   second `TestMain`, in the same package fails compilation. In the same change, either delete the covered donor
   files or remove the moved declarations from them (`test-triage.md`, order step 1). In `internal/cli` that touches
   20 donor files.
2. **A silent sandbox loss.** Deleting a covered file that holds a TestMain compiles cleanly. Write the four
   TestMains first, and check with a probe: under `go test`, `os.Getenv("HOME")` in `reviewtransaction` must point
   under the temporary directory.
3. **Closure helpers are easy to miss.** `reviewConsentChoicePattern`, `writeDoctorEngramConfig`,
   `compactAtomicRequestForState`, `compactReviewViewClassifications`, the `compactReviewerCaptureFixture` type, the
   template vars, and the `Create` method have no direct kept user but are needed.
4. **Exact byte content matters.** Fixture file contents, commit messages, lineage names, finding ids and the
   recovery authorization text feed snapshot identities and hashes that kept tests compare. Copy the values in this
   spec exactly, while the code itself is new.
5. **Untrimmed git output.** `gitSnapshot` and `runReviewCLIGit` return raw output, and callers trim. A rewrite
   that trims changes nothing for most callers, but it can change callers that compare output. Keep it raw.
6. **The default branch comes from git's own default** in both repository builders, because HOME is empty. A
   developer's system git config (`/etc/gitconfig`, not isolated) could change it.
7. **Moving target.** The covered set and the users change as K units land. Rerun the analyzer before writing.

## Appendix: full user lists for the widely used helpers

Generated from the analyzer output. `(C)` marks a branch contract test.

- **internal/cli `decodeReviewIntegrationFailure`** (14): `review_asset_provenance`, `review_capabilities`, `review_cross_repository_lifecycle_root`, `review_escalated_committed_scope`, `review_last_event_closure`, `review_restricted_process_temp`, `review_start_context`, `review_start_contract`, `review_start_empty_candidate`, `review_start_evidence`, `review_start_nested_worktree`, `review_start_transition`, `review_status_lineage`, `review_status_timing`.
- **internal/cli `reviewModeHome`** (9): `review_abandon_disabled`, `review_atomic_start_integration`, `review_bare_repository`, `review_consent_relay`, `review_due_single_truth`, `review_intended_untracked`, `review_lens_context`, `review_negotiated_stderr_silence`, `review_unborn`.
- **internal/cli `reviewEnabledHome`** (85): `cli_r7_contract` (C), `review_abandon_disabled`, `review_abandon_message`, `review_abandon`, `review_acknowledged_restart`, `review_artifact`, `review_assess`, `review_asset_provenance`, `review_atomic_start_integration`, `review_bare_repository`, `review_binding_mismatch_recapture`, `review_boundary_advancement`, `review_budget_before_consent`, `review_candidate_decline_downgrade`, `review_capture_result_lifecycle`, `review_collect_transition_token`, `review_committed_base_diff_acknowledgement`, `review_committed_base_diff_correction`, `review_committed_correction_explicit_bound`, `review_committed_correction_pinned_base`, `review_committed_correction`, `review_committed_range_base`, `review_consent_relay`, `review_consent_runtime_identity`, `review_correction_context_convergence`, `review_correction_plan_request`, `review_correction_request_unavailable`, `review_correction_untracked_binding`, `review_cross_repository_lifecycle_root`, `review_escalated_committed_scope`, `review_frozen_manifest_binding`, `review_frozen_status`, `review_git_trust`, `review_incident_recapture`, `review_inspect_candidate`, `review_intended_untracked`, `review_invalidate`, `review_last_event_closure`, `review_lens_context`, `review_low_risk_lifecycle`, `review_negotiated_stderr_silence`, `review_next_transition_empty_candidate`, `review_next_transition_scope_recovery`, `review_next_transition_terminal`, `review_next_transition`, `review_partial_capture_deadend`, `review_provider_artifact_contract`, `review_provider_role_materialize`, `review_published_schema_conformance`, `review_reclaim`, `review_recover_convergence`, `review_recover_predecessor_base`, `review_recover_selector_replay`, `review_recover_self_derivation`, `review_recovery_collect_binding`, `review_rejected_disposition`, `review_reopen_admitted`, `review_repair_issue2995`, `review_repair`, `review_repository_bootstrap`, `review_repository_context`, `review_restricted_process_temp`, `review_runtime_budget`, `review_selector_transition`, `review_slot_conflict_classification`, `review_start_context`, `review_start_contract`, `review_start_empty_candidate`, `review_start_evidence`, `review_start_excluded_untracked_reentry`, `review_start_nested_worktree`, `review_start_oversized_candidate`, `review_start_status_continuation`, `review_start_target_evidence`, `review_start_transition`, `review_status_baseref_untracked`, `review_status_contract`, `review_status_lineage`, `review_status_selectorless_untracked_schema`, `review_status_start_convergence`, `review_subject_boundary_regression`, `review_transition_schema_drift`, `review_unachievable_lens_slot`, `review_unborn`, `review_untracked_scope`.
- **internal/cli `snapshotAuthorityTree`** (6): `review_abandon_disabled`, `review_atomic_start_integration`, `review_budget_before_consent`, `review_lens_context`, `review_runtime_budget`, `review_start_transition`.
- **internal/cli `decodeStrictReviewJSON`** (61): `review_abandon_disabled`, `review_abandon_message`, `review_artifact`, `review_asset_provenance`, `review_atomic_start_integration`, `review_binding_mismatch_recapture`, `review_boundary_advancement`, `review_budget_before_consent`, `review_candidate_decline_downgrade`, `review_capabilities_start_inputs`, `review_capture_result_lifecycle`, `review_collect_transition_token`, `review_committed_base_diff_acknowledgement`, `review_committed_base_diff_correction`, `review_committed_correction_explicit_bound`, `review_committed_correction_pinned_base`, `review_committed_correction`, `review_consent_relay`, `review_correction_context_convergence`, `review_correction_plan_request`, `review_correction_untracked_binding`, `review_cross_repository_lifecycle_root`, `review_escalated_committed_scope`, `review_frozen_status`, `review_incident_recapture`, `review_intended_untracked`, `review_last_event_closure`, `review_lock_contention`, `review_low_risk_lifecycle`, `review_negotiated_stderr_silence`, `review_next_transition_empty_candidate`, `review_next_transition_scope_recovery`, `review_next_transition_terminal`, `review_next_transition`, `review_partial_capture_deadend`, `review_provider_role_materialize`, `review_published_schema_conformance`, `review_reclaim`, `review_recover_convergence`, `review_recover_intended_untracked`, `review_recover_selector_replay`, `review_recovery_collect_binding`, `review_recovery_target_kind`, `review_rejected_disposition`, `review_repair_issue2995`, `review_repair`, `review_repository_bootstrap`, `review_repository_context`, `review_restricted_process_temp`, `review_selector_transition`, `review_slot_conflict_classification`, `review_start_contract`, `review_start_evidence`, `review_start_excluded_untracked_reentry`, `review_start_transition`, `review_status_baseref_untracked`, `review_status_contract`, `review_subject_boundary_regression`, `review_test_helpers`, `review_transition_schema_drift`, `review_unachievable_lens_slot`.
- **internal/cli `initReviewCLIRepo`** (81): `cli_r3_contract` (C), `cli_r7_contract` (C), `review_abandon_disabled`, `review_abandon`, `review_acknowledged_restart`, `review_artifact`, `review_assess`, `review_asset_provenance`, `review_atomic_start_integration`, `review_bare_repository`, `review_boundary_advancement`, `review_budget_before_consent`, `review_candidate_decline_downgrade`, `review_capture_result_lifecycle`, `review_collect_transition_token`, `review_committed_base_diff_acknowledgement`, `review_committed_base_diff_correction`, `review_committed_correction_explicit_bound`, `review_committed_correction_pinned_base`, `review_committed_correction`, `review_committed_range_base`, `review_consent_relay`, `review_consent_runtime_identity`, `review_correction_context_convergence`, `review_correction_plan_request`, `review_correction_request_unavailable`, `review_correction_untracked_binding`, `review_cross_repository_lifecycle_root`, `review_due_single_truth`, `review_escalated_committed_scope`, `review_frozen_manifest_binding`, `review_frozen_status`, `review_git_trust`, `review_inspect_candidate`, `review_intended_untracked`, `review_invalidate`, `review_last_event_closure`, `review_lens_context`, `review_low_risk_lifecycle`, `review_negotiated_stderr_silence`, `review_next_transition_empty_candidate`, `review_next_transition_scope_recovery`, `review_next_transition_terminal`, `review_next_transition`, `review_provider_artifact_contract`, `review_provider_role_materialize`, `review_published_schema_conformance`, `review_reclaim`, `review_recover_convergence`, `review_recover_intended_untracked`, `review_recover_predecessor_base`, `review_recover_selector_replay`, `review_recover_self_derivation`, `review_recovery_collect_binding`, `review_recovery_target_kind`, `review_repair_issue2995`, `review_repair`, `review_repository_context`, `review_restricted_process_temp`, `review_runtime_budget`, `review_selector_transition`, `review_start_context`, `review_start_contract`, `review_start_direct_route_refusal`, `review_start_empty_candidate`, `review_start_evidence`, `review_start_excluded_untracked_reentry`, `review_start_nested_worktree`, `review_start_oversized_candidate`, `review_start_status_continuation`, `review_start_target_evidence`, `review_start_transition`, `review_status_baseref_untracked`, `review_status_contract`, `review_status_lineage`, `review_status_selectorless_untracked_schema`, `review_status_start_convergence`, `review_status_timing`, `review_transition_schema_drift`, `review_unachievable_lens_slot`, `review_untracked_scope`.
- **internal/cli `runReviewCLIGit`** (57): `cli_r3_contract` (C), `review_abandon_disabled`, `review_acknowledged_restart`, `review_artifact`, `review_assess`, `review_atomic_start_integration`, `review_bare_repository`, `review_boundary_advancement`, `review_budget_before_consent`, `review_candidate_decline_downgrade`, `review_capture_result_lifecycle`, `review_committed_base_diff_acknowledgement`, `review_committed_base_diff_correction`, `review_committed_correction_explicit_bound`, `review_committed_correction_pinned_base`, `review_committed_correction`, `review_committed_range_base`, `review_correction_context_convergence`, `review_correction_plan_request`, `review_correction_request_unavailable`, `review_correction_untracked_binding`, `review_due_single_truth`, `review_escalated_committed_scope`, `review_frozen_manifest_binding`, `review_frozen_status`, `review_inspect_candidate`, `review_intended_untracked`, `review_last_event_closure`, `review_lens_context`, `review_low_risk_lifecycle`, `review_negotiated_stderr_silence`, `review_next_transition_empty_candidate`, `review_next_transition_scope_recovery`, `review_next_transition_terminal`, `review_reclaim`, `review_recover_convergence`, `review_recover_predecessor_base`, `review_recover_self_derivation`, `review_recovery_target_kind`, `review_repository_bootstrap`, `review_repository_context`, `review_restricted_process_temp`, `review_runtime_budget`, `review_selector_transition`, `review_start_context`, `review_start_contract`, `review_start_direct_route_refusal`, `review_start_empty_candidate`, `review_start_evidence`, `review_start_nested_worktree`, `review_start_oversized_candidate`, `review_start_status_continuation`, `review_start_transition`, `review_status_baseref_untracked`, `review_status_start_convergence`, `review_unborn`, `review_untracked_scope`.
- **internal/cli `writeReviewCLIJSON`** (14): `review_artifact`, `review_binding_mismatch_recapture`, `review_capture_result_lifecycle`, `review_captured_lens_helper`, `review_committed_correction`, `review_correction_context_convergence`, `review_correction_plan_request`, `review_correction_request_unavailable`, `review_frozen_status`, `review_last_event_closure`, `review_provider_role_materialize`, `review_repository_context`, `review_start_context`, `review_subject_boundary_regression`.
- **internal/cli `reviewCLIAuthorityRoot`** (13): `review_abandon_disabled`, `review_abandon`, `review_atomic_start_integration`, `review_budget_before_consent`, `review_frozen_status`, `review_lens_context`, `review_partial_capture_deadend`, `review_rejected_disposition`, `review_repair_issue2995`, `review_repair`, `review_runtime_budget`, `review_start_contract`, `review_start_transition`.
- **internal/reviewtransaction `startReviewingCompactAuthority`** (9): `compact_abandon`, `compact_active_authority`, `compact_causality`, `compact_result_reopen`, `compact_store`, `correction_plan_request`, `rt_t8_contract` (C), `target_status`, `targeted_validation_request`.
- **internal/reviewtransaction `captureAndCompleteCompactReview`** (6): `compact_abandon`, `compact_causality`, `compact_store`, `correction_plan_request`, `selectorless_committed_correction_binding`, `target_status`.
- **internal/reviewtransaction `writeCompactFixtureRecord`** (9): `authority_disposition_closure_execute`, `authority_disposition_execute`, `authority_disposition_resume`, `compact_abandon`, `compact_escalation_accounting`, `compact_forged_authorization`, `compact_inspect`, `compact_scoped_walks`, `targeted_validation_request`.
- **internal/reviewtransaction `newCompactReviewerCaptureFixture`** (6): `compact_abandon`, `compact_active_authority`, `compact_causality`, `repository_context`, `rt_t7_contract` (C), `target_status`.
- **internal/reviewtransaction `initSnapshotRepo`** (37): `authority_disposition_closure_execute`, `authority_disposition_execute`, `authority_disposition_plan`, `authority_disposition_resume`, `compact_abandon_cascade_probe`, `compact_abandon`, `compact_active_authority`, `compact_causality`, `compact_escalation_accounting`, `compact_floor_two_budget`, `compact_forged_authorization`, `compact_historical_compat`, `compact_inspect`, `compact_issue2995_classification`, `compact_result_reopen`, `compact_scope_recovery`, `compact_scoped_walks`, `compact_store`, `correction_plan_request`, `frozen_candidate_context`, `legacy_history_opaque`, `repository_context`, `risk_spawn_signal`, `rt_t12_contract` (C), `rt_t13_contract` (C), `rt_t1_contract` (C), `rt_t2_contract` (C), `rt_t3_contract` (C), `rt_t4_contract` (C), `rt_t6_contract` (C), `rt_t8_contract` (C), `selectorless_committed_correction_binding`, `snapshot_blank_tree_refusal`, `status`, `store_reset_behavior`, `target_status`, `targeted_validation_request`.
- **internal/reviewtransaction `requireSnapshotGit`** (8): `frozen_candidate_context`, `rt_t12_contract` (C), `rt_t3_contract` (C), `rt_t4_contract` (C), `rt_t6_contract` (C), `rt_t8_contract` (C), `selectorless_committed_correction_binding`, `target_status`.
- **internal/reviewtransaction `writeSnapshotFile`** (23): `authority_disposition_closure_execute`, `compact_abandon`, `compact_active_authority`, `compact_causality`, `compact_escalation_accounting`, `compact_floor_two_budget`, `compact_forged_authorization`, `compact_historical_compat`, `compact_inspect`, `compact_result_reopen`, `compact_scope_recovery`, `compact_scoped_walks`, `compact_store`, `correction_plan_request`, `frozen_candidate_context`, `risk_spawn_signal`, `rt_t4_contract` (C), `rt_t8_contract` (C), `selectorless_committed_correction_binding`, `snapshot_blank_tree_refusal`, `status`, `target_status`, `targeted_validation_request`.
- **internal/reviewtransaction `gitSnapshot`** (9): `compact_abandon`, `frozen_candidate_context`, `risk_spawn_signal`, `rt_t3_contract` (C), `rt_t4_contract` (C), `rt_t8_contract` (C), `selectorless_committed_correction_binding`, `target_status`, `targeted_validation_request`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
| `internal/components/communitytool/tool_test.go` | deleted; covered by `internal/components/communitytool/communitytool_contract_test.go` |
| `internal/components/engram/download_test.go` | deleted; covered by `internal/components/engram/engram_contract_test.go` |
| `internal/reviewtransaction/compact_active_authority_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/snapshot_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/update/check_test.go` | deleted; covered by `internal/update/update_contract_test.go` |
| `internal/update/upgrade/strategy_test.go` | deleted; covered by `internal/update/upgrade/upgrade_contract_test.go` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestReviewConsentNotNowIsNotPersisted`.
