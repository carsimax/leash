# Package `internal/cli`, unit R7 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags):
`review_lens_context.go`, `review_correction_context.go`,
`review_correction_plan_capture.go`, `review_capture_unachievable.go`,
`review_incident.go`, `review_last_event_closure.go`. The rest of the
package is not part of the unit and must keep compiling against it; section 4
lists what it and the tests rely on. Unit R6 (`docs/specs/go/cli-r6.md`)
owns the capture commands that call the closure helpers here; unit R1
(`review_facade.go`) owns STATUS and START, which call the budget probes.

## 1. Purpose

The unit owns four `lsh review` verbs and the helpers several other units
build on:

| Command | Entry point | What it does |
|---|---|---|
| review lens-context | `RunReviewLensContext` | materializes the finished reviewer block for one selected lens from two opaque tokens (repository context and lens) |
| review capture-correction-plan | `RunReviewCaptureCorrectionPlan` | records the positive pre-edit correction forecast and opens the bounded correction |
| review capture-unachievable | `RunReviewCaptureUnachievable` | records, or with `--withdraw=true` retracts, a declaration that one outstanding lens slot cannot be completed |
| review acknowledge-approved | `RunReviewAcknowledgeApproved` | burns an approved authority with its acknowledgement token |

`review_facade.go` dispatches `lsh review <verb>` to these entry points with
the remaining arguments and may wrap their errors in failure envelopes; that
wrapping is not part of this unit.

Around the commands the unit provides:

- the **lens-context block** (`reviewLensContextBlock`), its budget, its
  typed refusals, the instruction text, the numstat parser and the
  generated-path summary — shared with the provider request builders of R6;
- the **lens authority resolution** (`resolveReviewLensAuthority`) and the
  inspector **cleanup** helper (`reviewLensContextCleanup`);
- the START and STATUS **budget probes** for lens evidence and for the
  correction-stage targeted validation request, and the budget refusal
  classifiers used by the role captures;
- the **opaque repository-context failure** vocabulary (codes, actions,
  scrubbed cause, Git ownership detection) and the capture preflight result
  type;
- the **last-event closure** document and the two closers
  (`closeReviewOnLastCapturedLens`, `closeCorrectionOnCapturedValidator`),
  the replay closer for a rejected validator, the sibling-supersession check,
  and the continuations a closure prints.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | `WithGitIdentityMemo`; `ResolveReviewRepositoryContext`, `ResolveReviewRepositoryContextBinding`, `DeriveReviewRepositoryContextHandle`, `ReviewRepositoryContextBinding`, `ReviewRepositoryContextV2ResolutionError`, `ErrReviewRepositoryContextV2BindingUnusable`, `ErrCompactAuthorityFromNewerRelease`, `GitCommandError`; `SnapshotBuilder` (`ResolveRepositoryRoot`, `FrozenCandidateContext`, `PrepareCandidateInspector`, `ChangedLines`, `BuildCorrectedCandidate`); `FrozenCandidateContext` (`CandidatePathObjectIDs`), `ChangedPathManifestEntry`, `CandidatePathStatus`, `IsDependencyLockCandidatePath`, `MaxFrozenCandidateDiffBytes`; markers `ReviewerBindingMarker`, `ReviewerContextMarker`, `ReviewerContextTerminator`; `ReviewerResultSchema`, `LensMandate`; `NewArtifactSubject`, `ArtifactSubject`; compact store and state (`CompactStore`, `CompactRecord`, `CompactState` methods `BeginCorrection`, `CompleteReview`, `CloseCleanReviewOnLastEvent`, `CompleteCorrectionVerification`, `CompactReviewView`, `EscalationEvidence`, `AdmittedTargetedValidatorEvidence`, `ActiveAdmittedLensResult`), `CommitApprovedCompactAcknowledgement`, `AcknowledgeApprovedCompactAuthority`, `ApprovedCompactAcknowledgement`, `CompactRevisionForState`, `CompactAtomicStartRequest`, `BuildCorrectionPlanRequest`, `ValidateTargetedValidationRequest`, `InspectCompactPristineAbandonment`, `CompactAbandonEligibility`, `RecordUnachievableLensAttempt`, `WithdrawUnachievableLensAttempt` and their request types, `AdvisoryFindingSetFor`, state and target-kind constants |
| `internal/reviewerprovider` | `RuntimeContextBudget`, `SeverityRules` |
| `internal/model` | `AgentID` |
| standard library | `bytes`, `context`, `encoding/json`, `errors`, `fmt`, `io`, `os`, `slices`, `strconv`, `strings`, `time` |

### 1.1 Flags, usage and help

lens-context, capture-correction-plan and capture-unachievable use the shared
flag-set layout of unit R8 (`newReviewFlagSet`, `docs/specs/go/cli-r8.md`
§2.1) with **stdout** as the help writer: `-h`/`--help` anywhere prints the
usage and succeeds with no other output; an unknown flag prints the flag
package line and the usage and returns the flag package error.
acknowledge-approved builds its flag set on `io.Discard`, so its help and its
flag errors print **nothing** (pinned).

| Command | Flags (default) |
|---|---|
| lens-context | `--cwd` (`.`), `--expected-revision`, `--lens`, `--lineage`, `--repository-context`, `--target` |
| capture-correction-plan | `--correction-lines` (int, `0`), `--cwd` (`.`), `--expected-revision`, `--lineage`, `--repository-context`, `--request-hash`, `--target` |
| capture-unachievable | `--cwd` (`.`), `--detail`, `--expected-revision`, `--lineage`, `--reason`, `--repository-context`, `--request-hash`, `--target`, `--withdraw` (bool, `false`) |
| acknowledge-approved | `--cwd` (`.`), `--expected-revision`, `--lineage`, `--target`, `--token` |

The details line of lens-context spans three paragraphs (a summary, the
closed `Form:` line naming the six flags, and a sentence that every token
comes verbatim from the collect transition). The exact usage texts are pinned
in `cli_r7_contract_test.go` (`contractR7LensContextUsage`,
`contractR7CorrectionPlanUsage`, `contractR7UnachievableUsage`).

### 1.2 JSON outputs

All documents are written with `encodeReviewJSON` (R8) unless noted.

| Output | Schema id | Field order | Published schema |
|---|---|---|---|
| last-event closure | `lsh.review-last-event-closure/v1` | `schema, operation, lineage_id, state, action, targeted_validator_evidence?, escalation?, advisory_findings?, reviewer_results?, status_continuation?, acknowledgement?, store_revision` | `contracts/review-integration/v2/schemas/last-event-closure.schema.json` |
| correction plan capture | `lsh.review-last-event-closure/v1` (same id) | `schema, operation, lineage_id, target_identity, request_hash, correction_lines, state, store_revision` | same file (its `review.capture-correction-plan` branch) |
| unachievable declaration | `lsh.review-capture-unachievable/v1` | `schema, lineage_id, target_identity, lens, selected_order, reason, recorded` | — |
| unachievable withdrawal | `lsh.review-capture-unachievable-withdrawal/v1` | `schema, lineage_id, target_identity, withdrawn` | — |
| acknowledged | `lsh.review-acknowledged/v1` | `schema, operation, action, lineage_id, target_identity, consumed_revision, authority` | `v2/schemas/review-acknowledged.schema.json` |
| capture preflight (type only) | `lsh.review-capture-preflight/v1`, capability `review.native_capture_preflight` | `schema, capability, repository_root?, lineage_id, target_identity, lens, selected_order, artifact_subject, base_tree, candidate_tree, changed_path_manifest` | — |
| lens binding line | — | `lineage, target, lens, order, revision, repository_context, subject_hash` | — |
| generated-path summary | — | `path, status, additions, deletions, old_mode, new_mode, deleted, type_changed, mode_only, intended_untracked, binary, old_object_id, new_object_id, generated, content_omitted, content_disclosure` | — |

`?` marks `omitempty` (pointer fields are omitted when nil; a non-nil
pointer to an empty reviewer-results slice renders `[]`). `action` and
`store_revision` are always present in the closure, even empty. The
capture preflight is printed by R6 (`--preflight` without input) with a
repository root, and embedded by this unit in the lens block without one.

Fixed values: acknowledged `operation` `review/acknowledge-approved`,
`action` `acknowledged`, `authority` `burned`, `consumed_revision` the
`--expected-revision` given; correction plan `operation`
`review.capture-correction-plan` (`reviewCaptureCorrectionPlanOperation`);
unachievable `recorded` always `true`; `reviewCaptureUnachievableCaptureOperation`
is `review.capture-unachievable`. Closure `operation` is
`review/capture-result` (lens closer) or `review/capture-validation`
(validator closers); R6 rewrites it for a refuter capture.

**The closure schema is the risk of this unit.** The published schema is
pinned byte for byte by R6's digest test
(`2b51e085…dfee17`). Its rules that this unit must satisfy: `action`
required except for the correction-plan operation (which instead requires
`target_identity`, `request_hash`, `correction_lines` and forbids `action`);
`status_continuation` present exactly when a capture-result or refuter
closure lands in `correction_required`, with operation `review.status`;
`acknowledgement` and `reviewer_results` exactly when `approved`;
`escalation` exactly when `escalated`; `targeted_validator_evidence` only on
`review/capture-validation` in `escalated`. Section 2.6 states which
closer fills which field.

## 2. Behavior

### 2.1 lens-context

The whole command runs under one aggregate deadline,
`reviewLensContextTimeout` (120 s), on a context with the Git identity memo.

1. Parse; help returns with no output written by this step.
2. Trim `--repository-context`, `--lens`, `--lineage`, `--target`,
   `--expected-revision` (not `--cwd`). Any positional argument or any of the
   five blank:

```text
review lens-context requires the exact provider-issued repository context, lineage, target, expected revision, and lens carried by the collect transition; run `lsh review lens-context --help` for the closed command form
```

   (preflight-classified, `invalid_request`).
3. `resolveReviewLensAuthority` (2.3) with `--cwd` as given.
4. `reviewLensContextBlock` (2.2) with the authority's inspector, binding,
   subject, frozen context and frozen runtime.
5. After a successful block, a deadline or cancellation that hit the
   context is still reported (2.4).
6. The inspector is closed through `reviewLensContextCleanup` with
   `deps.close` on every path after step 3 succeeded.
7. `RunReviewLensContext` writes the whole block to stdout in one write, and
   only on success; a refusal writes nothing.

Nothing is persisted (no audit record, no delivery state).

`reviewLensContextDeps` holds the six seams: `timeout`, `resolve`
(default `reviewtransaction.ResolveReviewRepositoryContextBinding`),
`discover` (default `discoverCompactFacadeReview`), `prepare` (default
`SnapshotBuilder.PrepareCandidateInspector`), `inspect` (calls the
inspector's `Inspect`), `close` (calls `Close`).
`reviewLensContextDependencies()` returns the defaults. The inspector
interface `reviewLensCandidateInspector` has `FrozenCandidateContext()`,
`Inspect(ctx, operation, pathIndex, side)` and `Close()`.

### 2.2 The lens block (`reviewLensContextBlock`)

`reviewLensContextBlock(ctx, deps, inspector, binding, subject, frozen, runtime)`
returns the complete block or a typed refusal, and never a partial block.
Layout, in order:

1. `LSH_REVIEW_BINDING ` + compact JSON of the binding (1.2) + `\n`. The
   binding's unexported request context is never serialized.
2. `LSH_REVIEW_CONTEXT ` + compact JSON of a capture preflight result built
   from the binding (lineage, target, lens, order), the subject, the frozen
   base and candidate trees and a copy of the manifest, with **no repository
   root** + `\n`.
3. Sections, each rendered as `<header>\n<body with surrounding whitespace
   trimmed>\n<footer>\n`; an empty body renders as an empty line:
   - `LSH_REVIEW_INSTRUCTION` … `LSH_REVIEW_INSTRUCTION_END`: the instruction
     text (below);
   - only when the binding carries a non-empty request context:
     `LSH_REVIEW_REQUEST_CONTEXT` … `LSH_REVIEW_REQUEST_CONTEXT_END` with it;
   - `LSH_REVIEW_RESULT_SCHEMA` … `_END`: `reviewtransaction.ReviewerResultSchema`;
   - `LSH_REVIEW_NAME_STATUS` … `_END`: the inspector's `name-status`
     output (call `inspect(ctx, inspector, "name-status", -1, "")`);
   - `LSH_REVIEW_NUMSTAT` … `_END`: the `numstat` output (same call shape),
     parsed first against the manifest (2.5);
   - per manifest entry, in manifest order: if
     `reviewLensContextOmitsContent(entry)`, a
     `LSH_REVIEW_GENERATED <index> <path>` … `LSH_REVIEW_GENERATED_END`
     section with the one-line generated summary (2.5), and no patch read;
     otherwise `inspect(ctx, inspector, "patch", index, "")` and a
     `LSH_REVIEW_PATCH <index> <path>` … `LSH_REVIEW_PATCH_END` section.
4. `LSH_REVIEW_CONTEXT_END\n`.

The two header markers and the terminator are the reviewtransaction
constants; the other markers are this unit's constants (pinned).

**Budget.** The budget is `reviewLensContextRuntimeBudget(runtime)`, the
smaller of `reviewLensContextByteBudget` (=
`reviewtransaction.MaxFrozenCandidateDiffBytes`, 4 MiB) and
`reviewerprovider.RuntimeContextBudget` (200 KiB for every runtime today,
including empty and unknown ones). Before the first section, the two header
lines and the terminator line are charged; each rendered section is charged
in full and the first one that takes the remainder below zero refuses with
`lens_context_budget_exceeded` / `reviewLensContextBudgetAction`. Nothing is
truncated. A block that fills the budget exactly is accepted.

**Refusals** (all through `reviewLensContextRefusal`, 2.4):

| Condition | Code / action |
|---|---|
| lens has no mandate (`reviewtransaction.LensMandate` unknown) | `lens_context_lens_not_selected` / refresh |
| an inspect call fails, numstat does not parse, a generated summary cannot be built | `reviewLensContextInspectionFailure` (deadline, canceled, else `lens_context_inspection_failed` / refresh) |
| a patch body is empty after trimming for an entry that is neither mode-only nor deleted | `lens_context_empty_patch` / empty-patch action |
| over budget | `lens_context_budget_exceeded` / budget action |

Dependency lockfiles (`go.sum`, `package-lock.json`, `npm-shrinkwrap.json`,
`pnpm-lock.yaml`, `yarn.lock`, `Cargo.lock` by base name) keep their patch
even when generated.

**Instruction** (`reviewLensContextInstructionText(binding, paths)`): one
formatted text of six paragraphs (role and lens focus; scope; causality;
severity rules followed by the request paragraph of R3's
`reviewRequestContextInstruction`, empty without a request; return shape;
citations; honesty), parameterized by the lens title and focus from
`LensMandate`, the patch marker, the manifest path count, the context marker,
`reviewerprovider.SeverityRules`, the request paragraph and the
result-schema marker. The exact template is pinned in
`contractR7InstructionTemplate`; it is a reviewer prompt and must be kept
byte for byte.

### 2.3 Lens authority (`resolveReviewLensAuthority`)

`resolveReviewLensAuthority(ctx, deps, repo, repositoryContext, lens, requested)`
expects `repositoryContext` and `lens` already trimmed. Steps and refusals,
in order (every refusal is typed, path-free, preflight-classified):

1. `deps.resolve(ctx, repo, repositoryContext, requested)`. On error: the
   deadline check (2.4) first, else `reviewRepositoryContextResolutionFailure`
   (2.7).
2. `deps.discover(ctx, root, binding.LineageID, false)`. On error: deadline
   check, else `lens_context_authority_unavailable` / refresh.
3. Initial snapshot identity differs from the binding's target —
   `lens_context_binding_stale` (checked before the state).
4. State not `reviewing` — `lens_context_unavailable_after_collection` /
   collection-closed action.
5. Capture phase revision differs from the binding's revision —
   `lens_context_binding_stale`.
6. Order from the lens alone (`reviewLensContextSelectedOrder`): absent —
   `lens_context_lens_not_selected`; present twice —
   `lens_context_lens_ambiguous`; else its first index.
7. `deps.prepare(SnapshotBuilder{Repo: root}, ctx, state.InitialSnapshot)`;
   failure — `reviewLensContextInspectionFailure`.
8. `NewArtifactSubject(state, capture phase revision, frozen, lens, order, "")`;
   on failure the inspector's own `Close()` is called (its error joined) and
   the result is `reviewLensContextInspectionFailure`.

Success returns `reviewLensAuthority{Store, Binding, Subject, Frozen,
Inspector, RuntimeAgent}`: the binding carries the resolved lineage, target
and revision, the selected lens and order, the handle as passed, the
subject hash, and the frozen request context (`reviewFrozenRequestContext`);
`RuntimeAgent` is the state's frozen runtime. **The caller owns the open
inspector** and must close it (R6 does it through `reviewLensContextCleanup`
with `deps.close`).

### 2.4 Typed refusal and deadline helpers

- `reviewLensContextError{Code, Action}` renders
  `<code>: provider-owned reviewer lens context was not produced; <action>`.
- `reviewLensContextRefusal(code, action)` wraps it with
  `reviewPreflightError` (R4): the message is unchanged, the classification is
  the generic `invalid_request`, and `errors.As` still reaches the typed error.
- `reviewLensContextDeadline(ctx, err)`: `lens_context_deadline_exceeded` /
  deadline action when the context's error or `err` is (or wraps)
  `context.DeadlineExceeded`; else `lens_context_canceled` / refresh when
  either is `context.Canceled`; else nil. Deadline wins.
- `reviewLensContextInspectionFailure(ctx, err)`: the deadline refusal when
  there is one, else `lens_context_inspection_failed` / refresh.
- `reviewLensContextCleanup[T](ctx, result, operationErr, close)` calls
  `close()` exactly once. Close succeeds: returns `(result, operationErr)`
  unchanged. Close fails and `operationErr` is set: zero value and
  `errors.Join(operationErr, closeErr)`. Close fails after a successful
  operation: zero value and `errors.Join(inspection_failed refusal, closeErr)`
  — never a deadline or canceled code, whatever the context says (the context
  argument is ignored).
- `reviewIsLensContextBudgetRefusal(err)`: true when `errors.As` finds a
  `*reviewLensContextError` with code `lens_context_budget_exceeded`.

Action constants (exact text pinned in `TestContractR7LensContextFrozenValues`):
refresh, budget, START budget, START request budget, START request share,
empty patch, deadline, conflict (unused), collection closed, and the START
refresh command `lsh review status --contract lsh.review-integration/v2 --next-transition --base-ref HEAD~1 --committed-only`.
Every one that refers to the next transition embeds
`reviewNextTransitionRefreshCommand` (R8).

### 2.5 Numstat and generated summaries

`reviewLensContextParseNumstat(payload, manifest)`: splits on `\n` after
removing one trailing newline, skips empty lines, each line is
`<additions>\t<deletions>\t<path>`; a path starting with `"` is
`strconv.Unquote`d. Refusals, checked per line in this order:

```text
immutable numstat metadata is malformed: "<line>"           (fewer than 3 fields)
decode immutable numstat path "<raw>": <strconv error>
immutable numstat metadata names unexpected path "<path>"   (not in the manifest)
immutable numstat metadata repeats path "<path>"
immutable numstat metadata has incomplete binary counts for "<path>"   (one "-" only)
immutable numstat additions for "<path>" are invalid        (not an int, or negative)
immutable numstat deletions for "<path>" are invalid
```

then `immutable numstat metadata covers <n> paths, want <m>` when not every
manifest path is covered. `-\t-` marks a binary entry.

`reviewLensContextOmitsContent(entry)`: generated and not a dependency
lockfile. `reviewLensContextGeneratedSummaryFor(index, entry, frozen, stats)`:
needs the frozen path object IDs (`generated path has no immutable blob identities`)
and a numstat entry (`generated path has no immutable numstat metadata`);
returns the compact JSON of 1.2 with the manifest entry's fields, the numstat
counts and binary flag, the two object IDs, `generated` and `content_omitted`
true, and `content_disclosure`
`the reviewer did not receive and did not examine content hunks; blob IDs identify bytes, not their correctness`.

### 2.6 Last-event closure

`closeReviewOnLastCapturedLens(ctx, repo, store, record, runtime)`, called
by R6 after an admitted lens capture:

1. Discover the captured reviewer artifacts at the state's capture phase
   (`discoverCapturedReviewerArtifacts`, R6). Fewer artifacts than selected
   lenses: return `(nil, nil)` — not the last event.
2. Build the captured view and its compact input (R6, R1).
3. Refuter claims for the initial target and the state's frozen runtime;
   `errReviewProviderRefuterNotRequired` means none.
4. With claims: read the captured refuter result. Not captured: if the
   `runtime` argument cannot capture in process, return `(nil, nil)`;
   otherwise run `reviewProviderCaptureRefuter` (R6); an error is returned; a
   run that captured nothing is
   ``compiled provider refuter was required but no result was captured; rerun `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition` and follow its capture route``;
   after a capture, reload the record and start over with it. Any other read
   error is returned. When captured, rebuild the view and input.
5. Clear `ReviewerContextLevel`, `CompleteReview(input)`; if the state is
   then `validating`, `CloseCleanReviewOnLastEvent()`.
6. Persist: `approved` through `CommitApprovedCompactAcknowledgement(ctx,
   store, record.Revision, "review/complete-review", state)` (error wrapped
   `commit approved review acknowledgement with final lens capture: %w`; the
   revision is the acknowledgement's expected revision); every other state
   through `store.Replace(record.Revision, "review/complete-review", state)`.
7. Closure with operation `review/capture-result`:

| State | action | Other fields |
|---|---|---|
| approved | `the approved review completed on the last admitted event and awaits its exact acknowledgement` | `advisory_findings` (`AdvisoryFindingSetFor`), `reviewer_results` (copy of the view's lens results), `acknowledgement` (2.8) |
| correction_required | `candidate-caused severe findings require one bounded correction` | `status_continuation` (2.8, agent from the `runtime` argument); a target kind without one fails `correction-required review has unsupported initial target kind %q` |
| escalated | `review completed with inconclusive severe findings; maintainer action is informational` | `escalation` |
| other | — | error `last reviewer capture produced unsupported state %q` |

`closeCorrectionOnCapturedValidator(ctx, repo, store, record, fix, request, validation)`,
called by R6 after an admitted targeted validator result:

1. The request must validate and the validation must carry its request hash
   and correction target identity, else
   `targeted validator result does not bind the correction request`.
2. Changed lines of `fix` and the corrected candidate (initial snapshot plus
   `fix`) from `SnapshotBuilder{Repo: repo}`; errors returned as is.
3. `CompleteCorrectionVerification(fix, actual, validation, complete)`.
4. Persist as in step 6 above with operation
   `review/complete-correction-verification` (approved wrap:
   `commit approved review acknowledgement with targeted validator capture: %w`).
5. Closure with operation `review/capture-validation` and
   `advisory_findings` for every state: approved — the approved action,
   `reviewer_results` from `CompactReviewView()` (error wrapped
   `derive approved reviewer results for terminal validator closure: %w`),
   `acknowledgement`; escalated — `escalation` and the rejected-validator
   action (2.8); other — `targeted validator capture produced unsupported state %q`.

`newCorrectionCapturedValidatorClosure(repo, state, revision, request)`
replays the closure of an already admitted rejection without any store
write, so a replay is identical. Refusals in order:
`targeted validator closure does not bind an escalated correction` (invalid
request, state not escalated, or no correction attempt);
`targeted validator closure request does not bind the terminal correction`
(hash or target differ from the last attempt);
`targeted validator closure has no canonical rejection evidence`;
`targeted validator closure evidence does not match its rejected verdict`
(evidence does not validate against the rebuilt validation, or both checks
passed). The closure carries `targeted_validator_evidence`, `escalation`,
`advisory_findings`, the rejected action and `store_revision` = `revision`.

`reviewLastCapturedLensClosureSuperseded(store, record)` is true when the
store no longer exists (`os.ErrNotExist` from `Load`), or when it loads with
a revision other than `record.Revision` and a state other than `reviewing`;
false on any other load error. R6 uses it to turn a stale-revision failure
of its own closure into the ordinary capture acknowledgement.

### 2.7 Opaque repository-context failures

- `reviewOpaqueContextOperationError{Code, Action, Cause}` renders
  `<code>: provider-issued review repository context operation failed; <action>`
  or, with a cause, `<code>: provider-issued review repository context operation failed; cause: <cause>; <action>`.
- `reviewOpaqueContextCause(code, action, err)` wraps it with
  `reviewPreflightError` after scrubbing the cause:
  `reviewOpaqueContextCauseChain` walks `errors.Unwrap`, trims each message,
  skips empty ones and ones already contained in what was collected, joins
  with `: `; then R4's `reviewScrubDefectReportField`; then at most 512 runes
  followed by ` (truncated)`.
- `resolveOpaqueReviewRepositoryRoot(ctx, repo, handle, binding)`:
  `reviewtransaction.ResolveReviewRepositoryContext`, failures classified by
  `reviewRepositoryContextResolutionFailure`:

| Cause (first match) | Code | Cause shown | Action |
|---|---|---|---|
| Git ownership refusal | `git_repository_untrusted` | no | restart the host under a Git context that trusts the repository (exact text pinned) |
| wraps `ErrCompactAuthorityFromNewerRelease` | `review_authority_newer_release` | yes | upgrade, or run `which -a lsh` |
| `*ReviewRepositoryContextV2ResolutionError` | `rctx2_resolution_failed` | yes | inspect the cause; verify `--cwd` |
| wraps `ErrReviewRepositoryContextV2BindingUnusable` | `rctx2_binding_unusable` | yes | verify `--cwd`, refresh without reconstructing tokens |
| anything else | `repository_context_unavailable` | yes | `refresh the exact native next_transition before retrying` |

- `reviewGitOwnershipRefusal(err)`: `errors.As` a `*GitCommandError` with
  exit code 128 whose output contains
  `git config --global --add safe.directory ` and has a line (CR trimmed)
  starting `fatal: ` that contains either
  `detected dubious ownership in repository at '` or both
  `unsafe repository ('` and `' is owned by someone else)`.

### 2.8 Continuations printed by closures and stops

- `reviewApprovedAcknowledgementTransition(repo, ack)`: the execute
  transition `review.acknowledge-approved` (reason
  `approved_acknowledgement_required`) with arguments `cwd`, `lineage`,
  `target`, `expected-revision`, `token`, precondition `state=approved`, and
  binding lineage/target/revision from the acknowledgement; returns its
  `Execute` part.
- `reviewCorrectionStatusContinuation(repo, state, revision, runtime)`:
  `review.status` (reason `correction_status_required`) with `cwd`,
  `contract` (`lsh.review-integration/v2`), `next-transition=true`,
  `lineage`, `agent` only when the runtime is non-empty, then by initial
  target kind: base diff — `base-ref` (base tree) and `committed-only=true`;
  current changes — `projection=staged` only when staged; base workspace
  overlay — `base-ref`, `workspace-overlay=true`, and `projection=staged`
  when staged; any other kind — nil. Precondition
  `state=correction_required`; binding lineage, revision, initial identity.
- `reviewRejectedValidatorClosureAction(repo, escalation)`:
  `the targeted validator rejected the correction; maintainer action is informational`
  unless the escalation cause is `targeted_validator_rejected`, then
  `the targeted validator rejected the correction; the lineage is stopped. `
  followed by `reviewRejectedValidatorPreflightGuidance(repo, "this closure's lineage_id and store_revision")`.
- `reviewRejectedValidatorPreflightGuidance(repo, fields)`: the
  `review.repair` command line for `cwd`, `contract`, `preflight=true`, set
  in a code span whose backtick delimiter is one longer than the longest
  backtick run inside the command, then fixed sentences naming `fields`
  (exact text pinned).
- `reviewCorrectionReleaseContinuation(repo, agent, eligibility)`: nil when
  the trimmed repo is empty, eligibility is nil or not eligible; else
  operation `abandon`, command
  `<managedAssetsContinuationExecutable()> review abandon --cwd <shell word of repo>`,
  agent trimmed, and a fixed detail sentence (pinned).

Command lines come from R3's `reviewTransitionCommandLine` (the
`--name=value` token form, shell-quoted).

### 2.9 Budget probes and classifiers

- `reviewLensContextBudgetProbe(ctx, deps, repo, state, revision, runtime)`
  (tri-state `reviewLensContextRepresentable`, `reviewLensContextOverBudget`,
  `reviewLensContextUnproven`): within its own `deps.timeout`, prepares the
  inspector for the initial snapshot (closed when done, close error
  ignored), derives the repository-context handle for (lineage, initial
  identity, revision), and for every selected lens in order builds the
  subject and the full block with the state's frozen request context and
  **the state's frozen runtime** (the `runtime` argument is unused). A budget
  refusal is over budget; any other failure is unproven with its error.
  Then `reviewProviderRoleEnvelopeFloor` (R6) with the frozen policy (empty
  when absent), request context and initial snapshot: budget refusal — over
  budget; other error — unproven. Else representable.
- `reviewLensContextStatusBudgetExhausted(...)`: true only for over budget.
- `reviewLensContextCompactAtomicStartBudgetRefusal(ctx, repo, request)`:
  nil when no lens is selected. Otherwise copies the binding's slices, sets
  it as the state's initial atomic start, derives the revision
  (`derive compact atomic START reviewer-context binding: %w`,
  preflight-classified), probes; anything but over budget is nil. Over
  budget is `reviewPreflightRefusal(reason, lens_context_budget_exceeded
  error)` with `reviewLensContextStartBudgetReason` and the START budget
  action; with a frozen request context the probe is repeated without it:
  representable alone — `reviewLensContextStartRequestBudgetReason` and the
  START request action; else the START action plus the share sentence.
- `reviewCorrectionContextBudgetProbe(ctx, repo, state, revision)`: resolves
  the correction (`reviewProviderTargetedValidatorCorrection`) and builds the
  real targeted validator request (`reviewProviderNewTargetedValidatorRequest`,
  both R6); budget refusal — over budget; any other failure — unproven.
  `reviewCorrectionContextBudgetExhausted` is true only for over budget.
- `reviewCorrectionContextBudgetRefusal(ctx, repo, lineage, err)`: a
  non-budget `err` goes through `reviewPreflightError`. A budget one reads
  `InspectCompactPristineAbandonment` (failure counts as not eligible) and
  returns `reviewPreflightRefusal(reviewCorrectionContextBudgetReason,
  reviewLensContextError{correction_context_budget_exceeded, action})`.
- `reviewCorrectionContextBudgetAction(eligibility, repo, lineage)`: the
  preamble sentence, then either the not-eligible text (ask a maintainer or
  disable review for the clone) or the abandon command with `%q`-quoted
  repo, lineage and revision, the snapshot identity, and the same disable
  fallback (exact texts pinned).
- `reviewProviderCaptureBudgetRefusal(err)`: non-budget — `reviewPreflightError`;
  budget — `reviewPreflightRefusal(reviewProviderCaptureBudgetReason, err)`.
- `reviewEffectiveRuntime(declared, frozen)`: declared when non-empty, else
  the frozen runtime.

The four preflight reasons (code, message, next action `stop`) are pinned
in `TestContractR7LensContextFrozenValues`.

### 2.10 capture-correction-plan

1. Any positional argument, blank `--lineage`, `--target`,
   `--expected-revision`, `--request-hash`, or `--correction-lines` <= 0:
   `review capture-correction-plan requires --lineage, --target, --expected-revision, --request-hash, and positive --correction-lines`
   (preflight).
2. With a trimmed `--repository-context`: `resolveOpaqueReviewRepositoryRoot`
   with the trimmed binding, then the kill switch
   (`authorizeReviewAuthorityMutation`). Without one:
   `resolveReviewMutationRoot(ctx, --cwd)` (R5; root errors unwrapped).
3. Discover the trimmed lineage; failure — with context the opaque
   `repository_context_authority_unavailable` cause (action
   `refresh the exact native next_transition before retrying`), else
   `reviewPreflightError(err)` with the discovery message itself.
4. Revision, state `correction_required` and **current** snapshot identity
   must match (trimmed), else a capture-binding-mismatch refusal:
   ``correction-plan capture binding does not match the current correction authority; rerun `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition` before retrying``.
5. `BuildCorrectionPlanRequest(state, revision)`; error — binding mismatch
   with that error. Request hash or target differing — binding mismatch:
   ``correction-plan capture request does not match current authority; rerun `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition` before retrying``.
6. `BeginCorrection(lines)`; error — `reviewPreflightError(err)` (nothing
   persisted).
7. `store.Replace(record.Revision, "review/begin-fix", state)`; error
   returned unwrapped.
8. Print the correction plan capture (1.2): state stays
   `correction_required`, `store_revision` is the new revision.

### 2.11 capture-unachievable

1. Positional argument or blank `--lineage`, `--target`,
   `--expected-revision`, `--request-hash`:
   ``review capture-unachievable requires --lineage, --target, --expected-revision, and --request-hash; `lsh review status --contract lsh.review-integration/v2 --next-transition` prints the exact bindings``.
2. `--withdraw` with a non-blank `--reason` or `--detail`:
   `review capture-unachievable --withdraw=true cannot be combined with --reason or --detail: a withdrawal retracts the exact recorded declaration and carries no new evidence`.
   Without `--withdraw`, a blank reason:
   ``review capture-unachievable requires --reason unless --withdraw=true is set; `lsh review status --contract lsh.review-integration/v2 --next-transition` prints the exact bindings``.
3. Trimmed `--detail` longer than 512 bytes:
   `review capture-unachievable --detail exceeds 512 bytes`.
4. Root: with a trimmed context handle, `resolveOpaqueReviewRepositoryRoot`
   with the **untrimmed** lineage, target and revision; without,
   `SnapshotBuilder{Repo: cwd}.ResolveRepositoryRoot` wrapped
   `resolve review repository root: %w` (not classified).
5. Kill switch, in both modes.
6. Discover the untrimmed lineage; failure — with context the opaque
   `repository_context_authority_unavailable` cause; else
   `resolve reviewing authority for lineage %q under repository %q: %w`
   (preflight).
7. State `reviewing`, lineage, initial identity and capture phase revision
   equal to the untrimmed flags, else a binding-mismatch refusal: with
   context, one naming the refresh command; without, one naming the
   repository root and the status command (both texts as in the source; not
   test-pinned).
8. Withdraw: `WithdrawUnachievableLensAttempt` with the revision, initial
   identity and `--request-hash`; error — preflight; print the withdrawal
   with `withdrawn` = whether a declaration was removed (false is success).
9. Declare: frozen candidate of the initial snapshot
   (`derive reviewer artifact subject: %w`, preflight); for each selected
   lens in order that has no active admitted result, derive its subject;
   the first whose subject hash equals `--request-hash` is the slot. None:
   binding mismatch
   `review capture-unachievable request hash does not match any outstanding selected lens slot; refresh the binding with lsh review status --cwd <repo> --contract <same-contract> --next-transition`.
   Record it (`RecordUnachievableLensAttempt` with lens, order, hash,
   trimmed reason and detail; error preflight) and print the declaration.

### 2.12 acknowledge-approved

No trimming and no preflight classification. Positional argument —
`unexpected review acknowledge-approved argument %q`; any of `--lineage`,
`--target`, `--expected-revision`, `--token` empty —
`review acknowledge-approved requires --lineage, --target, --expected-revision, and --token`.
Then `AcknowledgeApprovedCompactAuthority(ctx with memo, cwd, lineage,
target, revision, token)`; its error is returned as is (for example
`approved acknowledgement token is malformed`); success prints the
acknowledged document.

### 2.13 Files and environment

Reads the repository through `reviewtransaction` and the compact store.
Writes only through the compact store (`Replace`, acknowledgement commit,
unachievable record and withdrawal). lens-context writes nothing.

## 3. Rules shared with the rest of the package

- `reviewLastEventClosureSchema` is also the schema id of the correction plan
  capture.
- `reviewCorrectionContextBudgetCode` (`correction_context_budget_exceeded`)
  is used by STATUS narration and transitions (R1, R3, R5).
- The lens refusal code `lens_context_budget_exceeded` is shared by START,
  STATUS, refuter and validator captures; `reviewIsLensContextBudgetRefusal`
  is the only test for it.
- The preflight result type is shared with R6's capture-result preflight.
- `reviewGitOwnershipRefusal` is also used by R4's failure envelope.

## 4. Seam

Built mechanically with a `go/types` scan of `./internal/cli` and its test
files (export data from `go list -export -deps -test`), as in `cli-r2.md`
§4. **181 entries in 4.1, 53 in 4.2** (the counts include the uses by
`cli_r7_contract_test.go`; without it 4.1 has 133). No package outside
`internal/cli` names an identifier of the unit.

### 4.1 Identifiers the unit defines and others use

Signatures a rewrite must keep:

```go
func RunReviewLensContext(args []string, stdout io.Writer) error
func RunReviewCaptureCorrectionPlan(args []string, stdout io.Writer) error
func RunReviewCaptureUnachievable(args []string, stdout io.Writer) error
func RunReviewAcknowledgeApproved(args []string, stdout io.Writer) error
func runReviewLensContext(args []string, help io.Writer, deps reviewLensContextDeps) (payload []byte, err error)
type reviewLensContextDeps struct {
	timeout  time.Duration
	resolve  func(context.Context, string, string, reviewtransaction.ReviewRepositoryContextBinding) (string, reviewtransaction.ReviewRepositoryContextBinding, error)
	discover func(context.Context, string, string, bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error)
	prepare  func(reviewtransaction.SnapshotBuilder, context.Context, reviewtransaction.Snapshot) (reviewLensCandidateInspector, error)
	inspect  func(context.Context, reviewLensCandidateInspector, string, int, string) ([]byte, error)
	close    func(reviewLensCandidateInspector) error
}
type reviewLensCandidateInspector interface {
	FrozenCandidateContext() reviewtransaction.FrozenCandidateContext
	Inspect(context.Context, string, int, string) ([]byte, error)
	Close() error
}
type reviewLensContextBinding struct { Lineage, Target, Lens string; Order int; Revision, RepositoryContext, SubjectHash string; requestContext string } // JSON tags of 1.2
type reviewLensAuthority struct { Store reviewtransaction.CompactStore; Binding reviewLensContextBinding; Subject reviewtransaction.ArtifactSubject; Frozen reviewtransaction.FrozenCandidateContext; Inspector reviewLensCandidateInspector; RuntimeAgent string }
type reviewLensContextError struct{ Code, Action string }
type reviewLensContextNumstatEntry struct{ additions, deletions int; binary bool }
type reviewLensContextProbeOutcome int
type reviewOpaqueContextOperationError struct{ Code, Action, Cause string }
func reviewLensContextDependencies() reviewLensContextDeps
func resolveReviewLensAuthority(ctx context.Context, deps reviewLensContextDeps, repo, repositoryContext, lens string, requested reviewtransaction.ReviewRepositoryContextBinding) (reviewLensAuthority, error)
func reviewLensContextBlock(ctx context.Context, deps reviewLensContextDeps, inspector reviewLensCandidateInspector, binding reviewLensContextBinding, subject reviewtransaction.ArtifactSubject, frozen reviewtransaction.FrozenCandidateContext, runtime string) ([]byte, error)
func reviewLensContextCleanup[T any](_ context.Context, result T, operationErr error, close func() error) (T, error)
func reviewLensContextRefusal(code, action string) error
func reviewLensContextInspectionFailure(ctx context.Context, err error) error
func reviewLensContextRuntimeBudget(runtime string) int
func reviewLensContextParseNumstat(payload []byte, manifest []reviewtransaction.ChangedPathManifestEntry) (map[string]reviewLensContextNumstatEntry, error)
func reviewLensContextOmitsContent(entry reviewtransaction.ChangedPathManifestEntry) bool
func reviewLensContextGeneratedSummaryFor(index int, entry reviewtransaction.ChangedPathManifestEntry, frozen reviewtransaction.FrozenCandidateContext, stats map[string]reviewLensContextNumstatEntry) ([]byte, error)
func reviewLensContextBudgetProbe(ctx context.Context, deps reviewLensContextDeps, repo string, state reviewtransaction.CompactState, revision string, runtime model.AgentID) (reviewLensContextProbeOutcome, error)
func reviewLensContextStatusBudgetExhausted(ctx context.Context, repo string, state reviewtransaction.CompactState, revision string, runtime model.AgentID) bool
func reviewLensContextCompactAtomicStartBudgetRefusal(ctx context.Context, repo string, request reviewtransaction.CompactAtomicStartRequest) error
func reviewEffectiveRuntime(declared model.AgentID, frozen string) model.AgentID
func reviewCorrectionContextBudgetExhausted(ctx context.Context, repo string, state reviewtransaction.CompactState, revision string) bool
func reviewCorrectionContextBudgetRefusal(ctx context.Context, repo, lineage string, err error) error
func reviewCorrectionContextBudgetAction(eligibility reviewtransaction.CompactAbandonEligibility, repo, lineage string) string
func reviewCorrectionReleaseContinuation(repo, agent string, eligibility *reviewtransaction.CompactAbandonEligibility) *ReviewStopContinuation
func reviewProviderCaptureBudgetRefusal(err error) error
func resolveOpaqueReviewRepositoryRoot(ctx context.Context, repo, handle string, binding reviewtransaction.ReviewRepositoryContextBinding) (string, error)
func reviewOpaqueContextCause(code, action string, cause error) error
func reviewRepositoryContextResolutionFailure(err error) error
func reviewGitOwnershipRefusal(err error) bool
func closeReviewOnLastCapturedLens(ctx context.Context, repo string, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord, runtime model.AgentID) (*reviewLastEventClosureResult, error)
func closeCorrectionOnCapturedValidator(ctx context.Context, repo string, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord, fix reviewtransaction.Snapshot, request reviewtransaction.TargetedValidationRequest, validation reviewtransaction.ScopedValidationResult) (*reviewLastEventClosureResult, error)
func newCorrectionCapturedValidatorClosure(repo string, state reviewtransaction.CompactState, revision string, request reviewtransaction.TargetedValidationRequest) (*reviewLastEventClosureResult, error)
func reviewLastCapturedLensClosureSuperseded(store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord) bool
func reviewApprovedAcknowledgementTransition(repo string, acknowledgement reviewtransaction.ApprovedCompactAcknowledgement) *ReviewTransitionExecution
func reviewCorrectionStatusContinuation(repo string, state reviewtransaction.CompactState, revision string, runtime model.AgentID) *ReviewTransitionExecution
func reviewRejectedValidatorPreflightGuidance(repo, bindingFields string) string
```

The output structs (`reviewLastEventClosureResult`,
`reviewCorrectionPlanCaptureResult`, `reviewUnachievableLensCaptureArtifact`,
`reviewUnachievableLensWithdrawalArtifact`, `reviewAcknowledgedResult`,
`reviewCapturePreflightResult`, `reviewLensContextGeneratedSummary`) keep the
Go field names listed below and the JSON names and order of 1.2. Closure
field types: `State reviewtransaction.State`, `TargetedValidatorEvidence
*reviewtransaction.CompactTargetedValidatorEvidence`, `Escalation
*reviewtransaction.CompactEscalationEvidence`, `AdvisoryFindings
*reviewtransaction.AdvisoryFindingSet`, `ReviewerResults
*[]reviewtransaction.LensResult`, `StatusContinuation` and `Acknowledgement`
`*ReviewTransitionExecution`; preflight: `ArtifactSubject
reviewtransaction.ArtifactSubject`, `ChangedPathManifest
[]reviewtransaction.ChangedPathManifestEntry`; plan: `State
reviewtransaction.State`; summary: `Status
reviewtransaction.CandidatePathStatus`. Constants are untyped (strings, and
ints for `gitDieExitCode`, `reviewLensContextByteBudget`,
`reviewOpaqueContextCauseLimit`, `reviewUnachievableLensDetailLimit`);
`reviewLensContextTimeout` is a `time.Duration`; the four reasons are
`reviewPreflightReason` variables.

Full list (kind, name, production users, number of test files):

- const `gitDieExitCode` — 2 test files
- const `gitSafeDirectoryHint` — 2 test files
- const `reviewAcknowledgedSchema` — `review_run.go`; 4 test files
- const `reviewApprovedLastEventAcknowledgementAction` — 3 test files
- const `reviewAuthorityNewerReleaseCode` — 2 test files
- const `reviewCaptureCorrectionPlanOperation` — `review_next_transition.go`, `review_operation_contract.go`, `review_run.go`; 6 test files
- const `reviewCapturePreflightCapability` — `review_artifact.go`; 1 test file
- const `reviewCapturePreflightSchema` — `review_artifact.go`; 2 test files
- const `reviewCaptureUnachievableCaptureOperation` — `review_next_transition.go`, `review_operation_contract.go`, `review_run.go`; 2 test files
- const `reviewCorrectionContextBudgetCode` — `review_narration.go`, `review_next_transition.go`, `review_status_contract.go`; 4 test files
- const `reviewGitTrustRefusalAction` — `review_operation_contract.go`; 0 test files
- const `reviewGitTrustRefusalCode` — `review_operation_contract.go`; 2 test files
- const `reviewLastEventClosureSchema` — 10 test files
- const `reviewLensContextBindingHeader` — 1 test file
- const `reviewLensContextBudgetAction` — `review_provider_roles.go`; 3 test files
- const `reviewLensContextByteBudget` — 4 test files
- const `reviewLensContextCollectionClosedAction` — 1 test file
- const `reviewLensContextConflictAction` — 1 test file
- const `reviewLensContextContextHeader` — 1 test file
- const `reviewLensContextDeadlineAction` — 2 test files
- const `reviewLensContextEmptyPatchAction` — `review_provider.go`; 1 test file
- const `reviewLensContextGenerated` — 1 test file
- const `reviewLensContextInstruction` — 1 test file
- const `reviewLensContextNameStatus` — 1 test file
- const `reviewLensContextNumstat` — 1 test file
- const `reviewLensContextPatch` — 1 test file
- const `reviewLensContextRefreshAction` — `review_artifact.go`; 1 test file
- const `reviewLensContextResultSchema` — 2 test files
- const `reviewLensContextStartBudgetAction` — 2 test files
- const `reviewLensContextStartBudgetRefreshCommand` — 2 test files
- const `reviewLensContextStartRequestBudgetAction` — 1 test file
- const `reviewLensContextStartRequestShareAction` — 1 test file
- const `reviewLensContextTerminator` — 2 test files
- const `reviewLensContextTimeout` — 1 test file
- const `reviewLensContextUnproven` — 1 test file
- const `reviewOpaqueContextCauseLimit` — 1 test file
- const `reviewRejectedValidatorCause` — `review_facade.go`; 1 test file
- const `reviewUnachievableLensCaptureSchema` — 1 test file
- const `reviewUnachievableLensDetailLimit` — 1 test file
- const `reviewUnachievableLensWithdrawalSchema` — 1 test file
- field `reviewAcknowledgedResult.Action` — 2 test files
- field `reviewAcknowledgedResult.Authority` — `review_run.go`; 2 test files
- field `reviewAcknowledgedResult.ConsumedRevision` — 2 test files
- field `reviewAcknowledgedResult.LineageID` — `review_run.go`; 2 test files
- field `reviewAcknowledgedResult.Operation` — 2 test files
- field `reviewAcknowledgedResult.Schema` — `review_run.go`; 2 test files
- field `reviewAcknowledgedResult.TargetIdentity` — `review_run.go`; 2 test files
- field `reviewCapturePreflightResult.ArtifactSubject` — `review_artifact.go`; 4 test files
- field `reviewCapturePreflightResult.BaseTree` — `review_artifact.go`; 0 test files
- field `reviewCapturePreflightResult.CandidateTree` — `review_artifact.go`; 0 test files
- field `reviewCapturePreflightResult.Capability` — `review_artifact.go`; 0 test files
- field `reviewCapturePreflightResult.ChangedPathManifest` — `review_artifact.go`; 5 test files
- field `reviewCapturePreflightResult.Lens` — `review_artifact.go`; 0 test files
- field `reviewCapturePreflightResult.LineageID` — `review_artifact.go`; 0 test files
- field `reviewCapturePreflightResult.RepositoryRoot` — `review_artifact.go`; 2 test files
- field `reviewCapturePreflightResult.Schema` — `review_artifact.go`; 0 test files
- field `reviewCapturePreflightResult.SelectedOrder` — `review_artifact.go`; 0 test files
- field `reviewCapturePreflightResult.TargetIdentity` — `review_artifact.go`; 0 test files
- field `reviewCorrectionPlanCaptureResult.CorrectionLines` — 1 test file
- field `reviewCorrectionPlanCaptureResult.LineageID` — 2 test files
- field `reviewCorrectionPlanCaptureResult.State` — 1 test file
- field `reviewCorrectionPlanCaptureResult.StoreRevision` — 1 test file
- field `reviewCorrectionPlanCaptureResult.TargetIdentity` — 2 test files
- field `reviewLastEventClosureResult.Acknowledgement` — 9 test files
- field `reviewLastEventClosureResult.Action` — 3 test files
- field `reviewLastEventClosureResult.AdvisoryFindings` — 1 test file
- field `reviewLastEventClosureResult.Escalation` — 2 test files
- field `reviewLastEventClosureResult.LineageID` — 8 test files
- field `reviewLastEventClosureResult.Operation` — `review_provider_role_capture.go`; 10 test files
- field `reviewLastEventClosureResult.ReviewerResults` — 2 test files
- field `reviewLastEventClosureResult.Schema` — 5 test files
- field `reviewLastEventClosureResult.State` — 19 test files
- field `reviewLastEventClosureResult.StatusContinuation` — 7 test files
- field `reviewLastEventClosureResult.StoreRevision` — 5 test files
- field `reviewLastEventClosureResult.TargetedValidatorEvidence` — 2 test files
- field `reviewLensAuthority.Binding` — `review_provider.go`; 0 test files
- field `reviewLensAuthority.Frozen` — `review_provider.go`; 0 test files
- field `reviewLensAuthority.Inspector` — `review_provider.go`; 0 test files
- field `reviewLensAuthority.RuntimeAgent` — `review_provider.go`; 0 test files
- field `reviewLensAuthority.Store` — `review_provider.go`; 0 test files
- field `reviewLensAuthority.Subject` — `review_provider.go`; 0 test files
- field `reviewLensContextBinding.Lens` — `review_artifact.go`; 2 test files
- field `reviewLensContextBinding.Lineage` — `review_artifact.go`; 2 test files
- field `reviewLensContextBinding.Order` — `review_artifact.go`; 2 test files
- field `reviewLensContextBinding.RepositoryContext` — 2 test files
- field `reviewLensContextBinding.Revision` — 2 test files
- field `reviewLensContextBinding.SubjectHash` — 2 test files
- field `reviewLensContextBinding.Target` — `review_artifact.go`; 2 test files
- field `reviewLensContextBinding.requestContext` — 1 test file
- field `reviewLensContextDeps.close` — `review_provider.go`; 1 test file
- field `reviewLensContextDeps.discover` — 1 test file
- field `reviewLensContextDeps.inspect` — 1 test file
- field `reviewLensContextDeps.prepare` — 2 test files
- field `reviewLensContextDeps.resolve` — 1 test file
- field `reviewLensContextDeps.timeout` — `review_provider.go`; 1 test file
- field `reviewLensContextError.Action` — 1 test file
- field `reviewLensContextError.Code` — 4 test files
- field `reviewLensContextGeneratedSummary.Additions` — 1 test file
- field `reviewLensContextGeneratedSummary.ContentOmitted` — 1 test file
- field `reviewLensContextGeneratedSummary.Deletions` — 1 test file
- field `reviewLensContextGeneratedSummary.Disclosure` — 1 test file
- field `reviewLensContextGeneratedSummary.Generated` — 1 test file
- field `reviewLensContextGeneratedSummary.NewMode` — 1 test file
- field `reviewLensContextGeneratedSummary.NewObjectID` — 1 test file
- field `reviewLensContextGeneratedSummary.OldMode` — 1 test file
- field `reviewLensContextGeneratedSummary.OldObjectID` — 1 test file
- field `reviewLensContextGeneratedSummary.Path` — 1 test file
- field `reviewLensContextGeneratedSummary.Status` — 1 test file
- field `reviewLensContextNumstatEntry.additions` — 1 test file
- field `reviewLensContextNumstatEntry.binary` — 1 test file
- field `reviewLensContextNumstatEntry.deletions` — 1 test file
- field `reviewOpaqueContextOperationError.Action` — `review_artifact.go`; 1 test file
- field `reviewOpaqueContextOperationError.Cause` — 1 test file
- field `reviewOpaqueContextOperationError.Code` — `review_artifact.go`; 2 test files
- field `reviewUnachievableLensCaptureArtifact.Lens` — 1 test file
- field `reviewUnachievableLensCaptureArtifact.Recorded` — 1 test file
- field `reviewUnachievableLensCaptureArtifact.SelectedOrder` — 1 test file
- field `reviewUnachievableLensWithdrawalArtifact.Withdrawn` — 1 test file
- func `RunReviewAcknowledgeApproved` — `review_facade.go`; 1 test file
- func `RunReviewCaptureCorrectionPlan` — `review_facade.go`; 8 test files
- func `RunReviewCaptureUnachievable` — `review_facade.go`; 1 test file
- func `RunReviewLensContext` — `review_facade.go`; 1 test file
- func `closeCorrectionOnCapturedValidator` — `review_provider_roles.go`; 1 test file
- func `closeReviewOnLastCapturedLens` — `review_artifact.go`, `review_provider_role_capture.go`; 0 test files
- func `newCorrectionCapturedValidatorClosure` — `review_provider_role_capture.go`, `review_provider_roles.go`; 1 test file
- func `resolveOpaqueReviewRepositoryRoot` — `review_artifact.go`, `review_inspect_candidate.go`, `review_provider_role_capture.go`; 0 test files
- func `resolveReviewLensAuthority` — `review_provider.go`; 1 test file
- func `reviewApprovedAcknowledgementTransition` — `review_facade.go`, `review_next_transition.go`; 1 test file
- func `reviewCorrectionContextBudgetAction` — `review_narration.go`; 2 test files
- func `reviewCorrectionContextBudgetExhausted` — `review_facade.go`; 0 test files
- func `reviewCorrectionContextBudgetRefusal` — `review_provider_role_capture.go`; 1 test file
- func `reviewCorrectionReleaseContinuation` — `review_next_transition.go`; 2 test files
- func `reviewCorrectionStatusContinuation` — 3 test files
- func `reviewEffectiveRuntime` — `review_facade.go`; 1 test file
- func `reviewGitOwnershipRefusal` — `review_operation_contract.go`; 1 test file
- func `reviewIsLensContextBudgetRefusal` — 1 test file
- func `reviewLastCapturedLensClosureSuperseded` — `review_artifact.go`; 1 test file
- func `reviewLensContextBlock` — `review_provider.go`; 2 test files
- func `reviewLensContextBudgetProbe` — 1 test file
- func `reviewLensContextCleanup` — `review_provider.go`; 2 test files
- func `reviewLensContextCompactAtomicStartBudgetRefusal` — `review_facade.go`; 1 test file
- func `reviewLensContextDeadline` — 1 test file
- func `reviewLensContextDependencies` — `review_artifact.go`; 2 test files
- func `reviewLensContextGeneratedSummaryFor` — `review_provider.go`; 1 test file
- func `reviewLensContextInspectionFailure` — `review_provider.go`; 1 test file
- func `reviewLensContextInstructionText` — 1 test file
- func `reviewLensContextOmitsContent` — `review_provider.go`; 1 test file
- func `reviewLensContextParseNumstat` — `review_provider.go`; 1 test file
- func `reviewLensContextRefusal` — `review_provider.go`, `review_provider_roles.go`; 1 test file
- func `reviewLensContextRuntimeBudget` — `review_provider_correction.go`, `review_provider_roles.go`; 3 test files
- func `reviewLensContextSelectedOrder` — 1 test file
- func `reviewLensContextStatusBudgetExhausted` — `review_facade.go`; 1 test file
- func `reviewOpaqueContextCause` — `review_artifact.go`; 0 test files
- func `reviewOpaqueContextCauseChain` — 1 test file
- func `reviewProviderCaptureBudgetRefusal` — `review_provider_role_capture.go`; 1 test file
- func `reviewRejectedValidatorClosureAction` — 1 test file
- func `reviewRejectedValidatorPreflightGuidance` — `review_facade.go`; 1 test file
- func `reviewRepositoryContextResolutionFailure` — `review_inspect_candidate.go`; 3 test files
- func `reviewScrubOpaqueContextCause` — 1 test file
- func `runReviewLensContext` — 2 test files
- method `reviewLensCandidateInspector.Close` — 1 test file
- method `reviewLensCandidateInspector.Inspect` — 1 test file
- method `reviewLensContextError.Error` — 1 test file
- method `reviewOpaqueContextOperationError.Error` — 1 test file
- type `reviewAcknowledgedResult` — `review_run.go`; 3 test files
- type `reviewCapturePreflightResult` — `review_artifact.go`; 7 test files
- type `reviewCorrectionPlanCaptureResult` — 3 test files
- type `reviewLastEventClosureResult` — `review_provider_roles.go`; 22 test files
- type `reviewLensCandidateInspector` — 2 test files
- type `reviewLensContextBinding` — `review_provider.go`; 2 test files
- type `reviewLensContextDeps` — `review_provider.go`; 2 test files
- type `reviewLensContextError` — 4 test files
- type `reviewLensContextGeneratedSummary` — 1 test file
- type `reviewLensContextNumstatEntry` — `review_provider.go`; 1 test file
- type `reviewOpaqueContextOperationError` — `review_artifact.go`; 2 test files
- type `reviewUnachievableLensCaptureArtifact` — 2 test files
- type `reviewUnachievableLensWithdrawalArtifact` — 2 test files
- var `reviewCorrectionContextBudgetReason` — 1 test file
- var `reviewLensContextStartBudgetReason` — 1 test file
- var `reviewLensContextStartRequestBudgetReason` — 1 test file
- var `reviewProviderCaptureBudgetReason` — 1 test file

### 4.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these. Defining file shown.

| Kind | Identifier | Defined in |
|---|---|---|
| const | `ReviewIntegrationContractV2` | `review_capabilities.go` |
| const | `reviewLensContextRequestContext` | `review_request_context.go` |
| const | `reviewModeDisableCloneCaveat` | `review_narration.go` |
| const | `reviewModeDisableCloneCommand` | `review_narration.go` |
| const | `reviewNextTransitionRefreshCommand` | `review_capabilities.go` |
| field | `ReviewNextTransition.Execute` | `review_next_transition.go` |
| field | `ReviewStopContinuation.Agent` | `review_operation_contract.go` |
| field | `ReviewStopContinuation.Command` | `review_operation_contract.go` |
| field | `ReviewStopContinuation.Detail` | `review_operation_contract.go` |
| field | `ReviewStopContinuation.Operation` | `review_operation_contract.go` |
| field | `ReviewTransitionArgument.Name` | `review_next_transition.go` |
| field | `ReviewTransitionArgument.Value` | `review_next_transition.go` |
| field | `ReviewTransitionBinding.LineageID` | `review_next_transition.go` |
| field | `ReviewTransitionBinding.Revision` | `review_next_transition.go` |
| field | `ReviewTransitionBinding.TargetIdentity` | `review_next_transition.go` |
| field | `reviewPreflightReason.Code` | `review_operation_contract.go` |
| field | `reviewPreflightReason.Message` | `review_operation_contract.go` |
| field | `reviewPreflightReason.NextAction` | `review_operation_contract.go` |
| func | `authorizeReviewAuthorityMutation` | `review_kill_switch.go` |
| func | `capturedCompactReviewView` | `review_artifact.go` |
| func | `compactReviewInputFromView` | `review_facade.go` |
| func | `discoverCapturedReviewerArtifacts` | `review_artifact.go` |
| func | `discoverCompactFacadeReview` | `review_facade.go` |
| func | `encodeReviewJSON` | `review.go` |
| func | `managedAssetsContinuationExecutable` | `review_operation_contract.go` |
| func | `newReviewFlagSet` | `review.go` |
| func | `parseReviewFlags` | `review.go` |
| func | `readCapturedProviderRefuterResult` | `review_provider_roles.go` |
| func | `resolveReviewMutationRoot` | `review_kill_switch.go` |
| func | `reviewExecuteTransition` | `review_next_transition.go` |
| func | `reviewFrozenRequestContext` | `review_request_context.go` |
| func | `reviewHelpRequested` | `review.go` |
| func | `reviewPreflightError` | `review_operation_contract.go` |
| func | `reviewPreflightRefusal` | `review_operation_contract.go` |
| func | `reviewProviderCaptureRefuter` | `review_provider_role_capture.go` |
| func | `reviewProviderCaptureRuntime` | `review_provider_runtime.go` |
| func | `reviewProviderNewTargetedValidatorRequest` | `review_provider_roles.go` |
| func | `reviewProviderRefuterClaims` | `review_provider_roles.go` |
| func | `reviewProviderRoleEnvelopeFloor` | `review_provider.go` |
| func | `reviewProviderTargetedValidatorCorrection` | `review_provider_roles.go` |
| func | `reviewRequestContextInstruction` | `review_request_context.go` |
| func | `reviewScrubDefectReportField` | `review_defect_report.go` |
| func | `reviewTokenizedTransitionArguments` | `review_next_transition.go` |
| func | `reviewTransitionCommandLine` | `review_next_transition.go` |
| func | `reviewTransitionShellWord` | `review_next_transition.go` |
| type | `ReviewStopContinuation` | `review_operation_contract.go` |
| type | `ReviewTransitionArgument` | `review_next_transition.go` |
| type | `ReviewTransitionBinding` | `review_next_transition.go` |
| type | `ReviewTransitionExecution` | `review_next_transition.go` |
| type | `reviewPreflightReason` | `review_operation_contract.go` |
| var | `errReviewProviderRefuterNotRequired` | `review_provider_roles.go` |
| var | `errReviewProviderRefuterResultNotCaptured` | `review_provider_roles.go` |
| var | `reviewPreflightCaptureBindingMismatchReason` | `review_operation_contract.go` |

### 4.3 File names and build tags

No file of the unit has a build constraint; keep every name, because the
refusal ratchet keys its entries and its by-design markers by file (4.5).

### 4.4 Names declared by test files

Non-test code must not declare: every name starting with `contractR7`
(`contractR7RefreshCommand`, `contractR7ErrorText`, `contractR7Code`,
`contractR7LensCode`, `contractR7LensText`, `contractR7Keys`,
`contractR7Marshal`, `contractR7Inspector`, `contractR7Binding`,
`contractR7Block`, `contractR7LensContextUsage`,
`contractR7CorrectionPlanUsage`, `contractR7UnachievableUsage`,
`contractR7InstructionTemplate`), every `Test…` name, the helpers of the
existing tests around the unit (section 5; in particular
`review_lens_context_test.go` declares `lensContextArgv`,
`lensContextBlock`, `lensContextBudgetInspector`,
`startCompactAuthorityWithoutFacadeChecks`, `deriveLensContextHandle`,
`writeGeneratedSummaryCandidateFixture`, `runGeneratedSummaryLensContext`,
`lensContextManifestIndex`, `lensContextGeneratedSection`,
`generatedSummaryMetadata`, `generatedSummaryExpectation`,
`assertGeneratedSummary`, `lensContextSection`, `replaceArgValue`), and the
package-wide list in `docs/specs/go/cli-r8.md` §4.4. The R7 contract test
also calls R6's `contractR6SHA`, `contractR6Repo`, `contractR6Snapshot` and
the shared fixtures `reviewEnabledHome`, `initReviewCLIRepo`.
`go vet ./internal/cli` reports any collision.

### 4.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** has no entry for this unit; any unreachable
  function here would fail the ratchet.
- **Refusal ratchet.** No frozen entries for the six files. By-design
  markers today: `review_lens_context.go` 10 (1 `operator-knowledge` on the
  START request-budget reason message, 9 `world-action` on the numstat and
  generated-summary errors), `review_last_event_closure.go` 10 (3
  `operator-knowledge`: the two acknowledge-approved argument refusals and
  the unbound validator result; 7 `human-authority`: the unsupported-state
  errors, the unsupported target kind and the four replay-closure refusals),
  `review_capture_unachievable.go` 2 (`world-action` on the withdraw
  combination, `operator-knowledge` on the detail bound),
  `review_correction_plan_capture.go` 1 (`operator-knowledge`, the
  missing-arguments refusal), none in `review_correction_context.go` and
  `review_incident.go`. The other refusal sites either name a runnable
  `lsh review` command (directly or through `reviewNextTransitionRefreshCommand`)
  or propagate a cause with `%w`, so the ratchet passes without a frozen entry. The `Error()` methods of
  `reviewLensContextError` and `reviewOpaqueContextOperationError` are
  reported as unanalyzable (runtime-built). **Field-carried refusals**: the
  `Message` fields of `reviewLensContextStartBudgetReason`,
  `reviewCorrectionContextBudgetReason` and
  `reviewProviderCaptureBudgetReason` count against the package ceiling of
  70 (26 today); `reviewLensContextStartRequestBudgetReason` carries a
  marker. Do not add more.
- **Named review continuations**: every literal naming an `lsh review <verb>`
  must name a dispatched verb and only flags its `--help` lists (status with
  `--cwd`, `--contract`, `--next-transition`, `--base-ref`,
  `--committed-only`; lens-context `--help`; abandon with `--cwd`,
  `--lineage`, `--expected-revision`, `--reason`, `--actor`,
  `--maintainer-authorization`; repair `--help`; mode disable with
  `--scope`, `--cwd`).
- **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**: the
  status continuation inserts the runtime from its argument, never a literal.
  **`TestSourceStringsHaveNoRetiredWorkflowText`** applies.
- **`TestEveryDocumentedSchemaIdentityIsImplemented`**: the literal
  `lsh.review-acknowledged/v1` is carried **only** by
  `review_last_event_closure.go`; it must stay a string literal in non-test
  source of the package.
- **Published contract**: `v2/schemas/last-event-closure.schema.json` and
  `v2/schemas/review-acknowledged.schema.json` stay byte-identical (R6 §1.3
  pins the first).
- `internal/gofmtcheck` requires gofmt-clean files.

## 5. Tests

Existing tests around the unit: `review_lens_context_test.go`,
`review_unachievable_lens_slot_test.go`, `review_last_event_closure_test.go`,
`review_runtime_budget_test.go`, `review_correction_plan_request_test.go`,
`review_committed_correction_test.go` and its siblings,
`review_correction_untracked_binding_test.go`,
`review_rejected_disposition_test.go`, `review_failure_envelope_test.go`
(Git ownership), `review_rctx2_error_codes_test.go`,
`review_newer_authority_test.go`, `review_opaque_typed_cause_test.go`,
`review_repository_context_test.go`, `review_request_context_test.go`,
`review_published_schema_conformance_test.go`, `review_run_test.go`, and the
source scans of 4.5.

Added: `internal/cli/cli_r7_contract_test.go` (13 tests, `TestContractR7…`):
exact usage of the three stdout-help commands and the silent
acknowledge-approved parser; every argument refusal of the four commands with
its classification, the missing-lineage and bogus-handle refusals in a
temporary repository, which stays unchanged; frozen markers, budgets,
action texts and the four preflight reasons; the typed refusal, deadline and
cleanup semantics and lens order recovery; numstat parsing errors, the
omission policy and summary field order; the exact block layout, inspect
call sequence, the full instruction text, and every block refusal; the
authority resolution order with fake dependencies, including argument
trimming and the inspector close on subject failure; opaque context error
texts, chain flattening, truncation, ownership detection and the
classification table; correction budget helpers and the release
continuation; closure and output field orders, rejected-validator guidance
with backtick delimiters, status and acknowledgement continuations; closure
refusals and the supersession check on a missing store; one generated
summary line end to end.

### Not pinned by a test

- The success paths of capture-correction-plan and capture-unachievable and
  their output values (covered by the lifecycle tests, not byte for byte).
- The two capture-unachievable binding-mismatch texts and the two
  correction-plan binding-mismatch texts.
- `closeReviewOnLastCapturedLens` and `closeCorrectionOnCapturedValidator`
  end to end, including the refuter round trip and the acknowledgement
  wrapping messages (the lifecycle tests cover the approved, correction and
  escalated outcomes, not every message).
- The four `newCorrectionCapturedValidatorClosure` refusals after the first.
- `reviewLensContextBudgetProbe`, the START request-budget branches and the
  correction budget probe on real candidates (covered by
  `review_runtime_budget_test.go` and `review_lens_context_test.go` without
  exact texts for every branch).
- The `derive compact atomic START reviewer-context binding` wrap.
- A successful `resolveReviewLensAuthority` (needs a started review; covered
  through the lens-context end-to-end tests).

## 6. Defects and oddities (pinned as-is)

1. **acknowledge-approved help is silent**: its flag set writes to
   `io.Discard`, so `--help` prints nothing and an unknown flag prints no
   usage. Its refusals are not preflight-classified.
2. **capture-unachievable checks the trimmed flags for emptiness but binds
   the untrimmed values**: a padded lineage, target or revision passes the
   argument check and then fails the binding check (and is passed untrimmed
   to the repository context). capture-correction-plan trims everywhere.
3. **capture-correction-plan runs the kill switch only through its root
   resolution**: with a repository context it calls it explicitly; without,
   `resolveReviewMutationRoot` applies it. capture-unachievable calls it in
   both modes after resolving the root itself.
4. **The `runtime` argument of `reviewLensContextBudgetProbe` and
   `reviewLensContextStatusBudgetExhausted` is unused**; the state's frozen
   runtime decides the budget.
5. **`reviewLensContextConflictAction` is an unused constant.**
6. **The lens-context command comment speaks of an audit note**, but the
   command persists nothing.
7. **`reviewLensContextCleanup` ignores its context** and classifies a
   cleanup-only failure as `lens_context_inspection_failed` even when the
   operation context was canceled.
8. **The budget probe ignores the inspector's close error.**
9. **`closeReviewOnLastCapturedLens` returns `(nil, nil)` for two different
   reasons** (not the last lens; refuter needed but the runtime cannot run
   it in process).
10. **Advisory findings differ between closers**: the lens closer sets them
    only when approved, the validator closers for every state.
11. **The correction-plan capture reuses the closure schema id** with a
    different field set.
12. **Every runtime gets the same 200 KiB budget** today; the 4 MiB ceiling
    never binds.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_committed_correction_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_correction_plan_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_correction_untracked_binding_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_lens_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_newer_authority_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_opaque_typed_cause_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_published_schema_conformance_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_rctx2_error_codes_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_rejected_disposition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repository_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_request_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_run_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_runtime_budget_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_unachievable_lens_slot_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
