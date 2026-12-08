# Package `internal/cli`, unit R1b — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Unit R1b is the second half of unit R1, the review command facade. The
split, the exact assignment of every top-level identifier, the rewrite order
and the seam between the halves are stated once, in
`docs/specs/go/cli-r1a.md` §0; this document relies on that section and does
not repeat it.

File of R1b after the rewrite (`package cli`, no build tags):
`review_facade_exec.go`. It holds the three verb executions that only R1a's
dispatch calls: `review status`, `review recover` and `review invalidate`,
with their private helpers and refusal texts (26 top-level identifiers,
about 1,550 lines today). When the R1b writer starts, the file already exists
as a verbatim move made by the R1a writer (R1a §0.3); the R1b writer replaces
its contents and touches no other file: every refusal text below stays
byte-identical in this file, so the refusal baseline needs no edit.

## 1. Purpose

| Surface | Entry points | What it does |
|---|---|---|
| review status | `runReviewStatus` | without `--contract`: the authority inventory; with `--contract`: the negotiated target status, optionally with action eligibility and the canonical next transition |
| fresh STATUS helpers | `reviewFreshAtomicTargetStatus`, `reviewFreshStatusPreflight`, `reviewDerivedCommittedRangeSnapshot`, `reviewDerivedRangeOutcome` | classify a target no authority holds yet, so STATUS agrees with START |
| recovery from STATUS | `reviewStatusRecoverySuccessor`, `reviewRecoveryStatusRefusal` | pick and check the successor lineage a rendered `review.recover` transition names |
| review recover | `RunReviewRecover`, `ReviewRecoverResult`, `reviewRecoverBeforePersist` | create a successor compact authority from a predecessor |
| recovery refusals | `reviewFrozenShapeConflictRefusal`, `reviewUnchangedRecoveryRefusal`, `reviewInexactRecoveryAuthorizationRefusal`, `reviewUnchangedApprovedScopeRefusal`, `reviewNotInvalidatedPredecessorRefusal`, `reviewRecoverCommand`, `reviewRecoverSelectorTokens`, `reviewChangeTheCandidate` | explain a refused recovery and print the command that runs once the cause is gone |
| review invalidate | `RunReviewInvalidate`, `ReviewInvalidateResult` | terminally invalidate one pristine reviewing compact authority |
| plain-route reasons | the three `review…Contract…Reason` constants | the refusals of contract-gated status flags |

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | phase timings (`StatusPhaseTimingsFromContext`, `NewStatusPhaseTimings`, `WithStatusPhaseTimings`); `PrepareReviewRepositoryRoot`, `WithGitIdentityMemo`; `SnapshotBuilder` (`BuildStoredSnapshot`, `Build`, `BuildStagedWorkspaceOverlayRecovery`, `IntendedUntrackedInventory`, `StillUntracked`, `AssessSnapshotRisk`, `FrozenCandidateContext`); `BuildReleaseScopeSnapshot`, `BuildPrePRTarget`, `GateTargetResolutionError`, `PrePRRequest`; lineage inspection (`ExactReviewLineageOccupied`, `ExactReviewLineageForeignWorktree`, `InventoryAuthority`, `InventoryAuthorityForLineage`, `AuthorityStatusReport`, `ValidateReviewRepositoryContextHandle`); compact authority (`CompactAuthoritativeStore`, `DiscoverCompactStores`, `CompactRecord`, `CompactState` and its methods `EscalationEvidence`, `CompactReviewView`, `CorrectionAttemptConsumed`, `FreezeRequestContext`, `FreezeAgentEscalation`, `Invalidate`; store methods `Load`, `LoadContext`, `Replace`, field `Dir`); `IsCompactAuthorityOperationalFailure`, `PendingApprovedCompactAcknowledgement`, `ApprovedCompactAcknowledgement`, `CompactTargetConsumed`, `AcknowledgedPassivePredecessor`, `ResolveCommittedRangeBase`, `AcknowledgedBoundaryCommit`; status (`AssessTargetStatusWithSnapshot`, `TargetStatusRequest`, `TargetStatusResult`, `TargetProjectionStatus`, `TargetStatusDecision`, `TargetStatusAction*`, `Replayability*`, `TargetApplicability*`, `AuthorityVersionCompact`); repair (`AssessAuthorityRepairAtRepositoryRoot`, `DeriveAuthorityDispositionPlanAtRepo`, `AdmitAuthorityDispositionClosure`); next-transition inputs (`BuildCorrectionPlanRequest`, `ErrCorrectionPlanRequestUnbuildable`, `CorrectionPlanRequest`, `BuildTargetedValidationRequestFromSnapshot`, `TargetedValidationRequest`, `InspectCompactPristineAbandonment`, `CompactAbandonEligibility`, `CompactUnachievableLensAttempt`, `DeriveReviewRepositoryContextHandle`, `ReviewRepositoryContextBinding`, `ReviewRepositoryContextCapability`); recovery (`NewCompactState`, `Start`, `ModeOrdinaryBounded`, `SelectAgentReviewLenses`, `RecoverCompactAuthority`, `CompactRecoveryRequest`, `CompactRecoveryProvenance`, `RecoveryDisposition`, `RecoveryScopeChanged`, `RecoveryEscalated`, `ReleaseScopeRecoveryAuthorization`, `RecoveryTargetUnchanged`, `ApprovedRecoveryScopeUnchanged`, `RecoveryPredecessorNotInvalidated`, `ErrCompactRecoveryAuthorizationInexact`); `Target`, `Snapshot`, `Projection*`, `Target*` kinds, `GateKind`, `GatePreCommit`, `GatePrePR`, `State*` |
| `internal/reviewerprovider` | `RoleRefuter`, `RoleTargetedValidator` |
| `internal/model` | `AgentID` |
| standard library | `context`, `errors`, `flag`, `fmt`, `io`, `slices`, `strings` |

### 1.1 Flags, usage and help

All three verbs build their flag set with unit R8's `newReviewFlagSet(name,
stdout, details)` and parse with `parseReviewFlags`; usage layout,
`-h`/`--help` (usage on stdout, `nil`), unknown flags and the detached
boolean rule are R8's (`docs/specs/go/cli-r8.md` §2.1). After a successful
parse each verb returns `nil` when `reviewHelpRequested(args)` is true. The
usage strings below are exact; the contract test pins the whole printed
usage of all three verbs (`contractR1StatusUsage`, `contractR1RecoverUsage`,
`contractR1InvalidateUsage`). Keep exactly these names: unit R4's operation
surface, the named-continuation guard and R3's transition renderer read the
live flag sets through `--help`.

**review status** (flag-set name `review status`): details line
`Read every compact-v2 authority from the shared Git common directory; initialize local Git only for a genuinely unversioned workspace.`
Flags in declaration order (string, empty default, unless stated):

| Flag | Type, default | Usage text |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--contract` | | `optional negotiated review integration contract` |
| `--agent` | | `generated active runtime identity for negotiated lifecycle routing` |
| `--action-eligibility` | bool, `false` | `include optional machine-readable review action eligibility in negotiated output` |
| `--next-transition` | bool, `false` | `include the optional canonical native next transition in negotiated output` |
| `--lineage` | | `optional explicit lineage selector for negotiated target status` |
| `--repository-context` | | `opaque repository context START published for the lineage being resumed` |
| `--projection` | `workspace` | `negotiated target projection: workspace or staged` |
| `--base-ref` | | `optional negotiated immutable base-to-HEAD target` |
| `--base-tree` | | `optional negotiated resolved immutable overlay base tree` |
| `--committed-only` | bool, `false` | `acknowledge that --base-ref selects committed-only review scope` |
| `--workspace-overlay` | bool, `false` | `select a negotiated base-ref workspace overlay target` |
| `--gate` | `pre-commit` | `lifecycle gate for an approved receipt transition` |
| `--recovery-successor-lineage` | | `authorized successor lineage for a recovery transition` |
| `--recovery-reason` | | `authorized recovery reason` |
| `--recovery-actor` | | `authorized recovery actor` |
| `--recovery-authorization` | | `exact authorized recovery binding` |
| `--repair-actor` | | `authorized leaf authority disposition actor` |
| `--repair-reason` | | `authorized leaf authority disposition reason` |
| `--repair-authorization` | | `exact leaf authority disposition authorization binding` |
| `--intended-untracked-selection` | | `provider-bound intended-untracked selection JSON; replay the submission's target and lineage selectors unchanged` |
| `--untracked-scope` | `reviewSingleValueFlag` (R3) | `explicit untracked scope: exclude or select` |
| `--intended-untracked` | `reviewRepeatedPathFlag` (R3), repeatable | `repo-relative untracked path to include; repeat for each path` |
| `--expected-untracked-inventory` | `reviewSingleValueFlag` | `sha256 inventory digest from review status` |
| `--request-context` | | `preflight review start --request-context: validate the request file without creating authority and render it into the fresh START next transition` |
| `--escalate-item` | | `preflight review start --escalate-item (1-6) and render it into the fresh START next transition` |
| `--escalate-reason` | | `preflight review start --escalate-reason and render it into the fresh START next transition` |
| `--lenses` | | `preflight review start --lenses; an exact reviewing recovery may resume its matching frozen selection` |
| `--lenses-reason` | | `preflight review start --lenses-reason; a resumed recovery keeps its matching frozen reason` |
| `--phase-timings` | bool, `false` | `emit opt-in native STATUS phase timing diagnostics` |
| `--non-blocking-findings` | bool, `false` | `include the optional non_blocking_findings (with claims) of a correction_required or escalated authority in negotiated output; requires --contract ` + `ReviewIntegrationContractV2` |

The `--gate` and `--projection` defaults are the string values of
`reviewtransaction.GatePreCommit` and `ProjectionWorkspace`.

**review recover** (flag-set name `review recover`): details line
`Create an auditable successor authority without changing its predecessor.`

| Flag | Type, default | Usage text |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--predecessor-lineage` | | `explicit predecessor lineage` |
| `--expected-predecessor-revision` | | `exact predecessor revision` |
| `--successor-lineage` | | `identifier for the successor authority this creates; you choose a new one, it only has to differ from every existing lineage` |
| `--disposition` | | `scope_changed, invalidated, or escalated` |
| `--reason` | | `recovery reason` |
| `--actor` | | `recovery actor` |
| `--projection` | (empty) | `successor projection: workspace or staged (default: predecessor projection)` |
| `--maintainer-authorization` | | `exact LF-only lsh.review-recovery-authorization/v1 binding: predecessor_lineage, predecessor_revision, target_identity, optional native successor_lineage, actor, reason` |
| `--policy` | | `optional review policy file` |
| `--focus` | `reliability` | `dominant standard-risk focus; large pure documentation always uses readability` |
| `--base-ref` | | `optional base revision for immutable base-to-HEAD review` |
| `--committed-only` | bool, `false` | `acknowledge that --base-ref excludes dirty tracked changes` |
| `--workspace-overlay` | bool, `false` | `recover an approved base-diff into the exact staged index over --base-ref` |
| `--release-scope` | bool, `false` | `recover an approved current-changes review into the immutable HEAD first-parent release scope` |
| `--untracked-scope` | `reviewSingleValueFlag` | `explicit untracked scope for a current-changes successor: exclude or select (default: inherit the predecessor's frozen declaration)` |
| `--intended-untracked` | `reviewRepeatedPathFlag`, repeatable | `repo-relative untracked path to include; repeat for each path` |
| `--expected-untracked-inventory` | `reviewSingleValueFlag` | `sha256 inventory digest from review status` |

**review invalidate** (flag-set name `review invalidate`): details line
``Terminally invalidate one explicit pristine reviewing authority. An approved compact authority is no longer invalidated by this verb -- invalidated is a derived verdict `review validate --gate <gate>` reports directly, never a write.``
All string flags with an empty default (note `--cwd` has **no** `.` default):

| Flag | Usage text |
|---|---|
| `--cwd` | `repository path` |
| `--lineage` | `explicit review lineage identifier` |
| `--expected-revision` | `exact current authority revision` |
| `--reason` | `non-empty terminal invalidation reason for a pristine reviewing authority` |
| `--gate` | ``retained only to name the runnable `review validate --gate <gate>` alternative for an approved compact authority; performs no gate-derived invalidation`` |

### 1.2 Outputs and exit codes

Every document goes through unit R8's `encodeReviewJSON` (two-space indent,
trailing `\n`). A verb writes nothing to stdout on any refusal (pinned for
every refusal of 2.1–2.5 that the contract test reaches) and nothing to
stderr on success, except the phase-timing diagnostics of 2.1 step 2.

| Output | Field order |
|---|---|
| `ReviewRecoverResult` | `operation, lineage_id, state, store_revision, projection, target_identity, recovery` |
| `ReviewInvalidateResult` | `operation, lineage_id, state, store_revision` |
| plain status | `reviewtransaction.AuthorityStatusReport`, encoded as is |
| negotiated status | R2's `ReviewTargetStatusResult`, encoded as is |

Field types: `state` `reviewtransaction.State`, `projection`
`reviewtransaction.Projection`, `recovery`
`reviewtransaction.CompactRecoveryProvenance` (by value, not a pointer);
everything else `string`. No field is `omitempty`. `operation` is always
`review/recover` or `review/invalidate`.

Exit codes are not chosen here. Each verb returns an error; R1a's routing
(R1a §2.1, §2.2) and unit R4's classifier turn it into the process result:
a plain invocation exits non-zero with the error text; a negotiated
invocation emits R4's failure envelope. Three error kinds matter to R4:

- `reviewPreflightError(err)` (R4): classified `invalid_request`
  (`reviewIntegrationInvalidRequestCode`), the text is `err`'s.
- `reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, err)`
  (R4): classified `immutable_review_transport_unsupported`.
- anything else: R4's default classification (wrapped causes are kept with
  `%w` so `errors.Is`/`errors.As` reach them).

## 2. Behavior

### 2.1 `runReviewStatus(ctx, args, stdout)`

Called by R1a's `runReviewCommandContext` for the verb `status` and by
`review_stop_hook.go` with
`--cwd <root> --contract lsh.review-integration/v2 --agent <agent> --next-transition`.

Preflight, in this order (first failure wins):

1. Build and parse the flags (1.1); a parse error is returned unchanged.
2. **Phase timings.** When `StatusPhaseTimingsFromContext(ctx)` is nil and
   either `--phase-timings` is true or R2's
   `reviewStatusPhaseTimingsEnvEnabled()` (environment variable
   `LSH_STATUS_PHASE_TIMINGS` parses as a true boolean), create
   `NewStatusPhaseTimings()`, put it in `ctx` and defer R2's
   `emitReviewStatusPhaseTimings(timings)`. This happens before the help
   check, so a help run with the flag also emits a summary line.
   When R1a's runner already placed timings in `ctx`, nothing is added.
3. Help → `nil`.
4. A positional argument →
   `reviewPreflightError(fmt.Errorf("unexpected review status argument %q", arg0))`.
5. When `--intended-untracked-selection` was **provided** (R4's
   `reviewFlagWasProvided`, a presence check):
   - if R3's `reviewIntendedUntrackedDeclared(scope, intended, expected)`
     is true → `reviewPreflightError` of
     `--intended-untracked-selection is mutually exclusive with legacy untracked selection flags`
     (marker `refusal:by-design operator-knowledge`);
   - else R3's `decodeReviewIntendedUntrackedSelection(value)` replaces the
     three untracked values; its error goes through `reviewPreflightError`.
6. `committedOnlyProvided` = `--committed-only` was provided (presence, not
   value).
7. Non-empty `--contract` → the negotiated path, 2.1.1. Empty → the plain
   path, 2.1.2.

#### 2.1.1 Negotiated status

Selector refusals, in order, all before the repository is touched:

1. R9's `validateReviewIntegrationContract(contract)` error, unchanged.
2. R2's `parseReviewStatusStartOptions(args, nextTransition, contract,
   requestContext, escalateItem, escalateReason, lenses, lensesReason)`;
   error → `reviewPreflightError`.
3. Runtime identity: when R4's `reviewRuntimeAgentCount(args)` is not 0 —
   not exactly 1 → `reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason,
   errors.New("negotiated lifecycle STATUS requires exactly one generated runtime identity"))`
   (marker `refusal:by-design world-action`); else
   `reviewRuntimeWithImmutableTransport(agent)`, whose error is returned
   through the same `reviewPreflightRefusal`. With no `--agent` the runtime
   stays empty (the manual route).
4. `validReviewIntegrationGate(GateKind(gate))` false →
   `fmt.Errorf("unsupported review lifecycle gate %q", gate)` (plain error).
5. Projection = trimmed `--projection`; not `workspace`/`staged` →
   `fmt.Errorf("unsupported review projection %q", <untrimmed value>)`
   (plain error).
6. With `base` = trimmed `--base-ref` and `tree` = trimmed `--base-tree`,
   each of these is a `reviewPreflightError` with the exact text shown:
   - `--committed-only` true and (`base` empty or `--workspace-overlay`) →
     ``review status --committed-only requires --base-ref without --workspace-overlay; rerun `lsh review status --base-ref <ref> --committed-only` ``
   - `base` set, `committedOnlyProvided`, `--committed-only` false, no
     overlay →
     ``review status --base-ref requires --committed-only; rerun `lsh review status --base-ref <ref> --committed-only` ``
     (only an explicit `--committed-only=false` reaches this; omitting the
     flag does not, 6.3)
   - overlay with projection `staged` and (`base` empty or `tree` set) →
     ``review status --workspace-overlay --projection staged requires exactly --base-ref and no --base-tree; rerun `lsh review status --base-ref <ref> --workspace-overlay --projection staged` ``
   - overlay with projection `workspace` and (both or neither of `base`,
     `tree`) →
     ``review status --workspace-overlay requires exactly one of --base-ref or --base-tree with --projection workspace; rerun `lsh review status --base-ref <ref> --workspace-overlay` ``
   - no overlay and `tree` set →
     ``review status --base-tree requires --workspace-overlay; rerun `lsh review status --base-tree <tree> --workspace-overlay` ``
   - `tree` set and not R2's `validReviewGitTree(tree)` →
     ``review status --base-tree requires an exact Git tree object ID; rerun `lsh review status --base-tree <tree> --workspace-overlay` with the frozen tree ID``

   (Each text is the exact string; the backticks are part of it, and there
   is no trailing space.)
7. `root, err := PrepareReviewRepositoryRoot(ctx, cwd)`; error →
   `fmt.Errorf("resolve negotiated review repository root: %w", err)`.
   This initializes Git in a genuinely unversioned directory (6.6).
   `builder := SnapshotBuilder{Repo: root}` (the resolved root, never the
   raw `--cwd`).

Lineage and untracked scope:

8. `requestedLineage` = trimmed `--lineage`. When set:
   `occupied, err = ExactReviewLineageOccupied(ctx, root, requestedLineage)`
   (error → `inspect negotiated START lineage occupancy: %w`). Without
   `--next-transition`, an unoccupied lineage must still exist in the
   inventory: `InventoryAuthorityForLineage(ctx, root, requestedLineage)`
   error → `inventory review authority: %w`.
9. `committedRange` starts as `--committed-only`. When projection is
   `staged`: a declared untracked selection →
   `reviewPreflightError` of
   ``staged projection does not accept intended-untracked selection; remove those flags and rerun `lsh review status --projection staged` ``.
   Otherwise (workspace):
   - `selectorless` = none of `--committed-only`, `--base-ref`,
     `--workspace-overlay`, `--projection` was provided.
   - When the requested lineage is occupied and (no untracked selection was
     declared, or selectorless): open `CompactAuthoritativeStore(ctx, root,
     requestedLineage)` (error → `open explicit review lineage: %w`) and
     `LoadContext`.
     - Loaded, selectorless, initial snapshot kind base-diff, and its
       escalation evidence has cause `reviewRejectedValidatorCause` (R7):
       re-enter the original committed range: `base` ← the initial
       snapshot's base tree, `committedRange` ← true.
     - Loaded and no declared selection:
       - `pendingApproval` = `PendingApprovedCompactAcknowledgement(record)`
         present;
       - state `correction_required` with an empty frozen intended-untracked
         list: remember the current snapshot as the frozen-empty correction
         target; resume when it is base-diff and `base` is empty and there is
         no overlay;
       - state `correction_required` with a non-empty list: read
         `builder.IntendedUntrackedInventory(ctx)` (error →
         `reviewPreflightError`) and resume when R3's
         `reviewUntrackedInventoryContainsSelection` holds;
       - state `escalated`, `committedRange`, initial kind base-diff, empty
         list: remember the record as the frozen committed escalation;
       - when `pendingApproval` or resuming: the intended scope becomes the
         frozen list with `Declared: true` (hydrated), and the record's
         current snapshot becomes the pending terminal target.
     - A load error for which `IsCompactAuthorityOperationalFailure` holds →
       `load explicit review lineage: %w`; other load errors are ignored.
   - When the scope was not hydrated: R3's
     `reviewIntendedUntrackedScopeForTarget(ctx, builder, scope, intended,
     expected)`; error → `reviewPreflightError`.

Target:

10. Target kind current-changes with the projection and the scope's paths.
    A non-empty `base` makes it base-diff with that base ref. Overlay makes it
    base-workspace-overlay (base ref ← `tree` when set). A pending terminal
    target of kind base-diff, with empty `base` and no overlay, makes it
    base-diff over that target's base tree (an approved committed range
    survives a selectorless refresh).
11. Gate `pre-pr`: `BuildPrePRTarget(ctx, root, base, "", intended)` replaces
    target and sets the pre-PR request. A `*GateTargetResolutionError` keeps
    the earlier target and marks the selector "pre-PR not representable";
    any other error → `resolve negotiated pre-PR target: %w`.
12. The `reviewTransitionSelector` (R3) starts as {kind, projection, base,
    tree, overlay, pre-PR representable}.

Repository-context guard (only when the trimmed `--repository-context` is
set), each a `reviewPreflightError`:

13. No lineage, or no `--next-transition`, or the handle fails
    `ValidateReviewRepositoryContextHandle` →
    ``review status --repository-context is only valid with --next-transition and the --lineage START issued it for; rerun the exact continuation `lsh review status --contract lsh.review-integration/v2 --next-transition --lineage <lineage> --repository-context <handle>` START returned``
14. The lineage is not occupied →
    ``review lineage %q is not held by repository %s; rerun the same command from the repository that owns the lineage, or name it: `lsh review status --cwd <repository> --contract %s --next-transition --lineage %s --repository-context %s` ``
    with (lineage, root, contract, lineage, handle).
15. `ExactReviewLineageForeignWorktree` (error →
    `inspect negotiated START lineage worktree binding: %w`) true →
    ``review lineage %q is held by a different worktree of repository %s (expected worktree %s); rerun the same command from the worktree that started the lineage, or name it: `lsh review status --cwd <repository> --contract %s --next-transition --lineage %s --repository-context %s` ``
    with (lineage, root, R4's `reviewDefectReportRedactionMarker`, contract,
    lineage, handle). The expected worktree is never printed.

Native assessment:

16. **Fresh path** (`--next-transition` and the lineage is empty or
    unoccupied):
    - `liveSnapshot = builder.BuildStoredSnapshot(ctx, target)` (error →
      `freeze negotiated fresh review target: %w`).
    - Without lineage, base or overlay: `reviewDerivedCommittedRangeSnapshot`
      (2.2). Outcome candidate → snapshot and target become the derived ones,
      `derivedBaseRef` is its base ref, the selector is reset to {kind,
      snapshot projection, derived base, pre-PR representable}. Outcome
      boundary-reaches-head → remember it (the snapshot stays the full range).
    - Without lineage: R2's `reviewStatusContinuationAuthority(ctx, root,
      identity, contract)` (error →
      `load pending acknowledgement for negotiated review target: %w`).
    - A continuation found: `AssessTargetStatusWithSnapshot` with that
      lineage (error → `assess negotiated review target: %w`). When its START
      lens options equal the continuation's frozen recovery selection (state
      reviewing, same revision, same initial identity, same reason and
      lenses), the lens options are dropped as already applied.
    - Otherwise `native = reviewFreshAtomicTargetStatus(target, liveSnapshot)`
      (2.3). Without lineage, R2's `reviewAtomicStartLineage(ctx, root,
      identity)` (error → `derive negotiated START lineage: %w`) and its
      occupancy (error → `inspect negotiated START lineage occupancy: %w`);
      when occupied, assess that lineage (error →
      `assess terminal review target: %w`) and adopt the assessment only when
      it is current, escalated and `stop`.
    - `CompactTargetConsumed(ctx, root, identity)` (error →
      `read terminal consumption evidence: %w`): consumed → action `stop`,
      replayability `not_replayable`. Else, without lineage, start lineage
      unoccupied and action `start`: `AcknowledgedPassivePredecessor` true →
      `stop`/`not_replayable` and remember the passive identity; or, when that
      lookup did not fail and the boundary reached HEAD → `stop`/
      `not_replayable`. A lookup failure keeps the offer.
17. **Held path** (otherwise): `AssessTargetStatusWithSnapshot` with
    `LineageID: --lineage` (untrimmed) and the pre-PR request (error →
    `assess negotiated review target: %w`).
18. `tree` set and `native.Projection.BaseTree != tree` →
    `errors.New("--base-tree does not identify an exact Git tree object")`.
19. A hydrated scope whose assessment is not current or names another
    lineage is re-derived with `reviewIntendedUntrackedScopeForTarget`
    (error → `reviewPreflightError`) and assessed again (error →
    `reassess negotiated review target: %w`).
20. Frozen empty exclusion: the frozen-empty target is the correction target
    when native state is `correction_required`, or the committed
    escalation's **initial** snapshot when the scope still needs selection,
    native is escalated at the same revision with the rejected-validator
    cause and the live candidate tree equals the escalation's current
    candidate tree. Then, only when the scope is undeclared and native is
    current, for the requested lineage, `stop`, with the same kind, base tree
    and projection and no intended-untracked paths, the scope is marked
    declared and no longer needing selection. The line
    `// guard:population committed-correction-frozen-exclusion too-loose: …`
    must stay immediately above this `if` (4.5).

Result assembly:

21. `result := newReviewTargetStatusResultForContract(native, contract)` (R2).
    With `--non-blocking-findings`: `result.NonBlockingFindings` from R2's
    `reviewStatusNonBlockingFindings(ctx, root, native)`; its error is
    returned unchanged.
22. Private fields: intended scope, `committedRangeBaseRef` = derived base,
    start options, `passiveDeltaAfterAcknowledgement` (passive identity set,
    equal to the target identity, action `stop`),
    `acknowledgedBoundaryReachesHead` (boundary flag and action `stop`).
    `EligibleUntrackedInventory` = the scope digest, set **before** the
    reviewing replacement below.
23. When `native.Decision.FrozenReviewing`, or native is current, reviewing,
    compact and the scope is undeclared: the scope becomes the frozen
    projection's intended-untracked list, declared.
24. The selector takes kind and projection from `result.decision.Selector`;
    base ref from the decision, else the native base tree for base-diff;
    overlay = decision kind is overlay; recovery and
    selector-free-accounting-only from the decision.
25. With `--action-eligibility` or `--next-transition`: R5's
    `reviewModeStatus(ctx, root)` (error unchanged) fills the repository
    root and the resolved RDD mode.
26. Native corrupted with action `repair_authority`:
    `AssessAuthorityRepairAtRepositoryRoot` (error →
    `assess classified authority repair: %w`) into `result.Repair`; when
    `DeriveAuthorityDispositionPlanAtRepo(ctx, root, "", "")` succeeds and
    `AdmitAuthorityDispositionClosure` accepts it, `result.Disposition` is
    {plan digest, inventory revision, first seed lineage, its expected
    revision}. A derivation refusal is dropped silently.
27. `--action-eligibility` → `result.Eligibility = newReviewActionEligibility(result)`.

Next transition (only with `--next-transition`), 2.1.3. Then:

28. When the scope needs selection and the next transition is not the
    `review_disabled` stop: the next transition becomes R3's
    `reviewIntendedUntrackedCollection(result, scope, runtime, requestedLineage)`.
29. `result.Action = reviewRootActionForTransition(result.Action, next)` (R3).
30. R2's `reviewStatusStartOptionsUnapplied(startOptions, next, contract)`
    error → `reviewPreflightError`.
31. With a next transition: `result.Forecast = newReviewForecast(*next)`; when
    the transition is the `native_stop_required` stop, RDD is enabled,
    native is `stop` and current, the requested lineage equals the
    authority's, and the escalation cause is the rejected validator, the
    first step's description gets `". "` +
    `reviewRejectedValidatorPreflightGuidance(root, "this STATUS's authority.lineage_id and authority.revision")`
    appended.
32. Validate: `validateWithCompactAuthority(compactAuthority)` when 2.1.3
    loaded a compact record, else `Validate()`; error →
    `validate negotiated review status: %w`.
33. `encodeReviewJSON(stdout, result)`.

Nothing is ever written to stderr on success (the negotiated surface is
byte-silent there).

#### 2.1.2 Plain status (no `--contract`)

Refusals, in order:

1. R2's `reviewStatusStartOptionsDeclared(args)` (any of `--request-context`,
   `--escalate-item`, `--escalate-reason`, `--lenses`, `--lenses-reason`
   appears in the arguments) → `reviewPreflightError` of
   ``review status --request-context, --escalate-item, and --escalate-reason preflight a negotiated START, so they require --contract and --next-transition; rerun `lsh review status --contract lsh.review-integration/v2 --next-transition` with them``
   (the contract value comes from `ReviewIntegrationContractV2`).
2. `--action-eligibility` or `--next-transition` →
   `errors.New(reviewContractRequiredForActionEligibilityReason)`.
3. `--non-blocking-findings` →
   `errors.New(reviewNonBlockingFindingsRequiresContractReason)`.
4. Any of: trimmed `--agent`, `--repository-context`, `--base-ref`,
   `--base-tree` non-empty; `--committed-only` provided (any value);
   `--workspace-overlay`; `--projection` not exactly `workspace`; `--gate`
   not exactly `pre-commit`; any recovery or repair flag non-empty
   (untrimmed); a declared untracked selection →
   `errors.New(reviewStatusTargetSelectorsRequireContractReason)`.
   `--lineage`, `--cwd` and `--phase-timings` are allowed. Steps 2–4 are
   plain errors (no preflight wrapper). The refusal of step 1 names only
   three of the five options it covers (6.7).

Then `PrepareReviewRepositoryRoot(ctx, cwd)` (error →
`resolve review repository root: %w`), the inventory
(`InventoryAuthorityForLineage` for a trimmed non-empty lineage, else
`InventoryAuthority`; error → `inventory review authority: %w`) and
`encodeReviewJSON(stdout, report)`.

#### 2.1.3 The next transition

Variables start empty: artifacts `[]ReviewTransitionArtifact{}` (non-nil),
repository context, capture context, acknowledgement, validation and
correction requests, provider role, the two captured-validator flags,
correction forecast, the two budget flags, release eligibility,
unachievable lens attempts, and `artifactErr`.

When native is current and compact:

1. `CompactAuthoritativeStore(ctx, root, native.LineageID)` then
   `LoadContext`; either error becomes `artifactErr` (not returned).
2. With a record: `compactAuthority` = {original changed lines, correction
   budget, budget policy}. When the selector is selector-free accounting-only
   recovery and the record has no frozen policy content → return
   `reviewRecoveryStatusRefusal("accounting-only recovery has no frozen policy content")`.
   Copy the record's capture phase revision into `result.Authority` when
   present. `CompactReviewView()` error → `artifactErr` =
   `derive compact STATUS semantics from admitted authority: %w`. A pending
   approved acknowledgement is kept. `correctionForecasted` = state
   `correction_required` with proposed correction lines.
3. Correction required and the attempt not consumed:
   `BuildCorrectionPlanRequest(state, capturePhaseRevision)`; an error is
   `artifactErr`, and when it is `ErrCorrectionPlanRequestUnbuildable` a
   successful `InspectCompactPristineAbandonment` fills the release
   eligibility.
4. Forecasted and native action not `recover`:
   `BuildTargetedValidationRequestFromSnapshot(ctx, root, state,
   capturePhaseRevision, liveSnapshot)`; success sets the validation request
   (also on `result.ValidationRequest`) and evaluates R7's
   `reviewCorrectionContextBudgetExhausted`; exhausted → release eligibility
   from `InspectCompactPristineAbandonment` when it succeeds.
5. Correction required or validating: derive the repository context handle
   for {lineage, target, capture phase revision}, where target is the
   validation request's correction target identity when there is one, else
   the current snapshot identity; on success `result.RepositoryContext` =
   {`ReviewRepositoryContextCapability`, handle, revision, target}.
6. Reviewing: keep the unachievable lens attempts; R6's
   `discoverCapturedReviewerArtifacts(ctx, root, store.Dir, state,
   revision)`; when it succeeds with fewer artifacts than selected lenses,
   R7's `reviewLensContextStatusBudgetExhausted(..., runtime)`. Without that
   budget stop: the repository context for the **initial** snapshot
   identity, then `FrozenCandidateContext(initial)` and R3's
   `newReviewCaptureContext`; when `result.Frozen` is present its
   `ChangedPathManifestSHA256` = R2's
   `frozenManifestDigestForProjection(manifest, result.Projection.Paths)`.
7. Not reviewing: discover the captured artifacts.
8. When `artifactErr` is still nil:
   - with no `--agent`, adopt the runtime frozen in the record:
     `reviewRuntimeWithImmutableTransport(reviewEffectiveRuntime("", frozen))`
     when it succeeds;
   - `providerRoleHost := reviewProviderCaptureRuntime(runtime)` (R6);
   - host, reviewing, all lenses captured: R6's
     `readCapturedProviderRefuterResult`: nil → nothing; not captured →
     role `reviewerprovider.RoleRefuter`; not required → nothing; other →
     `artifactErr`;
   - with a validation request: `readCapturedProviderTargetedValidatorResult`:
     nil → captured; not captured → role targeted-validator when host;
     `errors.Is(err, errReviewTargetedValidationInconclusive)` (R1a) → role
     targeted-validator when host, and mark inconclusive; other →
     `artifactErr`.

Then, regardless of the authority:

9. Start lineage = trimmed `--lineage`; when native action is `start`, R2's
   `reviewStatusStartLineage(ctx, root, identity, lineage, successor)`
   (error → `select STATUS atomic START lineage: %w`).
10. Either budget stop → result action `stop`, replayability
    `manual_action_required`, and eligibility recomputed when requested.
11. Build `reviewNextTransitionInput` (R3) from gate, the recovery and repair
    flags (untrimmed), start lineage, runtime, provider role, the captured
    flags, contract, repository context, acknowledgement, requests,
    forecast, capture context, selector, scope, RDD mode, budget flags,
    release eligibility and lens attempts. `RecoveryInputsProvided` = any of
    `--recovery-authorization`, `--recovery-actor`, `--recovery-reason`
    provided. `next = newReviewNextTransition(result, native.SelectedLenses,
    artifacts, artifactErr, input)`.
12. Native action `recover` and the transition is either reason
    `recovery_authorization_required` or executes `review.recover`: with
    binding {native lineage, native revision, result target identity}, when
    recovery inputs were provided but `input.recoveryAuthorized(binding)` is
    false → return `reviewRecoveryStatusRefusal("explicit recovery authorization requires the complete exact successor, actor, reason, and authorization binding")`;
    otherwise the successor becomes `reviewStatusRecoverySuccessor(ctx, root,
    binding, successor)` (2.4; error returned unchanged) and the transition
    is rebuilt.
13. `result.NextTransition = &next`; when R2's
    `reviewTransitionValidationRequest(&next)` is nil,
    `result.ValidationRequest` is cleared.

### 2.2 `reviewDerivedCommittedRangeSnapshot(ctx, root, builder, live, target)`

Returns `(Snapshot, Target, reviewDerivedRangeOutcome)`; the outcomes are
`derivedRangeNone` = 0, `derivedRangeCandidate` = 1,
`derivedRangeBoundaryReachesHead` = 2 (iota order, pinned).

1. `live` not current-changes, or with paths → zero values, none.
2. `ResolveCommittedRangeBase(ctx, root)` error or empty → none.
3. Derived target: base-diff over that base, projection left empty, a copy
   of `target.IntendedUntracked`. `BuildStoredSnapshot` error or no paths →
   none.
4. `AcknowledgedBoundaryCommit(ctx, root, snapshot)` without error and found:
   no delta paths → (full snapshot, derived target, boundary-reaches-head);
   a non-passive delta → build base-diff over the boundary commit (copy of
   the intended list); success with paths → (delta snapshot, delta target,
   candidate). Every other case falls through.
5. → (full snapshot, derived target, candidate).

All non-none results return fresh slices; none returns zero values.

### 2.3 `reviewFreshAtomicTargetStatus(target, snapshot)` and `reviewFreshStatusPreflight(snapshot)`

`reviewFreshStatusPreflight`: `stop`/`manual_action_required` when the
snapshot is a staged base-workspace-overlay, or base-diff with
R1a's `reviewStartEmptyCandidateScope` true (no paths); otherwise
`start`/`not_replayable`. An empty current-changes snapshot is `start`
(6.2).

`reviewFreshAtomicTargetStatus` returns a `TargetStatusResult` with
applicability `unrelated`, the preflight's action and replayability, target
identity = snapshot identity, `CandidateLineageIDs` = empty non-nil slice,
no lineage, and projection status {kind, `facadeProjection(snapshot
projection)` (empty → workspace), base tree, initial and current candidate
tree = candidate tree, paths digest, copies of paths and intended-untracked,
the intended-untracked proof, initial and current snapshot identity =
snapshot identity}. Decision: relation `unrelated`, semantic transition =
the action, target identity, selector = `target` as given.

### 2.4 `reviewStatusRecoverySuccessor(ctx, root, binding, requested)` and `reviewRecoveryStatusRefusal(detail)`

`reviewRecoveryStatusRefusal(detail)` =
`reviewPreflightError(fmt.Errorf("%s; inspect the existing authority with the requested repository as the working directory; re-run: lsh review inspect-authority", detail))`.

The successor:

1. Trimmed `requested`; empty → `reviewAtomicStartLineage(ctx, root,
   binding.TargetIdentity)` (error returned unchanged).
2. Not `validReviewIntegrationLineage` or equal to `binding.LineageID` →
   refusal `recovery successor must be a distinct canonical lineage`. This
   check runs before any store is read, so it works on any directory.
3. `DiscoverCompactStores(ctx, root)` (error unchanged). For each store,
   `LoadContext`: an operational failure is returned unchanged, other load
   errors skip the store; a record whose recovery predecessor is
   `binding.LineageID` → refusal
   `recovery predecessor already has successor <its lineage>`.
4. `ExactReviewLineageOccupied(successor)` (error unchanged); occupied →
   refusal `recovery successor <successor> is occupied`.
5. → successor.

### 2.5 `RunReviewRecover(args, stdout)`

Order (first failure wins):

1. R1a's `validateReviewTransitionSelectorFlagCounts(args, "review.recover")`
   (selectors `base-ref`, `committed-only`, `projection`,
   `workspace-overlay`; text `review recover repeats --<name>`). Runs before
   parsing, so it beats an unknown flag.
2. Parse; help → `nil`; positional →
   `fmt.Errorf("unexpected review recover argument %q", arg0)` (plain error).
3. Any of predecessor, expected revision, successor, disposition blank after
   trimming →
   `review recover requires --predecessor-lineage, --expected-predecessor-revision, --successor-lineage, and --disposition`.
4. `authorizationProvided` = `--maintainer-authorization` was **provided**
   (even empty). Provided and reason or actor blank →
   `review recover requires --reason and --actor when --maintainer-authorization is supplied`.
5. `builder := SnapshotBuilder{Repo: cwd}` (the raw `--cwd`, 6.5);
   `ctx := WithGitIdentityMemo(context.Background())`; R5's
   `resolveReviewMutationRoot(ctx, cwd)` (error unchanged; an
   outside-repository `--cwd` is refused here).
6. `CompactAuthoritativeStore(ctx, root, predecessor)` (error unchanged),
   `Load()` (error → `load recovery predecessor: %w`).
7. Shape flags, with `base` = trimmed `--base-ref`, `baseDiff`/`overlay` =
   predecessor initial kind, `explicitOverlayBase` = overlay, `base` set and
   not committed-only, `staged` = `--workspace-overlay`:
   - release scope with `base`, committed-only or staged →
     `--release-scope cannot be combined with --base-ref, --committed-only, or --workspace-overlay`;
   - release scope with disposition not `scope_changed` →
     `--release-scope requires --disposition scope_changed`;
   - release scope with a predecessor that is not current-changes →
     `--release-scope requires a current-changes predecessor`;
   - staged unless (base-diff predecessor, or an invalidated staged overlay
     predecessor) with `base` set, not committed-only and trimmed
     `--projection` exactly `staged` →
     `--workspace-overlay recovery requires a base-diff predecessor, --base-ref, and --projection staged without --committed-only`;
   - neither release nor staged, `--committed-only` differs from "`base`
     set", and not `explicitOverlayBase` →
     `base-diff recovery requires matching --base-ref and --committed-only`.
8. Projection = predecessor initial projection; a non-empty trimmed
   `--projection` replaces it and must be workspace or staged, else
   `fmt.Errorf("unsupported review recovery projection %q", <trimmed>)`.
9. Intended untracked: `currentChangesSuccessor` = not release, not
   committed-only, not staged, predecessor neither overlay nor base-diff.
   A declared selection with a successor that is not current-changes →
   ``intended-untracked selection requires a current-changes recovery; rerun `lsh review recover` without --untracked-scope, --intended-untracked, and --expected-untracked-inventory``;
   declared with projection staged →
   ``staged projection does not accept intended-untracked selection; remove those flags and rerun `lsh review recover --projection staged` ``.
   Declared → `reviewIntendedUntrackedScopeForTarget` on `SnapshotBuilder{Repo:
   root}` (error unchanged). Else, current-changes successor of a
   current-changes predecessor → `builder.StillUntracked(ctx, predecessor
   intended list)` (error unchanged). Else none (empty non-nil list).
10. Target: current-changes {projection, intended}; committed-only →
    base-diff over `base`; else staged → overlay over `base`; else overlay
    predecessor → overlay over `base`, or the predecessor's base tree when
    empty; else base-diff predecessor → base-diff over the predecessor's
    base tree.
11. Snapshot: release → `BuildReleaseScopeSnapshot(ctx, root)`; staged →
    `builder.BuildStagedWorkspaceOverlayRecovery(ctx, target)`; else
    `builder.Build(ctx, target)`. Error unchanged.
12. Not release: (base-diff, or overlay without `base`, or staged) and the
    snapshot base tree differs from the predecessor's →
    `recovery base-ref does not match predecessor base`; (base-diff or
    overlay) and the snapshot identity equals the predecessor's initial
    identity → `recovery scope has not changed`.
13. Risk: `SnapshotBuilder{Repo: root}.AssessSnapshotRisk` (error
    unchanged), then R3's `escalateReviewStartAssessment(assessment,
    predecessor agent escalation)`.
14. `prepareFrozenShape` = disposition `escalated`, predecessor state
    escalated, and snapshot candidate tree equal to the predecessor's
    current candidate tree.
15. Lenses: `facadeSelectedLenses(assessment, focus)`; when the predecessor
    has a lens selection reason, `SelectAgentReviewLenses(assessment,
    predecessor lenses)` instead. On error: frozen shape and `--focus`
    provided → `reviewFrozenShapeConflictRefusal(flags, "--focus", …)`;
    else the error unchanged.
16. Policy: `facadePolicyBytes(--policy)` (error unchanged); hash =
    `facadePayloadHash(policy)`, frozen content = the policy text.
17. Frozen shape reuse: `--policy` provided and (hash differs from the
    predecessor's, or the predecessor has frozen content that differs) →
    conflict refusal for `--policy`; `--focus` provided and lenses differ →
    conflict refusal for `--focus`. Then `frozenFocus` = `reliability`, or
    the single predecessor lens without its `review-` prefix; recompute live
    lenses (agent selection again when the predecessor had a reason); a lens
    error, a different risk level or different lenses →
    `frozen recovery review shape is incompatible with current repository risk; evidence reuse cannot preserve that shape, and changing --focus or --policy cannot make it compatible`
    (marker `refusal:by-design world-action`). Otherwise reuse the
    predecessor's policy hash, frozen content and a copy of its lenses.
18. `NewCompactState(Start{successor, ModeOrdinaryBounded, generation =
    predecessor generation + 1, snapshot, policy hash, policy content, risk,
    lenses, predecessor lens reason, &changed lines})` (error unchanged);
    freeze the predecessor's request context and agent escalation when
    present (errors unchanged).
19. Self-derived authorization, when the maintainer authorization was not
    provided: R5's `reviewSelfRecoveryShapeForRecover(predecessor state,
    snapshot identity != predecessor initial identity)`; not derivable →
    `review recover requires --reason, --actor, and --maintainer-authorization for this predecessor state`.
    Derivable: actor = R5's `reviewAuditActor(ctx, root)`, reason =
    `reviewSelfRecoveryReason(shape)`, authorization = R3's
    `reviewTransitionRecoveryAuthorization({predecessor, expected, snapshot
    identity}, successorForBinding, actor, reason)` where
    `successorForBinding` is the successor only for a staged overlay of an
    approved or correction-required predecessor, else empty.
20. Release scope → authorization = `ReleaseScopeRecoveryAuthorization`
    (`lsh.release-scope-recovery/v1`). Otherwise, when (not staged, or
    disposition `escalated`) and the authorization equals the binding
    **with** the successor, it is replaced by the binding **without** it.
21. `reviewRecoverBeforePersist()` (a test hook, default no-op).
22. `RecoverCompactAuthority(ctx, root, {predecessor, expected, state,
    disposition, reason, actor, authorization})`. On error, with
    `explicitCwd` = trimmed `--cwd` only when provided:
    - `RecoveryTargetUnchanged` → `reviewUnchangedRecoveryRefusal(err,
      explicitCwd, predecessor, expected, successor, disposition)`;
    - `ApprovedRecoveryScopeUnchanged` → `reviewUnchangedApprovedScopeRefusal(err,
      explicitCwd, predecessor, expected, successor)`;
    - `RecoveryPredecessorNotInvalidated` →
      `reviewNotInvalidatedPredecessorRefusal(err, explicitCwd, …,
      predecessor state)`;
    - `ErrCompactRecoveryAuthorizationInexact` with the authorization
      provided and the shape derivable →
      `reviewInexactRecoveryAuthorizationRefusal(err, predecessor, expected,
      successor, disposition, reviewRecoverSelectorTokens(flags))`;
    - otherwise the error unchanged.
23. Encode `ReviewRecoverResult{"review/recover", record lineage, record
    state, record revision, facadeProjection(snapshot projection), snapshot
    identity, *record recovery}`.

Lineage, revision, successor, disposition, reason and actor are passed
untrimmed to the core (only the blank checks trim).

### 2.6 Recovery refusal texts

`reviewRecoverCommand(cwd, predecessor, expected, successor, disposition)`:
`reviewRunnableCommand("review.recover")` (= `lsh review recover`) +
` --predecessor-lineage P --expected-predecessor-revision R --successor-lineage S --disposition D`,
values unquoted; a non-empty `cwd` appends ` --cwd ` +
`reviewTransitionShellWord(cwd)` (`pathquote.ShellWord`).

`reviewRecoverSelectorTokens(flags)`: walk the **set** flags in the flag
package's sorted order; `projection`, `base-ref`, `committed-only`,
`workspace-overlay`, `release-scope`, `untracked-scope`,
`expected-untracked-inventory` → `--name=value` (bools render `true`/`false`);
`intended-untracked` → one `--intended-untracked=path` per stored path;
everything else ignored. Never nil.

All texts below (pinned byte for byte) wrap `cause` with `%w`:

- unchanged target (escalated):
  `<cause>: the candidate is byte-identical to the escalated predecessor, so this successor would carry the exact content whose verification failed and there is nothing to re-review; change the candidate first (apply the fix that verification asked for, and stage it if you review the staged projection), then re-run: <command(cwd, …, disposition)>`
- unchanged approved scope:
  `<cause>: lineage <P> already approved exactly the candidate in your working tree, so this successor would re-freeze bytes that are already approved and there is nothing to re-review; <reviewChangeTheCandidate>, then re-run: <command(cwd, P, R, S, "scope_changed")>`
- not invalidated, predecessor state not approved:
  `<cause>: --disposition invalidated is only for a lineage that is already invalidated, and lineage <P> is <state>`
- not invalidated, approved:
  the previous text + `; it cannot be invalidated on the way either, because its approval still covers the candidate in your working tree, so <reviewChangeTheCandidate>, then re-run with the disposition an approved predecessor accepts: <command(cwd, P, R, S, "scope_changed")>`
- inexact authorization (never prints a `--cwd`; selectors appended
  **unquoted**, space-joined):
  ``<cause>: an accepted binding is the LF-joined text `lsh.review-recovery-authorization/v1` followed by one key=value line each for predecessor_lineage, predecessor_revision, target_identity (the successor target this command derived, echoed above), actor, and reason; a target derived by a status query with different selectors never binds here. This recovery shape derives its own binding, so omit --maintainer-authorization, --actor, and --reason and, with the repository as the working directory, re-run: <command("", …)> <selectors…>``

`reviewChangeTheCandidate` =
`change the candidate first (edit the files you want reviewed, and stage them if you review the staged projection)`.

`reviewFrozenShapeConflictRefusal(flags, conflict, cwd, …)` (no cause):
`<conflict> conflicts with the frozen recovery review shape; omit --focus and --policy and use the bound lsh review recover command in the same repository context; re-run: <command>`
where the command is `reviewRecoverCommand(explicitCwd, …)` (`explicitCwd` =
trimmed `cwd` only when the flag set says `cwd` was provided) followed by
each selector token passed through `reviewTransitionShellWord` (quoted, 6.4).

### 2.7 `RunReviewInvalidate(args, stdout)`

1. Parse; help → `nil`; positional →
   `fmt.Errorf("unexpected review invalidate argument %q", arg0)`.
2. Any of trimmed `--cwd`, `--lineage`, `--expected-revision` empty →
   `review invalidate requires --cwd, --lineage, and --expected-revision`.
3. `ctx := WithGitIdentityMemo(context.Background())`;
   `resolveReviewMutationRoot(ctx, cwd)` (error unchanged);
   `CompactAuthoritativeStore(ctx, root, lineage)` (error unchanged);
   `Load()`.
4. Load error → `load explicit compact review lineage: %w`.
5. Approved, or invalidated with invalidation evidence →
   `fmt.Errorf("review invalidate no longer performs gate-derived invalidation for lineage %q; invalidated is now a derived verdict, never a write; see it instead: lsh review validate --cwd %s --lineage %s --gate %s", lineage, trimmed cwd, lineage, gate)`
   with gate = trimmed `--gate`, or `<gate>` when empty. Nothing is written.
6. Blank reason → `pristine review invalidation requires --reason`.
7. Unless the state is already invalidated with the same trimmed reason,
   `state.Invalidate(reason)` (untrimmed; error unchanged).
8. `store.Replace(expected, "review/invalidate", state)` (error unchanged);
   encode `ReviewInvalidateResult{"review/invalidate", state lineage, state
   state, new revision}`. A replay with the same reason still calls
   `Replace`.

## 3. Rules shared with the rest of the package

- Unit R8 owns flag-set construction, parsing, help and JSON encoding; R4
  owns preflight errors, presence checks, gate and lineage validators and the
  failure classifier; R3 owns untracked scope handling and the next
  transition; R2 owns the STATUS result, start options and lineage
  derivation; R5 owns the mutation root, the audit actor and self-recovery
  shapes; R6 and R7 own captured artifact reads and budget probes. R1b only
  orders their calls.
- R1b never calls `reviewIntegrationNegotiation` (R1a §4.5 (d)) and never
  contains the substrings R1a §4.5 forbids in `review_facade.go` (keep the
  exec file free of them too).
- Every recover and invalidate mutation goes through the core
  (`RecoverCompactAuthority`, `CompactStore.Replace`); R1b writes no file.
  STATUS is read-only except for `PrepareReviewRepositoryRoot`'s Git
  initialization of an unversioned directory.

## 4. Seam

### 4.1 Identifiers R1b defines and others use

```go
const reviewContractRequiredForActionEligibilityReason = "--action-eligibility and --next-transition require --contract " + ReviewIntegrationContractV2
const reviewNonBlockingFindingsRequiresContractReason = "--non-blocking-findings requires --contract " + ReviewIntegrationContractV2
const reviewStatusTargetSelectorsRequireContractReason = "review status target selectors require --contract " + ReviewIntegrationContractV2
const reviewChangeTheCandidate = "change the candidate first (edit the files you want reviewed, and stage them if you review the staged projection)"

type reviewDerivedRangeOutcome int
const (
	derivedRangeNone reviewDerivedRangeOutcome = iota
	derivedRangeCandidate
	derivedRangeBoundaryReachesHead
)

var reviewRecoverBeforePersist = func() {}

type ReviewInvalidateResult struct {
	Operation     string                  `json:"operation"`
	LineageID     string                  `json:"lineage_id"`
	State         reviewtransaction.State `json:"state"`
	StoreRevision string                  `json:"store_revision"`
}

type ReviewRecoverResult struct {
	Operation      string                                      `json:"operation"`
	LineageID      string                                      `json:"lineage_id"`
	State          reviewtransaction.State                     `json:"state"`
	StoreRevision  string                                      `json:"store_revision"`
	Projection     reviewtransaction.Projection                `json:"projection"`
	TargetIdentity string                                      `json:"target_identity"`
	Recovery       reviewtransaction.CompactRecoveryProvenance `json:"recovery"`
}

func runReviewStatus(ctx context.Context, args []string, stdout io.Writer) error
func RunReviewRecover(args []string, stdout io.Writer) error
func RunReviewInvalidate(args []string, stdout io.Writer) error
func reviewFreshAtomicTargetStatus(target reviewtransaction.Target, snapshot reviewtransaction.Snapshot) reviewtransaction.TargetStatusResult
func reviewDerivedCommittedRangeSnapshot(ctx context.Context, root string, builder reviewtransaction.SnapshotBuilder, live reviewtransaction.Snapshot, target reviewtransaction.Target) (reviewtransaction.Snapshot, reviewtransaction.Target, reviewDerivedRangeOutcome)
func reviewFreshStatusPreflight(snapshot reviewtransaction.Snapshot) (reviewtransaction.TargetStatusAction, reviewtransaction.Replayability)
func reviewStatusRecoverySuccessor(ctx context.Context, root string, binding ReviewTransitionBinding, requested string) (string, error)
func reviewRecoveryStatusRefusal(detail string) error
func reviewFrozenShapeConflictRefusal(flags *flag.FlagSet, conflict, cwd, predecessor, expected, successor, disposition string) error
func reviewUnchangedRecoveryRefusal(cause error, cwd, predecessor, expected, successor, disposition string) error
func reviewInexactRecoveryAuthorizationRefusal(cause error, predecessor, expected, successor, disposition string, selectors []string) error
func reviewRecoverSelectorTokens(flags *flag.FlagSet) []string
func reviewRecoverCommand(cwd, predecessor, expected, successor, disposition string) string
func reviewUnchangedApprovedScopeRefusal(cause error, cwd, predecessor, expected, successor string) error
func reviewNotInvalidatedPredecessorRefusal(cause error, cwd, predecessor, expected, successor string, state reviewtransaction.State) error
```

Keep every name, signature, field, tag and field order: the struct field
order is the JSON key order.

Production callers outside R1b: R1a's dispatch (`runReviewStatus`,
`RunReviewRecover`, `RunReviewInvalidate`, R1a §0.4) and
`review_stop_hook.go` (`runReviewStatus`, args in 2.1). Nothing outside
`internal/cli` uses R1b (`internal/app` calls only R1a's `RunReview`).

Test users (`go/types` scan of every test file; counts include
`cli_r1_contract_test.go`):

- `ReviewRecoverResult` (11 test files; fields `LineageID` 7, `Recovery` 4,
  `State` 4, `TargetIdentity` 4, `StoreRevision` 1); `RunReviewRecover` 7;
  `RunReviewInvalidate` 4; `reviewStatusTargetSelectorsRequireContractReason`
  3; `reviewContractRequiredForActionEligibilityReason` and
  `reviewNonBlockingFindingsRequiresContractReason` 2 each;
  `reviewRecoverBeforePersist` 2 (`review_start_contract_test.go` swaps it
  and restores it with `t.Cleanup`, so it must stay an assignable `var` of
  type `func()`); `runReviewStatus` 2; `reviewRecoverCommand` 2;
  `reviewStatusRecoverySuccessor` 2.
- Used only by the contract test: the three `derivedRange…` constants,
  `reviewChangeTheCandidate`, `ReviewInvalidateResult`,
  `reviewDerivedCommittedRangeSnapshot`, `reviewFreshAtomicTargetStatus`,
  `reviewFreshStatusPreflight`, `reviewFrozenShapeConflictRefusal`,
  `reviewInexactRecoveryAuthorizationRefusal`,
  `reviewNotInvalidatedPredecessorRefusal`, `reviewRecoverSelectorTokens`,
  `reviewRecoveryStatusRefusal`, `reviewUnchangedApprovedScopeRefusal`,
  `reviewUnchangedRecoveryRefusal`.

### 4.2 Identifiers R1b uses from the rest of `internal/cli`

From R1a (R1a §0.4 gives their semantics): `facadePayloadHash`,
`facadePolicyBytes`, `facadeProjection`, `facadeSelectedLenses`,
`reviewStartEmptyCandidateScope`,
`validateReviewTransitionSelectorFlagCounts`,
`errReviewTargetedValidationInconclusive`.

From other units (functions, types, constants and variables; fields and
methods of the listed types are used as named in section 2):

| File (unit) | Identifiers |
|---|---|
| `review.go` (R8) | `encodeReviewJSON`, `newReviewFlagSet`, `parseReviewFlags`, `reviewHelpRequested`, `reviewRunnableCommand` |
| `review_capabilities.go` (R9) | `ReviewIntegrationContractV2`, `validateReviewIntegrationContract` |
| `review_operation_contract.go` (R4) | `reviewFlagWasProvided`, `reviewPreflightError`, `reviewPreflightRefusal`, `validReviewIntegrationGate`, `validReviewIntegrationLineage` |
| `review_transport_capability.go` (R4) | `reviewRuntimeAgentCount`, `reviewRuntimeWithImmutableTransport`, `reviewImmutableTransportUnsupportedReason` |
| `review_defect_report.go` (R4) | `reviewDefectReportRedactionMarker` |
| `review_start_lineage.go` (R2) | `reviewAtomicStartLineage`, `reviewStatusContinuationAuthority`, `reviewStatusStartLineage` |
| `review_start_preflight.go` (R2) | `parseReviewStatusStartOptions`, `reviewStatusStartOptionsDeclared`, `reviewStatusStartOptionsUnapplied` (and field `reviewStartPreflightOptions.LensSelection`) |
| `review_status_contract.go` (R2) | `newReviewTargetStatusResultForContract`, `newReviewActionEligibility`, `frozenManifestDigestForProjection`, `reviewTransitionValidationRequest`, `validReviewGitTree`, `ReviewRepositoryContextReference`, `reviewStatusCompactAuthority`; methods `ReviewTargetStatusResult.Validate`, `validateWithCompactAuthority`; the result's exported and private fields named in 2.1 |
| `review_status_nonblocking.go` (R2) | `reviewStatusNonBlockingFindings` |
| `review_status_timing.go` (R2) | `emitReviewStatusPhaseTimings`, `reviewStatusPhaseTimingsEnvEnabled` |
| `review_escalation.go` (R3) | `escalateReviewStartAssessment` (and `reviewLensSelection` fields `Lenses`, `Reason`) |
| `review_intended_untracked.go` (R3) | `decodeReviewIntendedUntrackedSelection`, `reviewIntendedUntrackedCollection`, `reviewIntendedUntrackedDeclared`, `reviewIntendedUntrackedScopeForTarget`, `reviewUntrackedInventoryContainsSelection`, `reviewIntendedUntrackedScope` (fields `Intended`, `Declared`, `NeedsSelection`, `Digest`), `reviewRepeatedPathFlag`, `reviewSingleValueFlag` |
| `review_next_transition.go` (R3) | `newReviewNextTransition`, `newReviewCaptureContext`, `newReviewForecast`, `reviewRootActionForTransition`, `reviewTransitionRecoveryAuthorization`, `reviewTransitionShellWord`, `reviewNextTransitionStop`, `ReviewNextTransition`, `reviewNextTransitionInput` (method `recoveryAuthorized`), `ReviewTransitionArtifact`, `ReviewTransitionBinding`, `reviewTransitionSelector`, `reviewCaptureContext` |
| `review_kill_switch.go` (R5) | `resolveReviewMutationRoot` |
| `review_audit_actor.go` (R5) | `reviewAuditActor` |
| `review_mode.go` (R5) | `reviewModeStatus` |
| `review_self_recovery_reason.go` (R5) | `reviewSelfRecoveryReason`, `reviewSelfRecoveryShapeForRecover` |
| `review_artifact.go` (R6) | `discoverCapturedReviewerArtifacts` |
| `review_provider_roles.go` (R6) | `readCapturedProviderRefuterResult`, `readCapturedProviderTargetedValidatorResult`, `reviewProviderRole`, `errReviewProviderRefuterNotRequired`, `errReviewProviderRefuterResultNotCaptured`, `errReviewProviderTargetedValidatorResultNotCaptured` |
| `review_provider_runtime.go` (R6) | `reviewProviderCaptureRuntime` |
| `review_correction_context.go` (R7) | `reviewCorrectionContextBudgetExhausted` |
| `review_lens_context.go` (R7) | `reviewEffectiveRuntime`, `reviewLensContextStatusBudgetExhausted` |
| `review_last_event_closure.go` (R7) | `reviewRejectedValidatorCause`, `reviewRejectedValidatorPreflightGuidance` |
| `review_repair.go` (R8) | `ReviewRepairDispositionProviderInputs` |

(97 field and method uses on these types complete the scan; they are the
ones section 2 names.)

### 4.3 File names and build tags

One file, `review_facade_exec.go`, `package cli`, no build constraint. Its
name is fixed: the refusal baseline keys entries by it (4.5).

### 4.4 Names declared by test files

The contract test declares only `TestContractR1…` functions and
`contractR1…` helpers and constants; it reuses R6's `contractR6Repo`. R1b
must not declare any `contractR1` name.

### 4.5 Source-scanning tests and baselines

- **No test reads `review_facade_exec.go` by name.** R1a §4.5 (d) still
  applies by package scan: no function in R1b may call
  `reviewIntegrationNegotiation`.
- **`.deadcode-baseline.txt`**: no R1b entry. Every R1b function stays
  reachable from `main` (through dispatch or the stop hook); the contract
  test uses the helpers only as callers, so none may become test-only.
- **Refusal ratchet.** Entries keyed `internal/cli/review_facade_exec.go`
  after R1a's move (19: the 18 moved plus one added):

```text
--base-tree does not identify an exact Git tree object
--release-scope cannot be combined with --base-ref, --committed-only, or --workspace-overlay
--release-scope requires --disposition scope_changed
--release-scope requires a current-changes predecessor
--workspace-overlay recovery requires a base-diff predecessor, --base-ref, and --projection staged without --committed-only
base-diff recovery requires matching --base-ref and --committed-only
pristine review invalidation requires --reason
recovery base-ref does not match predecessor base
recovery scope has not changed
review invalidate requires --cwd, --lineage, and --expected-revision
review recover requires --predecessor-lineage, --expected-predecessor-revision, --successor-lineage, and --disposition
review recover requires --reason and --actor when --maintainer-authorization is supplied
review recover requires --reason, --actor, and --maintainer-authorization for this predecessor state
unexpected review invalidate argument %q
unexpected review recover argument %q
unexpected review status argument %q
unsupported review lifecycle gate %q
unsupported review projection %q
unsupported review recovery projection %q
```

  `unsupported review projection %q` is the added one (R1a's START keeps its
  own copy under `review_facade.go`). The ratchet fails both on a stale
  entry (a frozen text no longer found in that file) and on a new
  unresolved refusal, so R1b must keep each of these literals in this file,
  as a format string with the same verbs, and must not add any other refusal
  that neither names a runnable `lsh review` command line, wraps with `%w`,
  uses a shared reason constant, nor carries a by-design marker.

  By-design markers in R1b (3), each on the line before the refusal or at
  the end of the same line, as today:
  - `// refusal:by-design operator-knowledge: only the caller can supply one intended-untracked selection representation.`
  - `// refusal:by-design world-action: an ambiguous runtime identity cannot safely select a review transport`
  - `// refusal:by-design world-action: repository risk classification drift requires a provider code fix before frozen-shape evidence reuse can be safe`

  Every other R1b refusal names a runnable command (the status rerun
  texts, `lsh review inspect-authority`, `lsh review recover`,
  `lsh review validate`), wraps with `%w`, uses one of the three reason
  constants, or is frozen above.
- **Population guard.** The comment
  `// guard:population committed-correction-frozen-exclusion too-loose: only a current, stop-routed target of the bound lineage with the same kind, base, projection, and empty selection can reuse the exclusion. Validator rejection still requires the exact committed candidate above; recovery does not inherit the exclusion.`
  stays verbatim, directly above the `if` of 2.1 step 20.
- **Named review continuations** (`review_named_continuation_test.go`):
  the literals name `lsh review status` with `--base-ref`, `--committed-only`,
  `--workspace-overlay`, `--projection`, `--base-tree`, `--contract`,
  `--next-transition`, `--lineage`, `--repository-context`, `--cwd`;
  `lsh review recover` with `--projection`; `lsh review validate` with
  `--cwd`, `--lineage`, `--gate`. Every such flag must exist on that verb.
- **`TestSourceStringsHaveNoRetiredWorkflowText`** and `internal/gofmtcheck`
  apply.

## 5. Tests

Existing tests around R1b: `review_recover*_test.go` and the recovery
lifecycle tests (successor results, the before-persist hook in
`review_start_contract_test.go`), `review_invalidate*_test.go`,
`review_status_*_test.go` (contract, timings, non-blocking findings,
repository context, committed-range derivation, passive delta, boundary),
`review_stop_hook_test.go`, `review_next_transition*_test.go` and the
end-to-end lifecycle tests that call `runReviewStatus` through `RunReview`.

Added in `internal/cli/cli_r1_contract_test.go` (shared with R1a), for R1b:

- `TestContractR1ConstantsAndDeadlines`: the three reason constants,
  `reviewChangeTheCandidate`, the outcome values 0/1/2, the no-op hook.
- `TestContractR1HelpSurfaces`: the full usage of status, recover and
  invalidate.
- `TestContractR1StartResultShapes`: key order of both result types.
- `TestContractR1StatusPreflightRefusals`: every plain-path refusal (each
  contract-gated flag), the negotiated selector refusals of 2.1.1 steps
  1–6 with their codes, the positional and mutual-exclusion refusals, and
  that the repository is resolved only after them; stdout stays empty.
- `TestContractR1RecoverAndInvalidateRefusals`: selector repeats, positional
  arguments, the required-flag refusals (including blank values and an
  empty but provided authorization), and an outside-repository `--cwd`.
- `TestContractR1RecoveryRefusalTexts`: the recover command with and without
  `--cwd`, the four wrapped refusal texts (and `errors.Is` to the cause), the
  selector tokens and their order, the frozen-shape conflict with and
  without an explicit `--cwd`, the status recovery refusal, and the
  successor's canonical-lineage refusal.
- `TestContractR1FreshStatusClassification`: the preflight table, the fresh
  status fields and slice copies, and the derived range's none cases.

### Not pinned by a test

- Every negotiated STATUS step after repository resolution (2.1.1 steps
  8–33 and all of 2.1.3), including the repository-context guard texts and
  the forecast guidance append; the existing status tests cover them by
  behavior, not byte for byte.
- `reviewDerivedCommittedRangeSnapshot`'s candidate and boundary outcomes.
- `reviewStatusRecoverySuccessor` after its lineage check (the existing
  successor and occupied refusals).
- `RunReviewRecover` from step 6 on (shape refusals, snapshot checks, frozen
  shape reuse, self-derived authorization, the error mapping, the success
  document); covered by the recovery tests.
- `RunReviewInvalidate` from step 3 on (the derived-verdict refusal, the
  reason refusal, replay, the success document).
- The plain STATUS inventory document.

## 6. Defects and oddities (pinned as-is)

1. **Help after timings.** The phase-timing setup runs before the help check,
   so a help run with `--phase-timings` prints the usage and then a timing
   summary line (with no phases) to R2's timing writer, stderr by default.
2. **An empty current-changes snapshot is classified `start`.**
   `reviewFreshStatusPreflight` only stops an empty base-diff or a staged
   overlay; the empty current-changes case is left to the transition
   builder's own stop.
3. **`--committed-only` is checked by presence on two paths.** Negotiated, an
   explicit `--committed-only=false` with `--base-ref` is refused while
   omitting it is accepted; plain, even `--committed-only=false` counts as a
   target selector.
4. **Uneven selector quoting.** The frozen-shape conflict shell-quotes each
   selector token; the inexact-authorization refusal appends them raw, and
   neither quotes the lineage, revision or disposition values.
5. **Trimming is uneven.** Lineage, revision, successor and disposition are
   checked trimmed but passed to the core untrimmed; status's held path
   assesses `--lineage` untrimmed while every other step uses the trimmed
   value; the status projection refusal prints the untrimmed value, the
   recovery projection refusal the trimmed one.
6. **Two roots in recover.** The snapshot builder uses the raw `--cwd`,
   while risk, untracked selection and the store use the resolved root.
   STATUS uses the resolved root everywhere, and
   `PrepareReviewRepositoryRoot` initializes Git in an unversioned
   directory, so a negotiated status on a fresh temporary directory fails
   later (at `HEAD`) rather than at root resolution.
7. **The START-options refusal under-reports.** Without `--contract`,
   `--lenses` and `--lenses-reason` are refused by the text that names only
   `--request-context`, `--escalate-item` and `--escalate-reason`.
8. **`--gate` on invalidate only names the alternative**: it is never
   validated, and an approved authority is refused even when the reason and
   revision are right.
9. **Replaying an invalidation still writes**: an already invalidated state
   with the same reason skips `Invalidate` but still calls `Replace` with the
   given expected revision, so the replay's outcome is the store's.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_hook_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
