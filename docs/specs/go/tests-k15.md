# K15: review capture lifecycle tests (part a) in internal/cli

Unit K15 rewrites, clean-room, five inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K15). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive, and
the ten shared declarations listed under "Cross-file dependencies" must keep their exact names and signatures,
because kept files, covered files and other units (K1, K2, K6, K10 to K14, K16 to K19) call them.

**Snapshot.** Branch `feat/own-license-rewrite` at `c40771abb`. All 51 test functions in scope pass today, with 14
subtests (`go test -count=1 -v -run '^(<names>)$' ./internal/cli`, about 29 s; the slowest tests take about 2.4 s
(`TestReviewCaptureResultWaitsForMaintenanceBeforePublication`) and 2.3 s (`TestRecoverySuccessorContinuation`)).
None skips, in a normal run or under `-short`. Exactly one calls `t.Parallel()`:
`TestReviewCaptureResultRejectsSemanticAdmissionBeforePublication` (top level only; it calls no HOME helper and runs
under the package TestMain HOME). Every other test must stay serial: they use `reviewEnabledHome` (`t.Setenv`),
`t.Chdir`, the package seam `reviewProviderAdapterFor`, or swap `os.Stderr`.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file |
|---|---:|---:|---|---|
| review_last_event_closure | 1,151 | 17 (3 subtests) | 6 shared + 2 private + 4 local + 11 probe | `review_capture_fixtures_test.go` (shared), `review_terminal_closure_e2e_test.go` (16), `review_recovery_successor_e2e_test.go` (1) |
| review_artifact | 1,029 | 23 (11 subtests) | 4 shared + 1 local | `review_capture_fixtures_test.go` (shared), `review_capture_admission_e2e_test.go` (18), `review_capture_payload_rules_test.go` (5) |
| review_unachievable_lens_slot | 328 | 3 | 1 local | `review_unachievable_slot_e2e_test.go` (3) |
| review_incident_recapture | 297 | 3 (2 subtests) | 1 const + 2 local | `review_rejected_recapture_e2e_test.go` (3) |
| review_low_risk_lifecycle | 179 | 5 | none | `review_zero_lens_lifecycle_e2e_test.go` (5) |
| **total** | **2,984** | **51 (14 subtests)** | | 8 new files |

Subtest count: 3 (`TestRecoverySuccessorContinuation`) + 4 (semantic admission) + 3 (lens forms) + 2 (slot
classification) + 2 (retired verbs) = 14.

None of the eight names exists in `internal/cli` today, none is proposed in `tests-k0.md` to `tests-k14.md` or
`tests-k20.md` to `tests-k22.md`, and `git grep` of each stem is empty. No name contains an original stem. Every new
file is `package cli` (internal: the tests touch unexported identifiers). The grouping is a proposal; any split is
fine as long as each test and helper lands exactly once. Do not reuse an original basename: the originals are
deleted.

**Names.** Keep every `Test…` name unchanged (one prompt-spec document cites a test location, see "References").
Keep the ten shared declarations with the exact signature. Local helper names are free (none is cited by any
document); the names below are the originals, reuse them or not.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`. Every check is Fatal unless marked **Errorf** (`t.Errorf`, the test goes on).
- `V2` = `ReviewIntegrationContractV2` = `lsh.review-integration/v2`.
- `RT.` abbreviates package `reviewtransaction` (`github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`).
- `n×"c"` means `strings.Repeat("c", n)`.
- "Strict decode" = `decodeStrictReviewJSON` (K0). "Lenient decode" = `json.Unmarshal`, Fatal on error.
- "Run `args`" = `RunReview(args, &buf)` (production dispatcher). "Capture `args`" = `RunReviewCaptureResult(args,
  w)` (production, `review_artifact.go`), where `w` is a fresh buffer or `io.Discard`.
- "Direct START `args`" = `RunReviewFacadeStart(args, &buf)` and "Plain STATUS `args`" = `RunReviewStatus(args,
  &buf)` (kept helper `review_context_entrypoints_test.go`).
- `initReviewCLIRepo` (K0): a fresh repo with one commit `base` containing `tracked.txt` = `base\n` (0644).
- `git X` means `runReviewCLIGit(t, repo, X...)` (K0; Fatal on error, returns stdout).
- `writeReviewStartCandidate(t, repo, path, contents, mode)` (K11) writes the file (creating parents) and runs `git
  add` when Git did not know the path; a known path is only rewritten. "(new)" / "(known)" marks which case applies.
- "Store" = `RT.CompactAuthoritativeStore(context.Background(), repo, lineage)` (Fatal on error); "load" =
  `store.Load()` (Fatal on error unless the step says otherwise). The store directory is
  `<repo>/.git/lsh/review-transactions/v2/<lineage>`; its state file is `review-state.json`
  (`store.StatePath()`).
- "Capture binding (lineage, target, lens, order, input)" = `["--cwd", repo, "--lineage", lineage, "--target",
  target, "--lens", lens, "--order", order, "--input", input]`. Unless stated, `target =
  record.State.InitialSnapshot.Identity`, `lens = record.State.SelectedLenses[0]` and `order = "0"`.
- "Admitted result (lens, order)" = `admittedReviewerResultForTest(t, repo, record, lens, order)` and "admitted
  payload" = `admittedReviewerPayloadForTest(...)` (File 1).
- Finding literal shorthand: `{ID, Location, Severity, Claim, ProofRefs, EvidenceClass, CausalDisposition}` of
  `facadeFinding`; omitted fields are zero. "det" = `RT.EvidenceDeterministic`, "intro" = `RT.CausalIntroduced`.
- Result files: `filepath.Join(t.TempDir(), <name>)`; raw payloads are written with `os.WriteFile(..., 0o600)`;
  values written with `writeReviewCLIJSON` (K0: indented JSON + newline).

### Fixture facts (observed; the tests compute them, they do not hard-code hashes)

| Fixture | Lenses (order) | Risk |
|---|---|---|
| `newArtifactReview(t, false)` (`tracked.txt` = `candidate\n`, known) | `[review-reliability]` | medium, 2 changed lines |
| `newArtifactReview(t, true)` (`service-token.ts` = `candidate\n`, new) | `[review-risk, review-resilience, review-readability, review-reliability]` | high |
| `startHighRiskCLIReview` (K16) | the same four, in that order | high |
| `providerCorrectionReadyWithoutVerificationEvidence` | `[review-reliability]`, lineage `provider-targeted-validator-no-evidence`, no recorded runtime | ends `correction_required`, `FixFindingIDs == [R3-001]`, budget 2 |
| `correctionRequiredForPlanCapture` | the four high-risk lenses | `correction_required`, correction budget 3 |
| `docs/guide.mdx` active MDX | `[review-reliability]` | medium |

Finding ID prefixes (`RT.FindingIDPrefixForLens`): `review-risk` → `R1-`, `review-readability` → `R2-`,
`review-reliability` → `R3-`, `review-resilience` → `R4-`. Lineages started without `--lineage` derive
`review-<16 hex>`.

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `reviewLastEventClosureSchema` | `lsh.review-last-event-closure/v1` |
| `reviewAcknowledgedSchema` | `lsh.review-acknowledged/v1` |
| `reviewApprovedLastEventAcknowledgementAction` | `the approved review completed on the last admitted event and awaits its exact acknowledgement` |
| `reviewResultArtifactSchema` | `lsh.review-result-artifact/v2` |
| `reviewCaptureValidationCaptureOperation` | `review.capture-validation` |
| `reviewCaptureCorrectionPlanOperation` | `review.capture-correction-plan` |
| `reviewCaptureUnachievableCaptureOperation` | `review.capture-unachievable` |
| `ReviewIntegrationConsentSchemaV3` | `lsh.review-integration.consent/v3` |
| `reviewSubmissionValuePlaceholder` | `{{value}}` |
| `reviewNextTransitionExecute` / `Collect` / `Stop` | `execute` / `collect` / `stop` |
| `ReviewMutationNotStarted` | `not_started` |
| `RT.StateReviewing` / `Validating` / `CorrectionRequired` / `Approved` / `Escalated` | `reviewing` / `validating` / `correction_required` / `approved` / `escalated` |
| `RT.RiskLow` / `RiskMedium` / `RiskHigh` | `low` / `medium` / `high` |
| `RT.LensRisk` / `LensReliability` | `review-risk` / `review-reliability` |
| `RT.ArtifactAdmissionCompleted`, `RT.ArtifactInspectionCompleted` | `completed`, `completed` |
| `RT.EvidenceDeterministic` / `EvidenceInferential` | `deterministic` / `inferential` |
| `RT.CausalIntroduced` / `CausalBehaviorActivated` / `CausalPreExisting` / `CausalUnknown` | `introduced` / `behavior-activated` / `pre-existing` / `unknown` |
| `RT.OutcomeCorroborated` / `OutcomeInconclusive` | `corroborated` / `inconclusive` |
| `RT.CompactRoleLens` | `lens` |
| `RT.RecoveryScopeChanged` | `scope_changed` |
| `RT.TargetApplicabilityCurrent` | `current_target` |
| `RT.ProjectionStaged` | `staged` |
| `RT.GatePreCommit` | `pre-commit` |
| `model.AgentClaudeCode` | `claude-code` |

JSON keys the tests reach (struct → keys):
- `reviewLastEventClosureResult`: `schema`, `operation`, `lineage_id`, `state`, `action`,
  `targeted_validator_evidence`/`escalation`/`advisory_findings`/`reviewer_results`/`status_continuation`/
  `acknowledgement` (all omitempty), `store_revision`.
- `reviewAcknowledgedResult`: `schema`, `operation`, `action`, `lineage_id`, `target_identity`, `consumed_revision`,
  `authority`.
- `reviewResultArtifact`: `schema`, `capability`, `path` (omitempty), `reference` (omitempty), `sha256`,
  `lineage_id`, `target_identity`, `lens`, `selected_order`, `subject_hash`, `admission_decision`,
  `downgraded_causal_findings` (omitempty, `[{finding_id, reason}]`), `note` (omitempty).
- `reviewResultDryRun`: `schema`, `operation`, `validation`, `lineage_id`, `lens`, `selected_order`, `subject_hash`,
  `admission_decision`, `downgraded_causal_findings`, `note` (last three omitempty).
- `reviewUnachievableLensCaptureArtifact`: `schema`, `lineage_id`, `target_identity`, `lens`, `selected_order`,
  `reason`, `recorded`. `reviewUnachievableLensWithdrawalArtifact`: `schema`, `lineage_id`, `target_identity`,
  `withdrawn`.
- `facadeReviewerResult`: `subject_hash`, `inspection` (`status`, `paths`, `reason` omitempty), `lens` (omitempty),
  `findings`, `evidence`. `facadeFinding`: `id`, `lens`, `location`, `severity`, `claim`, `proof_refs`,
  `evidence_class`, `causal_disposition` (all omitempty).
- `reviewCapturePreflightResult`: `artifact_subject` (`subject_hash`, …), `changed_path_manifest` (`[{path, …}]`).
- `ReviewTransitionExecution`: `operation`, `command`, `arguments` (`[{name, value, token}]`), `binding`
  (`lineage_id`, `revision`, `target_identity`). `ReviewNextTransition`: `kind`, `reason_code`, `execute`,
  `collect` (`inputs`: `name`, `schema`, `capture_operation`, `arguments`, `submission`, `artifact_subject`, …),
  `unachievable_lens_slots` (`[{lens, selected_order, subject_hash, reason, detail, withdraw{operation, command,
  arguments, binding}}]`).
- `ReviewIntegrationFailure`: `operation`, `phase`, `code`, `mutation_outcome`, `next_action`, `cause`,
  `continuation` (omitempty).

Production functions the tests call directly (non-test files of `internal/cli` unless `RT.`): `RunReview`,
`RunReviewCaptureResult`, `RunReviewCaptureValidation(args, w) error` (`review_provider_role_capture.go`),
`RunReviewCaptureCorrectionPlan(args, w) error` (`review_correction_plan_capture.go`),
`validateReviewerResultPayload(payload []byte) error` and type `*ReviewerResultPayloadError` (field `Code`)
(`review_artifact.go`), `decodeBoundAdmittedReviewerResult(ctx, repo, payload, digest, state RT.CompactState, phase
string, order int, frozen RT.FrozenCandidateContext) (RT.LensResult, RT.ArtifactAdmission, error)`,
`capturedCompactReviewView(ctx, repo, storeDir string, state RT.CompactState, phase string) (RT.CompactReviewView,
[]ReviewTransitionArtifact, error)` (`review_artifact.go`), `facadePayloadHash([]byte) string` (`review_facade.go`),
`reviewTransitionArgumentToken(ReviewTransitionArgument) string` (= `"--" + name with "_"→"-" + "=" + value`),
`reviewTransitionArgumentMap(arguments, operation ...string) (map[string]string, error)`,
`reviewTransitionCommandVerb(operation string) (string, bool)` (`review_next_transition.go`), the methods
`(ReviewTargetStatusResult).Validate()`, and the package seam variable `reviewProviderAdapterFor` (type
`func(reviewerprovider.Contract, model.AgentID) (reviewerprovider.Adapter, error)`). `RT.`:
`CompactAuthoritativeStore`, `CompactStore.Load/.StatePath/.Dir`, `PendingApprovedCompactAcknowledgement(record)
(RT.ApprovedCompactAcknowledgement{LineageID, TargetIdentity, ExpectedRevision, Token, …}, bool)`,
`BuildCorrectionPlanRequest(state, revision) (RT.CorrectionPlanRequest{TargetIdentity, RequestHash,
CorrectionBudget, …}, error)`, `BuildTargetedValidationRequest(ctx, repo, state, revision)
(RT.TargetedValidationRequest{RequestHash, CorrectionTargetIdentity, …}, error)`, `IsCorrectionBudgetExceeded(err)
bool`, `AcquireReviewMaintenanceExclusive(ctx, repo) (*RT.MaintenanceLock, error)` (method `Release() error`),
`ErrAuthorityLockTimeout`, `SnapshotBuilder{Repo}.FrozenCandidateContext(ctx, snapshot)` and
`.IntendedUntrackedInventory(ctx) (_, digest string, error)`, `NewArtifactSubject(state, revision, frozen, lens,
order, "") (subject{SubjectHash}, error)`, `FindingIDPrefixForLens`, `CompactState.Validate()`,
`.CompactReviewView() (view{LensResults[].Findings, Classifications map[id]{Class, Causality}, Outcomes map[id]}, error)`,
`.ActiveAdmittedLensResult(order) (RT.CompactAdmittedRoleResult, bool, error)`, error types
`*RT.ArtifactAdmissionError` (field `Diagnostic *{FindingID, Location, Reason}`) and `*RT.FindingLocationError`,
type `RT.ArtifactAdmissionCausalDowngrade{FindingID, Reason}`, `RT.Finding`, `RT.LensResult`,
`RT.AdvisoryFindingSet{Findings}`, `RT.CompactAdmittedRoleResult{Role, Lens, SelectedOrder, TargetIdentity,
ArtifactDigest, Value json.RawMessage, CapturePhaseRevision}`.

## Shared dependencies (defined elsewhere; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes HOME for the package; the parallel test and tests that call no HOME helper run under it. |
| `reviewEnabledHome`, `initReviewCLIRepo`, `runReviewCLIGit`, `decodeStrictReviewJSON`, `decodeReviewIntegrationFailure(t, payload) ReviewIntegrationFailure`, `writeReviewCLIJSON(t, path, value)`, `recordingProviderAdapter(t, answers ...func() ([]byte, error)) *[][]byte`, `startReviewOperationFixture(t, repo, lineage) ReviewFacadeStartResult` | `testhelpers_test.go` (K0) | See `tests-k0.md`. `decodeReviewIntegrationFailure` decodes strictly and Fatals unless `Validate()` passes. `recordingProviderAdapter` replaces `reviewProviderAdapterFor` (restored at cleanup), returns the n-th answer on the n-th call (Fatal past the last), records every prompt and returns the pointer to the prompt slice. `startReviewOperationFixture` runs the legacy direct START `["--cwd", repo, "--lineage", lineage]` and strict-decodes. |
| `startFacadeReview(t, repo) ReviewFacadeStartResult`, `corroborateRefuterClaimsForTest(t, repo, lineage) reviewLastEventClosureResult`, `providerTestAdapter{raw []byte; err error}`, `providerTestAdapterFunc`, `providerTargetedValidationPayload(t, request) []byte`, `reviewProviderRequestHashForTest(t, prompt []byte) string` | `review_test_helpers_test.go` (kept helper) | `startFacadeReview` freezes the current workspace changes and creates the compact authority directly (no runtime recorded, lens selection from the risk tier). `corroborateRefuterClaimsForTest` corroborates every pending refuter claim through `capture-refuter --execute=true` (zero closure when no batch exists). `providerTargetedValidationPayload` = both checks passed, evidence `original criteria passed` / `correction regression passed`, empty follow-ups. `reviewProviderRequestHashForTest` decodes the JSON between `\n\nInput:\n` and `\n\nOutput schema:\n` of a provider prompt as `reviewProviderRefuterRequest` and returns its `RequestHash` (Fatal when missing or empty). |
| `captureReviewCLIResultFiles(t, repo, lineage, resultPaths []string) error` | `review_captured_lens_helper_test.go` (kept helper) | One result file per selected lens; strict-decodes each file as `facadeReviewerResult`, preflights, rebinds subject and paths, captures. |
| `startLowRiskFacadeReview(t, repo) string` | `review_lock_contention_test.go` (kept helper) | Writes `docs/ordinary-guide.md` (new) = 129 lines `ordinary documentation line %03d`, bound negotiated START, requires low/approved/`closed`, returns the lineage. |
| `RunReviewFacadeStart`, `RunReviewStatus` | `review_context_entrypoints_test.go` (kept helper) | Direct START and plain `review status`. |
| `runLegacyFacadeStartForTest(t, args, stdout) error` | `review_legacy_start_test_helper_test.go` (kept helper) | Used by `startHighRiskCLIReview`. |
| `writeReviewStartCandidate`, `boundNegotiatedStartArgs(t, args) []string`, `runNegotiatedReviewStart(t, repo, lineage) ReviewIntegrationStartResult`, `runNegotiatedReviewStartWith(t, repo, lineage, extra...) ReviewIntegrationStartResult`, `decodeNegotiatedReviewStart(t, payload) ReviewIntegrationStartResult`, `decodeConsentQuestion(t, payload) ReviewIntegrationConsentResult`, `invocationArgs(t, invocation) []string` | `review_start_fixtures_test.go` (K11, rewritten) | See `tests-k11.md` File 1. `boundNegotiatedStartArgs` appends the frozen `--target` (and `--projection`/`--committed-only` defaults); it does **not** add `--agent`, so these starts record no runtime. |
| `startTransitionArgumentValue(t, status, name) string` | `review_start_transition_fixtures_test.go` (K12, rewritten) | Value of the first `NextTransition.Execute.Arguments` entry named `name`; Fatal when absent. |
| `compileWholeNativeStatusSchema(t, name) *jsonschema.Schema` | `review_status_schema_helpers_test.go` (K13, rewritten) | Native status schema by file name. |
| `validatePublishedReviewSchema(t, schema, payload)` | `compat_published_schema_test.go` (K6) | Lenient-decodes `payload`, Fatal unless the schema accepts it. |
| `captureReviewProcessStderr(t) func() string` | today `review_negotiated_stderr_silence_test.go`; after K14 `review_status_shared_fixtures_test.go` | Swaps `os.Stderr` for a pipe; the returned stop function restores it once and returns the captured text. |
| `startHighRiskCLIReview(t, repo) ReviewFacadeStartResult` | `review_capture_result_lifecycle_test.go` (K16, not yet rewritten; K16 keeps the name) | Creates `internal/auth/session.go` = `package auth\n\n// CheckToken reports whether a session token is present.\nfunc CheckToken(token string) bool {\n\treturn token != \"\"\n}\n` (0644, parents 0755), `git add -A`, legacy START `["--cwd", repo]`, lenient decode; Fatal unless risk `high` and 4 lenses. |
| `newCandidateInspectionReview(t, tracked string, hostile bool) (repo string, args []string, record RT.CompactRecord, index int)` | `review_inspect_candidate_test.go` (K19, not yet rewritten; K19 keeps the name) | Calls `reviewEnabledHome` itself; `tracked.txt` = `tracked`; negotiated START lineage `inspect-candidate`; `args` is an inspect-candidate binding `["--cwd", repo, "--cwd", repo, "--repository-context", handle, "--expected-revision", revision, "--lineage", lineage, "--target", target, "--lens", lens0, "--order", "0"]` that `capture-result` also accepts. |

Whichever unit lands later keeps those names.

---

## File 1: `review_capture_fixtures_test.go` (shared helpers, no tests)

The ten shared declarations (items 1 to 10) plus their two private dependencies (items 12 and 13). Each starts with `t.Helper()`. Every error is
Fatal unless stated.

1. **`newArtifactReview(t *testing.T, high bool) (string, ReviewFacadeStartResult, reviewtransaction.CompactStore,
   reviewtransaction.CompactRecord)`** (from review_artifact). Does **not** set HOME (callers do, or run under
   TestMain). `repo = initReviewCLIRepo`; `name = "tracked.txt"` (known), or `"service-token.ts"` (new) when `high`;
   `writeReviewStartCandidate(t, repo, name, "candidate\n", 0o644)`; `started = startFacadeReview(t, repo)`; `store =
   RT.CompactAuthoritativeStore(...)` (its error is ignored); `record = store.Load()`. Return `(repo, started, store,
   record)`.
2. **`admittedReviewerResultForTest(t *testing.T, repo string, record reviewtransaction.CompactRecord, lens string,
   order int) facadeReviewerResult`** (from review_artifact). `frozen = RT.SnapshotBuilder{Repo: repo}
   .FrozenCandidateContext(context.Background(), record.State.InitialSnapshot)`; `subject = RT.NewArtifactSubject(
   record.State, record.State.CapturePhaseRevision, frozen, lens, order, "")`. Return `facadeReviewerResult{
   SubjectHash: subject.SubjectHash, Inspection: {Status: completed, Paths: every frozen.ChangedPathManifest[i].Path
   in order}, Findings: []facadeFinding{} (non-nil, empty), Evidence: ["inspection: reviewed every frozen candidate
   path"]}` (`Lens` empty).
3. **`admittedReviewerPayloadForTest(t *testing.T, repo string, record reviewtransaction.CompactRecord, lens string,
   order int, evidence ...string) []byte`** (from review_artifact). Item 2's result; when `evidence` is empty it
   becomes `["inspection: reviewed every frozen candidate path"]`; set `result.Evidence = evidence`; return
   `json.Marshal(result)` (compact, no trailing newline).
4. **`assertArtifactRevision(t *testing.T, store reviewtransaction.CompactStore, revision string)`** (from
   review_artifact). Load; Fatal `artifact input failure mutated authority` unless `Revision == revision`.
5. **`assertApprovedCompactAuthorityBurned(t *testing.T, store reviewtransaction.CompactStore, lineage string)`**
   (from review_last_event_closure). `base = Dir(Dir(store.Dir))` (the `review-transactions` root). If `store.Load()`
   succeeds and `RT.PendingApprovedCompactAcknowledgement(record)` reports a pending acknowledgement, burn it first:
   `repo = Dir(Dir(Dir(base)))`; Run `["acknowledge-approved", "--cwd", repo, "--lineage", ack.LineageID, "--target",
   ack.TargetIdentity, "--expected-revision", ack.ExpectedRevision, "--token", ack.Token]` to `io.Discard`; Fatal
   `acknowledge pending approved authority: …`. A failing load is ignored. Then each of `base/v2/<lineage>`,
   `base/effect-markers/v1/<lineage>`, `base/incidents/<lineage>` must not exist (`os.Lstat` error is
   `os.ErrNotExist`); otherwise Fatal `approved compact authority survived at <path>: <err>`.
6. **`assertApprovedAcknowledgementTransition(t *testing.T, transition *ReviewTransitionExecution, repo, lineage,
   target, revision string)`** (from review_last_event_closure). Fatal unless `transition` non-nil, `Operation ==
   "review.acknowledge-approved"`, `Binding.LineageID == lineage`, `Binding.TargetIdentity == target`,
   `Binding.Revision == revision`, and exactly 5 arguments. Arguments 0 to 3 must be, in order, `{cwd, repo}`,
   `{lineage, lineage}`, `{target, target}`, `{expected-revision, revision}` (name and value), each with `Token ==
   reviewTransitionArgumentToken(expected)` (for example `--expected-revision=<revision>`). Argument 4 must have `Name
   == "token"`, a 64-character value and `Token == reviewTransitionArgumentToken(argument 4)`.
7. **`captureCleanCLIReviewerResult(t *testing.T, repo string, started ReviewFacadeStartResult, order int, stdout
   *bytes.Buffer)`** (from review_last_event_closure). Item 8 with `findings = []facadeFinding{}`.
8. **`captureCLIReviewerResultWithFindings(t *testing.T, repo string, started ReviewFacadeStartResult, order int,
   findings []facadeFinding, stdout *bytes.Buffer)`** (from review_last_event_closure). `args =
   cliReviewerCaptureArgs(...)` (item 12); Capture `args` into `stdout`; Fatal `capture-result for lens <q lens>:
   <err>\n<stdout>`.
9. **`providerCorrectionReadyWithoutVerificationEvidence(t *testing.T, startArgs ...string) (string, string,
   reviewtransaction.TargetedValidationRequest)`** (from review_last_event_closure). Item 13 with `extra = nil`.
10. **`writeZeroLensDocumentationCandidate(t *testing.T, repo string)`** (from review_last_event_closure).
    `writeReviewStartCandidate(t, repo, "docs/ordinary-guide.md", <129 lines "ordinary documentation line %03d" for
    1..129, joined by "\n", plus a final "\n">, 0o644)` (new). START closes it approved with zero lenses
    (`non_executable_only`) and a pending acknowledgement.
11. Private dependencies (names free; not used outside K15):
12. `cliReviewerCaptureArgs(t, repo string, started ReviewFacadeStartResult, order int, findings []facadeFinding)
    []string`. `lens = started.SelectedLenses[order]`; `binding = ["--cwd", repo, "--lineage", started.LineageID,
    "--target", started.TargetIdentity, "--lens", lens, "--order", strconv.Itoa(order)]`. Capture `binding +
    "--preflight"` into a buffer (Fatal `capture-result --preflight for lens <q>: …`); lenient-decode it into
    `reviewCapturePreflightResult`. `writeReviewCLIJSON` to `TempDir/reviewer-<order>.json` the value
    `facadeReviewerResult{SubjectHash: preflight.ArtifactSubject.SubjectHash, Inspection: {Status: completed, Paths:
    each preflight.ChangedPathManifest[i].Path}, Findings: findings, Evidence: ["inspected the complete frozen
    candidate scope named by the capture binding"]}`. Return `binding + ["--input", <that path>]`. Build the binding
    slice so that appending `--preflight` does not alias the returned slice (the original appends to the same
    literal twice; either is fine since the first append's result is discarded, but a copy is safer).
13. `providerCorrectionReadyWithFindings(t, extra []facadeFinding, startArgs ...string) (string, string,
    RT.TargetedValidationRequest)`:
    1. `repo = initReviewCLIRepo`; `tracked.txt` = `base\none\ntwo\nthree\nfour\n` (`os.WriteFile`, 0644, unstaged).
    2. `started = runNegotiatedReviewStartWith(t, repo, "provider-targeted-validator-no-evidence", startArgs...)`.
       `legacy = ReviewFacadeStartResult{LineageID: started.LineageID, TargetIdentity:
       started.RepositoryContext.TargetIdentity, SelectedLenses: started.SelectedLenses}`.
    3. `args = cliReviewerCaptureArgs(t, repo, legacy, 0, [{Location: "tracked.txt:5", Severity: "CRITICAL", Claim:
       "terminal value is incorrect", ProofRefs: ["tracked.txt:5 changed hunk"], EvidenceClass: det,
       CausalDisposition: intro}] + extra)` (no ID). Capture `args` into a throwaway buffer.
    4. `corroborateRefuterClaimsForTest(t, repo, started.LineageID)`.
    5. Store; load; `plan = RT.BuildCorrectionPlanRequest(record.State, record.State.CapturePhaseRevision)`;
       `RunReviewCaptureCorrectionPlan(["--cwd", repo, "--lineage", lineage, "--target", plan.TargetIdentity,
       "--expected-revision", record.State.CapturePhaseRevision, "--request-hash", plan.RequestHash,
       "--correction-lines", "2"], throwaway)`.
    6. `tracked.txt` = `base\none\ntwo\nthree\nfixed\n` (`os.WriteFile`, 0644).
    7. Store again; load; `request = RT.BuildTargetedValidationRequest(context.Background(), repo, record.State,
       record.State.CapturePhaseRevision)`. Return `(repo, started.LineageID, request)`.

Item 12 is used only by File 1 items 8 and 13 and by File 2; item 13 only by item 9. Neither is used outside K15.

---

## File 2: `review_terminal_closure_e2e_test.go` (16 tests from review_last_event_closure)

Local helpers (names free):
- `assertAcknowledgedEnvelope(t, output []byte, lineage, target, revision string)`: lenient decode into
  `reviewAcknowledgedResult` (Fatal `acknowledgement output is not one JSON envelope: …`); it must equal exactly
  `{Schema: lsh.review-acknowledged/v1, Operation: "review/acknowledge-approved", Action: "acknowledged", LineageID:
  lineage, TargetIdentity: target, ConsumedRevision: revision, Authority: "burned"}`.
- `runSelectorlessNegotiatedStatus(t, repo) ReviewTargetStatusResult`: Run `["status", "--cwd", repo, "--contract",
  V2, "--agent", "claude-code", "--next-transition"]` (Fatal `selectorless negotiated STATUS: …`); strict decode;
  Fatal unless `Validate()` is nil; return.
- `startZeroLensPendingAcknowledgement(t) (string, ReviewIntegrationStartResult, RT.CompactStore,
  RT.ApprovedCompactAcknowledgement)`: `reviewEnabledHome`; repo; `writeZeroLensDocumentationCandidate`; `offered =
  runSelectorlessNegotiatedStatus`; `started = runNegotiatedReviewStart(t, repo, startTransitionArgumentValue(t,
  offered, "lineage"))`; Fatal unless `started.State == approved` and zero selected lenses. Store; load; `pending,
  present = RT.PendingApprovedCompactAcknowledgement(record)`; Fatal unless present. Return `(repo, started, store,
  pending)`.
- `correctionRequiredForPlanCapture(t) (string, ReviewFacadeStartResult, RT.CompactStore, RT.CompactRecord,
  RT.CorrectionPlanRequest)`: `reviewEnabledHome`; repo; `started = startHighRiskCLIReview`; clean captures for
  orders 0 to 2; order 3 with "the severe finding" `{ID: "R3-001", Location: "internal/auth/session.go:4", Severity:
  "CRITICAL", Claim: "the candidate introduces an observable authentication failure", ProofRefs: ["the changed line
  deterministically causes the reproduced failure"], det, intro}`; `corroborateRefuterClaimsForTest`; store; load;
  `request = RT.BuildCorrectionPlanRequest(record.State, record.State.CapturePhaseRevision)`. Return `(repo,
  started, store, record, request)`.

"Status by lineage" = Run `["status", "--cwd", repo, "--lineage", lineage, "--contract", V2, "--next-transition"]`
(Fatal on error) and strict decode. "Acknowledge (token)" = Run `["acknowledge-approved", "--cwd", repo,
"--lineage", lineage, "--target", target, "--expected-revision", revision, "--token", token]`.

### Test: `TestLastReviewerCaptureIssuesReplayableAcknowledgementThenBurns`

1. `reviewEnabledHome`; repo; `started = startHighRiskCLIReview`; store.
2. Clean capture for orders 0 to 2 (`len-1`), each into a throwaway buffer; after each, load must succeed (Fatal
   `authority disappeared before the final lens: …`).
3. Clean capture of order 3 into `terminalOutput`; lenient decode into `reviewLastEventClosureResult`. Fatal unless
   `Operation == "review/capture-result"`, `LineageID == started.LineageID`, `State == approved`, `Action` contains
   `acknowledgement`, and `StatusContinuation == nil`.
4. `assertApprovedAcknowledgementTransition(terminal.Acknowledgement, repo, lineage, started.TargetIdentity,
   terminal.StoreRevision)`. Load still succeeds (Fatal `terminal capture burned pending authority: …`).
5. Run `["status", "--cwd", repo, "--lineage", lineage, "--contract", V2, "--next-transition"]` (Fatal `restart
   status: …`); strict decode. `NextTransition` non-nil, `Kind == execute`, `ReasonCode ==
   "approved_acknowledgement_required"`. `assertApprovedAcknowledgementTransition(NextTransition.Execute, …same
   binding…, terminal.StoreRevision)`, and `NextTransition.Execute.Command == terminal.Acknowledgement.Command`.
6. Wrong token: `64×"0"`, or `64×"1"` if that equals the real token (`Acknowledgement.Arguments[4].Value`).
   Acknowledge (wrong token, `revision = terminal.StoreRevision`) must fail; load must still succeed.
7. Acknowledge with the real token into `acknowledged` succeeds. `assertApprovedCompactAuthorityBurned(store,
   lineage)`; `assertAcknowledgedEnvelope(acknowledged, lineage, started.TargetIdentity, terminal.StoreRevision)`.
8. The same acknowledgement again must fail (`replayed acknowledgement recreated or burned authority`); burned
   check again.

### Test: `TestLastReviewerCaptureReturnsAdvisoriesBeforeBurn`

1. `reviewEnabledHome`; repo; `startHighRiskCLIReview`; store; clean captures for orders 0 to 2.
2. Order 3 with findings `[{ID: "R3-W01", Location: "internal/auth/session.go:4", Severity: "WARNING", Claim: "the
   token check could be easier to read", ProofRefs: ["the exact changed line was inspected"]}]`.
3. Lenient-decode the output into `{state, reviewer_results []RT.LensResult, advisory_findings
   *RT.AdvisoryFindingSet}`. `state == approved` and `len(reviewer_results) == 4`.
4. For each order `i`: `Lens == started.SelectedLenses[i]`, exactly one evidence string equal to `inspected the
   complete frozen candidate scope named by the capture binding`, `ResultHash` starts `sha256:` and has length
   `7 + 64`.
5. The last result's findings: exactly one, deeply equal to `RT.Finding{ID: "R3-W01", Lens: "reliability", Location:
   "internal/auth/session.go:4", Severity: "WARNING", Claim: "the token check could be easier to read", ProofRefs:
   ["the exact changed line was inspected"]}` (note the short lens form `reliability`); `advisory_findings` non-nil
   with exactly one finding whose `ID == "R3-W01"`.
6. `assertApprovedCompactAuthorityBurned(store, lineage)`.

### Test: `TestLastReviewerCaptureOpensBoundedCorrectionForSevereFinding`

1. As above through orders 0 to 2; order 3 with the severe finding (see `correctionRequiredForPlanCapture`).
2. Lenient-decode `{operation, state, action, reviewer_results json.RawMessage}`: `operation ==
   "review/capture-result"`, `state == correction_required`, `reviewer_results` absent (raw length 0), `action`
   contains `bounded correction`.
3. Load succeeds (Fatal `correction authority was burned: …`); `State.State == correction_required` and
   `FixFindingIDs == ["R3-001"]`.

### Test: `TestConcurrentFinalLensCaptureElectsOneCloserAndLeavesNoAuthority`

1. As above through orders 0 to 2. `args = cliReviewerCaptureArgs(t, repo, started, 3, []facadeFinding{})` (one
   shared argument slice and one result file).
2. Start 8 goroutines at once (WaitGroup); each runs Capture `args` into its own buffer and stores its error.
3. For each attempt without error, lenient-decode `{schema, state}`; when `schema ==
   lsh.review-last-event-closure/v1`, `state` must be `approved` and it counts as a terminal response. Errors are
   tolerated (losers may fail or replay).
4. Exactly one terminal response (Fatal with the error list otherwise). `assertApprovedCompactAuthorityBurned`.

### Test: `TestStatusRoutesCompiledValidatorToTerminalCapture`

1. `reviewEnabledHome`; `(repo, lineage, _) = providerCorrectionReadyWithoutVerificationEvidence(t)`.
2. Run `["status", "--cwd", repo, "--lineage", lineage, "--contract", V2, "--agent", "claude-code",
   "--next-transition"]` (Fatal `compiled validator status: …`); strict decode; `Validate()` nil.
3. `NextTransition` non-nil, `ReasonCode == "targeted_validation_required"`, `Collect` non-nil with exactly one input
   whose `CaptureOperation == "review.capture-validation"`.

### Test: `TestCompiledTargetedValidatorCaptureClosesOnItsTerminalEvent`

1. `reviewEnabledHome`; `(repo, lineage, request)` from the File 1 fixture; store; load.
2. Replace `reviewProviderAdapterFor` (restore in `t.Cleanup`): for an agent other than `claude-code` return
   `errors.New("unexpected runtime")`; otherwise `providerTestAdapter{raw:
   providerTargetedValidationPayload(t, request)}`.
3. `RunReviewCaptureValidation(["--cwd", repo, "--lineage", lineage, "--target", request.CorrectionTargetIdentity,
   "--expected-revision", record.State.CapturePhaseRevision, "--request-hash", request.RequestHash, "--agent",
   "claude-code", "--execute=true"], &output)` succeeds (Fatal `compiled capture-validation: …`).
4. Strict decode into `reviewLastEventClosureResult`: `Operation == "review/capture-validation"`, `State ==
   approved`, `Action ==` the acknowledgement action text, `Acknowledgement` non-nil, `ReviewerResults` non-nil with
   exactly one entry.
5. `assertApprovedCompactAuthorityBurned(store, lineage)`.

### Test: `TestReviewStartWithZeroLensesIssuesAcknowledgement`

1. `reviewEnabledHome`; repo; `lineage = startLowRiskFacadeReview(t, repo)`; store.
2. Load must succeed with `State.State == approved` (Fatal `zero-lens START did not retain its approved authority`).
3. `RT.PendingApprovedCompactAcknowledgement(record)` reports pending.
4. `assertApprovedCompactAuthorityBurned(store, lineage)`.

### Test: `TestCaptureCorrectionPlanBindsExactRequestAndRefusesBudgetOverrun`

1. `(repo, started, store, record, request) = correctionRequiredForPlanCapture(t)`. Run `["capture-correction-plan",
   "--cwd", repo, "--lineage", lineage, "--target", request.TargetIdentity, "--expected-revision",
   record.State.CapturePhaseRevision, "--request-hash", request.RequestHash, "--correction-lines", "1"]` succeeds.
   Load: no error, `ProposedCorrectionLines` non-nil and `== 1`.
2. A second, fresh `correctionRequiredForPlanCapture(t)` (new HOME and repo). The same command with
   `--correction-lines` = `strconv.Itoa(request.CorrectionBudget + 1)` (4 today) to `io.Discard`:
   `RT.IsCorrectionBudgetExceeded(err)` must be true. Load: no error, `Revision == record.Revision`,
   `ProposedCorrectionLines == nil`.

### Test: `TestPublicReviewFinalizeIsUnknown`

No HOME helper. For each argument row, Run to `io.Discard`; the error must be non-nil and contain `unknown review
command`:
- `["finalize"]`
- `["finalize", "--contract", V2, "--lineage", "retired-finalize"]`

### Test: `TestStatusNeverEmitsFinalizeOrFinalEvidenceRoutes`

1. `(repo, started, …) = correctionRequiredForPlanCapture(t)`.
2. Run `["status", "--cwd", repo, "--lineage", lineage, "--contract", V2, "--next-transition"]` (Fatal `status for
   correction plan: …`). The raw output must contain none of `review.finalize`, `final_evidence`,
   `verification_evidence`, `retry-final-verification`.
3. Strict decode: `NextTransition` non-nil, `ReasonCode == "correction_plan_required"`, `Collect` with exactly one
   input whose `CaptureOperation == "review.capture-correction-plan"`.

### Test: `TestCompiledRefuterClosesOnTheFinalLensCapture`

1. `reviewEnabledHome`; `(repo, binding, record, _) = newCandidateInspectionReview(t, "candidate\n", false)` (one
   lens, `review-reliability`).
2. `providerResult = admitted result (lens0, 0)` with findings `[{ID: "R3-001", Location: "tracked.txt:1", Severity:
   "CRITICAL", Claim: "candidate failure", ProofRefs: ["tracked.txt:1 candidate-specific proof"], EvidenceClass:
   inferential, CausalDisposition: behavior-activated}]`; `payload = json.Marshal(providerResult)`.
3. Replace `reviewProviderAdapterFor` (restore at cleanup): non-`claude-code` agent → `errors.New("unexpected
   runtime")`; otherwise a `providerTestAdapterFunc` that, when `invocation.Prompt()` contains the bytes `"claims"`
   (with the quotes), returns the bytes
   `{"refuter_request_hash":"<reviewProviderRequestHashForTest(prompt)>","results":[{"finding_id":"R3-001","outcome":"corroborated","proof_refs":["independent reproduction"]}]}`,
   and otherwise returns `payload`.
4. Capture `binding + ["--agent", "claude-code"]` (no `--input`) succeeds (Fatal `compiled final lens capture: …`).
5. Lenient decode into `reviewLastEventClosureResult`: `Operation == "review/capture-result"`, `State ==
   correction_required`, `StatusContinuation` non-nil. `reviewTransitionArgumentMap(StatusContinuation.Arguments)`
   has no error and `arguments["agent"] == "claude-code"`.

### Test: `TestTargetedValidatorCaptureRetriesInconsistentRegressionVerdictWithoutEscalating`

1. `reviewEnabledHome`; `(repo, lineage, request)` from the File 1 fixture; store; load.
2. `inconsistent = json.Marshal(facadeValidationResult{TargetedValidationRequestHash: request.RequestHash,
   CorrectionTargetIdentity: request.CorrectionTargetIdentity, OriginalCriteria: {Passed: true, Evidence: ["original
   acceptance criteria re-ran and passed"]}, CorrectionRegression: {Passed: false, Evidence: ["there was no regression
   in the corrected candidate"]}, FollowUps: []RT.FollowUp{}})`; `consistent =
   providerTargetedValidationPayload(t, request)`.
3. `prompts = recordingProviderAdapter(t, answer inconsistent, answer consistent)` (each answer returns its bytes and
   nil).
4. `RunReviewCaptureValidation(["--cwd", repo, "--lineage", lineage, "--target", request.CorrectionTargetIdentity,
   "--expected-revision", record.State.CapturePhaseRevision, "--request-hash", request.RequestHash, "--agent",
   "claude-code", "--execute=true"], &out)` succeeds (Fatal `capture retried targeted validator: …`).
5. Exactly 2 recorded prompts. Strict decode into `reviewLastEventClosureResult`: `State != escalated`. Load: no
   error and `State.State != escalated`.

### Test: `TestNegotiatedStatusReplaysPendingAcknowledgementWithoutLineageSelector`

1. `(repo, started, store, pending) = startZeroLensPendingAcknowledgement(t)`.
2. `selectorless = runSelectorlessNegotiatedStatus`: `Applicability == current_target`, `NextTransition` non-nil,
   `Kind == execute`, `ReasonCode == "approved_acknowledgement_required"`.
   `assertApprovedAcknowledgementTransition(selectorless.NextTransition.Execute, repo, started.LineageID,
   pending.TargetIdentity, pending.ExpectedRevision)`.
3. Status by lineage (`--lineage started.LineageID`, no `--agent`; Fatal `lineage STATUS: …`): its
   `NextTransition.Execute` non-nil and `Command` equal to the selectorless one.
4. `verb, found = reviewTransitionCommandVerb(selectorless.NextTransition.Execute.Operation)`; Fatal unless found.
   Run `[verb] + every Execute argument's Token` into `acknowledged` (Fatal `selectorless-issued acknowledgement: …`).
5. `assertApprovedCompactAuthorityBurned(store, started.LineageID)`; `assertAcknowledgedEnvelope(acknowledged,
   started.LineageID, pending.TargetIdentity, pending.ExpectedRevision)`.
6. `after = runSelectorlessNegotiatedStatus`: `Kind == stop`, `ReasonCode == "target_already_acknowledged"`,
   `Execute == nil`; `after.Authority == nil` and `after.TargetIdentity == pending.TargetIdentity`.
7. `writeReviewStartCandidate(docs/ordinary-guide.md, "a changed candidate after acknowledgement\n")` (known);
   `changed = runSelectorlessNegotiatedStatus`: `Execute` non-nil with `Operation == "review.start"`.

### Test: `TestNegotiatedStatusKeepsFreshStartForApprovedRecordOfDifferentTarget`

1. `(repo, _, store, _) = startZeroLensPendingAcknowledgement(t)`.
2. `writeReviewStartCandidate(docs/ordinary-guide.md, "a different documentation candidate\n")` (known).
3. `status = runSelectorlessNegotiatedStatus`: `Applicability != current_target`, `NextTransition` non-nil,
   `ReasonCode == "fresh_target_ready"`, `Execute` non-nil with `Operation == "review.start"`.
4. Load: no error and `State.State == approved` (the earlier target's authority is untouched).

### Test: `TestNegotiatedStatusAfterInBudgetCorrectionWithoutRecordedRuntimeStaysManual`

1. `reviewEnabledHome`; `(repo, lineage, _)` from the File 1 fixture.
2. Status by lineage (no `--agent`; Fatal `status without a recorded runtime: …`): `NextTransition` non-nil, `Kind
   == stop`, `ReasonCode == "manual_intervention_required"`.

### Test: `TestNegotiatedStatusReplaysPendingAcknowledgementDespiteUnreadableSiblingStore`

1. `(repo, started, store, pending) = startZeroLensPendingAcknowledgement(t)`.
2. `os.MkdirAll(Join(Dir(store.Dir), "review-unreadable-sibling", Base(store.StatePath())), 0o755)`: a directory
   where a sibling lineage's `review-state.json` belongs, so every read of that sibling is an operational failure.
3. `selectorless = runSelectorlessNegotiatedStatus`: same checks as step 2 of
   `TestNegotiatedStatusReplaysPendingAcknowledgementWithoutLineageSelector` (current target, execute,
   `approved_acknowledgement_required`, exact acknowledgement binding).

---

## File 3: `review_recovery_successor_e2e_test.go` (1 test from review_last_event_closure)

All invocations run without `--cwd` from the repository as working directory (`t.Chdir(repo)`).

Local "probe" helpers (names free):
- `probeSelectors() []string` = `["status", "--contract=lsh.review-integration/v2", "--agent=claude-code",
  "--next-transition=true", "--lenses=review-risk,review-reliability", "--lenses-reason=exercise correction lifecycle
  for a behavioral candidate"]`.
- `probeRun(t, args) ([]byte, error)`: `stop = captureReviewProcessStderr(t)`; Run `args` into a buffer; `stderr =
  stop()`; Fatal `review <q args> wrote unexpected stderr <q>\nstdout=…` when `stderr != ""`; `t.Logf("lsh review
  %q: CLI exit %d", args, exit)` with exit 1 on error else 0; return stdout bytes and the error.
- `probeMustRun(t, args) []byte`: `probeRun`, Fatal `review <q args>: <err>\n<out>` on error.
- `probeStatus(t, args) ReviewTargetStatusResult`: strict-decode `probeMustRun(args)`; unless `NextTransition` is
  non-nil with `ReasonCode == "fresh_target_ready"`, Fatal when `Validate()` fails (a fresh START offer carries
  private options that do not survive decoding).
- `probeArgs(t, verb, arguments) []string`: `[verb]` + each argument's `Token`; Fatal `missing exact token for <verb>
  argument <q name>` on an empty token.
- `probeExecutionArgs(t, execution *ReviewTransitionExecution, operation string) []string`: Fatal `expected
  <operation> execution, got …` unless non-nil and `Operation == operation`; return `probeArgs(verb = operation
  without the "review." prefix, execution.Arguments)`.
- `probeGrantArgs(t, output []byte) []string`: `decodeConsentQuestion(t, output)`; Fatal unless `Schema ==
  lsh.review-integration.consent/v3`; for the first choice with `Answer == "granted"` return `invocationArgs(t,
  choice.Invocation)`; none: Fatal `consent relay did not offer a grant`.
- `probeStart(t, selectors) ReviewIntegrationStartResult`: `status = probeStatus(selectors)`; `ReasonCode ==
  "fresh_target_ready"`; run `probeExecutionArgs(status.NextTransition.Execute, "review.start")` (output is the
  consent question); run `probeGrantArgs(output)`; `decodeNegotiatedReviewStart`. Fatal unless `State == reviewing`,
  `SelectedLenses == [review-risk, review-reliability]` and `RepositoryContext != nil`.
- `probeCapture(t, input ReviewTransitionInput, paths []string, findings []facadeFinding) []byte`: Fatal unless
  `input.CaptureOperation == "review.capture-result"` and `ArtifactSubject != nil`. `raw = json.Marshal(
  facadeReviewerResult{SubjectHash: input.ArtifactSubject.SubjectHash, Inspection: {completed, paths}, Findings:
  findings, Evidence: ["inspected the complete frozen candidate"]})`. Replace `reviewProviderAdapterFor` for the
  duration of this call only (restore with `defer`): non-`claude-code` agent → error `unexpected reviewer runtime
  <q>`; otherwise a `providerTestAdapterFunc` returning, for a prompt containing `"claims"`,
  `json.Marshal(facadeRefuterResult{RequestHash: reviewProviderRequestHashForTest(prompt), Results:
  [{FindingID: "R1-001", Outcome: corroborated, ProofRefs: ["independent reproduction"]}]})`, and `raw` otherwise.
  Return `probeMustRun(probeArgs("capture-result", input.Arguments))`.
- `probeReviewerCaptures(t, started, location string) reviewLastEventClosureResult`: `status =
  probeStatus(probeExecutionArgs(started.NextTransition.Execute, "review.status"))`; Fatal unless `Collect` has
  exactly 2 inputs and `started.ChangedPathManifest != nil`. `paths` = every manifest entry's `Path`. Input 0 must
  have `ArtifactSubject.Lens == review-risk`. `probeCapture(inputs[0], paths, [{ID: "R1-001", Location: location,
  Severity: "CRITICAL", Claim: "candidate introduces a deterministic failure", ProofRefs: [location + " changed hunk"],
  det, intro}])`; then `probeCapture(inputs[1], paths, [])`, strict-decoded into `reviewLastEventClosureResult`.
  Fatal unless `LineageID == started.LineageID`, `State == correction_required`, `StatusContinuation` non-nil with
  `Binding.LineageID == started.LineageID` and `Binding.TargetIdentity == started.RepositoryContext.TargetIdentity`.
- `probeCorrectionPlan(t, closure, lines int)`: `status = probeStatus(probeExecutionArgs(closure.StatusContinuation,
  "review.status"))`; `ReasonCode == "correction_plan_required"` with exactly one collect input; its `Submission`
  non-nil with `OperationToken == "capture-correction-plan"` and `Value` non-nil. `args = [OperationToken] +
  ArgumentTokens`; `index = Submission.Value.SubstitutionLocation + 1`; `args[index]` must equal
  `--correction-lines={{value}}`; replace `{{value}}` with `lines`; `probeMustRun(args)`.

### Test: `TestRecoverySuccessorContinuation` (3 subtests)

1. `reviewEnabledHome`; repo; `t.Chdir(repo)`; `base = git rev-parse HEAD` (trimmed).
2. `candidate.go` (new) = `package candidate\n\nfunc Value() int { return 1 }\n\nfunc Name() string { return
   "candidate" }\n\nfunc Enabled() bool { return true }\n`; `git commit -qm "reviewed candidate"`.
3. `selectors = probeSelectors() + ["--base-ref=" + base, "--committed-only=true"]`. `started = probeStart(selectors)`;
   `closure = probeReviewerCaptures(started, "candidate.go:3")`; `probeCorrectionPlan(closure, 4)`.
4. `candidate.go` (known) = the same text with the first `return 1` replaced by `return 2`; `correction.go` (new) =
   `package candidate\n`; `git add candidate.go`; `git commit -qm "bounded correction expands the committed review
   scope"`.
5. `predecessorArgs = probeExecutionArgs(closure.StatusContinuation, "review.status")`; `recovery =
   probeStatus(predecessorArgs)`: `ActionDisposition == scope_changed`, `NextTransition` non-nil, `ReasonCode ==
   "recovery_authorized"`.
6. `recovered` = strict decode of `probeMustRun(probeExecutionArgs(recovery.NextTransition.Execute,
   "review.recover"))` into `ReviewRecoverResult`: `State == reviewing`, `LineageID != started.LineageID`,
   `Recovery.PredecessorLineageID == started.LineageID`.
7. `before = probeMustRun(["inspect-authority"])`, strict-decoded into `ReviewInspectAuthorityResult`: `Complete`,
   `Valid`, `Totals.CompactEntries == 2`, exactly one edge, `Edges[0].Valid`, `Edges[0].SuccessorLineageID ==
   recovered.LineageID`, zero `SanctionedExits`.
8. No fork: `(out, err) = probeRun(predecessorArgs)`; strict-decode `out` into `ReviewIntegrationFailure`. `err` non-nil,
   `Code == "invalid_request"`, `Phase == "preflight"`, `MutationOutcome == "not_started"`, `Cause ==` `recovery
   predecessor already has successor <recovered.LineageID>; inspect the existing authority with the requested
   repository as the working directory; re-run: lsh review inspect-authority`.
9. Table subtests (each replaces the one selector token starting with `prefix` in a clone of `selectors`, Fatal
   `selector fixture is missing <prefix>` if none):

   | Subtest | prefix | replacement |
   |---|---|---|
   | `different lens set` | `--lenses=` | `review-risk` |
   | `different lens reason` | `--lenses-reason=` | `a different reason for the same lenses` |

   For each: `(out, err) = probeRun(args)`; `probeMustRun(["inspect-authority"])` must be byte-equal to `before`;
   `err` non-nil and `out` valid JSON; `failure = decodeReviewIntegrationFailure(t, out)`: `Operation ==
   "review.status"`, `Phase == "preflight"`, `Code == "invalid_request"`, `MutationOutcome == not_started`,
   `NextAction == "correct_request"`, `Continuation == nil`, and `Cause` exactly:
   ``review status --request-context, --escalate-item, and --escalate-reason only preflight a fresh START, but the next transition is collect "reviewer_results_required"; rerun `lsh review status --contract lsh.review-integration/v2 --next-transition` without them and follow its transition, then pass them again to the STATUS that offers review.start``.
10. `status = probeStatus(selectors)`: `Authority` non-nil with `LineageID == recovered.LineageID` and `State ==
    reviewing`; `TargetIdentity == recovered.TargetIdentity`; `Collect` with exactly 2 inputs. Inspect-authority
    still byte-equal to `before`.
11. Subtest **`without START lens flags`**: `args` = `selectors` minus every token starting `--lenses=` or
    `--lenses-reason=`; `withoutLenses = probeStatus(args)`: same `TargetIdentity`, `Authority` and `NextTransition`
    deeply equal to step 10's. Inspect-authority still byte-equal. Strict-decode
    `probeCapture(withoutLenses.NextTransition.Collect.Inputs[0], ["candidate.go", "correction.go"], [])` into
    `reviewResultArtifact`: `LineageID == recovered.LineageID`, `TargetIdentity == recovered.TargetIdentity`, `Lens ==
    review-risk`.

---

## File 4: `review_capture_admission_e2e_test.go` (18 tests from review_artifact)

Local helper: `assertNoAdmittedReviewerResults(t, store)` (name free): load; Fatal `rejected capture consumed
canonical role results: …` unless `State.AdmittedRoleResults` is empty.

Unless stated, each test starts with `reviewEnabledHome` and `(repo, started, store, record) =
newArtifactReview(t, false)` (one lens, `review-reliability`; prefix `R3-`), and "capture" uses the default capture
binding with lineage `started.LineageID`.

### Test: `TestReviewCaptureResultStrictBindingTerminalCapture`

1. Input path `result.json`. For each malformed payload, write it and Capture (to `io.Discard`) must fail (Fatal
   `invalid payload accepted: <payload>`): `prose`; `{}`; `{"findings":[],"evidence":[]} {}`;
   `{"findings":[],"evidence":[],"unknown":true}`.
2. Write the admitted payload (lens0, 0). Each wrong binding must fail (Fatal `wrong capture binding accepted`):
   lineage `wrong-lineage`; target `"sha256:" + 64×"0"`; lens `review-risk`; order `1` (others default).
3. The valid capture succeeds; strict decode into `reviewLastEventClosureResult`: `Schema ==
   lsh.review-last-event-closure/v1`, `State == approved`, `Action ==` the acknowledgement action text.
4. Store (after the capture). `assertApprovedAcknowledgementTransition(terminal.Acknowledgement, repo, lineage,
   started.TargetIdentity, terminal.StoreRevision)`. Run `["acknowledge-approved", "--cwd", repo, "--lineage",
   lineage, "--target", started.TargetIdentity, "--expected-revision", terminal.StoreRevision, "--token",
   terminal.Acknowledgement.Arguments[4].Value]` succeeds. `assertApprovedCompactAuthorityBurned(store, lineage)`.

### Test: `TestReviewCaptureResultAdmitsOneJSONEnvelopeInsideProse`

Input `result.txt` = `Review complete.\n` + admitted payload + `\nEnd of review.\n`. Capture succeeds; strict decode:
`Schema == lsh.review-last-event-closure/v1`, `State == approved`.

### Test: `TestReviewCaptureResultRejectsSemanticAdmissionBeforePublication` (4 subtests; `t.Parallel()` at top)

No HOME helper (parallel). Each subtest: fresh `newArtifactReview(t, false)`; `result = admitted result (lens0, 0)`;
apply the mutation; `writeReviewCLIJSON(result.json, result)`; Capture must fail (Fatal `semantically invalid
reviewer result was captured`); `assertNoAdmittedReviewerResults(store)`; `assertArtifactRevision(store,
record.Revision)`.

| Subtest | Mutation |
|---|---|
| `inspection denied` | `Inspection.Status = "blocked"`; `Evidence = ["Access denied; candidate was not inspected."]` |
| `out of scope inspection path` | append `unrelated/old.go` to `Inspection.Paths` |
| `out of scope finding` | `Findings = [{ID: "R3-001", Location: "unrelated/old.go:3", Severity: "CRITICAL", Claim: "unrelated defect", ProofRefs: ["unrelated/old.go:3"], EvidenceClass: det, CausalDisposition: pre-existing}]` |
| `unsupported causal fields` | `Findings = [{ID: "R3-001", Location: "tracked.txt:1", Severity: "CRITICAL", Claim: "candidate failure", ProofRefs: ["tracked.txt:1 changed hunk"], EvidenceClass: "changed-hunk+before-after-proof", CausalDisposition: "introduced and behavior-activated"}]` |

### Test: `TestReviewCaptureResultPublishesExternalRepositoryProofExactlyOnce`

1. `reviewEnabledHome`; repo; `support.go` = `package support\n` (`os.WriteFile`, 0644); `git add -- support.go`;
   `git commit -m "add supporting implementation"`; `service-token.ts` = `candidate\n` (`os.WriteFile`, untracked;
   the next step's `git add -A` stages it). `started = startHighRiskCLIReview`; store; load `record`.
2. `result = admitted result (lens0 = review-risk, 0)`; `Evidence = ["supporting proof: support.go:1"]`; `Findings =
   [{Location: "service-token.ts:1", Severity: "WARNING", Claim: "candidate behavior depends on supporting code",
   ProofRefs: ["repository proof: support.go:1"]}]`; `writeReviewCLIJSON(result.json)`.
3. `first`: Capture (binding lens0, order 0) succeeds (Fatal `capture external repository proof: …`); strict decode
   into `reviewResultArtifact`; `AdmissionDecision == completed`.
4. Load `current`. Find the `AdmittedRoleResults` entry with `Role == lens`, `Lens == artifact.Lens`,
   `SelectedOrder == artifact.SelectedOrder`, `TargetIdentity == artifact.TargetIdentity`, `ArtifactDigest ==
   artifact.SHA256`; `payload = entry.Value + "\n"` (Fatal `captured result is missing from the canonical compact
   record` when none). Strict decode `payload` into `admittedReviewerResult`: `support.go:1` occurs exactly once in
   `Result.Evidence` joined by `\n`, and exactly once in `Result.Findings[0].ProofRefs` joined by `\n`.
5. `replay`: the same Capture succeeds and its output is byte-identical to `first`.
6. In `current` (loaded in step 4), exactly one entry has `Role == lens`, and it has `ArtifactDigest ==
   artifact.SHA256` and a non-empty `Value`.

### Test: `TestReviewCaptureResultIDLessCandidateCausalFinding`

Findings `[{Location: "tracked.txt:1", Severity: "CRITICAL", Claim: "the candidate introduces an unreviewed causal
defect", ProofRefs: ["tracked.txt:1 changed hunk"], det, intro}]` (no ID; the canonical ID becomes `R3-001`).
`writeReviewCLIJSON`; Capture succeeds (Fatal `id-less candidate-causal finding capture-result failed: …`); strict
decode into `reviewLastEventClosureResult`: `Schema == lsh.review-last-event-closure/v1`, `State ==
correction_required`.

### Test: `TestReviewCaptureResultCanonicalizesPublishedLensFormsAndRejectsExplicitInvalidValues` (3 subtests)

`reviewEnabledHome` once at the top; each subtest creates its own `newArtifactReview(t, false)`.
- **`long form finding lens`**: `result.Lens = "reliability"`; `Findings = [{Lens: "review-reliability", Location:
  "tracked.txt:1", Severity: "WARNING", Claim: "candidate behavior changed", ProofRefs: ["tracked.txt:1 changed
  hunk"]}]`; `writeReviewCLIJSON`; Capture succeeds.
- **`explicit result lens ""`** and **`explicit result lens "review-"`** (subtest name `"explicit result lens " +
  fmt.Sprintf("%q", lens)`): marshal the admitted result, decode into `map[string]any`, set key `lens` to `""` /
  `"review-"` (the key is present explicitly), marshal, write raw; Capture must fail (Fatal `capture accepted an
  explicit invalid lens`); `assertArtifactRevision(store, record.Revision)`.

### Test: `TestReviewCaptureResultRejectsInvalidLocationWithActionableDiagnostic`

Findings `[{ID: "R3-001", Location: "tracked.txt:1-2,3", Severity: "CRITICAL", Claim: "candidate failure",
ProofRefs: ["tracked.txt changed hunk"], det, intro}]`. Capture fails; `errors.As` must find both
`*RT.ArtifactAdmissionError` and `*RT.FindingLocationError`; `admissionErr.Diagnostic` non-nil with `FindingID ==
"R3-001"`, `Location == "tracked.txt:1-2,3"`, `Reason == "line_suffix_not_integer"`.

### Test: `TestReviewCaptureResultPreflightSurfacesUnverifiedCausalDowngrade`

Findings, both `Severity: "CRITICAL"`, det, intro:
1. `{ID: "R3-001", Location: "tracked.txt:1", Claim: "candidate failure", ProofRefs: ["tracked.txt:1 candidate-specific
   proof"]}`
2. `{ID: "R3-002", Location: "tracked.txt:2", Claim: "candidate loses a retry path outside the changed hunk",
   ProofRefs: ["tracked.txt:2 unverifiable proof"]}`

Capture with the binding plus `--preflight` succeeds; strict decode into `reviewResultDryRun`: `AdmissionDecision ==
completed`; `DowngradedCausalFindings` deeply equal to `[{FindingID: "R3-002", Reason: "unverified_location"}]`;
`Note == ""`.

### Test: `TestReviewCaptureResultPreflightNotesFullyDegradedCausalAdmission`

Findings, both CRITICAL, det, intro:
1. `{ID: "R3-001", Location: "tracked.txt:2", Claim: "candidate loses a retry path outside the changed hunk",
   ProofRefs: ["tracked.txt:2 unverifiable proof"]}`
2. `{ID: "R3-002", Location: "tracked.txt:3", Claim: "candidate drops another check outside the changed hunk",
   ProofRefs: ["tracked.txt:3 unverifiable proof"]}`

`--preflight` capture succeeds; dry run: `completed`; downgrades exactly `[{R3-001, unverified_location}, {R3-002,
unverified_location}]` (this order); `Note == "all self-claimed causal findings were unverified"`.

### Test: `TestReviewCaptureResultPersistsAndReplaysUnverifiedCausalDowngrade`

1. `newArtifactReview(t, true)`; Fatal unless at least 2 lenses (so order 0 does not close the review). `lens =
   SelectedLenses[0]` (`review-risk`); `verifiedID = prefix + "001"`, `downgradedID = prefix + "002"` with `prefix =
   RT.FindingIDPrefixForLens(lens)` (`R1-`).
2. Findings, both CRITICAL, det, intro: `{verifiedID, "service-token.ts:1", "candidate failure",
   ["service-token.ts:1 candidate-specific proof"]}` and `{downgradedID, "service-token.ts:2", "candidate loses a retry
   path outside the changed hunk", ["service-token.ts:2 unverifiable proof"]}`.
3. Non-preflight capture (lens, order 0) succeeds; strict decode into `reviewResultArtifact`: `completed`;
   downgrades exactly `[{downgradedID, unverified_location}]`; `Note == ""`.
4. Load `completed`; `view = completed.State.CompactReviewView()` without error. In `view.LensResults[0].Findings` the
   finding `downgradedID` exists and has `CausalDisposition == unknown`. `view.Classifications[downgradedID].Causality
   == unknown` and `view.Outcomes[downgradedID] == inconclusive`; `view.Classifications[verifiedID].Causality ==
   introduced`.
5. `entry, ok, err = completed.State.ActiveAdmittedLensResult(0)`: `ok` and no error. `frozen =
   SnapshotBuilder{repo}.FrozenCandidateContext(ctx, record.State.InitialSnapshot)`. `decoded, _, err =
   decodeBoundAdmittedReviewerResult(ctx, repo, entry.Value + "\n", entry.ArtifactDigest, completed.State,
   entry.CapturePhaseRevision, 0, frozen)` without error; every decoded finding with `ID == downgradedID` has
   `CausalDisposition == unknown`.

### Test: `TestReviewCaptureResultTerminalCapturePreservesCausalClassification`

Findings `[{ID: "R3-001", Location: "tracked.txt:1", Severity: "CRITICAL", Claim: "candidate failure", ProofRefs:
["tracked.txt:1 candidate-specific proof"], det, intro}]`; capture succeeds (to `io.Discard`). Load; `view =
CompactReviewView()`; `finding = view.LensResults[0].Findings[0]`; `classification = view.Classifications[finding.ID]`.
All must hold: `finding.EvidenceClass == deterministic`, `finding.CausalDisposition == introduced`,
`classification.Class == deterministic`, `classification.Causality == introduced`, `view.Outcomes[finding.ID] ==
corroborated`, `State.State == correction_required`, `State.FixFindingIDs == [finding.ID]`.

### Test: `TestReviewCaptureResultWaitsForMaintenanceBeforePublication`

1. Write the admitted payload; `before = os.ReadFile(store.StatePath())`.
2. `ctx` with a 1 s timeout (`defer cancel()`); `held = RT.AcquireReviewMaintenanceExclusive(ctx, repo)`.
3. Capture (to `io.Discard`): `errors.Is(err, RT.ErrAuthorityLockTimeout)` must hold. `after` = the state file bytes:
   read without error and byte-equal to `before`.
4. `held.Release()` without error; the same Capture now succeeds (Fatal `capture after maintenance release: …`).

### Test: `TestReviewCaptureResultConcurrentSelectedLenses`

1. `newArtifactReview(t, true)` (4 lenses).
2. One goroutine per selected lens (`order`, `lens`), all at once: write the admitted payload (lens, order) to
   `TempDir/<order>.json` (write error ignored); Capture (binding lens, order as `fmt.Sprint(order)`) into its own
   buffer; keep the error and the trimmed output per order.
3. For each order: an error is reported with **Errorf** `capture <lens>: <err>` and skipped. Otherwise lenient-decode
   `{schema, state, lens, selected_order}`:
   - `schema == lsh.review-last-event-closure/v1`: `state` must be `approved`; count terminal.
   - `schema == lsh.review-result-artifact/v2`: `lens == SelectedLenses[order]` and `selected_order == order`; count
     acknowledgement.
   - any other schema: Fatal `capture <lens> returned unexpected schema …`.
4. Exactly 1 terminal and 3 (`len - 1`) acknowledgements. `assertApprovedCompactAuthorityBurned(store, lineage)`.

### Test: `TestReviewCaptureResultUnavailableInspectionStatusIsRefusedIncomplete`

`result = admitted result (lens0, 0)`; `Inspection = {Status: "unavailable", Paths: [] (empty, non-nil), Reason: "the
immutable inspection command timed out before any path could be read"}`; `Evidence = ["inspection unavailable; see
inspection.reason"]`; marshal; write raw to `unavailable.json`. Capture must fail; the error text contains all of
`reviewer artifact admission incomplete`, `inspection unavailable`, `the immutable inspection command timed out`, and
`lsh review capture-result`.

### Test: `TestReviewCaptureResultCompletedStatusWithAlarmingEvidenceProseIsAdmitted`

Admitted payload (lens0, 0) with the single evidence `the fixture was unavailable in the previous release; nothing
else changed, and this review inspected the complete frozen candidate scope`, written to `alarming.json`. Capture
succeeds (Fatal `completed inspection with alarming evidence prose was refused: …`); strict decode into
`reviewLastEventClosureResult`: `Operation == "review/capture-result"`, `State == approved`.

### Test: `TestReviewCaptureResultCompletedStatusWithReadFailureEvidenceIsRefusedByBackstop`

Admitted payload (lens0, 0) with the single evidence `inspection blocked: read access denied for the candidate diff`
written to `read-failure.json` (the original assembles the phrase from fragments so that source scans do not match
it; do the same: build `read access denied` and `could not be inspected` by concatenation). Capture must fail; the
error contains all of `reviewer artifact admission incomplete`, `could not be inspected`, `inspection.status:
"unavailable"` and `lsh review capture-result`.

### Test: `TestReviewStatusClassifiesCapturedReviewerSlots` (2 subtests)

`reviewEnabledHome` once. Table (name, wantKind, wantReason, capture, high):

| Subtest | wantKind | wantReason | capture | high |
|---|---|---|---|---|
| `clean pending` | `collect` | `reviewer_results_required` | false | false |
| `complete last event requires acknowledgement` | `execute` | `approved_acknowledgement_required` | true | false |

Each: `newArtifactReview(t, high)`; when `capture`, write the admitted payload (lens0, 0) and Capture it (to
`io.Discard`). Plain STATUS `["--cwd", repo, "--lineage", lineage, "--contract", V2, "--next-transition"]`; strict
decode; `NextTransition` non-nil, `string(Kind) == wantKind`, `ReasonCode == wantReason`.

### Test: `TestCapturedCompactReviewViewUsesAdmittedRolesOverDuplicateProjections`

1. Write the admitted payload; Capture succeeds (to `io.Discard`). Load `captured`.
2. `state = captured.State` with `State = validating`, `EvidenceHash = ""`, `ApprovedAckToken = ""`;
   `state.Validate()` must pass (Fatal `admitted capture must remain readable: …`).
3. `view, artifacts = capturedCompactReviewView(context.Background(), repo, store.Dir, state,
   state.CapturePhaseRevision)` without error: exactly 1 artifact, exactly 1 lens result, and
   `view.LensResults[0].Evidence[0] == "inspection: reviewed every frozen candidate path"`.
4. `malformed` = a copy of `state` with a **copied** `AdmittedRoleResults` slice whose entry 0 has `Value =
   json.RawMessage("{}")` and `ArtifactDigest = facadePayloadHash([]byte("{}\n"))`. `malformed.Validate()` must fail;
   `capturedCompactReviewView(ctx, repo, store.Dir, malformed, malformed.CapturePhaseRevision)` must fail.

---

## File 5: `review_capture_payload_rules_test.go` (5 tests from review_artifact)

The first three call no HOME helper and no repository.

### Test: `TestValidateReviewerResultPayloadEmptyResult`

For each payload `nil`, `[]byte{}`, `"   "`, `"\n\t\r\n"`: `validateReviewerResultPayload` returns an error that
`errors.As` a `*ReviewerResultPayloadError` with `Code == "empty_result"`.

### Test: `TestValidateReviewerResultPayloadNestedEnvelope`

For each payload `"<task_result>\n{\"findings\":[]}\n</task_result>"`, `"some prefix <task_result> content
</task_result> suffix"`, `"</task_result>"`, `"<task_result>"`: an error, `*ReviewerResultPayloadError`, `Code ==
"nested_envelope"`.

### Test: `TestValidateReviewerResultPayloadDistinguishesErrorCodes`

- `""` and `"<task_result>{}</task_result>"` both return errors.
- `{"findings":[],"evidence":["ok"]}` and `{"findings":[],"evidence":["<task_result>"]}` both return nil (a tag inside
  a JSON string is not an envelope).
- Both errors are `*ReviewerResultPayloadError` and their codes differ.

### Test: `TestReviewCaptureResultRejectsEmptyPayload`

`reviewEnabledHome`; `newArtifactReview(t, false)`; default binding with `result.json`. For each payload `""`,
`"   "`, `"\n\t"`: write it; Capture must fail, and the error text contains `empty_result` or `empty`.

### Test: `TestReviewCaptureResultRejectsNestedEnvelope`

Same setup; payload `<task_result>\n{"findings":[],"evidence":["checked"]}\n</task_result>`; Capture must fail with an
error containing `nested_envelope` or `envelope`.

---

## File 6: `review_unachievable_slot_e2e_test.go` (3 tests from review_unachievable_lens_slot)

Local helper (name free): `reviewTransitionArgumentValue(t, input ReviewTransitionInput, name string) string`: the
`Value` of the first argument named `name`; Fatal `collect input <q input.Name> carries no <q name> argument`.

Each test: `reviewEnabledHome`; repo; `started = startHighRiskCLIReview` (4 lenses). "STATUS" = Run `["status",
"--cwd", repo, "--lineage", started.LineageID, "--contract", V2, "--next-transition"]` (Fatal `STATUS
--next-transition: …`) and strict decode. From the first STATUS, `pending = Collect.Inputs[0]`, and `lineage`,
`target`, `revision` = the values of its arguments `lineage`, `target`, `expected-revision`; `subjectHash =
pending.ArtifactSubject.SubjectHash`. "Unachievable (extra…)" = Run `["capture-unachievable", "--cwd", repo,
"--lineage", lineage, "--target", target, "--expected-revision", revision] + extra`.

### Test: `TestReviewCaptureUnachievableLensSlotStopsStatusFromReofferingIt`

1. STATUS: `Kind == collect`, `ReasonCode == "reviewer_results_required"`, `Collect` with exactly 4 inputs (one per
   lens). `pending.ArtifactSubject` non-nil with a non-empty `SubjectHash`.
2. Unachievable (`--request-hash`, subjectHash, `--reason`, `relay_transport_bound_exceeded`, `--detail`, `elapsed 42s
   against a 30s host relay bound`) succeeds (Fatal `review capture-unachievable: …`); strict decode into
   `reviewUnachievableLensCaptureArtifact`: `Recorded`, `Lens == SelectedLenses[0]` (`review-risk`), `SelectedOrder ==
   0`.
3. STATUS again, keeping the raw bytes `afterRaw`: `Kind == stop`, `ReasonCode == "unachievable_lens_slot"`,
   `Collect == nil`. `validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"),
   afterRaw)`. `UnachievableLensSlots` non-nil with exactly one slot `declaredSlot`: `Lens == SelectedLenses[0]`,
   `SelectedOrder == 0`, `SubjectHash == subjectHash`, `Reason == "relay_transport_bound_exceeded"`,
   `Withdraw.Operation == "review.capture-unachievable"`, `Withdraw.Command` starts with the literal
   `lsh review capture-unachievable ` (trailing space; `review-ledger-contract.md:219` cites this location).
4. STATUS once more (restart safety): still `stop` / `unachievable_lens_slot`.
5. Store; load: exactly one `State.UnachievableLensAttempts` entry with `Lens == SelectedLenses[0]`, `SelectedOrder
   == 0`, `SubjectHash == subjectHash`, `Reason == "relay_transport_bound_exceeded"`; `State.State == reviewing`.
6. Withdraw using only `declaredSlot`: Run `["capture-unachievable", "--cwd", repo] + each
   declaredSlot.Withdraw.Arguments[i].Token` (Fatal `review capture-unachievable --withdraw=true (recovered from the
   stop): …`); strict decode into `reviewUnachievableLensWithdrawalArtifact`: `Withdrawn == true`.
7. STATUS: `Kind == collect`, `ReasonCode == "reviewer_results_required"`, exactly 4 inputs, and `Inputs[0]
   .ArtifactSubject` non-nil with `SubjectHash == declaredSlot.SubjectHash`.
8. Load: zero `UnachievableLensAttempts`.

### Test: `TestReviewCaptureUnachievableRejectsMismatchedRequestHash`

1. STATUS; binding values from input 0.
2. Unachievable (`--request-hash`, `"sha256:" + 64×"0"`, `--reason`, `relay_transport_bound_exceeded`) must fail.
3. Store; load: zero `UnachievableLensAttempts`.

### Test: `TestReviewCaptureUnachievableWithdrawIsIdempotentAndRefusesBadCombinations`

1. STATUS; binding values and `subjectHash` from input 0.
2. Unachievable (`--request-hash`, subjectHash, `--withdraw=true`, `--reason`, `relay_transport_bound_exceeded`) to
   `io.Discard` must fail.
3. Unachievable (`--request-hash`, subjectHash, `--withdraw=true`) on a never-declared slot succeeds (Fatal `withdraw
   of a never-declared slot: …`); strict decode: `Withdrawn == false`.
4. Declare: Unachievable (`--request-hash`, subjectHash, `--reason`, `relay_transport_bound_exceeded`) succeeds.
   Store. Withdraw (`--withdraw=true`) succeeds. `beforeReplay` = load.
5. Replay the same withdrawal into a buffer: succeeds (Fatal `exact replay of an already-withdrawn declaration: …`);
   strict decode: `Withdrawn == false`. Load: `Revision == beforeReplay.Revision`.

---

## File 7: `review_rejected_recapture_e2e_test.go` (3 tests from review_incident_recapture)

Local declarations (names free):
- `envelopelessReviewerPayload` (const) = `{"findings":[],"evidence":["inspection: reviewed every frozen candidate path"]}`
  (findings and evidence but no `subject_hash` or `inspection`).
- `failEnvelopelessCapture(t, repo, started ReviewFacadeStartResult, record RT.CompactRecord)`: write the constant to
  `malformed.json` (0600); Capture (default binding) to `io.Discard` must fail (Fatal `envelope-less reviewer payload
  was admitted; …`). Split the error text at the first `; the rejected reviewer payload was preserved at `: the part
  before must equal exactly `reviewer artifact admission incomplete: reviewer did not report completed candidate
  inspection`, and the part after must be non-empty.
- `assertCompactAuthorityOmitsRejectedCapture(t, authorityRoot string, forbidden ...[]byte)`: walk `authorityRoot`
  (`filepath.Walk`); for every regular file, read it and Fatal `compact authority retained rejected reviewer capture
  material in <path>` when it contains any forbidden byte string; a walk error is Fatal `scan compact authority for
  rejected reviewer capture material: …`.

"Read status" = Run `["status", "--contract", V2, "--next-transition", "--cwd", repo, "--lineage",
started.LineageID]` (Fatal on error) and strict decode.

### Test: `TestReviewCaptureResultRecapturesSameLensAfterRejectedAdmission`

1. `reviewEnabledHome`; `(repo, started, store, record) = newArtifactReview(t, true)`.
2. Read status: `NextTransition` and `Collect` non-nil with at least one input; `offered = Inputs[0]`.
3. `failEnvelopelessCapture`.
4. Load `afterRejected`: `Revision == record.Revision` and `State` deeply equal to `record.State`; zero
   `AdmittedRoleResults`.
5. `authorityRoot = Dir(Dir(store.Dir))`; `digest = sha256(envelopelessReviewerPayload)`;
   `assertCompactAuthorityOmitsRejectedCapture(authorityRoot, <the payload bytes>, <lowercase hex digest>, "sha256:" +
   <hex digest>)`. `authorityRoot/incidents/<lineage>` must not exist (`os.IsNotExist` of the `Lstat` error).
6. Read status again: input 0 deeply equal to `offered`.
7. Write the admitted payload (lens0, 0) to `corrected.json`; Capture with the default binding (lens0, order 0,
   `--input corrected.json`) succeeds (Fatal `corrected capture after rejected admission was refused: …`); strict
   decode into `reviewResultArtifact`: `AdmissionDecision == completed` (4 lenses, so not terminal).
8. Replay the same Capture: no error and byte-identical output.
9. Admitted payload with the evidence `inspection: different evidence over every frozen candidate path` written to
   `different.json`; the same binding with that input must fail (single assignment).
10. `artifact.Reference != ""` and `artifact.Path == ""`.

### Test: `TestRetiredReviewResultVerbsAreAbsent` (2 subtests)

No HOME helper. Subtests `preserve-result` and `dispose-result`: Run `[verb, "--help"]` into a buffer; the error must
be non-nil and contain `unknown review command`, and the output must not contain the verb. Then Run `nil` (usage)
succeeds, and the usage text contains neither verb.

### Test: `TestReviewCaptureResultRecapturesSameLensAfterPreInspectionAccessFailure`

1. `reviewEnabledHome`; `newArtifactReview(t, true)`.
2. Read status: `Kind == collect`, `ReasonCode == "reviewer_results_required"`, at least one input; `offered =
   Inputs[0]`. `reviewTransitionArgumentMap(offered.Arguments)` (no error) maps `lineage` → `started.LineageID`,
   `target` → `record.State.InitialSnapshot.Identity`, `expected-revision` → `record.State.CapturePhaseRevision`,
   `lens` → `lens0` (`review-risk`), `order` → `0`. `offered.ArtifactSubject` non-nil with `LineageID ==
   started.LineageID`, `AuthorityRevision == record.State.CapturePhaseRevision`, `TargetIdentity ==
   record.State.InitialSnapshot.Identity`, `Lens == lens0`, `SelectedOrder == 0`.
3. `incomplete = admitted result (lens0, 0)` with `Inspection.Status = "incomplete"`, `Inspection.Paths = []` and
   `Evidence = ["provider access failed before candidate inspection"]`; `incomplete.SubjectHash ==
   offered.ArtifactSubject.SubjectHash`. Marshal; write `incomplete.json`.
4. `captureArgs = ["--cwd", repo, "--lineage", lineage, "--expected-revision", record.State.CapturePhaseRevision,
   "--target", identity, "--lens", lens0, "--order", "0", "--input", <incomplete.json>]`. Capture must fail with an
   error containing `reviewer did not report completed candidate inspection`.
5. Load: `Revision == record.Revision` and zero `AdmittedRoleResults` (checked twice in the original; once is
   enough).
6. Read status: input 0 deeply equal to `offered`.
7. Replace the last argument with the admitted payload file `corrected.json`; Capture succeeds (Fatal `corrected
   capture after STATUS reoffer: …`); strict decode into `reviewResultArtifact`: `completed`, `Reference != ""`,
   `Path == ""`.

---

## File 8: `review_zero_lens_lifecycle_e2e_test.go` (5 tests from review_low_risk_lifecycle)

No local helpers. "Bound START (extra…)" = Run `boundNegotiatedStartArgs(t, ["start", "--contract", V2, "--cwd",
repo] + extra)` (Fatal on error) and strict decode into `ReviewIntegrationStartResult`.

### Test: `TestOrdinaryMarkdownLowRiskLifecycleNeedsNoExternalEvidence`

1. `reviewEnabledHome`; repo; `docs/ordinary-guide.md` (new) = 129 lines `ordinary documentation line %03d` (1 to
   129) joined by `\n` plus a final `\n` (the same text as `writeZeroLensDocumentationCandidate`; the original
   inlines it).
2. Bound START: `RiskLevel == low`, `ChangedLines == 129`, `CorrectionBudget == 65`, `State == approved`, `Action ==
   "closed"`, `LensesRequired == false`, `SelectedLenses` deeply equal to `[]string{}` (non-nil, empty). The raw output
   contains `"selected_lenses": []`.
3. Store; `assertApprovedCompactAuthorityBurned(store, lineage)`; `os.Stat(store.StatePath())` reports not-exist.
4. Direct START `["--cwd", repo, "--lineage", started.LineageID]` succeeds; strict decode into
   `ReviewFacadeStartResult`: `State == approved`, `Action == "closed"`, `SelectedLenses` deeply equal to
   `[]string{}`, raw output contains `"selected_lenses": []`.
5. `assertApprovedCompactAuthorityBurned(store, lineage)` again.

### Test: `TestActiveMDXRequiresReviewerEvidence`

1. `reviewEnabledHome`; repo; `docs/guide.mdx` (new) = `import Widget from './widget'\n\n# Active guide\n`.
2. Bound START into `output`: `RiskLevel == medium` and exactly one selected lens.
3. `legacy = ReviewFacadeStartResult{LineageID, TargetIdentity: started.RepositoryContext.TargetIdentity,
   SelectedLenses}`; `captureCleanCLIReviewerResult(t, repo, legacy, 0, &output)` (appends to the same buffer). The
   buffer contains `lsh.review-last-event-closure/v1`.

### Test: `TestLowRiskNativeVerificationSupportsStagedProjection`

1. `reviewEnabledHome`; repo; `docs/staged-guide.md` = `staged documentation\n` (`MkdirAll` 0755, `os.WriteFile`
   0644); `git add -- docs/staged-guide.md`.
2. Bound START (`--projection`, `staged`): `RiskLevel == low`, `Projection == staged`, `SelectedLenses` deeply equal
   to `[]string{}`.
3. Run `["validate", "--contract", V2, "--cwd", repo, "--lineage", started.LineageID, "--gate", "pre-commit"]`
   succeeds (Fatal `staged pre-commit gate: …`).

### Test: `TestLowRiskNativeVerificationSupportsBaseWorkspaceOverlay`

1. `reviewEnabledHome`; repo; `base = git rev-parse HEAD` (trimmed). `docs/committed.md` = `committed
   documentation\n` (`MkdirAll` docs 0755; `os.WriteFile` 0644); `git add docs/committed.md`; `git commit -qm "branch
   documentation"`. `docs/overlay.md` = `overlay documentation\n` (untracked).
2. `(_, digest) = RT.SnapshotBuilder{repo}.IntendedUntrackedInventory(context.Background())`.
3. Direct START `["--cwd", repo, "--base-ref", base, "--workspace-overlay", "--lineage", "low-risk-overlay",
   "--untracked-scope=exclude", "--expected-untracked-inventory=" + digest]` succeeds; strict decode into
   `ReviewFacadeStartResult`: `State == approved`, `Action == "closed"`.

### Test: `TestMediumReviewClosesOnCapturedEvidence`

1. `reviewEnabledHome`; repo; `tracked.txt` = `candidate\n` (`os.WriteFile`).
2. `started = startReviewOperationFixture(t, repo, "review-medium-needs-evidence")` (one lens).
3. `reviewer.json` = `{"lens":"reliability","findings":[],"evidence":["reviewed the exact candidate tree"]}` (raw,
   0600). Store.
4. `captureReviewCLIResultFiles(t, repo, started.LineageID, [reviewer.json])` returns nil.
5. `assertApprovedCompactAuthorityBurned(store, lineage)`; `os.Stat(store.StatePath())` reports not-exist.

---

## Cross-file dependencies

Checked by compiling the package with the five originals replaced by an empty `package cli` file
(`go test -c -o /dev/null -gcflags=-e -overlay <map> ./internal/cli`). Every undefined name, with its users outside
K15 (basenames without `_test.go`; "covered" = a deletion candidate in `test-triage.tsv` that still compiles today):

| Name and signature | Defined today in | Used outside K15 by | Used inside K15 by |
|---|---|---|---|
| `newArtifactReview(t *testing.T, high bool) (string, ReviewFacadeStartResult, reviewtransaction.CompactStore, reviewtransaction.CompactRecord)` | review_artifact | cli_regression (K1, rewritten), review_next_transition_e2e (K13, rewritten), review_binding_mismatch_recapture, review_lens_context, review_reopen_admitted, review_provider_role_materialize, review_partial_capture_deadend, review_slot_conflict_classification (K16), review_asset_provenance, review_repair (K19) | review_artifact, review_incident_recapture |
| `admittedReviewerResultForTest(t *testing.T, repo string, record reviewtransaction.CompactRecord, lens string, order int) facadeReviewerResult` | review_artifact | cli_regression (K1), compat_status (K6), review_start_context_e2e (K11), review_frozen_status (K14), review_binding_mismatch_recapture, review_provider_role_materialize (K16), review_committed_correction, review_committed_correction_pinned_base (K18) | review_artifact, review_last_event_closure, review_incident_recapture |
| `admittedReviewerPayloadForTest(t *testing.T, repo string, record reviewtransaction.CompactRecord, lens string, order int, evidence ...string) []byte` | review_artifact | review_context_e2e (K10), review_passive_delta_e2e (K13), review_frozen_status (K14), review_provider_role_materialize, review_partial_capture_deadend, review_slot_conflict_classification (K16), review_asset_provenance (K19) | review_artifact, review_incident_recapture |
| `assertArtifactRevision(t *testing.T, store reviewtransaction.CompactStore, revision string)` | review_artifact | review_operation_contract (covered) | review_artifact |
| `captureCleanCLIReviewerResult(t *testing.T, repo string, started ReviewFacadeStartResult, order int, stdout *bytes.Buffer)` | review_last_event_closure | review_v2_transition_schema (K2), compat_published_schema (K6), review_git_edges_e2e (K10), review_atomic_start_e2e (K12), review_lens_context (K16), review_boundary_advancement, review_committed_base_diff_acknowledgement, review_committed_correction (K18) | review_last_event_closure, review_low_risk_lifecycle |
| `captureCLIReviewerResultWithFindings(t *testing.T, repo string, started ReviewFacadeStartResult, order int, findings []facadeFinding, stdout *bytes.Buffer)` | review_last_event_closure | review_start_context_e2e (K11), review_status_transition_fixtures (K13), review_restricted_process_temp (K14), review_lens_context, review_reopen_admitted, review_runtime_budget (K16), review_correction_untracked_binding, review_recovery_target_kind, review_recover_intended_untracked (K17), review_boundary_advancement, review_committed_base_diff_correction, review_committed_correction (K18) | review_last_event_closure |
| `assertApprovedCompactAuthorityBurned(t *testing.T, store reviewtransaction.CompactStore, lineage string)` | review_last_event_closure | compat_published_schema (K6), review_context_e2e, review_git_edges_e2e (K10), review_start_context_e2e (K11), review_atomic_start_e2e (K12), review_assess, review_frozen_status (K14), review_capture_result_lifecycle, review_provider_role_materialize (K16), review_committed_base_diff_acknowledgement, review_committed_correction_pinned_base (K18), review_reclaim (K19) | review_last_event_closure, review_artifact, review_low_risk_lifecycle |
| `assertApprovedAcknowledgementTransition(t *testing.T, transition *ReviewTransitionExecution, repo, lineage, target, revision string)` | review_last_event_closure | review_context_e2e (K10), review_frozen_status (K14), review_reclaim (K19), review_wrong_exits (covered) | review_last_event_closure, review_artifact |
| `providerCorrectionReadyWithoutVerificationEvidence(t *testing.T, startArgs ...string) (string, string, reviewtransaction.TargetedValidationRequest)` | review_last_event_closure | review_next_transition_scope_recovery (K14), review_asset_provenance, review_inspect_candidate, review_rejected_disposition (K19), review_validation_inconclusive (covered) | review_last_event_closure |
| `writeZeroLensDocumentationCandidate(t *testing.T, repo string)` | review_last_event_closure | review_passive_delta_e2e (K13), review_acknowledged_restart, review_status_baseref_untracked (K14), review_boundary_advancement (K18) | review_last_event_closure |
| Private closure of the rows above: `cliReviewerCaptureArgs`, `providerCorrectionReadyWithFindings` | review_last_event_closure | none (private) | review_last_event_closure |

That is ten shared names (the last row is their private closure, names free); all go to File 1.
`tests-k1.md:495`, `tests-k2.md:77`, `tests-k6.md:94, 99`, `tests-k10.md:124-125`, `tests-k11.md:110-111`,
`tests-k12.md:107`, `tests-k13.md:134-135` and `tests-k14.md:149-150` already name K15 (or its files) as their host;
`assertArtifactRevision` is named nowhere else because only a covered file uses it.

Used inside one original only (names free): `assertAcknowledgedEnvelope`, `runSelectorlessNegotiatedStatus`,
`startZeroLensPendingAcknowledgement`, `correctionRequiredForPlanCapture` and the eleven `continuationProbe*`
functions (review_last_event_closure); `assertNoAdmittedReviewerResults` (review_artifact);
`reviewTransitionArgumentValue` (review_unachievable_lens_slot); `envelopelessReviewerPayload`,
`failEnvelopelessCapture`, `assertCompactAuthorityOmitsRejectedCapture` (review_incident_recapture). No document
cites any of them.

K15 defines no type. Declarations K15 uses from other files: see "Shared dependencies". Note the dependencies on
units not yet rewritten: `startHighRiskCLIReview` (K16, review_capture_result_lifecycle) and
`newCandidateInspectionReview` (K19, review_inspect_candidate) must keep those names when those units land;
`captureReviewProcessStderr` moves to K14's shared file.

## References to these files elsewhere in the repo

`git grep` of the five basenames (all hits are docs; no Go code, script or build file reads these test files by
path):
- `docs/specs/go/test-triage.md:81` (the K15 row) and `docs/specs/go/test-triage.tsv` lines 151 (review_artifact),
  212 (review_incident_recapture), 220 (review_last_event_closure), 226 (review_low_risk_lifecycle), 333
  (review_unachievable_lens_slot).
- `docs/specs/go/cli-r1a.md:1332` and `docs/specs/go/cli-r6.md:818` ("existing tests around the unit":
  `review_artifact_test.go`) → Files 4 and 5.
- `docs/specs/go/cli-r3.md:1504` and `docs/specs/go/cli-r7.md:1006-1007` (existing tests:
  `review_unachievable_lens_slot_test.go`, `review_last_event_closure_test.go`) → Files 6 and 2.
- Unit specs naming these files as hosts of shared helpers: `tests-k1.md:495`, `tests-k2.md:77`, `tests-k6.md:94,
  99`, `tests-k10.md:124-125`, `tests-k11.md:110-111`, `tests-k12.md:107`, `tests-k13.md:134-135`,
  `tests-k14.md:149-150` → File 1.

**Locations cited in prompt specs** (literal → test location; keep the literal and the test name, then update the
location to the new file and line):
- `docs/specs/prompts/core/review-ledger-contract.md:219`: `"lsh review capture-unachievable "` ←
  `internal/cli/review_unachievable_lens_slot_test.go:115`
  (`TestReviewCaptureUnachievableLensSlotStopsStatusFromReofferingIt`, the `Withdraw.Command` prefix check) →
  File 6.

No other `Test…` name among the 51 is cited outside the five files. The tests read only published data
(`contracts/review-integration/v2/schemas/status-v9.schema.json` through the K13/K6 helpers); none is written.

## Done criteria

1. The eight new files compile in package `cli` with the five originals deleted, and every kept, covered or already
   rewritten file compiles unchanged (the ten shared names above exist with the same signatures).
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. Counts: 51 test functions (File 2: 16, File 3: 1, File 4: 18, File 5: 5, File 6: 3, File 7: 3, File 8: 5); 14
   subtests = 3 (recovery successor) + 4 (semantic admission) + 3 (lens forms) + 2 (slot classification) + 2
   (retired verbs).
4. No test skips. Only `TestReviewCaptureResultRejectsSemanticAdmissionBeforePublication` may call `t.Parallel()`
   (keeping it parallel is optional); it must not call a HOME helper.
5. The prompt-spec location above points at the new file and line.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capture_result_lifecycle_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_captured_lens_helper_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_inspect_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_lock_contention_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_negotiated_stderr_silence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_unachievable_lens_slot_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
