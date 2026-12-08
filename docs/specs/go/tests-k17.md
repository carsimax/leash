# K17: review correction and recovery tests in internal/cli

Unit K17 rewrites, clean-room, twelve inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K17). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive, and
the six shared declarations listed under "Cross-file dependencies" must keep their exact names and signatures,
because kept, rewritten and not-yet-rewritten files of other units (K10, K13, K14, K16, K18) call them.

**Snapshot.** Branch `feat/own-license-rewrite` at `ef53d69eb`. All twelve files resolve with `git ls-files
internal/cli/<name>_test.go`; none is missing. 28 test functions, 34 subtests (`go test -count=1 -v -run
'^(<names>)$' ./internal/cli`, about 31 s; the slowest are `TestNegotiatedCorrectionPlanningExposesProviderOwnedFindings`
4.5 s, `TestCorrectionPhaseRepositoryContextStaysExecutable` 2.9 s, `TestReviewRecoverEscalatedBaseDiffKeepsPredecessorBase`
2.0 s). 27 pass. **One skips today**: `TestNegotiatedRecoverTransitionRunsVerbatimForStagedPredecessorAfterRebase`
logs `status routed the rebased staged candidate to "start"/"fresh_target_ready" rather than recover; …` and calls
`t.Skipf` (see its section; keep the conditional skip, do not turn it into a failure or delete the test). Nothing
checks `testing.Short()`.

Parallelism and process state:
- Exactly two tests call `t.Parallel()` and must keep doing so: `TestCorrectionRequiredStopNamesOnlyAnUnbuildableRequest`
  and `TestRecoveryArgumentsReplayUntrackedSelection` (pure function calls, no HOME, no repo). Their subtests do not
  call `t.Parallel()`.
- Three tests call no HOME helper: those two and `TestUnavailableCorrectionReleaseRequiresEligibility` (not
  parallel; keep it non-parallel or make it parallel, either is safe, but the original is not).
- Every other test calls `reviewEnabledHome` (K0, `t.Setenv`), so none of them may be parallel. In
  `TestReviewRecoverEscalatedBaseDiffKeepsPredecessorBase` the call is inside each subtest, not in the parent.
- Other process-state users: `t.Chdir` (`TestCorrectionPhaseRepositoryContextStaysExecutable`), `os.Chdir` with a
  deferred restore (`TestRecoveryCollectBindingRefusalNamesARunnableRecover`; `t.Chdir` is an acceptable
  replacement), `t.Setenv` of Git variables (`TestReviewRecoverSelfDerivedBindingFallsBackToEnvActor`), and the package
  seam `reviewProviderAdapterFor` swapped by `stubClaudeProviderResult` (every escalation fixture in File 2).

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file(s) |
|---|---:|---:|---|---|
| review_correction_plan_request | 345 | 2 (2 + 2 subtests) | 4 shared + 1 shared-in-K18 | `review_correction_chain_fixtures_test.go` (helpers), `review_correction_offer_e2e_test.go` (2) |
| review_correction_request_unavailable | 215 | 3 (19 + 6 + 3 subtests) | none | `review_correction_offer_e2e_test.go` (1), `review_correction_stop_routing_test.go` (2) |
| review_correction_untracked_binding | 352 | 4 | 1 local | `review_correction_frozen_scope_e2e_test.go` (4) |
| review_correction_context_convergence | 194 | 1 | none | `review_correction_handle_probe_e2e_test.go` (1) |
| review_recover_selector_replay | 335 | 5 | 1 local | `review_successor_selection_e2e_test.go` (5) |
| review_recover_self_derivation | 267 | 7 | 1 shared | `review_escalated_predecessor_fixtures_test.go` (helper), `review_successor_self_binding_e2e_test.go` (7) |
| review_recover_convergence | 189 | 2 | none | `review_successor_route_e2e_test.go` (2) |
| review_recover_intended_untracked | 106 | 0 | 1 K17-internal + 1 dead | `review_escalated_predecessor_fixtures_test.go` (helper) |
| review_recover_predecessor_base | 72 | 1 (2 subtests) | none | `review_successor_route_e2e_test.go` (1) |
| review_recovery_target_kind | 187 | 0 | 3 K17-internal | `review_escalated_predecessor_fixtures_test.go` (helpers) |
| review_recovery_collect_binding | 146 | 2 | 2 local | `review_successor_route_e2e_test.go` (2) |
| review_invalidate | 76 | 1 | 1 shared + 1 dead | `review_correction_chain_fixtures_test.go` (helper), `review_successor_route_e2e_test.go` (1) |
| **total** | **2,484** | **28 (34 subtests)** | | 9 new files |

Subtest count: 2 (correction planning rows) + 2 (drift) + 1 (`v9 whole envelope`) + 18 (nested mutations: 2 reasons ×
9 mutations) + 6 (unbuildable split: 3 rows × 2 forecasted) + 3 (release eligibility) + 2 (predecessor base) = 34.

None of the nine names exists in `internal/cli` today, none is proposed in `tests-k0.md` to `tests-k16.md` or
`tests-k20.md` to `tests-k22.md`, and `git grep` of each stem is empty. No name contains an original stem
(`correction_untracked_binding`, `correction_plan_request`, `correction_request_unavailable`,
`correction_context_convergence`, `recover_selector_replay`, `recover_self_derivation`, `recover_convergence`,
`recover_intended_untracked`, `recover_predecessor_base`, `recovery_target_kind`, `recovery_collect_binding`,
`review_invalidate`), and none is a prefix of one (so `git grep review_correction_request` style searches for old and
new names never overlap). The existing `review_recovery_successor_e2e_test.go` is unrelated; do not touch it. Every
new file is `package cli` (internal: the tests touch unexported identifiers). The grouping is a proposal; any split is
fine as long as each test and helper lands exactly once. Do not reuse an original basename: the originals are deleted.

**Names.** Keep every `Test…` name unchanged: three are cited by `docs/specs/prompts/core/review-ledger-contract.md`
(see References), and other units' specs refer to tests by name. Keep the six shared declarations with the exact
signature (File 1 items 1 to 5, File 2 item 1). Names of K17-internal helpers (used across two original K17 files) and
local helpers are free; the names below are the originals, reuse them or not. Keep the literal stop codes
`correction_request_unavailable`, `corrupted_or_unverifiable_authority` and `corrected_candidate_unavailable` as
string literals in the tests that use them (the ledger contract cites those locations).

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`. Every check is Fatal unless marked otherwise. "Log" means `t.Log`/`t.Logf`
  (informational, keep or drop).
- `V2` = `ReviewIntegrationContractV2` = `lsh.review-integration/v2`.
- `RT.` abbreviates package `reviewtransaction` (`github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`).
- `n×"c"` means `strings.Repeat("c", n)`. `ctx` is `context.Background()` or `t.Context()`; either is fine.
- "Strict decode" = `decodeStrictReviewJSON` (K0, unknown fields refused). "Lenient decode" = `json.Unmarshal`, Fatal
  on error.
- "Run `args`" = `RunReview(args, &buf)` (production dispatcher; the first word is the verb, e.g. `status`, `start`,
  `recover`, `invalidate`, `capture-correction-plan`, `inspect-candidate`). "Recover `args`" =
  `RunReviewRecover(args, w)` (production, `review_facade_exec.go`; no verb word). Unless stated, an error is Fatal.
- `initReviewCLIRepo` (K0): a fresh repo with one commit `base` containing `tracked.txt` = `base\n` (0644), local Git
  identity `Test <test@example.com>`, `core.autocrlf=false`.
- `git X` means `runReviewCLIGit(t, repo, X...)` (K0; Fatal on error, returns stdout). "trim" = `strings.TrimSpace`.
- "Write `p` = `c`" means `os.WriteFile(<repo>/p, c, 0o644)` with no Git command (the file is then an unstaged
  modification of a tracked path or an untracked file). `writeReviewStartCandidate(t, repo, path, contents, mode)`
  (K11) writes the file (creating parents) and runs `git add` when Git did not know the path; a known path is only
  rewritten. "(new)" / "(known)" marks which case applies. `writeUndeclaredWorkspaceFile(t, repo, path, contents,
  mode)` (K11) writes without any Git command (stays untracked).
- "Store `L`" = `RT.CompactAuthoritativeStore(ctx, repo, L)` (Fatal on error unless stated); "load" = `store.Load()`
  (Fatal on error). `store.StatePath()` is the authority state file.
- "Inventory digest" = the second result of `RT.SnapshotBuilder{Repo: repo}.IntendedUntrackedInventory(ctx)` (returns
  `(inventory []string, digest string, err)`; Fatal on error).
- "Legacy START `args`" = `runLegacyFacadeStartForTestBytes(t, args)` (kept helper; Fatal on error) then strict decode
  into `ReviewFacadeStartResult` (`LineageID`, `TargetIdentity`, `SelectedLenses`, …).
- "Severe finding at `loc` with claim `c`" = `facadeFinding{Location: loc, Severity: "CRITICAL", Claim: c, ProofRefs:
  ["exact changed hunk", "reproduced candidate failure"], EvidenceClass: RT.EvidenceDeterministic ("deterministic"),
  CausalDisposition: RT.CausalIntroduced ("introduced")}` (no `ID`) unless other fields are given.
- "Write result files (path)" = for each `index, lens` of `started.SelectedLenses`: `writeReviewCLIJSON` (K0) to
  `<fresh t.TempDir()>/result-<index>.json` the value `facadeReviewerResult{Lens: lens, Findings, Evidence: ["inspected
  the exact frozen candidate"]}` where `Findings` is `[]facadeFinding{}` (non-nil, empty) except index 0, which holds
  one severe finding at `<path>:1` with claim `candidate exposes the wrong behavior`; collect the paths in order. Then
  `captureReviewCLIResultFiles(t, repo, started.LineageID, paths)` must return nil.
- "Recovery authorization text" = `reviewRecoveryAuthorization(lineage, revision, identity, actor, reason)` (K11) =
  the lines `lsh.review-recovery-authorization/v1`, `predecessor_lineage=<lineage>`, `predecessor_revision=<revision>`,
  `target_identity=<identity>`, `actor=<actor>`, `reason=<reason>` joined by `\n` (no trailing newline). Two tests
  build a variant by hand that adds `successor_lineage=<successor>` between `target_identity` and `actor`; they say so.
- "Successor absent `S`" = `(store, _) = RT.CompactAuthoritativeStore(ctx, repo, S)` (error ignored) and
  `os.Stat(store.StatePath())` must report `os.IsNotExist` (Fatal `rejected recovery created a successor: …`).

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `reviewNextTransitionExecute` / `Collect` / `Stop` | `execute` / `collect` / `stop` |
| `reviewCaptureCorrectionPlanOperation` | `review.capture-correction-plan` |
| `reviewCaptureValidationCaptureOperation` | `review.capture-validation` |
| `reviewLastEventClosureSchema` | `lsh.review-last-event-closure/v1` |
| `reviewCorrectionContextBudgetCode` | `correction_context_budget_exceeded` |
| `ForecastHorizonTerminal` | `terminal` |
| `RT.TargetCurrentChanges` / `TargetBaseDiff` / `TargetBaseWorkspaceOverlay` | `current-changes` / `base-diff` / `base-workspace-overlay` |
| `RT.ProjectionWorkspace` / `ProjectionStaged` | `workspace` / `staged` |
| `RT.StateReviewing` / `CorrectionRequired` / `Escalated` / `Invalidated` | `reviewing` / `correction_required` / `escalated` / `invalidated` |
| `RT.RiskMedium` / `RiskHigh` | `medium` / `high` |
| `RT.TargetStatusActionRecover` | `recover` |
| `RT.RecoveryScopeChanged` / `RecoveryEscalated` | `scope_changed` / `escalated` |
| `RT.AuthorityRepairUnsupported` | `unsupported` |
| `RT.TargetApplicabilityCurrent` | `current_target` |
| `RT.GatePostApply` | `post-apply` |
| `RT.ErrCorrectionPlanRequestUnbuildable` | sentinel error (`errors.Is`) |

Production functions and types the tests call directly (non-test files of `internal/cli` unless `RT.`): `RunReview`,
`RunReviewRecover`, `RunReviewInvalidate`, `RunReviewCaptureValidation(args, w) error`
(`review_provider_role_capture.go`), `RunReviewCaptureCorrectionPlan(args, w) error`,
`discoverCompactFacadeReview(ctx, root, lineage, false) (RT.CompactStore, RT.CompactRecord, error)`,
`reviewTransitionArgumentMap(arguments []ReviewTransitionArgument, operation ...string) (map[string]string, error)`
(`review_status_contract.go`), `reviewAuthorityTargetIdentity(status ReviewTargetStatusResult) string`,
`newReviewNextTransition(status ReviewTargetStatusResult, selectedLenses []string, artifacts
[]ReviewTransitionArtifact, artifactErr error, input reviewNextTransitionInput) ReviewNextTransition`,
`reviewStopTransition(reason string) ReviewNextTransition` (= `{Kind: "stop", ReasonCode: reason}`),
`newReviewForecast(head ReviewNextTransition) ReviewForecast` (`review_next_transition.go`), the method
`reviewTransitionSelector.recoveryArguments(scope reviewIntendedUntrackedScope) ([]ReviewTransitionArgument, bool)`,
type `reviewTransitionSelector{…, Recovery *RT.Target}`, type `reviewIntendedUntrackedScope{Inventory, Intended
[]string; Digest string; NeedsSelection, Declared bool}`, type `reviewNextTransitionInput{…, CorrectionForecasted bool,
CorrectionReleaseEligibility *RT.CompactAbandonEligibility, …}`, the unexported field
`ReviewTargetStatusResult.repositoryRoot`. `RT.`: `SnapshotBuilder{Repo}.ResolveRepositoryRoot(ctx)`,
`.IntendedUntrackedInventory(ctx)`, `.DiscoverUnignoredUntracked(ctx) ([]string, error)`, `.Build(ctx, RT.Target{Kind,
BaseRef, Projection, IntendedUntracked})`, `BuildCorrectionPlanRequest(state, revision)`,
`ValidateCorrectionPlanRequest(RT.CorrectionPlanRequest) error`, `BuildTargetedValidationRequest(ctx, repo, state,
revision) (RT.TargetedValidationRequest{RequestHash, CorrectionTargetIdentity, …}, error)`,
`InspectCompactPristineAbandonment(ctx, repo, lineage)`, `CompactState.CompactReviewView() (view{Classifications
map[findingID]{Proof, Class, Causality}}, error)`, `CompactState.Validate()`, `RT.CorrectionPlanFinding`,
`RT.FollowUp`.

JSON shapes the tests reach (Go field → key): `ReviewTargetStatusResult` (`Action`, `ActionDisposition`,
`TargetIdentity`, `AuthorityTargetIdentity`, `EligibleUntrackedInventory`, `Authority{LineageID, Revision, State}`,
`Projection{Kind, Projection, BaseTree, Paths, IntendedUntracked}`, `RepositoryContext{TargetIdentity, …}`,
`ValidationRequest{CorrectionTargetIdentity}`, `Forecast{Horizon, Steps[{ReasonCode}]}`, `Repair{Status, Candidate}`,
`Disposition`, `NextTransition`, `Validate()`); `ReviewNextTransition` (`Kind` → `kind`, `ReasonCode` →
`reason_code`, `Execute`, `Collect{Inputs}`, `CorrectionRequest`, `Continuation{Operation, Command, Detail}` →
`continuation{operation, command, detail}`); `ReviewTransitionExecution` (`Operation`, `Command`, `Arguments`,
`SelectorArguments *[]ReviewTransitionArgument`, `Binding{LineageID, Revision, TargetIdentity}`);
`ReviewTransitionArgument{Name, Value, Token}`; `ReviewTransitionInput` (`Name`, `CaptureOperation`, `Arguments`,
`ValidationRequest`); `RT.CorrectionPlanRequest` (`LineageID`, `ExpectedRevision`, `TargetIdentity`,
`CorrectionBudget`, `FixFindingIDs`, `Findings[{ID, Location, Claim, Evidence, EvidenceClass, CausalDisposition}]`);
`reviewCorrectionPlanCaptureResult` (`lineage_id`, `target_identity`, `correction_lines`, `store_revision`, …);
`reviewLastEventClosureResult` (`Schema`, `Operation`, `LineageID`, `State`, `StatusContinuation
*ReviewTransitionExecution`); `ReviewRecoverResult` (`LineageID`, `State`, `TargetIdentity`,
`Recovery{PredecessorLineageID, …}`); `ReviewIntegrationStartResult` (`Action`, `LineageID`, `Projection`, `BaseTree`,
`State`, `RiskLevel`, `SelectedLenses`, `RepositoryContext *{TargetIdentity}`); compact record state fields
(`State.State`, `LineageID`, `CapturePhaseRevision`, `CorrectionBudget`, `CorrectionAttempts`,
`CumulativeCorrectionLines`, `FixFindingIDs`, `InitialSnapshot{Kind, Projection, BaseTree, Identity,
IntendedUntracked}`, `CurrentSnapshot.Identity`, `Recovery *{Actor, Reason}`), `record.Revision`.

## Shared dependencies (defined elsewhere; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes HOME for the package. |
| `reviewEnabledHome(t) string`, `initReviewCLIRepo`, `runReviewCLIGit`, `decodeStrictReviewJSON`, `writeReviewCLIJSON(t, path, value)` | `testhelpers_test.go` (K0) | See `tests-k0.md`. `reviewEnabledHome` sets HOME to a temp dir and writes review mode on. |
| `writeReviewStartCandidate`, `writeUndeclaredWorkspaceFile`, `runNegotiatedReviewStart(t, repo, lineage) ReviewIntegrationStartResult`, `decodeNegotiatedReviewStart(t, payload) ReviewIntegrationStartResult`, `invocationArgs(t, invocation) []string`, `negotiatedReviewStartFailure(err error, output string) string`, `reviewRecoveryAuthorization(lineage, revision, identity, actor, reason string) string`, `approvedWorkspaceOverlayRecoveryPredecessor(t, lineage string) (string, RT.CompactRecord)` | `review_start_fixtures_test.go` (K11, rewritten) | See `tests-k11.md` File 1. `runNegotiatedReviewStart` runs a bound negotiated START (frozen `--target`, workspace projection) and validates the envelope. `invocationArgs` returns the words of a printed `lsh review start …` from `start` on. `negotiatedReviewStartFailure` formats `negotiated review START failed: <err>\noutput:\n<output>`. `approvedWorkspaceOverlayRecoveryPredecessor` (caller sets HOME) builds an approved, closed workspace-overlay review (`committed.txt` committed on top of base, `tracked.txt` = `overlay\n` unstaged) and returns the repo and record. |
| `startedChangedPathManifest(t, started) []RT.ChangedPathManifestEntry`, `startTransitionArgumentValue(t, status, name string) string`, `negotiatedStartTarget(started ReviewIntegrationStartResult) string` | `review_start_transition_fixtures_test.go` (K12, rewritten) | The first Fatals when the START published no manifest. The second returns the `Value` of the first execute argument with that `Name` (Fatal when absent). The third returns `started.TargetIdentity`, else `RepositoryContext.TargetIdentity`, else `""`. |
| `selectorTransitionStatus(t, repo string, selectors ...string) ReviewTargetStatusResult`, `executeSelectorTransition(t, repo string, status) []byte` | `review_status_transition_fixtures_test.go` (K13, rewritten) | The first Runs `["status", "--cwd", repo, "--contract", V2, "--next-transition"] + selectors` and strict-decodes. The second runs the execute transition's literal tokens and Fatals on error. |
| `compileWholeNativeStatusSchema(t, name) *jsonschema.Schema`, `validateAgainstPublishedNextTransitionSchemaV5(t, payload []byte)` | `review_status_schema_helpers_test.go` (K13, rewritten) | The second validates a marshalled `next_transition` against `contracts/review-integration/v2/…/status-v5.schema.json`. |
| `intendedUntrackedStatus(t, repo string, args ...string) ReviewTargetStatusResult`, `intendedUntrackedSelection(t, status) (digest string, paths []string)`, `reviewNegotiatedTransition(t, repo string, extra ...string) (kind, reason, operation string, tokens []string)`, `runReviewStartFollowingConsent(t, tokens []string) string` | `review_status_shared_fixtures_test.go` (K14, rewritten) | `intendedUntrackedStatus` runs `RunReviewStatus(["--contract", V2, "--next-transition", "--cwd", repo] + args)` and strict-decodes. `intendedUntrackedSelection` requires one collect input `intended_untracked_selection` and returns `expected_untracked_inventory` and the decoded `eligible_paths_json`. `reviewNegotiatedTransition` runs `["status", "--cwd", repo, "--contract", V2, "--agent", "claude-code", "--next-transition"] + extra`. `runReviewStartFollowingConsent` runs `["start"] + tokens` and, when a consent question comes back, runs its granted invocation; returns the final stdout. |
| `validatePublishedReviewSchema(t, schema, payload []byte)` | `compat_published_schema_test.go` (K6, rewritten) | Fatal unless the schema accepts `payload`. |
| `captureCLIReviewerResultWithFindings(t, repo string, started ReviewFacadeStartResult, order int, findings []facadeFinding, stdout *bytes.Buffer)` | `review_capture_fixtures_test.go` (K15, rewritten) | Preflights the binding (`LineageID`, `TargetIdentity`, `SelectedLenses[order]`, order) and captures one result with these findings into `stdout` (Fatal on error). |
| `captureReviewCLIResultFiles(t, repo, lineage string, resultPaths []string) error` | `review_captured_lens_helper_test.go` (kept helper) | One result file per selected lens, in lens order; returns the first error. |
| `corroborateRefuterClaimsForTest(t, repo, lineage string) reviewLastEventClosureResult`, `providerTargetedValidationPayload(t, request RT.TargetedValidationRequest) []byte`, `stubClaudeProviderResult(t, raw []byte)` | `review_test_helpers_test.go` (kept helper) | The first captures the pending refuter batch (all claims corroborated) and returns the terminal closure (zero value when no batch is due). The second marshals a `facadeValidationResult` bound to the request with both checks passed. The third makes the claude-code provider adapter answer every role capture with `raw` (restored at cleanup). |
| `runLegacyFacadeStartForTest(t, args, stdout io.Writer) error`, `runLegacyFacadeStartForTestBytes(t, args) ([]byte, error)`, `seedHistoricalCompatibilityApprovedCompactReceipt(t, repo, lineage string, target RT.Target) historicalCompatibilityCompactReceiptFixture{Record, Store}`, `seedHistoricalApprovalForLineage(t, repo, lineage)`, `seedHistoricalApprovalForRepo(t, repo, lineage string, startExtra ...string)` | `review_legacy_start_test_helper_test.go` (kept helper) | Test-only legacy START (`--cwd`, `--lineage`, `--projection`, `--base-ref`, `--committed-only`, `--workspace-overlay`, untracked-scope flags) creating compact authority directly; the seeders persist a historical approved authority, bypassing current closure. |

---

## File 1: `review_correction_chain_fixtures_test.go` (shared helpers, no tests)

All five are shared outside K17 (exact names and signatures). Each starts with `t.Helper()`.

1. **`captureCorrectionPlanFromCurrentStatus(t *testing.T, cwd, lineage string, correctionLines int)`** (from
   review_correction_plan_request). `cwd` may be a subdirectory of the repo.
   1. `root = RT.SnapshotBuilder{Repo: cwd}.ResolveRepositoryRoot(ctx)` (Fatal `resolve correction repository root
      for STATUS: <err>`). `(_, record) = discoverCompactFacadeReview(ctx, root, lineage, false)` (Fatal `discover
      correction authority for STATUS: <err>`).
   2. When `record.State.State == reviewing`: `corroborateRefuterClaimsForTest(t, root, lineage)`, then discover again
      into `record` (Fatal `discover corroborated correction authority: <err>`).
   3. `args = ["status", "--cwd", cwd, "--contract", V2, "--next-transition", "--lineage", lineage]`, then by
      `record.State.InitialSnapshot.Kind`:
      - `current-changes`: append `"--projection", "staged"` only when `InitialSnapshot.Projection == staged`.
      - `base-diff`: append `"--base-ref", InitialSnapshot.BaseTree, "--committed-only"`.
      - `base-workspace-overlay`: append `"--base-ref", InitialSnapshot.BaseTree, "--workspace-overlay"`, then
        `"--projection", "staged"` when the projection is staged.
      - anything else: Fatal `unsupported correction authority target kind <q kind>`.
   4. `(inventory, digest) = RT.SnapshotBuilder{Repo: root}.IntendedUntrackedInventory(ctx)` (Fatal `discover
      correction untracked inventory for STATUS: <err>`). When `len(inventory) > 0`: `mode = "exclude"`, or
      `"select"` when `InitialSnapshot.IntendedUntracked` is non-empty; append `"--untracked-scope", mode,
      "--expected-untracked-inventory", digest`, then `"--intended-untracked", path` for each frozen intended path in
      order.
   5. Run `args` (Fatal `read correction-plan STATUS: <err>\n<output>`); strict decode into
      `ReviewTargetStatusResult`; `Validate()` must be nil.
   6. Fatal `correction-plan STATUS = <transition>` unless `NextTransition` non-nil, `Kind == collect`, `ReasonCode ==
      "correction_plan_required"`, `CorrectionRequest` non-nil, `Collect` non-nil with exactly 1 input, and that
      input's `CaptureOperation == "review.capture-correction-plan"`.
   7. `captureArgs = reviewTransitionInputTokens(t, cwd, input0) + ["--correction-lines", strconv.Itoa(correctionLines)]`;
      `RunReviewCaptureCorrectionPlan(captureArgs, &bytes.Buffer{})` (Fatal `capture current correction plan: <err>`).
2. **`closeReviewLineageIntoCorrectionRequired(t *testing.T, repo, lineage string) string`** (from
   review_correction_plan_request). `writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc
   value() int { return 1 }\n", 0o644)` (new); `started = runNegotiatedReviewStart(t, repo, lineage)`; write result
   files (`candidate.go`) and capture them (Fatal on the returned error); `corroborateRefuterClaimsForTest(t, repo,
   started.LineageID)`; return `started.LineageID`. It does not assert the resulting state (callers rely on it being
   `correction_required` with no plan captured).
3. **`negotiatedReviewStatusForLineage(t *testing.T, repo, lineage string) ReviewTargetStatusResult`** (from
   review_correction_plan_request). Run `["status", "--cwd", repo, "--contract", V2, "--next-transition",
   "--lineage", lineage]` (Fatal `negotiated STATUS for lineage <q lineage>: <err>\n<output>`); strict decode;
   `Validate()` must be nil (Fatal); return.
4. **`reviewTransitionInputTokens(t *testing.T, repo string, input ReviewTransitionInput) []string`** (from
   review_correction_plan_request). Return `["--cwd=" + repo]` followed by each `input.Arguments[i].Token` in order;
   Fatal `transition argument <q Name> has no exact token` when a token is empty. (The rendered transition carries no
   filesystem path; the host supplies the repo.)
5. **`readLegacyAuthorityTree(t *testing.T, root string) map[string][]byte`** (from review_invalidate).
   `filepath.WalkDir(root)`: skip directories; for every other entry store `files[filepath.Rel(root, path)] =
   os.ReadFile(path)`. Any walk, `Rel` or read error is Fatal, **including a missing `root`** (the walk callback
   receives the root's error and returns it). Return the map (empty, non-nil, for an empty tree). Callers compare two
   maps with `reflect.DeepEqual`; some pass a HOME directory, not an authority root.

---

## File 2: `review_escalated_predecessor_fixtures_test.go` (shared and K17-internal helpers, no tests)

Item 1 is shared outside K17 (exact name and signature). Items 2 to 5 are K17-internal (each used by two original K17
files; names free, but each lands once). Each starts with `t.Helper()`; every error is Fatal.

"Failed validator payload (request)" = `json.Marshal(facadeValidationResult{TargetedValidationRequestHash:
request.RequestHash, CorrectionTargetIdentity: request.CorrectionTargetIdentity, OriginalCriteria:
facadeValidationCheck{Passed: false, Evidence: ["the exact corrected candidate still fails the original criterion"]},
CorrectionRegression: facadeValidationCheck{Passed: true, Evidence: ["the bounded correction introduced no unrelated
regression"]}, FollowUps: []RT.FollowUp{}})`.

"Escalate through a failed validator (repo, lineage, store)" =
`open = load`; `request = RT.BuildTargetedValidationRequest(ctx, repo, open.State, open.State.CapturePhaseRevision)`;
`stubClaudeProviderResult(t, payload)`; `RunReviewCaptureValidation(["--cwd", repo, "--lineage", lineage, "--target",
request.CorrectionTargetIdentity, "--expected-revision", open.State.CapturePhaseRevision, "--request-hash",
request.RequestHash, "--agent", "claude-code", "--execute=true"], io.Discard)` (Fatal `capture rejected targeted
validator: <err>`).

1. **`invalidatedRecoverySelfDerivationPredecessor(t *testing.T, lineage string) (string, RT.CompactRecord)`** (from
   review_recover_self_derivation; shared with K13 `review_recover_transition_e2e`, 3 calls). Does not set HOME.
   `repo = initReviewCLIRepo`; `writeReviewStartCandidate(t, repo, "docs/predecessor.md", "# predecessor\n\nplain
   prose, no executable content.\n", 0o644)` (new); `runLegacyFacadeStartForTest(t, ["--cwd", repo, "--lineage",
   lineage], io.Discard)`; store `lineage`; load into `predecessor`; `RunReviewInvalidate(["--cwd", repo, "--lineage",
   lineage, "--expected-revision", predecessor.Revision, "--reason", "operator abandoned"], io.Discard)`; load again;
   Fatal `predecessor fixture did not reach StateInvalidated: …` unless `State.State == invalidated`. Return `(repo,
   reloaded record)`.
2. `escalateReviewForRecovery(t, repo string, started ReviewFacadeStartResult)` (from review_recover_intended_untracked;
   used by File 7's fixture and File 9's collect-binding fixture). Precondition: `tracked.txt` was rewritten and the
   review started.
   1. For each `order` of `started.SelectedLenses`: `captureCLIReviewerResultWithFindings(t, repo, started, order,
      findings, &bytes.Buffer{})`, `findings = []` except order 0: `[{Location: "tracked.txt:5", Severity: "CRITICAL",
      Claim: "candidate regression", ProofRefs: ["differential test fails only on candidate"], det, intro}]`.
   2. `captureCorrectionPlanFromCurrentStatus(t, repo, started.LineageID, 1)`.
   3. Write `tracked.txt` = `base\none\ntwo\nthree\nfixed\n`.
   4. Store `started.LineageID`; load; `request = RT.BuildTargetedValidationRequest(...)`; lenient-decode
      `providerTargetedValidationPayload(t, request)` into a `facadeValidationResult`, set `OriginalCriteria.Passed =
      false`, marshal; stub and capture as in "Escalate through a failed validator" (same argv, `--agent
      claude-code`). No final state check here (callers check).
3. `escalatedCurrentChangesRecoveryFixture(t, lineage string) (repo, baseRef string, RT.CompactRecord)` (from
   review_recovery_target_kind; used by File 8). `repo = initReviewCLIRepo`; `baseRef = trim(git rev-parse HEAD)`;
   write `tracked.txt` = `base\none\ntwo\nthree\nfour\n`; legacy START `["--cwd", repo, "--lineage", lineage]`; for
   each lens order capture with the same findings as item 2 step 1 (`tracked.txt:5`); `captureCorrectionPlanFromCurrentStatus(t,
   repo, lineage, 1)`; write `tracked.txt` = `base\none\ntwo\nthree\nfixed\n`; escalate through a failed validator
   with the failed validator payload. Load; Fatal `predecessor fixture did not reach an escalated current-changes
   authority: …` unless `State.State == escalated` and `InitialSnapshot.Kind == current-changes`. Return `(repo,
   baseRef, record)`. (It may share code with item 2; only the observable outcome matters.)
4. `escalatedBaseDiffRecoveryFixture(t, repo, lineage, baseRef string) RT.CompactRecord` (from
   review_recovery_target_kind; used by File 9). Legacy START `["--cwd", repo, "--lineage", lineage, "--base-ref",
   baseRef, "--committed-only"]`; capture each lens with order 0 finding `{Location: "tracked.txt:1", Severity:
   "CRITICAL", Claim: "candidate regression", ProofRefs: ["differential test fails only on candidate"], det, intro}`;
   `captureCorrectionPlanFromCurrentStatus(t, repo, lineage, 1)`; write `tracked.txt` = `corrected candidate\n`;
   escalate through a failed validator with the failed validator payload; load; Fatal `base-diff predecessor did not
   reach escalated state: …` unless `escalated` and `InitialSnapshot.Kind == base-diff`. Return the record.
5. `reviewRecoverBaseDiffSuccessorIdentity(t, repo, baseRef string) string` (from review_recovery_target_kind; used by
   File 9). Mirrors the target the CLI builds for a `--base-ref/--committed-only` recovery: `intended =
   RT.SnapshotBuilder{Repo: repo}.DiscoverUnignoredUntracked(ctx)`; `snapshot = Build(ctx, RT.Target{Kind: base-diff,
   BaseRef: baseRef, Projection: workspace, IntendedUntracked: intended})`; return `snapshot.Identity`.

**Dead code, do not recreate:** `compactRevision(t, store) string` (review_invalidate) and
`escalatedIntendedUntrackedRecoveryFixture` (review_recover_intended_untracked) have no caller.

---

## File 3: `review_correction_offer_e2e_test.go` (3 tests)

### Test: `TestNegotiatedCorrectionPlanningExposesProviderOwnedFindings` (from review_correction_plan_request)

Pins: a `correction_required` lineage's STATUS exposes a content-bound correction request built from the admitted
findings, is byte-stable across re-runs, conforms to the v5 next-transition schema, and is read-only.

`reviewEnabledHome` once, before the table. Table (subtest name = `name`; keep both literal reason codes):

| name | path | content | forecast | wantRisk | wantKind | wantReason | wantBudget | lenses |
|---|---|---|---:|---|---|---|---:|---:|
| `medium risk before correction forecast` | `candidate.go` | `package candidate\n\nfunc value() int { return 1 }\n` | 0 | `medium` | `collect` | `correction_plan_required` | 0 | 1 |
| `high risk after accepted correction forecast` | `service-token.ts` | `400×"export const candidate = 1;\n"` | 120 | `high` | `stop` | `corrected_candidate_unavailable` | 200 | 4 |

Each subtest:
1. `repo`; `writeReviewStartCandidate(path, content, 0o644)` (new); `started = runNegotiatedReviewStart(t, repo,
   "correction-findings-" + name with spaces replaced by "-")` (i.e. `correction-findings-medium-risk-before-correction-forecast`,
   `correction-findings-high-risk-after-accepted-correction-forecast`). Fatal `review routing = risk … lenses …` unless
   `RiskLevel == wantRisk` and `len(SelectedLenses) == lenses`.
2. Write result files (`path`) and capture; `corroborateRefuterClaimsForTest(t, repo, started.LineageID)`. When
   `forecast > 0`: `captureCorrectionPlanFromCurrentStatus(t, repo, started.LineageID, forecast)`.
3. Store `started.LineageID`; load into `record`. When `wantBudget != 0`: `record.State.CorrectionBudget ==
   wantBudget` (Fatal `correction budget = …, want …`). `before = os.ReadFile(store.StatePath())`.
4. `args = ["status", "--cwd", repo, "--contract", V2, "--next-transition", "--lineage", started.LineageID]`; Run it
   twice into `first` and `restarted` (both must succeed). Strict decode `first`; `Validate()` nil.
5. `transition = status.NextTransition`: non-nil, `Kind == wantKind`, `ReasonCode == wantReason`, `CorrectionRequest`
   non-nil (Fatal `correction transition = …`).
6. `request = transition.CorrectionRequest`; `view = record.State.CompactReviewView()` (Fatal on error);
   `classification = view.Classifications[record.State.FixFindingIDs[0]]`. All of these, else Fatal `correction request
   = …`: `request.LineageID == State.LineageID`; `ExpectedRevision == State.CapturePhaseRevision`; `TargetIdentity ==
   State.CurrentSnapshot.Identity`; `CorrectionBudget == State.CorrectionBudget`; `FixFindingIDs` deep-equals
   `State.FixFindingIDs`; `len(Findings) == 1`; `Findings[0].ID == State.FixFindingIDs[0]`; `Findings[0].Location ==
   path + ":1"`; `Findings[0].Claim == "candidate exposes the wrong behavior"`; `Findings[0].Evidence ==
   classification.Proof`; `Findings[0].EvidenceClass == classification.Class`; `Findings[0].CausalDisposition ==
   classification.Causality`; `RT.ValidateCorrectionPlanRequest(*request) == nil`.
7. Tamper: copy `*request`, copy its `Findings` slice (do not alias), set `Findings[0].Claim = "different claim"`;
   `RT.ValidateCorrectionPlanRequest(tampered)` must be non-nil (Fatal `content-bound correction request accepted a
   changed finding`).
8. `first` and `restarted` bytes equal (Fatal `restarted correction request changed: …`).
9. `validateAgainstPublishedNextTransitionSchemaV5(t, json.Marshal(transition))`.
10. `after = os.ReadFile(store.StatePath())`: no error, bytes equal `before`, and on the record loaded in step 3
    `len(CorrectionAttempts) == 0` and `CumulativeCorrectionLines == 0` (Fatal `read-only correction request consumed
    authority or budget: …`).

### Test: `TestNegotiatedStatusRoutesCorrectionRequiredDriftCorrectly` (from review_correction_plan_request)

Pins: in `correction_required` before a plan is captured, drift outside the frozen manifest routes to recovery, drift
inside it still offers the plan. `reviewEnabledHome` once; two subtests:

1. `drift outside the frozen manifest routes to recovery`: `repo`; write `unrelated.go` = `package unrelated\n\nfunc
   Value() int { return 1 }\n`; `git add unrelated.go`; `git commit -qm "add unrelated tracked file"`. `lineage =
   closeReviewLineageIntoCorrectionRequired(t, repo, "drift-outside-manifest")`. Write `unrelated.go` = `package
   unrelated\n\nfunc Value() int { return 2 }\n`. `status = negotiatedReviewStatusForLineage(t, repo, lineage)`; Fatal
   `out-of-manifest drift status = …` unless `Action == recover`, `ActionDisposition == scope_changed`, `Authority`
   non-nil with `LineageID == lineage`, `NextTransition` non-nil with `Kind == execute`, `Execute` non-nil and
   `Execute.Operation == "review.recover"`.
2. `drift inside the frozen manifest still offers the correction plan`: `repo`; `lineage =
   closeReviewLineageIntoCorrectionRequired(t, repo, "drift-inside-manifest")`; write `candidate.go` = `package
   candidate\n\nfunc value() int { return 3 }\n` (unstaged). `status = negotiatedReviewStatusForLineage`; Fatal
   `in-manifest drift status = …` unless `Authority` non-nil with `LineageID == lineage`, `NextTransition` non-nil,
   `Kind == collect`, `ReasonCode == "correction_plan_required"`, `CorrectionRequest` non-nil.

### Test: `TestStatusReportsUnbuildableCorrectionRequestTruthfully` (from review_correction_request_unavailable)

Pins: a valid `correction_required` authority with a zero correction budget (mode-only plus golden-only candidate,
zero changed lines) whose correction request cannot be built makes STATUS stop with `correction_request_unavailable`
(not corrupted authority), offers a manual release continuation, and moves nothing.

1. `reviewEnabledHome`; `repo`; `writeReviewStartCandidate` `candidate.go` = `package candidate\n\nfunc value() int {
   return 1 }\n` (new) and `testdata/golden/output.golden` = `before\n` (new), both 0o644; `git commit -qm "add
   candidate"`. `os.Chmod(<repo>/candidate.go, 0o755)`; write `testdata/golden/output.golden` = `after\n`.
2. `started = runNegotiatedReviewStart(t, repo, "correction-request-unavailable")`. Result files as in the
   convention, except index 0's finding: Location `testdata/golden/output.golden:1`, claim `candidate records the
   wrong output` (same severity, proof refs, det, intro); evidence `inspected the exact frozen candidate`;
   `captureReviewCLIResultFiles` nil; `corroborateRefuterClaimsForTest`.
3. Store `started.LineageID`; `before = load`. Fatal `fixture authority = state … budget …, want valid
   correction_required with a zero budget` unless `before.State.State == correction_required`,
   `before.State.CorrectionBudget == 0` and `before.State.Validate() == nil`.
   `RT.BuildCorrectionPlanRequest(before.State, before.State.CapturePhaseRevision)` error must satisfy
   `errors.Is(err, RT.ErrCorrectionPlanRequestUnbuildable)` (Fatal `fixture builder error = …`).
4. `status = negotiatedReviewStatusForLineage(t, repo, started.LineageID)`; `payload = json.Marshal(status)`.
5. Subtest `v9 whole envelope`: `schema = compileWholeNativeStatusSchema(t, "status-v9.schema.json")`;
   `validatePublishedReviewSchema(t, schema, payload)`. Then nested subtests named `<reason>/<mutation>` for `reason`
   in order `correction_request_unavailable`, `reviewCorrectionContextBudgetCode` (`correction_context_budget_exceeded`)
   and `mutation` in order `absent`, `wrong reason`, `non-stop`, `extra`, `wrong operation`, `missing detail`, `blank
   detail`, `multiline`, `authorization` (18 subtests). Each: lenient-decode `payload` into a fresh `map[string]any`
   `doc`; `tr = doc["next_transition"]` (a map); set `tr["reason_code"] = reason`; `c = tr["continuation"]` (a map; it
   must exist in the payload); apply the mutation:
   - `absent`: delete `tr["continuation"]`.
   - `wrong reason`: `tr["reason_code"] = "manual_intervention_required"`.
   - `non-stop`: `tr["kind"] = "execute"`.
   - `extra`: `c["stale_assets"] = []` (empty JSON array).
   - `wrong operation`: `c["operation"] = "sync"`.
   - `missing detail`: delete `c["detail"]`.
   - `blank detail`: `c["detail"] = "  "` (two spaces).
   - `multiline`: `c["command"] = c["command"] + "\n"`.
   - `authorization`: `c["command"] = c["command"] + " --maintainer-authorization invented"`.

   Then `err = schema.Validate(doc)` (the map itself): for `absent`, Fatal on `err`; for every other mutation, Fatal
   `invalid continuation accepted` when `err == nil`.
6. After the subtest, in the parent: `status.NextTransition` non-nil, `Kind == stop`, `ReasonCode ==
   "correction_request_unavailable"` (Fatal `next_transition = …, want correction_request_unavailable stop`).
7. `eligibility = RT.InspectCompactPristineAbandonment(ctx, repo, started.LineageID)`: no error and `Eligible`.
8. `continuation = status.NextTransition.Continuation`: non-nil, `Operation == "abandon"`, `Detail` contains
   `--maintainer-authorization` (Fatal `eligible stop must offer authorization-aware manual release, got …`).
9. `status.Forecast` non-nil, `Horizon == terminal`, exactly 1 step with `ReasonCode ==
   "correction_request_unavailable"`, and `status.ValidationRequest == nil`.
10. `status.Repair.Status == unsupported`, `status.Repair.Candidate == nil`, `status.Disposition == nil`.
11. `after = load`: `after.Revision == before.Revision` (Fatal `read-only STATUS moved the authority from … to …`).

---

## File 4: `review_correction_stop_routing_test.go` (2 tests from review_correction_request_unavailable; package seams)

"Stop fixture (lineage, root)" = `status := ReviewTargetStatusResult{Applicability: current_target, TargetIdentity:
"sha256:" + 64×"b", Authority: &ReviewTargetStatusAuthority{LineageID: lineage, Revision: "sha256:" + 64×"a", State:
correction_required}}` and then `status.repositoryRoot = root`.

### Test: `TestCorrectionRequiredStopNamesOnlyAnUnbuildableRequest` (parallel; no HOME)

Pins: only an artifact error wrapping `ErrCorrectionPlanRequestUnbuildable` becomes `correction_request_unavailable`;
any other missing request, with or without an accepted forecast, stays `corrupted_or_unverifiable_authority`; both are
terminal.

`t.Parallel()`. `unbuildable = fmt.Errorf("build: %w", RT.ErrCorrectionPlanRequestUnbuildable)`. Outer loop
`forecasted` in `false, true`; inner rows (subtest name `fmt.Sprintf("%s forecasted=%v", name, forecasted)`, 6 total,
in the order rows × outer: `unbuildable request forecasted=false`, `authority refusal forecasted=false`, `no recorded
cause forecasted=false`, then the three with `=true`):

| name | err | want |
|---|---|---|
| `unbuildable request` | `unbuildable` | `correction_request_unavailable` |
| `authority refusal` | `errors.New("correction plan request findings are not satisfied by admitted compact authority")` | `corrupted_or_unverifiable_authority` |
| `no recorded cause` | `nil` | `corrupted_or_unverifiable_authority` |

Each: stop fixture (`correction-request-split`, `/review-next-transition-repo`); `got = newReviewNextTransition(status,
nil, nil, err, reviewNextTransitionInput{CorrectionForecasted: forecasted})`; `got == reviewStopTransition(want)`
(whole-struct equality: no continuation, no other field); `newReviewForecast(got).Horizon == terminal`.

### Test: `TestUnavailableCorrectionReleaseRequiresEligibility` (no HOME; not parallel)

Pins: release eligibility is a read-only prediction: the manual release continuation appears only for an eligible
probe, never invents authorization, and never makes the lineage resumable.

Rows (subtest name = name): `unprobed or failed probe` (eligibility `nil`, want `false`), `ineligible`
(`&RT.CompactAbandonEligibility{}`, `false`), `eligible` (`&RT.CompactAbandonEligibility{Eligible: true}`, `true`).
Each: stop fixture (`release-prediction`, `/review-release-repo`); `got = newReviewNextTransition(status, nil, nil,
RT.ErrCorrectionPlanRequestUnbuildable, reviewNextTransitionInput{CorrectionReleaseEligibility: eligibility})`.
`got.Kind == stop`, `got.ReasonCode == "correction_request_unavailable"`, `(got.Continuation != nil) == want`.
`newReviewForecast(got).Horizon == terminal` (Fatal `release must not make the frozen lineage resumable`). When
`want`: `Continuation.Operation == "abandon"` and `Continuation.Command` does **not** contain
`--maintainer-authorization`.

---

## File 5: `review_correction_frozen_scope_e2e_test.go` (4 tests from review_correction_untracked_binding)

### Tests: `TestWorkspaceCorrectionKeepsFrozenEmptyUntrackedExclusion` and `TestWorkspaceOverlayCorrectionKeepsFrozenEmptyUntrackedExclusion`

Both call one local helper (name free; original `testWorkspaceCorrectionKeepsFrozenEmptyUntrackedExclusion(t, kind
RT.TargetKind)`) with `kind = current-changes` and `kind = base-workspace-overlay` respectively. Pins: a workspace
(or overlay) review that explicitly excluded every untracked path keeps that empty exclusion, its projection and its
base through correction planning and correction, and offers targeted validation bound to the corrected candidate.

1. `reviewEnabledHome`; `repo`; `lineage = "frozen-empty-untracked-6225"`; `candidate = "candidate.go"`; `excluded =
   "local-only.txt"`; `baseTree = trim(git rev-parse HEAD^{tree})`; `bound = ["--agent=claude-code", "--lineage=" +
   lineage]`.
2. Overlay only: `baseCommit = trim(git rev-parse HEAD)`; append `"--base-ref=" + baseCommit, "--workspace-overlay"` to
   `bound`; `writeReviewStartCandidate(candidate, "package candidate\n\nfunc value() int { return 0 }\n", 0o644)` (new);
   `git commit -qm "advance past the overlay base"`.
3. `writeReviewStartCandidate(candidate, "package candidate\n\nfunc value() int { return 1 }\n", 0o644)` (new for
   current-changes, known for overlay); `writeUndeclaredWorkspaceFile(excluded, "unrelated workspace file\n", 0o644)`.
4. Local "run(args) []byte": Run `args` (Fatal `review <q args>: <err>\n<output>`), return stdout.
5. `(digest, paths) = intendedUntrackedSelection(t, intendedUntrackedStatus(t, repo, bound...))`: `paths ==
   ["local-only.txt"]` exactly (Fatal `eligible untracked paths = …, want only …`).
6. `exclusion = ["--untracked-scope=exclude", "--expected-untracked-inventory=" + digest]`; `ready =
   intendedUntrackedStatus(t, repo, bound + exclusion...)`: `NextTransition.Execute.Operation == "review.start"`
   (Fatal `explicit exclusion did not yield START: …`).
7. `startArgs = invocationArgs(t, ready.NextTransition.Execute.Command)`; `started =
   decodeNegotiatedReviewStart(t, runReviewStartFollowingConsent(t, startArgs[1:]))` (drop the leading `start`);
   `manifest = startedChangedPathManifest(t, started)`; `frozenTarget = ready.TargetIdentity`. All of these, else
   Fatal: `started.LineageID == lineage`, `started.Projection == workspace`, `ready.Projection.Kind == kind`,
   `started.BaseTree == baseTree`, `started.State == reviewing`, `started.RepositoryContext` non-nil with
   `TargetIdentity == frozenTarget`, `len(manifest) == 1`, `manifest[0].Path == "candidate.go"`,
   `manifest[0].IntendedUntracked == false`.
8. Local "collect(status, reason) []ReviewTransitionInput": `NextTransition` non-nil, `Kind == collect`, `ReasonCode
   == reason`, `Collect` non-nil with at least one input (Fatal `STATUS transition = …, want collect/<reason>`);
   returns the inputs.
9. `facade = ReviewFacadeStartResult{LineageID: started.LineageID, TargetIdentity: frozenTarget, SelectedLenses:
   started.SelectedLenses}`; for each order: `captureCLIReviewerResultWithFindings(t, repo, facade, order, findings,
   &bytes.Buffer{})` with `findings = []` except order 0: `[{ID: "R3-001", Location: "candidate.go:3", Severity:
   "CRITICAL", Claim: "candidate is wrong", ProofRefs: ["candidate.go:3 changed hunk"], det, intro}]`.
10. `closure = corroborateRefuterClaimsForTest(t, repo, lineage)`; `continuation = closure.StatusContinuation`. Fatal
    `expected correction_required with a bound STATUS continuation: …` unless `closure.LineageID == lineage`,
    `closure.State == correction_required`, `continuation` non-nil, `continuation.Operation == "review.status"`,
    `continuation.Binding.TargetIdentity == frozenTarget`.
11. Overlay only: `args = reviewTransitionArgumentMap(continuation.Arguments)`: no error, `args["base-ref"] ==
    baseTree` (the base **tree**, not the commit) and `args["workspace-overlay"] == "true"`.
12. `statusArgs = [strings.TrimPrefix(continuation.Operation, "review.")]` (= `status`) followed by every argument's
    `Token` in order. Local "boundStatus(phase)": strict decode `run(statusArgs)`; `Validate()` nil; Fatal `<phase>:
    bound STATUS changed the <kind> workspace projection with base …` unless `Projection.Kind == kind`,
    `Projection.Projection == workspace`, `Projection.BaseTree == baseTree`; Log the transition when non-nil.
13. `planStatus = boundStatus("before correction")`: `Authority` non-nil, `LineageID == lineage`, `State ==
    correction_required`, `planStatus.TargetIdentity == frozenTarget`, `Authority.Revision ==
    continuation.Binding.Revision`. `plan = collect(planStatus, "correction_plan_required")[0]`.
14. `planArgs = reviewTransitionInputTokens(t, repo, plan) + ["--correction-lines=2"]`; strict decode `run(
    ["capture-correction-plan"] + planArgs)` into `reviewCorrectionPlanCaptureResult` `forecast`: `LineageID ==
    lineage`, `TargetIdentity == frozenTarget`, `CorrectionLines == 2`.
15. `writeReviewStartCandidate(candidate, "package candidate\n\nfunc value() int { return 2 }\n", 0o644)` (known).
16. `corrected = boundStatus("after correction")`: `Authority` non-nil, `LineageID == lineage`, `State ==
    correction_required`, `Authority.Revision == forecast.StoreRevision`, `AuthorityTargetIdentity == frozenTarget`,
    `len(Projection.IntendedUntracked) == 0`, `Projection.Paths == ["candidate.go"]` (length 1). Then
    `corrected.EligibleUntrackedInventory == digest`.
17. `validation = collect(corrected, "targeted_validation_required")[0]`; `args =
    reviewTransitionArgumentMap(validation.Arguments)`: no error, `validation.CaptureOperation ==
    "review.capture-validation"`, `validation.ValidationRequest` non-nil, `args["lineage"] == lineage`,
    `args["target"] == validation.ValidationRequest.CorrectionTargetIdentity`, and `args["target"] != frozenTarget`.

### Test: `TestNegotiatedStatusPreservesUntrackedBindingThroughCorrectionLineage`

Pins (#3849): a `correction_required` lineage frozen with an explicit intended-untracked selection keeps routing on a
plain bound STATUS that names no untracked flags, bound to the authority's own target, instead of demanding a new
declaration.

1. `reviewEnabledHome`; `repo`; `lineage = "correction-untracked-binding-3849"`; `writeReviewStartCandidate("candidate.go",
   "package candidate\n\nfunc value() int { return 1 }\n", 0o644)` (new); `writeUndeclaredWorkspaceFile("notes.txt",
   "untracked but explicitly selected\n", 0o644)`.
2. Inventory digest; legacy START `["--cwd", repo, "--lineage", lineage, "--untracked-scope=select",
   "--expected-untracked-inventory=" + digest, "--intended-untracked", "notes.txt"]`; `len(SelectedLenses) == 1`
   (Fatal `started lenses = …, want exactly one selected lens`).
3. `captureCLIReviewerResultWithFindings(t, repo, started, 0, [severe finding at candidate.go:1 with claim
   "candidate exposes the wrong behavior"], &bytes.Buffer{})`; `captureCorrectionPlanFromCurrentStatus(t, repo,
   lineage, 1)`.
4. Store `lineage`; load: `InitialSnapshot.IntendedUntracked == ["notes.txt"]` (Fatal `fixture did not freeze the
   declared untracked selection: …`).
5. `status = negotiatedReviewStatusForLineage(t, repo, lineage)`: `NextTransition` non-nil (Fatal `correction lineage
   STATUS produced no next transition`); Fatal `correction lineage dead-ended into a fresh intended-untracked
   declaration: …` when `Kind == collect` and `ReasonCode == "intended_untracked_selection_required"`; `ReasonCode ==
   "corrected_candidate_unavailable"` (literal); `status.TargetIdentity == record.State.CurrentSnapshot.Identity`. When
   `NextTransition.Collect` is non-nil, every argument named `target_identity` in every input has `Value ==
   CurrentSnapshot.Identity`.

### Test: `TestSelectorlessStatusPreservesIntendedUntrackedBindingBeforeCorrectionPlan`

Pins (#4435): the selectorless STATUS continuation published by the final reviewer capture keeps the frozen selection
(no untracked flags leak into it) and offers the correction plan bound to the authority; losing a selected path is
real drift.

1. `reviewEnabledHome`; `repo`; `lineage = "correction-untracked-selectorless-status-4435"`; `candidate.go` as above
   (new); undeclared `notes.txt` = `untracked but explicitly selected\n` and `local-only.txt` = `eligible but
   deliberately unselected\n` (0o644).
2. Inventory digest; legacy START selecting `notes.txt` only (same argv shape as the previous test); exactly one lens.
3. `captureCLIReviewerResultWithFindings(t, repo, started, 0, [severe finding at candidate.go:1, claim "candidate
   exposes the wrong behavior"], &closureOutput)`; strict decode `closureOutput` into `reviewLastEventClosureResult`:
   `Schema == "lsh.review-last-event-closure/v1"`, `Operation == "review/capture-result"`, `LineageID == lineage`,
   `State == correction_required`. `StatusContinuation` non-nil (Fatal `… lacks status_continuation: <output>`),
   `Operation == "review.status"`. No argument `Token` equals, or starts with `<flag>=`, any of
   `--untracked-scope`, `--expected-untracked-inventory`, `--intended-untracked`.
4. Store `lineage`; load `record`. `statusArgs = ["status"] + every continuation token`. Run them (Fatal `run
   selectorless status continuation unchanged: …`); strict decode (no `Validate`). `Authority` non-nil, `LineageID ==
   lineage`, `State == correction_required`; `NextTransition` collect / `correction_plan_required` with
   `CorrectionRequest` non-nil. With `request = CorrectionRequest`: `status.TargetIdentity` and
   `request.TargetIdentity` both equal `record.State.CurrentSnapshot.Identity`; `status.Authority.Revision ==
   record.Revision`; `request.ExpectedRevision == record.State.CapturePhaseRevision`; `request.LineageID == lineage`.
5. `os.Remove(<repo>/notes.txt)`; Run the same `statusArgs` again (must succeed); strict decode: `NextTransition`
   non-nil, `Kind == collect`, `ReasonCode == "intended_untracked_selection_required"`.

---

## File 6: `review_correction_handle_probe_e2e_test.go` (1 test from review_correction_context_convergence)

### Test: `TestCorrectionPhaseRepositoryContextStaysExecutable`

Pins (#2541): after the correction moves the authority revision, every correction-phase STATUS publishes a
repository context bound to the corrected target (not the pre-correction or an unrelated target), and executing the
provider-issued tokens never yields `binding is invalid`. It is a bounded probe of up to 8 hops.

1. `reviewEnabledHome`; `sessionRoot = initReviewCLIRepo`; `repo = initReviewCLIRepo`; `nestedB =
   <repo>/nested/requested` (`os.MkdirAll` 0o755, stays empty and untracked); `t.Chdir(sessionRoot)` (the host process
   sits in an unrelated repo).
2. Write `alpha.go` = `package candidate\n\nfunc Alpha() int { return 1 }\n` and `beta.go` = `package candidate\n\nfunc
   Beta() int { return 2 }\n` (0o644); `os.Chmod(alpha.go, 0o755)`; `git add alpha.go beta.go`.
3. `startSnapshot = RT.SnapshotBuilder{Repo: repo}.Build(ctx, RT.Target{Kind: current-changes, Projection: staged,
   IntendedUntracked: []string{}})`. Run `["start", "--contract", V2, "--cwd", nestedB, "--lineage", "probe-2541",
   "--projection", "staged", "--target", startSnapshot.Identity]` (Fatal `start: <err>\n<output>`); `started =
   decodeNegotiatedReviewStart`. (Observed: high risk, four lenses.)
4. Result files (`alpha.go`) with the convention's values except `EvidenceClass: "deterministic"`,
   `CausalDisposition: "introduced"` given as string literals (same values); capture with `captureReviewCLIResultFiles(t,
   repo, …)` (Fatal `capture results: …`). `captureCorrectionPlanFromCurrentStatus(t, nestedB, started.LineageID, 2)`.
5. `reviewNegotiatedTransition(t, nestedB, "--lineage", started.LineageID, "--projection", "staged")` (result only
   logged; observed `stop` / `corrected_candidate_unavailable`).
6. Write `alpha.go` = `package candidate\n\nfunc Alpha() int { return 10 }\n` (0o644); `git add alpha.go`.
7. For `hop` in `1 … 8`:
   1. Run `["status", "--cwd", nestedB, "--contract", V2, "--agent", "claude-code", "--next-transition", "--lineage",
      started.LineageID, "--projection", "staged"]` (Fatal `status hop <n>: <err>`); strict decode into `parsed`.
   2. Fatal `hop <n>: correction STATUS context target = …` unless `parsed.RepositoryContext` and
      `parsed.ValidationRequest` are non-nil and `RepositoryContext.TargetIdentity ==
      ValidationRequest.CorrectionTargetIdentity`.
   3. Copy `parsed` with a copied `RepositoryContext` whose `TargetIdentity = reviewAuthorityTargetIdentity(parsed)`:
      its `Validate()` must fail (Fatal `hop <n>: STATUS accepted pre-correction repository context target`). Copy
      again with `TargetIdentity = "sha256:" + 64×"f"`: `Validate()` must fail (Fatal `… unrelated repository context
      target`). Do not mutate `parsed`'s own context (copy the struct it points to).
   4. `transition = parsed.NextTransition` non-nil (Fatal `hop <n>: no transition`).
   5. When `Kind == "collect"` and `ReasonCode == "targeted_validation_required"`: `Collect.Inputs` non-empty; tokens of
      input 0 = each argument's `Token`, or `"--" + Name + "=" + Value` when the token is empty. Run
      `["inspect-candidate"] + tokens + ["--operation", "name-status"]`. Fatal `REPRODUCED at hop <n>: …` when stdout
      or `fmt.Sprint(err)` contains `binding is invalid`. Otherwise **return** (pass), whether the run failed or not
      (Log either way).
   6. Else when `Kind != "execute"`: return (pass).
   7. Else: tokens = every `Execute.Arguments[i].Token`; verb = `strings.TrimPrefix(Execute.Operation, "review.")`; Run
      `[verb] + tokens`. When it fails or stdout contains `binding is invalid`: Fatal `REPRODUCED: exact transition
      rejected its own repository-context binding at hop <n>: …` when `stdout + fmt.Sprint(err)` contains `binding is
      invalid`, otherwise return. On success continue with the next hop.

   Observed today: hop 1 is `collect` / `targeted_validation_required`; its tokens include `--agent=claude-code` and
   `--execute=true`, which `inspect-candidate` does not define, so the run fails with `flag provided but not defined:
   -agent` and the test returns, passing. The step-2 and step-3 checks on hop 1 are therefore the assertions that
   actually bite; keep the probe shape exactly (do not "fix" the token list).

---

## File 7: `review_successor_selection_e2e_test.go` (5 tests from review_recover_selector_replay)

Local helper (name free; original `escalatedSelectionReplayFixture(t, lineage) (string, RT.CompactRecord)`): `repo`;
write `tracked.txt` = `base\none\ntwo\nthree\nfour\n`; write `notes-a.txt` and `notes-b.txt` = `untracked but
explicitly eligible\n` (plain `os.WriteFile`, untracked); inventory digest; legacy START `["--cwd", repo, "--lineage",
lineage, "--untracked-scope=select", "--expected-untracked-inventory=" + digest, "--intended-untracked",
"notes-a.txt"]`; `escalateReviewForRecovery(t, repo, started)` (File 2 item 2); store `lineage`; load; Fatal `fixture
did not reach an escalated authority declaring only notes-a.txt: …` unless `State.State == escalated` and
`len(InitialSnapshot.IntendedUntracked) == 1`. Return `(repo, record)`.

"Corrected" = write `tracked.txt` = `base\none\ntwo\nthree\ncorrected\n`. "Complete target" = `Build(ctx,
RT.Target{Kind: current-changes, Projection: workspace, IntendedUntracked: ["notes-a.txt", "notes-b.txt"]})`.
"Tracked-only target" = the same with `IntendedUntracked: []string{}`. "Recover base argv (successor, reason,
authorization)" = `["--cwd", repo, "--predecessor-lineage", predecessor.State.LineageID,
"--expected-predecessor-revision", predecessor.Revision, "--successor-lineage", successor, "--disposition",
"escalated", "--reason", reason, "--actor", "maintainer", "--maintainer-authorization", authorization]`.

### Test: `TestRecoveryTransitionReplaysAuthorizedUntrackedSelection`

Pins (#1972): STATUS accepts a recovery-time selection that diverges from the predecessor's frozen one, authorizes
recovery for the selection-derived target, renders the selection as `selector_arguments`, and the rendered RECOVER
command creates the successor for that same target.

1. `reviewEnabledHome`; fixture `recover-1972`; corrected; inventory digest. `selection = ["--untracked-scope=select",
   "--intended-untracked", "notes-a.txt", "--intended-untracked", "notes-b.txt", "--expected-untracked-inventory",
   digest]`.
2. `probe = selectorTransitionStatus(t, repo, ["--lineage", predecessor.State.LineageID] + selection...)`: `Action ==
   recover`, `ActionDisposition == escalated`, `Authority` non-nil.
3. `successor = "successor-1972"`, `actor = "maintainer"`, `reason = "recover the complete authorized candidate"`.
   `authorization` = hand-built lines `lsh.review-recovery-authorization/v1`, `predecessor_lineage=<lineage>`,
   `predecessor_revision=<probe.Authority.Revision>`, `target_identity=<probe.TargetIdentity>`,
   `successor_lineage=successor-1972`, `actor=maintainer`, `reason=recover the complete authorized candidate`, joined
   by `\n`.
4. `status = selectorTransitionStatus(t, repo, ["--lineage", lineage] + selection + ["--recovery-successor-lineage",
   successor, "--recovery-reason", reason, "--recovery-actor", actor, "--recovery-authorization", authorization]...)`:
   `NextTransition` and `Execute` non-nil, `Execute.Operation == "review.recover"`, `ReasonCode ==
   "recovery_authorized"`.
5. `executeSelectorTransition(t, repo, status)`.
6. `selectors = status.NextTransition.Execute.SelectorArguments`: non-nil and non-empty, and deep-equal to
   `[{Name: "untracked-scope", Value: "select"}, {Name: "expected-untracked-inventory", Value: digest}, {Name:
   "intended-untracked", Value: "notes-a.txt"}, {Name: "intended-untracked", Value: "notes-b.txt"}]` (`Token` empty in
   every element).
7. Store `successor-1972`; load: `InitialSnapshot.Identity == probe.TargetIdentity`; `InitialSnapshot.IntendedUntracked`
   joined with `,` == `notes-a.txt,notes-b.txt`.

### Test: `TestRecoveryArgumentsReplayUntrackedSelection` (parallel; no HOME)

Pins the rendering seam `reviewTransitionSelector.recoveryArguments`. `t.Parallel()`.
1. `selector = reviewTransitionSelector{Recovery: &RT.Target{Kind: current-changes, Projection: workspace,
   IntendedUntracked: ["notes-a.txt", "notes-b.txt"]}}`; scope `{Intended: ["notes-a.txt", "notes-b.txt"], Digest:
   "sha256:0123", Declared: true}` → representable, arguments deep-equal `[{untracked-scope, select},
   {expected-untracked-inventory, sha256:0123}, {intended-untracked, notes-a.txt}, {intended-untracked, notes-b.txt}]`
   (Name, Value).
2. `exclude = {Recovery: &RT.Target{Kind: current-changes, Projection: workspace}}` (nil intended) with scope
   `{Digest: "sha256:0123", Declared: true}` → representable, arguments deep-equal `[{untracked-scope, exclude},
   {expected-untracked-inventory, sha256:0123}]`.
3. `inherited` (same target as `exclude`) with the zero scope → representable and zero arguments.
4. `selector` (step 1) with scope `{Intended: ["notes-a.txt"], Declared: true}` (no digest) → **not** representable
   (Fatal `declared selection without an inventory digest was rendered`).

### Test: `TestReviewRecoverAcceptsDeclaredUntrackedSelection`

`reviewEnabledHome`; fixture `recover-1972-flags`; corrected; inventory digest; complete target; `authorization =
reviewRecoveryAuthorization(lineage, predecessor.Revision, complete.Identity, "maintainer", "recover the complete
authorized candidate")`. Recover base argv (`recover-1972-flags-successor`, `recover the complete authorized
candidate`, authorization) + `["--untracked-scope=select", "--expected-untracked-inventory=" + digest,
"--intended-untracked", "notes-a.txt", "--intended-untracked", "notes-b.txt"]` into a buffer must succeed (Fatal
`recovery with the declared selection was refused: …`). Store `recover-1972-flags-successor`; load:
`InitialSnapshot.Identity == complete.Identity` and intended joined == `notes-a.txt,notes-b.txt`.

### Test: `TestReviewRecoverExcludeSelectionOverridesInheritance`

`reviewEnabledHome`; fixture `recover-1972-exclude`; corrected; digest; tracked-only target; `authorization =
reviewRecoveryAuthorization(lineage, predecessor.Revision, trackedOnly.Identity, "maintainer", "recover the
tracked-only candidate")`. Recover base argv (`recover-1972-exclude-successor`, `recover the tracked-only candidate`,
authorization) + `["--untracked-scope=exclude", "--expected-untracked-inventory=" + digest]` to `io.Discard` must
succeed. Load the successor: `InitialSnapshot.Identity == trackedOnly.Identity` and no intended-untracked paths.

### Test: `TestReviewRecoverDivergentSelectionStillRefused`

`reviewEnabledHome`; fixture `recover-1972-divergent`; corrected; digest; complete target; authorization for
`complete.Identity` with reason `recover the complete authorized candidate`. Recover base argv
(`recover-1972-divergent-successor`, same reason, authorization) + `["--untracked-scope=select",
"--expected-untracked-inventory=" + digest, "--intended-untracked", "notes-a.txt"]` to `io.Discard` must **fail**
(Fatal `recovery whose declared selection diverges from the authorized target was admitted`). The original then
opens store `recover-1972-divergent-successor` and, only when that succeeds, requires `os.Stat(<repo>/.git)` to
succeed; this follow-up check is vacuous. Keep it, or replace it with "successor absent
`recover-1972-divergent-successor`" (a strictly stronger check that passes today); do not drop the refusal check.

---

## File 8: `review_successor_self_binding_e2e_test.go` (7 tests from review_recover_self_derivation)

"Self-derived recover (S, disposition)" = Recover `["--cwd", repo, "--predecessor-lineage",
predecessor.State.LineageID, "--expected-predecessor-revision", predecessor.Revision, "--successor-lineage", S,
"--disposition", disposition]` (no `--actor`, `--reason` or `--maintainer-authorization`).

### Test: `TestReviewRecoverSelfDerivesBindingForInvalidatedPredecessor`

Pins: recovery of an invalidated predecessor with no actor, reason or authorization succeeds and records a Git-derived
actor and the closed machine reason.
`reviewEnabledHome`; `(repo, predecessor) = invalidatedRecoverySelfDerivationPredecessor(t, "self-derive-invalidated")`;
`git config user.name "Ada Lovelace"`; `git config user.email ada@example.com`. Self-derived recover
(`self-derive-invalidated-successor`, `invalidated`) into a buffer: no error (Fatal `self-derived invalidated recovery
rejected: …`); lenient-decode stdout into `ReviewRecoverResult` (Fatal `decode recover result: …`). Store the
successor; load: `State.Recovery` non-nil with `Actor == "Ada Lovelace <ada@example.com>"`; `Recovery.Reason ==
"self-recovery: invalidated authority, fresh successor lineage required"`.

### Test: `TestReviewRecoverSelfDerivedBindingFallsBackToEnvActor`

`reviewEnabledHome`; invalidated predecessor `self-derive-env-actor`; `git config --unset user.name`; `git config
--unset user.email`; `t.Setenv("GIT_CONFIG_NOSYSTEM", "1")`, `t.Setenv("GIT_CONFIG_GLOBAL", <t.TempDir()>/unused-gitconfig)`
(a path that does not exist), `t.Setenv("GIT_AUTHOR_EMAIL", "author@example.com")`, `t.Setenv("GIT_COMMITTER_EMAIL",
"")`. Self-derived recover (`self-derive-env-actor-successor`, `invalidated`) to `io.Discard` succeeds; the successor's
`Recovery` is non-nil with `Actor == "author@example.com"`.

### Test: `TestReviewRecoverSelfDerivationExplicitWrongBindingStillRefuses`

`reviewEnabledHome`; `(repo, baseRef, predecessor) = escalatedCurrentChangesRecoveryFixture(t,
"self-derive-wrong-binding")`. Recover `["--cwd", repo, "--predecessor-lineage", …, "--expected-predecessor-revision",
predecessor.Revision, "--successor-lineage", "self-derive-wrong-binding-successor", "--disposition", "escalated",
"--base-ref", baseRef, "--committed-only", "--actor", "maintainer", "--reason", "manual recovery",
"--maintainer-authorization", "not the exact binding"]` to `io.Discard` must fail (Fatal `explicit wrong
maintainer-authorization was silently accepted by self-derivation`). Successor absent
`self-derive-wrong-binding-successor`.

### Test: `TestReviewRecoverSelfDerivationCorruptedAuthorityStillRefuses`

`reviewEnabledHome`; invalidated predecessor `self-derive-corrupted`; store the predecessor lineage;
`os.WriteFile(store.StatePath(), "{not valid json", 0o644)`. Self-derived recover (`self-derive-corrupted-successor`,
`invalidated`) must fail; successor absent.

### Test: `TestReviewRecoverSelfDerivationActiveAttemptNeverAutoResets`

`reviewEnabledHome`; `repo`; `lineage = "self-derive-active-attempt"`; `writeReviewStartCandidate("docs/active-attempt.md",
"# active attempt\n\nplain prose, no executable content.\n", 0o644)` (new); `runLegacyFacadeStartForTest(t, ["--cwd",
repo, "--lineage", lineage], io.Discard)`; store; load: `State.State == reviewing` (Fatal `predecessor fixture is not
an ACTIVE attempt: …`). Self-derived recover (`self-derive-active-attempt-successor`, `invalidated`) must fail
(Fatal `self-derivation auto-reset an ACTIVE attempt`); successor absent.

### Test: `TestReviewRecoverSelfDerivationFailedCriteriaEscalationNeverAutoRecovers`

`reviewEnabledHome`; `(repo, _, predecessor) = escalatedCurrentChangesRecoveryFixture(t, "self-derive-failed-criteria")`.
Self-derived recover (`self-derive-failed-criteria-successor`, `escalated`) must fail; successor absent.

### Test: `TestReviewRecoverSelfDerivationNoDriftElectiveResetStillRefuses`

`reviewEnabledHome`; `(repo, predecessor) = approvedWorkspaceOverlayRecoveryPredecessor(t, "self-derive-no-drift")`.
Self-derived recover (`self-derive-no-drift-successor`, `scope_changed`): `err != nil` and `err.Error() == "recovery
scope has not changed"` exactly (Fatal `no-drift elective reset error = …`). Successor absent.

---

## File 9: `review_successor_route_e2e_test.go` (6 tests)

Local helpers (names free) from review_recovery_collect_binding:
- `recoveryCollectBindingFixture(t, lineage) (repo string, selectors []string, bound map[string]string, authorization
  string)`:
  1. `repo`; write `tracked.txt` = `base\none\ntwo\nthree\nfour\n`; `writeUndeclaredWorkspaceFile` `notes-a.txt` and
     `notes-b.txt` = `untracked but explicitly selected\n` (0o644). Inventory digest. `selected = Build(ctx,
     RT.Target{Kind: current-changes, Projection: workspace, IntendedUntracked: ["notes-a.txt", "notes-b.txt"]})`.
  2. Run `["start", "--contract", V2, "--cwd", repo, "--lineage", lineage, "--target", selected.Identity,
     "--projection", "workspace", "--untracked-scope=select", "--expected-untracked-inventory=" + digest,
     "--intended-untracked", "notes-a.txt", "--intended-untracked", "notes-b.txt"]` (on error
     `t.Fatal(negotiatedReviewStartFailure(err, output))`); `started = decodeNegotiatedReviewStart`.
  3. `escalateReviewForRecovery(t, repo, ReviewFacadeStartResult{LineageID: started.LineageID, TargetIdentity:
     started.RepositoryContext.TargetIdentity, SelectedLenses: started.SelectedLenses})`.
  4. Write `tracked.txt` = `base\none\ntwo\nthree\nfixed\nmore\n`. `selectors = ["--untracked-scope=exclude",
     "--expected-untracked-inventory=" + digest]`. Run `["status", "--cwd", repo, "--contract", V2, "--lineage",
     lineage, "--next-transition"] + selectors` (Fatal `STATUS: …`); strict decode; Fatal `STATUS transition = …`
     unless `NextTransition` non-nil, `Kind == execute`, `Execute` non-nil, `Execute.Operation == "review.recover"`.
  5. `binding = Execute.Binding`; `bound = {"lineage": binding.LineageID, "expected-revision": binding.Revision,
     "target": binding.TargetIdentity, "disposition": string(status.ActionDisposition)}`. Return `(repo, selectors,
     bound, authorization)` with `authorization` = lines `lsh.review-recovery-authorization/v1`,
     `predecessor_lineage=<bound lineage>`, `predecessor_revision=<bound expected-revision>`,
     `target_identity=<bound target>`, `actor=maintainer`, `reason=corrected candidate after escalation` joined by `\n`
     (no successor line; same as `reviewRecoveryAuthorization`).
- `recoverWithCollectBinding(repo string, bound map[string]string, successor, authorization string, selectors
  ...string) ([]byte, error)` (no `t`): Run `["recover", "--cwd", repo, "--predecessor-lineage", bound["lineage"],
  "--expected-predecessor-revision", bound["expected-revision"], "--successor-lineage", successor, "--disposition",
  bound["disposition"], "--actor", "maintainer", "--reason", "corrected candidate after escalation",
  "--maintainer-authorization", authorization] + selectors`; return stdout and the error.

### Test: `TestNegotiatedRecoverTransitionRunsVerbatimForStagedPredecessorAfterRebase` (from review_recover_convergence; **skips today**)

Pins (#2645 leg 1): when STATUS renders native recovery for an approved staged predecessor whose candidate was
committed and rebased across a disjoint parent advance, the authorized RECOVER command runs verbatim.
1. `reviewEnabledHome`; `repo`; `writeReviewStartCandidate("feature.md", "# feature\n\nstaged reviewed prose.\n",
   0o644)` (new); `git add feature.md`.
2. Legacy START `["--cwd", repo, "--projection", "staged", "--lineage", "staged-rebase-predecessor"]` (Fatal `start
   staged compact recovery fixture: …`); `seedHistoricalApprovalForLineage(t, repo, startResult.LineageID)`.
3. `git commit -qm "reviewed feature"`; `feature = trim(git rev-parse HEAD)`; `base = trim(git rev-parse HEAD~1)`;
   `git checkout -q <base>`; `writeReviewStartCandidate("unrelated.md", "# unrelated\n\ndisjoint mainline
   advance.\n", 0o644)` (new); `git add unrelated.md`; `git commit -qm "disjoint parent advance"`; `git cherry-pick
   <feature>`; `git checkout -q -B master HEAD`. `writeReviewStartCandidate("scratch-note.txt", "untracked noise\n",
   0o644)` (new, therefore staged by the helper).
4. Run `["status", "--cwd", repo, "--contract", V2, "--next-transition", "--lineage", startResult.LineageID]` (Fatal
   `post-rebase status: …`); strict decode; `NextTransition` non-nil. **When `status.Action != recover`:
   `t.Skipf("status routed the rebased staged candidate to %q/%q rather than recover; this leg pins only the
   rendered-recover contract", status.Action, transition.ReasonCode)`.** Today it routes to `start` /
   `fresh_target_ready` and skips here.
5. (Not reached today.) `Kind == execute`, `Execute` non-nil, `Operation == "review.recover"`. `bound` = lineage,
   revision and target from `Execute.Binding`; `authorization` = lines `lsh.review-recovery-authorization/v1`,
   `predecessor_lineage=…`, `predecessor_revision=…`, `target_identity=…`, `successor_lineage=staged-rebase-successor`,
   `actor=maintainer`, `reason=rebase across disjoint parent advance` joined by `\n`.
6. Run the STATUS argv of step 4 + `["--recovery-successor-lineage", "staged-rebase-successor", "--recovery-reason",
   "rebase across disjoint parent advance", "--recovery-actor", "maintainer", "--recovery-authorization",
   authorization]` (Fatal `authorized status: …`); strict decode: `NextTransition` execute, `Execute.Operation ==
   "review.recover"`, `ReasonCode == "recovery_authorized"`.
7. `arguments = ["recover", "--cwd", repo]` + every `Execute.Arguments[i].Token` (Fatal `recovery argument <q Name>
   carried no runnable token` on an empty token). Run (Fatal `STATUS rendered a recovery its own preflight refuses
   (#2645 rc.7 leg 1): …`); strict decode `ReviewRecoverResult`: `LineageID == "staged-rebase-successor"` and
   `Recovery.PredecessorLineageID == startResult.LineageID`.

### Test: `TestNegotiatedStatusOffersFreshStartForByteIdenticalHistoricalApprovedCandidate` (from review_recover_convergence)

Pins: a retained historical approval of the byte-identical candidate does not suppress a fresh atomic START under an
unused explicit lineage, and that START leaves the historical authority untouched.
1. `reviewEnabledHome`; `repo`; `writeReviewStartCandidate("feature.md", "# feature\n\nworkspace reviewed prose.\n",
   0o755)` (new); `historical = seedHistoricalApprovalForRepo(t, repo, "historical-byte-identical")`; `stateBefore =
   os.ReadFile(historical.Store.StatePath())`.
2. `successor = "explicit-unused-successor"`. Run `["status", "--cwd", repo, "--contract", V2, "--next-transition",
   "--lineage", successor]`; strict decode. `NextTransition` non-nil, `Kind == execute`, `Execute` non-nil,
   `Operation == "review.start"`, `ReasonCode == "fresh_target_ready"`. `Execute.Binding.LineageID == successor`,
   `Execute.Binding.TargetIdentity == status.TargetIdentity`, `startTransitionArgumentValue(t, status, "lineage") ==
   successor`.
3. `arguments = ["start", "--cwd", repo]` + each argument's `Token` (Fatal `START argument <q Name> carried no
   executable token` on an empty one), except the argument named `consent`, whose token is replaced by
   `--consent=granted`. Run (Fatal `run fresh START verbatim: …`); strict decode `ReviewIntegrationStartResult`:
   `Action == "created"`, `LineageID == successor`, `negotiatedStartTarget(result) == status.TargetIdentity`.
4. `os.ReadFile(historical.Store.StatePath())` equals `stateBefore` (Fatal `fresh atomic START changed historical
   approved authority`).

### Test: `TestReviewRecoverEscalatedBaseDiffKeepsPredecessorBase` (from review_recover_predecessor_base)

Pins (#5038, #5420): an escalated base-diff predecessor whose correction was committed over an unchanged base recovers
into a base-diff successor over the same base tree, whether or not the caller names the base.

Rows (subtest name = name; `reviewEnabledHome` inside each subtest):

| name | extra recover args |
|---|---|
| `base commit selector` | `["--base-ref", base, "--committed-only"]` |
| `no base selector` | none |

Each subtest:
1. `reviewEnabledHome`; `repo`; `base = trim(git rev-parse HEAD)`; write `tracked.txt` = `candidate\n`; `git add --
   tracked.txt`; `git commit -m candidate`.
2. `lineage = "recover-5038-" + name with spaces replaced by "-"` (`recover-5038-base-commit-selector`,
   `recover-5038-no-base-selector`); `predecessor = escalatedBaseDiffRecoveryFixture(t, repo, lineage, base)`.
3. Write `tracked.txt` = `corrected after escalation\n`; `git commit -am correction`.
4. `successor = lineage + "-successor"`; `identity = reviewRecoverBaseDiffSuccessorIdentity(t, repo, base)`;
   `authorization = reviewRecoveryAuthorization(predecessor.State.LineageID, predecessor.Revision, identity,
   "maintainer", "corrected candidate")`.
5. Recover `["--cwd", repo, "--predecessor-lineage", predecessor.State.LineageID, "--expected-predecessor-revision",
   predecessor.Revision, "--successor-lineage", successor, "--disposition", "escalated", "--reason", "corrected
   candidate", "--actor", "maintainer", "--maintainer-authorization", authorization] + extra` into a buffer (Fatal
   `recover over the unchanged predecessor base refused: …`); lenient-decode into `ReviewRecoverResult`.
6. Store `successor` (error ignored); load: `InitialSnapshot.Kind == base-diff`, `InitialSnapshot.BaseTree ==
   predecessor.State.InitialSnapshot.BaseTree`, `InitialSnapshot.Identity == identity`.

### Test: `TestRecoveryCollectBindingRunsRecoverWithTheSelectorsStatusUsed` (from review_recovery_collect_binding)

`reviewEnabledHome`; `(repo, selectors, bound, authorization) = recoveryCollectBindingFixture(t,
"collect-binding-converges")`; `payload, err = recoverWithCollectBinding(repo, bound, "collect-bound-successor",
authorization, selectors...)`: no error (Fatal `recover refused the explicit binding assembled from STATUS: …`); strict
decode into `ReviewRecoverResult`: `LineageID == "collect-bound-successor"`, `TargetIdentity == bound["target"]`,
`State == reviewing`.

### Test: `TestRecoveryCollectBindingRefusalNamesARunnableRecover` (from review_recovery_collect_binding)

Pins (#3099/#2910): the same binding handed to a recover without the selectors is refused, and the refusal names a
recover that runs (relative to the repo) without publishing the repository path.
1. `reviewEnabledHome`; fixture `collect-binding-refused`; `recoverWithCollectBinding(repo, bound,
   "collect-refused-successor", authorization)` (no selectors) must fail (Fatal `recover accepted a binding over a
   target it did not derive: …`).
2. `message = err.Error()`; `(_, continuation, named) = strings.Cut(message, "re-run: ")`. Fatal `refusal names no
   runnable recover: …` unless `named`, `continuation` starts with `lsh review recover ` and `message` contains
   `key=value`. Fatal `refusal published the repository path: …` when `message` contains `repo`.
3. Change the working directory to `repo` (restore afterwards; `t.Chdir(repo)` is fine). `fields =
   strings.Fields(continuation)`; Run `fields[2:]` (from `recover` on) (Fatal `printed continuation <q> refused: …`);
   strict decode `ReviewRecoverResult`: `LineageID == "collect-refused-successor"`, `State == reviewing`,
   `Recovery.PredecessorLineageID == bound["lineage"]`.

### Test: `TestReviewInvalidateRefusalIsIdempotentForApprovedLineage` (from review_invalidate)

Pins: invalidating an approved lineage is refused as a pure function of the request: two identical calls give
identical errors and identical stdout.
1. `reviewEnabledHome`; `repo`; `writeReviewStartCandidate("approved.md", "approved\n", 0o644)` (new); `historical =
   seedHistoricalCompatibilityApprovedCompactReceipt(t, repo, "invalidate-approved-replay", RT.Target{Kind:
   current-changes, Projection: workspace, IntendedUntracked: []string{}})`.
2. `args = ["invalidate", "--cwd", repo, "--lineage", historical.Record.State.LineageID, "--expected-revision",
   historical.Record.Revision, "--gate", "post-apply"]`. Run twice into `first` and `second` (errors captured, not
   Fatal). Fatal `CLI refusal replay changed: …` unless both errors are non-nil and their `Error()` strings are equal.
   Fatal `CLI replay output changed: …` unless `first.String() == second.String()`.

---

## Cross-file dependencies

Checked by compiling the package with the twelve originals replaced by an empty `package cli` file (`go test -c -o
/dev/null -gcflags=-e -overlay <map> ./internal/cli`). Every undefined name, with its users outside K17 (basenames
without `_test.go`; call counts in parentheses):

| Name and signature | Defined today in | Used outside K17 by | Used inside K17 by | New home |
|---|---|---|---|---|
| `captureCorrectionPlanFromCurrentStatus(t *testing.T, cwd, lineage string, correctionLines int)` | review_correction_plan_request | review_committed_correction (2; K18, not yet rewritten), review_context_e2e (1; K10, rewritten), review_process_temp_e2e (1; K14, rewritten), review_recover_transition_e2e (2; K13, rewritten), review_runtime_budget (1; K16, being rewritten; K16's spec keeps the call) | correction_untracked_binding, correction_context_convergence, recover_intended_untracked, recovery_target_kind (2) | File 1 |
| `readLegacyAuthorityTree(t *testing.T, root string) map[string][]byte` | review_invalidate | review_frozen_status_e2e (4; K14, rewritten), review_lens_context (8) and review_runtime_budget (14) (K16, being rewritten; K16's spec keeps the calls) | none | File 1 |
| `closeReviewLineageIntoCorrectionRequired(t *testing.T, repo, lineage string) string` | review_correction_plan_request | review_committed_base_diff_correction (1; K18) | correction_plan_request (2) | File 1 |
| `negotiatedReviewStatusForLineage(t *testing.T, repo, lineage string) ReviewTargetStatusResult` | review_correction_plan_request | review_committed_base_diff_correction (4; K18) | correction_plan_request (2), correction_request_unavailable, correction_untracked_binding | File 1 |
| `reviewTransitionInputTokens(t *testing.T, repo string, input ReviewTransitionInput) []string` | review_correction_plan_request | review_committed_base_diff_correction (2), review_committed_correction_explicit_bound (1), review_committed_correction_pinned_base (2) (all K18) | correction_plan_request, correction_untracked_binding | File 1 |
| `invalidatedRecoverySelfDerivationPredecessor(t *testing.T, lineage string) (string, reviewtransaction.CompactRecord)` | review_recover_self_derivation | review_recover_transition_e2e (3; K13, rewritten) | recover_self_derivation (3) | File 2 |

That is six shared names; keep them with the exact signatures (the K18 files compile against them unchanged until
K18 lands, and the rewritten K10, K13, K14 files and the K16 rewrite in progress call them).

K17-internal (used across two original K17 files; names free, but defined once, in File 2):
`escalateReviewForRecovery` (recover_intended_untracked → recover_selector_replay, recovery_collect_binding);
`escalatedCurrentChangesRecoveryFixture` (recovery_target_kind → recover_self_derivation, 2 calls);
`escalatedBaseDiffRecoveryFixture`, `reviewRecoverBaseDiffSuccessorIdentity` (recovery_target_kind →
recover_predecessor_base).

Used inside one original only (names free): `testWorkspaceCorrectionKeepsFrozenEmptyUntrackedExclusion`
(correction_untracked_binding); `escalatedSelectionReplayFixture` (recover_selector_replay);
`recoveryCollectBindingFixture`, `recoverWithCollectBinding` (recovery_collect_binding). Dead (drop):
`compactRevision` (review_invalidate), `escalatedIntendedUntrackedRecoveryFixture` (recover_intended_untracked).

Declarations K17 uses from other files: from rewritten units K0, K6, K11, K12, K13, K14, K15 and from the kept helper
files `review_captured_lens_helper`, `review_test_helpers`, `review_legacy_start_test_helper` (see "Shared
dependencies"). K17 uses nothing defined by K16, K18 or K19.

## References to these files elsewhere in the repo

`git grep` of the twelve basenames outside `internal/cli/*_test.go` (all hits are docs; no Go code, script or build
file reads these test files by path):
- `docs/specs/go/test-triage.md:83` (the K17 row) and `docs/specs/go/test-triage.tsv` rows 186
  (correction_context_convergence), 187 (correction_plan_request), 188 (correction_request_unavailable), 189
  (correction_untracked_binding), 219 (invalidate), 265 (recover_convergence), 266 (recover_intended_untracked), 267
  (recover_predecessor_base), 268 (recover_selector_replay), 269 (recover_self_derivation), 270
  (recovery_collect_binding), 271 (recovery_target_kind).
- "Existing tests around the unit" lists: `docs/specs/go/cli-r7.md:1008, 1010` (`review_correction_plan_request_test.go`,
  `review_correction_untracked_binding_test.go`) → Files 3 and 5; `cli-r5.md:1131` (`review_recover_self_derivation_test.go`)
  → File 8; `cli-r3.md:1498` (`review_recover_intended_untracked_test.go`) → File 2; `cli-r1b.md:1012`
  (`review_recover*_test.go`, `review_invalidate*_test.go` globs) → Files 7 to 9. `cli-r3.md:1411-1412` lists
  `escalatedIntendedUntrackedRecoveryFixture` (dead) and `escalateReviewForRecovery` among test-declared helpers.
- Unit specs naming these files as hosts of shared helpers: `tests-k10.md:127`, `tests-k13.md:136`,
  `tests-k14.md:151`, `tests-k16.md:76, 215, 1091-1092` (`captureCorrectionPlanFromCurrentStatus`); `tests-k14.md:152`,
  `tests-k16.md:76, 214, 1091` (`readLegacyAuthorityTree`); `tests-k13.md:137` (`invalidatedRecoverySelfDerivationPredecessor`)
  → Files 1 and 2. `tests-k21.md:1087` mentions `internal/cli/review_correction_plan_request_test.go` only as an
  unrelated file it excluded from its own grep.
- User lists (not locations to update): `tests-k0.md:701-706` (K0 helpers), `tests-k6.md:1001`
  (`validatePublishedReviewSchema`), `tests-k11.md:976-987`, `tests-k12.md:728-731`, `tests-k13.md:182-196, 1064-1070`,
  `tests-k14.md:1032-1035`, `tests-k15.md:1028`.

**Test names cited elsewhere** (all in `docs/specs/prompts/core/review-ledger-contract.md`, as locations of literal
stop codes; keep the names and the literals, and update each location to the new file and line):
- `:200` `corrupted_or_unverifiable_authority` ← `review_correction_request_unavailable_test.go:163` and `:164`
  (`TestCorrectionRequiredStopNamesOnlyAnUnbuildableRequest`) → File 4.
- `:202` `corrected_candidate_unavailable` ← `review_correction_plan_request_test.go:43`
  (`TestNegotiatedCorrectionPlanningExposesProviderOwnedFindings`) → File 3; `review_correction_untracked_binding_test.go:219`
  (`TestNegotiatedStatusPreservesUntrackedBindingThroughCorrectionLineage`) → File 5.
- `:203` `correction_request_unavailable` ← `review_correction_request_unavailable_test.go:80`, `:121`, `:132`
  (`TestStatusReportsUnbuildableCorrectionRequestTruthfully`) → File 3; `:162`
  (`TestCorrectionRequiredStopNamesOnlyAnUnbuildableRequest`) → File 4. The line ends in `+3 more`; the remaining K17
  literal is `review_correction_request_unavailable_test.go:204` (`TestUnavailableCorrectionReleaseRequiresEligibility`)
  → File 4. `:202` likewise ends in `+2 more`; no further K17 literal of `corrected_candidate_unavailable` exists.

No other `Test…` name of the 28 appears outside the twelve files (`git grep` including `docs/specs/prompts/**`,
`bench/`, `e2e/`, `skills/`, `internal/assets/`). Comments in the originals mention
`TestReviewInvalidateReplaysCompletedApprovedInvalidation`, `TestReviewRecoverSelfDerivedBindingRoundTripsAcrossActorSources`
and `TestReviewFacadePersistsOverBudgetForecastAndActual`; none of these exists anywhere, so drop the references. The
tests read only published data (`status-v9.schema.json` and `status-v5.schema.json` through the K13/K6 helpers); none
is written.

## Done criteria

1. The nine new files compile in package `cli` with the twelve originals deleted, and every kept, covered, already
   rewritten or not-yet-rewritten file (notably the K18 `review_committed_*` files and the K16 files) compiles
   unchanged: the six shared names above exist with the same signatures.
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. Counts: 28 test functions (File 3: 3, File 4: 2, File 5: 4, File 6: 1, File 7: 5, File 8: 7, File 9: 6); 34
   subtests = 2 (correction planning: `medium_risk_before_correction_forecast`,
   `high_risk_after_accepted_correction_forecast`) + 2 (drift) + 1 (`v9_whole_envelope`) + 18
   (`v9_whole_envelope/<reason>/<mutation>`) + 6 (`<row>_forecasted=<bool>`) + 3 (release eligibility) + 2
   (`base_commit_selector`, `no_base_selector`).
4. Exactly one test skips, through the conditional `t.Skipf` of
   `TestNegotiatedRecoverTransitionRunsVerbatimForStagedPredecessorAfterRebase`; every other test passes. Exactly
   `TestCorrectionRequiredStopNamesOnlyAnUnbuildableRequest` and `TestRecoveryArgumentsReplayUntrackedSelection` call
   `t.Parallel()`; no test that uses `reviewEnabledHome`, `t.Setenv`, `t.Chdir`/`os.Chdir` or
   `stubClaudeProviderResult` does.
5. `review-ledger-contract.md:200, 202, 203` point at the new files and lines; `test-triage.tsv` rows and the K17 row
   are left for the triage owner to update when the originals are deleted.
6. The dead helpers listed above are not recreated.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_captured_lens_helper_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_correction_plan_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_correction_request_unavailable_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_correction_untracked_binding_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_recover_intended_untracked_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_recover_self_derivation_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |

It also names 3 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestReviewFacadePersistsOverBudgetForecastAndActual`, `TestReviewInvalidateReplaysCompletedApprovedInvalidation`, `TestReviewRecoverSelfDerivedBindingRoundTripsAcrossActorSources`.
