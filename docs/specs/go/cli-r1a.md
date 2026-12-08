# Package `internal/cli`, unit R1a — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Unit R1 is the review command facade: today `review_facade.go` (3,382 lines)
and `review_facade_input_unix.go` (one line). It is rewritten in two halves,
**R1a** (this document) and **R1b** (`docs/specs/go/cli-r1b.md`). Section 0
states the split and the seam between the halves; both documents rely on it.

Files of R1a after the rewrite (all `package cli`, no build tags):
`review_facade.go` and `review_facade_input_unix.go`. The rest of the package,
including R1b's `review_facade_exec.go`, is not part of R1a and must keep
compiling against it; section 4 lists what it and the tests rely on.

## 0. The split

### 0.1 The seam chosen

R1a keeps everything that routes a `lsh review` invocation and everything
other units build on: the shared result types, the dispatch tables, the
negotiated runner goroutine, `review start`, `review validate`, the reviewer
result conversions, the payload hashes and the input readers. R1b takes the
three remaining verb executions that only the dispatch calls: `review status`
(by far the largest function), `review recover` and `review invalidate`, with
their private helpers and refusal texts.

This is the narrowest cut in the file: a `go/types` scan of every use between
the two halves finds **10 crossings** (0.4), all plain function calls or one
sentinel variable. It also keeps every source-scanning test that reads
`review_facade.go` by name satisfied by R1a alone (4.5).

| Half | File(s) | Top-level identifiers | Lines today (approx.) |
|---|---|---|---|
| R1a | `review_facade.go`, `review_facade_input_unix.go` | 85 | 1,830 |
| R1b | `review_facade_exec.go` (new) | 26 | 1,550 |

R1a has more, smaller identifiers (types, constants, short helpers); R1b has
the three long command bodies.

### 0.2 Assignment of every top-level identifier

Methods follow their receiver type; struct fields follow their type.

**R1a** (`review_facade.go`), 85:

- constants: `ReviewAuthorityCorrupted`, `ReviewAuthorityInventoryBusy`,
  `ReviewAuthorityLockUnverifiable`, `ReviewGateRemoteFetchRequired`,
  `ReviewReceiptAmbiguous`, `ReviewReceiptMissing`,
  `ReviewReceiptScopeChanged`, `ReviewReceiptTargetUnresolvable`,
  `ReviewReceiptUnrelated`, `ReviewStartConsentDeclinedThisCandidate`,
  `facadeReviewPolicy`, `reviewDisabledUnmanagedReason`,
  `reviewEnabledUnmanagedReason`, `reviewFacadeStartOperationTimeout`,
  `reviewStartConsentRequiresContractReason`, `reviewStartConsentValueReason`,
  `reviewStartEmptyCandidateHint`, `reviewStartTargetRequiresContractReason`,
  `reviewTraceRetryGuidance`, `reviewUndeclaredRuntimeIdentitySlot`;
- variables: `errFacadeArtifactManifestInputNotRegular`,
  `errReviewTargetedValidationInconclusive`,
  `renderReviewStartFrozenCandidateContext`, `reviewFacadeBuildStartSnapshot`,
  `reviewFacadeCommandRunner`, `reviewFacadeOperationTimeout`;
- types: `ReviewFacadeLensBinding`, `ReviewFacadeStartResult`,
  `ReviewReceiptDiscoveryError` (method `Error`), `ReviewReceiptDiscoveryKind`,
  `ReviewTraceOutcome`, `facadeFinding`, `facadeRefuterOutcome`,
  `facadeRefuterResult` (method `native`), `facadeRepositoryEvidence`,
  `facadeReviewerResult` (method `nativeLensResult`), `facadeValidationCheck`,
  `facadeValidationResult` (methods `conclusive`, `native`, `compact`),
  `reviewCompactFacadeLineageAbsentError` (method `Error`),
  `reviewStartContextError` (methods `Error`, `Unwrap`),
  `reviewUnmanagedGateContext`, `reviewUnmanagedGateResult`;
- functions: `RunReview`, `compactReviewInputFromView`,
  `discoverCompactFacadeReview`, `emitDisabledUnmanagedDelivery`,
  `emitEnabledUnmanagedDelivery`, `facadeLensBindings`, `facadePayloadHash`,
  `facadePolicyBytes`, `facadeProjection`, `facadeSelectedLenses`,
  `facadeSevere`, `facadeValueHash`, `nativeFacadeReviewerLens`,
  `prepareCompactReviewerResults`, `readFacadeBytes`,
  `reviewCompactFacadeLineageAbsent`, `reviewConsentFollowUpBase`,
  `reviewFacadeOperationDeadline`, `reviewFacadeStartDeclinedResult`,
  `reviewFacadeStartResultFor`, `reviewNegotiatedStartCommand`,
  `reviewStartBindingFlagCounts`, `reviewStartContextBoundRemedy`,
  `reviewStartContextFailureMessage`, `reviewStartEmptyCandidateScope`,
  `reviewTraceOutcomeResult`, `runNonDecidingReviewGate`,
  `runReviewCollectCaptureCommand`, `runReviewCommand`,
  `runReviewCommandContext`, `runReviewFacadeStart`,
  `runReviewFacadeValidateNonDeciding`, `validateReviewStartBinding`,
  `validateReviewTransitionSelectorFlagCounts`.

`review_facade_input_unix.go` stays in R1a exactly as it is today: the single
line `package cli`, no build constraint, no declarations (6.1).

**R1b** (`review_facade_exec.go`), 26:

- constants: `derivedRangeBoundaryReachesHead`, `derivedRangeCandidate`,
  `derivedRangeNone`, `reviewChangeTheCandidate`,
  `reviewContractRequiredForActionEligibilityReason`,
  `reviewNonBlockingFindingsRequiresContractReason`,
  `reviewStatusTargetSelectorsRequireContractReason`;
- variable: `reviewRecoverBeforePersist`;
- types: `ReviewInvalidateResult`, `ReviewRecoverResult`,
  `reviewDerivedRangeOutcome`;
- functions: `RunReviewInvalidate`, `RunReviewRecover`,
  `reviewDerivedCommittedRangeSnapshot`, `reviewFreshAtomicTargetStatus`,
  `reviewFreshStatusPreflight`, `reviewFrozenShapeConflictRefusal`,
  `reviewInexactRecoveryAuthorizationRefusal`,
  `reviewNotInvalidatedPredecessorRefusal`, `reviewRecoverCommand`,
  `reviewRecoverSelectorTokens`, `reviewRecoveryStatusRefusal`,
  `reviewStatusRecoverySuccessor`, `reviewUnchangedApprovedScopeRefusal`,
  `reviewUnchangedRecoveryRefusal`, `runReviewStatus`.

### 0.3 Rewrite order

1. **R1a writer.** Writes the new `review_facade.go` from this document.
   Because R1b is not written yet, it moves the current source of the 26 R1b
   identifiers **verbatim** (code and comments, including the
   `// guard:population …` marker and the by-design markers) into a new file
   `review_facade_exec.go` with the imports that code needs, so the package
   compiles and every test passes. It also re-keys the refusal baseline
   (4.5): the 18 entries listed there move from `internal/cli/review_facade.go`
   to `internal/cli/review_facade_exec.go`, and one entry is added for the
   exec file; the baseline stays sorted. Then commit.
2. **R1b writer.** Replaces `review_facade_exec.go` with a rewrite from
   `cli-r1b.md`, against R1a's committed code. It must not touch
   `review_facade.go`.

### 0.4 The seam between the halves

Mechanically built (`go/types`, every identifier use whose definition is in
one half and whose use is in the other):

R1b calls R1a (7):

```go
func facadePayloadHash(payload []byte) string
func facadePolicyBytes(path string) ([]byte, error)
func facadeProjection(projection reviewtransaction.Projection) reviewtransaction.Projection
func facadeSelectedLenses(assessment reviewtransaction.RiskAssessment, focus string) ([]string, error)
func reviewStartEmptyCandidateScope(snapshot reviewtransaction.Snapshot) bool
func validateReviewTransitionSelectorFlagCounts(args []string, operation string) error
var errReviewTargetedValidationInconclusive error
```

| Identifier | Used by (R1b) | Semantics R1b relies on |
|---|---|---|
| `facadePayloadHash` | `RunReviewRecover` | `sha256:` + lower-case hex SHA-256 of the bytes (2.12); the frozen policy hash |
| `facadePolicyBytes` | `RunReviewRecover` | blank path → the default policy text; else the file bytes, or `read facade review policy: %w` (2.13) |
| `facadeProjection` | `RunReviewRecover`, `reviewFreshAtomicTargetStatus` | empty projection → `workspace`, anything else unchanged |
| `facadeSelectedLenses` | `RunReviewRecover` | exactly `reviewtransaction.SelectReviewLenses(assessment, focus)` |
| `reviewStartEmptyCandidateScope` | `reviewFreshStatusPreflight` | true when the snapshot has no paths and its kind is current-changes or base-diff |
| `validateReviewTransitionSelectorFlagCounts` | `RunReviewRecover` (operation `review.recover`) | the selector repetition check of 2.6, run before any flag parsing |
| `errReviewTargetedValidationInconclusive` | `runReviewStatus` | sentinel matched with `errors.Is` on a captured targeted validator read |

R1a calls R1b (3), from the dispatch tables (2.4):

```go
func runReviewStatus(ctx context.Context, args []string, stdout io.Writer) error // from runReviewCommandContext, verb "status"
func RunReviewRecover(args []string, stdout io.Writer) error                    // from runReviewCommand, verb "recover"
func RunReviewInvalidate(args []string, stdout io.Writer) error                 // from runReviewCommand, verb "invalidate"
```

Each receives the arguments after the verb and the stdout it was given. No
type, constant or variable crosses from R1b into R1a.

## 1. Purpose

R1a is the entry point of every `lsh review <verb>` invocation that
`internal/app` hands to `RunReview` (it pre-dispatches `review mode` and
`review consent` itself and never calls this unit for them).

| Surface | Entry points | What it does |
|---|---|---|
| routing | `RunReview` | prints the root usage, chooses the plain, collect-capture or negotiated route, emits failure envelopes |
| negotiated runner | `reviewFacadeCommandRunner`, `reviewFacadeOperationTimeout`, `reviewFacadeOperationDeadline` | runs the verb in a goroutine under a deadline and buffers its output |
| dispatch | `runReviewCommandContext`, `runReviewCommand` | the two verb switches |
| review start | `runReviewFacadeStart` and its helpers | freezes the candidate, asks consent, creates or replays the compact authority |
| review validate | `runReviewFacadeValidateNonDeciding`, `runNonDecidingReviewGate` | checks gate syntax and reports the non-deciding repository-policy disposition |
| result conversion | `facadeReviewerResult`, `facadeValidationResult`, `facadeRefuterResult`, `prepareCompactReviewerResults`, `compactReviewInputFromView` | the provider wire shapes of reviewer, validator and refuter results and their native forms |
| authority lookup | `discoverCompactFacadeReview` | finds the one compact lineage a capture command acts on |
| hashing and input | `facadePayloadHash`, `facadeValueHash`, `readFacadeBytes`, `facadePolicyBytes` | the payload hashes and the file or stdin readers |
| typed errors | `ReviewReceiptDiscoveryError`, `reviewStartContextError`, `reviewCompactFacadeLineageAbsentError` | carried to unit R4's failure classifier |

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | `WithGitIdentityMemo`, `WithStatusPhaseTimings`, `NewStatusPhaseTimings`, `StatusPhaseTimings` (`Snapshot().FormatSummary()`); `PrepareReviewRepositoryRoot`; `SnapshotBuilder` (`Build`, `FrozenCandidateContext`, `HasDirtyTrackedChanges`, `AssessSnapshotRisk`, `ValidateLiveSnapshot`, `ResolveRepositoryRoot`, `CandidateLocationSupportsCausality`); `Target`, `Snapshot`, `Projection*`, `Target*` kinds; `RiskAssessment`, `SelectReviewLenses`, `SelectAgentReviewLenses`, `FindingIDPrefixForLens`, the four `Lens*` names; compact store and state (`CompactAuthoritativeStore`, `CompactAuthorityLeaves`, `CompactStore`, `CompactRecord`, `CompactState` methods `CompleteReview`, `CloseCleanReviewOnLastEvent`, `FreezeRequestContext`, `FreezeAgentEscalation`), `CompactAtomicStartRequest` (`AdoptFrozenLensSelection`), `CommitApprovedCompactAcknowledgement`, `CorrectionBudget`, `CompactTraceOutcome`, `DeriveReviewRepositoryContextHandle`, `ReviewRepositoryContextBinding`, `ReviewRepositoryContextCapability`; `GitOutputLimitError`; `ValidationCheckInconclusive`, `ValidationInspection`, `ArtifactInspection`, `Regression`, `FollowUp`, `ScopedValidationResult`, `ValidationCheck`, `Transaction`, `TargetedValidationRequest`, `LensResult`, `Finding`, `FindingEvidence`, `EvidenceResult`, `EvidenceOutcome`, `EvidenceClass`, `CausalDisposition` and the `Causal*` values, `CanonicalCompactLensResult`, `CompactReviewInput`, `CompactReviewView`; `GateKind`, `GateInvalidated`, `GateContext`, `RDDDeliveryDisabledUnmanaged`, `RDDDeliveryUnmanaged`, `State*`, `RiskLevel` |
| `internal/model` | `AgentID` |
| standard library | `bytes`, `context`, `crypto/sha256`, `encoding/hex`, `encoding/json`, `errors`, `flag`, `fmt`, `io`, `os`, `strings`, `time` |

R1b additionally uses `slices` and `internal/reviewerprovider`; whichever file
imports them is free to.

### 1.1 Flags, usage and help

Both verbs build their flag set with unit R8's `newReviewFlagSet(name,
stdout, details)` and parse with `parseReviewFlags`, so the usage layout, the
`-h`/`--help` handling (usage on stdout, `nil`), unknown flags (usage plus a
`reviewPreflightError`) and the detached boolean rule are R8's
(`docs/specs/go/cli-r8.md` §2.1). After a successful parse each verb returns
`nil` when `reviewHelpRequested(args)` is true, and refuses any positional
argument (2.5, 2.9). The flag usage strings below are exact; the
contract test pins the whole printed usage of both verbs
(`contractR1StartUsage`, `contractR1ValidateUsage`).

**review start**: details line `Freeze live Git scope and derive the bounded
review tier, lenses, and correction budget.` Flags, in declaration order
(string unless stated; empty default unless stated):

| Flag | Type, default | Usage text |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--contract` | | `optional negotiated review integration contract` |
| `--agent` | | `generated active runtime identity for negotiated lifecycle routing` |
| `--target` | | `exact frozen target identity for negotiated START` |
| `--target-evidence` | | `self-describing negotiated candidate evidence (v1:kind:projection:base_tree:candidate_tree:paths_digest) bound to --target, so a stale refusal names the truthful cause (#4494)` |
| `--lineage` | | `optional explicit review lineage identifier` |
| `--policy` | | `optional review policy file; the native bounded policy is used by default` |
| `--request-context` | | ``optional file with the verbatim request or feature specs this candidate was built for, plus an optional `## Verify` section with per-spec verdicts and probes; frozen with the review and shown to every lens`` |
| `--escalate-item` | | `raise the risk to high by citing one high-risk item (1-6), exactly like review assess; never lowers a tier and is frozen with the review` |
| `--escalate-reason` | | `one-line reason for --escalate-item` |
| `--lenses` | | `comma-separated 4R lenses the agent selected for what it touched and how (risk, resilience, readability, reliability); replaces --focus and is frozen with the authority` |
| `--lenses-reason` | | `one-line reason for --lenses` |
| `--focus` | `reliability` | `dominant standard-risk focus: risk, resilience, readability, or reliability; large pure documentation always uses readability` |
| `--base-ref` | | `optional base revision for immutable base-to-HEAD review` |
| `--projection` | `workspace` | `candidate projection: workspace or staged; staged base-diff records post-commit delivery provenance` |
| `--committed-only` | bool, `false` | `acknowledge that --base-ref excludes dirty tracked changes` |
| `--workspace-overlay` | bool, `false` | `include branch commits and the live workspace over --base-ref` |
| `--trace` | | `optional diagnostic operation metadata trace path` |
| `--consent` | | `negotiated consent declaration: relay to receive the typed blocking consent question, granted, granted-session (review and allow this Claude Code session) or declined to answer it for the exact frozen candidate` |
| `--locale` | | `optional consent-envelope locale: en or es` |
| `--untracked-scope` | `reviewSingleValueFlag` (R3) | `explicit untracked scope: exclude or select` |
| `--intended-untracked` | `reviewRepeatedPathFlag` (R3), repeatable | `repo-relative untracked path to include; repeat for each path` |
| `--expected-untracked-inventory` | `reviewSingleValueFlag` | `sha256 inventory digest from review status` |

Keep exactly these names, in this order. Unit R4's
`ReviewOperationFlagSurface("start")` and the named-continuation guard read
the live flag set through `--help`, so adding, dropping or renaming a flag
changes what they see.

**review validate**: details line `Validate delivery-gate syntax and report
the repository policy that governs delivery.` All string flags:

| Flag | Default | Usage text |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--contract` | | `optional negotiated review integration contract` |
| `--lineage` | | `accepted historical lineage selector; gates do not read authority` |
| `--gate` | | `lifecycle gate: post-apply, pre-commit, pre-push, pre-pr, or release` |
| `--base-ref` | | `accepted historical pre-pr publication base` |
| `--pre-pr-ci-attestation` | | `accepted historical pre-pr CI attestation` |
| `--policy` | | `accepted historical policy artifact` |
| `--release-configuration` | | `accepted historical release configuration artifact` |
| `--release-generated` | | `accepted historical generated artifact manifest` |
| `--release-provenance` | | `accepted historical release provenance artifact` |
| `--release-publication-boundary` | | `accepted historical sealed publication boundary artifact` |
| `--release-evidence-freshness` | | `accepted historical current release evidence artifact` |

Only `--cwd`, `--contract` and `--gate` are read; the other nine are parsed
and ignored.

**Root usage.** `RunReview` with no arguments, or with a first argument of
`help`, `-h` or `--help` (whatever follows), writes this single line plus
`\n` to stdout and returns `nil` (pinned as `contractR1RootUsage`):

```text
Usage: lsh review <acknowledge-approved|capture-result|capture-correction-plan|capture-refuter|capture-unachievable|capture-validation|lens-context|capabilities|assess|start|validate|status|run|repair|invalidate|abandon|recover|reclaim|store-reset|inspect-authority|inspect-candidate|reopen-results|schema> [flags]
```

followed by a blank line and one paragraph: ``Ordinary review facade;
repository scope, authority, canonical artifacts, and lifecycle transitions
are derived by Go. Provider transports relay opaque bytes only; Go
materializes, admits, captures, and closes review on its final causal event.
Generic review recover remains unchanged. Use review repair --preflight to
inspect damaged authority and its leaf disposition plan. Manage the
remembered 'Review and allow this session' consent answer with review consent
<status|revoke>.`` (the whole text is one `Fprintln` of one string containing
the `\n\n` between usage and paragraph).

### 1.2 JSON outputs

All documents go through unit R8's `encodeReviewJSON` (two-space indent,
trailing `\n`) unless they go through R4's `encodeReviewIntegrationOperation`.
`?` marks `omitempty`.

| Output | Field order |
|---|---|
| `ReviewFacadeStartResult` (plain START result) | `operation, action, lenses_required, lineage_id, state, risk_level, selected_lenses, lens_bindings, projection, target_mode?, target_identity?, base_tree?, candidate_tree?, changed_files, changed_lines, correction_budget, risk_evidence?, hint?, consent?, acknowledgement?, trace?` |
| `ReviewFacadeLensBinding` | `lens, order, finding_id_prefix` |
| `ReviewTraceOutcome` | `requested_path?, persisted, error_class?, committed_revision?, event_identity?, retry?` |
| `reviewUnmanagedGateResult` (validate) | `schema, result, allowed, action, reason, context{gate}, delivery` |
| `facadeFinding` (provider wire) | `id?, lens?, location?, severity?, claim?, proof_refs?, evidence_class?, causal_disposition?` |
| `facadeReviewerResult` (provider wire) | `subject_hash, inspection, lens?, findings, evidence` |
| `facadeValidationCheck` (provider wire) | `passed, evidence, regressions?, inspection?` |
| `facadeValidationResult` (provider wire) | `targeted_validation_request_hash, correction_target_identity, original_criteria, correction_regression, follow_ups` |
| `facadeRefuterResult` (provider wire) | `refuter_request_hash?, results` |
| `facadeRefuterOutcome` (provider wire) | `finding_id, outcome, proof_refs` |

Field types: `state` is `reviewtransaction.State`, `risk_level`
`RiskLevel`, `projection` `Projection`, `target_mode` `TargetKind`,
`acknowledgement` `*ReviewTransitionExecution` (R3), `trace`
`*ReviewTraceOutcome`, `inspection` `ArtifactInspection` (reviewer) or
`*ValidationInspection` (validator check), `regressions` `[]Regression`,
`follow_ups` `[]FollowUp`, `outcome` `EvidenceOutcome`, `evidence_class`
`EvidenceClass`, `causal_disposition` `CausalDisposition`.

The negotiated START, consent question and STATUS documents are built by
other units (R2 `newReviewIntegrationStartResult`, R5
`newReviewIntegrationConsentResult`); this unit only encodes them.

## 2. Behavior

### 2.1 `RunReview(args, stdout)` routing

1. Root usage (1.1).
2. `operation, negotiated, failure := reviewIntegrationFailureRoute(args)`
   (R4 §2.3). A non-nil `failure` (a bad `--contract`) is emitted with
   `emitReviewIntegrationFailure`; an emit error is returned as is; otherwise
   the result is `newReviewIntegrationFailureError(*failure, nil)` (no cause,
   no decorations).
3. **Not negotiated**:
   - when `reviewCollectCaptureOperationByCommand(args[0])` finds a collect
     row: return `runReviewCollectCaptureCommand(row.Operation, args, stdout)`
     (2.3);
   - otherwise run `runReviewCommandContext(WithGitIdentityMemo(Background), args, stdout)`
     directly (no deadline, output unbuffered). A non-nil error is returned
     through `reviewAppendUnexpectedFaultDefectClause(Background, operation,
     args[1:], err)` (R4 §2.13): unchanged when `operation` is empty (every
     verb without a negotiated row) or the classification is not residue;
     otherwise with the defect report clause appended.
4. **Negotiated** (the verb has a negotiated row and either carries a usable
   `--contract` or is `capabilities`): the goroutine route of 2.2.

### 2.2 The negotiated runner goroutine

1. `ctx, cancel := context.WithTimeout(Background, reviewFacadeOperationDeadline(operation, args[1:]))`;
   `cancel` is deferred to the return of `RunReview`. The context is then
   wrapped with `WithGitIdentityMemo`.
2. When the operation is `review.status` and R2's
   `reviewStatusPhaseTimingsEnabled(args[1:])` is true, a fresh
   `NewStatusPhaseTimings()` is attached with `WithStatusPhaseTimings`.
3. `joinOnTimeout` = the row's `JoinOnTimeout` and
   `reviewIntegrationOperationMutates(row, args[1:])` (R4 §2.2; only
   `repair` without `--preflight=true` today).
4. Output goes to a private `bytes.Buffer`; a result channel of capacity
   **1** is created; one goroutine runs
   `reviewFacadeCommandRunner(ctx, args, &buffer)` — the runner is read once,
   before the goroutine starts, and receives the **whole** argument list
   including the verb — and sends its error on the channel.
5. `select`:
   - the runner's result arrives: `runErr` is that error; when it is `nil`,
     `runErr = ctx.Err()` (so a success observed after the deadline is a
     timeout);
   - the context is done first: with `joinOnTimeout`, wait for the runner's
     result (unbounded) and use it, again replacing `nil` with `ctx.Err()`;
     without it, `runErr = ctx.Err()` and the runner is **abandoned**.
6. Phase timings, when attached, are emitted with R2's
   `emitReviewStatusPhaseTimings` whatever the outcome.
7. `runErr == nil`: copy the buffer to stdout and return the copy error.
8. Otherwise, with timings attached, `runErr` becomes
   `fmt.Errorf("%w (%s)", runErr, timings.Snapshot().FormatSummary())`.
   `failure := newReviewIntegrationFailure(operation, args[1:], runErr)`;
   the defect clause is computed **before** emitting
   (`reviewUnexpectedFaultDefectReportClause(ctx, operation, args[1:], failure)`,
   with the already-expired context), then the envelope is emitted (an emit
   error is returned as is, the buffer is discarded), and the result is
   `newReviewIntegrationFailureError(failure, runErr)` with
   `defectReportClause` set to the clause.

**Lifetime.** The goroutine lives until the runner returns. Because the
channel is buffered, its single send never blocks, so an abandoned runner
finishes on its own and is garbage; nothing waits for it and nothing reads
its buffer. Nothing is explicitly closed: the channel is never closed, and
the only cancellation is the deadline plus the deferred `cancel()` when
`RunReview` returns. An abandoned runner keeps writing into a buffer no one
reads (no data race: `RunReview` reads the buffer only on success).

`reviewFacadeOperationDeadline(operation, _)`: `reviewFacadeStartOperationTimeout`
(120 s) for exactly `review.start`, otherwise the **current value** of the
variable `reviewFacadeOperationTimeout` (25 s by default; tests reassign it).
The argument list is ignored. `reviewFacadeCommandRunner` defaults to
`runReviewCommandContext` and is reassigned by tests.

### 2.3 The collect-capture route

`runReviewCollectCaptureCommand(operation, args, stdout)` serves
`capture-result`, `capture-correction-plan`, `capture-refuter`,
`capture-unachievable` and `capture-validation` whatever their flags:

1. Run `runReviewCommand(args, &buffer)` (no context, no deadline).
2. Success: copy the buffer to stdout, return the copy error.
3. Refusal: the buffer (which may hold flag usage prose) is discarded;
   `failure := newReviewIntegrationFailure(operation, args[1:], runErr)`; the
   clause is computed with `Background` before emitting; the envelope is
   emitted on stdout; the typed error gets `defectReportClause` = clause and
   `operatorMessage` = `runErr.Error()` (so `Error()` reads
   `<native text> [<code>]<clause>`, R4 §2.8).
4. An emit error does not replace the refusal: the result is
   `errors.Join(typedFailure, emitErr)`; otherwise `typedFailure`.

### 2.4 Dispatch

Both switches switch on `args[0]` with string-literal case labels (a source
scan requires that shape, 4.5).

`runReviewCommandContext(ctx, args, stdout)`:

| Verb | Call (arguments after the verb) |
|---|---|
| `start` | `runReviewFacadeStart(ctx, …)` |
| `status` | `runReviewStatus(ctx, …)` (R1b) |
| `repair` | `runReviewRepair(ctx, …)` (R8) |
| `validate` | `runReviewFacadeValidateNonDeciding(ctx, …)` |
| anything else | `runReviewCommand(args, stdout)` |

`runReviewCommand(args, stdout)`:

| Verb | Call |
|---|---|
| `assess` | `RunReviewAssess` (R3) |
| `capture-result` | `RunReviewCaptureResult` (R6) |
| `capture-correction-plan` | `RunReviewCaptureCorrectionPlan` (R7) |
| `capture-refuter` | `RunReviewCaptureRefuter` (R6) |
| `capture-validation` | `RunReviewCaptureValidation` (R6) |
| `capture-unachievable` | `RunReviewCaptureUnachievable` (R7) |
| `acknowledge-approved` | `RunReviewAcknowledgeApproved` (R7) |
| `run` | `RunReviewRun` (R9) |
| `inspect-candidate` | `RunReviewInspectCandidate` (R8) |
| `lens-context` | `RunReviewLensContext` (R7) |
| `capabilities` | `RunReviewCapabilities` (R9) |
| `invalidate` | `RunReviewInvalidate` (R1b) |
| `abandon` | `RunReviewAbandon` (R8) |
| `recover` | `RunReviewRecover` (R1b) |
| `reclaim` | `RunReviewReclaim` (R8) |
| `store-reset` | `RunReviewStoreReset` (R8) |
| `inspect-authority` | `RunReviewInspectAuthority` (R8) |
| `reopen-results` | `RunReviewReopenResults` (R8) |
| `schema` | `RunReviewSchema` (R8) |
| `stop-hook` | `RunReviewStopHook` (R9) |
| anything else | `fmt.Errorf("unknown review command %q", args[0])` |

Each verb receives `args[1:]`. No verb appears in both switches.

### 2.5 `runReviewFacadeStart(ctx, args, stdout)`

Order matters: every refusal before step 10 happens before the repository is
touched.

1. Flag set (1.1), parse, help. A positional argument:
   `reviewPreflightError("unexpected review start argument %q")`.
2. `negotiated, err := reviewIntegrationNegotiation(flags, contract)` (R4); an
   error is returned unchanged.
3. Transport admission: when R4's `reviewRuntimeAgentCount(args)` is exactly
   1, `authorizeReviewTransportCapability(agent)`; an error becomes
   `reviewPreflightRefusal(reviewTransportCapabilityUnsupportedReason, err)`.
   With two or more `--agent` this step is skipped.
4. When negotiated and any `--agent` was given: a count other than 1 refuses
   with `reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason,
   errors.New("negotiated START requires exactly one generated runtime identity"))`
   (by-design marker); otherwise `reviewRuntimeWithImmutableTransport(agent)`
   gives the start runtime, or the same refusal reason with its error. Without
   negotiation the start runtime stays empty.
5. `validateReviewStartBinding(args, negotiated, target, projection, baseRef,
   lineage, committedOnly, workspaceOverlay, consent, locale,
   trimmed targetEvidence)` (2.6); error → `reviewPreflightError`.
6. R3's `reviewRequestContextContent(requestContextSource)`,
   `parseReviewStartEscalation(args, item, reason)`,
   `parseReviewStartLensSelection(args, lenses, lensesReason)`, in that
   order; each error → `reviewPreflightError`.
7. Consent mode = R5's `reviewStartConsentMode(trimmed consent)`; locale =
   `normalizeReviewConsentLocale(locale)`, error → `reviewPreflightError`.
8. `root := PrepareReviewRepositoryRoot(ctx, cwd)` (this initializes Git for
   a genuinely unversioned directory); error →
   `resolve review repository root: %w`.
9. Projection = trimmed `--projection`; anything but `workspace` or `staged`:
   `fmt.Errorf("unsupported review projection %q", <untrimmed flag value>)`.
10. `--workspace-overlay` with a blank `--base-ref`, with `--committed-only`
    or with a non-workspace projection:
    `--workspace-overlay requires --base-ref with workspace projection and is incompatible with --committed-only`.
11. A non-blank `--base-ref` without the overlay: `HasDirtyTrackedChanges`
    (error → `detect dirty tracked changes for committed review: %w`); dirty
    and not `--committed-only`:
    `review start with --base-ref omits dirty tracked changes; rerun with --committed-only to acknowledge committed-only review scope`.
12. Intended untracked scope (R3): staged projection with any declaration →
    ``reviewPreflightError("staged projection does not accept intended-untracked selection; remove those flags and rerun `lsh review start --projection staged`")``;
    workspace → `reviewIntendedUntrackedScopeForTarget` (error →
    `reviewPreflightError`), and a scope that `NeedsSelection` →
    `reviewPreflightError(reviewIntendedUntrackedSelectionRequired(scope))`.
    Staged keeps an empty, non-nil intended list.
13. Target: current-changes with the projection and the intended paths; a
    non-blank base ref makes it base-diff with the trimmed ref; the overlay
    flag then makes it base-workspace-overlay (same base ref).
14. Snapshot = `reviewFacadeBuildStartSnapshot(ctx, SnapshotBuilder{Repo: root}, target)`
    (a variable defaulting to `builder.Build`); any error →
    `&reviewStartContextError{Cause: err}` (no lineage, not selected).
15. Negotiated and `snapshot.Identity != --target` (untrimmed):
    return R5's `reviewNegotiatedStaleTargetRefusal(target, trimmed evidence, snapshot, consentMode, root)`.
16. `reviewStartEmptyCandidateScope(snapshot)` →
    `reviewPreflightRefusal(reviewPreflightEmptyCandidateReason, errors.New(reviewStartEmptyCandidateHint))`
    on both routes.
17. `AssessSnapshotRisk` (error → `classify facade review target: %w`), then
    R3's `escalateReviewStartAssessment(assessment, escalation)`.
18. Lenses = `facadeSelectedLenses(assessment, focus)`. With a lens selection
    they are replaced by `SelectAgentReviewLenses(assessment, selection.Lenses)`;
    that error → `reviewPreflightError(fmt.Errorf("%w; omit --lenses for a candidate without review lenses, or %s", err, reviewLensSelectionRerun))`.
    Without a selection, a focus selection error is returned unchanged.
19. **Direct-route refusal**: not negotiated, target kind not current-changes,
    and at least one lens →
    `reviewPreflightRefusal(reviewPreflightDirectRouteUncompletableReason, …)`
    with the text ``review start without --contract cannot produce a completable review because its <n> selected lens(es) require repository_context, which only the negotiated contract form publishes; rerun with `lsh review start <rest>` instead``
    where `<rest>` is `reviewNegotiatedStartCommand(snapshot, agent)` with the
    leading `lsh review start ` removed.
20. A `prepare` closure (called by the consent gate, at most when START
    proceeds) builds the atomic request:
    - R2's `prepareReviewFacadeCompactAtomicStartFor(ctx, root, trimmed lineage, trimmed policy, target, snapshot, assessment, assessment.ChangedLines, lenses, reviewLensSelectionReason(selection), startRuntime)`;
      error → `reviewPreflightError("prepare compact atomic facade review: %w")`;
    - a non-empty request context: `request.State.FreezeRequestContext`
      (error → `reviewPreflightError("freeze review request context: %w")`),
      then `request.Binding.RequestContextHash = request.State.RequestContextHash`;
    - an escalation: `FreezeAgentEscalation` (error →
      `reviewPreflightError("freeze review agent escalation: %w")`), then the
      binding gets a pointer to a copy of the escalation;
    - `request.Binding.LensSelectionReason = request.State.LensSelectionReason`;
    - with a non-blank `--lineage`: when `discoverCompactFacadeReview(ctx, root, lineage, false)`
      succeeds, `request.AdoptFrozenLensSelection(record)`; a failure is
      ignored;
    - `request.TracePath` = trimmed `--trace`;
    - R7's `reviewLensContextCompactAtomicStartBudgetRefusal(ctx, root, request)`;
      its error is returned unchanged.
21. `request, err := authorizeReviewStart(ctx, root, assessment, consentMode, negotiated, agent, prepare)` (R5). On error:
    - `errors.Is(err, errReviewConsentQuestionRequired)`: encode
      `newReviewIntegrationConsentResult(snapshot, assessment, followUp, agent, locale)`
      where `followUp` = `reviewConsentFollowUpBase(cwd (untrimmed), snapshot.Identity, formatReviewTargetEvidence(snapshot), projection, trimmed lineage, trimmed base ref, trimmed policy, trimmed focus, trimmed trace, committedOnly, workspaceOverlay, contract, agent, trimmed locale, scope)`
      + `reviewRequestContextFollowUpArgument(trimmed request-context source)`
      + `reviewEscalationFollowUpArguments(escalation)`
      + `reviewLensSelectionFollowUpArguments(selection)`; a builder error is
      returned; nothing was persisted.
    - `errors.Is(err, errReviewDeclinedForCandidate)`: negotiated with a
      consent mode other than `declined` → return `err`; otherwise encode
      `reviewFacadeStartDeclinedResult(snapshot, assessment)`.
    - anything else: returned unchanged.
22. Negotiated with at least one bound lens
    (`request.Binding.SelectedLenses`): `renderReviewStartFrozenCandidateContext(ctx, builder, snapshot)`
    (a variable defaulting to `builder.FrozenCandidateContext`); error →
    `&reviewStartContextError{LineageID: request.Binding.LineageID, Cause: err}`.
23. `ValidateLiveSnapshot(ctx, snapshot)`; error →
    `reviewPreflightRefusal(reviewPreflightStaleTargetReason, fmt.Errorf("frozen review target changed before authority creation; refresh it with `+"`"+`lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition`+"`"+`: %w", err))`.
24. `started := runReviewFacadeCompactAtomicStart(ctx, root, request)` (R2;
    the literal call text `runReviewFacadeCompactAtomicStart(ctx, root, request)`
    must appear in this function, 4.5); error →
    `start compact atomic facade review: %w`.
25. **Zero lenses** (the record froze none): on a copy of the state,
    `CompleteReview(CompactReviewInput{})` (error → `close zero-lens review: %w`),
    `CloseCleanReviewOnLastEvent()` (`approve zero-lens review: %w`); open
    `CompactAuthoritativeStore(ctx, root, lineage)`
    (`resolve zero-lens review authority: %w`), set its `TracePath` to the
    trimmed `--trace`, and
    `CommitApprovedCompactAcknowledgement(ctx, store, record.Revision, "review/complete-review", state)`
    (`commit zero-lens review acknowledgement: %w`). The result is
    `reviewFacadeStartResultFor("closed", false, state)` with
    `Acknowledgement = reviewApprovedAcknowledgementTransition(root, ack)` (R7),
    `RiskEvidence = reviewConsentRiskEvidence(assessment)` (R5) and
    `Trace = reviewTraceOutcomeResult(store.TracePath, ack.TraceOutcome)`.
    Plain route: encode it. Negotiated: encode
    `newReviewIntegrationStartResult(result, assessment, snapshot.Kind, nil, nil, nil)`
    (its error returned unchanged).
26. **Reviewed START**: `reviewFacadeStartResultFor("created", lenses > 0, state)`;
    when `started.Replayed` the action becomes `replayed`; risk evidence as
    above; `Trace = reviewTraceOutcomeResult(request.TracePath, started.TraceOutcome)`.
    Plain route: encode it. Negotiated:
    - `DeriveReviewRepositoryContextHandle(ctx, root, {LineageID, TargetIdentity: snapshot.Identity, Revision: state.CapturePhaseRevision})`;
      error → `&reviewStartContextError{AuthoritySelected: true, LineageID, StoreRevision: record.Revision, Cause}`;
    - a `ReviewRepositoryContextReference{Capability: ReviewRepositoryContextCapability, Handle, Revision: CapturePhaseRevision, TargetIdentity: snapshot.Identity}`;
    - `reviewStartStatusContinuation(state, CapturePhaseRevision, model.AgentID(trimmed agent), handle)` (R3);
    - `newReviewIntegrationStartResult(result, assessment, snapshot.Kind, frozenContext, reference, continuation)`;
      error → the same selected `reviewStartContextError`; else encode.

### 2.6 START binding validation and argument counting

`reviewStartBindingFlagCounts(args)` walks the arguments like R4's safe
argument walk, against R4's `reviewIntegrationOperationFlagShape("review.start")`:
stop at `--`, an empty argument, `-` or the first non-dash argument; strip one
or two dashes; split at the first `=`; skip a name not in the shape; count
the name when it is one of `contract, agent, target, projection, lineage,
base-ref, committed-only, workspace-overlay, consent, locale,
request-context, escalate-item, escalate-reason, lenses, lenses-reason`; for
a non-bool name without `=`, skip the next argument. `target-evidence`,
`cwd`, `policy`, `focus`, `trace` and the untracked flags are never counted
(6.4).

`validateReviewStartBinding(args, negotiated, target, projection, baseRef,
lineage, committedOnly, workspaceOverlay, consent, locale, targetEvidence)`,
first failure wins:

1. Repeats, both routes (each with a by-design marker): `request-context`,
   `escalate-item`, `escalate-reason`, `lenses`, `lenses-reason` more than
   once → `review start repeats --<name>`.
2. Consent mode not one of none, `relay`, `granted`, `granted-session`,
   `declined` → `reviewStartConsentValueReason`.
3. Not negotiated: any `agent` → `review start --agent requires a negotiated --contract`
   (by-design marker); any `target` → `reviewStartTargetRequiresContractReason`;
   any `consent` → `reviewStartConsentRequiresContractReason`; any `locale` →
   `review start --locale requires a negotiated --contract` (by-design
   marker); any `target-evidence` →
   `review start --target-evidence requires a negotiated --contract and --target`
   (unreachable, 6.4); then accept.
4. Negotiated: any of `contract, agent, target, target-evidence, projection,
   lineage, base-ref, committed-only, workspace-overlay, consent, locale`
   counted more than once → `review start repeats --<name>`
   (`target-evidence` unreachable).
5. A non-empty target evidence: blank target →
   `review start --target-evidence requires --target`; R5's
   `parseReviewTargetEvidenceToken` error returned unchanged; a token whose
   `identity()` differs from the trimmed target →
   `review start --target-evidence does not hash to --target; the token and the identity come from different negotiations`.
6. `normalizeReviewConsentLocale(locale)` error returned unchanged.
7. Counts of `contract`, `target`, `projection` not all exactly 1 →
   `negotiated review start requires exactly one --contract, --target, and --projection`.
8. Target not `sha256:` + 64 hex (`validReviewCapabilitySHA256`, R9) →
   `negotiated review start requires an exact sha256 --target`.
9. Projection (untrimmed) not `workspace`/`staged` →
   `negotiated review start requires an exact supported --projection`.
10. One `lineage` that fails `validReviewIntegrationLineage` →
    `negotiated review start lineage is not canonical`.
11. Base selectors (base ref trimmed):
    - overlay: requires exactly one `workspace-overlay`, exactly one
      `base-ref`, a non-blank base and no `committed-only`, else
      `negotiated workspace-overlay START requires exactly --base-ref and --workspace-overlay`;
    - a base ref: exactly one `base-ref`, exactly one `committed-only` whose
      value is true, no `workspace-overlay`, else
      `negotiated base-diff START requires exactly --base-ref and --committed-only`;
    - neither: any `base-ref`, `committed-only` or `workspace-overlay` →
      `negotiated current-changes START contains a partial base selector`.

`validateReviewTransitionSelectorFlagCounts(args, operation)` (used by
validate here and by recover in R1b) walks like the counter above against a
shape: R4's `reviewIntegrationOperationFlagShape(operation)` with selectors
`[base-ref]`; for exactly `review.recover` a fixed shape instead (value flags
`cwd, predecessor-lineage, expected-predecessor-revision, successor-lineage,
disposition, reason, actor, projection, maintainer-authorization, policy,
focus, base-ref, untracked-scope, intended-untracked,
intended-untracked-selection, expected-untracked-inventory`; bool flags
`committed-only, workspace-overlay, release-scope, h, help`) with selectors
`[base-ref, committed-only, projection, workspace-overlay]`. Unknown names
are skipped without consuming a value. The first selector (in that list
order) counted more than once gives
`fmt.Errorf("review %s repeats --%s", <operation without "review.">, name)`;
otherwise `nil`. It runs before the flag set parses, so it beats every other
refusal of the verb.

### 2.7 Printed START commands

`reviewNegotiatedStartCommand(snapshot, runtimeAgent)`:
`lsh review start --contract lsh.review-integration/v2`, then
` --agent <trimmed agent>` when non-blank, then
` --target <identity> --target-evidence <formatReviewTargetEvidence(snapshot)> --projection <facadeProjection(snapshot.Projection)>`,
then for base-diff ` --base-ref <BaseTree> --committed-only`, for overlay
` --base-ref <BaseTree> --workspace-overlay`, and always ` --consent relay`.
No value is shell-quoted. The runtime is always the caller's own, never a
literal identity.

`reviewConsentFollowUpBase(cwd, target, evidence, projection, lineage,
baseRef, policy, focus, trace, committedOnly, workspaceOverlay, contract,
runtimeAgent, locale, intendedScope)` joins with single spaces:
`lsh review start`, `--contract <contract>`, `--cwd <shell word of cwd>`,
`--target <target>`, then each only when set: `--target-evidence <evidence>`,
`--projection <projection>` (always), `--agent <agent>`, `--lineage
<lineage>`, `--base-ref <baseRef>`, `--committed-only`, `--workspace-overlay`,
`--policy <shell word>`, `--focus <focus>` (only when non-empty and not
`reliability`), `--trace <shell word>`, `--locale <locale>`, and for each R3
`reviewStartIntendedUntrackedArguments(scope)` entry the shell word of
`--<Name>=<Value>`. Shell words come from R3's `reviewTransitionShellWord`.

### 2.8 START result helpers

- `facadeProjection(p)`: `workspace` when `p` is empty, else `p`.
- `facadeLensBindings(lenses)`: a non-nil slice, one binding per lens with
  its zero-based index as `Order` and
  `FindingIDPrefixForLens(lens)` as prefix.
- `reviewFacadeStartResultFor(action, lensesRequired, state)`: operation
  `review/start`; the action and flag given; lineage, state and risk level of
  the state; a copy of its selected lenses and their bindings; projection
  `facadeProjection(InitialSnapshot.Projection)`; changed files = number of
  initial snapshot paths; target identity = initial snapshot identity;
  changed lines = `OriginalChangedLines`; correction budget =
  `CorrectionBudget(OriginalChangedLines)` (its error ignored). Only an
  initial snapshot of kind base-workspace-overlay also sets `TargetMode`,
  `BaseTree` and `CandidateTree`.
- `reviewFacadeStartDeclinedResult(snapshot, assessment)`: operation
  `review/start`, action `declined`, empty non-nil lenses and bindings,
  projection defaulted, target identity, changed files = snapshot paths,
  changed lines and risk level from the assessment, risk evidence from
  `reviewConsentRiskEvidence`, consent `declined_this_candidate`; lineage,
  state and budget stay zero.
- `reviewTraceOutcomeResult(path, outcome)`: `nil` for a nil outcome;
  otherwise requested path = `facadePayloadHash([]byte(path))` (never the
  raw path), persisted, error class, committed revision = `outcome.Revision`,
  event identity = `outcome.Identity()`, and retry =
  `reviewTraceRetryGuidance` only when not persisted.
- `reviewStartEmptyCandidateScope(snapshot)`: no paths and kind
  current-changes or base-diff (an overlay is never empty here).

`Hint` is declared but never set by production code (6.6).

### 2.9 review validate (non-deciding gate)

`runReviewFacadeValidateNonDeciding(ctx, args, stdout)`:

1. `validateReviewTransitionSelectorFlagCounts(args, "review.validate")`
   (a repeated `--base-ref` → `review validate repeats --base-ref`, plain
   error).
2. Flag set, parse, help; a positional →
   `reviewPreflightError("unexpected review validate argument %q")`.
3. `reviewIntegrationNegotiation` (error unchanged).
4. A blank gate or one `validReviewIntegrationGate` rejects (case-sensitive) →
   `reviewPreflightError(fmt.Errorf("review validate requires --gate: one of %s", strings.Join(reviewIntegrationGateNames(), ", ")))`,
   i.e. `… one of post-apply, pre-commit, pre-push, pre-pr, release`.
5. `runNonDecidingReviewGate(ctx, cwd, gate, negotiated, stdout)`:
   `SnapshotBuilder{Repo: cwd}.ResolveRepositoryRoot` (error →
   `resolve review repository root: %w`), then R5's
   `reviewDrivenDevelopmentDisabled(ctx, root)` (error unchanged), then one
   of the two emitters. No authority, receipt, candidate or managed asset is
   read.

Both emitters build `reviewUnmanagedGateResult{Schema: ReviewValidateSchema
("lsh.review-gate-result/v1"), Result: "invalidated", Allowed: false, Action:
"repository-policy", Context: {Gate: gate}}` with:

| Emitter | Reason | Delivery |
|---|---|---|
| `emitDisabledUnmanagedDelivery` | `reviewDisabledUnmanagedReason` | `disabled/unmanaged` |
| `emitEnabledUnmanagedDelivery` | `reviewEnabledUnmanagedReason` | `unmanaged` |

and return `encodeReviewIntegrationOperation(stdout, negotiated,
ReviewIntegrationOperationValidate, result, result)` — the same identifier
twice (a source scan proves the "vacuous" classification from that, 4.5).
Plain: the bare document; negotiated: the `review.validate` operation
envelope, validated by R4. The command succeeds (exit 0) in both modes. The
output is a fixed function of the gate and the mode.

### 2.10 Reviewer, validator and refuter results

- `facadeReviewerResult.nativeLensResult()`: a `LensResult` with the
  result's `Lens` and `Evidence` (same slice), and one `Finding` per wire
  finding copying every field; `ProofRefs` is a copy (`nil` stays `nil`).
- `facadeRefuterResult.native()`: one `EvidenceResult` per outcome with the
  finding id, the outcome and `Proof` = proof refs joined with `"; "`;
  always a non-nil slice.
- `nativeFacadeReviewerLens(lens)`: `risk`/`review-risk`,
  `resilience`/`review-resilience`, `readability`/`review-readability`,
  `reliability`/`review-reliability` map to the `review-…` name (exact,
  case-sensitive); anything else → `unsupported reviewer lens %q`.
- `facadeSevere(severity)`: upper-cased and trimmed equals `BLOCKER` or
  `CRITICAL`.
- `facadeValidationResult.conclusive()`: for `original_criteria` then
  `correction_regression`, call
  `ValidationCheckInconclusive(check.Inspection, check.Evidence)`; its error
  → `fmt.Errorf("%s %w", name, err)`; inconclusive with a typed inspection →
  ``fmt.Errorf("%w: %s inspection.status reports the immutable candidate could not be inspected (%s), so no verdict was produced and the correction attempt was not consumed; restore validator access to the frozen trees and run the same targeted validation again", errReviewTargetedValidationInconclusive, name, inspection.Reason)``;
  inconclusive from evidence only →
  `fmt.Errorf("%w: %s evidence reports the immutable candidate could not be inspected and this check omits the typed inspection field, so no verdict was produced and the correction attempt was not consumed; restore validator access to the frozen trees, run the same targeted validation again, and emit inspection.status on this check", errReviewTargetedValidationInconclusive, name)`.
  `errReviewTargetedValidationInconclusive` = `targeted validation is inconclusive`
  (by-design marker).
- `facadeValidationResult.native(tx)` (reachable only from tests, 4.5):
  either check without evidence →
  `targeted validation requires original_criteria and correction_regression evidence`;
  then `conclusive()`; nil follow-ups become empty; result: ledger ids =
  `tx.FixFindingIDs` (same slice), empty fix-caused findings, the follow-ups,
  and two checks whose `EvidenceHash` is
  `facadeValueHash("original-criteria", check)` /
  `facadeValueHash("correction-regression", check)`, `FixDeltaHash` =
  `tx.FixDeltaHash`, `Passed` copied.
- `facadeValidationResult.compact(fixDeltaHash, findingIDs, request)`: the
  same evidence and conclusiveness checks; a failed regression check runs
  R6's `reviewProviderValidateFailedRegression(regressions)` (error
  unchanged); a request hash or correction target identity different from
  the request's →
  `targeted validation result does not bind the provider-owned correction request`
  (by-design marker). Then the evidence is R6's
  `reviewProviderTargetedValidatorEvidence(result)`, whose `CheckDigests()`
  give the two evidence hashes; result: a copy of `findingIDs`, empty
  fix-caused findings, the evidence's follow-ups, the request's hash and
  target identity, `fixDeltaHash` on both checks, and `Passed` from the
  evidence's checks.
- `compactReviewInputFromView(view)`: a copy of the lens results, a copy of
  the refuter outcomes, and the classifications in lens-result then finding
  order, keeping only findings that have an entry in
  `view.Classifications` (map entries for unknown findings are dropped).
- `prepareCompactReviewerResults(state, results, refuter, repository...)`:
  1. a result count different from the selected lens count →
     ``last-event closure requires all <n> original reviewer result(s); capture each missing one with `<reviewCaptureResultCommandName()>` (see `<reviewNextTransitionRefreshCommand>` for the exact lineage/target/lens/order bindings)``;
  2. per result `i` (1-based in messages): a non-empty `Lens` must map via
     `nativeFacadeReviewerLens` (error → `reviewer result %d: %w`) to the
     lens selected at that position, else
     `reviewer result %d lens %q does not match selected lens %q`; the native
     result's lens is set to the selected one; `CanonicalCompactLensResult`
     (error → `canonicalize reviewer result %d: %w`);
  3. with exactly one `facadeRepositoryEvidence{ctx, repo}`: every severe
     finding claiming `introduced`, `behavior_activated` or `worsened`
     causality is checked with
     `SnapshotBuilder{Repo: repo}.CandidateLocationSupportsCausality(ctx, state.InitialSnapshot, location, disposition)`
     (error → `verify candidate causality for finding %q: %w`); an
     unsupported claim is downgraded to `CausalUnknown`, and when any was,
     the result hash is cleared and the result canonicalized again (error →
     `canonicalize reviewer result %d after causal admission: %w`);
  4. classifications: one `FindingEvidence{FindingID, Class, Causality, Proof: refs joined "; "}`
     per severe finding of the canonical results, in order;
  5. result: the canonical lens results, the classifications (non-nil) and
     `refuter.native()`.

### 2.11 `discoverCompactFacadeReview(ctx, repo, lineage, _)`

The boolean parameter is ignored.

- Non-blank lineage: `CompactAuthoritativeStore(ctx, repo, lineage)` (error
  unchanged), `store.Load()`; a not-exist error →
  `reviewCompactFacadeLineageAbsent(lineage)`; another error →
  `load compact facade review lineage: %w`.
- Blank: `CompactAuthorityLeaves(ctx, repo)` (error unchanged); load each,
  silently skipping failures; with more than one candidate keep those whose
  state is neither approved nor escalated (when any remain); with still more
  than one keep those whose current-changes rebuild (projection and intended
  untracked paths of the initial snapshot) has the same candidate tree as the
  record's current snapshot (when any match); none →
  `reviewCompactFacadeLineageAbsent("")`; more than one →
  `multiple compact facade review lineages found; specify --lineage`.

`reviewCompactFacadeLineageAbsent(id)` returns a
`*reviewCompactFacadeLineageAbsentError` with the trimmed id; its text is
`no discoverable compact facade review lineage found; run lsh review start to begin one`
for a blank id, else
`no compact facade review lineage "<id>" was found; run lsh review start --lineage <id> to begin a fresh compact review`.

### 2.12 Payload hashes (pre-images byte for byte)

- `facadePayloadHash(payload)`: `"sha256:" + hex(SHA-256(payload))`, lower
  case, no domain prefix. `facadePayloadHash(nil)` equals the empty hash
  `sha256:e3b0c442…b855`.
- `facadeValueHash(domain, value)`: the pre-image is the bytes of
  `"lsh.facade-" + domain + "/v1"`, one `0x00` byte, then
  `json.Marshal(value)` (compact encoding, struct field order, HTML escaping
  as `encoding/json` does by default). A marshal error is ignored and the
  JSON part is then empty. Result `"sha256:" + hex`.

Pinned literals: `facadePayloadHash("abc")` =
`sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad`;
the default policy text hashes to
`sha256:e85907233ae3148e4c1a2cf0d67c15981b6d371d624fc610a1a03d6a06cac718`;
`facadeValueHash("original-criteria", facadeValidationCheck{Passed: true,
Evidence: ["e"]})` (pre-image `lsh.facade-original-criteria/v1\0{"passed":true,"evidence":["e"]}`) =
`sha256:5012855412fbe864ae120a06097bdafe0eeb74f57f7aa421d2d1daa449476117`;
`facadeValueHash("correction-regression", facadeValidationCheck{})`
(`…{"passed":false,"evidence":null}`) =
`sha256:17e389517f541f301645519e289e996a1100cd656995aba085244b257008ab41`;
an unencodable value with domain `x` =
`sha256:886c2431b4ff973a77fc93ccf1fe5aa055ee1b17fe5f57819f6263e131a2f74e`.
Unit R6's pinned digests and frozen policy hashes depend on these.

### 2.13 Input readers and the default policy

- `readFacadeBytes(path)`: `-` reads `os.Stdin` to EOF (the variable is read
  at call time); any other path is `os.ReadFile(path)`; errors unwrapped and
  unchanged. No size bound here (R6 bounds its input elsewhere).
- `facadePolicyBytes(path)`: a blank (after trimming) path returns the bytes
  of `facadeReviewPolicy`; otherwise `os.ReadFile(path)` (untrimmed) or
  `read facade review policy: %w`.
- `facadeReviewPolicy` is exactly (three lines, final `\n`):

```text
lsh native bounded review policy.

Only candidate-caused BLOCKER or CRITICAL findings may require correction. Pre-existing and base-only findings are follow-ups. One correction is bounded by the frozen original scope. Gates are informational and unmanaged; ordinary repository policy decides delivery.
```

- `errFacadeArtifactManifestInputNotRegular` =
  `artifact manifest input must be a regular file`; no code uses it today,
  but the refusal baseline pins the literal in this file (4.5, 6.2).

### 2.14 Typed errors carried to the failure classifier

**`ReviewReceiptDiscoveryError`** (`Kind ReviewReceiptDiscoveryKind,
Category string, Candidates []string, Context *reviewtransaction.GateContext,
Detail string, DeterministicallyStaleOnly bool`; pointer receiver `Error`).
Kinds and values: `ReviewReceiptMissing` `receipt_missing`,
`ReviewReceiptUnrelated` `receipt_unrelated`, `ReviewReceiptScopeChanged`
`receipt_scope_changed`, `ReviewReceiptAmbiguous` `receipt_ambiguous`,
`ReviewAuthorityCorrupted` `authority_corrupted`,
`ReviewReceiptTargetUnresolvable` `target_unresolvable`,
`ReviewGateRemoteFetchRequired` `remote_fetch_required`,
`ReviewAuthorityInventoryBusy` `inventory_busy`,
`ReviewAuthorityLockUnverifiable` `lock_holder_unverifiable`. `Error()`:

| Kind | Text |
|---|---|
| missing | `no terminal review receipt exists for gate validation` |
| unrelated | `no approved review receipt covers this candidate; review it with lsh review start` |
| scope changed | `terminal review receipts do not exactly match the live gate target` |
| ambiguous, stale only | `no terminal review receipt governs this candidate`, plus `; review it directly with lsh review start, or optionally recover a prior lineage instead: <candidates joined ", ">` when there are candidates |
| ambiguous, otherwise | `multiple terminal review receipts require explicit target selection`, plus `; select one with lsh review validate --lineage <id>, from: <candidates joined ", ">` when there are candidates |
| corrupted | `complete review authority inventory is unavailable or corrupted` |
| target unresolvable | `review gate target could not be resolved` |
| remote fetch | `advertised publication base commit is not available locally` |
| inventory busy | `review authority store is busy` |
| lock unverifiable | `review authority store lock records a holder this host cannot verify` |
| any other | `review receipt discovery failed` |

A non-empty `Detail` appends `: <detail>`. No production code in this
package constructs the error today; unit R4 classifies it (R4 §2.5 row 17)
and R8's `review.go` names two kinds.

**`reviewStartContextError`** (`AuthoritySelected bool, LineageID,
StoreRevision string, Cause error`; pointer receiver). `Error()`: not
selected → `render frozen context before START authority creation for %q: %v`
(lineage, cause); selected →
`render frozen context for selected durable START authority %q at revision %s: %v`;
when `reviewStartContextBoundRemedy(Cause)` is non-empty, `". " + remedy` is
appended. `Unwrap()` returns `Cause`.

`reviewStartContextBoundRemedy(cause)`: `""` unless `errors.As` finds a
`*GitOutputLimitError`; then `It exceeds the <Limit>-byte` when `Actual` is
not positive, else `It renders <Actual> bytes against a <Limit>-byte`,
followed by
` reviewer-context bound; review this change as smaller candidates that each render under it.`

`reviewStartContextFailureMessage(headline, remedy)`: the headline, plus a
space and the remedy when the remedy is non-empty. Unit R4 builds the
`candidate_context_unavailable` message from these two and must stay within
240 bytes.

### 2.15 Files and environment

R1a reads `os.Stdin` (only for `-`), policy files, the repository through
`reviewtransaction` (Git subprocesses), the review mode, and the clock only
through the deadline. Writes happen only through the units it calls (the
compact store, the trace file, defect reports). It writes to the given
stdout only; it never writes to stderr except through R2's phase-timing
emitter.

## 3. Rules shared with the rest of the package

- A negotiated invocation writes exactly one document to stdout: the
  buffered success output or one failure envelope, never both; a successful
  negotiated operation writes nothing to stderr.
- The collect-capture verbs answer every refusal with a failure envelope and
  keep the native text on the operator error.
- Every refusal raised before the repository is touched is a preflight
  refusal (`invalid_request` or a typed reason) so the envelope can claim
  `not_started`.
- Printed continuations always name the caller's own runtime, never a
  literal identity, and never a raw path where a hash is published.
- START never creates authority on the plain route for a non-current-changes
  candidate with lenses, never for an empty candidate, and never after the
  live tree moved.
- `review validate` never reads authority and never vetoes.

## 4. Seam

Built mechanically with a `go/types` scan of `./internal/cli` and its test
package, as in `cli-r2.md` §4, treating both R1 files as the unit and then
splitting by half (0.2). **R1a: 146 entries in 4.1 (114 without
`cli_r1_contract_test.go`), 117 in 4.2.** Outside `internal/cli` only
`internal/app/app.go` names R1a (`cli.RunReview`).

### 4.1 Identifiers R1a defines and others use

Signatures a rewrite must keep:

```go
func RunReview(args []string, stdout io.Writer) error
func runReviewCommandContext(ctx context.Context, args []string, stdout io.Writer) error
func runReviewCommand(args []string, stdout io.Writer) error
func runReviewCollectCaptureCommand(operation string, args []string, stdout io.Writer) error
func runReviewFacadeStart(ctx context.Context, args []string, stdout io.Writer) error
func runReviewFacadeValidateNonDeciding(ctx context.Context, args []string, stdout io.Writer) error
func runNonDecidingReviewGate(ctx context.Context, cwd string, gate reviewtransaction.GateKind, negotiated bool, stdout io.Writer) error
func emitDisabledUnmanagedDelivery(stdout io.Writer, gate reviewtransaction.GateKind, negotiated bool) error
func emitEnabledUnmanagedDelivery(stdout io.Writer, gate reviewtransaction.GateKind, negotiated bool) error
var reviewFacadeOperationTimeout = 25 * time.Second // time.Duration, reassigned by tests
const reviewFacadeStartOperationTimeout = 120 * time.Second
func reviewFacadeOperationDeadline(operation string, _ []string) time.Duration
var reviewFacadeCommandRunner = runReviewCommandContext // func(context.Context, []string, io.Writer) error, reassigned by tests
var reviewFacadeBuildStartSnapshot func(ctx context.Context, builder reviewtransaction.SnapshotBuilder, target reviewtransaction.Target) (reviewtransaction.Snapshot, error)
var renderReviewStartFrozenCandidateContext func(ctx context.Context, builder reviewtransaction.SnapshotBuilder, snapshot reviewtransaction.Snapshot) (reviewtransaction.FrozenCandidateContext, error)
type ReviewFacadeStartResult struct { /* 1.2 */ Operation, Action string; LensesRequired bool; LineageID string; State reviewtransaction.State; RiskLevel reviewtransaction.RiskLevel; SelectedLenses []string; LensBindings []ReviewFacadeLensBinding; Projection reviewtransaction.Projection; TargetMode reviewtransaction.TargetKind; TargetIdentity, BaseTree, CandidateTree string; ChangedFiles, ChangedLines, CorrectionBudget int; RiskEvidence []string; Hint, Consent string; Acknowledgement *ReviewTransitionExecution; Trace *ReviewTraceOutcome }
type ReviewFacadeLensBinding struct { Lens string; Order int; FindingIDPrefix string }
type ReviewTraceOutcome struct { RequestedPath string; Persisted bool; ErrorClass, CommittedRevision, EventIdentity, Retry string }
func reviewTraceOutcomeResult(tracePath string, outcome *reviewtransaction.CompactTraceOutcome) *ReviewTraceOutcome
func facadeLensBindings(lenses []string) []ReviewFacadeLensBinding
func facadeProjection(projection reviewtransaction.Projection) reviewtransaction.Projection
func reviewFacadeStartResultFor(action string, lensesRequired bool, authority reviewtransaction.CompactState) ReviewFacadeStartResult
func reviewFacadeStartDeclinedResult(snapshot reviewtransaction.Snapshot, assessment reviewtransaction.RiskAssessment) ReviewFacadeStartResult
func reviewNegotiatedStartCommand(snapshot reviewtransaction.Snapshot, runtimeAgent string) string
func reviewConsentFollowUpBase(cwd, target, evidence string, projection reviewtransaction.Projection, lineage, baseRef, policy, focus, trace string, committedOnly, workspaceOverlay bool, contract, runtimeAgent string, locale string, intendedScope reviewIntendedUntrackedScope) string
func validateReviewStartBinding(args []string, negotiated bool, target, projection, baseRef, lineage string, committedOnly, workspaceOverlay bool, consent, locale, targetEvidence string) error
func reviewStartBindingFlagCounts(args []string) map[string]int
func validateReviewTransitionSelectorFlagCounts(args []string, operation string) error
func reviewStartEmptyCandidateScope(snapshot reviewtransaction.Snapshot) bool
type ReviewReceiptDiscoveryKind string
type ReviewReceiptDiscoveryError struct { Kind ReviewReceiptDiscoveryKind; Category string; Candidates []string; Context *reviewtransaction.GateContext; Detail string; DeterministicallyStaleOnly bool } // pointer receiver Error
type reviewStartContextError struct { AuthoritySelected bool; LineageID, StoreRevision string; Cause error } // pointer receiver Error, Unwrap
func reviewStartContextFailureMessage(headline, remedy string) string
func reviewStartContextBoundRemedy(cause error) string
type reviewCompactFacadeLineageAbsentError struct { LineageID string } // pointer receiver Error
func reviewCompactFacadeLineageAbsent(lineageID string) error
func discoverCompactFacadeReview(ctx context.Context, repo, lineage string, _ bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error)
type facadeFinding struct { ID, Lens, Location, Severity, Claim string; ProofRefs []string; EvidenceClass reviewtransaction.EvidenceClass; CausalDisposition reviewtransaction.CausalDisposition }
type facadeReviewerResult struct { SubjectHash string; Inspection reviewtransaction.ArtifactInspection; Lens string; Findings []facadeFinding; Evidence []string } // value receiver nativeLensResult() reviewtransaction.LensResult
type facadeValidationCheck struct { Passed bool; Evidence []string; Regressions []reviewtransaction.Regression; Inspection *reviewtransaction.ValidationInspection }
type facadeValidationResult struct { TargetedValidationRequestHash, CorrectionTargetIdentity string; OriginalCriteria, CorrectionRegression facadeValidationCheck; FollowUps []reviewtransaction.FollowUp }
func (result facadeValidationResult) conclusive() error
func (result facadeValidationResult) native(tx reviewtransaction.Transaction) (reviewtransaction.ScopedValidationResult, error)
func (result facadeValidationResult) compact(fixDeltaHash string, findingIDs []string, request reviewtransaction.TargetedValidationRequest) (reviewtransaction.ScopedValidationResult, error)
type facadeRefuterResult struct { RequestHash string; Results []facadeRefuterOutcome } // value receiver native() []reviewtransaction.EvidenceResult
type facadeRefuterOutcome struct { FindingID string; Outcome reviewtransaction.EvidenceOutcome; ProofRefs []string }
type facadeRepositoryEvidence struct { ctx context.Context; repo string }
var errReviewTargetedValidationInconclusive error
func compactReviewInputFromView(view reviewtransaction.CompactReviewView) reviewtransaction.CompactReviewInput
func prepareCompactReviewerResults(state reviewtransaction.CompactState, results []facadeReviewerResult, refuter facadeRefuterResult, repository ...facadeRepositoryEvidence) (reviewtransaction.CompactReviewInput, error)
func nativeFacadeReviewerLens(lens string) (string, error)
func facadeSelectedLenses(assessment reviewtransaction.RiskAssessment, focus string) ([]string, error)
func facadeSevere(severity string) bool
func facadeValueHash(domain string, value any) string
func facadePayloadHash(payload []byte) string
func facadePolicyBytes(path string) ([]byte, error)
func readFacadeBytes(path string) ([]byte, error)
type reviewUnmanagedGateContext struct { Gate reviewtransaction.GateKind }
type reviewUnmanagedGateResult struct { Schema string; Result reviewtransaction.GateResult; Allowed bool; Action, Reason string; Context reviewUnmanagedGateContext; Delivery reviewtransaction.RDDDelivery }
```

Constants (all untyped strings unless shown): the nine discovery kinds
(`ReviewReceiptDiscoveryKind`, 2.14), and

| Constant | Value |
|---|---|
| `ReviewStartConsentDeclinedThisCandidate` | `declined_this_candidate` |
| `reviewStartEmptyCandidateHint` | `the candidate has no pending changes; already-committed work can be reviewed by rerunning review start with --base-ref <commit> naming the base to compare against` |
| `reviewStartTargetRequiresContractReason` | `review start --target requires --contract lsh.review-integration/v2` |
| `reviewStartConsentRequiresContractReason` | `review start --consent requires the negotiated form; rerun as lsh review start --contract lsh.review-integration/v2 with the bound --target and --projection` |
| `reviewStartConsentValueReason` | `review start --consent accepts exactly relay, granted, or declined (or granted-session when a Claude Code session is resolved); rerun lsh review start with one of those values` |
| `reviewTraceRetryGuidance` | `rerun the same command with a writable --trace path; the authority is already committed and an identical retry is idempotent` |
| `reviewUndeclaredRuntimeIdentitySlot` | `<your-runtime-identity>` (R5's narration binds or removes it) |
| `reviewDisabledUnmanagedReason` | `receipt-driven development is disabled and no receipt governs this candidate, so delivery follows ordinary repository policy` |
| `reviewEnabledUnmanagedReason` | `review enforcement is enabled but no review authority governs this candidate, so delivery follows ordinary repository policy` |
| `facadeReviewPolicy` | 2.13 |

The three `--contract` reasons are built from R9's
`ReviewIntegrationContractV2`.

**Semantics the already-rewritten units rely on** (each is stated above;
this is the index):

| Caller (unit) | Identifiers | Section |
|---|---|---|
| `review_operation_contract.go` (R4) | `ReviewReceiptDiscoveryError` and its fields and kinds, `reviewStartContextError` (`AuthoritySelected`, `LineageID`, `Cause`), `reviewStartContextBoundRemedy`, `reviewStartContextFailureMessage`; it sets `ReviewIntegrationFailureError.defectReportClause`/`operatorMessage` only through this unit | 2.14, 2.2, 2.3 |
| `review.go` (R8) | `ReviewReceiptMissing`, `ReviewReceiptUnrelated` | 2.14 |
| `review_start_contract.go` (R2) | every `ReviewFacadeStartResult` field it projects, `ReviewTraceOutcome`, `facadeProjection` | 1.2, 2.8 |
| `review_facade_new_lineage.go` (R2) | `facadePayloadHash`, `facadePolicyBytes` | 2.12, 2.13 |
| `review_consent_contract.go`, `review_start_target_evidence.go` (R5) | `facadeProjection` | 2.8 |
| `review_narration.go` (R5) | `reviewUndeclaredRuntimeIdentitySlot` | 4.1 |
| `review_artifact.go` (R6) | `discoverCompactFacadeReview`, `facadePayloadHash`, `facadeReviewerResult`, `facadeRefuterResult`, `prepareCompactReviewerResults`, `facadeSevere`, `readFacadeBytes` | 2.10 to 2.13 |
| `review_provider_roles.go` (R6) | `facadeValidationResult.compact`/`conclusive`, `facadeRefuterResult.native`, `facadeValueHash`, `compactReviewInputFromView`, the wire types | 2.10, 2.12 |
| `review_provider_role_capture.go` (R6) | `facadeRefuterResult`, `facadeValidationResult`, `errReviewTargetedValidationInconclusive`, `discoverCompactFacadeReview` | 2.10, 2.11 |
| `review_provider.go` (R6), `review_last_event_closure.go` (R7) | `compactReviewInputFromView` | 2.10 |
| `review_capture_unachievable.go`, `review_correction_plan_capture.go`, `review_lens_context.go` (R7); `review_inspect_candidate.go` (R8) | `discoverCompactFacadeReview` | 2.11 |
| `review_assess.go` (R3) | `reviewStartEmptyCandidateScope` | 2.8 |
| `review_run.go` (R9) | `RunReview` | 2.1 |
| R1b | 0.4 | 0.4 |

Full list (kind, name, production users, number of test files), generated by
the scan:

- const `ReviewAuthorityCorrupted` — `review_operation_contract.go`; 2 test files
- const `ReviewAuthorityInventoryBusy` — `review_operation_contract.go`; 2 test files
- const `ReviewAuthorityLockUnverifiable` — `review_operation_contract.go`; 2 test files
- const `ReviewGateRemoteFetchRequired` — `review_operation_contract.go`; 2 test files
- const `ReviewReceiptAmbiguous` — `review_operation_contract.go`; 2 test files
- const `ReviewReceiptMissing` — `review.go`, `review_operation_contract.go`; 3 test files
- const `ReviewReceiptScopeChanged` — `review_operation_contract.go`; 2 test files
- const `ReviewReceiptTargetUnresolvable` — 1 test file
- const `ReviewReceiptUnrelated` — `review.go`, `review_operation_contract.go`; 3 test files
- const `ReviewStartConsentDeclinedThisCandidate` — 5 test files
- const `facadeReviewPolicy` — 2 test files
- const `reviewDisabledUnmanagedReason` — 2 test files
- const `reviewEnabledUnmanagedReason` — 1 test file
- const `reviewFacadeStartOperationTimeout` — 1 test file
- const `reviewStartConsentRequiresContractReason` — 1 test file
- const `reviewStartConsentValueReason` — 1 test file
- const `reviewStartEmptyCandidateHint` — 5 test files
- const `reviewStartTargetRequiresContractReason` — 1 test file
- const `reviewTraceRetryGuidance` — 1 test file
- const `reviewUndeclaredRuntimeIdentitySlot` — `review_narration.go`; 3 test files
- fields of `ReviewFacadeStartResult`: `Acknowledgement`, `Action`, `BaseTree`, `CandidateTree`, `ChangedFiles`, `ChangedLines`, `CorrectionBudget`, `LensesRequired`, `LineageID`, `Projection`, `RiskLevel`, `SelectedLenses`, `State`, `TargetIdentity`, `Trace` — `review_start_contract.go`; `Consent`, `Hint`, `LensBindings`, `Operation`, `RiskEvidence`, `TargetMode` — tests only (up to 58 test files for `LineageID`)
- fields of `ReviewReceiptDiscoveryError`: `Candidates`, `Category`, `Context`, `DeterministicallyStaleOnly`, `Kind` — `review_operation_contract.go`; `Detail` — 1 test file
- fields of `ReviewTraceOutcome` (all six) — 2 test files
- fields of `ReviewFacadeLensBinding` (all three) — 2 test files
- fields of `facadeFinding` (all eight) — up to 29 test files
- fields of `facadeRefuterOutcome` (`FindingID`, `Outcome`, `ProofRefs`) and `facadeRefuterResult` (`RequestHash`, `Results`) — `review_provider_roles.go`; 3 to 4 test files
- fields of `facadeReviewerResult`: `Evidence`, `Findings`, `Inspection` — `review_artifact.go`; `Lens`, `SubjectHash` — tests only (up to 19 test files)
- fields of `facadeValidationCheck` (all four) and `facadeValidationResult` (all five) — `review_provider_roles.go`; 3 to 9 test files
- field `reviewCompactFacadeLineageAbsentError.LineageID` — 1 test file
- fields of `reviewStartContextError`: `AuthoritySelected`, `Cause`, `LineageID` — `review_operation_contract.go`; `StoreRevision` — 1 test file
- func `RunReview` — `review_run.go`; 119 test files
- func `compactReviewInputFromView` — `review_last_event_closure.go`, `review_provider.go`, `review_provider_roles.go`; 4 test files
- func `discoverCompactFacadeReview` — `review_artifact.go`, `review_capture_unachievable.go`, `review_correction_plan_capture.go`, `review_inspect_candidate.go`, `review_lens_context.go`, `review_provider_role_capture.go`; 8 test files
- func `emitDisabledUnmanagedDelivery`, `emitEnabledUnmanagedDelivery` — 1 test file
- func `facadeLensBindings` — 1 test file
- func `facadePayloadHash` — `review_artifact.go`, `review_facade_new_lineage.go`; 7 test files
- func `facadePolicyBytes` — `review_facade_new_lineage.go`; 2 test files
- func `facadeProjection` — `review_consent_contract.go`, `review_start_contract.go`, `review_start_target_evidence.go`; 2 test files
- func `facadeSelectedLenses` — 3 test files
- func `facadeSevere` — `review_artifact.go`; 1 test file
- func `facadeValueHash` — `review_provider_roles.go`; 3 test files
- func `nativeFacadeReviewerLens` — 1 test file
- func `prepareCompactReviewerResults` — `review_artifact.go`; 2 test files
- func `readFacadeBytes` — `review_artifact.go`; 1 test file
- func `reviewCompactFacadeLineageAbsent` — 1 test file
- func `reviewConsentFollowUpBase` — 4 test files
- func `reviewFacadeOperationDeadline` — 1 test file
- func `reviewFacadeStartDeclinedResult` — 1 test file
- func `reviewFacadeStartResultFor` — 3 test files
- func `reviewNegotiatedStartCommand` — 4 test files
- func `reviewStartBindingFlagCounts` — 1 test file
- func `reviewStartContextBoundRemedy` — `review_operation_contract.go`; 1 test file
- func `reviewStartContextFailureMessage` — `review_operation_contract.go`; 1 test file
- func `reviewStartEmptyCandidateScope` — `review_assess.go`; 1 test file
- func `reviewTraceOutcomeResult` — 1 test file
- func `runReviewCommand`, `runReviewCommandContext` — 1 test file
- func `runReviewFacadeStart`, `runReviewFacadeValidateNonDeciding` — 2 test files
- func `validateReviewStartBinding` — 4 test files
- func `validateReviewTransitionSelectorFlagCounts` — 2 test files
- method `ReviewReceiptDiscoveryError.Error` — 1 test file
- method `facadeRefuterResult.native` — `review_provider_roles.go`; 1 test file
- method `facadeReviewerResult.nativeLensResult` — 1 test file
- method `facadeValidationResult.compact` — `review_provider_roles.go`; 4 test files
- method `facadeValidationResult.conclusive` — `review_provider_roles.go`; 1 test file
- method `facadeValidationResult.native` — 2 test files
- method `reviewStartContextError.Error` — 1 test file
- types `ReviewFacadeStartResult` (`review_start_contract.go`; 51 test files), `ReviewFacadeLensBinding` (2), `ReviewReceiptDiscoveryError` (`review_operation_contract.go`; 3), `ReviewTraceOutcome` (`review_start_contract.go`; 1), `facadeFinding` (32), `facadeRefuterOutcome` (`review_provider_roles.go`; 4), `facadeRefuterResult` (`review_artifact.go`, `review_provider_role_capture.go`, `review_provider_roles.go`; 6), `facadeReviewerResult` (`review_artifact.go`; 13), `facadeValidationCheck` (`review_provider_roles.go`; 8), `facadeValidationResult` (`review_provider_role_capture.go`, `review_provider_roles.go`; 10), `reviewCompactFacadeLineageAbsentError` (1), `reviewStartContextError` (`review_operation_contract.go`; 2)
- var `errFacadeArtifactManifestInputNotRegular` — 1 test file
- var `errReviewTargetedValidationInconclusive` — `review_provider_role_capture.go`; 2 test files
- var `renderReviewStartFrozenCandidateContext` — 2 test files
- var `reviewFacadeBuildStartSnapshot` — 1 test file (the contract test only)
- var `reviewFacadeCommandRunner` — 5 test files
- var `reviewFacadeOperationTimeout` — 4 test files

Used only inside R1a (no other file names them):
`facadeRepositoryEvidence` (keep its fields `ctx` and `repo`),
`reviewUnmanagedGateContext`, `reviewUnmanagedGateResult`,
`runNonDecidingReviewGate`, `runReviewCollectCaptureCommand`.

### 4.2 Identifiers R1a uses from the rest of `internal/cli`

Do not redefine these. Defining file and unit shown. R1b's three entry
points are in 0.4.

| Kind | Identifier | Defined in |
|---|---|---|
| func | `prepareReviewFacadeCompactAtomicStartFor` | `review_facade_new_lineage.go` (R2) |
| func | `runReviewFacadeCompactAtomicStart` | `review_facade_new_lineage.go` (R2) |
| func | `newReviewIntegrationStartResult` | `review_start_contract.go` (R2) |
| type, fields | `ReviewRepositoryContextReference` (`Capability`, `Handle`, `Revision`, `TargetIdentity`) | `review_status_contract.go` (R2) |
| func | `emitReviewStatusPhaseTimings`, `reviewStatusPhaseTimingsEnabled` | `review_status_timing.go` (R2) |
| func | `RunReviewAssess` | `review_assess.go` (R3) |
| const | `reviewLensSelectionRerun` | `review_escalation.go` (R3) |
| field | `reviewLensSelection.Lenses` | `review_escalation.go` (R3) |
| func | `escalateReviewStartAssessment`, `parseReviewStartEscalation`, `parseReviewStartLensSelection`, `reviewEscalationFollowUpArguments`, `reviewLensSelectionFollowUpArguments`, `reviewLensSelectionReason` | `review_escalation.go` (R3) |
| type, fields | `reviewIntendedUntrackedScope` (`Intended`, `NeedsSelection`) | `review_intended_untracked.go` (R3) |
| func | `reviewIntendedUntrackedDeclared`, `reviewIntendedUntrackedScopeForTarget`, `reviewIntendedUntrackedSelectionRequired`, `reviewStartIntendedUntrackedArguments` | `review_intended_untracked.go` (R3) |
| type | `reviewRepeatedPathFlag`, `reviewSingleValueFlag` | `review_intended_untracked.go` (R3) |
| field | `ReviewTransitionArgument.Name`, `ReviewTransitionArgument.Value` | `review_next_transition.go` (R3) |
| func | `reviewCaptureResultCommandName`, `reviewStartStatusContinuation`, `reviewTransitionShellWord` | `review_next_transition.go` (R3) |
| type | `ReviewTransitionExecution` | `review_next_transition.go` (R3) |
| func | `reviewRequestContextContent`, `reviewRequestContextFollowUpArgument` | `review_request_context.go` (R3) |
| func | `reviewAppendUnexpectedFaultDefectClause`, `reviewUnexpectedFaultDefectReportClause` | `review_defect_report.go` (R4) |
| const | `ReviewIntegrationOperationValidate`, `reviewIntegrationBoolFlag`, `reviewIntegrationValueFlag` | `review_operation_contract.go` (R4) |
| field | `ReviewIntegrationFailureError.defectReportClause`, `.operatorMessage` | `review_operation_contract.go` (R4) |
| field | `reviewIntegrationOperationMetadata.JoinOnTimeout`, `.Operation` | `review_operation_contract.go` (R4) |
| func | `emitReviewIntegrationFailure`, `encodeReviewIntegrationOperation`, `newReviewIntegrationFailure`, `newReviewIntegrationFailureError`, `reviewCollectCaptureOperationByCommand`, `reviewIntegrationFailureRoute`, `reviewIntegrationGateNames`, `reviewIntegrationNegotiation`, `reviewIntegrationOperationByName`, `reviewIntegrationOperationFlagShape`, `reviewIntegrationOperationMutates`, `reviewPreflightError`, `reviewPreflightRefusal`, `validReviewIntegrationGate`, `validReviewIntegrationLineage` | `review_operation_contract.go` (R4) |
| type | `reviewIntegrationFlagKind` | `review_operation_contract.go` (R4) |
| var | `reviewPreflightDirectRouteUncompletableReason`, `reviewPreflightEmptyCandidateReason`, `reviewPreflightStaleTargetReason` | `review_operation_contract.go` (R4) |
| func, var | `authorizeReviewTransportCapability`, `reviewTransportCapabilityUnsupportedReason` | `review_transport_admission.go` (R4) |
| func, var | `reviewRuntimeAgentCount`, `reviewRuntimeWithImmutableTransport`, `reviewImmutableTransportUnsupportedReason` | `review_transport_capability.go` (R4) |
| func | `newReviewIntegrationConsentResult` | `review_consent_contract.go` (R5) |
| func | `reviewDrivenDevelopmentDisabled` | `review_kill_switch.go` (R5) |
| const | `reviewConsentModeDeclined`, `reviewConsentModeGranted`, `reviewConsentModeGrantedSession`, `reviewConsentModeNone`, `reviewConsentModeRelay` | `review_mode.go` (R5) |
| func | `authorizeReviewStart`, `normalizeReviewConsentLocale`, `reviewConsentRiskEvidence` | `review_mode.go` (R5) |
| type | `reviewStartConsentMode` | `review_mode.go` (R5) |
| var | `errReviewConsentQuestionRequired`, `errReviewDeclinedForCandidate` | `review_mode.go` (R5) |
| func, method | `formatReviewTargetEvidence`, `parseReviewTargetEvidenceToken`, `reviewNegotiatedStaleTargetRefusal`, `reviewTargetEvidence.identity` | `review_start_target_evidence.go` (R5) |
| func | `RunReviewCaptureResult` | `review_artifact.go` (R6) |
| func | `RunReviewCaptureRefuter`, `RunReviewCaptureValidation` | `review_provider_role_capture.go` (R6) |
| func | `reviewProviderTargetedValidatorEvidence`, `reviewProviderValidateFailedRegression` | `review_provider_roles.go` (R6) |
| func | `RunReviewCaptureUnachievable` | `review_capture_unachievable.go` (R7) |
| func | `RunReviewCaptureCorrectionPlan` | `review_correction_plan_capture.go` (R7) |
| func | `RunReviewAcknowledgeApproved`, `reviewApprovedAcknowledgementTransition` | `review_last_event_closure.go` (R7) |
| func | `RunReviewLensContext`, `reviewLensContextCompactAtomicStartBudgetRefusal` | `review_lens_context.go` (R7) |
| const | `ReviewValidateSchema`, `reviewDeliveryPolicyAction` | `review.go` (R8) |
| func | `encodeReviewJSON`, `newReviewFlagSet`, `parseReviewFlags`, `reviewHelpRequested` | `review.go` (R8) |
| func | `RunReviewAbandon`, `RunReviewInspectAuthority`, `RunReviewInspectCandidate`, `RunReviewReclaim`, `RunReviewReopenResults`, `runReviewRepair`, `RunReviewSchema`, `RunReviewStoreReset` | `review_abandon.go`, `review_inspect_authority.go`, `review_inspect_candidate.go`, `review_reclaim.go`, `review_reopen_results.go`, `review_repair.go`, `review_schema.go`, `review_store_reset.go` (R8) |
| const | `ReviewIntegrationContractV2`, `reviewNextTransitionRefreshCommand` | `review_capabilities.go` (R9) |
| func | `RunReviewCapabilities`, `validReviewCapabilitySHA256` | `review_capabilities.go` (R9) |
| func | `RunReviewRun` | `review_run.go` (R9) |
| func | `RunReviewStopHook` | `review_stop_hook.go` (R9) |

### 4.3 File names and build tags

`review_facade.go` keeps its name: five source-scanning tests read it by name
(4.5), and the refusal baseline keys by file. `review_facade_input_unix.go`
keeps its name and its one line (no build tag: the `_unix` suffix is not a
Go file-name constraint, so it compiles everywhere).

### 4.4 Names declared by test files

Non-test code must not declare: every name starting with `contractR1`
(`contractR1ErrorText`, `contractR1Code`, `contractR1Keys`, `contractR1SHA`,
`contractR1Refusal`, `contractR1DecodeFailure`, `contractR1FailingWriter`,
`contractR1RootUsage`, `contractR1StatusUsage`, `contractR1StartUsage`,
`contractR1RecoverUsage`, `contractR1InvalidateUsage`,
`contractR1ValidateUsage`), every `Test…` name, the helpers of the tests
around the unit (`review_test_helpers_test.go` and
`review_legacy_start_test_helper_test.go` declare, among others,
`startFacadeReview`, `startFacadeReviewForRuntime`,
`prepareReviewFacadeCompactAtomicStart`, `runLegacyFacadeStartForTest`,
`runLegacyFacadeStartForTestBytes`, `stubClaudeProviderResult`,
`providerTargetedValidationPayload`; `review_context_entrypoints_test.go`
declares `reviewContextCommandForTest`, `reviewContextEntrypointForTest`),
and the package-wide list in `docs/specs/go/cli-r8.md` §4.4. The R1 contract
test also calls R6's `contractR6Repo`. `go vet ./internal/cli` reports any
collision.

### 4.5 Source-scanning tests and baselines

- **Tests that read `review_facade.go` by name** (all satisfied by R1a alone;
  none reads `review_facade_exec.go`):
  - `review_integration_contract_guard_test.go`: (a) `review_facade.go`
    declares `runReviewCommandContext` and `runReviewCommand` once each, each
    with a top-level `switch args[0]` whose case labels are string literals,
    no verb in both (the dispatch verb set feeds the named-continuation guard
    and `review_assess_test.go`); (b) every
    `encodeReviewIntegrationOperation(stdout, negotiated|true, ReviewIntegrationOperation…, <legacy>, <public>)`
    call in this file passes the same identifier twice (the validate
    emitters), keeping `runReviewFacadeValidateNonDeciding` "vacuous";
    (c) the body of `runReviewFacadeStart` (found by `^func runReviewFacadeStart(`
    and brace counting) contains the literal
    `runReviewFacadeCompactAtomicStart(ctx, root, request)` and neither
    `reviewtransaction.AuthoritativeStore(` nor
    `reviewtransaction.NewLineageAuthorityStore(`; (d) exactly
    `runReviewFacadeStart` and `runReviewFacadeValidateNonDeciding` call
    `reviewIntegrationNegotiation` in the package (R1b must not).
  - `internal/reviewtransaction/legacy_readonly_guard_test.go`: the case
    literals of `runReviewCommand` and `runReviewCommandContext` in
    `../cli/review_facade.go` must include `invalidate`, `abandon`,
    `recover`, `reclaim`, `reopen-results` and none of
    `reconcile-authority`, `reconcile-authority-batch`, `quarantine-legacy`,
    `quarantine-legacy-fix-scope`, `repair-legacy-alias`, `dispose-result`.
  - `internal/reviewtransaction/compact_reviewer_capture_test.go`: the file
    must not contain `BurnApprovedCompactAuthority(`,
    `IssueApprovedCompactAcknowledgement(`, `burnApproved(`,
    `requireAtomicLineageBurned`, `requireBurnedApproval`,
    `PublishReviewRepositoryContext`, `CompactReviewerResultsDir`,
    `EffectIntents`, `lens-contexts`, `rctx1_` (keep R1b free of them too).
  - `review_offer_absence_guard_test.go`: no `OfferReviewAfterVerify` or
    `ReviewCore` selector in the file.
  - `review_assess_test.go`: `assess` is a dispatched verb.
- **`.deadcode-baseline.txt`**: one entry,
  `internal/cli/review_facade.go	facadeValidationResult.native` (reachable
  only from tests); keep it in this file. Every other function of R1a must
  stay reachable from `main`.
- **Refusal ratchet** (`TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`).
  Frozen entries keyed `internal/cli/review_facade.go` after the split (24):

```text
--workspace-overlay requires --base-ref with workspace projection and is incompatible with --committed-only
artifact manifest input must be a regular file
multiple compact facade review lineages found; specify --lineage
negotiated base-diff START requires exactly --base-ref and --committed-only
negotiated current-changes START contains a partial base selector
negotiated review start lineage is not canonical
negotiated review start requires an exact sha256 --target
negotiated review start requires an exact supported --projection
negotiated review start requires exactly one --contract, --target, and --projection
negotiated workspace-overlay START requires exactly --base-ref and --workspace-overlay
review %s repeats --%s
review start --target-evidence does not hash to --target; the token and the identity come from different negotiations
review start --target-evidence requires --target
review start --target-evidence requires a negotiated --contract and --target
review start repeats --%s
review start with --base-ref omits dirty tracked changes; rerun with --committed-only to acknowledge committed-only review scope
review validate requires --gate: one of %s
reviewer result %d lens %q does not match selected lens %q
targeted validation requires original_criteria and correction_regression evidence
unexpected review start argument %q
unexpected review validate argument %q
unknown review command %q
unsupported review projection %q
unsupported reviewer lens %q
```

  The 18 entries that move to `internal/cli/review_facade_exec.go`, and the
  one added there, are listed in `cli-r1b.md` §4.5. The R1a writer edits the
  baseline file by hand (move the keys, keep it sorted) rather than
  regenerating it, so no unrelated entry changes.

  By-design markers in R1a (10): `world-action` on
  `errReviewTargetedValidationInconclusive` and on the negotiated START
  ambiguous-runtime refusal; `operator-knowledge` on the five
  `review start repeats --…` refusals, the plain `--agent` and `--locale`
  refusals, and the unbound targeted validation result. Every other refusal
  either names a runnable `lsh review` command line, wraps with `%w`, is a
  shared-constant reason that names one, or is frozen above. Error texts
  built by `Error()` methods are reported as unanalyzable. No field-carried
  refusal lives in R1a.
- **Named review continuations** (`review_named_continuation_test.go`):
  literals here name `lsh review start` (with `--lineage`, `--contract`,
  `--base-ref`, `--committed-only`, `--projection`, `--lenses`,
  `--lenses-reason`, `--target`, `--consent`, `--agent`), `lsh review
  validate --lineage`, and `lsh review status` with `--cwd`, `--contract`,
  `--next-transition`; every such flag must exist on that verb.
- **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**: the
  `--agent` values of 2.7 come from variables only.
  **`TestSourceStringsHaveNoRetiredWorkflowText`** applies.
- `internal/gofmtcheck` requires gofmt-clean files.

## 5. Tests

Existing tests around R1a (146 test files use one of its identifiers; the
main ones): `review_facade_test.go`, `review_failure_envelope_test.go` and
`review_status_lock_timeout_test.go` (envelopes and STATUS lock timeouts),
`review_status_timing_test.go`, `review_unexpected_fault_defect_report_test.go`,
`review_context_entrypoints_test.go`, `review_start_*_test.go`,
`review_consent_relay_test.go`, `review_candidate_decline*_test.go`,
`review_trace_test.go`, `review_start_context_test.go`,
`review_lens_selection_test.go`, `review_escalation_test.go`,
`review_request_context_test.go`, `review_disabled_*_test.go`,
`review_targeted_validator_admission_test.go`,
`review_reviewer_result_order_test.go`, `review_artifact_test.go` and the
lifecycle tests, `review_integration_contract_guard_test.go`, the
reviewtransaction guards, and the source scans of 4.5.

Added: `internal/cli/cli_r1_contract_test.go` (20 tests `TestContractR1…`,
shared with R1b). For R1a: every constant, the deadline selection and the
seam variables; the payload hash literals and pre-images; the exact usage of
start and validate and the root usage; dispatch refusals of both switches,
the plain route's unchanged errors, the collect-capture envelope and
operator text, and the dead-stdout join; the runner goroutine (success
buffering, abandonment without join, nil-after-deadline, the repair join and
the non-joining `--preflight`); every discovery error text; start context
errors and remedies; the result shapes and key orders; the negotiated
command and the consent follow-up; every START binding refusal reachable
before the repository and the two counters; validate refusals and both
emitters byte for byte, plus one run on a repository; the conversions,
lens names, severity, inconclusive texts, validation admission and the
reviewer result count/lens refusals; the stdin and policy readers; the
discovery helper on a fresh repository.

### Not pinned by a test

- `runReviewFacadeStart` from step 10 on: the dirty-tracked refusal, the
  intended-untracked refusals, the stale-target and empty-candidate
  branches, the direct-route refusal text, consent question and decline
  encoding, the zero-lens closure and the negotiated result (all covered by
  the existing start tests, not byte for byte here).
- `prepareCompactReviewerResults` causality downgrade and the canonical
  re-hash (covered by the lifecycle tests).
- `discoverCompactFacadeReview` with several leaves (the active and matching
  filters, the "multiple" refusal).
- `facadeValidationResult.compact` with a failed regression check.
- The race at the deadline in 2.2 (a success observed at the same instant as
  the deadline may be reported as a timeout, 6.3).
- The phase-timing branch of 2.2 (covered by `review_status_timing_test.go`).

## 6. Defects and oddities (pinned as-is)

1. **`review_facade_input_unix.go` is empty.** It held build-tagged stdin
   handling once; after the macOS trim it is only `package cli`. Keep it.
2. **A dead sentinel.** `errFacadeArtifactManifestInputNotRegular` is never
   used, but its literal is a frozen refusal baseline entry; deleting it
   makes the ratchet report a stale entry.
3. **Deadline race.** When the runner's result and the deadline are both
   ready, `select` picks either; a picked deadline reports a timeout and drops
   the runner's successful output. A runner returning `nil` after the deadline
   is always a timeout.
4. **`--target-evidence` is never counted.** The counter of 2.6 does not
   list it, so the plain-route refusal
   `review start --target-evidence requires a negotiated --contract and --target`
   and the negotiated `review start repeats --target-evidence` can never
   fire: the plain route silently ignores the flag, and a repeated value is
   validated as its last occurrence.
5. **Transport admission runs before the route check.** On the plain route a
   single unknown `--agent` is refused as
   `review_transport_capability_unsupported` before the binding check can say
   `--agent requires a negotiated --contract`; a known one reaches that
   refusal. With two `--agent` values on the plain route the admission is
   skipped.
6. **`Hint` is never set** by production code, and the `resumed` action is
   immediately overwritten by `replayed` (a replayed START always reports
   `replayed`).
7. **The usage line is incomplete**: every dispatched verb is listed except
   `stop-hook`, which is dispatched but never printed; `mode` and `consent`
   appear only in the prose, because `internal/app` handles them before
   `RunReview` is called.
8. **`runReviewCommand` does not know the four context verbs**: called
   directly with `start`, `status`, `repair` or `validate` it answers
   `unknown review command`.
9. **`reviewFacadeBuildStartSnapshot` is a test seam no test uses** besides
   the contract test's nil check.
10. **`facadeValidationResult.native` is production code reachable only from
    tests** (deadcode baseline entry).
11. **Follow-up quoting is uneven**: `--cwd`, `--policy`, `--trace` and the
    untracked arguments are shell-quoted, `--lineage`, `--base-ref`,
    `--target-evidence`, `--agent` and `--locale` are not; the negotiated
    start command quotes nothing.
12. **The boolean parameter of `discoverCompactFacadeReview` is ignored.**
13. **The plain route has no deadline**: only negotiated invocations run under
    `reviewFacadeOperationDeadline`; collect captures and plain verbs can run
    unbounded.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_assess_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_consent_relay_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_escalation_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_facade_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_integration_contract_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_lens_selection_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_offer_absence_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_request_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_reviewer_result_order_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_timing_test.go` | deleted; rewritten as `internal/cli/review_status_phase_timings_test.go` (`tests-k24.md`) |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_trace_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_unexpected_fault_defect_report_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/compact_reviewer_capture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/legacy_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
