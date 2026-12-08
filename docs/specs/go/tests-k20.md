# K20: store and status tests (part a) in internal/reviewtransaction

Unit K20 rewrites, clean-room, four inherited test files of `internal/reviewtransaction` (package
`reviewtransaction`, internal tests) listed in the "Keep and rewrite" table of `test-triage.md`. A writer builds the
new files from this document alone; then the originals are deleted in the same commit. Every scenario, subtest,
table row and assertion below has to survive.

**These files are also fixture donors.** Twelve helpers defined in them are called by other kept test files, by the
K0 file `compact_testfixtures_test.go` and by the K7 `compat_*` files. Those helpers must keep their exact names and
signatures, and must produce the same values, because record revisions, capture-phase revisions and snapshot
identities are hashes over the fields they set. See "Shared fixtures" below.

**Snapshot.** Branch `feat/own-license-rewrite` at `2c2c724e5`. All 64 test functions in scope pass today
(`go test -count=1 -run '^(<names>)$' ./internal/reviewtransaction`, about 78 s).

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Local helpers | Proposed new file |
|---|---:|---:|---|---|
| compact_store | 494 | 12 (4 map cases) | 6 (5 shared) | `store_compact_record_test.go` |
| compact_abandon | 949 | 18 (7 subtests + 4 map cases) | 7 (6 shared) | `store_abandon_test.go` |
| status | 371 | 8 (3 rows) | 2 (1 shared) | `store_authority_inventory_test.go` |
| target_status | 1,115 | 26 (4 + 4 + 6 + 3 subtests, 2 + 2 rows; one is a helper process) | 8 | `store_target_status_test.go` |
| shared fixtures | | 0 | 12 shared + 2 K20-internal | `store_shared_fixtures_test.go` |
| **total** | **2,929** | **64** | | 5 new files |

No file named `store_*_test.go` exists in the package except `store_reset_fixtures_test.go` and `store_reset_behavior_test.go`, which the names above do not
collide with. Test function names are free: the originals are deleted in the same commit, no other file calls a test
function, and no doc or code cites any of the 64 test names (checked with `git grep`). The only name that is coupled
is `TestTargetStatusGitHelperProcess`, which its own file re-executes by name (see File 4).

Helper names are free **except** the twelve shared fixtures and the K20-internal pair listed below.

## Shared dependencies (not part of K20; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| `initSnapshotRepo(t) string`, `writeSnapshotFile(t, repo, name, content)`, `gitSnapshot(t, repo, args...) string`, `requireSnapshotGit(t)`, TestMain sandbox HOME | `testmain_test.go` (K0) | Template repo: one commit `base` with `tracked.txt` = `base\n`, `deleted.txt` = `delete me\n`. `gitSnapshot` returns untrimmed combined output and fails the test on error. `requireSnapshotGit` skips under `-short`. TestMain points `HOME` at one temp dir per process, so `reviewAuthorityRoot` lands in the sandbox. |
| `startReviewingCompactAuthority`, `createAtomicCompactAuthority`, `captureAndCompleteCompactReview`, `newCompactReviewerCaptureFixture` (fields `store`, `state`, `request`), `newCompactFixtureStateForTarget`, `writeCompactFixtureRecord`, `truncateCompactStateFile`, `escalatedCompactAuthorityFixture`, `persistHistoricalFailedValidatorAuthority`, `receiptFreeLastEventClosedCompactState` | `compact_testfixtures_test.go` (K0) | Specified in `tests-k0.md`. Key facts: `startReviewingCompactAuthority` persists through the atomic START (fatal on replay) and returns the started state and store. `captureAndCompleteCompactReview` returns the completed state **in memory, not persisted**, plus the last loaded record (its revision is the CAS base). `writeCompactFixtureRecord` writes `makeCompactRecord(state)` bytes straight to `StatePath()` (mkdir 0755, file 0644) with no lock and returns the record. `truncateCompactStateFile` keeps the first half of the stored bytes and returns them. `newCompactReviewerCaptureFixture` writes `internal/a.go`/`internal/b.go`, persists a reviewing state with exactly one lens (`review-reliability`) and prepares an unsubmitted lens-0 request with no findings. |
| `captureCompactLens(t, store, state, order, findings...)`, `requireCompactRoleCount(t, store, want) CompactRecord`, `highRiskCaptureAuthority(t, lineage) (repo, CompactStore, CompactState)`, `reopenOneCapturedLens(t, repo, store, record, lens) CompactRecord` | `compact_active_authority_test.go` (K21) | `captureCompactLens` submits `compactLensCaptureRequest(...)` through `store.CaptureAdmittedReviewerResult` (fatal on error). `requireCompactRoleCount` loads and requires exactly `want` admitted role results (and at most 6). `highRiskCaptureAuthority`: fresh repo, `tracked.txt` = `candidate\n`, `newCompactTestState`, then forces `RiskHigh`, all four supported lenses, and frozen policy content `frozen test policy` (hash via `compactPolicyContentHash`), started through `startReviewingCompactAuthority`. `reopenOneCapturedLens` completes review if still reviewing, then prepares and executes a result reopen quarantining `lens`, and reloads. |
| `targetedValidationRequestFixture(t, lineage, correct bool) (repo string, CompactState, capturePhase string, CompactStore)` | `targeted_validation_request_test.go` (K21) | Repo with `tracked.txt` = `base\nwrong\n`, frozen policy `targeted validation frozen policy\n`, one captured CRITICAL finding `R3-001` at `tracked.txt:2`, review completed and persisted, `BeginCorrection(1)` persisted as `review/begin-fix`; when `correct`, `tracked.txt` becomes `base\nfixed\n`. Returns the in-memory state (correction in progress) and its capture-phase revision. |
| `correctionScopeRecoveryFixture`, `correctionContractionRecoveryFixture` (both `(t, lineage) (repo, CompactState, CompactStore, CompactRecord)`), `recoveryAuthorizationFixture(request) string` | `compact_scope_recovery_test.go` (K21) | Both fixtures: fresh repo, `tracked.txt` = `base\none\ntwo\nthree\nwrong\n` (contraction also writes untracked `deleted.txt` = `accidentally frozen generated noise\n`), then K0 `correctionRequiredCompactAuthority`. `recoveryAuthorizationFixture` returns the canonical `lsh.review-recovery-authorization/v1` binding text for the request. |
| `accountingOnlyEscalatedState(t, repo, lineage) CompactState` | `compact_escalation_accounting_test.go` (K21) | Built on **`pendingCompactCorrection`** and **`bindTargetedValidationForTest`** (K20, below). Produces an escalated state whose review and regression passed and only correction accounting overran; not persisted as escalated (the caller persists it). |
| `hash(s string) string` | `fixture_identity_helpers_test.go` (kept) | `"sha256:" + s` repeated 64 times. `hash("1")` = `sha256:` + 64 `1`s. For a multi-character `s` the result is not a valid digest; that is intended where used as an opaque revision. |
| `equalStrings(a, b []string) bool` | production `transaction.go` | Ordered element-wise equality. |
| `compactRecoveryAuthorizationBinding(lineage, revision, targetIdentity, actor, reason) string` | production `compact_store.go` | |

Production entry points are named per test below. All are package-internal unless capitalized.

Production constants used in assertions: `CompactReclaimRecordSchema` = `lsh.review-reclaim-record/v1`,
`CompactReclaimPrepared` = `prepared`, `CompactReclaimCommitted` = `committed`, `CompactAbandonAuthorizationSchema` =
`lsh.review-abandon-authorization/v2`, `compactAbandonUnavailable` = `unavailable`,
`CompactAbandonReasonOperatorDisposition` = `operator_disposition`, `compactStateFileName` = `review-state.json`,
`ReviewAuthorityStatusSchema` = `lsh.review-authority-status/v1`, `compactMaxAdmittedRoleResults` = 6,
`compactReviewerResultSizeLimit` = 4 MiB, `compactNonRoleStateSizeLimit` = 7 MiB, `compactRecordSizeLimit` = 32 MiB,
`MaxCompactCorrectionAttempts` = 1, `LensReliability` = `review-reliability`, `LensRisk` = `review-risk`,
`supportedLenses` = `[review-risk, review-resilience, review-readability, review-reliability]`. Authority statuses:
`active`, `invalid`, `invalidated`, `reset-in-progress`, `superseded`, `recovered`. Lock statuses: `owned`,
`released`, `ambiguous`.

---

## Shared fixtures: `store_shared_fixtures_test.go`

These move out of the originals into one new file. **Keep every name and signature exactly.** "Users" lists the files
that fail to compile without the fixture (found by compiling the package with the four originals emptied through
`go test -c -gcflags=-e -overlay`), plus K20's own new files.

Every fixture marks itself `t.Helper()` (where it takes `t`) and fails the test with `t.Fatal` on any unexpected error.
All use `context.Background()` unless stated.

### `newCompactTestState(t *testing.T, repo, lineage string) CompactState`

Users: `authority_disposition_closure_execute`, `authority_disposition_execute`, `authority_disposition_resume`,
`compact_active_authority`, `compact_forged_authorization`, `compact_inspect`, `compact_result_reopen`,
`compact_scope_recovery`, `compact_scoped_walks`, `compact_testfixtures` (K0), `compat_causality`,
`compat_correction_budget`, `compat_record_classification` (K7), `correction_plan_request`, `rt_t2_contract`,
`rt_t8_contract`, `targeted_validation_request`, and all four K20 files.

Exactly `newCompactTestStateWithIntended(t, repo, lineage, []string{})` (an empty, **non-nil** list).

### `newCompactTestStateWithIntended(t *testing.T, repo, lineage string, intended []string) CompactState`

Users: `compact_scope_recovery`, `compact_scoped_walks`, `compact_testfixtures` (K0), `targeted_validation_request`,
and K20 (status file, shared `correctedCompactTestStateWithIntended`).

1. `snapshot := SnapshotBuilder{Repo: repo}.Build(ctx, Target{Kind: TargetCurrentChanges, IntendedUntracked:
   intended})`. Pass `intended` through unchanged (no copy-to-nil). No `Projection`, `BaseRef` or `LedgerIDs`.
2. `risk, lines := SnapshotBuilder{Repo: repo}.ClassifySnapshotRisk(ctx, snapshot)`.
3. Lenses: start from `[]string{}` (empty, non-nil). `RiskMedium` → `[]string{LensReliability}`. `RiskHigh` → a fresh
   copy of `supportedLenses` (same order). Any other risk keeps the empty non-nil list.
4. Return `NewCompactState(Start{LineageID: lineage, Mode: ModeOrdinaryBounded, Generation: 1, Snapshot: snapshot,
   PolicyHash: hash("1"), RiskLevel: risk, SelectedLenses: lenses, OriginalChangedLines: &lines})`. No other `Start`
   field is set (no frozen policy content, request context or escalation).

It does not persist anything. The result carries a capture-phase revision derived by `NewCompactState`.

### `pendingCompactCorrection(t *testing.T, repo, lineage string) (CompactState, Snapshot)`

Users: `compact_escalation_accounting` (directly and through `accountingOnlyEscalatedState`), K20 abandon and target
status files.

1. `writeSnapshotFile(repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")`.
2. `state := newCompactTestState(t, repo, lineage)`.
3. Open `CompactAuthoritativeStore(ctx, repo, state.LineageID)`; `store.Replace("", "review/start", state)` (plain
   replace, **not** the atomic START).
4. Finding: `ID "R3-001"`, `Lens` = `state.SelectedLenses[0]` with the prefix `review-` trimmed, `Location
   "tracked.txt:5"`, `Severity "CRITICAL"`, `Claim "wrong value"`, `ProofRefs ["candidate-only failure"]`,
   `EvidenceClass EvidenceDeterministic`, `CausalDisposition CausalIntroduced`.
5. `captureAndCompleteCompactReview(t, store, state, CompactReviewInput{LensResults: [{Lens:
   state.SelectedLenses[0], Findings: [finding], Evidence: ["reviewed once"]}], Classifications: [{FindingID
   "R3-001", Class EvidenceDeterministic, Causality CausalIntroduced, Proof "changed hunk"}], RefuterOutcomes:
   []EvidenceResult{}})`; keep the returned state, ignore the record. (Requires exactly one selected lens; the content
   above classifies as medium risk.)
6. `state.BeginCorrection(1)`.
7. `writeSnapshotFile(repo, "tracked.txt", "base\none\ntwo\nthree\nfixed\n")`.
8. `fix := SnapshotBuilder{Repo: repo}.Build(ctx, Target{Kind: TargetFixDiff, BaseRef:
   state.CurrentSnapshot.CandidateTree, IntendedUntracked: state.InitialSnapshot.IntendedUntracked, LedgerIDs:
   state.FixFindingIDs})` (no `Projection`).
9. Return the in-memory state (correction in progress; only the START record is on disk) and `fix`.

### `correctedCompactTestState(t *testing.T, repo, lineage string) CompactState`

Users: `compact_forged_authorization`, `compact_inspect`, K20 abandon file.

Exactly `correctedCompactTestStateWithIntended(t, repo, lineage, []string{})`.

### `correctedCompactTestStateWithIntended(t *testing.T, repo, lineage string, intended []string) CompactState`

K20-internal (target status file and the function above). Keep it next to its sibling; the name is free but keeping it
is simplest.

1. `writeSnapshotFile(repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")`; for each path in `intended`, in order,
   `writeSnapshotFile(repo, path, "initial intended content\n")`.
2. `state := newCompactTestStateWithIntended(t, repo, lineage, intended)`.
3. Open the store; `Replace("", "review/start", state)`.
4. Finding: `ID "R3-001"`, `Lens "reliability"` (literal), `Location "tracked.txt:5"`, `Severity "CRITICAL"`,
   `Claim "candidate returns the wrong terminal value"`, `ProofRefs ["differential test fails only on candidate"]`,
   deterministic, introduced.
5. `captureAndCompleteCompactReview` with one result `{Lens: LensReliability, Findings: [finding], Evidence: ["focused
   differential test failed"]}`, classification `{R3-001, deterministic, introduced, Proof "changed hunk causes the
   failure"}`, refuter outcomes `[]EvidenceResult{}`. Keep the state.
6. `state.BeginCorrection(2)`.
7. `writeSnapshotFile(repo, "tracked.txt", "base\none\ntwo\nthree\nfixed\n")` (intended files are not rewritten).
8. `fix` = Build `Target{Kind: TargetFixDiff, BaseRef: state.InitialSnapshot.CandidateTree, IntendedUntracked:
   state.InitialSnapshot.IntendedUntracked, LedgerIDs: state.FixFindingIDs}` (note: **initial** candidate tree here).
9. `fixHash := FixDeltaHashForSnapshot(fix)`. Validation: `ScopedValidationResult{LedgerIDs: state.FixFindingIDs,
   FixCausedFindings: []Finding{}, FollowUps: []FollowUp{}, OriginalCriteria: {EvidenceHash: hash("2"), FixDeltaHash:
   fixHash, Passed: true}, CorrectionRegression: {EvidenceHash: hash("3"), FixDeltaHash: fixHash, Passed: true}}`.
10. `state.CompleteCorrectionVerification(fix, 2, bindTargetedValidationForTest(validation, fix))`.
11. Return the state (in memory; only the START record is on disk).

### `bindTargetedValidationForTest(validation ScopedValidationResult, fix Snapshot) ScopedValidationResult`

Users: `compact_escalation_accounting`, `targeted_validation_request`, K20 target status file and the corrected
fixture. Pure: returns the argument with `TargetedValidationRequestHash = hash("9")` and `CorrectionTargetIdentity =
fix.Identity`. No `t` parameter.

### `pristineReviewingFixture(t *testing.T, repo, lineage string) (CompactRecord, CompactStore)`

Users: `compact_abandon_authorization`, `compact_scoped_walks`, `compat_reclaim_history`,
`compat_repository_context` (K7), K20 abandon file.

`startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))`, then `store.Load()`. Returns the
loaded record and the store. The caller prepares the worktree first.

### `approvedCompactFixture(t *testing.T, repo, lineage string) (CompactRecord, CompactStore)`

Users: `compat_reclaim_history` (K7), K20 abandon file.

1. `state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))`.
2. One result per selected lens, in order: `{Lens: lens, Findings: []Finding{}, Evidence: ["reviewed"]}` (the list
   has exactly `len(SelectedLenses)` entries; empty when the risk selects no lens).
3. `state, started := captureAndCompleteCompactReview(t, store, state, {LensResults: results, Classifications:
   []FindingEvidence{}, RefuterOutcomes: []EvidenceResult{}})`.
4. `state.CloseCleanReviewOnLastEvent()`.
5. `store.Replace(started.Revision, "review/complete-review", state)`.
6. Return `store.Load()` and the store.

### `abandonAuthorized(t *testing.T, ctx context.Context, repo string, request CompactAbandonRequest) (CompactAbandonResult, error)`

Users: `compact_abandon_cascade_probe`, `compact_forged_authorization`, `compact_scoped_walks`,
`compat_reclaim_history` (K7), K20 abandon file.

Returns `AbandonCompactStore(ctx, repo, authorizeAbandon(t, ctx, repo, request))` unchanged (result and error).

`authorizeAbandon(t, ctx, repo, request) CompactAbandonRequest` is K20-internal (abandon file calls it directly too;
name free). Behavior:
- Return `request` unchanged when it already has a non-empty `MaintainerAuthorization`, or when
  `strings.TrimSpace(Reason)` or `strings.TrimSpace(Actor)` is empty.
- Else call `InspectCompactPristineAbandonment(ctx, repo, request.LineageID)`. On error, or when not `Eligible`,
  return `request` unchanged.
- Else set `ExpectedRevision = eligibility.Revision` and `MaintainerAuthorization =
  eligibility.Authorization(request.LineageID, request.Actor, request.Reason)` and return it.

Consequence the tests rely on: a request that was already authorized is never re-authorized, so editing its `Reason`
afterwards produces a stale authorization.

### `abandonFixtureRequest(record CompactRecord, _ ...CompactDiscardedWorkSummary) CompactAbandonRequest`

Users: `compact_abandon_cascade_probe`, `compact_scoped_walks`, `compat_reclaim_history` (K7), K20 abandon file.
Returns `CompactAbandonRequest{LineageID: record.State.LineageID, Reason: CompactAbandonReasonOperatorDisposition,
Actor: "maintainer@example.com"}`; no revision, no authorization. The variadic summary is accepted and ignored (two
K20 call sites pass one). Keep the variadic so the signature stays stable.

### `recoveryChainFixture(t *testing.T, repo, prefix string, n int) []CompactRecord`

Users: `compact_abandon_authorization`, `compact_abandon_cascade_probe`, K20 abandon file.

For `index` from 0 to `n-1`, in order:
1. `writeSnapshotFile(repo, "tracked.txt", "base\n" + prefix + " chain change " + strings.Repeat("x", index+1) +
   "\n")`.
2. `state := newCompactTestState(t, repo, prefix + "-g" + string(rune('1'+index)))` (lineages `<prefix>-g1`,
   `-g2`, `-g3`, ...).
3. When `index > 0`, with `predecessor := chain[index-1]`: `state.Generation = predecessor.State.Generation + 1` and
   `state.Recovery = &CompactRecoveryProvenance{PredecessorLineageID: predecessor.State.LineageID,
   PredecessorRevision: predecessor.Revision, Disposition: RecoveryInvalidated, Reason: "superseded by explicit
   recovery", Actor: "maintainer@example.com", RecoveredAt: time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC),
   MaintainerAuthorization: compactRecoveryAuthorizationBinding(predecessor.State.LineageID, predecessor.Revision,
   state.InitialSnapshot.Identity, "maintainer@example.com", "superseded by explicit recovery")}`.
4. When `index < n-1` (every member except the last): `state.Invalidate("superseded by explicit recovery")`, after
   step 3.
5. Open `CompactAuthoritativeStore(ctx, repo, state.LineageID)` and append `writeCompactFixtureRecord(t, store,
   state)` (raw write, no lock, no START binding).

Returns the records in chain order (index 0 is the root predecessor; the last is the live leaf).

### `abandonEntryAbsent(t *testing.T, repo, lineage string) bool`

Users: `compact_abandon_authorization`, `compact_abandon_cascade_probe`, K20 abandon file.
`base := reviewAuthorityRoot(ctx, repo)` (first return value; fatal on error); returns `os.IsNotExist` of
`os.Stat(<base>/v2/<lineage>)`.

### `hasAuthorityInventoryStatus(entries []AuthorityInventoryEntry, lineage string, status AuthorityStatus) bool`

Users: `compact_forged_authorization`, K20 abandon and inventory files. True when any entry has both
`LineageID == lineage` and `Status == status`. No `t` parameter.

### `authorityBytes(t *testing.T, root string) map[string][]byte`

K20-internal (inventory and target status files; name free). Walks `root` recursively and returns every regular
file's bytes keyed by its path relative to `root` (directories are skipped, so empty directories do not appear).
Fatal on any walk or read error. Compared with `reflect.DeepEqual`.

---

## File 1: `store_compact_record_test.go` (from compact_store, 12 tests)

Theme: the compact record's persisted shape and bounds, capture-phase derivation, the targeted-validator attempt
ledger, admitted-lens validation, trace outcomes on `Replace`, and successor immutability.

### Test: active record omits result dispositions and digests admitted roles stably

- Fresh repo. `record := CompactRecord{Schema: compactRecordSchema, Revision: hash("active-compact-record"), State:
  newCompactTestState(t, repo, "active-compact-record")}`.
- Reflection guard: if `CompactState` has a field named `ResultDispositions` (it does not today), set it to a
  one-element slice of its type. The guard makes a future reintroduction observable.
- `json.Marshal(record)`, decode only `state` into `map[string]json.RawMessage`. None of these keys may be present:
  `lens_results`, `findings`, `classifications`, `outcomes`, `follow_ups`, `result_dispositions`.
- `compactPreservedPayloadDigest([]byte("{}\n"))` must equal
  `sha256:ca3d163bab055381827226140568f3bef7eaac187cebd76878e0b63e9e442356`.

### Test: historical failed validator requires a local attempt

- No repo. `state := CompactState{State: StateCorrectionRequired, Recovery: &CompactRecoveryProvenance{
  ConsumedCorrectionAttempts: MaxCompactCorrectionAttempts}}`.
- `compactHistoricalFailedValidator(state)` must be false (recovery accounting without a local correction attempt is
  not a historical failed validator).

### Test: new compact state derives a non-circular capture phase before record creation

- Fresh repo; `state := newCompactTestState(…, "capture-phase-before-record")`.
- `validSHA256(state.CapturePhaseRevision)` true.
- Copy the state, clear `CapturePhaseRevision`, `deriveCompactCapturePhaseRevision(copy)` → no error and equal to
  `state.CapturePhaseRevision`.
- `record, _, err := makeCompactRecord(state)` → no error; `record.Revision != state.CapturePhaseRevision`.

### Test: capture-phase preimage includes the atomic START worktree identity

- Fresh repo; `state := newCompactTestState(…, "capture-phase-worktree")`.
- Set `state.InitialAtomicStart = &CompactAtomicStartBinding{LineageID: state.LineageID, WorktreeIdentity:
  hash("worktree-one"), TargetIdentity: state.InitialSnapshot.Identity, Selector: Target{Kind:
  state.InitialSnapshot.Kind}, PolicyHash: state.PolicyHash, Tier: state.RiskLevel, SelectedLenses: copy of
  state.SelectedLenses, OriginalChangedLines: state.OriginalChangedLines, CorrectionBudget: state.CorrectionBudget,
  CorrectionBudgetPolicy: state.CorrectionBudgetPolicy}`.
- `first := deriveCompactCapturePhaseRevision(state)`; change only `InitialAtomicStart.WorktreeIdentity` to
  `hash("worktree-two")`; `second := derive…`. Both without error; `first != second`.

### Test: record bounds refuse max-plus-one before persistence

- `entry := CompactAdmittedRoleResult{Value: json.RawMessage("{}")}`.
- `validateCompactRoleResultBounds` of 7 (`compactMaxAdmittedRoleResults + 1`) copies of `entry` → error.
- One entry whose `Value` is `compactReviewerResultSizeLimit + 1` zero bytes → error.
- Fresh repo; `state := newCompactTestState(…, "compact-non-role-bound")`; `state.InvalidationReason =
  strings.Repeat("x", compactNonRoleStateSizeLimit)`; `validateCompactNonRoleStateBounds(state)` → error.
- `validateCompactRecordWritePayload(make([]byte, compactRecordSizeLimit+1))` → error.
- Only "error is non-nil" is asserted in all four.

### Test: targeted validator attempt ledger replays and refuses a fourth attempt without mutation

- `repo, _, _, store := targetedValidationRequestFixture(t, "targeted-validator-attempt-ledger", true)`;
  `record := store.Load()`.
- `fix := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{Kind: TargetFixDiff, Projection:
  record.State.InitialSnapshot.Projection, BaseRef: record.State.CurrentSnapshot.CandidateTree, IntendedUntracked:
  record.State.InitialSnapshot.IntendedUntracked, LedgerIDs: record.State.FixFindingIDs})`.
- `request := BuildTargetedValidationRequestFromSnapshot(t.Context(), repo, record.State,
  record.State.CapturePhaseRevision, fix)`.
- For digests `hash("a")`, `hash("b")`, `hash("c")` in order: `store.RecordInconclusiveTargetedValidatorAttempt(
  t.Context(), request, digest)` → no error, `replayed == false`.
- `restarted := CompactAuthoritativeStore(t.Context(), repo, record.State.LineageID)`; recording `hash("c")` again
  through `restarted` → no error, `replayed == true`.
- `after := restarted.Load()`: `len(after.State.TargetedValidatorAttempts) == 3`. Remember `after.Revision`.
- Through the original `store`, record `hash("d")` → `errors.Is(err, ErrCompactTargetedValidatorAttemptsExhausted)`.
- Reload: revision unchanged and still 3 attempts.

### Test: compact state validates canonical admitted lens bindings

- Fresh repo, `tracked.txt` = `candidate\n`; `newCompactTestState(…, "canonical-admitted-lens-bindings")`, started via
  `startReviewingCompactAuthority`; `captureCompactLens(t, store, state, 0)`; `record :=
  requireCompactRoleCount(t, store, 1)`.
- `record.State.Validate()` → nil.
- Append a duplicate of `AdmittedRoleResults[0]`; `Validate()` → error (duplicate admitted lens tuple).

### Test: `Replace` commits and reports an unwritable trace outcome (#1854)

- Lineage `compact-trace-unwritable-commits-and-reports`; fresh repo; `newCompactTestState`; open the authoritative
  store (not started).
- `store.TracePath = t.TempDir()` (an existing directory, never openable as a file); `store.TraceOutcome = &outcome`
  (a zero `CompactTraceOutcome`).
- Replace the package var `compactTraceWarn` (signature `func(operation, path string, err error)`) with a recorder of
  `operation`; restore it in `t.Cleanup`.
- `revision, err := store.Replace("", "review/start", state)` → no error. `os.Stat(store.StatePath())` succeeds.
- `outcome.Persisted == false`, `outcome.ErrorClass != ""`, `outcome.Revision == revision`, `outcome.Operation ==
  "review/start"`, `outcome.Identity() != ""`.
- The recorder saw no calls (a projected outcome suppresses the stderr fallback).

### Test: `Replace` warns when no trace outcome is projected

- Lineage `compact-trace-unwritable-warns-without-outcome`; same setup but `TraceOutcome` left nil.
- Recorder: reports `t.Errorf` if called with a path other than `store.TracePath` or a nil error; records operation.
- `Replace("", "review/start", state)` → no error; state file exists; recorded operations equal exactly
  `["review/start"]` (`reflect.DeepEqual`).

### Test: `Replace` commits and reports a persisted trace outcome

- Lineage `compact-trace-writable-commits-and-reports`; `TracePath = <t.TempDir()>/trace.jsonl`; `TraceOutcome =
  &outcome`.
- `Replace` → no error; `outcome.Persisted == true`, `ErrorClass == ""`, `Revision` = returned revision, `Operation
  == "review/start"`.
- The trace file is readable and contains the bytes `"review/start"` (with the quotes).

### Test: `Replace` commits when no trace is requested

- Lineage `compact-trace-absent-commits-normally`; no `TracePath`. `Replace("", "review/start", state)` → no error;
  state file exists.

### Test: successor pins request context and agent escalation (A4)

- Fresh repo, `tracked.txt` = `candidate\n`. `previous := newCompactFixtureStateForTarget(t, repo,
  "successor-pins-request", Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})`; then
  `RiskLevel = RiskHigh`, `SelectedLenses` = copy of `supportedLenses`.
- `previous.FreezeRequestContext("S1 budget set --year rejects years before 2000.\n")` → nil.
- `previous.FreezeAgentEscalation(CompactAgentEscalation{Item: 2, Reason: "token parsing changed"})` → nil.
- `other := "S1 a different request.\n"`. Four mutations of a copy `next` (order irrelevant):
  1. `request replaced`: `RequestContextHash = compactPolicyContentHash(other)`, `FrozenRequestContext = &other`.
  2. `request dropped`: `RequestContextHash = ""`, `FrozenRequestContext = nil`.
  3. `escalation replaced`: `AgentEscalation = &CompactAgentEscalation{Item: 3, Reason: "token parsing changed"}`.
  4. `escalation dropped`: `AgentEscalation = nil`.
- For each: `validateCompactSuccessor("sha256:"+64×"a", previous, next, "review/complete-review")` must satisfy
  `errors.Is(err, ErrInvalidSuccessor)` and the message contains `immutable`.

---

## File 2: `store_abandon_test.go` (from compact_abandon, 18 tests)

Theme: maintainer abandonment of any v2 lineage entry: quarantine layout, proof binding, idempotent replay, cascade
to recovery successors, crash windows, unreadable and partial entries, the lock, and the read-only eligibility probe.
Also two pre-abandon tests that pin why abandonment exists (#1441).

Quarantine layout facts the tests read: `<root>/quarantine/<one dir per abandonment>/` holds `reclaim-record.json`
(a JSON `CompactReclaimRecord`) and `residue/<file>` (the moved entry files). `root` is the first return value of
`reviewAuthorityRoot(ctx, repo)`; entries live in `<root>/v2/<lineage>/`, the lock at `<root>/v2/LOCK`.

All requests below go through `abandonAuthorized` unless the test says `AbandonCompactStore` directly.

### Test: stale pristine reviewing lineage has no sanctioned exit (#1441)

- Fresh repo; `tracked.txt` = `base\naccidental change\n`; `record, store := pristineReviewingFixture(…,
  "abandon-stale-pristine")`.
- `gitSnapshot add -A`; `gitSnapshot commit -m "advance past the accidental lineage"`.
- `invalidated := record.State; invalidated.Invalidate("obsolete accidental lineage")` → nil (in memory).
- `store.Replace(record.Revision, "review/invalidate", invalidated)` → error containing `live repository snapshot no
  longer matches the reviewing authority`.
- `ReclaimIncompleteCompactStore(ctx, repo, CompactReclaimRequest{LineageID: "abandon-stale-pristine", Reason:
  "retire accidental lineage", Actor: "maintainer@example.com"})` → error containing `holds authoritative artifact`.

### Test: pristine invalidated lineage remains auditable

- Fresh repo; `tracked.txt` = `base\naccidental change\n`; pristine `abandon-pristine-invalidated`.
- `Invalidate("obsolete accidental lineage")`; `Replace(record.Revision, "review/invalidate", …)` → no error (live
  worktree still matches).
- `InventoryAuthority(ctx, repo)`: `Complete`, `Authoritative`, `Status == AuthorityStatusInvalidated`, and an entry
  for the lineage with status `invalidated`.
- Reclaim with `Reason "retire invalidated lineage"`, same actor → error containing `holds authoritative artifact`.

### Test: abandoning a stale pristine reviewing lineage quarantines the entry and restores inventory

1. Fresh repo. `approved, approvedStore := approvedCompactFixture(…, "abandon-unrelated-approved")` on the clean
   worktree.
2. `tracked.txt` = `base\naccidental change\n`; `record, store := pristineReviewingFixture(…,
   "abandon-stale-pristine")`.
3. `add -A`; `commit -m "advance past the accidental lineage"`.
4. Read `approvedStore.StatePath()` bytes (before) and `store.StatePath()` bytes (pristine payload).
5. `request := authorizeAbandon(t, ctx, repo, abandonFixtureRequest(record))`; `committed := abandonAuthorized(…,
   request)` → no error.
6. Record: `Schema == CompactReclaimRecordSchema`, `Status == committed`, `LineageID == record.State.LineageID`,
   `SourcePath == store.Dir`, `Reason == request.Reason`, `Actor == request.Actor`, `ReclaimedAt` non-zero.
7. Proof `committed.Abandonment`: non-nil; `Schema == CompactAbandonAuthorizationSchema`; `LineageID` = the lineage;
   `Revision == record.Revision`; `SnapshotIdentity == record.State.InitialSnapshot.Identity`;
   `DiscardedWork.CapturedLensResults` empty; `DiscardedWork.FindingsPresent == false`.
8. `committed.Residue` equals exactly `["review-state.json"]`.
9. `QuarantinePath` has prefix `<root>/quarantine/` (with the separator).
10. `store.Dir` no longer exists. `<QuarantinePath>/residue/review-state.json` bytes equal the pristine payload.
11. `<QuarantinePath>/reclaim-record.json` decodes to a record with `Status == committed`, non-nil `Abandonment` whose
    `Schema == CompactAbandonAuthorizationSchema` and `Revision == record.Revision`.
12. The approved lineage's state bytes are unchanged.
13. `CompactAuthorityLeaves(ctx, repo)` → no error, exactly one leaf, its (unexported) `lineageID ==
    approved.State.LineageID`. `InventoryAuthority` → `Complete` and `Authoritative`.
14. Exact replay `abandonAuthorized(…, request)` → no error, `Status == committed`, same `QuarantinePath`.
    `os.ReadDir(<root>/quarantine)` has exactly 1 entry.
15. Copy `request`, set `Reason = "different reason"` (authorization stays the old one) → error containing `no
    committed abandonment record matches`.
16. `tracked.txt` = `base\nfresh work\n`; `createAtomicCompactAuthority(t, ctx, repo, newCompactTestState(…,
    "abandon-fresh"))` → no error.

### Test: abandon quarantines a terminal invalidated lineage

- Fresh repo; `unrelated, unrelatedStore := approvedCompactFixture(…, "abandon-unrelated-approved")`.
- `tracked.txt` = `base\naccidental change\n`; pristine `abandon-pristine-invalidated`; `Invalidate("obsolete
  accidental lineage")`; `Replace(record.Revision, "review/invalidate", …)` → no error; `record = store.Load()`.
- Read unrelated state bytes and the invalidated entry's state bytes.
- `abandonAuthorized(…, abandonFixtureRequest(record))` → no error; `Status == committed`; `Cascaded` empty.
- `residue/review-state.json` equals the invalidated payload; `store.Dir` gone; unrelated bytes unchanged.

### Test: abandon accepts every state and refuses only invalid requests (7 subtests, one shared repo)

One `initSnapshotRepo` for the whole test; the subtests run in this order and the worktree carries over:

1. **`terminal approved lineage`**: `approvedCompactFixture(…, "abandon-terminal-approved")` (clean worktree).
   Abandon → no error and `committed`; `store.Dir` gone; `Abandonment` non-nil with `Revision == record.Revision`.
2. **`terminal escalated lineage`**: `state := correctedCompactTestState(…, "abandon-terminal-escalated")`; force
   `state.State = StateEscalated`; open the store; `record := writeCompactFixtureRecord(t, store, state)`. Abandon →
   no error and `committed`.
3. **`lineage with captured review data`**: `state, _ := pendingCompactCorrection(…, "abandon-corrected")`; open the
   store; `record := writeCompactFixtureRecord(…)`; `summary := compactDiscardedWorkSummary(t.Context(), store,
   record)` → no error; abandon `abandonFixtureRequest(record, summary)` → no error.
4. **`finalize journal artifact`**: `tracked.txt` = `base\nfinalize journal change\n`; pristine
   `abandon-finalize-journal`; write `<store.Dir>/finalize-attempt-journal.json` = `{}\n` (0644). Abandon → no error.
5. **`interrupted atomic residue`**: `tracked.txt` = `base\natomic residue change\n`; pristine
   `abandon-atomic-residue`; write `<store.Dir>/.atomic-12345` = `partial\n`. Abandon → no error.
6. **`missing reason or actor`**: `tracked.txt` = `base\ncas change\n`; pristine `abandon-missing-reason`; read the
   state bytes; request = `abandonFixtureRequest(record)` with `Reason = "  "` (so not authorized) → error containing
   `non-empty reason and actor`; state bytes unchanged.
7. **`absent lineage without committed record`**: request `{LineageID: "abandon-never-existed", ExpectedRevision:
   "r", Reason: "retire ghost", Actor: "maintainer@example.com"}` → error containing `no committed abandonment record
   matches`.

### Test: abandon binds the actual admitted reviewer result

- `fixture := newCompactReviewerCaptureFixture(t, "abandon-admitted-result")`; submit
  `fixture.store.CaptureAdmittedReviewerResult(ctx, fixture.request)` → no error; `record := fixture.store.Load()`.
- `summary := compactDiscardedWorkSummary(ctx, fixture.store, record)` → no error.
- `abandonAuthorized(t, ctx, fixture.store.repo, abandonFixtureRequest(record, summary))` → no error.
- `committed.Abandonment.DiscardedWork.CapturedLensResults` equals exactly `["00-review-reliability"]` (`"00-" +
  LensReliability`).

### Test: abandon summary uses admitted values instead of duplicate projections

- Fixture `abandon-tampered-projections`; capture as above; load.
- `baseline := compactDiscardedWorkSummary(t.Context(), store, record)`; compute it again; the two are
  `reflect.DeepEqual`. (Retired projections can no longer be put into `CompactState`; the test pins that the summary
  is derived only from the admitted role value.)

### Test: abandon summary degrades to unverifiable on malformed admitted evidence

- Fixture `abandon-malformed-admitted`; capture; load.
- `tampered := record` with `AdmittedRoleResults = cloneCompactAdmittedRoleResults(record.State.AdmittedRoleResults)`
  and entry 0's `Value = json.RawMessage(`{"malformed":`)`.
- `compactDiscardedWorkSummary(t.Context(), store, tampered)` → error.
- `compactAbandonDiscardedWork(t.Context(), store, tampered)` → no error and `Unverifiable == true`.

### Test: crash before the residue rename leaves a prepared record, and a retry succeeds

- Fresh repo; `tracked.txt` = `base\ninterrupted change\n`; pristine `abandon-interrupted`; `request :=
  abandonFixtureRequest(record)` (unauthorized; each `abandonAuthorized` call authorizes it afresh).
- Replace package var `reclaimQuarantineResidue` (`func(string, string) error`) with one returning
  `errors.New("simulated crash before residue rename")`; restore in `t.Cleanup`.
- `prepared, err := abandonAuthorized(…)` → error non-nil; `prepared.Status == prepared`, `QuarantinePath != ""`,
  `Abandonment != nil`; `store.StatePath()` still exists.
- Restore the hook; retry → no error; `Status == committed`; `QuarantinePath != prepared.QuarantinePath`;
  `store.Dir` gone.

### Test: committed-rewrite failure refuses replay against the prepared orphan

- Fresh repo; `tracked.txt` = `base\ncommit rewrite change\n`; pristine `abandon-commit-rewrite`; read pristine bytes;
  `request := authorizeAbandon(…, abandonFixtureRequest(record))`.
- Replace package var `persistReclaimRecord` (`func(CompactReclaimRecord) error`) with one that returns
  `errors.New("simulated crash before committed rewrite")` when `record.Status == committed`, else delegates to the
  original. Restore in `t.Cleanup`.
- `prepared, err := abandonAuthorized(…, request)` → error; `prepared.Status == prepared`, `QuarantinePath != ""`,
  `Abandonment != nil`; the error text contains `prepared.QuarantinePath`.
- `store.Dir` gone; `residue/review-state.json` equals the pristine bytes; `reclaim-record.json` decodes with `Status
  == prepared` and non-nil `Abandonment`.
- Restore the hook. Replay the same authorized `request` → error containing both `no committed abandonment record
  matches` and `<root>/quarantine`.

### Test: abandon quarantines a corrupted non-pristine invalidated record

- Fresh repo; `tracked.txt` = `base\none\ntwo\nthree\nfour\n`; `newCompactTestState(…,
  "abandon-corrupted-invalidated")`; `startReviewingCompactAuthority`; `captureCompactLens(t, store, state, 0)` (no
  findings); `record := store.Load()`.
- Hand-craft: `record.State.State = StateInvalidated`, `record.State.InvalidationReason = "hand-crafted corruption"`;
  `record.Revision = compactStateRevision(json.Marshal(record.State))`; write `json.MarshalIndent(record, "", "  ")`
  + `\n` to `StatePath()` (0644). Those written bytes are the expected payload.
- `abandonAuthorized(…, abandonFixtureRequest(record))` → no error, `committed`.
- Proof: non-nil, `DiscardedWork.Unverifiable`, `Revision == "unavailable"`, `SnapshotIdentity == "unavailable"`.
- `residue/review-state.json` equals the written bytes; `store.Dir` gone.

### Test: abandon cascades to recovery successors without orphan edges

- Fresh repo; `unrelated, unrelatedStore := approvedCompactFixture(…, "abandon-cascade-unrelated")`; `chain :=
  recoveryChainFixture(t, repo, "abandon-cascade", 3)`; read unrelated bytes.
- `cascadeRequest := authorizeAbandon(…, abandonFixtureRequest(chain[1]))`; `committed :=
  AbandonCompactStore(ctx, repo, cascadeRequest)` (direct) → no error.
- `committed.Status == committed`, `committed.LineageID == chain[1].State.LineageID`.
- `committed.Cascaded` has exactly 1 record: `LineageID == chain[2].State.LineageID`, `Status == committed`,
  `Abandonment != nil`, `Abandonment.Revision == chain[2].Revision`.
- `abandonEntryAbsent` true for chain[1] and chain[2]; false for chain[0]. Unrelated bytes unchanged.
- `scan := scanCompactAuthority(ctx, repo)`; `compactAuthorityGraphViolations(scan.records)` returns no violations.
- Replay `AbandonCompactStore(ctx, repo, cascadeRequest)` → no error and the same `QuarantinePath`.
- `abandonAuthorized(…, abandonFixtureRequest(chain[0]))` → no error and `Cascaded` empty.

### Test: abandon quarantines an unreadable record without interpreting it

- Fresh repo; `_, unrelatedStore := approvedCompactFixture(…, "abandon-unreadable-unrelated")`; read its bytes.
- `tracked.txt` = `base\nunreadable change\n`; pristine `abandon-unreadable`; `truncated :=
  truncateCompactStateFile(t, store)`.
- Abandon request `{LineageID: "abandon-unreadable", Reason: CompactAbandonReasonOperatorDisposition, Actor:
  "maintainer@example.com"}` → no error.
- `Status == committed`; proof non-nil, `Unverifiable`, `Revision` and `SnapshotIdentity` both `unavailable`.
- `residue/review-state.json` equals `truncated`; `abandonEntryAbsent(…, "abandon-unreadable")`; unrelated bytes
  unchanged.

### Test: abandon absorbs an interrupted START without review state (4 map cases)

- Fresh repo; `base := reviewAuthorityRoot(…)`. For each case (order irrelevant), create `<base>/v2/<name>` (0755),
  write each listed file with `partial\n` (0644), then abandon `{LineageID: name, Reason: operator_disposition,
  Actor: maintainer@example.com}`:

  | name | files |
  |---|---|
  | `abandon-start-empty` | none |
  | `abandon-start-residue` | `.atomic-9999`, `review-receipt.json` |
  | `abandon-start-other` | `notes.txt` |
  | `abandon-start-no-state` | `finalize-attempt-journal.json` |

- Each: no error, `committed`, `len(Residue) == len(files)`; every file exists under `<QuarantinePath>/residue/`;
  the entry dir is gone.

### Test: abandon leaves a legacy v1 twin untouched

- Fresh repo; `tracked.txt` = `base\ncollision change\n`; `_, store := pristineReviewingFixture(…,
  "abandon-collision")`.
- Create `<base>/v1/abandon-collision/HEAD` = `legacy\n`.
- Abandon `{LineageID "abandon-collision", operator_disposition, maintainer@example.com}` → no error;
  `SourcePath == store.Dir`; `Cascaded` empty; v1 `HEAD` still reads `legacy\n`; v2 entry absent.

### Test: abandon fails fast with lock busy and mutates nothing

- Fresh repo; `tracked.txt` = `base\nlocked change\n`; pristine `abandon-locked`; read state bytes.
- `holder := acquireStoreLock(<base>/v2/LOCK)`; abandon `abandonFixtureRequest(record)`; then `holder.release()`.
- Error satisfies both `errors.Is(err, ErrStoreLockContended)` and `errors.Is(err, ErrConcurrentUpdate)`.
- State bytes unchanged; `<base>/quarantine` does not exist.

### Test: abandon resolves several lineages stuck in reviewing (#1793)

- Fresh repo. For `index` 0..3: `tracked.txt` = `base\nstuck change ` + `strings.Repeat("y", index+1)` + `\n`;
  `pristineReviewingFixture(…, "stuck-reviewing-" + string(rune('a'+index)))` (a..d); `add -A`; `commit -m "advance
  past stuck lineage"`.
- For each stuck record in order: snapshot the state bytes of every **later** one; abandon
  `abandonFixtureRequest(record)` → no error, `committed`, `Cascaded` empty; each later one's bytes unchanged.
- `InventoryAuthority` → no error, `Complete`, `Authoritative`, zero entries.
- `createAtomicCompactAuthority(…, newCompactTestState(…, "stuck-fresh-start"))` → no error.

### Test: abandonment inspection is eligible for every present entry

- Fresh repo; `approved, _ := approvedCompactFixture(…, "abandon-eligible-approved")`.
- `InspectCompactPristineAbandonment(ctx, repo, approved lineage)` → no error, `Eligible`, `Revision ==
  approved.Revision`.
- For `abandon-eligible-absent` → no error, not eligible.
- `mkdir <base>/v2/abandon-eligible-empty`; inspect → no error, eligible.

---

## File 3: `store_authority_inventory_test.go` (from status, 8 tests)

Theme: `InventoryAuthority` and `InventoryAuthorityForLineage`, the read-only authority status report: entry statuses,
lock evidence, recovery edges, lineage scoping. Read-only means byte-identical authority afterwards.

### Test: inventory reports active and malformed entries without mutation

- Fresh repo; `newCompactTestState(…, "active-lineage")`; open store; `Replace("", "review/start", state)`.
- `root := reviewAuthorityRoot(…)`; create `<root>/v2/broken-lineage/review-state.json` = `{broken\n` (dir 0755,
  file 0644). `before := authorityBytes(t, root)`.
- `report := InventoryAuthority(ctx, repo)` → no error; `report.Schema == ReviewAuthorityStatusSchema`; entries have
  `active-lineage`/`active` and `broken-lineage`/`invalid`; `authorityBytes` after equals before.

### Test: inventory reports reset residue and an owned lock

- Fresh repo; create `<root>/v2/reset-lineage/.atomic-interrupted` = `partial` (0600).
- `lock := acquireStoreLock(<root>/v2/LOCK)`; release deferred.
- Report: entry `reset-lineage`/`reset-in-progress`; `len(Locks) == 1`, `Locks[0].Status == owned`, `Locks[0].Owner
  == nil`.

### Test: inventory distinguishes released, busy and malformed lock truth (3 rows)

Each row: fresh repo; `lockPath := <root>/v2/LOCK`; create its directory (0755).

| name | LOCK content written (0600) | hold | want status | `Complete` | `Problem` non-empty |
|---|---|---|---|---|---|
| `released metadata` | `{"schema":"lsh.review-store-lock/v1","owner_id":"released","pid":42,"host":"old-host","acquired_at":"2026-07-14T00:00:00Z"}` + `\n` | no | `released` | true | false |
| `busy advisory lock` | empty file (written only because `hold`) | yes | `owned` | true | false |
| `malformed metadata` | `not-json\n` | no | `ambiguous` | false | true |

Steps: write the content (non-empty content first; else an empty file when `hold`). Read `before`. When `hold`,
`acquireStoreLock(lockPath)` and re-read `before` after acquiring; make sure the holder is released at the end
(deferred fallback too). Run `InventoryAuthority`; assert `len(Locks) == 1`, status, `Owner == nil`, `Complete`, and
`(Problem != "") == wantProblem`. Then read LOCK again **before releasing** (release clears the owner payload, #2504)
and require it equal `before`. Then release.

### Test: lock probe failure is ambiguous and non-mutating

- `path := <t.TempDir()>/LOCK` with `{"schema":"lsh.review-store-lock/v1","owner_id":"old","pid":42,"host":"old-host","acquired_at":"2026-07-14T00:00:00Z"}` + `\n` (0600).
- Replace package var `probeExistingStoreLock` (`func(*os.File) (bool, error)`) with one returning `false,
  errors.New("probe unavailable")`; restore in cleanup.
- `evidence, exists := inventoryLock(AuthorityVersionCompact, "", path)`: `exists` true, `Status == ambiguous`,
  `Problem` contains `probe existing lock inode`, `Owner == nil`. File bytes unchanged.

### Test: inventory rejects ambiguous lock evidence

- Fresh repo; `<root>/v2/LOCK` = `not-json\n` (0600).
- Report: `Complete` false, `Authoritative` false, `Status == invalid`, `len(Locks) == 1`, `Locks[0].Status ==
  ambiguous`.

### Test: inventory reports a recovered successor and a superseded predecessor

- `repo, predecessor, store, record := correctionScopeRecoveryFixture(t, "recovery-predecessor")`.
- `process_helper.go` = `package processhelper\n`; `successor := newCompactTestStateWithIntended(…,
  "recovery-successor", ["process_helper.go"])`; `successor.Generation = predecessor.Generation + 1`.
- Request `CompactRecoveryRequest{PredecessorLineageID: predecessor.LineageID, ExpectedPredecessorRevision:
  record.Revision, Successor: successor, Disposition: RecoveryScopeChanged, Reason: "scope changed", Actor:
  "maintainer"}` with `MaintainerAuthorization = recoveryAuthorizationFixture(request)`.
  `recovered := RecoverCompactAuthority(ctx, repo, request)` → no error.
- Report: `Complete`; predecessor `superseded`; successor `recovered`.
- Generation gap: `recovered.State.Generation++`; `_, payload := makeCompactRecord(recovered.State)`; write it to
  `<dir(store.Dir)>/recovery-successor/review-state.json` (0644).
- `CompactAuthorityLeaves(ctx, repo)` → **no error** (a gap does not poison enumeration); the successor's lineage is
  not among the leaves' `lineageID`s; the predecessor is.
- Report again: no error; successor `invalid`; predecessor **not** `superseded`.

### Test: inventory reports a recovered escalated successor and a superseded predecessor

- Fresh repo; `predecessor, _, record := escalatedCompactAuthorityFixture(t, repo,
  "escalated-recovery-predecessor")`; `tracked.txt` = `changed recovery target\n`.
- `successor := recoveredEvidenceSuccessor(t, repo, predecessor, "escalated-recovery-successor")` (File 4 helper).
- Actor `maintainer@example.com`, reason `recover escalated review`; authorization =
  `compactRecoveryAuthorizationBinding(predecessor.LineageID, record.Revision, successor.InitialSnapshot.Identity,
  actor, reason)`; `RecoverCompactAuthority` with `Disposition: RecoveryEscalated` → no error.
- Report: `Complete`, `Authoritative`, predecessor `superseded`, successor `recovered`.

### Test: inventory for a lineage scopes entries and rejects unknown or malformed selectors

- Fresh repo; start `lineage-alpha` and `lineage-beta` with `Replace("", "review/start", …)` each (clean worktree).
- `InventoryAuthorityForLineage(ctx, repo, "lineage-alpha")` → no error, exactly 1 entry with `LineageID ==
  "lineage-alpha"`, `report.Status == active`.
- `lineage-nonexistent` → error containing `contains no entries for lineage "lineage-nonexistent"`.
- `invalid/lineage` → error containing `canonical lowercase kebab-case identifier`.

---

## File 4: `store_target_status_test.go` (from target_status, 26 tests)

Theme: `AssessTargetStatus`, the read-only answer to "what governs the live target": applicability (`current`,
`unrelated`, `ambiguous`, `corrupted`), the action and recovery disposition, the decision projection, history
independence, operational versus semantic failures, and bounded coherent reads.

Common request: `targetStatusCurrentChangesRequest()` = `TargetStatusRequest{Target: Target{Kind:
TargetCurrentChanges, IntendedUntracked: []string{}}}`; many tests write the same literal inline (equivalent).

### Local helpers (name free; behavior fixed)

1. **`targetStatusCurrentChangesRequest() TargetStatusRequest`**: as above.
2. **Persist escalated recovery fixture** `(t, repo, state CompactState) (CompactStore, CompactRecord)`: fatal when
   `state.State != StateEscalated` or the lineage is empty; `store := writeTerminalTargetStatusAuthority(…)`; returns
   the store and `store.Load()`.
3. **Recovered evidence successor** `(t, repo, predecessor CompactState, lineage string) CompactState`:
   `newCompactTestState(t, repo, lineage)` with `Generation = predecessor.Generation + 1`. Also used by File 3.
4. **Write terminal authority** `(t, repo, state) CompactStore`: opens the store, writes `makeCompactRecord(state)`
   bytes to `StatePath()` (mkdir 0755, 0644). Same effect as `writeCompactFixtureRecord` except it returns the store.
5. **Write approved history** `(t, repo, count int)`: for `index` 0..count-1, lineage `fmt.Sprintf("status-history-%03d",
   index)`; `newCompactTestState`; `startReviewingCompactAuthority`; empty result `{Findings: []Finding{}, Evidence:
   ["reviewed"]}` per selected lens; `captureAndCompleteCompactReview` with empty classifications and refuter outcomes;
   `CloseCleanReviewOnLastEvent()`; `Replace(started.Revision, "review/complete-review", state)`. All lineages are
   built over the same worktree.
6. **Operational failure fixture** `(t, lineage) string`: fresh repo; `tracked.txt` = `candidate\n`; start
   `newCompactTestState(…, lineage)` through `startReviewingCompactAuthority`; returns the repo.
7. **Git argv contains** `(args []string, sequence ...string) bool`: true when `sequence` is non-empty and appears
   as a contiguous run inside `args`.
8. **Persist canonical rejected validator authority** `(t, lineage) (repo string, CompactState)`:
   - `repo, state, revision, store := targetedValidationRequestFixture(t, lineage, true)`.
   - `request := BuildTargetedValidationRequest(ctx, repo, state, revision)`.
   - `fix` = Build `Target{Kind: TargetFixDiff, Projection: state.InitialSnapshot.Projection, BaseRef:
     state.CurrentSnapshot.CandidateTree, IntendedUntracked: state.InitialSnapshot.IntendedUntracked, LedgerIDs:
     state.FixFindingIDs}`.
   - `evidence := CompactTargetedValidatorEvidence{TargetedValidationRequestHash: request.RequestHash,
     CorrectionTargetIdentity: request.CorrectionTargetIdentity, OriginalCriteria: {Passed: false, Evidence: ["the
     corrected candidate still fails the original criterion"]}, CorrectionRegression: {Passed: true, Evidence: ["the
     correction introduced no unrelated regression"]}, FollowUps: []FollowUp{}}`.
   - `validation := ScopedValidationResult{LedgerIDs: state.FixFindingIDs, FixCausedFindings: []Finding{}, FollowUps:
     evidence.FollowUps, OriginalCriteria: {EvidenceHash: compactTargetedValidatorEvidenceHashForDomain(
     "original-criteria", evidence.OriginalCriteria), FixDeltaHash: FixDeltaHashForSnapshot(fix)} (Passed false),
     CorrectionRegression: {EvidenceHash: …ForDomain("correction-regression", evidence.CorrectionRegression),
     FixDeltaHash: same, Passed: true}, TargetedValidationRequestHash: request.RequestHash, CorrectionTargetIdentity:
     request.CorrectionTargetIdentity}`.
   - Payload `json.Marshal(compactAdmittedTargetedValidatorValue{Outcome: "failed", Evidence: &evidence})`.
   - `store.CaptureAdmittedTargetedValidatorResult(ctx, CompactAdmittedTargetedValidatorResultRequest{ExpectedRequest:
     request, Payload: payload, Evidence: &evidence, Validation: &validation, Complete: func(next) { return
     next.CompleteCorrectionVerification(fix, 1, validation) }})` → no error.
   - Returns the repo and `store.Load().State`.
Also used here, from the shared file: `correctedCompactTestStateWithIntended`, `authorityBytes`,
`bindTargetedValidationForTest`, `newCompactTestState(WithIntended)`. The Git helper process is a test function,
below.

### Test: target-status decision fails closed before an adapter can broaden recovery

- No repo. `base := TargetStatusResult{Applicability: TargetApplicabilityCurrent, Action: TargetStatusActionRecover,
  ActionDisposition: RecoveryScopeChanged, TargetIdentity: "sha256:target", Projection: TargetProjectionStatus{Kind:
  TargetBaseDiff, Projection: ProjectionWorkspace, BaseTree: "next-base"}, authorityTargetKind: TargetCurrentChanges,
  authorityProjection: ProjectionWorkspace}` (cross-kind: authority is current-changes, projection is base-diff).
- `decision := projectTargetStatusDecision(base)`: `decision.Decision.RecoverySelector == nil`;
  `CandidateRelation == current`, `SemanticTransition == recover`, `TargetIdentity == "sha256:target"`.

### Test: assess classifies every applicability state (4 subtests)

`requireSnapshotGit`. Request = current changes, empty intended. Each subtest uses its own fresh repo.

1. **`current target fresh start`**: `tracked.txt` = `candidate\n`; start `review-current`; `record := store.Load()`.
   Result: `Applicability == current`, `State == StateReviewing`; `LineageID`, `Generation` equal the state's;
   `Revision == record.Revision`; `OriginalChangedLines`, `Tier == RiskLevel`, `CorrectionBudget` equal the state's;
   `TargetIdentity == InitialSnapshot.Identity`; `Projection.CurrentCandidateTree == CurrentSnapshot.CandidateTree`.
2. **`unrelated`**: `tracked.txt` = `first candidate\n`; start `review-old`; then `tracked.txt` = `different
   candidate\n`. Result: `unrelated`, `Action == TargetStatusActionStart`, `LineageID == ""`.
3. **`ambiguous`**: `tracked.txt` = `candidate\n`; start `review-b` (keep its store as `unrelated`), then `review-a`.
   - Unselected: `ambiguous`, `Action == TargetStatusActionSelectLineage`, `CandidateLineageIDs` equals exactly
     `["review-a", "review-b"]` (sorted).
   - Selected `LineageID = "review-a"`: no error, `current`, `LineageID == "review-a"`.
   - Overwrite `review-b`'s state file with `{\n` (0644). Selected `review-a` again: still no error, `current`,
     `review-a`.
   - Selected `review-b`: no error, `Applicability == corrupted`.
4. **`corrupted`**: `tracked.txt` = `candidate\n`; start `review-corrupt`; overwrite its state with `{\n`.
   - Unselected: no error and `Applicability != corrupted` (a corrupt unrelated entry never makes the live target
     corrupted).
   - Selected `review-corrupt`: `corrupted`, `Action == TargetStatusActionRepairAuthority`, `Replayability ==
     ReplayabilityManualActionRequired`. `json.Marshal(result)` contains neither the repo path nor
     `review-state.json`.

### Test: escalated changed target with changed scope recovers

- Fresh repo; `state := accountingOnlyEscalatedState(t, repo, "escalated-changed-scope-status")`; `_, record :=`
  persist escalated recovery fixture.
- `tracked.txt` = `changed recovery target\n`; `added.txt` = `added recovery scope\n`.
- Assess `{Target: {current changes, IntendedUntracked: ["added.txt"]}, LineageID: state.LineageID}`: no error,
  `current`, `State == StateEscalated`, `Action == recover`, `ActionDisposition == RecoveryEscalated`, `LineageID`
  equal, `Revision == record.Revision`.

### Test: accounting-only escalation status offers recovery instead of a dead-end stop

- Fresh repo; `accountingOnlyEscalatedState(…, "accounting-only-status-dead-end")`; persist escalated fixture.
- Assess with empty intended and the lineage selected: no error; `Action == recover`, `ActionDisposition ==
  RecoveryEscalated`; `Decision.RecoverySelector == nil` and `Decision.SelectorFreeAccountingOnlyRecovery == true`.

### Test: failed-criteria escalation status still stops with an unchanged target

1. Fresh repo; `tracked.txt` = `base\none\ntwo\nthree\nfour\n`; `newCompactTestState(…,
   "failed-criteria-status-dead-end")`; `startReviewingCompactAuthority`. Fatal unless `CorrectionBudget >= 2` and
   exactly one selected lens.
2. Finding `R3-001`, lens `reliability`, `tracked.txt:5`, `CRITICAL`, claim `candidate retains the wrong value`, proof
   `candidate-only differential failure`, deterministic, introduced. `captureAndCompleteCompactReview` with result
   `{Lens: SelectedLenses[0], Findings: [finding], Evidence: ["reviewed exact candidate tree"]}`, classification
   `{R3-001, deterministic, introduced, "changed hunk"}`, refuter outcomes empty.
3. `BeginCorrection(1)`; `tracked.txt` = `base\none\ntwo\nthree\nfixed\n`; `fix` = Build `{TargetFixDiff, Projection:
   InitialSnapshot.Projection, BaseRef: CurrentSnapshot.CandidateTree, IntendedUntracked: InitialSnapshot's, LedgerIDs:
   FixFindingIDs}`.
4. Validation via `bindTargetedValidationForTest({LedgerIDs, FixCausedFindings: [], FollowUps: [], OriginalCriteria:
   {hash("2"), fixHash, Passed: true}, CorrectionRegression: {hash("3"), fixHash, Passed: **false**}}, fix)`;
   `state.CompleteCorrection(fix, 1, validation)` → nil.
5. Require `state.State == StateEscalated` and `compactAccountingOnlyEscalation(state) == false`.
6. Persist escalated fixture → `record`.
7. Assess (lineage selected, empty intended): no error, `Action == TargetStatusActionStop`, `ActionDisposition ==
   ""`, `Revision == record.Revision`.
8. Restore `tracked.txt` = `base\none\ntwo\nthree\nfour\n`; assess unselected: no error, `current`, `LineageID` =
   the lineage, `Action == stop`, `Decision.SemanticTransition == stop`, `TargetIdentity == InitialSnapshot.Identity`.

### Test: accounting-only escalation recovery still requires maintainer authorization

- Fresh repo; `accountingOnlyEscalatedState(…, "accounting-only-auth-required")`; persist → `record`.
- `successor := recoveredEvidenceSuccessor(…, state, "accounting-only-auth-required-successor")`.
- `RecoverCompactAuthority` with `Disposition: RecoveryEscalated`, reason `recover accounting-only escalation`, actor
  `maintainer@example.com`, `MaintainerAuthorization: "wrong-authorization"` →
  `errors.Is(err, ErrCompactRecoveryAuthorizationInexact)`.

### Test: compact target status uses the exact current candidate and live projection

- Fresh repo; `tracked.txt` = `candidate\n`; `new.txt` = `initial\n`. Builder `SnapshotBuilder{Repo: repo}` (build
  errors ignored in the original; a rewrite may check them).
  - `initial` = Build `{current changes, IntendedUntracked: ["new.txt"]}`.
  - `new.txt` = `corrected\n`; `live` = same target.
  - `fix` = Build `{TargetFixDiff, BaseRef: initial.CandidateTree, IntendedUntracked: ["new.txt"], LedgerIDs:
    ["R1-001"]}`.
- `state := CompactState{InitialSnapshot: initial, CurrentSnapshot: fix, GenesisPaths: initial.Paths}`.
- `compactLiveTargetMatchesSnapshot(ctx, repo, state, live, true)` → true.
- Copy with `CurrentSnapshot.IntendedUntrackedProof = initial.IntendedUntrackedProof` → still true.
- `projection := targetProjectionFromCompact(state, targetProjectionFromSnapshot(live))`: `Kind == live.Kind`,
  `PathsDigest == live.PathsDigest`, `IntendedUntrackedProof == live.IntendedUntrackedProof`,
  `CurrentSnapshotIdentity == live.Identity`, `InitialSnapshotIdentity == initial.Identity`.

### Test: assess reconstructs after restart without mutation

- `requireSnapshotGit`; fresh repo; `tracked.txt` = `candidate\n`; start `review-restart`.
- `before := authorityBytes(root)`. Assess twice (current changes, empty intended, unselected): both no error,
  `reflect.DeepEqual(first, second)`, `first.Projection.InitialSnapshotIdentity == InitialSnapshot.Identity`,
  `first.Projection.CurrentSnapshotIdentity == CurrentSnapshot.Identity`. Authority bytes unchanged.

### Test: plural stale lineages are unrelated, with recovery left optional (organic-dx 3e)

- `requireSnapshotGit`; fresh repo; `tracked.txt` = `reviewed candidate\n`; approved history count 2; `add -A`;
  `commit -m "deliver reviewed candidate"`; `tracked.txt` = `related follow-up\n`.
- Assess common request: `unrelated`, `Action == start`, `Replayability == ReplayabilityNotReplayable`, `LineageID ==
  ""`; `CandidateLineageIDs` equals exactly `["status-history-000", "status-history-001"]` (`equalStrings`).

### Test: single stale lineage stays unrelated without a candidate listing

- Same as above with history count 1. Same four assertions, plus `len(CandidateLineageIDs) == 0`.

### Test: exact ambiguity survives alongside stale lineages

- Same prefix with history count 2 and commit; then `tracked.txt` = `different candidate\n`; start `review-exact-b`,
  then `review-exact-a`.
- Assess: `ambiguous`, `Action == select_lineage`, `CandidateLineageIDs` exactly `["review-exact-a",
  "review-exact-b"]`.

### Test: reopened lenses advertise only quarantined recapture

- `repo, store, state := highRiskCaptureAuthority(t, "status-reopen-recapture")`; `captureCompactLens` for every
  order 0..3; `record := requireCompactRoleCount(t, store, 4)`.
- `store.CaptureAdmittedRefuterResult(t.Context(), CompactAdmittedRefuterResultRequest{ExpectedRevision:
  record.State.CapturePhaseRevision, TargetIdentity: record.State.InitialSnapshot.Identity, RequestHash: hash("d"),
  Payload: []byte(`{"results":[]}`)})` → nil. `beforeReopen := requireCompactRoleCount(t, store, 5)`.
- `record = reopenOneCapturedLens(t, repo, store, beforeReopen, LensRisk)`.
- For each `(order, lens)` of `record.State.SelectedLenses`: `ActiveAdmittedLensResult(order)` → no error;
  `captured == (lens != LensRisk)`; when captured, `entry.CapturePhaseRevision ==
  beforeReopen.State.CapturePhaseRevision`.
- Assess (lineage selected, empty intended): no error, `current`, `State == StateReviewing`.

### Test: target-status result has no authority path fields

- Reflect over `TargetStatusResult` fields (exported and unexported): no field name, lowercased, contains `path` or
  `dir`.

### Test: compact authority lock failures are operational

- `IsCompactAuthorityOperationalFailure` is true for `&AuthorityLockTimeoutError{Timeout: 2 * time.Second}` and for
  `&AuthorityLockCancelledError{Cause: context.Canceled}`.

### Test: a changed canonical rejected validator is unrelated

- `repo, state := persistCanonicalRejectedValidatorAuthority(t, "status-canonical-rejection")`.
- Assess common request: no error, `current`, `Action == stop`.
- `tracked.txt` = `normal candidate after rejection\n`. Assess: no error, `unrelated`, `Action == start`,
  `ActionDisposition == ""`, `LineageID == ""`; and the returned `state.State == StateEscalated`.

### Test: recovery status names the disposition recovery accepts (#1469 Case B, 4 subtests)

`requireSnapshotGit`.

1. **`correction-required genesis expansion recovers as scope_changed`**: `repo, predecessor :=
   correctionScopeRecoveryFixture(t, "disposition-expansion")`; `process_helper.go` = `package processhelper\n`;
   assess `{current changes, IntendedUntracked: ["process_helper.go"]}` with the lineage: no error, `State ==
   StateCorrectionRequired`, `Action == recover`, `ActionDisposition == RecoveryScopeChanged`.
2. **`correction-required pure contraction recovers as scope_changed`**: `correctionContractionRecoveryFixture(t,
   "disposition-contraction")`; `deleted.txt` = `delete me\n` (restores the committed content); assess with empty
   intended and the lineage: same four assertions.
3. **`changed historical failed validator starts unrelated review`**: `repo, _, _ :=
   persistHistoricalFailedValidatorAuthority(t, "disposition-historical")`; `tracked.txt` = `changed normal
   candidate\n`; assess unselected: no error, `unrelated`, `Action == start`, `ActionDisposition == ""`, `LineageID
   == ""`.
4. **`invalidated authority recovers as invalidated`**: fresh repo; `tracked.txt` = `candidate\n`; start
   `disposition-invalidated`; load; `Invalidate("scope drift")`; `Replace(record.Revision, "review/invalidate", …)`;
   assess with the lineage: no error, `State == StateInvalidated`, `Action == recover`, `ActionDisposition ==
   RecoveryInvalidated`.

### Test: correction recovery disposition mirrors recovery rules (2 rows)

`requireSnapshotGit`. Each row: `repo, predecessor := fixture(t, "mirror-" + name)`; apply the mutation; build `live`
= current changes with the row's intended list; `requested := predecessor` with `InitialSnapshot = live`.

| name | fixture | mutation | intended | want |
|---|---|---|---|---|
| `expansion` | `correctionScopeRecoveryFixture` | `process_helper.go` = `package processhelper\n` | `["process_helper.go"]` | `RecoveryScopeChanged` |
| `contraction` | `correctionContractionRecoveryFixture` | `deleted.txt` = `delete me\n` | `[]` | `RecoveryScopeChanged` |

Assertions: `classifyCompactCorrectionTarget(ctx, repo, predecessor, requested, false)` → no error and
`compactCorrectionTargetRecover`; `compactCorrectionRecoveryDisposition(predecessor, live) == want`.

### Test: committed corrected intended history is unrelated

- `requireSnapshotGit`; fresh repo; `state := correctedCompactTestStateWithIntended(t, repo,
  "status-committed-correction", ["new.txt"])`; `store := writeTerminalTargetStatusAuthority(t, repo, state)`.
- `add -A`; `commit -m "deliver corrected candidate"`; `rev-parse HEAD^{tree}` (trimmed) must equal
  `state.CurrentSnapshot.CandidateTree`.
- Snapshot `authorityBytes(root)` and the state file bytes.
- Assess (empty intended, unselected): no error, `unrelated`, `Action == start`, `LineageID == ""`. State file bytes
  and authority bytes unchanged.

### Test: missing historical intended path is non-applicable (2 rows)

- `requireSnapshotGit`; fresh repo; `historical.txt` = `reviewed historical content\n`; `state :=
  receiptFreeLastEventClosedCompactState(t, repo, "status-missing-intended", ["historical.txt"])`; write terminal
  authority.
- `add -A`; `commit -m "deliver reviewed candidate"`; HEAD tree equals `CurrentSnapshot.CandidateTree`; `git rm
  historical.txt`; `commit -m "remove delivered historical path"`. Snapshot `authorityBytes`.
- Rows (subtests, sharing the repo, in order):

  | name | target intended | setup |
  |---|---|---|
  | `clean follow-up` | `[]` | none |
  | `disjoint follow-up` | `["next.txt"]` | `next.txt` = `next slice\n` |

  Each: assess `{Target}` unselected → no error, `unrelated`, `Action == start`, `LineageID == ""`.
- After both: authority bytes unchanged.

### Test: assess Git subprocess count is history independent

- `requireSnapshotGit`. Save package var `gitCommandContext` (`func(ctx, name string, args ...string) *exec.Cmd`);
  restore in cleanup.
- For history sizes 1, 10, 100: fresh repo; `tracked.txt` = `reviewed candidate\n`; approved history of that size;
  `add -A`; `commit -m "deliver reviewed candidate"`; `tracked.txt` = `related follow-up\n`. Wrap
  `gitCommandContext` with a counter that delegates; assess (empty intended); restore; require no error. Collect the
  count.
- `t.Logf` the counts. Require all three equal and the first at most 20.

### Test: assess propagates operational authority failures (6 subtests)

`requireSnapshotGit`. "Not corrupted" below means `result.Applicability != TargetApplicabilityCorrupted`.

1. **`git exit 73`**: repo from the operational fixture (`status-git-exit`); `tracked.txt` = `drifted candidate\n`.
   `t.Setenv("LSH_TARGET_STATUS_GIT_HELPER", "exit73")`. Replace `gitCommandContext`: when the argv contains
   `--git-common-dir`, return `exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTargetStatusGitHelperProcess$",
   "--")`; else delegate. Request = common with `LineageID = "status-git-exit"`. Require `errors.As(err,
   *GitCommandError)` with `ExitCode == 73`, and not corrupted.
2. **`git timeout`**: fixture `status-git-timeout`; save and restore `gitCommandContext`, `LocalGitCommandTimeout`,
   `gitCommandWaitDelay`; env helper `sleep`; set the timeout to 25 ms and the wait delay to 10 ms; same command
   redirect. Common request unselected. Require `errors.As(err, *GitCommandTimeoutError)` and not corrupted.
3. **`git process control`**: fixture `status-git-control`; save/restore package var `gitProcessTreeStarter`
   (`func(*exec.Cmd) (func() error, error)`). `cause := errors.New("job object assignment denied")`. For commands whose
   `Args` contain `--git-common-dir`: `command.Start()` (return its error if any), then return a kill func
   (`command.Process.Kill()`) and `cause`; others delegate. Require `errors.As(err, *GitProcessControlError)`,
   `errors.Is(err, cause)`, and not corrupted.
4. **`context cancellation`**: fixture `status-context-cancel`; `live` = Build of the common target with a live
   context; a context cancelled before the call; `assessTargetStatusSnapshot(ctx, repo, request, live)` →
   `errors.Is(err, context.Canceled)` and not corrupted.
5. **`context deadline`**: fixture `status-context-deadline`; same with a deadline one second in the past →
   `errors.Is(err, context.DeadlineExceeded)` and not corrupted.
6. **`non-not-exist filesystem failure`**: fresh repo; `tracked.txt` = `candidate\n`; start `status-filesystem-error`;
   remove its state file and create a **directory** at that path (0755). Assess common request:
   `errors.As(err, *os.PathError)`, **not** `errors.Is(err, os.ErrNotExist)`, and not corrupted.

### Test: explicit reviewing status rejects semantic and ineligible frozen candidates (3 subtests)

1. **`fully occupied drifted candidate stops`**: `fixture := newCompactReviewerCaptureFixture(t,
   "frozen-complete")`; submit `fixture.request`; overwrite `<repo>/internal/a.go` with `package internal\n\nfunc
   Value() int { return 3 }\n` (0644). Assess `{current changes, []}` with `LineageID = fixture.state.LineageID`: no
   error, `current`, same lineage, `Action == stop`, `Replayability == ReplayabilityManualActionRequired`.
2. **`semantic frozen evidence`**: fresh repo; `tracked.txt` = `candidate\n`; start `frozen-semantic`; load (error
   ignored); set `record.State.InitialSnapshot.Paths = ["missing.txt"]`. `eligible, _, err :=
   explicitReviewingCompactCandidate(ctx, repo, targetStatusCandidate{compact: &record})`; `status, statusErr :=
   targetStatusFailure(TargetStatusResult{}, err)`. Require `eligible == false`, `statusErr == nil`,
   `status.Applicability == corrupted`, `status.Action == repair_authority`.
3. **`non-reviewing selected lineage`**: fresh repo; `tracked.txt` = `candidate\n`; start `frozen-not-reviewing`; load; set `State =
   StateInvalidated` (in memory); `explicitReviewingCompactCandidate` → `eligible == false` and `err == nil`.

### Test: assess bounds unstable compact authority reads

- `requireSnapshotGit`; fresh repo; `tracked.txt` = `candidate\n`; start `status-authority-churn`.
- `originalPayload` = `makeCompactRecord(state)` bytes; `alternate` = state with `ReviewerContextLevel =
  ReviewerContextLevelProviderCommand`, `alternatePayload` = its record bytes.
- Replace package var `targetStatusCompactAuthorityReadHook` (`func(lineage, phase string, attempt int)`); restore in
  cleanup. Hook: only when `lineage` matches, `phase == "after-state"` and no prior write error: increment `writes`;
  write `alternatePayload` on odd counts and `originalPayload` on even counts to `StatePath()` (0644), keeping any
  write error.
- Assess with the lineage selected. No hook write error; `errors.Is(err, ErrConcurrentUpdate)`; not corrupted;
  `writes == 3` exactly (three bounded attempts).

### Test: assess stops a stable read on context cancellation

- `requireSnapshotGit`; fresh repo; `tracked.txt` = `candidate\n`; start `status-authority-cancel` through
  `startReviewingCompactAuthority`. Context with cancel. Hook: on matching lineage and
  `after-state`, count and `cancel()`.
- Assess with that context and the lineage: `errors.Is(err, context.Canceled)`, not corrupted, exactly 1 hook call.

### Test: assess stops a stable read on deadline

- Same setup with lineage `status-authority-deadline`. `context.WithTimeout(250 ms)`. Hook: on matching lineage and `after-state`,
  count and block until `ctx.Done()`.
- Assess: `errors.Is(err, context.DeadlineExceeded)`, not corrupted, at most 1 hook call (a slow runner may exhaust
  the deadline during Git snapshot setup before any observation; no second attempt may start).

### Test: `TestTargetStatusGitHelperProcess` (helper process, keep the name)

Not a real test: the `git exit 73` and `git timeout` subtests re-execute the test binary with
`-test.run=^TestTargetStatusGitHelperProcess$` in place of `git --git-common-dir`. Behavior by the environment
variable `LSH_TARGET_STATUS_GIT_HELPER`: `exit73` → `os.Exit(73)`; `sleep` → sleep 10 s; anything else (including
unset, the normal suite run) → return and pass. Keep the function name, the env var and the `-test.run` pattern in
sync; renaming any one breaks the other two silently (the redirect would run zero tests and exit 0). The K0 TestMain
runs first in the child process too, which is fine.

---

## Cross-file dependencies

**Declarations other files use (keep exact name and signature; move to `store_shared_fixtures_test.go`):**

| Name | Defined today in | Used by (outside K20) |
|---|---|---|
| `newCompactTestState` | compact_store | 17 files (see its section), including K0 `compact_testfixtures_test.go`, K7 `compat_causality`/`compat_correction_budget`/`compat_record_classification`, and contract tests `rt_t2_contract`, `rt_t8_contract` |
| `newCompactTestStateWithIntended` | compact_store | `compact_scope_recovery`, `compact_scoped_walks`, `compact_testfixtures` (K0), `targeted_validation_request` |
| `pendingCompactCorrection` | compact_store | `compact_escalation_accounting` |
| `correctedCompactTestState` | compact_store | `compact_forged_authorization`, `compact_inspect` |
| `bindTargetedValidationForTest` | compact_store | `compact_escalation_accounting`, `targeted_validation_request` |
| `pristineReviewingFixture` | compact_abandon | `compact_scoped_walks`, `compat_reclaim_history` (K7), `compat_repository_context` (K7) |
| `approvedCompactFixture` | compact_abandon | `compat_reclaim_history` (K7) |
| `abandonAuthorized` | compact_abandon | `compact_abandon_cascade_probe`, `compact_forged_authorization`, `compact_scoped_walks`, `compat_reclaim_history` (K7) |
| `abandonFixtureRequest` | compact_abandon | `compact_abandon_cascade_probe`, `compact_scoped_walks`, `compat_reclaim_history` (K7) |
| `recoveryChainFixture` | compact_abandon | `compact_abandon_cascade_probe`, `store_abandon_binding` |
| `abandonEntryAbsent` | compact_abandon | `compact_abandon_cascade_probe`, `store_abandon_binding` |
| `hasAuthorityInventoryStatus` | status | `compact_forged_authorization` |

**K20-internal cross-file helpers** (used by more than one K20 file; names free): `authorityBytes` (status and
target status), `authorizeAbandon` (abandon file and inside `abandonAuthorized`), `correctedCompactTestStateWithIntended`
(target status and `correctedCompactTestState`), `recoveredEvidenceSuccessor` (target status and inventory).
Everything else is used only in its own file: `persistCanonicalRejectedValidatorAuthority`,
`persistEscalatedRecoveryFixture`, `writeTerminalTargetStatusAuthority`, `writeApprovedTargetStatusHistory`,
`targetStatusOperationalFailureFixture`, `targetStatusCurrentChangesRequest`, `gitInvocationContains`.

**Declarations these files use from other test files**: see "Shared dependencies". K21 owns `captureCompactLens`,
`requireCompactRoleCount`, `highRiskCaptureAuthority`, `reopenOneCapturedLens`, `targetedValidationRequestFixture`,
`correctionScopeRecoveryFixture`, `correctionContractionRecoveryFixture`, `recoveryAuthorizationFixture` and
`accountingOnlyEscalatedState`; whichever of K20/K21 lands later must keep those names. Note the cycle:
`accountingOnlyEscalatedState` (K21) calls `pendingCompactCorrection` and `bindTargetedValidationForTest` (K20), and
K20's target-status tests call it back.

## References to these files elsewhere in the repo

`git grep` of the four basenames (excluding similarly named files such as `review_status_test.go`,
`doctor_status_test.go`, `invalidated_status_test.go`):

- `docs/specs/go/test-triage.md:86` (the K20 row) and `docs/specs/go/test-triage.tsv` rows 500 (compact_abandon), 532
  (compact_store), 596 (status), 602 (target_status).
- `docs/specs/go/tests-k0.md:164-165` (shared deps naming `compact_store_test.go`), `:186, 203, 274, 285, 354` and
  `:708-715` (K0 helper users listing `compact_abandon`, `compact_store`, `target_status`).
- `docs/specs/go/tests-k7.md:37, 39` (the K20 fixtures it depends on).
- `docs/specs/go/reviewtransaction-t1.md:1449` (compact_store).
- `docs/specs/go/reviewtransaction-t2.md:1055, 1194, 1299` (compact_store; 1055 names `compactTraceWarn` coverage).
- `docs/specs/go/reviewtransaction-t3.md:1367` (target_status).
- `docs/specs/go/reviewtransaction-t5.md:434, 556` (compact_store).
- `docs/specs/go/reviewtransaction-t6.md:1237` (target_status, `ReviewerContextLevelProviderCommand`).
- `docs/specs/go/reviewtransaction-t7.md:1362-1363, 1403-1404` (target_status, compact_store).
- `docs/specs/go/reviewtransaction-t8.md:1364, 1411` (target_status, compact_store).
- `docs/specs/go/reviewtransaction-t10.md:1151, 1154, 1197` (compact_abandon, status).
- `docs/specs/go/reviewtransaction-t11.md:580, 686, 716, 718` (target_status).

**Test names cited by other docs or code:** none. No doc, script or source file names any of the 64 test functions.
The only by-name reference is internal: the `-test.run=^TestTargetStatusGitHelperProcess$` re-exec inside the target
status file.

No Go code, script or build file reads these test files by path. The docs references are prose; after the rewrite
they should point at the new file names (a doc-only follow-up in the step-4 reference sweep).

## Done criteria

1. The five new files compile in package `reviewtransaction` with the four originals deleted, and every kept file
   listed under "Cross-file dependencies" (including K0 `compact_testfixtures_test.go`, the K7 `compat_*` files and
   `rt_t2_contract_test.go`/`rt_t8_contract_test.go`) compiles unchanged.
2. `go test -count=1 ./internal/reviewtransaction` passes; `go vet ./internal/reviewtransaction` is clean;
   `internal/gofmtcheck` passes; `scripts/deadcode-ratchet.sh` reports no new unreachable functions.
3. Counts: 64 test functions (12 + 18 + 8 + 26, the helper process included), with enumerated subtests or cases:
   4 (successor mutations) + 7 (abandon states) + 4 (interrupted START entries) + 3 (lock rows) + 4 (applicability)
   + 4 (dispositions) + 2 (mirror rows) + 2 (missing intended path) + 6 (operational failures) + 3 (frozen candidates).
4. The shared fixtures produce identical values: a quick check is that the K7 `compat_*` tests and the
   `authority_disposition_*` tests, which hash records built from `newCompactTestState`, pass unchanged.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/doctor_status_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/compact_active_authority_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_escalation_accounting_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_scope_recovery_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/invalidated_status_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/targeted_validation_request_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
