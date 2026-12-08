# K16: review capture lifecycle (part b) and budget tests in internal/cli

Unit K16 rewrites, clean-room, nine inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K16). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive, and
the seven shared declarations listed under "Cross-file dependencies" must keep their exact names and signatures,
because kept, owner-written and other units' files (K10, K12, K15, K19, `cli_r7_contract`) call them.

**Snapshot.** Branch `feat/own-license-rewrite` at `294df966a`. All 53 test functions in scope pass today, with 27
subtests (`go test -count=1 -v -run '^(<names>)$' ./internal/cli`, about 77 s; the slowest are
`TestNegotiatedStartLeavesNoAuthorityStatusCanOnlyRefuse` 5.5 s, `TestCurrentCaptureResultClosesApprovedLineage`
4.0 s, `TestReviewCaptureResultRecapturesSameLensAfterEmptyEcho` 3.8 s,
`TestReviewLensContextCallersFailClosedOnInspectorCleanupFailure` 3.7 s,
`TestReviewLensContextAdmitsManyPathsFarUnderByteBudget` 3.0 s). None skips, in a normal run or under `-short`. None
calls `t.Parallel()`, and none may: they use `reviewEnabledHome`/`reviewModeHome` (`t.Setenv`), `t.Chdir`, the package
seam `reviewConsole` (through `stubReviewConsole`), or swap `os.Stderr`. Five tests call no HOME helper and run under
the package TestMain HOME: `TestReviewLensContextRecoveryGuidanceRefreshesThenExecutesNextTransition`,
`TestReviewLensContextCleanupClassifiesCleanupFailureIndependentlyOfOperationContext`,
`TestReviewProviderRefuterRolePromptRequiresObservableHarm`, `TestLensContextBlockOnTheCapStaysWithinTheCap`,
`TestCorrectionBudgetStopOmitsTheContinuationWhenReleaseIsRefused`. One test uses `reviewModeHome` (review mode
**not** enabled): `TestNegotiatedStatusReoffersEmptyReviewerResultWithoutBudgetTerminal`; keep that.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file(s) |
|---|---:|---:|---|---|
| review_lens_context | 1,305 | 24 (20 subtests) | 4 shared + 2 K16-internal + 8 local functions + 3 local types (one with 3 methods) | `review_lens_block_fixtures_test.go` (helpers), `review_lens_block_e2e_test.go` (16), `review_lens_block_assembly_test.go` (8) |
| review_runtime_budget | 689 | 13 | 4 K16-internal (2 consts, 2 functions) + 5 local functions + 1 local const | `review_lens_block_fixtures_test.go` (helpers), `review_reviewer_evidence_budget_e2e_test.go` (7), `review_correction_budget_stop_e2e_test.go` (6) |
| review_provider_role_materialize | 208 | 3 | 4 dead | `review_role_evidence_e2e_test.go` (2), `review_collect_closure_e2e_test.go` (1) |
| review_budget_before_consent | 177 | 2 (5 subtests) | 1 local | `review_reviewer_evidence_budget_e2e_test.go` (2) |
| review_slot_conflict_classification | 172 | 3 | 4 local | `review_slot_occupancy_e2e_test.go` (3) |
| review_binding_mismatch_recapture | 139 | 3 (2 subtests) | none | `review_subject_echo_recapture_e2e_test.go` (3) |
| review_partial_capture_deadend | 139 | 3 | 1 shared + 1 dead | `review_capture_lifecycle_fixtures_test.go` (helper), `review_collect_closure_e2e_test.go` (3) |
| review_capture_result_lifecycle | 115 | 1 | 2 shared | `review_capture_lifecycle_fixtures_test.go` (helpers), `review_collect_closure_e2e_test.go` (1) |
| review_reopen_admitted | 51 | 1 | none | `review_collect_closure_e2e_test.go` (1) |
| **total** | **2,995** | **53 (27 subtests)** | | 10 new files |

Subtest count: 7 (unbound input) + 3 (recovery guidance) + 1 (generated summary) + 2 (cleanup classification) + 4
(callers fail closed) + 1 (stands alone) + 2 (budget probe) = 20 in review_lens_context; 3 + 2 = 5 in
review_budget_before_consent; 2 in review_binding_mismatch_recapture. 20 + 5 + 2 = 27.

None of the ten names exists in `internal/cli` today, none is proposed in `tests-k0.md` to `tests-k15.md` or
`tests-k20.md` to `tests-k22.md`, and `git grep` of each stem is empty. No name contains an original stem
(`lens_context`, `runtime_budget`, `provider_role_materialize`, `budget_before_consent`,
`slot_conflict_classification`, `binding_mismatch_recapture`, `partial_capture_deadend`, `capture_result_lifecycle`,
`reopen_admitted`). Every new file is `package cli` (internal: the tests touch unexported identifiers). The grouping
is a proposal; any split is fine as long as each test and helper lands exactly once. Do not reuse an original
basename: the originals are deleted.

**Names.** Keep every `Test…` name unchanged (no document cites one, but other units' specs refer to tests by name
by convention). Keep the seven shared declarations with the exact signature (File 1 items 1 to 3, File 2 items 2, 4,
5, 7). Names of K16-internal helpers (used across two K16 files) and local helpers are free; the names below are the
originals, reuse them or not.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`. Every check is Fatal unless marked **Errorf** (`t.Errorf`/`t.Error`, the test
  goes on). "Log" means `t.Log`/`t.Logf` (informational, keep or drop).
- `V2` = `ReviewIntegrationContractV2` = `lsh.review-integration/v2`.
- `RT.` abbreviates package `reviewtransaction` (`github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`).
- `n×"c"` means `strings.Repeat("c", n)`.
- "Strict decode" = `decodeStrictReviewJSON` (K0, unknown fields refused). "Lenient decode" = `json.Unmarshal`, Fatal
  on error.
- "Run `args`" = `RunReview(args, &buf)` (production dispatcher; the first word is the verb). "Capture `args`" =
  `RunReviewCaptureResult(args, w)` (production, `review_artifact.go`).
- `initReviewCLIRepo` (K0): a fresh repo with one commit `base` containing `tracked.txt` = `base\n` (0644).
- `git X` means `runReviewCLIGit(t, repo, X...)` (K0; Fatal on error, returns stdout).
- "Porcelain" = `git status --porcelain=v2 --untracked-files=all`.
- `writeReviewStartCandidate(t, repo, path, contents, mode)` (K11) writes the file (creating parents) and runs `git
  add` when Git did not know the path; a known path is only rewritten. "(new)" / "(known)" marks which case applies.
- "Store" = `RT.CompactAuthoritativeStore(ctx, repo, lineage)` (Fatal on error); "load" = `store.Load()` (Fatal on
  error unless stated). `ctx` is `context.Background()` or `t.Context()`; either is fine.
- "Authority root" = `reviewCLIAuthorityRoot(t, repo)` (K0) = `<git-common-dir>/lsh/review-transactions`.
- "Tree snapshot" = `snapshotAuthorityTree(t, root)` (K0: one string concatenating every file under `root` in path
  order; `""` when `root` does not exist). "Tree map" = `readLegacyAuthorityTree(t, root)` (today in
  `review_invalidate_test.go`, K17: `map[relative path][]byte` of every file under `root`; Fatal when the walk fails,
  **including when `root` does not exist**). "Unchanged" for a map means `reflect.DeepEqual`.
- "Negotiated START (lineage, extra...)" = Run `boundNegotiatedStartArgs(t, ["start", "--contract", V2, "--cwd",
  repo, "--lineage", lineage, extra...])` (K11; appends the frozen `--target` and projection defaults, no `--agent`).
- "Typed failure" = `errors.As(err, &failure)` with `failure *ReviewIntegrationFailureError`; its `.Failure` is a
  `ReviewIntegrationFailure` (`Operation`, `Phase`, `Code`, `MutationOutcome`, `NextAction`, `Cause`, `RetrySafe`,
  `LineageID`, `AuthorityApplicability`, …).
- "A budget START refusal" means all of: `err != nil` and `err.Error()` contains `lens_context_budget_exceeded`;
  typed failure; `Failure.MutationOutcome == "not_started"` and `Failure.Phase == "preflight"`. Where the step says
  "full", also `Failure.NextAction == "stop"` and `Failure.Code == "lens_context_budget_exceeded"`.
- "Lens-context argv (handle, lineage, target, revision, lens)" = `["lens-context", "--cwd", repo,
  "--repository-context", handle, "--lineage", lineage, "--target", target, "--expected-revision", revision, "--lens",
  lens]`.
- Finding literal shorthand: `{ID, Lens, Location, Severity, Claim, ProofRefs, EvidenceClass, CausalDisposition}` of
  `facadeFinding`; omitted fields are zero. "det" = `RT.EvidenceDeterministic`, "inf" = `RT.EvidenceInferential`,
  "intro" = `RT.CausalIntroduced`, "activated" = `RT.CausalBehaviorActivated`.

### Fixture facts (observed)

| Fixture | Lenses (order) | Notes |
|---|---|---|
| `newArtifactReview(t, false)` (K15; `tracked.txt` = `candidate\n`, known) | `[review-reliability]` | medium; one path |
| `newArtifactReview(t, true)` (K15; `service-token.ts` = `candidate\n`, new) | `[review-risk, review-resilience, review-readability, review-reliability]` | high; `InitialSnapshot.Paths[0] == "service-token.ts"` |
| `startHighRiskCLIReview` (File 1) | the same four, in that order | high |
| `newCandidateInspectionReview(t, "candidate\n", true)` (K19) | `[review-reliability]` | two paths: `tracked.txt` and `drive name 'quote';$.txt` |
| `startedOpaqueCaptureBinding(t, lineage)` (kept) | at least one | `internal/auth/session.go` |

Finding ID prefixes (`RT.FindingIDPrefixForLens`): `review-risk` → `R1-`, `review-readability` → `R2-`,
`review-reliability` → `R3-`, `review-resilience` → `R4-`.

Byte facts the size guards rely on (all observed; the tests check them at run time, see the helpers):
- `"runtime budget evidence line\n"` is 29 bytes. 14,000 lines = 406,000; 4,000 lines = 116,000; 200 lines = 5,800;
  84 files × 5,800 = 487,200.
- Escaped fixture: `28×"\"" + "\n"` (29 bytes) × 5,000 = 145,000.
- Policy: `"frozen review policy line\n"` (26 bytes) × 5,000 = 130,000.
- Generated golden: `"generated fixture entry with opaque content that is irrelevant to authored review evidence\n"` (91 bytes) ×
  5,000 = 455,000.
- Over-budget correction: 312,054 bytes.
- `"oversized evidence line\n"` (24 bytes) × 100,000 = 2,400,000 per file; `"oversized dependency evidence\n"` (30 bytes)
  × 80,000 = 2,400,000 per file.
- The 33-path reviewer block is about 32,395 bytes (logged).

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `reviewtransaction.MaxFrozenCandidateDiffBytes` = `reviewLensContextByteBudget` | `4 << 20` (4,194,304) |
| `reviewerprovider.ApprovedRuntimeContextBudget`; `reviewLensContextRuntimeBudget("claude-code")` | `200 << 10` (204,800); `min(4 MiB, 204,800)` = 204,800 |
| `reviewCapturePreflightSchema` | `lsh.review-capture-preflight/v1` |
| `reviewLensContextTerminator` (= `RT.ReviewerContextTerminator`) | `LSH_REVIEW_CONTEXT_END` |
| Block markers | `LSH_REVIEW_BINDING `, `LSH_REVIEW_CONTEXT `, `LSH_REVIEW_INSTRUCTION`, `LSH_REVIEW_RESULT_SCHEMA`, `LSH_REVIEW_NAME_STATUS`, `LSH_REVIEW_NUMSTAT`, `LSH_REVIEW_PATCH <index> <path>`, `LSH_REVIEW_PATCH_END`, `LSH_REVIEW_GENERATED <index> <path>`, `LSH_REVIEW_GENERATED_END`; each section `X` ends with `X_END` |
| `reviewNextTransitionRefreshCommand` | `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition` |
| `reviewLensContextStartBudgetRefreshCommand` | `lsh review status --contract lsh.review-integration/v2 --next-transition --base-ref HEAD~1 --committed-only` |
| `reviewLensContextBudgetAction`, `reviewLensContextStartBudgetAction`, `reviewLensContextDeadlineAction` | production strings in `review_lens_context.go`; the tests reference the constants, never a copy |
| `(*reviewLensContextError).Error()` | `<Code> + ": provider-owned reviewer lens context was not produced; " + <Action>` |
| `reviewCorrectionContextBudgetCode` | `correction_context_budget_exceeded` |
| `reviewCaptureResultCaptureOperation` | `review.capture-result` |
| `reviewNextTransitionCollect` / `Stop` | `collect` / `stop` |
| `ReviewMutationNotStarted` | `not_started` |
| `RT.TargetStatusActionStop` | `stop` |
| `ForecastHorizonTerminal` | `terminal` |
| `RT.StateReviewing` / `CorrectionRequired` / `Approved` | `reviewing` / `correction_required` / `approved` |
| `RT.RiskHigh` | `high` |
| `RT.ArtifactInspectionCompleted`, `RT.ArtifactAdmissionCompleted` | `completed`, `completed` |
| `RT.CompactRoleLens` | `lens` |
| `RT.CompactAbandonReasonOperatorDisposition` | `operator_disposition` |
| `RT.CompactAbandonAuthorizationSchema` | `lsh.review-abandon-authorization/v2` |
| `RT.ErrCapturedReviewerResultSlotConflict` | sentinel error (`errors.Is`) |
| `reviewLastEventClosureSchema` | `lsh.review-last-event-closure/v1` |
| `reviewResultArtifactSchema` | `lsh.review-result-artifact/v2` |
| `reviewProviderRoleRefuter` | `refuter` |
| `model.AgentClaudeCode` | `claude-code` |
| `RT.TargetCurrentChanges`, `RT.ProjectionWorkspace` | current-changes target kind, `workspace` projection |

Production functions and types the tests call directly (non-test files of `internal/cli` unless `RT.`):
`RunReview`, `RunReviewCaptureResult`, `RunReviewCaptureCorrectionPlan(args, w) error`, `SplitPrintedCommandWords(line)
([]string, error)` (`review_printed_command.go`), `discoverCompactFacadeReview(ctx, repo, lineage, false) (RT.CompactStore,
RT.CompactRecord, error)` (`review_facade.go`), `facadeSelectedLenses(assessment, focus) ([]string, error)`,
`runReviewFacadeCompactAtomicStart(ctx, root, request) (RT.CompactAtomicStartResult{Record}, error)`
(`review_facade_new_lineage.go`), the lens-context seams in `review_lens_context.go`: `runReviewLensContext(args
[]string, help io.Writer, deps reviewLensContextDeps) ([]byte, error)`, `reviewLensContextDependencies()
reviewLensContextDeps`, type `reviewLensContextDeps{timeout time.Duration; resolve; discover; prepare
func(RT.SnapshotBuilder, context.Context, RT.Snapshot) (reviewLensCandidateInspector, error); inspect
func(context.Context, reviewLensCandidateInspector, operation string, pathIndex int, side string) ([]byte, error); close
func(reviewLensCandidateInspector) error}`, interface `reviewLensCandidateInspector{FrozenCandidateContext()
RT.FrozenCandidateContext; Inspect(ctx, string, int, string) ([]byte, error); Close() error}`, type
`reviewLensContextBinding{Lineage, Target, Lens string; Order int; Revision, RepositoryContext, SubjectHash string}`,
type `*reviewLensContextError{Code, Action string}`, `reviewLensContextCleanup[T](ctx, result T, operationErr error,
close func() error) (T, error)`, `reviewLensContextBlock(ctx, deps, inspector, binding, subject RT.ArtifactSubject,
frozen RT.FrozenCandidateContext, runtime string) ([]byte, error)`, `reviewLensContextRuntimeBudget(runtime string)
int`, `reviewLensContextStatusBudgetExhausted(ctx, repo, state RT.CompactState, revision string, runtime model.AgentID)
bool`, `reviewLensContextBudgetProbe(ctx, deps, repo, state, revision string, runtime model.AgentID)
(reviewLensContextProbeOutcome, error)` and its outcome `reviewLensContextUnproven`; in `review_provider.go`:
`reviewProviderMaterialize(ctx, deps, repo, handle, lens string, binding RT.ReviewRepositoryContextBinding)
(reviewProviderRequest{Store RT.CompactStore; Binding reviewLensContextBinding; Subject RT.ArtifactSubject; Invocation
reviewerprovider.Invocation}, error)`, `reviewProviderNewRefuterRequest(ctx, repo, storeDir string, state, revision)
(reviewProviderRefuterRequest, error)`, `reviewProviderMaterializeEvidence(ctx, repo, runtime string, snapshot
RT.Snapshot) ([]reviewProviderEvidence{Path, Content}, error)`; in `review_provider_roles.go`:
`reviewProviderRoleContractFor(role string)`, `reviewProviderRolePrompt(contract, request any, runtime string) ([]byte,
error)`; in `review_correction_context.go`: `reviewCorrectionContextBudgetAction(eligibility
RT.CompactAbandonEligibility, repo, lineage string) string`, `reviewCorrectionReleaseContinuation(repo, agent string,
eligibility *RT.CompactAbandonEligibility) *ReviewStopContinuation`; `reviewStopReasonNarration map[string]string`
(`review_narration.go`); `managedAssetsContinuationExecutable() string` (`review_operation_contract.go`);
`reviewTransitionShellWord(token string) string` (`review_next_transition.go`). `RT.`: `SnapshotBuilder{Repo}.Build(ctx,
RT.Target{Kind, Projection, IntendedUntracked})`, `.AssessSnapshotRisk(ctx, snapshot) (RT.RiskAssessment{ChangedLines,
…}, error)`, `DeriveReviewRepositoryContextHandle(ctx, repo, RT.ReviewRepositoryContextBinding{LineageID,
TargetIdentity, Revision}) (string, error)`, `BuildCorrectionPlanRequest(state, revision)
(RT.CorrectionPlanRequest{TargetIdentity, RequestHash, …}, error)`, `InspectCompactPristineAbandonment(ctx, repo,
lineage) (RT.CompactAbandonEligibility{Eligible, Revision, SnapshotIdentity, DiscardedWork{CapturedLensResults
[]string, FindingsPresent …}}, error)`, `RenderCompactAbandonAuthorization(lineage, revision, snapshotIdentity, actor,
reason, discardedWork) string`, `LensMandate(lens) (title, focus string, ok bool)`, `ReviewerResultSchema` (string),
`FindingIDPrefixForLens`, `CompactStore.Load/.StatePath/.Dir`, `RT.CompactAdmittedRoleResult{Role, Lens,
SelectedOrder, ArtifactDigest, ResultHash, Value json.RawMessage, …}`, `RT.ChangedPathManifestEntry{Path}`.

JSON shapes the tests reach: `ReviewTargetStatusResult` (`Action`, `Authority{LineageID, Revision, State}`, `Frozen{
CorrectionBudget}`, `Forecast{Horizon}`, `NextTransition{Kind, ReasonCode, Execute{Command}, Collect{Inputs[{Name,
CaptureOperation, Arguments}]}, Continuation}`); `reviewLastEventClosureResult` (`schema`, `operation`, `lineage_id`,
`state`, …); `reviewResultArtifact` (`schema`, `lineage_id`, `lens`, `selected_order`, `subject_hash`,
`admission_decision`, …); `ReviewAbandonResult.Record.Abandonment` (`Schema`, `DiscardedWork{CapturedLensResults,
FindingsPresent}`); `ReviewIntegrationConsentResult` (`Validate()`, `Schema`, `Action`, `Blocking`, `RiskLevel`,
`ChangedFiles`); the stop continuation JSON `next_transition.continuation{operation, command, agent, detail}`.

## Shared dependencies (defined elsewhere; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes HOME for the package. |
| `reviewEnabledHome(t) string`, `reviewModeHome(t) string`, `initReviewCLIRepo`, `runReviewCLIGit`, `decodeStrictReviewJSON`, `writeReviewCLIJSON(t, path, value)`, `reviewCLIAuthorityRoot(t, repo) string`, `snapshotAuthorityTree(t, root) string`, `stubReviewConsole(t, interactive bool, answer string) *bytes.Buffer`, `writeReviewerOutputWithOptionalEcho(t, result facadeReviewerResult, echo string) string`, `admissibleOpaqueReviewerResult(t, binding []string, evidence string) string`, `decodeCaptureRefusalEnvelope(t, err, output []byte) ReviewIntegrationFailure`, `runtimeBudgetRolePromptRequest(content string) reviewProviderRefuterRequest` | `testhelpers_test.go` (K0) | See `tests-k0.md`. `reviewModeHome` sets HOME/USERPROFILE to a temp dir; `reviewEnabledHome` also writes review mode on. `stubReviewConsole` replaces the consent console (restored at cleanup) and returns the buffer the console prompt would be written to. `writeReviewerOutputWithOptionalEcho` writes `{inspection, findings, evidence}` plus `subject_hash` only when `echo != ""`, to a fresh temp `result.json`, and returns the path. `admissibleOpaqueReviewerResult` runs `binding + --preflight` and writes a clean completed result bound to that subject with `Evidence = [evidence]`; returns the path. `decodeCaptureRefusalEnvelope` Fatals unless `err` is a typed failure, stdout is non-empty and strict-decodes to the same envelope with the v2 schema and contract; returns it. `runtimeBudgetRolePromptRequest` is a minimal refuter request whose only evidence is `path.txt` with `content`. |
| `newArtifactReview`, `admittedReviewerResultForTest`, `admittedReviewerPayloadForTest`, `assertApprovedCompactAuthorityBurned`, `captureCleanCLIReviewerResult`, `captureCLIReviewerResultWithFindings` | today `review_artifact_test.go` / `review_last_event_closure_test.go`; after K15 `review_capture_fixtures_test.go` | See `tests-k15.md` File 1 (items 1, 2, 3, 5, 7, 8). `newArtifactReview` does not set HOME. `captureCLIReviewerResultWithFindings(t, repo, started, order, findings, stdout)` preflights the binding, writes a result with `Evidence = ["inspected the complete frozen candidate scope named by the capture binding"]` and captures into `stdout` (Fatal on error). K15 keeps these names. |
| `startFacadeReview(t, repo) ReviewFacadeStartResult`, `corroborateRefuterClaimsForTest(t, repo, lineage)`, `prepareReviewFacadeCompactAtomicStart(ctx, root, explicitLineage, policySource string, target, snapshot, assessment, changedLines int, lenses []string, runtimeAgent model.AgentID) (RT.CompactAtomicStartRequest, error)` | `review_test_helpers_test.go` (kept helper) | `startFacadeReview` freezes the current changes and creates compact authority directly (no runtime recorded). |
| `RunReviewStatus(args, w) error` | `review_context_entrypoints_test.go` (kept helper) | Plain `review status`. |
| `runLegacyFacadeStartForTest(t, args, stdout) error` | `review_legacy_start_test_helper_test.go` (kept helper) | Legacy direct START; used by File 1 item 1. |
| `startedOpaqueCaptureBinding(t, lineage) (binding []string, input string, repo string)` | `review_git_trust_test.go` (kept, "unsure: probably keep") | Calls `reviewEnabledHome`; repo; `internal/auth/session.go` = `package auth\n\nfunc Trust() {}\n` (new); negotiated START with `lineage`; writes an unused input; **`t.Chdir(t.TempDir())`**; returns `["--cwd", repo, "--repository-context", handle, "--lineage", lineage, "--target", target, "--expected-revision", revision, "--lens", lens0, "--order", "0"]`, the input path and the repo. |
| `writeReviewStartCandidate`, `boundNegotiatedStartArgs(t, args) []string`, `runNegotiatedReviewStart(t, repo, lineage) ReviewIntegrationStartResult`, `decodeNegotiatedReviewStart(t, payload) ReviewIntegrationStartResult`, `runConsentRelayStart(t, args) *bytes.Buffer`, `decodeConsentQuestion(t, payload) ReviewIntegrationConsentResult`, `invocationArgs(t, invocation string) []string` | `review_start_fixtures_test.go` (K11, rewritten) | See `tests-k11.md` File 1. `ReviewIntegrationStartResult` has `LineageID`, `SelectedLenses`, `RepositoryContext *{Handle, TargetIdentity, Revision}`. `runConsentRelayStart` Runs `args` and Fatals on error. |
| `explicitFrozenReviewingStatus(t, repo, lineage) ReviewTargetStatusResult`, `captureReviewProcessStderr(t) func() string` | `review_status_shared_fixtures_test.go` (K14, rewritten) | The first Runs `["status", "--contract", V2, "--next-transition", "--cwd", repo]` + `["--lineage", lineage]` when non-empty, Fatal on error, strict decode. The second swaps `os.Stderr` for a pipe; the stop function restores it and returns the text. |
| `compileWholeNativeStatusSchema(t, name) *jsonschema.Schema` | `review_status_schema_helpers_test.go` (K13, rewritten) | |
| `validatePublishedReviewSchema(t, schema, payload)` | `compat_published_schema_test.go` (K6, rewritten) | Fatal unless the schema accepts `payload`. |
| `newCandidateInspectionReview(t, tracked string, hostile bool) (repo string, args []string, record RT.CompactRecord, index int)` | `review_inspect_candidate_test.go` (K19, not yet rewritten; K19 keeps the name) | Calls `reviewEnabledHome` itself; `tracked.txt` = `tracked` (known); when `hostile`, also `drive name 'quote';$.txt` = `hostile path\n` (new); negotiated START lineage `inspect-candidate`; `args = ["--cwd", repo, "--cwd", repo, "--repository-context", handle, "--expected-revision", revision, "--lineage", lineage, "--target", target, "--lens", lens0, "--order", "0"]`. |
| `readLegacyAuthorityTree(t, root) map[string][]byte` | `review_invalidate_test.go` (K17, not yet rewritten; K17 keeps the name) | See Conventions "Tree map". |
| `captureCorrectionPlanFromCurrentStatus(t, cwd, lineage string, correctionLines int)` | `review_correction_plan_request_test.go` (K17, not yet rewritten; K17 keeps the name) | Corroborates pending refuter claims when the authority is still `reviewing`, refreshes STATUS for the lineage and captures a correction plan of `correctionLines` lines. |

Whichever unit lands later keeps those names.

---

## File 1: `review_capture_lifecycle_fixtures_test.go` (shared helpers, no tests)

Each starts with `t.Helper()`. Every error is Fatal.

1. **`startHighRiskCLIReview(t *testing.T, repo string) ReviewFacadeStartResult`** (from review_capture_result_lifecycle).
   Does not set HOME. `os.MkdirAll(<repo>/internal/auth, 0o755)`; `os.WriteFile(<repo>/internal/auth/session.go,
   source, 0o644)` where `source` is the Go literal
   `"package auth\n\n// CheckToken reports whether a session token is present.\nfunc CheckToken(token string) bool {\n\treturn token != \"\"\n}\n"`;
   `git add -A`; `runLegacyFacadeStartForTest(t, ["--cwd",
   repo], &out)` (Fatal `review start: <err>`); lenient decode into `ReviewFacadeStartResult`. Fatal `fixture risk = …
   with lenses …, want high risk selecting four lenses` unless `RiskLevel == RT.RiskHigh` and `len(SelectedLenses) ==
   4`. Return it.
2. **`captureCLIReviewerResult(t *testing.T, repo string, started ReviewFacadeStartResult, order int)`** (from
   review_capture_result_lifecycle). `lens = started.SelectedLenses[order]`; `binding = ["--cwd", repo, "--lineage",
   started.LineageID, "--target", started.TargetIdentity, "--lens", lens, "--order", strconv.Itoa(order)]`. Capture
   `binding + "--preflight"` into a buffer (Fatal `capture-result --preflight for lens <q lens>: <err>`); lenient
   decode into `reviewCapturePreflightResult`. Write with `writeReviewCLIJSON` to `TempDir/reviewer-<order>.json` the
   value `facadeReviewerResult{SubjectHash: preflight.ArtifactSubject.SubjectHash, Inspection: {Status: completed,
   Paths: each preflight.ChangedPathManifest[i].Path in order}, Findings: []facadeFinding{} (non-nil), Evidence:
   ["inspected the complete frozen candidate scope named by the capture binding"]}`. Capture `binding + ["--input",
   path]` to `io.Discard` (Fatal `capture-result for lens <q lens>: <err>`). Do not let the two appends alias each
   other (copy the binding).
3. **`partiallyCapturedReview(t *testing.T) (repo, lineage, snapshotIdentity string, captured []string, missing
   string)`** (from review_partial_capture_deadend). Does not set HOME. `(repo, started, _, record) =
   newArtifactReview(t, true)`; `lenses = record.State.SelectedLenses`; Fatal `high-risk selected lenses = …, want a
   multi-lens plan` when fewer than 2. For each `order` in `0 … len-2`: write `admittedReviewerPayloadForTest(t, repo,
   record, lenses[order], order)` to `TempDir/<order>.json` (0o600); Capture `["--cwd", repo, "--lineage",
   started.LineageID, "--target", record.State.InitialSnapshot.Identity, "--lens", lenses[order], "--order",
   "<order>", "--input", path]` into a throwaway buffer. Return `(repo, started.LineageID,
   record.State.InitialSnapshot.Identity, lenses[:len-1], lenses[len-1])` (so 3 captured, missing `review-reliability`).

---

## File 2: `review_lens_block_fixtures_test.go` (shared and K16-internal helpers, no tests)

Shared outside K16 (exact names and signatures): items 2, 4, 5, 7. K16-internal (used by two K16 files; names free
but each lands once): items 1, 3, 6, 8, 9, 10, 11, 12, 13. Every error is Fatal.

1. `lensContextArgv(args []string, lens string) []string` (no `t`). For each flag in order `--cwd`,
   `--repository-context`, `--lineage`, `--target`, `--expected-revision`: find its **first** occurrence in `args`
   (`slices.Index`); skip it when absent or when it is the last element; otherwise append `name, args[i+1]`. Finally
   append `"--lens", lens`. (The `--order` of an inspect binding is never copied.)
2. **`lensContextBlock(t *testing.T, args []string, lens string) string`**. Run `["lens-context"] +
   lensContextArgv(args, lens)`; Fatal `lens-context <lens>: <err>`; return stdout as a string.
3. `writeOverByteBudgetLensContextCandidate(t, repo)`. `body = 100000×"oversized evidence line\n"`; write
   `bulk-one.txt` and `bulk-two.txt` (both new, 0644) with `body`.
4. **`writeGeneratedSummaryCandidateFixture(t *testing.T, repo string)`**. `base = 100×"base dependency line\n"`;
   `go.sum` = `base` (new); `git commit -qm "base generated lockfile"`; `go.sum` = `base + "new dependency line\n"`
   (known); `web/package-lock.json` = `200×"package-lock line\n"` (new); `internal/render/testdata/golden/rendered.golden`
   = `generated golden bytes\n` (new); `internal/auth/token.go` = `package auth\n\nfunc Token() string { return
   "candidate" }\n` (new). All 0o644. (`cli_r7_contract` relies on the golden being added with mode `100644`, one
   added line, zero deleted.)
5. **`runGeneratedSummaryLensContext(t *testing.T, repo, lineage string) string`**. `started =
   runNegotiatedReviewStart(t, repo, lineage)`; Fatal `generated-summary fixture selected no lenses` when it selected
   none. Return `lensContextBlock(t, ["--cwd", repo, "--repository-context", RepositoryContext.Handle, "--lineage",
   LineageID, "--target", RepositoryContext.TargetIdentity, "--expected-revision", RepositoryContext.Revision],
   SelectedLenses[0])`.
6. `lensContextPreflight(t, block string) map[string]any`. Split `block` into at most 3 parts on `\n`; Fatal `block is
   missing the capture context line` unless there are at least 2 and line 2 starts with `LSH_REVIEW_CONTEXT `;
   `json.Unmarshal` the rest of that line into a map (Fatal `capture context is not one-line JSON`); return it.
7. **`lensContextManifestIndex(t *testing.T, block, path string) int`**. `manifest =
   lensContextPreflight(block)["changed_path_manifest"]` as `[]any`; return the first index whose entry's `"path"`
   equals `path`; otherwise Fatal `changed-path manifest is missing <q path>`.
8. `lensContextGeneratedSection(block, path string) (string, bool)` (no `t`). Find the first line of `block` that
   starts with `LSH_REVIEW_GENERATED ` and ends with `" " + path`; return the text between `"\n" + line + "\n"` and the
   next `"\nLSH_REVIEW_GENERATED_END\n"`, with `true` only when both are found. No such line → `("", false)`.
9. `lensContextSection(block, header string) (string, bool)` (no `t`). Text between `"\n" + header + "\n"` and the next
   `"\n" + header + "_END\n"`; `true` only when both are found.
10. `startCompactAuthorityWithoutFacadeChecks(t, repo, lineage string) RT.CompactRecord`. Persists reviewing authority
    without the facade's pre-create budget refusals (the upgrade-path shape):
    `target = RT.Target{Kind: RT.TargetCurrentChanges, Projection: RT.ProjectionWorkspace, IntendedUntracked:
    []string{}}`; `builder = RT.SnapshotBuilder{Repo: repo}`; `snapshot = builder.Build(ctx, target)`; `assessment =
    builder.AssessSnapshotRisk(ctx, snapshot)`; `lenses = facadeSelectedLenses(assessment, "reliability")`; Fatal
    `fixture selected no lenses; …` when empty; `request = prepareReviewFacadeCompactAtomicStart(ctx, repo, lineage,
    "", target, snapshot, assessment, assessment.ChangedLines, lenses, "")`; `started =
    runReviewFacadeCompactAtomicStart(ctx, repo, request)`; return `started.Record`.
11. `deriveLensContextHandle(t, repo string, record RT.CompactRecord) string`. `RT.DeriveReviewRepositoryContextHandle(ctx,
    repo, {LineageID: record.State.LineageID, TargetIdentity: record.State.InitialSnapshot.Identity, Revision:
    record.State.CapturePhaseRevision})`.
12. Constants `reviewRuntimeBudgetTestCapBytes = 200 << 10` and `reviewRuntimeBudgetTestCeilingBytes =
    RT.MaxFrozenCandidateDiffBytes` (restated on purpose: the fixtures must stay between the two bounds even if a
    production bound moves).
13. `writeRuntimeBudgetCandidate(t, repo, name string, lines int) int64`: `writeReviewStartCandidate(t, repo, name,
    lines×"runtime budget evidence line\n", 0o644)`; return `os.Stat(<repo>/<name>).Size()`.
    `writeRuntimeBudgetOverCandidate(t, repo) int64`: `size = writeRuntimeBudgetCandidate(t, repo,
    "runtime-budget-over.txt", 14000)`; Fatal `over-budget fixture is <n> bytes; it must sit over …` unless `cap <
    size < ceiling`; return `size` (406,000).

Users: items 1 to 9 by File 3/File 4 (and items 2, 4, 5, 7 outside K16); items 10, 11 by File 3 and File 5; items
12, 13 by File 5 (both former files: review_runtime_budget and review_budget_before_consent) and item 12 by File 6.

---

## File 3: `review_lens_block_e2e_test.go` (16 tests from review_lens_context)

Local helpers (names free; `writeLensContextPathFixture` is also used by File 4, so put it in File 2 or here, once):
- `writeLensContextPathFixture(t, repo string, paths int)`: for `index` in `0 … paths-1`, write
  `internal/candidate/path<index %02d>/source.go` = `"package path<index>\n\nfunc Exported<index>() bool { return true
  }\n"` (new, 0644; `<index>` unpadded in the content).
- `generatedSummaryMetadata` struct, JSON tags `path`, `status`, `additions` (int), `deletions` (int),
  `old_object_id`, `new_object_id`, `content_omitted` (bool); unknown keys ignored (lenient).
- `generatedSummaryExpectation{path, status string; additions, deletions int; requireNewObjectID bool}`.
- `assertGeneratedSummary(t, block string, want generatedSummaryExpectation)`: `section =
  lensContextGeneratedSection(block, want.path)` (Fatal `block carries no generated summary for …`); its first line
  lenient-decodes into `generatedSummaryMetadata`; Fatal unless `Path`, `Status`, `Additions`, `Deletions` equal the
  expectation; `len(OldObjectID)` is 40 or 64; when `requireNewObjectID`, `len(NewObjectID)` is 40 or 64;
  `ContentOmitted` true; `section` contains `did not receive and did not examine`; and `block` does **not** contain
  `fmt.Sprintf("LSH_REVIEW_PATCH %d %s\n", lensContextManifestIndex(block, path), path)`.

"Inspect binding" below = the `args` returned by `newCandidateInspectionReview(t, "candidate\n", true)`; `lens =` the
value after `--lens` in it; `handle =` the value after `--repository-context`.

### Test: `TestReviewLensContextEmitsFinishedReviewerBlockFromTwoTokens`

1. `reviewEnabledHome`; `(repo, args, record, _) = newCandidateInspectionReview(t, "candidate\n", true)`; handle, lens.
2. `block = lensContextBlock(t, args, lens)`. Split into at most 3 parts on `\n`; Fatal `lens context is not a
   multi-line block` when fewer than 3.
3. Line 1 must start `LSH_REVIEW_BINDING `; decode the rest with a `json.Decoder` using `UseNumber()` into
   `map[string]any` (Fatal `binding is not one-line JSON`). Its sorted keys must equal exactly `[lens, lineage, order,
   repository_context, revision, subject_hash, target]`. `binding["order"]` must be a `json.Number` (not a string).
   `binding["lens"] == lens` and `binding["repository_context"] == handle`.
4. Line 2 must start `LSH_REVIEW_CONTEXT `; lenient-decode the rest into `preflight map[string]any`.
   `preflight["schema"] == "lsh.review-capture-preflight/v1"`; key `repository_root` must be absent;
   `preflight["artifact_subject"]` is a map whose `subject_hash` equals `binding["subject_hash"]`.
5. `inspection = ["--cwd", repo, "--repository-context", handle, "--expected-revision",
   artifact_subject["authority_revision"] (string), "--lineage", record.State.LineageID, "--target",
   record.State.InitialSnapshot.Identity, "--lens", lens, "--order", "0"]`.
6. For each `(header, operation)` in `{LSH_REVIEW_NAME_STATUS: name-status, LSH_REVIEW_NUMSTAT: numstat}`: Run
   `["inspect-candidate"] + inspection + ["--operation", operation]` into `expected` (Fatal on error); `block` must
   contain `header + "\n" + TrimSpace(expected) + "\n" + header + "_END\n"`.
7. `manifest = preflight["changed_path_manifest"]` (`[]any`) must be non-empty. For each `index, entry`: Run
   `["inspect-candidate"] + inspection + ["--operation", "patch", "--path-index", "<index>"]`; `block` must contain
   `"LSH_REVIEW_PATCH <index> <entry.path>\n" + TrimSpace(expected) + "\nLSH_REVIEW_PATCH_END\n"`.
8. `block` ends with `LSH_REVIEW_CONTEXT_END\n`.

### Test: `TestReviewLensContextRefusesUnboundInput` (7 subtests)

`reviewEnabledHome`; inspect binding; `lens`. For each row, Run `argv` into `output`: `err` must be non-nil and contain
`want`, and `output` must not contain `LSH_REVIEW_`.

| Subtest | `argv` | `want` |
|---|---|---|
| `missing lens` | `["lens-context"] + lensContextArgv(args, "")` without its last 2 elements (no `--lens` at all) | `requires the exact provider-issued` |
| `missing context` | `["lens-context", "--lens", lens]` | `requires the exact provider-issued` |
| `malformed context` | `["lens-context"] + lensContextArgv(args with --repository-context value replaced by "not-a-handle", lens)` | `rctx2_binding_unusable` |
| `unknown context` | same, value `"rctx1_" + 64×"0"` | `rctx2_binding_unusable` |
| `unselected lens` | `["lens-context"] + lensContextArgv(args, "review-nonexistent")` | `lens_context_lens_not_selected` |
| `positional` | `["lens-context"] + lensContextArgv(args, lens) + ["HEAD"]` | `requires the exact provider-issued` |
| `unknown flag` | `["lens-context"] + lensContextArgv(args, lens) + ["--order", "0"]` | `flag provided but not defined` |

"Value replaced" = a copy of `args` whose element after the first `--repository-context` is replaced (local helper
`replaceArgValue(args, name, value) []string`, names free; leaves `args` unchanged; a missing flag means no change).

### Test: `TestNegotiatedStartRefusesOverBudgetCandidateWithoutPersistingAuthority`

1. `home = reviewEnabledHome`; repo; `writeOverByteBudgetLensContextCandidate`; `authorityBefore` = tree snapshot of
   the authority root; `homeBefore` = tree map of `home`.
2. Negotiated START (`lens-context-budget`) into `output`: a full budget START refusal; `err` also contains `no review
   authority was created`; `Failure.Cause` contains `chained sequence of smaller reviewable commits` and `lsh review
   status`.
3. `output` does not contain `LSH_REVIEW_`; authority tree snapshot unchanged; home tree map unchanged.

### Test: `TestNegotiatedStartRefusesOverBudgetDependencyLocks`

1. `reviewEnabledHome`; repo; `body = 80000×"oversized dependency evidence\n"`; write `package-lock.json` and
   `nested/package-lock.json` (new) with it. `before` = porcelain.
2. Negotiated START (`lock-budget`) into `output`: typed failure with `Code == lens_context_budget_exceeded` and
   `MutationOutcome == not_started` (Fatal `oversized dependency locks must refuse before authority creation`).
3. `output` does not contain `LSH_REVIEW_`; porcelain unchanged.

### Test: `TestNegotiatedStatusStopsDeterministicLensContextBudgetWithoutMutation`

1. `home = reviewEnabledHome`; repo; `writeOverByteBudgetLensContextCandidate`; `record =
   startCompactAuthorityWithoutFacadeChecks(t, repo, "lens-context-status-budget")`; `handle =
   deriveLensContextHandle`. `before` = tree map of the authority root; `homeBefore` = tree map of `home`;
   `worktreeBefore` = porcelain.
2. Run lens-context argv `(handle, record.State.LineageID, record.State.InitialSnapshot.Identity,
   record.State.CapturePhaseRevision, record.State.SelectedLenses[0])` into `ctxOut`: `err` contains
   `lens_context_budget_exceeded`; `ctxOut` is empty; both tree maps unchanged.
3. `status = explicitFrozenReviewingStatus(t, repo, lineage)`: `Action == "stop"`; `NextTransition` non-nil with
   `Kind == stop`, `ReasonCode == "lens_context_budget_exceeded"`, `Execute == nil`, `Collect == nil`; `Forecast`
   non-nil with `Horizon == terminal`. `Authority` non-nil with `Revision == record.Revision` and `State ==
   reviewing`; `Frozen` non-nil with `CorrectionBudget == record.State.CorrectionBudget`.
4. Both tree maps unchanged again; porcelain unchanged.

### Test: `TestNegotiatedStatusReoffersEmptyReviewerResultWithoutBudgetTerminal`

1. **`reviewModeHome`** (not enabled); `(repo, started, _, record) = newArtifactReview(t, false)`; write an empty file
   (`nil` bytes, 0o600) to `TempDir/empty-reviewer-result.json`.
2. Capture `["--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity,
   "--lens", record.State.SelectedLenses[0], "--order", "0", "--input", path]` to `io.Discard` must fail.
3. `status = explicitFrozenReviewingStatus(t, repo, started.LineageID)`: `NextTransition` non-nil, `Kind == collect`,
   `ReasonCode == "reviewer_results_required"`, `Collect` non-nil with exactly one input whose `Name ==
   "reviewer_result"`.

### Test: `TestReviewLensContextDependencyLocksKeepFrozenPatches`

1. `reviewEnabledHome`; repo. `paths = [package-lock.json, nested/npm-shrinkwrap.json, pnpm-lock.yaml, yarn.lock,
   go.sum, Cargo.lock]`; each = `base dependency marker\n` (new); `git commit -qm "base dependency locks"`; each =
   `candidate dependency marker\n` (known).
2. `started = runNegotiatedReviewStart(t, repo, "dependency-lock-evidence")`. Then each path = `live dependency
   marker\n` (known; live bytes must not leak into frozen evidence).
3. `block = lensContextBlock(t, [--cwd repo, --repository-context, --lineage, --target, --expected-revision from
   started.RepositoryContext/LineageID], started.SelectedLenses[0])`.
4. For each path: `header = "LSH_REVIEW_PATCH <lensContextManifestIndex(path)> <path>"`; the text after `header +
   "\n"` must exist (Fatal `dependency lock … lost its full frozen patch`) and run up to a `"\nLSH_REVIEW_PATCH_END\n"`;
   that patch contains `-base dependency marker` and `+candidate dependency marker` and not `live dependency marker`;
   `lensContextGeneratedSection(block, path)` must report not found.
5. Every entry of the preflight's `changed_path_manifest` has `generated == true`.

### Test: `TestReviewLensContextSummarizesGeneratedPathsAndOmitsTheirPatches` (1 subtest)

1. `reviewEnabledHome`; repo; `writeGeneratedSummaryCandidateFixture`; `block = runGeneratedSummaryLensContext(t,
   repo, "generated-summary")`.
2. Subtest named by the path `internal/render/testdata/golden/rendered.golden`: `assertGeneratedSummary(block,
   {path, status "A", additions 1, deletions 0, requireNewObjectID true})`.
3. For `(go.sum, "+new dependency line")` and `(web/package-lock.json, "+package-lock line")`: `block` contains
   `"LSH_REVIEW_PATCH <index> <path>\n"` and the added marker.
4. `block` contains `"LSH_REVIEW_PATCH <index> internal/auth/token.go\n"` and `+func Token() string`.
5. Every manifest entry: `generated` (bool, absent = false) equals `path != "internal/auth/token.go"`.
6. `instruction = lensContextSection(block, "LSH_REVIEW_INSTRUCTION")` must be found; contains `generated` and
   `content hunks`; must not contain `changed paths are present in full`.

### Test: `TestReviewLensContextGeneratedSummaryKeepsDeletionEvidenceAndNearMissPatches`

1. `reviewEnabledHome`; repo; `yarn.lock` = `80×"yarn dependency line\n"` (new); `git commit -qm "base yarn
   lockfile"`; `git rm -q -- yarn.lock`; `tools/go.mod` = `module example.com/tools\n\ngo 1.22\n` (new);
   `docs/yarn.lock.example` = `# authored example, not a lockfile\n` (new).
2. `block = runGeneratedSummaryLensContext(t, repo, "generated-summary-deletion")`.
3. `block` contains `"LSH_REVIEW_PATCH <index> yarn.lock\n"`, contains `deleted file mode`, and contains `-yarn
   dependency line\n` exactly 80 times.
4. For `tools/go.mod` and `docs/yarn.lock.example`: no generated section, and `block` contains `"LSH_REVIEW_PATCH
   <index> <path>\n"`.

### Test: `TestReviewLensContextAfterCollectionClosesNamesTheFindingsSurface`

1. `reviewEnabledHome`; repo; `started = startHighRiskCLIReview`. `captureCleanCLIReviewerResult` for orders 0 to 2
   (throwaway buffers); order 3 via `captureCLIReviewerResultWithFindings` with `[{ID: "R3-001", Location:
   "internal/auth/session.go:4", Severity: "CRITICAL", Claim: "the candidate introduces an observable authentication
   failure", ProofRefs: ["the changed line deterministically causes the reproduced failure"], det, intro}]`;
   `corroborateRefuterClaimsForTest`.
2. Store; load; `State.State` must be `correction_required`.
3. `handle = RT.DeriveReviewRepositoryContextHandle(ctx, repo, {LineageID: started.LineageID, TargetIdentity:
   started.TargetIdentity, Revision: record.State.CapturePhaseRevision})`.
4. Run lens-context argv `(handle, started.LineageID, started.TargetIdentity, record.State.CapturePhaseRevision,
   started.SelectedLenses[0])` must fail; `errors.As` to `*reviewLensContextError` with `Code ==
   "lens_context_unavailable_after_collection"`; `Action` contains `next_transition.correction_request.findings` and
   `reviewNextTransitionRefreshCommand`.

### Test: `TestReviewLensContextLeavesRepositoryUntouched`

`reviewEnabledHome`; inspect binding; `before = [porcelain, git rev-parse HEAD]`; `lensContextBlock(args, lens)`
(output discarded); `after` the same pair must equal `before`.

### Test: `TestReviewLensContextIsEphemeralAndDoesNotPersistDeliveryState`

`reviewEnabledHome`; `(repo, args, record, _)` inspect binding; store for `record.State.LineageID`; `before =
os.ReadFile(store.StatePath())`. Run `["lens-context"] + lensContextArgv(args, lens)`: no error and non-empty output.
`after` state bytes equal `before` (and the read succeeds); `<store.Dir>/lens-contexts` must not exist
(`os.IsNotExist`).

### Test: `TestReviewLensContextStandsAloneAsTheReviewerInstruction` (1 subtest)

`reviewEnabledHome`; `(_, args, record, _)` inspect binding. One subtest per `record.State.SelectedLenses` entry,
named by the lens (today only `review-reliability`):
1. `block = lensContextBlock(args, lens)`; `instruction = lensContextSection(block, "LSH_REVIEW_INSTRUCTION")` found.
2. `(title, focus, ok) = RT.LensMandate(lens)`; `ok` true; `instruction` contains `title` and `focus`.
3. `instruction` contains each of: `complete and only`, `working tree`, `complete unique unordered set`, `path:line or
   path:start-end`, `exactly as it appears in the changed-path manifest`, `host:port`, `validated against the frozen
   repository`, `entirely within lines this candidate changed`, `one unchanged context line in the span`, `never
   reproduce that token`, `describe it in words and cite the manifest file and line`; and does not contain
   `subject_hash`.
4. `schema = lensContextSection(block, "LSH_REVIEW_RESULT_SCHEMA")` found; `TrimSpace(schema) ==
   TrimSpace(RT.ReviewerResultSchema)`.
5. `strings.Index(block, "LSH_REVIEW_INSTRUCTION") <= strings.Index(block, "LSH_REVIEW_NAME_STATUS")` (Fatal
   `instruction appears after the evidence` otherwise); `block` ends with `LSH_REVIEW_CONTEXT_END\n`.

### Test: `TestReviewLensContextInstructionAppliesSeverityRules`

`reviewEnabledHome`; inspect binding; `block = lensContextBlock(args, lens)`; instruction section found; it contains
each of these 15 strings:
`must be caused by this change`; `does not already happen at the baseline`; `reachable with realistic input`; `was
not asked to change`; `out-of-domain values`; `at most WARNING`; `ignoring an explicit option or argument while
reporting success`; `unrequested changes to existing command output or messages`; `must also name its observable
harm`; `a concrete violation of the requested behavior`; `a regression on input or state that was valid at the
baseline`; `is not harm by itself and is at most WARNING`; `at most WARNING unless the finding also shows a concrete
violation of the requested behavior or a regression on input or state that was valid at the baseline.`; `is a
regression even when nothing prohibited it`; `is not a regression merely because its results differ from the
baseline`.

### Test: `TestNegotiatedStartLeavesNoAuthorityStatusCanOnlyRefuse`

`reviewEnabledHome`; repo; `writeLensContextPathFixture(t, repo, 60)`; `started = runNegotiatedReviewStart(t, repo,
"large-candidate-reviewable")`; at least one lens selected. `status = explicitFrozenReviewingStatus(lineage)`:
`NextTransition` non-nil and `Kind != stop`.

### Test: `TestReviewLensContextAdmitsManyPathsFarUnderByteBudget`

`reviewEnabledHome`; repo; `writeLensContextPathFixture(t, repo, 33)`; `started = runNegotiatedReviewStart(t, repo,
"lens-context-small-paths")`. Run lens-context argv `(RepositoryContext.Handle, LineageID,
RepositoryContext.TargetIdentity, RepositoryContext.Revision, SelectedLenses[0])` succeeds; `output.Len() <=
reviewLensContextByteBudget/8` (524,288). Log `33-path reviewer block = <n> bytes of the <budget> byte budget`.

---

## File 4: `review_lens_block_assembly_test.go` (8 tests from review_lens_context; package seams)

Local helper (names free): `lensContextBudgetInspector{frozen RT.FrozenCandidateContext}` implementing
`reviewLensCandidateInspector`: `FrozenCandidateContext()` returns `frozen`; `Inspect` returns `(nil, nil)`; `Close`
returns nil.

### Test: `TestReviewLensContextRefusesEmptyPatchForContentChangingPath`

`reviewEnabledHome`; inspect binding; `deps = reviewLensContextDependencies()`; `deps.inspect` returns `(nil, nil)` for
operation `patch` and delegates to `inspector.Inspect(ctx, operation, pathIndex, side)` otherwise. `(block, err) =
runReviewLensContext(lensContextArgv(args, lens), io.Discard, deps)`: `err` contains `lens_context_empty_patch`;
`len(block) == 0`.

### Test: `TestReviewLensContextCarriesAggregateDeadline`

`reviewEnabledHome`; inspect binding; `deps = reviewLensContextDependencies()` with `deps.timeout = 0`. `(block, err) =
runReviewLensContext(lensContextArgv(args, lens), io.Discard, deps)`: `err` contains `lens_context_deadline_exceeded`;
`block` empty; `err.Error()` equals exactly `"lens_context_deadline_exceeded: provider-owned reviewer lens context was
not produced; " + reviewLensContextDeadlineAction`; and it contains `execute the returned transition once`, `if the same
lens slot reaches the same deadline again`, `split the candidate into a chained sequence of smaller reviewable commits`
and `reviewNextTransitionRefreshCommand`.

### Test: `TestReviewLensContextRecoveryGuidanceRefreshesThenExecutesNextTransition` (3 subtests; no HOME helper)

| Subtest | action constant | command it must contain |
|---|---|---|
| `evidence capacity` | `reviewLensContextBudgetAction` | `reviewNextTransitionRefreshCommand` |
| `start capacity` | `reviewLensContextStartBudgetAction` | `reviewLensContextStartBudgetRefreshCommand` |
| `deadline` | `reviewLensContextDeadlineAction` | `reviewNextTransitionRefreshCommand` |

Each action contains its command, `refresh the exact native next transition` and `execute the returned transition`,
and does not contain `start a review`.

### Test: `TestReviewLensContextCleanupClassifiesCleanupFailureIndependentlyOfOperationContext` (2 subtests; no HOME helper)

Contexts: `canceled` = a `context.WithCancel` context already canceled; `expired` = `context.WithTimeout(…, 0)`.

| Subtest | ctx | close error |
|---|---|---|
| `canceled` | canceled | `errors.New("close canceled inspector")` |
| `deadline exceeded` | expired | `errors.New("close expired inspector")` |

`(result, err) = reviewLensContextCleanup(ctx, "reviewer context", nil, func() error { return closeErr })`: `result ==
""` (zeroed); `errors.As` to `*reviewLensContextError` with `Code == "lens_context_inspection_failed"`; `errors.Is(err,
closeErr)`.

### Test: `TestReviewLensContextCallersFailClosedOnInspectorCleanupFailure` (4 subtests)

`reviewEnabledHome`; `cleanupErr = errors.New("close inspector")`. Two callers × `operation in [false, true]`; both
iterations of a caller use the caller's name, so the subtests are `lens_context`, `lens_context#01`,
`provider_materialization`, `provider_materialization#01` (keep that order: caller outer, `false` then `true`).
Each subtest:
1. A fresh inspect binding `(repo, args, _, _)`; `handle`, `lens` from it; `binding = RT.ReviewRepositoryContextBinding{
   LineageID: value after --lineage, TargetIdentity: value after --target, Revision: value after --expected-revision}`;
   `lensArgs = ["--cwd", repo, "--repository-context", handle, "--lens", lens, "--lineage", LineageID, "--target",
   TargetIdentity, "--expected-revision", Revision]`.
2. `deps = reviewLensContextDependencies()`; `deps.close` first calls `inspector.Close()` (returning its error if any),
   then returns `cleanupErr`. When `operation`, wrap `deps.inspect`: `patch` → `(nil, nil)`, otherwise the original.
3. Callers:
   - `lens context`: `(payload, err) = runReviewLensContext(["--cwd", repo] + lensArgs, io.Discard, deps)`; "zero" =
     `payload == nil`.
   - `provider materialization`: `(request, err) = reviewProviderMaterialize(ctx, deps, repo, handle, lens,
     binding)`; "zero" = `request.Store.Dir == ""`, `request.Binding == reviewLensContextBinding{}`, `request.Subject ==
     RT.ArtifactSubject{}` and `len(request.Invocation.Prompt()) == 0`.
4. Fatal `cleanup did not zero the result` unless zero. When not `operation`: `errors.Is(err, cleanupErr)`. When
   `operation`: `errors.As` to `*reviewLensContextError` with `Code == "lens_context_empty_patch"` **and**
   `errors.Is(err, cleanupErr)`.

### Test: `TestReviewProviderRefuterRolePromptRequiresObservableHarm` (no HOME helper)

`refuter = reviewProviderRoleContractFor(reviewProviderRoleRefuter)`. For runtime `claude-code` (a one-element list):
`prompt = reviewProviderRolePrompt(refuter, runtimeBudgetRolePromptRequest(""), "claude-code")`; it contains each of:
`must also name its observable harm`; `is not harm by itself and is at most WARNING`; `at most WARNING unless the
finding also shows a concrete violation of the requested behavior or a regression on input or state that was valid at
the baseline.`; `is a regression even when nothing prohibited it`; `ignoring an explicit option or argument while
reporting success`; `it demonstrates no observable harm`; `Inconclusive is not a severity downgrade: it still opens a
correction`; `only when the supplied evidence cannot decide`.

### Test: `TestReviewLensContextBudgetProbeReportsFailureInsteadOfUnderBudget` (2 subtests)

1. `reviewEnabledHome`; repo; `writeLensContextPathFixture(t, repo, 4)` (see File 3); `started = runNegotiatedReviewStart(t,
   repo, "budget-probe-failure")`; store; load.
2. `reviewLensContextStatusBudgetExhausted(ctx, repo, record.State, record.Revision, "")` must be false.
3. Subtests, each calling `(outcome, err) = reviewLensContextBudgetProbe(ctx, depsFor(reviewLensContextDependencies()),
   repo, record.State, record.Revision, "")`; `err` must be non-nil and `outcome == reviewLensContextUnproven`:

| Subtest | deps change |
|---|---|
| `candidate preparation fails` | `prepare` returns `(nil, errors.New("frozen trees are unreachable"))` |
| `repository context is unreachable` | `timeout = time.Nanosecond` |

### Test: `TestLensContextBlockOnTheCapStaysWithinTheCap` (no HOME helper)

1. `runtime = "claude-code"`; `budget = reviewLensContextRuntimeBudget(runtime)` (204,800). `frozen =
   RT.FrozenCandidateContext{BaseTree: "sha256:base", CandidateTree: "sha256:candidate", ChangedPathManifest:
   [{Path: "alpha.go"}]}`.
2. `deps = reviewLensContextDeps{inspect: …}` (all other fields zero): `name-status` → `M\talpha.go\n`; `numstat` →
   `1\t0\talpha.go\n`; anything else → error `unexpected inspection <q>`.
3. `binding = reviewLensContextBinding{Lineage: "lineage", Target: "sha256:target", Lens: "review-reliability", Order:
   0, Revision: "sha256:revision", RepositoryContext: "rctx2_handle", SubjectHash: "sha256:subject"}`.
4. `build(n)`: `patch = "+" + (n-1)×"a"` (n bytes); a copy of `deps` whose `inspect` returns `patch` for `patch` and
   delegates otherwise; return `reviewLensContextBlock(ctx, scoped, lensContextBudgetInspector{frozen}, binding,
   RT.ArtifactSubject{SubjectHash: "sha256:subject"}, frozen, runtime)`.
5. Binary search the largest admitted `n`: `low, high = 1, budget`; while `low < high`: `probe = (low+high+1)/2`; error
   → `high = probe-1`, else `low = probe`.
6. `block = build(low)` must succeed; it ends with `"LSH_REVIEW_CONTEXT_END\n"`; and `len(block) <= budget` (Fatal
   names the overshoot and the terminator length `len(reviewLensContextTerminator)+1`).

---

## File 5: `review_reviewer_evidence_budget_e2e_test.go` (7 tests from review_runtime_budget, 2 from review_budget_before_consent)

Local helpers (names free):
- `writeRuntimeBudgetUnderCandidate(t, repo) int64` = `writeRuntimeBudgetCandidate(t, repo,
  "runtime-budget-under.txt", 4000)` (116,000 bytes; no guard).
- `writeRuntimeBudgetManyPathCandidate(t, repo string, paths int) int64`: `body = 200×"runtime budget evidence
  line\n"`; for `index` in `0 … paths-1`: name `internal/plan<index %02d>/plan.go` when `index < 13`, otherwise
  `docs/plan-<index %02d>.md`; write it (new, 0644); sum the file sizes. Fatal `many-path fixture is …` unless `cap <
  total < ceiling`. Return the total (487,200 for 84).
- `writeRuntimeBudgetEscapedCandidate(t, repo) int64`: `runtime-budget-escaped.txt` = `5000×(28×"\"" + "\n")` (new);
  Fatal `escaped fixture is … raw bytes; it must stay under …` unless `size < cap`; return 145,000.
- `requireStartLensBudgetRefusal(t, err error, stdout []byte) ReviewIntegrationFailure`: if `stdout` contains
  `"consent_required"` (with the quotes), `decodeConsentQuestion(stdout)` and Fatal `START requested consent before
  refusing: schema=… blocking=… risk=… error=…`. Require a typed failure (Fatal `START = …, want a typed budget
  refusal`). Strict-decode `stdout` into `envelope`; Fatal unless `reflect.DeepEqual(envelope, failure.Failure)`,
  `Code == "lens_context_budget_exceeded"`, `MutationOutcome == not_started`, `Phase == "preflight"`, `NextAction ==
  "stop"`, `AuthorityApplicability == "not_evaluated"`. Log `START refused with <code> (<outcome>)`. Return
  `envelope`.

"Authority and home unchanged" = the tree snapshot of the authority root is unchanged and the tree map of `home` is
unchanged (both taken before the action).

### Test: `TestNegotiatedStartRuntimeBudgetRefusesOver200KiBCandidateWithoutAuthority`

`home = reviewEnabledHome`; repo; `writeRuntimeBudgetOverCandidate`; snapshots. Negotiated START
(`runtime-budget-start`) into `output`: a full budget START refusal; `err` contains `no review authority was created`;
`output` does not contain `LSH_REVIEW_`; authority and home unchanged.

### Test: `TestNegotiatedStatusRuntimeBudgetClassifiesLegacyOverBudgetLineage`

1. `home = reviewEnabledHome`; repo; `writeRuntimeBudgetOverCandidate`; `record =
   startCompactAuthorityWithoutFacadeChecks(t, repo, "runtime-budget-status-legacy")`; `handle =
   deriveLensContextHandle`. `before` = tree map of the authority root; `homeBefore` = tree map of `home`.
2. Run lens-context argv `(handle, LineageID, InitialSnapshot.Identity, CapturePhaseRevision, SelectedLenses[0])`:
   `err` contains `lens_context_budget_exceeded`; stdout empty; both tree maps unchanged.
3. `status = explicitFrozenReviewingStatus(lineage)`: `Action == stop`; `NextTransition` non-nil, `Kind == stop`,
   `ReasonCode == "lens_context_budget_exceeded"`, `Execute == nil`, `Collect == nil`; `Forecast` non-nil with
   `Horizon == terminal`. Both tree maps unchanged again.

### Test: `TestNegotiatedStartRuntimeBudgetAdmitsCandidateUnder200KiB`

`reviewEnabledHome`; repo; `writeRuntimeBudgetUnderCandidate`; `started = runNegotiatedReviewStart(t, repo,
"runtime-budget-under")`. Run lens-context argv `(RepositoryContext.Handle, LineageID, RepositoryContext.TargetIdentity,
RepositoryContext.Revision, SelectedLenses[0])` succeeds; `0 < output.Len() <= 204800`.

### Test: `TestNegotiatedStartRuntimeBudgetRefusesManySmallPathsInAggregate`

`home = reviewEnabledHome`; repo; `writeRuntimeBudgetManyPathCandidate(t, repo, 84)`; snapshots. Negotiated START
(`runtime-budget-many-paths`): a budget START refusal (not the "full" form: `NextAction`/`Code` beyond the message are
not checked); authority and home unchanged.

### Test: `TestNegotiatedStartAdmitsGeneratedDominatedCandidateEveryRoleCanMaterialize`

1. `reviewEnabledHome`; repo; `testdata/golden/review-runtime.golden` = `5000×"generated fixture entry with opaque
   content that is irrelevant to authored review evidence\n"` (new); `internal/auth/token.go` = `package auth\n\nfunc
   Token() string { return "candidate" }\n` (new). Fatal unless the golden's size `> 204800`.
2. `started = runNegotiatedReviewStart(t, repo, "runtime-budget-generated")`; at least one lens.
3. `snapshot = RT.SnapshotBuilder{Repo: repo}.Build(ctx, RT.Target{Kind: RT.TargetCurrentChanges, IntendedUntracked:
   []string{}})`; `evidence = reviewProviderMaterializeEvidence(ctx, repo, "claude-code", snapshot)` must succeed; the
   sum of `len(Path) + len(Content)` over all items must be `<= 204800`.

### Test: `TestNegotiatedStartRuntimeBudgetRefusesEscapedOverBudgetCandidate`

`home = reviewEnabledHome`; repo; `writeRuntimeBudgetEscapedCandidate`; snapshots. Negotiated START
(`runtime-budget-escaped`): a full budget START refusal; authority and home unchanged.

### Test: `TestNegotiatedStartRuntimeBudgetRefusesOverBudgetFrozenPolicy`

`home = reviewEnabledHome`; repo; `writeRuntimeBudgetCandidate(t, repo, "runtime-budget-policy.txt", 200)`; `policy =
TempDir/policy.md` = `5000×"frozen review policy line\n"` (0644); snapshots. Negotiated START
(`runtime-budget-policy`, `"--policy", policy`): a budget START refusal (message, typed, not_started, preflight);
authority and home unchanged.

### Test: `TestCommittedStartChecksLensBudgetBeforeConsent` (3 subtests)

1. `home = reviewEnabledHome`; repo; `base = TrimSpace(git rev-parse HEAD)`; `writeRuntimeBudgetOverCandidate`; `git
   commit -qm "large committed change"`; `scripts/deploy.sh` = `echo deploy\n` (new, 0644); `git commit -qm
   "high-risk committed change"`.
2. `args = boundNegotiatedStartArgs(t, ["start", "--contract", V2, "--cwd", repo, "--base-ref", base, "--lineage",
   "review-budget-before-consent"])` (built once, shared by the subtests; copy before appending).
3. Subtests, in order `relay`, `granted`, `interactive` (same repo and home):
   1. `startArgs = args`, plus `["--consent", mode]` unless `interactive`.
   2. `console = stubReviewConsole(t, mode == "interactive", "1\n")`; `stderr = captureReviewProcessStderr(t)`; `store =
      filepath.Dir(authority root)` (`<git-common-dir>/lsh`); `storeBefore` = tree snapshot of `store`; `homeBefore` =
      tree snapshot of `home`.
   3. Run `startArgs` into `stdout`. **Errorf** when `stderr()` is non-empty; **Errorf** when `console.Len() != 0`;
      **Errorf** `over-budget START wrote review state` when either tree snapshot changed (otherwise Log).
   4. `envelope = requireStartLensBudgetRefusal(t, err, stdout)`.
   5. Only for `relay`: the text after the first `by running \`` in `envelope.Cause`, up to the next backtick, must
      exist and equal `"lsh review status --contract " + V2 + " --next-transition --base-ref HEAD~1 --committed-only"`.
      `t.Chdir(repo)`; `words = SplitPrintedCommandWords(command)`; Run `words[2:]` (drops `lsh review`) into
      `statusOut` (Fatal on error); strict decode as `ReviewTargetStatusResult`; `NextTransition` and
      `NextTransition.Execute` non-nil. `questionOut = runConsentRelayStart(t, invocationArgs(t,
      NextTransition.Execute.Command))`; `question = decodeConsentQuestion(questionOut)`: `Validate()` nil, `Action ==
      "consent_required"`, `Blocking`, `ChangedFiles == 1`. Then Fatal unless `console.Len() == 0` and both tree
      snapshots still equal their befores.

### Test: `TestLiveStartChecksLensBudgetBeforeConsent` (2 subtests)

| Subtest | projection | porcelain XY |
|---|---|---|
| `staged` | `staged` | `M.` |
| `unstaged` | `workspace` | `.M` |

Each subtest:
1. `home = reviewEnabledHome`; repo; `size = writeRuntimeBudgetCandidate(t, repo, "tracked.txt", 14000)` (known);
   Fatal unless `cap < size < ceiling`. For `staged`: `git add -- tracked.txt`.
2. `args = boundNegotiatedStartArgs(t, ["start", "--contract", V2, "--cwd", repo, "--projection", projection,
   "--lineage", "review-live-budget-before-consent", "--consent", "relay"])`.
3. `console = stubReviewConsole(t, true, "1\n")`; `stderr = captureReviewProcessStderr(t)`; store/home tree snapshots
   as above.
4. `status()` = `git --no-optional-locks status --porcelain=v2 --untracked-files=all`; `fileHashes()` = `git
   hash-object --no-filters -- .git/index .git/HEAD tracked.txt`. `statusBefore` must start with `"1 " + XY + " "` and
   contain exactly one `\n`. Record `treeBefore = git write-tree`, `headBefore = git rev-parse HEAD`, `hashesBefore =
   fileHashes()` (hash before `write-tree` can refresh the index).
5. Run `args` into `stdout`. **Errorf** on non-empty stderr, non-empty console, changed tree snapshots. Then, **Errorf**
   for each that differs, compare in this order: file hashes, status, `git write-tree`, `git rev-parse HEAD`.
6. `requireStartLensBudgetRefusal(t, err, stdout)`.

---

## File 6: `review_correction_budget_stop_e2e_test.go` (6 tests from review_runtime_budget)

Local helpers (names free):
- `driveReviewToOpenTargetedValidationWithCorrection(t, lineage, correctedAlpha string) (repo string, record
  RT.CompactRecord)`:
  1. `repo = initReviewCLIRepo`; `os.WriteFile` (0644) `alpha.go` = `package candidate\n\nfunc Alpha() int { return 1
     }\n` and `beta.go` = `package candidate\n\nfunc Beta() int { return 2 }\n`; `git add alpha.go beta.go`.
  2. Negotiated START (`lineage`, `"--projection", "staged"`) into a buffer (Fatal `start: …`); `started =
     decodeNegotiatedReviewStart`. `captureStarted = ReviewFacadeStartResult{LineageID: started.LineageID,
     TargetIdentity: started.RepositoryContext.TargetIdentity, SelectedLenses: started.SelectedLenses}`.
  3. For each lens index: `captureCLIReviewerResultWithFindings(t, repo, captureStarted, index, findings, throwaway)`
     with `findings = []` except index 0: `[{Location: "alpha.go:3", Severity: "CRITICAL", Claim: "candidate exposes
     the wrong behavior", ProofRefs: ["exact changed hunk", "reproduced candidate failure"], EvidenceClass:
     "deterministic", CausalDisposition: "introduced"}]` (no ID).
  4. `captureCorrectionPlanFromCurrentStatus(t, repo, started.LineageID, 2)`.
  5. `alpha.go` = `correctedAlpha` (0644); `git add alpha.go`.
  6. `(_, record) = discoverCompactFacadeReview(ctx, repo, lineage, false)` (Fatal `discover open correction
     authority`); `State.State` must be `correction_required`. Return `(repo, record)`.
- `inBudgetCorrection` constant = `package candidate\n\nfunc Alpha() int { return 10 }\n`.
- `overBudgetCorrection(t) string` = `"package candidate\n\nfunc Alpha() int { return 10 } // " + 6000×"correction
  evidence no runtime can be asked to hold " + "\n"` (312,054 bytes); Fatal unless `cap < len < ceiling`.
- "Correction STATUS" = Run `["status", "--contract", V2, "--cwd", repo, "--lineage", record.State.LineageID,
  "--next-transition", "--projection", "staged", "--agent", "claude-code"]` (Fatal on error); lenient-decode
  `{next_transition: {kind, reason_code}}`.

### Test: `TestOverBudgetCorrectionStopsTypedInsteadOfReofferingTargetedValidation`

`reviewEnabledHome`; drive (`correction-budget-over`, over-budget). Correction STATUS: `kind == "stop"` and
`reason_code == "correction_context_budget_exceeded"`.

### Test: `TestOverBudgetCorrectionNamesAbandonAndTheLineageIsActuallyAbandonable`

1. `reviewEnabledHome`; drive (`correction-budget-abandon`, over-budget); `lineage = record.State.LineageID`.
2. `reviewStopReasonNarration["correction_context_budget_exceeded"]` contains `lsh review abandon` and `cannot fit the
   runtime context budget`.
3. `eligibility = RT.InspectCompactPristineAbandonment(ctx, repo, lineage)`: no error and `Eligible`.
   `reviewCorrectionContextBudgetAction(eligibility, repo, lineage)` contains `eligibility.Revision` and `lineage`.
4. Run `["abandon", "--cwd", repo, "--lineage", lineage, "--expected-revision", eligibility.Revision, "--reason",
   "operator_disposition", "--actor", "maintainer@example.com", "--maintainer-authorization",
   RT.RenderCompactAbandonAuthorization(lineage, eligibility.Revision, eligibility.SnapshotIdentity,
   "maintainer@example.com", "operator_disposition", eligibility.DiscardedWork)]` must succeed.

### Test: `TestOverBudgetCorrectionKeepsInvalidateRefusing`

`reviewEnabledHome`; drive (`correction-budget-invalidate`, over-budget). Run `["invalidate", "--cwd", repo,
"--lineage", lineage, "--expected-revision", record.Revision, "--reason", "candidate cannot fit the runtime budget"]`
must fail.

### Test: `TestCorrectionWithinBudgetStillOffersTargetedValidation`

`reviewEnabledHome`; drive (`correction-budget-under`, in-budget). Correction STATUS: `reason_code !=
"correction_context_budget_exceeded"`, then `kind == "collect"` and `reason_code == "targeted_validation_required"`.

### Test: `TestOverBudgetCorrectionStopCarriesTheReleaseContinuation`

1. `reviewEnabledHome`; drive (`correction-budget-continuation`, over-budget). Correction STATUS into `status`;
   `validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), status)`.
2. Lenient-decode `{next_transition: {kind, reason_code, continuation *{operation, command, agent, detail}}}`.
   `reason_code == "correction_context_budget_exceeded"`; `continuation` non-nil; `operation == "abandon"`; `agent ==
   "claude-code"`; `command == managedAssetsContinuationExecutable() + " review abandon --cwd " +
   reviewTransitionShellWord(repo)`; `detail` contains `binding template`.
3. Run `["abandon", "--cwd", repo]` must fail and its error must contain `--maintainer-authorization`.

### Test: `TestCorrectionBudgetStopOmitsTheContinuationWhenReleaseIsRefused` (no HOME helper)

`reviewCorrectionReleaseContinuation("/repo", "pi", &RT.CompactAbandonEligibility{})` is nil, and
`reviewCorrectionReleaseContinuation("/repo", "pi", nil)` is nil.

---

## File 7: `review_role_evidence_e2e_test.go` (2 tests from review_provider_role_materialize)

### Test: `TestReviewCaptureRefuterMaterializeRefusesCompletePromptOverRuntimeBudget`

1. `reviewEnabledHome`; repo; `runtime-budget-quotes.txt` = `180000×"\"" + "\n"` (new, 0644). `started =
   startFacadeReview(t, repo)`; store; load; `lens = record.State.SelectedLenses[0]`.
2. `result = admittedReviewerResultForTest(t, repo, record, lens, 0)` with `Findings = [{ID: "R3-001", Location:
   "runtime-budget-quotes.txt:1", Severity: "CRITICAL", Claim: "candidate failure", ProofRefs:
   ["runtime-budget-quotes.txt:1 candidate-specific proof"], inf, activated}]`; `writeReviewCLIJSON` to
   `TempDir/result.json`.
3. Capture `["--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity,
   "--lens", lens, "--order", "0", "--input", path]` into a throwaway buffer. Its error is tolerated only when nil or a
   `*reviewLensContextError` with `Code == "lens_context_budget_exceeded"`; anything else is Fatal.
4. Load again (into `record`). `(_, err) = reviewProviderNewRefuterRequest(ctx, repo, store.Dir, record.State,
   record.State.CapturePhaseRevision)`: `errors.As` to `*reviewLensContextError` with `Code ==
   "lens_context_budget_exceeded"`, and its `Error()` contains `split the candidate`.

### Test: `TestReviewProviderMaterializeEvidenceSummarizesGeneratedPaths`

1. `reviewEnabledHome`; repo; `writeGeneratedSummaryCandidateFixture`. `snapshot = RT.SnapshotBuilder{Repo:
   repo}.Build(ctx, RT.Target{Kind: RT.TargetCurrentChanges, IntendedUntracked: []string{}})`; `evidence =
   reviewProviderMaterializeEvidence(ctx, repo, "claude-code", snapshot)` (Fatal `materialize evidence: …`). Index by
   `Path` → `Content`.
2. `internal/render/testdata/golden/rendered.golden` must be present; its content lenient-decodes into a
   `map[string]any` with `generated == true` and `content_omitted == true`.
3. `go.sum` content contains `diff --git` and `+new dependency line`; `web/package-lock.json` content contains `diff
   --git` and `+package-lock line`.
4. `internal/auth/token.go` present and contains `+func Token() string`.

**Dead code, do not recreate:** `piRefuterReview`, `piRefuterBinding`, `piRefuterRawResult` and `recordHasAdmittedRole`
(review_provider_role_materialize) are referenced nowhere.

---

## File 8: `review_collect_closure_e2e_test.go` (6 tests)

### Test: `TestCurrentCaptureResultClosesApprovedLineage` (from review_capture_result_lifecycle)

1. `reviewEnabledHome`; repo; `started = startHighRiskCLIReview`; store.
2. For each `order` in `0 … 3`: Run `["status", "--cwd", repo, "--lineage", started.LineageID, "--contract", V2,
   "--next-transition"]` (Fatal `STATUS before lens <order> capture: …`); strict decode. Fatal unless `Authority`
   non-nil with `LineageID == started.LineageID`; `NextTransition` non-nil with `Kind == collect`, `ReasonCode ==
   "reviewer_results_required"`; `Collect` non-nil with `len(Inputs) == 4 - order`; `Inputs[0].CaptureOperation ==
   "review.capture-result"`. Then `captureCLIReviewerResult(t, repo, started, order)`.
3. `assertApprovedCompactAuthorityBurned(store, started.LineageID)`.

### Test: `TestLastCleanReviewerCaptureNeverStrandsARefuterSlot` (from review_provider_role_materialize)

`reviewEnabledHome`; `(repo, started, store, record) = newArtifactReview(t, false)`; write
`admittedReviewerPayloadForTest(t, repo, record, lens0, 0)` to `TempDir/result.json` (0o600). Capture `["--cwd",
repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity, "--lens", lens0, "--order",
"0", "--input", path]` into `output` (Fatal on error); strict decode as `reviewLastEventClosureResult`: `Operation ==
"review/capture-result"` and `State == approved`. `assertApprovedCompactAuthorityBurned(store, started.LineageID)`.

### Test: `TestLastRecapturedLensDrivesTheCurrentCorrectionPlan` (from review_reopen_admitted)

1. `reviewEnabledHome`; `(repo, started, store, record) = newArtifactReview(t, true)`.
2. For each `(order, lens)` of `record.State.SelectedLenses`: findings empty, except the last order: `[{ID:
   RT.FindingIDPrefixForLens(lens) + "001" (= "R3-001"), Lens: lens (full name, `review-reliability`), Location:
   record.State.InitialSnapshot.Paths[0] + ":1" (= "service-token.ts:1"), Severity: "CRITICAL", Claim: "the final
   reviewed line is incorrect", ProofRefs: ["the changed line was inspected"], det, intro}]`;
   `captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &buf)`.
3. `corroborateRefuterClaimsForTest(t, repo, started.LineageID)`.
4. Load: no error and `State.State == correction_required`. `request = RT.BuildCorrectionPlanRequest(current.State,
   current.State.CapturePhaseRevision)`. `RunReviewCaptureCorrectionPlan(["--cwd", repo, "--lineage",
   started.LineageID, "--target", request.TargetIdentity, "--expected-revision", current.State.CapturePhaseRevision,
   "--request-hash", request.RequestHash, "--correction-lines", "1"], throwaway)` succeeds (Fatal `capture current
   correction plan: …`).
5. Load: no error, `State.ProposedCorrectionLines` non-nil and `*… == 1`.

### Test: `TestPartialCaptureCollectTransitionNeverTerminates` (from review_partial_capture_deadend)

`reviewEnabledHome`; `(repo, lineage, _, _, missing) = partiallyCapturedReview(t)`. Run `["status", "--contract", V2,
"--next-transition", "--cwd", repo, "--lineage", lineage]`; strict decode. `NextTransition` non-nil, `Kind ==
collect`, `ReasonCode == "reviewer_results_required"`, `Collect` non-nil with exactly one input;
`fmt.Sprint(Inputs[0].Arguments)` contains `missing`.

### Test: `TestAbandonQuarantinesPartialReviewWithV2Binding` (from review_partial_capture_deadend)

1. `reviewEnabledHome`; `(repo, lineage, snapshotIdentity, _, _) = partiallyCapturedReview(t)`. `eligibility =
   RT.InspectCompactPristineAbandonment(ctx, repo, lineage)`: no error and `Eligible`.
2. `actor = "maintainer@example.com"`, `reason = "operator_disposition"`; `authorization =
   RT.RenderCompactAbandonAuthorization(lineage, eligibility.Revision, snapshotIdentity, actor, reason,
   eligibility.DiscardedWork)`.
3. Run `["abandon", "--cwd", repo, "--lineage", lineage, "--expected-revision", eligibility.Revision, "--reason",
   reason, "--actor", actor, "--maintainer-authorization", authorization]` (Fatal `review abandon with v2 binding:
   …`); strict decode as `ReviewAbandonResult`.
4. `proof = result.Record.Abandonment` non-nil; `Schema == "lsh.review-abandon-authorization/v2"`;
   `strings.Join(proof.DiscardedWork.CapturedLensResults, ",") == strings.Join(eligibility.DiscardedWork.CapturedLensResults,
   ",")`; `proof.DiscardedWork.FindingsPresent == eligibility.DiscardedWork.FindingsPresent`.
5. `<authority root>/v2/<lineage>` must not exist (`os.IsNotExist`).

### Test: `TestAbandonRefusesBindingWithChangedDiscardedWork` (from review_partial_capture_deadend)

1. `reviewEnabledHome`; `(repo, lineage, snapshotIdentity, _, _) = partiallyCapturedReview(t)`; eligibility: no error,
   `Eligible`, and non-empty `DiscardedWork.CapturedLensResults`.
2. `understated` = a copy of `eligibility.DiscardedWork` with `CapturedLensResults = nil`. Run the same abandon
   command as above (actor `maintainer@example.com`, reason `operator_disposition`, expected revision
   `eligibility.Revision`) with the authorization rendered from `understated` (and `snapshotIdentity`), into a
   throwaway buffer.
3. The error must be non-nil and contain `exact maintainer authorization binding`. `<authority root>/v2/<lineage>`
   must still exist (`os.Stat` succeeds).

**Dead code, do not recreate:** `reviewAuthorityRevisionForTest` (review_partial_capture_deadend) is referenced nowhere.

---

## File 9: `review_slot_occupancy_e2e_test.go` (3 tests from review_slot_conflict_classification)

Local helpers (names free):
- `admittedReviewerRecordEntry(t, store RT.CompactStore, lens string, order int) RT.CompactAdmittedRoleResult`: load;
  return the first `State.AdmittedRoleResults` entry with `Role == RT.CompactRoleLens`, `Lens == lens` and
  `SelectedOrder == order`; Fatal `canonical admitted lens entry … is absent` otherwise.
- `assertReviewerSlotUnchanged(t, store, lens, order, before)`: `after = admittedReviewerRecordEntry(...)`; Fatal
  unless `ArtifactDigest`, `ResultHash` and `Value` bytes all equal `before`'s.
- `assertOccupiedReviewerSlotStatusContinuation(t, err, repo, lineage)`: `message = err.Error()` must contain
  `reviewer_result_slot_occupied`; must contain none of `repository_context_capture_failed`, `retry`, `review
  capture-result`, `review dispose-result`, `review preserve-result`; must contain `reviewNextTransitionRefreshCommand`
  and `authoritative continuation`. Then `RunReviewStatus(["--cwd", repo, "--lineage", lineage, "--contract", V2,
  "--next-transition"])` (Fatal on error); strict decode; `NextTransition` non-nil, `Kind == collect`, `ReasonCode ==
  "reviewer_results_required"`.
- `blockCanonicalAuthorityWrite(t, repo, lineage)`: store; remember `os.Stat(store.Dir)` permissions; `os.Chmod(store.Dir,
  0o500)`; at cleanup restore the original permissions (**Errorf** `restore compact authority permissions` on
  failure).

"Fresh binding copy" = `append([]string{}, binding...)` before appending, so the binding is never aliased.

### Test: `TestOccupiedSlotUsesStatusContinuationForOpaqueCapture`

1. `reviewEnabledHome`; `lineage = "slot-conflict-classification"`; `(binding, _, repo) =
   startedOpaqueCaptureBinding(t, lineage)` (this also chdirs into a temp dir).
2. `first = admissibleOpaqueReviewerResult(t, binding, "first reviewer evidence")`; Capture fresh binding copy +
   `["--input", first]` into `captured` (Fatal `first capture failed`).
3. `lens` = the value after `--lens` in `binding` (Fatal `opaque capture binding omits --lens` when absent). Store;
   `before = admittedReviewerRecordEntry(store, lens, 0)`.
4. The same capture again into `replayed`: no error and `replayed` text equals `captured` text.
5. `second = admissibleOpaqueReviewerResult(t, binding, "second reviewer evidence")`; Capture with it to `io.Discard`
   must fail with `errors.Is(err, RT.ErrCapturedReviewerResultSlotConflict)`.
6. `assertOccupiedReviewerSlotStatusContinuation(err, repo, lineage)`; `assertReviewerSlotUnchanged(store, lens, 0,
   before)`.

### Test: `TestOccupiedSlotUsesStatusContinuationForDirectCapture`

1. `reviewEnabledHome`; `(repo, started, store, record) = newArtifactReview(t, true)`; `input = TempDir/reviewer-result.json`;
   `args = ["--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity,
   "--lens", lens0, "--order", "0", "--input", input]`; write `admittedReviewerPayloadForTest(t, repo, record, lens0,
   0)` to `input` (0o600).
2. Capture `args` into `captured` (Fatal `first capture failed`); `before = admittedReviewerRecordEntry(store, lens0,
   0)`; Capture again into `replayed`: no error, identical text.
3. Overwrite `input` with `admittedReviewerPayloadForTest(t, repo, record, lens0, 0, "different reviewer evidence")`;
   Capture `args` to `io.Discard` must fail with `errors.Is(err, RT.ErrCapturedReviewerResultSlotConflict)`.
4. `assertOccupiedReviewerSlotStatusContinuation(err, repo, started.LineageID)`; `assertReviewerSlotUnchanged(store,
   lens0, 0, before)`.

### Test: `TestGenuineRepositoryContextCaptureFailureKeepsItsCode`

`reviewEnabledHome`; `(binding, _, repo) = startedOpaqueCaptureBinding(t, "slot-conflict-control")`; `result =
admissibleOpaqueReviewerResult(t, binding, "reviewer evidence")`; `blockCanonicalAuthorityWrite(t, repo,
"slot-conflict-control")`. Capture fresh binding copy + `["--input", result]` to `io.Discard` must fail; its error
contains `repository_context_capture_failed` and `retry capture-result with the same exact binding or refresh status`.

---

## File 10: `review_subject_echo_recapture_e2e_test.go` (3 tests from review_binding_mismatch_recapture)

`preserved` = `"; the rejected reviewer payload was preserved at "`. "Cut cause" = take `err.Error()`, trim the suffix
`" [invalid_request]"`, and split at the first `preserved`: the part before is the cause, the part after is the path.
`before`/`after` = `explicitFrozenReviewingStatus(t, repo, started.LineageID)` immediately around the refused capture;
when not `reflect.DeepEqual` → **Errorf**.

### Test: `TestReviewCaptureResultRecapturesSameLensAfterForeignEcho`

1. `reviewEnabledHome`; `(repo, started, _, record) = newArtifactReview(t, false)`; `lens = SelectedLenses[0]`;
   `result = admittedReviewerResultForTest(t, repo, record, lens, 0)`; `foreign =
   writeReviewerOutputWithOptionalEcho(t, result, "sha256:" + 64×"b")`. `args = ["capture-result", "--cwd", repo,
   "--lineage", started.LineageID, "--target", started.TargetIdentity, "--lens", lens, "--order", "0", "--input"]`.
2. `before`; Run `args + foreign` into `refused`; `after` (**Errorf** `foreign echo changed STATUS authority or slot
   offers`). `failure = decodeCaptureRefusalEnvelope(t, err, refused)`.
3. `want = "reviewer artifact admission binding_mismatch: reviewer result echoed a different artifact subject: the
   rejected admission did not consume the lens slot, so re-run the lens and invoke lsh review capture-result again on
   the same lineage with a result that echoes the binding's top-level subject_hash, which is " + result.SubjectHash`.
   Fatal unless: `failure.Cause == want + preserved + "<redacted>"`; cut cause `== want`; the cut path is absolute;
   `err.Error()` ends with `" [invalid_request]"`; `failure.Code == "invalid_request"`; `failure.Phase ==
   "preflight"`; `failure.MutationOutcome == not_started`.
4. `corrected = writeReviewerOutputWithOptionalEcho(t, result, result.SubjectHash)`; Run `args + corrected` into
   `captured` succeeds; strict decode as `reviewLastEventClosureResult`: `Schema ==
   "lsh.review-last-event-closure/v1"`, `Operation == "review/capture-result"`, `LineageID == started.LineageID`,
   `State == approved`.

### Test: `TestReviewCaptureResultRecapturesSameLensAfterBindingMismatch`

1. `reviewEnabledHome`; `(repo, started, _, record) = newArtifactReview(t, true)`; `lens = SelectedLenses[0]`;
   `result = admittedReviewerResultForTest(t, repo, record, lens, 0)`; `otherSubjectHash =
   admittedReviewerResultForTest(t, repo, record, SelectedLenses[1], 1).SubjectHash`; `writeReviewCLIJSON` `result` to
   `TempDir/result.json`.
2. `captureArgs = ["capture-result", "--cwd", repo, "--lineage", started.LineageID, "--target",
   record.State.InitialSnapshot.Identity, "--lens", lens, "--order", "0", "--input", input, "--subject-hash"]`.
3. `before`; Run `captureArgs + otherSubjectHash` into `refused`; `after` (**Errorf** on difference). `failure =
   decodeCaptureRefusalEnvelope(...)`: `Code == "capture_binding_mismatch"`, `Phase == "preflight"`, `NextAction ==
   "review.status"`, `MutationOutcome == not_started`, `RetrySafe` true, `LineageID == started.LineageID`. The error
   contains `review capture subject hash does not match the provider-owned authority; refresh the binding with lsh
   review status --cwd <repo> --contract <same-contract> --next-transition`.
4. Run `captureArgs + result.SubjectHash` into `captured` succeeds; strict decode as `reviewResultArtifact`: `Schema ==
   "lsh.review-result-artifact/v2"`, `AdmissionDecision == completed`, `LineageID == started.LineageID`, `Lens ==
   lens`, `SelectedOrder == 0`, `SubjectHash == result.SubjectHash`.

### Test: `TestReviewCaptureResultRecapturesSameLensAfterEmptyEcho` (2 subtests)

Subtests `empty echo` (echo value `""`) and `null echo` (echo value `nil`, written as JSON `null`); the original
iterates a map, so their order is unspecified; either fixed order is fine. Each:
1. `reviewEnabledHome`; `(repo, started, _, record) = newArtifactReview(t, false)`; `lens`; `result =
   admittedReviewerResultForTest(...)`; `writeReviewCLIJSON` to `TempDir/result.json` the map `{"inspection":
   result.Inspection, "findings": result.Findings, "evidence": result.Evidence, "subject_hash": echo}` (the key is
   present with `""` or `null`).
2. `args` as in the foreign-echo test. `before`; Run `args + path` into `refused`; `after` (**Errorf** `empty echo
   changed STATUS authority or slot offers`). `failure = decodeCaptureRefusalEnvelope(...)`.
3. `want = "reviewer artifact admission incomplete: reviewer result omitted the provider-owned artifact subject: the
   rejected admission did not consume the lens slot, so re-run the lens and invoke lsh review capture-result again on
   the same lineage with a result that echoes the binding's top-level subject_hash, which is " + result.SubjectHash`.
   Fatal unless cut cause `== want`, `failure.Code == "invalid_request"`, `failure.MutationOutcome == not_started`.
4. Run `args + writeReviewerOutputWithOptionalEcho(t, result, result.SubjectHash)` succeeds (output not decoded).

---

## Cross-file dependencies

Checked by compiling the package with the nine originals replaced by an empty `package cli` file (`go test -c -o
/dev/null -gcflags=-e -overlay <map> ./internal/cli`). Every undefined name, with its users outside K16 (basenames
without `_test.go`):

| Name and signature | Defined today in | Used outside K16 by | Used inside K16 by | New home |
|---|---|---|---|---|
| `startHighRiskCLIReview(t *testing.T, repo string) ReviewFacadeStartResult` | review_capture_result_lifecycle | review_artifact, review_last_event_closure (5 calls), review_unachievable_lens_slot (3 calls) (all K15, being rewritten; K15's spec keeps the call), review_atomic_start_e2e (K12, rewritten) | review_capture_result_lifecycle, review_lens_context | File 1 |
| `captureCLIReviewerResult(t *testing.T, repo string, started ReviewFacadeStartResult, order int)` | review_capture_result_lifecycle | review_atomic_start_e2e (K12, rewritten), review_context_e2e (K10, rewritten) | review_capture_result_lifecycle | File 1 |
| `partiallyCapturedReview(t *testing.T) (repo, lineage, snapshotIdentity string, captured []string, missing string)` | review_partial_capture_deadend | review_abandon_message (K19, not yet rewritten; it uses `repo` and `captured`) | review_partial_capture_deadend | File 1 |
| `lensContextBlock(t *testing.T, args []string, lens string) string` | review_lens_context | review_start_untracked_e2e (K12, rewritten; passes `--cwd` twice) | review_lens_context | File 2 |
| `writeGeneratedSummaryCandidateFixture(t *testing.T, repo string)` | review_lens_context | cli_r7_contract (owner-written, kept; `TestContractR7GeneratedSummaryLine`) | review_lens_context, review_provider_role_materialize | File 2 |
| `runGeneratedSummaryLensContext(t *testing.T, repo, lineage string) string` | review_lens_context | cli_r7_contract | review_lens_context | File 2 |
| `lensContextManifestIndex(t *testing.T, block, path string) int` | review_lens_context | cli_r7_contract | review_lens_context | File 2 |

That is seven shared names; keep them with the exact signatures. `cli_r7_contract` depends on the exact fixture of
`writeGeneratedSummaryCandidateFixture` (the golden is added, mode `100644`, `+1/-0`) and on the block format
(`LSH_REVIEW_GENERATED <index> <path>` header followed by one JSON line and `LSH_REVIEW_GENERATED_END`).

K16-internal (used across two original K16 files; names free, but defined once, in File 2):
`startCompactAuthorityWithoutFacadeChecks`, `deriveLensContextHandle` (review_lens_context → review_runtime_budget);
`reviewRuntimeBudgetTestCapBytes`, `reviewRuntimeBudgetTestCeilingBytes`, `writeRuntimeBudgetCandidate`,
`writeRuntimeBudgetOverCandidate` (review_runtime_budget → review_budget_before_consent).

Used inside one original only (names free): `lensContextArgv`, `writeOverByteBudgetLensContextCandidate`,
`lensContextPreflight`, `lensContextGeneratedSection`, `generatedSummaryMetadata`, `generatedSummaryExpectation`,
`assertGeneratedSummary`, `lensContextSection`, `writeLensContextPathFixture`, `replaceArgValue`,
`lensContextBudgetInspector` (review_lens_context); `writeRuntimeBudgetUnderCandidate`,
`writeRuntimeBudgetManyPathCandidate`, `writeRuntimeBudgetEscapedCandidate`,
`driveReviewToOpenTargetedValidationWithCorrection`, `reviewCorrectionBudgetInBudgetCorrection`,
`reviewCorrectionBudgetOverBudgetCorrection` (review_runtime_budget); `requireStartLensBudgetRefusal`
(review_budget_before_consent); `assertOccupiedReviewerSlotStatusContinuation`, `admittedReviewerRecordEntry`,
`assertReviewerSlotUnchanged`, `blockCanonicalAuthorityWrite` (review_slot_conflict_classification). Dead (drop):
`piRefuterReview`, `piRefuterBinding`, `piRefuterRawResult`, `recordHasAdmittedRole`, `reviewAuthorityRevisionForTest`.
`docs/specs/go/cli-r7.md:948-951` lists several of these names (see References); none is cited by a test or prompt.

Declarations K16 uses from units not yet rewritten (they must keep these names when they land): K15
(`newArtifactReview`, `admittedReviewerResultForTest`, `admittedReviewerPayloadForTest`,
`assertApprovedCompactAuthorityBurned`, `captureCleanCLIReviewerResult`, `captureCLIReviewerResultWithFindings`, being
rewritten now with the names kept), K17 (`readLegacyAuthorityTree` in review_invalidate,
`captureCorrectionPlanFromCurrentStatus` in review_correction_plan_request) and K19 (`newCandidateInspectionReview` in
review_inspect_candidate). From kept helper files: `startedOpaqueCaptureBinding` (review_git_trust),
`startFacadeReview`, `corroborateRefuterClaimsForTest`, `prepareReviewFacadeCompactAtomicStart`
(review_test_helpers), `RunReviewStatus` (review_context_entrypoints), `runLegacyFacadeStartForTest`
(review_legacy_start_test_helper). From rewritten units: K0, K6, K11, K13, K14 (see "Shared dependencies").

## References to these files elsewhere in the repo

`git grep` of the nine basenames (all hits are docs; no Go code, script or build file reads these test files by path):
- `docs/specs/go/test-triage.md:82` (the K16 row) and `docs/specs/go/test-triage.tsv` lines 160
  (review_binding_mismatch_recapture), 163 (review_budget_before_consent), 170 (review_capture_result_lifecycle), 223
  (review_lens_context), 252 (review_partial_capture_deadend), 258 (review_provider_role_materialize), 274
  (review_reopen_admitted), 288 (review_runtime_budget), 294 (review_slot_conflict_classification).
- `docs/specs/go/cli-r7.md:948-951` (`review_lens_context_test.go` declares `lensContextArgv`, `lensContextBlock`,
  `lensContextBudgetInspector`, `startCompactAuthorityWithoutFacadeChecks`, `deriveLensContextHandle`,
  `writeGeneratedSummaryCandidateFixture`, `runGeneratedSummaryLensContext`, `lensContextManifestIndex`,
  `lensContextGeneratedSection`, …) → Files 2 and 4; `cli-r7.md:1006-1008` and `:1049` ("existing tests around the
  unit": `review_lens_context_test.go`, `review_runtime_budget_test.go`) → Files 3 to 6.
- `docs/specs/go/cli-r6.md:819` and `:824` ("existing tests around the unit": `review_capture_result_lifecycle_test.go`,
  `review_provider_role_materialize_test.go`) → Files 8 and 7.
- Unit specs naming these files as hosts of shared helpers: `tests-k10.md:128` (`captureCLIReviewerResult`),
  `tests-k12.md:106, 108, 745-746` (`startHighRiskCLIReview`, `captureCLIReviewerResult`, `lensContextBlock`),
  `tests-k15.md:185, 1048` (`startHighRiskCLIReview`) → Files 1 and 2. `tests-k0.md` lists K16 basenames among the
  users of K0 helpers (`reviewModeHome`, `reviewEnabledHome`, `snapshotAuthorityTree`, `reviewCLIAuthorityRoot`,
  `runtimeBudgetRolePromptRequest`, …); `tests-k11.md:978, 985-987`, `tests-k14.md:1028, 1031`, `tests-k13.md:1064`,
  `tests-k15.md:1023-1029` list them as users of their shared helpers. These are user lists, not locations to update.

**Test names cited elsewhere:** none. `git grep` of each of the 53 `Test…` names outside the nine files (including
`docs/specs/prompts/**`, `bench/`, `e2e/`, `skills/`, `internal/assets/`) is empty. The tests read only published data
(`contracts/review-integration/v2/schemas/status-v9.schema.json` through the K13/K6 helpers in File 6); none is
written.

## Done criteria

1. The ten new files compile in package `cli` with the nine originals deleted, and every kept, owner-written, covered
   or already rewritten file compiles unchanged (the seven shared names above exist with the same signatures).
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. Counts: 53 test functions (File 3: 16, File 4: 8, File 5: 9, File 6: 6, File 7: 2, File 8: 6, File 9: 3, File 10:
   3); 27 subtests = 7 (unbound input) + 3 (recovery guidance) + 1 (generated summary) + 2 (cleanup classification) +
   4 (callers fail closed, `lens_context`, `lens_context#01`, `provider_materialization`,
   `provider_materialization#01`) + 1 (stands alone, `review-reliability`) + 2 (budget probe) + 3 (committed START:
   `relay`, `granted`, `interactive`) + 2 (live START: `staged`, `unstaged`) + 2 (empty echo: `empty_echo`,
   `null_echo`).
4. No test skips and none calls `t.Parallel()`. `TestNegotiatedStatusReoffersEmptyReviewerResultWithoutBudgetTerminal`
   still uses `reviewModeHome`; the five no-HOME tests listed in the snapshot call no HOME helper.
5. The dead helpers listed above are not recreated.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capture_result_lifecycle_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_correction_plan_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_git_trust_test.go` | deleted; rewritten as `internal/cli/review_git_trust_refusal_test.go` (`tests-k24.md`) |
| `internal/cli/review_inspect_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_invalidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_lens_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_provider_role_materialize_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_runtime_budget_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
