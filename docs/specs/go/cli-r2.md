# Package `internal/cli`, unit R2 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags):
`review_status_contract.go`, `review_status_nonblocking.go`,
`review_status_timing.go`, `review_start_contract.go`,
`review_start_lineage.go`, `review_facade_new_lineage.go`,
`review_start_preflight.go`. The rest of the package is not part of the unit
and must keep compiling against it; section 4 lists what it and the tests rely
on. Unit R6 (`docs/specs/go/cli-r6.md`) is the provider-capture unit that
consumes the STATUS envelope this unit defines.

## 1. Purpose

The unit owns the **negotiated envelopes** that the review facade prints when
the caller negotiates the integration contract `lsh.review-integration/v2`:

- the STATUS envelope (`ReviewTargetStatusResult`), its projection, action
  eligibility and forecast, and the `Validate` methods that decide whether an
  envelope (and every next transition inside it) is publishable;
- the START envelope (`ReviewIntegrationStartResult`), its projection from the
  facade's own START result, the frozen risk-reason and lens rules, and its
  `Validate`;
- the deterministic lineage of a fresh atomic START and the single START write
  boundary;
- the STATUS-side preflight of START options (`--request-context`,
  `--escalate-item`, `--escalate-reason`, `--lenses`, `--lenses-reason`);
- the opt-in STATUS phase-timing line on stderr;
- the non-blocking findings attached to a stopped compact authority.

The unit defines no command. The facade (`review_facade.go`, unit R1) parses
the flags of the status and start verbs, asks `reviewtransaction` for the
native result, builds the envelopes through this unit, validates them and
prints them with `encodeReviewJSON` (unit R8). Everything below is observed
at the unit's functions, plus one end-to-end STATUS run.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | native status types (`TargetStatusResult`, `TargetProjectionStatus`, `TargetApplicability…`, `TargetStatusAction…`, `Replayability…`, `RecoveryDisposition` values, `AuthorityVersionCompact`, `State…`, `Risk…` levels and reason codes, `RiskSignal…`, `Lens…`); `UnsupportedAuthorityRepairAssessment` and `AuthorityRepairAssessment`; `CompactEscalationEvidence`; `TargetedValidationRequest` and `CorrectionPlanRequest` (their own `Validate`); `ChangedPathManifestEntry`, `ChangedPathManifestDigest`; `ArtifactSubject`; `OpenRepositoryIdentityLease` (worktree identity); `CompactAuthoritativeStore`, `LoadContext`, `IsCompactAuthorityOperationalFailure`, `PendingApprovedCompactAcknowledgement`; `NewCompactState`, `CompactAtomicStartBinding.Validate`, `CreateOrReplayAtomicStart`; `NonBlockingFindingSetFor`; `StatusPhaseTimings` and `FormatSummary`; `AgentEscalationReasonMax` |
| `internal/model` | `AgentID` (runtime recorded in the START state) |
| standard library | `encoding/json`, `crypto/sha256`, `encoding/hex`, `strconv`, `os`, `io`, `sort`, `reflect` |

### 1.1 Schema identities

| Constant | Value | Published file (under `contracts/review-integration/`) |
|---|---|---|
| `ReviewIntegrationStatusSchemaV3` | `lsh.review-integration.status/v3` | `v2/schemas/status.schema.json` |
| `ReviewIntegrationStatusSchemaV4` … `V9` | `lsh.review-integration.status/vN` | `v2/schemas/status-vN.schema.json` |
| `ReviewIntegrationStatusSchema` | alias of V9 | |
| `ReviewIntegrationProjectionSchema` | `lsh.review-integration.projection/v1` | `v1/schemas/projection.schema.json` |
| `ReviewIntegrationStartSchemaV3` | `lsh.review-integration.start/v3` | `v2/schemas/start.schema.json` |
| `ReviewIntegrationStartSchemaV4` | `lsh.review-integration.start/v4` | `v2/schemas/start-v4.schema.json` |
| `ReviewIntegrationStartSchema` | alias of start V4 | |

Each `…SchemaID…` constant is
`https://lsh.dev/contracts/review-integration/<dir>/schemas/<file>` for the
file in the table, and every published file's `$id` and `properties.schema.const`
equal the constant pair (pinned). `ReviewIntegrationStatusSchemaID` names
`status-v9.schema.json`, `ReviewIntegrationStartSchemaID` names
`start-v4.schema.json`.

### 1.2 What selects each version

**STATUS.** Production always emits `status/v9`: the builder
(`newReviewTargetStatusResultForContract`) sets the schema to the V9 alias
whatever contract string it is given (it only copies the contract string into
`contract`). The older versions exist only for `Validate`, which accepts any of
v3 … v9 and applies version-dependent rules:

| Version | Submission descriptors on collect inputs | Intended-untracked selection input | Escalation evidence (`escalation`) | Lineage selector in an intended-untracked submission |
|---|---|---|---|---|
| v3 | forbidden | no submission | forbidden | — |
| v4 | descriptor rules apply | submission allowed | forbidden | forbidden |
| v5 | descriptor rules apply | submission **forbidden** | forbidden | forbidden |
| v6 | descriptor rules apply | submission allowed, not required (an agentless STATUS carries none) | forbidden (an escalated authority without evidence is valid) | forbidden |
| v7, v8 | as v6 | as v6 | allowed, and **required** for a compact escalated authority | forbidden |
| v9 | as v6 | as v6; when present, its operation token must be `status` and its selector tokens must equal the canonical intended-untracked selector | as v7 | allowed only here, and must equal the authority lineage |

v7 and v8 validate identically. Any other schema value, a contract other than
`lsh.review-integration/v2`, or an operation other than `review.status` is
refused with `invalid negotiated review status identity`.

Versions v1 and v2 are not implemented: only the frozen files
`v1/schemas/status-v2.schema.json` (const `lsh.review-integration.status/v2`)
and `v1/schemas/start-v2.schema.json` (const `lsh.review-integration.start/v2`)
exist, and `v1/schemas/capabilities-v1.4.schema.json` lists them. No code emits
or accepts them; no `status/v1` or `start/v1` identity exists anywhere.

**START.** Production always emits `start/v4`. `Validate` accepts v3 and v4:

| Version | `next_transition` |
|---|---|
| v3 | must be absent |
| v4 | present exactly when `state` is `reviewing` and `action` is `created`, `resumed` or `replayed`; absent otherwise |

The allowed actions are `created`, `replayed` and `closed`
(`unsupported negotiated v2 START action "<action>"` otherwise), so the
`resumed` branch is unreachable (pinned as-is, §6).

### 1.3 STATUS JSON

Field order of `ReviewTargetStatusResult` (encoding/json order; `omitempty`
fields marked `?`):

```text
schema, contract, operation, applicability, authority?, action,
action_disposition?, replayability, frozen?, target_identity,
authority_target_identity?, projection, eligible_untracked_inventory?,
repair, disposition?, candidates, eligibility?, forecast?, next_transition?,
escalation?, repository_context?, validation_request?, non_blocking_findings?
```

- `authority`: `version, lineage_id, state, generation, revision`
  (`CapturePhaseRevision` is carried in memory with tag `-`).
- `frozen`: `tier, original_changed_lines, correction_budget,
  changed_path_manifest_sha256?`.
- `projection`: `schema, kind, projection, base_tree, initial_review_tree,
  current_candidate_tree, paths_digest, paths, intended_untracked,
  intended_untracked_proof, initial_snapshot_identity,
  current_snapshot_identity` (`paths` and `intended_untracked` are never
  `null`).
- `eligibility`: `allowed_actions` (each `action, reason_code,
  required_inputs, disposition?, binding?`; `binding` is `lineage_id, revision,
  target_identity`) and `forbidden_actions` (each `action, reason_code`).
- `forecast`: `horizon` (`partial` or `terminal`), `steps` (each `step, kind,
  reason_code, description`).
- `repository_context` (also on START): `capability, handle, revision,
  target_identity`.

Builder rules (pinned):

1. `operation` is `review.status`, `candidates` is the native list or `[]`.
2. The projection copies the native projection, publishes an empty native
   projection kind as `workspace`, and uses `[]` for absent path lists.
3. `authority` and `frozen` appear only for a current compact authority;
   `frozen.correction_budget` copies `native.CorrectionBudget` when it is
   set; only when it is 0 is it the original changed lines halved, rounded up
   (`9 → 5`, `1 → 1`, `0 → 0`).
4. `authority_target_identity` appears only when it differs from
   `target_identity`; `reviewAuthorityTargetIdentity` returns it when present,
   otherwise `target_identity`.
5. `escalation` copies the native evidence.

The JSON of a fresh unrelated target is pinned byte for byte in
`TestContractR2StatusProjectionFromNativeResult`; a real STATUS run on a
temporary repository prints `status/v9`, starts with
`schema, contract, operation, applicability`, keeps `target_identity` equal to
`projection.current_snapshot_identity`, and leaves the worktree unchanged.

### 1.4 START JSON

Field order of `ReviewIntegrationStartResult`:

```text
schema, contract, operation, action, lenses_required, lineage_id, state,
risk_level, selected_lenses, projection, target_mode?, target_identity?,
base_tree?, candidate_tree?, changed_files, changed_lines, correction_budget,
risk_reasons, artifact_subjects, changed_path_manifest?, repository_context?,
acknowledgement?, next_transition?, trace?
```

`operation` is `review.start`; `selected_lenses` and `artifact_subjects` are
never `null`. The low-risk document of `TestContractR2StartValidateRefusals` is
pinned byte for byte.

### 1.5 Messages printed by this unit

Only one: when phase timings are enabled (2.6), STATUS writes
`timings.Snapshot().FormatSummary()` followed by `\n` to
`reviewStatusPhaseTimingsWriter` (default `os.Stderr`). A `nil` timings value
or a `nil` writer writes nothing. Every other observable is an error value
returned to the facade (exact strings in sections 2 and 3).

## 2. Behavior

### 2.1 Action eligibility (`newReviewActionEligibility`)

The managed actions, in this order: `review.abandon`, `review.invalidate`,
`review.quarantine-legacy`, `review.reclaim`, `review.reconcile-authority`,
`review.reconcile-authority-batch`, `review.recover`, `review.repair`,
`review.start`, `review.validate`.

Exactly one allowed action; every managed action that is not the allowed
action is listed as forbidden, in the order above, with one shared reason.

| Native state | Allowed action | Allowed reason |
|---|---|---|
| action `start`, mode resolved as disabled | `stop` | `forbidden_rdd_disabled` |
| action `start` | `review.start` | `eligible_current_target` |
| action `recover` | `review.recover`, inputs `predecessor_lineage, expected_predecessor_revision, successor_lineage, disposition`, the native disposition and a binding (authority lineage, revision, live target) | `eligible_recovery_escalated` for the escalated disposition, `eligible_recovery` otherwise |
| action `validate` | `stop` | `forbidden_required_inputs_unavailable` |
| anything else | `stop` | `forbidden_manual_intervention_required` |

`required_inputs` is `[]` when empty, never `null`.

Forbidden reason, first match wins:

| # | Condition | Reason |
|---|---|---|
| 1 | applicability `ambiguous` | `forbidden_ambiguous_authority` |
| 2 | applicability `corrupted` | `forbidden_corrupted_authority` |
| 3 | applicability `unrelated` | `forbidden_unrelated_target` |
| 4 | stop with an escalated authority | `forbidden_terminal_escalated_authority` |
| 5 | stop with a correction-required authority | `forbidden_unchanged_escalated_candidate` |
| 6 | current target, action `start`, mode disabled | `forbidden_rdd_disabled` |
| 7 | action `validate` | `forbidden_required_inputs_unavailable` |
| 8 | otherwise | `forbidden_not_selected_by_native_status` |

A fresh target is `unrelated`, so rule 3 hides rule 6 for it: the disabled
reason appears only on the allowed `stop` of a fresh target and on the
forbidden list of a current one.

`ReviewActionEligibility.Validate(status)` refusals:

```text
review action eligibility is incomplete                      (either list nil)
review action eligibility has an invalid allowed action      (not exactly one, empty fields, nil inputs)
fresh target eligibility does not allow START                (unrelated start target not allowing review.start)
disabled fresh target eligibility does not stop START        (disabled mode but review.start allowed)
only provider recovery eligibility may contain a binding or disposition
recovery eligibility lacks a current native binding
review action eligibility has overlapping or invalid actions (repeat, unknown, or allowed also forbidden)
review action eligibility does not classify every managed action
```

### 2.2 STATUS `Validate` (`ReviewTargetStatusResult.Validate`)

The checks, grouped by subject; the first failing check's message is returned
verbatim. Each pinned case breaks one rule, so the order between groups is not
pinned beyond identity first.

1. Identity: schema in v3…v9, contract v2, operation `review.status` —
   `invalid negotiated review status identity`.
2. `target_identity` is `sha256:` plus 64 lowercase hex and `candidates` is not
   `nil` — `invalid negotiated review target identity`.
3. Projection: schema, kind, both path lists present —
   `restart projection is incomplete`; `paths_digest`, `intended_untracked_proof`
   and both snapshot identities are content identities —
   `restart projection contains an invalid content identity`; the three trees are
   40 or 64 lowercase hex (`validReviewGitTree`) —
   `restart projection contains an invalid Git tree`; every path is clean,
   relative, without `..`, a backslash, or a drive prefix —
   `restart projection path "<p>" is not repository-relative`; projection kind is
   `workspace` or `staged` — `restart projection kind is invalid`; each list is
   sorted (duplicates allowed) — `restart projection paths are not canonical`.
4. `target_identity` equals `projection.current_snapshot_identity` —
   `negotiated review target identity differs from its current projection`.
5. Applicability consistency:

| Applicability | Must hold | Refusal |
|---|---|---|
| `unrelated` | no authority; action `start`, a consumed `stop`, `collect` or `execute`; any candidate list | `unrelated target status is inconsistent` |
| `ambiguous` | action `select-lineage` or `collect`, at least two candidates | `ambiguous target status is inconsistent` |
| `corrupted` | action `repair-authority`, `stop`, `collect` or `execute` | `corrupted target status is inconsistent` |
| `current` | authority with version, lineage, generation ≥ 1, revision identity; no candidates | `current-target status authority is incomplete` |
| other | | `unsupported target applicability` |

6. Replayability is one of the native values —
   `unsupported review status replayability`; `action_disposition` only on
   `recover` — `only recover status may carry a recovery disposition`; unknown
   disposition — `unsupported review status recovery disposition`; `recover`
   without its disposition —
   `recover status requires the recovery disposition recovery accepts`.
7. Current compact authority: `frozen` present and `authority_target_identity`
   empty or an identity — `compact current-target status requires frozen inputs`;
   tier low/medium/high — `current-target frozen tier is invalid`; budget
   accepted by the correction budget rule of 2.4 —
   `current-target frozen budget is invalid`;
   version compact — `current-target authority version is unsupported`.
8. Action non-blank — `negotiated review status requires exactly one action`.
9. Escalation versus version (1.2): evidence on v3…v6 —
   `status escalation requires review status schema v7`; on v7…v9 the evidence
   is present exactly for an escalated compact authority —
   `status escalation must match escalated authority`.
10. Validation request: only with a next transition, then equal to the copy
    inside the transition (`reviewValidationRequestCopiesAgree`), and only
    then valid (`ValidateTargetedValidationRequest`); the copies check runs
    first — `negotiated status validation request is invalid`,
    `negotiated status validation request copies differ`.
11. Forecast (only with a next transition): `forecast without next_transition is invalid`,
    `invalid forecast horizon "<h>"`, `forecast must contain exactly one step`,
    `forecast step must be 1, got <n>`, `forecast step 1 has invalid kind "<k>"`
    (kinds are the transition kinds), `forecast step 1 has empty reason_code`,
    `forecast step 1 has empty description`,
    `forecast head (<kind>/<reason>) diverges from next_transition (<kind>/<reason>)`,
    `stop transition requires a terminal forecast`.
12. The next transition validates (2.3) and agrees with the target: fresh
    targets need an exactly bound executable START (or a STOP for a fresh staged
    workspace-overlay target), capture and execution targets equal the frozen
    or current identity, recover and validate selectors reproduce the selected
    target, a normalized selector is neither changed nor omitted (an argument
    name may repeat, as a repeated `--intended-untracked` does; the selector
    value must be among its values). A stop
    continuation is allowed only on the reasons
    `managed_assets_outdated`, `correction_context_budget_exceeded`,
    `correction_request_unavailable`. Further pinned rules:
    - a fresh START's preconditions must pin `target_identity` to the status
      `target_identity`; a decoded envelope (no in-memory root) is held only to
      the target-defining arguments, and its START vector may use only START
      flag names;
    - a capture input without a changed-path manifest needs
      `frozen.changed_path_manifest_sha256` and a subject manifest digest equal
      to it
      (`manifest-less review capture transition is published without the frozen candidate manifest digest`,
      `review capture subject manifest digest differs from the frozen candidate manifest`);
    - a capture argument's token, when set, equals `--<name>=<value>`
      (`review capture transition argument token differs from its value`), and
      its `lineage` and `target` match the subject (a target may also be one of
      the status targets) —
      `review capture transition binding differs from its frozen subject`;
    - a RECOVER execution uses only the argument names `cwd`, `contract`,
      `predecessor-lineage`, `expected-predecessor-revision`,
      `successor-lineage`, `disposition`, `actor`, `reason`,
      `maintainer-authorization`, `base-ref`, `committed-only`,
      `workspace-overlay`, `projection`, `intended-untracked`, `agent`,
      `repository-context`, `untracked-scope`, `expected-untracked-inventory`,
      `release-scope` — `review recover transition selectors are invalid`.
13. `repository_context` only with a current-target authority, the
    repository-context capability, a valid handle, and a revision and target
    that are content identities; the revision equals the capture phase
    revision when one is set, and the target is checked by state: with a pending validation request it equals
    the request's `CorrectionTargetIdentity`; while reviewing it is one of the
    frozen or projected targets; in `correction_required` without a request
    only the handle and revision are checked. A `capture-correction-plan`
    descriptor's repository context must equal the published handle.
    Otherwise — `negotiated STATUS repository context is invalid`.

The full refusal vocabulary of this file is the frozen list in 4.5.

`validateWithCompactAuthority(authority)` is the same check and ignores its
argument (§6).

### 2.3 Next transition `Validate` (`ReviewNextTransition.Validate`)

| Kind / reason | Rule | Refusal |
|---|---|---|
| any | non-blank reason code | `review next transition requires a reason code` |
| reasons `correction_plan_required`, `corrected_candidate_unavailable` | exactly one correction request, valid; no request on other reasons | `correction transition must carry exactly one provider-owned request`, `correction transition request is invalid` |
| reason `unachievable_lens_slot` | non-nil, non-empty slot list, every slot complete | `unachievable lens slot transition must carry exactly one recoverable withdraw binding per declared slot`, `unachievable lens slot transition carries an empty slot list`, `unachievable lens slot entry is incomplete` |
| `stop` | no collect or execute payload | `stop transition contains routing data` |
| `collect` | at least one input with name, schema, capture operation and complete unique arguments | `collection transition is incomplete`, `collection transition has an incomplete input`, `collection transition has an incomplete argument`, `review transition repeats an argument` |
| `collect`, non-reviewer input | no frozen reviewer context | `non-reviewer collection transition contains frozen reviewer context` |
| `collect`, targeted validation input | carries a valid request | `targeted validation transition lacks its provider-owned request`, `targeted validation transition request is invalid` |
| `execute` | operation, arguments, preconditions and binding present; supported operation; lineage required except for `review.start`; repository context empty or a valid handle; arguments and preconditions complete; `command` (if any) equals the rendering of the arguments | `execution transition is incomplete`, `execution transition operation or binding is invalid`, `execution transition repository context is invalid`, `execution transition has an incomplete argument`, `execution transition has an incomplete precondition`, `execution transition command does not match its arguments` |
| other kind | | `unsupported review next transition kind` |

Submission descriptors (`ReviewTransitionSubmission.Validate`): operation
token `capture-correction-plan` or `status`, otherwise
`submission descriptor operation is unsupported`; an empty correction-plan
descriptor is `correction-plan submission descriptor is invalid`, one with a
`--cwd` token is `… contains an unsafe argument token`, one whose bindings do
not match is `… bindings are invalid`. The correction-plan descriptor carries
no contract token: the check rebuilds it with contract v2 from its own
`--lineage`, `--expected-revision`, `--target`, `--request-hash`,
`--repository-context` tokens and its value maximum, and requires the rebuilt
descriptor to equal it. An empty status descriptor is
`intended-untracked submission descriptor is invalid`.
`ReviewTransitionInput.submissionRepositoryContext` returns the first
`--repository-context=` token, `submission descriptor is missing` without a
descriptor, `submission descriptor has no repository context` without the
token.

Helpers (pinned): `reviewTransitionArgumentMap` refuses any repeated name
except a repeated `intended-untracked` with distinct values when exactly one
operation `review.start` or `review.recover` is given (last value kept);
`validReviewTransitionSelector` refuses empty, padded, spaced, absolute,
dash-leading and NUL values; `validReviewIntendedUntrackedPath` refuses empty,
padded, absolute, dash-leading and control-character paths (spaces allowed);
`validReviewAcknowledgementToken` is 64 lowercase hex;
`sortedReviewStatusStrings` sorts bytewise and keeps duplicates;
`reviewTransitionValidationRequest` returns the request of a single-input
collect only; `reviewConsumedStopReason` returns
`acknowledged_predecessor_passive_delta` (passive delta set, whatever the boundary),
`acknowledged_boundary_reaches_head` (boundary only) or
`target_already_acknowledged`; `frozenManifestDigestForProjection` refuses a
manifest whose paths differ from the projection paths with
`frozen candidate manifest paths differ from the published projection paths`.

`reviewIntendedUntrackedSubmissionSelectors(tokens)` reads the tokens after
the first three (`--contract`, `--next-transition`, `--agent`): an optional
`--lineage=<valid lineage>` (an invalid one makes the whole result empty and
invalid), then `--projection=workspace`, or `--base-ref=<tree>` followed by
`--committed-only=true` or `--workspace-overlay=true`; the selector is valid
only for those shapes with a full tree id. `--projection=staged` and a
symbolic base ref return their selector with `valid=false`.

### 2.4 START rules

**Risk level** (`reviewStartRiskLevel`), from the reasons:

| Reasons | Level |
|---|---|
| only `non_executable_only` | low |
| `large_change` alone, or any severe signal reason (`hot_path`, …) | high |
| `large_change` with `non_executable_only` | medium |
| `executable_change` without a severe reason | medium |
| none | medium |

**Risk reasons** (`validateReviewStartRiskReasons`): at least one; sorted
strictly by code, then signal, then path (repeats refused) —
`negotiated START risk reasons are not canonical`; per code the signal and
path shape is fixed and a mismatch is
`invalid <family> risk reason %#v` with families `hot-path`,
`service-token`, `shell/process`, `dangerous-sink`, `agent-escalation`,
`executable-mode` (modes must differ), `large-change` (no path),
`non-executable-only` (no signal), `fallback` (`empty_content` and the other
fallback codes); unknown codes are
`unsupported negotiated START risk reason "<code>"`. Two `hot_path` reasons
with the same signal on different paths are canonical.

**Lenses** (`validateReviewStartLenses`): low risk selects none
(`low-risk negotiated START cannot select lenses`); medium and high select one
to four supported lenses (`review-risk`, `review-resilience`,
`review-readability`, `review-reliability`) in that canonical 4R order
(`<risk>-risk negotiated START requires one to four supported lenses in canonical 4R order: …`);
another level is `unsupported negotiated START risk "<risk>"`.

**Correction budget** (`reviewContractCorrectionBudgetValid`): lines ≥ 0 and
budget equals one of the legacy capped value
(`reviewtransaction.CorrectionBudget`), the compact value with a floor of two
(`reviewtransaction.CompactCorrectionBudget`), or lines halved, rounded up.

**Frozen assessment** (`reviewStartAssessmentForFrozenAuthority(legacy, assessment)`):

1. Changed lines differ — `negotiated START changed lines do not match frozen authority`.
2. Same level — the assessment unchanged.
3. Frozen medium, assessment high, action `replayed` (or `resumed`) — level medium, no
   dominant lens, one `executable_change` reason on the first reason's path.
4. Frozen high, assessment medium carrying `large_change` — level high, no
   dominant lens, only the `large_change` reason.
5. Otherwise — `negotiated START risk assessment does not match frozen authority`.

**Projection** (`newReviewIntegrationStartResult`): applies the frozen
assessment, copies the facade result, fills `[]` for empty lists, and
validates; a validation failure is wrapped as
`validate negotiated START response: <cause>`.

**START `Validate`** order and refusals (first failure wins):
identity (`invalid negotiated START identity`); lineage, action and
lists present, `state` not required (`negotiated START response is incomplete`); action
(`unsupported negotiated v2 START action "<a>"`); projection `workspace` or
`staged` (`unsupported negotiated START projection "<p>"`); target mode empty,
`current-changes` or `base-workspace-overlay`
(`unsupported negotiated START target mode "<m>"`); overlay identity complete
or absent (`negotiated overlay START target identity is incomplete`,
`negotiated non-overlay START cannot contain overlay target identity`); counts
(`negotiated START change counts cannot be negative`); budget
(`negotiated START correction budget is inconsistent`); risk reasons and tier
(2.4 above, then `negotiated START risk reasons do not match the frozen tier`);
lenses; trees both or neither (`negotiated START candidate tree context is incomplete`),
trees with manifest (`negotiated START candidate context is incomplete`);
lenses need trees (`negotiated START selected lenses require frozen candidate context`);
manifest count (`negotiated START changed-path manifest does not match changed_files`);
repository context exactly for a reviewing authority
(`negotiated START repository context does not match the active reviewing authority`,
`negotiated START repository context is invalid`); next transition per 1.2
(`negotiated START status continuation does not match the active reviewing authority`);
acknowledgement exactly for a closed approved zero-lens authority
(`negotiated START acknowledgement does not match the approved zero-lens authority`);
artifact subjects only while reviewing and one per selected lens, each matching
the frozen authority and manifest
(`negotiated START cannot expose artifact subjects outside an active reviewing authority`,
`negotiated START requires one provider artifact subject per selected lens`,
`negotiated START artifact subject <i> does not match frozen authority`,
`negotiated START artifact subject <i> does not match changed-path manifest`).

### 2.5 Lineage and the START write boundary

- `reviewAtomicStartLineage(ctx, root, target)`: trims the target, opens the
  repository identity lease of `root`, and returns `review-` followed by the
  first 16 hex digits of SHA-256 over
  `lsh.review-start-lineage/v3` + NUL + the compact JSON
  `{"worktree_identity":<RepositoryRef>,"target_identity":<target>}`. Stable
  for the same worktree and target; outside a Git repository it fails.
- `reviewStatusStartLineage(ctx, root, target, lineage, successor)`: a
  non-blank recovery successor wins, then a non-blank explicit lineage (both
  trimmed), otherwise the derived lineage.
- `reviewStatusContinuationAuthority(ctx, root, target, contract)`: loads the
  derived lineage; returns the record when it holds a pending approved
  acknowledgement for this target, or (contract v2 only) a reviewing recovery
  successor whose initial snapshot is the target; an empty slot or any
  non-operational load failure returns an empty record and no error; an
  operational failure is returned.
- `prepareReviewFacadeCompactAtomicStartFor(…)`: uses the explicit lineage or
  derives one (`derive compact atomic START lineage: %w`); reads the policy;
  builds the compact state (ordinary bounded mode, generation 1, frozen policy
  bytes and hash, risk level, lenses, lens reason, changed lines, runtime) —
  `build compact atomic START state: %w`; opens the identity lease —
  `resolve compact atomic START worktree: %w`; normalizes the selector (base
  ref becomes the frozen base tree for base-diff and overlay targets; the
  `workspace` projection becomes empty); validates the binding —
  `validate compact atomic START binding: %w`.
- `runReviewFacadeCompactAtomicStart(ctx, root, request)`: opens the compact
  store of the binding lineage and calls `CreateOrReplayAtomicStart`. It is the
  only shipped START write; it must not reach `AuthoritativeStore(` or
  `NewLineageAuthorityStore(` (source-checked, 4.5).

### 2.6 Phase timings

`reviewStatusPhaseTimingsEnabled(args)` starts from
`LSH_STATUS_PHASE_TIMINGS` (`reviewStatusPhaseTimingsEnvVar`), trimmed and
parsed with `strconv.ParseBool` (invalid or empty means false), then scans the
arguments up to `--`: `--phase-timings` sets true; `--phase-timings=<v>` sets
the parsed value and an unparsable value leaves the previous value. A
single-dash `-phase-timings` is not recognized. The last occurrence wins.
`reviewStatusPhaseTimingsEnvEnabled` is the env part alone.

### 2.7 STATUS-side START options preflight

`reviewStatusStartOptionsDeclared(args)` is true when any of the five START
options appears (single or double dash, with or without `=`). Counting stops
at the first non-flag argument or `--`, skips unknown flags, and a known
value-taking flag written without `=` consumes the next argument (so
`--cwd --lenses` declares nothing).

`parseReviewStatusStartOptions(args, nextTransition, contract, source, item,
reason, lenses, lensesReason)` refusals, in order:

```text
review status --request-context, --escalate-item, --escalate-reason, --lenses, and --lenses-reason preflight the fresh START a next transition renders, so they require --next-transition; rerun <status --contract … --next-transition> with them
review status repeats --<name>
review status --request-context requires the path of a request file
review status --request-context names a file START cannot freeze: <cause>
review status --escalate-item and --escalate-reason must be passed together; rerun <…>
review status --escalate-item "<n>" must be an integer from 1 to 6 naming a high-risk item; rerun <…>
review status --escalate-reason must be non-empty and at most <AgentEscalationReasonMax> characters; rerun <…> with a one-line reason
review status --lenses and --lenses-reason must be passed together; <…>
```

(`<…>` is the backticked STATUS command shown in the test file; the lens
refusals are the START lens refusals reworded to name the status command, never
the start verb.) `arguments()` renders, in order, `request-context`,
`escalate-item`, `escalate-reason`, `lenses`, `lenses-reason` for the declared
ones.

`reviewStatusStartOptionsUnapplied(options, transition, contract)` returns
nil when nothing is declared or the transition executes `review.start`;
otherwise:

```text
review status --request-context, --escalate-item, and --escalate-reason only preflight a fresh START, but the next transition is <kind> "<reason>"; rerun <status command> without them and follow its transition, then pass them again to the STATUS that offers review.start
```

with `none "none"` for a missing transition. The message names three of the
five options (§6).

### 2.8 Non-blocking findings

`reviewStatusNonBlockingFindings(ctx, root, native)` returns nil, nil unless
the target is current, compact, and correction-required or escalated. Then it
loads the lineage (`open review lineage for non-blocking findings: %w`,
`read review lineage for non-blocking findings: %w`), refuses a revision that
moved since the native read with
`review lineage <id> changed while STATUS read it; rerun the same lsh review status command with unchanged arguments`,
and returns `NonBlockingFindingSetFor(state)`.

### 2.9 Files and environment

The unit writes no file itself; the START boundary writes through
`reviewtransaction`'s compact store under the Git common directory. It reads
`LSH_STATUS_PHASE_TIMINGS` and, for `--request-context`, the named request
file. No network.

## 3. Rules shared with the rest of the package

- A content identity is `sha256:` plus 64 lowercase hex
  (`validReviewCapabilitySHA256`, unit R9).
- `validReviewGitTree` accepts exactly 40 or 64 lowercase hex characters.
- Every envelope the facade prints through this unit has passed its
  `Validate`; a failure is a defect report, not a printed envelope.

## 4. Seam

Built mechanically with a `go/types` scan of `./internal/cli` and its test
package: an identifier counts when its definition is in a unit file and a use
is in another file (4.1), or the reverse (4.2). Struct fields are qualified
by their owner. **194 entries in 4.1, 118 in 4.2** (the counts include the
uses by `cli_r2_contract_test.go`; without it 4.1 has 163). No package outside
`internal/cli` names an identifier of the unit: `internal/app` reaches it
only through `cli.RunReview`.

### 4.1 Identifiers the unit defines and others use

Signatures a rewrite must keep (the rest are listed below):

```go
func newReviewTargetStatusResultForContract(native reviewtransaction.TargetStatusResult, contract string) ReviewTargetStatusResult
func newReviewActionEligibility(status ReviewTargetStatusResult) *ReviewActionEligibility
func (eligibility ReviewActionEligibility) Validate(status ReviewTargetStatusResult) error
func (result ReviewTargetStatusResult) Validate() error
func (transition ReviewNextTransition) Validate() error
func newReviewIntegrationStartResult(legacy ReviewFacadeStartResult, assessment reviewtransaction.RiskAssessment, targetMode reviewtransaction.TargetKind,
	frozenContext *reviewtransaction.FrozenCandidateContext, repositoryContext *ReviewRepositoryContextReference, nextTransition *ReviewNextTransition) (ReviewIntegrationStartResult, error)
func (result ReviewIntegrationStartResult) Validate() error
func reviewStartAssessmentForFrozenAuthority(legacy ReviewFacadeStartResult, assessment reviewtransaction.RiskAssessment) (reviewtransaction.RiskAssessment, error)
func validateReviewStartRiskReasons(reasons []reviewtransaction.RiskReason) error
func reviewStartRiskLevel(reasons []reviewtransaction.RiskReason) reviewtransaction.RiskLevel
func validateReviewStartLenses(risk reviewtransaction.RiskLevel, lenses []string) error
func reviewContractCorrectionBudgetValid(originalChangedLines, correctionBudget int) bool
func reviewStatusNonBlockingFindings(ctx context.Context, root string, native reviewtransaction.TargetStatusResult) (*reviewtransaction.NonBlockingFindingSet, error)
func reviewStatusPhaseTimingsEnabled(args []string) bool
func emitReviewStatusPhaseTimings(timings *reviewtransaction.StatusPhaseTimings)
func reviewStatusStartLineage(ctx context.Context, root, targetIdentity, lineage, recoverySuccessor string) (string, error)
func reviewAtomicStartLineage(ctx context.Context, root, targetIdentity string) (string, error)
func reviewStatusContinuationAuthority(ctx context.Context, root, targetIdentity, contract string) (reviewtransaction.CompactRecord, error)
func runReviewFacadeCompactAtomicStart(ctx context.Context, root string, request reviewtransaction.CompactAtomicStartRequest) (reviewtransaction.CompactAtomicStartResult, error)
func parseReviewStatusStartOptions(args []string, nextTransition bool, contract, requestContextSource, item, reason, lenses, lensesReason string) (reviewStartPreflightOptions, error)
func reviewStatusStartOptionsDeclared(args []string) bool
func reviewStatusStartOptionsUnapplied(options reviewStartPreflightOptions, transition *ReviewNextTransition, contract string) error
const reviewStatusPhaseTimingsEnvVar = "LSH_STATUS_PHASE_TIMINGS"
var reviewStatusPhaseTimingsWriter io.Writer = os.Stderr // reassigned by tests
```

`ReviewTargetStatusResult` also carries unexported fields that
`review_facade.go`, `review_next_transition.go` and tests set directly:
`decision`, `intendedUntracked`, `repositoryRoot`, `rddMode`,
`rddModeResolved`, `committedRangeBaseRef`, `startOptions`,
`passiveDeltaAfterAcknowledgement`, `acknowledgedBoundaryReachesHead`.
`reviewStartPreflightOptions` has exported fields `RequestContextPath`,
`Escalation`, `LensSelection` and methods `declared`, `arguments`.

Full list (kind, name, production users, number of test files):

- const `ForecastHorizonPartial` — `review_next_transition.go`; 2 test files
- const `ForecastHorizonTerminal` — `review_next_transition.go`; 6 test files
- const `ReviewIntegrationProjectionSchema` — `review_capabilities.go`; 3 test files
- const `ReviewIntegrationProjectionSchemaID` — 1 test file
- const `ReviewIntegrationStartSchema` — `review_capabilities.go`; 3 test files
- const `ReviewIntegrationStartSchemaID` — 1 test file
- const `ReviewIntegrationStartSchemaIDV3` — 2 test files
- const `ReviewIntegrationStartSchemaIDV4` — 2 test files
- const `ReviewIntegrationStartSchemaV3` — 2 test files
- const `ReviewIntegrationStartSchemaV4` — 3 test files
- const `ReviewIntegrationStatusSchema` — 2 test files
- const `ReviewIntegrationStatusSchemaID` — 1 test file
- const `ReviewIntegrationStatusSchemaIDV3` — 2 test files
- const `ReviewIntegrationStatusSchemaIDV4` — 2 test files
- const `ReviewIntegrationStatusSchemaIDV5` — 2 test files
- const `ReviewIntegrationStatusSchemaIDV6` — 2 test files
- const `ReviewIntegrationStatusSchemaIDV7` — 2 test files
- const `ReviewIntegrationStatusSchemaIDV8` — 2 test files
- const `ReviewIntegrationStatusSchemaIDV9` — 2 test files
- const `ReviewIntegrationStatusSchemaV3` — 2 test files
- const `ReviewIntegrationStatusSchemaV4` — 2 test files
- const `ReviewIntegrationStatusSchemaV5` — `review_capabilities.go`; 3 test files
- const `ReviewIntegrationStatusSchemaV6` — `review_capabilities.go`; 3 test files
- const `ReviewIntegrationStatusSchemaV7` — `review_capabilities.go`; 3 test files
- const `ReviewIntegrationStatusSchemaV8` — `review_capabilities.go`; 2 test files
- const `ReviewIntegrationStatusSchemaV9` — `review_intended_untracked.go`; 4 test files
- const `reviewStatusPhaseTimingsEnvVar` — 2 test files
- field `ReviewActionBinding.LineageID` — 1 test file
- field `ReviewActionBinding.Revision` — 1 test file
- field `ReviewActionBinding.TargetIdentity` — 1 test file
- field `ReviewActionEligibility.AllowedActions` — 4 test files
- field `ReviewActionEligibility.ForbiddenActions` — 1 test file
- field `ReviewEligibleAction.Action` — 4 test files
- field `ReviewEligibleAction.Binding` — 1 test file
- field `ReviewEligibleAction.Disposition` — 1 test file
- field `ReviewEligibleAction.ReasonCode` — 2 test files
- field `ReviewEligibleAction.RequiredInputs` — 1 test file
- field `ReviewForbiddenAction.Action` — 1 test file
- field `ReviewForbiddenAction.ReasonCode` — 1 test file
- field `ReviewForecast.Horizon` — `review_next_transition.go`; 6 test files
- field `ReviewForecast.Steps` — `review_facade.go`, `review_next_transition.go`; 5 test files
- field `ReviewForecastItem.Description` — `review_facade.go`, `review_next_transition.go`; 3 test files
- field `ReviewForecastItem.Kind` — `review_next_transition.go`; 3 test files
- field `ReviewForecastItem.ReasonCode` — `review_next_transition.go`; 4 test files
- field `ReviewForecastItem.Step` — `review_next_transition.go`; 3 test files
- field `ReviewIntegrationStartResult.Acknowledgement` — 3 test files
- field `ReviewIntegrationStartResult.Action` — 17 test files
- field `ReviewIntegrationStartResult.ArtifactSubjects` — 2 test files
- field `ReviewIntegrationStartResult.BaseTree` — 6 test files
- field `ReviewIntegrationStartResult.CandidateTree` — 4 test files
- field `ReviewIntegrationStartResult.ChangedFiles` — 3 test files
- field `ReviewIntegrationStartResult.ChangedLines` — 6 test files
- field `ReviewIntegrationStartResult.ChangedPathManifest` — 6 test files
- field `ReviewIntegrationStartResult.Contract` — 1 test file
- field `ReviewIntegrationStartResult.CorrectionBudget` — 3 test files
- field `ReviewIntegrationStartResult.LensesRequired` — 2 test files
- field `ReviewIntegrationStartResult.LineageID` — 47 test files
- field `ReviewIntegrationStartResult.NextTransition` — 5 test files
- field `ReviewIntegrationStartResult.Operation` — 1 test file
- field `ReviewIntegrationStartResult.Projection` — 4 test files
- field `ReviewIntegrationStartResult.RepositoryContext` — 30 test files
- field `ReviewIntegrationStartResult.RiskLevel` — 15 test files
- field `ReviewIntegrationStartResult.RiskReasons` — 5 test files
- field `ReviewIntegrationStartResult.Schema` — 3 test files
- field `ReviewIntegrationStartResult.SelectedLenses` — 33 test files
- field `ReviewIntegrationStartResult.State` — 14 test files
- field `ReviewIntegrationStartResult.TargetIdentity` — 4 test files
- field `ReviewIntegrationStartResult.TargetMode` — 3 test files
- field `ReviewIntegrationStartResult.Trace` — 1 test file
- field `ReviewRepositoryContextReference.Capability` — `review_facade.go`; 1 test file
- field `ReviewRepositoryContextReference.Handle` — `review_facade.go`; 15 test files
- field `ReviewRepositoryContextReference.Revision` — `review_facade.go`; 13 test files
- field `ReviewRepositoryContextReference.TargetIdentity` — `review_facade.go`; 29 test files
- field `ReviewTargetStatusAuthority.CapturePhaseRevision` — `review_facade.go`, `review_next_transition.go`; 1 test file
- field `ReviewTargetStatusAuthority.Generation` — 1 test file
- field `ReviewTargetStatusAuthority.LineageID` — `review_facade.go`, `review_intended_untracked.go`, `review_next_transition.go`; 21 test files
- field `ReviewTargetStatusAuthority.Revision` — `review_next_transition.go`; 12 test files
- field `ReviewTargetStatusAuthority.State` — `review_next_transition.go`; 17 test files
- field `ReviewTargetStatusAuthority.Version` — 2 test files
- field `ReviewTargetStatusFrozen.ChangedPathManifestSHA256` — `review_facade.go`; 1 test file
- field `ReviewTargetStatusFrozen.CorrectionBudget` — 3 test files
- field `ReviewTargetStatusFrozen.OriginalChangedLines` — 2 test files
- field `ReviewTargetStatusFrozen.Tier` — 3 test files
- field `ReviewTargetStatusProjection.BaseTree` — `review_intended_untracked.go`, `review_next_transition.go`; 12 test files
- field `ReviewTargetStatusProjection.CurrentCandidateTree` — `review_next_transition.go`; 8 test files
- field `ReviewTargetStatusProjection.CurrentSnapshotIdentity` — 2 test files
- field `ReviewTargetStatusProjection.InitialReviewTree` — 3 test files
- field `ReviewTargetStatusProjection.InitialSnapshotIdentity` — 3 test files
- field `ReviewTargetStatusProjection.IntendedUntracked` — 6 test files
- field `ReviewTargetStatusProjection.IntendedUntrackedProof` — 3 test files
- field `ReviewTargetStatusProjection.Kind` — `review_intended_untracked.go`, `review_next_transition.go`; 8 test files
- field `ReviewTargetStatusProjection.Paths` — `review_facade.go`, `review_next_transition.go`; 14 test files
- field `ReviewTargetStatusProjection.PathsDigest` — `review_next_transition.go`; 5 test files
- field `ReviewTargetStatusProjection.Projection` — `review_next_transition.go`; 9 test files
- field `ReviewTargetStatusProjection.Schema` — 2 test files
- field `ReviewTargetStatusResult.Action` — `review_facade.go`, `review_next_transition.go`; 19 test files
- field `ReviewTargetStatusResult.ActionDisposition` — `review_next_transition.go`; 11 test files
- field `ReviewTargetStatusResult.Applicability` — `review_facade.go`, `review_next_transition.go`; 18 test files
- field `ReviewTargetStatusResult.Authority` — `review_facade.go`, `review_intended_untracked.go`, `review_next_transition.go`; 33 test files
- field `ReviewTargetStatusResult.AuthorityTargetIdentity` — 5 test files
- field `ReviewTargetStatusResult.Candidates` — `review_next_transition.go`; 3 test files
- field `ReviewTargetStatusResult.Contract` — `review_next_transition.go`; 5 test files
- field `ReviewTargetStatusResult.Disposition` — `review_facade.go`, `review_next_transition.go`; 2 test files
- field `ReviewTargetStatusResult.Eligibility` — `review_facade.go`; 3 test files
- field `ReviewTargetStatusResult.EligibleUntrackedInventory` — `review_facade.go`; 5 test files
- field `ReviewTargetStatusResult.Escalation` — `review_facade.go`; 4 test files
- field `ReviewTargetStatusResult.Forecast` — `review_facade.go`; 7 test files
- field `ReviewTargetStatusResult.Frozen` — `review_facade.go`; 5 test files
- field `ReviewTargetStatusResult.NextTransition` — `review_facade.go`, `review_stop_hook.go`; 64 test files
- field `ReviewTargetStatusResult.NonBlockingFindings` — `review_facade.go`
- field `ReviewTargetStatusResult.Operation` — 2 test files
- field `ReviewTargetStatusResult.Projection` — `review_facade.go`, `review_intended_untracked.go`, `review_next_transition.go`; 20 test files
- field `ReviewTargetStatusResult.Repair` — `review_facade.go`; 3 test files
- field `ReviewTargetStatusResult.Replayability` — `review_facade.go`, `review_next_transition.go`; 6 test files
- field `ReviewTargetStatusResult.RepositoryContext` — `review_facade.go`; 5 test files
- field `ReviewTargetStatusResult.Schema` — `review_intended_untracked.go`; 5 test files
- field `ReviewTargetStatusResult.TargetIdentity` — `review_facade.go`, `review_next_transition.go`, `review_stop_hook.go`; 25 test files
- field `ReviewTargetStatusResult.ValidationRequest` — `review_facade.go`; 8 test files
- field `ReviewTargetStatusResult.acknowledgedBoundaryReachesHead` — `review_facade.go`, `review_next_transition.go`; 1 test file
- field `ReviewTargetStatusResult.committedRangeBaseRef` — `review_facade.go`, `review_next_transition.go`; 1 test file
- field `ReviewTargetStatusResult.decision` — `review_facade.go`, `review_next_transition.go`
- field `ReviewTargetStatusResult.intendedUntracked` — `review_facade.go`; 1 test file
- field `ReviewTargetStatusResult.passiveDeltaAfterAcknowledgement` — `review_facade.go`, `review_next_transition.go`; 1 test file
- field `ReviewTargetStatusResult.rddMode` — `review_facade.go`
- field `ReviewTargetStatusResult.rddModeResolved` — `review_facade.go`; 1 test file
- field `ReviewTargetStatusResult.repositoryRoot` — `review_facade.go`, `review_next_transition.go`; 3 test files
- field `ReviewTargetStatusResult.startOptions` — `review_facade.go`, `review_next_transition.go`; 1 test file
- field `reviewStartPreflightOptions.Escalation` — 1 test file
- field `reviewStartPreflightOptions.LensSelection` — `review_facade.go`
- field `reviewStartPreflightOptions.RequestContextPath` — 1 test file
- field `reviewStatusCompactAuthority.CorrectionBudget` — `review_facade.go`
- field `reviewStatusCompactAuthority.CorrectionBudgetPolicy` — `review_facade.go`
- field `reviewStatusCompactAuthority.OriginalChangedLines` — `review_facade.go`
- func `emitReviewStatusPhaseTimings` — `review_facade.go`; 1 test file
- func `frozenManifestDigestForProjection` — `review_facade.go`; 2 test files
- func `newReviewActionEligibility` — `review_facade.go`; 1 test file
- func `newReviewIntegrationStartResult` — `review_facade.go`; 2 test files
- func `newReviewTargetStatusResultForContract` — `review_facade.go`; 2 test files
- func `parseReviewStatusStartOptions` — `review_facade.go`; 1 test file
- func `prepareReviewFacadeCompactAtomicStartFor` — `review_facade.go`; 1 test file
- func `reviewAtomicStartLineage` — `review_facade.go`; 2 test files
- func `reviewAuthorityTargetIdentity` — `review_next_transition.go`; 4 test files
- func `reviewConsumedStopReason` — 1 test file
- func `reviewContractCorrectionBudgetValid` — 1 test file
- func `reviewIntendedUntrackedSubmissionSelectors` — 1 test file
- func `reviewStartAssessmentForFrozenAuthority` — 2 test files
- func `reviewStartRiskLevel` — 4 test files
- func `reviewStartSupportedLens` — 1 test file
- func `reviewStatusContinuationAuthority` — `review_facade.go`; 1 test file
- func `reviewStatusNonBlockingFindings` — `review_facade.go`; 1 test file
- func `reviewStatusPhaseTimingsEnabled` — `review_facade.go`; 2 test files
- func `reviewStatusPhaseTimingsEnvEnabled` — `review_facade.go`
- func `reviewStatusStartLineage` — `review_facade.go`; 1 test file
- func `reviewStatusStartOptionsDeclared` — `review_facade.go`; 1 test file
- func `reviewStatusStartOptionsUnapplied` — `review_facade.go`; 1 test file
- func `reviewTransitionArgumentMap` — 14 test files
- func `reviewTransitionValidationRequest` — `review_facade.go`; 1 test file
- func `reviewValidationRequestCopiesAgree` — 2 test files
- func `runReviewFacadeCompactAtomicStart` — `review_facade.go`; 3 test files
- func `sortedReviewStatusStrings` — 1 test file
- func `validReviewAcknowledgementToken` — 1 test file
- func `validReviewGitTree` — `review_facade.go`, `review_operation_contract.go`; 2 test files
- func `validReviewIntendedUntrackedPath` — 1 test file
- func `validReviewTransitionSelector` — 1 test file
- func `validateReviewStartLenses` — 1 test file
- func `validateReviewStartRiskReasons` — 4 test files
- method `ReviewActionEligibility.Validate` — 1 test file
- method `ReviewIntegrationStartResult.Validate` — 10 test files
- method `ReviewNextTransition.Validate` — 3 test files
- method `ReviewTargetStatusResult.Validate` — `review_facade.go`; 20 test files
- method `ReviewTargetStatusResult.validateNextTransitionTargets` — 1 test file
- method `ReviewTargetStatusResult.validateStartNextTransition` — 1 test file
- method `ReviewTargetStatusResult.validateWithCompactAuthority` — `review_facade.go`
- method `ReviewTransitionInput.submissionRepositoryContext` — 1 test file
- method `ReviewTransitionSubmission.Validate` — 2 test files
- method `ReviewTransitionSubmission.validateCorrectionPlan` — 1 test file
- method `reviewStartPreflightOptions.arguments` — `review_next_transition.go`; 1 test file
- method `reviewStartPreflightOptions.declared` — 1 test file
- type `ReviewActionBinding` — 1 test file
- type `ReviewActionEligibility` — 1 test file
- type `ReviewEligibleAction` — 1 test file
- type `ReviewForbiddenAction` — 1 test file
- type `ReviewForecast` — `review_next_transition.go`; 2 test files
- type `ReviewForecastHorizon` — 1 test file
- type `ReviewForecastItem` — `review_next_transition.go`; 2 test files
- type `ReviewIntegrationStartResult` — 21 test files
- type `ReviewRepositoryContextReference` — `review_facade.go`; 2 test files
- type `ReviewTargetStatusAuthority` — `review_next_transition.go`; 3 test files
- type `ReviewTargetStatusFrozen` — 3 test files
- type `ReviewTargetStatusProjection` — 4 test files
- type `ReviewTargetStatusResult` — `review_intended_untracked.go`, `review_next_transition.go`, `review_stop_hook.go`; 63 test files
- type `reviewStartPreflightOptions` — 2 test files
- type `reviewStatusCompactAuthority` — `review_facade.go`
- var `reviewStatusPhaseTimingsWriter` — 3 test files

### 4.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these. Defining file shown.

| Kind | Identifier | Defined in |
|---|---|---|
| const | `ReviewIntegrationContractV2` | `review_capabilities.go` |
| const | `reviewCaptureCorrectionPlanOperation` | `review_correction_plan_capture.go` |
| const | `reviewCaptureRefuterCaptureOperation` | `review_next_transition.go` |
| const | `reviewCaptureValidationCaptureOperation` | `review_next_transition.go` |
| const | `reviewCorrectionContextBudgetCode` | `review_correction_context.go` |
| const | `reviewEscalationBadItem` | `review_escalation.go` |
| const | `reviewEscalationBadReason` | `review_escalation.go` |
| const | `reviewEscalationUnpaired` | `review_escalation.go` |
| const | `reviewInconclusiveTargetedValidationReason` | `review_next_transition.go` |
| const | `reviewIntegrationBoolFlag` | `review_operation_contract.go` |
| const | `reviewIntendedUntrackedSelectionSchema` | `review_intended_untracked.go` |
| const | `reviewNextTransitionCollect` | `review_next_transition.go` |
| const | `reviewNextTransitionExecute` | `review_next_transition.go` |
| const | `reviewNextTransitionStop` | `review_next_transition.go` |
| const | `reviewRefuterSchemaID` | `review_capabilities.go` |
| const | `reviewSubmissionValuePlaceholder` | `review_next_transition.go` |
| const | `reviewValidatorSchemaID` | `review_capabilities.go` |
| field | `ReviewFacadeStartResult.Acknowledgement` | `review_facade.go` |
| field | `ReviewFacadeStartResult.Action` | `review_facade.go` |
| field | `ReviewFacadeStartResult.BaseTree` | `review_facade.go` |
| field | `ReviewFacadeStartResult.CandidateTree` | `review_facade.go` |
| field | `ReviewFacadeStartResult.ChangedFiles` | `review_facade.go` |
| field | `ReviewFacadeStartResult.ChangedLines` | `review_facade.go` |
| field | `ReviewFacadeStartResult.CorrectionBudget` | `review_facade.go` |
| field | `ReviewFacadeStartResult.LensesRequired` | `review_facade.go` |
| field | `ReviewFacadeStartResult.LineageID` | `review_facade.go` |
| field | `ReviewFacadeStartResult.Projection` | `review_facade.go` |
| field | `ReviewFacadeStartResult.RiskLevel` | `review_facade.go` |
| field | `ReviewFacadeStartResult.SelectedLenses` | `review_facade.go` |
| field | `ReviewFacadeStartResult.State` | `review_facade.go` |
| field | `ReviewFacadeStartResult.TargetIdentity` | `review_facade.go` |
| field | `ReviewFacadeStartResult.Trace` | `review_facade.go` |
| field | `ReviewNextTransition.Collect` | `review_next_transition.go` |
| field | `ReviewNextTransition.Continuation` | `review_next_transition.go` |
| field | `ReviewNextTransition.CorrectionRequest` | `review_next_transition.go` |
| field | `ReviewNextTransition.Execute` | `review_next_transition.go` |
| field | `ReviewNextTransition.Kind` | `review_next_transition.go` |
| field | `ReviewNextTransition.ReasonCode` | `review_next_transition.go` |
| field | `ReviewNextTransition.UnachievableLensSlots` | `review_next_transition.go` |
| field | `ReviewTransitionArgument.Name` | `review_next_transition.go` |
| field | `ReviewTransitionArgument.Token` | `review_next_transition.go` |
| field | `ReviewTransitionArgument.Value` | `review_next_transition.go` |
| field | `ReviewTransitionBinding.LineageID` | `review_next_transition.go` |
| field | `ReviewTransitionBinding.RepositoryContext` | `review_next_transition.go` |
| field | `ReviewTransitionBinding.RepositoryRoot` | `review_next_transition.go` |
| field | `ReviewTransitionBinding.Revision` | `review_next_transition.go` |
| field | `ReviewTransitionBinding.TargetIdentity` | `review_next_transition.go` |
| field | `ReviewTransitionCollection.Inputs` | `review_next_transition.go` |
| field | `ReviewTransitionExecution.Arguments` | `review_next_transition.go` |
| field | `ReviewTransitionExecution.Artifacts` | `review_next_transition.go` |
| field | `ReviewTransitionExecution.Binding` | `review_next_transition.go` |
| field | `ReviewTransitionExecution.Command` | `review_next_transition.go` |
| field | `ReviewTransitionExecution.Operation` | `review_next_transition.go` |
| field | `ReviewTransitionExecution.Preconditions` | `review_next_transition.go` |
| field | `ReviewTransitionExecution.SelectorArguments` | `review_next_transition.go` |
| field | `ReviewTransitionInput.Arguments` | `review_next_transition.go` |
| field | `ReviewTransitionInput.ArtifactSubject` | `review_next_transition.go` |
| field | `ReviewTransitionInput.BaseTree` | `review_next_transition.go` |
| field | `ReviewTransitionInput.CandidateTree` | `review_next_transition.go` |
| field | `ReviewTransitionInput.CaptureOperation` | `review_next_transition.go` |
| field | `ReviewTransitionInput.ChangedPathManifest` | `review_next_transition.go` |
| field | `ReviewTransitionInput.Name` | `review_next_transition.go` |
| field | `ReviewTransitionInput.Schema` | `review_next_transition.go` |
| field | `ReviewTransitionInput.Submission` | `review_next_transition.go` |
| field | `ReviewTransitionInput.ValidationRequest` | `review_next_transition.go` |
| field | `ReviewTransitionSubmission.ArgumentTokens` | `review_next_transition.go` |
| field | `ReviewTransitionSubmission.OperationToken` | `review_next_transition.go` |
| field | `ReviewTransitionSubmission.Value` | `review_next_transition.go` |
| field | `ReviewTransitionSubmission.Values` | `review_next_transition.go` |
| field | `ReviewTransitionSubmissionValue.AllowedValues` | `review_next_transition.go` |
| field | `ReviewTransitionSubmissionValue.Domain` | `review_next_transition.go` |
| field | `ReviewTransitionSubmissionValue.Maximum` | `review_next_transition.go` |
| field | `ReviewTransitionSubmissionValue.Minimum` | `review_next_transition.go` |
| field | `ReviewTransitionSubmissionValue.Schema` | `review_next_transition.go` |
| field | `ReviewTransitionSubmissionValue.Slot` | `review_next_transition.go` |
| field | `ReviewTransitionSubmissionValue.SubstitutionLocation` | `review_next_transition.go` |
| field | `ReviewUnachievableLensSlot.Lens` | `review_next_transition.go` |
| field | `ReviewUnachievableLensSlot.Reason` | `review_next_transition.go` |
| field | `ReviewUnachievableLensSlot.SubjectHash` | `review_next_transition.go` |
| field | `ReviewUnachievableLensSlot.Withdraw` | `review_next_transition.go` |
| field | `ReviewUnachievableLensWithdraw.Arguments` | `review_next_transition.go` |
| field | `ReviewUnachievableLensWithdraw.Command` | `review_next_transition.go` |
| field | `ReviewUnachievableLensWithdraw.Operation` | `review_next_transition.go` |
| field | `reviewLensSelection.Lenses` | `review_escalation.go` |
| field | `reviewLensSelection.Reason` | `review_escalation.go` |
| func | `facadePayloadHash` | `review_facade.go` |
| func | `facadePolicyBytes` | `review_facade.go` |
| func | `facadeProjection` | `review_facade.go` |
| func | `parseReviewStartLensSelection` | `review_escalation.go` |
| func | `reviewCorrectionPlanSubmission` | `review_next_transition.go` |
| func | `reviewEscalationFromFlags` | `review_escalation.go` |
| func | `reviewIntegrationOperationFlagShape` | `review_operation_contract.go` |
| func | `reviewIntendedUntrackedSelectorTokens` | `review_intended_untracked.go` |
| func | `reviewProviderCaptureRuntime` | `review_provider_runtime.go` |
| func | `reviewRequestContextContent` | `review_request_context.go` |
| func | `reviewRuntimeWithImmutableTransport` | `review_transport_capability.go` |
| func | `reviewStartArguments` | `review_next_transition.go` |
| func | `reviewTargetArguments` | `review_next_transition.go` |
| func | `reviewTransitionArgumentToken` | `review_next_transition.go` |
| func | `reviewTransitionCommandLine` | `review_next_transition.go` |
| func | `reviewTransitionRecoveryAuthorization` | `review_next_transition.go` |
| func | `validReviewCapabilitySHA256` | `review_capabilities.go` |
| func | `validReviewIntegrationGate` | `review_operation_contract.go` |
| func | `validReviewIntegrationLineage` | `review_operation_contract.go` |
| func | `validateCorrectionReleaseContinuation` | `review_operation_contract.go` |
| func | `validateManagedAssetsContinuation` | `review_operation_contract.go` |
| type | `ReviewFacadeStartResult` | `review_facade.go` |
| type | `ReviewNextTransition` | `review_next_transition.go` |
| type | `ReviewRepairDispositionProviderInputs` | `review_repair.go` |
| type | `ReviewTraceOutcome` | `review_facade.go` |
| type | `ReviewTransitionArgument` | `review_next_transition.go` |
| type | `ReviewTransitionBinding` | `review_next_transition.go` |
| type | `ReviewTransitionExecution` | `review_next_transition.go` |
| type | `ReviewTransitionInput` | `review_next_transition.go` |
| type | `ReviewTransitionSubmission` | `review_next_transition.go` |
| type | `reviewIntendedUntrackedScope` | `review_intended_untracked.go` |
| type | `reviewLensSelection` | `review_escalation.go` |
| var | `reviewTargetEvidenceTreePattern` | `review_start_target_evidence.go` |

### 4.3 File names and build tags

No file of the unit has a build constraint; keep every name:

- the refusal baseline keys entries by file (4.5);
- `review_integration_contract_guard_test.go` reads
  `review_facade_new_lineage.go` and requires the body of
  `runReviewFacadeCompactAtomicStart` to contain
  `store.CreateOrReplayAtomicStart(ctx, request)` and not to contain
  `reviewtransaction.AuthoritativeStore(` or
  `reviewtransaction.NewLineageAuthorityStore(`;
- `internal/reviewtransaction/compact_reviewer_capture_test.go` reads
  `review_start_contract.go` and `review_status_contract.go` and forbids the
  substrings `BurnApprovedCompactAuthority(`,
  `IssueApprovedCompactAcknowledgement(`, `burnApproved(`,
  `requireAtomicLineageBurned`, `requireBurnedApproval`,
  `PublishReviewRepositoryContext`, `CompactReviewerResultsDir`,
  `EffectIntents`, `lens-contexts`, `rctx1_` in them.

### 4.4 Names declared by test files

Non-test code must not declare: every name starting with `contractR2`
(`contractR2SHA`, `contractR2Tree`, `contractR2UnrelatedStatus`,
`contractR2CurrentStatus`, `contractR2ErrorText`, `contractR2LowRiskStart`,
`contractR2Git`, `contractR2Repo`, `contractR2TopLevelKeys`),
`mustContractR2JSON`, every `Test…` name, the helpers of the existing tests
around the unit (section 5) and the package-wide list in
`docs/specs/go/cli-r8.md` §4.4. `go vet ./internal/cli` reports any collision.

### 4.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** names no function of these files. The
  ratchet fails on any new function unreachable from `main`, so every function
  of 4.1 must stay reachable from production code; do not add test-only
  helpers to these files.
- **Refusal ratchet** (`TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`).
  Frozen literals that must remain the literal message of an
  `errors.New`/`fmt.Errorf` site in that file, exactly:
  - `review_start_contract.go` (31):

```text
invalid executable-mode risk reason %#v
invalid fallback risk reason %#v
invalid hot-path risk reason %#v
invalid large-change risk reason %#v
invalid negotiated START identity
invalid non-executable-only risk reason %#v
invalid service-token risk reason %#v
invalid shell/process risk reason %#v
low-risk negotiated START cannot select lenses
negotiated START artifact subject %d does not match changed-path manifest
negotiated START artifact subject %d does not match frozen authority
negotiated START candidate context is incomplete
negotiated START cannot expose artifact subjects outside an active reviewing authority
negotiated START change counts cannot be negative
negotiated START changed lines do not match frozen authority
negotiated START changed-path manifest does not match changed_files
negotiated START correction budget is inconsistent
negotiated START repository context does not match the active reviewing authority
negotiated START repository context is invalid
negotiated START requires at least one risk reason
negotiated START requires one provider artifact subject per selected lens
negotiated START response is incomplete
negotiated START risk assessment does not match frozen authority
negotiated START risk reasons are not canonical
negotiated START risk reasons do not match the frozen tier
negotiated START selected lenses require frozen candidate context
negotiated overlay START target identity is incomplete
unsupported negotiated START projection %q
unsupported negotiated START risk %q
unsupported negotiated START risk reason %q
unsupported negotiated START target mode %q
```

  - `review_status_contract.go` (71):

```text
RECOVER transition selectors do not match the selected target
RECOVER transition target kind is unsupported
RECOVER transition workspace-overlay selector is invalid
ambiguous target status is inconsistent
base-diff RECOVER transition lacks exact target selectors
collection transition has an incomplete argument
collection transition has an incomplete input
collection transition is incomplete
compact current-target status requires frozen inputs
corrupted target status is inconsistent
current-changes RECOVER transition invented target selectors
current-target authority version is unsupported
current-target frozen budget is invalid
current-target frozen tier is invalid
current-target status authority is incomplete
execution transition has an incomplete argument
execution transition has an incomplete precondition
execution transition is incomplete
execution transition operation or binding is invalid
execution transition repository context is invalid
fresh staged workspace-overlay target lacks a STOP transition
fresh target START lineage is not canonical
fresh target START projection kind is unsupported
fresh target START transition is not exactly bound
fresh target eligibility does not allow START
fresh target lacks an executable START transition
invalid negotiated review status identity
invalid negotiated review target identity
negotiated VALIDATE transition does not reproduce the selected target
negotiated review status requires exactly one action
negotiated review target identity differs from its current projection
negotiated status capture target differs from the frozen target identity
negotiated status execution target differs from the current target identity
negotiated status validation request copies differ
negotiated status validation request is invalid
negotiated transition changed its normalized selector
negotiated transition omitted its normalized selector
non-reviewer collection transition contains frozen reviewer context
only provider recovery eligibility may contain a binding or disposition
only recover status may carry a recovery disposition
recover status requires the recovery disposition recovery accepts
recovery eligibility lacks a current native binding
restart projection contains an invalid Git tree
restart projection contains an invalid content identity
restart projection is incomplete
restart projection kind is invalid
restart projection path %q is not repository-relative
restart projection paths are not canonical
review action eligibility does not classify every managed action
review action eligibility has an invalid allowed action
review action eligibility has overlapping or invalid actions
review action eligibility is incomplete
review capture transition frozen subject or candidate context is invalid
review capture transition lacks an exact repository and authority binding
review next transition requires a reason code
review recover transition binding is invalid
review recover transition disposition is invalid
review recover transition selectors are invalid
review transition repeats an argument
review validate transition selectors are invalid
staged workspace-overlay RECOVER transition lacks exact target selectors
stop transition contains routing data
targeted validation transition lacks its provider-owned request
targeted validation transition request is invalid
unrelated target status is inconsistent
unsupported review next transition kind
unsupported review status recovery disposition
unsupported review status replayability
unsupported target applicability
workspace-overlay RECOVER transition has incompatible target selectors
workspace-overlay RECOVER transition invented a staged selector
```

  - no frozen entries for the other five files.

  By-design markers today (`// refusal:by-design <class>: <reason>`, same
  line or the line above): `review_status_contract.go` 75 (all
  `world-action`), `review_start_contract.go` 12 (all `world-action`),
  `review_start_preflight.go` 2 (`operator-knowledge`: the repeated-option
  and empty `--request-context` refusals), none elsewhere. Every other literal
  refusal of the unit names an `lsh` command or wraps with `%w`. The unit
  assigns no field-carried refusal literal (package ceiling 70).
- **Named review continuations** (`review_named_continuation_test.go`): a
  string literal containing `lsh review <verb>` must name a dispatched verb,
  and every `--flag` after it on that line must be one the verb's `--help`
  lists. The unit's literals name the status verb with `--contract`,
  `--next-transition`, `--escalate-item`, `--escalate-reason`, `--lenses`,
  `--lenses-reason`, `--cwd`.
- **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**: no
  literal `--agent <compiled agent id>`. **`TestSourceStringsHaveNoRetiredWorkflowText`**:
  no literal matching the retired-workflow pattern. Both skip `_test.go`.
- **`TestEveryDocumentedSchemaIdentityIsImplemented`**: the identities quoted
  in `docs/review-integration.md` are review-acknowledged, assessment,
  bound-selection, consent v3 and integration v1/v2 and review-run; none is
  carried only by this unit.
- `internal/gofmtcheck` requires gofmt-clean files.

## 5. Tests

Existing tests around the unit: `review_status_contract_test.go`,
`review_status_version_boundaries_test.go`, `review_status_timing_test.go`,
`review_status_lineage_test.go`, `review_status_cwd_test.go`,
`review_status_rdd_mode_test.go`, `review_status_baseref_untracked_test.go`,
`review_status_selectorless_untracked_schema_test.go`,
`review_status_start_convergence_test.go`, `review_start_contract_test.go`,
`review_start_preflight_test.go`, `review_start_status_continuation_test.go`,
`review_start_transition_test.go`, `review_start_context_test.go`,
`review_start_evidence_test.go`, `review_start_target_evidence_test.go`,
`review_start_empty_candidate_test.go`, `review_start_oversized_candidate_test.go`,
`review_start_nested_worktree_test.go`, `review_start_runtime_identity_test.go`,
`review_start_direct_route_refusal_test.go`,
`review_start_excluded_untracked_reentry_test.go`,
`review_atomic_start_integration_test.go`, `review_next_transition_test.go`,
`review_integration_contract_guard_test.go`, and the source scans of 4.5.

Added: `internal/cli/cli_r2_contract_test.go` (14 tests,
`TestContractR2…`): schema identities and their published files; the STATUS
builder with exact JSON; action eligibility for every native shape and its
`Validate` refusals; a table of 61 STATUS `Validate` cases; next transition
and submission refusals; the transition helpers; START `Validate` with exact
JSON; risk level, risk reason, lens and budget rules; the frozen-assessment
rules and START projection; phase timings (env, flags, writer); the START
options preflight; the lineage derivation in a temporary repository; and one
real negotiated STATUS run that emits v9 and leaves the worktree unchanged.
All under a temporary `HOME` and temporary Git repositories.

### Not pinned by a test

- The atomic START write (`prepareReviewFacadeCompactAtomicStartFor`,
  `runReviewFacadeCompactAtomicStart`) and the occupied-lineage replay path:
  they need a policy file and a frozen snapshot that only the facade
  assembles; the existing atomic-start integration tests cover them.
- Non-blocking findings for correction-required and escalated authorities
  (needs a populated compact store); only the nil cases are pinned.
- `reviewStatusContinuationAuthority` returning a record (pending approved
  acknowledgement, reviewing recovery successor).
- The fresh-target, capture, recover and validate agreement rules of 2.2 step
  12 in full; their refusal words are frozen by the baseline, and the
  existing next-transition tests exercise them.
- START `Validate` refusals that need a frozen manifest and artifact subjects
  (subject count and matching).

## 6. Defects and oddities (pinned as-is)

1. **STATUS is always v9.** The builder takes a contract argument and
   contains an empty `switch` on it; the schema never varies.
2. **`validateWithCompactAuthority` ignores its argument** and is plain
   `Validate`.
3. **START `resumed` is dead.** `Validate` names `resumed` among the actions
   that require a v4 next transition, but refuses `resumed` as an action.
4. **The unapplied-options message names three of five options**
   (`--request-context`, `--escalate-item`, `--escalate-reason`) although
   `--lenses` and `--lenses-reason` also trigger it.
5. **`validReviewGitTree` accepts 64-character trees** in any context,
   including SHA-1 repositories.
6. **Duplicate projection paths are canonical**: the sort check is
   non-strict.
7. **A single-dash `-phase-timings` is ignored** by the timing scan, though
   the flag package would accept it.
8. **`ReviewActionEligibility` for a fresh target in disabled mode** reports
   `forbidden_unrelated_target` on every forbidden action, never the disabled
   reason.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_atomic_start_integration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_integration_contract_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_next_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_direct_route_refusal_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_empty_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_evidence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_excluded_untracked_reentry_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_nested_worktree_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_oversized_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_preflight_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_runtime_identity_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_status_continuation_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_target_evidence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_baseref_untracked_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_cwd_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_lineage_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_rdd_mode_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_selectorless_untracked_schema_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_start_convergence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_timing_test.go` | deleted; rewritten as `internal/cli/review_status_phase_timings_test.go` (`tests-k24.md`) |
| `internal/cli/review_status_version_boundaries_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/compact_reviewer_capture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
