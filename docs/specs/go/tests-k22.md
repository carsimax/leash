# K22: authority disposition tests in internal/reviewtransaction

Unit K22 rewrites, clean-room, the four inherited `authority_disposition_*` test files of `internal/reviewtransaction`
(package `reviewtransaction`, internal tests) listed as "K22 disposition" in `test-triage.md`. A writer builds the new
files from this document alone; then the originals are deleted in the same commit. Every scenario, table row and
assertion below has to survive.

**Snapshot.** Branch `feat/own-license-rewrite` at `533d26b98`. All 45 test functions in scope pass today
(`go test -count=1 -run '^(<names>)$' ./internal/reviewtransaction`, about 35 s, 31 subtests).

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Subtests / rows | Local helpers | Proposed new file |
|---|---:|---:|---|---|---|
| authority_disposition_plan | 609 | 16 | 3 + 3 + 3 + 3 + 2 | derive plan | `disposition_plan_test.go` |
| authority_disposition_execute | 523 | 14 | 5 + 3 + 3 | authorized plan, string-slice equality | `disposition_leaf_execute_test.go` |
| authority_disposition_closure_execute | 429 | 7 | 0 | descendant hop, 2-node and 3-node closure fixtures | `disposition_closure_execute_test.go` |
| authority_disposition_resume | 569 | 8 | 6 | quarantine entries, residue bytes | `disposition_resume_test.go` |
| **total** | **2,130** | **45** | **31** | 8 helpers | 4 new files |

No file in the package starts with `disposition_`, `quarantine_` or `closure_` (production has `advisory_disposition.go`
and the `authority_disposition_{plan,execute}.go` sources the new tests cover); no spec in `docs/specs` proposes any of
the four names. Keep the new files out of the `authority_disposition_` prefix so the stems do not read as production
twins. Test function names are free except for the one cited in a CLI comment (see "References"); keep that one or
update the comment. **No helper here is used outside K22** (see "Cross-file dependencies"), so all local helper names
are free; the four new files share them with each other, so put each helper where the table says and reference it
from the others.

## Shared dependencies (not part of K22; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| `initSnapshotRepo`, `writeSnapshotFile`, TestMain sandbox HOME | `testmain_test.go` (K0) | Template repo: one commit `base` with `tracked.txt` = `base\n`, `deleted.txt` = `delete me\n`. `initSnapshotRepo` returns an **absolute** path. |
| `writeCompactFixtureRecord(t, store, state) CompactRecord`, `startReviewingCompactFixture`, `createAtomicCompactAuthority(t, ctx, repo, state) (CompactAtomicStartResult, error)` | `compact_testfixtures_test.go` (K0) | `writeCompactFixtureRecord` writes `makeCompactRecord(state)` straight to `store.StatePath()` without locks or graph validation and returns the record. `createAtomicCompactAuthority` runs the product atomic start. |
| `newCompactTestState(t, repo, lineage) CompactState`, `correctedCompactTestState` | `store_shared_fixtures_test.go` (K20) | Not persisted. In a repo whose `tracked.txt` was changed, a medium-risk state with one lens. |
| `forgedRecoveryPair(t, repo, suffix, target string, mutate ...func(*CompactState)) (predecessor, successor CompactRecord, successorStore CompactStore)` | `compact_forged_authorization_test.go` today; `recovery_forged_authorization_test.go` after K21 (same name and signature) | Specified in `tests-k21.md` ("File 5"/forged authorization). Predecessor lineage `forged-predecessor-<suffix>`, an escalated corrected state; `tracked.txt` = `target`; successor lineage `forged-successor-<suffix>`, generation predecessor+1, started (state `reviewing`), with an escalated recovery whose recorded reason (`retry terminal validator`) differs from the reason bound in its `MaintainerAuthorization` (`retry terminal validator after the incident review`). That edge classifies as `content_mismatched_recovery_authorization`, so a derivation against the repo yields seed set `[forged-successor-<suffix>]`. |
| `hash(s)` | `fixture_identity_helpers_test.go` (kept) | Not used directly here. |

Production values used below: `AuthorityDispositionPlanSchema` = `lsh.review-authority-disposition-plan/v1`,
`AuthorityDispositionClosureManifestSchema` = `lsh.review-authority-disposition-closure-manifest/v1`,
`AuthorityDispositionProofSchema` = `lsh.review-authority-disposition-proof/v1`, `CompactReclaimRecordSchema` =
`lsh.review-reclaim-record/v1`, `compactContentMismatchedRecoveryAuthorizationClass` =
`content_mismatched_recovery_authorization`, `CompactReclaimCommitted` = `committed`, reclaim phases
`compactReclaimPhasePrepared` = `prepared`, `compactReclaimPhaseRenamed` = `renamed`, `compactReclaimPhaseCommitted`
= `committed` (the hook sees them in that order per node), entry problems `compactInspectionEntryMissing` =
`missing_compact_state`, `...Unreadable` = `unreadable_compact_state`, `...Malformed` = `malformed_compact_state`,
`...Outdated` = `outdated_compact_state`, `compactStateFileName` = `review-state.json`.
`errAuthorityDispositionPlanNotDerivable` and `ErrConcurrentUpdate` are the `errors.Is` targets.
`reviewAuthorityRoot(ctx, repo) (base, root string, err error)`: `base` is `<git common dir>/lsh/review-transactions`
(a lineage's store dir is `<base>/v2/<lineage>`, quarantine entries live in `<base>/quarantine/<lineage>-<suffix>/`
with `residue/`, `reclaim-record.json` and, for the seed of a finished closure, `closure-manifest.json`); `root` is the
canonical repository root.

**Package variables tests swap (must stay variables):** `compactReclaimPhaseHook func(ctx, phase string, record
CompactReclaimRecord) error` (`compact_reclaim.go`; called with each phase name per node). Every swap saves the
original, restores it in `t.Cleanup`, and the wrapper delegates to the original for anything it does not intercept.
Most tests also restore it explicitly before the resumed run.

**Hook pattern ("inject at P for L").** Replace the hook with one that returns a fresh `errors.New(<message>)` value
`injected` when `phase == P` and `record.LineageID == L` (and, where "once" is stated, only the first time, guarded by
a `fired` bool), otherwise delegates. The test then asserts `errors.Is(err, injected)`.

---

## File 1: `disposition_plan_test.go`

Replaces `authority_disposition_plan`. Theme: plan derivation, closure ordering, digest identity and authorization
binding.

### Local helper

- **derive plan** `(t, repo, actor, reason) AuthorityDispositionPlan`: `t.Helper()`;
  `deriveAuthorityDispositionPlanAtRepo(context.Background(), repo, actor, reason)`; fatal on error. Used by files 1,
  2 (and through the authorized-plan helper by 3 and 4).

### Test: closure walks a multi-hop chain and ignores a disjoint one

From `TestAuthorityDispositionClosureMultiChainAssumption`. Pure function.
Report `{Complete: true, Valid: false, Edges: [seed→child (Valid false, AnomalyClasses
[content_mismatched_recovery_authorization]), child→grandchild (Valid true), unrelated-root→unrelated-leaf (Valid
true)]}`. `authorityDispositionClosure(report, "seed")`: length exactly 3; every member is in {seed, child, grandchild}
(none from the disjoint chain); `grandchild` is present.

### Test: closure order is descendant-first, seed-last (3 subtests)

From `TestAuthorityDispositionClosureDescendantFirstSeedLastOrdering`. Pure function, `authorityDispositionClosure(report,
"seed")` each time:

| Subtest | Edges | Want (exact slice) |
|---|---|---|
| `N=1 identity of the old sort` | unrelated-root→unrelated-leaf (valid) | `["seed"]` (length 1) |
| `N>=2 multi-chain is descendant-first, seed-last` | seed→child (invalid), child→grandchild (valid) | `["grandchild", "child", "seed"]` |
| `same-depth ties break lexicographically` | seed→zebra (invalid), seed→alpha (invalid), in that order | `["alpha", "zebra", "seed"]` |

### Test: N=1 plan digest is pinned

From `TestAuthorityDispositionPlanDigestN1ByteStability`. Plan literal: `Schema = AuthorityDispositionPlanSchema`,
`RepositoryBinding = "repository-binding"`, `AuthorityInventoryRevision = "sha256:inventory-revision"`, `AnomalyClass =
content_mismatched_recovery_authorization`, `SeedSet = Closure = ["leaf-seed"]`, `ExpectedRevisions = {"leaf-seed":
"sha256:leaf-revision"}`, `Actor = "maintainer@example.com"`, `Reason = "quarantine forged recovery authorization"`
(no selector, no digest, no authorization). `authorityDispositionPlanDigest(plan)`: no error and exactly
`sha256:60938257f4442055768386efaf010e1533688c5114a755c09a3fe4f003d020fe`.

### Test: derived plan carries every field

From `TestAuthorityDispositionPlanFieldSet`. `initSnapshotRepo`; `_, successor, _ := forgedRecoveryPair(t, repo,
"field-set", "field set target\n")`; derive with actor `maintainer@example.com`, reason `quarantine forged recovery
authorization`. Non-empty: `Schema`, `RepositoryBinding`, `AuthorityInventoryRevision`, `AnomalyClass`, `SeedSet`,
`Closure`, `ExpectedRevisions`, `PlanDigest`, `Actor`, `Reason`. `Authorization == ""`. `SeedSet` is exactly
`[successor.State.LineageID]`. `AnomalyClass == content_mismatched_recovery_authorization`.

### Test: derivation is deterministic

From `TestAuthorityDispositionPlanDeterministicClosureDerivation`. Pair suffix `determinism`, target `determinism
target\n`. Derive twice (same actor/reason as above); `SeedSet` and `Closure` `reflect.DeepEqual` across the two.

### Test: derivation requires a closed classification (3 subtests)

From `TestAuthorityDispositionPlanRequiresClosedClassification`. Each calls `deriveAuthorityDispositionPlan(report,
records, "binding", "maintainer@example.com", <reason>)` and requires `errors.Is(err,
errAuthorityDispositionPlanNotDerivable)`.

| Subtest | Report / records | Reason |
|---|---|---|
| `empty graph has no eligible edge` | fresh `initSnapshotRepo`; report and records from `loadCompactRecoveryRecords(context.Background(), repo)` (no error) | `no eligible edge` |
| `unclassifiable multi-lineage shape (#1656) has no anomaly class` | `{Complete: true, Valid: false, Edges: [missing→dangling, Valid false, Problems ["missing predecessor"]]}`, empty records map | `unclassifiable` |
| `incomplete inspection refuses regardless of edges` | `{Complete: false, EntryDiagnostics: [{broken-entry, malformed_compact_state}]}`, empty records | `incomplete` |

### Test: historical plan refuses any extra diagnostic (1 check + 3 subtests)

From `TestHistoricalAuthorityDispositionPlanRejectsAnyAdditionalDiagnostic`. Lineage `released-historical-authority`.
Report: `EntryDiagnostics = [{that lineage, outdated_compact_state}]`, unexported `historical = {that lineage:
historicalCompactForensicRecord{RawDigest: "sha256:" + 64×"a"}}`. Derive with empty records, binding `binding`, empty
actor and reason: **no error** (a sole historical diagnostic derives its quarantine plan). Then one subtest per
problem, named by the problem value, `malformed_compact_state`, `unreadable_compact_state`, `missing_compact_state`:
copy the report with a fresh diagnostics slice, append `{unrelated-authority, <problem>}`; derivation must fail with
`errAuthorityDispositionPlanNotDerivable`.

### Test: selector path refuses a historical entry a retained edge references (3 subtests)

From `TestHistoricalDispositionPlanForSelectorRefusesRetainedEdgeReference`. Historical lineage
`edge-referenced-historical-authority`, counterpart `retained-edge-counterpart`, digest `"sha256:" + 64×"b"`. Base
report: one outdated diagnostic for the historical lineage, `historical = {lineage: {RawDigest: digest}}`. Selector:
`{SuccessorLineageID: historical lineage, SuccessorExpectedRevision: digest}` (no predecessor fields). Each subtest
copies the base, sets one edge (Valid false) and calls `deriveAuthorityDispositionPlan(report, {}, "binding",
"maintainer@example.com", "edge-detached forensic quarantine", selector)`.

| Subtest | Edge | Expect |
|---|---|---|
| `entry referenced as an edge successor refuses` | counterpart → historical | `errors.Is(NotDerivable)` and the message contains both the historical lineage and the counterpart |
| `entry referenced as an edge predecessor refuses` | historical → counterpart | same |
| `a retained edge naming no selected entry leaves derivation intact` | counterpart → `unrelated-successor` | no error |

### Test: selectorless historical gate refuses an edge-referenced entry

From `TestHistoricalDispositionPlanSelectorlessRefusesEdgeReferencedEntry`. Historical lineage
`edge-referenced-historical-authority`, successor `loaded-edge-successor`, digest `"sha256:" + 64×"b"`. Report: the
outdated diagnostic, the historical map entry, and edge historical → successor (Valid false, Problems `["missing
predecessor"]`). Records: `{successor: {Revision: "sha256:" + 64×"c", State: {LineageID: successor, Recovery:
{PredecessorLineageID: historical, PredecessorRevision: digest}}}}`. Derive with `binding`, empty actor/reason, no
selector: `errors.Is(NotDerivable)`.

### Test: entry diagnostics are scoped to the closure (2 subtests)

From `TestAuthorityDispositionPlanScopesEntryDiagnosticsToClosure`. `predecessor, successor, _ := forgedRecoveryPair(t,
repo, "diagnostic-scope", "diagnostic scope target\n")`; `report, records := loadCompactRecoveryRecords(ctx, repo)`.
Selector with all four fields: predecessor lineage and revision, successor lineage and revision (from the records).
Both subtests copy the report, set `Complete = false` and replace `EntryDiagnostics`, then derive with `binding`,
`maintainer@example.com`, `diagnostic scope`, selector.

| Subtest | Diagnostic | Expect |
|---|---|---|
| `foreign entry diagnostic does not block the selected closure` | `{unrelated-entry, malformed_compact_state}` | no error; `Closure` exactly `[successor lineage]` |
| `closure-member entry diagnostic still fails closed` | `{successor lineage, malformed_compact_state}` | `errors.Is(NotDerivable)` |

### Test: digest binds closure, revisions and class but not authorization

From `TestAuthorityDispositionPlanDigestDeterminism`. Pair suffix `digest`, target `digest target\n`. Derive twice
(standard actor/reason): equal `PlanDigest`. Then, each via `authorityDispositionPlanDigest` (no error) on a copy:
closure with `extra-lineage` appended (fresh slice) → digest differs; `ExpectedRevisions` replaced by a fresh map with
every revision suffixed `-changed` → differs; `AnomalyClass = "different_class"` → differs; `Authorization =
"sha256:forged-authorization-does-not-belong-in-the-preimage"` → **equal**.

### Test: digest excludes actor and reason

From `TestAuthorityDispositionPlanDigestExcludesActorAndReason`. Pair suffix `digest-actor-reason`, target `digest
actor reason target\n`. Derive with empty actor and reason (preflight) and with the standard actor/reason (executed):
equal `PlanDigest`. Copies of the executed plan with `Actor = "someone-else@example.com"` and with `Reason = "a
completely different reason"` each digest to the executed plan's `PlanDigest`.

### Test: authorization binds digest and inventory revision, with no expiry

From `TestAuthorityDispositionPlanAuthorizationBindsWithNoExpiry`. Pair suffix `authz`, target `authz target\n`;
derive; `Authorization = authorityDispositionAuthorizationBinding(plan)`.
`validateAuthorityDispositionAuthorization(plan, plan.AuthorityInventoryRevision)`: nil, and nil again on a second
identical call. With `"sha256:drifted-inventory-revision"`: `errors.Is(err, ErrConcurrentUpdate)`. A copy with
`Authorization = "sha256:not-a-real-binding"` validated against the real revision: non-nil.

### Test: cardinality is not a plan-shape constraint

From `TestAuthorityDispositionPlanCardinalityIsExecutorPolicyNotShapeConstraint`. `single`: schema constant, binding
`binding`, revision `rev`, class content-mismatched, seed set and closure `["seed"]`, revisions `{"seed": "rev-seed"}`,
actor `a`, reason `r`. `multi` = copy with closure `["seed", "descendant-one", "descendant-two"]` and revisions
`{"seed": "rev-seed", "descendant-one": "rev-one", "descendant-two": "rev-two"}`. Same `reflect.TypeOf`; both digest
without error; digests differ.

### Test: no new public repair verb in internal/cli

From `TestAuthorityDispositionPlanNoNewPublicRepairVerb`. Read directory `../cli` (relative to the package dir); for
every non-directory `.go` file, read it and fail if it contains any of: `review dispose-authority`, `review
disposition-plan`, `review authority-disposition`, `RunReviewDisposeAuthority`, `RunReviewDispositionPlan`,
`RunReviewAuthorityDisposition`. (Do not add `review dispose` or `RunReviewDispose`: they are substrings of the
existing, unrelated `review dispose-result` verb.) Write the forbidden words so the new test file itself is not
scanned (it lives in another package directory, so this holds automatically).

### Test: #2111-shaped fixture re-derives a disposition class and its successor is a leaf

From `TestAuthorityDispositionPlanPR2111SupersessionProbe`. `_, successor, _ := forgedRecoveryPair(t, repo, "pr2111",
"pr2111 target\n")`; `report, records := loadCompactRecoveryRecords(ctx, repo)`. Find the edge whose successor is the
successor lineage; fatal if none (`no recovery edge to probe`). `classifyCompactRecoveryEdgeAnomalies(records[edge
predecessor], records[successor lineage])`: `DispositionClass` non-empty. No edge has the successor lineage as its
predecessor (leaf).

---

## File 2: `disposition_leaf_execute_test.go`

Replaces `authority_disposition_execute`. Theme: admission, single-node execution, CAS, authorization, byte-exact
quarantine, replay, crash, concurrency and refusal text.

### Local helpers

1. **authorized plan** `(t, repo, actor, reason) AuthorityDispositionPlan`: derive plan (file 1 helper), then
   `Authorization = authorityDispositionAuthorizationBinding(plan)`. Used by files 2 and 3.
2. **string slices equal** `(left, right []string) bool`: same length and element-wise equal (`slices.Equal` is an
   acceptable replacement). Used by files 2 and 3.

Standard actor/reason below: `maintainer@example.com`, `quarantine forged recovery authorization`.

### Test: closure admission (5 subtests)

From `TestAuthorityDispositionClosureAdmission`. `admitClosureDisposition(plan)` with only `SeedSet` and `Closure`
set:

| Subtest | SeedSet | Closure | Expect |
|---|---|---|---|
| `N=1 admitted` | `[seed]` | `[seed]` | nil |
| `N>=2 classified closure admitted when seed is last` | `[seed]` | `[grandchild, child, seed]` | nil |
| `seed not last refuses (malformed/ambiguous shape)` | `[seed]` | `[seed, child, grandchild]` | non-nil |
| `more than one seed refuses` | `[seed-one, seed-two]` | `[child, seed-one]` | non-nil |
| `empty closure refuses` | `[seed]` | `[]` | non-nil |

### Test: single-node closure is admitted and quarantined

From `TestAuthorityDispositionExecuteAdmitsSingleNodeClosure`. `_, successor, successorStore := forgedRecoveryPair(t,
repo, "admit", "admit target\n")`; authorized plan; `executeAuthorityDisposition(context.Background(), repo, plan)`: no
error, `Status == committed`, `LineageID == successor lineage`; `os.Stat(successorStore.Dir)` is not-exist.

### Test: repository selection threat matrix (3 subtests)

From `TestAuthorityDispositionClosureGitRepositorySelectionThreatMatrix`.

1. `relative --cwd binds and executes`: `repo := initSnapshotRepo`; `parent, base := filepath.Dir(repo),
   filepath.Base(repo)`; chdir to `parent`, restoring the previous working directory on cleanup (`t.Chdir` is fine;
   go 1.25). `forgedRecoveryPair(t, repo, "relative-cwd", "relative cwd target\n")` (absolute repo). Authorized plan
   derived with the **relative** `base`. `AdmitAuthorityDispositionClosure(plan)`: nil.
   `executeAuthorityDisposition(ctx, base, plan)`: no error.
2. `absolute --cwd binds and executes`: fail unless `filepath.IsAbs(repo)`; pair `absolute-cwd`, `absolute cwd
   target\n`; authorized plan with `repo`; admission nil; execution against `repo` no error.
3. `foreign-repo --cwd refuses pre-lock without moving anything`: repo A with pair `foreign-a`, `foreign repo a
   target\n`, keep `successorStoreA`; authorized plan against A; fresh repo B. Admission nil. Execute against B: error
   whose message contains `different repository`. `os.Stat(successorStoreA.Dir)` succeeds.

### Test: no predecessor pointer is rewritten

From `TestAuthorityDispositionExecuteNoPredecessorPointerRewritten`. `predecessor, _, _ := forgedRecoveryPair(t, repo,
"predecessor", "predecessor target\n")`; open `CompactAuthoritativeStore(ctx, repo, predecessor lineage)`; read its
`StatePath()` bytes; authorized plan; execute (no error); bytes unchanged.

### Test: lock and CAS re-inspection refuse inventory drift

From `TestAuthorityDispositionExecuteLockAndCASReinspection`. `_, _, successorStore := forgedRecoveryPair(t, repo,
"cas", "cas target\n")`; authorized plan. **After** derivation: `newCompactTestState(t, repo,
"cas-drift-unrelated")`, written with `writeCompactFixtureRecord` to its authoritative store (raw bytes, because the
forged pair makes the graph invalid and a validating write path would refuse). Read the successor's state bytes.
Execute: `errors.Is(err, ErrConcurrentUpdate)`. Successor bytes unchanged. `os.Lstat(<parent of parent of
successorStore.Dir>/quarantine)` is not-exist.

### Test: forged authorization is refused at execution time

From `TestAuthorityDispositionExecuteValidatesAuthorizationAgainstDigestBoundPlan`. Pair `authz`, `authz target\n`;
derive (not authorized); `Authorization = "sha256:forged-authorization-bound-to-a-different-plan-digest"`. Execute:
non-nil error. `os.Stat(successorStore.Dir)` succeeds.

### Test: quarantine is byte-exact and carries the proof

From `TestAuthorityDispositionExecuteQuarantineIsByteExact`. Pair `quarantine`, `quarantine target\n`; read the
successor's state bytes; authorized plan; execute (no error). `<record.QuarantinePath>/residue/review-state.json`
equals the original bytes. `record.SourcePath == successorStore.Dir` and `len(record.Residue) > 0`.
`record.AuthorityDisposition` is non-nil, its `PlanDigest == plan.PlanDigest` and its `SeedSet` equals
`plan.SeedSet`.

### Test: retained graph revalidates before success

From `TestAuthorityDispositionExecuteRetainedGraphRevalidationBeforeSuccess`. Pair `revalidate`, `revalidate
target\n`; authorized plan; execute (no error). `InspectCompactRecoveryEdges(ctx, repo)`: no error, `Complete` and
`Valid`; no edge names `record.LineageID` as predecessor or successor.

### Test: replay converges without a double move

From `TestAuthorityDispositionExecuteReplayConvergesWithoutDoubleMove` (**name cited by
`internal/cli/review_repair_test.go:356`; keep it**). Pair `replay`, `replay target\n`; authorized plan; first execute
(no error); count entries of `filepath.Dir(first.QuarantinePath)`; execute again (no error): same `QuarantinePath`,
`Status == committed`; entry count unchanged.

### Test: a crash at each phase leaves a valid graph and replay converges (3 subtests)

From `TestAuthorityDispositionExecuteCrashMidExecutionLeavesValidGraph`. One subtest per phase, named by its value:
`prepared`, `renamed`, `committed`. Each: fresh repo; pair suffix `crash-<phase>`, target `crash target <phase>\n`;
authorized plan; inject at `<phase>` for **any** lineage, once (message `injected <phase> interruption`). Execute:
`errors.Is(err, injected)`. `InventoryAuthority(ctx, repo)`: no error. Restore the hook; execute again: no error and
`Status == committed`. `InspectCompactRecoveryEdges`: no error, `Complete` and `Valid`.

### Test: a concurrent duplicate is refused while the holder runs

From `TestAuthorityDispositionExecuteConcurrentRefusesDuplicateMutation`. Pair `concurrent`, `concurrent target\n`;
authorized plan. Channels `release` and `holderEntered`. Hook: at phase `prepared`, close `holderEntered` once
(`sync.Once`), then block until `release` is closed or the context is done (return `ctx.Err()`); then delegate. Start
the holder `executeAuthorityDisposition(context.Background(), repo, plan)` in a goroutine reporting into a buffered
channel; wait for `holderEntered`. Contender: same call with a 150 ms `context.WithTimeout`: must return an error.
Close `release`; the holder's error must be nil.

### Test: a reclassified (ambiguous) graph refuses with no fallback

From `TestAuthorityDispositionExecuteUnknownMixedAmbiguousBlocksNoFallback`. Pair `ambiguous-alpha`, `ambiguous alpha
target\n`; authorized plan; then a second pair `ambiguous-bravo`, `ambiguous bravo target\n`. Execute the first plan:
`errors.Is(err, errAuthorityDispositionPlanNotDerivable) || errors.Is(err, ErrConcurrentUpdate)`. The first successor
dir still exists; `<base>/quarantine` (parent of parent of the store dir) does not exist (`Lstat`).

### Test: a multi-lineage refusal names #1656 and commits to no date

From `TestAuthorityDispositionExecuteRefusalNamesDiagnosisAndEscalationArtifact`. Plan literal: schema constant,
binding `binding`, revision `rev`, content-mismatched class, seed set `[seed]`, closure `[seed, descendant-one,
descendant-two]`, revisions `{seed: rev-seed, descendant-one: rev-one, descendant-two: rev-two}`, actor
`maintainer@example.com`, reason `multi-lineage escalation`; `PlanDigest` from `authorityDispositionPlanDigest`; real
authorization binding. Execute against `/nonexistent-repo-never-touched`: error (admission refuses before touching
the repo). Message contains `#1656` and none of `will ship`, `will land`, `scheduled for`, `delivery date`,
`committed for`.

### Test: a refusal never blocks an unrelated repository

From `TestAuthorityDispositionExecuteRefusalNeverBlocksElsewhere`. Pair `unauthorized`, `unauthorized target\n`;
derive without authorization; execute: error. Fresh `unrelatedRepo`; `createAtomicCompactAuthority(t,
context.Background(), unrelatedRepo, newCompactTestState(t, unrelatedRepo, "unrelated-candidate"))`: no error.

---

## File 3: `disposition_closure_execute_test.go`

Replaces `authority_disposition_closure_execute`. Theme: N-node closures run as an ordered transaction, CAS over all
members, partial-closure honesty, the closure manifest and the widened readback.

### Local helpers (used by files 3 and 4)

1. **descendant hop** `(t, repo string, parent CompactRecord, suffix string) CompactRecord`: `t.Helper()`; write
   `tracked.txt` = `descendant target <suffix>\n` (the target must change, or the edge is `unchanged_target`);
   `state := newCompactTestState(t, repo, "descendant-"+suffix)`; `Generation = parent.State.Generation + 1` (a
   generation `<=` the parent's classifies as an anomaly); `Recovery = {PredecessorLineageID: parent lineage,
   PredecessorRevision: parent.Revision, Disposition: RecoveryEscalated, Reason: "legitimate descendant of " + parent
   lineage, Actor: "maintainer@example.com", RecoveredAt: 2026-07-27T11:00:00Z (UTC), MaintainerAuthorization:
   compactRecoveryAuthorizationBinding(parent lineage, parent revision, state.InitialSnapshot.Identity,
   "maintainer@example.com", "legitimate descendant of " + parent lineage)}` (a valid binding); write with
   `writeCompactFixtureRecord` to its authoritative store and return the record.
2. **two-node closure** `(t, repo, suffix) (plan, child CompactRecord)`: `_, seed, _ := forgedRecoveryPair(t, repo,
   suffix, "two-node closure target "+suffix+"\n")`; `child := descendant hop(seed, suffix+"-child")`; authorized plan
   with actor `maintainer@example.com`, reason `quarantine forged recovery authorization closure`. Fatal unless
   `len(Closure) == 2`, last is the seed lineage, first is the child lineage.
3. **three-node closure** `(t, repo, suffix) (plan, child, grandchild CompactRecord)`: pair with target `three-node
   closure target <suffix>\n`; child = hop(seed, `<suffix>-child`); grandchild = hop(child, `<suffix>-grandchild`);
   authorized plan (same actor/reason as above); fatal unless `Closure` equals `[grandchild, child, seed]` lineages
   exactly.

So lineages are `forged-successor-<suffix>` (seed), `descendant-<suffix>-child`, `descendant-<suffix>-grandchild`.

### Test: per-node prepare order follows the closure order

From `TestAuthorityDispositionExecuteOrderedTransactionFollowsClosureOrder`. Built inline (not via the fixture): pair
`order`, `order target\n`; child = hop(seed, `order-child`); grandchild = hop(child, `order-grandchild`); authorized
plan with reason `quarantine forged recovery authorization order`. `Closure` must equal `[grandchild, child, seed]`.
Hook records `record.LineageID` at every `prepared` phase, then delegates. Execute: no error. Recorded order equals
`[grandchild, child, seed]` exactly.

### Test: CAS over all members refuses and names the drifted member

From `TestAuthorityDispositionExecuteCASAllNRefusesNamingDriftedMember`. `plan, child := two-node closure(t, repo,
"cas")`; read the child's state bytes. Set `plan.ExpectedRevisions[child lineage] =
"sha256:stale-drifted-revision-for-the-descendant"` (after authorization; neither the binding nor the cached
`PlanDigest` covers this map entry). Execute: `errors.Is(err, ErrConcurrentUpdate)` and the message contains the child
lineage. Child bytes unchanged. `<base>/quarantine` (from `reviewAuthorityRoot`) does not exist (`Lstat`).

### Test: a crash after N-1 nodes leaves only the seed unmoved

From `TestAuthorityDispositionExecuteCrashAfterNMinus1LeavesOnlySeedUnmoved`. Two-node closure `crash`; open the
authoritative stores of the child and the seed (`Closure[last]`). Inject at `committed` for the child (message
`injected crash after descendant commits, before seed starts`). Execute: `errors.Is(err, injected)`. Child dir does
not exist; seed dir exists. `InspectCompactRecoveryEdges`: no error, `Complete` true, `Totals.EntryDiagnostics == 0`,
and no edge names the child. **Do not** assert `Valid`: the seed's forged edge is still invalid until the seed commits.

### Test: a partial closure reports no success and writes no manifest

From `TestAuthorityDispositionExecutePartialClosureReportsNoSuccess`. Two-node closure `partial`; inject at
`committed` for the child (message `injected partial-closure interruption`). Execute: `errors.Is(err, injected)`; the
returned record is **not** (`Status == committed` and `LineageID == seed`). Read `<base>/quarantine` (must succeed).
For every entry: `closure-manifest.json` must not exist in it; for entries whose name starts with `<child lineage>-`,
read `reclaim-record.json` (must succeed) and note whether it contains the literal `"status": "committed"`. At least
one child entry shows committed.

### Test: the closure manifest lands in the seed's quarantine directory

From `TestAuthorityDispositionClosureManifestWrittenInSeedQuarantineDir`. Two-node closure `manifest`; execute (no
error); `record.LineageID == Closure[last]`. Unmarshal `<record.QuarantinePath>/closure-manifest.json` into
`AuthorityDispositionClosureManifest`: `Schema == AuthorityDispositionClosureManifestSchema`, `PlanDigest ==
plan.PlanDigest`, `AnomalyClass == plan.AnomalyClass`, `OrderedClosure` equals `plan.Closure`, `Disposed` equals
`plan.Closure`.

### Test: readback refuses when any closure member is still referenced

From `TestReadBackAuthorityDispositionRefusesOnAnyClosureMemberReference`. `_, root := reviewAuthorityRoot(ctx, repo)`
(the second value). `leftover := newCompactTestState(t, repo, "leftover-descendant")`, `State = StateEscalated`,
written raw to its authoritative store; descendant hop from it with suffix `leftover-downstream`. Record literal:
`{Schema: CompactReclaimRecordSchema, Status: committed, LineageID: "seed-not-actually-present",
AuthorityDisposition: {Schema: AuthorityDispositionProofSchema, Closure: ["leftover-descendant",
"seed-not-actually-present"]}}`. `readBackAuthorityDisposition(ctx, root, record, nil)`: error whose message contains
`leftover-descendant`.

### Test: an unrelated lineage stays byte-identical across a closure

From `TestAuthorityDispositionExecuteUnrelatedLineageByteIdenticalAcrossClosure`. **Before** building the closure
(the inventory revision covers every record, so a later write would trip the staleness guard): `newCompactTestState(t,
repo, "unrelated-witness-lineage")` written raw to its authoritative store; read its bytes. Two-node closure `witness`;
execute (no error); witness bytes unchanged.

---

## File 4: `disposition_resume_test.go`

Replaces `authority_disposition_resume`. Theme: forward-only resume of an interrupted closure under the same plan.

### Local helpers

1. **quarantine entries** `(t, base, lineage) []string`: read `<base>/quarantine`; not-exist → nil; other error
   fatal; return names of **directories** starting with `<lineage>-`.
2. **residue bytes** `(t, base, lineage) map[string]string`: fatal unless quarantine entries returns exactly one;
   read every non-directory file in `<base>/quarantine/<entry>/residue/` into name → content. (Never read
   `reclaim-record.json`: it holds a timestamp.)

Every test: `initSnapshotRepo`, then `plan, child, grandchild := three-node closure(t, repo, <suffix>)`; seed =
`plan.Closure[last]`; `base` from `reviewAuthorityRoot`.

### Test: resume skips committed nodes and finishes the rest

From `TestAuthorityDispositionResumeSkipsCommittedAndFinishesPrepared`. Suffix `resume`. Inject at `committed` for the
grandchild (message `injected interruption after grandchild commits`). Execute: `errors.Is(err, injected)`; grandchild
has exactly 1 quarantine entry. Restore; execute again: no error, `Status == committed`, `LineageID == seed`.
Grandchild, child and seed each have exactly 1 entry. `InspectCompactRecoveryEdges`: no error, `Complete` and
`Valid`.

### Test: resume never reprocesses a committed node

From `TestAuthorityDispositionResumeNeverReprocessesCommittedNode`. Suffix `no-reprocess`. Grandchild source path
`<base>/v2/<grandchild lineage>`. Inject at `committed` for the grandchild, once. Execute: `errors.Is(err,
injected)`; source path does not exist. Restore; execute: no error; source path still does not exist.

### Test: ambiguous residue refuses per node (non-seed)

From `TestAuthorityDispositionResumeAmbiguousResidueRefusesPerNode`. Suffix `ambiguous`. Inject at `renamed` for the
grandchild (message `injected interruption after grandchild residue rename`). Execute: `errors.Is(err, injected)`.
Restore. Grandchild has exactly 1 quarantine entry; recreate `<base>/v2/<grandchild lineage>` with `MkdirAll` 0755 (so
source and residue both exist). Execute: error whose message contains `ambiguous prepared residue state`.

### Test: a different plan digest refuses and names the quarantine

From `TestAuthorityDispositionResumeDigestMismatchRefusesNamingQuarantinePath`. Suffix `digest-mismatch`. Inject at
`committed` for the grandchild; execute → `errors.Is(err, injected)`; restore. Copy the plan with `PlanDigest =
"sha256:a-completely-different-plan-digest-simulating-drift"` and a re-stamped binding
(`authorityDispositionAuthorizationBinding(copy)`). Execute the copy: error; message contains the grandchild lineage
and `quarantine`; message contains none of `will ship`, `will land`, `scheduled for` (the original also lists
`narrowing` but exempts it, so it is not checked).

### Test: a stale plan digest refuses and moves nothing

From `TestAuthorityDispositionResumeStalePlanRefusesNotProceeds`. Suffix `stale-plan`; no prior run. Copy with
`PlanDigest = "sha256:stale-plan-digest-does-not-match-current-graph-state"` and a re-stamped binding. Execute:
`errors.Is(err, ErrConcurrentUpdate)`. Grandchild, child and seed each have 0 quarantine entries.

### Test: resume works through the public entry point

From `TestRepairAuthorityDispositionResumesThroughPublicEntrypoint`. Suffix `public-resume`. Inject at `committed` for
the grandchild. `RepairAuthorityDisposition(ctx, repo, plan.PlanDigest, plan.AuthorityInventoryRevision, plan.Actor,
plan.Reason, plan.Authorization)` (no selectors): `errors.Is(err, injected)`. Restore; same call: no error, `Status ==
committed`, `LineageID == seed`.

### Test: resume refuses a forged authorization

From `TestAuthorityDispositionResumeRefusesForgedAuthorization`. Suffix `forged-resume`. Inject at `committed` for the
grandchild; execute → `errors.Is(err, injected)`; restore. Copy with `Actor = "attacker"`, `Authorization = "garbage
authorization forged by an attacker"`. Execute: error whose message contains `authorization does not bind`. Child and
seed have 0 quarantine entries; grandchild still exactly 1.

### Test: crash-position matrix (6 subtests)

From `TestAuthorityDispositionResumeCrashPositionMatrix`. Subtests for phase in [`prepared`, `committed`] (outer) ×
role in [`grandchild`, `child`, `seed`] (inner), named `<phase>-<role>`: `prepared-grandchild`, `prepared-child`,
`prepared-seed`, `committed-grandchild`, `committed-child`, `committed-seed`. Suffix `matrix-<phase>-<role>`.

**Build fixture** `(t, suffix) (repo, plan, child, grandchild, witnessStore)`: `initSnapshotRepo`; witness
`newCompactTestState(t, repo, "matrix-witness-"+suffix)` written raw to its authoritative store **before** the plan;
then three-node closure with `suffix`.

Each subtest:
1. Control: build fixture; execute uninterrupted (no error); from its `base`, record residue bytes for grandchild,
   child and seed.
2. Experiment: build the fixture again (separate repo, same suffix, so identical lineages and target content); read
   witness bytes. Target lineage per role (seed = `Closure[last]`). Inject at `<phase>` for the target, once (message
   `injected crash at <phase>/<role>`). Execute: `errors.Is(err, injected)` (for `committed-seed` this still
   interrupts before the manifest and readback).
3. Restore; execute: no error, `Status == committed`, `LineageID == seed`. Each of the three has exactly 1 quarantine
   entry. `InspectCompactRecoveryEdges`: no error, `Complete` and `Valid`.
4. Residue per member: same file count as the control and every control file byte-equal.
5. Witness bytes unchanged.

---

## Cross-file dependencies

Found by compiling the package with the four originals emptied (`go test -c -gcflags=-e -overlay`, each file replaced
by `package reviewtransaction`): **it compiles cleanly.** No declaration in these four files is used by any other test
file; `git grep` of the eight helper names (`derivePlanFixture`, `authorizedPlanFixture`, `reflectStringSliceEqual`,
`forgedRecoveryDescendant`, `twoNodeClosureFixture`, `threeNodeClosureFixture`, `quarantineEntriesForLineage`,
`residueBytesForLineage`) outside them finds only the mechanical list in `reviewtransaction-t14.md:885`.

Uses inside K22 that cross the old file boundaries: derive plan (defined in plan, used by execute); authorized plan
and string-slice equality (defined in execute, used by closure_execute); three-node closure (defined in
closure_execute, used by resume). Keep each helper in the new file the "Local helpers" headings name.

**Declarations these files use from other test files** (they must exist when K22 lands): see "Shared dependencies".
`forgedRecoveryPair` moves in K21 to `recovery_forged_authorization_test.go` with the same name and signature;
`newCompactTestState` and `correctedCompactTestState` are already in K20's `store_shared_fixtures_test.go`;
`writeCompactFixtureRecord`, `startReviewingCompactFixture`, `createAtomicCompactAuthority` in K0's
`compact_testfixtures_test.go`; `initSnapshotRepo`, `writeSnapshotFile` in K0's `testmain_test.go`. K22 compiles
against K21 whether K21 lands first or second, as long as K21 keeps `forgedRecoveryPair` unchanged.

## References to these files elsewhere in the repo

`git grep` of the four `_test.go` basenames (the production `authority_disposition_{plan,execute}.go` share stems; their
mentions in `bench/store_record.go` and `internal/cli/review_repair_test.go:39` name the production files, not tests):

- `docs/specs/go/test-triage.md:88` (the K22 row) and `docs/specs/go/test-triage.tsv` rows 489-492 (one per file).
- `docs/specs/go/reviewtransaction-t9.md:1137-1140` ("Existing tests around the unit").
- `docs/specs/go/bench-partition.md:51` (`authority_disposition_closure_execute_test.go` as a prose reference to
  bench; it is the comment citing `bench/axis_damaged_store.go`'s `requireDispositionWitnessBytesUnchanged`).
- `docs/specs/go/tests-k21.md:1059` (users of `forgedRecoveryPair`) and `:1114-1115` (K21 done criterion: these files
  compile unchanged).
- `docs/specs/go/reviewtransaction-t14.md:885` (mechanical list of test-only names production must not reuse; lists
  the eight K22 helpers).

**Test names cited elsewhere:** only `TestAuthorityDispositionExecuteReplayConvergesWithoutDoubleMove`, in a comment at
`internal/cli/review_repair_test.go:356`. Keep that exact name (or update the comment in the same change). Internal
citations inside K22 comments (`TestAuthorityDispositionClosureMultiChainAssumption`,
`TestAuthorityDispositionPlanDigestExcludesActorAndReason`, `TestAuthorityDispositionResumeSkipsCommittedAndFinishesPrepared`,
`TestAuthorityDispositionResumeCrashPositionMatrix`,
`TestAuthorityDispositionExecuteUnrelatedLineageByteIdenticalAcrossClosure`) and the bench journey
`ds11-crash-recovery-mid-closure` are prose only.

No Go code, test, script or build file reads these test files by path. Doc references are prose; after the rewrite
they should point at the new names (doc-only follow-up). If renamed locals change the t14 list, regenerate it then.

## Done criteria

1. The four new files compile in package `reviewtransaction` with the four originals deleted.
2. `go test -count=1 ./internal/reviewtransaction` passes; `go vet ./internal/reviewtransaction` is clean;
   `internal/gofmtcheck` passes; `scripts/deadcode-ratchet.sh` reports nothing new.
3. Counts: 45 test functions (16 + 14 + 7 + 8); 31 subtests: 3 + 3 + 3 + 3 + 2 (plan), 5 + 3 + 3 (execute), 6
   (resume).
4. Every hook swap restores `compactReclaimPhaseHook` on cleanup; no test is marked `t.Parallel` (the hook is a
   package variable and one subtest changes the working directory).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_repair_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/authority_disposition_closure_execute_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_forged_authorization_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
