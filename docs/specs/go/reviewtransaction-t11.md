# Package `internal/reviewtransaction`, unit T11 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (both `package reviewtransaction`, no build tags):
`target_status.go`, `target_status_projection.go`. The rest of the package is
not part of the unit; section 6 lists what it, `internal/cli` and the tests
rely on. See `docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

Target status answers one question for the review status command: given the
target the caller selected (current changes, a base diff, an overlay, …) and
the compact review authority stored for the repository, which lineage (if
any) governs that live target, and what is the single next step? It only
reads Git objects and authority bytes; it never writes.

| Part | What it does |
|---|---|
| Assessment | snapshots the selected target, loads the compact authority candidates, classifies each against the live snapshot, and returns one `TargetStatusResult` |
| Decision projection | turns a result into the executable selector (and, for recovery, the recovery selector) an adapter renders |
| Selectorless correction discovery | for a plain workspace current-changes request with no lineage, finds a lineage whose committed correction is now in HEAD's history |
| Committed range base | resolves the merge-base commit a selectorless committed-range review starts from |

Dependencies on other packages: standard library only (`context`, `errors`,
`fmt`, `os`, `sort`, `strconv`, `strings`, `time`). Git is run through the
package's `runGit`/`resolveCommit`. Everything else comes from other files of
this package (section 6.2).

## 2. API

### 2.1 Enumerations

```go
type TargetApplicability string
const (
	TargetApplicabilityCurrent   TargetApplicability = "current_target"
	TargetApplicabilityUnrelated TargetApplicability = "unrelated"
	TargetApplicabilityAmbiguous TargetApplicability = "ambiguous"
	TargetApplicabilityCorrupted TargetApplicability = "corrupted"
)

type TargetStatusAction string
const (
	TargetStatusActionStart           TargetStatusAction = "start"
	TargetStatusActionValidate        TargetStatusAction = "validate"
	TargetStatusActionRecover         TargetStatusAction = "recover"
	TargetStatusActionMaintainer      TargetStatusAction = "maintainer_action"
	TargetStatusActionSelectLineage   TargetStatusAction = "select_lineage"
	TargetStatusActionRepairAuthority TargetStatusAction = "repair_authority"
	TargetStatusActionStop            TargetStatusAction = "stop"
	TargetStatusActionCollect         TargetStatusAction = "collect"   // envelope-only
	TargetStatusActionExecute         TargetStatusAction = "execute"   // envelope-only
)

type Replayability string
const (
	ReplayabilityNotReplayable        Replayability = "not_replayable"
	ReplayabilityExactReplaySafe      Replayability = "exact_replay_safe"
	ReplayabilityStatusRequired       Replayability = "status_required"
	ReplayabilityManualActionRequired Replayability = "manual_action_required"
)
```

This unit never produces `validate`, `collect`, `execute` or
`exact_replay_safe`; `internal/cli` uses them in its own envelope (`collect`
and `execute` name a mandated next transition while native status says
`stop`). `maintainer_action` is only produced by the state table of 4.4,
which the assessment reaches for no escalated lineage (section 8).

### 2.2 Types

```go
type TargetStatusRequest struct {
	Target    Target
	LineageID string
	PrePR     *PrePRRequest
}
```

No JSON tags; not serialized.

`TargetProjectionStatus` (JSON, field order as listed, no `omitempty`):

| Field | JSON | Type |
|---|---|---|
| `Kind` | `kind` | `TargetKind` |
| `Projection` | `projection` | `Projection` |
| `BaseTree` | `base_tree` | `string` |
| `InitialReviewTree` | `initial_review_tree` | `string` |
| `CurrentCandidateTree` | `current_candidate_tree` | `string` |
| `PathsDigest` | `paths_digest` | `string` |
| `Paths` | `paths` | `[]string` |
| `IntendedUntracked` | `intended_untracked` | `[]string` |
| `IntendedUntrackedProof` | `intended_untracked_proof` | `string` |
| `InitialSnapshotIdentity` | `initial_snapshot_identity` | `string` |
| `CurrentSnapshotIdentity` | `current_snapshot_identity` | `string` |

```go
type TargetStatusDecision struct {
	CandidateRelation                  TargetApplicability
	SemanticTransition                 TargetStatusAction
	TargetIdentity                     string
	Selector                           Target
	RecoverySelector                   *Target
	SelectorFreeAccountingOnlyRecovery bool
	FrozenReviewing                    bool
}
```

No JSON tags; the CLI reads it by field.

`TargetStatusResult` (JSON, field order as listed):

| Field | JSON | Type |
|---|---|---|
| `Applicability` | `applicability` | `TargetApplicability` |
| `AuthorityVersion` | `authority_version,omitempty` | `AuthorityVersion` |
| `LineageID` | `lineage_id,omitempty` | `string` |
| `State` | `state,omitempty` | `State` |
| `Generation` | `generation,omitempty` | `int` |
| `Revision` | `revision,omitempty` | `string` |
| `Action` | `action` | `TargetStatusAction` |
| `ActionDisposition` | `action_disposition,omitempty` | `RecoveryDisposition` |
| `Replayability` | `replayability` | `Replayability` |
| `OriginalChangedLines` | `original_changed_lines,omitempty` | `int` |
| `Tier` | `tier,omitempty` | `RiskLevel` |
| `CorrectionBudget` | `correction_budget,omitempty` | `int` |
| `CorrectionBudgetPolicy` | `correction_budget_policy,omitempty` | `string` |
| `SelectedLenses` | `selected_lenses,omitempty` | `[]string` |
| `TargetIdentity` | `target_identity` | `string` |
| `AuthorityTargetIdentity` | `authority_target_identity,omitempty` | `string` |
| `Projection` | `projection` | `TargetProjectionStatus` |
| `CandidateLineageIDs` | `candidate_lineage_ids` | `[]string` |
| `Escalation` | `escalation,omitempty` | `*CompactEscalationEvidence` |
| `Decision` | `-` | `TargetStatusDecision` |

plus four unexported fields, in this order: `authorityTargetKind TargetKind`,
`authorityProjection Projection`, `selectorFreeAccountingOnlyRecovery bool`,
`frozenReviewing bool`. Tests set them by name and compare whole results with
`reflect.DeepEqual`, so the set of fields (exported and unexported) must stay
exactly this.

### 2.3 Functions

```go
func AssessTargetStatus(ctx context.Context, repo string, request TargetStatusRequest) (TargetStatusResult, error)
func AssessTargetStatusWithSnapshot(ctx context.Context, repo string, request TargetStatusRequest) (TargetStatusResult, Snapshot, error)
func ResolveCommittedRangeBase(ctx context.Context, repo string) (string, error)
```

`AssessTargetStatus` is `AssessTargetStatusWithSnapshot` without the snapshot.

## 3. Formats

`TargetStatusResult` is marshalled with `encoding/json` defaults (CLI
envelopes embed it). There is no schema id or version. Empty slices that are
not `omitempty` marshal as `[]` and nil ones as `null`; the assessment always
sets `candidate_lineage_ids` to a non-nil list, while `paths` and
`intended_untracked` follow the snapshot (nil stays `null`, see 4.5).

Zero value:

```json
{"applicability":"","action":"","replayability":"","target_identity":"","projection":{"kind":"","projection":"","base_tree":"","initial_review_tree":"","current_candidate_tree":"","paths_digest":"","paths":null,"intended_untracked":null,"intended_untracked_proof":"","initial_snapshot_identity":"","current_snapshot_identity":""},"candidate_lineage_ids":null}
```

Every field set (an escalated recovery; the unexported fields and `Decision`
never appear):

```json
{"applicability":"current_target","authority_version":"compact-v2","lineage_id":"lineage-one","state":"escalated","generation":2,"revision":"sha256:1111111111111111111111111111111111111111111111111111111111111111","action":"recover","action_disposition":"escalated","replayability":"manual_action_required","original_changed_lines":12,"tier":"high","correction_budget":3,"correction_budget_policy":"floor","selected_lenses":["risk"],"target_identity":"sha256:2222222222222222222222222222222222222222222222222222222222222222","authority_target_identity":"sha256:3333333333333333333333333333333333333333333333333333333333333333","projection":{"kind":"base-diff","projection":"staged","base_tree":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","initial_review_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","current_candidate_tree":"cccccccccccccccccccccccccccccccccccccccc","paths_digest":"sha256:4444444444444444444444444444444444444444444444444444444444444444","paths":["a.go"],"intended_untracked":[],"intended_untracked_proof":"sha256:5555555555555555555555555555555555555555555555555555555555555555","initial_snapshot_identity":"sha256:6666666666666666666666666666666666666666666666666666666666666666","current_snapshot_identity":"sha256:7777777777777777777777777777777777777777777777777777777777777777"},"candidate_lineage_ids":[],"escalation":{"cause":"correction_budget_exceeded","finding_ids":["f1"]}}
```

An empty non-nil `SelectedLenses` is omitted like a nil one.

Real example: a repository with two commits and an uncommitted edit to
`file.txt`, no authority, request current changes / workspace / intended
untracked `[]` (the test fixes author and committer dates):

```json
{"applicability":"unrelated","action":"start","replayability":"not_replayable","target_identity":"sha256:f4f357c436d25de65c948c7797e120bc3954982ecb580d43f184f1ed4bd091d7","projection":{"kind":"current-changes","projection":"","base_tree":"d6f43dd018844278d72eb4b94da6c0dca40beed5","initial_review_tree":"fa3a275a783efc226f096c1afda259c51ad95a32","current_candidate_tree":"fa3a275a783efc226f096c1afda259c51ad95a32","paths_digest":"sha256:d07bd08e032665d1e0bcc3aac82a3c2d87aa14698167f53fa5c6ca7a8341bddd","paths":["file.txt"],"intended_untracked":null,"intended_untracked_proof":"sha256:63119e0b2e8c06e61236f0804662d1a80eb6ce93641c3db522d8284f66504086","initial_snapshot_identity":"sha256:f4f357c436d25de65c948c7797e120bc3954982ecb580d43f184f1ed4bd091d7","current_snapshot_identity":"sha256:f4f357c436d25de65c948c7797e120bc3954982ecb580d43f184f1ed4bd091d7"},"candidate_lineage_ids":[]}
```

Its decision is `{unrelated, start, <identity>, Selector{current-changes, workspace, IntendedUntracked: []}}`
(note `"projection":""` in the stored snapshot but `workspace` in the
selector, and `intended_untracked:null` although the request said `[]`).

`CompactEscalationEvidence` (defined elsewhere) marshals as
`{"cause":"correction_budget_exceeded","finding_ids":["f1"]}`.

## 4. Behavior

### 4.1 `AssessTargetStatusWithSnapshot`

1. A non-empty `LineageID` is trimmed and must be a lineage ID; otherwise the
   error `lineage_id must be a canonical lowercase kebab-case identifier of at
   most 128 bytes` is returned with zero values. (A lineage of only spaces
   becomes `""` after trimming and is not checked again.)
2. The live snapshot is `SnapshotBuilder{Repo: repo}.BuildStoredSnapshot(ctx, request.Target)`;
   its error is returned as is (for example a current-changes target with a
   nil intended-untracked list is refused there).
3. **Selectorless correction** (4.6) runs only when the lineage is empty,
   the kind is `current-changes` and `Target.Projection` is literally
   `workspace` (an empty projection does not qualify). Its error is returned
   as is. With one candidate, the live snapshot is replaced by that
   candidate's snapshot and the lineage is set to its lineage. With two or
   more, the result is returned at once: `ambiguous`, `select_lineage`,
   `status_required`, target identity and projection of the (original) live
   snapshot, candidate lineage IDs in the order returned, projected through
   4.7 but *without* the base-ref binding of 4.8.
4. The snapshot is assessed (4.2). On success the result goes through 4.7
   then 4.8 (`request.Target`, `request.PrePR`). On error the (possibly
   partial) result and the error are returned.
5. The returned snapshot is the live one used (after step 3), even on error.

### 4.2 Assessing one snapshot

The base result has the live identity as `TargetIdentity`, the projection of
the live snapshot (4.5), and an empty non-nil candidate list.

**Loading.** The authority view (4.3) is loaded; on error, see
`targetStatusFailure` (4.4): operational failures are returned with a zero
result, any other failure gives the corrupted result with a nil error.

**Classifying.** For each loaded lineage (only the requested one when a
lineage was given), with `state` its compact state; the first rule that
claims it wins and puts it in *candidates*:

| # | Applies when | Effect |
|---|---|---|
| 0 | no lineage requested, and either (the state is a rejected targeted-validator terminal for a changed target — see below — and the escalated original target does not match) or (`compactHistoricalFailedValidator(state)` and `compactEscalatedRecoveryTargetChanged(state.CurrentSnapshot, live)`) | skipped entirely (not even a stale listing) |
| 1 | lineage requested, request kind `current-changes` or `base-diff`, request projection not `staged`, and the live target does not match the validated snapshot with the current candidate required (4.5) | the explicit reviewing check below; when eligible: candidate marked frozen-reviewing, with pending-slots flag, and when no slots are pending the drift flag; claimed. Not eligible: fall through. Error → `targetStatusFailure` |
| 2 | state `invalidated`, initial snapshot and live both `base-workspace-overlay` + `staged`, same base tree, live identity differs from the current identity, and (live matches the validated snapshot without the current candidate, or `compactRecoveryAddsGenesisPath`) | recovery, disposition `invalidated` |
| 3 | state `correction_required` and `compactCorrectionRequiredStagedScopeRecovery` reports eligible | recovery, disposition `scope_changed`. Error → `targetStatusFailure` |
| 4a | state `escalated` and the original target matches (below) and not `compactAccountingOnlyEscalation` | claimed (plain) |
| 4b | state `escalated` and `compactEscalatedRecoveryTargetChanged(state.CurrentSnapshot, live)` | recovery, disposition `escalated` |
| 4c | state `escalated` and `compactStartDeliveryScopeMatches(state, state with InitialSnapshot = live)` | claimed; when the escalation is accounting-only, recovery `escalated` with the selector-free flag |
| 5 | state `correction_required` (rule 3 did not claim): `classifyCompactCorrectionTarget(ctx, repo, state, state with InitialSnapshot = live, true)` | `resume`/`blocked` → claimed; `recover` → recovery with disposition `compactCorrectionRecoveryDisposition(state, live)`; other claims fall through. Error → `targetStatusFailure` |
| 6 | any other state and the live target matches the validated snapshot with the current candidate required | claimed |
| 7 | not claimed, no lineage requested, state `approved` or `escalated`, and the terminal-history projection (below) is *scope changed* | added to the stale *scope-changed* list |

*Original target matches* (escalated only): the delivery scope of the state
with its initial snapshot replaced by live matches
(`compactStartDeliveryScopeMatches`) and the initial candidate tree equals the
live candidate tree.

*Rejected targeted-validator terminal for a changed target*: the escalated
recovery target changed; the admitted targeted validation request can be
rebuilt at the capture revision (`RebuildAdmittedTargetedValidationRequest`);
an admitted `targeted_validator` role result exists for that revision,
correction target identity and request hash; and it decodes with outcome
`failed`.

*Explicit reviewing check* (`explicitReviewingCompactCandidate`, returns
eligible, pending, error): not eligible when the candidate has no record, the
state is not `reviewing` or has no selected lenses, or the lineage is
superseded (`CompactLineageSuperseded`; its error returned). Pending is true
when some selected lens (by order) has no admitted, non-accounting-only lens
result at the capture revision, the initial identity, that order and lens.
The frozen candidate context must load (`FrozenCandidateContext`) and an
artifact subject must build for every selected lens (`NewArtifactSubject`);
their errors are returned. Then eligible.

*Drift* (`frozenReviewingCandidateDrifted`): rebuild the initial snapshot's
selector (kind, projection, intended copy; base ref = initial base tree for
`base-diff` and overlay) with `SnapshotBuilder.Build`; drifted when that
fails or the candidate tree differs from the initial one.

*Terminal-history projection* (`projectCompactTerminalHistory`): when the
live base tree equals the state's current candidate tree, *unrelated* if the
live paths are empty or disjoint from the correction-scope paths, else
*scope changed*. Otherwise the target relation of the current snapshot and
live (`classifyCompactTargetRelation`, empty evidence): any kind other than
unsafe → *scope changed*; unsafe with live paths whose path relation is
neither disjoint nor invalid → *scope changed*; else *unrelated*.

**Deciding.** After the loop:

1. No candidates, a lineage was requested, and that lineage is not in the
   view at all → the whole assessment is redone without the lineage (one
   recursion) and its answer returned.
2. (An approved-scope-recovery path exists for exactly one candidate but its
   list is never filled; it has no effect.)
3. Candidates are sorted by lineage, then version; stale ones by lineage.
4. No candidates: `CompactTargetConsumed(ctx, repo, live identity)`; its error
   is returned with a zero result (not routed through `targetStatusFailure`);
   when consumed → `unrelated`, `stop`, `not_replayable`.
5. No candidates and two or more stale lineages → the start shape of step 6,
   with the stale lineage IDs appended to the candidate list.
6. No candidates (zero or one stale lineage; the single stale lineage is not
   listed) → `unrelated`, `start`, `not_replayable`; but `stop` +
   `manual_action_required` when the live target is
   `base-workspace-overlay` + `staged`, or `base-diff` with no paths.
7. One candidate → 4.4.
8. Several → `ambiguous`, `select_lineage`, `status_required`, all candidate
   lineages listed in sorted order.

### 4.3 Loading the authority view

`loadTargetStatusAuthorityView` wraps every loader error as
`load compact target status authority: %w`.

1. `DiscoverCompactStores(ctx, repo)` (error returned). Two stores for the
   same lineage → `multiple compact authority locations for lineage %q`.
2. **No lineage requested**: every store is loaded; an operational failure
   (`IsCompactAuthorityOperationalFailure`) is returned; any other load error
   quarantines that store silently. The selected stores are the leaves of the
   healthy records (`compactAuthorityLeaves`).
3. **Lineage requested and present**: walk the recovery ancestry from that
   store. Revisiting a lineage → `invalid compact authority graph: recovery
   cycle`. A load error that is a prior-schema failure
   (`CompactSemanticStateError` with `OutdatedIdentity`) marks that lineage
   prior-schema and continues with its `PriorSchemaPredecessorLineageID` (stop
   when empty); any other load error is returned. A record without
   `Recovery` ends the walk. A predecessor with no store → `invalid compact
   authority graph: dangling predecessor for %q`. Then
   `compactAuthorityGraphViolations` of the loaded records, dropping for each
   lineage the one violation whose message is exactly `dangling predecessor
   for "<lineage>"` when its recovery predecessor is prior-schema. Then
   `compactAuthorityBlockingCause(records, violations, lineage)`; a cause
   gives one of the two messages below (the cause is wrapped). Finally, when
   the requested lineage itself is prior-schema, the view is empty. Only the
   requested store is selected.
4. **Lineage requested but absent**: nothing selected (empty view).
5. Each selected store is re-read until stable (below); its error is
   returned. The view maps lineage → candidate (version `compact-v2`, a copy
   of the record).

Blocking-cause messages (`%q` lineage IDs, `%w` cause):

```text
compact authority lineage %q cannot govern: %w. Every other lineage is unaffected; see this entry's own diagnosis and sanctioned exits with `lsh review inspect-authority`
compact authority lineage %q cannot govern because the entry %q it recovers from carries: %w. Every lineage that does not recover through %q is unaffected; see that entry's own diagnosis and sanctioned exits with `lsh review inspect-authority`
```

The first is used when the carrier is the requested lineage, the second
otherwise (arguments: requested, carrier, cause, carrier).

**Stable read** (`loadStableCompactTargetStatusCandidate`): up to
`targetStatusCompactAuthorityReadAttempts` (3) attempts. Each attempt checks
`ctx.Err()` (returned), calls
`targetStatusCompactAuthorityReadHook(lineage, "after-state", attempt)`
(attempt counted from 0), and reloads the store (error returned). When the
revision and the state (`compactStateEqual`) equal the previous read the
candidate is returned; otherwise the new read becomes the reference. After
three unstable attempts:
`review transaction changed concurrently: compact target status authority %q did not stabilize after 3 reads`
(wraps `ErrConcurrentUpdate`). With no concurrent writer, the first attempt
succeeds.

### 4.4 Result for one candidate

`targetStatusForCandidate(result, candidate)`:

- Copies: applicability `current_target`, authority version, lineage, state,
  generation, record revision, `AuthorityTargetIdentity` = current snapshot
  identity, `authorityTargetKind`/`authorityProjection` = initial snapshot
  kind/projection, original changed lines, tier (risk level), correction
  budget and policy, a copy of selected lenses (non-nil).
- Frozen reviewing: target identity and projection come from the initial
  snapshot (4.5) and the frozen flag is set.
- The projection then takes the initial review tree and initial identity of
  the state (`targetProjectionFromCompact`).
- `Escalation` = `state.EscalationEvidence()` when the state is `escalated`.

Action, first match:

| Condition | Action, replayability, disposition |
|---|---|
| frozen reviewing, no pending slots, drifted | `stop`, `manual_action_required`, — |
| recovery candidate | `recover`, `manual_action_required`, its disposition (and the selector-free flag is copied) |
| state `escalated` | `stop`, `manual_action_required` |
| state `correction_required` and its attempt consumed | `stop`, `manual_action_required` |
| otherwise | the state table below |

State table (`targetStatusAction(state)`):

| State | Action, replayability, disposition |
|---|---|
| `reviewing`, `correction_required`, `validating`, `approved` | `stop`, `manual_action_required`, — |
| `invalidated` | `recover`, `manual_action_required`, `invalidated` |
| `escalated` | `maintainer_action`, `manual_action_required`, — |
| anything else | `stop`, `manual_action_required`, — |

`corruptedTargetStatus(result)` keeps everything and sets `corrupted`,
`repair_authority`, `manual_action_required`.
`targetStatusFailure(base, err)`: operational failure → `(zero result, err)`;
otherwise → `(corruptedTargetStatus(base), nil)`. `context.Canceled`,
`context.DeadlineExceeded` and `ErrConcurrentUpdate` count as operational.

### 4.5 Projections and live matching

`targetProjectionFromSnapshot(s)`: kind, projection, base tree; initial and
current candidate tree both = `s.CandidateTree`; paths digest; copies of
paths and intended untracked (nil stays nil, empty becomes nil too because
the copy appends to a nil slice); proof; initial and current identity both =
`s.Identity`. `targetProjectionFromCompact(state, p)` replaces the initial
review tree and initial identity with the state's initial snapshot values.

`compactLiveTargetMatchesValidatedSnapshot(state, live, requireCurrent)` is
true when all hold: projections compatible and kinds compatible
(`compactTargetProjectionsCompatible`, `compactStartTargetKindsCompatible`
between initial and live); same base tree as the initial snapshot; when
`requireCurrent`, live candidate tree equals the current candidate tree; the
live paths are inside the correction scope (`correctionScopeRefused` false);
when not `requireCurrent`, the intended-untracked list and its proof equal
the initial ones; and the live snapshot has no ledger IDs.
`compactLiveTargetMatchesSnapshot(ctx, repo, …)` adds that the live snapshot
passes `ValidateEvidence`.

### 4.6 Selectorless committed corrections

`selectorlessCommittedBaseDiffCorrections(ctx, repo)` (status phase
"predecessor consumption ancestry" is timed around it):

1. `DiscoverCompactStores` (error returned).
2. Ancestors (below; error returned).
3. For each store: a load error is returned when operational, else skipped.
   `RebuildCommittedBaseDiffCorrectionCandidate(ctx, repo, state)`: errors
   that are operational or `IsCorrectionBudgetExceeded` are returned, others
   skip the store — this happens for every store, before any filtering.
   The matched predecessor tree (below) must be non-empty. The paths changed
   between that tree and the rebuilt candidate tree (`changedPaths`; error
   returned) must intersect the state's current snapshot paths. Its recency
   is the modification time of the store's state file (zero when `stat`
   fails).
4. None → `nil, nil`. Otherwise only the bindings with the newest
   modification time are kept, sorted by lineage.

`selectorlessCommittedBaseDiffMatchedPredecessor(ancestors, state)`: walk
the ancestors in order; return the tree of the first one equal to the
state's current candidate tree; stop (return `""`) at the first one equal to
the initial base tree. The candidate check comes first, so an ancestor whose
tree is both returns it.

`selectorlessCommittedBaseDiffHasParentCommit`: `git rev-list --max-count=1
--skip=1 HEAD`; true when the output is non-blank; Git errors returned.

`selectorlessCommittedBaseDiffAncestors`: no parent (a root commit) → `nil,
nil`; otherwise `git log --first-parent --format=%H %T -n 64 HEAD~1`, one
`{commit, tree}` per line, nearest first (HEAD itself excluded); empty output
→ `nil, nil`; a line without exactly two fields → `unexpected HEAD ancestry
log line %q`; Git errors (including "not a repository") returned.
`acknowledged_predecessor.go` reuses this function and the ancestor type.

### 4.7 Decision projection (`projectTargetStatusDecision`)

The selector is built from the result's projection: kind, projection
(`workspace` when empty), a non-nil copy of intended untracked, and base ref =
projection base tree for `base-diff` and `base-workspace-overlay` (none for
other kinds). The decision carries applicability, action, target identity,
selector and the frozen flag.

Recovery selector, only when the action is `recover`:

1. Selector-free flag set → `SelectorFreeAccountingOnlyRecovery = true`, no
   recovery selector.
2. Authority kind (default `current-changes`) and projection (default
   `workspace`). Representable when: kinds equal; or *staged scope recovery*
   — disposition `scope_changed`, state `approved` or `correction_required`,
   authority `base-diff`, selector overlay + `staged`, or disposition
   `escalated`, authority `base-diff`, selector overlay + `staged`; or
   *approved rebased recovery* — disposition `scope_changed`, state
   `approved`, selector `base-diff`. Not representable → no recovery selector.
3. The recovery selector is a copy of the selector. Staged scope recovery, or
   disposition `invalidated` with selector overlay + `staged`, forces
   projection `staged`. Otherwise, when authority and selector projections
   differ, only approved rebased recovery or disposition `escalated` keep it
   (with the selector's projection); any other case → no recovery selector.

Pinned rows (selector projection `""`, base tree `a…a`, intended `[u.txt]`):

| Selector kind / projection | Authority kind / projection | State, disposition | Recovery selector |
|---|---|---|---|
| current / workspace | current / workspace | —, invalidated | same as selector |
| base-diff / workspace | current / — | correction_required, scope_changed | none |
| base-diff / workspace | current / — or staged | approved, scope_changed | same as selector |
| overlay / staged | base-diff | correction_required, scope_changed | overlay / staged |
| overlay / staged | base-diff | escalated, scope_changed | none |
| overlay / staged | base-diff | escalated, escalated | overlay / staged |
| overlay / staged | overlay | —, invalidated | overlay / staged |
| current / workspace | current / staged | —, invalidated | none |
| current / workspace | current / staged | —, escalated | current / workspace |

### 4.8 Base-ref binding (`bindTargetStatusDecisionBaseRef`)

The base ref is the trimmed request base ref, or — when `PrePR` and its
`Boundary` are non-nil — the trimmed boundary selector (even when that is
blank). Blank → result unchanged. Otherwise it replaces `BaseRef` of the
selector and of the recovery selector when their kind is `base-diff` or
`base-workspace-overlay`; other kinds keep their base ref.

### 4.9 `ResolveCommittedRangeBase`

Timed as status phase "implicit base range derivation".

1. **Upstream**: `git rev-parse --abbrev-ref --symbolic-full-name @{upstream}`;
   when it names a ref, HEAD resolves, `merge-base --all HEAD <upstream>`
   yields exactly one commit, that commit is not HEAD, and
   `rev-list --count <base>..HEAD` is a positive integer → return it. Any
   other outcome (no upstream, Git error, several bases, level, empty range)
   falls through silently.
2. `git symbolic-ref --quiet refs/remotes/origin/HEAD`; a Git error (absent,
   or a non-symbolic ref) is returned as is; blank output → `refs/remotes/
   origin/HEAD does not resolve to a remote branch`.
3. HEAD resolves (error returned); `merge-base --all HEAD <ref>` (error
   returned); not exactly one → `remote default branch history has %d merge
   bases`; equal to HEAD → `HEAD is the remote default branch merge-base`;
   `rev-list --count` error returned; not a positive integer → `committed
   range between the merge-base and HEAD is empty`.
4. When the ref starts with `refs/remotes/origin/`, narrow with the default
   branch name `<name>`: for every other remote (lines of `git remote`, CR
   trimmed, `origin` and blanks skipped), its `refs/remotes/<remote>/<name>`
   tip is eligible when it resolves, is neither the base nor HEAD, the base
   is its ancestor and it is an ancestor of HEAD. No tip → base; one → that
   tip; several → the single result of `merge-base --independent <tips…>`
   if there is exactly one, else base. A failing `git remote` keeps the base.

## 5. Package variables and constants

```go
var targetStatusCompactAuthorityReadHook = func(lineage string, point string, attempt int) {}
const targetStatusCompactAuthorityReadAttempts = 3
const selectorlessCommittedBaseDiffAncestorLimit = 64
```

Tests reassign the hook (and restore it) to inject writes between reads; the
only point name used is `after-state`. It must stay a package-level variable
of exactly this function type.

## 6. Seam

Lists built mechanically by type-checking the package (all files, tests
included) and recording every cross-file use of a unit identifier, and the
reverse.

### 6.1 Identifiers the unit defines and others use

Used by `internal/cli` (production and tests): `AssessTargetStatus`,
`AssessTargetStatusWithSnapshot`, `ResolveCommittedRangeBase`,
`TargetProjectionStatus`, `TargetStatusDecision`, `TargetStatusRequest`,
`TargetStatusResult`, `TargetApplicability` and its four constants,
`TargetStatusAction` with `start`, `validate`, `recover`, `select_lineage`,
`repair_authority`, `stop`, `collect`, `execute`, and `Replayability` with
its four constants. Every exported field of the result and decision is read
by the CLI.

Used by non-test files of the package:

| Identifier | Shape | Used in |
|---|---|---|
| `compactLiveTargetMatchesValidatedSnapshot` | `func(state CompactState, live Snapshot, requireCurrentCandidate bool) bool` | `compact_store.go` |
| `selectorlessCommittedBaseDiffAncestor` | struct, fields `commit`, `tree string` | `acknowledged_predecessor.go` |
| `selectorlessCommittedBaseDiffAncestors` | `func(ctx context.Context, repo string) ([]selectorlessCommittedBaseDiffAncestor, error)` | `acknowledged_predecessor.go` |

Used by test files (names and shapes must stay):

| Identifier | Shape |
|---|---|
| `assessTargetStatusSnapshot` | `func(ctx context.Context, repo string, request TargetStatusRequest, live Snapshot) (TargetStatusResult, error)` |
| `compactLiveTargetMatchesSnapshot` | `func(ctx context.Context, repo string, state CompactState, live Snapshot, requireCurrentCandidate bool) bool` |
| `explicitReviewingCompactCandidate` | `func(ctx context.Context, repo string, candidate targetStatusCandidate) (eligible bool, pending bool, err error)` |
| `projectTargetStatusDecision` | `func(TargetStatusResult) TargetStatusResult` |
| `bindTargetStatusDecisionBaseRef` | `func(result TargetStatusResult, requested Target, prePR *PrePRRequest) TargetStatusResult` |
| `targetStatusForCandidate` | `func(TargetStatusResult, targetStatusCandidate) TargetStatusResult` |
| `targetStatusAction` | `func(State) (TargetStatusAction, Replayability, RecoveryDisposition)` |
| `corruptedTargetStatus` | `func(TargetStatusResult) TargetStatusResult` |
| `targetStatusFailure` | `func(base TargetStatusResult, err error) (TargetStatusResult, error)` |
| `targetProjectionFromSnapshot` | `func(Snapshot) TargetProjectionStatus` |
| `targetProjectionFromCompact` | `func(CompactState, TargetProjectionStatus) TargetProjectionStatus` |
| `targetStatusCandidate` | struct with fields, in order: `version AuthorityVersion`, `lineage string`, `compact *CompactRecord`, `correctionRecovery`, `frozenReviewing`, `frozenReviewingPendingSlots`, `frozenReviewingDrifted`, `selectorFreeAccountingOnlyRecovery bool`, `recoveryDisposition RecoveryDisposition` |
| `TargetStatusResult` unexported fields | `authorityTargetKind`, `authorityProjection`, `selectorFreeAccountingOnlyRecovery`, `frozenReviewing` |
| `selectorlessCommittedBaseDiffCorrections` | `func(ctx, repo string) ([]selectorlessCommittedBaseDiffCorrection, error)`; the element struct has fields `lineage string`, `snapshot Snapshot` |
| `selectorlessCommittedBaseDiffHasParentCommit` | `func(ctx, repo string) (bool, error)` |
| `selectorlessCommittedBaseDiffMatchedPredecessor` | `func([]selectorlessCommittedBaseDiffAncestor, CompactState) string` |
| `targetStatusCompactAuthorityReadHook` | package variable, reassigned |
| `targetStatusCompactAuthorityReadAttempts`, `selectorlessCommittedBaseDiffAncestorLimit` | untyped integer constants |

Test files using them: `target_status_test.go`,
`selectorless_committed_correction_binding_test.go`,
`projection_compatibility_test.go`, `compact_scope_recovery_test.go`,
`compact_scoped_walks_test.go`, `compact_terminal_consumption_test.go`,
`rdd_mode_test.go`, `rt_t11_contract_test.go`.

Internal to the unit: `targetStatusAuthorityView`,
`loadTargetStatusAuthorityView`, `loadCompactTargetStatusCandidates`,
`loadStableCompactTargetStatusCandidate`,
`selectorlessCommittedBaseDiffCorrectionBinding`, `narrowCommittedRangeBase`,
`resolveCommittedRangeBaseFromUpstream`, `compactEscalatedOriginalTargetMatches`,
`compactRejectedTargetedValidatorTerminalForChangedTarget`,
`frozenReviewingCandidateDrifted`, `compactTerminalHistoryProjection` and its
two constants, `projectCompactTerminalHistory`,
`classifyCompactCorrectionTargetForStatus`, `compactPriorSchemaLoadFailure`,
`compactPriorSchemaToleratedViolation`. Both files also contain
commented-out code (`compactLocalBaseAdvanceCompatibility`,
`compactPrePRContentCompatible`, finalize-journal and artifact observation
helpers); it is not compiled and need not be reproduced.

### 6.2 Identifiers the unit uses from the rest of the package

Types and constants: `AuthorityVersion`, `AuthorityVersionCompact`,
`CompactEscalationEvidence`, `CompactRecord`, `CompactRoleLens`,
`CompactRoleTargetedValidator`, `CompactSemanticStateError` (fields
`OutdatedIdentity`, `PriorSchemaPredecessorLineageID`), `CompactState`,
`CompactStore` (unexported field `lineageID`), `ErrConcurrentUpdate`,
`PrePRRequest` (`Boundary.Selector`), `Projection`, `ProjectionStaged`,
`ProjectionWorkspace`, `RecoveryDisposition`, `RecoveryEscalated`,
`RecoveryInvalidated`, `RecoveryScopeChanged`, `RiskLevel`, `Snapshot`,
`SnapshotBuilder`, `State`, `StateApproved`, `StateCorrectionRequired`,
`StateEscalated`, `StateInvalidated`, `StateReviewing`, `StateValidating`,
`StatusPhaseImplicitBaseRangeDerivation`,
`StatusPhasePredecessorConsumptionAncestry`, `Target`, `TargetBaseDiff`,
`TargetBaseWorkspaceOverlay`, `TargetCurrentChanges`, `TargetKind`,
`compactCorrectionTargetClaim`, `compactCorrectionTargetBlocked`,
`compactCorrectionTargetRecover`, `compactCorrectionTargetResume`,
`compactPathsDisjoint`, `compactPathsInvalid`, `compactTargetRelationEvidence`,
`compactTargetUnsafe`; and `TargetedValidationRequest` (unit T5) through
`RebuildAdmittedTargetedValidationRequest`.

Functions and methods: `CompactLineageSuperseded`, `CompactTargetConsumed`,
`DiscoverCompactStores`, `IsCompactAuthorityOperationalFailure`,
`IsCorrectionBudgetExceeded`, `NewArtifactSubject`,
`RebuildAdmittedTargetedValidationRequest`,
`RebuildCommittedBaseDiffCorrectionCandidate`, `StartStatusPhase`,
`(CompactState).AdmittedRoleResult`, `.CorrectionAttemptConsumed`,
`.CorrectionScopePaths`, `.EscalationEvidence`,
`.IsAccountingOnlyAdmittedRoleResult`, `(CompactStore).LoadContext`,
`.StatePath`, `(SnapshotBuilder).Build`, `.BuildStoredSnapshot`,
`.FrozenCandidateContext`, `.ValidateEvidence`, `.changedPaths`,
`classifyCompactCorrectionTarget`, `classifyCompactPathSetRelation`,
`classifyCompactTargetRelation`, `compactAccountingOnlyEscalation`,
`compactAuthorityBlockingCause`, `compactAuthorityGraphViolations`,
`compactAuthorityLeaves`, `compactCorrectionRecoveryDisposition`,
`compactCorrectionRequiredStagedScopeRecovery`,
`compactEscalatedRecoveryTargetChanged`, `compactHistoricalFailedValidator`,
`compactRecoveryAddsGenesisPath`, `compactStartDeliveryScopeMatches`,
`compactStartTargetKindsCompatible`, `compactStateEqual`,
`compactTargetProjectionsCompatible`, `correctionScopeRefused`,
`decodeCompactAdmittedTargetedValidatorValue`, `equalStrings`,
`hasStringIntersection`, `resolveCommit`, `runGit`, `validateLineageID`.

### 6.3 File names

Keep `target_status.go` and `target_status_projection.go`: both baselines
(6.5) key entries by file path. No build tags.

### 6.4 Names declared by test files

The package's test files declare the same set of top-level names listed in
section 6.4 of `docs/specs/go/reviewtransaction-t5.md` (one package, one
list), plus every name starting with `contractT5` or `contractT11` and every
`Test…` function. Non-test code must not declare any of them.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`, keyed by file and symbol):
  `target_status.go` `AssessTargetStatus` and `target_status.go`
  `compactLiveTargetMatchesSnapshot` are baselined as unreachable from
  `cmd/lsh` (the CLI calls `AssessTargetStatusWithSnapshot`). Any other
  function of these files that becomes unreachable fails the ratchet.
- **Refusal ratchet** (`internal/cli/refusal_resolution_ratchet_test.go`,
  `.refusal-ratchet-baseline.txt`):
  - frozen in the baseline under `target_status_projection.go`:
    `"invalid compact authority graph: dangling predecessor for %q"` and
    `"invalid compact authority graph: recovery cycle"` — each needs a site
    with exactly that literal in that file (no marker);
  - by-design `world-action` markers today: `multiple compact authority
    locations for lineage %q` (`target_status_projection.go`), and in
    `target_status.go` `unexpected HEAD ancestry log line %q`, `refs/remotes/
    origin/HEAD does not resolve to a remote branch`, `remote default branch
    history has %d merge bases`, `HEAD is the remote default branch
    merge-base`, `committed range between the merge-base and HEAD is empty`;
  - messages with `%w` (the loader wrapper, the blocking-cause messages, the
    stable-read message) are outside the ratchet.
- **Guard-population** (`internal/cli/guard_population_test.go`): no marker
  in these files.
- **`TestCompactReceiptAndGateAPIsAreAbsentFromProductionPackages`**: the
  retired receipt/gate names (for example `deriveBaseAdvanceCompatibility`,
  `GateRequest`, `Receipt`) may appear only inside the existing block
  comments; compiled code must not use them.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Tests

Existing: `target_status_test.go`,
`selectorless_committed_correction_binding_test.go`,
`projection_compatibility_test.go`, `compact_scope_recovery_test.go`,
`compact_scoped_walks_test.go`, `compact_terminal_consumption_test.go`,
`rdd_mode_test.go`, and the `internal/cli` status, next-transition and
facade tests.

Added: `internal/reviewtransaction/rt_t11_contract_test.go` (12 tests,
`TestContractT11…`). It pins every constant value and the two limits; the
result JSON (zero value, every field, omitted empty lenses); both projection
mappings including nil slices and non-aliasing; the state table; the
single-candidate table (11 cases: plain states, consumed correction,
recovery, selector-free escalated recovery, frozen drifted/pending) with
every copied field and the escalation JSON; corruption and failure routing;
the 15-row decision projection table and the empty selector; base-ref
binding (trimmed request, non-base kinds, Pre-PR boundary, blank boundary,
boundary-less Pre-PR); the matched-predecessor walk; ancestry on temporary
repositories (root, chain, non-repository, no authority); the committed range
base on a temporary repository (no refs, upstream, level upstream, level
origin, origin base, narrowing by one tip, dominating tip, tip at HEAD,
detached origin/HEAD, upstream preferred); and the full assessment without
authority (byte-exact result JSON, decision, returned snapshot, ghost lineage,
invalid lineage, empty base diff, Pre-PR selector, refused target).

### Not pinned by a test

- Classification against real compact authority (rules 0–7 of 4.2, the
  stale-lineage rules, consumed targets, ambiguity among real lineages, the
  graph walk, prior-schema tolerance, blocking-cause messages): they need
  authority records that only the compact store, capture and recovery units
  can produce; `target_status_test.go` and the compact tests cover them.
- The stable-read retry loop and its hook (needs a concurrent writer; covered
  by `target_status_test.go`).
- Selectorless corrections with real authority and the modification-time
  preference.
- A criss-cross history (several merge bases) and the `unexpected HEAD
  ancestry log line` refusal (Git never prints such a line).

## 8. Defects and oddities (pinned as-is)

1. **Selectorless discovery runs only for the literal `workspace`
   projection**; a current-changes request with an empty projection (which
   the snapshot treats as workspace) skips it.
2. **The early ambiguous selectorless result skips base-ref binding**, unlike
   every other successful result.
3. **The approved-scope-recovery path is dead**: its list is never filled.
4. **One stale scope-changed lineage is not listed, two or more are**; the
   action is the same.
5. **An escalated candidate gets `stop`, never `maintainer_action`**: the
   escalated row of the state table is unreachable through the assessment.
6. **`CompactTargetConsumed` errors bypass `targetStatusFailure`** and are
   returned raw with a zero result, even for content failures.
7. **`intended_untracked` is `null` when the snapshot had `[]`**: the
   projection copy turns empty lists into nil, while the decision selector
   always holds a non-nil list.
8. **A Pre-PR boundary with a blank selector discards the request's base
   ref** instead of falling back to it.
9. **An unknown requested lineage is silently reclassified** as if no
   lineage had been given; a ghost lineage and no lineage return identical
   results.
10. **A Git failure listing remotes, or an ambiguous `--independent`, keeps
    the wider origin base** without reporting it.
11. **Unreadable authority entries are skipped silently** when no lineage is
    named, so status may answer `start` while a damaged entry exists.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/guard_population_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/refusal_resolution_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/reviewtransaction/compact_scope_recovery_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_scoped_walks_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_terminal_consumption_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/projection_compatibility_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/rdd_mode_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/selectorless_committed_correction_binding_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/target_status_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
