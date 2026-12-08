# Package `internal/reviewtransaction`, unit T2 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`, no build tags):
`compact_store.go`, `compact_revision_conflict.go`, `compact_shared_lock.go`,
`compact_batch_reconcile_journal.go`. The rest of the package is not part of
the unit and must keep compiling against it; section 6 lists what it,
`internal/cli` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan. The
compatibility tests that plan names (`compact_issue2995_classification_test.go`,
`compact_historical_compat_test.go`, `legacy_store_test.go`,
`legacy_readonly_guard_test.go`, `shadow_readonly_guard_test.go`,
`legacy_history_opaque_test.go`, `projection_compatibility_test.go`,
`repository_context_test.go`) and their `testdata` fixtures are not touched
by this unit and must keep passing.

## 1. Purpose

The unit is the persistent compact authority store: the on-disk record
envelope `lsh.review-state-record/v2` around a `CompactState` (the
`lsh.review-state/v2` document of T1), its content-addressed revision, the
per-lineage directory layout, the only compare-and-set write path for a
lineage (`ReplaceContext`), the exact atomic START create-or-replay, the
recovery successor write, the strict and historical-tolerant record readers,
the read-only forensic classification of prior-schema records, the recovery
graph over every lineage of a repository, the best-effort diagnostic trace,
and the batch-reconcile marker guard.

| Part | File | What it does |
|---|---|---|
| Record envelope and revision | `compact_store.go` | `CompactRecord`, `makeCompactRecord`, `compactStateRevision`, `CompactRevisionForState`, the size bounds |
| Strict reader | `compact_store.go` | `readCompactRecordPayload`, `parseCompactRecord` |
| Historical tolerance | `compact_store.go` | the retired field paths, the tolerant view, the newer-release sentinel, the forensic prior-schema fingerprint |
| Layout and discovery | `compact_store.go` | `CompactStore`, `CompactAuthoritativeStore`, `DiscoverCompactStores`, crash-residue skipping, `compactMaintenanceLockPath` |
| Reads | `compact_store.go` | `Load`, `LoadContext`, `acquireReadMaintenance`, `loadCompactRecordLocked` |
| Compare-and-set write | `compact_store.go`, `compact_revision_conflict.go` | `Replace`, `ReplaceContext`, `replaceContextGuarded`, the successor and repository-evidence rules, `CompactRevisionConflictError` |
| Atomic START | `compact_store.go` | `CreateOrReplayAtomicStart`, `acquireCompactStartLock`, `AdoptFrozenLensSelection` |
| Recovery | `compact_store.go` | `RecoverCompactAuthority`, `validateCompactRecoveryEdge`, the authorization bindings, the staged and release-scope recovery shapes, `BuildReleaseScopeSnapshot` |
| Recovery graph | `compact_store.go` | `scanCompactAuthority`, graph violations, blocking cause, leaves, removal regression, supersession |
| Correction target | `compact_store.go` | `classifyCompactCorrectionTarget`, `compactCorrectionRecoveryDisposition`, START delivery-scope predicates |
| Trace | `compact_store.go` | `CompactTraceEntry`, `CompactTraceOutcome`, `recordCompactTrace`, `appendCompactTrace`, `compactTraceWarn` |
| Batch marker guard | `compact_batch_reconcile_journal.go` | `ErrCompactBatchReconcilePrepared`, `ensureNoPreparedCompactBatchReconciliation` |
| Shared lock constant | `compact_shared_lock.go` | `storeLockCoordinationBytes` (unused, kept) |

The unit owns no lock primitive and no durable write primitive: the store
lock, the maintenance lease and their files belong to T13
(`store_lock.go`); `writeAtomic`, `mkdirAllSync`, `reviewAuthorityRoot` and
`validateLineageID` belong to T12 (`store.go`). Section 4.4 says how this
unit uses them.

There is no batch-reconcile journal format any more. The provider that
wrote and replayed it was retired with its CLI verb; what remains is a
read-only guard that refuses to proceed while a marker file from that era
is present (4.13). Nothing in the product creates the marker.

## 2. Common rules

| Name | Rule |
|---|---|
| SHA identity | `validSHA256` (other file): `sha256:` + 64 lowercase hex digits |
| lineage ID | `validateLineageID` (T12): refusal text `lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes` |
| domain digest | `"sha256:" + lowercase hex(SHA-256(<domain> ‖ 0x00 ‖ <bytes>))` |
| record revision | `CompactRecord.Revision`: domain digest with domain `lsh.review-state/v2` over `json.Marshal(state)` (3.2). The compare-and-set token of a lineage; changes on every state change |
| capture-phase revision | `CompactState.CapturePhaseRevision` ("Pn", T1). Not computed by the store except in atomic START (4.6), never compared by the store's CAS |
| snapshot equality | `snapshotsEqual` (T12) |
| state equality | `compactStateEqual` (T1) |
| `ErrConcurrentUpdate` | T12, text `review transaction changed concurrently` |
| `ErrInvalidSuccessor` | T12, text `review transaction successor is invalid` |
| invalid-successor wrap | `fmt.Errorf("%w: %v", ErrInvalidSuccessor, cause)` or `fmt.Errorf("%w: <literal>", ErrInvalidSuccessor)`: text `review transaction successor is invalid: <cause>`; the cause is flattened (not reachable through `errors.Is`) unless stated |

All JSON uses `encoding/json` defaults: fields in declaration order, HTML
escaping on (`<`, `>`, `&` become `<`, `>`, `&`), nil slices
as `null`, `time.Time` as RFC 3339 with nanoseconds. The revision pre-image
is that compact encoding, escapes included.

## 3. Formats

### 3.1 Constants, sentinels and types

```go
const (
	compactRecordSchema = "lsh.review-state-record/v2"

	compactMaxAdmittedRoleResults = 6
	compactNonRoleStateSizeLimit  = 7 << 20   // 7340032
	compactRecordSizeLimit        = 32 << 20  // 33554432
)

const (
	compactStateFileName           = "review-state.json"
	compactReceiptFileName         = "review-receipt.json"
	compactFinalizeJournalFileName = "finalize-attempt-journal.json"
)

var compactStartLockTimeout = 2 * time.Second        // tests reassign
var compactStartLockPollInterval = 25 * time.Millisecond

const compactRecoveryAuthorizationSchema = "lsh.review-recovery-authorization/v1"
const ReleaseScopeRecoveryAuthorization = "lsh.release-scope-recovery/v1"
const retiredRecoveryFinalVerificationRetry RecoveryDisposition = "final_verification_retry"

const compactBatchReconcileMarker = "batch-reconcile-journal.json"
const storeLockCoordinationBytes int64 = 1           // compact_shared_lock.go; referenced nowhere

const (
	compactTraceFailureMkdir = "mkdir_failed"
	compactTraceFailureOpen  = "open_failed"
	compactTraceFailureWrite = "write_failed"
	compactTraceFailureSync  = "sync_failed"
	compactTraceFailureClose = "close_failed"
)

type compactCorrectionTargetClaim uint8
const (
	compactCorrectionTargetUnclaimed compactCorrectionTargetClaim = iota // 0
	compactCorrectionTargetResume                                         // 1
	compactCorrectionTargetBlocked                                        // 2
	compactCorrectionTargetRecover                                        // 3
)
```

Sentinels (`errors.New`, compared by identity):

| Name | Text |
|---|---|
| `errCompactRecoveryTargetUnchanged` | `escalated recovery successor target has not changed` |
| `errCompactApprovedRecoveryScopeUnchanged` | `approved predecessor scope has not changed` |
| `errCompactRecoveryPredecessorNotInvalidated` | `recovery requires an invalidated predecessor` |
| `ErrCompactRecoveryAuthorizationInexact` | `escalated recovery requires an exact maintainer authorization binding` |
| `ErrCompactAuthorityFromNewerRelease` | `this compact review authority was written by a newer lsh than the one reading it, which cannot parse it; upgrade the reading lsh to at least the build that wrote this authority` (one string, built from two concatenated literals) |
| `ErrCompactBatchReconcilePrepared` | `compact batch reconciliation is prepared; exact replay is required` |

Predicates: `RecoveryTargetUnchanged(err)`,
`ApprovedRecoveryScopeUnchanged(err)`, `RecoveryPredecessorNotInvalidated(err)`
are `errors.Is` against the first three sentinels (nil → false). The texts
of the first three stay free of operator instructions: they are persisted
verbatim elsewhere as validation errors; `internal/cli` adds the
continuation.

`compactRetiredStateFieldPaths` (`map[string]struct{}`), exactly these 14
dot paths: `candidate_artifact_required`, `zero_edit_escalation`,
`lens_results`, `findings`, `classifications`, `outcomes`, `follow_ups`,
`risk_source`, `recovery.review_start`, `result_dispositions`,
`result_reopens.quarantined`, `result_reopens.retained`,
`result_reopens.authorized_lenses`, `recovery.final_verification_retry`.

Types:

```go
type CompactRecord struct {
	Schema   string       `json:"schema"`
	Revision string       `json:"revision"`
	State    CompactState `json:"state"`
}

type historicalCompactForensicRecord struct { RawDigest, PredecessorLineageID string }

type CompactStore struct {
	Dir                 string
	lineageID           string
	repo                string
	lockPath            string
	maintenanceLockPath string
	TracePath           string
	TraceOutcome        *CompactTraceOutcome
}

type CompactAtomicStartRequest struct {
	State     CompactState
	Binding   CompactAtomicStartBinding
	TracePath string
}
type CompactAtomicStartResult struct {
	Record       CompactRecord
	Replayed     bool
	TraceOutcome *CompactTraceOutcome
}

type CompactRecoveryRequest struct {
	PredecessorLineageID        string
	ExpectedPredecessorRevision string
	Successor                   CompactState
	Disposition                 RecoveryDisposition
	Reason                      string
	Actor                       string
	RecoveredAt                 time.Time
	MaintainerAuthorization     string
}

type CompactTraceEntry struct {
	Operation        string `json:"operation"`
	PreviousRevision string `json:"previous_revision,omitempty"`
	Revision         string `json:"revision"`
	State            State  `json:"state"`
	RecordedAt       string `json:"recorded_at"`
}
type CompactTraceOutcome struct { Persisted bool; ErrorClass, Revision, Operation string }

type compactAuthorityScan struct {
	records    map[string]CompactRecord
	stores     map[string]CompactStore
	unreadable map[string]error
}

type tolerantCompactStateView struct {
	schema, revision              string
	state                         CompactState
	retiredResultReopenSlots      bool
	retiredFinalVerificationRetry bool
}
```

`CompactStore` is a value type; every method has a value receiver.
`TraceOutcome` is a pointer so a value-receiver write can report back.

Error types (pointer receivers):

| Type | `Error()` | Unwrap |
|---|---|---|
| `CompactRevisionConflictError{LineageID, Expected, Current string}` | `<ErrConcurrentUpdate>: expected compact revision %q, current %q` (Expected, Current), i.e. `review transaction changed concurrently: expected compact revision "a", current "b"`. `LineageID` is not in the text | `Unwrap() error` → `ErrConcurrentUpdate` |
| `CompactAtomicStartConflictError{LineageID, Field string}` | `compact atomic START conflicts with active lineage %q on immutable field %q` | none |
| `CompactAtomicStartCorruptionError{LineageID string; Cause error}` | `compact atomic START cannot read existing lineage %q: %v` | `Unwrap() error` → `Cause` |
| `CompactRecoveryAuthorizationInexactError{Projection Projection; TargetIdentity string; Repairable bool}` | `<ErrCompactRecoveryAuthorizationInexact> (projection=%s target_identity=%s)`; an empty projection prints `workspace` | `Unwrap() error` → `ErrCompactRecoveryAuthorizationInexact` |
| `compactTraceWriteError{class string; cause error}` | `review trace %s: %v` (class, cause) | `Unwrap() error` → cause |
| `CompactSemanticStateError` (T1 type, built here) | T1: `compact lineage %q semantic state %q is invalid: %s` | none |

`CompactRevisionConflictError` is the only refusal that proves the guarded
write did not happen (it is produced after the lock and the read, in front
of the only write). Every other `ErrConcurrentUpdate` in the package (lock
contention, preconditions) is weaker. `internal/cli/review_operation_contract.go`
tells them apart with `errors.As`; keep the type, its fields and its
`Unwrap`.

### 3.2 Record envelope and revision (on-disk contract)

`makeCompactRecord(state) (CompactRecord, []byte, error)`, in order:

1. `validateCompactRoleResultBounds(state.AdmittedRoleResults)`: more than
   6 values → `compact review state has more than six admitted role
   values`; any `Value` longer than `compactReviewerResultSizeLimit` (other
   file, 4 MiB) → `compact admitted role value exceeds the four MiB limit`.
2. `validateCompactNonRoleStateBounds(state)`: clone with
   `cloneCompactStateInitialAtomicStart`, set `AdmittedRoleResults = nil`,
   `json.Marshal`; longer than 7340032 bytes → `compact non-role state
   exceeds the seven MiB limit`.
3. `statePayload = json.Marshal(state)`.
4. `Revision = compactStateRevision(statePayload)` =
   `"sha256:" + hex(SHA-256("lsh.review-state/v2" ‖ 0x00 ‖ statePayload))`.
5. Record `{Schema: "lsh.review-state-record/v2", Revision, State: state}`.
6. File bytes = `json.MarshalIndent(record, "", "  ")` followed by exactly
   one `\n`.
7. `validateCompactRecordWritePayload`: longer than 33554432 bytes →
   `compact review state record exceeds the 32 MiB limit`.

So the file is:

```
{
  "schema": "lsh.review-state-record/v2",
  "revision": "sha256:<64 hex>",
  "state": {
    "schema": "lsh.review-state/v2",
    ...state fields of T1 in declaration order, indented four spaces...
  }
}
```

with LF line ends and one trailing LF. The envelope has no `omitempty`: a
zero `CompactRecord` marshals as `{"schema":"","revision":"","state":{…}}`.
The state's own field order and `omitempty` rules are T1's (its section
3.2). Because `MarshalIndent` is marshal-then-indent, `json.Compact` of the
stored `state` value reproduces `statePayload` exactly; the tolerant reader
(3.4) depends on that.

`CompactRevisionForState(state)` = the revision of `makeCompactRecord`
(with its error), writing nothing. `compactStateRevision` hard-codes the
domain literal `lsh.review-state/v2`; the tolerant reader spells it
`CompactStateSchema + "\x00"` (T1 constant with the same value). Both must
stay equal to the value above.

### 3.3 Store layout

For a repository whose Git common directory is `<common>` (T12,
`reviewAuthorityRoot`):

```
<common>/lsh/REVIEW-MAINTENANCE.lock                          maintenance lease (T13)
<common>/lsh/review-transactions/                              authority root ("base")
<common>/lsh/review-transactions/batch-reconcile-journal.json  marker (read only; 4.13)
<common>/lsh/review-transactions/v2/LOCK                       store lock, one for every lineage (T13)
<common>/lsh/review-transactions/v2/<lineage>/review-state.json   the record (0644)
<common>/lsh/review-transactions/v2/<lineage>/review-receipt.json, finalize-attempt-journal.json  (written by other units)
```

`compactMaintenanceLockPath(authorityRoot)` = `Dir(authorityRoot)` +
`/REVIEW-MAINTENANCE.lock`. The receipt and journal names are declared here
so `compact_reclaim.go` sees every artifact a lineage directory can hold.
The store itself writes only `review-state.json`, always with mode `0644`
through `writeAtomic` (T12: temporary `.atomic-*` file in the lineage
directory, chmod, write, fsync, close, rename, directory fsync; missing
directories created `0755` with parent fsyncs). Other units create
`.publish-*` temporaries in lineage directories.

### 3.4 Strict and tolerant record decoding

`readCompactRecordPayload(path)`: `os.Open` (error raw, so a missing file
is `os.IsNotExist`), read at most 33554433 bytes; read error raw; more than
33554432 bytes → `compact review state record exceeds the 32 MiB limit`.

`parseCompactRecord(payload, lineageID)`, checks in this order:

1. Strict decode of one `CompactRecord` with `DisallowUnknownFields`
   (envelope and every nested level). On failure:
   - if `retiredCompactFieldError(err)`: decode the tolerant view (below);
     its failure → `compact review state %q: strict decode: %w; historical
     compatibility: %v` (the **argument** `lineageID`, the strict error
     wrapped, the tolerant error flattened); success → continue with
     `{view.schema, view.revision, view.state}` marked retired;
   - else if `compactAuthorityFromNewerRelease(err)` →
     `fmt.Errorf("%w: %v", ErrCompactAuthorityFromNewerRelease, err)`, e.g.
     `<sentinel text>: json: unknown field "brand_new"`;
   - else the decoder error raw (syntax errors, `io.ErrUnexpectedEOF`, type
     errors).
2. Not retired: a second `Decode` that does not return `io.EOF` (another
   value, or trailing garbage) → `multiple JSON values in compact review
   state`. White space before and after the value is accepted, and the
   compact (non-indented) encoding is accepted too.
3. `Schema != "lsh.review-state-record/v2"` or the revision is not a SHA
   identity → `invalid compact review state record`.
4. `State.Validate()` (T1) fails → `forensicHistoricalCompactRecord(payload,
   lineageID)` and return `&CompactSemanticStateError{LineageID:
   State.LineageID, State: State.State, Problem: <validate text>,
   OutdatedIdentity: <historical>, PriorSchemaPredecessorLineageID:
   <forensic predecessor>}`.
5. Retired → `compact review state %q carries fields retired before this
   build and can no longer be loaded` (the record's own lineage).
6. `lineageID != ""` and `State.LineageID != lineageID` → `compact state
   lineage does not match its directory`.
7. `makeCompactRecord(State)` fails, or its revision differs from the
   stored one → `compact review state checksum mismatch`.

`retiredCompactFieldError(err)`: the message contains `unknown field` and
contains, double-quoted, the last segment of any retired path (so
`"findings"`, `"quarantined"`, `"review_start"` all match, at any nesting).
`compactAuthorityFromNewerRelease(err)`: contains `unknown field` and is not
retired. An unknown field in the envelope is classified the same way.

`decodeTolerantCompactStateView(payload)`:

1. Decode the envelope `{schema, revision, state: raw}` strictly (unknown
   envelope keys refused, decoder error raw); a second value →
   `multiple JSON values in compact review state`.
2. Unmarshal `state` into `map[string]json.RawMessage`.
3. For every retired path, `deleteRetiredCompactField(fields, segments)`;
   an error is returned. A deleted `result_reopens.*` path sets
   `retiredResultReopenSlots`; a deleted `recovery.final_verification_retry`
   sets `retiredFinalVerificationRetry`.
4. Re-marshal the map and decode it strictly into `CompactState`; an
   unknown field there is returned raw (so a retired leaf at the wrong
   level still fails: `json: unknown field "findings"`).
5. `json.Compact` of the **original** raw state; its domain digest with
   `CompactStateSchema` must equal the stored revision, else `compact review
   state checksum mismatch`.

`deleteRetiredCompactField(fields, path)`: the first segment absent →
`(false, nil)`; a single segment → delete it, `(true, nil)`. Otherwise the
value must decode as an object (recurse) or, failing that, as an array of
objects (recurse into every element; an element that is not an object →
its unmarshal error; an array whose value is neither → the object unmarshal
error). The parent value is re-marshalled only when something was deleted.

Consequence: a historical record with a retired field and a revision bound
to its bytes is **never loadable** (step 5); it only reaches step 4's
forensic classification when its state also fails `Validate`.

### 3.5 Forensic prior-schema fingerprint

`forensicHistoricalCompactRecord(payload, lineageID) (historicalCompactForensicRecord, bool)`
is read-only classification, never authority. It returns `(zero, false)`
unless all of this holds:

1. The tolerant view decodes, its schema is the record schema, its
   revision is a SHA identity and its state's lineage equals `lineageID`.
2. The initial and the current snapshot identities each equal
   `retiredCompactSnapshotIdentity` of that snapshot. Each is then re-minted
   with the current `snapshotIdentityForProjection` and the old → new pair
   is remembered.
3. Each correction attempt snapshot: if its identity was seen, map it;
   else if it equals its own retired identity, re-mint it; else leave it.
   Then every attempt's `CorrectionTargetIdentity` and every result
   reopen's `TargetIdentity` that was seen is mapped.
4. `forensicRemintedStateValid(state, view)` holds (below).

On success: `RawDigest` = plain `sha256:` digest of the whole payload
bytes, and `PredecessorLineageID` = the **unprojected** view's recovery
predecessor (or empty).

`retiredCompactSnapshotIdentity(s)`: SHA-256 over a domain line, then
length-prefixed values (`writeLengthPrefixed`, other file). Domain
`lsh.review-snapshot/base-workspace-overlay/v1\x00` for the overlay kind,
else `lsh.review-snapshot/v2\x00` for a staged projection, else
`lsh.review-snapshot/v1\x00`. Values: kind, base tree, candidate tree,
paths digest, proof (staged: kind, projection, base, candidate, digest,
proof), then the intended-untracked paths, then the ledger IDs.

`forensicRemintedStateValid`: loop at most 15 times (`len(paths)+1`):
`Validate`; nil → true. Otherwise match the message exactly:

- no admitted values and the retired admitted-lens or fix-finding view
  error (T1) → return `validateCompactPostLifecycleState(state) == nil`;
- no admitted values, the retired approved-evidence error and a SHA
  evidence hash → the same post-lifecycle check;
- the view had retired reopen slots, the retired reopen-audit error, and
  every reopen has a SHA previous revision, the initial target identity,
  non-blank reason, actor and authorization, and a non-zero time → drop
  `ResultReopens` and loop;
- the view had the retired retry field, the retired recovery-disposition
  error, the recovery disposition is `final_verification_retry` with a
  non-blank authorization and no evidence → drop `Recovery` and loop;
- anything else → false.

### 3.6 Trace line

`appendCompactTrace(path, entry)`: `os.MkdirAll(Dir(path), 0o755)` (class
`mkdir_failed`); `OpenFile(path, O_CREATE|O_APPEND|O_WRONLY, 0o644)`
(`open_failed`); one write of `json.Marshal(entry)` + `\n` (marshal or
write failure: `write_failed`); `Sync` (`sync_failed`); `Close`
(`close_failed`). Every failure after the open closes the file first. A
line looks like
`{"operation":"review/invalidate","previous_revision":"sha256:…","revision":"sha256:…","state":"invalidated","recorded_at":"2026-…Z"}`;
`previous_revision` is omitted when empty. `RecordedAt` is
`time.Now().UTC().Format(time.RFC3339Nano)` at the writer.

`recordCompactTrace(path, entry)`: outcome `{Revision, Operation}` from the
entry; success → `Persisted = true`, nil error; failure → `ErrorClass` from
the `*compactTraceWriteError` (any other error type → `unknown_failed`,
unreachable today) and the error.

`CompactTraceOutcome.Identity()` = plain `sha256:` digest of
`"lsh.compact-trace-entry/v1\n" + Operation + "\n" + Revision`.

`compactTraceWarn` (package `func(operation, path string, err error)`
variable; tests reassign it) prints
`WARNING: review trace for %s was not recorded at %s: %v\n` to `os.Stderr`.

The trace never carries authority; it is written only after a commit and
its failure never fails or rolls back the commit.

## 4. Behavior

### 4.0 Revisions read and written, per operation

| Operation | Reads | Writes |
|---|---|---|
| `ReplaceContext` | the record revision of the current file (`""` when absent), compared with `expectedRevision` | a new record whose revision is computed from the successor; Pn is whatever the caller's successor carries |
| `CreateOrReplayAtomicStart` | nothing compared; an existing record is replayed or refused by its binding | re-derives Pn on the state after attaching the binding, then writes the record (no CAS) |
| `RecoverCompactAuthority` | the predecessor's record revision, compared with `ExpectedPredecessorRevision`; it is stored as `Recovery.PredecessorRevision` and bound into authorizations | the successor record (no CAS on the successor path) |
| `LoadContext`, `parseCompactRecord` | verifies the stored record revision against the re-computed one | nothing |
| `CompactRevisionForState` | — | nothing; returns the record revision a write would produce |

Callers bind writes to the record revision and captures to Pn. The CAS of
this unit never looks at Pn.

### 4.1 Store handles

`CompactAuthoritativeStore(ctx, repo, lineageID)`:

1. `validateLineageID` → its error.
2. `reviewAuthorityRoot(ctx, repo)` (T12; `repo` must be the worktree root
   itself, a nested path fails; the legacy `gentle-ai` store is removed
   there) → its error raw.
3. `ensureNoPreparedCompactBatchReconciliation(base)` → its error.
4. Return `{Dir: base/v2/<lineage>, lineageID, repo: <canonical root>,
   lockPath: base/v2/LOCK, maintenanceLockPath: <common>/lsh/REVIEW-MAINTENANCE.lock}`.

It creates nothing.

`DiscoverCompactStores(ctx, repo)`: steps 2–3 above; `os.ReadDir(base/v2)`;
not exist → empty non-nil slice; other error raw. Each entry that is a
directory with a valid lineage name becomes a store like above, except a
directory without `review-state.json` (by `os.Stat` not-exist) whose
entries all start with `.atomic-` or `.publish-` (an empty directory
qualifies; a `ReadDir` error disqualifies) — that is unpublished crash
residue and is skipped. Non-directories, invalid names and `LOCK` are
skipped. Result sorted by lineage. Discovery does not read records.

`onlyUnpublishedCompactCrashResidue(entries, readErr)`: false on a read
error; true when every name has one of the two prefixes.

`StatePath()` = `Dir/review-state.json`.

### 4.2 Reads

`Load()` = `LoadContext(context.Background())`.

`LoadContext(ctx)`:

1. `acquireReadMaintenance(ctx)`:
   - no `maintenanceLockPath` → no lease;
   - `ensureNoPreparedCompactBatchReconciliation(Dir(maintenanceLockPath)/review-transactions)` → error;
   - `os.Lstat(StatePath())`: not exist → no lease (nothing is created:
     neither the lease file nor its directory); other error → raw;
   - else a **shared** maintenance lease with `ctx` (T13: bounded by the
     context and `maintenanceLockTimeout`; it re-checks the marker once held).
2. `loadCompactRecordLocked()` = `readCompactRecordPayload` then
   `parseCompactRecord(payload, lineageID)`; the lease is released on
   return.

`loadCompactRecordLocked` takes no lock; callers that already hold the
lease or the store lock use it (`compact_burn.go`,
`compact_reviewer_capture.go`, `compact_unachievable_lens.go`,
`authority_disposition_execute.go`). `acquireReadMaintenance` is also called
directly by `compact_reviewer_capture.go` and `compact_unachievable_lens.go`
to hold the shared lease across several locked reads. A bare
`CompactStore{Dir: d}` reads without any lease.

### 4.3 Compare-and-set write (`ReplaceContext`)

`Replace(expected, operation, next)` = `ReplaceContext(context.Background(), …)`
= `replaceContextGuarded(ctx, expected, operation, next, nil)`.

`replaceContextGuarded(ctx, expectedRevision, operation, next, guard)`:

| Step | Failure (returned revision is `""`) |
|---|---|
| 1. `ctx.Err()` | raw |
| 2. `strings.TrimSpace(operation) == ""` | `compact review operation is required` |
| 3. `next = cloneCompactStateInitialAtomicStart(next)`; `next.Validate()` | invalid-successor wrap of the validate text |
| 4. `lineageID != ""` and `next.LineageID != lineageID` | `review transaction successor is invalid: compact lineage does not match store` |
| 5. shared maintenance lease with `ctx` when `maintenanceLockPath` is set | raw (`*AuthorityLockCancelledError`, `*AuthorityLockTimeoutError`, `ErrCompactBatchReconcilePrepared`, path refusals) |
| 6. `acquireLocalStoreLock(lockPath)` (no wait, no lease of its own) | raw: contention is `storeLockBusyError` (matches `ErrStoreLockContended` and `ErrConcurrentUpdate`, not `*CompactRevisionConflictError`); setup failure `*StoreLockPreAcquisitionError` |
| 7. read the current file | missing → no current record; other read error raw; parse error raw (4.2 texts) |
| 8. `makeCompactRecord(next)` | raw (bounds texts) |
| 9. current exists, same revision **and** `compactStateEqual(current.State, next)` | not a failure: return the current revision at once, whatever `expectedRevision` and `operation` are; no write, no guard, no trace |
| 10. current revision (`""` when absent) ≠ `expectedRevision` | `&CompactRevisionConflictError{LineageID: store lineage, Expected, Current}` |
| 11a. no current record: `operation != "review/start"` or `next.State != reviewing` | `review transaction successor is invalid: compact authority must start in reviewing state` |
| 11b. no current record: initial snapshot kind `base-workspace-overlay` with projection `staged` | `review transaction successor is invalid: staged workspace-overlay authority requires an approved recovery predecessor` |
| 11c. current record: `validateCompactSuccessor(current.Revision, current.State, next, operation)` | its error (4.5) |
| 12. `repo != ""`: `validateCompactRepositoryEvidence(ctx, repo, current, next, operation)` | invalid-successor wrap of its text |
| 13. `guard()` when non-nil | the guard's error unchanged |
| 14. `ctx.Err()` | raw |
| 15. `writeAtomic(StatePath(), payload, 0o644)` | raw (T12; see 4.15) |
| 16. trace when `TracePath != ""`: `recordCompactTrace(TracePath, {operation, PreviousRevision: current revision or "", Revision, next.State, now})`; when `TraceOutcome != nil` store the outcome there, else on error call `compactTraceWarn(operation, TracePath, err)` | never a failure |
| 17. return the new revision | |

Lock order: maintenance lease (shared) → store lock. Both are released on
return (store lock first). The guard runs with the store lock held and
must not take it again (a second `flock` from the same process is refused,
not granted). In production `replaceContextGuarded` is only reached through
`ReplaceContext` with a nil guard.

### 4.4 Locks and the maintenance lease, as used here

All primitives are T13's (`store_lock.go`):

| Call site | Lease | Store lock |
|---|---|---|
| `LoadContext` | shared, caller's context, only when the record file exists | none |
| `ReplaceContext` | shared, caller's context | `acquireLocalStoreLock(v2/LOCK)`, non-blocking |
| `CreateOrReplayAtomicStart` | shared, caller's context, **plus** the shared lease `acquireStoreLock` takes again with `context.Background()` on each poll | `acquireCompactStartLock`: polls `acquireStoreLock(v2/LOCK)` |
| `RecoverCompactAuthority` | the shared lease inside `acquireStoreLock` (`context.Background()`, bounded by `maintenanceLockTimeout`) | `acquireStoreLock` of the **predecessor** store's `lockPath` (the same `v2/LOCK` file) |

`v2/LOCK` is one file for every lineage of the repository, so all store
writes of a repository serialize. An exclusive maintenance lease (held by
authority-maintenance operations) makes every one of these block until its
bound; a held store lock makes `ReplaceContext` fail immediately and atomic
START poll.

`acquireCompactStartLock(ctx, path)`: timer of `compactStartLockTimeout`
(read once), ticker of `compactStartLockPollInterval`. Loop:
`ctx.Err()` → `&AuthorityLockCancelledError{Cause: err}` (before anything is
created); `acquireStoreLock(path)`: success or an error that does not match
`ErrConcurrentUpdate` → returned as is; contention → wait for the first of
`ctx.Done()` (`&AuthorityLockCancelledError{Cause: ctx.Err()}`), the timer
(`&AuthorityLockTimeoutError{Timeout: compactStartLockTimeout}`), the
ticker (retry).

`storeLockCoordinationBytes` is not used by any code; it documents the
byte range a former Windows primitive locked. Keep it.

### 4.5 Successor rules (`validateCompactSuccessor(previousRevision, previous, next, operation)`)

First, for every operation (texts after the invalid-successor prefix):

1. `equalCompactAtomicStartBinding(previous.InitialAtomicStart, next.InitialAtomicStart)`
   false → `compact initial atomic START binding is immutable`.
2. Any difference in: lineage, generation, initial snapshot
   (`snapshotsEqual`), genesis paths, policy hash, frozen policy content
   (`reflect.DeepEqual`), request context hash, frozen request context
   (`DeepEqual`), agent escalation (`equalCompactAgentEscalation`), risk
   level, selected lenses, original changed lines, correction budget,
   budget policy, runtime agent → `compact review scope, tier, policy,
   request context, agent escalation, budget, and runtime are immutable`.

Then by operation:

| Operation | Refusals (in order; each is an invalid-successor text) |
|---|---|
| `review/invalidate` | previous not `reviewing`, next not `invalidated`, previous not pristine, blank next invalidation reason, a changed Pn or epoch, a changed count of admitted values or validator attempts → `invalidation must retain a pristine reviewing authority` |
| `review/complete-review` | previous not `reviewing` or next not one of `correction_required`, `validating`, `approved`, `escalated` → `invalid compact review completion`; changed admitted values (4.5.1), changed current snapshot, any proposed or actual lines, fix delta not `EmptyFixDeltaHash`, original criteria present, or an evidence hash that is not the clean-approval one (next `approved` with `EvidenceHash == compactReviewEvidenceHash(view)`) → `compact review completion changed correction or delivery state` |
| `review/begin-fix` | previous correction consumed → `%w: %w` of `ErrInvalidSuccessor` and `ErrCompactCorrectionConsumed` (both reachable); previous not `correction_required`, next not `correction_required`/`escalated`, previous has a forecast or next has none → `invalid compact correction start`; Pn unchanged, epoch not previous+1, any validator attempts, changed admitted values or current snapshot, changed fix delta, actual lines, criteria, regression (pointer compare), fix IDs or evidence hash → `compact correction start changed unrelated state` |
| `review/complete-fix` | consumed → as above; previous not `correction_required` or without a forecast, next not `validating`/`correction_required`/`escalated`, or attempts not previous+1 → `invalid compact correction completion`; a rewritten earlier attempt → `compact correction attempt history is immutable`; changed admitted values, fix IDs or evidence hash → `compact correction changed frozen review evidence` |
| `review/complete-correction-verification` | consumed → as above; previous not `correction_required` or without a forecast, next not `approved`/`escalated`, attempts not previous+1 → `invalid terminal compact targeted validation`; changed evidence hash → `targeted validator closure cannot change admitted review evidence`; rewritten history → `compact correction attempt history is immutable`; changed admitted values → `terminal targeted validation changed frozen review evidence`; changed fix IDs → `terminal targeted validation changed frozen fix findings` |
| `CompactResultReopenOperation` (other file) | previous neither `validating` nor an uncorrected `correction_required` (no attempts, no actual lines), next not `reviewing`, reopens not previous+1, or a rewritten earlier reopen → `reviewer result reopen must append one audit record returning an uncorrected authority to reviewing`; last reopen's previous revision ≠ `previousRevision`, target ≠ initial identity, or its quarantine lenses underivable → `reviewer result reopen does not bind the exact predecessor authority`; `reopenCompactAdmittedRoleResults(previous, lenses)` fails or its removed references differ → `reviewer result reopen does not remove the selected lenses and dependent refuter`; the expected state (with next's reopens) not `compactStateEqual` to next → `reviewer result reopen changed frozen scope, budget, or unrelated authority` |
| anything else | `unsupported compact operation %q` |

4.5.1 `equalCompactAdmittedRoleResults(a, b)`: equal length (nil equals
empty) and per index equal role, lens, selected order, target identity,
Pn, request hash, artifact digest and result hash. The `Value` bytes are
not compared (the digest binds them).

### 4.6 Repository evidence (`validateCompactRepositoryEvidence(ctx, repo, current, next, operation)`)

Plain texts, wrapped by the caller (4.3 step 12, recovery 4.8):

1. No current record: `ValidateEvidence(initial snapshot)` fails →
   `initial compact snapshot is not repository-derived`;
   `ClassifySnapshotRisk(initial)` (risk forced to `high` when an agent
   escalation is frozen) erroring or differing from the stored risk or
   original lines → `compact risk inputs do not match repository evidence`.
2. `review/complete-fix` or `review/complete-correction-verification`:
   the last attempt's snapshot fails `ValidateEvidence` → `compact
   correction snapshot is not repository-derived`; `ChangedLines` erroring
   or differing from `ActualLines` → `compact correction size does not match
   repository evidence`; when the current snapshot differs from that
   attempt snapshot and fails `ValidateEvidence` → `complete corrected
   candidate is not repository-derived`.
3. `review/complete-review`: the review view's error raw; every finding
   classified introduced, behavior-activated or worsened must pass
   `CandidateLocationSupportsCausality` on the initial snapshot, else
   `candidate-causal compact finding is not on a repository-derived changed
   line`.
4. Result reopen: no current record or reopens not previous+1 → `reviewer
   result reopen lacks an exact predecessor authority`; underivable or
   empty quarantine lenses → `reviewer result reopen does not carry a
   canonical quarantine set`; the authorization not equal to
   `CompactResultReopenAuthorization(repo, request, lenses, removed)` (other
   file) → `reviewer result reopen does not carry the exact maintainer
   authorization`.
5. `review/invalidate`: `rebuildCurrentSnapshotEvidence(ctx, repo, initial)`
   error raw.

### 4.7 Atomic START (`CreateOrReplayAtomicStart(ctx, request)`)

| Step | Failure |
|---|---|
| 1. `ctx.Err()` | raw |
| 2. `request.Binding.Validate()` (T1) | raw |
| 3. binding or state lineage ≠ store lineage | conflict `lineage_id` |
| 4. state already carries a binding that mismatches the request's (`compactAtomicStartMismatch`) | conflict on that field |
| 5. `Binding.mismatchState(State)` | conflict on that field |
| 6. clone state and binding, attach the binding, re-derive Pn (`deriveCompactCapturePhaseRevision`) | its error raw |
| 7. `Validate()` | `validate compact atomic START: %w` |
| 8. not `reviewing`, recovery present, or not pristine | `%w: compact atomic START must create a fresh reviewing authority` (`ErrInvalidSuccessor`) |
| 9. `OpenRepositoryIdentityLease(ctx, repo)` (T12) | raw |
| 10. `Binding.WorktreeIdentity != lease RepositoryRef` | conflict `worktree_identity` |
| 11. shared maintenance lease (ctx) | raw |
| 12. `acquireCompactStartLock(ctx, lockPath)` | raw |
| 13. `lease.Validate(ctx)` | raw |
| 14. read the existing file | exists: parse error → `&CompactAtomicStartCorruptionError{LineageID, Cause}`; state not `reviewing`/`correction_required`/`validating` → conflict `state`; no stored binding → conflict `initial_atomic_start`; stored binding mismatch → conflict on that field; else **replay**: `{Record: stored, Replayed: true}` (no trace). Read error other than not-exist (including the size limit) → raw |
| 15. `ctx.Err()` | raw |
| 16. `makeCompactRecord`, `writeAtomic(StatePath(), payload, 0o644)` | raw |
| 17. when `request.TracePath != ""`: `recordCompactTrace` with operation `review/start`, no previous revision; the outcome goes to `result.TraceOutcome` (no warning) | never a failure |

Conflicts are `&CompactAtomicStartConflictError{LineageID: store lineage, Field}`.
Atomic START does not run the repository-evidence check of 4.6 and has no
CAS: it creates only when the file is absent. A refusal before step 16
never creates the lineage directory.

`compactAtomicStartActive(s)`: true for `reviewing`, `correction_required`,
`validating`.

`(*CompactAtomicStartRequest).AdoptFrozenLensSelection(record) bool`: false
when the record has no binding or is not active; build a candidate binding
equal to the request's except selected lenses and lens selection reason
copied from the stored binding; false when the candidate still mismatches,
or when the request already matches; otherwise replace the request's
binding with the candidate, copy the stored lenses (fresh slice) and reason
into the request state, and return true.

### 4.8 Recovery (`RecoverCompactAuthority(ctx, repo, request)`)

1. `request.Successor = cloneCompactStateInitialAtomicStart(Successor)`.
2. `CompactAuthoritativeStore` for the predecessor, then for the successor
   lineage (errors raw).
3. Same lineage → `recovery requires a distinct successor lineage`.
4. `acquireStoreLock(predecessor.lockPath)` (raw error), released on return.
5. `predecessor.Load()` → `load recovery predecessor: %w`.
6. Revision ≠ `ExpectedPredecessorRevision` →
   `fmt.Errorf("%w: expected predecessor revision %q, current %q", ErrConcurrentUpdate, …)`
   (untyped).
7. Correction staged-scope shape (disposition `scope_changed` and
   `compactCorrectionRequiredStagedScopeRecoveryShape`): the authorization
   must equal the seven-line binding (4.9) → else `staged scope recovery
   requires an exact successor-bound maintainer authorization`; then
   `compactCorrectionRequiredStagedScopeRecovery` (error raw; not eligible →
   `correction-required staged scope recovery is not a complete same-base
   index expansion`).
8. Predecessor `correction_required`, disposition not `escalated`, not the
   staged shape, and the authorization ≠ six-line binding →
   `correction-required scope recovery requires an exact maintainer
   authorization binding`.
9. Projection changed (`sameRecoveryProjection` false), not `escalated`,
   not staged → `recovery successor must retain the predecessor projection`.
10. Projection changed, not staged, authorization ≠ six-line binding →
    `compactRecoveryAuthorizationError(successor initial, authorization)`.
11. A non-blank supplied authorization that does not bind
    (`compactRecoverySuppliedAuthorizationBinds`) → the same typed error.
12. `successorStore.Load()`: an error other than not-exist → raw. When
    `RecoveredAt` is zero and an existing successor has recovery
    provenance, reuse its time; still zero → `time.Now().UTC()`.
13. Set `Successor.Recovery` = provenance {predecessor lineage, predecessor
    revision, disposition, trimmed reason, trimmed actor, `RecoveredAt.UTC()`,
    trimmed authorization}. Staged correction shape: copy the
    predecessor's correction budget, set consumed attempts to
    `MaxCompactCorrectionAttempts` and consumed lines to the measured lines.
14. Disposition `escalated`: `deriveCompactRecoveredEvidence` (error raw);
    eligible → `importCompactRecoveredEvidence`.
15. `scanCompactAuthority(ctx, repo)` (operational failures raw).
16. An existing successor: `compactStateEqual` with the prepared successor
    → return the existing record (idempotent replay, no write); else
    `recovery successor lineage already exists with different authority`.
17. Any readable record already recovering from this predecessor →
    `recovery predecessor already has successor`.
18. `Successor.Validate()` raw.
19. Without imported evidence the successor must be pristine reviewing with
    no attempts and no cumulative lines → else `recovery successor must
    start as a fresh reviewing authority`; with evidence it must be
    `validating` → else `recovery successor with imported evidence must
    start in validating state`.
20. `validateCompactRecoveryEdge(predecessor, successor)` (4.9) raw.
21. Authorization equal to `lsh.release-scope-recovery/v1`:
    `BuildReleaseScopeSnapshot` failing or differing (`snapshotsEqual`) →
    `review transaction successor is invalid: live release scope no longer
    matches successor` (`%w` of `ErrInvalidSuccessor`).
22. Projection changed, or a staged workspace-overlay successor:
    `validateLiveRecoverySuccessor` → `%w: repository evidence for selected
    recovery projection changed: %v`.
23. `validateCompactRepositoryEvidence(ctx, root, nil, successor,
    "review/start")` → invalid-successor wrap.
24. `makeCompactRecord`, `writeAtomic(successor StatePath, payload, 0o644)`;
    return the record.

`validateLiveRecoverySuccessor(ctx, repo, expected)`: build a stored
snapshot for a target with the expected kind, projection, intended paths,
ledger IDs and, for `base-diff`, `base-workspace-overlay` and `fix-diff`,
`BaseRef = expected.BaseTree`; error raw; not `snapshotsEqual` → `live
target no longer matches the prepared successor`.

`BuildReleaseScopeSnapshot(ctx, repo)`: repository root (must be the root);
`rev-parse --verify HEAD^{commit}`; `rev-parse --verify <commit>^1^{commit}`
failing → `release-scope recovery requires HEAD to have at least one parent
commit`; build an exact-revision snapshot of that commit, then set kind
`base-diff` and recompute the identity with `snapshotIdentityForProjection`.

### 4.9 Recovery edge and authorization bindings

Bindings (actor and reason trimmed, LF separators, no trailing LF):

```
compactRecoveryAuthorizationBinding(lineage, revision, target, actor, reason) =
lsh.review-recovery-authorization/v1
predecessor_lineage=<lineage>
predecessor_revision=<revision>
target_identity=<target>
actor=<actor>
reason=<reason>

compactApprovedStagedScopeRecoveryAuthorizationBinding(lineage, revision, target, successor, actor, reason) =
the same with a line successor_lineage=<successor> between target_identity and actor
```

`compactRecoverySuppliedAuthorizationBinds(auth, …)`: true for
`lsh.release-scope-recovery/v1`, or when `auth` equals either binding.
`compactRecoveryAuthorizationError(snapshot, auth)`: the typed error with
the snapshot projection (empty → `workspace`), its identity, and
`Repairable = strings.HasPrefix(auth, "lsh.review-recovery-authorization/v1")`.
`sameRecoveryProjection(a, b)`: empty counts as `workspace`.

`validateCompactRecoveryEdge(predecessor CompactRecord, successor CompactState)`:

1. No recovery or a different predecessor lineage → `recovery successor
   does not name its predecessor`.
2. Predecessor revision differs → `recovery predecessor revision mismatch`.
3. Generation ≠ predecessor + 1 → `recovery successor generation must
   follow predecessor`.
4. Consumed correction attempts > 0 outside the correction staged shape →
   `only correction-required staged recovery may preserve consumed
   correction accounting`.
5. Projection changed, not `escalated`, not staged → `recovery successor
   must retain the predecessor projection`.
6. By disposition ("forged" = the stored authorization starts with the
   v1 schema but `compactRecoverySuppliedAuthorizationBinds` is false):
   - `scope_changed` from `approved`: staged approved shape → the
     authorization must equal the seven-line binding, else `approved staged
     scope recovery authorization is not successor-bound` (then accepted);
     release scope (authorization is the sentinel) without
     `compactReleaseScopeRecovery` → `approved recovery target-kind
     transition is not a complete release scope expansion`; otherwise an
     unchanged scope (`compactRecoveryScopeChanged` false) →
     `errCompactApprovedRecoveryScopeUnchanged`; forged → typed
     authorization error.
   - `scope_changed` from `correction_required`: blank authorization →
     `correction-required scope recovery requires explicit maintainer
     authorization`; staged shape: authorization ≠ seven-line binding →
     `correction-required staged scope recovery authorization is not
     successor-bound`, budget changed or consumed attempts ≠
     `MaxCompactCorrectionAttempts` → `correction-required staged scope
     recovery did not preserve correction accounting`; forged → typed
     error; neither `compactRecoveryAddsGenesisPath` nor
     `compactRecoveryContractsGenesisPaths` → `correction-required scope
     recovery requires repository-derived path expansion or pure
     genesis-scope contraction`.
   - `scope_changed` from any other state → `scope-changed recovery
     requires an approved or correction-required predecessor`.
   - `invalidated`: predecessor not `invalidated` →
     `errCompactRecoveryPredecessorNotInvalidated`; forged → typed error.
   - `escalated` with evidence: authorization ≠ six-line binding → typed
     error; then `validateCompactRecoveredEvidenceEdge` (other file) raw.
   - `escalated` without evidence: predecessor neither `escalated` nor a
     historical failed validator → `recovery requires an escalated
     predecessor`; target unchanged (`compactEscalatedRecoveryTargetChanged`
     false) → `errCompactRecoveryTargetUnchanged` (checked **before** the
     binding, an order `compact_reconcile.go`'s classifier relies on);
     authorization ≠ six-line binding → typed error.
   - other → `unsupported recovery disposition`.

Shape predicates:

| Name | True when |
|---|---|
| `compactEscalatedRecoveryTargetChanged(prev, next)` | candidate trees differ **and** identities differ |
| `compactHistoricalFailedValidator(s)` | `correction_required`, correction consumed, no actual lines, empty fix delta, no criteria and no regression, at least one attempt, and the last attempt's criteria or regression did not pass |
| `compactRecoveryScopeChanged(prev, next)` | `classifyCompactTargetRelation(prev, next, prev.Paths, {ExplicitScopeChange: true})` is neither same nor unsafe |
| `compactStagedScopeRecoverySnapshotShape(pred, next)` | initial kind `base-diff`, workspace projection; next `base-workspace-overlay` staged, same base; no intended paths or ledger IDs on either; genesis non-empty; next has more paths and genesis is a subset; next candidate ≠ predecessor current candidate |
| `compactApprovedStagedScopeRecoveryShape` | predecessor `approved` and the snapshot shape |
| `compactCorrectionRequiredStagedScopeRecoveryShape` | predecessor `correction_required` with a forecast, not consumed, and the snapshot shape |
| `compactStagedScopeRecovery(ctx, repo, pred, next)` | a staged `base-diff` build at the initial base (no intended paths) has the predecessor's current candidate, contains genesis, and next has strictly more paths containing it |
| `compactCorrectionRequiredStagedScopeRecovery(ctx, repo, pred, next)` | `(lines, eligible, err)`: shape false → `(0,false,nil)`; staged recovery false or error → as is; changed lines between the predecessor current candidate and next candidate; more than the budget → `staged correction is %d changed lines, exceeding the frozen budget of %d` |
| `compactReleaseScopeRecovery(pred, next)` | initial kind `current-changes`, current kind `current-changes` or `fix-diff`, next `base-diff`, same projection and candidate as current, more paths than genesis and genesis a subset |
| `compactRecoveryAddsGenesisPath(pred, live)` | the path relation is "overlap" and live is not a subset of genesis |
| `compactRecoveryContractsGenesisPaths(pred, live)` | the path relation is "contraction" |

### 4.10 Recovery graph

`scanCompactAuthority(ctx, repo)`: `DiscoverCompactStores` (error raw);
`LoadContext` each; an operational failure (4.11) aborts with that error;
any other load error puts the lineage in `unreadable` (absent from the
graph); readable records are keyed by their own state lineage.

`compactAuthorityGraphViolations(records) (violations map[string]error, children map[string]int)`:
for each record with recovery: predecessor missing → `dangling predecessor
for %q`; predecessor revision differs → `predecessor revision mismatch for
%q`; `validateCompactRecoveryEdge` error → that error; otherwise count the
child and remember the sibling, then walk the ancestry and record `recovery
cycle` when a lineage repeats. Finally every sibling of a predecessor with
two or more valid children that carries no other violation gets `fork at
%q` (the predecessor). Violations are keyed by the successor that carries
the edge.

`compactAuthorityBlockingCause(records, violations, lineage)`: the lineage's
own violation → `(lineage, it)`; else walk predecessors: the first one with
a violation → `(it, cause)`; a repeated lineage → `(it, "recovery cycle")`;
an unknown record ends the walk → `("", nil)`.

`compactAuthorityBlockedLineages`: every record whose blocking cause is
non-empty.

`compactAuthorityLeaves(records, stores)`: stores whose lineage is not
blocked and has no valid child, sorted by lineage.
`CompactAuthorityLeaves(ctx, repo)` = scan then leaves.

`compactAuthorityRemovalRegression(before, after)`: violations of both;
for each lineage violated after (sorted), skip it only when it was violated
before with the same text; otherwise `it would introduce a new authority
graph defect at %q: %w`. Nil when nothing new.
`compactRecordsWithout(records, lineage)`: a copy without that key.

`CompactLineageSuperseded(ctx, repo, lineage)`: scan; true when any
readable record recovers from `lineage`. An unreadable successor
supersedes nothing.

### 4.11 Operational failures

`IsCompactAuthorityOperationalFailure(err)`: true for `context.Canceled`,
`context.DeadlineExceeded`, anything matching `ErrConcurrentUpdate`
(including `*CompactRevisionConflictError` and lock contention),
`*AuthorityLockTimeoutError`, `*AuthorityLockCancelledError`,
`*GitCommandTimeoutError`, `*GitCommandError`, `*GitProcessControlError`,
and an `*os.PathError` that is not `os.ErrNotExist`. False otherwise
(nil, semantic, checksum, parse errors, a missing file).

### 4.12 Correction target classification

`compactStartTargetKindsCompatible(a, b)`: equal, or the pair
`current-changes`/`base-diff` in either order.

`compactTargetProjectionsCompatible(ek, ep, rk, rp)`: empty projection is
`workspace`; equal projections → true; otherwise true only when both kinds
are `current-changes` or `base-diff` and the projections are
`staged`/`workspace` in either order.

`compactStartDeliveryScopeMatches(existing, requested)`: projections and
kinds compatible as above, same base tree, same paths digest, requested
paths equal the existing genesis paths, same intended paths, same proof,
same ledger IDs (identity is not compared).

`classifyCompactCorrectionTarget(ctx, repo, existing, requested, liveValidated)`
(live = requested initial snapshot):

1. Existing not `correction_required`, different projection (exact, no
   empty-means-workspace), incompatible kind, different base, or live
   ledger IDs → unclaimed.
2. Unless `liveValidated`: `ValidateEvidence(live)`; an operational failure
   → `(unclaimed, err)`; another failure → unclaimed.
3. Historical failed validator: escalated target changed → recover, else
   blocked.
4. `correctionScopeRefused(live paths, genesis)`: adds a genesis path →
   recover, else unclaimed.
5. `compactLiveTargetMatchesValidatedSnapshot(existing, live, false)`: same
   candidate as the current one → resume; else
   `compactCorrectionCandidateMatches` (operational error → returned;
   match → resume).
6. Pure genesis contraction → recover; else blocked.

`compactCorrectionCandidateMatches`: no forecast → false; build a
`fix-diff` from the current candidate with the initial projection, intended
paths and fix finding IDs (error raw); different candidate or refused scope
→ false; changed lines (error raw) ≤ remaining budget (error raw).

`compactCorrectionRemainingBudget(s)`: budget < 0, cumulative < 0 or
cumulative > budget → `compact correction accounting cannot derive a
remaining budget`; else budget − cumulative.

`compactCorrectionRecoveryDisposition(existing, live)`: `""` unless
`correction_required`; historical failed validator → `escalated` when the
target changed, else `""`; expansion or contraction → `scope_changed`;
else `""`.

### 4.13 Batch-reconcile marker guard

`compactBatchReconcileMarkerPath(base)` = `base/batch-reconcile-journal.json`.
`ensureNoPreparedCompactBatchReconciliation(base)`: `os.Lstat` of that path;
it exists (any type, a dangling symlink included) →
`ErrCompactBatchReconcilePrepared` itself; not-exist (including a missing
base) → nil; any other error (for example a base that is a regular file) →
`fmt.Errorf("%w: inspect global marker", ErrCompactBatchReconcilePrepared)`
(the cause is dropped). It never reads, writes or removes the marker.

Callers: `CompactAuthoritativeStore`, `DiscoverCompactStores`,
`acquireReadMaintenance`, the T13 lease (after locking
`REVIEW-MAINTENANCE.lock`), `status.go`, `authority_disposition_execute.go`,
`compact_inspect.go`, `compact_burn.go`. `authority_repair.go` and
`status.go` use the path helper directly.

### 4.14 Discovery residue

A lineage directory holding only `.atomic-*`/`.publish-*` files (or
nothing) is invisible to discovery and therefore to the graph, leaves and
supersession; `CompactAuthoritativeStore` still returns a handle for it and
`Load` reports not-exist.

### 4.15 Failure and cancellation

| Path | Leaves on disk |
|---|---|
| `CompactAuthoritativeStore`, `DiscoverCompactStores`, `forensicHistoricalCompactRecord`, `parseCompactRecord`, graph functions | nothing (only T12's removal of the legacy `gentle-ai` store) |
| `LoadContext` on a missing record | nothing; no lease file, no `lsh` directory |
| `LoadContext` on an existing record | the lease file may be created (T13; it stays, empty) |
| `ReplaceContext` refused in steps 1–4 | nothing |
| refused in steps 5–6 | the lease directory chain and `REVIEW-MAINTENANCE.lock` (step 5, unless the context was already done) and `v2/` with `v2/LOCK` (step 6) may be created; they stay, empty |
| refused in steps 7–14 (parse, CAS, successor, evidence, guard, cancellation) | as above plus nothing else: no lineage directory, no state change |
| `writeAtomic` failure | T12: the previous file intact, no `.atomic-*` left; directories created on the way stay; a final directory-sync failure returns an error although the new record is in place |
| trace failure after a write | the record is committed; the trace file may be missing or partial; an error is only reported through `TraceOutcome` or `compactTraceWarn` |
| `CreateOrReplayAtomicStart` refused before step 16 | as `ReplaceContext`: possibly the lease file and `v2/LOCK`, never the lineage directory |
| `RecoverCompactAuthority` refused | possibly the lease file and `v2/LOCK`; no successor directory |

A cancelled context is reported as the context error (or the T13
cancelled-lock type when it happens while waiting), never as a CAS
conflict.

## 5. Package variables

| Name | Value |
|---|---|
| `compactStartLockTimeout`, `compactStartLockPollInterval` | 3.1; tests reassign the first two |
| `compactRetiredStateFieldPaths` | 3.1 |
| `compactTraceWarn` | 3.6; tests reassign it |
| sentinels of 3.1 | as listed |

## 6. Seam

Lists built mechanically by type-checking the module (all packages, test
files included, `golang.org/x/tools/go/packages` with tests) and recording
every identifier declared in a unit file and used from a file outside the
unit (129 before `rt_t2_contract_test.go`, fields and methods counted
individually), and the reverse (223).

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit** (`cli:` is `internal/cli`, the
rest is this package):

| Identifier | Used in |
|---|---|
| type `CompactRecord`, fields `Revision`, `State` | `internal/cli` (artifact, facade, facade exec, inspect candidate, last event closure, lens context, provider role capture, provider roles, start lineage, status nonblocking, correction plan capture, capture unachievable, stop hook) and many package files |
| type `CompactStore`, field `Dir` | `internal/cli` (artifact, facade, facade exec, inspect candidate, last event closure, lens context, provider, provider role capture, provider roles); `authority_disposition_execute.go`, `compact_abandon.go`, `compact_burn.go`, `compact_inspect.go`, `status.go` |
| unexported fields `lineageID`, `repo`, `lockPath`, `maintenanceLockPath` | `authority_disposition_execute.go`, `compact_abandon.go`, `compact_burn.go`, `compact_inspect.go`, `status.go`, `target_status.go`, `target_status_projection.go`, `compact_reviewer_capture.go`, `compact_unachievable_lens.go` |
| fields `TracePath`, `TraceOutcome` of `CompactStore` | `cli:review_facade.go`, `compact_burn.go` |
| `CompactAuthoritativeStore(ctx context.Context, repo, lineageID string) (CompactStore, error)` | `internal/cli` (facade, facade exec, facade new lineage, start lineage, status nonblocking); `compact_result_reopen.go`, `corrected_inspection.go` and others |
| `DiscoverCompactStores(ctx context.Context, repo string) ([]CompactStore, error)` | `cli:review_facade_exec.go`, `cli:review_stop_hook.go`, `target_status.go`, `target_status_projection.go` |
| `CompactAuthorityLeaves(ctx context.Context, repo string) ([]CompactStore, error)` | `cli:review_facade.go` |
| `CompactLineageSuperseded(ctx context.Context, repo, lineageID string) (bool, error)` | `target_status.go` |
| `(CompactStore).Load() (CompactRecord, error)` | `cli` (facade, facade exec, last event closure); `compact_inspect.go`, `corrected_inspection.go`, `targeted_validation_request.go` |
| `(CompactStore).LoadContext(ctx context.Context) (CompactRecord, error)` | `cli` (artifact, facade exec, provider role capture, provider roles, start lineage, status nonblocking, stop hook); `compact_abandon.go` and others |
| `(CompactStore).Replace(expectedRevision, operation string, next CompactState) (string, error)` | `cli` (correction plan capture, facade exec, last event closure) |
| `(CompactStore).ReplaceContext(ctx context.Context, expectedRevision, operation string, next CompactState) (string, error)` | `compact_burn.go`, `compact_result_reopen.go` |
| `(CompactStore).StatePath() string` | `authority_disposition_execute.go`, `compact_burn.go`, `compact_inspect.go`, `compact_reviewer_capture.go`, `compact_unachievable_lens.go`, `target_status.go` |
| `(CompactStore).acquireReadMaintenance(ctx context.Context) (*MaintenanceLock, error)` | `compact_reviewer_capture.go`, `compact_unachievable_lens.go` |
| `(CompactStore).loadCompactRecordLocked() (CompactRecord, error)` | `authority_disposition_execute.go`, `compact_burn.go`, `compact_reviewer_capture.go`, `compact_unachievable_lens.go` |
| `(CompactStore).CreateOrReplayAtomicStart(ctx context.Context, request CompactAtomicStartRequest) (CompactAtomicStartResult, error)` | `cli:review_facade_new_lineage.go` |
| types `CompactAtomicStartRequest` (fields `State`, `Binding`, `TracePath`), `CompactAtomicStartResult` (fields `Record`, `Replayed`, `TraceOutcome`) | `cli` (facade, facade new lineage, lens context, mode) |
| `(*CompactAtomicStartRequest).AdoptFrozenLensSelection(record CompactRecord) bool` | `cli:review_facade.go` |
| type `CompactAtomicStartConflictError` (field `LineageID`) | `cli:review_operation_contract.go` |
| type `CompactRevisionConflictError` (fields `LineageID`, `Expected`, `Current`) | `cli:review_operation_contract.go`, `compact_burn.go` |
| type `CompactRecoveryAuthorizationInexactError` (field `Repairable`), `ErrCompactRecoveryAuthorizationInexact` | `cli:review_operation_contract.go`, `cli:review_facade_exec.go`, `compact_reconcile.go` |
| type `CompactRecoveryRequest` (fields `PredecessorLineageID`, `ExpectedPredecessorRevision`, `Successor`, `Disposition`, `Reason`, `Actor`, `MaintainerAuthorization`), `RecoverCompactAuthority(ctx context.Context, repo string, request CompactRecoveryRequest) (CompactRecord, error)`, `ReleaseScopeRecoveryAuthorization`, `BuildReleaseScopeSnapshot(ctx context.Context, repo string) (Snapshot, error)`, `RecoveryTargetUnchanged(err error) bool`, `ApprovedRecoveryScopeUnchanged(err error) bool`, `RecoveryPredecessorNotInvalidated(err error) bool` | `cli:review_facade_exec.go` |
| type `CompactTraceOutcome` (fields `Persisted`, `ErrorClass`, `Revision`), `(CompactTraceOutcome).Identity() string` | `cli:review_facade.go`, `compact_burn.go` |
| `CompactRevisionForState(state CompactState) (string, error)` | `cli:review_lens_context.go` |
| `IsCompactAuthorityOperationalFailure(err error) bool` | `cli` (facade exec, start lineage); `compact_abandon.go`, `lineage_occupancy.go`, `target_status.go`, `target_status_projection.go` |
| `ErrCompactAuthorityFromNewerRelease` | `cli:review_incident.go` |
| `ErrCompactBatchReconcilePrepared` | `status.go` |
| `ensureNoPreparedCompactBatchReconciliation(base string) error` | `authority_disposition_execute.go`, `compact_burn.go`, `compact_inspect.go`, `status.go`, `store_lock.go` |
| `compactBatchReconcileMarkerPath(base string) string` | `authority_repair.go`, `status.go` |
| `compactStateFileName` | `authority_repair.go`, `compact_reclaim.go`, `status.go`, `store_reset.go` |
| `compactReceiptFileName`, `compactFinalizeJournalFileName` | `compact_reclaim.go` |
| `compactMaintenanceLockPath(authorityRoot string) string` | `authority_disposition_execute.go`, `authority_repair.go`, `compact_inspect.go` |
| `makeCompactRecord(state CompactState) (CompactRecord, []byte, error)` | `compact.go`, `compact_reviewer_capture.go`, `compact_unachievable_lens.go` |
| `parseCompactRecord(payload []byte, lineageID string) (CompactRecord, error)` | `authority_repair.go` |
| `forensicHistoricalCompactRecord(payload []byte, lineageID string) (historicalCompactForensicRecord, bool)`, type `historicalCompactForensicRecord` (field `RawDigest`) | `authority_disposition_execute.go`, `authority_disposition_plan.go`, `compact_inspect.go` |
| `validateCompactRoleResultBounds(values []CompactAdmittedRoleResult) error` | `compact.go` |
| `validateCompactRecoveryEdge(predecessor CompactRecord, successor CompactState) error` | `compact_reconcile.go`, `status.go` |
| `compactRecoveryAuthorizationBinding(lineage, revision, targetIdentity, actor, reason string) string`, `compactRecoveryAuthorizationSchema`, `errCompactRecoveryTargetUnchanged` | `compact_reconcile.go` |
| `scanCompactAuthority(ctx context.Context, repo string) (compactAuthorityScan, error)` (fields `records`, `stores`), `compactAuthorityRemovalRegression(before, after map[string]CompactRecord) error`, `compactRecordsWithout(records map[string]CompactRecord, lineage string) map[string]CompactRecord` | `compact_abandon.go` |
| `compactAuthorityGraphViolations(records map[string]CompactRecord) (map[string]error, map[string]int)` | `authority_repair.go`, `target_status_projection.go` |
| `compactAuthorityBlockingCause(records map[string]CompactRecord, violations map[string]error, lineageID string) (string, error)`, `compactAuthorityLeaves(records map[string]CompactRecord, storeByLineage map[string]CompactStore) []CompactStore` | `target_status_projection.go` |
| type `compactCorrectionTargetClaim`, `compactCorrectionTargetResume`, `compactCorrectionTargetBlocked`, `compactCorrectionTargetRecover`, `classifyCompactCorrectionTarget(ctx context.Context, repo string, existing, requested CompactState, liveAlreadyValidated bool) (compactCorrectionTargetClaim, error)`, `compactCorrectionRecoveryDisposition(existing CompactState, live Snapshot) RecoveryDisposition`, `compactCorrectionRequiredStagedScopeRecovery(ctx context.Context, repo string, predecessor CompactState, next Snapshot) (int, bool, error)`, `compactEscalatedRecoveryTargetChanged(previous, next Snapshot) bool`, `compactHistoricalFailedValidator(state CompactState) bool`, `compactRecoveryAddsGenesisPath(predecessor CompactState, live Snapshot) bool`, `compactStartDeliveryScopeMatches(existing, requested CompactState) bool`, `compactTargetProjectionsCompatible(existingKind TargetKind, existingProjection Projection, requestedKind TargetKind, requestedProjection Projection) bool` | `target_status.go` |
| `compactStartTargetKindsCompatible(existing, requested TargetKind) bool` | `compact_target_relation.go`, `target_status.go` |
| `sameRecoveryProjection(left, right Projection) bool` | `compact_target_relation.go` |
| `compactCorrectionRemainingBudget(state CompactState) (int, error)` | `snapshot.go` |

**Package variables tests reassign**: `compactStartLockTimeout`,
`compactStartLockPollInterval` (`store_test.go`, the T2 contract test),
`compactTraceWarn` (`compact_store_test.go`, the T2 contract test). Each
must stay an assignable package variable of its type.

**Used only by existing tests** (before the T2 contract test):
`compactMaxAdmittedRoleResults`, `compactNonRoleStateSizeLimit`,
`compactRecordSchema`, `compactRecordSizeLimit`, `compactRetiredStateFieldPaths`,
`CompactRecord.Schema`, `CompactAtomicStartConflictError.Field` and its
`Error`, `CompactTraceOutcome.Operation`,
`CompactRecoveryAuthorizationInexactError` fields `Projection` and
`TargetIdentity`, `CompactRecoveryRequest.RecoveredAt`, type
`CompactAtomicStartCorruptionError`, and:

```go
func acquireCompactStartLock(ctx context.Context, path string) (*storeLock, error)
func compactApprovedStagedScopeRecoveryAuthorizationBinding(lineage, revision, targetIdentity, successor, actor, reason string) string
func compactAuthorityFromNewerRelease(err error) bool
func compactRecoveryContractsGenesisPaths(predecessor CompactState, live Snapshot) bool
func compactRecoverySuppliedAuthorizationBinds(authorization, lineage, revision, targetIdentity, successor, actor, reason string) bool
func compactStateRevision(statePayload []byte) string
func retiredCompactSnapshotIdentity(snapshot Snapshot) string
func validateCompactNonRoleStateBounds(state CompactState) error
func validateCompactRecordWritePayload(payload []byte) error
func validateCompactSuccessor(previousRevision string, previous, next CompactState, operation string) error
```

**Additionally used by `rt_t2_contract_test.go`**: the constants
`compactRecoveryAuthorizationSchema`, `compactBatchReconcileMarker`,
`storeLockCoordinationBytes`, the five `compactTraceFailure…` constants,
`retiredRecoveryFinalVerificationRetry`; the sentinels
`errCompactApprovedRecoveryScopeUnchanged`,
`errCompactRecoveryPredecessorNotInvalidated`; `CompactStore` fields
`TracePath`, `TraceOutcome`; `CompactAtomicStartCorruptionError` fields and
`Error`/`Unwrap`; `CompactRevisionConflictError.Error`/`Unwrap`;
`compactTraceWriteError` (fields `class`, `cause`, `Error`, `Unwrap`);
`historicalCompactForensicRecord`; `CompactTraceEntry` (all fields); and:

```go
func (store CompactStore) replaceContextGuarded(ctx context.Context, expectedRevision, operation string, next CompactState, guard func() error) (string, error)
func readCompactRecordPayload(path string) ([]byte, error)
func retiredCompactFieldError(err error) bool
func deleteRetiredCompactField(fields map[string]json.RawMessage, path []string) (bool, error)
func onlyUnpublishedCompactCrashResidue(entries []os.DirEntry, readErr error) bool
func compactAtomicStartActive(state State) bool
func compactAuthorityBlockedLineages(records map[string]CompactRecord, violations map[string]error) map[string]bool
func compactRecoveryAuthorizationError(snapshot Snapshot, authorization string) error
func equalCompactAdmittedRoleResults(left, right []CompactAdmittedRoleResult) bool
func recordCompactTrace(path string, entry CompactTraceEntry) (CompactTraceOutcome, error)
```

Every other name declared in the unit (`compactRecoveryScopeChanged`,
`compactApprovedStagedScopeRecoveryShape`,
`compactCorrectionRequiredStagedScopeRecoveryShape`,
`compactStagedScopeRecoverySnapshotShape`, `compactStagedScopeRecovery`,
`compactReleaseScopeRecovery`, `validateLiveRecoverySuccessor`,
`equalCompactAdmittedReviewAuthority`, `validateCompactRepositoryEvidence`,
`compactCorrectionCandidateMatches`, `decodeTolerantCompactStateView`,
`tolerantCompactStateView`, `forensicRemintedStateValid`,
`forensicRetiredReopenAuditCoherent`, `appendCompactTrace`,
`compactAuthorityScan.unreadable`) is internal to the unit, subject to the
deadcode rule.

### 6.2 Identifiers the unit uses from the rest of the package (223)

Constants: `CausalBehaviorActivated`, `CausalIntroduced`, `CausalWorsened`,
`CompactResultReopenOperation`, `CompactStateSchema`,
`MaxCompactCorrectionAttempts`, `ProjectionStaged`, `ProjectionWorkspace`,
`RecoveryEscalated`, `RecoveryInvalidated`, `RecoveryScopeChanged`,
`RiskHigh`, `StateApproved`, `StateCorrectionRequired`, `StateEscalated`,
`StateInvalidated`, `StateReviewing`, `StateValidating`, `TargetBaseDiff`,
`TargetBaseWorkspaceOverlay`, `TargetCurrentChanges`, `TargetExactRevision`,
`TargetFixDiff`, `compactPathsContraction`, `compactPathsOverlap`,
`compactReviewerResultSizeLimit`, `compactTargetSame`, `compactTargetUnsafe`,
`maintenanceShared`.

Types: `AuthorityLockCancelledError` (`Cause`), `AuthorityLockTimeoutError`
(`Timeout`), `CompactAdmittedRoleResult`, `CompactAtomicStartBinding`,
`CompactRecoveryProvenance`, `CompactResultReopenRequest`,
`CompactSemanticStateError`, `CompactState`, `GitCommandError`,
`GitCommandTimeoutError`, `GitProcessControlError`, `MaintenanceLock`,
`Projection`, `RecoveryDisposition`, `Snapshot`, `SnapshotBuilder`, `State`,
`Target`, `TargetKind`, `compactTargetRelationEvidence`, `storeLock`; and
110 of their fields (the `CompactState` members, the snapshot and target
members, recovery provenance, correction attempt, admitted value, reopen
and atomic-binding members, `RepositoryIdentity.RepositoryRef`,
`SnapshotBuilder.Repo`).

Functions and methods: `(*MaintenanceLock).Release`,
`(*RepositoryIdentityLease).Identity`, `(*RepositoryIdentityLease).Validate`,
`(*storeLock).release`, `(CompactAtomicStartBinding).Validate`,
`(CompactAtomicStartBinding).mismatchState`, `CompactResultReopenAuthorization`,
`(CompactState).CompactReviewView`, `(CompactState).CorrectionAttemptConsumed`,
`(CompactState).Validate`, `OpenRepositoryIdentityLease`,
`(SnapshotBuilder).Build`, `BuildStoredSnapshot`,
`CandidateLocationSupportsCausality`, `ChangedLines`, `ClassifySnapshotRisk`,
`ValidateEvidence`, `changedPaths`, `repositoryRoot`, `acquireLocalStoreLock`,
`acquireMaintenanceLock`, `acquireStoreLock`, `classifyCompactPathSetRelation`,
`classifyCompactTargetRelation`, `cloneCompactAtomicStartBinding`,
`cloneCompactStateInitialAtomicStart`, `compactAtomicStartMismatch`,
`compactLiveTargetMatchesValidatedSnapshot`, `compactPristineReviewing`,
`compactResultReopenAuditQuarantineLenses`, `compactResultReopenReferences`,
`compactReviewEvidenceHash`, `compactStateEqual`, `correctionScopeRefused`,
`deriveCompactCapturePhaseRevision`, `deriveCompactRecoveredEvidence`,
`equalCompactAgentEscalation`, `equalCompactAtomicStartBinding`,
`equalCompactResultReopenReferences`, `equalStrings`,
`importCompactRecoveredEvidence`, `pathsAreSubset`,
`rebuildCurrentSnapshotEvidence`, `reopenCompactAdmittedRoleResults`,
`reviewAuthorityRoot`, `runGit`, `snapshotIdentityForProjection`,
`snapshotsEqual`, `validSHA256`, `validateCompactPostLifecycleState`,
`validateCompactRecoveredEvidenceEdge`, `validateLineageID`, `writeAtomic`,
`writeLengthPrefixed`.

Variables: `EmptyFixDeltaHash`, `ErrCompactCorrectionConsumed`,
`ErrConcurrentUpdate`, `ErrInvalidSuccessor`,
`errCompactRetiredAdmittedLensView`, `errCompactRetiredApprovedEvidence`,
`errCompactRetiredFixFindingView`, `errCompactRetiredRecoveryDisposition`,
`errCompactRetiredReopenAudit` (the forensic loop compares their `Error()`
texts, not identities).

### 6.3 File names

Keep the four names. `.refusal-ratchet-baseline.txt` keys entries by
`compact_store.go` and `compact_batch_reconcile_journal.go`; the risk
classifier lists `internal/reviewtransaction/compact_store.go` as an
authority path (`risk.go`, `risk_test.go`, `risk_gated_test.go`,
`rt_t4_contract_test.go`); `compact_reviewer_capture_test.go`
(`TestCompactReviewerResultSidecarOwnersAreAbsent`) reads
`compact_store.go` by name and requires that it contains none of
`CompactReviewerResultsDir`, `reviewer-results`, `reviewResultArtifactPath`,
`CompactIncidentsDir`, `EnsureCompactIncidentsDir`, `ResultDispositions`
(case-sensitive, comments included; the lower-case JSON key
`result_dispositions` is fine). The partition plan names all four.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT2…`), and the helper names listed
there. Non-test code must not declare any of them. In this unit's area the
tests declare `newCompactTestState`, `newCompactTestStateWithIntended`
(`compact_store_test.go`), `compactAtomicStartFixture`,
`compactAtomicRequestForState`, `createAtomicCompactAuthority`,
`compactAtomicStartStore`, `compactAtomicStartHash`
(`compact_atomic_start_test.go`), `injectRetiredCompactStateField`
(`compact_historical_compat_test.go`), `writeCompactFixtureRecord` and the
other fixtures of `compact_fixture_test.go`, and the `issue2995…` helpers.
The T2 contract test reuses `initSnapshotRepo`, `canonicalTempDir`,
`newCompactTestState`, `compactAtomicStartStore`,
`compactAtomicStartFixture`.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): no entry for any unit
  file. Every function of the unit must stay reachable from `cmd/lsh`
  (`replaceContextGuarded` through `ReplaceContext`,
  `acquireCompactStartLock` through atomic START, the test-only helpers of
  6.1 through their production callers). The ratchet counts functions only,
  so the unreferenced constant `storeLockCoordinationBytes` does not trip it.
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today
  (each needs a site in this file with exactly this literal, as an
  `errors.New` argument or a `fmt.Errorf` format without `%w`, and no
  by-design marker):
  - `compact_batch_reconcile_journal.go`: `compact batch reconciliation is
    prepared; exact replay is required`.
  - `compact_store.go` (39): `approved predecessor scope has not changed`,
    `approved recovery target-kind transition is not a complete release
    scope expansion`, `approved staged scope recovery authorization is not
    successor-bound`, `candidate-causal compact finding is not on a
    repository-derived changed line`, `compact correction size does not
    match repository evidence`, `compact correction snapshot is not
    repository-derived`, `compact review operation is required`, `compact
    review state checksum mismatch` (two sites), `compact risk inputs do not
    match repository evidence`, `compact state lineage does not match its
    directory`, `correction-required scope recovery requires an exact
    maintainer authorization binding`, `correction-required scope recovery
    requires explicit maintainer authorization`, `correction-required scope
    recovery requires repository-derived path expansion or pure
    genesis-scope contraction`, `dangling predecessor for %q`, `escalated
    recovery requires an exact maintainer authorization binding`,
    `escalated recovery successor target has not changed`, `fork at %q`,
    `initial compact snapshot is not repository-derived`, `invalid compact
    review state record`, `live target no longer matches the prepared
    successor`, `multiple JSON values in compact review state` (two sites),
    `predecessor revision mismatch for %q`, `recovery cycle` (two sites),
    `recovery predecessor already has successor`, `recovery predecessor
    revision mismatch`, `recovery requires a distinct successor lineage`,
    `recovery requires an escalated predecessor`, `recovery requires an
    invalidated predecessor`, `recovery successor does not name its
    predecessor`, `recovery successor generation must follow predecessor`,
    `recovery successor lineage already exists with different authority`,
    `recovery successor must retain the predecessor projection` (two
    sites), `recovery successor must start as a fresh reviewing authority`,
    `recovery successor with imported evidence must start in validating
    state`, `release-scope recovery requires HEAD to have at least one
    parent commit`, `reviewer result reopen does not carry the exact
    maintainer authorization`, `reviewer result reopen lacks an exact
    predecessor authority`, `scope-changed recovery requires an approved or
    correction-required predecessor`, `unsupported recovery disposition`.

  By-design markers today (`// refusal:by-design <shape>: <reason>`,
  trailing on the refusal line unless noted), 15 sites:
  - human-authority: `staged scope recovery requires an exact
    successor-bound maintainer authorization`, `correction-required staged
    scope recovery authorization is not successor-bound`;
  - world-action: `correction-required staged scope recovery is not a
    complete same-base index expansion`, `staged correction is %d changed
    lines, exceeding the frozen budget of %d`, `only correction-required
    staged recovery may preserve consumed correction accounting`,
    `correction-required staged scope recovery did not preserve correction
    accounting`, `compact correction accounting cannot derive a remaining
    budget`, both `compact review state record exceeds the 32 MiB limit`
    sites (read and write), `complete corrected candidate is not
    repository-derived`, `reviewer result reopen does not carry a canonical
    quarantine set`, `compact review state has more than six admitted role
    values`, `compact admitted role value exceeds the four MiB limit`,
    `compact non-role state exceeds the seven MiB limit`, and `compact
    review state %q carries fields retired before this build and can no
    longer be loaded` (marker on the line **above** the `return`).

  `ErrCompactAuthorityFromNewerRelease` is outside both lists: the
  ratchet's continuation pattern `lsh [a-z][a-z-]*` matches `lsh than` in
  its text, which counts as a named continuation. Rewording it so that no
  `lsh <lowercase word>` remains would make it a new unbaselined refusal.
  Messages with `%w`, the `Sprintf` `Error()` methods and the `Errorf`
  wrappers are outside the ratchet. Any new refusal literal in these files
  must be added to the baseline or carry a marker.
- **Guard population** marker: one site, in
  `compactAuthorityRemovalRegression`, on the line above the
  same-text skip: `// guard:population authority-repair-removal too-tight:
  legitimate repair removals may leave pre-existing unchanged graph defects
  but must not introduce or alter a defect`.
- **Named continuations** (`internal/cli/review_named_continuation_test.go`
  parses every string literal of the package): no literal of the unit
  contains the text `lsh review` followed by a verb, and none carries a
  `--flag`; keep it that way.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| standard library | `bytes`, `context`, `crypto/sha256`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io`, `os`, `path/filepath`, `reflect`, `sort`, `strings`, `time` |

## 8. Tests

Existing tests around the unit: `compact_store_test.go` (bounds, admitted
value digests, trace outcomes and the warning seam, successor immutability
of request context and escalation), `compact_store_conflict_message_test.go`,
`compact_atomic_start_test.go` (create, exact replay, conflicts, corruption,
cancellation), `compact_forward_authority_test.go` (newer-release
sentinel), `compact_scope_recovery_test.go`, `compact_scoped_walks_test.go`,
`compact_forged_authorization_test.go`, `compact_damaged_store_exit_test.go`,
`compact_batch_reconcile_journal_test.go`, the abandon tests,
`store_test.go` (start-lock polling), `compact_reviewer_capture_test.go`
(file-content scan), the compatibility tests
`compact_issue2995_classification_test.go` and
`compact_historical_compat_test.go` with their `testdata` fixtures
(retired fields, forensic classification of released records), and in
`internal/cli` the operation-contract, facade, recover and incident tests.

Added: `internal/reviewtransaction/rt_t2_contract_test.go` (18 tests,
`TestContractT2…`). It pins every constant, sentinel text and the retired
path set; the error type texts, fields and unwrap chains and the three
recovery predicates; the record envelope byte layout (schema line, revision
line, two-space indent, one trailing LF, no envelope `omitempty`), the
revision pre-image with HTML escaping, `CompactRevisionForState`, the
compact-equals-marshal property and the forensic negative; the strict parse
refusals in order (truncation, newer-release field in state and envelope,
second value, schema and revision syntax, semantic error before lineage,
lineage before checksum, checksum and state drift); the retired-field paths
(bound revision → retired refusal, unbound → wrapped strict error, wrong
nesting, predicates, deletion through objects and arrays); the 32 MiB read
and write bounds and the role and non-role bounds; the batch marker guard
for files, directories, dangling links and an uninspectable base; the store
layout, no-creation, discovery filtering and order, crash residue, and the
marker refusals of store, discovery and a pre-existing handle; the full
`ReplaceContext` path (pre-lock refusals creating nothing, CAS against an
absent record, the first-write rule, guard placement, the persisted bytes
and mode, identical replay ignoring the expected revision, the typed stale
CAS text, the record-versus-Pn revision split, the trace lines with and
without `previous_revision`, an unsupported operation, store-lock
contention, and a maintenance-lease block under a deadline); loads that do
not create the lease; atomic START refusals, Pn re-derivation, replay and
corruption; start-lock cancellation and timeout; the recovery authorization
bindings; graph violations, leaves, blocking cause and removal regression;
the operational-failure table; the compatibility predicates; successor
immutability and per-operation texts; and the trace file format, failure
classes and identity.

### Not pinned by a test

- `RecoverCompactAuthority` end to end in each disposition (covered by
  `compact_scope_recovery_test.go`, the forged-authorization, recovered
  evidence and CLI recover tests), and its step-6 untyped CAS text.
- `validateCompactRecoveryEdge` branch by branch beyond the generation rule
  (covered in part by the scope-recovery, forged-authorization and
  reconcile classifier tests).
- The forensic fingerprint on a genuine prior-schema record (covered by
  `compact_issue2995_classification_test.go` with released fixtures).
- `classifyCompactCorrectionTarget`, `compactCorrectionCandidateMatches`
  and `compactStartDeliveryScopeMatches` on real repositories (covered by
  the target-status tests).
- `validateCompactRepositoryEvidence` branches (covered by the lifecycle,
  correction and reopen tests).
- A fork violation and a `recovery cycle` violation inside
  `compactAuthorityGraphViolations` (both need valid recovery edges).
- The `sync_failed`, `write_failed` and `close_failed` trace classes and
  `unknown_failed`.
- `writeAtomic` failures in a store write (T12 pins them for
  `writeAtomic` itself).
- `BuildReleaseScopeSnapshot` refusal for a root commit.

## 9. Defects and oddities (pinned as-is)

1. **An identical successor replays before the CAS**: `ReplaceContext`
   returns the current revision when the successor equals the stored state,
   whatever `expectedRevision` and `operation` say, so a stale caller that
   happens to write the same state succeeds.
2. **Semantic validation runs before the lineage and checksum checks**, so
   tampered bytes that also break `Validate` report a semantic error (with
   the record's lineage), not a checksum mismatch.
3. **The checksum check re-runs `makeCompactRecord`**, so a stored state
   that breaks a size bound reads as `compact review state checksum
   mismatch`.
4. **Two lineages in two retired-field messages**: the tolerant failure
   prints the caller's lineage argument, the retired refusal prints the
   record's own lineage.
5. **A retired leaf name at any depth sends the strict error to the
   tolerant path**, which then fails with the same unknown-field text
   twice in one message.
6. **An unknown envelope field is reported as authority from a newer
   release.**
7. **Atomic START has no repository-evidence check and no CAS**; it
   replays by binding only.
8. **Atomic START takes the shared maintenance lease twice** (once with the
   caller's context, again inside each `acquireStoreLock` poll with
   `context.Background()`).
9. **`RecoverCompactAuthority` locks through the predecessor's handle**;
   because `v2/LOCK` is shared that serializes every lineage. Its own CAS
   failure is an untyped `ErrConcurrentUpdate` wrap, not
   `CompactRevisionConflictError`, and its successor write has no CAS.
10. **`ensureNoPreparedCompactBatchReconciliation` treats any existing
    entry as a prepared batch** (a directory or a dangling symlink too),
    and an uninspectable base as prepared, dropping the cause.
11. **`storeLockCoordinationBytes` is referenced nowhere**, and
    `compact_shared_lock.go` holds nothing else.
12. **`classifyCompactCorrectionTarget` compares projections exactly**
    (empty is not `workspace` there), unlike the START compatibility
    predicates.
13. **`ErrCompactAuthorityFromNewerRelease` satisfies the refusal ratchet
    only by the accident that `lsh than` matches its continuation pattern.**
14. **The cycle loop of `compactAuthorityGraphViolations` reads
    `records[parent]` without a presence check**: a missing ancestor
    yields a zero record (no recovery) and silently ends the walk.
15. **A lost CAS still leaves `v2/LOCK`** (and possibly the lease file)
    behind, although nothing of the lineage is written.
16. **`compactTraceWarn` is only used when `TraceOutcome` is nil**; atomic
    START never warns.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/reviewtransaction/compact_atomic_start_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_batch_reconcile_journal_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_damaged_store_exit_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_fixture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_forged_authorization_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_forward_authority_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_historical_compat_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_issue2995_classification_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_reviewer_capture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_scope_recovery_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_scoped_walks_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_conflict_message_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/legacy_history_opaque_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/legacy_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/projection_compatibility_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/repository_context_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_gated_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/shadow_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestCompactReviewerResultSidecarOwnersAreAbsent`.
