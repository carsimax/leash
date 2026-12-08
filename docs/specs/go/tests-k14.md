# K14: review STATUS tests (part b) and review assess in internal/cli

Unit K14 rewrites, clean-room, ten inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K14). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive, and
the nine shared declarations listed under "Cross-file dependencies" must keep their exact names and signatures,
because kept files and other units (K1, K6, K13, K15, K16, K17, K18) call them.

**Snapshot.** Branch `feat/own-license-rewrite` at `e48fed3bd`. All 54 test functions in scope pass today, with 63
subtests (`go test -count=1 -v -run '^(<names>)$' ./internal/cli`, about 31 s; the slowest test takes about 2 s).
None skips in a normal run; two skip under `-short` (marked below). None calls `t.Parallel()`, and none may: they
use `reviewEnabledHome`/`reviewModeHome` (`t.Setenv`), `t.Chdir`, `stubReviewConsole` (package seam) or swap
`os.Stderr`.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file |
|---|---:|---:|---|---|
| review_intended_untracked | 805 | 16 (45 subtests) | 2 shared + 3 local + 1 var | `review_status_shared_fixtures_test.go` (shared), `review_untracked_selection_e2e_test.go` (14), `review_untracked_selection_rules_test.go` (2) |
| review_assess | 486 | 13 (5 subtests) | 1 local | `review_assess_e2e_test.go` (13) |
| review_frozen_status | 419 | 5 (6 subtests) | 3 shared + 3 local | `review_status_shared_fixtures_test.go` (shared + staged fixture), `review_frozen_status_e2e_test.go` (5) |
| review_negotiated_stderr_silence | 302 | 8 | 1 shared | `review_status_shared_fixtures_test.go` (shared), `review_negotiated_silence_e2e_test.go` (8) |
| review_restricted_process_temp | 267 | 4 (2 subtests) | 4 local | `review_process_temp_e2e_test.go` (4) |
| review_status_start_convergence | 219 | 1 (4 subtests) | 2 shared | `review_status_shared_fixtures_test.go` (shared), `review_status_routing_e2e_test.go` (1) |
| review_status_lineage | 179 | 3 | none | `review_status_routing_e2e_test.go` (3) |
| review_status_baseref_untracked | 111 | 1 | none | `review_status_routing_e2e_test.go` (1) |
| review_next_transition_scope_recovery | 97 | 2 (1 subtest) | none | `review_status_routing_e2e_test.go` (2) |
| review_acknowledged_restart | 94 | 1 | 1 shared + 1 var | `review_status_shared_fixtures_test.go` (shared), `review_status_routing_e2e_test.go` (1) |
| **total** | **2,979** | **54 (63 subtests)** | | 7 new files |

None of the seven names exists in `internal/cli` today, none is proposed in `tests-k11.md`, `tests-k12.md` or
`tests-k13.md`, and `git grep` of each stem is empty. Every new file is `package cli` (internal: the tests touch
unexported identifiers). The grouping is a proposal; any split is fine as long as each test and helper lands exactly
once. Do not reuse an original basename: the originals are deleted.

**Names.** Keep every `Test…` name unchanged (three prompt-spec documents cite test locations, see "References").
Keep the nine shared declarations with the exact signature. Local helper names are free, but
`docs/specs/go/cli-r3.md` §4.4 (lines 1405-1432) lists `assertNoUntrackedSelectionAuthority`,
`assertReviewAssessNextTransition`, `executePrintedReview`, `intendedUntrackedSelectArgs`,
`intendedUntrackedSelection`, `intendedUntrackedStatus`, `reviewCapabilitySHA256Pattern` and
`reviewLedgerContractAsset` as test-only names that non-test code must not declare; keeping the names avoids touching
that list.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`. Every check is Fatal unless marked **Errorf** (`t.Errorf`, the test goes on).
- `V2` = `ReviewIntegrationContractV2` = `lsh.review-integration/v2`.
- `RT.` abbreviates package `reviewtransaction` (`github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`).
- `n×"c"` means `strings.Repeat("c", n)`.
- "Strict decode" = `decodeStrictReviewJSON` (K0). "Lenient decode" = `json.Unmarshal`, Fatal on error.
- "Run `args`" = `RunReview(args, &buf)` (production dispatcher in `review_facade.go`; on a negotiated failure it
  writes the failure envelope to `buf` and returns an error).
- "Direct START `args`" = `RunReviewFacadeStart(args, &buf)` and "Plain STATUS `args`" = `RunReviewStatus(args,
  &buf)` (kept helper `review_context_entrypoints_test.go`; they surface the bare Go error and do not wrap it in a
  JSON envelope).
- "Status (args)" = `intendedUntrackedStatus(t, repo, args...)` (File 1). "Frozen status (lineage)" =
  `explicitFrozenReviewingStatus(t, repo, lineage)` (File 1).
- `writeReviewStartCandidate` (K11) stages a path Git did not know (`git add`) and only rewrites a known path; "(new)"
  / "(known)" marks which case applies. `writeUndeclaredWorkspaceFile` (K11) writes the file (creating parent
  directories) without any git command: an untracked file.
- `initReviewCLIRepo` (K0): a fresh repo with one commit `base` containing `tracked.txt` = `base\n`.
- `git X` means `runReviewCLIGit(t, repo, X...)` (K0; Fatal on error, returns stdout).
- "No authority" = `assertNoUntrackedSelectionAuthority(t, repo)` (File 2): `RT.DiscoverCompactStores(ctx, repo)`
  returns no error and zero stores; otherwise Fatal `incomplete untracked intent created authority: …`.
- "Select args (d, p…)" = `intendedUntrackedSelectArgs(d, p…)` (File 2): `["--untracked-scope=select",
  "--expected-untracked-inventory=" + d]` then `"--intended-untracked=" + p` for each path, in order.

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `reviewNextTransitionExecute` / `Collect` / `Stop` | `execute` / `collect` / `stop` |
| `reviewCaptureResultCaptureOperation` | `review.capture-result` |
| `ReviewIntegrationStatusSchemaV9` | `lsh.review-integration.status/v9` |
| `ReviewIntegrationFailureSchemaV2` | `lsh.review-integration.failure/v2` |
| `ReviewMutationNotStarted` | `not_started` |
| `ReviewAssessmentSchema` | `lsh.review-assessment/v1` |
| `reviewIntendedUntrackedSelectionSchema` | `lsh.review-intended-untracked-selection/v1` |
| `reviewSubmissionValuePlaceholder` | `{{value}}` |
| `reviewIntendedUntrackedInventoryCommand` | ``lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <runtime> --next-transition`` |
| `reviewStartEmptyCandidateHint` | `the candidate has no pending changes; already-committed work can be reviewed by rerunning review start with --base-ref <commit> naming the base to compare against` |
| `reviewStatusTargetSelectorsRequireContractReason` | `review status target selectors require --contract lsh.review-integration/v2` |
| `reviewImmutableTransportUnsupportedCode` | `immutable_review_transport_unsupported` |
| `reviewConsentSkippedNotice` | `lsh reviewed this change without asking, because this session has no terminal to answer on. Run 'lsh review mode disable' to turn reviews off, or 'lsh review mode status' to see the current setting.` |
| `errReviewDeclinedForCandidate` | sentinel `errors.New("review declined for this candidate")` (`review_mode.go`) |
| `RT.LargeChangeLines` | `400` |
| `RT.RiskReasonNonExecutableOnly` / `ExecutableChange` / `HotPath` | `non_executable_only` / `executable_change` / `hot_path` |
| `RT.TargetCurrentChanges` / `TargetBaseDiff` / `TargetBaseWorkspaceOverlay` | `current-changes` / `base-diff` / `base-workspace-overlay` |
| `RT.ProjectionWorkspace` / `ProjectionStaged` | `workspace` / `staged` |
| `RT.TargetApplicabilityCurrent` / `Unrelated` / `Corrupted` | `current_target` / `unrelated` / `corrupted` |
| `RT.TargetStatusActionStart` / `Recover` | `start` / `recover` |
| `RT.RecoveryEscalated` | `escalated` |
| `RT.StateReviewing` / `CorrectionRequired` / `Approved` / `Escalated` | `reviewing` / `correction_required` / `approved` / `escalated` |
| `RT.RiskLow` / `RiskMedium` / `RiskHigh` | `low` / `medium` / `high` |
| `RT.LensRisk` / `LensResilience` / `LensReadability` / `LensReliability` | `review-risk` / `review-resilience` / `review-readability` / `review-reliability` |
| `RT.ModeOrdinaryBounded` | `ordinary_bounded` |
| `RT.AuthorityStatusActive` | `active` |
| `RT.GateInvalidated` / `RT.RDDDeliveryUnmanaged` | `invalidated` / `unmanaged` |
| `RT.EvidenceDeterministic` / `RT.CausalIntroduced` | `deterministic` / `introduced` |
| `model.AgentClaudeCode` | `claude-code` |

JSON keys the tests reach (struct field → key): `ReviewAssessmentResult` `schema`, `risk`, `reasons` (`code`, `path`,
`detail`), `changed_paths`, `changed_lines`, `candidate` (`kind`, `base_ref` omitempty, `consumed`), `review_due`,
`review_due_reason`, `next_transition` (omitempty; `operation`, `command`, `arguments`). `ReviewTargetStatusResult`
`eligible_untracked_inventory` (omitempty: absent when empty). `reviewIntendedUntrackedSelection` `schema`,
`untracked_scope`, `expected_untracked_inventory`, `intended_untracked`. `ReviewTransitionSubmission`
`operation_token`, `argument_tokens`, `value`; its value `slot`, `domain`, `schema`, `substitution_location`.
`ReviewIntegrationFailure` `schema`, `contract`, `phase`, `code`, `mutation_outcome`, `authority_applicability`,
`cause`.

Production functions the tests call directly (non-test files of `internal/cli` unless `RT.`):
`RunReview`, `RunReviewMode(args, w) error` (`review_mode.go`), `RunReviewCaptureResult(args, w) error`
(`review_artifact.go`), `SplitPrintedCommandWords(command) ([]string, error)` (`review_printed_command.go`),
`reviewConsentFollowUpBase(cwd, target, evidence string, projection RT.Projection, lineage, baseRef, policy, focus,
trace string, committedOnly, workspaceOverlay bool, contract, runtimeAgent, locale string, intendedScope
reviewIntendedUntrackedScope) string` (`review_facade.go`), `reviewTransitionArgumentMap(arguments, operation
...string) (map[string]string, error)`, `reviewTransitionShellWord(token) string` (`review_next_transition.go`),
`(ReviewTransitionSubmission).Validate() error`, `(ReviewTargetStatusResult).Validate() error`,
`reviewAssessPublicRisk(RT.RiskLevel) (string, error)` (`review_assess.go`), `recordReviewConsentAsked(ctx, repo)
error` and `reviewConsentNoticeAlreadyShown(ctx, repo) (bool, error)` (`review_mode.go`), type
`*reviewIntegrationPreflightError` with method `classification()` (field `Code`), type
`*ReviewIntegrationFailureError` (field `Failure`), `canonicalProviderRoleResult(facadeValidationResult) ([]byte,
error)` and `reviewProviderCloseTargetedValidatorRaw(ctx, repo, store, state, revision, payload)` returning four
values whose third is the closure (field `State`) and fourth an error (`review_provider_roles.go`).
`RT.`: `SnapshotBuilder{Repo}` methods `BuildStoredSnapshot`, `ClassifySnapshotRisk`, `FrozenCandidateContext`,
`IntendedUntrackedInventory(ctx) (_, digest string, error)`; `NewCompactState`, `CompactAuthoritativeStore`,
`OpenRepositoryIdentityLease`, `CompactStore.CreateOrReplayAtomicStart`, `.Load`, `.StatePath`,
`CompactRevisionForState`, `NewArtifactSubject`, `DiscoverCompactStores`, `RDDConsentAsked(ctx, repo) (bool, error)`,
type `AuthorityStatusReport` (fields `Status`, `Entries[].LineageID`). `assets.MustRead` (`internal/assets`).

## Shared dependencies (defined elsewhere; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes HOME for the package; tests that call no HOME helper run under it. |
| `reviewEnabledHome`, `reviewModeHome`, `initReviewCLIRepo`, `runReviewCLIGit`, `decodeStrictReviewJSON`, `decodeReviewIntegrationFailure(t, payload) ReviewIntegrationFailure`, `containsString(values, want) bool`, `reviewCLIAuthorityRoot(t, repo) string`, `writeReviewCLIJSON(t, path, value)`, `stubReviewConsole(t, interactive bool, answer string) *bytes.Buffer`, `assertReviewConsentPrompt(t, prompt, reason string) string` | `testhelpers_test.go` (K0) | See `tests-k0.md`. `reviewModeHome` sets a temp HOME only; `reviewEnabledHome` also enables review mode globally. `stubReviewConsole` replaces the consent console (interactive flag, scripted answer) and returns the buffer that collects console output. |
| `writeReviewStartCandidate`, `writeUndeclaredWorkspaceFile`, `decodeNegotiatedReviewStart(t, payload) ReviewIntegrationStartResult`, `runNegotiatedReviewStartWith(t, repo, lineage, extra...) ReviewIntegrationStartResult`, `boundNegotiatedStartArgs(t, args) []string`, `runConsentRelayStart(t, args) *bytes.Buffer`, `decodeConsentQuestion(t, payload) ReviewIntegrationConsentResult`, `invocationArgs(t, invocation) []string` | `review_start_fixtures_test.go` (K11, rewritten) | See `tests-k11.md` File 1. `boundNegotiatedStartArgs` adds the runtime agent binding; `runConsentRelayStart` runs START and Fatals on error; `invocationArgs` tokenizes a printed `lsh review …` invocation with the shipped splitter and drops `lsh`. |
| `unrelatedCredentialPath` = `unrelated-credentials.env`, `unrelatedCredentialContents` = `EXAMPLE_API_TOKEN=synthetic-placeholder-value-0000\nEXAMPLE_SECRET_KEY=synthetic-placeholder-value-1111\n`, `unrelatedCredentialMarker` = `synthetic-placeholder-value-0000`; `atomicStartV2(t, repo, lineage) ReviewIntegrationStartResult`, `atomicCompactStartStore(t, repo, lineage) RT.CompactStore`, `writeAtomicStartCorruptSibling(t, repo, version, lineage)`, `negotiatedStartTarget(started) string`, `negotiatedStartStatusForContract(t, repo, contract, selectors...) ReviewTargetStatusResult`, `executeStartTransition(t, repo, status) ReviewIntegrationStartResult` | `review_start_transition_fixtures_test.go` (K12, rewritten) | See `tests-k12.md` "Cross-file dependencies". |
| `initUnbornReviewCLIRepo(t) string` | `review_git_edges_e2e_test.go` (K10, rewritten) | A repo with no commit yet. |
| `reviewCommandDispatchVerbsFromSource(t, source []byte) map[string]bool` | `review_integration_doc_guard_test.go` (K2, rewritten) | The case-label verbs of the review dispatch switches. |
| `reviewLedgerContractAsset` (= `skills/_shared/review-ledger-contract.md`), `reviewStopReasonDocsSection(t, docs) string`, `reviewStopReasonDocsContinuations(t, section) map[string]string` | `review_stop_reason_table_test.go` (K2) | Stop-reason table rows keyed by reason code. |
| `reviewV2SchemaDirectory(t) string`, `readReviewV2SchemaDocument(t, root, name) map[string]any` | `review_v2_transition_schema_test.go` (K2) | Published `contracts/review-integration/v2/schemas/` reader. |
| `compileWholePublishedReviewSchema(t, version, name) *jsonschema.Schema`, `validatePublishedReviewSchema(t, schema, payload)` | `compat_published_schema_test.go` (K6) | The second lenient-decodes `payload` and Fatals unless the schema accepts it. |
| `compileWholeNativeStatusSchema(t, name) *jsonschema.Schema`, `derivedRangeTerminalStatus(t, repo) ReviewTargetStatusResult` | today `review_next_transition_test.go` / `review_next_transition_terminal_test.go`; after K13 `review_status_schema_helpers_test.go` / `review_status_transition_fixtures_test.go` | See `tests-k13.md` Files 1 and 2. `derivedRangeTerminalStatus` runs `status --cwd repo --contract V2 --next-transition`, strict-decodes and validates against `status-v9.schema.json`. |
| `pristineReviewingCLIFixture(t, repo) (revision, snapshotIdentity string)`, `staleReviewingAbandonBinding(t, repo, revision, snapshotIdentity) string`, `staleReviewingAbandonArgs(repo, revision, authorization) []string` | `cli_regression_test.go` (K1, rewritten) | See `tests-k1.md` (line 415 on): lineage `abandon-stale-reviewing`, then an authorized `abandon`. |
| `RunReviewFacadeStart`, `RunReviewStatus` | `review_context_entrypoints_test.go` (kept helper) | Direct START and plain `review status`. |
| `runLegacyFacadeStartForTest(t, args, stdout) error`, `runLegacyFacadeStartForTestBytes(t, args) ([]byte, error)`, `seedHistoricalApprovalForRepo(t, repo, lineage, extra...)` (fixture with field `Record`) | `review_legacy_start_test_helper_test.go` (kept helper) | Legacy START seam; historical approval seeding. |
| `startLowRiskFacadeReview(t, repo) string` | `review_lock_contention_test.go` (kept helper) | Writes `docs/ordinary-guide.md` (new) = 129 lines `ordinary documentation line %03d`, runs a bound negotiated START, requires low/approved/`closed`, returns the lineage. |
| `captureCLIReviewerResultWithFindings`, `writeZeroLensDocumentationCandidate(t, repo)`, `providerCorrectionReadyWithoutVerificationEvidence(t, startArgs...) (repo, lineage string, RT.TargetedValidationRequest)`, `assertApprovedCompactAuthorityBurned(t, store, lineage)`, `assertApprovedAcknowledgementTransition(t, execute *ReviewTransitionExecution, repo, lineage, target, revision)` | `review_last_event_closure_test.go` (K15) | `writeZeroLensDocumentationCandidate` writes `docs/ordinary-guide.md` (new), 129 lines. `providerCorrectionReadyWithoutVerificationEvidence` builds a new repo with a CRITICAL finding captured, corroborated and its correction ready for the targeted validator, and returns the targeted validation request. |
| `admittedReviewerResultForTest(t, repo, record, lens, order) facadeReviewerResult`, `admittedReviewerPayloadForTest(t, repo, record, lens, order, evidence...) []byte` | `review_artifact_test.go` (K15) | A clean admissible reviewer result for one lens (value / marshalled bytes). |
| `captureCorrectionPlanFromCurrentStatus(t, cwd, lineage, correctionLines)` | `review_correction_plan_request_test.go` (K17) | Captures pending refuters, then the offered correction plan. |
| `readLegacyAuthorityTree(t, root) map[string][]byte` | `review_invalidate_test.go` (K17) | Every regular file under `root` keyed by relative path, with its bytes. |
| `buildReviewProbeBinary(t) string`, `invokeReviewProbe(t, binary, repo, args...) (stdout []byte, stderr string, exit int)` | `review_escalated_committed_scope_test.go` (K18) | Builds `./cmd/lsh` from `../..` with `-buildvcs=false`; runs `<binary> review <args…>` with working directory `repo`, inheriting the test environment (HOME). |

Whichever unit lands later keeps those names.

---

## File 1: `review_status_shared_fixtures_test.go` (shared helpers, no tests)

The nine shared declarations plus the staged frozen fixture they need. Each starts with `t.Helper()` when it takes
`t`.

1. **`intendedUntrackedStatus(t *testing.T, repo string, args ...string) ReviewTargetStatusResult`** (from
   review_intended_untracked). Plain STATUS `["--contract", V2, "--next-transition", "--cwd", repo] + args`; Fatal
   `review status <args>: <err>\n<output>` on error; strict decode; return.
2. **`intendedUntrackedSelection(t *testing.T, status ReviewTargetStatusResult) (string, []string)`** (from
   review_intended_untracked). Fatal `selection transition = …` unless `NextTransition` non-nil, `Kind == collect`,
   `Collect` non-nil and exactly one input. That input must have `Name == "intended_untracked_selection"`, `Schema ==
   reviewIntendedUntrackedSelectionSchema`, `CaptureOperation == "external.select_intended_untracked"` (else Fatal
   `selection input = …`). Argument map of `input.Arguments` (no operation; Fatal on error); lenient-decode argument
   `eligible_paths_json` into `[]string`. Return `(arguments["expected_untracked_inventory"], paths)`.
3. **`explicitFrozenReviewingStatus(t *testing.T, repo, lineage string) ReviewTargetStatusResult`** (from
   review_frozen_status). Run `["status", "--contract", V2, "--next-transition", "--cwd", repo]`, plus `["--lineage",
   lineage]` only when `lineage != ""`; Fatal `frozen STATUS: <err>\n<output>`; strict decode; return.
4. **`frozenReviewingStatusFixture(t *testing.T, kind RT.TargetKind, intended []string) (string, RT.CompactStore,
   RT.CompactRecord)`** (from review_frozen_status). Returns `(repo, store, record)` of an open `reviewing` compact
   authority created directly in the store (no CLI START):
   - `kind == base-workspace-overlay`: Fatal `staged frozen fixture does not support intended untracked paths` when
     `intended` is non-empty; otherwise return `frozenStagedReviewingStatusFixture(t)` (item 6).
   - Otherwise: `reviewEnabledHome`; `repo = initReviewCLIRepo`; `base = git rev-parse HEAD` (trimmed);
     `service-token.ts` (new) = `export const token = 'frozen'\n` (0644). `target = RT.Target{Kind: kind,
     IntendedUntracked: copy of intended}` (non-nil, empty when `intended` is nil). For each intended path,
     `writeUndeclaredWorkspaceFile(path, "frozen intended\n", 0644)`. For `base-diff` only: `git add
     service-token.ts`, `git commit -qm "frozen base diff"`, `target.BaseRef = base`. Then
     `createFrozenReviewingStatusRecord(t, repo, "frozen-status-" + kind with "_" replaced by "-", target)` (so
     `frozen-status-current-changes`, `frozen-status-base-diff`).
5. **`createFrozenReviewingStatusRecord(t *testing.T, repo, lineage string, target RT.Target) (RT.CompactStore,
   RT.CompactRecord)`** (from review_frozen_status). Every error Fatal.
   1. `builder = RT.SnapshotBuilder{Repo: repo}`; `snapshot = builder.BuildStoredSnapshot(t.Context(), target)`;
      `(risk, lines) = builder.ClassifySnapshotRisk(t.Context(), snapshot)`.
   2. Lenses: `medium` → `[review-reliability]`; `high` → `[review-risk, review-resilience, review-readability,
      review-reliability]` (this order); otherwise none, and Fatal `fixture must select reviewer lenses: risk=<r>
      lines=<n>`.
   3. `state = RT.NewCompactState(RT.Start{LineageID: lineage, Mode: ordinary_bounded, Generation: 1, Snapshot:
      snapshot, PolicyHash: "sha256:" + 64×"1", RiskLevel: risk, SelectedLenses: lenses, OriginalChangedLines:
      &lines})`.
   4. `store = RT.CompactAuthoritativeStore(context.Background(), repo, state.LineageID)`; `lease =
      RT.OpenRepositoryIdentityLease(t.Context(), repo)`.
   5. `started = store.CreateOrReplayAtomicStart(t.Context(), RT.CompactAtomicStartRequest{State: state, Binding:
      RT.CompactAtomicStartBinding{LineageID: state.LineageID, WorktreeIdentity: lease.Identity().RepositoryRef,
      TargetIdentity: snapshot.Identity, Selector: target, PolicyHash: state.PolicyHash, Tier: state.RiskLevel,
      SelectedLenses: copy of state.SelectedLenses, OriginalChangedLines: state.OriginalChangedLines,
      CorrectionBudget: state.CorrectionBudget, CorrectionBudgetPolicy: state.CorrectionBudgetPolicy}})`.
   6. Return `(store, started.Record)`.
6. `frozenStagedReviewingStatusFixture(t) (string, RT.CompactStore, RT.CompactRecord)` (name free; only behind item
   4). Keeps a legal unrelated open lineage next to the one under test:
   1. `reviewEnabledHome`; repo; `unrelated-token.ts` (new) = `export const unrelated = 'open'\n`.
      `createFrozenReviewingStatusRecord(repo, "frozen-staged-unrelated", Target{Kind: current-changes,
      IntendedUntracked: []})`; Fatal `unrelated open frozen authority = …` unless its state is `reviewing` with at
      least one lens. `git commit -qm "commit unrelated authority subject"`.
   2. `base = git rev-parse HEAD`; `service-token.ts` (new) = `export const token = 'frozen'\n`.
      `createFrozenReviewingStatusRecord(repo, "frozen-staged-reviewing", Target{Kind: base-workspace-overlay,
      BaseRef: base, Projection: staged, IntendedUntracked: [], LedgerIDs: []})`.
   3. Fatal `open frozen staged authority = …` unless: state `reviewing`, at least one lens, `InitialSnapshot.Kind ==
      base-workspace-overlay`, `InitialSnapshot.Projection == staged`, `InitialSnapshot.Paths ==
      ["service-token.ts"]`, `Recovery == nil`. Return `(repo, store, record)`.
7. **`captureReviewProcessStderr(t *testing.T) func() string`** (from review_negotiated_stderr_silence). `os.Pipe()`
   (Fatal on error); save `os.Stderr`, set `os.Stderr` to the pipe's write end. The returned `stop` runs its body
   once (`sync.Once`): restore `os.Stderr`, close the write end, read all of the read end, close it (Fatal on read
   error), and remember the text; every call returns the remembered text. `t.Cleanup` calls `stop`. It catches any
   writer that resolves `os.Stderr` at call time (the consent console default and direct `fmt.Fprint(os.Stderr, …)`).
   Note: nothing drains the pipe while capturing, so a test must not write more than the pipe buffer to stderr.
8. **`reviewNegotiatedTransition(t *testing.T, repo string, extra ...string) (kind, reason, operation string, tokens
   []string)`** (from review_status_start_convergence). Run `["status", "--cwd", repo, "--contract", V2, "--agent",
   "claude-code", "--next-transition"] + extra`; Fatal `negotiated status failed: <err>\n<output>`. Locate the JSON
   payload with the regexp `(?s)\{.*\}` (first `{` to last `}`; Fatal `negotiated status produced no JSON payload` when
   there is none). Lenient-decode only `next_transition.kind`, `next_transition.reason_code`,
   `next_transition.execute.operation` and `next_transition.execute.arguments[].token` (Fatal `parse negotiated
   status: …`). Return kind, reason code, the execute operation (`""` without `execute`) and every argument token in
   order (nil without `execute`).
9. **`runReviewStartFollowingConsent(t *testing.T, tokens []string) string`** (from review_status_start_convergence).
   Run `["start"] + tokens`; Fatal `the exact START that STATUS offered failed: …`. When the output does not contain
   the literal `lsh.review-integration.consent/v3`, return it. Otherwise lenient-decode the `(?s)\{.*\}` payload into
   `{choices: [{answer, invocation}]}` (Fatal `parse consent envelope: …`); for the first choice whose `answer ==
   "granted"`, Run `invocationArgs(t, invocation)` into a new buffer (Fatal `the granted invocation the consent
   envelope named failed: …`) and return that output. No granted choice: Fatal `consent envelope carries no granted
   choice`. Keep the literal `lsh.review-integration.consent/v3` in this function: `review-ledger-contract.md:216`
   cites its location.
10. **`runTransitionTokens(t *testing.T, verb string, arguments []ReviewTransitionArgument)`** (from
    review_acknowledged_restart). Run `[verb] + each argument's Token` in order; Fatal `<verb>: <err>\n<output>`.

---

## File 2: `review_untracked_selection_e2e_test.go` (14 tests from review_intended_untracked)

Local helpers (names listed in cli-r3 §4.4; keep them):
- `reviewCapabilitySHA256Pattern` = regexp `^sha256:[0-9a-f]{64}$` (the published `$defs/sha256` shape).
- `assertNoUntrackedSelectionAuthority(t, repo)` and `intendedUntrackedSelectArgs(digest string, paths ...string)
  []string`: see "Conventions".
- `executePrintedReview(t, repo, command string) []byte`: `words = SplitPrintedCommandWords(command)`; Fatal
  `printed START = <command>: <err>` when splitting fails, fewer than 3 words, or the words do not start `lsh`,
  `review`, `start`. `t.Chdir(repo)`; Run `words[2:]` (that is `["start", …]`); Fatal `execute printed START: …`;
  return the output bytes.

"Replay with answer" (used by several tests): `tokens = [submission.OperationToken, "--cwd", repo] +
submission.ArgumentTokens`, with every `{{value}}` inside each token replaced by the answer JSON (`strings.ReplaceAll`).

### Test: `TestIntendedUntrackedPreflightRequiresExplicitIntentBeforeAuthority`

1. `reviewEnabledHome`; repo; untracked `candidate, with space.txt` = `candidate\n` (0644) and untracked
   `unrelatedCredentialPath` = `unrelatedCredentialContents` (0600).
2. `(digest, inventory) = intendedUntrackedSelection(Status())`. Inventory contains `candidate, with space.txt` and
   `unrelated-credentials.env`, and the joined inventory does not contain `synthetic-placeholder-value-0000` (paths,
   never bytes).
3. Direct START `["--cwd", repo, "--lineage", "missing-intent"]` fails, and the error contains both
   `--untracked-scope=exclude` and `digest`. No authority.
4. Direct START `["--cwd", repo, "--lineage", "exclude-untracked-only", "--untracked-scope=exclude",
   "--expected-untracked-inventory=" + digest]` fails with an error containing `reviewStartEmptyCandidateHint`
   (excluding the only untracked candidate leaves nothing). No authority.

### Test: `TestNegotiatedStatusUnbornUntrackedRequiresSelectionBeforeSnapshot`

1. `reviewModeHome`; `repo = initUnbornReviewCLIRepo`; `RunReviewMode(["enable", "--cwd", repo, "--scope",
   "global"])` succeeds.
2. Untracked `scripts/unborn-candidate.sh` = `#!/bin/sh\necho candidate\n` (0755).
3. Run `["status", "--cwd", repo, "--contract", V2, "--agent", "claude-code", "--next-transition"]` succeeds; strict
   decode. `(digest, inventory) = intendedUntrackedSelection`: `digest != ""`, inventory exactly
   `["scripts/unborn-candidate.sh"]`; `status.Authority == nil`. No authority.

### Test: `TestIntendedUntrackedSelectionSubmissionNamesMissingFields` (5 subtests; runs the built binary)

Process: every invocation goes through `invokeReviewProbe` (a real `lsh` child process in `repo`, no `--cwd`), so
stdout, stderr and the exit code are those of the binary.

1. `reviewEnabledHome`; `binary = buildReviewProbeBinary`; repo; untracked `docs/chosen, file.md` = `# Chosen\n`;
   `docs/tracked.md` (new) = `# Tracked\n`. `path` = `docs/chosen, file.md`.
2. Subtest **`schema`**: probe `["schema", "intended-untracked-selection"]`: exit 0, stderr `""`; strict decode stdout
   into `map[string]any`; it must deep-equal `readReviewV2SchemaDocument(reviewV2SchemaDirectory(t),
   "intended-untracked-selection.schema.json")`.
3. `preflight = ["status", "--contract=" + V2, "--next-transition=true", "--agent=claude-code"]`; probe it: exit 0,
   stderr `""` (Fatal); keep stdout as `before`; strict decode `offer`. `(digest, eligible) =
   intendedUntrackedSelection(offer)`. Fatal unless `offer.Action == start`, `NextTransition.ReasonCode ==
   "intended_untracked_selection_required"`, `offer.Authority == nil`, `eligible == [path]`. `submission =
   Inputs[0].Submission`: non-nil, `Value` non-nil, `OperationToken == "status"`.
4. `replay(answer)`: `args = [OperationToken] + ArgumentTokens`; `index = 1 + Value.SubstitutionLocation`; Fatal
   `invalid substitution` unless `index < len(args)` and `args[index] == "--intended-untracked-selection={{value}}"`;
   replace the first `{{value}}` in `args[index]` with the answer; return `args`.
5. `refused(cause, args…)`: probe `args`; strict decode stdout into `ReviewIntegrationFailure`; **Errorf** unless exit
   1, stderr exactly `Error: The negotiated review request is invalid. [invalid_request]\n`, `code ==
   "invalid_request"`, `phase == "preflight"`, `mutation_outcome == not_started`, `cause == cause`.
6. `R = "--intended-untracked-selection requires non-empty JSON fields: "`, `H = "; see 'lsh review schema
   intended-untracked-selection'"`. "Preflight unchanged" = probe `preflight` again: exit 0, stderr `""`, stdout
   byte-equal `before` (**Errorf**).
7. Table subtests (answer = `reviewIntendedUntrackedSelection{Schema: Value.Schema, UntrackedScope: scope,
   ExpectedInventory: inventory, Intended: []string{}}` marshalled; `refused(R + field + H, replay(answer)...)`; then
   preflight unchanged):

   | Subtest | scope | inventory | field |
   |---|---|---|---|
   | `empty-scope` | `""` | `digest` | `untracked_scope` |
   | `empty-inventory` | `exclude` | `""` | `expected_untracked_inventory` |

8. Mode subtests, for `paths` in `[[] (empty, non-nil), [path]]`; name `mode` = `exclude` for the empty list, `select`
   otherwise:
   1. `raw` = JSON object `{"schema": Value.Schema, "intended_untracked": paths}` (only those two keys);
      `pathsOnly = replay(raw)`. `refused(R + "untracked_scope, expected_untracked_inventory" + H, pathsOnly...)`.
      `refused("--intended-untracked-selection is mutually exclusive with legacy untracked selection flags",
      pathsOnly + "--untracked-scope=" + mode)`.
   2. Full answer `{Schema: Value.Schema, UntrackedScope: mode, ExpectedInventory: digest, Intended: paths}`; probe
      `replay(full)`: exit 0, stderr `""` (Fatal); strict decode `resolved`: `Authority == nil`;
      `Projection.IntendedUntracked` deep-equals `paths` (an empty list for exclude); `NextTransition.Kind == execute`,
      `ReasonCode == "fresh_target_ready"`, `Execute.Operation == "review.start"`. `t.Logf` the outcome.
   3. `select` only: `stale` = the full answer bytes with the first occurrence of `digest` replaced by `"sha256:" +
      64×"0"`; `refused(cause, replay(stale)...)` where `cause` is the text `untracked inventory changed; rerun `,
      then a backtick, then `reviewIntendedUntrackedInventoryCommand`, then a backtick, then ` before selecting paths`.
   4. Preflight unchanged.

### Test: `TestIntendedUntrackedSelectionSubmissionExecutesSelectedStatusThenPrintedStart`

1. `reviewEnabledHome`; repo; untracked `docs/chosen, file.md` = `# Chosen\n`, `docs/second file,with comma.md` =
   `# Second\n`, `unrelatedCredentialPath` (0600), `ignored.txt` = `ignored\n`, `.gitignore` = `ignored.txt\n`;
   `docs/tracked.md` (new) = `# Tracked\n`.
2. `status = Status("--agent", "claude-code")`: `NextTransition` collect with one input named
   `intended_untracked_selection`, schema `lsh.review-intended-untracked-selection/v1`, capture operation
   `external.select_intended_untracked`; `Submission` non-nil (Fatal `initial intended-untracked selection lacks its
   provider-owned selected-STATUS submission`); `OperationToken == "status"`, `Value` non-nil, `Value.Schema ==
   lsh.review-intended-untracked-selection/v1`, `Value.SubstitutionLocation == 4`, `ArgumentTokens[2] ==
   "--agent=claude-code"`.
3. Answer = `{Schema: lsh.review-intended-untracked-selection/v1, UntrackedScope: "select", ExpectedInventory: the
   input's argument expected_untracked_inventory, Intended: ["docs/chosen, file.md"]}`. Replay with answer; Run
   succeeds; strict decode `selected`: `Schema == status/v9`, `NextTransition.Execute.Operation == "review.start"`.
4. `started = decodeNegotiatedReviewStart(executePrintedReview(repo, selected.NextTransition.Execute.Command))`:
   `State == approved`, `Action == "closed"` (a zero-lens candidate).

### Test: `TestIntendedUntrackedSelectionSubmissionKeepsBaseRefTarget` (2 subtests)

A base-ref STATUS that asks for an untracked selection hands back a submission that re-enters the same target.

| Subtest | scope flag | expected token |
|---|---|---|
| `committed-only base diff` | `--committed-only` | `--committed-only=true` |
| `workspace overlay` | `--workspace-overlay` | `--workspace-overlay=true` |

Each: `reviewEnabledHome`; repo; `baseRef = git rev-parse HEAD`; `docs/committed.md` (new) = `# Committed\n`; `git
commit -qm "add committed doc"`; untracked `docs/chosen.md` = `# Chosen\n`.
1. `target = ["--agent", "claude-code", "--base-ref", baseRef, <scope flag>]`; `status = Status(target...)`;
   `(digest, inventory)`: inventory exactly `["docs/chosen.md"]`.
2. `submission = Inputs[0].Submission` non-nil. `submission.ArgumentTokens[3 : len-1]` (the selector between the
   agent token and the value slot) equals `["--base-ref=" + status.Projection.BaseTree, <expected token>]`.
   `submission.Validate()` is nil.
3. Answer `{schema, "select", digest, ["docs/chosen.md"]}`; replay with answer; Run succeeds; strict decode
   `submitted`.
4. `direct = Status(target + Select args(digest, "docs/chosen.md"))`. `submitted` and `direct` have equal
   `TargetIdentity`, `Projection.PathsDigest`, `Projection.BaseTree`. `submitted.Projection.Paths ==
   ["docs/chosen.md", "docs/committed.md"]`.

### Test: `TestIntendedUntrackedSelectionUsesCanonicalPathsAndPrintedStart`

1. Same workspace as the "ExecutesSelectedStatus" test (both chosen docs, credential file, `ignored.txt`,
   `.gitignore`, `docs/tracked.md`).
2. `(digest, inventory) = intendedUntrackedSelection(Status())`: inventory lacks `ignored.txt` and contains
   `unrelated-credentials.env` (ignored files excluded; a sensitive path is still eligible).
3. `sensitive = Status(Select args(digest, "unrelated-credentials.env"))`: both `Projection.Paths` and
   `Projection.IntendedUntracked` contain it.
4. `selected = Status(Select args(digest, "docs/chosen, file.md", "docs/second file,with comma.md"))`:
   `Projection.Paths == ["docs/chosen, file.md", "docs/second file,with comma.md", "docs/tracked.md"]`;
   `NextTransition.Kind == execute`, `Execute.Operation == "review.start"`, and `Execute.Command` contains
   `--intended-untracked=` exactly 2 times.
5. Execute the printed command: decoded start has `State == approved`, `Action == "closed"`.

### Test: `TestIntendedUntrackedInventoryChangesFailClosedBeforeAuthority` (2 subtests)

`reviewEnabledHome` once. Subtests `addition` (remove = false) and `removal` (remove = true). Each: new repo; untracked
`candidate.txt` = `candidate\n`; `digest` from `intendedUntrackedSelection(Status())`. `removal`: delete
`candidate.txt`; `addition`: untracked `added-after-status.txt` = `added\n`. Direct START `["--cwd", repo,
"--lineage", "stale-inventory-" + name] + Select args(digest, "candidate.txt")` fails with an error containing
`untracked inventory changed`. No authority.

### Test: `TestIntendedUntrackedInvalidIntentNeverCreatesAuthority` (7 subtests)

`reviewEnabledHome` once. Each subtest: new repo; untracked `candidate.txt`; `digest` as above; replace `<digest>` with
`digest` in each flag; direct START `["--cwd", repo, "--lineage", "invalid-intent"] + flags` must fail (Fatal `invalid
intent started review`); no authority.

| Subtest | Flags |
|---|---|
| `missing mode` | `--expected-untracked-inventory=<digest>` |
| `missing digest` | `--untracked-scope=exclude` |
| `exclude with selection` | `--untracked-scope=exclude`, `--expected-untracked-inventory=<digest>`, `--intended-untracked=candidate.txt` |
| `select without selection` | `--untracked-scope=select`, `--expected-untracked-inventory=<digest>` |
| `duplicate selected path` | `--untracked-scope=select`, `--expected-untracked-inventory=<digest>`, `--intended-untracked=candidate.txt`, `--intended-untracked=candidate.txt` |
| `nonmember path` | `--untracked-scope=select`, `--expected-untracked-inventory=<digest>`, `--intended-untracked=missing.txt` |
| `duplicate mode` | `--untracked-scope=exclude`, `--untracked-scope=exclude`, `--expected-untracked-inventory=<digest>` |

### Test: `TestIntendedUntrackedSelectWithoutPathsNamesSelectedPathContinuation`

`reviewEnabledHome`; repo; untracked `candidate.txt`; `digest`. Direct START `["--cwd", repo, "--lineage",
"select-without-path", "--untracked-scope=select", "--expected-untracked-inventory=" + digest]` fails; the error
contains `--untracked-scope=select`, `--intended-untracked=<repo-relative-path>` and
`--expected-untracked-inventory=<digest value>`, and does **not** contain `--untracked-scope=exclude`. No authority.

### Test: `TestIntendedUntrackedConsentFollowUpPreservesSelectedScope`

1. `reviewEnabledHome`; repo; untracked `scripts/deploy candidate.sh` = `#!/bin/sh\necho deploy\n` (0755).
2. `digest`; `status = Status(Select args(digest, "scripts/deploy candidate.sh"))`.
3. Strict decode `executePrintedReview(repo, status.NextTransition.Execute.Command)` into
   `ReviewIntegrationConsentResult` (a consent question). `invocation` = the first choice whose `Invocation` contains
   `--consent granted`; Fatal unless found and it contains `--intended-untracked` and `deploy candidate.sh`.
4. `started = decodeNegotiatedReviewStart(executePrintedReview(repo, invocation))`; `negotiatedStartTarget(started) ==
   status.TargetIdentity`.

### Test: `TestIntendedUntrackedRefusalsNameARunnableStatusInvocation`

Issues #2895 and #4040: a refusal names a runnable negotiated STATUS that publishes a digest the retry accepts.
1. `reviewEnabledHome`; repo; untracked `candidate.txt`; `digest`.
2. `undeclared` = error of direct START `["--cwd", repo, "--lineage", "runnable-inventory-undeclared"]`. Then
   untracked `added-after-status.txt` = `added\n`. `stale` = error of direct START `["--cwd", repo, "--lineage",
   "runnable-inventory-stale"] + Select args(digest, "candidate.txt")`.
3. For each `(name, err)` in `{"undeclared selection": undeclared, "stale inventory": stale}` (map; order free):
   1. `err` non-nil and contains `--contract lsh.review-integration/v2`.
   2. Extract the command: from the first occurrence of `` `lsh review status`` take the text after the backtick up
      to the next backtick; split on whitespace; drop the first two words (`lsh`, `review`); in each token replace
      `<repo>` with `repo` and `<runtime>` with `claude-code`.
   3. Run those tokens: must succeed (Fatal `… which the parser refuses`). Strict decode `recovered`:
      `EligibleUntrackedInventory` matches `reviewCapabilitySHA256Pattern`. Remember it per name.
4. No authority.
5. For each remembered `(name, d)`: direct START `["--cwd", repo, "--lineage", "runnable-inventory-" + name with
   spaces → "-" + "-retry", "--untracked-scope=select", "--intended-untracked=candidate.txt",
   "--expected-untracked-inventory=" + d]` succeeds (lineages `runnable-inventory-undeclared-selection-retry`,
   `runnable-inventory-stale-inventory-retry`).

### Test: `TestEligibleUntrackedInventoryPublishedUnconditionally` (4 subtests)

The top-level `eligible_untracked_inventory` is present in every declaration state and review mode and equals an
independently computed digest. Subtests in this order, each with its own HOME and repo, each writing untracked
`candidate.txt` = `candidate\n`:

| Subtest | Setup | STATUS |
|---|---|---|
| `undeclared` | `reviewEnabledHome` | `Status()` |
| `declared_select` | `reviewEnabledHome`; `digest` from `Status()` | `Status(Select args(digest, "candidate.txt"))` |
| `declared_exclude` | `reviewEnabledHome`; `digest` | `Status("--untracked-scope=exclude", "--expected-untracked-inventory=" + digest)` |
| `review_disabled` | `reviewModeHome`; `RunReviewMode(["disable", "--cwd", repo])` (output discarded); `tracked.txt` = `changed\n` (plain write) before the untracked file | `Status()`; Fatal unless `NextTransition` is `stop` with `ReasonCode == "review_disabled"` |

Then `(_, want) = RT.SnapshotBuilder{Repo: repo}.IntendedUntrackedInventory(context.Background())` (Fatal on error):
`want != ""` and `status.EligibleUntrackedInventory == want`.

The frozen `compact_reviewing` scenario of this rule lives in `TestExplicitFrozenReviewingStatusUsesFrozenUntrackedScope`
(File 5).

### Test: `TestStagedProjectionOmitsEligibleUntrackedInventoryKey`

`reviewEnabledHome`; repo; `candidate.go` (new) = `package candidate\n\nfunc staged() {}\n`; `git add candidate.go`.
Run `["status", "--cwd", repo, "--contract", V2, "--next-transition", "--projection", "staged"]` succeeds;
lenient-decode into `map[string]json.RawMessage`: key `eligible_untracked_inventory` is **absent** (not merely empty;
check the raw key, not a struct field).

### Test: `TestIntendedUntrackedSelectionPublishedSchemaMatchesDecoderRepresentation` (4 subtests)

Issue #4311: the published selection schema takes string paths, as the decoder does.
- `inventory` = `"sha256:" + 64×"a"`. `envelope(entries)` = the bytes
  `{"schema":"lsh.review-intended-untracked-selection/v1","untracked_scope":"select","expected_untracked_inventory":"<inventory>","intended_untracked":<entries>}`.
- `objectEnvelope` = `envelope([{"path":"docs/chosen.md","status":"A","old_mode":"000000","new_mode":"100644","deleted":false,"type_changed":false,"mode_only":false,"intended_untracked":true}])`.
- `schema = compileWholeNativeStatusSchema(t, "intended-untracked-selection.schema.json")` (before the subtests).

Subtests:
1. `published schema accepts the decoder's string entries`: `validatePublishedReviewSchema(schema,
   envelope(["docs/chosen.md"]))`.
2. `published schema rejects the retired object entries`: lenient-decode `objectEnvelope` to `any`;
   `schema.Validate` must fail.
3. `published schema rejects empty path entries`: same with `envelope([""])`; must fail.
4. `object representation is refused at preflight`: `reviewEnabledHome`; repo; untracked `docs/chosen.md` = `# Chosen\n`;
   `docs/tracked.md` (new) = `# Tracked\n`. `status = Status("--agent", "claude-code")`; `submission =
   Inputs[0].Submission` with non-nil `Value` whose schema is the selection schema. Replay with answer
   `objectEnvelope`; Run must fail; `errors.As(err, *ReviewIntegrationFailureError)`; strict decode stdout into
   `ReviewIntegrationFailure`. Both the stdout failure and `typed.Failure` have `Schema == failure/v2`, `Contract ==
   V2`, `Phase == "preflight"`, `Code == "invalid_request"`, `MutationOutcome == not_started`. No authority.

---

## File 3: `review_untracked_selection_rules_test.go` (2 pure tests from review_intended_untracked)

No git, no HOME.

### Test: `TestIntendedUntrackedSelectionSubmissionRejectsForeignSelector` (18 subtests)

`schema = compileWholeNativeStatusSchema(t, "status-v9.schema.json#/$defs/intended_untracked_submission")`; `T` =
40×"a". For each row: `tokens = ["--contract=" + V2, "--next-transition=true", "--agent=claude-code"] + selector +
["--intended-untracked-selection={{value}}"]`; `submission = ReviewTransitionSubmission{OperationToken: "status",
ArgumentTokens: tokens, Value: &ReviewTransitionSubmissionValue{Slot: "intended_untracked_selection", Domain:
"schema_bound_json", Schema: lsh.review-intended-untracked-selection/v1, SubstitutionLocation: len(tokens) - 1}}`.
**Errorf** unless `submission.Validate()` succeeds exactly when the row is valid. Marshal it, strict decode to `any`,
and **Errorf** unless `schema.Validate` succeeds exactly when the row is valid.

| Subtest | Selector tokens | Valid |
|---|---|---|
| `workspace` | `--projection=workspace` | yes |
| `committed-only base diff` | `--base-ref=T`, `--committed-only=true` | yes |
| `workspace overlay` | `--base-ref=T`, `--workspace-overlay=true` | yes |
| `bound workspace` | `--lineage=bound`, `--projection=workspace` | yes |
| `bound committed range` | `--lineage=bound`, `--base-ref=T`, `--committed-only=true` | yes |
| `bound workspace overlay` | `--lineage=bound`, `--base-ref=T`, `--workspace-overlay=true` | yes |
| `empty lineage` | `--lineage=`, `--projection=workspace` | no |
| `invalid lineage` | `--lineage=not--canonical`, `--projection=workspace` | no |
| `lineage too long` | `--lineage=` + 129×"a", `--projection=workspace` | no |
| `duplicate lineage` | `--lineage=bound`, `--lineage=foreign`, `--projection=workspace` | no |
| `misplaced lineage` | `--projection=workspace`, `--lineage=bound` | no |
| `foreign cwd` | `--lineage=bound`, `--cwd=/foreign`, `--projection=workspace` | no |
| `extra token` | `--lineage=bound`, `--base-ref=T`, `--committed-only=true`, `--recovery-successor=foreign` | no |
| `staged projection` | `--projection=staged` | no |
| `symbolic base ref` | `--base-ref=HEAD`, `--committed-only=true` | no |
| `base ref without scope` | `--base-ref=T`, `--projection=workspace` | no |
| `scope without base ref` | `--projection=workspace`, `--committed-only=true` | no |
| `no selector` | (none) | no |

### Test: `TestConsentFollowUpPrintedPathFlagsRoundTripWindowsNativePaths` (3 subtests)

`command = reviewConsentFollowUpBase(cwd, "sha256:target", "", workspace, "windows-path-roundtrip", "", policy,
"reliability", trace, false, false, V2, "", "", reviewIntendedUntrackedScope{})`; `words =
SplitPrintedCommandWords(command)` (Fatal on error). `words` must equal `["lsh", "review", "start", "--contract", V2,
"--cwd", cwd, "--target", "sha256:target", "--projection", "workspace", "--lineage", "windows-path-roundtrip"]`, then
`["--policy", policy]` when policy is set, then `["--trace", trace]` when trace is set.

| Subtest | cwd | policy | trace |
|---|---|---|---|
| `cwd` | `C:\Users\reviewer\gentle ai` | | |
| `policy` | `/repo` | `C:\Users\reviewer\policy files\review policy.json` | |
| `trace` | `/repo` | | `C:\Users\reviewer\traces\operation trace.json` |

(Backslashes are literal characters; Go raw strings in the original.)

---

## File 4: `review_assess_e2e_test.go` (13 tests from review_assess)

"Assess `args`" = Run `["assess", "--cwd", repo] + args`. "Assess JSON" = assess with `--json`, Fatal on error, then
lenient decode into `ReviewAssessmentResult` (Fatal `decode review assess envelope`). Tests without a HOME helper run
under TestMain's HOME.

Local helper **`assertReviewAssessNextTransition(t, transition *ReviewAssessmentNextTransition, repo, agent, baseRef
string)`** (name listed in cli-r3 §4.4). The shared invariant of every `review_due = true` envelope:
1. Fatal `review_due=true result published no next_transition` when nil; `Operation == "review.status"`.
2. Expected argument names, in order: `cwd`, `contract`, then `agent` when `agent != ""`, then `next-transition`, then
   `base-ref`, `committed-only` when `baseRef != ""`. The argument count must match.
3. Each argument at index i: `Name` equals the expected name; `Token == "--" + Name + "=" + Value`.
4. `Command == "lsh review status " + join(reviewTransitionShellWord(token) for each argument, " ")`.
5. Values: `cwd == repo`; `contract == V2`; `next-transition == "true"`; `agent` equals `agent` when set; when
   `baseRef` is set, `base-ref == baseRef` (verbatim) and `committed-only == "true"`.
Today only `("", "")` is used; keep the agent and base-ref branches.

### Test: `TestReviewAssessPassiveDocumentationCandidate`

Repo; `docs/guide.md` (new) = `ordinary documentation prose.\n`. Assess JSON: `schema == "lsh.review-assessment/v1"`,
`risk == "passive"`, `changed_paths == 1`, `candidate.kind == "current-changes"`, `candidate.base_ref == ""`;
exactly one reason with `code == "non_executable_only"` (the shared assessor's own fallback reason; do not assert an
empty list); `candidate.consumed == false`; `review_due == false`, `review_due_reason == "passive"`; no
`next_transition`.

### Test: `TestReviewAssessExecutableChangeCandidate`

Repo; `notes/scratch.txt` (new) = `some plain scratch content\n`. Assess JSON: `risk == "medium"`; exactly one reason,
`code == "executable_change"`, `path == "notes/scratch.txt"`; `changed_lines < 400`; `review_due == false`,
`review_due_reason == "under_budget"`; no `next_transition`.

### Test: `TestReviewAssessProcessBoundaryCandidate`

Repo; `internal/auth/login.go` (new) = `package auth\n`. Assess JSON: `risk == "high"`; some reason has `code ==
"hot_path"` and a `detail` containing `signal: auth`; `review_due == true`, `review_due_reason == "high_risk"`;
`assertReviewAssessNextTransition(next_transition, repo, "", "")`.

### Test: `TestReviewAssessCommittedOnlyBaseDiffMatchesStart`

1. `reviewEnabledHome`; repo; `baseRef = git rev-parse HEAD`; `scripts/deploy.sh` (new) = `echo deploy\n`; `git commit
   -qm "add deploy script"`.
2. Assess JSON `["--base-ref", baseRef, "--committed-only", "--json"]`: `candidate.kind == "base-diff"`,
   `candidate.base_ref == baseRef`.
3. `started = runNegotiatedReviewStartWith(repo, "review-assess-equivalence", "--base-ref", baseRef)`; `wantRisk =
   reviewAssessPublicRisk(started.RiskLevel)` (Fatal on error). `assessed.risk == wantRisk` and
   `assessed.changed_lines == started.ChangedLines` (assess never disagrees with START's classifier).

### Test: `TestReviewAssessUnbuildableCandidateNamesResolution`

Repo (clean). Assess `["--base-ref", "not-a-real-ref-4295"]` (no `--json`) fails; the error contains the literal `lsh
review assess` (a named resolution). Keep that literal on its own assertion line: `lsh-odd-rules-literals.md:686`
cites its location.

### Test: `TestReviewAssessJSONEnvelopeValidatesAgainstPublishedSchema` (3 subtests)

`schema = compileWholePublishedReviewSchema(t, "v2", "assess.schema.json")`. Each subtest: new repo; write the file
(new, 0644); Assess `["--json"]` succeeds; `validatePublishedReviewSchema(schema, output)`.

| Subtest | Path | Contents |
|---|---|---|
| `passive` | `docs/guide.md` | `ordinary documentation prose.\n` |
| `medium` | `notes/scratch.txt` | `some plain scratch content\n` |
| `high` | `internal/auth/login.go` | `package auth\n` |

### Test: `TestReviewAssessHumanReadableOutputOmitsJSON`

Repo; `docs/guide.md` (new) = `ordinary documentation prose.\n`. Assess `[]` (no `--json`) succeeds. The output
contains no `{`, contains `Risk: passive`, `Candidate: current-changes` and `review due: no (passive)`.

### Test: `TestReviewAssessHumanReadableOutputNamesDueTransition`

Repo; `internal/auth/login.go` (new) = `package auth\n`. Assess `[]` succeeds. The output contains the line text
`review due: yes (high_risk) -> lsh review status <reviewTransitionShellWord("--cwd=" + repo)> --contract=<V2>
--next-transition=true`.

### Test: `TestReviewAssessMediumAtBudgetIsNotReviewDue` (2 subtests)

Medium risk is never review-due by size alone.
1. `reviewEnabledHome`; repo; `base = git rev-parse HEAD`; `notes/scratch-large.txt` (new) = 400 lines `scratch change
   line %03d` (001…400) joined by `\n` plus a final `\n`; `git commit -qm "add large scratch file"`.
2. Subtests `without agent` and `with agent` (agent `claude-code`): Assess JSON `["--base-ref", base,
   "--committed-only", "--json"]` plus `["--agent", "claude-code"]` for the second. `risk == "medium"`;
   `changed_lines >= 400`; `review_due == false`, `review_due_reason == "under_budget"`, no `next_transition`;
   `candidate.consumed == false`.

### Test: `TestReviewAssessConsumedCandidateReportsAlreadyReviewed`

`reviewEnabledHome`; repo; `lineage = startLowRiskFacadeReview(repo)`; `store = RT.CompactAuthoritativeStore(t.Context(),
repo, lineage)`; `assertApprovedCompactAuthorityBurned(store, lineage)`. Assess JSON: `candidate.consumed == true`;
`review_due == false`, `review_due_reason == "already_reviewed"`; no `next_transition`.

### Test: `TestReviewAssessInvalidAgentRefusesTyped`

Repo; `docs/guide.md` (new). Assess `["--agent", "unknown-runtime"]` fails; `errors.As` into
`*reviewIntegrationPreflightError` succeeds; `typed.classification().Code == "immutable_review_transport_unsupported"`.

### Test: `TestReviewAssessDispatchedFromReviewCommand`

Read `review_facade.go` (relative to the package directory; Fatal on error);
`reviewCommandDispatchVerbsFromSource(source)["assess"]` is true.

### Test: `TestReviewAssessJSONFailsClosedOnCandidateErrors`

Issue #4332. `schema = compileWholePublishedReviewSchema("v2", "assess.schema.json")`; one clean repo.
1. Assess `["--json"]` fails; output non-empty; schema-valid; lenient decode: `risk == "high"`, `candidate.kind ==
   "current-changes"`; reasons non-empty and `reasons[0].code == "unassessable"`.
2. Reset; Assess `["--base-ref", "nonexistent-ref", "--json"]` fails; output non-empty; schema-valid; `risk ==
   "high"`, `candidate.kind == "base-diff"`, `candidate.base_ref == "nonexistent-ref"`.
3. Reset; Assess `["--json=false", "unexpected"]` fails and the output is empty.

---

## File 5: `review_frozen_status_e2e_test.go` (5 tests from review_frozen_status)

Local helpers (names free):
- `frozenCollectEnvelope(t, status) []byte` = `json.Marshal([status.Authority, status.Frozen, status.TargetIdentity,
  status.AuthorityTargetIdentity, status.Projection, status.NextTransition])` (Fatal on error).
- `captureFrozenReviewerResults(t, repo, record, count int)`: for `order, lens` over the first `count` selected
  lenses: `input = <t.TempDir()>/<lens>.json` written with `admittedReviewerPayloadForTest(repo, record, lens, order)`
  (0600); `RunReviewCaptureResult(["--cwd", repo, "--lineage", L, "--target", record.State.InitialSnapshot.Identity,
  "--lens", lens, "--order", strconv.Itoa(order), "--input", input])` succeeds. "Capture args" below means this
  argument list.

`L` = `record.State.LineageID`; `S` = `record.State.InitialSnapshot`. "Live drift" = `service-token.ts` (known) =
`export const token = 'live drift'\n` and untracked `live-untracked.txt` = `live drift\n`.

### Test: `TestExplicitFrozenReviewingStatusResumesPendingCandidateAfterDrift` (3 subtests)

`reviewEnabledHome` once. Subtests named `current-changes`, `base-diff`, `base-workspace-overlay` (the kind string):
1. `(repo, _, record) = frozenReviewingStatusFixture(kind, nil)`; `inventory =
   readLegacyAuthorityTree(reviewCLIAuthorityRoot(repo))`; `before = frozenCollectEnvelope(Frozen status(L))`.
2. Live drift.
3. `status = Frozen status(L)`; `status.Validate()` nil. `Applicability == current_target`; `Authority` non-nil with
   `LineageID == L` and `Revision == record.Revision`; `TargetIdentity == S.Identity`; `NextTransition.Kind ==
   collect`, `ReasonCode == "reviewer_results_required"`.
4. Projection is the frozen one: `Kind == S.Kind`, `BaseTree == S.BaseTree`, `InitialReviewTree == S.CandidateTree`,
   `CurrentCandidateTree == S.CandidateTree`, `PathsDigest == S.PathsDigest`, `Paths` deep-equal `S.Paths`,
   `IntendedUntracked` deep-equal `S.IntendedUntracked`, `IntendedUntrackedProof == S.IntendedUntrackedProof`.
5. `frozen = RT.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(t.Context(), S)` (Fatal on error); `want =
   RT.NewArtifactSubject(record.State, record.State.CapturePhaseRevision, frozen, SelectedLenses[0], 0, "")`. The
   first collect input's `ArtifactSubject` is non-nil and deep-equals `want` (and the error is nil).
6. `frozenCollectEnvelope(status)` byte-equals `before`; the authority tree deep-equals `inventory` (STATUS wrote
   nothing).

### Test: `TestExplicitFrozenReviewingStatusUsesFrozenUntrackedScope`

1. `reviewEnabledHome`; `(repo, _, record) = frozenReviewingStatusFixture(current-changes, ["frozen-untracked.txt"])`.
   Live drift.
2. `selectorless = Frozen status("")`: `NextTransition.ReasonCode == "intended_untracked_selection_required"` (the
   mixed live workspace needs a declaration).
3. `status = Frozen status(L)`: `Projection.IntendedUntracked == ["frozen-untracked.txt"]`, `ReasonCode ==
   "reviewer_results_required"`.
4. `(_, want) = SnapshotBuilder{repo}.IntendedUntrackedInventory(context.Background())`: `want != ""` and
   `status.EligibleUntrackedInventory == want` (the live workspace digest, not the frozen scope's, and not zeroed).

### Test: `TestExplicitFrozenTerminalStatusRestoresUntrackedScope`

No HOME call in the test (the fixture makes one).
1. `(repo, store, record) = frozenReviewingStatusFixture(current-changes, ["frozen-untracked.txt"])`;
   `captureFrozenReviewerResults(repo, record, len(SelectedLenses))`; `pending = store.Load()` (Fatal `load approved
   pending authority`); `pending.State.State == approved`.
2. `status = Frozen status(L)`: `TargetIdentity == S.Identity`; `Projection.Kind == current-changes`,
   `Projection.Projection == workspace`, `Projection.IntendedUntracked` deep-equals `S.IntendedUntracked`;
   `NextTransition.Kind == execute`, `ReasonCode == "approved_acknowledgement_required"`.
   `assertApprovedAcknowledgementTransition(status.NextTransition.Execute, repo, L, S.Identity, pending.Revision)`.
3. Untracked `frozen-untracked.txt` = `changed selected bytes\n` (rewrite). `changed = Frozen status(L)`; `live =
   Frozen status("")`. `changed.TargetIdentity != S.Identity`, `changed.TargetIdentity == live.TargetIdentity`,
   `changed.NextTransition` non-nil and its reason is not `approved_acknowledgement_required`.

### Test: `TestExplicitFrozenReviewingStatusRejectsPartialSlotsAndStaleStartLineages` (3 subtests)

1. **`partial canonical record entry fails closed`**: `(repo, store, record) = frozenReviewingStatusFixture(current-changes,
   nil)`; `captureFrozenReviewerResults(repo, record, 1)`; `captured = store.Load()`: `CapturePhaseRevision != ""` and
   exactly one `AdmittedRoleResults` entry. Set `AdmittedRoleResults[0].ArtifactDigest = ""`; `captured.Revision =
   RT.CompactRevisionForState(captured.State)`; write `json.MarshalIndent(captured, "", "  ")` + `\n` to
   `store.StatePath()` (0644). `service-token.ts` = live drift text. `status = Frozen status(L)`: `Applicability ==
   corrupted`, `NextTransition` non-nil and `Kind != collect`.
2. **`occupied intended-untracked slots close on the final current capture`**: fixture `(current-changes,
   ["frozen-untracked.txt"])`. For every lens except the last: `input = <TempDir>/<lens>.json` written with
   `writeReviewCLIJSON(input, admittedReviewerResultForTest(repo, record, lens, order))`; `RunReviewCaptureResult`
   (capture args) succeeds. Run `["status", "--contract", V2, "--agent", "claude-code", "--next-transition", "--cwd",
   repo, "--lineage", L]` succeeds; strict decode: `Applicability == current_target`, `Authority.LineageID == L`,
   `NextTransition.Kind == collect`, `ReasonCode == "reviewer_results_required"`, exactly one collect input with
   `CaptureOperation == "review.capture-result"`. Capture the last lens the same way into `terminal` (Fatal `capture
   final frozen lens`); strict decode into `reviewLastEventClosureResult`: `Operation == "review/capture-result"`,
   `LineageID == L`, `State == approved`. `assertApprovedCompactAuthorityBurned(store, L)`.
3. **`explicit compact lineage ignores stale v1 and v3 siblings`**: `reviewEnabledHome`; repo; `service-token.ts`
   (new) = `export const token = 'frozen'\n`; `started = atomicStartV2(repo, "frozen-status-atomic")`; `store =
   atomicCompactStartStore(repo, started.LineageID)`; `record = store.Load()`.
   `writeAtomicStartCorruptSibling(repo, "v1", "stale-v1-sibling")` and `(repo, "v3", "stale-v3-sibling")`. `before =
   readLegacyAuthorityTree(reviewCLIAuthorityRoot(repo))`. `service-token.ts` = live drift text. `status = Frozen
   status(record.State.LineageID)`: `Applicability == current_target`, `Authority.LineageID` and `Revision` equal the
   record's, `Authority.State == reviewing`, `NextTransition.Kind == collect`, `ReasonCode ==
   "reviewer_results_required"`. The authority tree deep-equals `before`; `store.Load()` succeeds and deep-equals
   `record`.

### Test: `TestExplicitFrozenReviewingBaseDiffStatusResumesAfterCommittedDrift`

A bound committed-only STATUS resumes the named lineage after HEAD moved.
1. `reviewEnabledHome`; `(repo, _, record) = frozenReviewingStatusFixture(base-diff, nil)`; `base = git rev-parse
   HEAD~1`.
2. `service-token.ts` (known) = `export const token = 'committed drift'\n`; `git commit -qam "correction committed
   before its plan"`.
3. Run `["status", "--contract", V2, "--next-transition", "--cwd", repo, "--lineage", L, "--base-ref", base,
   "--committed-only"]` succeeds; strict decode; `Validate()` nil. `Applicability == current_target`,
   `Authority.LineageID == L`, `TargetIdentity == S.Identity`, `NextTransition.Kind == collect`, `ReasonCode ==
   "reviewer_results_required"`.

---

## File 6: `review_negotiated_silence_e2e_test.go` (8 tests from review_negotiated_stderr_silence)

Rule: a successful negotiated (machine) operation writes zero bytes to stderr and nothing to the consent console;
human surfaces keep their narration. "Capture stderr" = `stderr := captureReviewProcessStderr(t)` (File 1), started
where stated; "stderr empty" = `stderr() == ""`. `D` = `scripts/deploy.sh` (new) = `echo deploy\n` (0644).
"Bound START `(lineage, extra…)`" = `boundNegotiatedStartArgs(t, ["start", "--contract", V2, "--cwd", repo,
"--lineage", lineage] + extra)`.

### Test: `TestNegotiatedStatusSuccessIsByteSilentOnStderr`

`reviewModeHome`; repo; `docs/notes.md` (new) = `silent status\n`; capture stderr. Run `["status", "--cwd", repo,
"--contract", V2, "--agent", "claude-code", "--next-transition"]` succeeds; strict decode: `NextTransition`,
`Forecast` non-nil and at least one forecast step (structural, on stdout). Stderr empty.

### Test: `TestNegotiatedStatusStopIsByteSilentOnStderr`

`reviewModeHome`; repo; `docs/notes.md` (new) = `disabled stop\n`; `RunReviewMode(["disable", "--cwd", repo,
"--scope", "global"])` (output discarded). Capture stderr. The same STATUS succeeds; `NextTransition.Kind == stop`,
`ReasonCode == "review_disabled"`. Stderr empty.

### Test: `TestNegotiatedStartUndeclaredConsentIsByteSilentOnStderr`

`reviewEnabledHome`; repo; `console = stubReviewConsole(false, "")`; `D`; capture stderr.
`started = decodeNegotiatedReviewStart(runConsentRelayStart(Bound START("review-negotiated-silent")))`: `Action ==
"created"`, 4 selected lenses. Console empty; stderr empty. `RT.RDDConsentAsked(ctx, repo)` is `(false, nil)` and
`reviewConsentNoticeAlreadyShown(ctx, repo)` is `(false, nil)` (neither latch consumed).

### Test: `TestNegotiatedStartConsentAnswersStayByteSilentOnStderr`

`reviewEnabledHome`; repo; console stub `(false, "")`; `D`; capture stderr.
1. `question = decodeConsentQuestion(runConsentRelayStart(Bound START("review-negotiated-consents", "--consent",
   "relay")))`: `Action == "consent_required"`, `Blocking == true`.
2. `started = decodeNegotiatedReviewStart(runConsentRelayStart(Bound START("review-negotiated-consents", "--consent",
   "granted")))`: `Action == "created"`.
3. Console empty; stderr empty.

### Test: `TestNegotiatedLifecycleOperationsAreByteSilentOnStderr`

1. `reviewEnabledHome`; repo; `RunReviewMode(["enable", "--scope", "global", "--cwd", repo])` succeeds;
   `stubReviewConsole(false, "")`; `docs/notes.md` (new) = `lifecycle\n`; capture stderr.
2. `status = negotiatedStartStatusForContract(repo, V2, "--agent", "claude-code")`; `started =
   executeStartTransition(repo, status)`: `RiskLevel == low`, no selected lenses, `State == approved`, `Action ==
   "closed"`.
3. `git add -- docs/notes.md`. Run `["validate", "--contract", V2, "--gate", "pre-commit", "--cwd", repo]` succeeds;
   strict decode into `ReviewIntegrationOperationResult`, then strict decode its `Result` into
   `ReviewValidateResult`: `Result == invalidated`, `Allowed == false`, `Delivery == unmanaged`.
4. Stderr empty.

### Test: `TestNegotiatedStartUndeclaredInteractiveKeepsConsentCeremony`

`reviewEnabledHome`; repo; `console = stubReviewConsole(true, "2\n")`; `D`. No stderr capture. Run Bound
START(`review-negotiated-interactive`): `errors.Is(err, errReviewDeclinedForCandidate)`. `prompt =
assertReviewConsentPrompt(console.String(), "Review can help detect execution issues in these changes.")`; the prompt
contains `lsh can review this change before you call it done.`.

### Test: `TestNegotiatedStartUndeclaredAskedLatchProceedsSilently`

`reviewEnabledHome`; repo; console stub `(false, "")`; `D`; `recordReviewConsentAsked(ctx, repo)` succeeds. Started via
`runConsentRelayStart(Bound START("review-negotiated-asked-latch"))`: `Action == "created"`. Console empty;
`RDDConsentAsked` is `(true, nil)`; `reviewConsentNoticeAlreadyShown` is `(false, nil)`.

### Test: `TestPlainStartConsentNoticeStaysByteIdentical`

`reviewEnabledHome`; repo; console stub `(false, "")`; `D`. Direct START `["--cwd", repo, "--lineage",
"review-plain-notice"]` succeeds. The console text equals exactly `reviewConsentSkippedNotice + "\n"`.

---

## File 7: `review_process_temp_e2e_test.go` (4 tests from review_restricted_process_temp)

Issues #2044 and #2132: negotiated STATUS must work when the process temp directory is unusable, and must leave no
temporary Git artifacts.

Local helpers (names free):
- `unavailableProcessTemp(t) string`: `path = <t.TempDir()>/unavailable-process-temp`, **never created**;
  `t.Setenv` of `TEMP`, `TMP` and `TMPDIR` to `path`; return it. Call it after any setup that needs a temp directory
  (it must follow repo creation and fixtures, as below).
- `requireNoReviewProcessTempResidue(t, repo)`: for `--git-dir` then `--git-common-dir`, `dir = git rev-parse
  <selector>` (trimmed; joined to `repo` when relative); skip a directory already walked; walk it (Fatal `walk <dir>:
  <err>` on a walk error) and **Errorf** `review left a temporary Git artifact behind: <path>` for every entry whose
  name starts with `.lsh-review-index-` or `.lsh-frozen-git-`.
- `negotiatedStatusArgs(repo, contract string, selectors ...string) []string` = `["status", "--cwd", repo,
  "--contract", contract, "--next-transition"] + selectors` (no `--agent`: the manual compatibility route).
- `dirtyTrackedCandidate(t, repo)`: plain write `tracked.txt` = `base\ncandidate\n` (0644): tracked modification only.

### Test: `TestNegotiatedStatusUnderUnavailableProcessTempOffersFreshStartOnBothContracts` (2 subtests)

`reviewEnabledHome` once. The contract list is `[V2, V2]` (both published names collapsed to V2), so the subtests are
`lsh.review-integration/v2` and `lsh.review-integration/v2#01`. Each: repo; dirty tracked candidate; unavailable temp;
Run `negotiatedStatusArgs(repo, contract)` succeeds; strict decode: `Contract == contract`; `Applicability ==
unrelated`, `Action == start`, `NextTransition.Kind == execute`, `Execute.Operation == "review.start"`; `Authority ==
nil`. No residue.

### Test: `TestNegotiatedStatusUnderUnavailableProcessTempResolvesWorkspaceOverlayBaseRef`

`reviewEnabledHome`; repo; `base = git rev-parse --abbrev-ref HEAD` (the branch name); dirty; unavailable temp. Run
`negotiatedStatusArgs(repo, V2, "--workspace-overlay", "--base-ref", base)` succeeds; strict decode; the output does
not contain `operation_outcome_unknown`; `Applicability == unrelated`, `Action == start`, `Execute.Operation ==
"review.start"`; `Authority == nil`. No residue.

### Test: `TestNegotiatedStatusUnderUnavailableProcessTempContinuesCompactCorrection`

1. `reviewEnabledHome`; repo; `internal/candidate.go` (new) = `package candidate\n\nfunc value() int { return 1 }\n`.
2. `runLegacyFacadeStartForTestBytes(["--cwd", repo, "--lineage", "restricted-temp-correction-continuation"])` (Fatal
   on error); strict decode `ReviewFacadeStartResult`; at least one lens.
3. `captureCLIReviewerResultWithFindings(repo, started, 0, [finding], &bytes.Buffer{})` with finding `{Location:
   "internal/candidate.go:3", Severity: "CRITICAL", Claim: "candidate value is wrong", ProofRefs:
   ["internal/candidate.go:3 changed hunk"], EvidenceClass: deterministic, CausalDisposition: introduced}`.
   `captureCorrectionPlanFromCurrentStatus(repo, lineage, 1)`.
4. `internal/candidate.go` (known) = `package candidate\n\nfunc value() int { return 2 }\n`.
5. `store = RT.CompactAuthoritativeStore(ctx, repo, lineage)`; `before = os.ReadFile(store.StatePath())` (Fatal).
   Unavailable temp.
6. Run `negotiatedStatusArgs(repo, V2, "--lineage", lineage)` succeeds; strict decode: `Authority.State ==
   correction_required`; `ValidationRequest == nil`; `NextTransition.Kind == stop`, `ReasonCode ==
   "manual_intervention_required"`.
7. State bytes read again (no error) equal `before`. No residue.

### Test: `TestNegotiatedStatusLeavesNoTemporaryGitArtifactsAfterFailure`

1. `reviewEnabledHome`; repo; dirty. Direct START `["--cwd", repo, "--lineage",
   "restricted-temp-unreadable-authority"]` succeeds; lenient decode `ReviewFacadeStartResult`.
2. `store = RT.CompactAuthoritativeStore(ctx, repo, started.LineageID)`; remove `store.StatePath()` and create a
   directory (0755) at that path (unreadable authority). Unavailable temp.
3. Run `negotiatedStatusArgs(repo, V2, "--lineage", lineage)` must fail (Fatal `negotiated status converted unreadable
   authority into semantic output`); `decodeReviewIntegrationFailure(output).MutationOutcome == not_started`. No
   residue (cleanup holds on the failure path).

---

## File 8: `review_status_routing_e2e_test.go` (8 tests)

From review_status_start_convergence (1), review_status_lineage (3), review_status_baseref_untracked (1),
review_next_transition_scope_recovery (2), review_acknowledged_restart (1).

Local var **`acknowledgedRestartCommand`** (name free) = regexp ``` `(lsh review start [^`]*)` ``` (a backticked `lsh
review start …` command, captured without the backticks).

"Acknowledged committed range" setup (used by two tests): `reviewEnabledHome`; repo; `git update-ref
refs/remotes/origin/main HEAD`; `git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main`;
`writeZeroLensDocumentationCandidate(repo)`; `git add docs/ordinary-guide.md`; `git commit -qm "documentation
candidate"`. `offered = derivedRangeTerminalStatus(repo)`: `NextTransition` and `Execute` non-nil (Fatal `no
committed-range START`). `runTransitionTokens("start", offered.NextTransition.Execute.Arguments)`. `pending =
derivedRangeTerminalStatus`: `ReasonCode == "approved_acknowledgement_required"` (Fatal `no pending acknowledgement`).
`runTransitionTokens("acknowledge-approved", pending.NextTransition.Execute.Arguments)`.

### Test: `TestNegotiatedStatusNeverOffersAStartItsOwnPreflightRefuses` (4 subtests)

Property (#3102, #2584, #2017): when STATUS offers `execute review.start`, running its tokens verbatim (and the
granted consent invocation) never fails preflight and binds the advertised target; otherwise STATUS names the
truthful reason up front. Each subtest: `reviewEnabledHome`; arrange; `(kind, reason, operation, tokens) =
reviewNegotiatedTransition(repo, extra...)`.

| Subtest | Arrange | extra | Expect |
|---|---|---|---|
| `dirty workspace offers a start that runs` | repo; plain write `tracked.txt` = `base\nchanged\n` (tracked only: an untracked file would route to selection) | none | executable |
| `committed-only with a distinct base offers a start that runs` | repo; `base = git rev-parse HEAD`; `tracked.txt` = `base\nnext\n`; `git add -A`; `git commit -m "next change"` | `--base-ref <base> --committed-only` | executable |
| `committed-only base equal to candidate stops up front` | repo; `head = git rev-parse HEAD` | `--base-ref <head> --committed-only` | reason `empty_base_diff_bootstrap_required` |
| `clean workspace collects a base instead of offering a start` | repo | none | reason `empty_candidate_base_ref_required` |

Not executable: Fatal when `kind == "execute"` and `operation == "review.start"`; Fatal unless `reason` equals the
expected reason. Keep the literal `empty_base_diff_bootstrap_required` in the table row:
`review-ledger-contract.md:212` cites its location.

Executable: Fatal unless `kind == "execute"` and `operation == "review.start"`. `advertised` = the value after
`--target=` of the last token starting with `--target=` (or `""`). `text = runReviewStartFollowingConsent(tokens)`.
Fatal when `text` contains `"phase": "preflight"` (with that exact spacing) or `empty_candidate_scope`; Fatal unless
it contains `"lineage_id"`; Fatal when `advertised != ""` and `text` does not contain it.

### Test: `TestReviewStatusLineageInventoryContinuationAndSelectorValidation`

No HOME call (TestMain's HOME). Repo; plain write `tracked.txt` = `seed\n`; `runLegacyFacadeStartForTest(["--cwd",
repo], &buf)` succeeds (generated lineage); lenient decode `started`.
1. Plain STATUS `["--cwd", repo, "--lineage", started.LineageID]` succeeds; lenient decode `RT.AuthorityStatusReport`:
   exactly one entry with `LineageID == started.LineageID`; `Status == active`.
2. Plain STATUS `["--cwd", repo, "--lineage", "review-0000000000000000"]` fails with an error containing
   `review-0000000000000000`.
3. Plain STATUS `["--cwd", repo, "--base-ref", "HEAD"]` fails with an error containing
   `reviewStatusTargetSelectorsRequireContractReason`. Also check that this constant contains V2 (the original checks
   it twice; once is enough).

### Test: `TestReviewStatusContractedLineageScopesInventoryInsteadOfLiveTarget`

#1997: a contracted `--lineage` that does not exist fails closed instead of reporting the live target. Same setup as
the previous test (no HOME call; `tracked.txt` = `seed\n`; legacy start without lineage).
1. Plain STATUS `["--cwd", repo, "--contract", V2, "--lineage", started.LineageID]` succeeds; lenient decode
   `ReviewTargetStatusResult`: `Authority` non-nil with `LineageID == started.LineageID`.
2. Run `["status", "--cwd", repo, "--contract", V2, "--lineage", "review-0000000000000000"]` fails (Run, not plain
   STATUS: only the dispatcher writes the failure envelope); `failure = decodeReviewIntegrationFailure(output)`;
   `failure.Cause` contains `review-0000000000000000`; `failure.AuthorityApplicability != "current_target"`.
3. Plain STATUS `["--cwd", repo, "--contract", V2]` succeeds; lenient decode into a fresh result: `Applicability !=
   ""`.

### Test: `TestReviewStatusContractedAbandonedLineageMatchesUncontractedExistenceCheck`

One existence predicate for both routes.
1. `reviewEnabledHome`; repo; `(revision, snapshot) = pristineReviewingCLIFixture(repo)`; Run
   `staleReviewingAbandonArgs(repo, revision, staleReviewingAbandonBinding(repo, revision, snapshot))` succeeds.
2. `uncontractedErr` = Plain STATUS `["--cwd", repo, "--lineage", "abandon-stale-reviewing"]`: must be non-nil.
3. Run `["status", "--cwd", repo, "--contract", V2, "--lineage", "abandon-stale-reviewing"]` must fail; `failure =
   decodeReviewIntegrationFailure(output)`.
4. `failure.Cause == uncontractedErr.Error()` exactly; `failure.Cause` contains `abandon-stale-reviewing`.

### Test: `TestBaseRefStatusUntrackedDeclarationRequiredOverAcknowledgedTarget` (skips under `-short`)

Issue #6156. `testing.Short()` → `t.Skip("requires git fixtures")`.
1. Acknowledged committed range setup. `acknowledged = derivedRangeTerminalStatus`: `ReasonCode ==
   "target_already_acknowledged"`.
2. Plain write `unrelated-helper.txt` = `scratch` (no newline, 0644), untracked and undeclared.
3. `selectorless = derivedRangeTerminalStatus`: `Kind == collect`, `ReasonCode ==
   "intended_untracked_selection_required"`; `digest = selectorless.EligibleUntrackedInventory` non-empty.
4. `args = ["status", "--cwd", repo, "--contract", V2, "--agent", "claude-code", "--next-transition", "--base-ref",
   acknowledged.Projection.BaseTree, "--committed-only=true"]`; Run succeeds (Fatal `base-ref STATUS with undeclared
   untracked failed`); strict decode; `validatePublishedReviewSchema(compileWholeNativeStatusSchema(t,
   "status-v9.schema.json"), output)`. `Kind == collect`, `ReasonCode == "intended_untracked_selection_required"`;
   `EligibleUntrackedInventory == digest`; `Inputs[0].Submission` non-nil and `ArgumentTokens[3 : len-1] ==
   ["--base-ref=" + status.Projection.BaseTree, "--committed-only=true"]`.
5. Run `args + ["--untracked-scope=exclude", "--expected-untracked-inventory=" + digest]` succeeds; strict decode:
   `Kind == stop`, `ReasonCode == "target_already_acknowledged"`.

### Test: `TestNegotiatedStatusRoutesHistoricalScopeChangeToRecovery`

`reviewEnabledHome`; repo; `docs/attempt.md` (new) = `# reviewed\n`; `historical = seedHistoricalApprovalForRepo(repo,
"scope-recovery-historical")`; `docs/attempt.md` (known) = `# changed\n`. Run `["status", "--cwd", repo,
"--contract", V2, "--lineage", historical.Record.State.LineageID, "--next-transition"]` succeeds; strict decode:
`Applicability == unrelated`, `Action == start`, `NextTransition.Kind == execute`, `ReasonCode ==
"fresh_target_ready"`.

### Test: `TestRejectedTargetedValidatorCaptureRoutesEscalatedRecovery` (1 subtest)

1. `reviewEnabledHome`; `(repo, lineage, request) = providerCorrectionReadyWithoutVerificationEvidence(t)`; `store =
   RT.CompactAuthoritativeStore(t.Context(), repo, lineage)`; `record = store.Load()`.
2. `payload = canonicalProviderRoleResult(facadeValidationResult{TargetedValidationRequestHash: request.RequestHash,
   CorrectionTargetIdentity: request.CorrectionTargetIdentity, OriginalCriteria: {Passed: false, Evidence:
   ["inspected the correction candidate: the critical finding remains"]}, CorrectionRegression: {Passed: true,
   Evidence: ["inspected the correction candidate: no unrelated regression"]}, FollowUps: []RT.FollowUp{}})` (both
   checks are `facadeValidationCheck` values; Fatal on error).
3. `(_, _, closure, err) = reviewProviderCloseTargetedValidatorRaw(t.Context(), repo, store, record.State,
   record.State.CapturePhaseRevision, payload)`: `err == nil`, `closure` non-nil, `closure.State == escalated`.
4. Plain write `recovery.go` = `package candidate\n` (0644); `git add recovery.go`.
5. Table with one row, subtest `v2` (contract V2, schema status/v9, escalation expected): Run `["status", "--cwd",
   repo, "--contract", V2, "--lineage", lineage, "--next-transition"]` succeeds; strict decode: `Schema ==
   lsh.review-integration.status/v9`, `Action == recover`, `ActionDisposition == escalated`, `NextTransition.Kind ==
   execute`, `Execute.Operation == "review.recover"`; `Validate()` nil; `Escalation` non-nil; and
   `validatePublishedReviewSchema(compileWholeNativeStatusSchema(t, "status-v9.schema.json"), output)`.

### Test: `TestAcknowledgedTargetRestartIsTheDocumentedStartNotStatus` (skips under `-short`)

A consumed target is terminal for STATUS; the documented deliberate restart is the START path, declaring the
runtime. `testing.Short()` → `t.Skip("requires git fixtures")`.
1. Acknowledged committed range setup.
2. Twice (attempts 0 and 1): `acknowledged = derivedRangeTerminalStatus`: `TargetIdentity == offered.TargetIdentity`,
   `Kind == stop`, `ReasonCode == "target_already_acknowledged"`.
3. `row = reviewStopReasonDocsContinuations(t, reviewStopReasonDocsSection(t,
   assets.MustRead(reviewLedgerContractAsset)))["target_already_acknowledged"]`.
4. `acknowledgedRestartCommand` finds exactly 1 match in `row`; `documented` = its capture. `documented` contains
   `--agent {{LSH_RUNTIME_AGENT_ID}} ` (with the trailing space). `row` does not contain `lsh review status`. `row`
   contains `` `--base-ref <projection.base_tree> --committed-only` `` (with the backticks). Keep both literals on
   their own lines: `review-ledger-contract.md:198-199` and `lsh-orchestrator-sections.md:372` cite their locations.
5. `command` = `documented` with `{{LSH_RUNTIME_AGENT_ID}}` → `claude-code`, `<B>` → `repo`, `<target_identity>` →
   `acknowledged.TargetIdentity`, `<projection.projection>` → `acknowledged.Projection.Projection`. `words =
   strings.Fields(command) + ["--base-ref", acknowledged.Projection.BaseTree, "--committed-only"]`.
6. Run `words[2:]` succeeds; the output does not contain `target_already_acknowledged` (it reached START).

---

## Cross-file dependencies

Checked by compiling the package with the ten originals replaced by an empty `package cli` file
(`go test -c -o /dev/null -gcflags=-e -overlay <map> ./internal/cli`). Every undefined name, with its users outside
K14 (basenames without `_test.go`):

| Name and signature | Defined today in | Used outside K14 by | Goes to |
|---|---|---|---|
| `explicitFrozenReviewingStatus(t *testing.T, repo, lineage string) ReviewTargetStatusResult` | review_frozen_status | cli_regression (K1, rewritten), compat_status (K6, rewritten), review_binding_mismatch_recapture (K16), review_lens_context (K16), review_runtime_budget (K16) | File 1 |
| `frozenReviewingStatusFixture(t *testing.T, kind reviewtransaction.TargetKind, intended []string) (string, reviewtransaction.CompactStore, reviewtransaction.CompactRecord)` | review_frozen_status | compat_status (K6) | File 1 |
| `createFrozenReviewingStatusRecord(t *testing.T, repo, lineage string, target reviewtransaction.Target) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord)` | review_frozen_status | compat_status (K6) | File 1 |
| `captureReviewProcessStderr(t *testing.T) func() string` | review_negotiated_stderr_silence | review_next_transition (K13; its rewrite keeps the call), review_last_event_closure (K15), review_budget_before_consent (K16) | File 1 |
| `intendedUntrackedStatus(t *testing.T, repo string, args ...string) ReviewTargetStatusResult` | review_intended_untracked | review_correction_untracked_binding (K17), review_committed_base_diff_correction (K18) | File 1 |
| `intendedUntrackedSelection(t *testing.T, status ReviewTargetStatusResult) (string, []string)` | review_intended_untracked | review_correction_untracked_binding (K17) | File 1 |
| `reviewNegotiatedTransition(t *testing.T, repo string, extra ...string) (kind, reason, operation string, tokens []string)` | review_status_start_convergence | review_correction_context_convergence (K17) | File 1 |
| `runReviewStartFollowingConsent(t *testing.T, tokens []string) string` | review_status_start_convergence | review_correction_untracked_binding (K17) | File 1 |
| `runTransitionTokens(t *testing.T, verb string, arguments []ReviewTransitionArgument)` | review_acknowledged_restart | review_boundary_advancement (K18) | File 1 |

That is nine names; `tests-k1.md:640`, `tests-k6.md:98` and `tests-k13.md:138` already name K14 as their host. Inside
K14, `runTransitionTokens` is also used across originals (acknowledged_restart → status_baseref_untracked), and
`intendedUntrackedStatus`/`intendedUntrackedSelection` are used only by review_intended_untracked.

Used inside one original only (names free): `frozenStagedReviewingStatusFixture`, `frozenCollectEnvelope`,
`captureFrozenReviewerResults` (review_frozen_status); `assertNoUntrackedSelectionAuthority`,
`intendedUntrackedSelectArgs`, `executePrintedReview`, `reviewCapabilitySHA256Pattern` (review_intended_untracked);
`assertReviewAssessNextTransition` (review_assess); `unavailableProcessTemp`, `requireNoReviewProcessTempResidue`,
`negotiatedStatusArgs`, `dirtyTrackedCandidate` (review_restricted_process_temp); `acknowledgedRestartCommand`
(review_acknowledged_restart). cli-r3 §4.4 lists five of them (see "Names").

K14 defines no type. Declarations K14 uses from other files: see "Shared dependencies". Note the dependency on K13:
`compileWholeNativeStatusSchema` and `derivedRangeTerminalStatus` move to K13's new files; K14 only calls them.

## References to these files elsewhere in the repo

`git grep` of the ten basenames. Hits on the production files `review_intended_untracked.go` and `review_assess.go`
(cli-r1a, cli-r1b, cli-r2, cli-r3, cli-r4, cli-r8, cli-r9, reviewtransaction-t1/t3/t4/t8/t12, large-packages-partition,
`lsh/roadmap/gentle-shell-parity.md`, tests-k3 scan lists) are about production code and stay valid.

Test-file references (update to the new file when the rewrite lands, or leave as historical where noted):
- `docs/specs/go/test-triage.md:80` (the K14 row) and `docs/specs/go/test-triage.tsv` lines 150, 153, 209, 218, 238,
  244, 283, 308, 311, 314.
- `docs/specs/go/cli-r1a.md:1235, 1260` (`review_assess_test.go`: `assess` is a dispatched verb) → File 4.
- `docs/specs/go/cli-r2.md:1125-1130` (existing tests around R2: status_lineage, status_baseref_untracked,
  status_start_convergence, negotiated_stderr_silence).
- `docs/specs/go/cli-r3.md:1489, 1495-1501, 1546, 1551` (assess schema validation, existing tests around R3, covered
  gaps) and `:1405-1432` (§4.4 test-only names, see "Names").
- `docs/specs/go/cli-r5.md:1130` (negotiated_stderr_silence in the R5 test list).
- `docs/specs/go/reviewtransaction-t8.md:1345` (`review_restricted_process_temp_test.go` recognizes the
  `.lsh-frozen-git-` prefix; keep that prefix in File 7).
- `docs/research/prompt-inventory.md:1917, 1940` (acknowledged_restart covers the `target_already_acknowledged` row).
- Unit specs naming K14 files as users or hosts: `tests-k0.md:465, 476, 699-707`; `tests-k1.md:496, 631-634, 640-641`;
  `tests-k2.md:35-41`; `tests-k6.md:98, 1000-1001`; `tests-k10.md:742, 878`; `tests-k11.md:976-987`;
  `tests-k12.md:722-732`; `tests-k13.md:138, 153, 210-211, 1064, 1071`. `tests-k2.md:35-41` and `tests-k1.md:631-634`
  give old line numbers (`review_assess_test.go:425`, `review_intended_untracked_test.go:153`,
  `review_acknowledged_restart_test.go:51`, `review_status_lineage_test.go:152-153`); they describe users, not
  locations anything checks.

**Locations cited in prompt specs** (literal → test location; keep each literal and name, then update the location
to the new file and line):
- `docs/specs/prompts/core/review-ledger-contract.md:198` and `docs/specs/prompts/core/lsh-orchestrator-sections.md:372`:
  `"--agent {{LSH_RUNTIME_AGENT_ID}} "` ← `review_acknowledged_restart_test.go:57`
  (`TestAcknowledgedTargetRestartIsTheDocumentedStartNotStatus`) → File 8.
- `review-ledger-contract.md:199`: `` "`--base-ref <projection.base_tree> --committed-only`" `` ←
  `review_acknowledged_restart_test.go:71` (same test) → File 8.
- `review-ledger-contract.md:212`: `"empty_base_diff_bootstrap_required"` ← (among others)
  `review_status_start_convergence_test.go:123` (`TestNegotiatedStatusNeverOffersAStartItsOwnPreflightRefuses`) →
  File 8. The same line also cites K13's `review_next_transition_empty_candidate_test.go:338`.
- `review-ledger-contract.md:216`: `"lsh.review-integration.consent/v3"` ← `review_status_start_convergence_test.go:191`
  (`runReviewStartFollowingConsent`) → File 1.
- `docs/specs/prompts/go-embedded/lsh-odd-rules-literals.md:686`: `"lsh review assess"` ← `review_assess_test.go:234`
  (`TestReviewAssessUnbuildableCandidateNamesResolution`) → File 4.

No other `Test…` name among the 54 is cited outside the ten files. No Go code, script or build file reads these test
files by path (the checklist tests in `internal/components/agentguidance` read other prompt-spec sections, not these
locations). The tests read published data only: `contracts/review-integration/v2/schemas/*.schema.json` (through
the K2/K6/K13 helpers), the embedded asset `skills/_shared/review-ledger-contract.md`, and the production source
`review_facade.go`; none is written.

## Done criteria

1. The seven new files compile in package `cli` with the ten originals deleted, and every kept or already rewritten
   file compiles unchanged (the nine shared names above exist with the same signatures).
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. Counts: 54 test functions; 63 subtests = 5 (missing fields) + 2 (base-ref target) + 18 (foreign selector) + 2
   (inventory changes) + 7 (invalid intent) + 3 (Windows paths) + 4 (eligible inventory) + 4 (decoder
   representation) + 3 (assess schema) + 2 (medium at budget) + 3 (frozen drift) + 3 (partial slots) + 2 (both
   contracts) + 4 (convergence shapes) + 1 (escalated recovery).
4. Exactly two tests skip under `-short` (`TestBaseRefStatusUntrackedDeclarationRequiredOverAcknowledgedTarget`,
   `TestAcknowledgedTargetRestartIsTheDocumentedStartNotStatus`); none skips otherwise. No test calls `t.Parallel()`.
5. The five prompt-spec locations above point at the new files and lines.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_acknowledged_restart_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_assess_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_correction_plan_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_escalated_committed_scope_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_intended_untracked_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_invalidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_lock_contention_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_next_transition_empty_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_terminal_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_restricted_process_temp_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_lineage_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_start_convergence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
