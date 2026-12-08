# K21: store (part b) and recovery tests in internal/reviewtransaction

Unit K21 rewrites, clean-room, eleven inherited test files of `internal/reviewtransaction` (package
`reviewtransaction`, internal tests) listed in the "Keep and rewrite" table of `test-triage.md`. A writer builds the
new files from this document alone; then the originals are deleted in the same commit. Every scenario, table row and
assertion below has to survive.

**Snapshot.** Branch `feat/own-license-rewrite` at `9faf8880c`. All 54 test functions in scope pass today
(`go test -count=1 -run '^(<names>)$' ./internal/reviewtransaction`, about 28 s, 64 subtests).

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Subtests / rows | Exported helpers (keep names) | Proposed new file |
|---|---:|---:|---|---|---|
| compact_active_authority | 300 | 4 | 0 | `captureCompactLens`, `requireCompactRoleCount`, `highRiskCaptureAuthority`, `reopenOneCapturedLens` | `role_authority_test.go` |
| compact_result_reopen | 143 | 2 | 0 | none | `role_authority_test.go` |
| compact_escalation_accounting | 181 | 5 | 0 | `accountingOnlyEscalatedState` | `correction_escalation_accounting_test.go` |
| targeted_validation_request | 527 | 11 | 6 + 5 + 8 | `targetedValidationRequestFixture` | `correction_targeted_request_test.go` |
| correction_plan_request | 266 | 2 | 4 + 4 | none | `correction_plan_authority_test.go` |
| compact_inspect | 307 | 4 | 2 + 2 | none | `recovery_edge_inspection_test.go` |
| compact_forged_authorization | 251 | 3 | 0 | `forgedRecoveryPair` | `recovery_forged_authorization_test.go` |
| compact_scope_recovery | 447 | 11 | 6 + 3 + 8 + 7 + 7 | `correctionScopeRecoveryFixture`, `correctionContractionRecoveryFixture`, `recoveryAuthorizationFixture` | `recovery_scope_test.go` |
| compact_scoped_walks | 291 | 5 | 0 | none | `recovery_unreadable_lineage_test.go` |
| compact_abandon_cascade_probe | 104 | 3 | 0 | none | `recovery_abandon_cascade_test.go` |
| selectorless_committed_correction_binding | 277 | 4 | 2 | none | `recovery_committed_predecessor_test.go` |
| **total** | **3,094** | **54** | **64** | 10 names | 10 new files |

No file in the package starts with `role_`, `recovery_` or `correction_` except the production
`correction_plan_request.go` and its test (which this unit deletes); none of the ten proposed names exists. Check the
K20 proposals before landing, since K20 is specified at the same time. Test function names are free (no other file or
doc calls them). Local helper names are free **except the ten in the "Exported helpers" column**, which other kept
files call (see "Cross-file dependencies").

## Shared dependencies (not part of K21; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| `initSnapshotRepo`, `writeSnapshotFile`, `gitSnapshot`, `requireSnapshotGit`, TestMain sandbox HOME | `testmain_test.go` (K0) | Template repo: one commit `base` with `tracked.txt` = `base\n`, `deleted.txt` = `delete me\n`. `gitSnapshot` returns untrimmed combined output and fails the test on a git error. `requireSnapshotGit` skips under `-short`. |
| `startReviewingCompactAuthority`, `startReviewingCompactFixture`, `newCompactFixtureStateForTarget`, `startReviewingFixtureLineage`, `captureAndCompleteCompactReview`, `compactLensCaptureRequest`, `captureAdmittedCorrectionFinding`, `newCompactReviewerCaptureFixture` (fields `store`, `state`, `request`), `correctionRequiredCompactAuthority`, `createAtomicCompactAuthority`, `writeCompactFixtureRecord`, `persistSemanticallyInvalidCompactState` | `compact_testfixtures_test.go` (K0) | Specified in `tests-k0.md` ("Reviewing authorities", "Capture and completion", "Lifecycle fixtures", "Raw record writes"). Key facts used here: `captureAndCompleteCompactReview` returns the completed state **in memory, not persisted**, plus the last loaded record (Replace against its revision); it captures refuter outcomes with request hash `hash("f")`. `startReviewingCompactAuthority` uses the atomic start; `startReviewingCompactFixture` writes `Replace("", "review/start", …)` with no atomic binding. `writeCompactFixtureRecord` writes `makeCompactRecord(state)` straight to `store.StatePath()` (0644, `MkdirAll` the dir) without locks and returns the record. `persistSemanticallyInvalidCompactState` turns the first `"state": "reviewing",` into `"state": "invalidated",`. `correctionRequiredCompactAuthority` writes `tracked.txt` = `base\none\ntwo\nthree\nwrong\n`, finding `R3-001` at `tracked.txt:5` on the first lens, and returns a persisted `correction_required` state (budget 2 for that file, one lens `review-reliability`). `newCompactReviewerCaptureFixture`'s request evidence is `["inspected internal/a.go:1 against the complete frozen candidate"]`, lens `review-reliability`, no findings. |
| `newCompactTestState(t, repo, lineage) CompactState`, `newCompactTestStateWithIntended(t, repo, lineage, intended []string) CompactState` | `compact_store_test.go` (K20, keep the names) | Snapshot of `TargetCurrentChanges` with the given intended-untracked list (empty for the first); risk and lines from `ClassifySnapshotRisk`; lenses: none for low, `[review-reliability]` for medium, all four for high; `NewCompactState` with `ModeOrdinaryBounded`, generation 1, `PolicyHash = hash("1")`. Not persisted. In a clean template repo it is low risk, no lenses, no paths. `tracked.txt` = `candidate\n` gives medium, one lens, 2 lines. |
| `correctedCompactTestState(t, repo, lineage) CompactState` | `compact_store_test.go` (K20) | Writes `tracked.txt` = `base\none\ntwo\nthree\nfour\n`, persists a start (`Replace("", "review/start")`), completes a review with one deterministic introduced finding on `review-reliability`, `BeginCorrection(2)`, writes `…fixed\n`, builds the fix diff from the **initial** candidate tree, and calls `CompleteCorrectionVerification(fix, 2, …)` with both checks passed. Returns the in-memory state (the store still holds the start record). |
| `pendingCompactCorrection(t, repo, lineage) (CompactState, Snapshot)` | `compact_store_test.go` (K20) | Writes `tracked.txt` = `base\none\ntwo\nthree\nfour\n`; start; finding `R3-001` (lens `reliability`, `tracked.txt:5`, CRITICAL, `wrong value`); complete; `BeginCorrection(1)`; writes `…fixed\n`; returns the in-memory `correction_required` state (budget 2, original lines 4, cumulative 0, one lens) and the fix-diff snapshot built from the current candidate tree. |
| `bindTargetedValidationForTest(validation, fix) ScopedValidationResult` | `compact_store_test.go` (K20) | Sets `TargetedValidationRequestHash = hash("9")` and `CorrectionTargetIdentity = fix.Identity`. |
| `pristineReviewingFixture(t, repo, lineage) (CompactRecord, CompactStore)`, `abandonAuthorized(t, ctx, repo, CompactAbandonRequest) (CompactAbandonResult, error)`, `abandonFixtureRequest(record) CompactAbandonRequest`, `recoveryChainFixture(t, repo, prefix, n) []CompactRecord`, `abandonEntryAbsent(t, repo, lineage) bool` | `compact_abandon_test.go` (K20, keep the names) | `abandonFixtureRequest` = lineage of the record, reason `CompactAbandonReasonOperatorDisposition`, actor `maintainer@example.com`. `recoveryChainFixture` builds `n` lineages `<prefix>-g1`, `-g2`, …; each rewrites `tracked.txt` = `base\n<prefix> chain change <x repeated index+1>\n`; each successor carries an `invalidated`-disposition recovery bound to its predecessor; every element but the last is invalidated; all written with `writeCompactFixtureRecord`. `abandonEntryAbsent` is true when `<authority root>/v2/<lineage>` does not exist. |
| `hasAuthorityInventoryStatus(entries, lineage, status) bool` | `status_test.go` (K20) | True when an entry has that lineage and status. |
| `hash(s string) string` | `fixture_identity_helpers_test.go` (kept) | `"sha256:" + s repeated 64 times` (not a real digest unless `s` is one hex digit). |

Production values used below (all package-level): lens constants `LensRisk` = `review-risk`, `LensResilience` =
`review-resilience`, `LensReadability` = `review-readability`, `LensReliability` = `review-reliability`;
`supportedLenses` = `[risk, resilience, readability, reliability]` in that order, so **selected order 0 is risk and
order 3 is reliability** in a high-risk state. `compactMaxAdmittedRoleResults` = 6. `compactStateFileName` =
`review-state.json`. `compactInspectionEntryMalformed` = `malformed_compact_state`.
`compactRecoveryEdgeUnchangedTarget` = `unchanged_target`, `compactRecoveryEdgeMalformedAuthorization` =
`malformed_recovery_authorization`. `CompactRecoveryEdgeExitAbandon` = `review abandon`.
`ReleaseScopeRecoveryAuthorization` = `lsh.release-scope-recovery/v1`. Escalation causes `budget_exceeded`,
`original_criteria_failed`, `correction_regression_failed`. Two package **variables** are swapped by tests and must
stay variables: `loadCompactRecoveryRecords` (`compact_inspect.go`) and `persistReclaimRecord` (`compact_reclaim.go`).

---

## File 1: `role_authority_test.go`

Replaces `compact_active_authority` and `compact_result_reopen`. Theme: the record's admitted role results are the
only capture authority; capture, reopen and the derived view all act on it.

### Exported helpers (keep exact names and signatures; other files call them)

1. **`captureCompactLens(t *testing.T, store CompactStore, state CompactState, order int, findings ...Finding)`**.
   `t.Helper()`; submits `store.CaptureAdmittedReviewerResult(t.Context(), compactLensCaptureRequest(t, store,
   state, order, findings...))`; `t.Fatal` on error. Returns nothing.
2. **`requireCompactRoleCount(t *testing.T, store CompactStore, want int) CompactRecord`**. `t.Helper()`;
   `store.Load()` (fatal on error); fatal unless `len(record.State.AdmittedRoleResults) == want` **and** that count is
   `<= compactMaxAdmittedRoleResults` (message names count, want and bound). Returns the loaded record.
3. **`highRiskCaptureAuthority(t *testing.T, lineage string) (string, CompactStore, CompactState)`**. `t.Helper()`;
   `initSnapshotRepo`; `tracked.txt` = `candidate\n`; `newCompactTestState(t, repo, lineage)`; then override:
   `RiskLevel = RiskHigh`, `SelectedLenses` = a copy of `supportedLenses` (4 lenses), policy string
   `frozen test policy` with `PolicyHash = compactPolicyContentHash(policy)` and `FrozenPolicyContent = &policy`;
   start it with `startReviewingCompactAuthority`. Returns repo, store, the started state (state `reviewing`).
4. **`reopenOneCapturedLens(t *testing.T, repo string, store CompactStore, record CompactRecord, lens string)
   CompactRecord`**. `t.Helper()`. If `record.State.State == StateReviewing`: derive `CompactReviewView()`, call
   `CompleteReview(CompactReviewInput{LensResults: view.LensResults})` on `record.State`, and persist with
   `record.Revision = store.Replace(record.Revision, "review/complete-review", record.State)` (fatal on any error).
   Then build `CompactResultReopenRequest{LineageID: state lineage, ExpectedRevision: record.Revision,
   TargetIdentity: InitialSnapshot.Identity, Reason: "reviewer input was wrong", Actor: "maintainer",
   QuarantineLenses: [lens]}`; `PrepareCompactResultReopen(t.Context(), repo, request)`; set
   `MaintainerAuthorization = plan.RequiredMaintainerAuthorization`; `ReopenCompactReviewerResults(t.Context(), repo,
   request)`; reload and return `store.Load()`. Fatal on every error.

### Local helper

- **assert active lens orders** `(t, state CompactState, want ...bool)`: for each index `order` of `want`, call
  `state.ActiveAdmittedLensResult(order)`; fail when it errors or when `found != want[order]`.

### Test: reopen removes the selected lens and the dependent refuter (pure function)

From `TestCompactReopenRemovesSelectedLensAndDependentRefuterFromTheOnlyAuthority`.

1. `highRiskCaptureAuthority(t, "record-only-reopen")`; `captureCompactLens` for orders 0..3 with no findings;
   `requireCompactRoleCount(4)`. `phase` = that record's `State.CapturePhaseRevision`.
2. `store.CaptureAdmittedRefuterResult(t.Context(), CompactAdmittedRefuterResultRequest{ExpectedRevision: phase,
   TargetIdentity: initial identity, RequestHash: hash("b"), Payload: {"results":[]}})`; no error.
   `requireCompactRoleCount(5)`; take its state.
3. `view := state.CompactReviewView()`; `state.CompleteReview({LensResults: view.LensResults, RefuterOutcomes:
   view.RefuterOutcomes})`; assert `state.State == StateValidating`. `original` =
   `cloneCompactAdmittedRoleResults(state.AdmittedRoleResults)` (entries 0..3 are lens orders 0..3, entry 4 is the
   refuter).
4. `next, removed, err := reopenCompactAdmittedRoleResults(state, []string{LensRisk})`: no error;
   `len(next.AdmittedRoleResults) == 3` and `len(removed) == 2`; `next.CapturePhaseRevision != phase`. For every
   entry of `next`: its role is not `CompactRoleRefuter` and its lens is not `LensRisk`; every lens entry keeps
   `CapturePhaseRevision == phase` and is `reflect.DeepEqual` to `original[entry.SelectedOrder]`. For every removed
   entry with role refuter: `len(Value) == 0` (the audit keeps no refuter payload).
5. Copy `state`, drop the last admitted entry (the refuter) into a fresh slice, reopen `[LensRisk]` again: no error,
   exactly one removed entry with role `CompactRoleLens`, and 3 remaining entries.

### Test: capture merges the canonical result into the only authority

From `TestCompactCaptureMergesCanonicalResultIntoTheOnlyAuthority`.

`fixture := newCompactReviewerCaptureFixture(t, "record-only-capture")`; `phase := fixture.state.CapturePhaseRevision`.
1. `first := fixture.store.CaptureAdmittedReviewerResult(t.Context(), fixture.request)`; no error. Load:
   `record.Revision != phase`; `record.State.CapturePhaseRevision == phase`; exactly 1 admitted result; it has role
   `CompactRoleLens`, lens `LensReliability`, `ResultHash == first.ResultHash`, non-empty `ArtifactDigest`, non-empty
   `Value`.
2. Exact replay with `context.Background()` and the same request: no error; `replayed.ResultHash == first.ResultHash`;
   reload: revision unchanged and still 1 admitted result.

### Test: review view derives the lens result from the active authority

From `TestCompactReviewViewDerivesLensResultFromActiveAuthority`.

Fixture lineage `derived-view-active-authority`; capture `fixture.request` (no error); `requireCompactRoleCount(1)`.
Copy the state, set `State = StateValidating`, `Validate()` must pass. `CompactReviewView()`: exactly one lens result
whose `Evidence[0]` equals `fixture.request.Result.Evidence[0]`.

### Test: active authority follows the 5 → 3 → 4 → 5 → 6 sequence

From `TestCompactActiveAuthorityFollowsFiveThreeFourFiveSixSequence`.

1. `repo, store, state := highRiskCaptureAuthority(t, "active-five-three-four-five-six")`; capture orders 0..3;
   `requireCompactRoleCount(4)`. Refuter request: expected revision = capture phase, target = initial identity,
   `RequestHash: hash("a")`, payload `{"results":[]}`; capture; `requireCompactRoleCount(5)`. Keep this record as
   `beforeReopen`.
2. `record = reopenOneCapturedLens(t, repo, store, record, LensRisk)`; `requireCompactRoleCount(3)`; active orders
   `[false, true, true, true]`. For each retained lens entry: `CapturePhaseRevision ==
   beforeReopen.State.CapturePhaseRevision`; `record.State.ActiveAdmittedLensResult(entry.SelectedOrder)` returns no
   error, found, and a value `DeepEqual` to the entry.
3. Finding: `ID R1-001`, lens `LensRisk`, location `tracked.txt:1`, severity `CRITICAL`, claim
   `candidate needs correction`, proof refs `[candidate-only failure]`, `EvidenceDeterministic`, `CausalIntroduced`.
   `captureCompactLens(t, store, record.State, 0, finding)`; `requireCompactRoleCount(4)`; active orders all true.
4. Refuter again with expected revision = the new record's capture phase and `RequestHash: hash("b")`; capture;
   `requireCompactRoleCount(5)`.
5. `view`; `record.State.CompleteReview({LensResults: view.LensResults, Classifications:
   [view.Classifications["R1-001"]]})` (no refuter outcomes passed); active orders all true.
   `revision := store.Replace(record.Revision, "review/complete-review", record.State)`.
6. `record.State.BeginCorrection(1)`; active orders all true. Stale probe: copy the state with a cloned admitted
   slice, set entry 0's `CapturePhaseRevision = hash("unexplained stale active lens phase")`;
   `ActiveAdmittedLensResult(0)` on the copy must error. Then `store.Replace(revision, "review/begin-fix",
   record.State)`.
7. `tracked.txt` = `fixed\n`; `fix := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{Kind: TargetFixDiff,
   BaseRef: CurrentSnapshot.CandidateTree, IntendedUntracked: [], LedgerIDs: FixFindingIDs})`;
   `request := BuildTargetedValidationRequestFromSnapshot(t.Context(), repo, record.State,
   record.State.CapturePhaseRevision, fix)`; `store.CaptureAdmittedTargetedValidatorResult(t.Context(),
   {ExpectedRequest: request, Payload: {"outcome":"passed"}})`; `requireCompactRoleCount(6)`.
8. Role tally: 4 `CompactRoleLens`, 1 `CompactRoleRefuter`, 1 `CompactRoleTargetedValidator`. `CompactReviewView()`:
   no error, 4 lens results, 0 refuter outcomes, `TargetedValidatorOutcome == "passed"`.

### Test: unavailable inspection is rejected; the state stays readable

From `TestCompactReviewRejectsUnavailableInspectionButHistoricalStateRemainsReadable`.

1. `initSnapshotRepo`; `tracked.txt` = `candidate\n`; `newCompactTestState(…, "result-reopen-inspection")`; fail
   unless exactly one selected lens. `startReviewingCompactAuthority`; `before := store.Load()`.
2. `unavailable := compactLensCaptureRequest(t, store, state, 0)`; set `Inspection.Status = "unavailable"`,
   `Inspection.Reason = "access denied; candidate was not inspected"`, `Result.Evidence =
   ["inspection unavailable; see inspection.reason"]`. (The original builds the reason from three concatenated
   literals, `"access " + "denied; candidate was not " + "inspected"`; keep it split the same way as a precaution
   against prose scanners. Completeness is decided by the typed `Inspection.Status`, issue #4256.)
3. `store.CaptureAdmittedReviewerResult`: must error, and the message contains `declared inspection unavailable` and
   `access denied; candidate was not inspected`.
4. Reload: `reflect.DeepEqual(after, before)` and 0 admitted results.
5. `captureCompactLens(t, store, state, 0)`; `requireCompactRoleCount(1)`; view; `CompleteReview({LensResults})`
   succeeds.

### Test: reopen through the public API removes lenses and the refuter atomically

From `TestReopenCompactReviewerResultsRemovesSelectedLensAndDependentRefuterFromRecord`.

1. `highRiskCaptureAuthority(t, "record-reopen-cas")`; capture orders 0..3; `requireCompactRoleCount(4)`; refuter
   (`hash("b")`, `{"results":[]}`); `before := requireCompactRoleCount(5)`; complete the review with the view's lens
   results and refuter outcomes; `store.Replace(before.Revision, "review/complete-review", state)`; reload into
   `before`.
2. Request: lineage, `ExpectedRevision: before.Revision`, target = initial identity, reason
   `reviewer input was wrong`, actor `maintainer`, `QuarantineLenses: [LensReliability, LensRisk]`.
   `PrepareCompactResultReopen(t.Context(), repo, request)`: no error; `plan.QuarantineLenses` equals
   `[LensRisk, LensReliability]` (canonical selected order); `len(plan.Removed) == 3`; `Removed[0].Lens == LensRisk`;
   `Removed[1].Lens == LensReliability`. Set `MaintainerAuthorization = plan.RequiredMaintainerAuthorization`.
3. Refusals (each must error): the request with `TargetIdentity = hash("wrong target")`; the request with
   `QuarantineLenses = [LensRisk, LensResilience]` (authorization for another selection).
4. Apply: `reopened := ReopenCompactReviewerResults(t.Context(), repo, request)`: no error; `reopened.State ==
   StateReviewing`; 3 removed; `Removed[0].Lens == LensRisk`, `Removed[1].Lens == LensReliability`.
5. Reload `after`: revision differs from `before.Revision`; exactly 2 admitted results; capture phase differs from
   before's. No retained entry is a refuter or lens risk/reliability; each retained entry is `DeepEqual` to
   `before.State.AdmittedRoleResults[entry.SelectedOrder]`.
6. Exact replay: no error, `Replayed` true, `Revision == after.Revision`. Stale non-replay (`Reason = "different stale
   request"`): must error.
7. Historical audit: `json.Unmarshal({"selected_lens":"review-risk"})` into `CompactResultReopen` (no error);
   `compactResultReopenAuditQuarantineLenses(after.State, historical)` returns `[LensRisk]` and no error.

---

## File 2: `correction_escalation_accounting_test.go`

Replaces `compact_escalation_accounting`. Theme: `EscalationAccounting()` and `EscalationEvidence()` report the cause
and budget arithmetic of an escalated correction.

### Exported helper (keep exact name and signature; `target_status_test.go` calls it three times)

**`accountingOnlyEscalatedState(t *testing.T, repo, lineage string) CompactState`**: an escalated state whose
correction criteria both passed but whose cumulative lines (2) exceed the frozen budget (1). Steps:
1. `state, fix := pendingCompactCorrection(t, repo, lineage)`; `fixHash := FixDeltaHashForSnapshot(fix)`.
2. `validation := bindTargetedValidationForTest(ScopedValidationResult{LedgerIDs: state.FixFindingIDs,
   FixCausedFindings: [], FollowUps: [], OriginalCriteria: {EvidenceHash: hash("2"), FixDeltaHash: fixHash, Passed:
   true}, CorrectionRegression: {EvidenceHash: hash("3"), FixDeltaHash: fixHash, Passed: true}}, fix)`;
   `state.CompleteCorrection(fix, 2, validation)` (fatal on error).
3. `state.State = StateEscalated`; `view := state.CompactReviewView()` (fatal on error).
4. Build a legacy re-capture copy `legacy` of `state`: `State = StateReviewing`; `CurrentSnapshot = InitialSnapshot`;
   `OriginalChangedLines = 1`, `CorrectionBudget = 1`, `CorrectionBudgetPolicy = ""`; `FixFindingIDs = []`;
   `ProposedCorrectionLines`, `ActualCorrectionLines` = nil; `FixDeltaHash = EmptyFixDeltaHash`;
   `OriginalCriteria`, `CorrectionRegression` = nil; `EvidenceHash = ""`; `CorrectionAttempts = nil`;
   `CumulativeCorrectionLines = 0`; `AdmittedRoleResults = []` (non-nil empty); `CapturePhaseEpoch = 0`; then
   `CapturePhaseRevision = deriveCompactCapturePhaseRevision(legacy)`.
5. `store := CompactAuthoritativeStore(t.Context(), repo, legacy.LineageID)`; `writeCompactFixtureRecord(t, store,
   legacy)`; for every selected order, `captureCompactLens(t, store, legacy, order,
   view.LensResults[order].Findings...)`; `captured := store.Load()`.
6. On `state`: `OriginalChangedLines = 1`, `CorrectionBudget = 1`, `CorrectionBudgetPolicy = ""`;
   `AdmittedRoleResults = captured.State.AdmittedRoleResults`; `CapturePhaseRevision` and `CapturePhaseEpoch` from
   `captured.State`. `state.Validate()` must pass. Return `state` (in memory; the store holds the reviewing legacy
   record).

Observed result: budget 1, cumulative 2, accounting `{budget_exceeded, Spent 2, Remaining 0, Total 1}`.

### Local helper

**`correctionRequiredAuthorityFixture(t, repo, lineage) (CompactState, CompactStore, CompactRecord)`** is defined
today in `compact_scope_recovery` as a one-line wrapper over K0's `correctionRequiredCompactAuthority`. No file
outside K21 calls it. The rewrite may call `correctionRequiredCompactAuthority` directly and drop the wrapper.

### Test: budget exceeded

From `TestCompactEscalationAccountingBudgetExceeded`. `state := accountingOnlyEscalatedState(t, initSnapshotRepo(t),
"escalation-accounting-budget")`; `a := state.EscalationAccounting()`:
- `a.Cause == CompactEscalationCauseBudgetExceeded`; `a.Total == state.CorrectionBudget`; `a.Spent ==
  state.CumulativeCorrectionLines`; `a.Spent > a.Total` (fixture sanity); `a.Remaining == 0` (clamped).
- Then set `CorrectionBudget = CumulativeCorrectionLines`, `ProposedCorrectionLines = &1`, `ActualCorrectionLines =
  nil`; `e := state.EscalationEvidence()` (a pointer; must be non-nil): `e.Cause == "correction_budget_exceeded"`
  and `e.FindingIDs != nil`.

### Test: original criteria failed

From `TestCompactEscalationAccountingOriginalCriteriaFailed`. `pendingCompactCorrection(…,
"escalation-accounting-original-criteria")`; validation as in the helper but `OriginalCriteria.Passed = false`
(regression passed); `CompleteCorrection(fix, 1, validation)`; state must be `StateEscalated`. Accounting: cause
`original_criteria_failed`; `Spent == 1`; `Total == state.CorrectionBudget` (2); `Remaining == Total - Spent`; and
`Remaining > 0`.

### Test: correction regression failed

From `TestCompactEscalationAccountingCorrectionRegressionFailed`. Lineage `escalation-accounting-regression`; original
passed, `CorrectionRegression.Passed = false`; `CompleteCorrection(fix, 1, …)`; state `StateEscalated`; cause
`correction_regression_failed`.

### Test: a forecast beyond the frozen budget is refused without mutation

From `TestBeginCorrectionRefusesForecastBeyondTheFrozenBudget`. `initSnapshotRepo`; `tracked.txt` =
`base\none\ntwo\nthree\nwrong\n`; `state, _, _ := correctionRequiredCompactAuthority(t, repo,
"escalation-accounting-forecast")` (budget 2). `state.BeginCorrection(state.CorrectionBudget + 1)` must return an error
for which `IsCorrectionBudgetExceeded(err)` is true. Afterwards: `State == StateCorrectionRequired`,
`ProposedCorrectionLines == nil`, `ActualCorrectionLines == nil`, `CumulativeCorrectionLines == 0`.

### Test: a non-escalated state has no cause

From `TestCompactEscalationAccountingNotEscalatedHasNoCause`. `state, _ := pendingCompactCorrection(…,
"escalation-accounting-not-escalated")`; accounting: `Cause == ""`; `Spent == CumulativeCorrectionLines` (0);
`Total == CorrectionBudget` (2).

---

## File 3: `correction_targeted_request_test.go`

Replaces `targeted_validation_request`. Theme: the targeted-validator request binds the current authority, the frozen
policy, the causal evidence and the corrected candidate; it fails closed on any drift.

### Exported helper (keep exact name and signature; `compact_store_test.go` and `target_status_test.go` call it)

**`targetedValidationRequestFixture(t *testing.T, lineage string, correct bool) (string, CompactState, string,
CompactStore)`** = the general form below with `freezePolicy = true`.

### Local helpers

1. **General fixture** `(t, lineage, correct, freezePolicy bool) (repo, state, revision, store)` (today
   `targetedValidationRequestFixtureWithFrozenPolicy`; name free):
   1. `initSnapshotRepo`; `tracked.txt` = `base\nwrong\n`; `newCompactTestState(t, repo, lineage)` (medium, lens
      `review-reliability`).
   2. If `freezePolicy`: policy string `targeted validation frozen policy\n`; `PolicyHash =
      compactPolicyContentHash(policy)`; `FrozenPolicyContent = &policy`. Otherwise keep `hash("1")` and no content.
   3. `startReviewingCompactAuthority`; load.
   4. Finding `R3-001`, lens = selected lens 0 with the `review-` prefix trimmed (`reliability`), location
      `tracked.txt:2`, `CRITICAL`, claim `wrong value`, proof refs `[changed hunk causes failure]`, deterministic,
      introduced. `result := captureAdmittedCorrectionFinding(t, store, state, finding)`; reload; `state =
      record.State`.
   5. `CompleteReview({LensResults: [result], Classifications: [{FindingID: R3-001, Class: deterministic, Causality:
      introduced, Proof: "changed hunk causes failure"}], RefuterOutcomes: []})`; `revision := store.Replace(
      record.Revision, "review/complete-review", state)`; `BeginCorrection(1)`; `store.Replace(revision,
      "review/begin-fix", state)`.
   6. If `correct`: `tracked.txt` = `base\nfixed\n`.
   7. Return repo, the in-memory state (equal to the persisted one), **`state.CapturePhaseRevision`** (the stable
      capture phase, not the record revision), and the store. State is `correction_required`, fix ids `[R3-001]`,
      budget 2.
2. **Corrected inspection fixture** `(t, lineage, outcome any) (repo, TargetedValidationRequest, correction Snapshot,
   handle string, binding ReviewRepositoryContextBinding, store)` (today `correctedInspectionFixture`):
   1. `home := t.TempDir()`; `t.Setenv("HOME", home)`; `t.Setenv("USERPROFILE", home)` (so callers cannot run in
      parallel).
   2. `targetedValidationRequestFixture(t, lineage, true)`; `request := BuildTargetedValidationRequest(ctx, repo,
      state, revision)`.
   3. `correction := Build(Target{Kind: TargetFixDiff, Projection: InitialSnapshot.Projection, BaseRef:
      CurrentSnapshot.CandidateTree, IntendedUntracked: InitialSnapshot.IntendedUntracked, LedgerIDs:
      FixFindingIDs})`; fail unless `correction.Identity == request.CorrectionTargetIdentity`.
   4. `binding := {LineageID: state.LineageID, TargetIdentity: request.CorrectionTargetIdentity, Revision: revision}`;
      `handle := DeriveReviewRepositoryContextHandle(ctx, repo, {LineageID: request.LineageID, TargetIdentity:
      request.CorrectionTargetIdentity, Revision: request.ExpectedRevision})`.
   5. `outcome` is ignored (callers pass `nil` or `&struct{}{}`; it may be dropped).
3. **Fix diff builder** (inline in the original): `Target{Kind: TargetFixDiff, Projection:
   InitialSnapshot.Projection, BaseRef: CurrentSnapshot.CandidateTree, IntendedUntracked:
   InitialSnapshot.IntendedUntracked, LedgerIDs: FixFindingIDs}` built with `SnapshotBuilder{Repo: repo}`.

### Test: request binds current authority and the corrected candidate (6 subtests)

From `TestTargetedValidationRequestBindsCurrentAuthorityAndCorrectedCandidate`. Fixture
`targeted-validation-current`, correct. `first` and `second` = `BuildTargetedValidationRequest(ctx, repo, state,
revision)` twice: no error and `DeepEqual`. Then, on `first`: `Schema == TargetedValidationRequestSchema`
(`lsh.review-targeted-validation-request/v1`); `LineageID == state.LineageID`; `ExpectedRevision == revision`;
`TargetIdentity == InitialSnapshot.Identity`; `FixFindingIDs` equals the state's; `CorrectionPaths == [tracked.txt]`;
`CorrectionPathsDigest == digestPaths(CorrectionPaths)`; `CorrectionCandidateTree !=
CurrentSnapshot.CandidateTree`; `ValidateTargetedValidationRequest(first) == nil`.

Subtests: each copies `first` (fresh copies of `FixFindingIDs` and `CorrectionPaths`), mutates, and asserts
`ValidateTargetedValidationRequest` errors. The request hash is **not** recomputed.
- `hash`: `RequestHash = "sha256:" + 64 "a"`.
- `finding IDs`: append a duplicate of the first fix finding id.
- `candidate`: `CorrectionCandidateTree` = 40 `a`.
- `projection`: `Projection = "invented"`.
- `correction paths`: append a duplicate of the first path.
- `correction path digest`: `CorrectionPathsDigest = "sha256:" + 64 "b"`.

### Test: request binds frozen policy and causal evidence

From `TestTargetedValidationRequestBindsFrozenPolicyAndCausalEvidence`. Fixture
`targeted-validation-frozen-semantics`, correct; build the request. `state.FrozenPolicyContent` must be non-nil.
`view := state.CompactReviewView()`. Assert `request.PolicyContent == *FrozenPolicyContent`; `len(FixFindings)` and
`len(FixClassifications)` both equal `len(view.FixFindingIDs)`. For each index `i` and id in `view.FixFindingIDs`:
`FixFindings[i].ID == id`, `FixClassifications[i].FindingID == id`, `FixFindings[i]` `DeepEqual` `view.Findings[i]`,
`FixClassifications[i]` `DeepEqual` `view.Classifications[id]`.
Drift checks: copy with `PolicyContent += "\ndrift"`: `targetedValidationRequestHash(copy) != request.RequestHash`; a
state copy with `FrozenPolicyContent = &copy.PolicyContent`: `FrozenPolicyForTargetedValidation()` errors; copy with a
fresh `FixFindings` slice and `FixFindings[0].Claim += " drift"`: hash differs.

### Test: request uses the admitted capture

From `TestTargetedValidationRequestUsesAdmittedCaptureOverDuplicateLegacyProjections`. Fixture
`targeted-validation-admitted-capture`, correct; build the fix diff; call
`targetedValidationRequestForCorrection(state, revision, fix)` twice (`want`, then `got`), no errors; `DeepEqual` and
equal `RequestHash`. (Retired projections cannot be put back into `CompactState`, so this only pins that the request
comes from the admitted capture deterministically.)

### Test: fails closed when the admitted evidence misses a fix finding

From `TestTargetedValidationRequestFailsClosedWhenAdmittedEvidenceMissesFixFinding`. Fixture
`targeted-validation-missing-admitted-finding`; copy the state with `FixFindingIDs = [R3-999]`; build the fix diff
from the copy (ledger `[R3-999]`); `targetedValidationRequestForCorrection(copy, revision, fix)` must error.

### Test: refuses missing, duplicate or mismatched causal evidence (5 subtests)

From `TestTargetedValidationRequestRefusesMissingDuplicateOrMismatchedCausalEvidence`. Fixture
`targeted-validation-refuse-semantics`; build the request. Each subtest copies it (fresh `FixFindings` and
`FixClassifications` slices), mutates, **recomputes** `RequestHash = targetedValidationRequestHash(copy)`, and asserts
`ValidateTargetedValidationRequest` errors:
- `missing finding`: `FixFindings = nil`.
- `duplicate finding`: append a copy of `FixFindings[0]`.
- `missing classification`: `FixClassifications = nil`.
- `duplicate classification`: append a copy of `FixClassifications[0]`.
- `mismatched classification`: `FixClassifications[0].FindingID = "R3-not-the-requested-finding"`.

### Test: fails closed without frozen policy content

From `TestTargetedValidationRequestFailsClosedWithoutFrozenPolicyContent`. General fixture with
`targeted-validation-legacy-policy`, correct, `freezePolicy = false`; `BuildTargetedValidationRequest` must error.

### Test: rejects unchanged and stale authority

From `TestTargetedValidationRequestRejectsUnchangedAndStaleAuthority`.
1. Fixture `targeted-validation-unchanged` with `correct = false`; build must error (no correction).
2. Fixture `targeted-validation-stale`, correct. `next` = copy of the state; build the fix diff; validation:
   ledger ids, empty fix-caused findings and follow-ups, original and regression passed with evidence `hash("2")` /
   `hash("3")` and the fix-delta hash; `next.CompleteCorrection(fix, 2, bindTargetedValidationForTest(validation,
   fix))`; load current record; `store.Replace(current.Revision, "review/complete-fix", next)`. Then
   `BuildTargetedValidationRequest(ctx, repo, staleState, staleRevision)` must error.

### Test: request from a snapshot ignores later workspace changes

From `TestTargetedValidationRequestFromSnapshotIgnoresLaterWorkspaceChanges`. Fixture
`targeted-validation-coherent-snapshot`, correct. `live := Build(Target{Kind: TargetCurrentChanges, Projection:
InitialSnapshot.Projection, IntendedUntracked: InitialSnapshot.IntendedUntracked})`; then `tracked.txt` =
`base\nlater\n`. `request := BuildTargetedValidationRequestFromSnapshot(ctx, repo, state, revision, live)`:
`CorrectionCandidateTree == live.CandidateTree`, and `gitSnapshot(repo, "show", <tree>+":tracked.txt")` returns
exactly `base\nfixed\n`.

### Test: corrected inspection uses the frozen request after live drift

From `TestResolveCorrectedCandidateInspectionUsesFrozenRequestAfterLiveDrift`. Corrected inspection fixture
`corrected-inspection-immutable`, outcome nil. `before := store.Load()`. `tracked.txt` = `base\ndecoy drift\n`.
1. `ResolveReviewRepositoryContext(ctx, repo, handle, binding)` must error (the live resolver sees the drift).
2. `resolved := ResolveCorrectedCandidateInspection(ctx, repo, handle, request)`: no error; `snapshotsEqual(resolved,
   correction)`; reload equals `before` (`DeepEqual`).
3. `SnapshotBuilder{Repo: repo}.InspectCandidate(ctx, resolved, "object", 0, "candidate")` returns `base\nfixed\n`, no
   error.

### Test: corrected inspection fails closed (8 subtests)

From `TestResolveCorrectedCandidateInspectionFailsClosed`. Each subtest builds its own corrected inspection fixture
(outcome `&struct{}{}` unless noted) and calls `ResolveCorrectedCandidateInspection(ctx, repo, handle, request)`:
- `forged request hash` (`corrected-inspection-forged-hash`): `RequestHash = hash("forged-request")`, not rehashed →
  error.
- `locator target mismatch` (`…-target-mismatch`): `CorrectionTargetIdentity = hash("other-correction")`, rehash →
  error.
- `missing correction tree` (`…-missing-tree`): `CorrectionCandidateTree` = 40 `a`, rehash → error.
- `altered correction evidence tree` (`…-altered-tree`): `CorrectionCandidateTree = correction.BaseTree`, rehash →
  error.
- `altered correction evidence path digest` (`…-altered-paths`): `CorrectionPathsDigest = hash("altered-paths")`,
  rehash → error.
- `propagates authority load error` (`…-load-error`): `os.Remove(store.StatePath())`; then
  `ResolveCorrectedCandidateInspectionBinding(ctx, repo, handle, binding, request.RequestHash)` (3 results) returns an
  error with `errors.Is(err, os.ErrNotExist)`.
- `no verification evidence prerequisite` (`…-no-evidence`, outcome nil): resolves with no error and
  `snapshotsEqual(resolved, correction)`.
- `stale authority` (`…-stale-authority`): load; `next := current.State`; validation with ledger ids, empty slices,
  both passed with evidence `hash("1")` / `hash("2")` and the correction's fix-delta hash, bound with
  `bindTargetedValidationForTest(…, correction)`; `next.CompleteCorrectionVerification(correction, 2, validation)`;
  `writeCompactFixtureRecord(t, store, next)`; resolve → error.

### Test: counts only the partial correction across intended-untracked files

From `TestTargetedValidationRequestCountsOnlyPartialCorrectionAcrossIntendedUntracked`.
1. `initSnapshotRepo`. Build two 120-line texts, for `i` in 0..119: `tracked.txt` lines `candidate tracked line %03d`
   and `intended.go` lines `var CandidateValue%03d = %d` (each line `\n`-terminated). Write both.
2. `newCompactTestStateWithIntended(t, repo, "targeted-validation-partial-intended", [intended.go])`; frozen policy
   `targeted validation frozen policy\n` (hash + content). Assert `OriginalChangedLines > 200`, `RiskLevel ==
   RiskMedium`, exactly one selected lens.
3. Start (`startReviewingCompactAuthority`); load. Finding `R3-001`, lens = selected lens 0 without `review-`,
   location `tracked.txt:61`, `CRITICAL`, claim `candidate values require a paired correction`, proof refs
   `[changed hunk]`, deterministic, introduced; `captureAdmittedCorrectionFinding`; reload; `CompleteReview({[result],
   [{R3-001, deterministic, introduced, "changed hunk"}], []})`; Replace `review/complete-review`;
   `BeginCorrection(4)`; Replace `review/begin-fix`.
4. Replace the first `candidate tracked line 060` with `corrected tracked line 060` in tracked, and
   `var CandidateValue060 = 60` with `var CorrectedValue060 = 60` in intended; write both.
5. `live` = current-changes snapshot (initial projection and intended list); `request :=
   BuildTargetedValidationRequestFromSnapshot(ctx, repo, state, state.CapturePhaseRevision, live)`; `nativeFix` = fix
   diff (builder above); `nativeLines := SnapshotBuilder.ChangedLines(ctx, nativeFix)`.
6. Assert: `nativeLines == 4`; `nativeFix.Paths == [intended.go, tracked.txt]`; `request.CorrectionCandidateTree ==
   nativeFix.CandidateTree`; `request.CorrectionTargetIdentity == nativeFix.Identity`; `request.CorrectionPaths ==
   [intended.go, tracked.txt]`; `request.CorrectionPathsDigest == nativeFix.PathsDigest`.

---

## File 4: `correction_plan_authority_test.go`

Replaces `correction_plan_request`. Theme (issues #5888, #6086): `BuildCorrectionPlanRequest` projects exactly the fix
set that admitted compact authority produced, never rewrites outcomes, and classifies a request-contract refusal apart
from an authority refusal.

### Local helpers

1. **Mixed-outcome authority from a prepared start** `(t, repo, lineage, prepare func(CompactState) CompactState)
   (CompactState, CompactStore)`:
   1. `tracked.txt` = `base\none\ntwo\nthree\nwrong\n`; `state := prepare(newCompactTestState(t, repo, lineage))`;
      fatal when no lens is selected (medium: one lens, `review-reliability`).
   2. `startReviewingCompactAuthority`.
   3. Three findings, all lens = selected lens 0 (full `review-reliability`), severity `CRITICAL`, causal
      `CausalIntroduced`:
      | id | location | claim | proof refs | class |
      |---|---|---|---|---|
      | `R3-001` | `tracked.txt:2` | `candidate exposes the wrong behavior` | `[reproduced candidate failure]` | deterministic |
      | `R3-002` | `tracked.txt:3` | `candidate worsens the behavior` | `[candidate-specific interpretation]` | inferential |
      | `R3-003` | `tracked.txt:4` | `candidate breaks the behavior` | `[candidate-specific interpretation]` | inferential |
   4. `captureAndCompleteCompactReview` with one lens result (all three findings, evidence `[inspected the complete
      frozen candidate scope]`), classifications (R3-001 deterministic proof `reproduced candidate failure`; R3-002
      and R3-003 inferential proof `candidate-specific interpretation`; all introduced), refuter outcomes R3-002
      `OutcomeInconclusive` proof `could not disprove`, R3-003 `OutcomeRefuted` proof `disproved on the base tree`.
   5. Require `StateCorrectionRequired` and `FixFindingIDs == [R3-001, R3-002]`. `store.Replace(record.Revision,
      "review/complete-review", next)`. Return `next` and the store.
2. **Mixed-outcome authority** `(t, repo, lineage)`: the above with the identity `prepare`.

### Test: accepts compact-authorized inconclusive fix findings (4 subtests)

From `TestCorrectionPlanRequestAcceptsCompactAuthorizedInconclusiveFixFindings`.
- **`mixed corroborated and inconclusive findings`**: mixed authority on a fresh repo, lineage `correction-plan-mixed`.
  `request := BuildCorrectionPlanRequest(state, state.CapturePhaseRevision)`: no error; `FixFindingIDs == [R3-001,
  R3-002]`; 2 findings, ids `R3-001` then `R3-002`; `Findings[1].EvidenceClass == EvidenceInferential` and
  `Findings[1].CausalDisposition == CausalIntroduced`. `ValidateCorrectionPlanRequest(request) == nil`. View outcomes:
  `R3-002` is `OutcomeInconclusive`, `R3-001` is `OutcomeCorroborated`. Reload the store; building from
  `reloaded.State` with its capture phase gives a request `DeepEqual` to the first; `reloaded.State` has 0 correction
  attempts and 0 cumulative lines.
- **`inconclusive-only findings keep bounded correction available`**: fresh repo, same `tracked.txt`, lineage
  `correction-plan-inconclusive-only`, start; one finding `R3-002` (as in the table); complete with one
  classification (inferential, introduced, `candidate-specific interpretation`) and one inconclusive refuter outcome
  (`could not disprove`). Require `StateCorrectionRequired`; build from the in-memory state and its phase:
  `FixFindingIDs == [R3-002]`, 1 finding; view outcome for `R3-002` is still inconclusive.
- **`corroborated-only findings keep existing behavior`**: lineage `correction-plan-corroborated-only`; one finding
  `R3-001` (as in the table), deterministic classification, no refuter outcomes; require correction required; build:
  `FixFindingIDs == [R3-001]`, 1 finding.
- **`refuted findings stay excluded and injected IDs are rejected`**: mixed authority, lineage
  `correction-plan-refuted-excluded`. For each injected id `R3-003` (refuted) and `R3-999` (unknown): a copy with the
  id appended to a fresh copy of `FixFindingIDs`; building must error and the message contains
  `not satisfied by admitted compact authority`. (A loop, not subtests.)

### Test: an unbuildable request is classified apart from an authority refusal (4 subtests)

From `TestCorrectionPlanRequestClassifiesUnbuildableRequestApartFromAuthority`. `state` = mixed authority, lineage
`correction-plan-unbuildable`.
- **`request contract refusal: zero frozen budget`**: mixed authority on another fresh repo, lineage
  `correction-plan-zero-budget`, with `prepare` setting `OriginalChangedLines = 0` and `CorrectionBudget = 0`.
  `zero.Validate()` must pass. Build: the error message is exactly `correction plan request budget is invalid` and
  `errors.Is(err, ErrCorrectionPlanRequestUnbuildable)`.
- Three `authority refusal: <name>` subtests. Each builds and requires the exact message, and requires `errors.Is(err,
  ErrCorrectionPlanRequestUnbuildable)` to be **false**:
  | name | state | revision | exact message |
  |---|---|---|---|
  | `stale capture phase` | `state` | `"sha256:" + 64 "0"` | `correction plan request requires the exact compact capture phase` |
  | `empty fix set` | copy with `FixFindingIDs = []` | its capture phase | `correction plan request requires an available compact correction` |
  | `fix set outside admitted authority` | copy with `R3-003` appended | its capture phase | `correction plan request findings are not satisfied by admitted compact authority` |
- Finally, building from `state` with its capture phase must succeed.

---

## File 5: `recovery_edge_inspection_test.go`

Replaces `compact_inspect`. Theme: `InspectCompactRecoveryEdges` is a deterministic, read-only, cancellable report of
every recovery edge and every unloadable entry, and it reads records through one seam.

### Local helpers (names free)

1. **Recovery pair** `(t, repo, prefix string, unchanged bool, authorization string) (predecessor CompactRecord,
   predecessorStore CompactStore, successor CompactRecord, successorStore CompactStore)`:
   `state := correctedCompactTestState(t, repo, prefix+"-predecessor")`; `State = StateEscalated`; open
   `CompactAuthoritativeStore(ctx, repo, lineage)`; `predecessor := writeCompactFixtureRecord`. Unless `unchanged`,
   write `tracked.txt` = `<prefix> successor\n`. Then the successor helper with lineage `<prefix>-successor`.
2. **Recovery successor** `(t, repo, predecessor CompactRecord, lineage, authorization string) (CompactRecord,
   CompactStore)`: `newCompactTestState(t, repo, lineage)`; `Generation = predecessor generation + 1`; `Recovery =
   {PredecessorLineageID, PredecessorRevision: predecessor.Revision, Disposition: RecoveryEscalated, Reason: "retry",
   Actor: "maintainer@example.com", RecoveredAt: 2026-07-21T12:00:00Z (UTC), MaintainerAuthorization:
   authorization}`; when `authorization == ""` use `compactRecoveryAuthorizationBinding(predecessor lineage,
   predecessor revision, state.InitialSnapshot.Identity, actor, reason)`. Write with `writeCompactFixtureRecord` to
   the lineage's authoritative store; return record and store.
3. **Recovery cycle** `(t, repo)`: two lineages written with `writeCompactFixtureRecord` from `newCompactTestState`:
   `cycle-a` with predecessor `cycle-b` and revision `hash("a")`; `cycle-b` with predecessor `cycle-a` and revision
   `hash("b")`. Both: disposition `RecoveryInvalidated`, reason `cycle fixture`, actor `maintainer@example.com`, same
   time, no authorization, generation 1.
4. **Read state** `(t, path) string`: file bytes as a string, fatal on error.
5. **Find edge** `(t, report, successor) CompactRecoveryEdgeInspection`: the edge with that `SuccessorLineageID`;
   fatal `edge %q was omitted` otherwise.
6. **No error** `(t, err)`: fatal when non-nil.
7. **Cancel-after-N context**: a type embedding `context.Context` with a counter `remaining`; `Err()` returns
   `context.Canceled` when `remaining == 0`, else decrements and returns nil. Pointer receiver.

### Test: inspection of recovery edges (2 subtests)

From `TestInspectCompactRecoveryEdges`.
- **`empty authority`**: `InspectCompactRecoveryEdges(ctx, initSnapshotRepo(t))`: no error; `Complete` and `Valid`
  true; `Edges` and `EntryDiagnostics` non-nil; `Totals` is the zero value.
- **`all decodable edges and entry failures`**: one repo, built in this order:
  1. Pair `a-valid` (changed, auto binding); keep its **successor** store as `validStore`.
  2. Pair `b-unchanged` (unchanged, auto binding).
  3. Pair `c-malformed` (changed, authorization `legacy approval`).
  4. Pair `d-dangling` (changed); `os.RemoveAll(predecessorStore.Dir)`.
  5. Pair `e-fork` (changed); keep the predecessor record as `forkRoot`; `tracked.txt` = `fork sibling\n`; successor
     `e-fork-sibling` of `forkRoot` with auto binding.
  6. The recovery cycle.
  7. Broken entry: `base, _ := reviewAuthorityRoot(ctx, repo)`; directory `base/v2/broken-entry` (0755); state
     `newCompactTestState(t, repo, "broken-entry")` with `GenesisPaths = ["/private/secret/logical/path"]`;
     `makeCompactRecord`; write to `<dir>/review-state.json` (0644).
  8. `before` = bytes of `validStore.StatePath()` + bytes of the broken file.

  Run the inspection twice: no errors; `DeepEqual` and identical `json.Marshal` output; bytes unchanged.
  Assertions on the first report: `Totals == {CompactEntries: 13, LoadedEntries: 12, Edges: 8, ValidEdges: 1,
  InvalidEdges: 7, EntryDiagnostics: 1}`; `Complete` false; `Valid` false; exactly one diagnostic, lineage
  `broken-entry`, `Problem == malformed_compact_state`; the JSON contains neither `legacy approval` nor the secret
  path. Edge table (lookup by successor; `valid` must match exactly; when an anomaly is given it must be in
  `AnomalyClasses`; every listed problem must be in `Problems`):
  | successor | valid | anomaly | problems |
  |---|---|---|---|
  | `a-valid-successor` | true | | |
  | `b-unchanged-successor` | false | `unchanged_target` | |
  | `c-malformed-successor` | false | `malformed_recovery_authorization` | |
  | `d-dangling-successor` | false | | `missing predecessor` |
  | `e-fork-successor` | false | | `recovery fork` |
  | `e-fork-sibling` | false | | `recovery fork` |
  | `cycle-a` | false | | `recovery cycle`, `recovery predecessor revision mismatch` |
  | `cycle-b` | false | | `recovery cycle`, `recovery predecessor revision mismatch` |

### Test: `loadCompactRecoveryRecords` is the single seam

From `TestLoadCompactRecoveryRecordsIsTheSingleSeam`. `initSnapshotRepo`; `forgedRecoveryPair(t, repo, "seam",
"seam target\n")`. Save the variable, restore it in `t.Cleanup`, and replace it with a wrapper that counts calls,
delegates to the original, and records each returned report and record-map length. Call
`InspectCompactRecoveryEdges(ctx, repo)` then `deriveAuthorityDispositionPlanAtRepo(ctx, repo,
"maintainer@example.com", "quarantine forged recovery authorization")`, both without error. Assert exactly 2 calls,
identical JSON of the two reports, and equal record counts.

### Test: the maintenance-hold loader agrees with the ordinary seam

From `TestLoadCompactRecoveryRecordsUnderMaintenanceHoldAgreesWithOrdinarySeam`. `forgedRecoveryPair(t, repo,
"agreement", "agreement target\n")`; recovery pair `agreement-pristine` (changed, auto binding). `root :=
SnapshotBuilder{Repo: repo}.ResolveRepositoryRoot(ctx)`. Call `loadCompactRecoveryRecords(ctx, root)` and
`loadCompactRecoveryRecordsUnderMaintenanceHold(ctx, root)` (no errors; the test does not take the lock). Reports have
identical JSON; the ordinary report has at least one edge (else the proof is vacuous); the maps have the same size,
and every ordinary lineage exists in the locked map with identical record JSON.

### Test: inspection honors cancellation (2 subtests)

From `TestCompactRecoveryInspectionCancellation`.
1. An already-cancelled context: `InspectCompactRecoveryEdges(ctx, initSnapshotRepo(t))` returns an error with
   `errors.Is(err, context.Canceled)`.
2. Subtests, each running the function with a cancel-after-N context on a fresh slice of edges, requiring
   `errors.Is(err, context.Canceled)` and that no edge was changed (all still `Valid` with no `Problems`):
   - `fork sibling marking`: N = 3; edges `root→a` and `root→b`, both valid; `markCompactRecoveryForks`.
   - `cycle participant marking`: N = 6; edges `b→a` (predecessor `b`, successor `a`) and `a→b`, both valid;
     `markCompactRecoveryCycles`.
3. `sortCompactInspection(cancel-after-1, []string{"c", "b", "a"}, cmp.Compare[string])` returns
   `context.Canceled` (`errors.Is`).

---

## File 6: `recovery_forged_authorization_test.go`

Replaces `compact_forged_authorization`. Theme (#2014): a recovery successor whose recorded authorization carries the
schema prefix but binds different content is corruption; the product names a runnable abandon exit for it.

### Exported helper (keep exact name and signature; the three `authority_disposition_*` test files and this unit's file 5 call it)

**`forgedRecoveryPair(t *testing.T, repo, suffix, target string, mutate ...func(*CompactState)) (CompactRecord,
CompactRecord, CompactStore)`** returns predecessor record, successor record, successor store:
1. `state := correctedCompactTestState(t, repo, "forged-predecessor-"+suffix)`; `State = StateEscalated`; write it
   with `writeCompactFixtureRecord` to its authoritative store → `predecessor`.
2. `tracked.txt` = `target`.
3. `successorState := newCompactTestState(t, repo, "forged-successor-"+suffix)`; `Generation = state.Generation + 1`;
   open its authoritative store (`successorStore`); `successorState, _ = startReviewingCompactFixture(t, repo,
   successorState)` (persists a start record and sets the capture phase).
4. `Recovery = {PredecessorLineageID: state.LineageID, PredecessorRevision: predecessor.Revision, Disposition:
   RecoveryEscalated, Reason: "retry terminal validator", Actor: "maintainer@example.com", RecoveredAt:
   2026-07-24T12:00:00Z (UTC), MaintainerAuthorization: compactRecoveryAuthorizationBinding(state.LineageID,
   predecessor.Revision, successorState.InitialSnapshot.Identity, "maintainer@example.com", "retry terminal validator
   after the incident review")}`. The bound reason differs from the recorded reason: that is the forgery.
5. Apply each `mutate` to `&successorState` in order; then `successor := writeCompactFixtureRecord(t, successorStore,
   successorState)`.

The shape is written to bytes directly because `review recover` and transport import both refuse it at write time.

### Test: a forged authorization on a non-terminal successor has a sanctioned abandon exit

From `TestForgedRecoveryAuthorizationOnNonTerminalSuccessorHasSanctionedAbandonExit`. `forgedRecoveryPair(t, repo,
"captured", "forged captured target\n", mutate)` where `mutate`: opens the lineage's authoritative store; captures
every selected order with `captureCompactLens(t, store, *state, order)`; loads; keeps `state.Recovery`, replaces
`*state` with the loaded state and restores `Recovery`; derives the view and calls `CompleteReview({LensResults,
RefuterOutcomes})` (fatal on errors). Read `persisted` = successor bytes.
- `InspectCompactRecoveryEdges`: exactly one edge, whose `NonReconcilableReason` contains `corruption`.
- `SanctionedCompactRecoveryExits(ctx, repo, report)`: exactly one exit, `Operation == CompactRecoveryEdgeExitAbandon`,
  `Blocked == ""`.
- `InspectCompactPristineAbandonment(ctx, repo, successor lineage)`: no error, `Eligible`.
- Successor bytes are still identical to `persisted`.

### Test: removal regression still refuses

From `TestCompactAuthorityRemovalRegressionStillRefuses`. `predecessor, successor, _ := forgedRecoveryPair(t, repo,
"regression", "forged regression target\n")`; `records` = map of the two by lineage.
`compactAuthorityGraphViolations(records)` returns a non-empty first result (graph already invalid).
`compactAuthorityRemovalRegression(records, compactRecordsWithout(records, successor lineage))` returns nil (dropping
the defective successor is allowed). The same with the predecessor removed returns an error containing
`would introduce a new authority graph defect` and `dangling predecessor`.

### Test: the forged dead end has a runnable exit

From `TestForgedRecoveryAuthorizationDeadEndHasRunnableExit`. Pairs `alpha` (`forged alpha target\n`) and `bravo`
(`forged bravo target\n`) in one repo; read both successors' bytes.
1. `InventoryAuthority(ctx, repo)`: both successor lineages have an entry with `AuthorityStatusInvalid`
   (`hasAuthorityInventoryStatus`).
2. `InspectCompactRecoveryEdges`: `Valid` false and `Totals.InvalidEdges == 2`; every edge's `NonReconcilableReason`
   contains `corruption`. `SanctionedCompactRecoveryExits`: exactly 2, each with operation `review abandon` and empty
   `Blocked`.
3. For alpha then bravo: `InspectCompactPristineAbandonment` → no error and `Eligible`; `abandonAuthorized(t, ctx, repo,
   CompactAbandonRequest{LineageID, Reason: CompactAbandonReasonOperatorDisposition, Actor:
   "maintainer@example.com"})` → no error and `Status == CompactReclaimCommitted`; the file
   `<record.QuarantinePath>/residue/review-state.json` exists and is byte-equal to that successor's original bytes.
4. `InventoryAuthority` again: `Complete` and `Authoritative` both true. `CompactAuthorityLeaves(ctx, repo)`: no error
   and exactly 2 leaves. Both predecessor directories `filepath.Join(filepath.Dir(alphaSuccessorStore.Dir),
   <predecessor lineage>)` still exist.

---

## File 7: `recovery_scope_test.go`

Replaces `compact_scope_recovery`. Theme: `RecoverCompactAuthority` with the scope-changed disposition creates a fresh,
auditable successor only for a real path expansion or a pure genesis contraction, bound by an exact maintainer
authorization.

### Exported helpers (keep exact names and signatures)

1. **`recoveryAuthorizationFixture(request CompactRecoveryRequest) string`** (used by `status_test.go` and file 8): a
   hand-written oracle, deliberately not calling production. Lines joined by `\n`, no trailing newline:
   `lsh.review-recovery-authorization/v1`, `predecessor_lineage=<PredecessorLineageID>`,
   `predecessor_revision=<ExpectedPredecessorRevision>`, `target_identity=<Successor.InitialSnapshot.Identity>`,
   `actor=<TrimSpace(Actor)>`, `reason=<TrimSpace(Reason)>`.
2. **`correctionScopeRecoveryFixture(t *testing.T, lineage string) (string, CompactState, CompactStore,
   CompactRecord)`** (used by `status_test.go`, `target_status_test.go`): `initSnapshotRepo`; `tracked.txt` =
   `base\none\ntwo\nthree\nwrong\n`; `correctionRequiredCompactAuthority(t, repo, lineage)`; returns repo, state,
   store, record. The predecessor is `correction_required`, generation 1, genesis `[tracked.txt]`, one lens.
3. **`correctionContractionRecoveryFixture(t *testing.T, lineage string) (string, CompactState, CompactStore,
   CompactRecord)`** (used by `target_status_test.go`): the same, but also writes `deleted.txt` = `accidentally frozen
   generated noise\n` before the authority, so genesis is `[deleted.txt, tracked.txt]`.

### Test: scope recovery creates a fresh auditable successor

From `TestCorrectionRequiredScopeRecoveryCreatesFreshAuditableSuccessor`.
1. `repo, predecessor, store, predecessorRecord := correctionScopeRecoveryFixture(t, "correction-scope-predecessor")`;
   `stateBefore` = predecessor bytes.
2. `process_helper.go` = `package processhelper\n`; `successor := newCompactTestStateWithIntended(t, repo,
   "correction-scope-successor", [process_helper.go])`; `Generation = predecessor.Generation + 1`.
3. Request: predecessor lineage, `ExpectedPredecessorRevision: predecessorRecord.Revision`, the successor,
   `RecoveryScopeChanged`, reason `correction requires a process helper`, actor `maintainer`, `RecoveredAt`
   2026-07-16T15:00:00Z (UTC); authorization = `recoveryAuthorizationFixture(request)`.
4. `recovered := RecoverCompactAuthority(ctx, repo, request)`: no error; `Recovery` non-nil with the same
   authorization; generation = predecessor + 1; `compactPristineReviewing(recovered.State)`. Same `RiskLevel`,
   `OriginalChangedLines`, `CorrectionBudget` as the requested successor; `equalStrings(GenesisPaths,
   successor.GenesisPaths)`; 0 correction attempts; 0 cumulative lines.
5. Replay the same request: no error, same revision, `compactStateEqual` states.
6. Fork: `newCompactTestStateWithIntended(…, "correction-scope-fork", [process_helper.go])`, generation + 1, put in the
   request (authorization unchanged): error containing `already has successor`.
7. Predecessor bytes equal `stateBefore`.

### Test: scope recovery rejects invalid requests (5 rows + 1 subtest)

From `TestCorrectionRequiredScopeRecoveryRejectsInvalidRequests`. Each row: fresh
`correctionScopeRecoveryFixture(t, "correction-invalid-predecessor")`; `new_helper.go` = `package newhelper\n`;
successor `correction-invalid-successor` with intended `[new_helper.go]`, generation + 1; request with
`RecoveryScopeChanged`, reason `scope expanded`, actor `maintainer`, no `RecoveredAt`; authorization from the fixture;
mutate; `RecoverCompactAuthority` must error with a message containing `want`:
| row | mutation | want |
|---|---|---|
| `missing authorization` | authorization `""` | `maintainer authorization` |
| `free-form authorization` | authorization `authorized` | `authorization binding` |
| `wrong target authorization` | replace the first occurrence of the successor's initial identity in the authorization with `hash("wrong")` | `authorization binding` |
| `wrong revision` | `ExpectedPredecessorRevision = hash("wrong")` | `expected predecessor revision` |
| `same lineage` | `Successor.LineageID = predecessor.LineageID` | `distinct successor` |

Extra subtest **`no outside-genesis path`**: fixture `correction-byte-predecessor`; `tracked.txt` =
`byte-only correction\n`; successor `newCompactTestState(…, "correction-byte-successor")`, generation + 1; reason
`only bytes changed`; fixture authorization; error containing `path expansion`.

### Test: the authority graph loads a historical free-form authorization without rewrite

From `TestCompactAuthorityGraphLoadsHistoricalFreeFormAuthorizationWithoutRewrite`. Fixture
`correction-graph-predecessor`; `historical-helper.go` = `package helper\n`; successor
`correction-graph-successor` with intended `[historical-helper.go]`, generation + 1, `Recovery = {predecessor
lineage, record.Revision, RecoveryScopeChanged, reason "historical reset", actor "maintainer", authorization
"approved issue #1257", RecoveredAt: time.Now().UTC()}`. `makeCompactRecord`; `MkdirAll(successorStore.Dir)`; write
the payload to its state path. `CompactAuthorityLeaves(ctx, repo)`: no error, exactly 1 leaf, and the successor file
is byte-equal to the payload.

### Test: scope recovery accepts a pure genesis contraction

From `TestCorrectionRequiredScopeRecoveryAcceptsPureGenesisContraction`. `correctionContractionRecoveryFixture(t,
"contraction-predecessor")`; `stateBefore`. Restore `deleted.txt` = `delete me\n` (back to the committed content).
`successor := newCompactTestState(…, "contraction-successor")`; precondition: successor paths `== [tracked.txt]` and
predecessor genesis has 2 paths. Generation + 1; reason `remove accidentally frozen generated paths`, actor
`maintainer`, `RecoveredAt` 2026-07-18T12:00:00Z; fixture authorization. Recover: no error; recovery non-nil with
that authorization; generation + 1; pristine reviewing; genesis `== [tracked.txt]`. Exact replay as before.
Predecessor bytes unchanged.

### Test: status advertises recover for a pure contraction

From `TestCompactStartAndStatusAdvertiseRecoverForPureGenesisContraction`. Fixture `contraction-start-predecessor`;
`deleted.txt` = `delete me\n`. `AssessTargetStatus(ctx, repo, TargetStatusRequest{Target: {Kind:
TargetCurrentChanges, IntendedUntracked: []}, LineageID: predecessor lineage})`: no error, `Action ==
TargetStatusActionRecover` (`recover`), `Replayability == ReplayabilityManualActionRequired`
(`manual_action_required`).

### Test: contraction guards (3 subtests)

From `TestCorrectionRequiredScopeRecoveryContractionGuards`. Each uses its own contraction fixture, restores
`deleted.txt` = `delete me\n`, reason `contract scope` (except the last), actor `maintainer`:
- **`missing authorization`** (`contraction-noauth-predecessor`, successor `contraction-noauth-successor`, gen + 1,
  no authorization): error containing `maintainer authorization`.
- **`mismatched authorization`** (`contraction-badauth-…`): the fixture authorization with the successor identity
  replaced (first occurrence) by `hash("wrong")`: error containing `authorization binding`.
- **`empty live diff`** (`contraction-empty-predecessor`): also `tracked.txt` = `base\n`; current-changes snapshot
  with `IntendedUntracked: []` must have 0 paths (fatal otherwise). `NewCompactState(Start{LineageID:
  "contraction-empty-successor", ModeOrdinaryBounded, Generation: predecessor + 1, Snapshot, PolicyHash: hash("1"),
  RiskLevel: RiskLow, SelectedLenses: [], OriginalChangedLines: &0})`. If it errors, the subtest passes (fail closed).
  Today it succeeds, so: request with reason `empty diff`, fixture authorization; `RecoverCompactAuthority` must error
  with `path expansion`.

### Test: `compactRecoveryContractsGenesisPaths` (8 rows + 1 check)

From `TestCompactRecoveryContractsGenesisPaths`. Predecessor `CompactState{GenesisPaths: [a.go, b.go, c.go]}`; call
with `Snapshot{Paths: live}`:
| row | live | want |
|---|---|---|
| `strict subset` | `a.go, c.go` | true |
| `single retained path` | `b.go` | true |
| `equal set` | `a.go, b.go, c.go` | false |
| `empty live diff` | (empty) | false |
| `disjoint paths` | `x.go, y.go` | false |
| `superset` | `a.go, b.go, c.go, d.go` | false |
| `overlap with outside path` | `a.go, x.go` | false |
| `non-canonical live paths` | `c.go, a.go` | false |

Plus: genesis `[b.go, a.go]` (non-canonical) with live `[a.go]` → false.

### Test: `compactRecoveryAddsGenesisPath` (7 rows + 2 checks)

From `TestCompactRecoveryAddsGenesisPath`. Rule: expansion means the live scope overlaps genesis **and** reaches past
it; a live scope disjoint from genesis is unrelated work (e.g. another worktree of the same repository), not an
expansion. Same predecessor:
| row | live | want |
|---|---|---|
| `superset` | `a.go, b.go, c.go, d.go` | true |
| `overlap reaching outside genesis` | `a.go, x.go` | true |
| `disjoint paths` | `x.go, y.go` | false |
| `equal set` | `a.go, b.go, c.go` | false |
| `strict subset` | `a.go, c.go` | false |
| `empty live diff` | (empty) | false |
| `non-canonical live paths` | `x.go, a.go` | false |

Plus: genesis `[b.go, a.go]` with live `[a.go, x.go]` → false; empty `CompactState{}` with live `[x.go]` → false.

### Test: a correction-required lineage does not capture a disjoint candidate

From `TestCorrectionRequiredLineageDoesNotCaptureDisjointCandidate`. `correctionScopeRecoveryFixture(t,
"review-correction-disjoint")`; `tracked.txt` = `base\n`; `unrelated.go` = `package unrelated\n`; target
`{TargetCurrentChanges, IntendedUntracked: [unrelated.go]}`. `requested := newCompactFixtureStateForTarget(t, repo,
"review-correction-disjoint-new", target)`: paths exactly `[unrelated.go]`; same `InitialSnapshot.BaseTree` as the
predecessor (fixture sanity). `started := createAtomicCompactAuthority(t, ctx, repo, requested)`: no error; not
`Replayed`; `Record.State.LineageID == requested.LineageID`; initial identity equals the requested one. Reload the
predecessor through its authoritative store: still `StateCorrectionRequired` with the same generation.

### Test: `compactRecoverySuppliedAuthorizationBinds` (7 rows)

From `TestCompactRecoverySuppliedAuthorizationBinds`. Constants: lineage `pred`, revision `sha256:rev`, identity
`sha256:target`, successor `succ`, actor `maintainer`, reason `scope expanded`. Call
`compactRecoverySuppliedAuthorizationBinds(auth, lineage, revision, identity, successor, actor, reason)`:
| row | authorization | want |
|---|---|---|
| `exact plain binding` | `compactRecoveryAuthorizationBinding(lineage, revision, identity, actor, reason)` | true |
| `exact successor-bound binding` | `compactApprovedStagedScopeRecoveryAuthorizationBinding(lineage, revision, identity, successor, actor, reason)` | true |
| `release scope sentinel` | `ReleaseScopeRecoveryAuthorization` | true |
| `wrong target identity` | plain binding with identity `sha256:other` | false |
| `wrong actor` | plain binding with actor `someone else` | false |
| `free-form prose` | `approved out of band` | false |
| `empty` | `""` | false |

### Test: edge validation refuses a forged schema authorization but tolerates free-form text

From `TestValidateCompactRecoveryEdgeRefusesForgedSchemaAuthorization`. Fixture `correction-replay`; `expanded.txt` =
`a newly scoped path\n`; successor `correction-replay-successor` with intended `[expanded.txt]`, gen + 1, `Recovery =
{predecessor lineage, record.Revision, RecoveryScopeChanged, reason "scope expanded", actor "maintainer",
RecoveredAt 2026-07-24T09:00:00Z, authorization compactRecoveryAuthorizationBinding(predecessor lineage,
record.Revision, "sha256:" + 64 "0", actor, reason)}`. `validateCompactRecoveryEdge(record, successor)` errors with
`authorization binding`. Set the authorization to `approved issue #1257`: now it returns nil.

---

## File 8: `recovery_unreadable_lineage_test.go`

Replaces `compact_scoped_walks`. Theme (#2743, #2741, #2495): a record written under the retired snapshot-identity
formula is unreadable; it must be absent from the graph for **other** lineages (recovery, status, abandonment) but
still refuse recovery of itself; any other semantic damage stays `malformed`.

### Local helpers (names free)

1. **Retired identity oracle** `(snapshot Snapshot) string`, written independently (do not call production
   `retiredCompactSnapshotIdentity`): SHA-256 over
   - a domain tag: `lsh.review-snapshot/base-workspace-overlay/v1\x00` when `Kind == TargetBaseWorkspaceOverlay`; else
     `lsh.review-snapshot/v2\x00` when `Projection == ProjectionStaged`; else `lsh.review-snapshot/v1\x00`;
   - then length-prefixed values (`writeLengthPrefixed` from production `snapshot.go` may be used: decimal byte length,
     `\x00`, the bytes, `\x00`): `Kind`, `BaseTree`, `CandidateTree`, `PathsDigest`, `IntendedUntrackedProof`; for a
     staged projection the list is `Kind`, `Projection`, `BaseTree`, `CandidateTree`, `PathsDigest`,
     `IntendedUntrackedProof`;
   - then each `IntendedUntracked` path, then each `LedgerIDs` entry, length-prefixed.

   Result `"sha256:" + lowercase hex`.
2. **Must load** `(t, store) CompactRecord`: `store.Load()`, fatal on error.
3. **Outdate stored identities** `(t, store CompactStore)`: load the record; read the file bytes. For
   `InitialSnapshot` then `CurrentSnapshot`: compute the retired identity; fail if equal to the current one (the
   fixture would prove nothing); in a working copy of the bytes replace every `"identity": "<current>"` with
   `"identity": "<retired>"`; set the snapshot's `Identity` to the retired value. Fail with `fixture did not contain
   the expected snapshot identity markers` when the working copy equals the original. Write
   `makeCompactRecord(record.State)`'s payload to the state path (0644), so the checksum is valid under the current
   formula. Then `store.Load()` must fail with an error that `errors.As` a `*CompactSemanticStateError` whose
   `OutdatedIdentity` is true and whose `Problem` contains `identity does not match its metadata`.
4. **Outdated foreign lineage** `(t, repo, lineage)`: `startReviewingFixtureLineage(t, repo, lineage, "foreign
   historical candidate\n")` (writes `<lineage>.txt`); remove `<repo>/<lineage>.txt` so other snapshots do not see
   it; open the lineage's authoritative store and outdate it.

### Test: recovery ignores an unreadable foreign lineage

From `TestRecoverCompactAuthorityIgnoresUnreadableForeignLineage`. `initSnapshotRepo`; `predecessor :=
newCompactTestState(…, "recover-scoped-predecessor")` (clean repo: low risk, no lenses); `State = StateEscalated`;
`Validate()` must pass; `writeCompactFixtureRecord` to its store. Outdated foreign `recover-scoped-foreign`.
`process_helper.go` = `package processhelper\n`; successor `recover-scoped-successor` with intended
`[process_helper.go]`, gen + 1. Request: `RecoveryEscalated`, reason `recover the escalated candidate with a process
helper`, actor `maintainer`, `RecoveredAt` 2026-08-08T12:00:00Z; authorization `recoveryAuthorizationFixture`.
`RecoverCompactAuthority`: no error; `Recovery` non-nil with `PredecessorLineageID` = the predecessor.

### Test: recovery still refuses the outdated lineage itself

From `TestRecoverCompactAuthorityStillRefusesTheOutdatedLineageItself`. Same, with lineages
`recover-outdated-predecessor` / `recover-outdated-successor`, but the **predecessor** store is outdated (no foreign
lineage). Read the predecessor bytes; recovery must error; bytes unchanged; the successor's state path does not
exist (`os.IsNotExist` on `os.Stat`).

### Test: target status stays healthy with outdated historical authority

From `TestTargetStatusStaysHealthyWithOutdatedHistoricalAuthority`. `tracked.txt` = `base\nstatus target\n`;
`pristineReviewingFixture(t, repo, "status-scoped-reviewing")` must be `StateReviewing`; outdated foreign
`status-scoped-historical`. `AssessTargetStatus(ctx, repo, {Target: {TargetCurrentChanges, IntendedUntracked: []}})`:
no error; `Applicability != TargetApplicabilityCorrupted`; `Action != TargetStatusActionRepairAuthority`.

### Test: pristine abandonment ignores an unreadable foreign lineage

From `TestPristineAbandonmentIgnoresUnreadableForeignLineage`. Outdated foreign `abandon-scoped-foreign` first; then
`tracked.txt` = `base\naccidental change\n`; `record, _ := pristineReviewingFixture(t, repo,
"abandon-scoped-pristine")`. `InspectCompactPristineAbandonment(ctx, repo, lineage)`: no error, `Eligible`, `Revision ==
record.Revision`. `abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record))`: no error, `Status ==
CompactReclaimCommitted`, `LineageID` = that lineage.

### Test: genuine semantic damage stays malformed

From `TestInspectAuthorityKeepsGenuineSemanticDamageMalformed`. `startReviewingFixtureLineage(t, repo,
"inspect-semantic-target", "target candidate\n")`; `foreign := startReviewingFixtureLineage(t, repo,
"inspect-semantic-damage", "damaged candidate\n")` (files stay); `persistSemanticallyInvalidCompactState` on the
foreign store. `InspectCompactRecoveryEdges`: no error; `Totals.LoadedEntries == 1`; exactly one diagnostic, lineage
`inspect-semantic-damage`, `Problem == "malformed_compact_state"`.

---

## File 9: `recovery_abandon_cascade_test.go`

Replaces `compact_abandon_cascade_probe`. Theme: abandon cascades to successors, is rerunnable after a mid-cascade
failure, and never touches ancestors.

### Test: a mid-cascade commit failure, then a rerun that completes

From `TestAbandonMidCascadeCommitFailureRerunCompletes`. `chain := recoveryChainFixture(t, repo,
"abandon-midcascade", 3)`; `request := abandonFixtureRequest(chain[1])`. Swap `persistReclaimRecord` (restore in
`t.Cleanup`) for a wrapper that returns `errors.New("simulated mid-cascade commit failure")` when `record.Status ==
CompactReclaimCommitted` and `record.LineageID == chain[2]`'s lineage, else delegates. `abandonAuthorized(t, ctx,
repo, request)` must error. Restore the original immediately. Rerun: no error; `Status == CompactReclaimCommitted`;
`LineageID` = chain[1]'s lineage. `abandonEntryAbsent` is true for chain[1] and chain[2], false for chain[0].

### Test: abandoning the leaf leaves ancestors byte-identical

From `TestAbandonLeafLeavesAncestorsByteIdentical`. `recoveryChainFixture(…, "abandon-leaf", 3)`; read the state
bytes of chain[0] and chain[1] via their authoritative stores. `abandonAuthorized(…, abandonFixtureRequest(chain[2]))`:
no error, `len(result.Cascaded) == 0`, `LineageID` = chain[2]'s. Both ancestors' bytes are unchanged.

### Test: an incomplete inventory entry names a runnable abandon command

From `TestInventoryIncompleteEntryNamesRunnableAbandonCommand`. `root, _ := reviewAuthorityRoot(ctx, repo)`;
`MkdirAll(root + "/v2/lost-entry", 0o755)` (empty entry). `InventoryAuthority(ctx, repo)`: the entry with lineage
`lost-entry` exists (fail `entry missing` otherwise) and has exactly one problem. That problem contains
`"lsh review abandon --cwd "` (trailing space) and `" --lineage lost-entry"` (leading space).

---

## File 10: `recovery_committed_predecessor_test.go`

Replaces `selectorless_committed_correction_binding`. Theme (#2345): a selectorless committed base-diff candidate
binds to a stale `correction_required` lineage only when that lineage's frozen current candidate is in HEAD's
first-parent ancestry (stopping at its frozen base); resolve failures surface.

Text `C(n)` below is this Go string (Go escapes), with the digit `n` in the first function:

```text
"package candidate\n\nfunc value() int {\n\treturn n\n}\n\nfunc other() int {\n\treturn 2\n}\n\nfunc third() int {\n\treturn 3\n}\n\nfunc fourth() int {\n\treturn 4\n}\n"
```

### Test: corrections require the matching predecessor

From `TestSelectorlessCommittedBaseDiffCorrectionsRequireMatchingPredecessor`. `requireSnapshotGit`;
`initSnapshotRepo`; `commit0` = trimmed `rev-parse HEAD`; `commit0Tree` = trimmed `rev-parse HEAD^{tree}`.
1. `candidate.go` = `C(1)`; `add candidate.go`; `commit -qm "stale candidate"`.
2. `staleState := newCompactFixtureStateForTarget(t, repo, "stale-correction", Target{Kind: TargetBaseDiff, BaseRef:
   commit0Tree, IntendedUntracked: []})`; at least one lens; `staleOriginalLines` = its `OriginalChangedLines`;
   `startReviewingCompactFixture`. Finding `R3-001`, lens = selected lens 0 (full id), location `candidate.go:4`,
   `CRITICAL`, claim `wrong value`, proof refs `[candidate.go:4 changed hunk]`. Lens results for every lens: no
   findings, evidence `[reviewed]`; the first gets the finding. `captureAndCompleteCompactReview` with classification
   (deterministic, introduced, `changed hunk`) and empty refuter outcomes; require `StateCorrectionRequired`; Replace
   `review/complete-review` against the returned record's revision; `BeginCorrection(1)`; Replace `review/begin-fix`.
   (Only a forecasted correction is eligible for the predecessor-binding policy.)
3. `reset --hard <commit0>`.
4. `candidate.go` = `C(5)`; add; `commit -qm "approved delivery"`. `approvedState` = same target, lineage
   `approved-lineage`, at least one lens; start with `startReviewingCompactFixture`; clean results for every lens
   (evidence `[reviewed]`), empty classifications and refuter outcomes; complete; if `StateValidating`, call
   `CloseCleanReviewOnLastEvent()`; require `StateApproved`; Replace `review/complete-review`.
5. `candidate.go` = `C(6)`; add; `commit -qm "small unrelated follow-up"`.
6. `selectorlessCommittedBaseDiffCorrections(ctx, repo)`: no error and empty (the failure message lists the bound
   `lineage` fields).
7. `AssessTargetStatus(ctx, repo, {Target: {TargetCurrentChanges, IntendedUntracked: []}})`: `Applicability ==
   TargetApplicabilityUnrelated`, `Action == TargetStatusActionStart`, `LineageID == ""`.
8. `Build(Target{Kind: TargetBaseDiff, BaseRef: "HEAD~1", IntendedUntracked: []})`; `ClassifySnapshotRisk` lines `==
   2` and `< staleOriginalLines`.

### Test: predecessor resolve (2 subtests)

From `TestSelectorlessCommittedBaseDiffCorrectionsPredecessorResolve`. `requireSnapshotGit`.
- **`root commit has no predecessor`**: fresh repo; `selectorlessCommittedBaseDiffHasParentCommit(ctx, repo)` returns
  `false, nil` (precondition); `selectorlessCommittedBaseDiffCorrections` returns no error and no candidates.
- **`real resolve failure fails closed`**: fresh repo; `extra.txt` = `extra\n`; add; `commit -qm second`; overwrite
  `<repo>/.git/HEAD` with `this is not a valid ref\n` (restore the original bytes in `t.Cleanup`);
  `selectorlessCommittedBaseDiffAncestors(ctx, repo)` must error.

### Test: matched predecessor walks the ancestry

From `TestSelectorlessCommittedBaseDiffMatchedPredecessorWalksAncestry`. Ancestors (nearest first)
`[{commit c2, tree t2}, {c1, t1}, {c0, t0}]` of type `selectorlessCommittedBaseDiffAncestor` (fields `commit`,
`tree`). State with `CurrentSnapshot.CandidateTree = t1`, `InitialSnapshot.BaseTree = t0`:
`selectorlessCommittedBaseDiffMatchedPredecessor` returns `t1`. With candidate tree `unrelated`: returns `""`.

### Test: ancestors walk several commits

From `TestSelectorlessCommittedBaseDiffAncestorsWalksMultipleCommits`. `requireSnapshotGit`; for `a`, `b`, `c`: write
`<name>.txt` = `<name>\n`, add, `commit -qm <name>`, record the trimmed `HEAD^{tree}`. `selectorlessCommittedBaseDiffAncestors`:
no error, at least 2 entries, `[0].tree` = the tree after `b`, `[1].tree` = the tree after `a` (HEAD itself is not
included; nearest first).

---

## Cross-file dependencies

Found by compiling the package with the eleven originals emptied (`go test -c -gcflags=-e -overlay`). Exactly these
ten declarations are used outside K21. Keep each **exact name and signature**:

| Name and signature | Defined today in | Used by (outside K21) | Goes to |
|---|---|---|---|
| `captureCompactLens(t *testing.T, store CompactStore, state CompactState, order int, findings ...Finding)` | compact_active_authority | `compact_testfixtures_test.go` (K0, inside `captureAndCompleteCompactReview`), `compact_abandon_test.go`, `compact_store_test.go`, `target_status_test.go` (K20), `compat_causality_test.go` (K7), `rt_t8_contract_test.go` | `role_authority_test.go` |
| `requireCompactRoleCount(t *testing.T, store CompactStore, want int) CompactRecord` | compact_active_authority | `compact_store_test.go`, `target_status_test.go` (K20), `compat_causality_test.go` (K7), `rt_t8_contract_test.go` | `role_authority_test.go` |
| `highRiskCaptureAuthority(t *testing.T, lineage string) (string, CompactStore, CompactState)` | compact_active_authority | `target_status_test.go` (K20), `rt_t8_contract_test.go` | `role_authority_test.go` |
| `reopenOneCapturedLens(t *testing.T, repo string, store CompactStore, record CompactRecord, lens string) CompactRecord` | compact_active_authority | `target_status_test.go` (K20) | `role_authority_test.go` |
| `accountingOnlyEscalatedState(t *testing.T, repo, lineage string) CompactState` | compact_escalation_accounting | `target_status_test.go` (K20) | `correction_escalation_accounting_test.go` |
| `targetedValidationRequestFixture(t *testing.T, lineage string, correct bool) (string, CompactState, string, CompactStore)` | targeted_validation_request | `compact_store_test.go`, `target_status_test.go` (K20) | `correction_targeted_request_test.go` |
| `forgedRecoveryPair(t *testing.T, repo, suffix, target string, mutate ...func(*CompactState)) (CompactRecord, CompactRecord, CompactStore)` | compact_forged_authorization | `authority_disposition_closure_execute_test.go`, `authority_disposition_execute_test.go`, `authority_disposition_plan_test.go` (24 call sites) | `recovery_forged_authorization_test.go` |
| `correctionScopeRecoveryFixture(t *testing.T, lineage string) (string, CompactState, CompactStore, CompactRecord)` | compact_scope_recovery | `status_test.go`, `target_status_test.go` (K20) | `recovery_scope_test.go` |
| `correctionContractionRecoveryFixture(t *testing.T, lineage string) (string, CompactState, CompactStore, CompactRecord)` | compact_scope_recovery | `target_status_test.go` (K20) | `recovery_scope_test.go` |
| `recoveryAuthorizationFixture(request CompactRecoveryRequest) string` | compact_scope_recovery | `status_test.go` (K20) | `recovery_scope_test.go` |

Uses inside K21 that cross the old file boundaries (all satisfied by the table above or by locals):
`forgedRecoveryPair` (file 5), `captureCompactLens` (files 2, 6), `requireCompactRoleCount` and
`highRiskCaptureAuthority` (file 1), `recoveryAuthorizationFixture` (file 8), the
`correctionRequiredAuthorityFixture` wrapper (file 2; replaceable by `correctionRequiredCompactAuthority`).

No other declaration in the eleven files is used elsewhere. Checked names: `assertActiveLensOrders`,
`targetedValidationRequestFixtureWithFrozenPolicy`, `correctedInspectionFixture`,
`correctionRequiredAuthorityFixture`, `persistMixedOutcomeCorrectionAuthority`,
`persistMixedOutcomeCorrectionAuthorityFrom`, `inspectRecoveryPair`, `inspectRecoverySuccessor`,
`inspectRecoveryCycle`, `inspectReadState`, `inspectedEdge`, `inspectNoError`, `cancelAfterChecksContext`,
`retiredSnapshotIdentity`, `mustLoadCompactRecord`, `outdateCompactSnapshotIdentity`, `outdatedForeignLineage`.

**Declarations these files use from other test files** (they must exist when K21 lands): see "Shared dependencies".
Of those, `newCompactTestState`, `newCompactTestStateWithIntended`, `correctedCompactTestState`,
`pendingCompactCorrection`, `bindTargetedValidationForTest` (`compact_store`), `pristineReviewingFixture`,
`abandonAuthorized`, `abandonFixtureRequest`, `recoveryChainFixture`, `abandonEntryAbsent` (`compact_abandon`) and
`hasAuthorityInventoryStatus` (`status`) live in K20 files; K20 keeps those names. Whichever of K20 and K21 lands later
must compile against the other's names.

## References to these files elsewhere in the repo

`git grep` of the eleven `_test.go` basenames, excluding production files that share a stem (`compact_inspect.go`,
`targeted_validation_request.go`, `correction_plan_request.go`) and the unrelated
`internal/cli/review_correction_plan_request_test.go`:

- `docs/specs/go/test-triage.md:87` (the K21 row) and `docs/specs/go/test-triage.tsv` rows 499, 501, 508, 511, 514,
  525, 528, 529, 537, 589, 603 (one per file).
- `docs/specs/go/tests-k0.md:165, 186, 199, 203, 208, 234-235, 244, 261, 351, 708-711` (K0 helper user lists).
- `docs/specs/go/tests-k7.md:38, 911` (`captureCompactLens`/`requireCompactRoleCount` home).
- `docs/specs/go/reviewtransaction-t1.md:1443-1444, 1447, 1502, 1506`; `-t2.md:1304-1305, 1346`;
  `-t5.md:434-435, 553-554, 556, 576`; `-t7.md:1359, 1361-1362, 1399`; `-t8.md:1357-1358`; `-t9.md:1144`;
  `-t10.md:565, 1153, 1197`; `-t11.md:581-583, 687-689`. `-t10.md:565` says `loadCompactRecoveryRecords` must stay a
  variable because this test swaps it.
- Helper-name lists: `reviewtransaction-t14.md:885` (mechanical list of test-only names production must not reuse;
  includes the K21 helpers), `-t10.md:1103-1105` (`inspectRecoveryPair`, `inspectedEdge`, `inspectNoError`,
  `cancelAfterChecksContext`), `-t7.md:1262` (`accountingOnlyEscalatedState`), `-t5.md:497`.
- Code comment only: `internal/cli/review_repair_transition_test.go:172` names `compact_forged_authorization_test.go`'s
  `forgedRecoveryPair`.

**Test names cited by other docs:** none. No doc, script or other test names any of the 54 test functions. The only
citation is internal: the comment on the forged-schema test names
`TestCompactAuthorityGraphLoadsHistoricalFreeFormAuthorizationWithoutRewrite` (same unit).

No Go code, test, script or build file reads these test files by path. The doc references are prose; after the
rewrite they should point at the new file names (a doc-only follow-up; no test reads those lines). If renamed locals
change the t14 list, regenerate it in the same follow-up.

## Done criteria

1. The ten new files compile in package `reviewtransaction` with the eleven originals deleted.
2. `authority_disposition_closure_execute_test.go`, `authority_disposition_execute_test.go`,
   `authority_disposition_plan_test.go`, `compact_testfixtures_test.go`, `compat_causality_test.go`,
   `rt_t8_contract_test.go` and the K20 files compile unchanged.
3. `go test -count=1 ./internal/reviewtransaction` passes; `go vet ./internal/reviewtransaction` is clean;
   `internal/gofmtcheck` passes.
4. Counts: 54 test functions (4 + 2 + 5 + 11 + 2 + 4 + 3 + 11 + 5 + 3 + 4); 64 subtests: 2 + 2 (inspection),
   6 + 5 + 8 (targeted request), 4 + 4 (correction plan), 6 + 3 + 8 + 7 + 7 (scope recovery), 2 (selectorless).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_correction_plan_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repair_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/authority_disposition_closure_execute_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/authority_disposition_execute_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/authority_disposition_plan_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_abandon_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_forged_authorization_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/status_test.go` | deleted; rewritten in `tests-k23.md` |
| `internal/reviewtransaction/target_status_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |

It also names 54 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAbandonLeafLeavesAncestorsByteIdentical`, `TestAbandonMidCascadeCommitFailureRerunCompletes`, `TestBeginCorrectionRefusesForecastBeyondTheFrozenBudget`, `TestCompactActiveAuthorityFollowsFiveThreeFourFiveSixSequence`, `TestCompactAuthorityGraphLoadsHistoricalFreeFormAuthorizationWithoutRewrite`, `TestCompactAuthorityRemovalRegressionStillRefuses`, `TestCompactCaptureMergesCanonicalResultIntoTheOnlyAuthority`, `TestCompactEscalationAccountingBudgetExceeded`, `TestCompactEscalationAccountingCorrectionRegressionFailed`, `TestCompactEscalationAccountingNotEscalatedHasNoCause`, `TestCompactEscalationAccountingOriginalCriteriaFailed`, `TestCompactRecoveryAddsGenesisPath`, `TestCompactRecoveryContractsGenesisPaths`, `TestCompactRecoveryInspectionCancellation`, `TestCompactRecoverySuppliedAuthorizationBinds`, `TestCompactReopenRemovesSelectedLensAndDependentRefuterFromTheOnlyAuthority`, `TestCompactReviewRejectsUnavailableInspectionButHistoricalStateRemainsReadable`, `TestCompactReviewViewDerivesLensResultFromActiveAuthority`, `TestCompactStartAndStatusAdvertiseRecoverForPureGenesisContraction`, `TestCorrectionPlanRequestAcceptsCompactAuthorizedInconclusiveFixFindings`, `TestCorrectionPlanRequestClassifiesUnbuildableRequestApartFromAuthority`, `TestCorrectionRequiredLineageDoesNotCaptureDisjointCandidate`, `TestCorrectionRequiredScopeRecoveryAcceptsPureGenesisContraction`, `TestCorrectionRequiredScopeRecoveryContractionGuards`, `TestCorrectionRequiredScopeRecoveryCreatesFreshAuditableSuccessor`, `TestCorrectionRequiredScopeRecoveryRejectsInvalidRequests`, `TestForgedRecoveryAuthorizationDeadEndHasRunnableExit`, `TestForgedRecoveryAuthorizationOnNonTerminalSuccessorHasSanctionedAbandonExit`, `TestInspectAuthorityKeepsGenuineSemanticDamageMalformed`, `TestInspectCompactRecoveryEdges`, `TestInventoryIncompleteEntryNamesRunnableAbandonCommand`, `TestLoadCompactRecoveryRecordsIsTheSingleSeam`, `TestLoadCompactRecoveryRecordsUnderMaintenanceHoldAgreesWithOrdinarySeam`, `TestPristineAbandonmentIgnoresUnreadableForeignLineage`, `TestRecoverCompactAuthorityIgnoresUnreadableForeignLineage`, `TestRecoverCompactAuthorityStillRefusesTheOutdatedLineageItself`, `TestReopenCompactReviewerResultsRemovesSelectedLensAndDependentRefuterFromRecord`, `TestResolveCorrectedCandidateInspectionFailsClosed`, `TestResolveCorrectedCandidateInspectionUsesFrozenRequestAfterLiveDrift`, `TestSelectorlessCommittedBaseDiffAncestorsWalksMultipleCommits`, `TestSelectorlessCommittedBaseDiffCorrectionsPredecessorResolve`, `TestSelectorlessCommittedBaseDiffCorrectionsRequireMatchingPredecessor`, `TestSelectorlessCommittedBaseDiffMatchedPredecessorWalksAncestry`, `TestTargetStatusStaysHealthyWithOutdatedHistoricalAuthority`, `TestTargetedValidationRequestBindsCurrentAuthorityAndCorrectedCandidate`, `TestTargetedValidationRequestBindsFrozenPolicyAndCausalEvidence`, `TestTargetedValidationRequestCountsOnlyPartialCorrectionAcrossIntendedUntracked`, `TestTargetedValidationRequestFailsClosedWhenAdmittedEvidenceMissesFixFinding`, `TestTargetedValidationRequestFailsClosedWithoutFrozenPolicyContent`, `TestTargetedValidationRequestFromSnapshotIgnoresLaterWorkspaceChanges`, `TestTargetedValidationRequestRefusesMissingDuplicateOrMismatchedCausalEvidence`, `TestTargetedValidationRequestRejectsUnchangedAndStaleAuthority`, `TestTargetedValidationRequestUsesAdmittedCaptureOverDuplicateLegacyProjections`, `TestValidateCompactRecoveryEdgeRefusesForgedSchemaAuthorization`.
