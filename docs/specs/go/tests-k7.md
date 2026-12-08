# K7: compatibility tests in internal/reviewtransaction

Unit K7 rewrites, clean-room, ten inherited test files of `internal/reviewtransaction` (package `reviewtransaction`,
internal tests) listed in the "Keep and rewrite" table of `test-triage.md`. A writer builds the new files from this
document alone; then the originals are deleted in the same commit. Every scenario, table row and assertion below has
to survive.

**Snapshot.** Branch `feat/own-license-rewrite` at `151e0f744`. All 42 test functions in scope pass today
(`go test -count=1 -run '^(<names>)$' ./internal/reviewtransaction`, about 16 s).

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Local helpers | Proposed new file |
|---|---:|---:|---|---|
| compact_issue2995_classification | 267 | 3 (3 subtests) | 6 + 2 consts | `compat_record_classification_test.go` |
| compact_forward_authority | 73 | 2 | 0 | `compat_record_classification_test.go` |
| compact_historical_compat | 61 | 1 | 1 | `compat_record_classification_test.go` |
| legacy_history_opaque | 73 | 1 | 0 | `compat_reclaim_history_test.go` |
| compact_reclaim_classified_audit | 28 | 1 (2 cases) | 0 | `compat_reclaim_history_test.go` |
| projection_compatibility | 181 | 3 (11 rows) | 0 | `compat_target_projection_test.go` |
| repository_context | 285 | 5 (10 subtests) | 2 | `compat_repository_context_test.go` |
| compact_floor_two_budget | 255 | 7 (4 + 14 rows) | 1 | `compat_correction_budget_test.go` |
| compact_causality | 164 | 3 (13 rows) | 1 | `compat_causality_test.go` |
| frozen_candidate_context | 994 | 16 (10 rows + 2 subtests) | 11 | `compat_frozen_candidate_test.go` |
| **total** | **2,381** | **42** | | 7 new files |

No file named `compat_*_test.go` exists in the package today. Test function names are free: the originals are deleted
in the same commit, so reusing a name compiles, and no kept file calls a test function. Helper names are free too,
**except the two that `rt_t8_contract_test.go` calls** (see "Cross-file dependencies").

## Shared dependencies (not part of K7; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| `initSnapshotRepo`, `writeSnapshotFile`, `gitSnapshot`, `requireSnapshotGit`, TestMain sandbox HOME | `testmain_test.go` (K0) | Template repo: one commit `base` with `tracked.txt` = `base\n`, `deleted.txt` = `delete me\n`; identity `Snapshot Test <snapshot@example.com>`. `gitSnapshot` returns untrimmed combined output. `requireSnapshotGit` skips under `-short`. TestMain sets `HOME`/`USERPROFILE` to one temp dir for the process. |
| `startReviewingCompactAuthority`, `captureAndCompleteCompactReview`, `compactLensCaptureRequest`, `newCompactReviewerCaptureFixture` (fields `store`, `state`, `request`) | `compact_testfixtures_test.go` (K0) | Specified in `tests-k0.md`. `captureAndCompleteCompactReview` returns the completed state **in memory, not persisted**. `newCompactReviewerCaptureFixture` writes `internal/a.go` and `internal/b.go`, persists a reviewing state with exactly one selected lens (`review-reliability`), and prepares an admitted-reviewer request for lens 0 with no findings. |
| `newCompactTestState(t, repo, lineage)` | `compact_store_test.go` (K20, keep the name) | Snapshot of `TargetCurrentChanges` with empty intended-untracked, risk-classified lenses, `PolicyHash = hash("1")`, `ModeOrdinaryBounded`, generation 1. |
| `captureCompactLens(t, store, state, order, findings...)`, `requireCompactRoleCount(t, store, want) CompactRecord` | `compact_active_authority_test.go` (K21, keep the names) | |
| `pristineReviewingFixture(t, repo, lineage) (CompactRecord, CompactStore)`, `approvedCompactFixture(t, repo, lineage) (CompactRecord, CompactStore)`, `abandonAuthorized(t, ctx, repo, CompactAbandonRequest) (CompactAbandonResult, error)`, `abandonFixtureRequest(record) CompactAbandonRequest` | `compact_abandon_test.go` (K20, keep the names) | |
| `hash(s string) string` | `fixture_identity_helpers_test.go` (kept) | `"sha256:" + s repeated 64 times`. So `hash("a")` is 64 `a`s, and `hash("rctx2-wrong-target")` is that word repeated 64 times (not a valid digest; that is intended). |

Production entry points are named per test below. All are package-internal unless capitalized.

---

## File 1: `compat_record_classification_test.go`

Replaces `compact_issue2995_classification`, `compact_forward_authority` and `compact_historical_compat`. Theme: how
the strict compact-record reader classifies bytes it cannot load: damaged (malformed), outdated history (retired
fields or retired identity formula), or authority from a newer release.

Production constants involved: `compactInspectionEntryMalformed` = `malformed_compact_state`,
`compactInspectionEntryOutdated` = `outdated_compact_state`, `CompactStateSchema` = `lsh.review-state/v2`,
`compactRecordSchema` = `lsh.review-state-record/v2`, `ErrCompactAuthorityFromNewerRelease` (its message contains
`newer` and `upgrade`), `compactRetiredStateFieldPaths` (14 dotted paths, among them `recovery.review_start`,
`result_reopens.quarantined`, `result_reopens.retained`, `result_reopens.authorized_lenses`,
`recovery.final_verification_retry`).

### Fixture: `testdata/issue2995/released-v2.2.0-approved-review-state.json`

- Located with a path **relative to the package directory**: `testdata/issue2995/<name>` (joined with
  `filepath.Join`). Read with `os.ReadFile`; fail the test on error. Data, not code: never edit it.
- Pins (from `testdata/issue2995/PROVENANCE.md`): file SHA-256
  `bdc0db81f30867ba11eb6179f68d8a76651d77c4b0af668dabd855c23961ccbb`, 2,458 bytes, lineage
  `review-a39b858db5f00bbb`, record schema `gentle-ai.review-state-record/v2`, state `approved`. It contains exactly
  one occurrence of `"policy_hash": "sha256:` and the first digest character after it is `3`.
- The original fixture reader logs `fixture <name> sha256:<hex of sha256(file)>` with `t.Logf`. Logging only, no
  assertion. Optional hardening (a strengthening, fine to add): assert the SHA-256 equals the PROVENANCE pin.
- `released-v2.2.0-escalated-review-state.json` (lineage `review-a3118da0f4a4c425`) sits in the same folder but **no
  test in this package reads it**. The original declares the escalated lineage constant and never uses it. Do not
  delete the fixture or `PROVENANCE.md`; the new tests need not read it. (`bench/` embeds its own copies under
  `bench/testdata/issue2995/`.)

### Local helpers (move into the new file; names free)

1. **Lineage constants.** Approved: `review-a39b858db5f00bbb`. Escalated: `review-a3118da0f4a4c425` (unused; may be
   dropped). `bench/journeys_issue2995.go` declares same-named constants, but in package `main`, so there is no
   coupling.
2. **Fixture reader** `(t, name) []byte`: described above.
3. **Classifier** `(t, payload, lineageID) (class string, semantic *CompactSemanticStateError)`. Mirrors how the
   inspection surfaces classify a load failure:
   - Calls `parseCompactRecord(payload, lineageID)`. If it returns **no error**, fail:
     the record loaded as operational state (the #2743 clean break keeps retired-identity records unloadable).
   - If `errors.As` the error to `*CompactSemanticStateError`: return `outdated_compact_state` when its
     `OutdatedIdentity` is true, else `malformed_compact_state`; return the typed error in both cases.
   - Else if `errors.Is(err, ErrCompactAuthorityFromNewerRelease)`: return the literal `newer_release`, nil.
   - Else return `malformed_compact_state`, nil.
4. **SHA helper** `(t, seed) string`: `"sha256:" + lowercase hex(sha256(seed bytes))`.
5. **Outdate snapshot identities** `(t, payload) (updated []byte, retiredInitial string)`. Input is a valid record
   payload from `makeCompactRecord`.
   - Decode the payload into a `CompactRecord`.
   - For `State.InitialSnapshot` then `State.CurrentSnapshot`: compute `retiredCompactSnapshotIdentity(snapshot)`;
     fail if it equals the snapshot's current `Identity` (the fixture would prove nothing); remember the initial
     one's retired value; replace in a working copy of the payload every `"identity": "<current>"` with
     `"identity": "<retired>"` (note the space after the colon, as in the indented record); set the snapshot's
     `Identity` to the retired value.
   - Fail if the working copy is byte-equal to the input (`record did not contain the expected snapshot identity
     markers`). The working copy is only this sanity check.
   - Return the payload of `makeCompactRecord(record.State)` (re-marshalled with the retired identities, so the
     revision is rebound by the current formula) and the retired initial identity.
6. **Inject state fields** `(t, payload, fields map[string]any) []byte`. Rebinds the revision under the historical
   writer's own formula:
   - Decode the record into `map[string]any`; its `state` must be an object, else fail `compact record has no state
     object`.
   - Set each given field on the state map.
   - `revision = "sha256:" + hex(sha256(CompactStateSchema + "\x00" + json.Marshal(state map)))`. `json.Marshal` of a
     map sorts keys; numbers round-trip through `float64`.
   - Return `json.MarshalIndent(record map, "", "  ")` plus one trailing `\n`.
7. **Inject retired field into a stored file** `(t, statePath, field string) string` (from
   `compact_historical_compat`): same as 6 but on a file: reads `statePath`, sets `state[field] = true` (JSON
   boolean), rebinds `revision` with the same formula, writes `MarshalIndent(record, "", "  ")` + `\n` back with mode
   0644, returns the new revision (callers ignore it). Helpers 6 and 7 may share one implementation.

### Test: damaged bytes remain malformed (3 subtests)

Rule: the outdated-history tolerance is not a blanket downgrade. Damaged or forged bytes stay
`malformed_compact_state`.

- **`truncated json`**: fixture bytes, first `len/2` bytes only (1,229 of 2,458), lineage `review-a39b858db5f00bbb`.
  Classifier result must be `malformed_compact_state`.
- **`corrupted retired-field record checksum`**: fixture bytes; find the first index of `"policy_hash": "sha256:`
  (fail if absent: `fixture has no policy_hash marker to corrupt`); overwrite the byte right after the marker with
  `0` (it was `3`), without rebinding the revision. Classifier result must be `malformed_compact_state`.
- **`forged identity with empty arrays`**: `initSnapshotRepo` (no file changes), lineage
  `issue2995-forged-identity`, `newCompactTestState`. Copy the state and set the five historical projection pointers
  to empty values: `HistoricalLensResults`, `HistoricalFindings`, `HistoricalFollowUps` = `&compactHistoricalEmptyArray{}`;
  `HistoricalClassifications`, `HistoricalOutcomes` = `&compactHistoricalEmptyObject{}`. Set
  `InitialSnapshot.Identity` = SHA helper of `forged-initial` and `CurrentSnapshot.Identity` = SHA helper of
  `forged-current` (match neither the current nor the retired formula). Payload from `makeCompactRecord` (fail on
  error). Classifier must return `malformed_compact_state` (the failure message reports whether a typed semantic
  error was seen).

### Test: retired `result_reopens` slot fields classify outdated, not newer-release

Rule: pre-v2.5 `result_reopens` entries with the deleted `quarantined` / `retained` / `authorized_lenses` fields take
the retired-field tolerance.

Setup: `initSnapshotRepo` (no changes), lineage `issue2995-reopen-slots`, `newCompactTestState`;
`record, payload := makeCompactRecord(state)` (fail on error). Outdate identities (helper 5) to get
`payload, retiredInitial`. Inject (helper 6) one field `result_reopens` = an array of one object:

| key | value |
|---|---|
| `previous_revision` | `record.Revision` (the revision **before** outdating) |
| `target_identity` | `retiredInitial` |
| `quarantined` | array of one object: `lens` = `review-reliability`, `selected_order` = 0, `artifact_digest` = SHA(`artifact`), `result_hash` = SHA(`result`) |
| `retained` | empty array |
| `authorized_lenses` | empty array |
| `reason` | `historical quarantine replay` |
| `actor` | `maintainer@example.com` |
| `reopened_at` | `2026-07-27T00:00:00Z` (UTC date formatted RFC3339Nano) |
| `maintainer_authorization` | SHA(`authorization`) |

SHA(x) is helper 4. Assertions, in order:
1. `parseCompactRecord(payload, lineage)` returns an error (not loadable).
2. That error is **not** `errors.Is` `ErrCompactAuthorityFromNewerRelease`.
3. Classifier returns `outdated_compact_state`. On failure report the class, whether a typed error was seen, and its
   `Problem` field.

### Test: retired `final_verification_retry` recovery classifies outdated, not newer-release

Same shape as the previous test. Lineage `issue2995-retry-recovery`; the revision before outdating is not used.
Inject one field `recovery` = object:

| key | value |
|---|---|
| `predecessor_lineage_id` | `issue2995-retry-predecessor` |
| `predecessor_revision` | SHA(`predecessor-revision`) |
| `disposition` | `final_verification_retry` |
| `reason` | `historical final verification retry` |
| `actor` | `maintainer@example.com` |
| `recovered_at` | `2026-07-27T00:00:00Z` |
| `maintainer_authorization` | SHA(`retry-authorization`) |
| `final_verification_retry` | object: `attempt_digest` = SHA(`retry-attempt`) |

Assertions 1 to 3 as above.

### Test: authority from a newer release is named as such (from compact_forward_authority)

Rule (#2461): a record with a state field this build never knew is still refused (strict decoding is the tamper
guard), but the refusal names the situation and the fix.

Payload (whitespace free; values exact): an object with `schema` = value of `compactRecordSchema`
(`lsh.review-state-record/v2`), `revision` = `sha256:` + 64 `0`s, `state` = object with `lineage_id` =
`review-0123456789abcdef` and `field_a_later_release_added` = `floor_two`.

Call `parseCompactRecord(payload, "review-0123456789abcdef")`. Assertions:
1. Error is non-nil.
2. `errors.Is(err, ErrCompactAuthorityFromNewerRelease)`.
3. `err.Error()` contains `field_a_later_release_added` (case-sensitive).
4. Lower-cased message contains `newer`, and contains `upgrade`.

### Test: retired-field compatibility still wins (from compact_forward_authority)

Rule: the newer-release classifier does not capture retired fields.

If `compactRetiredStateFieldPaths` is empty, skip (`no retired compatibility fields to exercise`). The original takes
**one arbitrary** map entry (Go map order), the last `.`-segment of its path, builds
`errors.New("json: unknown field \"<segment>\"")`, and asserts `compactAuthorityFromNewerRelease(err)` is false.
Rewrite: do this for **every** entry (a strict superset; every entry passes today).

### Test: store still rejects a top-level `review_start` field (from compact_historical_compat)

Rule: `review_start` is retired only nested under `recovery`; at the state's top level it was never persisted and stays
strictly rejected.

Setup: `initSnapshotRepo`; `writeSnapshotFile(repo, "tracked.txt", "candidate\n")`; lineage
`top-level-review-start-lineage`; `newCompactTestState`; `CompactAuthoritativeStore(context.Background(), repo,
lineage)`; `store.Replace("", "review/start", state)` (fail on error). Then helper 7 on `store.StatePath()` with field
`review_start`.

Assertion: `store.Load()` returns an error whose text contains `unknown field "review_start"` (with the quotes).

---

## File 2: `compat_reclaim_history_test.go`

Replaces `legacy_history_opaque` and `compact_reclaim_classified_audit`. Theme: committed reclaim records are opaque
closed history: they decode, re-encode with their proof bytes intact, and never block live authority.

### Test: committed legacy repair records stay opaque readable history

Setup:
1. `repo := initSnapshotRepo(t)`; `base, _, err := reviewAuthorityRoot(context.Background(), repo)` (fail on error).
2. `quarantine := <base>/quarantine/legacy-alias-old-20260101T000000Z`; create `<quarantine>/residue` with
   `MkdirAll(…, 0o755)`.
3. Write `<quarantine>/reclaim-record.json` (mode 0644) with exactly these bytes, one line, then `\n`
   (`<Q>` = `filepath.ToSlash(quarantine)`, `<A64>` = 64 `a`s):

   `{"schema":"lsh.review-reclaim-record/v1","status":"committed","lineage_id":"legacy-old","reason":"retire","actor":"maintainer@example.com","reclaimed_at":"2026-01-01T00:00:00Z","source_path":"/gone","quarantine_path":"<Q>","residue":["HEAD"],"malformed_legacy_freeze":{"lineage_id":"legacy-old","operation":"review/freeze-findings"},"legacy_alias_repair":{"lineage_id":"legacy-old","head_revision":"sha256:<A64>","disposition":"quarantine-approved-historical-alias","operations":["review/validate-fix"]},"legacy_fix_scope_quarantine":{"lineage_id":"legacy-old","anomalies":[{"code":"complete_fix_scope_expansion"}]}}`

Assertions, in order:
1. `json.Unmarshal` of those bytes into `CompactReclaimRecord` succeeds.
2. `Status == CompactReclaimCommitted`, `LineageID == "legacy-old"`, and the raw fields `LegacyAliasRepair`,
   `MalformedLegacyFreeze`, `LegacyFixScopeQuarantine` are all non-empty.
3. `json.Marshal(record)` contains each of those three raw values byte for byte.
4. `quarantineDirectoryLineageMatches(<base>/quarantine, "legacy-alias-old-20260101T000000Z", "legacy-old")` is true.
5. Live authority beside it: `approvedCompactFixture(t, repo, "legacy-history-live")`; then
   `record2, _ := pristineReviewingFixture(t, repo, "legacy-history-abandon")`;
   `abandonAuthorized(t, context.Background(), repo, abandonFixtureRequest(record2))` returns no error.
6. `InventoryAuthority(context.Background(), repo)` returns no error, with `Complete` and `Authoritative` both true.
7. The record file still reads back byte-equal to the bytes written in step 3.

### Test: reclaim record preserves a historical classified-repair audit (lsh#6203)

Two cases (names `well-formed`, `malformed`); run both (order irrelevant). For each, `field` is:
- well-formed: `{"schema":"lsh.review-classified-authority-repair-audit/v1","route":"classified_authority_repair","assessment":{"schema":"lsh.review-authority-repair-assessment/v1","status":"eligible","counts":{"lineages":1}},"assessment_digest":"sha256:dd","request_digest":"sha256:ee"}`
- malformed: `"not-an-object"` (a JSON string, quotes included)

Payload: `{"schema":"lsh.review-reclaim-record/v1","status":"committed","lineage_id":"old","classified_authority_repair":` + field + `}`.

Assertions per case: unmarshal into `CompactReclaimRecord` succeeds; `ClassifiedAuthorityRepair` equals `field`
byte for byte; `json.Marshal(record)` succeeds and contains `"classified_authority_repair":` immediately followed by
`field`. Failure messages name the case.

---

## File 3: `compat_target_projection_test.go`

Replaces `projection_compatibility`. Pure functions, no git.

### Test: target projections compatible (table, 11 rows)

Calls `compactTargetProjectionsCompatible(existingKind, existingProjection, requestedKind, requestedProjection)` and
compares to `want`. `""` is the empty projection (the default).

| # | name | existing kind | existing proj. | requested kind | requested proj. | want |
|---|---|---|---|---|---|---|
| 1 | exact projection remains compatible | CurrentChanges | Staged | CurrentChanges | Staged | true |
| 2 | workspace alias accepts default workspace | CurrentChanges | Workspace | CurrentChanges | `""` | true |
| 3 | default workspace alias accepts workspace | BaseWorkspaceOverlay | `""` | BaseWorkspaceOverlay | Workspace | true |
| 4 | staged current changes accepts workspace current changes | CurrentChanges | Staged | CurrentChanges | Workspace | true |
| 5 | workspace current changes accepts staged current changes | CurrentChanges | Workspace | CurrentChanges | Staged | true |
| 6 | staged base diff accepts workspace base diff | BaseDiff | Staged | BaseDiff | Workspace | true |
| 7 | workspace base diff accepts staged base diff | BaseDiff | Workspace | BaseDiff | Staged | true |
| 8 | staged current changes accepts workspace base diff | CurrentChanges | Staged | BaseDiff | Workspace | true |
| 9 | workspace base diff accepts staged current changes | BaseDiff | Workspace | CurrentChanges | Staged | true |
| 10 | staged overlay does not accept workspace base diff | BaseWorkspaceOverlay | Staged | BaseDiff | Workspace | false |
| 11 | staged current changes does not accept workspace fix diff | CurrentChanges | Staged | FixDiff | Workspace | false |

Kinds are `Target<Name>` constants, projections `Projection<Name>`. One subtest per row, named by the row.

### Shared setup for the next two tests

`emptyProof = hashCanonical("lsh.intended-untracked/v1")`. `base` snapshot: kind `TargetCurrentChanges`, projection
`ProjectionStaged`, `BaseTree` = `base`, `CandidateTree` = `candidate`, `Paths` = `["tracked.go"]`, `PathsDigest` =
`digestPaths(["tracked.go"])`, `IntendedUntracked` = empty non-nil slice, `IntendedUntrackedProof` = `emptyProof`.
`state` = `CompactState` with `InitialSnapshot` and `CurrentSnapshot` = `base`, `GenesisPaths` = copy of base paths.
`requested` = copy of `state` with `InitialSnapshot` = `live`. `live` differs per test.

### Test: projection compatibility governance predicates

`live`: kind `TargetBaseDiff`, projection `ProjectionWorkspace`, same base tree, candidate tree, paths digest, a copy
of the paths and of `IntendedUntracked` (empty), same proof.

Assertions: `compactStartDeliveryScopeMatches(state, requested)` is true;
`compactLiveTargetMatchesValidatedSnapshot(state, live, true)` is true.

### Test: discovery exact candidate ignores intended-untracked side band

`live`: as above but `IntendedUntracked` = `["draft.md"]` and `IntendedUntrackedProof` = `different-proof`.

Assertions: `compactStartDeliveryScopeMatches(state, requested)` is **false**;
`compactLiveTargetMatchesValidatedSnapshot(state, live, true)` is true;
`compactLiveTargetMatchesValidatedSnapshot(state, live, false)` is **false**.

---

## File 4: `compat_repository_context_test.go`

Replaces `repository_context`. Theme: the historical rctx1 locator stays read-only; the rctx2 handle is an opaque
digest bound to the caller's repository and binding.

Constants: `ReviewRepositoryContextSchema` = `lsh.review-repository-context/v1`,
`reviewRepositoryContextV2HandlePrefix` = `rctx2_`, `reviewRepositoryContextV2DigestBytes` = 64. The rctx1 locator path
is `<HOME>/.lsh/review-contexts/v1/<handle>.json`.

**HOME ordering invariant.** The rctx1 fixture overrides `HOME` with `t.Setenv`; the rctx2 round-trip test asserts
that `<HOME>/.lsh/review-contexts` does **not** exist under the process-wide TestMain HOME. Keep the override, or the
second test becomes order-dependent. Neither test may use `t.Parallel()`.

### Local helpers

1. **Historical rctx1 fixture** `(t, lineage) (repo string, binding ReviewRepositoryContextBinding)`: `home :=
   t.TempDir()`; `t.Setenv("HOME", home)` and `t.Setenv("USERPROFILE", home)`; `repo := initSnapshotRepo(t)`;
   `record, _ := pristineReviewingFixture(t, repo, lineage)`; binding = `LineageID` = `record.State.LineageID`,
   `TargetIdentity` = `record.State.InitialSnapshot.Identity`, `Revision` = `record.State.CapturePhaseRevision`.
2. **Seed an archived rctx1 locator** `(ctx, repo, binding) (handle string, err error)` (original name
   `DeriveHistoricalReviewRepositoryContextHandle`; production no longer writes rctx1 locators, so the test does):
   `identity := reviewRepositoryIdentity(ctx, repo)`; `handle := reviewRepositoryContextHandle(binding, identity)`;
   `path := reviewRepositoryContextPath(handle)`; `MkdirAll(dir(path), 0o700)`; write `json.Marshal` of a
   `reviewRepositoryContextFile` with `Schema` = `ReviewRepositoryContextSchema`, `Handle`, `LineageID`,
   `TargetIdentity`, `Revision` from the binding, and `RepositoryIdentity`, `RepositoryRoot`, `GitCommonDir`, `GitDir`
   from the identity (`TargetedValidation` nil, so omitted), plus `\n`, mode 0600. Every failure is **returned**, not
   fatal. Returns the handle.
3. **Binding from a capture fixture** (inline in the original; a helper is fine): load `fixture.store`, binding =
   `LineageID`, `InitialSnapshot.Identity`, `CapturePhaseRevision` of the loaded state.

### Test: historical rctx1 context is read-only

`repo, binding := helper1(t, "historical-rctx1")`; `handle := helper2(t.Context(), repo, binding)` (fail on error).
Read the locator bytes at `$HOME/.lsh/review-contexts/v1/<handle>.json` (`os.Getenv("HOME")`, the overridden one).

Assertions:
1. `ResolveHistoricalReviewRepositoryContextBinding(t.Context(), handle)` returns no error, root == `repo`, binding ==
   `binding`.
2. `ResolveReviewRepositoryContext(t.Context(), repo, handle, binding)` returns an error (the current lifecycle
   resolver rejects rctx1).
3. The locator file reads back without error and byte-equal to before.

### Test: rctx2 handle is an opaque digest that carries no path

`fixture := newCompactReviewerCaptureFixture(t, "rctx2-opaque")`; binding via helper 3;
`handle := deriveReviewRepositoryContextV2Token(t.Context(), fixture.store.repo, binding)` (fail on error).

Assertions:
1. `validReviewRepositoryContextV2Handle(handle)` is true.
2. `len(handle) == len("rctx2_") + 64` (70).
3. Open `OpenRepositoryIdentityLease(t.Context(), fixture.store.repo)`; if it succeeds, take `RepositoryRoot`,
   `GitCommonDir`, `GitDir` of `lease.Identity()` (if it fails, those are empty and skipped). For each non-empty value
   among those three, `os.Getenv("HOME")`, and the literal `C:\\` (two backslashes): the handle must not contain it.
4. Base64 (raw URL alphabet, no padding) decoding of the handle minus `rctx2_`: if it decodes, the result must not be
   valid JSON.
5. Hex decoding of the handle minus `rctx2_` succeeds, is exactly 32 bytes (`sha256.Size`), and is not valid JSON.

### Test: rctx2 handle resolves against the caller repository without mutation

`fixture := newCompactReviewerCaptureFixture(t, "rctx2-round-trip")`; `before := fixture.store.Load()`; binding from
`before`; `stateBefore := ReadFile(fixture.store.StatePath())`; `handle := deriveReviewRepositoryContextV2Token(…)`.

Assertions, in order:
1. `resolveReviewRepositoryContextV2Token(t.Context(), fixture.store.repo, handle, binding)`: no error, root ==
   `fixture.store.repo`, returned binding == `binding`.
2. The state file is byte-equal to `stateBefore` (resolution does not mutate authority).
3. `fixture.store.CaptureAdmittedReviewerResult(t.Context(), fixture.request)` succeeds; reload: record `Revision`
   differs from `before.Revision`, and `State.CapturePhaseRevision` still equals `binding.Revision`.
4. Resolve again with the same handle and binding: same result as 1.
5. `os.Stat(<HOME>/.lsh/review-contexts)` (process HOME) fails with `errors.Is(err, os.ErrNotExist)`: rctx2 never
   creates a v1 locator.

### Test: rctx2 handle refuses tamper and confinement without mutation (10 subtests)

`fixture := newCompactReviewerCaptureFixture(t, "rctx2-refusals")`; binding from a load; `handle` derived as above;
`other := initSnapshotRepo(t)`; `digest := handle minus "rctx2_"`.

Each row overrides at most one input; an empty field means "use the default" (repo = `fixture.store.repo`, handle =
`handle`, binding = `binding`):

| # | subtest | override |
|---|---|---|
| 1 | unknown prefix | handle = `rctx3_` + digest |
| 2 | malformed alphabet | handle = `rctx2_` + 64 `%` |
| 3 | uppercase digest | handle = `rctx2_` + upper-case(digest) |
| 4 | truncated digest | handle = `rctx2_` + digest without its last character |
| 5 | oversized digest | handle = handle + `a` |
| 6 | wrong repository | repo = `other` |
| 7 | traversal | repo = `fixture.store.repo` + path separator + `..` |
| 8 | wrong lineage | binding.LineageID = `rctx2-wrong-lineage` (other fields kept) |
| 9 | wrong target | binding.TargetIdentity = `hash("rctx2-wrong-target")` |
| 10 | stale phase | binding.Revision = `hash("rctx2-stale-phase")` |

Per subtest: read the state file; call `resolveReviewRepositoryContextV2Token(t.Context(), repo, handle, binding)`.
Assertions: error non-nil, root `""`, returned binding is the zero value; the error text contains neither
`fixture.store.repo` nor `other`; the state file is byte-equal to before.

### Test: rctx2 handle rejects a moved worktree

`fixture := newCompactReviewerCaptureFixture(t, "rctx2-moved-worktree")`; binding and handle as above.
`moved := fixture.store.repo + "-moved"`; `os.Rename(repo, moved)`; register a cleanup that renames it back and
reports failure with `t.Errorf` (`restore moved worktree: …`).

Assertions: `resolveReviewRepositoryContextV2Token(t.Context(), moved, handle, binding)` returns an error, root `""`,
zero binding; the error text contains neither the original repo path nor `moved`.

---

## File 5: `compat_correction_budget_test.go`

Replaces `compact_floor_two_budget`. Theme (#2247): new states get the `floor_two` correction-budget policy; historical
policy-less states keep validating under the legacy formula, byte for byte.

Production: `CorrectionBudget(n) (int, error)` (legacy), `CompactCorrectionBudget(n) (int, error)` (floor two),
`CorrectionBudgetPolicyFloorTwo` = `floor_two`, `NewCompactState(Start)`, `CompactState.Validate`,
`validateCompactSuccessor(previousRevision, previous, next, operation)`, `ErrInvalidSuccessor`,
`EmptyFixDeltaHash`, `supportedLenses`.

### Local helper: valid compact snapshot `(t, lines int) Snapshot`

`initSnapshotRepo` (a fresh repo per call); write `tracked.txt` = `base\n` followed by `lines` copies of `line\n`;
`SnapshotBuilder{Repo: repo}.Build(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: []})`
(empty non-nil slice); fail on error.

### Shared hand-built state ("H-state")

Used by three tests: `Schema` = `CompactStateSchema`, `Generation` = 1, `State` = `StateReviewing`, `InitialSnapshot`
and `CurrentSnapshot` = helper snapshot (two separate helper calls in two tests; one shared value in the successor
test), `GenesisPaths` = `["tracked.txt"]` (successor test: a copy of `snapshot.Paths`), `RiskLevel` = `RiskHigh`,
`SelectedLenses` = `supportedLenses`, `AdmittedRoleResults` = empty non-nil, `FixFindingIDs` = empty non-nil,
`FixDeltaHash` = `EmptyFixDeltaHash`. Lineage, policy hash, lines, budget and policy vary per test.

### Test: floor-two budget grants an atomic replacement for a one-line candidate

`initSnapshotRepo`; `tracked.txt` = `candidate\n`; build the `TargetCurrentChanges` snapshot (empty intended);
`risk, lines := ClassifySnapshotRisk`; `legacy, _ := CorrectionBudget(lines)`; lenses: medium → `[LensReliability]`,
high → copy of `supportedLenses`, else empty. `NewCompactState(Start{LineageID: "floor-two-one-line", Mode:
ModeOrdinaryBounded, Generation: 1, Snapshot, PolicyHash: hash("a"), RiskLevel: risk, SelectedLenses: lenses,
OriginalChangedLines: &lines})` (fatal on error).

Assertions (the first three are non-fatal `t.Errorf` in the original; either is fine):
1. `CorrectionBudget >= 2`.
2. `CorrectionBudget >= legacy`.
3. `CorrectionBudgetPolicy == "floor_two"`.
4. `state.Validate()` is nil.
5. Persist: `CompactAuthoritativeStore(context.Background(), repo, lineage)`, `Replace("", "review/start", state)`
   returns `revision`; read the state file; `Load()`: loaded `Revision == revision`, loaded policy `floor_two`, and
   the file contains `"correction_budget_policy": "floor_two"` (space after the colon).

### Test: floor-two budget preserves legacy historical state validation (4 subtests)

H-state with lineage `legacy-budget-lineage`, `PolicyHash` = `hash("b")`, `OriginalChangedLines` = lines,
`CorrectionBudget` = budget, `CorrectionBudgetPolicy` empty (historical), snapshots from the helper with `lines`.

| subtest | lines | budget | `Validate()` |
|---|---:|---:|---|
| one-line historical budget one | 1 | 1 | nil |
| two-line historical budget one | 2 | 1 | nil |
| five-line historical budget three | 5 | 3 | nil |
| one-line historical budget two is not legacy | 1 | 2 | error |

### Test: floor-two budget rejects an unknown policy

H-state, lineage `unknown-policy-lineage`, `hash("c")`, lines 4 (helper snapshots with 4), budget 2, policy
`floor_three`. `Validate()` returns an error whose text contains `policy`.

### Test: successor rejects budget-policy drift when the numeric budget coincides

`snapshot := helper(4)`; `CorrectionBudget(4)` and `CompactCorrectionBudget(4)` both succeed and must be equal (else
fail `test setup budgets differ`; both are 2). `previous` = H-state, lineage `policy-immutable`, `hash("policy-immutable")`,
lines 4, budget = that value, policy `floor_two`. For policy in `""` then `floor_three`: `next` = copy of previous with
`State` = `StateCorrectionRequired` and that policy; `validateCompactSuccessor("sha256:" + 64 a's, previous, next,
"review/complete-review")` must satisfy `errors.Is(err, ErrInvalidSuccessor)`.

### Test: historical policy-less persistence preserves bytes and revision

`initSnapshotRepo`; `tracked.txt` = `candidate\n`; `newCompactTestState(t, repo, "historical-policyless-round-trip")`;
set `CorrectionBudget` = `CorrectionBudget(OriginalChangedLines)` (legacy) and `CorrectionBudgetPolicy` = `""`.
`Validate()` nil. Persist with `Replace("", "review/start", state)` → `revision`; read file (`before`); `Load()`; read
file (`after`). Assertions: loaded `Revision == revision`, loaded policy `""`, `before` byte-equal `after`.

### Test: one-line replacement accounting

`CompactCorrectionBudget(1)` succeeds and is `>= 2`; a replacement of 2 changed lines (one addition plus one deletion)
is `<=` that budget.

### Test: compact correction budget boundaries (14 rows + negative)

`CompactCorrectionBudget(original)` returns no error and `want`:

| original | 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 196 | 399 | 400 | 401 | 867 |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| want | 0 | 2 | 2 | 2 | 2 | 3 | 3 | 4 | 4 | 98 | 200 | 200 | 200 | 200 |

The original runs each row as an unnamed subtest; naming them by `original` is fine. Then
`CompactCorrectionBudget(-1)` returns an error.

---

## File 6: `compat_causality_test.go`

Replaces `compact_causality`. Theme: candidate causality is bounded to genesis locations; the derived view downgrades
causality that admission did not record; a historical record loads without rewrite.

### Local helper: persist historical completed state `(t, repo, lineage) (CompactStore, CompactRecord, []byte)`

`newCompactTestState(t, repo, lineage)`; `state, store := startReviewingCompactAuthority(t, repo, state)`; finding F =
`ID` `R3-001`, `Lens` `reliability` (the literal, not the `review-reliability` constant), `Location` `tracked.txt:1`,
`Severity` `CRITICAL`, `Claim` `observable failure`, `ProofRefs` `["candidate failure"]`, `EvidenceClass`
`EvidenceDeterministic`, `CausalDisposition` `CausalIntroduced`. `state, _ = captureAndCompleteCompactReview(t, store,
state, input)` with `LensResults` = one result (`LensReliability`, findings `[F]`, evidence `["reviewed exact
candidate"]`) and `Classifications` = one entry (`FindingID` `R3-001`, `Class` deterministic, `Causality` introduced,
`Proof` `candidate failure`). Then `record, payload := makeCompactRecord(state)` (fatal `build historical record: …`)
and write `payload` to `store.StatePath()` with `writeAtomic(path, payload, 0o644)`, bypassing `Replace`. Return store,
record, payload.

### Test: compact review bounds candidate causality to genesis locations (13 subtests)

Per subtest: `initSnapshotRepo`; `tracked.txt` = `candidate\n`; `newCompactTestState(…, "causal-scope")`;
`state, store := startReviewingCompactAuthority`. Finding = `ID` `R3-001`, `Lens` `reliability`, `Location` = row
location, `Severity` `CRITICAL`, `Claim` `observable failure`, `ProofRefs` `["defect reproduced"]`, `EvidenceClass` =
row class, `CausalDisposition` = row causality.

Three branches, chosen in this order:

**Branch A, location is not exactly `tracked.txt:1`.** Active capture refuses the out-of-scope location:
`store.CaptureAdmittedReviewerResult(t.Context(), compactLensCaptureRequest(t, store, state, 0, finding))` returns an
error; `requireCompactRoleCount(t, store, 0)` returns a record whose `State.CapturePhaseRevision` equals
`state.CapturePhaseRevision`. Nothing else is checked (the original rows carry expected routing values here that are
never asserted).

**Branch B, row requires a refuter.** `captureCompactLens(t, store, state, 0, finding)`; `record :=
requireCompactRoleCount(t, store, 1)`; `view := record.State.CompactReviewView()` (no error);
`record.State.CompleteReview(CompactReviewInput{LensResults: view.LensResults})` returns an error.

**Branch C, otherwise.** `state, _ = captureAndCompleteCompactReview(t, store, state, input)` with `LensResults` =
one result (`LensReliability`, `[finding]`, evidence `["reviewed exact candidate"]`), `Classifications` = one entry
(`R3-001`, row class, row causality, `Proof` `defect reproduced`), `RefuterOutcomes` = row refuter (nil when none).
`view := state.CompactReviewView()` (no error). Assert all of: `state.State` == want state;
`view.Classifications["R3-001"].Causality` == want causality; `view.Outcomes["R3-001"]` == want outcome;
`len(state.FixFindingIDs) == 1` iff want fix; `len(view.FollowUps) == 1` iff want follow-up.

Rows (class D = `EvidenceDeterministic`, I = `EvidenceInferential`; causality constants `Causal<Name>`):

| # | subtest | location | causality | class | branch | expected |
|---|---|---|---|---|---|---|
| 1 | missing location | `""` | Introduced | D | A | refused |
| 2 | malformed location | `tracked.txt` | BehaviorActivated | D | A | refused |
| 3 | absolute location | `/tracked.txt:1` | Worsened | D | A | refused |
| 4 | windows absolute location | `C:/tracked.txt:1` | Worsened | D | A | refused |
| 5 | traversal location | `../tracked.txt:1` | Introduced | D | A | refused |
| 6 | outside genesis | `legacy/unsafe.go:5` | BehaviorActivated | D | A | refused |
| 7 | in genesis introduced | `tracked.txt:1` | Introduced | D | C | `StateCorrectionRequired`, Introduced, `OutcomeCorroborated`, fix yes, follow-up no |
| 8 | pre-existing remains follow-up | `legacy/unsafe.go:5` | PreExisting | D | A | refused |
| 9 | base-only remains follow-up | `legacy/unsafe.go:5` | BaseOnly | D | A | refused |
| 10 | explicit unknown remains escalated | `tracked.txt:1` | Unknown | D | C | `StateEscalated`, Unknown, `OutcomeInconclusive`, fix no, follow-up no |
| 11 | in genesis inferential requires refuter | `tracked.txt:1` | Introduced | I | B | completion refused |
| 12 | in genesis inferential uses one refuter | `tracked.txt:1` | Introduced | I | C, refuter = one `EvidenceResult{FindingID: "R3-001", Outcome: OutcomeCorroborated, Proof: "independent reproduction"}` | `StateCorrectionRequired`, Introduced, `OutcomeCorroborated`, fix yes, follow-up no |
| 13 | in genesis inferential refuter inconclusive routes to correction | `tracked.txt:1` | Introduced | I | C, refuter = one `EvidenceResult{FindingID: "R3-001", Outcome: OutcomeInconclusive, Proof: "could not disprove"}` | `StateCorrectionRequired`, Introduced, `OutcomeInconclusive`, fix yes, follow-up no |

(The original's dead expectations for branch-A rows were: rows 1 to 6 escalated/unknown/inconclusive; rows 8 and 9
validating/their own causality/`OutcomeInfo`/follow-up. They are not asserted and need not be kept.)

### Test: compact review view downgrades candidate causality missing from admission

`fixture := newCompactReviewerCaptureFixture(t, "derived-view-admission-causality")`;
`fixture.store.CaptureAdmittedReviewerResult(t.Context(), fixture.request)` succeeds; `record :=
requireCompactRoleCount(t, fixture.store, 1)`; `state := record.State`; `entry := state.AdmittedRoleResults[0]`;
decode `entry.Value` into `compactAdmittedReviewerResult` (the envelope).

Forge an admitted result whose admission omits the causal finding:
1. Finding F = `ID` `R3-001`, `Lens` `LensReliability`, `Location` `internal/a.go:1`, `Severity` `CRITICAL`, `Claim`
   `candidate defect`, `ProofRefs` `["internal/a.go:1"]`, deterministic, introduced.
2. `result := CanonicalCompactLensResult(LensResult{Lens: LensReliability, Findings: [F], Evidence:
   ["internal/a.go:1 inspected"]})` (no error).
3. `payload := json.Marshal(compactProviderReviewerResult{SubjectHash: envelope.Subject.SubjectHash, Inspection:
   fixture.request.Inspection, Lens: result.Lens, Findings: result.Findings, Evidence: result.Evidence})`.
4. On the envelope: `Result` = payload; `Admission.ResultHash` = `result.ResultHash`; `Admission.RawSHA256` =
   `payloadSHA256(payload + "\n")`; `Admission.CanonicalSHA256` = the same; `Admission.CandidateCausalFindingIDs` =
   empty non-nil list.
5. `entry.Value` = `json.Marshal(envelope)`; `entry.ArtifactDigest` = `compactPreservedPayloadDigest(entry.Value +
   "\n")`; `entry.ResultHash` = `result.ResultHash`; `state.AdmittedRoleResults` = `[entry]` (in memory only).

Assertions: `state.CompactReviewView()` returns no error; `view.Classifications["R3-001"].Causality == CausalUnknown`,
`view.Outcomes["R3-001"] == OutcomeInconclusive`, `len(view.FixFindingIDs) == 0`.

### Test: store loads historical out-of-genesis causality without rewrite

`initSnapshotRepo`; `tracked.txt` = `candidate\n`; `store, record, payload := helper(t, repo,
"historical-causal-scope")`. `loaded, loadErr := store.Load()`; `after, readErr := ReadFile(store.StatePath())`.
Assertions: both errors nil; `after` byte-equal `payload`; `loaded.Revision == record.Revision`.

---

## File 7: `compat_frozen_candidate_test.go`

Replaces `frozen_candidate_context`. Theme: the frozen candidate context and the prepared inspector read immutable
trees, with a canonical manifest, isolated from hostile git configuration, attributes, locale and the live worktree;
the manifest JSON and digest stay compatible with published values.

Production: `isGeneratedCandidatePath`, `ChangedPathManifestEntry` (fields `Path`, `Status`, `OldMode`, `NewMode`,
`Deleted`, `TypeChanged`, `ModeOnly`, `IntendedUntracked`, `Generated`), `ChangedPathManifestDigest`,
`SnapshotBuilder{Repo}.Build / FrozenCandidateContext / InspectCandidate(ctx, snapshot, operation, pathIndex, side) /
DiffStats / PrepareCandidateInspector`, `*PreparedCandidateInspector` (`FrozenCandidateContext()`, `Inspect(ctx,
operation, pathIndex, side)`, `Close()`, unexported field `cleanup func() error`), `FrozenCandidateContext` (fields
`BaseTree`, `CandidateTree`, `ChangedPathManifest`, `RenamePairs map[string]renamePairInfo`), `renamePairInfo`
(field `partner`), `CandidatePath{Added,Modified,Deleted,TypeChanged}`, `isolatedImmutableTreeGit(ctx, repo) (env,
cleanup, err)`, `runGitIsolated(ctx, repo, env, stdin, args...)`, package vars `gitCommandContext` (signature of
`exec.CommandContext`) and `gitProcessTreeStarter func(*exec.Cmd) (func() error, error)`, `gitObjectFormat(ctx, repo)`,
`gitShowObjectFormatMu` (mutex) guarding `gitShowObjectFormatUnsupported` (bool).

Tests that swap a package var (`gitCommandContext`, `gitProcessTreeStarter`) or set env must not run in parallel, and
must restore the original in `t.Cleanup`.

### Local helpers

1. **`preparedCandidateSnapshot(t) (string, Snapshot)`** — keep this exact name and signature (used by
   `rt_t8_contract_test.go`). `initSnapshotRepo`; write `one.txt` and `two.txt` = `base\n`; `git add -- one.txt
   two.txt`; `git commit -m base`; write `one.txt` = `candidate one.txt\n`, `two.txt` = `candidate two.txt\n`; add;
   `git commit -m candidate`; `Build(t.Context(), Target{Kind: TargetExactRevision, Revision: <trimmed rev-parse
   HEAD>})` (fatal on error). Returns repo and snapshot. Result: two modified paths, `one.txt` first.
2. **`resetGitObjectFormatCapabilityCache(t)`** — keep this exact name and signature (used by `rt_t8_contract_test.go`).
   Under `gitShowObjectFormatMu`: save `gitShowObjectFormatUnsupported`, set it false. Cleanup: under the mutex,
   restore the saved value.
3. **Git with stdin** `(t, repo, input []byte, args...) string`: `git -C <repo> <args>` with `input` on stdin;
   combined output returned untrimmed; fatal `git <args>: <err>\n<output>`.
4. **Manifest paths** `(entries) []string`: the `Path` of each entry, in order (length = len(entries), non-nil).
5. **Isolated path diff** `(t, repo, frozen, logicalPath) []byte`: `isolatedImmutableTreeGit(context.Background(),
   repo)` (fatal on error), cleanup registered (error ignored); run through `runGitIsolated(context.Background(), repo,
   env, nil, args...)` with args, in order: `--no-pager diff-tree -p --binary --full-index --no-color --no-renames
   --no-ext-diff --no-textconv --diff-algorithm=myers --no-indent-heuristic --unified=3 --ignore-submodules=none
   --src-prefix=a/ --dst-prefix=b/ <BaseTree> <CandidateTree> --`, then `:(literal)<logicalPath>` only when
   `logicalPath` is non-empty. Fatal on error; return output.
6. **Ordered path diff** `(t, repo, frozen) []byte`: concatenation of helper 5 for each manifest entry's path, in
   manifest order.
7. **Porcelain path diff** `(t, repo, frozen, logicalPath) []byte`: plain `exec.Command("git", …)` (not isolated)
   with args `-C <repo> --no-pager diff --binary --full-index --no-color --no-renames --no-ext-diff --no-textconv
   --diff-algorithm=myers --no-indent-heuristic --unified=3 --ignore-submodules=none --src-prefix=a/ --dst-prefix=b/
   <BaseTree> <CandidateTree> -- :(literal)<logicalPath>`; combined output; fatal on error.
8. **Hostile git config file** `(t, path, attributesFile)`: four `git config --file <path> <key> <value>` calls, in
   order: `core.attributesFile` = attributesFile, `diff.external` = `false`, `diff.algorithm` = `minimal`,
   `diff.context` = `0`. Fatal on error with the key and output.
9. **Rename fixture** `(t) (repo, inspector *PreparedCandidateInspector, oldIndex, newIndex, unrelatedAddedIndex,
   unrelatedDeletedIndex int)`: `requireSnapshotGit`; `initSnapshotRepo`; write `moved-source.txt` = `line one\nline
   two\nline three\n` and `stays-deleted.txt` = `unrelated content to delete\n`; add both; commit `base`; `git mv
   moved-source.txt moved-destination.txt`; `git rm -- stays-deleted.txt`; write `unrelated-add.txt` = `unrelated
   content to add\n`; `git add -A --`. Build `Target{Kind: TargetCurrentChanges, Projection: ProjectionStaged,
   IntendedUntracked: []}`; `PrepareCandidateInspector(context.Background(), snapshot)`; register `Close` in cleanup.
   Return the manifest index of `moved-source.txt`, `moved-destination.txt`, `unrelated-add.txt`,
   `stays-deleted.txt` (fatal `manifest is missing …` if any is absent).
10. **Show-object-format-rejecting git shim** `(t)`: `exec.LookPath("git")` (skip `git is unavailable` on error);
    write an executable `/bin/sh` script named `git` (mode 0700) into a fresh temp dir. Behavior: if any argument
    equals `--show-object-format`, print that argument and a newline to stdout and exit 0 (what git < 2.38 does);
    otherwise `exec "$LSH_TEST_REAL_GIT" "$@"`. `t.Setenv("LSH_TEST_REAL_GIT", <real git>)`; `t.Setenv("PATH",
    <shim dir> + list separator + old PATH)`.
11. **Empty-regular-file check** (a closure inside the attributes test; may be a helper) `(carrier, path) error`:
    `""` → `<carrier> is missing`; `os.DevNull` → `<carrier> still uses os.DevNull`; stat error → that error; not a
    regular file or size ≠ 0 → `<carrier> is not an empty regular file`; else nil.

### Test: generated candidate path recognizes explicit basenames and golden files (10 rows)

`isGeneratedCandidatePath(path)` == want; one subtest per row:

| subtest | path | want |
|---|---|---|
| root package lock | `package-lock.json` | true |
| nested npm shrinkwrap | `web/npm-shrinkwrap.json` | true |
| nested pnpm lock | `packages/app/pnpm-lock.yaml` | true |
| nested yarn lock | `frontend/yarn.lock` | true |
| root go sum | `go.sum` | true |
| nested cargo lock | `rust/Cargo.lock` | true |
| existing golden rule | `internal/testdata/golden/rendered.golden` | true |
| go module near miss | `go.mod` | false |
| lockfile suffix near miss | `docs/yarn.lock.example` | false |
| lockfile prefix near miss | `package-lock.json.bak` | false |

### Test: changed-path manifest `generated` field preserves legacy JSON and digest

Legacy JSON (exact, one line):
`[{"path":"tracked.txt","status":"M","old_mode":"100644","new_mode":"100644","deleted":false,"type_changed":false,"mode_only":false,"intended_untracked":false}]`

Assertions: it decodes into `[]ChangedPathManifestEntry`; `json.Marshal` of the result equals the legacy JSON exactly
(no `generated` key when false); `ChangedPathManifestDigest(entries)` returns no error and exactly
`sha256:8bd4b582a3c47b04dc49eb4d921cb51eea66dc1e55cc4ff8eab63dd8c6469ea3`. Then set `entries[0].Generated = true`:
`json.Marshal` succeeds and contains `"generated":true`.

### Test: frozen candidate context uses immutable trees and a canonical manifest

`requireSnapshotGit`; `initSnapshotRepo`. Base additions: `binary.bin` = bytes `base` NUL `binary` LF;
`docs/naïve guide.md` (with the non-ASCII `ï`, U+00EF) = `unchanged reference target\n`; `mode.sh` =
`#!/bin/sh\necho stable\n`; `type-entry` = `regular\n`; `git add -- <those four>`; `git commit -m "add context
fixtures"`.

Candidate: write `added.txt` = `added\n`, `tracked.txt` = `changed\n`; write `binary.bin` = bytes `changed` NUL
`binary` 0x01 LF (mode 0644); remove `deleted.txt`; `git add -A --`; `git update-index --chmod=+x -- mode.sh`; blob =
trimmed helper 3 with input `destination.txt` (no newline) and args `hash-object -w --stdin`; `git update-index
--cacheinfo 120000,<blob>,type-entry` (type change to a symlink); `baseCommit` = trimmed `rev-parse HEAD` (the "add
context fixtures" commit); `git update-index --add --cacheinfo 160000,<baseCommit>,vendor/submodule` (a gitlink);
`git commit -m candidate`; `candidateCommit` = trimmed `rev-parse HEAD`.

`snapshot := Build(context.Background(), Target{Kind: TargetExactRevision, Revision: candidateCommit})`;
`baseline := SnapshotBuilder{Repo: repo}.FrozenCandidateContext(context.Background(), snapshot)` (fatal on errors).

Assertions:
1. `baseline.BaseTree == snapshot.BaseTree` and `baseline.CandidateTree == snapshot.CandidateTree`.
2. `baselineDiff` := helper 6; it equals helper 5 with empty path (ordered path-scoped diffs rebuild the whole diff).
3. `baseline.ChangedPathManifest` deep-equals, in this order (unlisted booleans false):

   | Path | Status | OldMode | NewMode | flags |
   |---|---|---|---|---|
   | `added.txt` | Added | `000000` | `100644` | |
   | `binary.bin` | Modified | `100644` | `100644` | |
   | `deleted.txt` | Deleted | `100644` | `000000` | Deleted |
   | `mode.sh` | Modified | `100644` | `100755` | ModeOnly |
   | `tracked.txt` | Modified | `100644` | `100644` | |
   | `type-entry` | TypeChanged | `100644` | `120000` | TypeChanged |
   | `vendor/submodule` | Added | `000000` | `160000` | |

4. Manifest paths (helper 4) deep-equal `snapshot.Paths`.
5. `baselineDiff` contains each of (non-fatal per marker in the original): `diff --git a/added.txt b/added.txt`;
   `GIT binary patch`; `deleted file mode 100644`; `old mode 100644\nnew mode 100755`; `diff --git a/type-entry
   b/type-entry\ndeleted file mode 100644`; `diff --git a/type-entry b/type-entry\nnew file mode 120000`; `new file
   mode 160000`.
6. `baselineDiff` does not contain the absolute repo path.
7. Hostile replay: set in the repo's config (`git config <key> <value>`): `color.ui` `always`, `diff.algorithm`
   `minimal`, `diff.context` `0`, `diff.external` `false`, `diff.indentHeuristic` `true`, `diff.mnemonicPrefix` `true`,
   `diff.noprefix` `true`; overwrite `tracked.txt` = `live workspace mutation\n`. `FrozenCandidateContext` again: no
   error, deep-equal to `baseline`; helper 6 on the replay is byte-equal to `baselineDiff`.

### Test: frozen candidate context marks intended-untracked and supports an empty candidate (2 subtests)

`requireSnapshotGit` at the top.

- **`intended untracked`**: `initSnapshotRepo`; write untracked `intended.txt` = `reviewed untracked\n`; Build
  `Target{Kind: TargetCurrentChanges, Projection: ProjectionWorkspace, IntendedUntracked: ["intended.txt"]}`;
  `FrozenCandidateContext`. Manifest deep-equals one entry: `intended.txt`, Added, `000000`, `100644`,
  `IntendedUntracked` true. Helper 6 output contains `+reviewed untracked`.
- **`empty candidate`**: `initSnapshotRepo` (clean); Build `Target{Kind: TargetBaseDiff, Projection:
  ProjectionWorkspace, BaseRef: "HEAD", IntendedUntracked: []}`; `FrozenCandidateContext`. Helper 6 output is empty;
  the manifest is **non-nil** and has length 0.

### Test: reviewer diff uses literal manifest paths

`requireSnapshotGit`; `initSnapshotRepo`. Paths, in this order: `literal*.txt`, `literal-one.txt`, `literal?.txt`,
`literal1.txt`, `literal[1].txt`, `:(top)magic.txt`, `magic.txt`. For version `base` then `candidate`: for each path,
blob = trimmed helper 3 with input `<version> <path>\n` and `hash-object -w --stdin`; `git update-index --add
--cacheinfo 100644,<blob>,<path>`; after all paths, `git commit -m <version>` (index only; the worktree never holds
these files). Build `TargetExactRevision` at trimmed `rev-parse HEAD`; `FrozenCandidateContext`.

Assertions: manifest length 7; for each entry, helper 5 with its path contains exactly one `diff --git ` and contains
`+candidate <path>`; helper 6 output equals helper 5 with empty path.

### Test: reviewer diff uses a regular attributes file and ignores mutable sources

`requireSnapshotGit`; `initSnapshotRepo`; `attribute-target.txt` = `base\n`, add, commit `base`; then `candidate\n`,
add, commit `candidate`; Build `TargetExactRevision` at HEAD; `frozen := FrozenCandidateContext`;
`baseline := InspectCandidate(context.Background(), snapshot, "patch", 0, "")`. Assert `baseline` contains
`+candidate` and does not contain `GIT binary patch`.

Hostile sources (all mark the file binary):
- `attributes` = `<TempDir>/attributes` with `attribute-target.txt binary\n` (0644); repo config
  `core.attributesFile` = that path.
- Two config files, `<TempDir>/global.gitconfig` and `<TempDir>/system.gitconfig` (separate temp dirs), each written
  by helper 8 pointing at `attributes`; `GIT_CONFIG_GLOBAL` = the global one, `GIT_CONFIG_SYSTEM` = the system one.
- `<repo>/.git/info/attributes` = `attribute-target.txt binary\n`; worktree `.gitattributes` (uncommitted) = same text.
- Env: `GIT_ATTR_SOURCE=HEAD`, `GIT_CONFIG_COUNT=1`, `GIT_CONFIG_KEY_0=core.attributesFile`,
  `GIT_CONFIG_VALUE_0=<attributes>`.

Observer: replace `gitProcessTreeStarter` (restore in cleanup) with a wrapper that, for each command, scans
`command.Args` for arguments starting with `core.attributesFile=`. For each such argument: mark "observed"; run helper
11 with carrier `core.attributesFile` on the value after `=`; then for prefix `GIT_CONFIG_SYSTEM=` and
`GIT_CONFIG_GLOBAL=`, find the first matching entry in `command.Env` and run helper 11 on its value (carrier = the name
without `=`), or record `<NAME> is missing` when absent. Any failure is stored (last one wins). Always delegate to
the original starter.

`replayed := InspectCandidate(…, "patch", 0, "")`. Assertions, in order: no error; observed is true (fatal
`isolated candidate inspection did not run core.attributesFile`); no stored carrier failure; `replayed` byte-equals
`baseline`; helper 7 for `attribute-target.txt` differs from `baseline` and contains `GIT binary patch` (proves the
hostile setup actually bites porcelain git).

### Test: frozen context isolates all git attributes, config and locale

`requireSnapshotGit`; `initSnapshotRepo`; commit `.gitattributes` = `attribute-target.txt binary\n` and
`attribute-target.txt` = `base\n` (`git add -- .gitattributes attribute-target.txt`, commit `add committed
attributes`); then `attribute-target.txt` = `candidate\n`, add, commit `candidate`; Build `TargetExactRevision` at
HEAD. `baseline := FrozenCandidateContext`; `baselineStats := DiffStats(context.Background(), snapshot)`.

Hostile sources: `globalAttributes` = `<TempDir>/global-attributes` with `attribute-target.txt binary\n`; `<TempDir>/gitconfig`
by helper 8 pointing at it, set as `GIT_CONFIG_GLOBAL`; `GIT_DIFF_OPTS=--unified=0`; `LC_ALL` and `LANG` =
`hostile_INVALID.UTF-8`; repo config `core.attributesFile` = globalAttributes, `diff.algorithm` = `patience`,
`diff.context` = `0`; `.git/info/attributes` = `attribute-target.txt binary\n`; worktree `.gitattributes` =
`attribute-target.txt -diff\n`; `GIT_CONFIG_COUNT=2`, `GIT_CONFIG_KEY_0=core.attributesFile`,
`GIT_CONFIG_VALUE_0=<globalAttributes>`, `GIT_CONFIG_KEY_1=diff.noprefix`, `GIT_CONFIG_VALUE_1=true`;
`GIT_ATTR_SOURCE=HEAD`.

Assertions: `FrozenCandidateContext` again: no error, deep-equal `baseline`; `DiffStats` again: no error, deep-equal
`baselineStats`.

### Test: hostile git config escapes a Windows path

`requireSnapshotGit`; helper 8 on `<TempDir>/gitconfig` with attributesFile = `C:\Users\reviewer\global attributes`
(single backslashes, one space). `git config --file <path> --get core.attributesFile` succeeds and its trimmed output
equals that exact string.

### Test: frozen candidate context rejects a snapshot metadata mismatch

`requireSnapshotGit`; `initSnapshotRepo`; `tracked.txt` = `candidate\n`; Build `Target{Kind: TargetCurrentChanges,
Projection: ProjectionWorkspace, IntendedUntracked: []}`; set `snapshot.Paths = ["different.txt"]`.
`FrozenCandidateContext` returns an error containing `snapshot paths`.

### Test: prepared inspector reuses one setup for four reads

`requireSnapshotGit`; `repo, snapshot := preparedCandidateSnapshot(t)`. Install a counting wrapper on
`gitCommandContext` (increments a counter, delegates; restore in cleanup) **before** preparing.

1. `inspector := PrepareCandidateInspector(t.Context(), snapshot)` (fatal on error).
2. Manifest paths of `inspector.FrozenCandidateContext()` deep-equal `snapshot.Paths`.
3. Four reads, each without error: `name-status` -1; `numstat` -1; `patch` 0; `patch` 1 (side `""`).
4. Counter == **12** exactly (prepare's setup and raw-diff reads, plus one rename-aware `-M` numstat (#3208), plus the
   four reads).
5. Six comparisons, each `inspector.Inspect` vs one-shot `SnapshotBuilder{Repo: repo}.InspectCandidate(t.Context(),
   snapshot, …)`, both without error and byte-equal: (`name-status`, -1, `""`), (`numstat`, -1, `""`), (`stat`, 0,
   `""`), (`patch`, 0, `""`), (`object`, 0, `base`), (`object`, 0, `candidate`). The counter is not checked after this.
6. `Inspect("patch", -1, "")` returns an error (missing canonical path index).
7. `inspector.Close()` returns nil.
8. Idempotent close: a `&PreparedCandidateInspector{cleanup: f}` where `f` counts calls and returns
   `errors.New("cleanup failed")`. First `Close()` returns an error containing `cleanup failed`; second `Close()`
   returns nil; `f` ran exactly once.

### Test: prepared inspector memoizes repeated identical inspection (#3733, #3871)

`requireSnapshotGit`; `preparedCandidateSnapshot`; `PrepareCandidateInspector(t.Context(), …)`; cleanup closes it.
Install the counting wrapper on `gitCommandContext` **after** preparing.

1. Four rounds; each round reads `name-status` -1 and `patch` 0, both without error; rounds 1 to 3 must be byte-equal
   to round 0. Then counter == **2**.
2. `Inspect("patch", 1, "")` succeeds; counter == **3**.
3. `first := Inspect("patch", 1, "")`; keep a clone; overwrite every byte of `first` with `X`; `Inspect("patch", 1,
   "")` again returns no error and bytes equal to the clone (cached payloads are private copies).
4. Eight goroutines (i = 0..7), each `Inspect("patch", i % 2, "")`; an error is reported with `t.Errorf`; wait for all.
   (Meant to catch cache races under `-race`.)

### Test: `FrozenCandidateContext()` rename pairs are not aliased to the inspector

`_, inspector, oldIndex, … := helper 9`. `frozen := inspector.FrozenCandidateContext()`; `frozen.RenamePairs` is
non-empty (fatal otherwise). Delete every key from it, then add key `forged` = `renamePairInfo{partner:
"forged-partner"}`. `replayed := inspector.FrozenCandidateContext()`: `RenamePairs` non-empty and has no `forged` key.
`inspector.Inspect(context.Background(), "patch", oldIndex, "")` succeeds and contains `rename from`.

### Test: prepared inspector patch is rename-aware for a paired path (#3208)

Helper 9. For `oldIndex` then `newIndex`: `Inspect(context.Background(), "patch", index, "")` succeeds; the text
contains `rename from moved-source.txt` and `rename to moved-destination.txt`, and contains neither `deleted file
mode` nor `new file mode`.

### Test: prepared inspector patch stays no-rename for an unpaired path

Helper 9. Patch at `unrelatedAddedIndex`: contains `new file mode`, does not contain `rename`. Patch at
`unrelatedDeletedIndex`: contains `deleted file mode`, does not contain `rename`.

### Test: prepared inspector degrades to no renames when pairing fails

`requireSnapshotGit`; `initSnapshotRepo`; `moved-source.txt` = `line one\nline two\nline three\n`, add, commit `base`;
`git mv moved-source.txt moved-destination.txt`; `git add -A --`; Build `TargetCurrentChanges`, `ProjectionStaged`,
empty intended. Replace `gitCommandContext` (restore in cleanup): when the args contain the exact element `-M`, return
a command running `git not-a-real-git-subcommand-for-testing` (which fails); otherwise delegate.

Assertions: `PrepareCandidateInspector(context.Background(), snapshot)` succeeds (fatal message says it must degrade
instead of aborting); close it at the end. Find the manifest index of `moved-source.txt` (0 if absent);
`Inspect("patch", that index, "")` succeeds and contains `deleted file mode`.

### Test: git object format degrades on pre-`--show-object-format` git (#3541)

`requireSnapshotGit`; helper 2 (reset the cache); `initSnapshotRepo` (before the shim, so the template uses real git);
helper 10 (install the shim).

Assertions: `gitObjectFormat(context.Background(), repo)` returns `sha1`, nil; under the mutex,
`gitShowObjectFormatUnsupported` is true; a second `gitObjectFormat` call, shim still installed, returns `sha1`, nil.

---

## Cross-file dependencies

**Declarations other kept files use (keep the exact name and signature):**

| Name | Defined today in | Used by | Goes to |
|---|---|---|---|
| `preparedCandidateSnapshot(t *testing.T) (string, Snapshot)` | `frozen_candidate_context_test.go` | `rt_t8_contract_test.go` (`TestContractT8InspectorGitArgvAndIsolation`) | `compat_frozen_candidate_test.go` |
| `resetGitObjectFormatCapabilityCache(t *testing.T)` | `frozen_candidate_context_test.go` | `rt_t8_contract_test.go` (same test) | `compat_frozen_candidate_test.go` |

No other declaration in the ten files is used outside its own file. Checked names: the issue2995 constants and five
helpers, `injectRetiredCompactStateField`, `historicalReviewRepositoryContextFixture`,
`DeriveHistoricalReviewRepositoryContextHandle`, `persistHistoricalOutOfGenesisCompactState`, `validCompactSnapshot`,
`writeFrozenCandidateHostileGitConfig`, `renamedManifestFixture`, `gitSnapshotInput`, `manifestPaths`,
`frozenCandidatePathDiff`, `frozenCandidateGitDiff`, `frozenCandidatePorcelainGitDiff`,
`installShowObjectFormatRejectingGitShim`. (`manifestPaths` also appears in `artifact_subject.go`,
`artifact_admission.go` and `internal/cli/review_status_contract.go`, but only as local variables; no coupling.
`issue2995ApprovedLineage`/`issue2995EscalatedLineage` also appear in `bench/journeys_issue2995.go`, package `main`;
no coupling.)

**Declarations these files use from other test files** (they must exist when K7 lands): see "Shared dependencies".
Of those, `newCompactTestState` and the four abandon fixtures live in K20 files (`compact_store`, `compact_abandon`),
and `captureCompactLens`/`requireCompactRoleCount` in a K21 file (`compact_active_authority`). Whichever unit lands
later must keep those names, or move them to a shared fixture file.

## References to these files elsewhere in the repo

`git grep` of the ten basenames (as file names, excluding production identifiers that share the stem, such as
`repository_context` JSON fields, `review_repository_context_test.go` and the production file
`frozen_candidate_context.go` in `.refusal-ratchet-baseline.txt`):

- `docs/specs/go/test-triage.md:73` (the K7 row) and `docs/specs/go/test-triage.tsv` rows 505, 510, 512, 513, 515,
  520, 539, 551, 561, 575 (one per file).
- `docs/specs/go/tests-k0.md:234, 708-715` (lists of K0 helper users).
- `docs/specs/go/large-packages-partition.md:57-60` (issue2995, historical_compat, legacy_history_opaque,
  projection_compatibility, repository_context "stay untouched through the rewrite").
- `docs/specs/go/reviewtransaction-t1.md:12-13, 1165, 1443-1444, 1450-1451`.
- `docs/specs/go/reviewtransaction-t2.md:11-15, 1198, 1303, 1309-1310, 1352`.
- `docs/specs/go/reviewtransaction-t3.md:1320`; `-t4.md:1099-1100`; `-t6.md:1459`; `-t7.md:1361`;
  `-t8.md:378, 1362, 1417`; `-t9.md:1142-1143`; `-t11.md:582, 688`; `-t12.md:726, 902, 910, 964`.
- Code comment only: `internal/reviewtransaction/rt_t8_contract_test.go:27` names the production file
  `frozen_candidate_context.go`, not the test.

No Go code, test, script or build file reads these test files by path. The only path-based coupling is the fixture
read under `testdata/issue2995`. The docs references are prose; after the rewrite they should point at the new file
names (a doc-only follow-up; no test reads those lines).

## Done criteria

1. The seven new files compile in package `reviewtransaction` with the ten originals deleted.
2. `rt_t8_contract_test.go` compiles unchanged.
3. `go test -count=1 ./internal/reviewtransaction` passes; `go vet ./internal/reviewtransaction` is clean;
   `internal/gofmtcheck` passes.
4. `testdata/issue2995/*` is byte-identical (`git diff --stat -- internal/reviewtransaction/testdata` is empty).
5. Every row and subtest listed above exists; counts: 42 test functions, with 3 (issue2995) + 2 (reclaim audit) + 11 (projection) + 10 (rctx2
   refusals) + 4 (legacy budget) + 14 (budget boundaries) + 13 (causality) + 10 (generated paths) + 2 (intended/empty)
   enumerated subtests or cases.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_repository_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/compact_abandon_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_active_authority_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/frozen_candidate_context_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
