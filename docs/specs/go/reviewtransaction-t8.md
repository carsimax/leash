# Package `internal/reviewtransaction`, unit T8 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`, no build tags):
`compact_result_reopen.go`, `compact_recovered_evidence.go`,
`compact_target_relation.go`, `compact_unachievable_lens.go`,
`compact_terminal_consumption.go`, `compact_burn.go`, `candidate_decline.go`,
`acknowledged_predecessor.go`, `frozen_candidate_context.go`. The rest of the
package is not part of the unit and must keep compiling against it; section
6 lists what it, `internal/cli` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan. The
compatibility tests that plan names, and their fixtures, are not touched by
this unit.

## 1. Purpose

The unit holds the compact-authority operations that sit around the main
capture and transition engine: undoing captured lens results, carrying an
accounting-only escalation forward, classifying how two targets relate,
recording slots a host cannot complete, burning an acknowledged approval and
leaving a deduplication fact, the read-only legacy decline parser, finding
the acknowledged boundary in Git history, and the frozen reviewer view of a
candidate.

| Part | File | What it does |
|---|---|---|
| Result reopen | `compact_result_reopen.go` | maintainer-authorized removal of selected admitted lens values (and their dependent refuter) from a validating or correction-required authority; the authorization binding string; replay; strict re-admission of a stored lens envelope; the admitted-result schema id and the 4 MiB reviewer-result bound |
| Recovered evidence | `compact_recovered_evidence.go` | recognizing an escalation caused only by correction-line accounting, deriving the payload-free references a recovery successor carries, importing them, validating the edge, and telling accounting-only role values apart from active capture slots |
| Target relation | `compact_target_relation.go` | a pure classifier of a frozen target against a live one (kind and path-set relation) |
| Unachievable lens | `compact_unachievable_lens.go` | recording and withdrawing "this lens slot cannot be completed" declarations under the authority lock |
| Terminal consumption | `compact_terminal_consumption.go` | the inert per-target tombstone written before a burn and its reader |
| Burn | `compact_burn.go` | the approved-acknowledgement token, committing it with the approved state, and the acknowledgement that verifies it and deletes the authority |
| Candidate decline | `candidate_decline.go` | read-only parsing and validation of legacy decline records (no writer exists) |
| Acknowledged boundary | `acknowledged_predecessor.go` | walking HEAD's first-parent history through terminal consumption facts to find the reviewed boundary of a committed base-diff and whether the rest is passive |
| Frozen context | `frozen_candidate_context.go` | the changed-path manifest of a snapshot, the prepared inspector that renders bounded Git views of the frozen trees in an isolated Git environment, Git object-format detection, and manifest validation |

Dependencies on other packages: standard library only (section 7).

## 2. Common rules

| Name | Rule |
|---|---|
| SHA identity | `validSHA256` (other file): `sha256:` + 64 hex digits, lowercase only (an uppercase digest is invalid) |
| lineage ID | `validateLineageID` (other file): refusal text `lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes` |
| record revision | `CompactRecord.Revision`: the digest of the whole state record, changed by every write; it is the compare-and-swap token of `ReplaceContext` |
| capture-phase revision | `CompactState.CapturePhaseRevision`: names the current capture batch; it changes only when a transition advances the phase, not on every write |
| plain digest | `"sha256:" + hex(SHA-256(bytes))` |
| domain digest | `"sha256:" + hex(SHA-256(<domain> ‖ 0x00 ‖ <JSON>))` |

The two revisions must never be confused; section 4.0 says which one each
operation reads and writes. All JSON uses `encoding/json` defaults (fields
in declaration order, HTML escaping on, nil slices as `null`).

## 3. Formats

### 3.1 Constants

```go
const (
	AdmittedReviewerResultSchema           = "lsh.review-admitted-result/v2"
	CompactResultReopenOperation           = "review/reopen-results"
	compactResultReopenAuthorizationSchema = "lsh.review-result-reopen-authorization/v1"
	compactReviewerResultSizeLimit         = 4 << 20
)
const compactTerminalConsumptionSchema = "lsh.review-terminal-consumption/v1"
const compactApprovedAcknowledgementTokenBytes = 32
const (
	CandidateDeclineAuthorizationSchema = "lsh.review-candidate-decline/v1"
	candidateDeclineDigestDomain        = "lsh.review-candidate-decline-digest/v1"
)
const (
	MaxFrozenCandidateDiffBytes     = 4 << 20
	maxFrozenCandidateManifestBytes = 4 << 20
)
```

`AdmittedReviewerResultSchema` is the `schema` of every stored lens envelope
(`compactAdmittedReviewerResult`, T7) and is printed by the CLI
capabilities; `compactReviewerResultSizeLimit` bounds raw reviewer bytes and
each stored role value (T7, `compact_store.go`). Both are declared here and
are on-disk contract.

### 3.2 Result reopen types

```go
type CompactResultReopenRequest struct {
	LineageID               string
	ExpectedRevision        string    // record revision
	TargetIdentity          string
	Reason                  string
	Actor                   string
	QuarantineLenses        []string
	MaintainerAuthorization string
	ReopenedAt              time.Time
}

type CompactResultReopenReference struct {
	Role                 CompactRole `json:"role"`
	Lens                 string      `json:"lens,omitempty"`
	SelectedOrder        int         `json:"selected_order,omitempty"`
	TargetIdentity       string      `json:"target_identity"`
	CapturePhaseRevision string      `json:"capture_phase_revision"`
	RequestHash          string      `json:"request_hash,omitempty"`
	ArtifactDigest       string      `json:"artifact_digest"`
	ResultHash           string      `json:"result_hash,omitempty"`
}

type CompactResultReopenPlan struct {
	LineageID                       string                         `json:"lineage_id"`
	Revision                        string                         `json:"revision"`
	TargetIdentity                  string                         `json:"target_identity"`
	QuarantineLenses                []string                       `json:"quarantine_lenses"`
	Removed                         []CompactResultReopenReference `json:"removed"`
	RequiredMaintainerAuthorization string                         `json:"required_maintainer_authorization"`
}

type CompactResultReopenRecord struct {
	LineageID        string                         `json:"lineage_id"`
	PreviousRevision string                         `json:"previous_revision"`
	Revision         string                         `json:"revision"`
	State            State                          `json:"state"`
	Removed          []CompactResultReopenReference `json:"removed"`
	Replayed         bool                           `json:"replayed"`
}
```

`CompactResultReopenReference` is stored in the record (the `removed` list of
`CompactResultReopen`, declared in `compact.go`) and must stay comparable
with `==` (all fields are strings or ints). The CLI embeds the plan and the
record in its reopen-results JSON output. Examples (tests pin them):

```json
{"role":"refuter","target_identity":"t","capture_phase_revision":"p","artifact_digest":"d"}
{"role":"lens","lens":"l","selected_order":2,"target_identity":"t","capture_phase_revision":"p","request_hash":"q","artifact_digest":"d","result_hash":"r"}
{"lineage_id":"","revision":"","target_identity":"","quarantine_lenses":null,"removed":null,"required_maintainer_authorization":""}
{"lineage_id":"","previous_revision":"","revision":"","state":"","removed":null,"replayed":false}
```

The audit entry this unit appends to `CompactState.ResultReopens` is the
`CompactResultReopen` of `compact.go` (`previous_revision`,
`target_identity`, `selected_lens` omitempty — a legacy singular field this
unit only reads —, `quarantine_lenses` omitempty, `removed`, `reason`,
`actor`, `reopened_at`, `maintainer_authorization`).

### 3.3 Reopen authorization binding

`CompactResultReopenAuthorization(repository, request, quarantineLenses, removed) string`
is a plain text value, not a digest. Lines joined with LF, no trailing LF:

```text
lsh.review-result-reopen-authorization/v1
repository=<repository>
lineage=<request.LineageID>
revision=<request.ExpectedRevision>
target_identity=<request.TargetIdentity>
quarantine_lenses=<quarantineLenses joined with ",">
removed=<entries joined with ",">
actor=<TrimSpace(request.Actor)>
reason=<TrimSpace(request.Reason)>
```

Each removed entry is the eight fields `role:lens:<SelectedOrder as
decimal>:target_identity:capture_phase_revision:request_hash:artifact_digest:result_hash`
joined with `:` (empty fields stay empty, the order is always printed, so
`0` appears for refuters). `request.QuarantineLenses` and
`request.MaintainerAuthorization` are not read; the lens list comes from the
argument. The repository is the worktree root returned by
`reviewAuthorityRoot` (its second value). `compact_store.go` recomputes this
string when it validates a `review/reopen-results` successor, from the store's
repository, the previous record revision, the initial snapshot identity, the
audit reason and actor, the canonical lens set and the audit's removed list,
so every byte is contract.

Example (repository `/repo`, lineage `review-a`, revision `sha256:1…1`,
target `sha256:2…2`, actor `\tmaintainer `, reason `  wrong input \n`, lenses
`review-risk, review-reliability`, removed = lens `review-risk` order 0 phase
`sha256:3…3` digest `sha256:4…4` result `sha256:5…5`, then refuter phase
`sha256:3…3` request `sha256:6…6` digest `sha256:7…7`):

```text
lsh.review-result-reopen-authorization/v1
repository=/repo
lineage=review-a
revision=sha256:1111…1111
target_identity=sha256:2222…2222
quarantine_lenses=review-risk,review-reliability
removed=lens:review-risk:0:sha256:2…2:sha256:3…3::sha256:4…4:sha256:5…5,refuter::0:sha256:2…2:sha256:3…3:sha256:6…6:sha256:7…7:
actor=maintainer
reason=wrong input
```

(each `sha256:N…N` is the full 64-digit value). All-empty inputs give
`lsh.review-result-reopen-authorization/v1\nrepository=\nlineage=\nrevision=\ntarget_identity=\nquarantine_lenses=\nremoved=\nactor=\nreason=`.

### 3.4 Recovered evidence (types in `compact.go`)

The unit fills `CompactRecoveredEvidence` (schema constant
`CompactRecoveredEvidenceSchema` = `lsh.review-recovered-evidence/v1`,
fields `schema`, `relation`, `path_relation`, `predecessor_target_identity`,
`native_correction_lines`, `admitted_role_references`) and
`CompactRecoveredEvidenceReference` (`role`, `lens` omitempty,
`selected_order` omitempty, `target_identity`, `capture_phase_revision`,
`request_hash` omitempty, `artifact_digest`). A reference is an admitted role
result without `result_hash` and without its value. The values written here
are `relation` = `changed-scope` and `path_relation` = `same`.

### 3.5 Target relation vocabulary

```go
type compactTargetRelationKind string
const (
	compactTargetSame                compactTargetRelationKind = "same"
	compactTargetCompatibleAdvance   compactTargetRelationKind = "compatible-advance"
	compactTargetProvableContraction compactTargetRelationKind = "provable-contraction"
	compactTargetChangedScope        compactTargetRelationKind = "changed-scope"
	compactTargetUnsafe              compactTargetRelationKind = "unsafe"
)
type compactPathSetRelation string
const (
	compactPathsSame        compactPathSetRelation = "same"
	compactPathsContraction compactPathSetRelation = "contraction"
	compactPathsOverlap     compactPathSetRelation = "overlap"
	compactPathsDisjoint    compactPathSetRelation = "disjoint"
	compactPathsInvalid     compactPathSetRelation = "invalid"
)
type compactTargetRelationEvidence struct {
	CompatibleAdvance   *BaseAdvanceCompatibility
	ExplicitScopeChange bool
}
type compactTargetRelation struct {
	Kind  compactTargetRelationKind
	Paths compactPathSetRelation
}
```

`compactTargetRelation` is compared with `==` by callers and tests.

### 3.6 Unachievable lens requests

```go
type CompactUnachievableLensAttemptRequest struct {
	ExpectedRevision string   // capture-phase revision
	TargetIdentity   string
	Lens             string
	SelectedOrder    int
	SubjectHash      string
	Reason           string
	Detail           string
}
type CompactUnachievableLensWithdrawalRequest struct {
	ExpectedRevision string   // capture-phase revision
	TargetIdentity   string
	SubjectHash      string
}
```

The stored entry is `CompactUnachievableLensAttempt` (`compact.go`:
`capture_phase_revision`, `target_identity`, `lens`, `selected_order`,
`subject_hash`, `reason`, `detail` omitempty).

### 3.7 Terminal consumption fact

```go
type compactTerminalConsumption struct {
	Schema     string `json:"schema"`
	Repository string `json:"repository"`
	Target     string `json:"target"`
	Lineage    string `json:"lineage"`
}
```

- `compactTerminalRepository(root)` = plain digest of the root path bytes,
  e.g. `/r` → `sha256:6588117f7b5162325520a43670f6b2f80d50e9aa09f820f57274904a22ddfaf2`.
- `compactTerminalConsumptionPath(base, root, target)` =
  `<base>/terminal-consumption/v1/<hex(SHA-256(compactTerminalRepository(root) + "\n" + target))>.json`
  (lowercase hex, no `sha256:` prefix in the name). Example: base `/b`, root
  `/r`, target `sha256:a…a` →
  `/b/terminal-consumption/v1/5a1e845fbeb883a047207e9dfb7524cef0f8bf581168e2fb7f4f9c19175e7c78.json`.
- File content: compact `json.Marshal` of the struct, **no trailing LF**,
  written with `writeAtomic(path, payload, 0o644)` (directories `0o755`):

```json
{"schema":"lsh.review-terminal-consumption/v1","repository":"sha256:<hex of root>","target":"<target identity>","lineage":"<lineage id>"}
```

`base` is the authority root `<git-common-dir>/lsh/review-transactions`;
`root` is the worktree root. The fact holds no token, revision or receipt.

### 3.8 Acknowledgement types

```go
type ApprovedCompactAcknowledgement struct {
	LineageID        string
	TargetIdentity   string
	ExpectedRevision string                 // record revision
	Token            string
	TraceOutcome     *CompactTraceOutcome
}
```

Comparable with `==` (`TraceOutcome` compares by pointer, so equality
holds only when both are nil or share the pointer).
Token: 32 random bytes as 64 lowercase hex digits. Stored in
`CompactState.ApprovedAckToken` (other file). `validCompactAcknowledgementToken`
is true only for exactly 64 characters that hex-decode to 32 bytes and
re-encode to the same string (uppercase is refused).

### 3.9 Candidate decline record (read-only legacy format)

```go
type CandidateDeclineAuthorization struct {
	Schema           string   `json:"schema"`
	Snapshot         Snapshot `json:"snapshot"`
	AuthorizationRef string   `json:"authorization_ref"`
}
```

- `candidateDeclineDigest(a)`: set `AuthorizationRef` to `""` on a copy,
  `json.Marshal` it, domain digest with domain
  `lsh.review-candidate-decline-digest/v1`. The pre-image starts with
  `{"schema":"<schema>","snapshot":{` and ends with `},"authorization_ref":""}`;
  the snapshot is `Snapshot`'s own JSON (other file). Example: schema
  `lsh.review-candidate-decline/v1`, zero snapshot, any ref →
  `sha256:e557497905e40aeccc3e138e72a6098bd42d9aba09d5959aa25464adf2a4a3ef`.
  Never fails in practice (marshal error returned raw).
- Canonical bytes: compact JSON of the whole record plus one LF.

### 3.10 Frozen candidate types

```go
type CandidatePathStatus string
const (
	CandidatePathAdded       CandidatePathStatus = "A"
	CandidatePathDeleted     CandidatePathStatus = "D"
	CandidatePathModified    CandidatePathStatus = "M"
	CandidatePathTypeChanged CandidatePathStatus = "T"
)

type ChangedPathManifestEntry struct {
	Path              string              `json:"path"`
	Status            CandidatePathStatus `json:"status"`
	OldMode           string              `json:"old_mode"`
	NewMode           string              `json:"new_mode"`
	Deleted           bool                `json:"deleted"`
	TypeChanged       bool                `json:"type_changed"`
	ModeOnly          bool                `json:"mode_only"`
	IntendedUntracked bool                `json:"intended_untracked"`
	Generated         bool                `json:"generated,omitempty"`
}

type frozenCandidatePathObjectIDs struct{ oldObjectID, newObjectID string }

type FrozenCandidateContext struct {
	BaseTree              string
	CandidateTree         string
	ChangedPathManifest   []ChangedPathManifestEntry
	RenamePairs           map[string]renamePairInfo
	RenamePairingDegraded bool
	repositoryRoot        string                          // unexported, read by artifact_admission.go
	pathObjectIDs         []frozenCandidatePathObjectIDs // unexported
}

type PreparedCandidateInspector struct {   // all fields unexported
	frozen          FrozenCandidateContext
	isolation       []string
	attributesFile  string
	cleanup         func() error
	closed          bool
	renamePartners  map[string]string
	inspectionCache map[string][]byte
	inspectionMu    sync.Mutex
}
```

The manifest entry JSON is the input of `ChangedPathManifestDigest` (T7) and
is printed by the CLI; `generated` must stay `omitempty` so a legacy
manifest keeps its digest (`frozen_candidate_context_test.go` pins
`sha256:8bd4b582…69ea3` for a one-entry legacy manifest). Object IDs are
kept out of the manifest for the same reason.

## 4. Behavior

### 4.0 Revisions read and written, per operation

| Operation | `Expected…` it compares | Against | What its write does to the revisions |
|---|---|---|---|
| `PrepareCompactResultReopen` | `request.ExpectedRevision` | record revision | no write |
| `ReopenCompactReviewerResults` | `request.ExpectedRevision` | record revision (via the plan); then `ReplaceContext` CAS on `record.Revision` | new record revision; the capture phase advances (done by `reopenCompactAdmittedRoleResults`, other file); the audit's `PreviousRevision` = the old record revision |
| reopen replay | `request.ExpectedRevision` | each audit's `PreviousRevision` (record revision at the time) | no write; returns the **current** record revision |
| `RecordUnachievableLensAttempt` | `request.ExpectedRevision` | `state.CapturePhaseRevision` (a record revision is refused) | direct `writeAtomic` of a new record: new record revision, capture phase unchanged; the stored attempt's `CapturePhaseRevision` = the request value |
| `WithdrawUnachievableLensAttempt` | `request.ExpectedRevision` | `state.CapturePhaseRevision` | same as recording |
| `CommitApprovedCompactAcknowledgement` | `expectedRevision` | record revision (`ReplaceContext`) | returns the new record revision as `ExpectedRevision` |
| `PendingApprovedCompactAcknowledgement` | — | — | reports `record.Revision` |
| `AcknowledgeApprovedCompactAuthority` | `expectedRevision` | record revision | deletes the record |
| recovered evidence | — | the predecessor's `CapturePhaseRevision` must equal the validator entry's phase and the rebuilt request's `ExpectedRevision`; `Recovery.PredecessorRevision` is never read | — |

### 4.1 `PrepareCompactResultReopen(ctx, repo, request) (CompactResultReopenPlan, error)`

1. `validateCompactResultReopenRequest(request, false)`.
2. `reviewAuthorityRoot(ctx, repo)` → `(base, repository)`; error raw.
3. `CompactAuthoritativeStore(ctx, repository, lineage)`; error raw.
4. `store.LoadContext(ctx)`; error raw.
5. `buildCompactResultReopenPlan(repository, record, request)`.

Read-only: nothing is written.

`validateCompactResultReopenRequest(request, apply)`, in order:
lineage (`validateLineageID` text); then `ExpectedRevision` and
`TargetIdentity` valid SHA identities and non-blank trimmed `Reason` and
`Actor`, else `review reopen-results requires lineage, exact revision, target
identity, reason, and actor`; then, only when `apply`, a blank (trimmed)
`MaintainerAuthorization` → `review reopen-results requires the exact
maintainer authorization emitted by --prepare`. These refusals happen before
any repository access.

`buildCompactResultReopenPlan(repository, record, request)`, in order:

1. `record.Revision != request.ExpectedRevision` →
   `fmt.Errorf("%w: expected compact revision %q, current %q", ErrConcurrentUpdate, expected, current)`,
   text `review transaction changed concurrently: expected compact revision "<expected>", current "<current>"`.
2. `state.InitialSnapshot.Identity != request.TargetIdentity` or not
   `compactResultReopenStateEligible(state)` → `review reopen-results requires
   an uncorrected validating or correction-required authority on the exact
   frozen target`.
3. `canonicalReopenQuarantineLenses(state, request.QuarantineLenses)`; error raw.
4. For each canonical lens: `state.ActiveAdmittedLensResult(order of lens in
   SelectedLenses)`; an error, not found, a different lens, or a target other
   than the initial identity → `review reopen-results selected lens is not
   admitted in the active capture batch`.
5. Dry run `reopenCompactAdmittedRoleResults(state, lenses)` (other file;
   removes the selected lens entries and the one refuter of the same phase,
   moves to reviewing and advances the phase); error raw.
6. Plan: `LineageID` = request lineage, `Revision` = `record.Revision`,
   `TargetIdentity` = initial identity, `QuarantineLenses` = canonical list,
   `Removed` = `compactResultReopenReferences(removed)` (in record order),
   `RequiredMaintainerAuthorization` = `CompactResultReopenAuthorization(repository, request, lenses, references)`.

`compactResultReopenStateEligible(state)`: false unless `CurrentSnapshot`
equals `InitialSnapshot` (`snapshotsEqual`), no correction attempts, nil
`ActualCorrectionLines`, nil `OriginalCriteria`, nil `CorrectionRegression`,
empty `EvidenceHash`; then `validating` requires no `FixFindingIDs` and nil
`ProposedCorrectionLines`; `correction-required` is eligible (fix IDs
allowed); every other state is not.

`canonicalReopenQuarantineLenses(state, lenses)`: empty →
`review reopen-results requires at least one --quarantine-lens`; any value
that is not exactly trimmed, not in `SelectedLenses`, or repeated →
`review reopen-results --quarantine-lens %q does not name one unique selected lens`
(the offending value, Go `%q`); result in `SelectedLenses` order. Short
aliases such as `risk` are refused here.

`compactResultReopenReferences(removed)`: one reference per entry, copying
role, lens, order, target, phase, request hash, artifact digest, result hash
(the value is dropped); nil input gives an empty non-nil slice.
`equalCompactResultReopenReferences`: same length and `==` element-wise (nil
equals empty).

### 4.2 `ReopenCompactReviewerResults(ctx, repo, request) (CompactResultReopenRecord, error)`

1. `validateCompactResultReopenRequest(request, true)`.
2. Root, store and `LoadContext` as in 4.1 (errors raw).
3. **Replay first**: `replayCompactResultReopen(record, request)`; a match
   returns it with no write and no revision check.
4. `buildCompactResultReopenPlan` (4.1).
5. `request.MaintainerAuthorization != plan.RequiredMaintainerAuthorization`
   (exact bytes) → `fmt.Errorf("review reopen-results requires the exact maintainer authorization binding emitted by --prepare (schema %s)", compactResultReopenAuthorizationSchema)`.
6. Zero `ReopenedAt` → `time.Now().UTC()`.
7. `reopenCompactAdmittedRoleResults(record.State, plan.QuarantineLenses)`;
   error raw. Its references must equal `plan.Removed`, else `review
   reopen-results no longer matches the selected canonical role results`.
8. Append to a copy of `ResultReopens` one `CompactResultReopen`:
   `PreviousRevision` = `record.Revision`, `TargetIdentity` = initial
   identity, `QuarantineLenses` = copy of the plan's, `Removed`, trimmed
   `Reason` and `Actor`, `ReopenedAt` in UTC, `MaintainerAuthorization` as
   given; `SelectedLens` stays empty.
9. `store.ReplaceContext(ctx, record.Revision, "review/reopen-results", next)`;
   error raw.
10. Return `{LineageID: request lineage, PreviousRevision: record.Revision,
    Revision: new revision, State: reviewing, Removed, Replayed: false}`.

`replayCompactResultReopen(record, request)`: the request's lenses must
canonicalize against the current state (else no replay). Walk `ResultReopens`
in order; the first audit whose canonical lens set
(`compactResultReopenAuditQuarantineLenses`, no error) equals the requested
one and whose `PreviousRevision` = request revision, `TargetIdentity` =
request target, `Reason` = trimmed request reason, `Actor` = trimmed request
actor and `MaintainerAuthorization` = the request value exactly → return
`{LineageID: state lineage, PreviousRevision: audit's, Revision: current
record revision, State: current state, Removed: copy of the audit's,
Replayed: true}`. `ReopenedAt` is not compared.

`compactResultReopenAuditQuarantineLenses(state, reopen)`:
- no `QuarantineLenses` and empty `SelectedLens` → `reviewer result reopen
  audit omits its quarantine selection`;
- no `QuarantineLenses` with a `SelectedLens` → canonicalize `[SelectedLens]`
  (its errors raw; the legacy singular form);
- both set → `reviewer result reopen audit mixes singular and set quarantine selections`;
- set only → canonicalize; an error or a result different from the stored
  list → `reviewer result reopen audit quarantine selection is not canonical`.

### 4.3 Re-admission of a stored lens envelope

`reAdmitCompactReviewerResult(ctx, envelope, expected, frozen) (LensResult, bool)`
never returns an error; every failure is `false`:

1. Decode `envelope.Result` with `DisallowUnknownFields` into
   `compactProviderReviewerResult` (T7); a second `Decode` must return
   `io.EOF` (exactly one value; trailing whitespace allowed).
2. `Findings` and `Evidence` must be non-nil (a JSON `null` or missing key fails).
3. `compactProviderLensMatches(provider.Lens, expected.Lens)`.
4. Canonical payload = `json.Marshal(provider)` + LF.
5. `AdmitArtifact` (T7) with `ExpectedSubject: expected`, `FrozenContext:
   frozen`, `CanonicalSubjectHash: provider.SubjectHash`, `Inspection:
   provider.Inspection`, `Result: {Lens: expected.Lens, Findings, Evidence}`,
   `CandidateCausalFindingIDs` from the envelope's admission, raw and
   canonical payload both the bytes of step 4, derivation status zero.
6. Success only when there is no error, the decision is `completed`, and
   the new admission's `CanonicalSHA256` and `ResultHash` equal the
   envelope's. Returns the admitted `LensResult`.

`compactProviderLensMatches(provided, expected)`: true when `provided` is
empty or equals `expected`; otherwise true only when the short alias
(`risk`, `resilience`, `readability`, `reliability`) maps to `expected`
(map lookup; an unknown alias maps to `""`, so it matches an empty
`expected`).

### 4.4 Recovered evidence

`compactAccountingOnlyEscalation(state)` is true only when all hold: state
`escalated`; empty `EvidenceHash`; exactly one correction attempt;
`CumulativeCorrectionLines > CorrectionBudget`; non-nil
`ProposedCorrectionLines`, `ActualCorrectionLines`, `OriginalCriteria`,
`CorrectionRegression`; non-empty `FixFindingIDs`; and the attempt matches
the state: proposed and actual lines equal the pointers, actual equals the
cumulative lines, same `FixDeltaHash`, criteria and regression equal (`==`)
and both `Passed`, and the attempt snapshot equals `CurrentSnapshot`.

`compactRecoveredEvidenceScopeMatches(predecessor, successor)`: same
`PolicyHash`, `RiskLevel`, `SelectedLenses`, `GenesisPaths`, initial
`IntendedUntracked`, initial `Projection` (raw compare; empty is not
normalized here), and predecessor `CurrentSnapshot.CandidateTree` =
successor `InitialSnapshot.CandidateTree`.

`deriveCompactRecoveredEvidence(ctx, repo, _ CompactStore, predecessor, successor) (CompactRecoveredEvidence, bool, error)`
(the store argument is unused):

1. Not accounting-only or scope mismatch → `(zero, false, nil)`.
2. Relation = `classifyCompactTargetRelation(pred.InitialSnapshot,
   succ.InitialSnapshot, pred.GenesisPaths, {ExplicitScopeChange: true})`;
   unless `changed-scope` with paths `same` → `(zero, false, nil)`.
3. `SnapshotBuilder{Repo: repo}.ValidateEvidence` on the predecessor's
   initial snapshot, the last attempt's snapshot and the successor's initial
   snapshot; any failure → `accounting-only recovery evidence is not
   repository-derived` (the cause is dropped).
4. `ChangedLines(attempt snapshot)`; error raw. Bounds: lines `<= 0`, `>
   CorrectionBudget`, `> attempt.ProposedLines`, or `>= attempt.ActualLines`
   → `escalated correction is not proven to be an accounting-only failure`.
5. Evidence `{Schema: lsh.review-recovered-evidence/v1, Relation:
   "changed-scope", PathRelation: "same", PredecessorTargetIdentity: pred
   initial identity, NativeCorrectionLines, AdmittedRoleReferences:
   compactRecoveredEvidenceReferences(pred)}`.
6. `rebuildCompactRecoveredTargetedValidationRequest(pred, evidence)`;
   error raw. Return `(evidence, true, nil)`.

`compactRecoveredEvidenceReferences(state)`: one reference per admitted role
result, in order (empty non-nil for none).

`compactAdmittedRoleResultIsAccountingOnly(state, admitted)`: false without
`Recovery` or `Recovery.Evidence`; true when some reference matches on
role, lens, order, target, phase, request hash and artifact digest (result
hash and value are ignored). `(CompactState).IsAccountingOnlyAdmittedRoleResult`
is the exported wrapper; `compactAdmittedRoleResultCanSatisfyActiveCapture`
is its negation.

`validateCompactRecoveredEvidenceReferenceShape(selectedLenses, references)`,
per reference in order, first failure wins:

| Check | Text |
|---|---|
| role not lens/refuter/targeted_validator | `recovered evidence reference has an unsupported role` |
| role order lens < refuter < validator not non-decreasing, or a lens whose order is not greater than the previous lens order | `recovered evidence references are not canonically ordered` |
| target, phase or digest not a SHA identity, or a non-empty invalid request hash | `recovered evidence reference binding is invalid` |
| lens: has a request hash, order out of range, lens name not the selected lens at that order, or order seen | `recovered evidence lens reference is invalid` |
| refuter/validator: lens set, order not 0, or no request hash | `recovered evidence non-lens reference is invalid` |
| tuple (role, lens, order, target, phase, request hash; NUL-joined) repeated | `recovered evidence reference repeats an admitted role tuple` |
| after the loop: lens orders seen ≠ number of selected lenses, or validators ≠ 1 | `recovered evidence references do not cover the review and targeted validator` |

A refuter is optional. An empty list fails with the last text.

`validateCompactRecoveredEvidenceReferences(predecessor, evidence)`:
`predecessor.Validate()` error → `recovered evidence predecessor is invalid`;
wrong `PredecessorTargetIdentity`, a reference count different from the
admitted count, or zero references → `recovered evidence does not reference
every admitted predecessor result`; shape (above); reference *i* must match
admitted entry *i* → `recovered evidence reference is stale, unordered,
duplicated, or unknown`; exactly one admitted validator → else `recovered
evidence requires exactly one admitted targeted validator`.

`rebuildCompactRecoveredTargetedValidationRequest(predecessor, evidence)`:
validate the references; take the last correction attempt and the first
admitted validator; a validator whose target is not the attempt snapshot
identity or whose phase is not the predecessor's `CapturePhaseRevision` →
`recovered evidence validator reference is stale`;
`targetedValidationRequestForCorrection(predecessor, validator phase,
attempt snapshot)` (other file; error raw); the request must have
`RequestHash` = validator request hash = attempt's
`TargetedValidationRequestHash`, `ExpectedRevision` = predecessor capture
phase, `TargetIdentity` = predecessor initial identity,
`CorrectionTargetIdentity` = attempt snapshot identity, else `recovered
evidence targeted validation request is stale`.

`importCompactRecoveredEvidence(&successor, predecessor, evidence)` (no
error): exit to `validating` (`setCompactStateExit`), `CurrentSnapshot` =
`InitialSnapshot`, `AdmittedRoleResults` = deep clone of the predecessor's,
`FixFindingIDs` copied, `ProposedCorrectionLines` = attempt proposed lines,
`ActualCorrectionLines` = native lines, `FixDeltaHash`, `OriginalCriteria`,
`CorrectionRegression` from the attempt, `EvidenceHash` empty,
`CorrectionAttempts` nil, `CumulativeCorrectionLines` 0,
`Recovery.Evidence` = `&evidence` (the successor's `Recovery` must already be
non-nil).

`validateCompactRecoveredEvidenceEdge(predecessor CompactRecord, successor)`:
no `Recovery.Evidence`, not accounting-only, or scope mismatch → `recovered
evidence is not eligible for this predecessor and successor`; relation not
changed-scope/same, or any evidence field not equal to what step 5 of the
derivation would build (schema, relation, path relation, target, line
bounds) → `recovered evidence does not exactly bind the accounting-only
predecessor`; references (above); `reflect.DeepEqual` of successor and
predecessor admitted entries → else `recovered evidence does not retain the
canonical admitted predecessor entries exactly once`;
`validateCompactRecoveredEvidenceReferencesInSuccessor` (count mismatch →
`recovered evidence does not retain exactly one admitted entry per
reference`; entry not matching its reference or not accounting-only in the
successor → `recovered evidence reference does not resolve its canonical
admitted entry`); rebuild the request; then the successor must be
`validating` with the imported values and the request must bind the
predecessor lineage, capture phase, attempt candidate tree, identity, paths
and paths digest, else `recovered evidence does not preserve the exact
accounting-only predecessor`.

### 4.5 Target relation (`compact_target_relation.go`, pure)

`classifyCompactPathSetRelation(genesis, live)`: `invalid` unless both
lists are already canonical (`canonicalPaths` succeeds and equals the
input); `same` when equal (nil equals empty); `contraction` when live is
non-empty, strictly shorter and a subset; `overlap` when any live path is in
genesis; else `disjoint` (an empty live list against a non-empty genesis is
`disjoint`).

`classifyCompactTargetRelation(frozen, live, genesisPaths, evidence)`:

1. `Paths` = the path relation of genesis vs `live.Paths`; `Kind` starts
   `unsafe`.
2. `invalid` paths or different projections (`sameRecoveryProjection`; empty
   means workspace) → return.
3. `compatibleAdvance` = evidence present and `valid()`, its original merge
   base tree = frozen base, live base = original or new base tree, live
   candidate = frozen candidate or merged result tree, and delivered paths
   digest = `digestPaths(frozen.Paths)`.
4. `substantive` = candidate trees differ or frozen and live paths differ.
5. Kinds must be compatible (`compactStartTargetKindsCompatible`: equal, or
   current-changes ↔ base-diff), or `compatibleAdvance` with frozen base-diff
   and live base-workspace-overlay, or `ExplicitScopeChange && substantive`;
   otherwise return `unsafe`.
6. `compatibleAdvance` → `compatible-advance`.
7. Same base tree, candidate tree and paths → `same`.
8. Path relation `contraction` → `provable-contraction`.
9. Same candidate tree, or paths `same`/`overlap` → `changed-scope`; else,
   with `ExplicitScopeChange` and any of base, candidate or paths different →
   `changed-scope`; else `unsafe`.

### 4.6 `(CompactStore).RecordUnachievableLensAttempt(ctx, request) (recorded bool, err error)`

1. Nil `ctx` → `unachievable lens attempt context is nil`; `ctx.Err()` → that error.
2. Negative order, blank lens, invalid revision, target or subject hash, or
   blank trimmed reason → `unachievable lens attempt requires a valid
   binding and reason`.
3. `store.acquireReadMaintenance(ctx)` (other file: batch guard, shared
   maintenance lease only when the store has a lease path and its state file
   exists); error raw; the lease is released on return.
4. Lock loop: start a timer of `maintenanceLockTimeout` (read now);
   `acquireStoreLock(store.lockPath)`; while the error matches
   `ErrConcurrentUpdate` (a busy lock), wait 10 ms and retry; the timer
   firing → `&AuthorityLockTimeoutError{Timeout: maintenanceLockTimeout}`.
   Any other error raw. The lock is released on return.
5. `loadCompactRecordLocked()`; error raw.
6. State not `reviewing`, `CapturePhaseRevision` ≠ request revision, initial
   identity ≠ request target, order out of range, or lens ≠ the selected
   lens at that order → `unachievable lens attempt does not match the current
   reviewing authority; refresh the binding with lsh review status --cwd
   <repo> --contract lsh.review-integration/v2 --next-transition` (one line
   in the source).
7. `ActiveAdmittedLensResult(order)`: error raw; found → `this lens slot
   already holds a captured reviewer result; run lsh review status --cwd
   <repo> --contract lsh.review-integration/v2 --next-transition to see its
   admitted artifact`.
8. For an existing attempt with the same order: same subject hash, same
   **trimmed** reason and same detail **as given (untrimmed)** → `(false,
   nil)`, no write; otherwise `a different unachievable declaration already
   exists for this lens slot; refresh the negotiated collection with lsh
   review status --cwd <repo> --contract lsh.review-integration/v2
   --next-transition`.
9. `next = cloneCompactStateInitialAtomicStart(state)`; append
   `{CapturePhaseRevision: request revision, TargetIdentity, Lens,
   SelectedOrder, SubjectHash, Reason: trimmed, Detail: trimmed}`.
10. `makeCompactRecord(next)` (errors raw), then `writeAtomic(StatePath,
    payload, 0o644)` (errors raw). Return `(true, nil)`.

The write bypasses `ReplaceContext`: no record-revision compare-and-swap, no
successor validation, no operation name and no trace.

### 4.7 `(CompactStore).WithdrawUnachievableLensAttempt(ctx, request) (removed bool, err error)`

1. Nil `ctx` → `unachievable lens withdrawal context is nil`; `ctx.Err()` raw.
2. Invalid revision, target or subject hash → `unachievable lens withdrawal
   requires a valid binding`.
3. Lease, lock loop and load exactly as 4.6 steps 3–5.
4. Not `reviewing`, phase ≠ request revision, or initial identity ≠ target →
   `unachievable lens withdrawal does not match the current reviewing
   authority; refresh the binding with lsh review status --cwd <repo>
   --contract lsh.review-integration/v2 --next-transition`.
5. Find the first attempt with that subject hash (any order); none →
   `(false, nil)`.
6. `ActiveAdmittedLensResult(attempt order)`: error raw; found → `this lens
   slot now holds a captured reviewer result; run lsh review status --cwd
   <repo> --contract lsh.review-integration/v2 --next-transition to see its
   admitted artifact and continue`.
7. Remove that entry (new slice), `makeCompactRecord`, `writeAtomic(…,
   0o644)`; return `(true, nil)`.

### 4.8 Terminal consumption

`prepareCompactTerminalConsumption(base, root, record)`: fact with the
schema, `compactTerminalRepository(root)`, `record.State.CurrentSnapshot.Identity`
(current, not initial) and the lineage; written as 3.7. Errors raw.

`CompactTargetConsumed(ctx, repo, target) (bool, error)`: records the status
phase `predecessor_consumption_ancestry`
(`StartStatusPhase(ctx, StatusPhasePredecessorConsumptionAncestry)`); an
invalid target → `terminal consumption requires a canonical target
identity` (before any repository access); `reviewAuthorityRoot` error raw;
then `compactTargetConsumedAtRoot(base, root, target)`:

1. `os.Lstat(path)`: not exist → `(false, nil)`; other error raw.
2. Not a regular file (symlink, directory, …) or size `> 4096` →
   `invalid terminal consumption evidence` (4096 bytes is accepted).
3. Read; `json.Unmarshal` (unknown fields and surrounding whitespace
   accepted) failing, schema ≠ constant, repository ≠ digest of `root`,
   target ≠ `target`, or invalid lineage → `terminal consumption evidence does
   not bind this repository and target`.
4. `os.Lstat(<base>/v2/<lineage>)`: not exist → `(true, nil)`; exists (any
   type) → `(false, nil)`; other error → `(false, err)`.

So the fact is inert while the lineage directory exists.

### 4.9 Acknowledgement and burn

`newCompactApprovedAcknowledgementToken()`: `io.ReadFull` 32 bytes from
`compactAcknowledgementRandomReader`; error →
`read approved acknowledgement randomness: %w` (e.g. a short reader gives
`…: unexpected EOF`); else lowercase hex.

`approvedCompactAcknowledgementForRecord(record)`: lineage, current snapshot
identity, `record.Revision`, stored token.
`PendingApprovedCompactAcknowledgement(record)`: `(that, true)` only for an
`approved` state with a valid stored token, else `(zero, false)`. No I/O.

`CommitApprovedCompactAcknowledgement(ctx, store, expectedRevision, operation, next)`:

1. `next.State != approved` or a non-empty `next.ApprovedAckToken` →
   `approved acknowledgement commit requires a tokenless approved successor`
   (before any entropy is read).
2. Token (4.9 above); error returned, nothing written.
3. Set the token on `next`. When `store.TracePath != ""`, allocate a
   `CompactTraceOutcome` and set it as `store.TraceOutcome` on the local copy
   of the store (filled by the commit).
4. `store.ReplaceContext(ctx, expectedRevision, operation, next)`; error raw.
5. Return `{LineageID: next lineage, TargetIdentity: next current identity,
   ExpectedRevision: new revision, TraceOutcome: the pointer or nil, Token}`.

`AcknowledgeApprovedCompactAuthority(ctx, repo, lineageID, targetIdentity, expectedRevision, token) error`,
in order:

1. `validateLineageID` (text of 2).
2. Invalid target or revision → `approved acknowledgement requires
   canonical target and live compact revision`.
3. Invalid token → `approved acknowledgement token is malformed`.
   Steps 1–3 touch nothing.
4. `reviewAuthorityRoot(ctx, repo)` → `(base, root)`; error raw.
5. `lockCtx` = `context.WithTimeout(ctx, storeResetLockTimeout)`;
   `storeResetAcquireLease(lockCtx, repo)` (production: the exclusive
   maintenance lease, which needs the worktree root itself) → error
   `acquire review maintenance lease: %w`. Released on return.
6. `ensureNoPreparedCompactBatchReconciliation(base)`; error raw.
7. `acquireLocalStoreLock(<base>/v2/LOCK)` (no lease of its own) → error
   `acquire compact authority version lock: %w`. Released on return.
8. Store `{Dir: <base>/v2/<lineage>, lineageID}` (no lock or lease path);
   `loadCompactRecordLocked()`. On error: when the error matches
   `fs.ErrNotExist` **and** `os.Lstat` of the state file also reports not
   exist → `ErrApprovedAcknowledgementAuthorityAbsent`; else
   `load compact authority: %w`.
9. `record.Revision != expectedRevision` → `&CompactRevisionConflictError{LineageID, Expected: expectedRevision, Current: record.Revision}`.
10. State not `approved` → `&ReviewAuthorityBurnStateError{LineageID, Version: "v2", State: <state>, Required: "approved"}`.
11. Current snapshot identity ≠ target → `approved acknowledgement target
    does not match active compact authority`.
12. Stored token invalid → `approved compact authority has no valid pending
    acknowledgement`.
13. Constant-time compare of stored and given tokens fails → `approved
    acknowledgement token does not match active compact authority`.
14. `prepareCompactTerminalConsumption(base, root, record)` → error
    `prepare terminal consumption evidence: %w` (nothing burned).
15. `burnApprovedCompactAuthorityLocked(base, lineage, store)`: remove
    `<base>/effect-markers/v1/<lineage>` first, then the lineage directory,
    each with `removeExactCompactBurnPath`; the first failure is returned.

`removeExactCompactBurnPath(lineage, path)`: `storeResetRemoveTree(path)`
error → `&ReviewAuthorityBurnIncompleteError{LineageID, Residue: [path],
Cause: err}`; then `os.Lstat(path)`: exists → the same error type with cause
`owned burn path remains after deletion`; an error other than not-exist →
the same type with that cause; not exist → nil.

Error texts:
- `ReviewAuthorityBurnStateError.Error()` = `review authority burn refused
  for <Version> lineage <%q LineageID>: state <%q State> is not <%q Required>`,
  e.g. `review authority burn refused for v2 lineage "review-a": state
  "reviewing" is not "approved"`. No `Unwrap`.
- `ReviewAuthorityBurnIncompleteError.Error()` = `review authority burn for
  lineage <%q> is incomplete: owned residue remains at <Residue joined with
  ", ">: <Cause %v>` (a nil cause prints `<nil>`); `Unwrap()` returns `Cause`.
- `ErrApprovedAcknowledgementAuthorityAbsent` = `approved acknowledgement
  names no live compact authority; it was already acknowledged and burned,
  and no further lifecycle operation applies to it` (no path in it).

### 4.10 Candidate decline (read-only)

No writer and no production reader exist. `(CandidateDeclineAuthorization).validate()`:
schema ≠ constant → `invalid candidate decline authorization schema`;
`validateCompactSnapshot` error → `invalid candidate decline snapshot: %w`;
ref not a SHA identity → `invalid candidate decline authorization ref`;
digest error raw; ref ≠ digest → `candidate decline authorization ref does
not match canonical content`.

`canonicalCandidateDeclinePayload(a)`: validate (errors raw), compact JSON
plus LF.

`parseCandidateDeclineAuthorization(payload)`: `decodeStrictRARJSON` (T14;
unknown fields and trailing values refused; its error raw); validate (raw);
the canonical bytes must equal `payload` exactly, else `candidate decline
authorization is not canonical` (a missing LF or indentation fails).

`ErrCandidateDeclineCorrupt` (`candidate decline authorization is corrupt`)
is declared and never returned.

### 4.11 Acknowledged boundary

```go
type AcknowledgedBoundary struct {
	Commit     string
	Tree       string
	DeltaPaths []string
	Passive    bool
}
func AcknowledgedPassivePredecessor(ctx context.Context, repo string, live Snapshot) (bool, error)
func AcknowledgedBoundaryCommit(ctx context.Context, repo string, live Snapshot) (AcknowledgedBoundary, bool, error)
```

`AcknowledgedBoundaryCommit` = the walk with `preferExact` true;
`AcknowledgedPassivePredecessor` = the walk with `preferExact` false,
returning `boundary.Passive` when found and `false` otherwise (error passed
through).

The walk (`acknowledgedBoundaryCommit(ctx, repo, live, preferExact)`):

1. `live.Kind` not base-diff, any intended-untracked path, or no paths →
   `(zero, false, nil)` with no Git call and no status phase.
2. Status phase `predecessor_consumption_ancestry` for the rest.
3. Repository root (`repositoryRoot`), error raw. `resolveTree("HEAD")`:
   error, or a tree ≠ `live.CandidateTree` → `(zero, false, err)` (nil error
   for a mismatch).
4. `selectorlessCommittedBaseDiffAncestors` (other file: HEAD's first-parent
   ancestors, nearest first, HEAD excluded, bounded); error raw; none →
   `(zero, false, nil)`.
5. `openRepositoryIdentityLeaseAtRoot`; error raw. Tombstones are read from
   `reviewAuthorityRootIn(GitCommonDir)` with the identity's repository root.
   A boundary is returned only after `lease.Validate(ctx)` succeeds (its
   error raw).
6. A consumed range (base tree, candidate tree) = `changedPaths(base,
   candidate)` and `compactTargetConsumedAtRoot` of
   `IdentityForComponents(base-diff, live.Projection, base, candidate,
   digestPaths(paths))`; any error raw.
7. Start: the ancestor entry whose tree is `live.BaseTree` (or, if absent
   from the window, a synthetic entry with that tree and no commit,
   positioned past the oldest). Walk toward HEAD. At each step, when
   `preferExact` and this ancestor's tree has not been checked, is not the
   base tree and is not the live tree, check the range ancestor → live; if
   consumed return `{Commit, Tree, DeltaPaths: those paths}` (Passive
   false). Then take the next newer ancestor; skip it when its tree equals
   the current one; otherwise check ranges from each reached boundary
   (newest first, skipping one with the same tree) to it, and on the first
   consumed one record it as reached and current.
8. After the walk, a current tree equal to `live.BaseTree` → `(zero, false,
   nil)`. Delta = `changedPaths(current tree, live tree)` (error raw); empty
   → return `{Commit, Tree}` (no paths, not passive); else assess the delta
   snapshot `{base-diff, live projection, current tree, live tree, live
   generated-path interpretation, paths, paths digest}` with
   `AssessSnapshotRisk` (error raw) and return `{Commit, Tree, DeltaPaths,
   Passive: level == low}`.

Example (tests): base B, commit F (code, acknowledged as B..F), then a commit
adding `lsh/tasks/feature.md` → boundary `{F, tree(F),
["lsh/tasks/feature.md"], true}`; adding a code change on top →
`Passive` false with both paths; an empty commit after F → `{F, tree(F), nil,
false}`, so `AcknowledgedPassivePredecessor` reports false.

### 4.12 Frozen candidate context

`(SnapshotBuilder).PrepareCandidateInspector(ctx, snapshot)`:

1. `builder.repositoryRoot(ctx)` (error raw); the builder now uses that root.
2. `ValidateEvidence(ctx, snapshot)` → `validate frozen candidate snapshot: %w`.
3. `isolatedImmutableTreeGitWithAttributesFile(ctx, repo)` → `prepare
   isolated frozen candidate Git view: %w`. From here every failure runs the
   cleanup; a cleanup error is joined as `clean up prepared frozen candidate
   Git view: %w`.
4. `runGitLimited(ctx, repo, isolation, nil, 4 MiB, "diff", "--raw", "-z",
   "--full-index", "--abbrev=64", "--no-renames", "--no-ext-diff",
   "--no-textconv", "--ignore-submodules=none", base, candidate, "--")` →
   `render frozen candidate manifest: %w`.
5. `parseRawDiffModes` (other file; error raw). A count different from
   `len(snapshot.Paths)` → `immutable raw tree diff does not exactly match
   snapshot paths`.
6. For each snapshot path in snapshot order: missing → `immutable snapshot
   path %q is missing from raw tree diff`; entry = path, status, old and new
   mode, `Deleted` = D, `TypeChanged` = T, `ModeOnly` = M with equal object
   IDs and different modes, `IntendedUntracked` = listed in the snapshot,
   `Generated` = the snapshot's interpretation is
   `GeneratedPathInterpretationSummaryV1` and `isGeneratedCandidatePath`;
   `validateChangedPathManifestEntry` (error raw); remember the full old and
   new object IDs.
7. `frozenRenamePairs(ctx, repo, isolation, base, candidate)` (other file;
   never fails, reports degraded) and `renamePartnersFromManifest`.
8. Return the inspector with `repositoryRoot` = the root.

`renamePartnersFromManifest(pairs, manifest)`: for each pair whose path has
status D and whose partner has status A in the manifest, map both
directions; others are skipped (empty non-nil map when none).

`(*PreparedCandidateInspector).FrozenCandidateContext()`: copy with a fresh
manifest slice, a cloned `RenamePairs` map and a fresh object-ID slice.

`(FrozenCandidateContext).CandidatePathObjectIDs(i)`: `("", "", false)`
when `i` is out of range of either the object IDs or the manifest, or when
either ID is empty.

`(*PreparedCandidateInspector).Inspect(ctx, operation, pathIndex, side)`:

1. Nil or closed → `prepared candidate inspector is closed`.
2. Path operations are `stat`, `patch`, `object`; a path operation requires
   `pathIndex >= 0`, other operations require `pathIndex < 0`, and the index
   must be below the manifest length → else `candidate inspection operation
   requires its exact canonical path index`.
3. `object` requires side `base` or `candidate` (exact) → else `candidate
   object inspection requires side base or candidate`; any other operation
   with a side → `candidate inspection side is valid only for object content`.
4. Cache key `operation + "\x00" + decimal index + "\x00" + side`; a hit
   returns a copy without Git.
5. Arguments, after the common prefix `--no-pager -c color.ui=false -c
   core.attributesFile=<attributesFile> -c diff.external=`:

| Operation | Arguments |
|---|---|
| `name-status`, `numstat` | `diff --<operation> --text --no-ext-diff --no-textconv --no-renames --ignore-submodules=none <base> <candidate> --` |
| `stat` | `diff --stat --text --no-ext-diff --no-textconv --no-renames --ignore-submodules=none <base> <candidate> -- :(literal)<path>` |
| `patch` | `diff --patch --full-index --no-color --no-ext-diff --no-textconv <R> --diff-algorithm=myers --no-indent-heuristic --unified=3 --ignore-submodules=none <base> <candidate> -- :(literal)<path>[ :(literal)<partner>]` |
| `object` | `cat-file -p <tree>:<path>` (base tree for `base`, else candidate) |
| other | `unknown candidate inspection operation %q` |

   `<R>` is `--no-renames`, or `-M` followed by the partner's literal path
   when the path has a rename partner. `patch` deliberately omits `--text`
   (binary content stays out of reviewer prompts). The run is
   `runGitLimited(ctx, frozen.repositoryRoot, isolation, nil,
   MaxFrozenCandidateDiffBytes, args…)`, which prefixes
   `--no-replace-objects -C <root>`; error raw, not cached.
6. Store a copy in the cache (created lazily under the mutex) and return the
   output.

`(*PreparedCandidateInspector).Close()`: nil or already closed → nil; set
closed; nil cleanup → nil; else return the cleanup result (once).

`(SnapshotBuilder).FrozenCandidateContext(ctx, snapshot)`: prepare, copy,
close; a close error discards the context. `(SnapshotBuilder).InspectCandidate`:
prepare, inspect, close; a close error is returned alone or joined after the
inspect error; otherwise the inspect result.

`isolatedImmutableTreeGitWithAttributesFile(ctx, repo) (env []string, attributesFile string, cleanup func() error, err error)`:
`reviewRepositoryIdentity` (error raw), `gitObjectFormat` on the repository
root (error raw), `os.MkdirTemp(<per-worktree GitDir>, ".lsh-frozen-git-*")`
(error raw). Before the directory exists, failures return a no-op cleanup;
afterwards they remove it, joining `clean up isolated frozen candidate Git
view: %w`. Inside: `objects/` and `refs/` (`0700`), `HEAD` =
`ref: refs/heads/frozen-context\n` (`0600`), `config` (`0600`) =
`[core]\n\trepositoryFormatVersion = 0\n\tbare = true\n` for sha1, or
version `1` plus `[extensions]\n\tobjectFormat = sha256\n` for sha256, and
three empty temporary files `git-iso-system-*`, `git-iso-global-*`,
`git-iso-attrs-*`. Environment, in order: `GIT_DIR=<dir>`,
`GIT_OBJECT_DIRECTORY=<GitCommonDir>/objects`, `GIT_CONFIG_NOSYSTEM=1`,
`GIT_CONFIG_SYSTEM=<system file>`, `GIT_CONFIG_GLOBAL=<global file>`,
`GIT_CONFIG_COUNT=0`, `GIT_ATTR_NOSYSTEM=1`, `LANG=C`. The cleanup is
`os.RemoveAll(dir)`. `isolatedImmutableTreeGit` drops the attributes path.

`gitObjectFormat(ctx, repo)`: unless the process-wide flag
`gitShowObjectFormatUnsupported` is set (guarded by `gitShowObjectFormatMu`),
run `rev-parse --show-object-format` (error raw); trimmed `sha1`/`sha256` →
return; output starting with `--` (an old Git echoing the flag) → set the
flag and fall back; anything else → `unsupported Git object format %q`.
`legacyGitObjectFormat`: `config --get extensions.objectformat`; a
`*GitCommandError` with exit code 1 → `sha1`; other errors raw; trimmed
lowercase value, empty → `sha1`; not `sha1`/`sha256` → `unsupported Git
object format %q`.

`isGeneratedCandidatePath(p)` = `isGeneratedGoldenPath(p)` (other file) or
`IsDependencyLockCandidatePath(p)`: the base name (after converting to
slashes, removing one leading `./`, and `filepath.Base`, which also drops a
trailing slash) is exactly one of `package-lock.json`,
`npm-shrinkwrap.json`, `pnpm-lock.yaml`, `yarn.lock`, `go.sum`,
`Cargo.lock` (case-sensitive).

`validateChangedPathManifestEntry(e)`, first failure wins:

| Check | Text |
|---|---|
| empty path or a mode failing `validRawGitMode` | `invalid frozen candidate manifest entry for %q` |
| A: old ≠ `000000`, new = `000000`, or any of deleted/type/mode-only | `invalid added frozen candidate manifest entry for %q` |
| D: old = `000000`, new ≠ `000000`, not deleted, type or mode-only | `invalid deleted frozen candidate manifest entry for %q` |
| M: either mode `000000`, deleted or type (mode-only allowed) | `invalid modified frozen candidate manifest entry for %q` |
| T: either mode `000000`, deleted, not type, or mode-only | `invalid type-changed frozen candidate manifest entry for %q` |
| other status | `unsupported frozen candidate status %q for %q` (status, path) |

`ValidateChangedPathManifest(entries)`: nil → `frozen candidate
changed-path manifest is missing` (an empty non-nil slice is valid); each
entry validated in order (its error raw); then the paths must equal their
`canonicalPaths` form (sorted, no duplicates) → else `frozen candidate
changed-path manifest is not canonical`.

### 4.13 Failure and cancellation summary

| Operation | What a failed or cancelled pass leaves |
|---|---|
| reopen prepare | nothing written |
| reopen apply | any refusal before step 9: nothing written; a CAS loss: nothing written (`ReplaceContext` error) |
| unachievable record/withdraw | refusals and replay: nothing written; a cancelled context before the lock: nothing; a lock timeout: nothing; the lease and lock files may be created |
| `CommitApprovedCompactAcknowledgement` | refusal or entropy failure: nothing written; a failed CAS: nothing written |
| `AcknowledgeApprovedCompactAuthority` | argument refusals: nothing; any refusal after step 4 leaves `<base>/v2/LOCK` and `REVIEW-MAINTENANCE.lock` (both empty after release) but the record intact; a consumption-write failure leaves the authority intact; a burn failure after step 14 leaves the consumption fact (inert because the lineage directory remains) and possibly a removed effect marker |
| `PrepareCandidateInspector` | the isolated directory is removed on every failure after creation |
| `Inspect` | errors are not cached |

## 5. Package variables

| Name | Type | Production value | Notes |
|---|---|---|---|
| `compactAcknowledgementRandomReader` | `io.Reader` | `crypto/rand.Reader` | tests replace it |
| `gitShowObjectFormatMu`, `gitShowObjectFormatUnsupported` | `sync.Mutex`, `bool` | zero | process-wide cache; tests reset it |

The unit also reads `maintenanceLockTimeout`, `storeResetLockTimeout`,
`storeResetAcquireLease` and `storeResetRemoveTree` (T13) and
`gitCommandContext` (T3) at call time; tests replace them.

## 6. Seam

Lists built mechanically by type-checking the module
(`golang.org/x/tools/go/packages`, every package with its tests) and
recording every identifier declared in a unit file and used from a file
outside the unit (149 before `rt_t8_contract_test.go`, fields and methods
counted individually; 195 after), and the reverse (246).

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit**:

| Identifier | Used in |
|---|---|
| `AdmittedReviewerResultSchema` | `internal/cli/review_artifact.go`, `review_capabilities.go`; `compact.go`, `compact_abandon.go`, `compact_reviewer_capture.go` |
| `compactReviewerResultSizeLimit` | `compact_reviewer_capture.go`, `compact_store.go` |
| `CompactResultReopenOperation` | `internal/cli/review_reopen_results.go`; `compact_store.go` |
| types `CompactResultReopenRequest` (all fields except `ReopenedAt`), `CompactResultReopenPlan`, `CompactResultReopenRecord`; `PrepareCompactResultReopen(ctx context.Context, repo string, request CompactResultReopenRequest) (CompactResultReopenPlan, error)`, `ReopenCompactReviewerResults(ctx context.Context, repo string, request CompactResultReopenRequest) (CompactResultReopenRecord, error)` | `internal/cli/review_reopen_results.go` (request also `compact_store.go`) |
| type `CompactResultReopenReference` and every field | `compact.go` |
| `CompactResultReopenAuthorization(repository string, request CompactResultReopenRequest, quarantineLenses []string, removed []CompactResultReopenReference) string`, `compactResultReopenReferences(removed []CompactAdmittedRoleResult) []CompactResultReopenReference`, `equalCompactResultReopenReferences(left, right []CompactResultReopenReference) bool` | `compact_store.go` |
| `compactResultReopenAuditQuarantineLenses(state CompactState, reopen CompactResultReopen) ([]string, error)` | `compact.go`, `compact_store.go` |
| `reAdmitCompactReviewerResult(ctx context.Context, envelope compactAdmittedReviewerResult, expected ArtifactSubject, frozen FrozenCandidateContext) (LensResult, bool)` | `compact_abandon.go`, `compact_reviewer_capture.go` |
| `deriveCompactRecoveredEvidence(ctx context.Context, repo string, _ CompactStore, predecessor CompactRecord, successor CompactState) (CompactRecoveredEvidence, bool, error)`, `importCompactRecoveredEvidence(successor *CompactState, predecessor CompactState, evidence CompactRecoveredEvidence)`, `validateCompactRecoveredEvidenceEdge(predecessor CompactRecord, successor CompactState) error` | `compact_store.go` |
| `compactAccountingOnlyEscalation(state CompactState) bool` | `target_status.go` |
| `compactAdmittedRoleResultIsAccountingOnly(state CompactState, admitted CompactAdmittedRoleResult) bool` | `compact.go` |
| `compactAdmittedRoleResultCanSatisfyActiveCapture(state CompactState, admitted CompactAdmittedRoleResult) bool` | `compact.go`, `compact_reviewer_capture.go` |
| `(CompactState).IsAccountingOnlyAdmittedRoleResult(admitted CompactAdmittedRoleResult) bool` | `compact.go`, `compact_abandon.go`, `target_status.go` |
| `validateCompactRecoveredEvidenceReferenceShape(selectedLenses []string, references []CompactRecoveredEvidenceReference) error`, `validateCompactRecoveredEvidenceReferencesInSuccessor(successor CompactState, evidence CompactRecoveredEvidence) error` | `compact.go` |
| `classifyCompactTargetRelation(frozen, live Snapshot, genesisPaths []string, evidence compactTargetRelationEvidence) compactTargetRelation`, type `compactTargetRelationEvidence` (field `ExplicitScopeChange`), field `compactTargetRelation.Kind` | `compact_store.go`, `target_status.go` (`.Paths` also `target_status.go`) |
| `classifyCompactPathSetRelation(genesisPaths, livePaths []string) compactPathSetRelation` | `compact_store.go` |
| `compactTargetSame`, `compactTargetUnsafe`, `compactTargetChangedScope`, `compactPathsSame`, `compactPathsContraction`, `compactPathsOverlap`, `compactPathsDisjoint`, `compactPathsInvalid` | `compact.go`, `compact_store.go`, `target_status.go` |
| types `CompactUnachievableLensAttemptRequest`, `CompactUnachievableLensWithdrawalRequest` (every field), methods `RecordUnachievableLensAttempt`, `WithdrawUnachievableLensAttempt` (`(ctx context.Context, request …) (bool, error)`) | `internal/cli/review_capture_unachievable.go` |
| `CompactTargetConsumed(ctx context.Context, repo, target string) (bool, error)` | `internal/cli/review_assess.go`, `review_facade.go`; `target_status.go` |
| `AcknowledgeApprovedCompactAuthority(ctx context.Context, repo, lineageID, targetIdentity, expectedRevision, token string) error` | `internal/cli/review_last_event_closure.go` |
| `CommitApprovedCompactAcknowledgement(ctx context.Context, store CompactStore, expectedRevision, operation string, next CompactState) (ApprovedCompactAcknowledgement, error)` | `internal/cli/review_facade.go`, `review_last_event_closure.go` |
| `PendingApprovedCompactAcknowledgement(record CompactRecord) (ApprovedCompactAcknowledgement, bool)` | `internal/cli/review_facade.go`, `review_start_lineage.go` |
| type `ApprovedCompactAcknowledgement` and every field (`TraceOutcome` only `review_facade.go`) | `internal/cli/review_facade.go`, `review_last_event_closure.go`, `review_next_transition.go`, `review_start_lineage.go` |
| `validCompactAcknowledgementToken(token string) bool` | `compact.go` |
| `AcknowledgedPassivePredecessor`, `AcknowledgedBoundaryCommit` (signatures in 4.11); `AcknowledgedBoundary` fields `Commit`, `DeltaPaths`, `Passive` | `internal/cli/review_assess.go` (passive), `review_facade.go` |
| types `FrozenCandidateContext` (fields `BaseTree`, `CandidateTree`, `ChangedPathManifest`; `repositoryRoot` from `artifact_admission.go`), `ChangedPathManifestEntry` (every field), `CandidatePathStatus` | `internal/cli` (`review_artifact.go`, `review_facade.go`, `review_lens_context.go`, `review_next_transition.go`, `review_provider.go`, `review_start_contract.go`, `review_status_contract.go`); `artifact_admission.go`, `artifact_subject.go`, `compact_abandon.go`, `compact_reviewer_capture.go`, `snapshot.go` |
| `(SnapshotBuilder).FrozenCandidateContext(ctx context.Context, snapshot Snapshot) (FrozenCandidateContext, error)` | `internal/cli` (`review_artifact.go`, `review_capture_unachievable.go`, `review_facade.go`); `compact_abandon.go`, `compact_reviewer_capture.go`, `target_status.go` |
| `(SnapshotBuilder).PrepareCandidateInspector(ctx context.Context, snapshot Snapshot) (*PreparedCandidateInspector, error)`, type `PreparedCandidateInspector`, its `Inspect(ctx context.Context, operation string, pathIndex int, side string) ([]byte, error)`, `FrozenCandidateContext() FrozenCandidateContext`, `Close() error` | `internal/cli/review_provider.go` (prepare also `review_lens_context.go`) |
| `(SnapshotBuilder).InspectCandidate(ctx context.Context, snapshot Snapshot, operation string, pathIndex int, side string) ([]byte, error)` | `internal/cli/review_inspect_candidate.go` |
| `(FrozenCandidateContext).CandidatePathObjectIDs(pathIndex int) (oldObjectID, newObjectID string, ok bool)`, `IsDependencyLockCandidatePath(logicalPath string) bool`, `MaxFrozenCandidateDiffBytes` | `internal/cli/review_lens_context.go` |
| `ValidateChangedPathManifest(entries []ChangedPathManifestEntry) error` | `internal/cli/review_start_contract.go`; `artifact_subject.go` |
| `isolatedImmutableTreeGit(ctx context.Context, repo string) ([]string, func() error, error)` | `artifact_admission.go`, `risk.go`, `snapshot.go` |

**Used only by existing tests** (besides the names above):
`CandidateDeclineAuthorizationSchema`, the four `CandidatePath…`
constants, `compactTargetCompatibleAdvance`,
`compactTargetProvableContraction`, the types `compactPathSetRelation`,
`compactTargetRelationKind`, `CandidateDeclineAuthorization` (fields
`Schema`, `Snapshot`, `AuthorizationRef`), `ReviewAuthorityBurnIncompleteError`,
`ErrApprovedAcknowledgementAuthorityAbsent`,
`compactAcknowledgementRandomReader`, `gitShowObjectFormatMu`,
`gitShowObjectFormatUnsupported`, `compactTargetRelationEvidence.CompatibleAdvance`,
`FrozenCandidateContext.RenamePairs`, `.RenamePairingDegraded`,
`PreparedCandidateInspector.cleanup`, the plan fields `QuarantineLenses`,
`Removed`, `RequiredMaintainerAuthorization`, the record fields `Removed`,
`Replayed`, `Revision`, `State` (the CLI marshals plan and record whole, so
every field and tag is contract anyway), and:

```go
func candidateDeclineDigest(authorization CandidateDeclineAuthorization) (string, error)
func canonicalCandidateDeclinePayload(authorization CandidateDeclineAuthorization) ([]byte, error)
func parseCandidateDeclineAuthorization(payload []byte) (CandidateDeclineAuthorization, error)
func compactRecoveredEvidenceReferences(state CompactState) []CompactRecoveredEvidenceReference
func rebuildCompactRecoveredTargetedValidationRequest(predecessor CompactState, evidence CompactRecoveredEvidence) (TargetedValidationRequest, error)
func validateCompactRecoveredEvidenceReferences(predecessor CompactState, evidence CompactRecoveredEvidence) error
func compactTerminalConsumptionPath(base, root, target string) string
func prepareCompactTerminalConsumption(base, root string, record CompactRecord) error
func gitObjectFormat(ctx context.Context, repo string) (string, error)
func isGeneratedCandidatePath(logicalPath string) bool
```

**Additionally used by `rt_t8_contract_test.go`** (46 more):
`candidateDeclineDigestDomain`, `compactApprovedAcknowledgementTokenBytes`,
`compactResultReopenAuthorizationSchema`, `compactTerminalConsumptionSchema`,
`maxFrozenCandidateManifestBytes`, `ErrCandidateDeclineCorrupt`, the types
`AcknowledgedBoundary` (field `Tree`), `compactTargetRelation`,
`frozenCandidatePathObjectIDs` (field `oldObjectID`),
`ReviewAuthorityBurnStateError` (fields `LineageID`, `Version`, `State`,
`Required`, and `Error`), `ReviewAuthorityBurnIncompleteError` fields
`LineageID`, `Residue`, `Cause` and `Error`/`Unwrap`, the plan fields
`LineageID`, `Revision`, `TargetIdentity`, the record fields `LineageID`,
`PreviousRevision`, `CompactResultReopenRequest.ReopenedAt`,
`FrozenCandidateContext.pathObjectIDs`, the inspector fields `frozen`,
`isolation`, `attributesFile`, `closed`, `inspectionCache`,
`(CandidateDeclineAuthorization).validate`, and:

```go
func buildCompactResultReopenPlan(repository string, record CompactRecord, request CompactResultReopenRequest) (CompactResultReopenPlan, error)
func canonicalReopenQuarantineLenses(state CompactState, lenses []string) ([]string, error)
func compactProviderLensMatches(provided, expected string) bool
func compactRecoveredEvidenceScopeMatches(predecessor, successor CompactState) bool
func compactResultReopenStateEligible(state CompactState) bool
func compactTargetConsumedAtRoot(base, root, target string) (bool, error)
func compactTerminalRepository(root string) string
func newCompactApprovedAcknowledgementToken() (string, error)
func renamePartnersFromManifest(pairs map[string]renamePairInfo, manifest []ChangedPathManifestEntry) map[string]string
func validateChangedPathManifestEntry(entry ChangedPathManifestEntry) error
func validateCompactResultReopenRequest(request CompactResultReopenRequest, apply bool) error
```

Every other name declared in the unit (`replayCompactResultReopen`,
`compactRecoveredEvidenceReferenceMatchesAdmittedRoleResult`,
`compactTerminalConsumption`, `approvedCompactAcknowledgementForRecord`,
`burnApprovedCompactAuthorityLocked`, `removeExactCompactBurnPath`,
`acknowledgedBoundaryCommit`, `legacyGitObjectFormat`,
`isolatedImmutableTreeGitWithAttributesFile`, the inspector fields
`renamePartners`, `inspectionMu`, `cleanup`'s owner semantics) is internal
and may be restructured, subject to 6.5.

### 6.2 Identifiers the unit uses from the rest of the package (246)

Do not redefine these. Grouped by declaring file:

- `transaction.go`: `State`, `StateApproved`, `StateEscalated`,
  `StateReviewing`, `LensResult` (fields), `LensRisk`, `LensResilience`,
  `LensReadability`, `LensReliability`, `ValidationCheck.Passed`,
  `equalStrings`, `stringIndex`, `validateCompactSnapshot`.
- `compact.go`: `CompactState` and the fields named in section 4,
  `CompactRole` and its three constants, `CompactAdmittedRoleResult`
  fields, `CompactCorrectionAttempt` fields, `CompactRecoveredEvidence`,
  `CompactRecoveredEvidenceReference`, `CompactRecoveredEvidenceSchema`,
  `CompactRecoveryProvenance.Evidence`, `CompactResultReopen` (all fields),
  `CompactUnachievableLensAttempt` (all fields), `StateValidating`,
  `StateCorrectionRequired`, `cloneCompactAdmittedRoleResults`,
  `cloneCompactStateInitialAtomicStart`, `reopenCompactAdmittedRoleResults`,
  `setCompactStateExit`, `(CompactState).ActiveAdmittedLensResult`,
  `(CompactState).Validate`.
- `compact_store.go`: `CompactRecord` (`Revision`, `State`), `CompactStore`
  (`Dir`, `lineageID`, `lockPath`, `TracePath`, `TraceOutcome`),
  `CompactTraceOutcome`, `CompactAuthoritativeStore`,
  `compactStartTargetKindsCompatible`, `makeCompactRecord`,
  `sameRecoveryProjection`, `acquireReadMaintenance`,
  `loadCompactRecordLocked`, `LoadContext`, `ReplaceContext`, `StatePath`.
- `compact_reviewer_capture.go`: `compactAdmittedReviewerResult` (`Admission`, `Result`).
- `artifact_admission.go`: `AdmitArtifact`, `ArtifactAdmissionRequest` and
  fields, `ArtifactAdmissionCompleted`, `ArtifactAdmission` fields
  `Decision`, `CanonicalSHA256`, `ResultHash`, `CandidateCausalFindingIDs`,
  `compactProviderReviewerResult` and fields.
- `artifact_subject.go`: `ArtifactSubject` (`Lens`).
- `store.go`: `ErrConcurrentUpdate`, `reviewAuthorityRoot`,
  `reviewAuthorityRootIn`, `snapshotsEqual`, `validateLineageID`, `writeAtomic`.
- `store_lock.go`: `AuthorityLockTimeoutError` (`Timeout`), `storeLock`,
  `maintenanceLockTimeout`, `acquireLocalStoreLock`, `acquireStoreLock`,
  `(*MaintenanceLock).Release`, `(*storeLock).release`.
- `store_reset.go`: `storeResetAcquireLease`, `storeResetLockTimeout`, `storeResetRemoveTree`.
- `compact_batch_reconcile_journal.go`: `ensureNoPreparedCompactBatchReconciliation`.
- `compact_revision_conflict.go`: `CompactRevisionConflictError` (`LineageID`, `Expected`, `Current`).
- `receipt.go`: `validSHA256`. `rar_authority_repository.go`: `decodeStrictRARJSON`.
- `status_phase_timings.go`: `StartStatusPhase`, `StatusPhasePredecessorConsumptionAncestry`.
- `target_status.go`: `selectorlessCommittedBaseDiffAncestor` (`commit`, `tree`), `selectorlessCommittedBaseDiffAncestors`.
- `targeted_validation_request.go`: `TargetedValidationRequest` (fields
  named in 4.4), `targetedValidationRequestForCorrection`.
- `prepr.go`: `BaseAdvanceCompatibility` (`OriginalMergeBaseTree`,
  `NewBaseTree`, `MergedResultTree`, `DeliveredPathsDigest`), its `valid()`.
- `repository_locator.go`: `RepositoryIdentity` (`GitCommonDir`,
  `RepositoryRoot`), `reviewRepositoryIdentityRecord` (`GitDir`,
  `GitCommonDir`, `RepositoryRoot`), `openRepositoryIdentityLeaseAtRoot`,
  `reviewRepositoryIdentity`, `(*RepositoryIdentityLease).Identity`, `.Validate`.
- `snapshot.go`: `Snapshot` (fields), `SnapshotBuilder` (`Repo`,
  `changedPaths`, `repositoryRoot`, `resolveTree`, `ValidateEvidence`),
  `TargetBaseDiff`, `TargetBaseWorkspaceOverlay`,
  `GeneratedPathInterpretationSummaryV1`, `GitCommandError` (`ExitCode`),
  `rawDiffModes` (fields), `canonicalPaths`, `digestPaths`,
  `IdentityForComponents`, `isGeneratedGoldenPath`, `parseRawDiffModes`,
  `pathsAreSubset`, `runGit`, `runGitLimited`, `validRawGitMode`.
- `risk.go`: `RiskLow`, `RiskAssessment.Level`, `renamePairInfo`
  (`partner`), `frozenRenamePairs`, `(SnapshotBuilder).AssessSnapshotRisk`,
  `(SnapshotBuilder).ChangedLines`.

### 6.3 File names

Keep the nine names: `.refusal-ratchet-baseline.txt` and
`.deadcode-baseline.txt` key entries by file path, the guard-population
marker is found by file, and the partition plan names them.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT8…`), and the helper names listed
there. In this unit's area the existing tests declare
`accountingRecoveryReferenceFixture`, `cloneCompactRecoveredEvidence`,
`newUnachievableLensFixtureState`, `approvedCompactBurnFixture`,
`approvedCompactAcknowledgementFixture`, `acknowledgedPredecessorFixture`,
`buildCommittedRange`, `commitSnapshotFile`, `requirePassivePredecessor`,
`writeFrozenCandidateHostileGitConfig`, `renamedManifestFixture`,
`preparedCandidateSnapshot`, `gitSnapshotInput`, `manifestPaths`,
`frozenCandidatePathDiff`, `frozenCandidateGitDiff`,
`installShowObjectFormatRejectingGitShim`,
`resetGitObjectFormatCapabilityCache`, `frozenCandidatePorcelainGitDiff`;
the T8 contract test adds the type `contractT8Reader`. Non-test code must
not declare any of them.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): exactly four entries,
  all in `candidate_decline.go`: `CandidateDeclineAuthorization.validate`,
  `candidateDeclineDigest`, `canonicalCandidateDeclinePayload`,
  `parseCandidateDeclineAuthorization`. They must keep those names (or the
  baseline is updated in the same change); no other function of the unit may
  become unreachable from `cmd/lsh`.
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today (each
  needs a site with exactly this literal in this file):
  - `compact_recovered_evidence.go`: `accounting-only recovery evidence is
    not repository-derived`, `escalated correction is not proven to be an
    accounting-only failure`, `recovered evidence does not exactly bind the
    accounting-only predecessor`, `recovered evidence is not eligible for
    this predecessor and successor`, `recovered evidence targeted validation
    request is stale`;
  - `compact_result_reopen.go`: `review reopen-results requires lineage,
    exact revision, target identity, reason, and actor`, `review
    reopen-results requires the exact maintainer authorization binding
    emitted by --prepare (schema %s)`, `review reopen-results requires the
    exact maintainer authorization emitted by --prepare`;
  - `frozen_candidate_context.go`: `frozen candidate changed-path manifest
    is missing`, `frozen candidate changed-path manifest is not canonical`,
    `immutable raw tree diff does not exactly match snapshot paths`,
    `immutable snapshot path %q is missing from raw tree diff`, the five
    `invalid … frozen candidate manifest entry for %q` texts (plain, added,
    deleted, modified, type-changed), `unsupported Git object format %q`
    (two sites), `unsupported frozen candidate status %q for %q`.

  By-design markers today (`// refusal:by-design <shape>: <reason>` at the
  end of the line, unless noted "line above"):
  - `compact_result_reopen.go`, world-action: `no longer matches the
    selected canonical role results`, `requires at least one
    --quarantine-lens`, `--quarantine-lens %q does not name one unique
    selected lens`, the three audit texts, `requires an uncorrected
    validating or correction-required authority on the exact frozen target`,
    `selected lens is not admitted in the active capture batch`;
  - `compact_recovered_evidence.go`, world-action: every other refusal (16
    sites: predecessor invalid, does not reference every…, stale/unordered…,
    exactly one validator, the seven shape texts, validator reference stale,
    retain exactly once, preserve the exact…, one entry per reference, does
    not resolve…);
  - `compact_unachievable_lens.go`, world-action: the two nil-context texts
    and the two argument texts; the five binding/slot texts carry no marker
    because they name `lsh review status --cwd <repo> --contract
    lsh.review-integration/v2 --next-transition`;
  - `compact_terminal_consumption.go`: world-action on the target-identity
    refusal; human-authority on `invalid terminal consumption evidence` and
    the binding refusal;
  - `compact_burn.go`: world-action on the commit refusal and on `owned burn
    path remains after deletion`; operator-knowledge on
    `ErrApprovedAcknowledgementAuthorityAbsent` (its `var` line), the
    canonical-binding, malformed-token, target and token-mismatch texts;
    human-authority on `approved compact authority has no valid pending
    acknowledgement`;
  - `candidate_decline.go`, world-action, line above: the three `validate`
    texts built with `errors.New`, the non-canonical parse text, and
    `ErrCandidateDeclineCorrupt` (the marker is the last comment line above
    the `var`);
  - `frozen_candidate_context.go`, operator-knowledge: the five `Inspect`
    refusals.

  `ReviewAuthorityBurnStateError.Error` and `ReviewAuthorityBurnIncompleteError.Error`
  return `Sprintf` results (not static strings), and every `%w` message is
  outside the ratchet.
- **Named continuations** (`internal/cli/review_named_continuation_test.go`
  parses every string literal of the package): the unit names `lsh review
  status --cwd <repo> --contract lsh.review-integration/v2
  --next-transition`; keep those flags valid for that verb.
- **Guard population** (`internal/cli/guard_population_test.go`): the line
  directly above the `return confirm(AcknowledgedBoundary{…})` that ends
  `acknowledgedBoundaryCommit` must stay `// guard:population
  acknowledged-passive-delta too-loose: <reason>` (adjacent to the
  `return`, family name unique).
- **Retired-name scans** (`review_candidate_decline_downgrade_test.go`,
  `review_pre_pr_composition_deletion_test.go`): no production file may
  call `RecordCandidateDecline` or `ResolveCandidateDeclineForGate`;
  `candidate_decline.go` must not reintroduce a writer or a gate resolver.
- **Restricted temporary directories**
  (`internal/cli/review_restricted_process_temp_test.go`) recognizes the
  `.lsh-frozen-git-` prefix; keep it.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| standard library | `bytes`, `context`, `crypto/rand`, `crypto/sha256`, `crypto/subtle`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io`, `io/fs`, `maps`, `os`, `path/filepath`, `reflect`, `slices`, `strconv`, `strings`, `sync`, `time` |

## 8. Tests

Existing tests around the unit: `compact_result_reopen_test.go`,
`compact_active_authority_test.go`, `compact_recovered_evidence_test.go`,
`compact_target_relation_test.go`, `compact_unachievable_lens_test.go`,
`compact_terminal_consumption_test.go`, `compact_burn_test.go`,
`compact_atomic_start_test.go`, `candidate_decline_parser_test.go`,
`acknowledged_predecessor_test.go`, `frozen_candidate_context_test.go`,
`frozen_candidate_binary_patch_test.go`, `risk_test.go`,
`target_status_test.go`, the T7 and T4 contract tests, and in
`internal/cli` the reopen-results, capture-unachievable, inspect-candidate,
last-event closure, boundary advancement, stop-hook terminal and R3/R7/R8
contract tests.

Added: `internal/reviewtransaction/rt_t8_contract_test.go` (24 tests,
`TestContractT8…`). It pins every constant, schema id, sentinel text and the
random-reader default; the reopen authorization string byte for byte (and its
empty form); the reopen JSON shapes and reference mapping; every
request-validation, quarantine-selection and audit refusal in order;
eligibility per state field; the alias table; plan refusals with the
`ErrConcurrentUpdate` text; a real reopen showing the record revision (not
the capture phase) as the binding, the authorization equal to the function
of the worktree root, the wrong-authorization text, the audit entry (trimmed
fields, UTC time), the phase advance and the replay (current revision,
another timestamp still replays); every recovered-evidence shape refusal;
the accounting-only predicates, scope match, ineligible derivation and edge;
the rebuild binding to the capture phase, reference refusals, import result
and successor checks; the path-set table and relation edge cases; the
unachievable argument refusals, the capture-phase binding (record revision
refused), trimmed storage, the untrimmed-detail replay oddity, record
revision moving while the phase stays, and withdrawal; the terminal
repository digest, path and file literals, the exact payload and mode, and
every reader branch (size boundary, symlink, directory, each binding field,
unknown fields, live lineage, lookup error); token validity, deterministic
generation and both entropy failures, pending projection, commit refusals
before entropy; the burn error texts; acknowledgement refusal order, the
absent sentinel with its lock-file side effects, the revision conflict and
state error; the burn layout with injected removal failures, the published
fact, the effect-marker order and the replay sentinel; the decline digest
literal and pre-image, every validate and parse refusal; the boundary early
returns, fields, stale tree, non-passive and empty deltas; every manifest
entry and manifest refusal, lockfile names and rename partners; every
inspector argument refusal, object-ID bounds and copy isolation; the exact
Git argument vectors, environment, isolated directory layout, cache copies
and cleanup; and the strict re-admission of a stored lens envelope.

### Not pinned by a test

- Lock-loop timeouts of the unachievable operations, the maintenance-lease
  failure of acknowledgement, the prepared-batch refusal, and `writeAtomic`
  or `makeCompactRecord` failures in the unachievable writes.
- `ErrApprovedAcknowledgementAuthorityAbsent` versus `load compact
  authority: %w` when a nested `ErrNotExist` occurs with the state file
  present.
- A successful `deriveCompactRecoveredEvidence` end to end and the full
  `validateCompactRecoveredEvidenceEdge` success path (covered by the
  recovery tests in `compact_store_test.go` and `target_status_test.go`).
- `reopen-results no longer matches the selected canonical role results`
  (needs a race between plan and apply inside one call).
- The sha256 object-format config branch, `legacyGitObjectFormat` on a
  sha256 repository, and an unsupported format value.
- The `patch` operation with a rename partner (covered by
  `frozen_candidate_context_test.go`) and `RenamePairingDegraded`.
- The boundary walk with several acknowledged intermediate slices, the
  window bound, and the lease revalidation failing.
- `TraceOutcome` population (covered by CLI trace tests).

## 9. Defects and oddities (pinned as-is)

1. **Two revisions, two rules**: reopen and acknowledgement bind the record
   revision; unachievable declarations bind the capture-phase revision, and
   a record revision is refused there.
2. **Unachievable writes bypass `ReplaceContext`**: no CAS on the record
   revision, no successor validation, no operation name, no trace.
3. **Replay compares the untrimmed detail** against the trimmed stored one,
   so a request with padded detail is refused as "a different
   declaration" right after it was recorded; a padded reason replays.
4. **Withdrawal matches the first attempt by subject hash only**, whatever
   its order or lens.
5. **Reopen replay is checked before the revision**: an old request replays
   after later writes and reports the current revision and state.
6. **The authorization separator is ambiguous**: fields joined with `:`
   contain `sha256:` themselves, and the order is printed even for
   refuters (`0`).
7. **`compactProviderLensMatches` accepts an unknown alias when the
   expected lens is empty.**
8. **Scope match compares projections raw** while the target relation
   normalizes empty to workspace.
9. **`deriveCompactRecoveredEvidence` ignores its store argument** and
   drops the cause of a repository-evidence failure.
10. **An acknowledgement refusal after argument checks creates
    `<base>/v2/LOCK` and `REVIEW-MAINTENANCE.lock`.**
11. **The consumption fact is published before the burn**: a failed burn
    leaves it on disk (inert until the lineage directory disappears), and a
    removed effect marker is not restored.
12. **The terminal fact has no trailing LF** and accepts unknown JSON
    fields and padding up to 4096 bytes.
13. **An empty delta after the boundary reports `Passive` false**, so
    `AcknowledgedPassivePredecessor` is false even though nothing new
    changed (the exact consumed target check elsewhere suppresses it).
14. **`ErrCandidateDeclineCorrupt` is never returned**, and the decline
    parser has no production caller (deadcode baseline).
15. **`IsDependencyLockCandidatePath` uses `filepath.Base`**, so a trailing
    slash (`go.sum/`) still matches.
16. **The object-format cache is process-wide** and only ever set to
    "unsupported".
17. **`Close` marks the inspector closed before cleanup**, so a failed
    cleanup is reported once and never retried.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/guard_population_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_candidate_decline_downgrade_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_pre_pr_composition_deletion_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_restricted_process_temp_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/acknowledged_predecessor_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/candidate_decline_parser_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_active_authority_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_atomic_start_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_burn_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_recovered_evidence_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_result_reopen_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_target_relation_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_terminal_consumption_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_unachievable_lens_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/frozen_candidate_binary_patch_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/frozen_candidate_context_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/target_status_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
