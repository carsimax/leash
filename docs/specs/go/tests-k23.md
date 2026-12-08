# K23: recheck of the seven deferred judgement-call test files

Unit K23 closes item 4 of the risks list and the "Progress" note of `test-triage.md`: seven inherited files were
marked `covered` but kept until a recheck, because each holds some compatibility or regression content. This document
decides, test function by test function, whether a kept test already pins the same behavior (**COVERED**) or nothing
else does (**KEEP**). Every KEEP test is specified below so a writer who never sees the original can rewrite it
clean-room; the originals are then deleted in the same commit.

**Snapshot.** Branch `feat/own-license-rewrite` at `895e9e6a6`. All 86 test functions in scope pass today:

```
go test -count=1 -run '^(<the 72 internal/cli names>)$' ./internal/cli                      # ~10 s
go test -count=1 -run '^TestAbandon(RequiresTheMaintainerAuthorizationBinding|BindingNamesUnverifiableEntries|BindingStaysEightLinesWhenNothingElseMoves)$' ./internal/reviewtransaction
go test -count=1 -run 'TestMigrateLegacyPrefix' ./internal/components/retired
```

**Method.** For each test, the contract tests (`cli_c3`, `cli_r1`, `cli_r4`, `cli_r6`, `cli_r7`, `cli_r8`,
`rt_t2`, `rt_t7`, `rt_t10`, `retired_contract_test.go`) and the rewritten K-unit files were searched for the same
entry point, input shape and asserted values. A test is COVERED only when a kept test drives the same behavior and
asserts the same observable outcome (or a strictly stronger one). Where the kept tests cover the parts but not the
wiring between them (a classifier pinned for one operation, a predicate pinned without the conversion that calls it,
a stubbed HTTP getter instead of the real client), the decision is KEEP. The triage's note that three of these files
are "pinned by the R8 contract test" does not hold: `cli_r8_contract_test.go` tests none of their behaviors.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | COVERED | KEEP | Proposed new file(s) |
|---|---:|---:|---:|---:|---|
| `internal/cli/review_failure_contract` | 762 | 21 | 10 | 11 | `review_failure_envelope_test.go`, `review_status_lock_timeout_test.go` |
| `internal/cli/review_operation_contract` | 291 | 5 | 3 | 2 | same two files (one KEEP is a duplicate merged into a failure-contract KEEP) |
| `internal/cli/review_wrong_exits` | 207 | 4 | 2 | 2 | `review_status_lineage_guard_test.go` |
| `internal/cli/review_validation_inconclusive` | 452 | 13 | 2 | 11 | `review_targeted_validator_admission_test.go` |
| `internal/cli/doctor` | 1,083 | 38 | 30 | 8 | `doctor_boundary_test.go` |
| `internal/reviewtransaction/compact_abandon_authorization` | 203 | 3 | 1 | 2 | `store_abandon_binding_test.go` |
| `internal/components/retired/lsh_prefix` | 95 | 2 | 2 | 0 | none (delete only) |
| **total** | **3,093** | **86** | **50** | **36** | 6 new files |

None of the six proposed names exists in its package or is named by any document (`ls`, `git grep` checked).
`review_failure_` is already a prefix in `internal/cli` only through the original being deleted; `store_abandon_`
sits next to the K20 file `store_abandon_test.go` on purpose (same theme, different file).

Test function names: the originals are free to reuse once their files are deleted, and reusing them is the safe
choice for the two that documents cite (see "References"). Do not introduce names that collide with existing tests in
the package; `go vet` reports any collision.

## Shared declarations

**Overlay compile.** Each package was compiled with all seven originals replaced by a bare `package` clause:

```
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/cli
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/reviewtransaction
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/components/retired
```

All three compile with no error: **no file outside the seven uses any declaration they make.** Emptying each
`internal/cli` file on its own shows the one dependency inside the set:

| Declaration (in `review_operation_contract_test.go`) | Users |
|---|---|
| `func assertNoPrivateReviewOperationFields(t *testing.T, payload []byte)` | `review_failure_contract_test.go` lines 47, 373, 389 (all three in KEEP tests) |

It decodes `payload` as generic JSON and fails the test if any object key anywhere in the document, compared
lowercase, is one of `model`, `provider`, `profile`, `cwd`, `repository`, `store_path`, `receipt_path`,
`binding_path`; the failure message is `negotiated operation exposed private field %q: %s` (key, payload). It walks the
document with `findCapabilityForbiddenField(value any, forbidden map[string]struct{}) string`
(`compat_capabilities_test.go`, kept; returns the offending key or `""`). Define it in `review_failure_envelope_test.go`
with the same name and signature: `cli-r4.md:1165` and `test-triage.md:198` name it.

The other helpers of `review_operation_contract_test.go` have no user outside COVERED tests and are dropped:
`writeNegotiatedOperationChange`, `reviewOperationBindingPath` (used only by a COVERED test),
`decodeReviewOperationEnvelope`, `strictReviewJSONFields` (no caller at all). `doctor_test.go`'s
`assertLauncherShadowed` has no caller at all; drop it.

**Helpers the KEEP tests reuse (kept elsewhere; do not recreate).**

| Name and signature | Defined in | Notes |
|---|---|---|
| `decodeReviewIntegrationFailure(t, payload []byte) ReviewIntegrationFailure` | `testhelpers_test.go` | strict decode plus `Validate()`; fatal on either |
| `decodeStrictReviewJSON(t, payload []byte, target any)` | `testhelpers_test.go` | strict decode, fatal on error |
| `initReviewCLIRepo(t) string` | `testhelpers_test.go` | canonical temp repo, one commit `base` with `tracked.txt` = `base\n` |
| `canonicalReviewCLITempDir(t) string`, `runReviewCLIGit(t, repo string, args ...string) string` | `testhelpers_test.go` | |
| `reviewEnabledHome(t) string` | `testhelpers_test.go` | sandbox home with review mode on |
| `setStdioProbeForTest(t, err error)`, `writeDoctorEngramConfig(t, homeDir, command string, args []string) string`, `doctorStdioConfig(t) (string, []string)` | `testhelpers_test.go` | `writeDoctorEngramConfig` writes `<home>/.claude.json` = `{"mcpServers":{"engram":{"command":…,"args":[…]}}}` and returns its path; `doctorStdioConfig` = fresh home with command `engram`, args `mcp --tools=agent`, agents `[claude-code]` |
| `stubDoctorToolProbe(t)` | `doctor_tool_probe_test.go` | makes every tool version probe succeed |
| `setSyncTestHome(t, home string)` | `sync_test.go` | points sync's home, backup home, command runner and look-path at stubs |
| `startFacadeReview(t, repo string) ReviewFacadeStartResult` | `review_test_helpers_test.go` | starts a reviewing lineage over the current changes |
| `runNegotiatedReviewStart(t, repo, lineage string) ReviewIntegrationStartResult` | `review_start_fixtures_test.go` | |
| `startStatusContinuationExecution(t, started ReviewIntegrationStartResult, wantSelectors []ReviewTransitionArgument) *ReviewTransitionExecution` | `review_start_transition_fixtures_test.go` | checks START published a `review.status` continuation and returns it |
| `writeReviewStartCandidate(t, repo, path, contents string, mode os.FileMode)` | `review_start_fixtures_test.go` | |
| `providerCorrectionReadyWithoutVerificationEvidence(t, startArgs ...string) (repo, lineage string, request reviewtransaction.TargetedValidationRequest)` | `review_capture_fixtures_test.go` | one-lens review whose correction awaits targeted validation |
| `providerTargetedValidationPayload(t, request reviewtransaction.TargetedValidationRequest) []byte` | `review_test_helpers_test.go` | marshals a passing result: original criteria evidence `original criteria passed`, correction regression evidence `correction regression passed`, empty follow-ups |
| `initSnapshotRepo(t) string`, `writeSnapshotFile(t, repo, path, content string)` | `internal/reviewtransaction/testmain_test.go` (K0) | |
| `recoveryChainFixture(t, repo, prefix string, n int) []CompactRecord`, `abandonEntryAbsent(t, repo, lineage string) bool` | `internal/reviewtransaction/store_shared_fixtures_test.go` (K20) | chain lineages `<prefix>-g1`…`-g<n>`, linked by recovery provenance; all but the last invalidated |

After the deletion, `checkOneTool` and `checkToolBinaries` in `doctor_tool_probe_test.go` have no caller (only
COVERED doctor tests used them). They compile as unused test functions; remove them in the same commit, keeping
`stubDoctorToolProbe`, which the KEEP doctor tests use.

---

## Decisions per file

Line numbers refer to the originals at the snapshot.

### `internal/cli/review_failure_contract_test.go` (21 tests)

| Test | Decision | Evidence |
|---|---|---|
| `TestNegotiatedReviewFailuresUseOneEnvelopeAcrossRoutes` | KEEP | No kept test runs `RunReview` with a stray positional on capabilities, status or validate and checks the envelope, the `*ReviewIntegrationFailureError` type and the absence of private fields. |
| `TestNegotiatedReviewContractFailuresArePreMutationAndLegacyErrorsStayCompatible` | KEEP | The codes are pinned at route level (`cli_r4` `TestContractR4FailureRouteAndArgumentParsing`), but the legacy half (plain `start unexpected` through `RunReview` writes nothing and is not a negotiated error) is not; `cli_r1` `TestContractR1DispatchRefusals` covers other plain verbs only. |
| `TestNegotiatedReviewV2FailureUsesSuccessorEnvelope` | COVERED | `cli_r4` `TestContractR4FailureRouteAndArgumentParsing` (route failure schema `lsh.review-integration.failure/v2`, contract `lsh.review-integration/v2`; row `start --lineage abc --contract=` gives `empty_contract`) and `TestContractR4FailureClassification` (every failure carries the v2 schema and contract; row "preflight default" gives `invalid_request`); `review_start_e2e_test.go` `TestNegotiatedReviewStartRejectsInvalidContractsBeforeAuthorityMutation` runs `RunReview start --contract=` and decodes the envelope. |
| `TestNegotiatedReviewFailuresPreserveRequestedLineage` | COVERED | `cli_r4` `TestContractR4FailureClassification` rows "preflight default" (`invalid_request`, lineage `abc` from `--lineage abc`) and "residue" (`operation_outcome_unknown`, lineage `abc`); `TestContractR4FailureRouteAndArgumentParsing` row `start --lineage abc --contract=` (`empty_contract`, lineage `abc`). |
| `TestRetiredBindSDDDoesNotProduceANegotiatedFailure` | KEEP | Pins the retired verb name; `cli_r1` pins only an arbitrary unknown verb. Merged with its duplicate in `review_operation_contract_test.go`. |
| `TestNegotiatedFailureLineageUsesCanonicalFlagParsing` | KEEP | `cli_r4` covers parts of the parser, but not "another flag owns the value", "a later malformed duplicate clears an earlier valid one", or the repair `--preflight=false` row. |
| `TestReviewIntegrationOperationRegistryOwnsPublishedAndFailurePolicy` | COVERED | `cli_r4` `TestContractR4SchemaIdentifiersAndRegistry` pins every registry row byte for byte (command, operation, label, negotiated and collect-capture classes, flags, mutation, join, timeout, read-only flag), `reviewIntegrationOperationNames`, `ByCommand`, `CollectCaptureByCommand`, `ByName`, the failure-operation vocabulary and the lock labels; `TestContractR4FailureRouteAndArgumentParsing` shows `contract` is a value flag of every shape; `TestContractR4MutationAndTimeoutTruth` pins repair `--preflight=true` (not mutating) and `--lineage x` (mutating). |
| `TestNegotiatedStartLockFailuresPreservePreMutationRetryTruth` | COVERED | `cli_r4` `TestContractR4FailureClassification` rows "lock timeout" and "lock cancelled" (full shape for `review.start`); lineage preservation is pinned by the rows that pass `--lineage abc`. |
| `TestNegotiatedStatusLockFailuresAreTypedOperationSpecificAndPathFree` | KEEP | `cli_r4` pins the START wording only; the STATUS wording and the path-free payload for a wrapped lock error are pinned nowhere. |
| `TestNegotiatedStatusUsesRealMaintenanceLockTruth` | KEEP | Only test that drives STATUS against a real exclusive maintenance lock (`AcquireReviewMaintenanceExclusive` appears in no contract test). |
| `TestNegotiatedFacadeAggregateTimeoutPreservesMutationTruth` | COVERED | `cli_r1` `TestContractR1NegotiatedRunnerGoroutine` (STATUS timeout envelope `operation_timeout`, `not_started`, retry-safe, `retry`, not waiting for the runner; mutating repair joins its runner and reports `unknown`, `review.status`, lineage `contract-r1`); `cli_r4` `TestContractR4MutationAndTimeoutTruth` (full shapes, phases and replayability for status and start). |
| `TestNegotiatedGitFailuresAreTypedNonAmplifyingAndPreMutation` | COVERED | `cli_r4` `TestContractR4FailureClassification` rows "git timeout", "git failure" (cause `git rev-parse HEAD failed with exit code 2`) and "git control" (message embeds the native cause verbatim); the cause is projected from the error text for every branch (`newReviewIntegrationFailure` sets it once at construction, pinned by the exact cause of several rows). |
| `TestNegotiatedGitOwnershipRefusalMapsToTypedTrustCode` | KEEP | The ownership branch of the classifier is pinned nowhere else; `cli-r4.md:1284` names this test as its cover, and `cli_r7` pins only the separate repository-context classifier. |
| `TestNegotiatedStoreLockPreAcquisitionFailureIsNotStarted` | KEEP | `cli_r4` row "pre-lock" pins the shape and the message prefix, but not that the message carries the native cause. |
| `TestNegotiatedStatusProcessControlFailureIsTypedAndDiagnosable` | KEEP | Process-control classification for a read-only STATUS (ahead of the read-only catch-all) is pinned only for START in `cli_r4`. |
| `TestNegotiatedReadOnlyCatchAllScrubsItsCauseAndNeverAbsorbsProcessControl` | KEEP | Same ordering gap for the direct classifier call; the catch-all half is covered by `cli_r4`, the process-control half is not. |
| `TestReviewIntegrationFailureMapsTargetResolutionBeforeGateDenial` | KEEP | `cli_r4` pins target resolution and gate denial separately, never a gate denial whose cause is a target-resolution error (the precedence). `reviewtransaction-t6.md:1248` cites this file for `GateTargetResolutionError.RequiredInput`. |
| `TestNewReviewIntegrationFailureCause` | COVERED | `cli_r4` `TestContractR4FailureClassification` rows "residue" and "residue of a verb-only operation" (shape `native_running|operation_outcome_unknown|unknown|…|status_required|review.status`, message `The negotiated review operation failed without authoritative mutation evidence.`, exact cause) and "read-only catch-all" (message `The negotiated read-only review operation failed safely.`, scrubbed cause). |
| `TestEscalatedRecoveryAuthorizationInexactUsesCurrentRepairRoute` | COVERED | `cli_r4` rows "inexact repairable" (next action `review.repair`, message containing `run review repair`) and "inexact other" (`stop`, message containing `no advertised repair operation`), full shape including `current_target`; the cause is universal. |
| `TestNewReviewIntegrationFailureCauseIsUniversal` | COVERED | `cli_r4` row "lock contended" (code `authority_lock_contention`, cause = the wrapped text) and row "read-only catch-all" (`operation_failed` with the scrubbed cause). |
| `TestNegotiatedStatusPreNativeFailurePreservesScrubbedCause` | COVERED | `cli_r4` row "read-only catch-all" (pre_native, not started, retry-safe, `retry`, cause kept) plus `TestContractR4DefectReportScrubbing` (absolute paths become `<redacted>`, which the cause projection applies). |

### `internal/cli/review_operation_contract_test.go` (5 tests)

| Test | Decision | Evidence |
|---|---|---|
| `TestRetiredBindSDDRejectsBothPublishedContractsWithoutAnEnvelope` | KEEP (duplicate) | Its loop runs `ReviewIntegrationContractV2` twice, so it asserts exactly what `TestRetiredBindSDDDoesNotProduceANegotiatedFailure` asserts. Specified once, as test F3 below. |
| `TestNegotiatedReviewOperationsRejectInvalidContractsBeforeMutation` | COVERED | `cli_r4` `TestContractR4FailureRouteAndArgumentParsing` rows for `--contract=` (`empty_contract`) and an unsupported contract (`unsupported_contract`), shared by every negotiated verb including validate; `review_start_e2e_test.go` `TestNegotiatedReviewStartRejectsInvalidContractsBeforeAuthorityMutation` shows the refusal leaves no authority. VALIDATE is read-only, and the `sdd-runtime/v1/<change>/HEAD` binding it checks belonged to the retired bind-sdd verb. |
| `TestNegotiatedStatusAggregateTimeoutRetriesOnlyReadOnlyRequests` | COVERED | `cli_r4` `TestContractR4MutationAndTimeoutTruth` (status retryable for no args and for `--lineage x --next-transition`, not for `--repair-actor`, `--recovery-reason`, `--bogus`; shapes for retryable status and for non-retryable non-mutating operations); `cli_r1` `TestContractR1NegotiatedRunnerGoroutine` (the facade applies the timeout to STATUS through `RunReview`). |
| `TestReviewOperationTimeoutClassificationUnchangedOutsideReadOnlyStatus` | COVERED | `cli_r4` `TestContractR4MutationAndTimeoutTruth` (timeout shapes for a mutating operation, a non-mutating one and an unknown one, message and cause) together with the pinned registry rows and the mutation predicate rows. |
| `TestNegotiatedStatusDeadlineRetryTruthUnderMaintenanceLock` | KEEP | Real maintenance lock, real STATUS route; the deceptive argument forms that must be refused at preflight are pinned nowhere else. |

### `internal/cli/review_wrong_exits_test.go` (4 tests)

| Test | Decision | Evidence |
|---|---|---|
| `TestNextTransitionV1ApprovedPendingAcknowledgementIsNotTerminalStop` | COVERED | The "v1" in the name is historical: the test runs the v2 contract. `review_frozen_status_e2e_test.go` `TestExplicitFrozenTerminalStatusRestoresUntrackedScope` drives lineage-bound STATUS on an approved lineage with a pending acknowledgement and asserts kind execute, reason `approved_acknowledgement_required` and the exact `review.acknowledge-approved` arguments (`assertApprovedAcknowledgementTransition`); `review_range_boundary_e2e_test.go` (`k18AcknowledgeBoundary`, used by `TestNextTransitionDerivedRangeAdvancesAcknowledgedBoundary`) does the same after a zero-lens START that closes approved; `review_terminal_closure_e2e_test.go` covers the lineage-bound restart case. |
| `TestNegotiatedStatusOverlayWithoutBaseRefIsInvalidRequestWithCause` | COVERED | `cli_r1` `TestContractR1StatusPreflightRefusals` row `--contract v2 --workspace-overlay` pins the exact text `review status --workspace-overlay requires exactly one of --base-ref or --base-tree with --projection workspace; rerun \`lsh review status --base-ref <ref> --workspace-overlay\`` and code `invalid_request`; `cli_r4` row "preflight default" maps an `invalid_request` preflight to `correct_request` with the scrubbed cause. |
| `TestNegotiatedStatusWithUnknownLineageFailsClosedFromForeignRepository` | KEEP | The "not held by repository" guard of `rxStatusRepositoryContextGuard` is exercised nowhere else. |
| `TestNegotiatedStatusWithOccupiedLineageFailsClosedFromSiblingWorktree` | KEEP | The "held by a different worktree" guard is exercised nowhere else. |

### `internal/cli/review_validation_inconclusive_test.go` (13 tests; plus the helper `targetedValidatorAdmissionRequest`)

| Test | Decision | Evidence |
|---|---|---|
| `TestFacadeValidationRejectsInconclusiveEvidence` | KEEP | `cli_r1` `TestContractR1TargetedValidationAdmission` pins `conclusive()` on its own; nothing pins that `compact()` and `native()` refuse an inconclusive check. |
| `TestFacadeValidationAdmitsEvidenceQuotingUnreadableCandidatePhrasing` | COVERED | `rt_t7` `TestContractT7InspectionSignals` ("typed completed status scanned evidence": a `completed` inspection with evidence `could not inspect` is not inconclusive) plus `cli_r1` `TestContractR1TargetedValidationAdmission` (a complete result converts through `native` and `compact`). The test only checks that nothing is refused, which those two pin. |
| `TestFacadeValidationLegacyAbsentInspection` | KEEP | The triage's flagged "legacy absent inspection": `rt_t7` pins the evidence scan, but no test pins that the facade conversions refuse a check without `inspection` whose evidence reports an uninspectable candidate. |
| `TestFacadeValidationRejectsTypedUnavailableInspection` | KEEP | Same conversion gap; the reason folded into the `compact` error is pinned only for `conclusive()` in `cli_r1`. |
| `TestTargetedValidatorRawAdmissionAllowsAdditiveTopLevelFields` | KEEP | `cli_r6` pins the top-level filter function, not raw admission. |
| `TestTargetedValidatorRawAdmissionAppliesTypedInspectionAndLegacyFallback` | KEEP | Wire path of the typed-inspection rule and the legacy fallback; nothing else drives `reviewProviderAdmitTargetedValidatorRaw`. |
| `TestTargetedValidatorRawAdmissionRejectsOmittedPassed` | KEEP | The `requires passed checks` refusal appears in no other test. |
| `TestTargetedValidatorRawAdmissionRejectsUnknownNestedFields` | KEEP | `cli_r6` shows the filter keeps nested unknown keys; nothing pins that admission then refuses them. |
| `TestTargetedValidatorRawAdmissionRejectsRegressionFalseWithoutRegressions` | KEEP | `cli_r6` pins `reviewProviderValidateFailedRegression`; nothing pins raw admission refusing these payloads without the inconclusive sentinel. |
| `TestTargetedValidatorEvidenceRejectsDigestAndBindingMismatch` | COVERED | `compat_authority_history_test.go` `TestTargetedValidatorDigestContinuity` (evidence built by `reviewProviderTargetedValidatorEvidence` validates against the admitted result; a tampered regression claim is refused with `admitted targeted-validator evidence does not match its request and digests`); `rt_t7` `TestContractT7CheckDigests` (request-hash, target and digest mutations refused). |
| `TestTargetedValidatorCaptureRejectsOutcomeOnlyTerminalFailureBeforeAuthorityMutation` | KEEP | `rt_t7` pins that the bare `failed` role value does not decode; nothing pins that the store capture refuses it and leaves the record unchanged. |
| `TestFacadeValidationKeepsGenuineFailedVerdicts` | KEEP | Nothing pins that `compact()` preserves `passed=false` for a genuine regression. |
| `TestFacadeValidationKeepsGenuineFailedVerdictsWithRegressions` | KEEP | `cli_r6` pins the regression validator function, not `compact()`. `reviewtransaction-t6.md:1254` cites this file for `Regression.ID`. |

### `internal/cli/doctor_test.go` (38 tests; plus helpers `setupDanglingClaudeFixture`, `assertLauncherShadowed`)

All COVERED rows point to `cli_c3_contract_test.go` (abbreviated C3), whose fixture `contractC3NewDoctor` stubs every
doctor seam and renders the full report.

| Test | Decision | Evidence |
|---|---|---|
| `TestCheckOneTool_MissingBinary` | COVERED | C3 `TestContractC3DoctorToolChecks`: `[xx] tool:engram engram not found in PATH`, remedy `Install engram or add its directory to PATH`. |
| `TestCheckOneTool_ShadowedBinary` | COVERED | C3 `TestContractC3DoctorToolChecks`: `[!!] … but 2 copies found in PATH: …`, remedy `Remove duplicate binaries; keep only one copy of engram in PATH`. |
| `TestDoctorToolCopies_DeduplicatesSymlinkedPathDirectories` | COVERED | C3 `TestContractC3DoctorToolChecks` calls `doctorToolCopies` directly: a symlinked copy of the same file counts once and the first PATH entry wins. Deduplication is by `os.SameFile` on the resolved file, so a symlinked directory and a symlinked file are the same case. |
| `TestCheckOneTool_OK` | COVERED | C3 `TestContractC3DoctorFirstRunReport`: `[ok] tool:engram engram found at /fake/bin/engram`. |
| `TestCheckStateJSON_Missing` | COVERED | C3 `TestContractC3DoctorFirstRunReport`: `[!!] state:json state file not found at … (expected for first-time install)`. |
| `TestCheckStateJSON_Malformed` | COVERED | C3 `TestContractC3DoctorStateChecks`: `[xx] … failed to parse <path>: …` with the repair remedy. |
| `TestCheckStateJSON_AgentConfigDirMissing` | COVERED | C3 `TestContractC3DoctorStateChecks` "missing dir row": `[!!] … state lists 1 agent(s) whose config dirs are missing: claude-code`, remedy `Run 'lsh sync' to restore missing config files` (the remedy ID is not observable; the renderer prints only the description, C3 `TestContractC3DoctorReportRendering`). |
| `TestCheckStateJSON_AgentConfigDirDanglingSymlink` | COVERED | C3 "dangling row": exact detail `state lists 1 agent(s) whose managed config paths are dangling symlinks: <claudeDir>; inspect or repair these paths manually, then re-run 'lsh doctor'`, no remedy; the following `os.Mkdir` of the target proves doctor did not create it. |
| `TestCheckStateJSON_AgentConfigDirSymlinkLoop` | KEEP | The "could not be inspected" branch for a config symlink appears in no other doctor test. |
| `TestCheckStateJSON_HealthySymlinkAncestorKeepsSyncRemedy` | COVERED | The `~/.config` symlink is not an ancestor of the claude-code config dir (`~/.claude`), so the case reduces to "config dir missing", C3 "missing dir row". |
| `TestCheckStateJSON_OK` | COVERED | C3 "resolving symlink row" and "file row": `[ok] state:json state file OK — 1 agent(s) installed: claude-code`, no remedy line. |
| `TestCheckInstalledAssetVersion_MatchingPass` | COVERED | C3 `TestContractC3DoctorHealthyInstalledMachine`: `[ok] installed:asset_version installed assets match running binary version (…)`. |
| `TestCheckInstalledAssetVersion_SkewWarning` | COVERED | C3 `TestContractC3DoctorAssetVersionCheck` "skew" and its variants. |
| `TestCheckEngramReachable_ExplicitHTTP_OK` | KEEP | The #2078 section: C3 stubs `httpGetFn`; only this test runs the real HTTP client (`doctorHTTPGet`) against a listener. |
| `TestCheckEngramReachable_ExplicitHTTP_NonSuccessStatus` | KEEP | Real client receiving a 503. |
| `TestCheckEngramReachable_ExplicitHTTP_ConnectionRefused` | KEEP | Real client against a closed port. |
| `TestCheckEngramReachable_StdioFailure` | COVERED | C3 `TestContractC3DoctorEngramChecks` "handshake": `[xx] … initialize handshake failed …`, remedy `Check the Engram MCP command and arguments in <registry>`. |
| `TestCheckEngramReachable_BinaryAbsent_Warns` | COVERED | C3 "not installed": `[!!] engram MCP not probed: persisted command in <registry> is not found on PATH (see the tool:engram check)`. |
| `TestCheckEngramReachable_MissingRelativeWindowsExecutableWarns` | COVERED | Same branch as above (the stub returns `engram.ErrNotInstalled` whatever the command; the `engram.exe` spelling is irrelevant on this macOS-only fork). C3 "not installed" pins the detail with the registry path. |
| `TestCheckEngramReachable_StdioDefault_NoHTTPListener` | COVERED | C3 `TestContractC3DoctorHealthyInstalledMachine` (stdio pass) and `TestContractC3DoctorEngramChecks`, which counts exactly 5 HTTP requests after 4 stdio runs and 5 HTTP runs, so the stdio runs made none. |
| `TestCheckEngramReachable_StdioUsesPersistedConfiguration` | COVERED | C3 `TestContractC3DoctorHealthyInstalledMachine`: the probe receives `/opt/engram [mcp --tools=agent]` from `.claude.json` and the detail names that file. |
| `TestCheckEngramReachable_WhitespaceBaseURLUsesStdio` | KEEP | C3 only sets `ENGRAM_BASE_URL` empty or to a URL; a whitespace-only value is not tested. |
| `TestCheckEngramReachable_ExplicitHTTPSurroundingWhitespace` | COVERED | C3 "http ok" with `ENGRAM_BASE_URL` = `  http://127.0.0.1:7437//  ` probes `http://127.0.0.1:7437/health`. |
| `TestCheckDiskSpace_CriticallyLow`, `_Low`, `_OK`, `_StatError` (4 tests) | COVERED | C3 `TestContractC3DoctorDiskChecks`: the five thresholds row by row with remedies, and the stat error row. |
| `TestRunDoctor_IntegrationAllMocked` | KEEP | C3 pins the full report, but not that `RunDoctor` snapshots PATH exactly once. |
| `TestRunDoctor_DanglingConfigSymlinkIsReadOnly` | KEEP | Read-only proof over the whole run (state bytes, link target, no backups folder) is not asserted by C3. |
| `TestDoctorSyncDisagreement_RealCLIBoundary` | KEEP | Only test that runs `RunSync` against a dangling managed path. |
| `TestRunDoctor_HomeDirError` | COVERED | C3 `TestContractC3DoctorHomeDirectoryFailure` (error `resolve home directory: no home here`, empty output). |
| `TestCheckToolBinaries_DerivesAgentsFromInstalled` | COVERED | C3 `TestContractC3DoctorRequiredTools` (`[claude-code]` requires `lsh`, `engram`, `claude`) and `TestContractC3DoctorToolChecks` (a required tool missing from PATH fails). |
| `TestCheckToolBinaries_AgentNotInState_NotReported` | COVERED | C3 `TestContractC3DoctorRequiredTools` row `[unknown claude-code claude-code ""]` and row `nil`. |
| `TestCheckToolBinaries_StateMissing_ChecksCoreOnly` | COVERED | C3 `TestContractC3DoctorRequiredTools` row `nil` → `[lsh engram]`; `TestContractC3DoctorFirstRunReport` renders exactly two tool rows. |
| `TestCheckOneTool_DirectoryWithToolName_NotCountedAsDuplicate` | COVERED | C3 `TestContractC3DoctorToolChecks`: a directory named `lsh` on PATH is not a copy (lsh is still probed, which happens only without duplicates). |
| `TestCheckOneTool_FileWithoutExecBit_NotCountedAsDuplicate` | COVERED | C3 `TestContractC3DoctorToolChecks`: the non-executable `engram` in the third PATH dir is excluded from the copies list. |
| `TestRunDoctor_OnlySelectedAgentsAreRequired` | COVERED | C3 `TestContractC3DoctorHealthyInstalledMachine` (claude-code state: `tool:claude` row, `Status:  healthy`) and `TestContractC3DoctorFirstRunReport` (the exact report has no other tool rows). |
| `TestRenderDoctorReportDoesNotRenderRemedyMetadata` | COVERED | C3 `TestContractC3DoctorReportRendering` renders a remedy-carrying check as exactly `Remedy: <description>`. |

### `internal/reviewtransaction/compact_abandon_authorization_test.go` (3 tests; plus `abandonQuarantineCount`, `handBinding`, const `abandonAuthorizationActor`)

| Test | Decision | Evidence |
|---|---|---|
| `TestAbandonRequiresTheMaintainerAuthorizationBinding` | KEEP | The `cascade=` line format, its deepest-first order and the refusal of a binding that omits or reorders it are pinned nowhere else (`rt_t10` uses an opaque suffix `\ncascade=x`; `store_abandon_test.go` signs with the production renderer). |
| `TestAbandonBindingNamesUnverifiableEntries` | COVERED | `rt_t10` `TestContractT10AbandonInterruptedEntry` (an entry with no readable state: refusal prints the exact `…\ndiscarded_work=unverifiable` binding, no quarantine root is created, the exact binding commits); `store_abandon_test.go` `TestAbandonQuarantinesUnreadableRecordUninterpreted` (a truncated record yields revision and snapshot `unavailable` and an unverifiable summary, and abandons with the derived binding); `rt_t10` `TestContractT10AbandonBindingText` (that summary renders as the unverifiable binding). |
| `TestAbandonBindingStaysEightLinesWhenNothingElseMoves` | KEEP | No kept test compares the eligibility binding of a readable record (real revision and snapshot identity, no successors) against the hand-written eight-line format. |

### `internal/components/retired/lsh_prefix_test.go` (2 tests; plus `writeFile`)

| Test | Decision | Evidence |
|---|---|---|
| `TestMigrateLegacyPrefixMovesStateAndRewritesClaudeConfig` | COVERED | `retired_contract_test.go` `TestContractMigrateLegacyPrefixFullRun` asserts strictly more: the exact changed-path list, the rewritten `CLAUDE.md` and `settings.json` bytes (and kept modes), the exact new ledger without `jd-` entries, the legacy ledger gone, the state moved, the backup manifest `root_dir` rewritten, every renamed asset removed, user files untouched, and a second run returning `nil, nil`. `contractHome` sets `LSH_HOME` empty, as the original does. |
| `TestMigrateLegacyPrefixLeavesExistingLshStateAlone` | COVERED | `retired_contract_test.go` `TestContractMigrateLegacyPrefixGuards` subtest "lsh folder exists": `nil, nil`, both state files unchanged, `CLAUDE.md` still `<!-- gentle-ai:persona -->`. |

---

## KEEP specifications

Conventions: "the v2 contract" is `ReviewIntegrationContractV2` = `lsh.review-integration/v2`. "Decode the envelope"
means `decodeReviewIntegrationFailure` on the captured stdout. A failure's fields are named by their JSON meaning
(code, phase, mutation outcome, authority applicability, retry-safe, replayability, required inputs, next action,
lineage, message, cause). `ReviewMutationNotStarted` = `not_started`, `ReviewMutationUnknown` = `unknown`;
`reviewtransaction.ReplayabilityNotReplayable` = `not_replayable`, `…ManualActionRequired` =
`manual_action_required`. Every test that swaps a package variable (`reviewFacadeCommandRunner`,
`reviewFacadeOperationTimeout`, `lookPathFn`, `availableBytesFn`, `httpGetFn`, `pathDirsFn`, `osUserHomeDirDoctor`,
`osExecutableDoctor`, `engramProbeStdioFn`) saves the original and restores it in `t.Cleanup`.

### File A: `internal/cli/review_failure_envelope_test.go`

Theme: the negotiated failure envelope, its routing and its classifier branches that the R4 contract test does not
reach. Defines `assertNoPrivateReviewOperationFields` (see "Shared declarations").

#### F1. Every negotiated route answers a malformed request with one envelope (from `TestNegotiatedReviewFailuresUseOneEnvelopeAcrossRoutes`)

Table, one subtest per row (name, arguments to `RunReview`, expected operation):

| Subtest | Arguments | Operation |
|---|---|---|
| `capabilities` | `capabilities unexpected` | `review.capabilities` |
| `start` | `start --contract <v2> unexpected` | `review.start` |
| `status` | `status --contract <v2> unexpected` | `review.status` |
| `validate` | `validate --contract <v2> unexpected` | `review.validate` |

For each: run `RunReview` with a fresh buffer. It must return an error (`negotiated invalid request succeeded`
otherwise). Decode the envelope: operation as in the table, code `invalid_request`, mutation outcome `not_started`,
retry-safe true, replayability `not_replayable` (message `failure = %#v`). The returned error must unwrap with
`errors.As` to `*ReviewIntegrationFailureError` (`error = %T, want *ReviewIntegrationFailureError`). Finally the
stdout carries no private field (`assertNoPrivateReviewOperationFields`).

#### F2. Contract failures are pre-mutation; the plain route keeps its native error (from `TestNegotiatedReviewContractFailuresArePreMutationAndLegacyErrorsStayCompatible`)

Part 1, two subtests:

| Subtest | Arguments | Code |
|---|---|---|
| `capabilities unsupported` | `capabilities --contract lsh.review-integration/v3` | `unsupported_contract` |
| `start empty` | `start --contract=` | `empty_contract` |

Each must fail (`invalid contract request succeeded`); the decoded envelope has the code in the table and mutation
outcome `not_started` (`failure = %#v`).

Part 2 (no subtest): `RunReview` with `start unexpected` (no contract). It must return an error and write nothing to
stdout (`legacy invalid request = output %q, error %v`), and the error must **not** unwrap to
`*ReviewIntegrationFailureError` (`unnegotiated error became negotiated: %v`).

#### F3. The retired `bind-sdd` verb is unknown and emits no envelope (from `TestRetiredBindSDDDoesNotProduceANegotiatedFailure` and its duplicate `TestRetiredBindSDDRejectsBothPublishedContractsWithoutAnEnvelope`)

`RunReview` with `bind-sdd --contract <v2> --cwd <t.TempDir()>`. The error must be non-nil and contain
`unknown review command` (`retired bind-sdd error = %v`); stdout must be empty (`retired bind-sdd emitted a negotiated
envelope: %q`). One case is enough: the duplicate's two subtests both used the v2 contract.

#### F4. Failure lineage follows the canonical flag parser (from `TestNegotiatedFailureLineageUsesCanonicalFlagParsing`)

For each row, call `newReviewIntegrationFailure(operation, args, errors.New("transport interrupted"))` and require
its lineage to equal the expected value (`lineage_id = %q, want %q`). An empty expectation means no lineage. Subtest
names as given:

| Subtest | Operation | Arguments | Lineage |
|---|---|---|---|
| `equals` | `review.start` | `--lineage=review-equals` | `review-equals` |
| `split` | `review.start` | `--lineage review-split` | `review-split` |
| `boolean before lineage` | `review.start` | `--committed-only --lineage review-after-boolean` | `review-after-boolean` |
| `other flag owns lineage-shaped value` | `review.start` | `--cwd --lineage=not-a-lineage` | (none) |
| `double dash stops parsing` | `review.start` | `-- --lineage=review-after-stop` | (none) |
| `positional stops parsing` | `review.start` | `unexpected --lineage=review-after-positional` | (none) |
| `duplicate last wins` | `review.start` | `--lineage review-first --lineage=review-second` | `review-second` |
| `duplicate malformed last clears` | `review.start` | `--lineage review-first --lineage=-invalid` | (none) |
| `unknown flag fails closed` | `review.start` | `--unknown value --lineage review-hidden` | (none) |
| `unknown flag after lineage fails closed` | `review.start` | `--lineage review-hidden --unknown value` | (none) |
| `over maximum length` | `review.start` | `--lineage` and `r` followed by 128 `a` (129 characters) | (none) |
| `start boolean before lineage` | `review.start` | `--committed-only --lineage review-start` | `review-start` |
| `repair boolean before lineage` | `review.repair` | `--preflight=false --lineage review-repair` | `review-repair` |

#### F5. STATUS lock failures are typed, use the STATUS wording and leak no path (from `TestNegotiatedStatusLockFailuresAreTypedOperationSpecificAndPathFree`)

Let `privatePath` be `<t.TempDir()>/REVIEW-MAINTENANCE.lock`. Two subtests, each calling
`newReviewIntegrationFailure("review.status", nil, err)`:

| Subtest | Error | Code | Message | Retry-safe | Next action |
|---|---|---|---|---|---|
| `timeout` | `fmt.Errorf("acquire %s: %w", privatePath, &reviewtransaction.AuthorityLockTimeoutError{Timeout: 2 * time.Second})` | `authority_lock_timeout` | `Review STATUS could not acquire the authority lock within the bounded wait.` | true | `retry_with_bounded_backoff` |
| `cancelled` | `fmt.Errorf("acquire %s: %w", privatePath, &reviewtransaction.AuthorityLockCancelledError{Cause: context.Canceled})` | `authority_lock_cancelled` | `Review STATUS authority lock acquisition was cancelled.` | false | `stop` |

Both also require phase `pre_native`, mutation outcome `not_started`, replayability `manual_action_required`
(`STATUS lock failure = %#v`). Marshal the failure with `encoding/json`; the bytes must contain neither `privatePath`
nor `Review START` (`STATUS lock failure leaked private or wrong-operation detail: %s`). `failure.Validate()` must
return nil.

#### F6. A Git dubious-ownership refusal maps to the trust code (from `TestNegotiatedGitOwnershipRefusalMapsToTypedTrustCode`)

Let `repo` be `<t.TempDir()>/unc-style-repo`. For each row build `&reviewtransaction.GitCommandError{Args:
[]string{"rev-parse", "--show-toplevel"}, ExitCode: gitDieExitCode (128), Output: <output>}` and call
`newReviewIntegrationFailure("review.status", []string{"--lineage", "git-ownership-mapper"}, err)`:

| Subtest | Output | Code |
|---|---|---|
| `current git wording` | `fatal: detected dubious ownership in repository at '<repo>'\nTo add an exception for this directory, call:\n\n\tgit config --global --add safe.directory <repo>` | `git_repository_untrusted` (`reviewGitTrustRefusalCode`) |
| `git 2.35.2 wording` | `fatal: unsafe repository ('<repo>' is owned by someone else)\nTo add an exception for this directory, call:\n\n\tgit config --global --add safe.directory <repo>` | `git_repository_untrusted` |
| `unrelated exit-128 failure stays generic` | `fatal: not a git repository (or any of the parent directories): .git` | `git_command_failed` |

Assert the code first (`code = %q, want %q (failure = %#v)`), then for every row: phase `pre_native`, mutation
outcome `not_started`, authority applicability `not_evaluated`, retry-safe false, replayability
`manual_action_required`, next action `stop` (`git ownership mapper failure = %#v`). For the two trust rows the
message must not contain `gitSafeDirectoryHint` (`git config --global --add safe.directory `; the literal remediation
is a non-goal), must contain `Restart the host process`, and must not contain `repo`.

#### F7. A pre-lock store failure is not started and names its cause (from `TestNegotiatedStoreLockPreAcquisitionFailureIsNotStarted`)

`newReviewIntegrationFailure("review.start", []string{"--lineage", "review-lock-boundary"},
&reviewtransaction.StoreLockPreAcquisitionError{Err: errors.New("permission denied")})`: code
`store_lock_unavailable`, phase `pre_native`, mutation outcome `not_started`, retry-safe true, replayability
`manual_action_required`, next action `retry_with_bounded_backoff`; the message contains `permission denied`
(`pre-lock-acquisition failure message masks cause: %q`).

#### F8. Process control is classified ahead of the read-only catch-all (from `TestNegotiatedStatusProcessControlFailureIsTypedAndDiagnosable` and `TestNegotiatedReadOnlyCatchAllScrubsItsCauseAndNeverAbsorbsProcessControl`)

Keep these as two tests (one through `RunReview`, one direct).

*Through the facade.* Replace `reviewFacadeCommandRunner` with a runner that ignores its input and returns
`fmt.Errorf("inventory review authority: %w", &reviewtransaction.GitProcessControlError{Args: []string{"status",
"--porcelain=v2"}, Cause: errors.New("NtResumeProcess status 0xC0000022")})`. `RunReview` with `status --contract <v2>`
must fail. The envelope: operation `review.status`, code `git_command_failed`, phase `pre_native`, mutation outcome
`not_started`, retry-safe false, replayability `manual_action_required`, next action `stop`; message contains
`NtResumeProcess status 0xC0000022` (`process-control envelope masks cause: %q`).

*Direct.* (1) `newReviewIntegrationFailure("review.status", nil, fmt.Errorf("assess negotiated review target: %w",
errors.New("open /home/user/.git/review-authority/receipt.json: permission denied")))`: code `operation_failed`,
phase `pre_native`, mutation outcome `not_started`, retry-safe true, replayability `not_replayable`, next action
`retry`; message exactly `The negotiated read-only review operation failed safely.`; cause does not contain
`/home/user` and does contain `permission denied`. (2) The same call with the process-control error of the facade
case: code `git_command_failed`, phase `pre_native`, retry-safe false, replayability `manual_action_required`, next
action `stop` (`process-control failure reached the catch-all: %#v`).

#### F9. Target resolution wins over the gate denial that wraps it (from `TestReviewIntegrationFailureMapsTargetResolutionBeforeGateDenial`)

Build `targetErr := &reviewtransaction.GateTargetResolutionError{RequiredInput: "base_ref", Err:
errors.New("configured upstream is missing; pass --base-ref <remote>/<branch>")}` and call
`newReviewIntegrationFailure(ReviewIntegrationOperationValidate, nil, ReviewGateDeniedError{Result:
reviewtransaction.GateInvalidated, Cause: targetErr})`. Expect phase `pre_native`, code `target_resolution_failed`,
mutation outcome `not_started`, authority applicability `not_evaluated`, retry-safe true, replayability
`not_replayable`, required inputs exactly `[base_ref]`, next action `correct_request`, message containing
`--base-ref` (`target-resolution failure mapping = %#v`); `Validate()` returns nil.

### File B: `internal/cli/review_status_lock_timeout_test.go`

Theme: negotiated STATUS while another process holds the exclusive maintenance lock. Both tests share this setup:
`repo := initReviewCLIRepo(t)`; `started := startFacadeReview(t, repo)`; a context with a 1 s timeout;
`reviewtransaction.AcquireReviewMaintenanceExclusive(ctx, repo)` must succeed, and the lock is released with
`defer`. `reviewFacadeOperationTimeout` is swapped and restored. The base arguments are `status --contract <v2>
--cwd <repo> --lineage <started.LineageID>`.

#### L1. The real lock gives a lock timeout; a tighter budget gives a retryable deadline (from `TestNegotiatedStatusUsesRealMaintenanceLockTruth`)

1. Budget 3 s. `RunReview` with the base arguments must fail. Envelope: code `authority_lock_timeout`, mutation
   outcome `not_started`, retry-safe true, next action `retry_with_bounded_backoff` (`real STATUS lock timeout = %#v`).
   Stdout does not contain `repo`; no private field.
2. Budget 50 ms. Same call must fail. Envelope: code `operation_timeout`, mutation outcome `not_started`, retry-safe
   true, next action `retry` (`STATUS caller deadline = %#v`). Stdout does not contain `repo`; no private field.

#### L2. Only read-only selectors keep the retryable deadline (from `TestNegotiatedStatusDeadlineRetryTruthUnderMaintenanceLock`)

Budget 50 ms. One subtest per row; each runs `RunReview` with the base arguments followed by the extra arguments,
must fail (`STATUS succeeded while exclusive maintenance held`), and the envelope must have operation
`review.status`, the code in the table, phase `pre_native` (or `preflight` when the code is `invalid_request`),
mutation outcome `not_started`, the retry-safe value and next action in the table (`STATUS deadline failure = %#v`).
When the code is not `operation_timeout`, the next action must not be `retry` (`deceptive authorization form
classified as a retryable timeout: %#v`). `Validate()` returns nil.

| Subtest | Extra arguments | Code | Retry-safe | Next |
|---|---|---|---|---|
| `plain` | (none) | `operation_timeout` | true | `retry` |
| `gate` | `--gate pre-commit` | `operation_timeout` | true | `retry` |
| `action eligibility` | `--action-eligibility` | `operation_timeout` | true | `retry` |
| `next transition` | `--next-transition` | `operation_timeout` | true | `retry` |
| `phase timings` | `--phase-timings` | `operation_timeout` | true | `retry` |
| `escalate and lenses` | `--next-transition --escalate-item 2 --escalate-reason "weakens a permission check" --lenses risk --lenses-reason "touches authority"` | `operation_timeout` | true | `retry` |
| `repair actor` | `--repair-actor maintainer` | `operation_timeout` | false | `stop` |
| `repair reason` | `--repair-reason fix` | `operation_timeout` | false | `stop` |
| `repair authorization` | `--repair-authorization token` | `operation_timeout` | false | `stop` |
| `recovery successor lineage` | `--recovery-successor-lineage successor` | `operation_timeout` | false | `stop` |
| `recovery reason` | `--recovery-reason fix` | `operation_timeout` | false | `stop` |
| `recovery actor` | `--recovery-actor maintainer` | `operation_timeout` | false | `stop` |
| `recovery authorization` | `--recovery-authorization token` | `operation_timeout` | false | `stop` |
| `single dash equals` | `-repair-actor=maintainer` | `operation_timeout` | false | `stop` |
| `empty repair value` | `--repair-reason=` | `operation_timeout` | false | `stop` |
| `empty recovery value` | `--recovery-successor-lineage=` | `operation_timeout` | false | `stop` |
| `repository context` | `--repository-context context` | `operation_timeout` | false | `stop` |
| `positional authorization` | `positional --repair-authorization x` | `invalid_request` | true | `correct_request` |
| `after terminator` | `-- --recovery-authorization x` | `invalid_request` | true | `correct_request` |
| `bool value consumed as positional` | `--committed-only true --repair-authorization x` | `invalid_request` | true | `correct_request` |

(Each argument in the table is one token; the quoted phrases are single tokens.)

### File C: `internal/cli/review_status_lineage_guard_test.go`

Theme: a STATUS continuation that names a lineage must run from the repository and worktree that started it. Both
tests change the process working directory: save it with `os.Getwd` and restore it with `defer os.Chdir(previous)`
(they cannot use `t.Parallel`).

Shared setup: `reviewEnabledHome(t)`; `owner := initReviewCLIRepo(t)`; write `candidate.go` in `owner` (mode 0644)
with the contents given per test; `started := runNegotiatedReviewStart(t, owner, <lineage>)`; `execution :=
startStatusContinuationExecution(t, started, []ReviewTransitionArgument{{Name: "projection", Value:
string(reviewtransaction.ProjectionWorkspace)}})`. The fourth continuation argument (index 3) must be named
`repository-context`, `started.RepositoryContext` must be non-nil, and the argument value must equal
`started.RepositoryContext.Handle` (`START continuation binding row = %#v, want the published repository context
handle`). `fields := strings.Fields(execution.Command)`; the command run later is `RunReview(fields[2:], …)` (dropping
`lsh review`).

#### G1. From a foreign repository the continuation fails closed (from `TestNegotiatedStatusWithUnknownLineageFailsClosedFromForeignRepository`)

Candidate contents `package candidate\n\nfunc Candidate() int { return 6 }\n`; lineage `continuation-foreign-cwd`.

1. `foreign := initReviewCLIRepo(t)`; change directory to `foreign`; run the continuation. It must fail
   (`continuation from a foreign repository succeeded instead of failing closed:\n%s`).
2. Envelope: operation `review.status`, code `invalid_request`, next action `correct_request`, cause contains the
   lineage and `lsh review status --cwd`.
3. The returned error unwraps with `errors.As` to `*reviewIntegrationPreflightError` whose `Error()` contains the
   `foreign` path (the refusal names the repository searched; the envelope cause has it scrubbed).
4. `reviewtransaction.ExactReviewLineageOccupied(context.Background(), foreign, started.LineageID)` returns
   `false, nil` (the refusal created nothing).
5. Change directory to `owner`; the same continuation succeeds. Decode it strictly as `ReviewTargetStatusResult`:
   `Authority` is non-nil, its lineage is `started.LineageID` and its state is `reviewtransaction.StateReviewing`.

#### G2. From a sibling worktree the continuation fails closed (from `TestNegotiatedStatusWithOccupiedLineageFailsClosedFromSiblingWorktree`)

Candidate contents `package candidate\n\nfunc Candidate() int { return 7 }\n`; lineage
`continuation-sibling-worktree`.

1. `sibling := canonicalReviewCLITempDir(t)`; `runReviewCLIGit(t, owner, "worktree", "add", sibling, "-b",
   "sibling-branch")`; change directory to `sibling`; run the continuation. It must fail.
2. Envelope: operation `review.status`, code `invalid_request`, next action `correct_request`, cause contains the
   lineage and `worktree`; the cause contains neither the `sibling` nor the `owner` path
   (`sibling-worktree continuation cause leaked an absolute worktree path: %q`).
3. Change directory to `owner`; the continuation succeeds with a reviewing authority for the lineage, as in G1 step 5.

The production refusal texts these assert against (for orientation, not to copy): `review lineage %q is not held by
repository %s; rerun … \`lsh review status --cwd <repository> …\`` and `review lineage %q is held by a different
worktree of repository %s (expected worktree <redacted>); …` (`review_facade_exec.go`, `rxStatusRepositoryContextGuard`).

### File D: `internal/cli/review_targeted_validator_admission_test.go`

Theme: the facade conversions and the provider wire admission of a targeted-validator result. Common data: the
request `reviewtransaction.TargetedValidationRequest{RequestHash: "sha256:" + 64×"1", CorrectionTargetIdentity:
"sha256:" + 64×"2"}`; a "bound" result carries those two values in `TargetedValidationRequestHash` and
`CorrectionTargetIdentity`. "compact" means `result.compact("sha256:" + 64×"3", []string{"finding-1"}, request)`;
"native" means `result.native(reviewtransaction.Transaction{})`. "Inconclusive" means the error is non-nil and
`errors.Is(err, errReviewTargetedValidationInconclusive)`. The conclusive check used as the other half is
`facadeValidationCheck{Passed: true, Evidence: []string{"go test ./internal/... passed for the corrected candidate"}}`.

Phrases that the evidence scanner recognises are built by string concatenation in the originals so they never appear
contiguously in source (`"could not be inspected"`, `"read access denied"`); keep that habit.

#### V1. A typed unavailable inspection is inconclusive in both conversions (from `TestFacadeValidationRejectsInconclusiveEvidence`)

`unavailable(reason)` = `&reviewtransaction.ValidationInspection{Status: ValidationInspectionUnavailable, Reason:
reason}`. Subtests:

| Subtest | Check |
|---|---|
| `failed without access` | passed false, evidence `original criteria could not be verified`, inspection unavailable `permission denied reading the corrected diff` |
| `failed candidate unavailable` | passed false, evidence `no verdict was reached`, inspection unavailable `immutable candidate unavailable to the validator process` |
| `passed without inspection` | passed true, evidence `assumed clean`, inspection unavailable `the candidate was not inspected` |

For each, build two bound results: the check as original criteria with the conclusive check as correction
regression, and the reverse. Both compact and native must be inconclusive for both results
(`compact conversion admitted an inconclusive validation check: %v`, `native conversion …`).

#### V2. A check without inspection falls back to the evidence (from `TestFacadeValidationLegacyAbsentInspection`)

Subtest `evidence reports unreadable trees is inconclusive`: original criteria = passed false, evidence `the frozen
candidate trees could not be inspected from this sandbox` (no inspection); correction regression = conclusive; bound.
Compact and native are both inconclusive.

Subtest `ordinary evidence is admitted`: original criteria = passed true, evidence `original acceptance criteria
re-ran and passed`; correction regression = conclusive; follow-ups empty (non-nil); bound. Compact and native both
succeed.

#### V3. A typed unavailable inspection names its reason (from `TestFacadeValidationRejectsTypedUnavailableInspection`)

Reason `the sandbox denied read-only Git access to the frozen candidate tree`. Original criteria = passed true,
evidence `assumed the criterion held`, inspection unavailable with that reason; correction regression = conclusive;
follow-ups empty; bound. Compact is inconclusive and its error text contains the reason; native is inconclusive.

#### V4. Genuine failed verdicts survive compact; unnamed regressions do not (from `TestFacadeValidationKeepsGenuineFailedVerdicts` and `…WithRegressions`)

Two tests.

*Preserved verdict.* Original criteria = passed true, evidence `original acceptance criteria re-ran and passed`.
Correction regression = passed false, evidence `regression TestReviewStatus failed: exit status 1 on the corrected
candidate`, one regression `{Location: "internal/review_status_test.go:42", Claim: "the correction reintroduced the
flaky race in TestReviewStatus", ProofRefs: ["internal/review_status_test.go:42 exit status 1 on the corrected
candidate"]}`; bound. Compact succeeds and the converted correction regression has `Passed` false.

*Named versus unnamed.* Base: original criteria as above, bound.
1. Correction regression = passed false, evidence `there was no regression in the corrected candidate; the following
   was nonetheless observed`, one regression `{ID: "R4-4214", Location: "internal/example.go:12", Claim: "the fix
   reintroduced the TOCTOU window", ProofRefs: ["internal/example.go:12 lock released before the guarded read"]}`.
   Compact succeeds.
2. Correction regression = passed false, evidence `there was no regression`, no regressions. Compact fails with an
   error containing `without naming any regression`.
3. For each of the regressions `{}` and `{Location: "internal/example.go:12", Claim: "  ", ProofRefs: ["ref"]}`:
   correction regression = passed false, evidence `saw a regression`, that one regression. Compact fails.

#### V5. Raw wire admission (from the five `TestTargetedValidatorRawAdmission…` tests)

Helper (keep it local, any name): build an admission request from a real lineage. `reviewEnabledHome(t)`; `repo,
lineage, _ := providerCorrectionReadyWithoutVerificationEvidence(t)`; open
`reviewtransaction.CompactAuthoritativeStore(ctx, repo, lineage)` and `Load()` the record;
`correction := reviewProviderTargetedValidatorCorrection(ctx, repo, record.State)`; return
`reviewProviderNewTargetedValidatorRequest(ctx, repo, record.State, record.State.CapturePhaseRevision, correction)`.
Each step fatal on error. "Admit" means `reviewProviderAdmitTargetedValidatorRaw(request, payload)`; "the valid
payload" means `providerTargetedValidationPayload(t, request.ValidationRequest)`.

1. *Additive top-level field* (from `…AllowsAdditiveTopLevelFields`): the valid payload with its closing `}` replaced
   by `,"passed_note_unused":"provider diagnostic"}`. Admission succeeds; both checks are passed in the returned facade
   result and in the returned native result.
2. *Typed inspection and legacy fallback* (from `…AppliesTypedInspectionAndLegacyFallback`): marshal a bound
   `facadeValidationResult` (request hash and target from `request.ValidationRequest`, correction regression passed
   with evidence `correction regression passed`, follow-ups empty) with a varying original-criteria check. Subtests:
   `absent inspection with unreadable-trees evidence is inconclusive` (passed false, evidence `the frozen candidate
   trees could not be inspected from this sandbox`, no inspection) → admission inconclusive;
   `absent inspection with ordinary evidence is admitted` (passed true, evidence `original acceptance criteria re-ran
   and passed`) → succeeds; `completed typed inspection with quoted phrase is admitted` (passed true, evidence `read
   the frozen candidate tree: the fixture defines "read access denied for the candidate diff" and the
   unreadable-candidate feature renders it; criterion met`, inspection `completed`) → succeeds.
3. *Omitted passed* (from `…RejectsOmittedPassed`): the valid payload with the first `"passed":true,` removed.
   Admission fails with an error containing `requires passed checks`.
4. *Unknown nested field* (from `…RejectsUnknownNestedFields`): the valid payload with `"original_criteria":{"passed":true,`
   replaced by `"original_criteria":{"passed":true,"passed_note_unused":"nested",` (fatal if the replacement changes
   nothing). Admission fails with an error containing `unknown field "passed_note_unused"`.
5. *Regression false without regressions* (from `…RejectsRegressionFalseWithoutRegressions`): in the valid payload
   replace `"correction_regression":{"passed":true,"evidence":["correction regression passed"]}` by each of:
   - `"correction_regression":{"passed":false,"evidence":["there was no regression in the corrected candidate"]}`
   - `"correction_regression":{"passed":false,"evidence":["saw a regression"],"regressions":[{}]}`
   - `"correction_regression":{"passed":false,"evidence":["saw a regression"],"regressions":[{"location":"internal/example.go:1","claim":"   ","proof_refs":["ref"]}]}`

   Fatal if a replacement changes nothing. Each admission must fail (`admitted an inconsistent regression verdict`)
   and the error must **not** be the inconclusive sentinel (`regression-verdict inconsistency was misclassified as
   inconclusive: %v`): a plain refusal lets the runtime spend its one corrective retry.

#### V6. An outcome-only failed capture changes nothing (from `TestTargetedValidatorCaptureRejectsOutcomeOnlyTerminalFailureBeforeAuthorityMutation`)

`reviewEnabledHome(t)`; `repo, lineage, request := providerCorrectionReadyWithoutVerificationEvidence(t)`; open the
compact store and load `before`. Call `store.CaptureAdmittedTargetedValidatorResult(t.Context(),
reviewtransaction.CompactAdmittedTargetedValidatorResultRequest{ExpectedRequest: request, Payload:
[]byte(`{"outcome":"failed"}`), Complete: func(*reviewtransaction.CompactState) error { return nil }})`; it must fail
(`outcome-only terminal failed capture was admitted`). Load `after`: no error, same revision, same number of
`AdmittedRoleResults`.

### File E: `internal/cli/doctor_boundary_test.go`

Theme: the doctor checks that need a real listener, a real symlink loop or a real sync run, and the whole-run
invariants. `engramHealthEnvVar` is `ENGRAM_BASE_URL`; set it with `t.Setenv`.

Local helper, the dangling Claude fixture (`setupDanglingClaudeFixture` today; the name is listed in
`cli-c3.md:621`, keep it or rename): `(t, statePayload, symlinkTarget string) (homeDir, configDir, targetPath string)`.
It creates a temp home with `.lsh/`, uses `symlinkTarget` or, when empty, `<another t.TempDir()>/missing-claude-config`
as the target, creates the symlink `<home>/.claude` → target (skip the test if symlinks are unavailable), writes
`statePayload` to `<home>/.lsh/state.json` (0644), and returns the home, the link path and the target.

#### D1. A config symlink loop is reported as uninspectable (from `TestCheckStateJSON_AgentConfigDirSymlinkLoop`)

Fixture with state `{"installed_agents":["claude-code"]}` and target `.claude` (a relative link to itself).
`checkStateJSON(home)` is a warning whose detail contains `could not be inspected` and does not contain `dangling
symlinks`. Today's detail reads `managed config symlink target <configDir> could not be inspected: <stat error>; inspect
or repair it manually, then re-run 'lsh doctor'`, with no remedy (for orientation; the original asserts only the two
substrings).

#### D2. The explicit HTTP probe uses the real client (from the three `TestCheckEngramReachable_ExplicitHTTP_…` tests)

Three tests, each with `httptest.NewServer` and no stub of `httpGetFn`; call `checkEngramReachable(ctx, "", nil)`.

1. *OK*: the handler answers 200 for path `/health` and 404 otherwise; `ENGRAM_BASE_URL` = the server URL. Status
   pass; detail contains the server URL (today `engram health endpoint OK at <url>/health (HTTP 200)`).
2. *Non-success*: the handler answers 503 for every path. Status warn.
3. *Refused*: start a server, keep its URL, close it, then set `ENGRAM_BASE_URL` to that URL. Status fail; a remedy is
   present; detail contains `ENGRAM_BASE_URL`.

#### D3. A whitespace-only base URL selects stdio (from `TestCheckEngramReachable_WhitespaceBaseURLUsesStdio`)

`ENGRAM_BASE_URL` = `" \t\n "`; `setStdioProbeForTest(t, nil)`; `home, agents := doctorStdioConfig(t)`; replace
`httpGetFn` with a counter that returns an error. `checkEngramReachable(ctx, home, agents)` passes and the HTTP
counter stays 0.

#### D4. A healthy run renders the expected report and reads PATH once (from `TestRunDoctor_IntegrationAllMocked`)

`stubDoctorToolProbe(t)`. Home: temp dir with `.lsh/state.json` = `{"installed_agents":["claude-code"]}` and an
empty `.claude/` directory; `configPath := writeDoctorEngramConfig(t, home, "engram", []string{"mcp",
"--tools=agent"})`. Stubs: `lookPathFn` returns `/usr/local/bin/<name>`; `availableBytesFn` returns 1 GiB;
`httpGetFn` returns 200; `ENGRAM_BASE_URL` empty; `setStdioProbeForTest(t, nil)`; `pathDirsFn` returns
`["/usr/local/bin"]` and counts its calls; `osUserHomeDirDoctor` returns the home; `osExecutableDoctor` returns
`/usr/local/bin/lsh`.

`RunDoctor(ctx, &buf)` returns nil. The output starts with exactly (the version is `AppVersion`, `dev` under
`go test`):

```
lsh doctor — system health check
=======================================

  [ok]  tool:lsh                       lsh found at /usr/local/bin/lsh; invoked executable: /usr/local/bin/lsh (version dev)
  [ok]  tool:engram                    engram found at /usr/local/bin/engram
  [ok]  tool:claude                    claude found at /usr/local/bin/claude
  [ok]  state:json                     state file OK — 1 agent(s) installed: claude-code
  [ok]  installed:asset_version        no installed binary version recorded in state file — check skipped
  [ok]  engram:reachable               engram MCP (stdio) answered the initialize handshake for persisted configuration: <configPath>
  [ok]  disk:space                     1024 MB free on <home>/.lsh filesystem

Summary: 7 passed, 0 failed, 0 warnings
Status:  healthy
```

and the rest after that prefix contains `Claude status`. The PATH snapshot counter is exactly 1 (`PATH snapshots = %d,
want 1`). This last assertion is the reason the test is kept; the report itself is also pinned by C3.

#### D5. Doctor is read-only on a dangling config symlink (from `TestRunDoctor_DanglingConfigSymlinkIsReadOnly`)

`stubDoctorToolProbe(t)`; fixture with state `{"installed_agents":["claude-code"]}` and the default missing target;
record the state bytes and `os.Readlink(configDir)`. Stubs as in D4 (look-path, 1 GiB, HTTP 200, PATH
`["/usr/local/bin"]`, home, executable), and `ENGRAM_BASE_URL` = `https://engram.example.test`. `RunDoctor` returns
nil. The output does not contain `lsh sync`, and contains the config dir path, `inspect` and `lsh doctor`. After the
run: the state bytes are unchanged; the link target is unchanged; the missing target still does not exist; and
`<home>/.lsh/backups` does not exist.

#### D6. Sync refuses the dangling path that doctor reports (from `TestDoctorSyncDisagreement_RealCLIBoundary`)

Fixture as in D5; record state bytes and link target. `os.Stat(configDir)` reports not-exist. `checkStateJSON(home)`
is a warning with a nil remedy. `setSyncTestHome(t, home)`; `RunSync([]string{"--agents", "claude-code"})` must
return an error, with `FilesChanged` 0 and no `ChangedFiles`. Afterwards: state bytes unchanged; `configDir` is still
a symlink (`Lstat` mode has `ModeSymlink`); its target is unchanged; the missing target still does not exist.

### File F: `internal/reviewtransaction/store_abandon_binding_test.go`

Theme: the maintainer authorization binding of `review abandon`, written by hand from its documented format so a
format change cannot pass unnoticed.

Local declarations (names listed as existing in `reviewtransaction-t10.md:1099-1100`, `-t14.md:885` and `-t5.md:497`;
keep or rename):
- the actor `maintainer@example.com`;
- a quarantine counter `(t, repo) int`: resolve `reviewAuthorityRoot(ctx, repo)` (fatal on error) and count the
  entries of `<base>/quarantine`; a missing directory counts 0, any other read error is fatal;
- the hand binding `(lineage, revision, snapshot string, extra ...string) string`: the lines
  `CompactAbandonAuthorizationSchema` (`lsh.review-abandon-authorization/v2`), `lineage=<lineage>`,
  `revision=<revision>`, `snapshot_identity=<snapshot>`, `reason=operator_disposition`, `captured_lens_results=`,
  `findings_present=false`, `actor=maintainer@example.com`, then each extra line, joined with `\n` and no trailing
  newline.

#### B1. Abandonment requires the exact binding, cascade included (from `TestAbandonRequiresTheMaintainerAuthorizationBinding`)

Setup: `repo := initSnapshotRepo(t)`; `chain := recoveryChainFixture(t, repo, "abandon-auth", 3)`; target = chain[0],
middle = chain[1], leaf = chain[2]; `lineage` = target's lineage. The cascade line of a record is `cascade=<lineage>@<revision>
snapshot_identity=<initial snapshot identity> captured_lens_results= findings_present=false` (single spaces).
`base` = hand binding of the target (lineage, `target.Revision`, target initial snapshot identity) with no extra lines;
`exact` = the same with the cascade lines of **leaf, then middle** (deepest first). The request is
`CompactAbandonRequest{LineageID: lineage, ExpectedRevision: target.Revision, Reason: "operator_disposition", Actor:
"maintainer@example.com"}`.

"Untouched" means: every chain lineage still has its store entry (`abandonEntryAbsent` false for each) and the
quarantine counter is 0.

1. Four refusals, each a copy of the request with one authorization (iterate in any order):
   `no authorization` (empty); `eight-line binding that omits the cascade` (`base`); `cascade in the wrong order`
   (hand binding with middle's line then leaf's); `binding with a trailing newline` (`exact` + `\n`). For each,
   `AbandonCompactStore(ctx, repo, request)`: the error contains `requires an exact maintainer authorization binding`;
   the result has an empty `QuarantinePath` and no `Cascaded`; the error text contains `cascade=<middle
   lineage>@<middle revision>` and the same for leaf; it contains `exact` verbatim; then the store is untouched.
2. Stale revision: request with `ExpectedRevision` `not-the-revision` and authorization `exact` →
   `errors.Is(err, ErrConcurrentUpdate)`; untouched.
3. Bad reason: request with reason `because` and authorization `exact` → error containing `requires reason`;
   untouched.
4. Commit: request with authorization `exact` succeeds. The result has status `CompactReclaimCommitted`
   (`committed`), lineage `lineage`, exactly two cascaded records whose lineages are leaf then middle. All three chain
   entries are gone. `result.Abandonment` is non-nil and its `AuthorizationBinding` equals `exact`.
5. Exact replay of the same request succeeds with the same `QuarantinePath`.
6. Replay with authorization `base` fails with an error containing `no committed abandonment record matches`.

#### B2. A lone readable lineage is authorized by exactly eight lines (from `TestAbandonBindingStaysEightLinesWhenNothingElseMoves`)

`repo := initSnapshotRepo(t)`; `record := recoveryChainFixture(t, repo, "abandon-eight", 1)[0]` (one live record, no
successors). `InspectCompactPristineAbandonment(ctx, repo, lineage)` returns no error and `Eligible` true.
`want` = hand binding of (lineage, `record.Revision`, record initial snapshot identity). `eligibility.Authorization(lineage,
"maintainer@example.com", "operator_disposition")` equals `want` and contains exactly 7 newlines. Then
`AbandonCompactStore` with `{LineageID, ExpectedRevision: record.Revision, Reason: "operator_disposition", Actor:
"maintainer@example.com", MaintainerAuthorization: want}` succeeds.

---

## References

### To the file basenames (`git grep`)

| File | References outside the file |
|---|---|
| `review_failure_contract_test.go` | `cli-r1a.md:1324` (existing tests: runner timeouts and envelopes), `cli-r4.md:1244`, `cli-r7.md:1011` (Git ownership), `reviewtransaction-t3.md:1322`, `reviewtransaction-t6.md:1248` (`GateTargetResolutionError` fields) and `:1465` (typed target errors), `reviewtransaction-t13.md:903`, `test-triage.md:144,165,195`, `test-triage-donors.txt:5`, `test-triage.tsv:205` |
| `review_operation_contract_test.go` | `cli-r1a.md:1323`, `cli-r4.md:1243`, `tests-k19.md:1195`, `test-triage.md:143,197-198`, `test-triage-donors.txt:10`, `test-triage.tsv:251` |
| `review_wrong_exits_test.go` | `tests-k19.md:1195`, `test-triage.md:165,195`, `test-triage.tsv:344` |
| `review_validation_inconclusive_test.go` | `cli-r1a.md:1331`, `reviewtransaction-t6.md:1254` (`Regression.ID`), `tests-k19.md:1196`, `test-triage.md:166,196`, `test-triage.tsv:338` |
| `internal/cli/doctor_test.go` | `cli-c3.md:682`, `doctor.md:21` and `:227` (doctor.md:209 is the `internal/doctor` package's own `doctor_test.go`, a different file), `test-triage.md:166,196`, `test-triage-donors.txt:1`, `test-triage.tsv:111` |
| `compact_abandon_authorization_test.go` | `reviewtransaction-t10.md:1152`, `tests-k20.md:1055,1058` (the `abandonEntryAbsent` users table), `test-triage.md:167,196`, `test-triage.tsv:498` |
| `lsh_prefix_test.go` | `components-retired.md:66` and `:273`, `test-triage.md:167-168,196`, `test-triage.tsv:427` |

No reference in `docs/specs/prompts/**`, in Go code, or in scripts.

### To test and helper names

| Name | Cited by | Action |
|---|---|---|
| `TestNegotiatedGitOwnershipRefusalMapsToTypedTrustCode` (KEEP, F6) | `cli-r4.md:1284` ("Not pinned by a test": names it as the cover of the ownership row), `test-triage.tsv:211` (`review_git_trust_test.go` row) | Keep the name. |
| `TestReviewIntegrationFailureMapsTargetResolutionBeforeGateDenial` (KEEP, F9) | `tests-k2.md:55` (collision warning: exists in another file, not K2) | Keep the name; the warning stays true. |
| `TestReviewIntegrationOperationRegistryOwnsPublishedAndFailurePolicy` (COVERED) | `tests-k2.md:54` (same collision warning) | Deleted; the warning becomes moot, no edit needed. |
| `assertNoPrivateReviewOperationFields` | `cli-r4.md:1165`, `test-triage.md:198` | Keep the name (File A). |
| `writeNegotiatedOperationChange`, `decodeReviewOperationEnvelope`, `reviewOperationBindingPath`, `strictReviewJSONFields` | `cli-r4.md:1163-1167` (names non-test code must not declare) | Dropped; the list stays a harmless reservation. |
| `setupDanglingClaudeFixture`, `assertLauncherShadowed`, `checkToolBinaries` | `cli-c3.md:621-623` (same kind of list) | The fixture moves to File E; the other two are dropped. |
| `abandonAuthorizationActor`, `abandonQuarantineCount`, `handBinding` | `reviewtransaction-t10.md:1099-1100`, `reviewtransaction-t14.md:885`, `reviewtransaction-t5.md:497` | May keep the names in File F. |
| `writeFile` (package `retired`) | `components-retired.md:65` | Dropped with the file; the package keeps no internal test file. |
| `decodeReviewIntegrationFailure`, `doctorStdioConfig`, `setStdioProbeForTest` | `test-triage-donors.txt:1,5`, `test-triage.md:144` | Already moved to `testhelpers_test.go` by K0; the donor lines are stale history. |

### Spec edits in the rewrite commit

- `test-triage.md`: item 4 and "Progress" step 2: the seven files are resolved by K23 (deleted, with the KEEP tests
  rewritten in the six new files).
- `cli-r4.md:1243-1244`, `cli-r1a.md:1323-1324,1331`, `cli-r7.md:1011`, `reviewtransaction-t3.md:1322`,
  `reviewtransaction-t6.md:1248,1254,1465`, `reviewtransaction-t13.md:903`: replace the deleted basenames with
  `review_failure_envelope_test.go` or `review_targeted_validator_admission_test.go` (or drop them where the cited
  behavior is COVERED by a contract test); these are the "existing tests" lists the triage's planned sweep rewrites.
- `cli-c3.md:682`, `doctor.md:21,227`: `doctor_test.go` → `doctor_boundary_test.go` plus `cli_c3_contract_test.go`.
- `reviewtransaction-t10.md:1152`, `tests-k20.md:1055-1058`: drop the deleted basename; `abandonEntryAbsent` gains
  `store_abandon_binding_test.go` as a user.
- `components-retired.md:65-66,273`: the package has no internal test file any more; the contract tests are all.
- `tests-k19.md:1195-1196`: the three files named there are deleted.

## Done when

1. The six new files exist and pass; the seven originals are deleted; `checkOneTool` and `checkToolBinaries` are gone
   from `doctor_tool_probe_test.go`.
2. `go vet ./...`, `scripts/test.sh -count=1` (or `go test ./...`) and `scripts/deadcode-ratchet.sh` pass.
3. The spec references above are updated in the same commit.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/doctor_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_tool_probe_test.go` | deleted; rewritten as `internal/cli/doctor_boundary_test.go` (`tests-k24.md`) |
| `internal/cli/review_failure_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_git_trust_test.go` | deleted; rewritten as `internal/cli/review_git_trust_refusal_test.go` (`tests-k24.md`) |
| `internal/cli/review_operation_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_validation_inconclusive_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_wrong_exits_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/retired/lsh_prefix_test.go` | deleted; covered by `internal/components/retired/retired_contract_test.go` |
| `internal/doctor/doctor_test.go` | deleted; covered by `internal/doctor/doctor_contract_test.go` |
| `internal/reviewtransaction/compact_abandon_authorization_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |

It also names 49 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAbandonBindingNamesUnverifiableEntries`, `TestCheckDiskSpace_CriticallyLow`, `TestCheckEngramReachable_BinaryAbsent_Warns`, `TestCheckEngramReachable_ExplicitHTTPSurroundingWhitespace`, `TestCheckEngramReachable_MissingRelativeWindowsExecutableWarns`, `TestCheckEngramReachable_StdioDefault_NoHTTPListener`, `TestCheckEngramReachable_StdioFailure`, `TestCheckEngramReachable_StdioUsesPersistedConfiguration`, `TestCheckInstalledAssetVersion_MatchingPass`, `TestCheckInstalledAssetVersion_SkewWarning`, `TestCheckOneTool_DirectoryWithToolName_NotCountedAsDuplicate`, `TestCheckOneTool_FileWithoutExecBit_NotCountedAsDuplicate`, `TestCheckOneTool_MissingBinary`, `TestCheckOneTool_OK`, `TestCheckOneTool_ShadowedBinary`, `TestCheckStateJSON_AgentConfigDirDanglingSymlink`, `TestCheckStateJSON_AgentConfigDirMissing`, `TestCheckStateJSON_HealthySymlinkAncestorKeepsSyncRemedy`, `TestCheckStateJSON_Malformed`, `TestCheckStateJSON_Missing`, `TestCheckStateJSON_OK`, `TestCheckToolBinaries_AgentNotInState_NotReported`, `TestCheckToolBinaries_DerivesAgentsFromInstalled`, `TestCheckToolBinaries_StateMissing_ChecksCoreOnly`, `TestDoctorToolCopies_DeduplicatesSymlinkedPathDirectories`, `TestEscalatedRecoveryAuthorizationInexactUsesCurrentRepairRoute`, `TestFacadeValidationAdmitsEvidenceQuotingUnreadableCandidatePhrasing`, `TestMigrateLegacyPrefix`, `TestMigrateLegacyPrefixLeavesExistingLshStateAlone`, `TestMigrateLegacyPrefixMovesStateAndRewritesClaudeConfig`, `TestNegotiatedFacadeAggregateTimeoutPreservesMutationTruth`, `TestNegotiatedGitFailuresAreTypedNonAmplifyingAndPreMutation`, `TestNegotiatedReviewFailuresPreserveRequestedLineage`, `TestNegotiatedReviewOperationsRejectInvalidContractsBeforeMutation`, `TestNegotiatedReviewV2FailureUsesSuccessorEnvelope`, `TestNegotiatedStartLockFailuresPreservePreMutationRetryTruth`, `TestNegotiatedStatusAggregateTimeoutRetriesOnlyReadOnlyRequests`, `TestNegotiatedStatusOverlayWithoutBaseRefIsInvalidRequestWithCause`, `TestNegotiatedStatusPreNativeFailurePreservesScrubbedCause`, `TestNewReviewIntegrationFailureCause`, `TestNewReviewIntegrationFailureCauseIsUniversal`, `TestNextTransitionV1ApprovedPendingAcknowledgementIsNotTerminalStop`, `TestRenderDoctorReportDoesNotRenderRemedyMetadata`, `TestRetiredBindSDDRejectsBothPublishedContractsWithoutAnEnvelope`, `TestReviewIntegrationOperationRegistryOwnsPublishedAndFailurePolicy`, `TestReviewOperationTimeoutClassificationUnchangedOutsideReadOnlyStatus`, `TestRunDoctor_HomeDirError`, `TestRunDoctor_OnlySelectedAgentsAreRequired`, `TestTargetedValidatorEvidenceRejectsDigestAndBindingMismatch`.
