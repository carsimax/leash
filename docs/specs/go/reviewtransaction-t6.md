# Package `internal/reviewtransaction`, unit T6 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`): `transaction.go`,
`receipt.go`, `gate.go`, `prepr.go`, `ledger.go`, `incident.go`,
`receipt_ref.go`, `reviewer_envelope.go`, `reviewer_context_level.go`,
`reviewer_context_markers.go`, `native_request.go`, `publication_range.go`.
No file has a build constraint. The rest of the package is not part of the
unit and must keep compiling against it; section 6 lists what it,
`internal/cli` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

The unit owns the shared review vocabulary (modes, lenses, states,
evidence classes, causal dispositions, outcomes, gate kinds and results),
the JSON records that carry it (findings, lens results, validation
results, the v1 transaction and receipt shapes, the gate context and its
diagnostics), the three content digests that compact authority stores
(lens result hash, fix-delta hash, empty fix-delta hash), the canonical v1
findings ledger, the reviewer-result envelope and its admission shape
checks, the pre-PR publication boundary selection over Git remotes, and
the lens mandates and reviewer markers that the lens context renderer and
the installed agent definitions share.

| Part | File | What it does |
|---|---|---|
| Vocabulary and records | `transaction.go` | enums, `Finding`, `LensResult`, validation records, `Transaction`, `Start` |
| Lens canonicalization | `transaction.go` | `CanonicalCompactLensResult` and the shared finding rules |
| Digests | `transaction.go`, `receipt.go` | `LensResultHash`, `FixDeltaHashForSnapshot`, `EmptyFixDeltaHash` |
| Snapshot and lens-set checks | `transaction.go` | `validateCompactSnapshot`, `validateSelectedLenses`, `ValidateAgentSelectedLenses` |
| Receipt and gate context | `receipt.go` | `Receipt`, `GateContext` and diagnostics, `ParseGateContext`, release evidence, `validSHA256`, `validGitTree` |
| Base-advance proof | `prepr.go` | `BaseAdvanceCompatibility` and its `valid` rule |
| Ledger | `ledger.go` | `CanonicalLedger` (v1 projection) |
| Incident target | `incident.go` | `IncidentTarget` and `validIncidentTarget` (no production caller) |
| Pre-PR boundary | `gate.go` | `BuildPrePRTarget`, boundary selection, remote identity, typed target errors, the gate request records |
| Reviewer envelope | `reviewer_envelope.go` | `ReviewerResult`, `CanonicalizeReviewerResult`, finding ID prefixes |
| Lens mandates | `reviewer_context_level.go` | `ReviewerContextLevel` values, `LensMandate` |
| Markers | `reviewer_context_markers.go` | the three reviewer envelope marker constants |
| (empty) | `receipt_ref.go`, `native_request.go`, `publication_range.go` | only the package clause, exactly `package reviewtransaction` plus a newline |

No function of the unit reads or writes a file. The only side effects are
read-only Git subprocesses in `gate.go` (section 4.10). Nothing in the unit
reads or writes an authority revision; the records it defines are stored
and compared by other units (section 3.10 says which bytes are on disk).

## 2. Common rules

| Name | Rule |
|---|---|
| SHA identity | `validSHA256(v)` (this unit): `v` starts with `sha256:`, has length exactly 71, the 64 characters after the prefix decode as hex, and `v` equals its own lower-casing |
| Git tree | `validGitTree(v)` (this unit): `gitTreePattern` (`^(?:[0-9a-f]{40}\|[0-9a-f]{64})$`) matches and `v` is not all zeros |
| lineage ID | `validateLineageID` (unit T12): 1 to 128 bytes of lowercase kebab-case |
| length prefix | `writeLengthPrefixed(w, v)` (other file, `snapshot.go`): writes the decimal byte length of `v`, a `0x00` byte, the bytes of `v`, a `0x00` byte |
| plain digest | `"sha256:" + lowercase hex of SHA-256(bytes)`, no domain prefix unless stated |
| hardened Git | `runGit(ctx, repo, nil, nil, args...)` (other file): runs `git` in `repo`, returns stdout or a `*GitCommandError` (exit code and arguments reachable with `errors.As`) |
| long and short lens | the long form is a `supportedLenses` value (`review-risk`); the short form drops the `review-` prefix (`risk`) |
| concrete evidence | `isConcreteEvidence(v)`: after trimming surrounding white space `v` is non-empty and its lower-casing is none of `n/a`, `na`, `none`, `todo`, `tbd`, `pass`, `passed`, `success`, `placeholder` |

All JSON uses `encoding/json` defaults: fields in declaration order, HTML
escaping on, no indentation, no trailing newline. Wherever a digest covers
JSON, that encoding is the preimage. A nil slice encodes as `null` and an
empty slice as `[]`, and the two hash differently.

## 3. Formats

### 3.1 Vocabulary (`transaction.go`, `receipt.go`, `gate.go`)

```go
const TransactionSchema = "lsh.review-transaction/v1"
const ReceiptSchema     = "lsh.review-receipt/v1"
const GateRequestSchema = "lsh.review-gate-request/v1"

type Mode string                // ModeOrdinary4R "ordinary_4r", ModeOrdinaryBounded "ordinary_bounded"

const (                          // untyped string constants
	LensRisk        = "review-risk"
	LensResilience  = "review-resilience"
	LensReadability = "review-readability"
	LensReliability = "review-reliability"
)
var supportedLenses = []string{LensRisk, LensResilience, LensReadability, LensReliability} // "canonical 4R order"

type State string
// StateUnreviewed "unreviewed", StateReviewing "reviewing", StateFindingsFrozen "findings_frozen",
// StateEvidenceClassified "evidence_classified", StateFixRequired "fix_required", StateFixing "fixing",
// StateFixValidating "fix_validating", StateReadyFinalVerification "ready_final_verification",
// StateFinalVerifying "final_verifying", StateApproved "approved", StateEscalated "escalated",
// StateInvalidated "invalidated"
// (StateValidating and StateCorrectionRequired are declared in another file.)

type EvidenceClass string       // EvidenceDeterministic "deterministic", EvidenceInferential "inferential", EvidenceInsufficient "insufficient"
type CausalDisposition string   // CausalIntroduced "introduced", CausalBehaviorActivated "behavior-activated", CausalWorsened "worsened",
                                // CausalPreExisting "pre-existing", CausalBaseOnly "base-only", CausalUnknown "unknown"
type EvidenceOutcome string     // OutcomeCorroborated "corroborated", OutcomeRefuted "refuted", OutcomeInconclusive "inconclusive", OutcomeInfo "info"

type TerminalState string       // TerminalApproved "approved", TerminalEscalated "escalated"
type PublicationState string    // PublicationStateSealed "sealed"
type EvidenceFreshnessState string // EvidenceFreshnessCurrent "current"
type GateResult string          // GateAllow "allow", GateScopeChanged "scope-changed", GateInvalidated "invalidated", GateEscalated "escalated"
type GateKind string            // GatePostApply "post-apply", GatePreCommit "pre-commit", GatePrePush "pre-push", GatePrePR "pre-pr", GateRelease "release"
type ExternalEvidenceDisposition string // ExternalEvidenceNone "", ExternalEvidenceInvalidating "invalidating", ExternalEvidenceEscalating "escalating"
const RecoveryScopeCommittedBaseDiff = "committed-base-diff"

type PrePRBoundarySource string // PrePRBoundaryExplicit "explicit", PrePRBoundaryPublicationDefault "publication-default",
                                // PrePRBoundaryEmptyRemoteBootstrap "empty-remote-bootstrap"

const EscalationAccountingReasonTemplate = "compact review authority is escalated (%s): spent %d, remaining %d, total %d correction lines"
```

`EscalationAccountingReasonTemplate` is a format string with exactly these
four verbs in this order; `internal/cli/review_narration.go` formats it.

Base-advance statuses (`prepr.go`, unexported, untyped):
`baseAdvanceCompatibleStatus` = `base-advanced-compatible`,
`baseAdvanceCompatibleLocalStatus` = `base-advanced-compatible-local`,
`currentChangesBoundaryCompatibleStatus` = `current-changes-boundary-compatible`,
`currentChangesBoundaryCIStatus` = `not-required`.

Reviewer markers (`reviewer_context_markers.go`, untyped):
`ReviewerBindingMarker` = `LSH_REVIEW_BINDING`, `ReviewerContextMarker` =
`LSH_REVIEW_CONTEXT`, `ReviewerContextTerminator` = `ReviewerContextMarker + "_END"`
(`LSH_REVIEW_CONTEXT_END`). These are the only spelling the renderer and the
installed agent definitions share; declare each exactly once.

Reviewer context level (`reviewer_context_level.go`): `type ReviewerContextLevel string`
with `ReviewerContextLevelProviderCommand` = `provider_command`,
`ReviewerContextLevelRuntimeInterception` = `runtime_interception`,
`ReviewerContextLevelProviderContract` = `provider_contract`. The unit
defines no validation for it; `compact.go` stores it.

### 3.2 Finding and lens records (`transaction.go`)

```go
type Finding struct {
	ID                string            `json:"id"`
	Lens              string            `json:"lens,omitempty"`
	Location          string            `json:"location,omitempty"`
	Severity          string            `json:"severity,omitempty"`
	Claim             string            `json:"claim,omitempty"`
	ProofRefs         []string          `json:"proof_refs,omitempty"`
	EvidenceClass     EvidenceClass     `json:"evidence_class,omitempty"`
	CausalDisposition CausalDisposition `json:"causal_disposition,omitempty"`
}

type LensResult struct {
	Lens       string    `json:"lens"`
	Findings   []Finding `json:"findings"`
	Evidence   []string  `json:"evidence"`
	ResultHash string    `json:"result_hash"`
}

type Counters struct {
	FullReviews           int `json:"full_reviews"`
	RefuterBatches        int `json:"refuter_batches"`
	FixBatches            int `json:"fix_batches"`
	ScopedFixValidations  int `json:"scoped_fix_validations"`
	FinalVerifications    int `json:"final_verifications"`
	RiskExecutions        int `json:"risk_executions,omitempty"`
	ResilienceExecutions  int `json:"resilience_executions,omitempty"`
	ReadabilityExecutions int `json:"readability_executions,omitempty"`
	ReliabilityExecutions int `json:"reliability_executions,omitempty"`
}

type ScopedValidationResult struct {
	LedgerIDs                     []string        `json:"ledger_ids"`
	Approved                      bool            `json:"approved"`
	FixCausedFindings             []Finding       `json:"fix_caused_findings"`
	OriginalCriteria              ValidationCheck `json:"original_criteria"`
	CorrectionRegression          ValidationCheck `json:"correction_regression"`
	FollowUps                     []FollowUp      `json:"follow_ups"`
	TargetedValidationRequestHash string          `json:"targeted_validation_request_hash,omitempty"`
	CorrectionTargetIdentity      string          `json:"correction_target_identity,omitempty"`
}

type ValidationCheck struct {
	EvidenceHash string `json:"evidence_hash"`
	FixDeltaHash string `json:"fix_delta_hash"`
	Passed       bool   `json:"passed"`
}

type FollowUp struct {
	Observation string   `json:"observation"`
	ProofRefs   []string `json:"proof_refs"`
}

type Regression struct {           // only ID may be omitted
	ID        string   `json:"id,omitempty"`
	Location  string   `json:"location"`
	Claim     string   `json:"claim"`
	ProofRefs []string `json:"proof_refs"`
}

type FindingEvidence struct {
	FindingID string            `json:"finding_id"`
	Severity  string            `json:"severity,omitempty"`
	Class     EvidenceClass     `json:"class"`
	Causality CausalDisposition `json:"causal_disposition,omitempty"`
	Proof     string            `json:"proof"`
}

type RefuterClaim struct {
	FindingID        string `json:"finding_id"`
	SnapshotIdentity string `json:"snapshot_identity"`
	Proof            string `json:"proof"`
	Claim            string `json:"claim,omitempty"`
}

type EvidenceRoute struct {
	RefuterClaims     []RefuterClaim `json:"refuter_claims"`
	AutoFixFindingIDs []string       `json:"auto_fix_finding_ids"`
}

type EvidenceResult struct {
	FindingID string          `json:"finding_id"`
	Outcome   EvidenceOutcome `json:"outcome"`
	Proof     string          `json:"proof"`
}
```

Pinned encodings (zero values): `Finding{}` → `{"id":""}`; `LensResult{}` →
`{"lens":"","findings":null,"evidence":null,"result_hash":""}`; `Counters{}`
→ `{"full_reviews":0,"refuter_batches":0,"fix_batches":0,"scoped_fix_validations":0,"final_verifications":0}`;
`Regression{}` → `{"location":"","claim":"","proof_refs":null}`;
`FindingEvidence{}` → `{"finding_id":"","class":"","proof":""}`. The
contract test pins every record of this section and of 3.3 to 3.9.

`Start` (no JSON tags, never encoded) carries the START request into
`compact.go`:

```go
type Start struct {
	LineageID            string
	Mode                 Mode
	Generation           int
	Snapshot             Snapshot
	PolicyHash           string
	PolicyContent        *string   // exact policy bytes START hashed; nil only for historical authority
	RiskLevel            RiskLevel
	SelectedLenses       []string
	LensSelectionReason  string    // set when the agent chose the lenses itself
	OriginalChangedLines *int
	RuntimeAgent         string    // validated runtime identity, or "" on the manual route
}
```

### 3.3 Transaction v1 (`transaction.go`)

```go
type Transaction struct {
	Schema                  string                     `json:"schema"`
	LineageID               string                     `json:"lineage_id"`
	Mode                    Mode                       `json:"mode"`
	Generation              int                        `json:"generation"`
	State                   State                      `json:"state"`
	Snapshot                Snapshot                   `json:"snapshot"`
	GenesisPaths            []string                   `json:"genesis_paths,omitempty"`
	BaseTree                string                     `json:"base_tree"`
	PathsDigest             string                     `json:"paths_digest"`
	InitialReviewTree       string                     `json:"initial_review_tree"`
	FinalCandidateTree      string                     `json:"final_candidate_tree"`
	FixDeltaHash            string                     `json:"fix_delta_hash"`
	PolicyHash              string                     `json:"policy_hash"`
	LedgerHash              string                     `json:"ledger_hash"`
	LedgerFindingsHash      string                     `json:"ledger_findings_hash"`
	EvidenceHash            string                     `json:"evidence_hash"`
	InvalidationReason      string                     `json:"invalidation_reason,omitempty"`
	Release                 *ReleaseEvidence           `json:"release,omitempty"`
	FailedEvidenceRevision  string                     `json:"failed_evidence_revision,omitempty"`
	Counters                Counters                   `json:"counters"`
	Findings                []Finding                  `json:"findings"`
	Classifications         map[string]FindingEvidence `json:"classifications"`
	Outcomes                map[string]EvidenceOutcome `json:"outcomes"`
	FixFindingIDs           []string                   `json:"fix_finding_ids"`
	PendingRefuterIDs       []string                   `json:"pending_refuter_ids"`
	FixCausedFindings       []Finding                  `json:"fix_caused_findings"`
	FollowUps               []FollowUp                 `json:"follow_ups"`
	OriginalCriteria        *ValidationCheck           `json:"original_criteria,omitempty"`
	CorrectionRegression    *ValidationCheck           `json:"correction_regression,omitempty"`
	RiskLevel               RiskLevel                  `json:"risk_level,omitempty"`
	SelectedLenses          []string                   `json:"selected_lenses,omitempty"`
	LensResults             []LensResult               `json:"lens_results,omitempty"`
	OriginalChangedLines    *int                       `json:"original_changed_lines,omitempty"`
	CorrectionBudget        *int                       `json:"correction_budget,omitempty"`
	ProposedCorrectionLines *int                       `json:"proposed_correction_lines,omitempty"`
	ActualCorrectionLines   *int                       `json:"actual_correction_lines,omitempty"`
	legacyCausality         bool                       // never set, never encoded
	legacyCorrectionBudget  bool                       // never set, never encoded
}
```

The zero value encodes as (one line):

`{"schema":"","lineage_id":"","mode":"","generation":0,"state":"","snapshot":{"kind":"","base_tree":"","candidate_tree":"","paths_digest":"","intended_untracked":null,"intended_untracked_proof":"","paths":null,"identity":""},"base_tree":"","paths_digest":"","initial_review_tree":"","final_candidate_tree":"","fix_delta_hash":"","policy_hash":"","ledger_hash":"","ledger_findings_hash":"","evidence_hash":"","counters":{"full_reviews":0,"refuter_batches":0,"fix_batches":0,"scoped_fix_validations":0,"final_verifications":0},"findings":null,"classifications":null,"outcomes":null,"fix_finding_ids":null,"pending_refuter_ids":null,"fix_caused_findings":null,"follow_ups":null}`

(The `snapshot` object is `Snapshot`'s own encoding, owned by `snapshot.go`.)
The only production use is `internal/cli/review_facade.go`, which reads
`FixFindingIDs` and `FixDeltaHash` from a value it builds; nothing in the
product encodes or decodes a `Transaction` today.

`(*Transaction).addFixFinding(id)`: append `id` unless already present,
then sort `FixFindingIDs` ascending (deadcode baseline; no production
caller).

### 3.4 Receipt v1 and release evidence (`receipt.go`)

```go
type Receipt struct {
	Schema             string           `json:"schema"`
	LineageID          string           `json:"lineage_id"`
	Mode               Mode             `json:"mode"`
	Generation         int              `json:"generation"`
	BaseTree           string           `json:"base_tree"`
	InitialReviewTree  string           `json:"initial_review_tree"`
	FinalCandidateTree string           `json:"final_candidate_tree"`
	PathsDigest        string           `json:"paths_digest"`
	FixDeltaHash       string           `json:"fix_delta_hash"`
	PolicyHash         string           `json:"policy_hash"`
	LedgerHash         string           `json:"ledger_hash"`
	EvidenceHash       string           `json:"evidence_hash"`
	Release            *ReleaseEvidence `json:"release,omitempty"`
	Counters           Counters         `json:"counters"`
	RiskLevel          RiskLevel        `json:"risk_level,omitempty"`
	SelectedLenses     []string         `json:"selected_lenses,omitempty"`
	LensResults        []LensResult     `json:"lens_results,omitempty"`
	TerminalState      TerminalState    `json:"terminal_state"`
}

type ReleaseEvidence struct {
	ReleaseTree             string                 `json:"release_tree"`
	ConfigurationHash       string                 `json:"configuration_hash"`
	GeneratedArtifactHash   string                 `json:"generated_artifact_hash"`
	ProvenanceHash          string                 `json:"provenance_hash"`
	PublicationBoundaryHash string                 `json:"publication_boundary_hash"`
	PublicationState        PublicationState       `json:"publication_state"`
	EvidenceFreshnessHash   string                 `json:"evidence_freshness_hash"`
	EvidenceFreshnessState  EvidenceFreshnessState `json:"evidence_freshness_state"`
}
```

`Receipt` has no user outside the unit; `ReceiptSchema` is published by
the capabilities document (`internal/cli/review_capabilities.go`, and the
`contracts/review-integration` capability schemas list
`lsh.review-receipt/v1` and `lsh.review-gate-request/v1`). The archived
fixture `internal/reviewtransaction/testdata/v1.49.0-ordinary-4r/` holds
v1 receipt and event files; no Go code reads it today. Keep the field
layout anyway: it is the published v1 shape.

### 3.5 Gate context (`receipt.go`)

```go
type GateContext struct {
	Gate                  GateKind                    `json:"gate"`
	LineageID             string                      `json:"lineage_id"`
	Generation            int                         `json:"generation"`
	StoreRevision         string                      `json:"store_revision,omitempty"`
	GenesisRevision       string                      `json:"genesis_revision,omitempty"`
	ChainIdentity         string                      `json:"chain_identity,omitempty"`
	BundleDigest          string                      `json:"bundle_digest,omitempty"`
	BaseTree              string                      `json:"base_tree"`
	CandidateTree         string                      `json:"candidate_tree"`
	PathsDigest           string                      `json:"paths_digest"`
	FixDeltaHash          string                      `json:"fix_delta_hash"`
	PolicyHash            string                      `json:"policy_hash"`
	LedgerHash            string                      `json:"ledger_hash"`
	EvidenceHash          string                      `json:"evidence_hash"`
	BaseRelationshipValid bool                        `json:"base_relationship_valid"`
	ExternalEvidence      ExternalEvidenceDisposition `json:"external_evidence,omitempty"`
	ReceiptBaseTree       string                      `json:"receipt_base_tree,omitempty"`
	BaseAdvance           *BaseAdvanceCompatibility   `json:"base_advanced_compatible,omitempty"`
	Release               *ReleaseEvidence            `json:"release,omitempty"`
	PrePRBoundary         *PrePRBoundarySelection     `json:"pre_pr_boundary,omitempty"`
	Denial                *GateDenial                 `json:"denial,omitempty"`
	ScopeChange           *GateScopeChangeDiagnostics `json:"scope_change,omitempty"`
	BaseMismatch          *GateBaseMismatchDiagnostics `json:"base_mismatch,omitempty"`
}

type GateBaseMismatchDiagnostics struct {
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
}

type GateDenial struct {
	Stage string `json:"stage"`
	Code  string `json:"code"`
}

type GateTargetEvidence struct {
	BaseTree      string   `json:"base_tree"`
	CandidateTree string   `json:"candidate_tree"`
	PathsDigest   string   `json:"paths_digest"`
	Paths         []string `json:"paths"`
}

type GateScopeChangeDiagnostics struct {
	Expected               GateTargetEvidence `json:"expected"`
	Actual                 GateTargetEvidence `json:"actual"`
	DifferingPaths         []string           `json:"differing_paths"`
	DifferingPathCount     int                `json:"differing_path_count"`
	DifferingPathsDigest   string             `json:"differing_paths_digest"`
	PredecessorLineageID   string             `json:"predecessor_lineage_id"`
	PredecessorRevision    string             `json:"predecessor_revision"`
	RecoveryOperation      string             `json:"recovery_operation"`
	RecoveryRequiredInputs []string           `json:"recovery_required_inputs"`
	RecoveryScope          string             `json:"recovery_scope,omitempty"`
	RecoveryBaseRef        string             `json:"recovery_base_ref,omitempty"`
	RecoveryDerivedInputs  []string           `json:"recovery_derived_inputs,omitempty"`
}
```

Meanings the CLI relies on: `ReceiptBaseTree` is present only when the
reviewed base differs from `BaseTree` (absence states they are the same);
`BaseMismatch.Expected` is the comparand the gate required;
`RecoveryScope`, `RecoveryBaseRef` and `RecoveryDerivedInputs` are never
projected into the `lsh.review-integration/v1` failure envelope (whose
schema fixes `scope_change` keys and exactly six
`recovery_required_inputs`). None of these diagnostics is produced by
production code today (`compact_gate.go` is empty); `internal/cli/review.go`
and `review_operation_contract.go` read them, and tests construct them.

Zero `GateContext` encodes as
`{"gate":"","lineage_id":"","generation":0,"base_tree":"","candidate_tree":"","paths_digest":"","fix_delta_hash":"","policy_hash":"","ledger_hash":"","evidence_hash":"","base_relationship_valid":false}`.
With every optional member set, the keys appear in declaration order, and
the nested objects encode as their own types (zero `GateTargetEvidence` is
`{"base_tree":"","candidate_tree":"","paths_digest":"","paths":null}`).

`RecoverySelfDerivedInputs(state)`: a fresh `[]string{"reason", "actor"}`
for `invalidated`, `correction_required`, `approved` and `escalated`; nil
for every other state, the empty state included.

### 3.6 Base-advance proof (`prepr.go`)

```go
type BaseAdvanceCompatibility struct {
	Status                    string `json:"status"`
	Compatible                bool   `json:"compatible"`
	OriginalMergeBaseTree     string `json:"old_base_tree"`
	NewBaseTree               string `json:"new_base_tree"`
	OriginalPatchIdentity     string `json:"original_patch_identity"`
	DeliveredPatchIdentity    string `json:"delivered_patch_identity"`
	DeliveredPathsDigest      string `json:"delivered_paths_digest"`
	BaseAdvancePathsDigest    string `json:"base_advance_paths_digest"`
	PathsDisjoint             bool   `json:"paths_disjoint"`
	MergedResultTree          string `json:"merged_result_tree"`
	CIAttestationArtifactHash string `json:"ci_attestation_artifact_hash"`
	CIAttestationIssuer       string `json:"ci_attestation_issuer"`
	CIStatus                  string `json:"ci_status"`
}
```

`(BaseAdvanceCompatibility).valid()` (value receiver). Core: `Compatible`;
`OriginalMergeBaseTree`, `NewBaseTree`, `MergedResultTree` Git trees;
`OriginalPatchIdentity` a SHA identity equal to `DeliveredPatchIdentity`;
both paths digests SHA identities; `PathsDisjoint`. Then by status:

| Status | Valid when |
|---|---|
| `base-advanced-compatible` | core, CI artifact hash a SHA identity, trimmed issuer non-empty, `CIStatus` = `success` |
| `base-advanced-compatible-local`, `current-changes-boundary-compatible` | core, CI artifact hash and issuer empty, `CIStatus` = `not-required` |
| anything else | never |

`baseAdvanceStatusAllowedForGate(gate, status)`:

| Gate | `base-advanced-compatible` | `base-advanced-compatible-local` | `current-changes-boundary-compatible` |
|---|---|---|---|
| `pre-pr` | yes | yes | yes |
| `pre-commit`, `pre-push` | no | yes | no |
| `post-apply`, `release`, any other value | no | no | no |

### 3.7 Gate request records (`gate.go`)

```go
type GateRequest struct {
	Schema           string                      `json:"schema"`
	Gate             GateKind                    `json:"gate"`
	Target           Target                      `json:"target"`
	StoreDir         string                      `json:"store_dir,omitempty"`
	StoreRevision    string                      `json:"store_revision"`
	GenesisRevision  string                      `json:"genesis_revision"`
	ChainIdentity    string                      `json:"chain_identity"`
	BundleDigest     string                      `json:"bundle_digest"`
	PolicyArtifact   string                      `json:"policy_artifact"`
	PolicyContent    string                      `json:"policy_content,omitempty"`
	LedgerArtifact   string                      `json:"ledger_artifact"`
	LedgerContent    string                      `json:"ledger_content,omitempty"`
	FixDeltaArtifact string                      `json:"fix_delta_artifact,omitempty"`
	FixDeltaContent  string                      `json:"fix_delta_content,omitempty"`
	EvidenceArtifact string                      `json:"evidence_artifact"`
	EvidenceContent  string                      `json:"evidence_content,omitempty"`
	ExternalEvidence ExternalEvidenceDisposition `json:"external_evidence,omitempty"`
	Push             *PushRequest                `json:"push,omitempty"`
	PrePR            *PrePRRequest               `json:"pre_pr,omitempty"`
	Release          *ReleaseRequest             `json:"release,omitempty"`
	preimages        *gateArtifactPreimages      // never encoded
}

type PrePRRequest struct {
	CIAttestationArtifact string                  `json:"ci_attestation_artifact"`
	Boundary              *PrePRBoundarySelection `json:"boundary,omitempty"`
	PushRemote            string                  `json:"push_remote,omitempty"`
	PushRemoteIdentity    string                  `json:"push_remote_identity,omitempty"`
}

type PushRequest struct {
	Boundary           PrePRBoundarySelection `json:"boundary"`
	MergeBase          string                 `json:"merge_base"`
	PushRemote         string                 `json:"push_remote"`
	PushRemoteIdentity string                 `json:"push_remote_identity"`
	DeliveryBaseTree   string                 `json:"delivery_base_tree,omitempty"`
	ReviewedBaseTree   string                 `json:"reviewed_base_tree,omitempty"`
}

type PrePRBoundarySelection struct {
	Source         PrePRBoundarySource `json:"source"`
	Selector       string              `json:"selector"`
	Commit         string              `json:"commit"`
	MergeBase      string              `json:"merge_base"`
	Remote         string              `json:"remote,omitempty"`
	RemoteRef      string              `json:"remote_ref,omitempty"`
	RemoteIdentity string              `json:"remote_identity,omitempty"`
}

type ReleaseRequest struct {
	Revision                    string                 `json:"revision"`
	ConfigurationArtifact       string                 `json:"configuration_artifact"`
	ConfigurationContent        string                 `json:"configuration_content,omitempty"`
	GeneratedArtifact           string                 `json:"generated_artifact"`
	GeneratedContent            string                 `json:"generated_content,omitempty"`
	ProvenanceArtifact          string                 `json:"provenance_artifact"`
	ProvenanceContent           string                 `json:"provenance_content,omitempty"`
	PublicationBoundaryArtifact string                 `json:"publication_boundary_artifact"`
	PublicationBoundaryContent  string                 `json:"publication_boundary_content,omitempty"`
	PublicationState            PublicationState       `json:"publication_state"`
	EvidenceFreshnessArtifact   string                 `json:"evidence_freshness_artifact"`
	EvidenceFreshnessContent    string                 `json:"evidence_freshness_content,omitempty"`
	EvidenceFreshnessState      EvidenceFreshnessState `json:"evidence_freshness_state"`
}

type gateArtifactPreimages struct {    // ten []byte fields, no tags
	policy, ledger, fixDelta, evidence                    []byte
	configuration, generated, provenance                  []byte
	publicationBoundary, evidenceFreshness, ciAttestation []byte
}

type NativeGateEvaluation struct {
	Result    GateResult                 // no tag: key "Result"
	Reason    string                     // no tag: key "Reason"
	Context   GateContext                // no tag: key "Context"
	Cause     error             `json:"-"`
	Contended bool              `json:"-"`
	Relation  CandidateRelation `json:"relation,omitempty"`
	Next      *GateNextStep     `json:"next,omitempty"`
}

type GateNextStep struct {
	Transition string `json:"transition,omitempty"`
	ReasonCode string `json:"reason_code"`
}

type resolvedPrePRRefs struct {        // no tags, no user
	Selection, TrackingBoundary PrePRBoundarySelection
	TrackingPresent             bool
	HeadCommit, BaseCommit      string
	DeliveredCommitCount        int
	PushRemote                  string
}

var finalGateAuthorizationHook = func() {}   // never called
var artifactPreimagesReadHook  = func() {}   // never called
```

(Field names and order of `gateArtifactPreimages` and `resolvedPrePRRefs`
are as shown.) `GateRequest{}`
encodes as
`{"schema":"","gate":"","target":{"kind":"","intended_untracked":null},"store_revision":"","genesis_revision":"","chain_identity":"","bundle_digest":"","policy_artifact":"","ledger_artifact":"","evidence_artifact":""}`;
`NativeGateEvaluation{Next: &GateNextStep{}}` encodes as
`{"Result":"","Reason":"","Context":{<zero gate context>},"next":{"reason_code":""}}`.
Of these, only `PrePRRequest` (fields `Boundary`, read in
`target_status.go` / `target_status_projection.go`), `PrePRBoundarySelection`
(field `Selector`) and `GateNextStep` (`internal/cli/review.go`) have a
production user; the others are kept vocabulary.

### 3.8 Incident target (`incident.go`)

```go
type IncidentTarget struct {
	CodeTree               string `json:"code_tree"`
	ConfigHash             string `json:"config_hash"`
	GeneratedArtifactsHash string `json:"generated_artifacts_hash"`
	ProvenanceHash         string `json:"provenance_hash"`
}
```

`validIncidentTarget(t)`: `CodeTree` a Git tree and the three hashes SHA
identities (deadcode baseline).

### 3.9 Reviewer envelope (`reviewer_envelope.go`)

```go
const ReviewerResultSchema = reviewerprovider.LensResultSchema // same constant, not a copy

type ReviewerResult struct {
	SubjectHash string             `json:"subject_hash"`
	Inspection  ArtifactInspection `json:"inspection"`
	Lens        string             `json:"lens,omitempty"`
	Findings    []Finding          `json:"findings"`
	Evidence    []string           `json:"evidence"`
}

type reviewerResultShapeError struct {
	decision ArtifactAdmissionDecision
	message  string
}
func (err *reviewerResultShapeError) Error() string // returns message

var findingIDPrefixByLens = map[string]string{
	LensRisk: "R1-", LensReadability: "R2-", LensReliability: "R3-", LensResilience: "R4-",
}
```

`ReviewerResult{}` encodes as
`{"subject_hash":"","inspection":{"status":"","paths":null},"findings":null,"evidence":null}`.
`FindingIDPrefixForLens(lens)` is the map lookup (`""` for anything that
is not a long lens name). `artifact_admission.go` reads the shape error's
`decision` and `message` fields via `errors.As`.

### 3.10 Digests and bytes stored by other units

| Value | Definition | Stored or compared by |
|---|---|---|
| `EmptyFixDeltaHash` (package `var`, computed once) | plain digest of zero bytes: `sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` | `compact.go`, `compact_store.go` (pristine fix delta; also the ledger hash of an empty view) |
| `LensResultHash(r)` | plain digest of `"lsh.lens-result/v1\x00"` followed by the JSON of `{"lens":r.Lens,"findings":r.Findings,"evidence":r.Evidence}` (an anonymous struct with exactly those three tagged fields, in that order; `ResultHash` excluded) | `LensResult.ResultHash` in compact authority; `artifact_admission.go` |
| `FixDeltaHashForSnapshot(s)` | plain digest of `"lsh.fix-delta/v1\x00"`, then `writeLengthPrefixed` of `BaseTree`, `CandidateTree`, `PathsDigest`, `IntendedUntrackedProof`, then of each `LedgerIDs` entry in order | compact fix delta, validation checks |
| `CanonicalLedger(f)` | the bytes of 4.9 | `compact.go` `LedgerHash` = plain digest of these bytes |

Examples (pinned as literals by the contract test):

- `LensResultHash` of lens `review-risk`, one finding
  `{"id":"R1-001","lens":"risk","location":"a.go:1","severity":"WARNING","claim":"c","proof_refs":["a.go:1"]}`,
  evidence `["ran go test"]` →
  `sha256:f1551cac7d783bd4650b32ddd85722f2b1399ee71a6851a98ae3ff2a429a69b2`;
  lens `review-risk`, findings `[]`, evidence `["e"]` →
  `sha256:de63bc754d5a5fbd07e37f993476bc189807dbc5dba579b403202dde2afddb6f`.
- `FixDeltaHashForSnapshot` with base `1`×40, candidate `2`×40, paths
  digest `sha256:` + `3`×64, proof `sha256:` + `4`×64, no ledger IDs →
  `sha256:9dabf41d781e3ce6b3a9db5e951c0b23b8a99391e9538d6dad78e060051677e7`;
  the same with ledger IDs `R1-001`, `R2-001` →
  `sha256:12a38418763f74e5ecb6bebc42218e6e4ac382e1695285d91a7dadaa9ee738b8`;
  the zero snapshot →
  `sha256:c5e2eb8be6e51ba97b952705067589b229308778ff34d65e02c3ca243e239872`.
  `Kind`, `Projection`, `UnbornHead`, `GeneratedPathInterpretation`,
  `IntendedUntracked`, `Paths` and `Identity` do not enter the digest; a
  nil and an empty `LedgerIDs` give the same digest.

The persisted invalidation evidence of compact authority embeds a
`GateContext`; `compact.go` re-encodes it, runs `ParseGateContext`, and
requires a deep-equal round trip. The encoding of 3.5 and the parse rules
of 4.8 are therefore an on-disk contract.

## 4. Behavior

### 4.1 Lens result canonicalization

`canonicalLensResult(result, allowMissingSevereLocation)` returns a new
value and never mutates the caller's slices. Steps, in order:

1. `Lens` = trimmed `Lens`; not a long lens name → `unknown review lens %q`
   (the trimmed value).
2. `Findings` nil, `Evidence` nil or `Evidence` empty → `lens result
   requires explicit findings and concrete evidence` (an empty non-nil
   `Findings` is fine).
3. For each finding at index `i` (on a copy):
   1. `ID` trimmed; empty → `<P>-%03d` of `i+1`, where `<P>` is
      `FindingIDPrefixForLens(Lens)` without its trailing `-` (so `R1-001`,
      `R4-002`).
   2. `Lens` trimmed; a long name becomes its short form; empty becomes
      the result lens's short form; anything else stays.
   3. `Location`, `Claim` trimmed; `Severity` trimmed and upper-cased.
   4. non-empty `EvidenceClass` not in the vocabulary → `lens result
      finding[%d] has unsupported evidence class %q`; then the same for
      `CausalDisposition` → `lens result finding[%d] has unsupported causal
      disposition %q`.
   5. `ProofRefs` copied into a new slice, each entry trimmed (nil stays
      nil).
   6. `validateLensFinding`: when `allowMissingSevereLocation` and the
      severity is `BLOCKER` or `CRITICAL` and the location is empty, the
      check runs with location `<missing>`, but the stored location stays
      empty; then `validateStructuredFinding` (4.2); its error is wrapped
      `lens result finding[%d]: %w`.
   7. finding lens ≠ the result's short lens → `lens result finding[%d] is
      not bound to %q` (the result's long lens).
4. Each evidence entry trimmed; not concrete → `lens result evidence[%d]
   must be concrete`.
5. Compute `LensResultHash` over the canonical lens, findings and
   evidence. A non-empty incoming `ResultHash` (compared as given, not
   trimmed) that differs → `lens result_hash does not match canonical
   structured result content`. Set `ResultHash` to the computed hash.

`CanonicalCompactLensResult(r)` = `canonicalLensResult(r, true)`. Nothing
in production calls the strict form.

### 4.2 Structured finding (`validateStructuredFinding`)

In order: any of `ID`, `Lens`, `Location`, `Severity`, `Claim` blank after
trimming → `id, lens, location, severity, and neutral claim are required`;
no proof references → `at least one proof reference is required`;
severity not exactly one of `BLOCKER`, `CRITICAL`, `WARNING`, `SUGGESTION`
→ `severity must be BLOCKER, CRITICAL, WARNING, or SUGGESTION`; any proof
reference not concrete → `proof references must be concrete`.

Helpers: `isSupportedSeverity` (those four, exact case);
`isSevereSeverity` (`BLOCKER` or `CRITICAL`, exact case);
`isSupportedLens` (exact long names only); `isSupportedEvidenceClass`,
`isSupportedCausalDisposition` (exact vocabulary, the empty value refused).

### 4.3 Targeted validation (`validateTargetedValidation(result, fixDeltaHash)`)

Checks the two checks `original criteria` (`OriginalCriteria`) and
`correction regression` (`CorrectionRegression`), iterating a Go map, so
when both fail the reported one is not fixed. Per check: either hash not a
SHA identity → `%s check requires SHA-256 evidence and fix-delta
identities`; `FixDeltaHash` ≠ the argument → `%s check is stale for the
immutable fix delta`. Then exactly one of `TargetedValidationRequestHash`
and `CorrectionTargetIdentity` non-empty → `targeted validation request
binding is partial`; both non-empty and either not a SHA identity →
`targeted validation request binding is invalid`. `Passed`, `Approved`,
ledger IDs and follow-ups are not checked.

### 4.4 Snapshot check (`validateSnapshotKinds(s, allowStagedOverlay)`)

`validateCompactSnapshot(s)` = `validateSnapshotKinds(s, true)`. In order:

| Rule | Error |
|---|---|
| `canonicalProjection(s.Projection)` fails, or differs from `s.Projection` (so only `""` and `staged` pass; `workspace` is refused as non-canonical) | `snapshot projection is unsupported or non-canonical` |
| projection `staged` and kind not `current-changes`, `base-diff`, `fix-diff`, nor (when allowed) `base-workspace-overlay` | `staged snapshot projection kind is unsupported` |
| projection `staged` and `IntendedUntracked` non-empty | `staged snapshot projection cannot contain intended-untracked paths` |
| empty `Kind`, or `BaseTree` / `CandidateTree` not a Git tree | `snapshot requires kind, base_tree, and candidate_tree` |
| `PathsDigest`, `IntendedUntrackedProof` or `Identity` not a SHA identity | `snapshot digests must be lowercase SHA-256 identities` |
| `IntendedUntracked` or `Paths` nil | `snapshot path lists must be explicit arrays` |

Kind membership is not checked for the workspace projection.

### 4.5 Lens sets

`validateSelectedLenses(mode, risk, lenses) ([]string, error)`:

| Case | Result |
|---|---|
| mode not `ordinary_bounded`, risk empty and no lenses | `(nil, nil)` |
| mode not `ordinary_bounded`, otherwise | `selected lenses require ordinary_bounded mode` |
| bounded, risk not `low`/`medium`/`high` | `ordinary_bounded requires a native low, medium, or high risk classification` |
| bounded, count ≠ 0 / 1 / 4 for low / medium / high | `ordinary_bounded %s risk requires exactly %d selected lenses` |
| an entry with surrounding white space or not a long lens name | `unknown review lens %q` |
| four entries not exactly in `supportedLenses` order | `the full selected lens set must use canonical 4R order` |
| otherwise | a new slice copy (a non-nil empty slice for `low`) |

`ValidateAgentSelectedLenses(risk, lenses) error` returns the error of
`validateAgentSelectedLenses(risk, lenses) ([]string, error)`: risk not
`medium`/`high` → `an agent lens selection needs a medium or high risk
review, not %q`; zero or more than four entries → `an agent lens selection
names one to four lenses`; each entry must be found in `supportedLenses`
strictly after the previous entry's position, else `agent-selected lens %q
is unknown, repeated, or out of canonical 4R order`; success returns a
non-nil copy.

### 4.6 Small helpers

| Function | Behavior |
|---|---|
| `stringIndex(values, v)` | first index or -1 |
| `stringSet(values)` | non-nil set of the values |
| `hasStringIntersection(a, b)` | any element of `b` in `a` |
| `equalStrings(a, b)` | same length and elements; nil equals empty |
| `causalFollowUp(f, proof)` | `Observation` = trimmed `Claim`, or `ID` when that is empty; `ProofRefs` = a new copy of `f.ProofRefs` (non-nil) with `proof` appended when not already present |
| `RecoverySelfDerivedInputs` | 3.5 |

### 4.7 Release evidence (`validateReleaseEvidence`)

In order: `ReleaseTree` not a Git tree → `release evidence requires an
immutable release tree`; any of configuration, generated artifact,
provenance, publication boundary, freshness hashes not a SHA identity →
`release evidence hashes must be lowercase SHA-256 identities`;
`PublicationState` ≠ `sealed` → `release publication boundary must be
sealed`; `EvidenceFreshnessState` ≠ `current` → `release evidence must be
current`.

### 4.8 `ParseGateContext(payload) (GateContext, error)`

Decoder with unknown fields refused. Every failure returns the zero
context. In order:

1. First value decode error returned unchanged (`EOF` for empty input,
   `json: unknown field "x"`).
2. A second decode that is not `io.EOF` (another value or trailing
   garbage; trailing white space is fine) → `multiple JSON values in review
   gate context`.
3. Invalid lineage, `Generation < 1`, `BaseTree` or `CandidateTree` not a
   Git tree → `gate context requires lineage, generation, base tree, and
   candidate tree`.
4. Any of `StoreRevision`, `GenesisRevision`, `ChainIdentity`,
   `BundleDigest`, `PathsDigest`, `FixDeltaHash`, `PolicyHash`,
   `LedgerHash`, `EvidenceHash` not a SHA identity → `gate context hashes
   must be lowercase SHA-256 identities` (the first four are therefore
   required although they are `omitempty` on output).
5. `Release` present → `validateReleaseEvidence` error unchanged.
6. `BaseAdvance` present and either not `valid()` or its status not
   allowed for the gate (3.6) → `gate context contains invalid compatible
   base advance evidence`.
7. `PrePRBoundary` present: let *unavailable* = `Commit` empty and
   `Denial` present with stage `boundary-selection` and code
   `unavailable`. Refused with `gate context contains invalid pre-PR
   boundary evidence` when the gate is not `pre-pr`; or *unavailable* and
   `MergeBase` non-empty; or not *unavailable* and `Commit` or `MergeBase`
   not a Git tree; or the trimmed `Selector` is empty; or `Source` is not
   `explicit` or `publication-default`.
8. `Denial` present with a blank stage or code → `gate context denial
   requires stage and code`.
9. `ReceiptBaseTree` non-empty and (not a Git tree or equal to `BaseTree`)
   → `gate context reviewed base tree must be a distinct tree identity`.
10. `BaseMismatch` present and (no `Denial`, or code ≠ `base-mismatch`, or
    `Expected` not a Git tree, or `Actual` ≠ `BaseTree`, or `Expected` =
    `Actual`) → `gate context contains invalid base mismatch evidence`.
11. `ExternalEvidence` not `""`, `invalidating` or `escalating` →
    `invalid external evidence disposition %q`.

Not validated: the `Gate` value itself (any string, including empty),
`BaseRelationshipValid`, `ScopeChange` (any content), `Denial` beyond
non-blank fields. A valid context round-trips: encoding the parsed value
gives back the same struct (`reflect.DeepEqual`).

### 4.9 `CanonicalLedger(findings) ([]byte, error)`

Nil → `ledger requires an explicit findings array`. Otherwise the JSON of
`strictLedgerEnvelope{Schema: "lsh.review-ledger/v1", Findings: ledgerProjection(findings)}`:

```go
type ledgerFinding struct {
	ID        string   `json:"id"`
	Lens      string   `json:"lens,omitempty"`
	Location  string   `json:"location,omitempty"`
	Severity  string   `json:"severity,omitempty"`
	Claim     string   `json:"claim,omitempty"`
	ProofRefs []string `json:"proof_refs,omitempty"`
}
type strictLedgerEnvelope struct {
	Schema   string          `json:"schema"`
	Findings []ledgerFinding `json:"findings"`
}
type ledgerEnvelope struct {           // same keys over full findings; no production user
	Schema   string    `json:"schema"`
	Findings []Finding `json:"findings"`
}
const LedgerSchema         = "lsh.review-ledger/v1"
const CanonicalEmptyLedger = `{"schema":"lsh.review-ledger/v1","findings":[]}`
```

The projection drops `evidence_class` and `causal_disposition`, keeps the
values as given (no trimming, no sorting) and maps nil to nil and an empty
slice to an empty slice. An empty non-nil input yields exactly
`CanonicalEmptyLedger`. Example: one finding with every field set plus an
`{"id":"R2-001"}` →
`{"schema":"lsh.review-ledger/v1","findings":[{"id":"R1-001","lens":"risk","location":"a.go:1","severity":"WARNING","claim":"c","proof_refs":["a.go:1"]},{"id":"R2-001"}]}`.

### 4.10 Pre-PR boundary and remote identity (`gate.go`)

All Git calls go through `runGit` and only read: `symbolic-ref`, `config
--get`, `remote`, `check-ref-format --branch`, `ls-remote` (which contacts
the remote), `rev-parse`, `merge-base --all`. No file, lock or authority
access. `gate_write_guard_test.go` requires that `gate.go` and
`native_request.go` never call `acquireStoreLock`, `writeAtomic` or
`os.Remove`.

**`validateBoundaryRefSelector(name, value)`**: refused when `value` is
empty, differs from its trimmed form, is longer than 512 bytes, contains a
rune below `0x21` or above `0x7e`, contains any character of
`shellUnsafeBoundaryRefCharacters` (the 20 characters
``|&;<>()$`\"'*?[]{}!``), starts with `-`, or contains `..` or `@{`. Every
refusal is `fmt.Errorf("%w: %s", errCommandLikeBoundaryRef, name)`, text
`boundary ref must be a structured ref, not a command: <name>`.

**`publicationRemote(ctx, repo) (remote string, configured bool, err error)`**
never returns an error. Branch = trimmed output of `symbolic-ref --quiet
--short HEAD` (failure ignored; empty when detached). Candidate keys in
order: `branch.<b>.pushRemote` (only with a branch), `remote.pushDefault`,
`branch.<b>.remote` (only with a branch). The first key whose `config --get`
succeeds with a non-empty trimmed value wins → `(value, true, nil)`. Else,
when `remote.origin.url` is set and non-empty → `("origin", true, nil)`.
Else `("", false, nil)`. The chosen name is not checked against configured
remotes. `publicationRemoteConfigured` returns the `configured` flag
(deadcode baseline).

**`remoteRepositoryIdentity(ctx, repo, remote)`**: `config --get
remote.<remote>.url`; a Git error (a missing key is exit 1) is returned
unchanged; a blank value → `publication remote URL is not configured`;
else `repositoryLocationIdentity` of the trimmed value.
**`pushRepositoryIdentity`**: `remote.<remote>.pushurl` when it reads
non-empty, else `remoteRepositoryIdentity`.

**`repositoryLocationIdentity(ctx, repo, value)`**:

1. When `url.Parse(value)` succeeds with a non-empty scheme and empty
   opaque part: `lower(Host) + "/" + Path` with leading and trailing `/`
   trimmed from the path (user info dropped, port kept).
2. Otherwise, when the first `:` is at index > 0 and no `/` precedes it
   (scp-like): host = text before the colon after its last `@`, lowered;
   value = host + `/` + the text after the colon.
3. Otherwise, when not an absolute path: `rev-parse --show-toplevel` in
   `repo` (failure → `publication remote identity cannot be derived`);
   value = `filepath.Clean(filepath.Join(root, value))`.
4. An absolute path is used as given (not cleaned).

Then strip trailing `/` characters, then one trailing `.git`, and return
the plain digest of that string. Examples:
`https://GitHub.com/Org/Repo.git`, `https://user@GitHub.com/Org/Repo/`,
`git@GitHub.com:Org/Repo.git` and `GitHub.com:Org/Repo` all digest
`github.com/Org/Repo` =
`sha256:ef2e624169930ae6546141dce21994413743e96b0decd9dba9bb703edb6728d5`;
`file:///srv/repo.git` and `/srv/repo.git/` digest `/srv/repo` =
`sha256:203fce37fbfc82f3bd7cd983ce20b2e7db8ad25ee40b8382c9345c1ae1d6407d`;
`ssh://git@Host:22/org/repo.git` digests `host:22/org/repo`;
`/srv/./x/../repo.git` digests `/srv/./x/../repo`.

**`resolveCommit(ctx, repo, rev)`**: `rev-parse --verify <trimmed rev>^{commit}`;
trimmed output, or the Git error unchanged.

**`advertisedRemoteRef(ctx, repo, remote, ref, selector, source)`** (`ref`
is a full `refs/heads/<b>` name):

| Step | Failure |
|---|---|
| `remoteRepositoryIdentity(remote)` | returned unchanged |
| `ls-remote --heads <remote> <ref>` | `query base remote %q: %w` |
| trimmed output empty | typed (below): `base selector %q is not a current advertised remote branch; pass --base-ref <remote>/<branch>` (the selector) |
| output contains `\r`, `\n` or NUL | `&GitAdvertisedRemoteOutputError{remote, ref, trimmed output}` |
| not exactly two fields, second ≠ `ref`, or first not a Git tree | the same error type |
| `resolveCommit(oid)` fails or differs | `&GateRemoteFetchRequiredError{Remote: remote}` |

Success → `{Source: source, Selector: selector, Commit: oid, Remote,
RemoteRef: ref, RemoteIdentity}`.

**`resolveAuthoritativePublicationBase(ctx, repo) (ref, remote, commit, err)`**:
no configured publication remote → typed `publication target remote is not
configured; pass --base-ref <remote>/<branch>`; `ls-remote --symref
<remote> HEAD` error → `query publication target default branch: %w`; the
last output line with exactly three fields `ref:`, a `refs/heads/` name and
`HEAD` gives the ref; none → typed `publication target default branch is
unavailable; pass --base-ref <remote>/<branch>`; then
`advertisedRemoteRef(remote, ref, remote + "/" + <branch>,
publication-default)` and its `(RemoteRef, Remote, Commit)`.

**`resolveAdvertisedSelector(ctx, repo, selector, source)`**:

1. `selector` is a Git tree → typed `explicit pre-PR base %q must name an
   advertised remote branch; pass --base-ref <remote>/<branch>`.
2. `git remote` (error unchanged); for each remote name, in Git's order:
   branch = the selector without a leading `<remote>/` when it has that
   prefix; otherwise, a selector containing `/` skips this remote, and a
   selector without `/` is used as the branch on every remote.
3. `check-ref-format --branch <branch>` failing skips the remote.
4. `remoteRepositoryIdentity(remote)` error: returned at once when the
   selector contains `/`, else collected and the remote skipped. The same
   for an `ls-remote --heads <remote> <branch>` error.
5. Empty trimmed output skips the remote. Each output line must have two
   fields, a Git tree first and exactly `refs/heads/<branch>` second, else
   `&GitAdvertisedRemoteOutputError{remote, branch, trimmed line}` is
   returned at once; each good line is a candidate selection
   `{source, selector, oid, remote, "refs/heads/<branch>", identity}`.
6. No candidate and collected errors → `errors.Join` of them.
7. Candidate count ≠ 1 → typed `explicit pre-PR base %q is missing or
   ambiguous on advertised remote branches; pass --base-ref
   <remote>/<branch>`.
8. `resolveCommit(oid)` fails or differs →
   `&GateRemoteFetchRequiredError{Remote}`.

**`selectPrePRBoundary(ctx, repo, selector)`**: trims the selector.

- Non-empty: absolute path → `explicit pre-PR base selector must not be an
  absolute path`; `validateBoundaryRefSelector("pre-PR base selector", s)`;
  then `resolveAdvertisedSelector(s, explicit)`.
- Empty: `resolveAuthoritativePublicationBase`, then (always)
  `remoteRepositoryIdentity` of the returned remote; the base error wins,
  else the identity error. Selection = `{publication-default, Selector:
  ref, Commit, Remote, RemoteRef: ref, RemoteIdentity}` (so `Selector` is
  the full `refs/heads/<b>`).
- Then `resolveCommit("HEAD")` (error unchanged) and `merge-base --all
  <head> <commit>`. When Git fails or the output does not hold exactly one
  OID, the message is `publication base has %d merge bases; pass --base-ref
  <remote>/<branch>` with the count of output fields: untyped
  (`errors.New`) when Git failed (no common history gives 0), typed when
  Git succeeded with 0 or several bases. Else `MergeBase` = the trimmed
  output.

**`BuildPrePRTarget(ctx, repo, selector, ciAttestation, intendedUntracked)`**
= `buildPrePRTarget`: the selection (errors unchanged); push remote =
`publicationRemote` name (flag and error ignored);
`pushRepositoryIdentity(pushRemote)` (error unchanged). Returns
`Target{Kind: base-diff, BaseRef: selection.MergeBase, IntendedUntracked:
copy of intendedUntracked (nil stays nil)}` and `&PrePRRequest{ciAttestation,
&selection, pushRemote, pushIdentity}`.

Typed errors:

| Type | `Error()` | `Unwrap()` |
|---|---|---|
| `*GateTargetResolutionError{RequiredInput string; Err error}` | `Err.Error()`; nil receiver or nil `Err` → `review gate target resolution failed` | `Err` (nil-safe) |
| `*GateRemoteFetchRequiredError{Remote string}` | `advertised base commit is not available locally; fetch before validation` (does not dereference, so a nil receiver works) | none |
| `*GitAdvertisedRemoteOutputError{Remote, Ref, Output string}` | `git ls-remote --heads %s %s returned malformed advertised remote output: %q` | `ErrMalformedAdvertisedRemoteOutput` |

"Typed" above means `baseRefTargetResolutionError(msg)` =
`&GateTargetResolutionError{RequiredInput: "base_ref", Err: errors.New(msg)}`.
Sentinels: `errCommandLikeBoundaryRef` (`boundary ref must be a structured
ref, not a command`), `ErrMalformedAdvertisedRemoteOutput` (`malformed
advertised remote output`), `ErrReviewedDeliveryNotOneCommit` (`reviewed
delivery is not exactly one commit from its reviewed base`, no user).

### 4.11 `CanonicalizeReviewerResult(payload, expectedLens) (ReviewerResult, error)`

Decode (`decodeReviewerResult`), in order:

1. `json.Unmarshal` into a map of raw members fails (not an object,
   invalid JSON, or a second top-level value) → `reviewer result does not
   match the required schema fields`.
2. Strict decode into `ReviewerResult` with unknown fields refused →
   `decode reviewer result: %w`.
3. A further value → `reviewer result must contain exactly one JSON
   object` (unreachable: step 1 already refuses it).
4. `findings` or `evidence` missing or `null` → `reviewer result requires
   explicit findings and evidence arrays`.

Canonicalize (`canonicalizeReviewerResult`):

5. `canonicalReviewerLens`: no `lens` member → `expectedLens`; a `lens`
   member that is not a string equal to `expectedLens` or to its short form
   (a JSON `null` counts as the empty string) → `reviewer result does not
   report the required selected-lens binding`; otherwise `expectedLens`.
6. `validateExplicitReviewerFindingFields`: `findings` not an array of
   objects → `reviewer result findings do not match the required schema`;
   a finding with a `lens` member that is not a string in long or short
   form (`isPublishedReviewerFindingLens`) → `reviewer result finding[%d]
   has an invalid explicit lens`.
7. `canonicalReviewerResult(LensResult{lens, findings, evidence},
   expectedLens)`: `CanonicalCompactLensResult` errors unchanged; then
   shape errors (`*reviewerResultShapeError`):

   | Condition | decision | message |
   |---|---|---|
   | canonical lens ≠ `expectedLens` (for example an expected lens with surrounding spaces) | `binding_mismatch` | `reviewer result is not bound to the selected lens` |
   | a finding ID not matching `artifactFindingID` (`^R[1-4]-[A-Za-z0-9][A-Za-z0-9._-]*$`) | `binding_mismatch` | `reviewer finding ID does not match the native ASCII schema` |
   | ID without the lens prefix | `binding_mismatch` | `reviewer finding ID is not bound to the selected lens: expected_prefix=%s received_id=%s` |
   | severe finding whose evidence class or causal disposition is not in the vocabulary | `incomplete` | `severe reviewer finding requires supported evidence_class and causal_disposition` |

8. Return the decoded result with `Lens`, `Findings`, `Evidence` replaced
   by the canonical values; `SubjectHash` and `Inspection` pass through
   unchecked; the computed result hash is discarded.

`canonicalReviewerResult` is also called directly by `artifact_admission.go`
and `compact.go`.

### 4.12 Lens mandates (`LensMandate(lens) (title, focus string, ok bool)`)

A lookup in `lensMandates` (type `lensMandate{title, focus string}`);
an unknown lens (including a short name) → `("", "", false)`. Frozen texts
(the installed agent definitions and the provider lens context both
render them):

| Lens | Title | Focus |
|---|---|---|
| `review-risk` | `R1 Risk` | `Inspect security, authorization, data exposure or loss, unsafe input handling, secrets, and dependency vulnerabilities. Require backend enforcement and concrete exploit or scanner evidence; do not report hypothetical risk without a reachable impact.` |
| `review-resilience` | `R4 Resilience` | `Inspect failure handling, rollback or fix-forward behavior, retry safety, graceful degradation, observability, latency, and load. Require a concrete production failure mode or measured impact; do not report generic operational speculation.` |
| `review-readability` | `R2 Readability` | `Inspect maintainability defects that obscure behavior: misleading names, duplicated or dead logic, unexplained business constants, unsafe complexity, and missing change context. Report style only when it hides a concrete defect or makes the change unsafe to maintain.` |
| `review-reliability` | `R3 Reliability` | `Inspect behavior, tests, boundaries, invalid inputs, failure paths, determinism, and regressions. Require externally observable assertions at the cheapest useful test level; report missing coverage only when it leaves candidate behavior unproved.` |

### 4.13 Failure and concurrency

Everything except the Git calls of 4.10 is pure and safe for concurrent
use; the package variables of the unit are never written after
initialization (`finalGateAuthorizationHook` and
`artifactPreimagesReadHook` are never called or replaced). A failed
operation leaves nothing behind: the unit writes no file and starts no
writing Git command.

## 5. Package variables and constants

| Name | Value |
|---|---|
| constants of 3.1, 3.6, 3.9, 4.9 | as listed |
| `supportedLenses` (`[]string`) | risk, resilience, readability, reliability; `risk.go` reads it |
| `EmptyFixDeltaHash` (`string` var) | 3.10 |
| `gitTreePattern` (`*regexp.Regexp`) | `^(?:[0-9a-f]{40}\|[0-9a-f]{64})$` |
| `shellUnsafeBoundaryRefCharacters` (untyped const) | ``|&;<>()$`\"'*?[]{}!`` |
| `errCommandLikeBoundaryRef`, `ErrMalformedAdvertisedRemoteOutput`, `ErrReviewedDeliveryNotOneCommit` | 4.10 |
| `findingIDPrefixByLens`, `lensMandates` (maps) | 3.9, 4.12 |
| `finalGateAuthorizationHook`, `artifactPreimagesReadHook` (`func()` vars) | no-ops, unused |

## 6. Seam

Lists built mechanically by type-checking the module (all packages, test
files included, `golang.org/x/tools/go/packages` with tests) and recording
every identifier declared in a unit file and used from a file outside the
unit (218 before `rt_t6_contract_test.go`, fields and methods counted
individually; 332 after), and the reverse (35). Methods called only
through the `error` interface (`Error`, `Unwrap`) do not show up as uses
but must keep their receivers and texts. `Context` in signatures is
`context.Context`.

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit**:

| Identifier | Used in |
|---|---|
| const `CausalBaseOnly` | `compact.go` |
| const `CausalBehaviorActivated` | `artifact_admission.go`, `compact.go`, `compact_store.go`, `correction_plan_request.go`, `snapshot.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| const `CausalIntroduced` | `artifact_admission.go`, `compact.go`, `compact_store.go`, `correction_plan_request.go`, `snapshot.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| const `CausalPreExisting` | `compact.go` |
| const `CausalUnknown` | `artifact_admission.go`, `compact.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_facade.go`) |
| const `CausalWorsened` | `artifact_admission.go`, `compact.go`, `compact_store.go`, `correction_plan_request.go`, `snapshot.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| const `EscalationAccountingReasonTemplate` | `internal/cli` (`review_narration.go`) |
| const `EvidenceDeterministic` | `compact.go`; `internal/cli` (`review_provider_roles.go`) |
| const `EvidenceInferential` | `compact.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_provider_roles.go`) |
| const `EvidenceInsufficient` | `compact.go`, `compact_reviewer_capture.go` |
| const `GateAllow` | `internal/cli` (`review.go`, `review_operation_contract.go`) |
| const `GateEscalated` | `internal/cli` (`review.go`) |
| const `GateInvalidated` | `internal/cli` (`review_facade.go`) |
| const `GatePostApply` | `internal/cli` (`review_capabilities.go`, `review_operation_contract.go`) |
| const `GatePreCommit` | `internal/cli` (`review_capabilities.go`, `review_facade.go`, `review_operation_contract.go`) |
| const `GatePrePR` | `internal/cli` (`review_capabilities.go`, `review_facade.go`, `review_operation_contract.go`) |
| const `GatePrePush` | `internal/cli` (`review_capabilities.go`, `review_operation_contract.go`) |
| const `GateRelease` | `internal/cli` (`review_capabilities.go`, `review_operation_contract.go`) |
| const `GateRequestSchema` | `internal/cli` (`review_capabilities.go`) |
| const `GateScopeChanged` | `internal/cli` (`review.go`, `review_operation_contract.go`) |
| const `LensReadability` | `compact_result_reopen.go`, `risk.go`; `internal/cli` (`review_escalation.go`, `review_facade.go`, `review_start_contract.go`) |
| const `LensReliability` | `compact_result_reopen.go`, `risk.go`; `internal/cli` (`review_escalation.go`, `review_facade.go`, `review_start_contract.go`) |
| const `LensResilience` | `compact_result_reopen.go`, `risk.go`; `internal/cli` (`review_escalation.go`, `review_facade.go`, `review_start_contract.go`) |
| const `LensRisk` | `compact_result_reopen.go`, `risk.go`; `internal/cli` (`review_escalation.go`, `review_facade.go`, `review_start_contract.go`) |
| const `ModeOrdinaryBounded` | `compact.go`; `internal/cli` (`review_facade.go`, `review_facade_new_lineage.go`) |
| const `OutcomeCorroborated` | `compact.go`, `correction_plan_request.go`; `internal/cli` (`review_provider_roles.go`) |
| const `OutcomeInconclusive` | `compact.go`, `compact_reviewer_capture.go`, `correction_plan_request.go`; `internal/cli` (`review_provider_roles.go`) |
| const `OutcomeInfo` | `advisory_disposition.go`, `compact.go` |
| const `OutcomeRefuted` | `advisory_disposition.go`, `compact.go`; `internal/cli` (`review_provider_roles.go`) |
| const `ReceiptSchema` | `internal/cli` (`review_capabilities.go`) |
| const `RecoveryScopeCommittedBaseDiff` | `internal/cli` (`review.go`) |
| const `ReviewerBindingMarker` | `internal/cli` (`review_lens_context.go`) |
| const `ReviewerContextMarker` | `internal/cli` (`review_lens_context.go`) |
| const `ReviewerContextTerminator` | `internal/cli` (`review_lens_context.go`) |
| const `ReviewerResultSchema` | `internal/cli` (`review_lens_context.go`, `review_schema.go`) |
| const `StateApproved` | `advisory_disposition.go`, `compact.go`, `compact_burn.go`, `compact_store.go`, `status.go`, `target_status.go`, `target_status_projection.go`; `internal/cli` (`review_facade.go`, `review_last_event_closure.go`, `review_next_transition.go`, `review_self_recovery_reason.go`, `review_start_contract.go`, `review_stop_hook.go`) |
| const `StateEscalated` | `advisory_disposition.go`, `authority_disposition_plan.go`, `compact.go`, `compact_recovered_evidence.go`, `compact_reviewer_capture.go`, `compact_store.go`, `status.go`, `target_status.go`, `target_status_projection.go`; `internal/cli` (`review_facade.go`, `review_last_event_closure.go`, `review_next_transition.go`, `review_provider_role_capture.go`, `review_provider_roles.go`, `review_self_recovery_reason.go`, `review_status_contract.go`, `review_status_nonblocking.go`, `review_stop_hook.go`) |
| const `StateInvalidated` | `compact.go`, `compact_store.go`, `status.go`, `target_status.go`, `target_status_projection.go`; `internal/cli` (`review_facade.go`, `review_next_transition.go`, `review_self_recovery_reason.go`, `review_stop_hook.go`) |
| const `StateReviewing` | `compact.go`, `compact_result_reopen.go`, `compact_reviewer_capture.go`, `compact_store.go`, `compact_unachievable_lens.go`, `repository_locator.go`, `target_status.go`; `internal/cli` (`review_artifact.go`, `review_capture_unachievable.go`, `review_facade.go`, `review_inspect_candidate.go`, `review_last_event_closure.go`, `review_lens_context.go`, `review_next_transition.go`, `review_provider_role_capture.go`, `review_start_contract.go`, `review_start_lineage.go`, `review_status_contract.go`) |
| type `BaseAdvanceCompatibility` | `compact_target_relation.go` |
| type `CausalDisposition` | `correction_plan_request.go`, `snapshot.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| type `EvidenceClass` | `correction_plan_request.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| type `EvidenceOutcome` | `advisory_disposition.go`, `compact.go`; `internal/cli` (`review_facade.go`) |
| type `EvidenceResult` | `compact.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| type `Finding` | `advisory_disposition.go`, `artifact_admission.go`, `compact.go`, `correction_plan_request.go`, `targeted_validation_request.go`; `internal/cli` (`review_facade.go`) |
| type `FindingEvidence` | `compact.go`, `targeted_validation_request.go`; `internal/cli` (`review_facade.go`) |
| type `FollowUp` | `compact.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| type `GateContext` | `compact.go`; `internal/cli` (`review.go`, `review_facade.go`) |
| type `GateKind` | `compact.go`; `internal/cli` (`review_facade.go`, `review_next_transition.go`, `review_operation_contract.go`) |
| type `GateNextStep` | `internal/cli` (`review.go`) |
| type `GateResult` | `internal/cli` (`review.go`, `review_facade.go`) |
| type `GateScopeChangeDiagnostics` | `internal/cli` (`review.go`, `review_operation_contract.go`) |
| type `GateTargetResolutionError` | `internal/cli` (`review_facade.go`, `review_operation_contract.go`) |
| type `LensResult` | `artifact_admission.go`, `compact.go`, `compact_result_reopen.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_artifact.go`, `review_facade.go`, `review_last_event_closure.go`) |
| type `PrePRRequest` | `target_status.go`, `target_status_projection.go`; `internal/cli` (`review_facade.go`) |
| type `RefuterClaim` | `internal/cli` (`review_provider.go`, `review_provider_roles.go`) |
| type `Regression` | `compact_reviewer_capture.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| type `ReviewerContextLevel` | `compact.go` |
| type `ReviewerResult` | `internal/cli` (`review_artifact.go`) |
| type `ScopedValidationResult` | `compact.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_facade.go`, `review_last_event_closure.go`, `review_provider_role_capture.go`, `review_provider_roles.go`) |
| type `Start` | `compact.go`; `internal/cli` (`review_facade.go`, `review_facade_new_lineage.go`) |
| type `State` | `compact.go`, `compact_abandon.go`, `compact_result_reopen.go`, `compact_store.go`, `status.go`, `store_reset.go`, `target_status.go`, `target_status_projection.go`; `internal/cli` (`review_correction_plan_capture.go`, `review_facade.go`, `review_last_event_closure.go`, `review_self_recovery_reason.go`, `review_start_contract.go`, `review_status_contract.go`) |
| type `Transaction` | `internal/cli` (`review_facade.go`) |
| type `ValidationCheck` | `compact.go`; `internal/cli` (`review_facade.go`) |
| type `reviewerResultShapeError` | `artifact_admission.go` |
| var `EmptyFixDeltaHash` | `compact.go`, `compact_store.go` |
| var `supportedLenses` | `risk.go` |
| fields of `BaseAdvanceCompatibility`: `DeliveredPathsDigest`, `MergedResultTree`, `NewBaseTree`, `OriginalMergeBaseTree` | `compact_target_relation.go` |
| fields of `EvidenceResult`: `FindingID`, `Outcome`, `Proof` | `compact.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| fields of `Finding`: `CausalDisposition`, `Claim`, `EvidenceClass`, `ID`, `Lens`, `Location`, `ProofRefs`, `Severity` | `advisory_disposition.go`, `artifact_admission.go`, `compact.go`, `compact_reviewer_capture.go`, `compact_store.go`, `correction_plan_request.go`, `targeted_validation_request.go`; `internal/cli` (`review_artifact.go`, `review_facade.go`, `review_provider_roles.go`) |
| fields of `FindingEvidence`: `Causality`, `Class`, `FindingID`, `Proof`, `Severity` | `compact.go`, `compact_reviewer_capture.go`, `compact_store.go`, `correction_plan_request.go`, `targeted_validation_request.go`; `internal/cli` (`review_facade.go`, `review_provider_roles.go`) |
| fields of `GateBaseMismatchDiagnostics`: `Actual`, `Expected` | `internal/cli` (`review.go`) |
| fields of `GateContext`: `BaseMismatch`, `Denial`, `Gate`, `Generation`, `LineageID`, `ScopeChange`, `StoreRevision` | `compact.go`; `internal/cli` (`review.go`, `review_operation_contract.go`) |
| fields of `GateDenial`: `Code`, `Stage` | `internal/cli` (`review.go`) |
| fields of `GateScopeChangeDiagnostics`: `Actual`, `DifferingPathCount`, `DifferingPathsDigest`, `Expected`, `PredecessorLineageID`, `PredecessorRevision`, `RecoveryBaseRef`, `RecoveryDerivedInputs`, `RecoveryOperation`, `RecoveryRequiredInputs`, `RecoveryScope` | `internal/cli` (`review.go`, `review_operation_contract.go`) |
| fields of `GateTargetEvidence`: `CandidateTree`, `PathsDigest` | `internal/cli` (`review_operation_contract.go`) |
| fields of `LensResult`: `Evidence`, `Findings`, `Lens`, `ResultHash` | `artifact_admission.go`, `compact.go`, `compact_abandon.go`, `compact_result_reopen.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_artifact.go`, `review_facade.go`, `review_provider_roles.go`) |
| fields of `PrePRBoundarySelection`: `Selector` | `target_status_projection.go` |
| fields of `PrePRRequest`: `Boundary` | `target_status_projection.go` |
| fields of `RefuterClaim`: `Claim`, `FindingID`, `Proof`, `SnapshotIdentity` | `internal/cli` (`review_provider_roles.go`) |
| fields of `Regression`: `Claim`, `Location`, `ProofRefs` | `internal/cli` (`review_provider_roles.go`) |
| fields of `ReviewerResult`: `Evidence`, `Findings`, `Inspection`, `Lens`, `SubjectHash` | `internal/cli` (`review_artifact.go`) |
| fields of `ScopedValidationResult`: `CorrectionRegression`, `CorrectionTargetIdentity`, `FixCausedFindings`, `FollowUps`, `LedgerIDs`, `OriginalCriteria`, `TargetedValidationRequestHash` | `compact.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_facade.go`, `review_last_event_closure.go`, `review_provider_roles.go`) |
| fields of `Start`: `Generation`, `LensSelectionReason`, `LineageID`, `Mode`, `OriginalChangedLines`, `PolicyContent`, `PolicyHash`, `RiskLevel`, `RuntimeAgent`, `SelectedLenses`, `Snapshot` | `compact.go`; `internal/cli` (`review_facade.go`, `review_facade_new_lineage.go`) |
| fields of `Transaction`: `FixDeltaHash`, `FixFindingIDs` | `internal/cli` (`review_facade.go`) |
| fields of `ValidationCheck`: `EvidenceHash`, `FixDeltaHash`, `Passed` | `compact.go`, `compact_recovered_evidence.go`, `compact_reviewer_capture.go`, `compact_store.go`; `internal/cli` (`review_facade.go`, `review_last_event_closure.go`, `review_provider_roles.go`) |
| fields of `reviewerResultShapeError`: `decision`, `message` | `artifact_admission.go` |
| func `BuildPrePRTarget(ctx Context, repo string, selector string, ciAttestation string, intendedUntracked []string) (Target, *PrePRRequest, error)` | `internal/cli` (`review_facade.go`) |
| func `CanonicalCompactLensResult(result LensResult) (LensResult, error)` | `compact.go`, `compact_reviewer_capture.go`; `internal/cli` (`review_facade.go`) |
| func `CanonicalLedger(findings []Finding) ([]byte, error)` | `compact.go` |
| func `CanonicalizeReviewerResult(payload []byte, expectedLens string) (ReviewerResult, error)` | `internal/cli` (`review_artifact.go`) |
| func `FindingIDPrefixForLens(lens string) string` | `internal/cli` (`review_facade.go`) |
| func `FixDeltaHashForSnapshot(snapshot Snapshot) string` | `compact.go`; `internal/cli` (`review_provider_roles.go`) |
| func `LensMandate(lens string) (string, string, bool)` | `internal/cli` (`review_lens_context.go`) |
| func `LensResultHash(result LensResult) string` | `artifact_admission.go` |
| func `ParseGateContext(payload []byte) (GateContext, error)` | `compact.go` |
| func `RecoverySelfDerivedInputs(predecessor State) []string` | `internal/cli` (`review_self_recovery_reason.go`) |
| func `ValidateAgentSelectedLenses(riskLevel RiskLevel, lenses []string) error` | `internal/cli` (`review_start_contract.go`) |
| func `canonicalReviewerResult(result LensResult, expectedLens string) (LensResult, error)` | `artifact_admission.go`, `compact.go` |
| func `causalFollowUp(finding Finding, proof string) FollowUp` | `compact.go` |
| func `equalStrings(left []string, right []string) bool` | `artifact_admission.go`, `compact.go`, `compact_recovered_evidence.go`, `compact_result_reopen.go`, `compact_store.go`, `compact_target_relation.go`, `correction_plan_request.go`, `correction_scope.go`, `snapshot.go`, `store.go`, `target_status.go`, `targeted_validation_request.go` |
| func `hasStringIntersection(left []string, right []string) bool` | `target_status.go` |
| func `isConcreteEvidence(value string) bool` | `compact.go`, `correction_plan_request.go` |
| func `isSevereSeverity(severity string) bool` | `advisory_disposition.go`, `artifact_admission.go`, `compact.go` |
| func `isSupportedCausalDisposition(disposition CausalDisposition) bool` | `compact.go` |
| func `isSupportedEvidenceClass(class EvidenceClass) bool` | `compact.go`, `correction_plan_request.go` |
| func `isSupportedLens(lens string) bool` | `artifact_subject.go`, `compact.go` |
| func `resolveCommit(ctx Context, repo string, revision string) (string, error)` | `target_status.go` |
| func `stringIndex(values []string, value string) int` | `compact.go`, `compact_result_reopen.go`, `correction_scope.go`, `risk.go`, `snapshot.go` |
| func `stringSet(values []string) map[string]struct{}` | `advisory_disposition.go`, `artifact_admission.go`, `compact_reviewer_capture.go` |
| func `validGitTree(value string) bool` | `artifact_admission.go`, `artifact_subject.go`, `repository_locator.go`, `targeted_validation_request.go` |
| func `validSHA256(value string) bool` | `artifact_admission.go`, `artifact_subject.go`, `candidate_decline.go`, `compact.go`, `compact_burn.go`, `compact_recovered_evidence.go`, `compact_result_reopen.go`, `compact_reviewer_capture.go`, `compact_store.go`, `compact_terminal_consumption.go`, `compact_unachievable_lens.go`, `correction_plan_request.go`, `repository_locator.go`, `targeted_validation_request.go` |
| func `validateAgentSelectedLenses(riskLevel RiskLevel, lenses []string) ([]string, error)` | `compact.go` |
| func `validateCompactSnapshot(snapshot Snapshot) error` | `candidate_decline.go`, `compact.go` |
| func `validateSelectedLenses(mode Mode, riskLevel RiskLevel, lenses []string) ([]string, error)` | `compact.go` |
| func `validateStructuredFinding(finding Finding) error` | `correction_plan_request.go` |
| func `validateTargetedValidation(result ScopedValidationResult, fixDeltaHash string) error` | `compact.go` |
| method `(BaseAdvanceCompatibility).valid() bool` | `compact_target_relation.go` |

**Used only by existing tests** (before the T6 contract test): constants
`StateUnreviewed` (`internal/cli/cli_r5_contract_test.go`,
`rt_t11_contract_test.go`), `StateFixRequired` (`rt_t11_contract_test.go`),
`StateFixing` (`rt_t13_contract_test.go`),
`ReviewerContextLevelProviderCommand` (`target_status_test.go`),
`baseAdvanceCompatibleStatus`, `baseAdvanceCompatibleLocalStatus`,
`currentChangesBoundaryCIStatus` and all `BaseAdvanceCompatibility` fields
not listed above (`compact_target_relation_test.go`); types
`GateBaseMismatchDiagnostics`, `GateDenial` (`internal/cli/cli_r8_contract_test.go`,
`review_base_mismatch_message_test.go`), `GateTargetEvidence` and its field
`Paths`, `GateScopeChangeDiagnostics.DifferingPaths`
(`internal/cli/cli_r4_contract_test.go`, `review_gate_denied_message_test.go`),
`GateContext.BaseTree` and `ReceiptBaseTree`
(`internal/cli/review_base_mismatch_message_test.go`),
`GateTargetResolutionError` fields `Err` and `RequiredInput`
(`internal/cli/cli_r4_contract_test.go`, `review_failure_envelope_test.go`),
type `PrePRBoundarySelection` and field `MergeBase`
(`rt_t11_contract_test.go`), `FollowUp.Observation` and `ProofRefs`
(`internal/cli/review_validator_digest_continuity_test.go`,
`rt_t7_contract_test.go`), `Regression.ID`
(`internal/cli/review_rejected_disposition_test.go`,
`review_targeted_validator_admission_test.go`), `errCommandLikeBoundaryRef` and

```go
func selectPrePRBoundary(ctx context.Context, repo, selector string) (PrePRBoundarySelection, error)
func validateBoundaryRefSelector(name, value string) error
```

(`pr_command_boundary_test.go`). `LensResultHash`,
`CanonicalCompactLensResult`, `OutcomeInfo` and others of the table above
are also used by `rt_t7_contract_test.go`; `FixDeltaHashForSnapshot`,
`supportedLenses`, `EmptyFixDeltaHash` by many compact tests.

**Additionally used by `rt_t6_contract_test.go`**: `CanonicalEmptyLedger`,
`LedgerSchema`, `TransactionSchema`, `ModeOrdinary4R`, type `Mode`,
`StateFindingsFrozen`, `StateEvidenceClassified`, `StateFixValidating`,
`StateReadyFinalVerification`, `StateFinalVerifying`, `TerminalApproved`,
`TerminalEscalated`, `PublicationStateSealed`, `EvidenceFreshnessCurrent`,
`ExternalEvidenceNone`, `ExternalEvidenceInvalidating`,
`ExternalEvidenceEscalating`, `PrePRBoundaryExplicit`,
`PrePRBoundaryPublicationDefault`, `PrePRBoundaryEmptyRemoteBootstrap`,
`ReviewerContextLevelRuntimeInterception`,
`ReviewerContextLevelProviderContract`,
`currentChangesBoundaryCompatibleStatus`, `shellUnsafeBoundaryRefCharacters`;
types `Counters` (and its four lens counters), `EvidenceRoute`, `Receipt`,
`ReleaseEvidence` (all fields), `GateRequest` (and field `preimages`),
`gateArtifactPreimages`, `PushRequest`, `ReleaseRequest`,
`NativeGateEvaluation` (fields `Cause`, `Contended`, `Next`),
`GateNextStep` fields, `IncidentTarget` (all fields),
`GateRemoteFetchRequiredError` (field `Remote`),
`GitAdvertisedRemoteOutputError` (fields `Remote`, `Ref`, `Output`),
`ledgerEnvelope` (fields `Schema`, `Findings`); fields `GateContext`
`GenesisRevision`, `ChainIdentity`, `BundleDigest`, `CandidateTree`,
`PathsDigest`, `FixDeltaHash`, `PolicyHash`, `LedgerHash`, `EvidenceHash`,
`ExternalEvidence`, `BaseAdvance`, `Release`, `PrePRBoundary`;
`PrePRBoundarySelection` fields `Source`, `Commit`, `Remote`, `RemoteRef`,
`RemoteIdentity`; `PrePRRequest` fields `CIAttestationArtifact`,
`PushRemote`, `PushRemoteIdentity`; `ScopedValidationResult.Approved`;
`Transaction.legacyCausality`, `Transaction.legacyCorrectionBudget`;
`ErrMalformedAdvertisedRemoteOutput`, `ErrReviewedDeliveryNotOneCommit`,
`findingIDPrefixByLens`, `gitTreePattern`, `lensMandates`; the `Error` /
`Unwrap` methods of the three gate error types and of
`reviewerResultShapeError`; `(*Transaction).addFixFinding(id string)`; and:

```go
func baseAdvanceStatusAllowedForGate(gate GateKind, status string) bool
func baseRefTargetResolutionError(message string) error
func canonicalLensResult(result LensResult, allowMissingSevereLocation bool) (LensResult, error)
func isPublishedReviewerFindingLens(lens string) bool
func isSupportedSeverity(severity string) bool
func ledgerProjection(findings []Finding) []ledgerFinding
func publicationRemote(ctx context.Context, repo string) (string, bool, error)
func publicationRemoteConfigured(ctx context.Context, repo string) (bool, error)
func pushRepositoryIdentity(ctx context.Context, repo, remote string) (string, error)
func remoteRepositoryIdentity(ctx context.Context, repo, remote string) (string, error)
func repositoryLocationIdentity(ctx context.Context, repo, value string) (string, error)
func validIncidentTarget(target IncidentTarget) bool
func validateReleaseEvidence(release ReleaseEvidence) error
func validateSnapshotKinds(snapshot Snapshot, allowStagedOverlay bool) error
```

Every other name declared in the unit (`validateLensFinding`,
`decodeReviewerResult`, `canonicalizeReviewerResult`,
`canonicalReviewerLens`, `validateExplicitReviewerFindingFields`,
`buildPrePRTarget`, `resolveAuthoritativePublicationBase`,
`resolveAdvertisedSelector`, `advertisedRemoteRef`, `ledgerFinding`,
`strictLedgerEnvelope`, `lensMandate`, `resolvedPrePRRefs`, the two hooks,
and the remaining record fields) is internal to the unit. Keep every
declared type, field, constant and variable even without a user: they are
the published v1 vocabulary, and the contract test now references most of
them.

### 6.2 Identifiers the unit uses from the rest of the package (35)

Types and fields: `Snapshot` (`Kind`, `Projection`, `BaseTree`,
`CandidateTree`, `PathsDigest`, `IntendedUntracked`,
`IntendedUntrackedProof`, `LedgerIDs`, `Paths`, `Identity`), `Target`
(`Kind`, `BaseRef`, `IntendedUntracked`), `RiskLevel`,
`ArtifactInspection`, `ArtifactAdmissionDecision`, `CandidateRelation`.

Constants: `RiskLow`, `RiskMedium`, `RiskHigh`, `ProjectionStaged`,
`TargetCurrentChanges`, `TargetBaseDiff`, `TargetFixDiff`,
`TargetBaseWorkspaceOverlay`, `StateCorrectionRequired`,
`ArtifactAdmissionBindingMismatch`, `ArtifactAdmissionIncomplete`.

Functions and variables: `canonicalProjection`, `runGit`,
`validateLineageID`, `writeLengthPrefixed`, `artifactFindingID`.

### 6.3 File names

Keep the twelve names: `.refusal-ratchet-baseline.txt` and
`.deadcode-baseline.txt` key entries by file path, the partition plan
names them, `gate_write_guard_test.go` scans `gate.go` and
`native_request.go` by name, and the contract test reads the three empty
files by name. Keep `receipt_ref.go`, `native_request.go` and
`publication_range.go` as exactly the package clause.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT6…`), and the helper names listed
there. Non-test code must not declare any of them. In this unit's area the
tests declare `hash` and `tree` (`fixture_identity_helpers_test.go`),
`frozenCompactLedgerHash` (`compact_ledger_binding_test.go`) and the
`gateWriteGuard…` names of `gate_write_guard_test.go`; the T6 contract
test reuses `canonicalTempDir`, `initSnapshotRepo` and
`requireSnapshotGit`.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): three entries,
  `gate.go` `publicationRemoteConfigured`, `incident.go`
  `validIncidentTarget`, `transaction.go` `Transaction.addFixFinding`.
  Keep each in its file under its name; every other function must stay
  reachable from `cmd/lsh`.
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today
  (each needs an `errors.New` / `fmt.Errorf` site, or an `Error()` return,
  with exactly this literal in this file):
  - `gate.go`: `advertised base commit is not available locally; fetch
    before validation` (the `Error()` return), `boundary ref must be a
    structured ref, not a command`, `explicit pre-PR base selector must
    not be an absolute path`, `publication remote URL is not configured`,
    `publication remote identity cannot be derived`, `reviewed delivery is
    not exactly one commit from its reviewed base`;
  - `ledger.go`: `ledger requires an explicit findings array`;
  - `receipt.go`: `gate context contains invalid base mismatch evidence`,
    `gate context contains invalid compatible base advance evidence`,
    `gate context contains invalid pre-PR boundary evidence`, `gate
    context denial requires stage and code`, `gate context hashes must be
    lowercase SHA-256 identities`, `gate context requires lineage,
    generation, base tree, and candidate tree`, `gate context reviewed
    base tree must be a distinct tree identity`, `invalid external evidence
    disposition %q`, `multiple JSON values in review gate context`,
    `release evidence hashes must be lowercase SHA-256 identities`,
    `release evidence must be current`, `release evidence requires an
    immutable release tree`, `release publication boundary must be
    sealed`;
  - `transaction.go`: `%s check is stale for the immutable fix delta`,
    `%s check requires SHA-256 evidence and fix-delta identities`, `at
    least one proof reference is required`, `id, lens, location, severity,
    and neutral claim are required`, `lens result evidence[%d] must be
    concrete`, `lens result finding[%d] has unsupported causal disposition
    %q`, `lens result finding[%d] has unsupported evidence class %q`, `lens
    result finding[%d] is not bound to %q`, `lens result requires explicit
    findings and concrete evidence`, `lens result_hash does not match
    canonical structured result content`, `ordinary_bounded %s risk
    requires exactly %d selected lenses`, `ordinary_bounded requires a
    native low, medium, or high risk classification`, `proof references
    must be concrete`, `selected lenses require ordinary_bounded mode`,
    `severity must be BLOCKER, CRITICAL, WARNING, or SUGGESTION`,
    `snapshot digests must be lowercase SHA-256 identities`, `snapshot
    path lists must be explicit arrays`, `snapshot projection is
    unsupported or non-canonical`, `snapshot requires kind, base_tree, and
    candidate_tree`, `staged snapshot projection cannot contain
    intended-untracked paths`, `staged snapshot projection kind is
    unsupported`, `targeted validation request binding is invalid`,
    `targeted validation request binding is partial`, `the full selected
    lens set must use canonical 4R order`, `unknown review lens %q` (two
    sites).

  By-design markers today (`// refusal:by-design <shape>: <reason>`):
  - `transaction.go`, world-action, trailing on the line: the three
    `validateAgentSelectedLenses` refusals (`an agent lens selection needs
    a medium or high risk review, not %q`, `an agent lens selection names
    one to four lenses`, `agent-selected lens %q is unknown, repeated, or
    out of canonical 4R order`);
  - `gate.go`, world-action, on the line above: the `review gate target
    resolution failed` return of `GateTargetResolutionError.Error`, and
    the `ErrMalformedAdvertisedRemoteOutput` declaration;
  - `reviewer_envelope.go`, on the line above each `fmt.Errorf`:
    operator-knowledge for `reviewer result does not match the required
    schema fields`, `reviewer result findings do not match the required
    schema`, `reviewer result finding[%d] has an invalid explicit lens`;
    world-action for `reviewer result must contain exactly one JSON
    object`, `reviewer result requires explicit findings and evidence
    arrays`, `reviewer result does not report the required selected-lens
    binding`.

  Outside the ratchet: `%w` messages (`lens result finding[%d]: %w`,
  `decode reviewer result: %w`, `query base remote %q: %w`, `query
  publication target default branch: %w`, the selector error), messages
  built with `Sprintf` or passed as a variable
  (`baseRefTargetResolutionError` arguments, the merge-base message, the
  `GitAdvertisedRemoteOutputError` text) and the shape-error messages
  (struct fields, not constructors).
- **Gate write guard** (`gate_write_guard_test.go`): 4.10.
- **Literal scans**: the unit's string literals name no `lsh` command (the
  `--base-ref <remote>/<branch>` hint is a bare flag), so
  `internal/cli/review_named_continuation_test.go` finds nothing to check
  here; keep it that way.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| standard library | `bytes`, `context`, `crypto/sha256`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io`, `net/url`, `path/filepath`, `regexp`, `sort`, `strings` |
| `internal/reviewerprovider` | `LensResultSchema` (the value of `ReviewerResultSchema`) |

## 8. Tests

Existing tests around the unit: `pr_command_boundary_test.go` (selector
hardening, absolute and command-like selectors before Git),
`reviewer_envelope_test.go` (schema forms, prefix mapping),
`compact_target_relation_test.go` (base-advance proofs),
`compact_ledger_binding_test.go` (ledger hash), `compact_causality_test.go`
and `rt_t7_contract_test.go` (lens canonicalization and hash),
`compact_unachievable_lens_test.go` (lens sets), `gate_write_guard_test.go`,
the many compact tests that use `FixDeltaHashForSnapshot` and
`EmptyFixDeltaHash`, and in `internal/cli` the R1, R4, R7, R8 contract
tests, the gate denial and base-mismatch message tests, the lens context
tests (mandates, markers, schema) and `review_failure_envelope_test.go`
(typed target errors). The compatibility tests listed in the partition
plan and their fixtures stay untouched.

Added: `internal/reviewtransaction/rt_t6_contract_test.go` (21 tests,
`TestContractT6…`). It pins every constant, sentinel text, the tree
pattern, the 4R order and the prefix map; the JSON of every record in
section 3 (zero values and optional members); the three digests against
hand-written preimages and hex literals, and the fields the fix delta
excludes; lens canonicalization (defaults, trimming, non-mutation, hash
check) and its twelve refusals, the compact versus strict severe-location
rule; the structured-finding rules and the placeholder list; targeted
validation refusals; snapshot kind rules; both lens-set validators; the
small helpers and `RecoverySelfDerivedInputs`; SHA and tree validators and
the incident target; release evidence; base-advance validity and the
gate/status table; `ParseGateContext` acceptance (full context, unknown
gate, unavailable boundary, round trip) and every refusal in order; the
ledger bytes; the gate error types and the selector rule; remote location
identity forms; publication remote precedence and push identity; and on a
real repository with a bare remote: default and explicit boundary
selection, `BuildPrePRTarget`, the typed and untyped refusals (absolute,
command-like, tree, absent, unknown prefix, fetch required on both paths,
no merge base, tail-matching branches on both paths, ambiguous bare name,
missing default branch, no remote, unreachable remote on each path),
`resolveCommit`; reviewer-result canonicalization and each refusal with
its decision; the lens mandate texts; and the three empty files.

### Not pinned by a test

- A typed `publication base has N merge bases` with N ≥ 2 (needs
  criss-cross history).
- `advertisedRemoteRef` returning an identity error or a single malformed
  line, and `resolveAdvertisedSelector` collecting an identity failure
  (needs a remote whose URL vanishes between calls).
- `reviewer result must contain exactly one JSON object` (unreachable) and
  `reviewer result findings do not match the required schema` (the strict
  decode refuses the same input first).
- Which check `validateTargetedValidation` reports when both fail (not
  deterministic).
- `BuildPrePRTarget` failing on the push identity.
- `ErrReviewedDeliveryNotOneCommit`, `GateRequest` preimages, the two
  hooks and `resolvedPrePRRefs` (no behavior attached).

## 9. Defects and oddities (pinned as-is)

1. **`validateTargetedValidation` ranges over a map**, so with both checks
   invalid the reported check name varies between runs.
2. **`ParseGateContext` requires four fields that are `omitempty`**:
   `store_revision`, `genesis_revision`, `chain_identity` and
   `bundle_digest` must be SHA identities, so a context encoded without
   them never parses.
3. **The gate value is never validated** by the parser (an empty or
   unknown gate passes), nor is the scope-change diagnostic.
4. **The parser refuses `empty-remote-bootstrap` boundaries**, although the
   source constant exists.
5. **"Canonical 4R order" is not the R-number order**: lens sets follow
   risk, resilience, readability, reliability, while finding prefixes are
   R1 risk, R2 readability, R3 reliability, R4 resilience.
6. **Compact canonicalization accepts a severe finding without a
   location** and stores it with an empty location; a non-severe one is
   refused.
7. **A reviewer result's second JSON value is reported as a schema
   mismatch**; the dedicated "exactly one JSON object" refusal is
   unreachable.
8. **The default boundary's selector is the full ref** (`refs/heads/main`)
   while an explicit one keeps the caller's spelling (`origin/main`,
   `main`); the default path also derives the remote identity twice.
9. **`ls-remote` tail matching refuses valid branches**: when the remote
   also has `team/main`, a selector `main` or `origin/main` fails as
   malformed output; when it has `x/refs/heads/main`, the default branch
   lookup fails the same way.
10. **A Git failure in `merge-base` is reported as "0 merge bases" with a
    `--base-ref` hint** but untyped, so no flag is actually asked for; a
    repository whose history shares nothing with the base gets this text.
11. **Remote identity normalizes unevenly**: hosts are lowered but paths
    keep their case; relative paths are cleaned but absolute ones are not;
    the digest has no domain prefix.
12. **`publicationRemote` never fails** and accepts any configured name,
    even one that is not a remote.
13. **Vocabulary without a producer**: `Receipt`, `GateRequest` and its
    request records, `NativeGateEvaluation`, `IncidentTarget`,
    `ErrReviewedDeliveryNotOneCommit`, the hooks and `resolvedPrePRRefs`
    have no production user; the gate diagnostics have consumers but no
    production constructor; `Transaction` is only a parameter and its two
    unexported flags are never set. `gate.go` ends with doc comments for
    functions that no longer exist, and the template comment names a
    function that does not exist; neither needs to be reproduced.
14. **`validateSelectedLenses` returns nil outside bounded mode but an
    empty non-nil slice for `low` risk.**
15. **`GitAdvertisedRemoteOutputError.Error` dereferences its receiver**
    (a nil value panics), while the fetch-required error does not, and
    has no `Unwrap`.
16. **`CanonicalizeReviewerResult` checks neither `subject_hash` nor
    `inspection`**; admission does that elsewhere.
17. **Three files are empty** (`receipt_ref.go`, `native_request.go`,
    `publication_range.go`) yet one of them is in the gate write guard's
    scanned set.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_base_mismatch_message_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_gate_denied_message_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_rejected_disposition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_validator_digest_continuity_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/compact_causality_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_ledger_binding_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_target_relation_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_unachievable_lens_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/gate_write_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/pr_command_boundary_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/reviewer_envelope_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/target_status_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
