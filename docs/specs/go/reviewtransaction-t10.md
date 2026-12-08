# Package `internal/reviewtransaction`, unit T10 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`, no build tags):
`compact_abandon.go`, `compact_inspect.go`, `status.go`,
`lineage_occupancy.go`, `status_phase_timings.go`,
`review_session_permission.go`. The rest of the package is not part of the
unit and must keep compiling against it; section 6 lists what it,
`internal/cli` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

| Part | File | What it does |
|---|---|---|
| Abandonment | `compact_abandon.go` | declares one compact-v2 lineage lost and moves it (with every recovery successor) into the audited quarantine, gated by an exact V2 maintainer authorization binding; refuses the retired V1 binding; replays a committed abandonment; read-only eligibility for callers that print the command |
| Recovery inspection | `compact_inspect.go` | the single read-only loader of every compact-v2 record, the classification of every recovery edge (missing predecessor, fork, cycle, anomaly classes), entry diagnostics, and the operator-facing "sanctioned exit" per invalid edge |
| Authority inventory | `status.go` | the `review status` authority inventory: one entry per lineage directory, lock evidence, repository-scope diagnostics, the recovery graph marking (recovered, superseded, fork, cycle) |
| Lineage occupancy | `lineage_occupancy.go` | whether one exact lineage path exists in any version root, and whether its frozen START came from another worktree |
| Status phase timings | `status_phase_timings.go` | an opt-in, mutex-guarded collector of wall-clock durations for four named status phases, carried in a `context.Context` |
| Session permission | `review_session_permission.go` | the clone-local, per-session standing permission file ("Review and allow this session"): check, record, revoke |

Dependencies on other packages: standard library and `internal/pathquote`
(section 7).

## 2. Common rules

| Name | Rule |
|---|---|
| lineage ID | `validateLineageID` (other file): 1–128 bytes matching `^[a-z0-9]+(?:-[a-z0-9]+)*$`; error `lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes` |
| authority root (`base`) | `reviewAuthorityRoot(ctx, repo) (base, repositoryRoot, err)` (other file) = `<git-common-dir>/lsh/review-transactions`; it never creates the directory (but deletes a legacy `<git-common-dir>/gentle-ai` store as a side effect) |
| version root | `base/v2` (compact). `base/v3` exists only as a name probed by occupancy |
| store lock | `base/v2/LOCK` |
| quarantine root | `base/quarantine`; one directory per moved entry, holding `reclaim-record.json` and `residue/` (format: T9 spec 3.3) |
| batch marker | `base/batch-reconcile-journal.json`; its presence means `ErrCompactBatchReconcilePrepared` (`compact batch reconciliation is prepared; exact replay is required`) |
| `<Q>` | `pathquote.Quote(path)` |
| `%q` | Go quoting (`fmt` verb) |

All JSON in this unit uses `encoding/json` defaults (declaration order,
HTML escaping on).

## 3. Formats

### 3.1 Abandonment types (`compact_abandon.go`)

```go
const CompactAbandonAuthorizationSchema = "lsh.review-abandon-authorization/v2"
const compactLegacyAbandonAuthorizationSchema = "lsh.review-abandon-authorization/v1"
const compactAbandonUnavailable = "unavailable"
const (
	CompactAbandonReasonOperatorDisposition = "operator_disposition"
	CompactAbandonReasonRetiredSchema       = "retired_schema"
)

type CompactAbandonRequest struct {
	LineageID, ExpectedRevision, Reason, Actor, MaintainerAuthorization string
	AbandonedAt time.Time
}

type CompactAbandonResult struct {
	CompactReclaimRecord               // embedded: the requested lineage's own record
	Cascaded []CompactReclaimRecord    // every other moved entry, in quarantine order
}

type CompactDiscardedWorkSummary struct {
	CapturedLensResults []string `json:"captured_lens_results"`
	FindingsPresent     bool     `json:"findings_present"`
	Unverifiable        bool     `json:"unverifiable,omitempty"`
}

type CompactAbandonmentProof struct {
	Schema               string                      `json:"schema"`
	LineageID            string                      `json:"lineage_id"`
	Revision             string                      `json:"revision"`
	SnapshotIdentity     string                      `json:"snapshot_identity"`
	DiscardedWork        CompactDiscardedWorkSummary `json:"discarded_work"`
	AuthorizationBinding string                      `json:"authorization_binding,omitempty"`
}

// Historical only (decode pre-V2 reclaim records; nothing writes them).
type CompactPristineAbandonmentProof struct {
	LineageID          string `json:"lineage_id"`
	Revision           string `json:"revision"`
	SnapshotIdentity   string `json:"snapshot_identity"`
	State              State  `json:"state"`
	InvalidationReason string `json:"invalidation_reason,omitempty"`
}
type CompactIncompleteAbandonmentProof struct {
	LineageID        string   `json:"lineage_id"`
	Revision         string   `json:"revision"`
	SnapshotIdentity string   `json:"snapshot_identity"`
	CapturedLenses   []string `json:"captured_lenses"`
	UncapturedLenses []string `json:"uncaptured_lenses"`
}

type CompactAbandonEligibility struct {
	Eligible         bool
	Revision         string
	SnapshotIdentity string
	DiscardedWork    CompactDiscardedWorkSummary
	Cascade          []string
	suffix           string // unexported: the binding lines after actor=
}
```

The four proof types are fields of `CompactReclaimRecord` (T9) and are
persisted inside `reclaim-record.json`, so every tag and `omitempty` is a
disk format. Examples:

```json
{"schema":"lsh.review-abandon-authorization/v2","lineage_id":"l","revision":"r","snapshot_identity":"s","discarded_work":{"captured_lens_results":[],"findings_present":false,"unverifiable":true}}
{"schema":"","lineage_id":"","revision":"","snapshot_identity":"","discarded_work":{"captured_lens_results":null,"findings_present":false},"authorization_binding":"b"}
{"lineage_id":"l","revision":"r","snapshot_identity":"s","state":"reviewing"}
{"lineage_id":"l","revision":"","snapshot_identity":"","captured_lenses":null,"uncaptured_lenses":null}
```

### 3.2 The V2 authorization binding

`compactAbandonAuthorizationBindingV2(lineage, revision, snapshotIdentity, actor, reason string, discarded CompactDiscardedWorkSummary) string`
(exported twin `RenderCompactAbandonAuthorization`, same signature): LF
joined, no trailing LF:

```text
lsh.review-abandon-authorization/v2
lineage=<lineage>
revision=<revision>
snapshot_identity=<snapshotIdentity>
reason=<reason, exactly as given>
captured_lens_results=<CapturedLensResults joined by ",">
findings_present=<true|false>
actor=<strings.TrimSpace(actor)>
```

followed by the ninth line `discarded_work=unverifiable` only when
`discarded.Unverifiable`. The actor is trimmed; the reason is not.

Cascade suffix (built by the plan, 4.1.3): for each cascaded successor, in
quarantine order, one line

```text
cascade=<lineage>@<revision> snapshot_identity=<identity> captured_lens_results=<joined> findings_present=<bool>
```

with ` discarded_work=unverifiable` appended when that successor's summary
is unverifiable. The suffix is `"\n" + lines joined by "\n"`, or empty when
there are no lines. `(CompactAbandonEligibility).Authorization(lineage,
actor, reason)` = the binding over the eligibility's revision, snapshot
identity and discarded work, plus the suffix.

Example (`RenderCompactAbandonAuthorization("lin","sha256:r","sha256:s","  ann  ","operator_disposition",{["01-security","02-tests"],true,false})`):

```text
lsh.review-abandon-authorization/v2
lineage=lin
revision=sha256:r
snapshot_identity=sha256:s
reason=operator_disposition
captured_lens_results=01-security,02-tests
findings_present=true
actor=ann
```

**Rerun text** (`compactAbandonV2Rerun(repo, lineage, revision, actor, reason, binding string) string`):

```text
Re-run `lsh review abandon --cwd %q --lineage %q --expected-revision %q --reason %q --actor %q --maintainer-authorization <the exact binding below>` using schema lsh.review-abandon-authorization/v2:
<binding>
```

arguments in that order: repo, lineage, revision, reason, trimmed actor.

### 3.3 Recovery inspection report (`compact_inspect.go`)

```go
type CompactRecoveryInspectionReport struct {
	Complete         bool                             `json:"complete"`
	Valid            bool                             `json:"valid"`
	Totals           CompactRecoveryInspectionTotals  `json:"totals"`
	Edges            []CompactRecoveryEdgeInspection  `json:"edges"`
	EntryDiagnostics []CompactRecoveryEntryDiagnostic `json:"entry_diagnostics"`
	historical       map[string]historicalCompactForensicRecord // not serialized
}
type CompactRecoveryInspectionTotals struct {
	CompactEntries   int `json:"compact_entries"`
	LoadedEntries    int `json:"loaded_entries"`
	Edges            int `json:"edges"`
	ValidEdges       int `json:"valid_edges"`
	InvalidEdges     int `json:"invalid_edges"`
	EntryDiagnostics int `json:"entry_diagnostics"`
}
type CompactRecoveryEdgeInspection struct {
	PredecessorLineageID        string   `json:"predecessor_lineage_id"`
	RecordedPredecessorRevision string   `json:"recorded_predecessor_revision"`
	ObservedPredecessorRevision string   `json:"observed_predecessor_revision"`
	SuccessorLineageID          string   `json:"successor_lineage_id"`
	SuccessorRevision           string   `json:"successor_revision"`
	Valid                       bool     `json:"valid"`
	AnomalyClasses              []string `json:"anomaly_classes"`
	Problems                    []string `json:"problems"`
	NonReconcilableReason       string   `json:"non_reconcilable_reason,omitempty"`
}
type CompactRecoveryEntryDiagnostic struct {
	LineageID string `json:"lineage_id"`
	Problem   string `json:"problem"`
}
type CompactRecoverySanctionedExit struct {
	SuccessorLineageID string `json:"successor_lineage_id"`
	Operation          string `json:"operation,omitempty"`
	Blocked            string `json:"blocked,omitempty"`
}
const (
	CompactRecoveryEdgeExitAbandon = "review abandon"
	CompactRecoveryEdgeExitRepair  = "review repair"
)
```

`lsh review inspect-authority` (`internal/cli/review_inspect_authority.go`)
copies `Complete`, `Valid`, `Totals`, `Edges`, `EntryDiagnostics` and the
exits into its own JSON, so all of these tags are CLI output. The edge
struct is also a binding identity compared byte-for-byte by batch
reconciliation (other unit): it must not gain fields that depend on the live
store.

Entry problem vocabulary:

| Constant | Value |
|---|---|
| `compactInspectionEntryMissing` | `missing_compact_state` |
| `compactInspectionEntryUnreadable` | `unreadable_compact_state` |
| `compactInspectionEntryMalformed` | `malformed_compact_state` |
| `compactInspectionEntryOutdated` | `outdated_compact_state` |
| `compactInspectionEntryUnexpected` | `unexpected_authority_root_entry` |

Edge problem texts produced here: `missing predecessor`, `recovery fork`,
`recovery cycle`, plus the classifier's validation error text (T9 4.1).

Example (empty store): `{"complete":true,"valid":true,"totals":{"compact_entries":0,"loaded_entries":0,"edges":0,"valid_edges":0,"invalid_edges":0,"entry_diagnostics":0},"edges":[],"entry_diagnostics":[]}`.

### 3.4 Authority inventory (`status.go`)

```go
const ReviewAuthorityStatusSchema = "lsh.review-authority-status/v1"

type AuthorityStatus string     // values below
type AuthorityVersion string    // AuthorityVersionCompact = "compact-v2"
type AuthorityLockStatus string // "owned", "released", "ambiguous"

type AuthorityInventoryEntry struct {
	Version          AuthorityVersion             `json:"version"`
	LineageID        string                       `json:"lineage_id,omitempty"`
	Path             string                       `json:"path"`
	Status           AuthorityStatus              `json:"status"`
	State            State                        `json:"state,omitempty"`
	Revision         string                       `json:"revision,omitempty"`
	SnapshotIdentity string                       `json:"snapshot_identity,omitempty"`
	DiscardedWork    *CompactDiscardedWorkSummary `json:"discarded_work,omitempty"`
	ChainIdentity    string                       `json:"chain_identity,omitempty"`
	Recovery         *CompactRecoveryProvenance   `json:"recovery,omitempty"`
	Problems         []string                     `json:"problems"`
	compact          *CompactRecord               // not serialized
}
type AuthorityLockEvidence struct {
	Version   AuthorityVersion    `json:"version"`
	LineageID string              `json:"lineage_id,omitempty"`
	Path      string              `json:"path"`
	Status    AuthorityLockStatus `json:"status"`
	Owner     *storeLockOwner     `json:"owner,omitempty"`
	Problem   string              `json:"problem,omitempty"`
}
type AuthorityInventoryDiagnostic struct {
	Path    string `json:"path"`
	Problem string `json:"problem"`
}
type AuthorityStatusReport struct {
	Schema        string                         `json:"schema"`
	Operation     string                         `json:"operation"`
	Repository    string                         `json:"repository"`
	Complete      bool                           `json:"complete"`
	Authoritative bool                           `json:"authoritative"`
	Status        AuthorityStatus                `json:"status"`
	Entries       []AuthorityInventoryEntry      `json:"entries"`
	Locks         []AuthorityLockEvidence        `json:"locks"`
	Diagnostics   []AuthorityInventoryDiagnostic `json:"diagnostics"`
}
```

| Constant | Value |
|---|---|
| `AuthorityStatusClean` | `clean` |
| `AuthorityStatusActive` | `active` |
| `AuthorityStatusApproved` | `approved` |
| `AuthorityStatusEscalated` | `escalated` |
| `AuthorityStatusInvalid` | `invalid` |
| `AuthorityStatusInvalidated` | `invalidated` |
| `AuthorityStatusIncomplete` | `incomplete-store-entry` |
| `AuthorityStatusReset` | `reset-in-progress` |
| `AuthorityStatusSuperseded` | `superseded` |
| `AuthorityStatusRecovered` | `recovered` |
| `AuthorityLockOwned` / `Released` / `Ambiguous` | `owned` / `released` / `ambiguous` |

The CLI encodes the report as-is (`internal/cli/review_facade.go`, `lsh
review status` without a target), so the whole shape is CLI output.
`ReviewAuthorityStatusSchema` is also advertised by `review capabilities`.

Example (fresh repository, `<repo>` the canonical root):

```json
{"schema":"lsh.review-authority-status/v1","operation":"review/status","repository":"<repo>","complete":true,"authoritative":true,"status":"clean","entries":[],"locks":[],"diagnostics":[]}
```

Lock evidence example: `{"version":"compact-v2","path":"/p","status":"released"}`.
Entry example: `{"version":"compact-v2","path":"/p","status":"clean","problems":null}`.

### 3.5 Status phase timings (`status_phase_timings.go`)

```go
type StatusPhase string
const (
	StatusPhaseRepositoryIdentityResolution   StatusPhase = "repository_identity_resolution"
	StatusPhaseSnapshotConstruction           StatusPhase = "snapshot_construction"
	StatusPhaseImplicitBaseRangeDerivation    StatusPhase = "implicit_base_range_derivation"
	StatusPhasePredecessorConsumptionAncestry StatusPhase = "predecessor_consumption_ancestry"
)
var statusPhasesInOrder = []StatusPhase{ /* the four, in this order */ }

type StatusPhaseTiming struct {
	Phase      StatusPhase   `json:"phase"`
	Duration   time.Duration `json:"-"`
	DurationMs int64         `json:"duration_ms"`
	Count      int           `json:"count"`
	InFlight   bool          `json:"in_flight,omitempty"`
}
type StatusPhaseTimingSnapshot struct {
	Phases      []StatusPhaseTiming `json:"phases"`
	ActivePhase StatusPhase         `json:"active_phase,omitempty"`
}
type StatusPhaseTimings struct {
	mu          sync.Mutex
	active      StatusPhase
	activeStart time.Time
	durations   map[StatusPhase]time.Duration
	counts      map[StatusPhase]int
	now         func() time.Time // tests replace it
}
```

### 3.6 Session permission file (`review_session_permission.go`)

| Item | Value |
|---|---|
| directory | the clone-local mode directory `cloneLocalRDDModeRoot(ctx, repo, create)` (T14 5.2): `<git-common-dir>/lsh/review-mode/rar-authority/v1/rdd-mode` |
| file name | `session-permission-` + lowercase hex SHA-256 of the session ID bytes + `.json` (`rddSessionPermissionName`) |
| exact content | `{"schema":"lsh.review-session-permission/v1"}` + LF (`rddSessionPermissionPayload`) |
| mode | `0600` (private file, written by `publishPrivateRARImmutable`, T14 4.9) |
| usable session ID | `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$` (`usableRDDSessionID`) |

The name never matches the override generation pattern `gen-%010d.json`, so
the override head scan (T14) ignores it.

## 4. Behavior

### 4.1 Abandonment

#### 4.1.1 `InspectCompactPristineAbandonment(ctx, repo, lineage) (CompactAbandonEligibility, error)`

Read-only, takes no lock, writes nothing.

1. Context error returned.
2. Invalid lineage → zero value, `nil` (not an error).
3. `reviewAuthorityRoot` (error returned).
4. `lstat(base/v2/<lineage>)`: "not exist" → zero value, `nil`; other error
   → `inspect abandon target: %w`. Any object counts as present (file,
   directory, symlink).
5. Plan (4.1.3) with `v2Present = true` (error returned).
6. `Eligible: true` with the plan's revision, snapshot identity, discarded
   work, cascade and suffix.

Example: an entry directory with no `review-state.json` gives revision and
snapshot `unavailable`, discarded work `{[], false, true}`, no cascade, empty
suffix, so its authorization is the eight lines plus
`discarded_work=unverifiable`.

#### 4.1.2 Discarded-work summary

`compactAbandonDiscardedWork(ctx, store, record) (CompactDiscardedWorkSummary, error)`:
context error returned; otherwise the summary below, and on any failure the
context error if there now is one, else
`{CapturedLensResults: [], Unverifiable: true}` with no error.

`compactDiscardedWorkSummary(ctx, store, record) (CompactDiscardedWorkSummary, error)`
(also used by the inventory, 4.3.2):

1. `record.State.CompactReviewView()`; error → `derive admitted discarded
   work: %w`.
2. Captured = for each admitted role result that is not accounting-only
   (`IsAccountingOnlyAdmittedRoleResult`) and whose role is
   `CompactRoleLens`: `fmt.Sprintf("%02d-%s", SelectedOrder, Lens)`; sorted;
   never nil. `FindingsPresent = len(view.Findings) > 0`.
3. No captured entries → return.
4. `store.repo` empty → `reviewer result store has no repository`.
5. `SnapshotBuilder{Repo: store.repo}.FrozenCandidateContext(ctx,
   InitialSnapshot)`; error → `derive frozen reviewer context: %w`.
6. For every admitted result with role lens (accounting-only included):
   - canonical value (`canonicalCompactRoleValue`) fails, or
     `compactPreservedPayloadDigest(value + LF)` ≠ `ArtifactDigest` →
     `admitted reviewer record value is invalid`;
   - strict decode (unknown fields refused, exactly one JSON value) into
     `compactAdmittedReviewerResult` fails → `decode admitted reviewer
     record value`;
   - `NewArtifactSubject(state, entry capture revision, frozen, lens,
     order, envelope correction target)` fails, schema ≠
     `AdmittedReviewerResultSchema`, subject ≠ expected, or
     `envelope.Admission.Validate(expected, result + LF)` fails → `admit
     captured reviewer record value`;
   - `reAdmitCompactReviewerResult` not admitted or its result hash ≠ the
     entry's → `admit captured reviewer record value`.

#### 4.1.3 Plan (`planCompactAbandon(ctx, repo, base, lineage string, v2Present bool) (compactAbandonPlan, error)`)

Read-only; the caller decides about locks. Defaults: revision and snapshot
`unavailable`, discarded `{[], false, true}`, no steps, no cascade, empty
suffix. With `v2Present` false the defaults are returned. Otherwise:

1. `scanCompactAuthority(ctx, repo)` (other file; unreadable records are
   skipped there, operational failures returned) — error returned.
2. Descendants of the lineage over the scanned (readable) records
   (`compactAbandonDescendants`, below). For each, in that order:
   discarded work (4.1.2, errors returned) with the scanned store; residue of
   the scanned store's directory (`compactAbandonResidue`, errors returned);
   a step with proof `{schema V2, victim, record revision, initial snapshot
   identity, discarded}`; the victim appended to the cascade; one suffix
   line (3.2).
3. Target step: `dir = base/v2/<lineage>`, primary, proof initialized as
   unreadable (`{schema V2, lineage, unavailable, unavailable, {[], false,
   true}}`). Load through `CompactStore{Dir: dir, lineageID: lineage, repo:
   repo}.LoadContext(ctx)`:
   - success → discarded work (4.1.2, error returned) and the record's
     revision and initial snapshot identity in the proof;
   - error that `errors.Is(os.ErrNotExist)` or that is not an operational
     failure (`IsCompactAuthorityOperationalFailure`) → keep the unreadable
     proof (the entry moves without being interpreted);
   - other errors → `load abandon target: %w`.
   Residue of `dir` (error returned). Append the target last.
4. The plan's revision, snapshot and discarded work are the target proof's.
5. Graph check: remove every step lineage from the scanned records and call
   `compactAuthorityRemovalRegression(scanned, remaining)`; error →
   `review abandon refused: %w`.
6. Suffix from the lines.

`compactAbandonDescendants(records map[string]CompactRecord, lineage string) []string`:
children of P = the keys of records whose `State.Recovery` names P as
predecessor. Breadth-first from `lineage` (children visited in sorted
order, each node once, so cycles terminate), recording depth; drop the
lineage itself; order by depth descending, then name ascending. Never nil.
Example edges root→a, root→b, a→c, c→d, b→e, d→loop, up→x: from `root`
→ `[loop d c e a b]`; from `c` → `[loop d]`; cycle p↔q from `p` → `[q]`.

`compactAbandonResidue(dir) ([]string, error)`: sorted names of the
directory's entries (non-nil); a listing error where `lstat(dir)` succeeds
and is not a directory → `[]`, nil; other listing errors → `inspect
abandon target: %w`.

`compactAbandonEntryPresent(path) (bool, error)`: `lstat`; not exist →
false; other errors → `inspect abandon target: %w`.

#### 4.1.4 `AbandonCompactStore(ctx, repo, request) (CompactAbandonResult, error)`

Checks, first failure wins, each returning a zero result:

1. Context error.
2. Lineage ID (2).
3. Trimmed reason or actor empty → `review abandon requires a non-empty
   reason and actor`.
4. Trimmed expected revision empty → `review abandon requires the exact
   current store revision`.
5. `reviewAuthorityRoot` (error returned).
6. `acquireStoreLock(base/v2/LOCK)` (other file; creates what it needs; a
   live holder fails immediately with the lock-busy error). Released on
   return.
7. `compactAbandonEntryPresent(base/v2/<lineage>)` (error returned).
8. Absent → **replay** (4.1.5); its record (possibly zero) is returned as
   the embedded record, with its error.
9. Plan (4.1.3, error returned).
10. `plan.revision != request.ExpectedRevision` (exact, untrimmed) →
    `review transaction changed concurrently: expected compact revision %q,
    current %q` wrapping `ErrConcurrentUpdate` (format `"%w: expected
    compact revision %q, current %q"`).
11. Binding B = V2 binding (3.2) over request lineage, plan revision,
    snapshot, `request.Actor`, `request.Reason` (raw) and discarded work,
    plus the suffix.
12. `MaintainerAuthorization` starts with
    `lsh.review-abandon-authorization/v1` → **V1 refusal** (block below),
    whatever the reason.
13. Reason (raw, untrimmed) not one of the two reasons → `review abandon
    requires reason "operator_disposition" or "retired_schema"`.
14. `MaintainerAuthorization != B` (byte-exact; a trailing LF fails) →
    **binding refusal** (block below).

```text
review abandon refused: v1 maintainer authorization is retired. <rerun(repo, lineage, plan revision, actor, "operator_disposition", B')>
review abandon requires an exact maintainer authorization binding (schema lsh.review-abandon-authorization/v2 over lineage <lineage>@<plan revision>, snapshot <plan snapshot>, reason, discarded work, and every entry that moves with it). <rerun(repo, lineage, plan revision, actor, request reason, B)>
```

`rerun` is 3.2's rerun text; `B'` is B rebuilt with reason
`operator_disposition`. `repo` is the caller's argument as given.

Mutation, after every check passed:

1. Zero `AbandonedAt` becomes `time.Now().UTC()`.
2. For each plan step in order (successors deepest first, the target last):
   copy the proof; on the primary step, set `AuthorizationBinding = B` only
   when the suffix is non-empty (an eight- or nine-line binding is not
   stored; replay rebuilds it); call `quarantineCompactStoreEntry(ctx, base,
   step dir, record)` (T9 4.10) with record `{schema
   lsh.review-reclaim-record/v1, status prepared, step lineage, trimmed
   reason, trimmed actor, AbandonedAt in UTC, source path = step dir,
   residue = step residue, abandonment = &proof}`.
3. A quarantine error returns `compactAbandonResult` over the records
   committed so far plus the record that call returned (whatever it is,
   possibly zero), together with the error. Earlier moves stay (no
   rollback).
4. Success returns `compactAbandonResult` over all records.

`compactAbandonResult(lineage, base string, records []CompactReclaimRecord) CompactAbandonResult`:
primary = the last record whose lineage is the requested one and whose
source path is `base/v2/<lineage>`; else the last record of that lineage;
else the last record with its `LineageID` overwritten to the requested
lineage. `Cascaded` = every other record in order (nil when none; in the
fallback case all but the last).

#### 4.1.5 Replay (`replayCommittedCompactAbandonment(base string, request) (CompactReclaimRecord, error)`)

1. List `base/quarantine`; "not exist" counts as empty; other errors →
   `inspect quarantine for abandonment replay: %w`.
2. For each directory (non-directories skipped), read and decode its
   `reclaim-record.json`; read or decode failures are skipped silently.
   Candidates must have status `committed`, a non-nil abandonment proof with
   schema V2, proof lineage = request lineage, proof revision = request
   expected revision (raw), record reason = trimmed request reason, record
   actor = trimmed request actor.
3. Expected binding = the stored `AuthorizationBinding`, or when empty the
   V2 binding rebuilt from the proof's lineage, revision, snapshot and
   discarded work with `request.Actor` and `request.Reason` (raw). It must
   equal `MaintainerAuthorization` exactly.
4. The first match is kept; a later match replaces it only if its source
   path is `base/v2/<lineage>` (so the last own-source match wins).
5. Match → returned, nil. None → refusal:

```text
review abandon refused: lineage %q holds no review authority entry and no committed abandonment record matches the request; if a prior abandonment was interrupted, the prepared reclaim-record.json under <base/quarantine> locates the moved residue for manual reconciliation
```

The replay path never validates the reason vocabulary and never reports
cascaded records.

### 4.2 Recovery inspection

#### 4.2.1 `loadCompactRecoveryRecords` (package variable)

```go
var loadCompactRecoveryRecords = func(ctx context.Context, repo string) (CompactRecoveryInspectionReport, map[string]CompactRecord, error)
```

It must stay a variable: `compact_inspect_test.go` swaps it to prove it is
the only loader behind `InspectCompactRecoveryEdges` and the disposition
plan derivation (T9).

1. Report starts `Complete: true, Valid: true`, empty non-nil `Edges` and
   `EntryDiagnostics`, empty historical map.
2. `reviewAuthorityRoot` (error returned with that report and nil records).
3. Prepared batch marker → `ensureNoPreparedCompactBatchReconciliation`'s
   error.
4. List `base/v2`: "not exist" → the report and an empty non-nil map, nil;
   other errors → `inspect compact authority v2 root: %w`.
5. For each entry in name order (context checked first): a non-directory
   other than `LOCK` → diagnostic `unexpected_authority_root_entry` named
   by the entry; `LOCK` skipped. A directory: `CompactEntries++`; load
   through `CompactStore{Dir, lineageID: name, repo: repository root,
   lockPath: base/v2/LOCK, maintenanceLockPath:
   compactMaintenanceLockPath(base)}.Load()`. Failure: when the raw
   `review-state.json` reads and `forensicHistoricalCompactRecord(payload,
   name)` qualifies, record it in `historical`; add a diagnostic with
   `compactRecoveryEntryProblem(err)`. Success: `LoadedEntries++`, the
   record keyed by its state's lineage ID.
6. `inspectCompactRecoveryRecordSet` (4.2.2); its result and error are
   returned with the records.

Directory names are not validated here (a non-canonical name is simply an
entry whose load fails).

`InspectCompactRecoveryEdges(ctx, repo)` returns the report and error of
the loader, dropping the records.

`compactRecoveryEntryProblem(err) string`, first match:
`errors.Is(err, os.ErrNotExist)` → missing; any `*os.PathError` in the chain
→ unreadable; a `*CompactSemanticStateError` with `OutdatedIdentity` →
outdated; otherwise malformed.

#### 4.2.2 `inspectCompactRecoveryRecordSet(ctx, records, report) (CompactRecoveryInspectionReport, error)`

The context is checked in every loop and sort; on cancellation the partial
report and the context error are returned.

1. For each record with recovery provenance: an edge with predecessor ID
   and recorded revision from the provenance, the successor (the map key)
   and its revision, `Valid: true`, empty non-nil anomaly classes and
   problems. Predecessor not in `records` → invalid, problem `missing
   predecessor`, observed revision empty. Otherwise observed revision = the
   predecessor's; `classifyCompactRecoveryEdgeAnomalies(predecessor,
   successor)` (T9 4.1) sets `Valid`, appends its anomalies, appends the
   validation error text as a problem, and stores the non-reconcilable error
   text in `NonReconcilableReason`. Edges are appended to the report's
   existing slice.
2. Sort edges by predecessor ID, recorded predecessor revision, successor
   ID, successor revision.
3. Forks (`markCompactRecoveryForks`): every edge whose predecessor has two
   or more edges → invalid, problem `recovery fork`.
4. Cycles (`markCompactRecoveryCycles`): index edges by successor (a later
   edge with the same successor wins). From each edge not yet visited,
   follow "the edge whose successor is my predecessor" until there is none,
   a visited edge, or an edge already on the current path; in the last case
   only the edges from that repeated position to the end of the path are
   marked invalid with `recovery cycle`. Every edge on the path is then
   visited. Each cycle is marked once; tails leading into a cycle are not
   marked.
5. Sort diagnostics by lineage, then problem.
6. `Complete = no diagnostics`; `Valid = Complete`; totals `Edges` and
   `EntryDiagnostics` set (entry counts are kept from the input).
7. For each edge: sort its problems (byte order); count valid or invalid;
   any invalid edge → `Valid = false`.

Example: records `x` and `y`, both naming absent predecessor `gone` → two
edges, each `["missing predecessor","recovery fork"]`, anomaly classes `[]`,
observed revision `""`.

`sortCompactInspection[T any](ctx, values []T, compare func(T, T) int) error`:
`slices.SortFunc` with a comparator that returns 0 once the context is done;
returns the context error.

#### 4.2.3 `SanctionedCompactRecoveryExits(ctx, repo, report) ([]CompactRecoverySanctionedExit, error)`

Read-only, no lock. Result starts as an empty non-nil slice.

1. `SnapshotBuilder{Repo: repo}.ResolveRepositoryRoot(ctx)`; error → nil,
   error.
2. Historical exits: one `{lineage, "review repair"}` per lineage from
   `historicalDispositionExitLineages(report)`.
3. `deriveAuthorityDispositionPlanAtRepo(ctx, repo, "", "")` (T9); when it
   succeeds, `admitClosureDisposition` accepts it, its class is
   `retired_compact_snapshot_identity`, and step 2 added nothing → one
   `{SeedSet[0], "review repair"}`. Derivation errors are ignored.
4. For each edge (context checked; error → nil, error), skipping valid
   ones: `InspectCompactPristineAbandonment(ctx, root, successor)` (error →
   nil, error). Eligible → operation `review abandon`; else `Blocked`:

```text
the successor entry no longer exists in the review authority store, so there is nothing for `review abandon` to quarantine; re-run the inspection for the current state
```

`historicalDispositionExitLineages(report) []string`: nil unless the
historical map is non-empty and has as many entries as there are entry
diagnostics; nil as soon as one diagnostic is not `outdated_compact_state`
or names a lineage absent from the map; otherwise every diagnostic lineage
that no report edge names on either side, sorted (non-nil, possibly empty).

`historicalLineageEdgeReferenced(report, lineage) bool`: some edge names the
lineage as predecessor or successor (also used by T9's plan derivation).

### 4.3 Authority inventory

#### 4.3.1 `InventoryAuthority(ctx, repo) (AuthorityStatusReport, error)`

Never creates directories, takes no lock (the lock probe in 4.3.3 is a
non-blocking try that is released at once), repairs nothing.

1. `reviewAuthorityRoot` → `(base, repositoryRoot)`; error returned with a
   zero report.
2. Report: schema, operation `review/status`, repository = repository root,
   complete and authoritative true, status `clean`, empty non-nil entries,
   locks and diagnostics.
3. `stat(base)`: "not exist" → return the report. Other error → complete
   and authoritative false, status `invalid`, diagnostic `{base, "inspect
   review authority root: " + err}`, return.
4. Prepared batch marker (`ensureNoPreparedCompactBatchReconciliation`
   fails) → complete, authoritative false, status `invalid`, diagnostic
   `{base/batch-reconcile-journal.json, "compact batch reconciliation is
   prepared; exact replay is required"}` (the sentinel's text even when the
   marker merely could not be inspected); continue.
5. Version inventory of `v2` (4.3.2): its entries, locks, diagnostics
   appended; its incompleteness clears `Complete`.
6. Any lock with status `ambiguous` clears `Complete`.
7. Graph marking (4.3.4), then sorting (4.3.5).
8. `Authoritative = Complete`. Status: no entries and complete → `clean`;
   incomplete → `invalid`; exactly one entry → that entry's status;
   otherwise `active`.

Only repository-scope problems clear `Complete`: an unreadable root, the
batch marker, an unexpected or non-canonical entry under `v2`, an
ambiguous lock, an unlistable version root. A damaged lineage only affects
its own entry.

#### 4.3.2 Version and lineage inventory

`inventoryVersion(ctx, repositoryRoot, base, "v2", AuthorityVersionCompact)`:
list `base/v2` ("not exist" → nothing, complete; other error → incomplete,
diagnostic `{base/v2, err.Error()}`). Then lock evidence for `base/v2/LOCK`
with empty lineage (4.3.3), added when the file exists. For each entry in
name order:

- a non-directory named `LOCK` → skipped;
- another non-directory → incomplete, diagnostic `{path, "unexpected
  authority-root entry"}`;
- a directory whose name is not a lineage ID (a directory named `LOCK`
  included) → incomplete, diagnostic `{path, "authority directory is not a
  canonical lineage identifier"}`;
- otherwise the lineage inventory below; a semantic quarantine adds its
  diagnostic and no entry, without making the inventory incomplete.

`inventoryLineage(ctx, repositoryRoot, version, path, lineage)` — entry
`{version, lineage, path, problems: []}`:

1. List `path`; error → status `invalid`, problems `[err.Error()]`.
2. Every item whose name starts with `.atomic-` → status
   `reset-in-progress` and a problem `interrupted atomic authority write
   residue: <name>`; any such item ends here.
3. `stat(path/review-state.json)` says "not exist" and no item is an
   authority artifact (`compactStoreHoldsAuthority`, T9: `review-state.json`,
   `review-receipt.json`, `finalize-attempt-journal.json`, `.atomic-*`) →
   status `incomplete-store-entry`, problems exactly:

```text
compact store entry has no review-state.json and no authoritative artifacts; declare it lost and quarantine it with lsh review abandon --cwd <Q of repository root> --lineage <lineage>
```

4. `CompactStore{Dir: path, lineageID: lineage, repo: repositoryRoot}.LoadContext(ctx)`
   error: a `*CompactSemanticStateError` anywhere in the chain
   (`compactLineageQuarantinable`) → no entry, diagnostic `{path,
   "quarantined-semantic-lineage: " + err}`; otherwise status `invalid`
   with the single problem `compactUnreadableEntryProblem(lineage, err)`:

```text
<err>. Lineage %q alone cannot be read and every other lineage is unaffected; see this entry's own diagnosis and sanctioned exits with `lsh review inspect-authority`
```

5. Success: revision, state, recovery provenance, initial snapshot
   identity; `DiscardedWork` = `compactDiscardedWorkSummary` (4.1.2) or, on
   its error, status `invalid` with the single problem `inspect discarded
   work: <err>`; keep the record in the unexported `compact` field; unless
   invalid, status from the state: approved → `approved`, escalated →
   `escalated`, invalidated → `invalidated`, any other → `active`
   (`authorityStatusForState`, also used by `store_reset.go`).

`ChainIdentity` is never set. Lineage inventory never contributes lock
evidence.

#### 4.3.3 Lock evidence (`inventoryLock(version, lineage, path) (AuthorityLockEvidence, bool)`)

1. Open read-write without creating. "Not exist" → `(zero, false)`. Other
   error → ambiguous, problem `open existing lock inode: <err>`.
2. `probeExistingStoreLock(file)` (package variable, `tryLockFile`: a
   non-blocking exclusive `flock`). Error → ambiguous, `probe existing lock
   inode: <err>`. Not acquired → `owned` (no problem).
3. Acquired: decode the file from its start with unknown fields refused
   into `storeLockOwner`:
   - empty file (EOF) → unlock (failure → ambiguous `release existing lock
     probe: <err>`) → `released`;
   - decode error → ambiguous `parse lock owner: <err>` (for `{`:
     `parse lock owner: unexpected EOF`; for an unknown field:
     `parse lock owner: json: unknown field "extra"`);
   - a second JSON value → ambiguous `lock owner has multiple JSON values`
     (trailing whitespace is fine);
   - schema ≠ `lsh.review-store-lock/v1`, blank owner ID or host (after
     trimming), PID ≤ 0, or zero `acquired_at` → ambiguous `lock owner
     metadata is incomplete or invalid`;
   - else unlock (failure as above) → `released`.
   The probe lock is always released before returning; the file is never
   written. `Owner` is never filled.

#### 4.3.4 Graph marking (`markCompactGraph(report *AuthorityStatusReport)`)

1. Index: compact entries whose status is not reset, incomplete or invalid
   (lineage → index).
2. For each compact entry with recovery provenance whose status is neither
   invalid nor reset: predecessor not indexed, or either side lacks its
   loaded record → `invalid`, problem `recovery predecessor is missing`;
   `validateCompactRecoveryEdge(predecessor record, entry state)` error →
   `invalid`, problem `invalid recovery edge: <err>`; else the entry becomes
   `recovered` and is a child of its predecessor.
3. For each predecessor with children: more than one child → every child
   `invalid` with `recovery graph forks from <predecessor>`; exactly one →
   the predecessor, when indexed and not invalid at that moment, becomes
   `superseded`.
4. Cycles: from every indexed lineage, follow predecessors through indexed
   entries until an entry has no provenance or the predecessor is not
   indexed; revisiting a lineage marks every lineage seen on that walk
   (including any tail before the cycle) `invalid` with `recovery graph
   contains a cycle`. Each starting lineage repeats the marking, so an
   n-cycle gives each member the problem n times.

Example: entries `a` (predecessor `b`) and `b` (predecessor `a`), both
active and without loaded records → each ends `invalid` with problems
`["recovery graph contains a cycle","recovery graph contains a cycle","recovery predecessor is missing"]`.

#### 4.3.5 Sorting (`sortAuthorityReport`)

Entries by lineage then version; locks by path; diagnostics by path; each
entry's problems sorted (byte order).

#### 4.3.6 `InventoryAuthorityForLineage(ctx, repo, lineageID) (AuthorityStatusReport, error)`

1. Lineage ID (2), error returned.
2. `InventoryAuthority` (error returned).
3. Entries with that lineage; none →
   `review authority inventory contains no entries for lineage %q`.
4. Locks with that lineage or an empty lineage (a nil slice when none
   match, encoded `null`). Diagnostics, `Complete` and `Authoritative` are
   not filtered or recomputed.
5. Status: exactly one entry → its status (even when incomplete); else no
   entries and complete → `clean`; else incomplete → `invalid`; else
   `active`.

### 4.4 Lineage occupancy

`ExactReviewLineageOccupied(ctx, repo, lineageID) (bool, error)`: lineage
ID (2, error returned); `reviewAuthorityRoot` (error returned); `lstat`
`base/v2/<id>` then `base/v3/<id>`: success (any object, a dangling symlink
included) → true; "not exist" → next; other errors → `inspect exact review
lineage %q in %s: %w` (`%s` = `v2` or `v3`). Neither → false. Never loads
or locks anything.

`ExactReviewLineageForeignWorktree(ctx, repo, lineageID) (bool, error)`:

1. `CompactAuthoritativeStore(ctx, repo, lineageID)` (other file:
   validation, root, batch marker; errors returned).
2. `LoadContext`: an operational failure is returned; any other load error
   (missing, malformed) → false, nil.
3. No `InitialAtomicStart` binding → false, nil.
4. `OpenRepositoryIdentityLease(ctx, repo)` (error returned) →
   `binding.WorktreeIdentity != lease.Identity().RepositoryRef`.

### 4.5 Status phase timings

- `NewStatusPhaseTimings()`: empty maps, `now = time.Now`.
- `(*StatusPhaseTimings).Start(phase) func()`: nil receiver → no-op stop.
  When a phase is already active → no-op stop and nothing counted (nested
  phases are not measured). Otherwise the phase becomes active, its start
  time is `now()`, its count increments, and the returned stop adds
  `now() - start` to the phase's duration and clears the active phase —
  only if that phase is still the active one, so a second call is a no-op.
- `(*StatusPhaseTimings).Snapshot()`: nil receiver → zero value. Otherwise
  one `StatusPhaseTiming` per phase in `statusPhasesInOrder`, duration =
  accumulated plus, for the active phase, `now() - start` with `InFlight`
  true; `DurationMs = Duration.Milliseconds()` (truncation); `ActivePhase`
  = the active phase.
- `(StatusPhaseTimingSnapshot).FormatSummary()`: `"status_phase_timings: "`
  + one part per phase joined by one space: count 0 → `<phase>=[not
  measured]`; in flight → `<phase>=<ms>ms[in_flight]`; else
  `<phase>=<ms>ms`. An empty snapshot gives `status_phase_timings: ` (with
  the trailing space).
- `WithStatusPhaseTimings(ctx, timings)`: stores the pointer under a private
  key type. `StatusPhaseTimingsFromContext(ctx)`: nil context or absent →
  nil. `StartStatusPhase(ctx, phase)`: the context's collector's `Start`, or
  a no-op.

Example with a fake clock: start snapshot construction, 1.5 ms, a nested
start (ignored), 2 ms, snapshot →

```text
status_phase_timings: repository_identity_resolution=[not measured] snapshot_construction=3ms[in_flight] implicit_base_range_derivation=[not measured] predecessor_consumption_ancestry=[not measured]
```

```json
{"phases":[{"phase":"repository_identity_resolution","duration_ms":0,"count":0},{"phase":"snapshot_construction","duration_ms":3,"count":1,"in_flight":true},{"phase":"implicit_base_range_derivation","duration_ms":0,"count":0},{"phase":"predecessor_consumption_ancestry","duration_ms":0,"count":0}],"active_phase":"snapshot_construction"}
```

The CLI prints `FormatSummary` on stderr when timings are enabled
(`internal/cli/review_status_timing.go`).

### 4.6 Session permission

Sentinels:

| Name | Text |
|---|---|
| `ErrRDDSessionPermissionSession` | `review session permission needs a usable session id` |
| `ErrRDDSessionPermissionCorrupt` | ``clone-local review session permission is corrupt; run `lsh review consent revoke` to clear it`` |

- `RDDSessionPermissionGranted(ctx, repo, sessionID) (bool, error)`:
  context error; unusable ID → `(false, ErrRDDSessionPermissionSession)`
  (the sentinel itself); `cloneLocalRDDModeRoot(ctx, repo, false)`: an error
  matching `fs.ErrNotExist` → false, nil; other errors returned;
  `readPrivateRARFile(dir/name)` (T14 4.4): "not exist" → false, nil; other
  errors → `%w: %v` (corrupt sentinel, the cause); bytes ≠ the payload →
  `<corrupt sentinel>: unexpected content`; else true. Never writes.
- `RecordRDDSessionPermission(ctx, repo, sessionID) error`: context error;
  unusable ID → the sentinel; `cloneLocalRDDModeRoot(ctx, repo, true)`
  (creates the private tree, error returned);
  `publishPrivateRARImmutable(dir/name, payload)` — idempotent for the same
  session; a slot with other bytes is a conflict error (T14 4.9).
- `RevokeRDDSessionPermissions(ctx, repo) (int, error)`: context error;
  root with `create = false` ("not exist" → 0, nil; other errors
  returned); list it ("not exist" → 0, nil; other errors returned); remove
  every non-directory whose name starts with `session-permission-` and ends
  with `.json`, counting each (a removal that finds the file already gone
  still counts); another removal error → `(count so far, "remove review
  session permission: %w")`. Count > 0 → `SyncReviewDirectory(dir)` (its
  error returned with the count); else `(0, nil)`. Other files of the
  directory (mode head, generations, consent latch) are untouched.

## 5. Package variables

| Name | Value |
|---|---|
| `loadCompactRecoveryRecords` | the loader of 4.2.1 (`func(context.Context, string) (CompactRecoveryInspectionReport, map[string]CompactRecord, error)`) |
| `probeExistingStoreLock` | `tryLockFile` (`func(*os.File) (bool, error)`) |
| `statusPhasesInOrder` | the four phases (3.5) |
| `rddSessionPermissionPayload` | the exact file bytes (3.6) |
| `rddSessionPermissionSafeID` | the session ID regexp (3.6) |

Constants `rddSessionPermissionSchema` = `lsh.review-session-permission/v1`,
`rddSessionPermissionPrefix` = `session-permission-`,
`rddSessionPermissionSuffix` = `.json`.

## 6. Seam

Lists built mechanically by type-checking the module (all packages, test
files included) and recording every identifier declared in a unit file and
used from a file outside the unit (144 before `rt_t10_contract_test.go`,
fields and methods counted individually; 74 of them have a production user),
and the reverse (119).

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit**:

| Identifier | Used in |
|---|---|
| `AbandonCompactStore`, `CompactAbandonRequest` (type, all five string fields), `CompactAbandonResult` fields `CompactReclaimRecord` and `Cascaded`, `CompactAbandonReasonRetiredSchema`, `RenderCompactAbandonAuthorization`, type `CompactDiscardedWorkSummary` | `internal/cli/review_abandon.go` |
| `CompactAbandonReasonOperatorDisposition` | `internal/cli/review_abandon.go`, `compact_reconcile.go` |
| `CompactAbandonEligibility` (type; fields `Eligible`, `Revision`, `SnapshotIdentity`; method `Authorization`) | `internal/cli/review_correction_context.go`, `review_narration.go`, `review_facade.go`, `review_next_transition.go`; `compact_reconcile.go` (type, `Revision`, `Authorization`), `compact_reclaim.go` (`Eligible`) |
| `InspectCompactPristineAbandonment` | `compact_reclaim.go`; `internal/cli/review_correction_context.go`, `review_facade.go` |
| types `CompactAbandonmentProof`, `CompactPristineAbandonmentProof`, `CompactIncompleteAbandonmentProof` | `compact_reclaim.go` (reclaim record fields) |
| `InspectCompactRecoveryEdges` | `authority_disposition_execute.go`; `internal/cli/review_inspect_authority.go` |
| `CompactRecoveryInspectionReport` (type; fields `Complete`, `Valid`, `Totals`, `Edges`, `EntryDiagnostics`, unexported `historical`) | `authority_disposition_execute.go`, `authority_disposition_plan.go`; `internal/cli/review_inspect_authority.go` (exported fields) |
| `CompactRecoveryInspectionTotals` (type; `CompactEntries`, `LoadedEntries`) | `internal/cli/review_inspect_authority.go` (type); `authority_disposition_execute.go` (fields) |
| `CompactRecoveryEdgeInspection` (type; `PredecessorLineageID`, `SuccessorLineageID`, `Valid`), `CompactRecoveryEntryDiagnostic` (type; `LineageID`, `Problem`) | `authority_disposition_execute.go`, `authority_disposition_plan.go`; `internal/cli/review_inspect_authority.go` (types) |
| `CompactRecoverySanctionedExit`, `SanctionedCompactRecoveryExits` | `internal/cli/review_inspect_authority.go` |
| `loadCompactRecoveryRecords`, `historicalLineageEdgeReferenced`, `compactInspectionEntryOutdated` | `authority_disposition_plan.go` |
| `inspectCompactRecoveryRecordSet`, `compactRecoveryEntryProblem`, `compactInspectionEntryUnexpected` | `authority_disposition_execute.go` |
| `InventoryAuthority`, `InventoryAuthorityForLineage`, type `AuthorityStatusReport` | `internal/cli/review_facade.go` |
| `ReviewAuthorityStatusSchema` | `internal/cli/review_capabilities.go` |
| `AuthorityVersionCompact` | `internal/cli/review_facade.go`, `review_status_contract.go`, `review_status_nonblocking.go`; `target_status_projection.go` |
| type `AuthorityVersion` | `internal/cli/review_status_contract.go`; `target_status.go` |
| `AuthorityStatusApproved`, `AuthorityStatusEscalated`, `AuthorityStatusInvalidated`, `authorityStatusForState(state State) AuthorityStatus` | `store_reset.go` |
| `ExactReviewLineageOccupied` | `internal/cli/review_facade.go`, `review_start_lineage.go` |
| `ExactReviewLineageForeignWorktree` | `internal/cli/review_facade.go` |
| `NewStatusPhaseTimings`, `WithStatusPhaseTimings`, `StatusPhaseTimingsFromContext` | `internal/cli/review_facade.go` |
| type `StatusPhaseTimings`, method `(*StatusPhaseTimings).Snapshot`, `(StatusPhaseTimingSnapshot).FormatSummary` | `internal/cli/review_facade.go`, `review_status_timing.go` |
| `StartStatusPhase` | `acknowledged_predecessor.go`, `compact_terminal_consumption.go`, `repository_bootstrap.go`, `repository_locator.go`, `snapshot.go`, `target_status.go` |
| `StatusPhaseRepositoryIdentityResolution` | `repository_bootstrap.go`, `repository_locator.go` |
| `StatusPhaseSnapshotConstruction` | `snapshot.go` |
| `StatusPhaseImplicitBaseRangeDerivation` | `target_status.go` |
| `StatusPhasePredecessorConsumptionAncestry` | `acknowledged_predecessor.go`, `compact_terminal_consumption.go`, `target_status.go` |
| `RDDSessionPermissionGranted`, `RecordRDDSessionPermission` | `internal/cli/review_session_permission.go` |
| `RevokeRDDSessionPermissions` | `internal/cli/review_session_permission.go`, `review_mode.go` |

The CLI encodes `AuthorityStatusReport`, the inspection report parts and
the exits as JSON, and `CompactReclaimRecord` embeds the proof types, so
every exported field, tag and `omitempty` in section 3 is contract.

**Package variables tests reassign**: `loadCompactRecoveryRecords`,
`probeExistingStoreLock`; the field `StatusPhaseTimings.now`.

**Used only by existing tests**: `AuthorityLockAmbiguous`,
`AuthorityLockOwned`, `AuthorityLockReleased`, `AuthorityStatusActive`,
`AuthorityStatusIncomplete`, `AuthorityStatusInvalid`,
`AuthorityStatusRecovered`, `AuthorityStatusReset`,
`AuthorityStatusSuperseded`, `CompactAbandonAuthorizationSchema`,
`CompactRecoveryEdgeExitAbandon`, `compactAbandonUnavailable`,
`compactInspectionEntryMalformed`, `compactInspectionEntryMissing`,
`compactInspectionEntryUnreadable`; the fields
`AuthorityInventoryEntry.{DiscardedWork, LineageID, Problems, State, Status}`,
`AuthorityLockEvidence.{Owner, Problem, Status}`,
`AuthorityStatusReport.{Authoritative, Complete, Entries, Locks, Schema, Status}`,
`CompactAbandonEligibility.DiscardedWork`, every
`CompactAbandonmentProof` field, every `CompactDiscardedWorkSummary` field,
`CompactRecoveryEdgeInspection.{AnomalyClasses, NonReconcilableReason, Problems}`,
`CompactRecoveryInspectionTotals.{Edges, EntryDiagnostics, InvalidEdges, ValidEdges}`,
every `CompactRecoverySanctionedExit` field,
`StatusPhaseTiming.{Count, DurationMs, Phase}`,
`StatusPhaseTimingSnapshot.Phases`; the types `AuthorityInventoryEntry`,
`AuthorityLockStatus`, `AuthorityStatus`, `CompactAbandonResult`,
`StatusPhase`; `ErrRDDSessionPermissionCorrupt`,
`ErrRDDSessionPermissionSession`, `(*StatusPhaseTimings).Start`, and:

```go
func compactAbandonDiscardedWork(ctx context.Context, store CompactStore, record CompactRecord) (CompactDiscardedWorkSummary, error)
func compactDiscardedWorkSummary(ctx context.Context, store CompactStore, record CompactRecord) (CompactDiscardedWorkSummary, error)
func inventoryLock(version AuthorityVersion, lineage, path string) (AuthorityLockEvidence, bool)
func markCompactRecoveryCycles(ctx context.Context, edges []CompactRecoveryEdgeInspection) error
func markCompactRecoveryForks(ctx context.Context, edges []CompactRecoveryEdgeInspection) error
func rddSessionPermissionName(sessionID string) string
func sortCompactInspection[T any](ctx context.Context, values []T, compare func(T, T) int) error
```

**Additionally used by `rt_t10_contract_test.go`**: the remaining
constants and variables of sections 3 and 5
(`compactLegacyAbandonAuthorizationSchema`, `CompactRecoveryEdgeExitRepair`,
`AuthorityStatusClean`, `statusPhasesInOrder`, the three
`rddSessionPermission*` constants, `rddSessionPermissionPayload`), the
remaining exported fields, the unexported fields
`CompactAbandonEligibility.suffix` and
`CompactRecoveryInspectionReport.historical`, and:

```go
func validCompactAbandonReason(reason string) bool
func compactAbandonAuthorizationBindingV2(...)  // through RenderCompactAbandonAuthorization
func compactAbandonV2Rerun(repo, lineage, revision, actor, reason, binding string) string
func compactAbandonDescendants(records map[string]CompactRecord, lineage string) []string
func compactAbandonResult(lineage, base string, records []CompactReclaimRecord) CompactAbandonResult
func compactAbandonResidue(dir string) ([]string, error)
func compactAbandonEntryPresent(path string) (bool, error)
func replayCommittedCompactAbandonment(base string, request CompactAbandonRequest) (CompactReclaimRecord, error)
func historicalDispositionExitLineages(report CompactRecoveryInspectionReport) []string
func compactUnreadableEntryProblem(lineage string, cause error) string
func markCompactGraph(report *AuthorityStatusReport)
func sortAuthorityReport(report *AuthorityStatusReport)
func usableRDDSessionID(sessionID string) bool
```

Every other name declared in the unit (`compactAbandonStep`,
`compactAbandonPlan`, `planCompactAbandon`, `authorityVersionInventory`,
`inventoryVersion`, `inventoryVersionProblem`, `inventoryUnexpected`,
`inventoryLineage`, `statusPhaseTimingsContextKey`) is internal to the
unit, subject to the deadcode rule.

### 6.2 Identifiers the unit uses from the rest of the package (119)

Types and fields: `CompactRecord` (`Revision`, `State`), `CompactState`
(`AdmittedRoleResults`, `InitialAtomicStart`, `InitialSnapshot`,
`LineageID`, `Recovery`, `State`; methods `CompactReviewView`,
`IsAccountingOnlyAdmittedRoleResult`), `CompactAdmittedRoleResult`
(`ArtifactDigest`, `CapturePhaseRevision`, `Lens`, `ResultHash`, `Role`,
`SelectedOrder`, `Value`), `CompactAtomicStartBinding.WorktreeIdentity`,
`CompactRecoveryProvenance` (`PredecessorLineageID`,
`PredecessorRevision`), `CompactReviewView.Findings`,
`CompactSemanticStateError` (`OutdatedIdentity`), `CompactStore` (`Dir`,
`lineageID`, `repo`, `lockPath`, `maintenanceLockPath`; methods `Load`,
`LoadContext`, `StatePath`), `CompactReclaimRecord` (`Schema`, `Status`,
`LineageID`, `Reason`, `Actor`, `ReclaimedAt`, `SourcePath`, `Residue`,
`Abandonment`), `compactAuthorityScan` (`records`, `stores`),
`compactRecoveryEdgeClassification` (`Valid`, `Anomalies`,
`ValidationError`, `NonReconcilableError`), `AuthorityDispositionPlan`
(`AnomalyClass`, `SeedSet`), `ArtifactSubject.CorrectionTargetIdentity`,
`ArtifactAdmission.Validate`, `compactAdmittedReviewerResult` (`Admission`,
`Result`, `Schema`, `Subject`), `LensResult.ResultHash`,
`historicalCompactForensicRecord`, `RepositoryIdentity.RepositoryRef`,
`(*RepositoryIdentityLease).Identity`, `Snapshot.Identity`,
`SnapshotBuilder` (`Repo`; methods `FrozenCandidateContext`,
`ResolveRepositoryRoot`), `State`, `storeLockOwner` (`Schema`, `OwnerID`,
`PID`, `Host`, `AcquiredAt`), `(*storeLock).release`.

Constants and variables: `AdmittedReviewerResultSchema`,
`CompactReclaimCommitted`, `CompactReclaimPrepared`,
`CompactReclaimRecordSchema`, `CompactRoleLens`, `StateApproved`,
`StateEscalated`, `StateInvalidated`,
`compactHistoricalSnapshotIdentityClass`, `compactStateFileName`,
`storeLockSchema`, `ErrCompactBatchReconcilePrepared`,
`ErrConcurrentUpdate`.

Functions: `CompactAuthoritativeStore`, `IsCompactAuthorityOperationalFailure`,
`NewArtifactSubject`, `OpenRepositoryIdentityLease`, `SyncReviewDirectory`,
`acquireStoreLock`, `admitClosureDisposition`, `canonicalCompactRoleValue`,
`classifyCompactRecoveryEdgeAnomalies`, `cloneLocalRDDModeRoot`,
`compactAuthorityRemovalRegression`, `compactBatchReconcileMarkerPath`,
`compactLineageQuarantinable`, `compactMaintenanceLockPath`,
`compactPreservedPayloadDigest`, `compactRecordsWithout`,
`compactStoreHoldsAuthority`, `deriveAuthorityDispositionPlanAtRepo`,
`ensureNoPreparedCompactBatchReconciliation`,
`forensicHistoricalCompactRecord`, `publishPrivateRARImmutable`,
`quarantineCompactStoreEntry`, `reAdmitCompactReviewerResult`,
`readPrivateRARFile`, `reviewAuthorityRoot`, `scanCompactAuthority`,
`tryLockFile`, `unlockFile`, `validateCompactRecoveryEdge`,
`validateLineageID`.

### 6.3 File names

Keep the six names: `.refusal-ratchet-baseline.txt` keys entries by file
path and the partition plan names them. No test reads these files by name.
No build tags.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT10…`), and the helper names listed
there. Non-test code must not declare any of them. In particular the
existing tests in this unit's area declare `abandonAuthorizationActor`,
`abandonQuarantineCount`, `handBinding`, `pristineReviewingFixture`,
`approvedCompactFixture`, `authorizeAbandon`, `abandonAuthorized`,
`abandonFixtureRequest`, `recoveryChainFixture`, `abandonEntryAbsent`,
`authorityBytes`, `hasAuthorityInventoryStatus`, `inspectRecoveryPair`,
`inspectRecoverySuccessor`, `inspectRecoveryCycle`, `inspectReadState`,
`inspectedEdge`, `inspectNoError`, `cancelAfterChecksContext`.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): no entry for these
  files; every function must stay reachable from `cmd/lsh`.
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today
  (each needs a site with exactly this literal in this file):
  `compact_abandon.go`: `review abandon requires a non-empty reason and
  actor`, `review abandon requires the exact current store revision`.

  By-design markers today (a `// refusal:by-design <shape>: <reason>`
  comment on the line or the line above):
  - `compact_abandon.go`, world-action, trailing: `reviewer result store
    has no repository`, `admitted reviewer record value is invalid`,
    `decode admitted reviewer record value`, `admit captured reviewer
    record value` (two sites);
  - `compact_abandon.go`, human-authority, line above: the V1 refusal, the
    reason-vocabulary refusal, the binding refusal;
  - `compact_abandon.go`, operator-knowledge, line above: the replay
    refusal;
  - `status.go`, operator-knowledge: `review authority inventory contains
    no entries for lineage %q`;
  - `review_session_permission.go`, world-action (in the doc comment
    directly above): `ErrRDDSessionPermissionSession`.

  `ErrRDDSessionPermissionCorrupt` names a command, which satisfies the
  ratchet. Messages built with `%w` are outside it.
- **Named continuations** (`internal/cli/review_named_continuation_test.go`
  parses every string literal of the package): the unit's literals name
  `review abandon --cwd --lineage` (inventory incomplete entry),
  `review abandon --cwd --lineage --expected-revision --reason --actor
  --maintainer-authorization` (rerun), `review inspect-authority` and
  `review consent revoke`. Keep them valid flags of those verbs.
- **Guard-population**: no marker in these files.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| `internal/pathquote` | `Quote` in the incomplete-entry problem |
| standard library | `bytes`, `cmp`, `context`, `crypto/sha256`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io`, `io/fs`, `os`, `path/filepath`, `regexp`, `slices`, `sort`, `strings`, `sync`, `time` |

## 8. Tests

Existing tests around the unit: `compact_abandon_test.go`,
`store_abandon_binding_test.go`,
`compact_abandon_cascade_probe_test.go`, `compact_inspect_test.go`,
`status_test.go`, `invalidated_status_test.go`,
`compact_damaged_store_exit_test.go`, `compact_lineage_scoped_authority_test.go`,
`lineage_occupancy_test.go`, `status_phase_timings_test.go`,
`review_session_permission_test.go`, `new_lineage_switch_identity_test.go`,
the T9 contract test (reclaim refusal and abandon command text), and the
`internal/cli` abandon, inspect-authority, status, status-timing and
session-permission tests.

Added: `internal/reviewtransaction/rt_t10_contract_test.go` (16 tests,
`TestContractT10…`). It pins every constant, sentinel and the session
payload; the V2 binding text (actor trimming, untrimmed reason,
unverifiable line, eligibility suffix), the rerun text and every proof JSON;
descendant ordering (depth, name, cycle) and primary-record selection;
residue listing and presence checks; request validation order and texts;
an end-to-end abandonment of an entry without `review-state.json`
(eligibility, the stale-revision, V1, reason, padded-reason and binding
refusals with their exact texts, the lock file, the committed record and
byte-preserved residue, exact replay and the four replay mismatches); the
refusal of a non-directory entry;
replay matching rules (prepared, V1, proofless, undecodable and
non-directory records skipped, rebuilt versus stored binding, own-source
preference); the inventory JSON for a clean store and a single incomplete
entry, reset residue problems, the unreadable-entry problem, the
repository-scope diagnostics and completeness, lineage scoping; every lock
evidence outcome including the probe hook; graph marking (missing
predecessor, duplicated cycle problems, reset untouched) and sorting; the
entry-problem table, edge construction with forks, cycle marking,
historical exits; the loader on empty and damaged stores, sanctioned exits
(blocked, abandon, historical repair) and the batch marker; occupancy and
the foreign-worktree negatives; the phase timings with a fake clock
(summary, JSON, nesting, idempotent stop, nil receiver and context); and
the session permission lifecycle (name, ID rule, modes, corrupt content,
revoke scope).

### Not pinned by a test

- A real readable compact record in this unit's contract test, and
  therefore cascades, the removal-regression refusal, the discarded-work
  summary with captured lens results, recovered/superseded/fork marking,
  real anomaly classification and a historical plan exit: they need
  authority only the store, capture and recovery units produce; the
  existing abandon, inspect and status tests cover them.
- A quarantine failure in the middle of an abandonment (covered by
  `compact_abandon_cascade_probe_test.go` and `compact_abandon_test.go`).
- `ExactReviewLineageForeignWorktree` returning true (needs a record with
  an atomic START binding from a linked worktree).
- An unreadable authority root, unlock failures, removal and directory
  sync failures, and context cancellation in the middle of the loader.
- The semantic-quarantine inventory diagnostic (needs a record that fails
  semantic validation).

## 9. Defects and oddities (pinned as-is)

1. **The reason is compared untrimmed but stored trimmed**: an abandon
   request with reason ` operator_disposition ` is refused by the
   vocabulary check even though the empty check trims; the binding embeds
   the raw reason while the actor is trimmed.
2. **The V1 refusal is checked before the reason** and always suggests
   `operator_disposition`, whatever the request said.
3. **Replay does not validate the reason vocabulary** and rebuilds the
   binding with the raw reason, while it matches the record's reason
   trimmed.
4. **An eight- or nine-line binding is not stored** on the record; replay
   rebuilds it from the proof, so a replay depends on the rebuild staying
   byte-identical.
5. **On a mid-run quarantine failure the result may contain a zero record**
   (whatever `quarantineCompactStoreEntry` returned) and may then fall
   through to the "last record, lineage overwritten" primary.
6. **`AuthorityLockEvidence.Owner` and `AuthorityInventoryEntry.ChainIdentity`
   are never filled**, though both are serialized fields.
7. **Cycle marking in the inventory repeats problems** (an n-cycle member
   gets the cycle problem n times) and also marks a tail leading into the
   cycle; the inspection's cycle marking does neither.
8. **Superseded marking depends on map order** when a fork invalidates a
   child that is itself the sole predecessor of another entry.
9. **`InventoryAuthorityForLineage` returns `locks: null`** when no lock
   matches, keeps the unfiltered diagnostics, and lets a single entry's
   status win over an incomplete inventory (the unscoped report says
   `invalid` there).
10. **A batch marker that cannot be inspected is reported with the
    "prepared" text** and the marker path.
11. **A non-directory under `base/v2/<lineage>` counts as a present entry**
    but cannot be abandoned: loading `<file>/review-state.json` fails with
    "not a directory", an operational failure, so eligibility and
    abandonment both return `load abandon target: …` (the residue rule that
    returns `[]` for a non-directory is never reached).
12. **The loader does not validate directory names**; the inventory does
    (a non-canonical name is a repository-scope diagnostic there and an
    entry diagnostic in inspection).
13. **`FormatSummary` of an empty snapshot keeps a trailing space**, and
    durations are truncated to whole milliseconds.
14. **Revoking counts a file that vanished between listing and removal.**

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_session_permission_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/compact_abandon_cascade_probe_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_abandon_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_damaged_store_exit_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_inspect_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_lineage_scoped_authority_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/invalidated_status_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/lineage_occupancy_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/new_lineage_switch_identity_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/review_session_permission_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/status_phase_timings_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/status_test.go` | deleted; rewritten in `tests-k23.md` |
