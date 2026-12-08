# Package `internal/cli`, unit R4: behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags):
`review_operation_contract.go`, `review_printed_command.go`,
`review_transport_admission.go`, `review_transport_capability.go`,
`review_defect_report.go`. The rest of the package is not part of the unit
and must keep compiling against it; section 4 lists what it and the tests
rely on.

## 1. Purpose

The unit owns the **machine-readable failure and operation envelopes** of the
negotiated review integration, the **operation registry** they are derived
from, the **runtime admission gates** for review transport, and the
**defect report** written for unanticipated faults:

| Surface | Entry points | What it does |
|---|---|---|
| operation registry | `reviewIntegrationOperationRegistry` and its lookups | one row per review verb: operation name, label, route class, flag shape, mutation and timeout truth |
| failure envelope | `ReviewIntegrationFailure`, `newReviewIntegrationFailure`, `Validate`, `emitReviewIntegrationFailure` | classifies any native error into the `lsh.review-integration.failure/v2` document |
| contract routing | `reviewIntegrationFailureRoute`, `reviewIntegrationNegotiation` | decides whether an invocation is negotiated and refuses a bad `--contract` before anything runs |
| preflight refusals | `reviewPreflightError`, `reviewPreflightRefusal`, `reviewPreflightRefusalWithContinuation`, the `reviewPreflight…Reason` values | typed "nothing started" refusals with a closed classification |
| stop continuations | `ReviewStopContinuation`, `managedAssetsContinuation`, `validateManagedAssetsContinuation`, `validateCorrectionReleaseContinuation` | the one runnable follow-up a stop may carry (`sync` or `abandon`) |
| operation envelope | `ReviewIntegrationOperationResult`, `encodeReviewIntegrationOperation` | the `lsh.review-integration.operation/v2` success document (today only for `review.validate`) |
| printed commands | `SplitPrintedCommandWords`, `ReviewOperationFlagSurface` | exported helpers that `internal/app` tests use to check documented invocations |
| transport gates | `authorizeReviewTransportCapability`, `reviewRuntimeWithImmutableTransport`, `reviewImmutableRuntimeCapability` | admit only runtimes whose compiled manifest supports review transport and immutable receipt review |
| defect report | `reviewScrubDefectReportField`, `reviewUnexpectedFaultDefectReportClause`, `reviewAppendUnexpectedFaultDefectClause` | the privacy gate for caller-visible prose and the Markdown report saved for residue faults |

Outside the package, only `internal/app/documented_invocation_test.go` uses the
unit (`cli.SplitPrintedCommandWords`, `cli.ReviewOperationFlagSurface`).
The bench module has its own copy of the word splitter (`bench/journeys.go`)
and cannot import this one; the two grammars must stay identical.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | `Replayability` and its four values; typed errors matched by the classifier (`RDDDisabledError`, `CompactRecoveryAuthorizationInexactError`, `CompactAtomicStartConflictError`, `ErrStoreLockContended`, `CompactRevisionConflictError`, `StoreLockPreAcquisitionError`, `GitCommandTimeoutError`, `GitCommandError`, `GitProcessControlError`, `AuthorityLockTimeoutError`, `AuthorityLockCancelledError`, `GateTargetResolutionError`); `GateScopeChangeDiagnostics`, `GateKind` and the five gate values, `GateAllow`, `GateScopeChanged`; `OpenRepositoryIdentityLease` (Git common directory of the defect report) |
| `internal/agents/capabilitymanifest` | `ForAgent`, `AgentCapabilityManifest.Advertises`, `.Validate`, `ContractReviewTransportV1`, `ContractImmutableReviewExecutorV1`, `ErrUnsupportedAgent` (wrapped, not matched) |
| `internal/catalog` | `AllAgents` (order of the supported-runtime list) |
| `internal/model` | `AgentID`, `AgentClaudeCode` |
| standard library | `encoding/json`, `flag`, `regexp`, `strconv`, `reflect`, `crypto/sha256`, `encoding/hex`, `runtime`, `runtime/debug`, `sort`, `os`, `path/filepath`, `time`, `context`, `errors`, `fmt`, `bytes`, `io`, `strings` |

### 1.1 Schemas and identifiers

| Constant | Value |
|---|---|
| `ReviewIntegrationOperationSchemaV2` | `lsh.review-integration.operation/v2` |
| `ReviewIntegrationOperationSchemaIDV2` | `https://lsh.dev/contracts/review-integration/v2/schemas/operation.schema.json` |
| `ReviewIntegrationFailureSchemaV2` | `lsh.review-integration.failure/v2` |
| `ReviewIntegrationFailureSchemaIDV2` | `https://lsh.dev/contracts/review-integration/v2/schemas/failure.schema.json` |
| `ReviewIntegrationOperationValidate` | `review.validate` |
| `ReviewMutationNotStarted` / `ReviewMutationUnknown` / `ReviewMutationCommitted` | `not_started` / `unknown` / `committed` (type `ReviewMutationOutcome string`) |
| `reviewIntegrationInvalidRequestCode` | `invalid_request` |
| `reviewIntegrationGenericPreflightMessage` | `The negotiated review request is invalid.` |
| `reviewPreflightStaleTargetCode` | `stale_target_identity` |
| `reviewPreflightStaleTargetMessage` | `The negotiated review request no longer matches the live workspace snapshot; re-derive the exact next transition before retrying.` |
| `reviewTransportCapabilityUnsupportedCode` | `review_transport_capability_unsupported` |
| `reviewImmutableTransportUnsupportedCode` | `immutable_review_transport_unsupported` |
| `reviewIntegrationFailureCauseLimit` | `4000` (runes) |
| `reviewDefectReportDirName` | `defect-reports` |
| `reviewDefectReportRedactionMarker` | `<redacted>` (also used by `review_facade.go` as a path placeholder) |
| `reviewToolFaultDefectClausePrefix` | ` A defect report was saved at ` (leading space) |

The two schema literals must stay in this unit's production source:
`TestEveryDocumentedSchemaIdentityIsImplemented` looks for every schema id
`docs/review-integration.md` documents, and this file is their only carrier.
The published JSON schemas live in
`contracts/review-integration/v2/schemas/failure.schema.json` and
`operation.schema.json`; the shipped failure schema's `operation` enum lists
the five negotiated operations plus `review.capture-correction-plan`,
`review.capture-result`, `review.capture-refuter` and
`review.capture-validation` (see 6.3).

**Failure document** (`ReviewIntegrationFailure`), JSON keys in this order;
`omitempty` keys are marked `?`:

```text
schema, contract, operation, phase, code, message, mutation_outcome,
authority_applicability, retry_safe, replayability, lineage_id?,
target_identity?, request_digest?, progress_identity?, required_inputs,
next_action, cause_category?, cause?, context?, continuation?
```

`required_inputs` is never omitted (an empty list encodes as `[]`). `context`
is a `ReviewIntegrationFailureContext` with exactly one of
`scope_change` (`ReviewIntegrationScopeChange`) or `target_drift`
(`ReviewIntegrationTargetDrift`), both `omitempty` pointers:

```text
scope_change: expected{candidate_tree, paths_digest}, actual{candidate_tree, paths_digest},
              differing_path_count, differing_paths_digest, predecessor_lineage_id,
              predecessor_revision, recovery_operation, recovery_required_inputs
target_drift: expected{kind, projection, base_tree?, candidate_tree, paths_digest},
              actual{same shape}, differing_components
```

The negotiated components type is `ReviewIntegrationNegotiatedComponents`
(only `base_tree` is `omitempty`); the scope target type is
`ReviewIntegrationScopeTarget`.

**Continuation** (`ReviewStopContinuation`), keys in order:
`operation, command, agent?, stale_assets?, detail?`.

**Operation document** (`ReviewIntegrationOperationResult`), keys in order:
`schema, contract, operation, result` (`result` is a `json.RawMessage`).

Both documents are written through the package helper `encodeReviewJSON`
(`review.go`): two-space indentation plus a trailing `\n`.

## 2. Behavior

### 2.1 The operation registry

`reviewIntegrationOperationRegistry` is an ordered slice of
`reviewIntegrationOperationMetadata{Command, Operation, Label, Negotiated,
CollectCapture, ValueFlags, BoolFlags, IntFlags, MutatesAuthority,
JoinOnTimeout, TimeoutRetryable, ReadOnlyFlag}`. Rows, in order (unlisted
fields are zero):

| Command | Operation | Label | Class | Value flags | Bool flags | Int flags | Other |
|---|---|---|---|---|---|---|---|
| `capabilities` | `review.capabilities` | `Review CAPABILITIES` | negotiated | | | | |
| `assess` | `review.assess` | `Review ASSESS` | verb only | | | | |
| `capture-correction-plan` | `review.capture-correction-plan` | `Review CAPTURE-CORRECTION-PLAN` | collect | cwd, repository-context, lineage, target, expected-revision, request-hash | | correction-lines | mutates |
| `capture-refuter` | `review.capture-refuter` | `Review CAPTURE-REFUTER` | collect | cwd, repository-context, lineage, target, expected-revision, agent | execute | | mutates |
| `capture-result` | `review.capture-result` | `Review CAPTURE-RESULT` | collect | cwd, repository-context, lineage, target, lens, expected-revision, subject-hash, agent, input | preflight | order | mutates; read-only flag `preflight` |
| `capture-unachievable` | `review.capture-unachievable` | `Review CAPTURE-UNACHIEVABLE` | collect | cwd, repository-context, lineage, target, expected-revision, request-hash, reason, detail | withdraw | | mutates |
| `capture-validation` | `review.capture-validation` | `Review CAPTURE-VALIDATION` | collect | cwd, repository-context, lineage, target, expected-revision, request-hash, agent | execute | | mutates |
| `acknowledge-approved` | `review.acknowledge-approved` | `Review ACKNOWLEDGE-APPROVED` | verb only | | | | |
| `recover` | `review.recover` | `Review RECOVER` | verb only | | | | |
| `repair` | `review.repair` | `Review REPAIR` | negotiated | cwd, lineage, actor, reason | preflight | | mutates; join on timeout; read-only flag `preflight` |
| `start` | `review.start` | `Review START` | negotiated | cwd, agent, target, target-evidence, lineage, policy, request-context, escalate-item, escalate-reason, lenses, lenses-reason, focus, base-ref, projection, trace, consent, locale, untracked-scope, intended-untracked, expected-untracked-inventory | committed-only, workspace-overlay | | mutates |
| `status` | `review.status` | `Review STATUS` | negotiated | cwd, agent, lineage, projection, base-ref, base-tree, gate, recovery-successor-lineage, recovery-reason, recovery-actor, recovery-authorization, repair-actor, repair-reason, repair-authorization, untracked-scope, intended-untracked, expected-untracked-inventory, request-context, escalate-item, escalate-reason, lenses, lenses-reason | committed-only, workspace-overlay, action-eligibility, next-transition, phase-timings | | timeout retryable |
| `validate` | `review.validate` | `Review VALIDATE` | negotiated | cwd, lineage, gate, base-ref, pre-pr-ci-attestation, policy, release-configuration, release-generated, release-provenance, release-publication-boundary, release-evidence-freshness | | | |

"Negotiated" sets `Negotiated`; "collect" sets `CollectCapture`; flag lists
keep the order shown. The operation-name constants come from other files
(`reviewCaptureCorrectionPlanOperation` and friends, section 4.2); their
values are the operation column. The whole table is pinned row by row in the
contract test.

Lookups:

- `reviewIntegrationOperationByCommand(command)`: the first row whose
  command matches **and** is negotiated; verb-only and collect rows answer
  `false`.
- `reviewIntegrationOperationByName(operation)`: any row by operation name.
- `reviewCollectCaptureOperationByCommand(command)`: only collect rows.
- `reviewIntegrationOperationNames()`: the negotiated operations in table
  order: `review.capabilities, review.repair, review.start, review.status,
  review.validate` (the published capabilities `operations` array; its length
  is a pinned contract).
- `validReviewIntegrationFailureOperation(op)`: true for negotiated and
  collect rows (ten operations), false for verb-only rows and unknown names.
- `reviewLockOperationLabel(op)`: the row label, else `Review operation`.
- `reviewIntegrationGatesInOrder` / `reviewIntegrationGateNames()`:
  `post-apply, pre-commit, pre-push, pre-pr, release`;
  `validReviewIntegrationGate` is membership in that list (case-sensitive).

### 2.2 Flag shapes and safe argument extraction

`reviewIntegrationOperationFlagShape(operation)` maps flag name to
`reviewIntegrationFlagKind` (`reviewIntegrationValueFlag` = 0,
`reviewIntegrationBoolFlag` = 1, `reviewIntegrationIntFlag` = 2): `contract`
plus the row's value flags as value, the bool flags as bool, the int flags as
int, and `h` and `help` as bool (an unknown operation gets just those three).

`safeReviewIntegrationArguments(operation, args)` returns `(values, valid)`
without ever failing loudly. It walks `args` from the start:

1. Stop (still valid) at `--`, at an empty argument, at `-`, or at the first
   argument not starting with `-`.
2. Strip one or two leading dashes; split at the first `=` into name and an
   inline value.
3. A name not in the shape: invalid, stop.
4. Bool: an inline value must parse with `strconv.ParseBool` (invalid and stop
   otherwise, but the raw value is still stored); without one the value is
   `true`.
5. Value or int: without an inline value take the next argument (invalid and
   stop when none); an int value must parse with `strconv.Atoi` (invalid and
   stop otherwise, the raw value still stored).
6. A later occurrence of the same name overwrites the earlier value.

Values collected before the point of failure stay in the map.

`safeReviewIntegrationLineage(operation, args)`: the `lineage` value when the
whole argument list is valid and the value passes
`validReviewIntegrationLineage`, else `""`.

`validReviewIntegrationLineage(v)`: 1 to 128 bytes of `a-z`, `0-9` and `-`,
not starting or ending with `-`, no `--`.

`reviewIntegrationContractArgument(args)` and the general
`reviewNamedArgument(args, name)` scan every argument (no stop rules):
`--name=value` sets `(true, value, false)`; a bare `--name` takes the next
argument as its value (even one that starts with `--`) or, when it is last,
returns `(true, "", true)` immediately; the last occurrence wins; the single
dash form is not recognized.

`reviewIntegrationOperationMutates(metadata, args)`: false when the row does
not mutate authority; true when it has no read-only flag; true when the
arguments are invalid; otherwise true unless the read-only flag's value
parses as boolean `true` (an absent flag means mutating).

`reviewIntegrationTimeoutRetryable(metadata, args)`: true only when the row is
timeout retryable, does not mutate for these arguments, the arguments are
valid, and no provided flag name starts with `repair-` or `recovery-`.

### 2.3 Contract routing

`reviewIntegrationFailureRoute(args)` → `(operation, negotiated, failure)`,
where `args[0]` is the verb:

1. No arguments, or a verb with no negotiated row: `("", false, nil)`.
2. Scan the rest with `reviewIntegrationContractArgument`. A verb other than
   `capabilities` without any `--contract`: `(operation, false, nil)`.
3. `capabilities` without `--contract` counts as the current contract.
4. Otherwise the route is negotiated and, when the contract is unusable, a
   preflight failure (2.5) is returned, its lineage taken from
   `safeReviewIntegrationLineage(operation, rest)`:

| Condition | Code | Message |
|---|---|---|
| a trailing `--contract` with no value | `invalid_request` | `The negotiated review request is invalid.` |
| empty value | `empty_contract` | `The review integration contract cannot be empty.` |
| any value but `lsh.review-integration/v2` | `unsupported_contract` | `The requested review integration contract is not supported.` |

5. A usable contract: `(operation, true, nil)`.

`reviewIntegrationNegotiation(flags, contract)`: `(false, nil)` when the flag
set never saw `--contract` (`reviewFlagWasProvided`, which uses
`FlagSet.Visit`, so a default value does not count); otherwise
`validateReviewIntegrationContract(contract)` (owned by
`review_capabilities.go`; its error is returned unchanged) and `(true, nil)`.

### 2.4 Preflight refusals

`reviewIntegrationPreflightError{cause, reason *reviewPreflightReason,
continuation *ReviewStopContinuation}`: `Error()` is the cause's text,
`Unwrap()` the cause. Constructors return `nil` for a nil cause:

- `reviewPreflightError(err)`: no reason.
- `reviewPreflightRefusal(reason, err)`: a copy of `reason`.
- `reviewPreflightRefusalWithContinuation(reason, err, continuation)`: plus the
  continuation pointer (not copied).

`classification()` returns the stored reason, or
`{Code: invalid_request, Message: <generic>, NextAction: correct_request}`.

`reviewPreflightReason{Code, Message, RequiredInputs, NextAction, Context,
RetrySafeFalse}`. The static reasons (none carries a context or
`RetrySafeFalse`):

| Variable | Code | Next action | Required inputs | Message |
|---|---|---|---|---|
| `reviewPreflightStaleTargetReason` | `stale_target_identity` | `review.status` | | the stale-target constant (1.1) |
| `reviewPreflightUntrackedScopeReason` | `untracked_scope_undiscoverable` | `stop` | | `The untracked review scope could not be discovered from the repository working tree; the cause names the blocking path and the way out.` |
| `reviewPreflightManagedAssetsReason` | `managed_assets_outdated` | `stop` | | `Managed reviewer assets are outdated; synchronize them before starting review.` |
| `reviewPreflightDirectRouteUncompletableReason` | `direct_start_uncompletable` | `review.start` | | `The direct (non-negotiated) review start route cannot host a completable review: no reviewer lens can capture a result against the lineage it would create. Rerun with the negotiated contract form.` |
| `reviewPreflightEmptyCandidateReason` | `empty_candidate_scope` | `correct_request` | `base_ref` | `The review candidate has no pending changes to freeze; name the base to compare against before retrying.` |
| `reviewPreflightCaptureBindingMismatchReason` | `capture_binding_mismatch` | `review.status` | | `The capture binding does not match the current review authority; re-derive the exact next transition before retrying.` |
| `reviewPreflightSlotOccupiedReason` | `reviewerResultSlotOccupiedCode` (`reviewer_result_slot_occupied`) | `review.status` | | `A different reviewer result already occupies this immutable slot; re-derive the exact next transition before retrying.` |
| `reviewPreflightProviderCaptureRefusedReason` | `provider_capture_result_refused` | `review.status` | | `The provider role capture result was refused on both admission attempts; the provider, not the request, produced a malformed result.` |
| `reviewTransportCapabilityUnsupportedReason` | `review_transport_capability_unsupported` | `stop` | | ``The active runtime does not advertise review transport capability; to keep working without receipt review here, run `lsh review mode disable --scope clone --cwd <repo>`.`` |
| `reviewImmutableTransportUnsupportedReason` | `immutable_review_transport_unsupported` | `stop` | | ``The active runtime cannot provide immutable receipt-review transport; to keep working without receipt review here, run `lsh review mode disable --scope clone --cwd <repo>`.`` |

### 2.5 Building a failure

`newReviewIntegrationPreflightFailure(operation, code, message)`: schema v2,
contract `lsh.review-integration/v2`, phase `preflight`, outcome
`not_started`, applicability `not_evaluated`, retry safe, `not_replayable`,
required inputs `[]`, next action `correct_request`.

`newReviewIntegrationFailure(operation, args, runErr)` starts from the
**residue default**:

```text
phase native_running, code operation_outcome_unknown,
message "The negotiated review operation failed without authoritative mutation evidence.",
outcome unknown, applicability not_evaluated, retry_safe false,
replayability status_required, required_inputs [], next_action review.status,
lineage_id = safeReviewIntegrationLineage(operation, args),
cause = reviewIntegrationFailureCause(runErr)
```

Then the first matching branch, in this order, rewrites it. Columns: phase,
outcome, applicability, retry safe, replayability, required inputs, next
action. Fields a row does not mention keep the default (in particular the
cause, which is the scrubbed text of the **whole** chain, unless the row says
"typed cause", meaning the scrubbed text of the matched typed error only).

| # | Match | Code | Phase / outcome / applicability / retry / replay / inputs / next | Message and extras |
|---|---|---|---|---|
| 1 | `errors.Is(errReviewDeclinedForCandidate)` | `review_declined` | pre_native / not_started / not_evaluated / true / not_replayable / [] / review.start | `The operator declined the one-time review consent for this candidate; nothing was persisted.` |
| 2 | `*RDDDisabledError` | `review_disabled` | pre_native / not_started / not_evaluated / false / not_replayable / [] / stop | `Receipt-driven development is disabled; this operation never started.`; typed cause (it names the exact enable command) |
| 3 | `*CompactRecoveryAuthorizationInexactError` | `escalated_recovery_authorization_inexact` | pre_native / not_started / current_target / false / manual_action_required / (default) / repairable: review.repair, else stop | repairable: `The escalated recovery authority carries a schema-prefixed authorization that does not match the exact binding; run review repair to derive the provider-owned disposition.`; else `The escalated recovery authority carries an authorization that does not match the exact binding; no advertised repair operation admits this shape.` |
| 4 | `*CompactAtomicStartConflictError` | `atomic_start_conflict` | pre_native / not_started / current_target / true / not_replayable / [] / correct_request | `The exact START binding conflicts with the active authority at this lineage; no authority was changed.`; lineage replaced by the error's lineage when that is valid; typed cause |
| 5 | `*reviewStartContextError` (`review_facade.go`) | `candidate_context_unavailable` | not selected: pre_native / not_started / not_evaluated / false / manual_action_required / [] / stop; selected: native_committed / unknown / current_target / false / status_required / [lineage_id] / review.status | lineage = the error's `LineageID`, unvalidated (6.5); message `reviewStartContextFailureMessage(headline, reviewStartContextBoundRemedy(cause))` with headline `Frozen candidate context could not be rendered before START authority creation.` or `Frozen candidate context could not be rendered for the selected durable START authority.` |
| 6 | `errors.Is(ErrStoreLockContended)` | `authority_lock_contention` | pre_native / not_started / not_evaluated / true / not_replayable / (default) / retry_with_bounded_backoff | `<label> lost a transient race for the authority lock; nothing was evaluated or written, so retry.` |
| 7 | `*CompactRevisionConflictError` | `authority_revision_conflict` | pre_native / not_started / current_target / true / not_replayable / (default) / retry_with_bounded_backoff | `<label> lost the authority revision to a concurrent writer; this operation published nothing, so retry.`; lineage from the error only when the arguments gave none and it is valid; typed cause |
| 8 | `*StoreLockPreAcquisitionError` | `store_lock_unavailable` | pre_native / not_started / not_evaluated / true / manual_action_required / (default) / retry_with_bounded_backoff | `The authoritative review store lock could not be acquired before review authority mutation: ` + the typed error's raw text (6.4) |
| 9 | `*GitCommandTimeoutError` with `Aggregate` | timeout failure (2.6) | | |
| 9b | `*GitCommandTimeoutError` otherwise | `git_command_timeout` | pre_native / not_started / not_evaluated / false / manual_action_required / (default) / stop | `A bounded Git subprocess timed out before review authority mutation.`; typed cause |
| 10 | `*GitCommandError` | `reviewGitTrustRefusalCode` when `reviewGitOwnershipRefusal` (both `review_incident.go`) says so, with message `reviewGitTrustRefusalAction`; else `git_command_failed` | pre_native / not_started / not_evaluated / false / manual_action_required / (default) / stop | else-message `A Git subprocess failed before review authority mutation.`; typed cause |
| 11 | `*GitProcessControlError` | `git_command_failed` | pre_native / not_started / not_evaluated / false / manual_action_required / (default) / stop | `A Git subprocess could not be started or controlled before review authority mutation: ` + the typed error's raw text; typed cause |
| 12 | `errors.Is(context.DeadlineExceeded)` | timeout failure (2.6) | | |
| 13 | `*reviewIntegrationPreflightError` | the classification code | a **fresh** preflight failure (2.5 first paragraph) with the default's schema, contract and lineage; inputs = a copy of the reason's (never nil); next = the reason's; retry false when `RetrySafeFalse` or when the code is one of the two transport codes | message = the reason's; context = the reason's when set; cause = scrubbed text of the preflight error; continuation = the refusal's |
| 14 | `*AuthorityLockTimeoutError` or `*AuthorityLockCancelledError` | timeout: `authority_lock_timeout`; cancelled: `authority_lock_cancelled` | pre_native / not_started / not_evaluated / (timeout present) / manual_action_required / (default) / timeout: retry_with_bounded_backoff, cancelled: stop | `<label> could not acquire the authority lock within the bounded wait.` or `<label> authority lock acquisition was cancelled.` (see 6.6 for a chain holding both) |
| 15 | `*GateTargetResolutionError` | `target_resolution_failed` | pre_native / not_started / not_evaluated / true / not_replayable / [base_ref] / correct_request | `The publication target cannot be resolved; configure an upstream or pass --base-ref <remote>/<branch>.` |
| 16 | `ReviewGateDeniedError` (matched **by value**, `review.go`) | `gate_` + result with `-` replaced by `_` | preflight / not_started / current_target / true / manual_action_required / (default) / `reviewGateAction(result)` | `The review delivery gate denied the current target.`; context = `publicReviewScopeChangeContext` when the gate is named and scope diagnostics exist; for result `scope-changed` with diagnostics: retry false and inputs = a copy of the diagnostics' recovery inputs (also when the gate is unnamed); lineage from the arguments when present |
| 17 | `*ReviewReceiptDiscoveryError` (`review_facade.go`) | the discovery kind | pre_native / not_started / unrelated / false / manual_action_required / (default) / stop, then per kind below | `No unique exact review receipt applies to the live gate target.` unless overridden |
| 18 | operation is `review.capabilities`, `review.status` or `review.validate` | `operation_failed` | pre_native / not_started / (default not_evaluated) / true / not_replayable / (default) / retry | `The negotiated read-only review operation failed safely.`; cause kept |
| 19 | anything else | `operation_outcome_unknown` | the residue default | cause re-set to the same value |

`<label>` is `reviewLockOperationLabel(operation)`.

Discovery kinds (row 17):

| Kind (value) | Changes |
|---|---|
| `receipt_missing` | applicability not_evaluated; next review.start |
| `receipt_unrelated` | message `No approved review receipt covers this candidate; review it with lsh review start.`; next review.status |
| `receipt_scope_changed` | when the error has a gate context: context = `publicReviewScopeChangeContext(context.ScopeChange)`, applicability current_target, and inputs = the projected recovery inputs when a scope change was projected; always next explicit-maintainer-action |
| `receipt_ambiguous`, stale-only | applicability not_evaluated; message `No terminal review receipt governs this candidate.`, followed by ` A prior lineage is available for optional recovery instead of a fresh review: <candidates joined by ", ">.` when candidates exist; next review.start; inputs [] |
| `receipt_ambiguous`, otherwise | applicability ambiguous; inputs [lineage_id]; next review.status |
| `authority_corrupted` | applicability corrupted; `cause_category` = the error's category |
| `remote_fetch_required` | message `The advertised publication base commit is not available locally; fetch the publication remote, then retry the same gate.`; applicability not_evaluated; retry true; next retry |
| `inventory_busy` | message `The review authority store is busy with a concurrent review operation; retry the same gate.`; applicability not_evaluated; retry true; next retry |
| `lock_holder_unverifiable` | message `The review authority store lock records a holder this host cannot verify; verify it on the recorded host, or remove the lock only if that machine is known idle.`; applicability not_evaluated; next explicit-maintainer-action |
| any other kind | the row defaults |

`publicReviewScopeChangeContext(nil)` is nil; otherwise a scope-change context
copying candidate trees and paths digests (never the path lists), counts,
digest, predecessor lineage and revision, recovery operation, and a copy of
the recovery inputs.

### 2.6 Timeout failures

`reviewOperationTimeoutFailure(failure, operation, args)` keeps everything it
is given (lineage, cause, schema) and sets code `operation_timeout`, message
`The negotiated review operation exceeded its aggregate time budget.`, then:

| Case | Phase / outcome / applicability / retry / replay / next |
|---|---|
| known row and `reviewIntegrationTimeoutRetryable` | pre_native / not_started / not_evaluated / true / not_replayable / retry |
| known row that mutates for these arguments | native_running / unknown / not_evaluated / false / status_required / review.status |
| otherwise (including an unknown operation) | pre_native / not_started / not_evaluated / false / manual_action_required / stop |

### 2.7 The cause field and report scrubbing

`reviewIntegrationFailureCause(err)`: `""` for nil; otherwise every `\r` in
`err.Error()` becomes `\n`, the result goes through
`reviewScrubDefectReportField` (so only the first line survives), and when it
is longer than 4000 runes it is cut to 4000 runes and trimmed of surrounding
white space.

**`reviewScrubDefectReportField(value)`**, the single privacy gate, exactly:

1. `""` is returned as is.
2. Everything from the first `\n` on is dropped (`\r` alone is not a line
   break here).
3. **Protect** every match of `lsh\.[A-Za-z0-9.-]+/v[0-9]+` (product contract
   and schema ids): each is replaced, in order, by a placeholder
   `"\x00" + <index> + "\x00"`.
4. **Redact environment assignments**: every match of
   `\b[A-Z][A-Z0-9_]{2,}=\S+` becomes `<redacted>`.
5. **Redact emails**: every match of
   `[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}` becomes `<redacted>`.
6. **Redact paths**: every match of ``(?:[A-Za-z]:)?[\\/][^\s"'`]+`` (an
   optional drive letter and colon, then a slash or backslash, then a run of
   characters that are not white space, double quote, single quote or
   backtick) becomes `<redacted>`. This catches absolute POSIX and Windows
   paths, the tail of relative paths (`src/main.go` becomes
   `src<redacted>`), `~`-rooted paths (`~<redacted>`), URLs
   (`file:///x` becomes `fil<redacted>`), UNC paths, and any word with a slash
   (`and/or` becomes `and<redacted>`).
7. Restore each placeholder (by index) to its protected identifier.
8. Trim surrounding white space.

Steps 4 to 6 run in that order, so an assignment whose value is an email or a
path is redacted whole by step 4. Nothing else is removed: tokens, hashes,
lower-case or two-letter `KEY=value` pairs, host names and plain words pass
unchanged. See 6.1 and 6.2 for the placeholder edge cases.

`reviewScrubDefectReportIdentifierValue(value)`: the field scrub, then the
whole value becomes `<redacted>` when the result still contains a space
character (only `' '`; a tab passes).

`reviewScrubDefectReportInput(input)`: `Operation`, `ReasonCode`,
`ErrorMessage` and `TerminalPrecondition` through the field scrub;
`StateIdentifiers` rebuilt only when non-empty (an empty map becomes nil),
keys through the field scrub and values through the identifier scrub (two keys
that scrub to the same text collide, 6.7).

### 2.8 Failure validation

`ReviewIntegrationFailure.Validate()`, first failure wins:

1. Schema not v2, contract not `lsh.review-integration/v2`, or
   `validReviewIntegrationFailureOperation` false:
   `invalid negotiated review failure identity`.
2. Code empty or not only `a-z`, `0-9`, `_` (`validReviewIntegrationFailureCode`);
   or the message empty, not equal to its trimmed form, longer than 240
   **bytes**, or containing `\r` or `\n`:
   `invalid negotiated review failure message`.
3. Phase not one of `preflight, pre_native, native_running, native_committed,
   reconciliation`: `invalid negotiated review failure phase`.
4. Outcome not one of the three: `invalid negotiated review mutation outcome`.
5. Applicability not one of `current_target, unrelated, ambiguous, corrupted,
   not_evaluated`: `invalid negotiated review authority applicability`.
6. Replayability not one of `not_replayable, exact_replay_safe,
   status_required, manual_action_required`:
   `invalid negotiated review failure replayability`.
7. Required inputs nil, or next action blank after trimming:
   `negotiated review failure action is incomplete`.
8. A non-empty cause containing `\r`/`\n` or longer than 4000 runes:
   `invalid negotiated review failure cause`.
9. An input outside `lineage_id, predecessor_lineage_id,
   expected_predecessor_revision, successor_lineage_id, disposition, reason,
   actor, incident, maintainer_authorization, base_ref`:
   `unsupported negotiated review failure input`.
10. Context present:
    - zero or two variants: `negotiated review failure context carries exactly one variant`;
    - scope change on an operation other than `review.validate`:
      `negotiated review scope context is not a gate denial`;
    - scope change whose code is not `gate_scope_changed` or
      `receipt_scope_changed`, count outside 0..1000000, a candidate tree not
      40 or 64 lower-case hex (`validReviewGitTree`), a digest, the
      differing-paths digest or the predecessor revision not
      `sha256:` + 64 hex (`validReviewCapabilitySHA256`), an invalid
      predecessor lineage, recovery operation not `review.recover`, required
      inputs not equal to the recovery inputs, or recovery inputs not exactly
      `predecessor_lineage_id, expected_predecessor_revision,
      successor_lineage_id, disposition, reason, actor`:
      `negotiated review scope-change diagnostics are incomplete`;
    - target drift on an operation other than `review.start` or a code other
      than `stale_target_identity`:
      `negotiated review target-drift context is stale-target scoped`;
    - target drift whose expected or actual components fail
      `validReviewTargetDriftComponents` (unit R5), with zero or more than five
      differing names, or with equal expected and actual:
      `negotiated review target-drift diagnostics are incomplete`;
    - a differing name outside `reviewTargetDriftComponentNames` (unit R5:
      `kind, projection, base_tree, candidate_tree, paths_digest`) or repeated:
      `negotiated review target-drift names an unknown component`.
11. Replay identity, any of: an invalid non-empty lineage; a non-empty target
    identity, request digest or progress identity that is not
    `sha256:` + 64 hex; a request digest without a lineage; a progress
    identity without a request digest or outside `review.repair`; a
    `review.repair` failure with a request digest but no progress identity:
    `invalid negotiated review failure replay identity`.
12. Outcome `unknown`: allowed only as status-required (retry false,
    `status_required`, next `review.status`) or as an exact repair replay
    (`review.repair`, retry true, `exact_replay_safe`, next `review.repair`,
    both digests set); else
    `unknown negotiated review mutation must require status or one bound repair replay`.
13. Replayability `exact_replay_safe` requires outcome `committed` (or
    `unknown` on `review.repair`), a lineage, a request digest, operation
    `review.repair`, inputs exactly `[lineage_id]`, next `review.repair`, and a
    progress identity; else `exact negotiated review repair replay is incomplete`.
14. Code `managed_assets_outdated` if and only if a continuation is present;
    else `managed_assets_outdated failures must carry exactly the sync continuation`.
15. A continuation that fails `validateManagedAssetsContinuation`:
    `invalid negotiated review failure continuation`.

`emitReviewIntegrationFailure(stdout, failure)`: a validation error is
returned as `validate negotiated review failure: %w` with nothing written;
otherwise `encodeReviewJSON`.

`ReviewIntegrationFailureError{Failure, cause, defectReportClause,
operatorMessage}` (built by `newReviewIntegrationFailureError(failure, cause)`
with empty decorations): `Error()` is
`<message> [<code>]<defectReportClause>` where `<message>` is
`operatorMessage` when non-empty, else `Failure.Message`; `Unwrap()` returns
the cause. `review_facade.go` sets the two unexported decorations directly.

### 2.9 Stop continuations

`managedAssetsBareExecutableClass` = `[A-Za-z0-9/._+=@:,-]+`;
`managedAssetsBareExecutable` is that class anchored at both ends.

- `managedAssetsExecutableToken(path)`: the path unchanged when it matches the
  bare class; otherwise wrapped in single quotes with each `'` written as
  `'\''` (an empty path becomes `''`). Double quotes are never produced.
- `managedAssetsExecutableIdentity(path)`: non-empty and free of `\r`/`\n`.
- `managedAssetsArgvZeroIdentity(path)`: that plus `filepath.IsAbs`.
- `managedAssetsContinuationExecutable()`: the token of
  `reviewManagedAssetsExecutablePath()` (a package variable defaulting to
  `os.Executable`, replaced by tests) when it succeeds with an acceptable
  identity; else the token of `os.Args[0]` when present and an acceptable
  absolute identity; else `lsh`.
- `managedAssetsContinuation(agent, staleAssets)`: agent trimmed; command
  `<executable> sync`, plus ` --agent <agent>` when the agent is non-empty;
  `{Operation: sync, Command, Agent}`; `StaleAssets` is a copy, set only when
  the input is non-empty.

Command patterns (Go regexps; `X` stands for the executable alternatives
`(?:<bare class>|"(?:[^"\\\r\n]|\\.)*"|'(?:[^'\r\n]|'\\'')*')`):

```text
managedAssetsContinuationCommandPattern       ^X sync(?: --agent \S+)?$
correctionReleaseContinuationCommandPattern   ^X review abandon --cwd X$
```

The first must equal the pattern of the published
`managed_assets_continuation.command` in `failure.schema.json`.

- `validManagedAssetsContinuationCommand(cmd)`: no `\r`/`\n` and a match.
- `validateManagedAssetsContinuation(c)`: nil, an operation other than `sync`,
  or an invalid command: `invalid managed-assets continuation command`; a
  command that does not end with ` sync` (no agent) or
  ` sync --agent <agent>`: `managed-assets continuation command and agent differ`.
  Stale assets and detail are not checked.
- `validateCorrectionReleaseContinuation(c)` (used by
  `review_status_contract.go`): nil, an operation other than `abandon`, or a
  blank detail: `invalid correction release continuation`; `\r`/`\n` in the
  command: `correction release continuation command is not a single line`; no
  pattern match: `invalid correction release continuation command`; non-empty
  stale assets: `correction release continuation carries managed-asset evidence`.
  The agent is not checked.

### 2.10 The operation envelope

`encodeReviewIntegrationOperation(stdout, negotiated, operation, legacy,
public)`: not negotiated → `encodeReviewJSON(stdout, legacy)`. Negotiated →
marshal `public` (`encode negotiated <operation> result: %w`), wrap it in the
v2 envelope, validate (`validate negotiated <operation> result: %w`), encode.
Nothing is written on failure.

`ReviewIntegrationOperationResult.Validate()`, in order:

1. Wrong schema or contract, or an empty result:
   `invalid negotiated review operation identity`.
2. The result does not parse as JSON:
   `parse negotiated review operation result: %w`.
3. Not an object: `negotiated review operation result must be an object`.
4. `forbiddenReviewIntegrationResultField` finds a key, at any depth inside
   objects and arrays, whose lower-cased form is `model`, `provider`,
   `profile`, `cwd`, `repository`, `path`, or ends with `_path`:
   `negotiated review operation result contains private field %q` (the key as
   written; with several, map iteration decides which is named).
5. Operation `review.validate`: decode strictly into `ReviewValidateResult`
   (`review.go`) via `decodeStrictReviewIntegrationResult` (unknown fields
   refused: `decode negotiated review operation result: %w`; a second JSON
   value: `negotiated review operation result contains multiple JSON values`),
   then require schema `lsh.review-gate-result/v1` (`ReviewValidateSchema`),
   `allowed` exactly when the result is `allow`, non-blank action and reason, a
   context gate that is empty or valid, and a valid gate whenever allowed; else
   `negotiated validate result is inconsistent`.
6. Any other operation: `unsupported negotiated review operation %q`.

### 2.11 Printed commands

`SplitPrintedCommandWords(line)` inverts `reviewTransitionShellWord`. Reading
rune by rune:

- inside single quotes every rune is literal until the next `'`;
- outside quotes, `\` escapes the next rune (starting a word), `'` opens a
  quote (starting a word, so `''` yields one empty word), space, tab, `\n`
  and `\r` end the current word, and any other rune (double quotes included)
  is literal.

Result: a non-nil list (empty for a blank line). An open quote at the end:
`printed a command with an unterminated quote: %q` (the whole line); a
trailing escape: `printed a command with a trailing escape: %q`. Both return
a nil list.

`ReviewOperationFlagSurface(verb)`: for the first negotiated row with that
command, the set of its value, bool and int flag names (never `contract`,
`h`, `help`); `(nil, false)` when no negotiated row matches or the row
declares no flags (so `capabilities` answers false). Sizes today: `repair` 5,
`start` 22, `status` 27, `validate` 11.

### 2.12 Transport gates

`reviewImmutableRuntimeCapability(agent)` → `reviewImmutableRuntimePolicy{Eligible,
Transport, Refusal}`:

- any agent other than `claude-code`: `{false, unsupported, nil}`;
- `claude-code`: eligible; transport `claude_prompt_carried` when
  `capabilitymanifest.ForAgent` succeeds and the manifest advertises
  `ContractImmutableReviewExecutorV1`, else `unsupported`.

`Refusal` is never set by production code. `supportsImmutableReceiptReview()`
is `Transport == claude_prompt_carried` (constants
`reviewImmutableTransportUnsupported` = `unsupported`,
`reviewImmutableTransportClaudePromptCarried` = `claude_prompt_carried`, type
`reviewImmutableTransport string`).

`reviewTransportSupportedRuntimeIDs()`: the ids from `catalog.AllAgents()`, in
catalog order, whose policy supports immutable review: `[claude-code]` today.

`reviewTransportRefusalExitGuidance()`:
``; exit receipt-driven review with `lsh review mode disable --scope clone --cwd <repo>`; supported immutable review runtimes: `` +
the supported ids joined by `, `.

`reviewRuntimeWithImmutableTransport(agent)` → `(model.AgentID, error)`:

1. Blank, or not equal to its trimmed form: `the active review runtime is unknown`.
2. A policy refusal: returned as is.
3. Not eligible: `the active runtime is not eligible for immutable receipt review` + guidance.
4. Not supported: `the active runtime lacks immutable receipt-review transport` + guidance.
5. Otherwise the agent id.

`reviewRuntimeAgentCount(args)`: counts `agent` flags up to `--`. For each
argument it strips up to two leading dashes; an argument with no dash or that
is only dashes is skipped; the name is the part before `=`; for `agent`
without `=` the next argument is skipped as its value. Other flags never
consume their value, so `--lineage --agent` counts one.

`authorizeReviewTransportCapability(agent)` (the START admission gate): a
blank agent (after trimming) passes; otherwise, with
`reviewTransportCapabilityForAgent` (a package variable defaulting to
`capabilitymanifest.ForAgent`, replaced by tests) on the trimmed id:

```text
lookup error:      unrecognised review runtime capability claim for "<agent>": <%w lookup error><guidance>
not advertised:    runtime "<agent>" does not advertise review transport capability<guidance>
manifest invalid:  review transport capability manifest for "<agent>" is invalid: <%w validate error><guidance>
```

### 2.13 The defect report

`reviewDefectReportInput{Operation, ReasonCode, ErrorMessage,
TerminalPrecondition, StateIdentifiers map[string]string}`;
`reviewDefectReport{Version, Commit, OS, Arch, Input, Generated time.Time}`.

`reviewLshVersionAndCommit()`: version `dev` and commit `unknown` by default;
a trimmed `AppVersion` (`run.go`) other than empty or `dev` is the version;
otherwise, when build info exists and its main module version is neither
empty nor `(devel)`, that version without a leading `v`; the commit is the
build setting `vcs.revision` when present. Also used by
`doctor_tool_probe.go`.

`newReviewDefectReport(input)`: version and commit as above, `runtime.GOOS`,
`runtime.GOARCH`, the scrubbed input (2.7), and the current time in UTC.

`render()` produces exactly (placeholders in angle brackets; identifiers
sorted by key, one `key: value` line each):

````text
# Bug Description

lsh reached a tool-internal fault state (`<reason>`) that should never happen. <precondition>

## Steps to Reproduce

Not automatically captured. Re-run the operation that surfaced this:

```
<operation>
```

## Expected Behavior

The operation completes, or reports a caller-actionable stop.

## Actual Behavior

<error message>

## lsh Version

<version> (<commit>)

## Operating System

<os>/<arch>

## AI Agent / Client

Unspecified (filled automatically; edit if known)

## Affected Area

CLI (commands, flags)

## Logs / Error Output

```
reason_code: <reason>
<key>: <value>
generated_at: <generated, RFC 3339, second precision>
```
````

The text ends with the closing fence and one `\n`.

`reviewDefectReportFileName(reason, content)`: the reason with `a-z`, `0-9`
and `-` kept, `A-Z` lower-cased and every other rune replaced by `-`
(`tool-fault` when the reason is empty), then `-`, the first 12 hex digits of
SHA-256(content), and `.md`. Identical content collapses onto one file.

`writeReviewDefectReport(ctx, root, report)`: open the repository identity
lease for `root` (`resolve repository identity for defect report: %w`), create
`<GitCommonDir>/lsh/defect-reports` with mode 0700
(`create defect report directory: %w`), write the rendered text to the file
name above with mode 0600 (`write defect report: %w`), return the path. The
report is never in the working tree.

`reviewToolFaultDefectClause(path)`: ` A defect report was saved at <path>.`
(also used by `review_narration.go`).

`reviewGenerateToolFaultDefectReport(ctx, root, input)`: build, write, and
return the clause; any write error yields `""` (the original fault is never
masked).

`reviewUnexpectedFaultDefectReportClause(ctx, operation, args, failure)`
returns `""` unless the failure code is `operation_outcome_unknown` **and**
the operation has a registry row that mutates for these arguments (2.2).
Then:

- root: the trimmed `cwd` value from `safeReviewIntegrationArguments` (values
  parsed before an invalid argument still count), `.` when empty;
- input: operation `reviewDefectReportOperationShape(row command, operation, args)`,
  reason `operation_outcome_unknown`, error message = the failure's cause (its
  message when the cause is empty), precondition
  `a mutating review operation failed in a way no typed classification anticipated, so its true outcome is unknown to the tool`,
  identifiers `operation`, `phase`, and `lineage` when the failure has one.

`reviewDefectReportOperationShape(command, operation, args)`: `review
<command>` followed, only when the arguments are fully valid, by `--<name>`
for every parsed flag sorted by name (never a value).

`reviewAppendUnexpectedFaultDefectClause(ctx, operation, args, err)`: `nil`
for nil; `err` unchanged for an empty operation; otherwise classify with
`newReviewIntegrationFailure` (nothing is emitted), compute the clause, and
return `err` unchanged when it is empty, else `fmt.Errorf("%w%s", err, clause)`.

### 2.14 Files and environment

Reads `os.Executable`, `os.Args[0]`, `AppVersion`, build info, and the
repository identity (spawns `git` through `reviewtransaction`). Writes only
`<git common dir>/lsh/defect-reports/<name>.md` (0600, directory 0700).
Everything else is pure.

## 3. Rules shared with the rest of the package

- The failure envelope is the only machine channel for a negotiated or
  collect-capture failure; every refusal a caller can branch on travels as a
  code from a closed vocabulary, and the prose travels only in `cause`.
- Every caller-visible narrative derived from a native error passes
  `reviewScrubDefectReportField` (the cause and the defect report). The
  messages of rows 8 and 11 and `operatorMessage` are the exceptions (6.4).
- "Not started" is claimed only where the code path provably wrote nothing;
  the residue default claims an unknown outcome and sends the caller to
  STATUS.
- A continuation is attached to a failure only for `managed_assets_outdated`.
- Defect reports are written only for residue on mutating operations, and a
  failed save never changes the error or the envelope.

## 4. Seam

Built mechanically with a `go/types` scan of `./internal/cli` and its test
package, as in `cli-r2.md` §4. **210 entries in 4.1, 50 in 4.2** (the counts
include the uses by `cli_r4_contract_test.go`; without it 4.1 has 150).
Outside `internal/cli`: `internal/app/documented_invocation_test.go`
(`SplitPrintedCommandWords`, `ReviewOperationFlagSurface`).

### 4.1 Identifiers the unit defines and others use

Signatures a rewrite must keep:

```go
const ReviewIntegrationOperationSchemaV2, ReviewIntegrationOperationSchemaIDV2, ReviewIntegrationFailureSchemaV2, ReviewIntegrationFailureSchemaIDV2, ReviewIntegrationOperationValidate = ... // untyped string
type ReviewMutationOutcome string // ReviewMutationNotStarted, ReviewMutationUnknown, ReviewMutationCommitted
type reviewIntegrationOperationMetadata struct { Command, Operation, Label string; Negotiated, CollectCapture bool; ValueFlags, BoolFlags, IntFlags []string; MutatesAuthority, JoinOnTimeout, TimeoutRetryable bool; ReadOnlyFlag string }
var reviewIntegrationOperationRegistry []reviewIntegrationOperationMetadata
func reviewIntegrationOperationByCommand(command string) (reviewIntegrationOperationMetadata, bool)
func reviewIntegrationOperationByName(operation string) (reviewIntegrationOperationMetadata, bool)
func reviewCollectCaptureOperationByCommand(command string) (reviewIntegrationOperationMetadata, bool)
func reviewIntegrationOperationNames() []string
type reviewIntegrationFlagKind uint8 // reviewIntegrationValueFlag = 0, reviewIntegrationBoolFlag, reviewIntegrationIntFlag
func reviewIntegrationOperationFlagShape(operation string) map[string]reviewIntegrationFlagKind
func safeReviewIntegrationArguments(operation string, args []string) (map[string]string, bool)
func safeReviewIntegrationLineage(operation string, args []string) string
func validReviewIntegrationLineage(value string) bool
func reviewIntegrationContractArgument(args []string) (provided bool, value string, missing bool)
func reviewNamedArgument(args []string, name string) (provided bool, value string, missing bool)
func reviewIntegrationOperationMutates(metadata reviewIntegrationOperationMetadata, args []string) bool
func reviewIntegrationTimeoutRetryable(metadata reviewIntegrationOperationMetadata, args []string) bool
func reviewIntegrationFailureRoute(args []string) (string, bool, *ReviewIntegrationFailure)
func reviewIntegrationNegotiation(flags *flag.FlagSet, contract string) (bool, error)
func reviewFlagWasProvided(flags *flag.FlagSet, name string) bool
type ReviewIntegrationFailure struct { /* 1.1, Replayability is reviewtransaction.Replayability, Context *ReviewIntegrationFailureContext, Continuation *ReviewStopContinuation */ }
func (failure ReviewIntegrationFailure) Validate() error
type ReviewIntegrationFailureContext struct { ScopeChange *ReviewIntegrationScopeChange; TargetDrift *ReviewIntegrationTargetDrift }
type ReviewIntegrationTargetDrift struct { Expected, Actual ReviewIntegrationNegotiatedComponents; DifferingComponents []string }
type ReviewIntegrationNegotiatedComponents struct { Kind, Projection, BaseTree, CandidateTree, PathsDigest string }
type ReviewIntegrationScopeChange struct { Expected, Actual ReviewIntegrationScopeTarget; DifferingPathCount int; DifferingPathsDigest, PredecessorLineageID, PredecessorRevision, RecoveryOperation string; RecoveryRequiredInputs []string }
type ReviewIntegrationScopeTarget struct { CandidateTree, PathsDigest string }
type ReviewStopContinuation struct { Operation, Command, Agent string; StaleAssets []string; Detail string }
type ReviewIntegrationFailureError struct { Failure ReviewIntegrationFailure; cause error; defectReportClause string; operatorMessage string } // pointer receiver Error, Unwrap
func newReviewIntegrationFailureError(failure ReviewIntegrationFailure, cause error) *ReviewIntegrationFailureError
func newReviewIntegrationPreflightFailure(operation, code, message string) ReviewIntegrationFailure
func newReviewIntegrationFailure(operation string, args []string, runErr error) ReviewIntegrationFailure
func reviewOperationTimeoutFailure(failure ReviewIntegrationFailure, operation string, args []string) ReviewIntegrationFailure
func reviewIntegrationFailureCause(err error) string
func reviewLockOperationLabel(operation string) string
func publicReviewScopeChangeContext(scope *reviewtransaction.GateScopeChangeDiagnostics) *ReviewIntegrationFailureContext
func emitReviewIntegrationFailure(stdout io.Writer, failure ReviewIntegrationFailure) error
type reviewPreflightReason struct { Code, Message string; RequiredInputs []string; NextAction string; Context *ReviewIntegrationFailureContext; RetrySafeFalse bool }
type reviewIntegrationPreflightError struct { cause error; reason *reviewPreflightReason; continuation *ReviewStopContinuation } // pointer receiver Error, Unwrap, classification
func reviewPreflightError(err error) error
func reviewPreflightRefusal(reason reviewPreflightReason, err error) error
func reviewPreflightRefusalWithContinuation(reason reviewPreflightReason, err error, continuation *ReviewStopContinuation) error
var reviewManagedAssetsExecutablePath = os.Executable // func() (string, error); reassigned by tests
var managedAssetsBareExecutable *regexp.Regexp
func managedAssetsExecutableToken(path string) string
func managedAssetsExecutableIdentity(path string) bool
func managedAssetsArgvZeroIdentity(path string) bool
func managedAssetsContinuationExecutable() string
func managedAssetsContinuation(agent string, staleAssets []string) *ReviewStopContinuation
func validManagedAssetsContinuationCommand(command string) bool
func validateManagedAssetsContinuation(continuation *ReviewStopContinuation) error
func validateCorrectionReleaseContinuation(continuation *ReviewStopContinuation) error
func supportedReviewIntegrationFailureInput(input string) bool
func validReviewIntegrationFailureOperation(operation string) bool
func validReviewIntegrationFailureCode(code string) bool
type ReviewIntegrationOperationResult struct { Schema, Contract, Operation string; Result json.RawMessage }
func (result ReviewIntegrationOperationResult) Validate() error
func encodeReviewIntegrationOperation(stdout io.Writer, negotiated bool, operation string, legacyResult, publicResult any) error
func decodeStrictReviewIntegrationResult(payload []byte, target any) error
func forbiddenReviewIntegrationResultField(value any) string
var reviewIntegrationGatesInOrder []reviewtransaction.GateKind
func validReviewIntegrationGate(gate reviewtransaction.GateKind) bool
func reviewIntegrationGateNames() []string
func SplitPrintedCommandWords(line string) ([]string, error)
func ReviewOperationFlagSurface(verb string) (map[string]bool, bool)
var reviewTransportCapabilityForAgent = capabilitymanifest.ForAgent // reassigned by tests
func authorizeReviewTransportCapability(agent string) error
type reviewImmutableTransport string
type reviewImmutableRuntimePolicy struct { Eligible bool; Transport reviewImmutableTransport; Refusal error }
func reviewImmutableRuntimeCapability(agent model.AgentID) reviewImmutableRuntimePolicy
func (capability reviewImmutableRuntimePolicy) supportsImmutableReceiptReview() bool
func reviewTransportSupportedRuntimeIDs() []string
func reviewTransportRefusalExitGuidance() string
func reviewRuntimeWithImmutableTransport(agent string) (model.AgentID, error)
func reviewRuntimeAgentCount(args []string) int
type reviewDefectReportInput struct { Operation, ReasonCode, ErrorMessage, TerminalPrecondition string; StateIdentifiers map[string]string }
type reviewDefectReport struct { Version, Commit, OS, Arch string; Input reviewDefectReportInput; Generated time.Time } // value receiver render() string
func reviewLshVersionAndCommit() (string, string)
func newReviewDefectReport(input reviewDefectReportInput) reviewDefectReport
func reviewDefectReportPlaceholder(index int) string
func reviewScrubDefectReportField(value string) string
func reviewScrubDefectReportInput(input reviewDefectReportInput) reviewDefectReportInput
func reviewScrubDefectReportIdentifierValue(value string) string
func reviewDefectReportFileName(reasonCode, content string) string
func writeReviewDefectReport(ctx context.Context, root string, report reviewDefectReport) (string, error)
func reviewToolFaultDefectClause(reportPath string) string
func reviewGenerateToolFaultDefectReport(ctx context.Context, root string, input reviewDefectReportInput) string
func reviewUnexpectedFaultDefectReportClause(ctx context.Context, operation string, args []string, failure ReviewIntegrationFailure) string
func reviewDefectReportOperationShape(command, operation string, args []string) string
func reviewAppendUnexpectedFaultDefectClause(ctx context.Context, operation string, args []string, err error) error
```

The regexp variables `reviewDefectReportAbsolutePathRegexp`,
`reviewDefectReportEmailRegexp`, `reviewDefectReportEnvAssignmentRegexp` and
`reviewDefectReportPublicIdentifierRegexp`, and the pattern constants
`managedAssetsContinuationCommandPattern` and
`correctionReleaseContinuationCommandPattern`, are used only inside the unit;
their names may change but their patterns may not.

Full list (kind, name, production users, number of test files):

- const `ReviewIntegrationFailureSchemaIDV2` — 2 test files
- const `ReviewIntegrationFailureSchemaV2` — `review_capabilities.go`, `review_run.go`; 5 test files
- const `ReviewIntegrationOperationSchemaIDV2` — 2 test files
- const `ReviewIntegrationOperationSchemaV2` — `review_capabilities.go`; 2 test files
- const `ReviewIntegrationOperationValidate` — `review_facade.go`; 5 test files
- const `ReviewMutationCommitted` — 1 test file
- const `ReviewMutationNotStarted` — 29 test files
- const `ReviewMutationUnknown` — 5 test files
- const `managedAssetsBareExecutableClass` — 1 test file
- const `reviewDefectReportDirName` — 3 test files
- const `reviewDefectReportRedactionMarker` — `review_facade.go`; 1 test file
- const `reviewImmutableTransportClaudePromptCarried` — 2 test files
- const `reviewImmutableTransportUnsupported` — 2 test files
- const `reviewImmutableTransportUnsupportedCode` — 4 test files
- const `reviewIntegrationBoolFlag` — `review_facade.go`, `review_start_preflight.go`; 1 test file
- const `reviewIntegrationFailureCauseLimit` — 1 test file
- const `reviewIntegrationGenericPreflightMessage` — 1 test file
- const `reviewIntegrationIntFlag` — 1 test file
- const `reviewIntegrationInvalidRequestCode` — 7 test files
- const `reviewIntegrationValueFlag` — `review_facade.go`; 2 test files
- const `reviewPreflightStaleTargetCode` — 3 test files
- const `reviewToolFaultDefectClausePrefix` — 1 test file
- const `reviewTransportCapabilityUnsupportedCode` — 2 test files
- field `ReviewIntegrationFailure.AuthorityApplicability` — 11 test files
- field `ReviewIntegrationFailure.Cause` — 24 test files
- field `ReviewIntegrationFailure.CauseCategory` — 1 test file
- field `ReviewIntegrationFailure.Code` — 40 test files
- field `ReviewIntegrationFailure.Context` — 2 test files
- field `ReviewIntegrationFailure.Continuation` — 3 test files
- field `ReviewIntegrationFailure.Contract` — 5 test files
- field `ReviewIntegrationFailure.LineageID` — 9 test files
- field `ReviewIntegrationFailure.Message` — 5 test files
- field `ReviewIntegrationFailure.MutationOutcome` — 30 test files
- field `ReviewIntegrationFailure.NextAction` — 22 test files
- field `ReviewIntegrationFailure.Operation` — 11 test files
- field `ReviewIntegrationFailure.Phase` — 21 test files
- field `ReviewIntegrationFailure.ProgressIdentity` — 1 test file
- field `ReviewIntegrationFailure.Replayability` — 6 test files
- field `ReviewIntegrationFailure.RequestDigest` — 1 test file
- field `ReviewIntegrationFailure.RequiredInputs` — 4 test files
- field `ReviewIntegrationFailure.RetrySafe` — 10 test files
- field `ReviewIntegrationFailure.Schema` — 5 test files
- field `ReviewIntegrationFailure.TargetIdentity` — 1 test file
- field `ReviewIntegrationFailureContext.ScopeChange` — 2 test files
- field `ReviewIntegrationFailureContext.TargetDrift` — `review_start_target_evidence.go`; 1 test file
- field `ReviewIntegrationFailureError.Failure` — 6 test files
- field `ReviewIntegrationFailureError.defectReportClause` — `review_facade.go`; 1 test file
- field `ReviewIntegrationFailureError.operatorMessage` — `review_facade.go`; 1 test file
- field `ReviewIntegrationNegotiatedComponents.BaseTree` — `review_start_target_evidence.go`; 2 test files
- field `ReviewIntegrationNegotiatedComponents.CandidateTree` — `review_start_target_evidence.go`; 2 test files
- field `ReviewIntegrationNegotiatedComponents.Kind` — `review_start_target_evidence.go`; 2 test files
- field `ReviewIntegrationNegotiatedComponents.PathsDigest` — `review_start_target_evidence.go`; 2 test files
- field `ReviewIntegrationNegotiatedComponents.Projection` — `review_start_target_evidence.go`; 2 test files
- field `ReviewIntegrationOperationResult.Contract` — 2 test files
- field `ReviewIntegrationOperationResult.Operation` — 3 test files
- field `ReviewIntegrationOperationResult.Result` — 4 test files
- field `ReviewIntegrationOperationResult.Schema` — 1 test file
- field `ReviewIntegrationScopeChange.Actual` — 1 test file
- field `ReviewIntegrationScopeChange.DifferingPathCount` — 1 test file
- field `ReviewIntegrationScopeChange.DifferingPathsDigest` — 1 test file
- field `ReviewIntegrationScopeChange.Expected` — 1 test file
- field `ReviewIntegrationScopeChange.PredecessorLineageID` — 1 test file
- field `ReviewIntegrationScopeChange.PredecessorRevision` — 1 test file
- field `ReviewIntegrationScopeChange.RecoveryOperation` — 2 test files
- field `ReviewIntegrationScopeChange.RecoveryRequiredInputs` — 2 test files
- field `ReviewIntegrationScopeTarget.CandidateTree` — 1 test file
- field `ReviewIntegrationScopeTarget.PathsDigest` — 1 test file
- field `ReviewIntegrationTargetDrift.Actual` — `review_start_target_evidence.go`; 1 test file
- field `ReviewIntegrationTargetDrift.DifferingComponents` — `review_start_target_evidence.go`; 1 test file
- field `ReviewIntegrationTargetDrift.Expected` — `review_start_target_evidence.go`; 1 test file
- field `ReviewStopContinuation.Agent` — `review_correction_context.go`; 4 test files
- field `ReviewStopContinuation.Command` — `review_asset_provenance.go`, `review_correction_context.go`; 6 test files
- field `ReviewStopContinuation.Detail` — `review_correction_context.go`; 4 test files
- field `ReviewStopContinuation.Operation` — `review_correction_context.go`; 6 test files
- field `ReviewStopContinuation.StaleAssets` — 3 test files
- field `reviewDefectReport.Arch` — 1 test file
- field `reviewDefectReport.Commit` — 1 test file
- field `reviewDefectReport.Generated` — 1 test file
- field `reviewDefectReport.Input` — 1 test file
- field `reviewDefectReport.OS` — 1 test file
- field `reviewDefectReport.Version` — 1 test file
- field `reviewDefectReportInput.ErrorMessage` — 1 test file
- field `reviewDefectReportInput.Operation` — 1 test file
- field `reviewDefectReportInput.ReasonCode` — 1 test file
- field `reviewDefectReportInput.StateIdentifiers` — 1 test file
- field `reviewDefectReportInput.TerminalPrecondition` — 1 test file
- field `reviewImmutableRuntimePolicy.Eligible` — 2 test files
- field `reviewImmutableRuntimePolicy.Transport` — `review_artifact.go`; 2 test files
- field `reviewIntegrationOperationMetadata.BoolFlags` — 2 test files
- field `reviewIntegrationOperationMetadata.CollectCapture` — 3 test files
- field `reviewIntegrationOperationMetadata.Command` — `review_next_transition.go`; 6 test files
- field `reviewIntegrationOperationMetadata.IntFlags` — 2 test files
- field `reviewIntegrationOperationMetadata.JoinOnTimeout` — `review_facade.go`; 2 test files
- field `reviewIntegrationOperationMetadata.Label` — 2 test files
- field `reviewIntegrationOperationMetadata.MutatesAuthority` — 2 test files
- field `reviewIntegrationOperationMetadata.Negotiated` — 3 test files
- field `reviewIntegrationOperationMetadata.Operation` — `review_facade.go`; 6 test files
- field `reviewIntegrationOperationMetadata.ReadOnlyFlag` — 3 test files
- field `reviewIntegrationOperationMetadata.TimeoutRetryable` — 2 test files
- field `reviewIntegrationOperationMetadata.ValueFlags` — 2 test files
- field `reviewIntegrationPreflightError.continuation` — `review_asset_provenance.go`; 3 test files
- field `reviewIntegrationPreflightError.reason` — 1 test file
- field `reviewPreflightReason.Code` — `review_correction_context.go`, `review_lens_context.go`, `review_session_permission.go`; 8 test files
- field `reviewPreflightReason.Context` — `review_start_target_evidence.go`; 2 test files
- field `reviewPreflightReason.Message` — `review_correction_context.go`, `review_lens_context.go`, `review_session_permission.go`; 4 test files
- field `reviewPreflightReason.NextAction` — `review_correction_context.go`, `review_lens_context.go`, `review_session_permission.go`, `review_start_target_evidence.go`; 4 test files
- field `reviewPreflightReason.RequiredInputs` — 1 test file
- field `reviewPreflightReason.RetrySafeFalse` — `review_start_target_evidence.go`; 3 test files
- func `ReviewOperationFlagSurface` — 2 test files
- func `SplitPrintedCommandWords` — 5 test files
- func `authorizeReviewTransportCapability` — `review_facade.go`; 2 test files
- func `decodeStrictReviewIntegrationResult` — 1 test file
- func `emitReviewIntegrationFailure` — `review_facade.go`; 2 test files
- func `encodeReviewIntegrationOperation` — `review_facade.go`; 1 test file
- func `forbiddenReviewIntegrationResultField` — 1 test file
- func `managedAssetsArgvZeroIdentity` — `doctor.go`; 1 test file
- func `managedAssetsContinuation` — `review_asset_provenance.go`, `review_mode.go`, `review_next_transition.go`; 2 test files
- func `managedAssetsContinuationExecutable` — `review_correction_context.go`; 3 test files
- func `managedAssetsExecutableIdentity` — 1 test file
- func `managedAssetsExecutableToken` — `doctor.go`; 2 test files
- func `newReviewDefectReport` — 1 test file
- func `newReviewIntegrationFailure` — `review_facade.go`; 6 test files
- func `newReviewIntegrationFailureError` — `review_facade.go`; 1 test file
- func `newReviewIntegrationPreflightFailure` — 1 test file
- func `publicReviewScopeChangeContext` — 1 test file
- func `reviewAppendUnexpectedFaultDefectClause` — `review_facade.go`; 1 test file
- func `reviewCollectCaptureOperationByCommand` — `review_facade.go`; 2 test files
- func `reviewDefectReportFileName` — 1 test file
- func `reviewDefectReportOperationShape` — 1 test file
- func `reviewDefectReportPlaceholder` — 1 test file
- func `reviewFlagWasProvided` — `review_artifact.go`, `review_facade.go`, `review_inspect_candidate.go`; 1 test file
- func `reviewGenerateToolFaultDefectReport` — 1 test file
- func `reviewImmutableRuntimeCapability` — `review_artifact.go`, `review_consent_contract.go`; 2 test files
- func `reviewIntegrationContractArgument` — 1 test file
- func `reviewIntegrationFailureCause` — 1 test file
- func `reviewIntegrationFailureRoute` — `review_facade.go`; 2 test files
- func `reviewIntegrationGateNames` — `review_facade.go`; 2 test files
- func `reviewIntegrationNegotiation` — `review_facade.go`; 1 test file
- func `reviewIntegrationOperationByCommand` — 3 test files
- func `reviewIntegrationOperationByName` — `review_facade.go`, `review_next_transition.go`; 3 test files
- func `reviewIntegrationOperationFlagShape` — `review_facade.go`, `review_start_preflight.go`, `review_status_contract.go`; 2 test files
- func `reviewIntegrationOperationMutates` — `review_facade.go`; 3 test files
- func `reviewIntegrationOperationNames` — `review_capabilities.go`; 3 test files
- func `reviewIntegrationTimeoutRetryable` — 1 test file
- func `reviewLockOperationLabel` — 2 test files
- func `reviewLshVersionAndCommit` — `doctor_tool_probe.go`; 3 test files
- func `reviewNamedArgument` — 1 test file
- func `reviewOperationTimeoutFailure` — 2 test files
- func `reviewPreflightError` — `review.go`, `review_artifact.go`, `review_assess.go`, `review_capabilities.go`, `review_capture_unachievable.go`, `review_correction_context.go`, `review_correction_plan_capture.go`, `review_facade.go`, `review_incident.go`, `review_inspect_candidate.go`, `review_lens_context.go`, `review_provider_role_capture.go`, `review_provider_roles.go`, `review_repair.go`, `review_run.go`, `review_stop_hook.go`; 4 test files
- func `reviewPreflightRefusal` — `review_artifact.go`, `review_assess.go`, `review_capture_unachievable.go`, `review_correction_context.go`, `review_correction_plan_capture.go`, `review_facade.go`, `review_lens_context.go`, `review_provider_role_capture.go`, `review_provider_roles.go`, `review_session_permission.go`, `review_start_target_evidence.go`; 3 test files
- func `reviewPreflightRefusalWithContinuation` — `review_asset_provenance.go`, `review_mode.go`; 1 test file
- func `reviewRuntimeAgentCount` — `review_facade.go`; 1 test file
- func `reviewRuntimeWithImmutableTransport` — `review_artifact.go`, `review_assess.go`, `review_facade.go`, `review_provider_role_capture.go`; 2 test files
- func `reviewScrubDefectReportField` — `review_assess.go`, `review_incident.go`; 6 test files
- func `reviewScrubDefectReportIdentifierValue` — 1 test file
- func `reviewScrubDefectReportInput` — 1 test file
- func `reviewToolFaultDefectClause` — `review_narration.go`; 1 test file
- func `reviewTransportRefusalExitGuidance` — 1 test file
- func `reviewTransportSupportedRuntimeIDs` — 2 test files
- func `reviewUnexpectedFaultDefectReportClause` — `review_facade.go`; 1 test file
- func `safeReviewIntegrationArguments` — 1 test file
- func `safeReviewIntegrationLineage` — 2 test files
- func `supportedReviewIntegrationFailureInput` — 1 test file
- func `validManagedAssetsContinuationCommand` — 2 test files
- func `validReviewIntegrationFailureCode` — 1 test file
- func `validReviewIntegrationFailureOperation` — 3 test files
- func `validReviewIntegrationGate` — `review_facade.go`; 1 test file
- func `validReviewIntegrationLineage` — `review_facade.go`, `review_repair.go`, `review_status_contract.go`; 1 test file
- func `validateCorrectionReleaseContinuation` — `review_status_contract.go`; 2 test files
- func `validateManagedAssetsContinuation` — `review_status_contract.go`; 1 test file
- func `writeReviewDefectReport` — 1 test file
- method `ReviewIntegrationFailure.Validate` — 8 test files
- method `ReviewIntegrationFailureError.Error` — 2 test files
- method `ReviewIntegrationOperationResult.Validate` — 4 test files
- method `reviewDefectReport.render` — 1 test file
- method `reviewImmutableRuntimePolicy.supportsImmutableReceiptReview` — `review_consent_contract.go`; 2 test files
- method `reviewIntegrationPreflightError.Error` — 1 test file
- method `reviewIntegrationPreflightError.classification` — 5 test files
- type `ReviewIntegrationFailure` — 14 test files
- type `ReviewIntegrationFailureContext` — `review_start_target_evidence.go`; 1 test file
- type `ReviewIntegrationFailureError` — 8 test files
- type `ReviewIntegrationNegotiatedComponents` — `review_start_target_evidence.go`; 2 test files
- type `ReviewIntegrationOperationResult` — 5 test files
- type `ReviewIntegrationScopeChange` — 1 test file
- type `ReviewIntegrationScopeTarget` — 1 test file
- type `ReviewIntegrationTargetDrift` — `review_start_target_evidence.go`; 1 test file
- type `ReviewMutationOutcome` — 1 test file
- type `ReviewStopContinuation` — `review_correction_context.go`, `review_next_transition.go`; 5 test files
- type `reviewDefectReport` — 1 test file
- type `reviewDefectReportInput` — 1 test file
- type `reviewImmutableRuntimePolicy` — 1 test file
- type `reviewImmutableTransport` — 1 test file
- type `reviewIntegrationFlagKind` — `review_facade.go`
- type `reviewIntegrationOperationMetadata` — 1 test file
- type `reviewIntegrationPreflightError` — `review_asset_provenance.go`; 9 test files
- type `reviewPreflightReason` — `review_correction_context.go`, `review_lens_context.go`, `review_session_permission.go`; 3 test files
- var `managedAssetsBareExecutable` — 1 test file
- var `reviewImmutableTransportUnsupportedReason` — `review_assess.go`, `review_facade.go`; 2 test files
- var `reviewIntegrationOperationRegistry` — 6 test files
- var `reviewManagedAssetsExecutablePath` — 2 test files
- var `reviewPreflightCaptureBindingMismatchReason` — `review_artifact.go`, `review_capture_unachievable.go`, `review_correction_plan_capture.go`, `review_provider_role_capture.go`, `review_provider_roles.go`; 2 test files
- var `reviewPreflightDirectRouteUncompletableReason` — `review_facade.go`; 1 test file
- var `reviewPreflightEmptyCandidateReason` — `review_facade.go`; 1 test file
- var `reviewPreflightManagedAssetsReason` — `review_asset_provenance.go`, `review_mode.go`; 2 test files
- var `reviewPreflightProviderCaptureRefusedReason` — `review_provider_role_capture.go`; 2 test files
- var `reviewPreflightSlotOccupiedReason` — `review_artifact.go`, `review_provider_roles.go`; 1 test file
- var `reviewPreflightStaleTargetReason` — `review_facade.go`, `review_start_target_evidence.go`; 1 test file
- var `reviewPreflightUntrackedScopeReason` — 1 test file
- var `reviewTransportCapabilityForAgent` — 2 test files
- var `reviewTransportCapabilityUnsupportedReason` — `review_facade.go`; 2 test files

### 4.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these. Defining file shown.

| Kind | Identifier | Defined in |
|---|---|---|
| const | `ReviewAuthorityCorrupted` | `review_facade.go` |
| const | `ReviewAuthorityInventoryBusy` | `review_facade.go` |
| const | `ReviewAuthorityLockUnverifiable` | `review_facade.go` |
| const | `ReviewGateRemoteFetchRequired` | `review_facade.go` |
| const | `ReviewIntegrationContractV2` | `review_capabilities.go` |
| const | `ReviewReceiptAmbiguous` | `review_facade.go` |
| const | `ReviewReceiptMissing` | `review_facade.go` |
| const | `ReviewReceiptScopeChanged` | `review_facade.go` |
| const | `ReviewReceiptUnrelated` | `review_facade.go` |
| const | `ReviewValidateSchema` | `review.go` |
| const | `reviewCaptureCorrectionPlanOperation` | `review_correction_plan_capture.go` |
| const | `reviewCaptureRefuterCaptureOperation` | `review_next_transition.go` |
| const | `reviewCaptureResultCaptureOperation` | `review_next_transition.go` |
| const | `reviewCaptureUnachievableCaptureOperation` | `review_capture_unachievable.go` |
| const | `reviewCaptureValidationCaptureOperation` | `review_next_transition.go` |
| const | `reviewGitTrustRefusalAction` | `review_incident.go` |
| const | `reviewGitTrustRefusalCode` | `review_incident.go` |
| const | `reviewerResultSlotOccupiedCode` | `review_artifact.go` |
| field | `ReviewGateDeniedError.Context` | `review.go` |
| field | `ReviewGateDeniedError.Result` | `review.go` |
| field | `ReviewReceiptDiscoveryError.Candidates` | `review_facade.go` |
| field | `ReviewReceiptDiscoveryError.Category` | `review_facade.go` |
| field | `ReviewReceiptDiscoveryError.Context` | `review_facade.go` |
| field | `ReviewReceiptDiscoveryError.DeterministicallyStaleOnly` | `review_facade.go` |
| field | `ReviewReceiptDiscoveryError.Kind` | `review_facade.go` |
| field | `ReviewValidateResult.Action` | `review.go` |
| field | `ReviewValidateResult.Allowed` | `review.go` |
| field | `ReviewValidateResult.Context` | `review.go` |
| field | `ReviewValidateResult.Reason` | `review.go` |
| field | `ReviewValidateResult.Result` | `review.go` |
| field | `ReviewValidateResult.Schema` | `review.go` |
| field | `reviewStartContextError.AuthoritySelected` | `review_facade.go` |
| field | `reviewStartContextError.Cause` | `review_facade.go` |
| field | `reviewStartContextError.LineageID` | `review_facade.go` |
| func | `encodeReviewJSON` | `review.go` |
| func | `reviewGateAction` | `review.go` |
| func | `reviewGitOwnershipRefusal` | `review_incident.go` |
| func | `reviewStartContextBoundRemedy` | `review_facade.go` |
| func | `reviewStartContextFailureMessage` | `review_facade.go` |
| func | `validReviewCapabilitySHA256` | `review_capabilities.go` |
| func | `validReviewGitTree` | `review_status_contract.go` |
| func | `validReviewTargetDriftComponents` | `review_start_target_evidence.go` |
| func | `validateReviewIntegrationContract` | `review_capabilities.go` |
| type | `ReviewGateDeniedError` | `review.go` |
| type | `ReviewReceiptDiscoveryError` | `review_facade.go` |
| type | `ReviewValidateResult` | `review.go` |
| type | `reviewStartContextError` | `review_facade.go` |
| var | `AppVersion` | `run.go` |
| var | `errReviewDeclinedForCandidate` | `review_mode.go` |
| var | `reviewTargetDriftComponentNames` | `review_start_target_evidence.go` |

`errReviewDeclinedForCandidate` (`review_mode.go`) is matched with
`errors.Is`; `reviewTargetDriftComponentNames` and
`validReviewTargetDriftComponents` (`review_start_target_evidence.go`, unit
R5) define the drift component vocabulary. `reviewTransitionShellWord`
(the emitter `SplitPrintedCommandWords` inverts) is not called by the unit;
the two must agree on the quoting grammar of 2.11.

### 4.3 File names and build tags

No file of the unit has a build constraint; keep every name:

- the refusal and deadcode baselines key entries by file (4.5);
- `review_stop_invariant_test.go` refers to `internal/cli/review_defect_report.go`
  by name in prose only (no file read), so the name is documentation, but keep
  it.

### 4.4 Names declared by test files

Non-test code must not declare: every name starting with `contractR4`
(`contractR4SHA`, `contractR4SHA2`, `contractR4Tree`, `contractR4Tree2`,
`contractR4Unknown`, `contractR4Exit`, `contractR4ErrorText`,
`contractR4Shape`, `contractR4Git`, `contractR4Repo`, `contractR4Resolved`,
`contractR4ValidFailure`, `contractR4Keys`), every `Test…` name, the helpers
of the existing tests around the unit (`reviewTestZeroTarget`,
`reviewDefectReportDir`, `injectReviewStartFault`,
`decodeReviewIntegrationFailure`, `decodeCaptureRefusalEnvelope`,
`decodeReviewOperationEnvelope`, `readReviewOperationFile`,
`reviewOperationBindingPath`, `startReviewOperationFixture`,
`writeNegotiatedOperationChange`, `assertNoPrivateReviewOperationFields`,
`compileWholePublishedReviewSchema`, `validatePublishedReviewSchema`,
`decodeStrictReviewJSON`, `strictReviewJSONFields`,
`reviewEmitFailureWriter`) and the package-wide list in
`docs/specs/go/cli-r8.md` §4.4. `go vet ./internal/cli` reports any collision.

### 4.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** lists three entries of this unit:
  `review_operation_contract.go` `reviewNamedArgument`,
  `review_printed_command.go` `ReviewOperationFlagSurface` and
  `SplitPrintedCommandWords` (reachable only from tests). Every other function
  of the unit must stay reachable from `main`.
- **Refusal ratchet** (`TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`).
  Frozen literals, all in `review_operation_contract.go` (24):

```text
exact negotiated review repair replay is incomplete
invalid negotiated review authority applicability
invalid negotiated review failure cause
invalid negotiated review failure identity
invalid negotiated review failure message
invalid negotiated review failure phase
invalid negotiated review failure replay identity
invalid negotiated review failure replayability
invalid negotiated review mutation outcome
invalid negotiated review operation identity
negotiated review failure action is incomplete
negotiated review failure context carries exactly one variant
negotiated review operation result contains multiple JSON values
negotiated review operation result contains private field %q
negotiated review operation result must be an object
negotiated review scope context is not a gate denial
negotiated review scope-change diagnostics are incomplete
negotiated review target-drift context is stale-target scoped
negotiated review target-drift diagnostics are incomplete
negotiated review target-drift names an unknown component
negotiated validate result is inconsistent
unknown negotiated review mutation must require status or one bound repair replay
unsupported negotiated review failure input
unsupported negotiated review operation %q
```

  No frozen entries for the other four files. By-design markers today
  (`// refusal:by-design world-action: …` on the refusal line or the line
  above it): `review_operation_contract.go` 8 (the two continuation refusals
  of `ReviewIntegrationFailure.Validate`, the four of
  `validateCorrectionReleaseContinuation`, the two of
  `validateManagedAssetsContinuation`), `review_printed_command.go` 2 (both
  splitter refusals), `review_transport_admission.go` 1 (the not-advertised
  refusal), `review_transport_capability.go` 3 (unknown runtime, not
  eligible, lacks transport), `review_defect_report.go` none. Every other
  refusal wraps with `%w` (the parse, decode, encode and validate wrappers,
  the transport lookup and manifest refusals, the defect-report write errors).
  The two `Error()` methods of `review_operation_contract.go` are reported as
  runtime-built (unanalyzable). **Field-carried**: ten `Message:` sites of
  `review_operation_contract.go` name no exit and count against the package
  ceiling of 70 (25 used today): the eight reason variables of 2.4 that live
  in this file, the default `classification` message, and the residue default
  message of `newReviewIntegrationFailure`. The two transport reasons name
  `lsh review mode disable` and are satisfied. Do not add more.
- **Named review continuations** (`review_named_continuation_test.go`): the
  unit's literals name `lsh review mode disable` with `--scope` and `--cwd`
  (two reasons and the exit guidance) and `lsh review start` (the
  receipt-unrelated message); each flag must exist on that verb.
- **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**: the
  `--agent` suffix of the sync continuation is built from a variable, never a
  literal id. **`TestSourceStringsHaveNoRetiredWorkflowText`** applies.
- **`TestEveryDocumentedSchemaIdentityIsImplemented`**: this unit is the only
  production carrier of the failure and operation schema ids (1.1).
- **Published schema conformance**: `review_published_schema_conformance_test.go`,
  `review_provider_artifact_contract_test.go` and `review_asset_provenance_test.go`
  validate emitted envelopes against the shipped JSON schemas
  (`failure.schema.json` among them).
- `internal/gofmtcheck` requires gofmt-clean files.

## 5. Tests

Existing tests around the unit: `review_failure_envelope_test.go`,
`review_status_lock_timeout_test.go`, `review_preflight_reason_test.go`,
`review_capture_refusal_envelope_test.go`, `review_gate_denied_message_test.go`,
`review_asset_provenance_test.go` (continuation executable and pattern),
`review_status_version_boundaries_test.go` (release continuation),
`review_transport_capability_test.go`, `review_transport_admission_test.go`,
`review_defect_report_scrub_test.go`, `review_defect_report_test.go`,
`review_unexpected_fault_defect_report_test.go`,
`review_version_consistency_test.go`, `review_repair_flag_surface_test.go`,
`review_published_schema_conformance_test.go`,
`review_integration_contract_guard_test.go`, many end-to-end review tests that
decode failure envelopes, `internal/app/documented_invocation_test.go`, and
the source scans of 4.5.

Added: `internal/cli/cli_r4_contract_test.go` (14 tests, `TestContractR4…`):
every constant of 1.1 and the registry row by row with all lookups; every
static preflight reason, the constructors' nil handling, reason copying,
`classification` default and the failure error text with both decorations;
contract routing for every case, the contract and named argument scanners,
safe argument extraction (stop rules, overwrites, partial values), flag
shapes and lineage validity; mutation and timeout truth and the three timeout
shapes; the classifier for every branch except the Git ownership one, with
exact codes, dimensions, messages and causes, the typed-cause and
whole-chain-cause distinction, the public scope context JSON, the preflight
instance data and the timeout-plus-cancel precedence; the cause bound and
first-line rule; every `Validate` refusal and accepted edge, the failure,
drift and continuation JSON layouts and the emit wrapper; executable tokens,
the executable fallback chain, continuation construction and both
continuation validators; the operation envelope, every refusal of its
`Validate`, the private field rule, strict decoding and contract negotiation;
the word splitter and the flag surfaces; the transport policy, supported list,
exit guidance, runtime gate, agent counting and the three admission refusals;
the field, identifier and input scrubs including the edge cases of section 6;
the exact rendered report, file names, the clause and the stamped version;
report persistence (path, modes, collapse, failure), the residue clause and
its report content, every fence, the operation shape and the append helper.
All under a temporary `HOME` and temporary Git repositories.

### Not pinned by a test

- The Git ownership branch of the classifier (row 10); the existing
  `TestNegotiatedGitOwnershipRefusalMapsToTypedTrustCode` covers it through a
  real refusal.
- `reviewLshVersionAndCommit` with build info (the main module version path
  and `vcs.revision`): build info differs between `go test` and an installed
  binary; `review_version_consistency_test.go` covers the stamped and `dev`
  cases.
- The directory and file write failures of `writeReviewDefectReport`.
- The `lacks immutable receipt-review transport` refusal and a non-nil policy
  `Refusal` (unreachable with the compiled manifests, 6.10).
- The exact ordering of `forbiddenReviewIntegrationResultField` when several
  private keys are present (map iteration order).
- `JoinOnTimeout` behavior (consumed by `review_facade.go`, not by the unit).

## 6. Defects and oddities (pinned as-is)

1. **Placeholder collision.** An input that already contains a NUL-delimited
   number (for example `"\x000\x00"`) is replaced by the protected identifier
   with that index when one exists: `"\x000\x00 then lsh.a/v1"` scrubs to
   `lsh.a/v1 then lsh.a/v1`.
2. **An assignment swallows a protected identifier.** The placeholder has no
   white space, so `X_LSH=lsh.review-integration/v2` is redacted whole by the
   assignment rule.
3. **`Validate` accepts `review.capture-unachievable`** although the shipped
   v2 failure schema's `operation` enum does not list it.
4. **Unscrubbed message text.** The `store_lock_unavailable` and the
   process-control `git_command_failed` messages embed the native error text
   raw (it may carry a path, or push the message past 240 bytes so the
   envelope fails `Validate`); `operatorMessage` is unscrubbed too (it only
   reaches stderr).
5. **The start-context lineage is not validated**: row 5 copies
   `LineageID` verbatim, so an invalid id makes the envelope fail `Validate`.
6. **A timeout hides a cancel.** When the chain holds both lock errors, the
   timeout lookup short-circuits the cancel lookup, so the code is
   `authority_lock_timeout` with a retry route.
7. **Identifier key collisions**: two state identifier keys that scrub to the
   same text keep only one value (map order decides).
8. **A missing `--contract` value never carries a lineage**: a trailing
   `--contract` makes the safe argument parse invalid, so the lineage is
   always empty in that envelope.
9. **Unreachable refusal**: `negotiated review operation result contains multiple JSON values`
   cannot be reached through `Validate`, because the earlier generic parse
   already rejects trailing data; only a direct call to
   `decodeStrictReviewIntegrationResult` produces it.
10. **Dead transport branches**: `Refusal` is never set, and the
    "lacks transport" refusal needs a compiled `claude-code` manifest without
    the immutable executor claim. The command patterns accept a double-quoted
    executable that the renderer never produces.
11. **`reviewRuntimeAgentCount` does not skip other flags' values**, so a value
    spelled `--agent` counts as an agent flag.
12. **The path rule over-redacts**: any word with a slash or backslash loses
    everything from the slash on (`and/or`, `src/main.go`, URLs); the email
    rule needs a dotted domain of at least two letters, so `user@localhost`
    passes.
13. **Message length is bytes, cause length is runes** (240 bytes against 4000
    runes).
14. **Three deadcode-baseline entries** (`reviewNamedArgument`,
    `SplitPrintedCommandWords`, `ReviewOperationFlagSurface`) are production
    code reachable only from tests.
15. **`ReviewGateDeniedError` is matched by value**: a pointer to it in the
    chain falls through to the later branches.
16. **The read-only catch-all always says retry**, whatever the native error
    was, and keeps the whole-chain cause.
17. **Report names include the timestamp through the content hash**: the
    same fault one second later produces a second file; only an identical
    second collapses.
18. **The defect-report root comes from a partially parsed argument list**: a
    `--cwd` value parsed before an invalid argument is still used, while the
    operation shape then lists no flags at all.
19. **`reviewPreflightUntrackedScopeReason` has no production user**: no
    refusal site classifies with it today (the deadcode tool checks functions
    only, so no baseline records it). The contract test pins its value; keep
    it.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_asset_provenance_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capture_refusal_envelope_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_defect_report_scrub_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_defect_report_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_gate_denied_message_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_integration_contract_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_preflight_reason_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_provider_artifact_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_published_schema_conformance_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repair_flag_surface_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_version_boundaries_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_invariant_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_transport_admission_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_transport_capability_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_unexpected_fault_defect_report_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_version_consistency_test.go` | deleted; rewritten as `internal/cli/review_version_stamp_test.go` (`tests-k24.md`) |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
