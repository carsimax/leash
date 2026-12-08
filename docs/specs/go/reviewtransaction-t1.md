# Package `internal/reviewtransaction`, unit T1 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`, no build tags):
`compact.go`, `compact_gate.go`, `compact_recovery_binding.go`,
`compact_recovery_commit_walk.go`. The rest of the package is not part of
the unit and must keep compiling against it; section 6 lists what it,
`internal/cli` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan. The
compatibility tests that plan names (in particular
`compact_issue2995_classification_test.go` and
`compact_historical_compat_test.go`) and their fixtures are not touched by
this unit and must keep passing.

## 1. Purpose

The unit is the in-memory compact review state machine: the
`lsh.review-state/v2` document (`CompactState`), its constructor, its
complete semantic validator, the lifecycle transitions between its states,
the derived review view over admitted reviewer values, the stable
capture-phase binding, the immutable atomic START binding, and two small
shared helpers (reviewer finding locations and escalation accounting).

| Part | Where | What it does |
|---|---|---|
| State document | `compact.go` | `CompactState` and every nested record it stores; the two retired-projection placeholders |
| Constructor | `compact.go` | `NewCompactState`; the one-time freezes of the request context and the agent escalation |
| Validator | `compact.go` | `(CompactState).Validate` and its parts: recovery provenance, reopen audit, invalidation evidence round trip, snapshots, budget, admitted values, retry and unachievable ledgers, atomic START binding, lifecycle, correction accounting, acknowledgement token |
| Capture phase | `compact.go` | the record-free capture-phase digest and its advance |
| Review view | `compact.go` | `CompactReviewView`, the active-lens accessor, the ledger hash, the clean-review evidence hash |
| Transitions | `compact.go` | `CompleteReview`, `CloseCleanReviewOnLastEvent`, `Invalidate`, `BeginCorrection`, `CompleteCorrection`, `CompleteCorrectionVerification`, the reopen helper |
| Atomic START | `compact.go` | `CompactAtomicStartBinding`, its validation and the two mismatch reporters |
| Finding location | `compact.go` | `parseFindingLocation` and its typed error |
| Escalation accounting | `compact.go` | `EscalationAccounting` |
| (empty) | `compact_gate.go`, `compact_recovery_binding.go`, `compact_recovery_commit_walk.go` | only the package clause: exactly the 26 bytes `package reviewtransaction` plus one LF |

The three empty files hold no gate evaluation, no recovery binding and no
commit walk. The recovery rules that exist in this unit are the provenance
checks of `Validate` (4.3 step 4) and the recovered-correction check
(4.8). The store-side recovery edge and evidence derivation are in
`compact_store.go` (T2) and `compact_recovered_evidence.go` (T8); the
first-parent commit walk to the acknowledged boundary is
`acknowledged_predecessor.go` (T8, its section 4.11). The empty files must
stay: `compact_gate.go` is listed by `gate_write_guard_test.go` (it must
never call `acquireStoreLock`, `writeAtomic` or `os.Remove`) and its path,
like `compact.go`'s, is an authority path in the risk classifier tables
(`risk.go`, `risk_test.go`, `risk_gated_test.go`, the T4 contract test).

No function of the unit reads or writes a file or runs a process. The only
place a stored record revision is computed is the invalidation-evidence
check (4.5), which calls `makeCompactRecord` (T2) on an in-memory twin.

## 2. Common rules

| Name | Rule |
|---|---|
| SHA identity | `validSHA256` (T6): `sha256:` + 64 hex digits, lowercase only |
| Git tree | `validGitTree` (T6): 40 or 64 lowercase hex digits, not all zeros |
| lineage ID | `validateLineageID` (T12): refusal text `lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes` |
| plain digest | `"sha256:" + lowercase hex(SHA-256(bytes))`, no domain |
| domain digest | `"sha256:" + lowercase hex(SHA-256(<domain> ‖ 0x00 ‖ <bytes>))` |
| record revision | `CompactRecord.Revision` (T2): domain digest with domain `lsh.review-state/v2` over `json.Marshal(state)`. Changes on every write; it is the compare-and-swap token of the store |
| capture-phase revision | `CompactState.CapturePhaseRevision` ("Pn"): domain digest with domain `lsh.review-capture-phase/v1` over a record-free pre-image (3.4). Changes only when a transition derives it again |
| pristine reviewing | `compactPristineReviewing(s)`: state `reviewing`, current snapshot equal to the initial one (`snapshotsEqual`, T12), and all of these empty or zero: admitted values, fix finding IDs, proposed and actual lines, `FixDeltaHash == EmptyFixDeltaHash`, both checks nil, evidence hash, invalidation reason, validator attempts, unachievable attempts, correction attempts, cumulative lines |
| canonical paths | `canonicalPaths` (T3): sorted, unique, normalized logical paths |

The two revisions must never be confused; 4.0 says which one each
operation reads and writes. All JSON uses `encoding/json` defaults (fields
in declaration order, HTML escaping on, nil slices as `null`, `time.Time`
as RFC 3339 with nanoseconds).

## 3. Formats

### 3.1 Constants and sentinels

```go
const CompactStateSchema = "lsh.review-state/v2"
const NativeLowRiskVerificationDomain = "lsh.native-low-risk-verification/v1" // declared, unused
const CompactRecoveredEvidenceSchema = "lsh.review-recovered-evidence/v1"
const (
	StateCorrectionRequired             State = "correction_required"
	StateValidating                     State = "validating"
	MaxCompactCorrectionAttempts              = 1
	historicalCompactCorrectionAttempts       = 3
)
const CorrectionBudgetPolicyFloorTwo = "floor_two"
type CompactRole string
const (
	CompactRoleLens              CompactRole = "lens"
	CompactRoleRefuter           CompactRole = "refuter"
	CompactRoleTargetedValidator CompactRole = "targeted_validator"
)
const compactTargetedValidatorAttemptInconclusive = "inconclusive"
const maxCompactTargetedValidatorAttempts = 3
const AgentEscalationReasonMax = 500
const LensSelectionReasonMax = 500
type RecoveryDisposition string
const (
	RecoveryScopeChanged RecoveryDisposition = "scope_changed"
	RecoveryInvalidated  RecoveryDisposition = "invalidated"
	RecoveryEscalated    RecoveryDisposition = "escalated"
)
const (
	CompactEscalationCauseBudgetExceeded             = "budget_exceeded"
	CompactEscalationCauseOriginalCriteriaFailed     = "original_criteria_failed"
	CompactEscalationCauseCorrectionRegressionFailed = "correction_regression_failed"
)
type FindingLocationErrorReason string
const (
	FindingLocationExpectedPathAndLine  FindingLocationErrorReason = "expected_path_and_line"
	FindingLocationLineNotInteger       FindingLocationErrorReason = "line_suffix_not_integer"
	FindingLocationLineNotPositive      FindingLocationErrorReason = "line_must_be_positive"
	FindingLocationLineOverflowsInteger FindingLocationErrorReason = "line_overflows_integer"
	FindingLocationRangeNotAscending    FindingLocationErrorReason = "range_must_be_ascending"
	FindingLocationPathNotRelative      FindingLocationErrorReason = "path_must_be_repository_relative"
	FindingLocationPathNotCanonical     FindingLocationErrorReason = "path_must_be_canonical"
)
```

`StateReviewing`, `StateApproved`, `StateEscalated` and `StateInvalidated`
are declared in `transaction.go` (T6). The full state set of a compact
authority is therefore: `reviewing`, `invalidated`, `correction_required`,
`validating`, `approved`, `escalated`; any other value fails validation
with `invalid compact review state %q`.

Package-level error values (each `errors.New`, compared by identity or by
text elsewhere):

| Name | Text |
|---|---|
| `ErrCompactCorrectionConsumed` | `ordinary compact correction already consumed` |
| `ErrCompactTargetedValidatorAttemptsExhausted` | `targeted validator exhausted its three inconclusive attempts` (returned by T7) |
| `ErrInvalidFindingLocation` | `invalid reviewer finding location; correct it to repository/path:<positive-line> or repository/path:<positive-start>-<positive-end> before running lsh review capture-result again` |
| `errCompactSnapshotIdentityMismatch` | `compact snapshot identity does not match its metadata` |
| `errCompactRetiredAdmittedLensView` | `post-review compact state requires every selected admitted lens result` |
| `errCompactRetiredFixFindingView` | `compact fix finding IDs must match the admitted review view` |
| `errCompactRetiredApprovedEvidence` | `approved clean compact state requires admitted review evidence` |
| `errCompactRetiredReopenAudit` | `reviewer result reopen audit record is incomplete` |
| `errCompactRetiredRecoveryDisposition` | `compact recovery disposition is invalid` |

The five `errCompactRetired…` values must keep these exact texts: the
forensic historical classifier in `compact_store.go` (T2) compares
`Validate` error texts against `.Error()` of these values to tolerate
records written by prior-schema releases (issue 2995). They are declared
as `var` values with inline literals (not a string constant) so the
refusal ratchet still sees each literal.

Error types (pointer receivers; texts are `fmt.Sprintf` results):

| Type | Fields | `Error()` |
|---|---|---|
| `CompactFrozenPolicyUnavailableError` | `LineageID`, `PolicyHash string` | `compact lineage %q has policy hash %q but no frozen policy content; start a new review authority before targeted validation` |
| `CompactFrozenPolicyIntegrityError` | `LineageID`, `PolicyHash string` | `compact lineage %q frozen policy content does not match policy hash %q` |
| `CompactSemanticStateError` | `LineageID string`, `State State`, `Problem string`, `OutdatedIdentity bool`, `PriorSchemaPredecessorLineageID string` | `compact lineage %q semantic state %q is invalid: %s` (lineage, state, problem) |
| `CorrectionBudgetExceededError` | `Actual`, `Remaining int` | `actual correction is %d changed lines, exceeding the remaining budget of %d` |
| `FindingLocationError` | `Location string`, `Reason FindingLocationErrorReason` | `<ErrInvalidFindingLocation text>: <reason>`; `Unwrap()` returns `ErrInvalidFindingLocation` |

Only T2's record parser constructs `CompactSemanticStateError` (with the
`Validate` error text as `Problem`). `compactLineageQuarantinable(err)`
returns `(semantic, true)` when `errors.As` finds a
`*CompactSemanticStateError` anywhere in the chain, else `(nil, false)`.
`IsCorrectionBudgetExceeded(err)` is `errors.As` for
`*CorrectionBudgetExceededError`.

### 3.2 `CompactState` — the `lsh.review-state/v2` document

Field order below is the JSON order and is on-disk contract: the record
revision is a digest over these exact bytes, so any change of order, tag,
`omitempty` or encoding changes every revision and breaks released
records. "omit" means `omitempty`.

| # | Go field | Type | JSON key | omit | Notes |
|---|---|---|---|---|---|
| 1 | `Schema` | `string` | `schema` | | always `lsh.review-state/v2` |
| 2 | `LineageID` | `string` | `lineage_id` | | |
| 3 | `Generation` | `int` | `generation` | | ≥ 1 |
| 4 | `State` | `State` | `state` | | one of the six states |
| 5 | `InitialSnapshot` | `Snapshot` | `initial_snapshot` | | frozen review target (T3 shape) |
| 6 | `CurrentSnapshot` | `Snapshot` | `current_snapshot` | | moves only by correction |
| 7 | `GenesisPaths` | `[]string` | `genesis_paths` | | equals initial paths |
| 8 | `CorrectionAddedPaths` | `[]string` | `correction_added_paths` | omit | |
| 9 | `PolicyHash` | `string` | `policy_hash` | | |
| 10 | `FrozenPolicyContent` | `*string` | `frozen_policy_content` | omit | non-nil empty string = empty policy; nil = historical |
| 11 | `RequestContextHash` | `string` | `request_context_hash` | omit | |
| 12 | `FrozenRequestContext` | `*string` | `frozen_request_context` | omit | present exactly when the hash is |
| 13 | `RiskLevel` | `RiskLevel` | `risk_level` | | `low`, `medium`, `high` |
| 14 | `SelectedLenses` | `[]string` | `selected_lenses` | | |
| 15 | `OriginalChangedLines` | `int` | `original_changed_lines` | | |
| 16 | `CorrectionBudget` | `int` | `correction_budget` | | |
| 17 | `CorrectionBudgetPolicy` | `string` | `correction_budget_policy` | omit | `floor_two` or absent (historical) |
| 18 | `AgentEscalation` | `*CompactAgentEscalation` | `agent_escalation` | omit | |
| 19 | `LensSelectionReason` | `string` | `lens_selection_reason` | omit | |
| 20 | `HistoricalLensResults` | `*compactHistoricalEmptyArray` | `lens_results` | omit | retired, decode-only |
| 21 | `HistoricalFindings` | `*compactHistoricalEmptyArray` | `findings` | omit | retired |
| 22 | `HistoricalClassifications` | `*compactHistoricalEmptyObject` | `classifications` | omit | retired |
| 23 | `HistoricalOutcomes` | `*compactHistoricalEmptyObject` | `outcomes` | omit | retired |
| 24 | `FixFindingIDs` | `[]string` | `fix_finding_ids` | | must be non-nil |
| 25 | `HistoricalFollowUps` | `*compactHistoricalEmptyArray` | `follow_ups` | omit | retired |
| 26 | `ProposedCorrectionLines` | `*int` | `proposed_correction_lines` | omit | |
| 27 | `ActualCorrectionLines` | `*int` | `actual_correction_lines` | omit | |
| 28 | `FixDeltaHash` | `string` | `fix_delta_hash` | | `EmptyFixDeltaHash` until corrected |
| 29 | `OriginalCriteria` | `*ValidationCheck` | `original_criteria` | omit | |
| 30 | `CorrectionRegression` | `*ValidationCheck` | `correction_regression` | omit | |
| 31 | `EvidenceHash` | `string` | `evidence_hash` | omit | |
| 32 | `InvalidationReason` | `string` | `invalidation_reason` | omit | |
| 33 | `InvalidationEvidence` | `*CompactInvalidationEvidence` | `invalidation_evidence` | omit | no writer in the repository |
| 34 | `Recovery` | `*CompactRecoveryProvenance` | `recovery` | omit | |
| 35 | `CorrectionAttempts` | `[]CompactCorrectionAttempt` | `correction_attempts` | omit | |
| 36 | `CumulativeCorrectionLines` | `int` | `cumulative_correction_lines` | omit | |
| 37 | `ResultReopens` | `[]CompactResultReopen` | `result_reopens` | omit | |
| 38 | `ReviewerContextLevel` | `ReviewerContextLevel` | `reviewer_context_level` | omit | |
| 39 | `CapturePhaseRevision` | `string` | `capture_phase_revision` | omit | Pn |
| 40 | `CapturePhaseEpoch` | `int` | `capture_phase_epoch` | omit | |
| 41 | `AdmittedRoleResults` | `[]CompactAdmittedRoleResult` | `admitted_role_results` | omit | |
| 42 | `TargetedValidatorAttempts` | `[]CompactTargetedValidatorAttempt` | `targeted_validator_attempts` | omit | |
| 43 | `UnachievableLensAttempts` | `[]CompactUnachievableLensAttempt` | `unachievable_lens_attempts` | omit | |
| 44 | `ApprovedAckToken` | `string` | `approved_ack_token` | omit | |
| 45 | `InitialAtomicStart` | `*CompactAtomicStartBinding` | `initial_atomic_start` | omit | |
| 46 | `RuntimeAgent` | `string` | `runtime_agent` | omit | |

A fresh state from `NewCompactState` (low risk, no lenses, 3 original
lines, policy text `policy\n`) marshals exactly as (tests pin it;
`<S>` is the snapshot JSON, `<P>` the policy digest, `<E>`
`EmptyFixDeltaHash`, `<P0>` the capture phase):

```json
{"schema":"lsh.review-state/v2","lineage_id":"contract-t1","generation":1,"state":"reviewing","initial_snapshot":<S>,"current_snapshot":<S>,"genesis_paths":["internal/a.go"],"policy_hash":"<P>","frozen_policy_content":"policy\n","risk_level":"low","selected_lenses":[],"original_changed_lines":3,"correction_budget":2,"correction_budget_policy":"floor_two","fix_finding_ids":[],"fix_delta_hash":"<E>","capture_phase_revision":"<P0>"}
```

Note that a fresh state has `admitted_role_results` set to an empty
non-nil slice, which `omitempty` drops.

**Retired projections.** `compactHistoricalEmptyArray` and
`compactHistoricalEmptyObject` are structs with one unexported field
`raw json.RawMessage`. They exist only so that a released record that
still carries an empty `lens_results`, `findings`, `follow_ups`
(array) or `classifications`, `outcomes` (object) keeps its exact bytes,
and therefore its revision, for the outdated-identity proof.

- `UnmarshalJSON` (pointer receiver): decode into `[]json.RawMessage`
  (array) or `map[string]json.RawMessage` (object); on a decode error or a
  non-zero length return `errors.New("json: unknown field \"lens_results\"")`
  (array; used for all three array fields) or
  `errors.New("json: unknown field \"classifications\"")` (object; used for
  both object fields). Otherwise store a copy of the input bytes verbatim
  (white space included).
- `MarshalJSON` (value receiver): the stored bytes, or `[]` / `{}` when
  nothing is stored.
- A direct `null` decodes to an empty value, passes, and is kept as raw
  `null`; inside `CompactState` a JSON `null` leaves the pointer nil
  without calling `UnmarshalJSON`.
- The non-empty refusal makes the strict decoder in T2 fail so the record
  takes the read-only historical path; never make it succeed.

### 3.3 Nested records

JSON keys in declaration order; "omit" as above.

```go
type CompactAdmittedRoleResult struct {
	Role                 CompactRole     `json:"role"`
	Lens                 string          `json:"lens,omitempty"`
	SelectedOrder        int             `json:"selected_order,omitempty"`
	TargetIdentity       string          `json:"target_identity"`
	CapturePhaseRevision string          `json:"capture_phase_revision"`
	RequestHash          string          `json:"request_hash,omitempty"`
	ArtifactDigest       string          `json:"artifact_digest"`
	ResultHash           string          `json:"result_hash,omitempty"`
	Value                json.RawMessage `json:"value"`
}
type CompactTargetedValidatorAttempt struct {
	CapturePhaseRevision string `json:"capture_phase_revision"`
	TargetIdentity       string `json:"target_identity"`
	RequestHash          string `json:"request_hash"`
	AttemptDigest        string `json:"attempt_digest"`
	Outcome              string `json:"outcome"`
}
type CompactUnachievableLensAttempt struct {
	CapturePhaseRevision string `json:"capture_phase_revision"`
	TargetIdentity       string `json:"target_identity"`
	Lens                 string `json:"lens"`
	SelectedOrder        int    `json:"selected_order"`
	SubjectHash          string `json:"subject_hash"`
	Reason               string `json:"reason"`
	Detail               string `json:"detail,omitempty"`
}
type CompactAtomicStartBinding struct {
	LineageID              string    `json:"lineage_id"`
	WorktreeIdentity       string    `json:"worktree_identity"`
	TargetIdentity         string    `json:"target_identity"`
	Selector               Target    `json:"selector"`
	PolicyHash             string    `json:"policy_hash"`
	RequestContextHash     string    `json:"request_context_hash,omitempty"`
	Tier                   RiskLevel `json:"tier"`
	SelectedLenses         []string  `json:"selected_lenses"`
	OriginalChangedLines   int       `json:"original_changed_lines"`
	CorrectionBudget       int       `json:"correction_budget"`
	CorrectionBudgetPolicy string    `json:"correction_budget_policy"`
	AgentEscalation        *CompactAgentEscalation `json:"agent_escalation,omitempty"`
	LensSelectionReason    string    `json:"lens_selection_reason,omitempty"`
}
type CompactAgentEscalation struct {
	Item   int    `json:"item"`
	Reason string `json:"reason"`
}
type CompactResultReopen struct {
	PreviousRevision        string                         `json:"previous_revision"`
	TargetIdentity          string                         `json:"target_identity"`
	SelectedLens            string                         `json:"selected_lens,omitempty"`   // historical singular
	QuarantineLenses        []string                       `json:"quarantine_lenses,omitempty"`
	Removed                 []CompactResultReopenReference `json:"removed"`
	Reason                  string                         `json:"reason"`
	Actor                   string                         `json:"actor"`
	ReopenedAt              time.Time                      `json:"reopened_at"`
	MaintainerAuthorization string                         `json:"maintainer_authorization"`
}
type CompactCorrectionAttempt struct {
	Snapshot                      Snapshot        `json:"snapshot"`
	ProposedLines                 int             `json:"proposed_lines"`
	ActualLines                   int             `json:"actual_lines"`
	FixDeltaHash                  string          `json:"fix_delta_hash"`
	OriginalCriteria              ValidationCheck `json:"original_criteria"`
	CorrectionRegression          ValidationCheck `json:"correction_regression"`
	TargetedValidationRequestHash string          `json:"targeted_validation_request_hash,omitempty"`
	CorrectionTargetIdentity      string          `json:"correction_target_identity,omitempty"`
}
type CompactInvalidationEvidence struct {
	Gate    GateKind    `json:"gate"`
	Reason  string      `json:"reason"`
	Context GateContext `json:"context"`
}
type CompactRecoveryProvenance struct {
	PredecessorLineageID       string                    `json:"predecessor_lineage_id"`
	PredecessorRevision        string                    `json:"predecessor_revision"`
	Disposition                RecoveryDisposition       `json:"disposition"`
	Reason                     string                    `json:"reason"`
	Actor                      string                    `json:"actor"`
	RecoveredAt                time.Time                 `json:"recovered_at"`
	MaintainerAuthorization    string                    `json:"maintainer_authorization,omitempty"`
	ConsumedCorrectionAttempts int                       `json:"consumed_correction_attempts,omitempty"`
	ConsumedCorrectionLines    int                       `json:"consumed_correction_lines,omitempty"`
	Evidence                   *CompactRecoveredEvidence `json:"evidence,omitempty"`
}
type CompactRecoveredEvidence struct {
	Schema                    string                              `json:"schema"`
	Relation                  string                              `json:"relation"`
	PathRelation              string                              `json:"path_relation"`
	PredecessorTargetIdentity string                              `json:"predecessor_target_identity"`
	NativeCorrectionLines     int                                 `json:"native_correction_lines"`
	AdmittedRoleReferences    []CompactRecoveredEvidenceReference `json:"admitted_role_references"`
}
type CompactRecoveredEvidenceReference struct {
	Role                 CompactRole `json:"role"`
	Lens                 string      `json:"lens,omitempty"`
	SelectedOrder        int         `json:"selected_order,omitempty"`
	TargetIdentity       string      `json:"target_identity"`
	CapturePhaseRevision string      `json:"capture_phase_revision"`
	RequestHash          string      `json:"request_hash,omitempty"`
	ArtifactDigest       string      `json:"artifact_digest"`
}
```

`CompactResultReopenReference` (stored in `CompactResultReopen.Removed`) is
declared in `compact_result_reopen.go` (T8). Non-persisted types:

```go
type CompactReviewInput struct {
	LensResults     []LensResult
	Classifications []FindingEvidence
	RefuterOutcomes []EvidenceResult
}
type CompactReviewView struct {
	LensResults              []LensResult
	Findings                 []Finding
	Classifications          map[string]FindingEvidence
	Outcomes                 map[string]EvidenceOutcome
	FixFindingIDs            []string
	FollowUps                []FollowUp
	RefuterOutcomes          []EvidenceResult
	TargetedValidatorOutcome string
}
type CompactEscalationAccounting struct {
	Cause     string
	Spent     int
	Remaining int
	Total     int
}
type findingLocation struct {
	Path      string
	StartLine int
	EndLine   int
}
```

Pinned JSON of zero values (tests): admitted role result
`{"role":"","target_identity":"","capture_phase_revision":"","artifact_digest":"","value":null}`;
validator attempt
`{"capture_phase_revision":"","target_identity":"","request_hash":"","attempt_digest":"","outcome":""}`;
unachievable attempt
`{"capture_phase_revision":"","target_identity":"","lens":"","selected_order":0,"subject_hash":"","reason":""}`;
reopen audit
`{"previous_revision":"","target_identity":"","removed":null,"reason":"","actor":"","reopened_at":"0001-01-01T00:00:00Z","maintainer_authorization":""}`;
recovery provenance
`{"predecessor_lineage_id":"","predecessor_revision":"","disposition":"","reason":"","actor":"","recovered_at":"0001-01-01T00:00:00Z"}`;
recovered evidence
`{"schema":"","relation":"","path_relation":"","predecessor_target_identity":"","native_correction_lines":0,"admitted_role_references":null}`;
reference `{"role":"","target_identity":"","capture_phase_revision":"","artifact_digest":""}`;
escalation `{"item":2,"reason":"r"}`. The atomic START binding zero value
has `"selected_lenses":null` and the empty `Target` JSON as `selector`.

### 3.4 Digests

**Capture phase (Pn).** `deriveCompactCapturePhaseRevision(state)`
marshals this anonymous struct with `json.Marshal` and returns the domain
digest with domain `lsh.review-capture-phase/v1` (that is, SHA-256 over
the ASCII bytes `lsh.review-capture-phase/v1`, one `0x00` byte, then the
JSON). Members in this exact order:

| Key | omit | Value |
|---|---|---|
| `schema` | | `state.Schema` |
| `lineage_id` | | `state.LineageID` |
| `generation` | | `state.Generation` |
| `target_identity` | | `InitialSnapshot.Identity` |
| `base_tree` | | `InitialSnapshot.BaseTree` |
| `candidate_tree` | | `InitialSnapshot.CandidateTree` |
| `paths_digest` | | `InitialSnapshot.PathsDigest` |
| `policy_hash` | | `PolicyHash` |
| `request_context_hash` | omit | `RequestContextHash` |
| `risk_level` | | `RiskLevel` |
| `selected_lenses` | | copy made with `append([]string(nil), …)` |
| `genesis_paths` | | copy, same way |
| `correction_budget` | | `CorrectionBudget` |
| `correction_budget_policy` | | `CorrectionBudgetPolicy` (not omitted) |
| `worktree_identity` | omit | `InitialAtomicStart.WorktreeIdentity` when the binding is present, else empty |
| `phase_state` | | `State` |
| `phase_epoch` | | `CapturePhaseEpoch` |
| `current_target` | | `CurrentSnapshot.Identity` |
| `fix_finding_ids` | | copy, same way |
| `proposed_correction_lines` | omit | `ProposedCorrectionLines` (pointer) |
| `admitted_digests` | | `compactCapturePhaseAdmittedDigests(state)` |
| `agent_escalation` | omit | `AgentEscalation` |
| `lens_selection_reason` | omit | `LensSelectionReason` |

Copies made with `append([]string(nil), x...)` are nil when `x` is empty,
so an empty `selected_lenses`, `genesis_paths` or `fix_finding_ids`
marshals as `null` in the pre-image (tests pin it). The pre-image never
contains a record revision or an admitted value: Pn must not move when
sibling captures merge values.

`compactCapturePhaseAdmittedDigests(state)`: in state `reviewing` an
empty non-nil list (`[]`); otherwise, in record order, `role + ":" +
ArtifactDigest` for every admitted value for which
`compactAdmittedRoleResultCanSatisfyActiveCapture` (T8) is true (it is
false only for accounting-only values bound by recovered evidence).

A test pins a historical literal: the fully literal state of
`requestContextFixtureState` (`compact_test.go`) has Pn
`sha256:7babf1e1f708df1ce284c46b299fdac42c7df03a7ef2639b6a3fbabb7debd56f`.

`(*CompactState).advanceCapturePhase()`: `CapturePhaseEpoch++`, then
`CapturePhaseRevision = derive(*state)` from the whole current state;
returns the marshal error (never happens).

**Other digests owned by the unit.**

| Function | Rule |
|---|---|
| `compactPreservedPayloadDigest(payload)` | plain digest of `payload` (empty input gives `sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`) |
| `compactPolicyContentHash(content)` | plain digest of the string bytes; used for both the policy and the request context |
| admitted artifact digest | `ArtifactDigest` of an admitted value must equal `compactPreservedPayloadDigest(canonical value ‖ "\n")`, where the canonical value is `canonicalCompactRoleValue(Value)` (T7: `json.Compact`, non-empty) |
| `compactReviewEvidenceHash(view)` | domain digest with domain `lsh.review-recovered-evidence/v1/review` over `json.Marshal` of `{"lens_results","findings","classifications","outcomes","fix_finding_ids","follow_ups"}` (those six keys in that order, from the view; marshal errors ignored). For an empty view the JSON is `{"lens_results":[],"findings":[],"classifications":{},"outcomes":{},"fix_finding_ids":[],"follow_ups":[]}` |
| `(CompactState).LedgerHash()` | `EmptyFixDeltaHash` when the view fails, has no findings, or `CanonicalLedger` fails; else plain digest of `CanonicalLedger(view.Findings)` (T6) |

## 4. Behavior

### 4.0 Revisions read and written, per operation

No operation of the unit writes a record. "Pn" is
`CapturePhaseRevision`, "E" is `CapturePhaseEpoch`.

| Operation | Reads | Effect on Pn / E |
|---|---|---|
| `NewCompactState` | — | Pn = derive at E = 0 |
| `FreezeRequestContext`, `FreezeAgentEscalation` | — | Pn = derive at the current E (E unchanged) |
| `CompleteReview` → `correction_required` | — | E+1, Pn re-derived after the state and fix IDs are set |
| `CompleteReview` → `validating` or `escalated` | — | unchanged |
| `CloseCleanReviewOnLastEvent`, `Invalidate`, `CompleteCorrection`, `CompleteCorrectionVerification` | — | unchanged |
| `BeginCorrection` | — | E+1, Pn re-derived after the forecast is set |
| `reopenCompactAdmittedRoleResults` | — | state set to `reviewing`, then E+1 and Pn re-derived |
| `Validate` | record revision only in the invalidation-evidence branch: `Context.StoreRevision` must equal `makeCompactRecord(approved twin).Revision`; Pn checked only for syntax | none |
| validator attempts, unachievable attempts, targeted-validator admitted value | must carry the **current** Pn | none |
| admitted lens and refuter values | must carry a **known** lens phase: Pn re-derived for each epoch 0..E as a pristine reviewing phase (4.10) | none |

The store (T2) computes the record revision and runs `Validate` on every
load and successor; callers in T7, T8, T10 and `internal/cli` bind
captures to Pn and writes to the record revision.

### 4.1 `NewCompactState(start Start) (CompactState, error)`

Refusals in this order (each returns the zero state):

1. `start.Mode != ModeOrdinaryBounded` → `compact reviews require ordinary_bounded mode`.
2. `start.OriginalChangedLines == nil` → `compact reviews require repository-derived original changed lines`.
3. `validateLineageID(start.LineageID)` error, raw.
4. `start.Generation < 1` → `generation must be positive`.
5. `validateCompactSnapshot(start.Snapshot)` error (T6), raw.
6. `!validSHA256(start.PolicyHash)` → `policy_hash must be a lowercase SHA-256 identity`.
7. `start.PolicyContent != nil` and its plain digest differs from the
   policy hash → `frozen policy content does not match policy_hash`. A
   matching content is copied and stored as `FrozenPolicyContent`; nil
   stays nil.
8. Lenses: `validateSelectedLenses(mode, risk, lenses)` (T6). If
   `start.LensSelectionReason != ""`: `ValidateLensSelectionReason` error
   is returned raw, then the lens result is **replaced** by
   `validateAgentSelectedLenses(risk, lenses)` (T6) and the first error is
   discarded. Then a remaining lens error is returned raw.
9. `CompactCorrectionBudget(*OriginalChangedLines)` error (T4: `original
   changed lines cannot be negative`), raw.

Built state: schema, lineage, generation, state `reviewing`, both
snapshots = `start.Snapshot`, `GenesisPaths` a copy of the snapshot paths,
policy hash and frozen policy, risk, the validated lens list (a fresh
non-nil slice), original lines, the floor-two budget with
`CorrectionBudgetPolicy = "floor_two"`, `AdmittedRoleResults` and
`FixFindingIDs` empty non-nil, `FixDeltaHash = EmptyFixDeltaHash`,
`RuntimeAgent`, `LensSelectionReason`; then Pn derived at epoch 0. It
returns `(state, state.Validate())`: on a validation failure the built
state is returned **together with** the error (for example a snapshot
whose identity does not match its metadata).

`CompactExpectedBudget(lines, policy)`: policy `floor_two` →
`CompactCorrectionBudget(lines)`; empty → `CorrectionBudget(lines)` (T4,
historical: half rounded up, capped); anything else → `compact correction
budget policy is unrecognized` (by-design marker on the line above the
`return`). Examples: floor_two 0→0, 1→2, 3→2, 7→4; empty 1→1, 3→2.

### 4.2 Small validators

- `(CompactAgentEscalation).Validate()`: item outside 1..6, a reason that is
  blank after trimming, or longer than 500 bytes → `compact agent
  escalation requires an item from 1 to 6 and a non-empty bounded reason`.
- `ValidateLensSelectionReason(reason)`: blank after trimming or longer
  than 500 bytes → `compact lens selection requires a non-empty bounded
  reason`.
- `equalCompactAgentEscalation(a, b)`: both nil equal; one nil unequal;
  else value equality.

### 4.3 `(CompactState).Validate() error`

Checks run in this order; the first failure is returned.

1. `Schema != "lsh.review-state/v2"` → `unsupported compact review state schema`.
2. `validateLineageID` error, raw.
3. `Generation < 1` → `compact review state requires a positive generation`.
4. Recovery provenance, when `Recovery != nil`:
   1. Predecessor lineage invalid or equal to this lineage, predecessor
      revision not a SHA identity, reason or actor blank after trimming, or
      zero `RecoveredAt` → `compact recovery provenance is incomplete or
      invalid`.
   2. Disposition `scope_changed` or `invalidated` pass; `escalated` needs
      a non-blank maintainer authorization → `escalated recovery requires
      maintainer authorization`; any other value →
      `errCompactRetiredRecoveryDisposition`.
   3. `Evidence != nil` with a disposition other than `escalated` → `only
      escalated recovery may carry predecessor evidence`.
   4. Consumed attempts outside 0..1, consumed lines outside
      0..`CorrectionBudget`, or zero attempts with non-zero lines →
      `compact recovery correction accounting is invalid`.
   5. Consumed attempts > 0 with a disposition other than `scope_changed`
      → `only scope-changed recovery may preserve consumed correction
      accounting`.
5. `validateCompactResultReopens` (4.9).
6. State not `invalidated` with `InvalidationEvidence != nil` → `only an
   invalidated compact state may contain invalidation evidence`.
7. State `invalidated`, a non-blank reason and evidence present: the
   evidence round trip (4.5). It ends `Validate` (success or refusal); no
   later step runs.
8. `validateCompactSnapshot(InitialSnapshot)` → wrapped `initial snapshot:
   %w`; same for the current snapshot with `current snapshot: %w`.
9. `validateCompactSnapshotMetadata` on the initial, then the current
   snapshot, wrapped the same way:
   - paths not canonical, or `PathsDigest != digestPaths(paths)` →
     `compact snapshot paths and digest are inconsistent`;
   - intended-untracked paths not canonical → `compact snapshot
     intended-untracked paths are not canonical`;
   - ledger IDs not equal to `canonicalStrings(ids, "ledger id")` →
     `compact snapshot ledger IDs are not canonical`;
   - `Identity` differs from `snapshotIdentityForProjection(kind,
     projection, base, candidate, pathsDigest, proof, intended, ledgerIDs)`
     (T3) → `errCompactSnapshotIdentityMismatch` (T2 uses the text to mark
     records frozen under a retired identity formula as outdated).
10. Current projection differs from the initial one → `compact current
    snapshot must retain the initial projection`.
11. Current base tree differs from the initial one while the current kind
    is not `fix-diff` → `compact current snapshot must retain the original
    base or be a fix diff`.
12. Genesis paths not canonical, or not equal to the initial snapshot paths
    → `compact genesis paths must exactly match the canonical initial
    scope`.
13. `validateCompactCorrectionAddedPaths(state)` (T4), raw; then the
    candidate scope `compactCorrectionCandidateScope(state)` (T4), raw;
    then `pathsAreSubset(current paths, scope)` (T3), raw.
14. Policy hash or fix-delta hash not a SHA identity → `compact policy and
    fix delta hashes must be lowercase SHA-256 identities`.
15. Frozen policy present and its digest differs → `compact frozen policy
    content does not match policy_hash`.
16. Request context: hash empty xor content nil, or content digest differs
    → `compact frozen request context does not match
    request_context_hash`.
17. Non-empty lens selection reason fails 4.2, raw.
18. Agent escalation present: its `Validate` error raw; risk not `high` →
    `compact agent escalation requires a high-risk authority`.
19. Lenses: `validateSelectedLenses(ordinary_bounded, risk, lenses)`, or
    with a selection reason `validateAgentSelectedLenses(risk, lenses)`;
    an error or a result not equal to the stored list → `compact selected
    lenses are invalid`.
20. `CompactExpectedBudget(OriginalChangedLines, policy)` error raw; a
    budget different from it → `compact correction budget does not match
    original changed lines`, unless the recovery preserved consumed
    attempts (`Recovery.ConsumedCorrectionAttempts > 0`), which keeps the
    predecessor's budget.
21. A non-empty Pn that is not a SHA identity → `compact capture phase
    revision is invalid`. An empty Pn is accepted (historical). Pn is
    never re-derived here.
22. Negative epoch → `compact capture phase epoch is invalid`.
23. `validateCompactAdmittedRoleResults` (4.6).
24. `validateCompactTargetedValidatorAttempts` (4.7).
25. `validateCompactUnachievableLensAttempts` (4.7).
26. Initial atomic START binding present: its `Validate` error wrapped as
    `compact initial atomic START binding: %w`; then
    `mismatchState(state)` non-empty → `compact initial atomic START
    binding does not match state at <field>` (4.13).
27. `FixFindingIDs == nil` → `compact fix finding IDs must be explicit`.
28. `CompactReviewView()` error, raw (4.10).
29. `validateCompactReviewLifecycle(state, view)` (4.4).
30. `validateCompactPostLifecycleState(state)`:
    1. Forecast present and ≤ 0 → `compact correction forecast must be positive`.
    2. Forecast above the budget unless the state is `escalated` with no
       actual lines → `only a terminally escalated compact state may retain
       an over-budget forecast`.
    3. Actual lines negative, or above the budget outside `escalated` →
       `compact actual correction lines must be within the frozen budget`.
    4. `validateCompactCorrection` (4.8).
    5. A token outside `approved` → `compact acknowledgement token requires
       approved authority state`.
    6. In `approved`, a non-empty token that fails
       `validCompactAcknowledgementToken` (T8) → `approved compact
       acknowledgement token is malformed`.

`validateCompactPostLifecycleState` is a separate function because T2's
forensic classifier calls it directly when a tolerated retired seam
stopped `Validate` at step 29; `Validate` must call exactly this function
so the two stay in step.

### 4.4 Lifecycle per state (`validateCompactReviewLifecycle`)

First, fix finding IDs not equal to `canonicalStrings(ids, "fix finding
id")` → `compact fix finding IDs must be canonical`. "Complete review"
means: the view has one lens result per selected lens (else
`errCompactRetiredAdmittedLensView`) and the view's fix IDs equal the
stored ones (else `errCompactRetiredFixFindingView`).

| State | Requirement | Refusal |
|---|---|---|
| `reviewing` | no fix IDs, no forecast, no actual lines, no evidence hash | `reviewing compact state contains post-review data` |
| `reviewing` | no invalidation reason | `reviewing compact state cannot contain an invalidation reason` |
| `invalidated` | non-blank reason, and the state with `reviewing` and no reason is pristine | `invalidated compact state must retain only a pristine reviewing authority and reason` |
| `correction_required` | complete review, at least one fix ID, no evidence hash | `correction-required compact state is incomplete` |
| `validating` | unless recovered evidence is present: complete review and no evidence hash | `validating compact state is incomplete` |
| `approved` | complete review | the retired error raw |
| `approved`, no correction attempts | `EvidenceHash == compactReviewEvidenceHash(view)` | `errCompactRetiredApprovedEvidence` |
| `approved`, with attempts | evidence hash empty or a SHA identity | `approved corrected compact state has invalid historical verification evidence` |
| `escalated` | complete review | the retired error raw |
| other | — | `invalid compact review state %q` |

### 4.5 Invalidation evidence: the stored `GateContext` round trip

Runs only for state `invalidated` with a non-blank reason and evidence
present (step 7 of 4.3). No code in the repository writes such evidence;
the CLI only reads it.

1. `payload := json.Marshal(evidence.Context)`; `parsed :=
   ParseGateContext(payload)` (T6; strict decode, unknown fields refused,
   all four optional hashes `store_revision`, `genesis_revision`,
   `chain_identity`, `bundle_digest` must be SHA identities).
2. Refuse with `approved compact invalidation evidence is incomplete or
   invalid` when: marshal or parse fails; `reflect.DeepEqual(parsed,
   evidence.Context)` is false (any value the encoder does not reproduce,
   for example invalid UTF-8, fails here); `evidence.Gate !=
   Context.Gate`; `evidence.Reason != state.InvalidationReason`;
   `Context.LineageID != state.LineageID`; `Context.Generation !=
   state.Generation`.
3. Build the approved twin: a copy with state `approved`, empty reason, no
   evidence. If the twin validates, `makeCompactRecord(twin)` (T2)
   succeeds and `Context.StoreRevision == twinRecord.Revision`, return nil.
4. Otherwise → `approved compact invalidation evidence does not bind its
   predecessor revision`.

So the stored context must name the **record revision** of the exact
approved state it invalidated, and the invalidated state must otherwise be
byte-identical to that approved state.

### 4.6 Admitted role values (`validateCompactAdmittedRoleResults`)

1. `validateCompactRoleResultBounds` (T2): more than six values or a value
   above 4 MiB, raw.
2. For each value in order (role order: lens 0, refuter 1, validator 2):
   1. Unknown role → `compact admitted role result has an unsupported role`.
   2. Role order decreasing, or two lens values whose selected order does
      not strictly increase → `compact admitted role results are not
      canonically ordered`.
   3. Target identity, Pn or artifact digest not a SHA identity →
      `compact admitted role result has an invalid authority binding`.
   4. Non-empty request hash not a SHA identity → `compact admitted role
      result request hash is invalid`; non-empty result hash →
      `compact admitted role result hash is invalid`.
   5. Canonical value fails, or the artifact digest rule (3.4) fails →
      `compact admitted role result value does not match its artifact
      digest`.
   6. Values that are accounting-only (`compactAdmittedRoleResultIsAccountingOnly`,
      T8) skip the remaining checks.
   7. Lens: target must be the initial identity, no request hash, a result
      hash, order inside the selected list with that lens name, order not
      seen before → else `compact admitted lens result does not match a
      unique selected lens`.
   8. Refuter: initial target, no lens, order 0, a request hash → else
      `compact admitted refuter result has an invalid role tuple`.
   9. Validator: no lens, order 0, a request hash → else `compact admitted
      targeted validator result has an invalid role tuple`.
   10. The tuple `role ‖ 0x00 ‖ lens ‖ 0x00 ‖ order ‖ 0x00 ‖ target ‖ 0x00
       ‖ Pn ‖ 0x00 ‖ requestHash` repeated → `compact admitted role result
       repeats its role request tuple`.

`(CompactState).AdmittedRoleResult(role, phase, target, requestHash)`:
the first non-accounting value with exactly that role, phase, target and
request hash; returns a copy of its bytes and true, else `(nil, false)`.
Callers decode and admit the bytes themselves.

### 4.7 Retry and unachievable ledgers

`validateCompactTargetedValidatorAttempts`:
more than three → `compact targeted validator has more than three
attempts`; none → ok; state not `correction_required` or no forecast →
`compact targeted validator attempts require an open correction phase`;
any attempt whose Pn is not the current Pn, whose target, request hash or
attempt digest is not a SHA identity, or whose outcome is not
`inconclusive` → `compact targeted validator attempt is not bound to the
current correction phase`; a repeated attempt digest → `compact targeted
validator attempt digest repeats`.

`validateCompactUnachievableLensAttempts`: none → ok; more entries than
selected lenses → `compact unachievable lens attempts exceed the selected
lens count`; state not `reviewing` → `compact unachievable lens attempts
require an active reviewing phase`; any entry whose Pn is not current,
whose target is not a SHA identity or not the initial identity, whose
subject hash is not a SHA identity, whose order is outside the selected
list, whose lens is empty or not the selected lens at that order, or whose
reason is blank → `compact unachievable lens attempt is not bound to the
current reviewing phase`; a repeated order → `compact unachievable lens
attempt order repeats`.

`setCompactStateExit(state, next)` is the only place any transition in the
package assigns `State`: it sets the state and, when `next` is not
`reviewing`, sets `UnachievableLensAttempts` to nil. Staying in or
entering `reviewing` keeps the list. Every transition below uses it.

### 4.8 Correction accounting (`validateCompactCorrection`)

1. Recovered evidence present → only `validateCompactRecoveredCorrection`
   runs:
   - schema not `lsh.review-recovered-evidence/v1`, relation not
     `changed_scope` (`compactTargetChangedScope`, T8), path relation not
     `same` (`compactPathsSame`, T8), predecessor target not a SHA
     identity, native lines ≤ 0, or no references → `recovered correction
     evidence binding is incomplete`;
   - `validateCompactRecoveredEvidenceReferenceShape(SelectedLenses,
     references)` then `validateCompactRecoveredEvidenceReferencesInSuccessor`
     (both T8), raw;
   - state not `validating`, current ≠ initial snapshot, any correction
     attempt, non-zero cumulative lines, no forecast or no actual lines,
     forecast below the native lines, actual ≠ native lines, no fix IDs,
     or an evidence hash → `recovered correction state does not preserve
     accounting-only evidence`.
2. No attempts and non-zero cumulative lines → `compact cumulative
   correction lines require persisted attempts`.
3. With attempts:
   1. Candidate scope error → `compact correction attempt is outside
      frozen scope`.
   2. Walk the attempts with `base` starting at the initial candidate tree
      and a running sum. An attempt is refused with the same text when its
      proposed lines ≤ 0, actual lines < 0, snapshot kind not `fix-diff`,
      projection differs from the initial, base tree ≠ `base`, ledger IDs
      ≠ the state's fix IDs, paths not inside the scope, snapshot or
      metadata invalid, or fix-delta hash ≠ `FixDeltaHashForSnapshot`.
      Then `validateTargetedValidation` (T6) of its checks, request hash
      and correction target, raw; a non-empty correction target different
      from the attempt's snapshot identity → `compact correction attempt
      targets a different immutable correction`. Then `base` becomes the
      attempt's candidate tree and the sum grows by its actual lines.
   3. Sum ≠ cumulative lines, sum above the budget outside `escalated`, or
      current snapshot ≠ last attempt snapshot while
      `validateCompactCorrectedCandidate(state, last)` fails → `compact
      cumulative correction accounting is invalid`.
      `validateCompactCorrectedCandidate` accepts a current snapshot that
      keeps the initial kind, projection, base tree, intended paths and
      ledger IDs, takes the correction's unborn flag, candidate tree and
      intended proof, and stays inside the scope (its own refusal text,
      `terminal correction authority does not preserve the complete
      reviewed candidate`, is swallowed here).
   4. In `correction_required`: forecast plus cumulative above the budget
      → `compact correction forecast exceeds the remaining budget`; any
      actual lines, either check, or a fix-delta hash other than empty →
      `failed compact correction retained completed attempt state`;
      otherwise ok.
   5. In `escalated` with a forecast that crossed the budget and no actual
      lines → ok.
   6. In `escalated` with at least three attempts (historical) and no
      forecast, actual lines, fix delta, checks or evidence hash → ok.
4. "Corrected" means: current ≠ initial snapshot, or fix delta not empty,
   or actual lines, or either check present.
5. Not corrected: a forecast requires fix IDs and state
   `correction_required` or `escalated` → else `compact correction
   forecast requires pending causal correction`; in `escalated` a forecast
   within the budget → `uncorrected escalated compact forecast must exceed
   the frozen budget`; fix IDs outside those two states → `candidate-causal
   compact findings cannot bypass correction`; otherwise ok.
6. Corrected:
   1. No fix IDs, or state `reviewing` or `correction_required` →
      `completed compact correction requires causal findings and a
      post-correction state`.
   2. No forecast, forecast above the budget, or no actual lines →
      `completed compact correction requires in-budget forecast and actual
      size`.
   3. The correction snapshot is the last attempt's snapshot, or the
      current snapshot without attempts. Kind not `fix-diff`, (without
      attempts) base tree ≠ initial candidate tree, ledger IDs ≠ fix IDs, or
      intended paths ≠ initial → `completed compact correction snapshot is
      not bound to the original candidate and causal findings`.
   4. Fix delta ≠ `FixDeltaHashForSnapshot(correction)` → `compact fix
      delta hash does not match the correction snapshot`.
   5. Either check missing → `completed compact correction requires both
      targeted validation checks`.
   6. With attempts: forecast, actual, fix delta and both checks must equal
      the last attempt's → else `completed compact correction does not
      match its latest attempt`; the last attempt's request hash and
      correction target join the validation record.
   7. `validateTargetedValidation(record, FixDeltaHash)`, raw.
   8. In `validating` or `approved` both checks must have passed → else
      `compact correction checks must both pass before validation or
      approval`.

### 4.9 Reopen audit (`validateCompactResultReopens`)

For each audit entry: lenses := `compactResultReopenAuditQuarantineLenses`
(T8). Previous revision not a SHA identity, target ≠ initial identity, a
lens error, blank reason, actor or maintainer authorization, zero time, or
fewer removed references than lenses → `errCompactRetiredReopenAudit`.
Each of the first `len(lenses)` references must be role `lens`, that lens,
its selected order, SHA-identity target, Pn, artifact digest and result
hash, and target = the audit target → else `reviewer result reopen
selected lens reference is invalid`. Exactly `len(lenses)` references →
ok; more than one extra → `reviewer result reopen audit has an invalid
selected/dependent cardinality`; the one extra must be role `refuter`, no
lens, order 0, SHA-identity target, Pn, artifact digest and request hash,
same target → else `reviewer result reopen refuter reference is invalid`.

### 4.10 Review view (`(CompactState).CompactReviewView()`)

Starts with every list and map empty and non-nil. Skips accounting-only
values (`IsAccountingOnlyAdmittedRoleResult`, T8). Errors built by
`invalidCompactReviewView` are `fmt.Errorf("compact review view: " +
text)`. For each remaining value:

1. Canonical value or any binding (SHA identities, optional hashes, the
   artifact digest rule) fails → `compact review view: role value does not
   match its authority binding`.
2. Unknown role, decreasing role order, or non-increasing lens order →
   `… active roles are not canonically ordered`.
3. Lens: initial target, no request hash, order and lens match the
   selection, a result hash, and Pn a known lens phase
   (`compactAdmittedLensCapturePhaseIsKnown`) → else `… lens tuple does not
   match the active authority`. Decode the stored envelope
   (`decodeCompactAdmittedReviewerValue`, T7): schema
   `lsh.review-admitted-result/v2`, subject lineage, authority revision =
   the value's Pn, target, lens and order equal, empty correction target,
   and `Admission.Validate(subject, result ‖ "\n")` (T7) → else `… lens
   envelope does not bind its active tuple`. Decode the provider result
   strictly; subject hash and lens must match → else `… lens provider value
   does not bind its admitted envelope`. `payloadSHA256(json.Marshal(provider)
   ‖ "\n")` must equal `Admission.CanonicalSHA256` → else `… lens envelope
   canonical digest is invalid`. `canonicalReviewerResult` (T6) must leave
   findings and evidence unchanged and its result hash must equal both the
   admission's and the value's → else `… lens result is not the canonical
   admitted result`. A repeated order → `… lens slot is ambiguous`; a
   candidate-causal ID repeated across lenses → `… candidate-causal finding
   ID is admitted more than once`. Append the result and its findings.
4. Refuter: initial target, no lens, order 0, a request hash, no earlier
   refuter, known lens phase → else `… refuter tuple is ambiguous or
   mismatched`; decode errors wrapped `decode active admitted refuter: %w`.
5. Validator: no lens, order 0, a request hash, none earlier, Pn equal to
   the **current** Pn → else `… targeted-validator tuple is ambiguous or
   mismatched`; decode errors wrapped `decode active admitted targeted
   validator: %w`; its outcome becomes `TargetedValidatorOutcome`.

Then the refuter results: empty finding ID, non-concrete proof, or a
duplicate ID → `… refuter results are malformed or duplicate`. For each
finding in order: a repeated ID → `… admitted lens findings repeat an ID`;
non-severe: candidate-causal → `… admission marks a non-severe finding
candidate-causal`, else outcome `info`; severe: unsupported evidence class
or causal disposition → `… severe finding has unsupported evidence`; a
candidate claim (`introduced`, `behavior_activated`, `worsened`) not named
candidate-causal by the admission is downgraded to `unknown`; a
non-candidate claim named candidate-causal → `… admission candidate-causal
ID contradicts its finding`; proof = proof refs joined by LF, non-concrete
→ `… severe finding has no concrete proof`; classification recorded; then
outcome: insufficient evidence or unknown → `inconclusive`; pre-existing
or base-only → `info` plus a follow-up (`causalFollowUp`, T6);
deterministic without a refuter answer → `corroborated` and fix; otherwise
the refuter answer (missing → `inconclusive`; an outcome other than
corroborated, refuted, inconclusive → `… refuter outcome is unsupported`),
with corroborated and inconclusive added to the fix IDs. Afterwards: a
candidate-causal ID with no finding → `… admission names an unadmitted
finding`; a refuter answer for a finding that is not severe deterministic
or inferential → `… refuter result does not match a severe deterministic or
inferential finding`. Fix IDs are sorted; refuter outcomes are sorted by
finding ID.

`compactAdmittedLensCapturePhaseIsKnown(state, phase)`: for each epoch
0..E, derive Pn of a copy with state `reviewing`, current snapshot = the
initial one, that epoch, empty fix IDs and no forecast; true on the first
match.

`(CompactState).ActiveAdmittedLensResult(order)`: order outside the
selection → zero, false, nil. `Validate` error → wrapped `validate active
admitted lens result: %w`. Among non-accounting lens values on the initial
target with that order and lens: one recorded in a reopen audit (all eight
reference fields equal) → `active admitted lens result was removed by
reopen`; a phase not known, or (in `reviewing` without any reopen audit) a
phase other than the current Pn → `retained admitted lens result lacks
ordered reopen provenance`; a second match → `active admitted lens result
is ambiguous`. Returns a copy of the bytes.

### 4.11 Lifecycle transitions

All are methods on `*CompactState` unless noted. "Validate" means the
method ends with `return state.Validate()`; on that final failure the
receiver **stays mutated**.

| Transition | From | To | Preconditions and refusals, in order |
|---|---|---|---|
| `CompleteReview(input)` | `reviewing` | `escalated`, `correction_required` or `validating` | state ≠ `reviewing` → `cannot complete review from compact state %q`; view error raw; `validateCompactReviewInput` (below) raw. Then fix IDs = a copy of the view's; any `inconclusive` outcome whose ID is not a fix ID → `escalated`; else non-empty fix IDs → `correction_required` and advance Pn; else `validating`. Validate |
| `CloseCleanReviewOnLastEvent()` | `validating` with no fix IDs | `approved` | otherwise → `last review event closure requires a clean validating review`; view error raw; evidence hash = `compactReviewEvidenceHash(view)`. Validate |
| `Invalidate(reason)` | pristine `reviewing` | `invalidated` | trimmed reason empty → `invalidation reason is required`; not pristine → `only a pristine reviewing compact authority may be invalidated`. Stores the trimmed reason. No Validate |
| `BeginCorrection(proposed)` | `correction_required` without a forecast | same | consumed (`CorrectionAttemptConsumed`) → `ErrCompactCorrectionConsumed`; wrong state or a forecast already set → `cannot begin correction from compact state %q`; `proposed ≤ 0` → `compact correction requires a positive changed-line forecast`; `proposed > budget − cumulative` → `*CorrectionBudgetExceededError{Actual: proposed, Remaining: budget − cumulative}`. Sets the forecast, validator attempts to an empty non-nil list, advances Pn. Validate |
| `CompleteCorrection(snapshot, actual, validation)` | `correction_required` with a forecast | `validating` or `escalated` | consumed → sentinel; wrong state or no forecast → `cannot complete correction from compact state %q`; snapshot not `fix-diff`, other projection, base ≠ current candidate tree, or ledger ≠ fix IDs → `compact correction snapshot is not bound to the reviewed candidate, projection, and causal findings`; candidate tree = base tree → `compact correction has an unchanged candidate tree`; `admitCorrectionScope(paths, genesis)` (T4) raw; `actual < 0` or cumulative + actual > budget → `actual correction is %d changed lines, exceeding the frozen budget of %d` (actual, budget); validation ledger ≠ fix IDs, any fix-caused finding, or nil follow-ups → `compact targeted validation must cover the causal finding set without expanding correction scope`; `validateTargetedValidation(validation, fixHash)` raw; request hash not a SHA identity or correction target ≠ snapshot identity → `compact targeted validation does not bind the provider-owned correction request`. Then append the attempt, add the actual lines, current snapshot = snapshot, set fix delta, actual lines, both checks. A failed check → `escalated` (added paths not recorded); both passed → `validating`, validator attempts nil, `CorrectionAddedPaths` = admitted added paths when non-empty. Validate |
| `CompleteCorrectionVerification(snapshot, actual, validation, complete ...Snapshot)` | as above | `approved` or `escalated` | more than one `complete` → `compact correction accepts at most one complete candidate snapshot`. Works on a JSON clone (`cloneCompactStateValue`); errors leave the receiver untouched. Runs `CompleteCorrection` on the clone (error raw). `escalated` → receiver = clone, nil. Not `validating` → `compact correction checks and budget must pass before targeted validation acceptance` (unreachable). Optional complete snapshot becomes the current snapshot; state `approved`; clone `Validate` error raw; receiver = clone |
| `FreezeRequestContext(content)` | any | same | hash or content already present → `compact request context is already frozen`; empty content → `compact request context must not be empty`. Stores the digest and a copy; re-derives Pn without advancing E. No Validate |
| `FreezeAgentEscalation(escalation)` | any | same | already present → `compact agent escalation is already frozen`; its `Validate` error raw; risk ≠ `high` → `compact agent escalation requires a high-risk authority`. Stores it; re-derives Pn. No Validate |
| `reopenCompactAdmittedRoleResults(state, lenses)` (function) | `validating`, `correction_required` | `reviewing` | 4.12 |

`validateCompactReviewInput(state, input, view)`: lens count ≠ selected
count → `compact review requires all %d selected lens results`; a result
whose lens is not the selected lens at its index → `lens result %d does
not name its selected lens` (1-based); `CanonicalCompactLensResult` error
wrapped `lens result %d: %w`; canonical results ≠ view lens results
(`reflect.DeepEqual`) → `compact review input does not match admitted lens
results`; a classification unknown to the view or repeated → `compact
review input has an unknown or duplicate classification for %q`; a
non-empty severity that differs → `compact review input classification
severity does not match %q` (an empty severity is filled from the view);
classifications ≠ view → `compact review input does not match admitted
classifications`; a refuter result with an empty ID or non-concrete proof
→ `refuter result %q is invalid`; sorted refuter results ≠ view →
`compact review input does not match admitted refuter outcomes`. The input
never adds anything the admitted values do not already say; inspection
completeness is not re-scanned from evidence text.

Helpers: `(CompactState).CorrectionAttemptConsumed()` is true when the
attempt count plus `Recovery.ConsumedCorrectionAttempts` is at least
`MaxCompactCorrectionAttempts` (1). `(CompactState).FrozenPolicyForTargetedValidation()`:
nil content → `*CompactFrozenPolicyUnavailableError`; digest mismatch →
`*CompactFrozenPolicyIntegrityError`; else the content (an empty string is
valid).

### 4.12 Reopen (`reopenCompactAdmittedRoleResults(state, quarantineLenses)`)

Pure; returns `(next, removed, error)`.

1. State not `validating` or `correction_required` → `review reopen-results
   requires an uncorrected authority and selected lens`.
2. Each lens must be in the selection and not repeated → else `review
   reopen-results requires a canonical selected lens set`; none → `review
   reopen-results requires a selected lens`.
3. For each selected order: `ActiveAdmittedLensResult(order)` must succeed,
   be found, be on the initial target and not already reopened → else
   `review reopen-results selected lens is not admitted in the active
   capture batch`; two lenses with different Pn → `review reopen-results
   selected lenses have ambiguous active capture history`.
4. Walk the values: remove each lens value equal to its selected entry
   (target, Pn, lens, artifact digest, result hash; active; not reopened)
   and the one refuter on the initial target at the selected Pn (active,
   not reopened); a second such refuter → `review reopen-results has more
   than one dependent refuter`. Removed copies keep their tuple but have
   `Value` nil.
5. `next` = clone (binding and values copied), state `reviewing`, the
   remaining values, empty fix IDs, no forecast, actual lines or checks,
   empty fix delta, no evidence hash, validator attempts empty non-nil;
   advance Pn; `Validate`. Errors raw.

The audit entry itself is appended by T8.

### 4.13 Atomic START binding

`(CompactAtomicStartBinding).Validate()`, in order: lineage (raw);
worktree identity not a SHA identity → `compact atomic START requires a
canonical worktree identity`; target → `… requires a canonical target
identity`; policy → `… requires a canonical policy hash`; a non-empty
request hash not a SHA identity → `compact atomic START request context
hash must be canonical`; escalation `Validate` raw; non-empty selection
reason (4.2) raw; selector canonicalization (below) raw; selector not equal
to its canonical form → `compact atomic START selector must be canonical`;
tier not low, medium or high → `compact atomic START tier must be a native
risk classification`; a lens padded, unsupported or repeated → `compact
atomic START selected lenses must be canonical and unique`; negative lines
or budget → `compact atomic START changed lines and correction budget
cannot be negative`; budget policy rejected by `CompactExpectedBudget` →
`compact atomic START correction budget policy is unsupported`.

`canonicalCompactAtomicStartSelector(t)`: kind must be one of
`current-changes`, `base-diff`, `base-workspace-overlay`, `exact-revision`,
`fix-diff` → else `unsupported compact atomic START target kind %q`; then
`CanonicalTarget` (T3, which turns an empty projection into `workspace`),
`canonicalProjection` (T3, which turns `workspace` back into empty),
`canonicalPaths` of the intended paths and `canonicalStrings(ids, "ledger
id")` (errors raw); a base ref or revision padded or containing NUL →
`compact atomic START selector values must be canonical`. Selector
equality compares kind, projection, base ref, revision and the two lists
by content (nil equals empty). So a `workspace` projection is refused as
non-canonical and nil lists are accepted.

`compactAtomicStartMismatch(existing, requested)` returns the first
differing field name in this order: `lineage_id`, `worktree_identity`,
`target_identity`, `selector`, `policy_hash`, `request_context_hash`,
`agent_escalation`, `lens_selection_reason`, `tier`, `selected_lenses`,
`original_changed_lines`, `correction_budget`, `correction_budget_policy`,
or empty. `(binding).mismatchState(state)` uses the same order without
`worktree_identity`, compares the target with the initial snapshot
identity and the selector only by kind, projection, intended paths and
ledger IDs (base ref and revision ignored), and compares tier with the
risk level. `equalCompactAtomicStartBinding(a, b)`: both nil equal, one
nil unequal, else no mismatch. `cloneCompactAtomicStartBinding` copies the
three lists and the escalation; `cloneCompactStateInitialAtomicStart`
returns a state copy with a cloned binding and cloned admitted values
(`cloneCompactAdmittedRoleResults`: nil stays nil, each `Value` copied).

### 4.14 Escalation accounting (`(CompactState).EscalationAccounting()`)

Spent = cumulative lines + recovered consumed lines. For an `escalated`
state with no actual lines whose forecast plus cumulative crossed the
budget, spent = cumulative + forecast (the recovered lines are then not
counted). Remaining = budget − spent, clamped at 0. Total = budget. Cause
is empty unless `escalated`; then, first match: spent > budget →
`budget_exceeded`; original criteria present and failed →
`original_criteria_failed`; regression present and failed →
`correction_regression_failed`; else empty.

### 4.15 Finding locations (`parseFindingLocation(location)`)

Every refusal is `*FindingLocationError{Location: input, Reason}`.

1. Split at the **last** `:`; none, at index 0, or at the end →
   `expected_path_and_line`.
2. Suffix starting with `-` and holding exactly one `-` →
   `line_must_be_positive`.
3. More than one `-` → `line_suffix_not_integer`.
4. Start (and end when ranged) must be non-empty ASCII digits only → else
   `line_suffix_not_integer`; parsed as unsigned with bit size
   `strconv.IntSize − 1` → overflow `line_overflows_integer`; zero →
   `line_must_be_positive`. Start > end → `range_must_be_ascending`.
5. Path: a drive prefix (`[A-Za-z]:/`) → `path_must_be_repository_relative`;
   `normalizeLogicalPath` (T4) of the path with every `:` replaced by `/`
   failing, or of the path itself failing or changing it →
   `path_must_be_canonical`.

Examples: `internal/a.go:3` → path, 3–3; `a:b.go:2` → path `a:b.go`;
`a.go:-` → `line_must_be_positive`; `a.go:3-` → `line_suffix_not_integer`;
`a.go:9223372036854775808` → `line_overflows_integer`; `x:/a.go:1` →
`path_must_be_repository_relative`. `findingLocationHasPositiveLines`
is true when both lines are ≥ 1.

### 4.16 Equality and clones

`compactStateEqual(a, b)` normalizes both (nil → empty for the three
snapshot lists of both snapshots, genesis paths, selected lenses, fix IDs,
admitted values, validator attempts, unachievable attempts, reopen audits)
and compares with `reflect.DeepEqual`. `cloneCompactStateValue` is a JSON
round trip (marshal then unmarshal; errors raw).

### 4.17 Failure and cancellation

The unit performs no I/O and takes no context: nothing it does can leave
anything on disk, and there is no cancellation. What a refused call leaves
in memory:

| Operation | Receiver after a refusal |
|---|---|
| `NewCompactState` | returns the built state with the `Validate` error (zero state for earlier refusals) |
| `CompleteReview`, `CloseCleanReviewOnLastEvent`, `BeginCorrection`, `CompleteCorrection` | unchanged for refusals listed before their mutation; mutated when the final `Validate` fails |
| `CompleteCorrectionVerification` | always unchanged on error; replaced by a JSON clone on success or on the escalated outcome |
| `Invalidate`, `FreezeRequestContext`, `FreezeAgentEscalation` | unchanged |
| `reopenCompactAdmittedRoleResults` | input never mutated |

## 5. Package variables

The error values of 3.1. No variable is replaced by tests and none
changes at run time.

## 6. Seam

Lists built mechanically by type-checking the module
(`golang.org/x/tools/go/packages`, every package with its tests) and
recording every identifier declared in a unit file and used from a file
outside the unit (237 before `rt_t1_contract_test.go`, fields and methods
counted individually; 277 after), and the reverse (182). Interface calls
such as `Error()` reached only through `error` are not counted.

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit** (T-names are the other
units; `cli/` is `internal/cli`):

| Identifier | Used in |
|---|---|
| `CompactState` and fields `LineageID`, `Generation`, `State`, `InitialSnapshot`, `CurrentSnapshot`, `GenesisPaths`, `CorrectionAddedPaths`, `PolicyHash`, `FrozenPolicyContent`, `RequestContextHash`, `FrozenRequestContext`, `RiskLevel`, `SelectedLenses`, `OriginalChangedLines`, `CorrectionBudget`, `CorrectionBudgetPolicy`, `AgentEscalation`, `LensSelectionReason`, `FixFindingIDs`, `ProposedCorrectionLines`, `ActualCorrectionLines`, `FixDeltaHash`, `OriginalCriteria`, `CorrectionRegression`, `EvidenceHash`, `InvalidationReason`, `InvalidationEvidence`, `Recovery`, `CorrectionAttempts`, `CumulativeCorrectionLines`, `ResultReopens`, `ReviewerContextLevel`, `CapturePhaseRevision`, `CapturePhaseEpoch`, `AdmittedRoleResults`, `TargetedValidatorAttempts`, `UnachievableLensAttempts`, `ApprovedAckToken`, `InitialAtomicStart`, `RuntimeAgent` | widely: `cli/review_*` (artifact, capture_unachievable, correction_context, correction_plan_capture, facade, facade_exec, facade_new_lineage, inspect_candidate, last_event_closure, lens_context, next_transition, provider, provider_role_capture, provider_roles, request_context, start_contract, start_lineage, stop_hook); T2 `compact_store.go`; T7, T8, T9, T10, T11, T3, T4, T5, T12 files |
| `NewCompactState(start Start) (CompactState, error)` | `cli/review_facade_exec.go`, `review_facade_new_lineage.go` |
| methods `(CompactState).Validate() error`, `CompactReviewView() (CompactReviewView, error)`, `ActiveAdmittedLensResult(order int) (CompactAdmittedRoleResult, bool, error)`, `AdmittedRoleResult(role CompactRole, phase, targetIdentity, requestHash string) (json.RawMessage, bool)`, `CorrectionAttemptConsumed() bool`, `FrozenPolicyForTargetedValidation() (string, error)` | cli and T2–T12 files (see the seam output) |
| methods `(*CompactState).CompleteReview(input CompactReviewInput) error`, `CloseCleanReviewOnLastEvent() error`, `BeginCorrection(proposed int) error`, `CompleteCorrectionVerification(snapshot Snapshot, actual int, validation ScopedValidationResult, complete ...Snapshot) error`, `Invalidate(reason string) error`, `FreezeRequestContext(content string) error`, `FreezeAgentEscalation(escalation CompactAgentEscalation) error` | `cli/review_facade.go`, `review_facade_exec.go`, `review_last_event_closure.go`, `review_provider_roles.go`, `review_correction_plan_capture.go` |
| `CompactStateSchema`, `MaxCompactCorrectionAttempts`, `deriveCompactCapturePhaseRevision(state CompactState) (string, error)`, `compactPristineReviewing(state CompactState) bool`, `compactReviewEvidenceHash(view CompactReviewView) string`, `validateCompactPostLifecycleState(state CompactState) error`, `cloneCompactAtomicStartBinding(binding CompactAtomicStartBinding) CompactAtomicStartBinding`, `compactAtomicStartMismatch(existing, requested CompactAtomicStartBinding) string`, `equalCompactAgentEscalation(left, right *CompactAgentEscalation) bool`, `equalCompactAtomicStartBinding(left, right *CompactAtomicStartBinding) bool`, method `(CompactAtomicStartBinding).mismatchState(state CompactState) string`, the five `errCompactRetired…` values | T2 `compact_store.go` |
| `compactStateEqual(left, right CompactState) bool` | `compact_store.go`, `target_status_projection.go`, `targeted_validation_request.go` |
| `cloneCompactStateInitialAtomicStart(state CompactState) CompactState` | `compact_reviewer_capture.go`, `compact_store.go`, `compact_unachievable_lens.go` |
| `reopenCompactAdmittedRoleResults(state CompactState, quarantineLenses []string) (CompactState, []CompactAdmittedRoleResult, error)` | `compact_result_reopen.go`, `compact_store.go` |
| `setCompactStateExit(state *CompactState, next State)`, `cloneCompactAdmittedRoleResults(values []CompactAdmittedRoleResult) []CompactAdmittedRoleResult`, `CompactRecoveredEvidenceSchema`, types `CompactRecoveredEvidence`, `CompactRecoveredEvidenceReference` (every field), `CompactCorrectionAttempt` (every field) | `compact_recovered_evidence.go` (attempt fields also `compact_store.go`, `compact_reviewer_capture.go`, `cli/review_last_event_closure.go`, `correction_scope.go`) |
| `compactPreservedPayloadDigest(payload []byte) string` | `compact_abandon.go` |
| `validateCompactReviewLifecycle(state CompactState, view CompactReviewView) error` | `correction_plan_request.go` |
| `compactLineageQuarantinable(err error) (*CompactSemanticStateError, bool)` | `status.go` |
| type `CompactSemanticStateError` and every field | `compact_store.go`, `compact_inspect.go`, `target_status_projection.go` |
| `CompactRole`, `CompactRoleLens`, `CompactRoleRefuter`, `CompactRoleTargetedValidator`, type `CompactAdmittedRoleResult` and every field | `cli/review_artifact.go`, `cli/review_provider_roles.go`, `authority_disposition_plan.go`, `compact_abandon.go`, `compact_recovered_evidence.go`, `compact_result_reopen.go`, `compact_reviewer_capture.go`, `compact_store.go`, `target_status.go` |
| types `CompactTargetedValidatorAttempt` (every field), `compactTargetedValidatorAttemptInconclusive`, `maxCompactTargetedValidatorAttempts`, `ErrCompactTargetedValidatorAttemptsExhausted` | `compact_reviewer_capture.go` |
| type `CompactUnachievableLensAttempt` and every field | `compact_unachievable_lens.go`, `cli/review_facade_exec.go`, `cli/review_next_transition.go` |
| types `CompactAtomicStartBinding` (every field), `(CompactAtomicStartBinding).Validate() error` | `cli/review_facade.go`, `review_facade_new_lineage.go`, `review_lens_context.go`; `compact_store.go`, `lineage_occupancy.go` |
| types `CompactAgentEscalation` (`Item`, `Reason`), `AgentEscalationReasonMax`, `LensSelectionReasonMax`, `ValidateLensSelectionReason(reason string) error` | `cli/review_assess.go`, `review_escalation.go`, `review_start_preflight.go` |
| type `CompactRecoveryProvenance` and every field, `RecoveryDisposition` and its three values | `cli/review_facade_exec.go`, `review_next_transition.go`, `review_start_lineage.go`, `review_status_contract.go`; `compact_store.go`, `compact_reconcile.go`, `compact_inspect.go`, `compact_abandon.go`, `status.go`, `target_status.go`, `target_status_projection.go` |
| type `CompactResultReopen` and every field | `compact_result_reopen.go`, `compact_store.go` |
| types `CompactReviewInput` (every field), `CompactReviewView` (all fields except `FollowUps`, `TargetedValidatorOutcome`) | `cli/review_artifact.go`, `review_facade.go`, `review_last_event_closure.go`, `review_provider_roles.go`; `advisory_disposition.go`, `compact_abandon.go`, `compact_reviewer_capture.go`, `compact_store.go`, `correction_plan_request.go`, `targeted_validation_request.go` |
| `StateCorrectionRequired`, `StateValidating` | many `cli/review_*` files and most T-units |
| `ErrCompactCorrectionConsumed` | `compact_store.go`, `targeted_validation_request.go` |
| type `CorrectionBudgetExceededError` (`Actual`, `Remaining`), `IsCorrectionBudgetExceeded(err error) bool` | `snapshot.go`, `target_status.go` |
| type `FindingLocationError` (`Reason`), `findingLocation` (every field), `parseFindingLocation(location string) (findingLocation, error)`, `findingLocationHasPositiveLines(finding findingLocation) bool` | `cli/review_artifact.go`; `artifact_admission.go`, `snapshot.go` |

**Used only by existing tests**: `CompactEscalationCause…` (three),
`CorrectionBudgetPolicyFloorTwo`, `FindingLocationLineNotPositive`, types
`compactHistoricalEmptyArray`, `compactHistoricalEmptyObject` and the five
`Historical…` fields (`compact_issue2995_classification_test.go` builds
them directly), `CompactState.Schema`, `CompactEscalationAccounting` and
its four fields, `CompactReviewView.FollowUps`,
`.TargetedValidatorOutcome`, `FindingLocationError.Location`,
`compactPolicyContentHash(content string) string`,
`(*CompactState).CompleteCorrection(snapshot Snapshot, actual int, validation ScopedValidationResult) error`,
`(CompactState).EscalationAccounting() CompactEscalationAccounting`,
`(CompactState).LedgerHash() string`.

**Additionally used by `rt_t1_contract_test.go`** (40 more): the six
other `FindingLocation…` reasons, `NativeLowRiskVerificationDomain`,
`historicalCompactCorrectionAttempts`, `ErrInvalidFindingLocation`,
`errCompactSnapshotIdentityMismatch`, types
`CompactFrozenPolicyIntegrityError`, `CompactFrozenPolicyUnavailableError`
(fields `LineageID`, `PolicyHash`, method `Error`),
`CompactInvalidationEvidence` (`Gate`, `Reason`, `Context`), the `Error`
methods of `CompactSemanticStateError`, `CorrectionBudgetExceededError`,
`FindingLocationError` and its `Unwrap`, the four methods of the two
retired-projection types, `(CompactAgentEscalation).Validate`, and:

```go
func CompactExpectedBudget(originalChangedLines int, policy string) (int, error)
func cloneCompactStateValue(state CompactState) (CompactState, error)
func compactAdmittedLensCapturePhaseIsKnown(state CompactState, phase string) bool
func compactCapturePhaseAdmittedDigests(state CompactState) []string
func validateCompactAdmittedRoleResults(state CompactState) error
func validateCompactResultReopens(state CompactState) error
func validateCompactTargetedValidatorAttempts(state CompactState) error
func validateCompactUnachievableLensAttempts(state CompactState) error
func (state *CompactState) advanceCapturePhase() error
```

`CompactExpectedBudget` is exported but has no caller outside `compact.go`.
Every other name declared in the unit (`normalizeCompactState`,
`canonicalCompactAtomicStartSelector`, `equalCompactAtomicStartSelector`,
`compactCapturePhaseWorktreeIdentity`, `compactAdmittedRoleResultWasReopened`,
`invalidCompactReviewView`, `validateCompactReviewInput`, `compactReviewViewHasUnresolvedFindings`,
`validateCompactSnapshotMetadata`, `validateCompactCorrection`,
`validateCompactCorrectedCandidate`, `validateCompactRecoveredCorrection`,
`parseFindingLocationLine`) is internal and may be restructured, subject
to 6.5; `rt_t1_contract_test.go` also calls `validateCompactPostLifecycleState`,
`compactLineageQuarantinable`, `compactAtomicStartMismatch`,
`cloneCompactAtomicStartBinding`, `cloneCompactStateInitialAtomicStart`
and `reopenCompactAdmittedRoleResults` listed above.

### 6.2 Identifiers the unit uses from the rest of the package (182)

Do not redefine these. Grouped by declaring file:

- `transaction.go` (T6): `State`, `StateReviewing`, `StateApproved`,
  `StateEscalated`, `StateInvalidated`, `Mode`, `ModeOrdinaryBounded`,
  `Start` (fields `LineageID`, `Mode`, `Generation`, `Snapshot`,
  `PolicyHash`, `PolicyContent`, `RiskLevel`, `SelectedLenses`,
  `LensSelectionReason`, `OriginalChangedLines`, `RuntimeAgent`),
  `Finding` (`ID`, `Severity`, `EvidenceClass`, `CausalDisposition`,
  `ProofRefs`), `FindingEvidence` (all fields), `EvidenceResult`
  (`FindingID`, `Outcome`, `Proof`), `EvidenceOutcome` and `OutcomeInfo`,
  `OutcomeInconclusive`, `OutcomeCorroborated`, `OutcomeRefuted`, the
  `Evidence…` classes, the six `Causal…` dispositions, `FollowUp`,
  `LensResult` (`Lens`, `Findings`, `Evidence`, `ResultHash`),
  `ValidationCheck` (`Passed`), `ScopedValidationResult` (`LedgerIDs`,
  `OriginalCriteria`, `CorrectionRegression`, `FixCausedFindings`,
  `FollowUps`, `TargetedValidationRequestHash`, `CorrectionTargetIdentity`),
  `CanonicalCompactLensResult`, `causalFollowUp`, `equalStrings`,
  `isConcreteEvidence`, `isSevereSeverity`, `isSupportedCausalDisposition`,
  `isSupportedEvidenceClass`, `isSupportedLens`, `stringIndex`,
  `validateAgentSelectedLenses`, `validateCompactSnapshot`,
  `validateSelectedLenses`, `validateTargetedValidation`.
- `receipt.go` (T6): `GateContext` (`Gate`, `LineageID`, `Generation`,
  `StoreRevision`), `GateKind`, `ParseGateContext`, `FixDeltaHashForSnapshot`,
  `EmptyFixDeltaHash`, `validSHA256`. `ledger.go`: `CanonicalLedger`.
  `reviewer_envelope.go`: `canonicalReviewerResult`.
  `reviewer_context_level.go`: `ReviewerContextLevel`.
- `snapshot.go` (T3): `Snapshot` (all identity fields), `Target` (`Kind`,
  `Projection`, `BaseRef`, `Revision`, `IntendedUntracked`, `LedgerIDs`),
  the five `Target…` kinds used by the selector rule, `CanonicalTarget`,
  `canonicalPaths`, `canonicalProjection`, `canonicalStrings`,
  `digestPaths`, `pathsAreSubset`, `snapshotIdentityForProjection`.
- `risk.go` (T4): `RiskLevel`, `RiskLow`, `RiskMedium`, `RiskHigh`,
  `CompactCorrectionBudget`, `CorrectionBudget`, `normalizeLogicalPath`.
  `correction_scope.go` (T4): `admitCorrectionScope`,
  `compactCorrectionCandidateScope`, `validateCompactCorrectionAddedPaths`.
- `store.go` (T12): `snapshotsEqual`, `validateLineageID`.
- `compact_store.go` (T2): `CompactRecord.Revision`, `makeCompactRecord`,
  `validateCompactRoleResultBounds`.
- `compact_reviewer_capture.go` (T7): `canonicalCompactRoleValue`,
  `decodeCompactAdmittedReviewerValue`, `decodeCompactAdmittedRoleValue`,
  `decodeCompactAdmittedRefuterValue`, `decodeCompactAdmittedTargetedValidatorValue`,
  `compactAdmittedReviewerResult` (`Schema`, `Subject`, `Admission`,
  `Result`), `compactAdmittedTargetedValidatorValue.Outcome`.
  `artifact_admission.go` (T7): `ArtifactAdmission` (`CanonicalSHA256`,
  `ResultHash`, `CandidateCausalFindingIDs`, method `Validate`),
  `compactProviderReviewerResult` (`SubjectHash`, `Lens`, `Findings`,
  `Evidence`), `payloadSHA256`. `artifact_subject.go` (T7):
  `ArtifactSubject` (`LineageID`, `AuthorityRevision`, `TargetIdentity`,
  `Lens`, `SelectedOrder`, `SubjectHash`, `CorrectionTargetIdentity`).
- `compact_recovered_evidence.go` (T8): `compactAdmittedRoleResultIsAccountingOnly`,
  `compactAdmittedRoleResultCanSatisfyActiveCapture`,
  `(CompactState).IsAccountingOnlyAdmittedRoleResult`,
  `validateCompactRecoveredEvidenceReferenceShape`,
  `validateCompactRecoveredEvidenceReferencesInSuccessor`.
  `compact_result_reopen.go` (T8): `AdmittedReviewerResultSchema`,
  `CompactResultReopenReference` (every field),
  `compactResultReopenAuditQuarantineLenses`. `compact_target_relation.go`
  (T8): `compactTargetChangedScope`, `compactPathsSame`.
  `compact_burn.go` (T8): `validCompactAcknowledgementToken`.

### 6.3 File names

Keep the four names: `.refusal-ratchet-baseline.txt` keys entries by
`internal/reviewtransaction/compact.go`; `gate_write_guard_test.go` scans
`compact_gate.go` by name; the risk tables name `compact.go` and
`compact_gate.go` as authority paths; the partition plan and
`gate-boundary-matrix.golden` (a reason text) mention them.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT1…`), and the helper names listed
there. Non-test code must not declare any of them. In this unit's area the
tests declare `requestContextFixtureState`, `deref`,
`compactSevereFindingForTest`, `completeAndReloadCompactReviewForTest`
(`compact_test.go`) and the fixtures of `compact_fixture_test.go`
(`startReviewingCompactAuthority`, `startReviewingCompactFixture`,
`newCompactFixtureStateForTarget`, `captureAndCompleteCompactReview`,
`correctionRequiredCompactAuthority`, …); the T1 contract test reuses
`initSnapshotRepo` and `correctionRequiredCompactAuthority`.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): no entry for any unit
  file. No function of the unit may become unreachable from `cmd/lsh`
  (`CompleteCorrection`, `LedgerHash`, `EscalationAccounting` and
  `compactPolicyContentHash` are reachable through other functions even
  though only tests call some of them directly).
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). 74 texts are
  frozen for `compact.go`; each needs a site in `compact.go` with exactly
  this literal (`errors.New` or the `fmt.Errorf` format) and no by-design
  marker:
  - `actual correction is %d changed lines, exceeding the frozen budget of %d`
  - `approved compact invalidation evidence does not bind its predecessor revision`
  - `approved compact invalidation evidence is incomplete or invalid`
  - `candidate-causal compact findings cannot bypass correction`
  - `cannot begin correction from compact state %q`
  - `cannot complete correction from compact state %q`
  - `cannot complete review from compact state %q`
  - `compact actual correction lines must be within the frozen budget`
  - `compact correction attempt is outside frozen scope`
  - `compact correction attempt targets a different immutable correction`
  - `compact correction budget does not match original changed lines`
  - `compact correction checks must both pass before validation or approval`
  - `compact correction forecast exceeds the remaining budget`
  - `compact correction forecast must be positive`
  - `compact correction forecast requires pending causal correction`
  - `compact correction has an unchanged candidate tree`
  - `compact correction requires a positive changed-line forecast`
  - `compact correction snapshot is not bound to the reviewed candidate, projection, and causal findings`
  - `compact cumulative correction accounting is invalid`
  - `compact cumulative correction lines require persisted attempts`
  - `compact current snapshot must retain the initial projection`
  - `compact current snapshot must retain the original base or be a fix diff`
  - `compact fix delta hash does not match the correction snapshot`
  - `compact fix finding IDs must be canonical`
  - `compact fix finding IDs must be explicit`
  - `compact fix finding IDs must match the admitted review view`
  - `compact genesis paths must exactly match the canonical initial scope`
  - `compact policy and fix delta hashes must be lowercase SHA-256 identities`
  - `compact recovery disposition is invalid`
  - `compact recovery provenance is incomplete or invalid`
  - `compact review input classification severity does not match %q`
  - `compact review input does not match admitted classifications`
  - `compact review input does not match admitted lens results`
  - `compact review input does not match admitted refuter outcomes`
  - `compact review input has an unknown or duplicate classification for %q`
  - `compact review requires all %d selected lens results`
  - `compact review state requires a positive generation`
  - `compact reviews require ordinary_bounded mode`
  - `compact reviews require repository-derived original changed lines`
  - `compact selected lenses are invalid`
  - `compact snapshot identity does not match its metadata`
  - `compact snapshot intended-untracked paths are not canonical`
  - `compact snapshot ledger IDs are not canonical`
  - `compact snapshot paths and digest are inconsistent`
  - `compact targeted validation does not bind the provider-owned correction request`
  - `compact targeted validation must cover the causal finding set without expanding correction scope`
  - `completed compact correction does not match its latest attempt`
  - `completed compact correction requires both targeted validation checks`
  - `completed compact correction requires causal findings and a post-correction state`
  - `completed compact correction requires in-budget forecast and actual size`
  - `completed compact correction snapshot is not bound to the original candidate and causal findings`
  - `correction-required compact state is incomplete`
  - `escalated recovery requires maintainer authorization`
  - `failed compact correction retained completed attempt state`
  - `generation must be positive`
  - `invalid compact review state %q`
  - `invalidated compact state must retain only a pristine reviewing authority and reason`
  - `invalidation reason is required`
  - `lens result %d does not name its selected lens`
  - `only a pristine reviewing compact authority may be invalidated`
  - `only a terminally escalated compact state may retain an over-budget forecast`
  - `only an invalidated compact state may contain invalidation evidence`
  - `only escalated recovery may carry predecessor evidence`
  - `ordinary compact correction already consumed`
  - `policy_hash must be a lowercase SHA-256 identity`
  - `post-review compact state requires every selected admitted lens result`
  - `recovered correction evidence binding is incomplete`
  - `refuter result %q is invalid`
  - `reviewing compact state cannot contain an invalidation reason`
  - `reviewing compact state contains post-review data`
  - `uncorrected compact state contains correction output`
  - `uncorrected escalated compact forecast must exceed the frozen budget`
  - `unsupported compact review state schema`
  - `validating compact state is incomplete`

  By-design markers today: 70 sites, each `// refusal:by-design <shape>:
  <reason>` at the end of the refusal line unless noted.
  - world-action, reason "this structural compact-authority invariant
    requires a provider code fix; no operator command can safely repair
    it" (34 sites): `ErrCompactTargetedValidatorAttemptsExhausted` (its
    `var` line), the capture phase revision and epoch texts, the eight
    validator-attempt and unachievable-attempt texts of 4.7, the ten
    admitted-value texts of 4.6, the three `ActiveAdmittedLensResult`
    texts, the six `reopenCompactAdmittedRoleResults` texts, the three
    reopen-audit reference and cardinality texts of 4.9, and `recovered
    correction state does not preserve accounting-only evidence`.
  - world-action, other reasons (32 sites): the two retired-projection
    `json: unknown field` texts, the escalation `Validate` text, the
    eleven atomic START texts (nine in the binding `Validate`, plus the
    kind and the selector-values texts of the selector canonicalization),
    `frozen policy content does not match policy_hash`,
    `compact correction budget policy is unrecognized` (marker on the
    line **above** the `return`), the two recovery accounting texts,
    `compact frozen policy content does not match policy_hash`, the
    request-context mismatch, `compact agent escalation requires a
    high-risk authority` (both sites), the atomic START mismatch format,
    the two acknowledgement-token texts, both `terminal correction
    authority does not preserve the complete reviewed candidate` sites,
    the three other freeze texts (request already frozen, empty request,
    escalation already frozen), the selection-reason text, and `compact
    correction accepts at most one complete candidate snapshot`.
  - human-authority (2): `errCompactRetiredApprovedEvidence` (its `var`
    line) and `approved corrected compact state has invalid historical
    verification evidence`.
  - operator-knowledge (2): `last review event closure requires a clean
    validating review` and `compact correction checks and budget must pass
    before targeted validation acceptance`.

  Texts built by concatenation (`invalidCompactReviewView`), `%w`
  wrappers and the `Sprintf` `Error()` methods are outside the ratchet. Any
  new refusal literal in `compact.go` must either be added to the baseline
  or carry a marker.

  Layout constraint: the ratchet attaches a marker to its own line and to
  the line directly after it (`refusalRatchetMarkerAt` looks at `line` and
  `line-1`). `errCompactRetiredReopenAudit` has no marker and no baseline
  entry; it passes only because its `var` line sits directly under the
  marked `errCompactRetiredApprovedEvidence` line, so that order must be
  kept. Conversely, `ErrInvalidFindingLocation` must not sit directly under
  a marked line.
- **Named continuations** (`internal/cli/review_named_continuation_test.go`
  parses every string literal of the package): `ErrInvalidFindingLocation`
  names `lsh review capture-result`; that verb must stay dispatchable.
- **Gate write guard** (`gate_write_guard_test.go`): `compact_gate.go`
  must not call `acquireStoreLock`, `writeAtomic` or `os.Remove`.
- **Guard population**: no `// guard:population` marker in the unit.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| standard library | `crypto/sha256`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `reflect`, `sort`, `strconv`, `strings`, `time` |

## 8. Tests

Existing tests around the unit: `compact_test.go` (request context and
escalation freezes, the historical Pn literal, refuter verdicts),
`compact_floor_two_budget_test.go`, `compact_escalation_accounting_test.go`,
`compact_causality_test.go`, `compact_active_authority_test.go`,
`compact_ledger_binding_test.go`, `compact_correction_added_path_test.go`,
`compact_atomic_start_test.go`, `compact_semantic_quarantine_test.go`,
`compact_last_event_closure_test.go`, `compact_result_reopen_test.go`,
`compact_recovered_evidence_test.go`, `compact_unachievable_lens_test.go`,
`compact_recovery_disposition_gap_test.go`, `compact_store_test.go`, the
compatibility tests `compact_issue2995_classification_test.go` and
`compact_historical_compat_test.go` (with their `testdata` fixtures; they
exercise the retired errors, the outdated-identity sentinel and the
retired projections through T2), the T6–T8 contract tests, and in
`internal/cli` the facade, last-event closure, correction plan and status
contract tests.

Added: `internal/reviewtransaction/rt_t1_contract_test.go` (24 tests,
`TestContractT1…`). It pins every constant, sentinel and retired-error
text and the error type messages, `Unwrap`, `errors.As` helpers; the
minimal state JSON byte for byte, the record revision pre-image, the
46-key order of a fully populated state and the JSON of every nested
record; the retired projections (zero values, raw-byte preservation, both
refusal texts on every field, the `null` behavior); the Pn pre-image for a
fresh state, for empty lists (`null`) and with every optional member, the
admitted-digest rule, the epoch advance and the known-phase rule; the
plain digests and the clean-review evidence hash; `NewCompactState`
refusal order and built fields; `CompactExpectedBudget`; escalation and
selection-reason bounds; atomic START refusal order, mismatch field order,
state mismatch scope, equality and clones and the two stored-binding
refusals; 55 ordered `Validate` cases on a literal state; every
admitted-value refusal of 4.6 (bounds included) and the first view
refusals (order, lens tuple, lens envelope, refuter decode and repeat,
validator phase); every reopen-audit refusal of 4.9 and its accepted
shapes; the
post-lifecycle tail; the clean path reviewing → validating → approved with
Pn unchanged and `Invalidate`; the stored `GateContext` round trip
(success, wrong store revision, reason, gate, generation, unparsable and
non-round-tripping context); the unachievable and validator ledgers and
`setCompactStateExit`; correction refusals including the budget error
type, the Pn advance of `BeginCorrection` and that refusals leave the
state unchanged; frozen policy and both freezes; the finding-location
table; the empty view, ledger hash, accessors and reopen refusals;
equality and clones; escalation accounting; and the three empty files.

### Not pinned by a test

- The refusals inside `CompactReviewView` after a lens envelope decodes
  (provider, canonical digest, canonical result, ambiguous slot,
  candidate-causal contradictions, severe-finding and refuter-outcome
  checks): they need forged but well-formed admitted envelopes; the honest
  paths are covered by the capture and causality tests.
- The recovered-correction state check (`recovered correction state does
  not preserve accounting-only evidence`) and the shape refusals reached
  through it (covered for the shapes by the T8 contract test).
- Most refusals of `validateCompactCorrection` with attempts (scope,
  attempt target, accounting, the historical three-attempt escalation) and
  `validateCompactCorrectedCandidate`; the successful correction paths are
  covered by the correction and recovery tests.
- `CompleteCorrection` refusals after the unchanged-tree check (scope,
  budget format, validation coverage, request binding) and the escalated
  outcome of `CompleteCorrectionVerification` (covered by
  `compact_escalation_accounting_test.go` and the last-event closure
  tests).
- The ambiguous-phase and dependent-refuter refusals of 4.12 and the
  `ActiveAdmittedLensResult` reopen and provenance refusals (covered by
  `compact_active_authority_test.go` and `compact_result_reopen_test.go`).
- `validateCompactReviewInput` refusals other than the lens count.
- The `approved` lifecycle row that needs correction attempts (`approved
  corrected compact state has invalid historical verification evidence`)
  and `errCompactRetiredFixFindingView` (reached by the issue-2995
  compatibility fixtures through T2).
- `CompactSemanticStateError` construction and `OutdatedIdentity` (T2).

## 9. Defects and oddities (pinned as-is)

1. **Empty lists hash as `null` in the Pn pre-image**: the copies are made
   by appending to a nil slice, so `[]` becomes `null` for selected
   lenses, genesis paths and fix IDs, while `admitted_digests` is always
   `[]` when empty. Changing either moves every Pn ever issued.
2. **`NewCompactState` returns the built state together with a `Validate`
   error**, not the zero state.
3. **A lens selection reason replaces the tier-count lens rule**: the
   first lens error is discarded and only the agent-selection rule
   applies (a medium state may carry two lenses).
4. **Transitions leave the receiver mutated when the final `Validate`
   fails** (`CompleteReview`, `CloseCleanReviewOnLastEvent`,
   `BeginCorrection`, `CompleteCorrection`); only
   `CompleteCorrectionVerification` works on a copy.
5. **`CompleteCorrectionVerification` replaces the receiver with a JSON
   round-trip clone**, so nil versus empty slices and time zones follow
   the encoder.
6. **The invalidated-with-evidence branch ends `Validate` early**: it
   relies on the approved twin's `Validate` and skips every later check
   on the invalidated state itself; with a blank reason the evidence is
   ignored and the pristine rule refuses. No writer of the evidence exists.
7. **`uncorrected compact state contains correction output` is
   unreachable**: it repeats the negation of the condition that guards it.
8. **`compact correction checks and budget must pass before targeted
   validation acceptance` is unreachable**: `CompleteCorrection` only ends
   in `validating` or `escalated`.
9. **`validateCompactCorrectedCandidate`'s own text never surfaces**: its
   caller reports `compact cumulative correction accounting is invalid`.
10. **A failed correction keeps its validator attempts**: `CompleteCorrection`
    clears them only on the passing branch, while `Validate` refuses any
    attempts outside `correction_required`; a failing correction that
    still carries inconclusive attempts would therefore be refused by the
    final `Validate` (not exercised by any test).
11. **The retired-projection placeholders accept a direct `null`** and
    re-emit it verbatim; their refusal texts name `lens_results` or
    `classifications` whatever field failed.
12. **A `workspace` projection in an atomic START selector is refused as
    non-canonical** (canonical form is empty), while nil and empty lists
    compare equal.
13. **`EscalationAccounting` drops recovered consumed lines** when the
    forecast crossed the budget.
14. **`x:/a.go:1` is a drive path** for any ASCII letter, while
    `a:b.go:2` is an ordinary path whose name contains a colon.
15. **`NativeLowRiskVerificationDomain` and
    `historicalCompactCorrectionAttempts` naming**: the first is declared
    and never used; the second is only the historical escalated shape
    of 4.8 step 3.6, not a live limit (`MaxCompactCorrectionAttempts` is 1).
16. **`CompactExpectedBudget` is exported but only used inside the unit.**

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/reviewtransaction/compact_active_authority_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_atomic_start_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_causality_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_correction_added_path_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_escalation_accounting_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_fixture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_floor_two_budget_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_historical_compat_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_issue2995_classification_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_last_event_closure_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_ledger_binding_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_recovered_evidence_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_recovery_disposition_gap_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_result_reopen_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_semantic_quarantine_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_unachievable_lens_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/gate_write_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_gated_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
