# Package `internal/reviewtransaction`, unit T7 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`, no build tags):
`artifact_admission.go`, `artifact_subject.go`,
`compact_reviewer_capture.go`, `advisory_disposition.go`. The rest of the
package is not part of the unit and must keep compiling against it; section
6 lists what it, `internal/cli` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

The unit decides whether one reviewer's output may become review evidence,
binds that evidence to an exact identity, stores it in the compact record,
and projects already-decided findings for consumers.

| Part | File | What it does |
|---|---|---|
| Artifact subject | `artifact_subject.go` | the identity of one reviewer execution (lineage, authority revision, frozen Git trees, changed-path manifest, lens slot, optional correction target), its domain-separated self-hash, and the manifest digest |
| Admission | `artifact_admission.go` | the single admission decision for one reviewer result (subject binding, inspection coverage, result shape, finding locations, proof citations, candidate-causal verification and downgrade), the admission record and its validation, the canonical result payload, extraction of one JSON object from transport prose, the free-text "could not inspect" backstop, and the targeted-validator inspection rule |
| Compact capture | `compact_reviewer_capture.go` | the admitted role values stored in `CompactState.AdmittedRoleResults` (lens, refuter, targeted validator), their canonical decoding, the lock-owned compare-and-merge that writes them, readback and re-admission of a lens slot, validator evidence digests, the replay of a rejected validator request, inconclusive validator attempts, and the escalation evidence of an escalated lineage |
| Advisory projection | `advisory_disposition.go` | the named, non-blocking disposition of every frozen finding that did not block an approved, correction-required or escalated lineage, with the fixed explanatory sentences |

Dependencies on other packages: standard library only (section 7).

## 2. Common rules

| Name | Rule |
|---|---|
| SHA identity | `sha256:` + 64 hex digits (`validSHA256`, other file; case is not checked) |
| Git tree | 40 or 64 lowercase hex digits, not all zeros (`validGitTree`, other file) |
| lineage ID | `validateLineageID` (other file): 1–128 bytes of lowercase kebab-case |
| lens | one of `review-risk`, `review-resilience`, `review-readability`, `review-reliability` (`isSupportedLens`, other file) |
| severe | severity exactly `BLOCKER` or `CRITICAL` (`isSevereSeverity`, other file; case-sensitive) |
| finding ID | `artifactFindingID` = `^R[1-4]-[A-Za-z0-9][A-Za-z0-9._-]*$` |
| plain digest | `payloadSHA256(b)` = `"sha256:" + hex(SHA-256(b))`, no domain (also `compactPreservedPayloadDigest`, other file, same formula) |
| domain digest | `"sha256:" + hex(SHA-256(<domain> ‖ 0x00 ‖ <JSON>))` with the domains of section 3 |
| canonical paths | `canonicalPaths` (other file): each path normalized by `normalizeLogicalPath`, sorted, duplicates refused with `duplicate intended-untracked path %q` (that wording is used for every caller), empty input gives a non-nil empty slice |
| canonical strings | `canonicalStrings(values, label)` (other file): each trimmed, empty or NUL-bearing → `<label> must be non-empty`, sorted, duplicates → `duplicate <label> %q`, nil input gives a non-nil empty slice |
| size bound | `compactReviewerResultSizeLimit` = 4 MiB (`4 << 20`, other file) |

All JSON uses `encoding/json` defaults: fields in declaration order, HTML
escaping on (`<` → `<`), nil slices as `null`. Every schema id named
here exists in one version only; no other version is read or written.

## 3. Formats

### 3.1 `ArtifactSubject` (`lsh.review-artifact-subject/v2`)

```go
const ArtifactSubjectSchema = "lsh.review-artifact-subject/v2"

type ArtifactSubject struct {
	Schema                    string `json:"schema"`
	SubjectHash               string `json:"subject_hash"`
	LineageID                 string `json:"lineage_id"`
	AuthorityRevision         string `json:"authority_revision"`
	TargetIdentity            string `json:"target_identity"`
	CandidateDiffSHA256       string `json:"candidate_diff_sha256,omitempty"`
	BaseTree                  string `json:"base_tree,omitempty"`
	CandidateTree             string `json:"candidate_tree,omitempty"`
	ChangedPathManifestSHA256 string `json:"changed_path_manifest_sha256"`
	Lens                      string `json:"lens"`
	SelectedOrder             int    `json:"selected_order"`
	CorrectionTargetIdentity  string `json:"correction_target_identity,omitempty"`
}
```

The type is comparable with `==` and callers rely on that (every field is a
string or int). Its published shape is
`contracts/review-integration/v2/schemas/artifact-subject.schema.json`
(additional properties forbidden, so `candidate_diff_sha256` must stay
empty, which validation enforces). The CLI prints it in start and status
output.

**Subject hash** (`artifactSubjectHash(subject) string`): domain digest
with domain `lsh.review-artifact-subject/v2` over an object with exactly
these keys in this order: `schema`, `lineage_id`, `authority_revision`,
`target_identity`, `base_tree`, `candidate_tree`,
`changed_path_manifest_sha256`, `lens`, `selected_order`,
`correction_target_identity` (this last one omitted when empty).
`subject_hash` and `candidate_diff_sha256` are excluded; the trees are
always present, even when empty; the `schema` value is the subject's own
field, not the constant. A marshal error is ignored (it cannot occur).

Example (the contract test's subject): lineage `review-contract`, revision
`sha256:2…2`, target `sha256:3…3`, base tree `a`×40, candidate tree `b`×40,
manifest `sha256:4…4`, lens `review-reliability`, order 1. Pre-image:

```json
{"schema":"lsh.review-artifact-subject/v2","lineage_id":"review-contract","authority_revision":"sha256:2222222222222222222222222222222222222222222222222222222222222222","target_identity":"sha256:3333333333333333333333333333333333333333333333333333333333333333","base_tree":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","changed_path_manifest_sha256":"sha256:4444444444444444444444444444444444444444444444444444444444444444","lens":"review-reliability","selected_order":1}
```

Hash `sha256:116ad589503ad8e07dc52583de2333ef7bffa7544f07c8ce9521843fb7041202`;
with correction target `sha256:5…5` (key appended last)
`sha256:5777e9c536ed3238322eb034a8197cfe7c75fe930cb5a5569a06ccd7f24d0a74`.
The subject's own JSON puts `subject_hash` second and omits empty
`candidate_diff_sha256`, trees and correction target.

### 3.2 Changed-path manifest digest

`ChangedPathManifestDigest(entries []ChangedPathManifestEntry) (string, error)`:
`ValidateChangedPathManifest(entries)` first (other file; nil →
`frozen candidate changed-path manifest is missing`, unsorted or duplicate
paths → `frozen candidate changed-path manifest is not canonical`, entry
errors as that file defines); then the domain digest with domain
`lsh.review-changed-path-manifest/v1` over `json.Marshal(entries)` (an
array, entry fields `path`, `status`, `old_mode`, `new_mode`, `deleted`,
`type_changed`, `mode_only`, `intended_untracked`, `generated` omitted when
false). Examples:

- `[{internal/a.go, M, 100644, 100644}, {internal/b.go, A, 000000, 100644}]`
  → pre-image
  `[{"path":"internal/a.go","status":"M","old_mode":"100644","new_mode":"100644","deleted":false,"type_changed":false,"mode_only":false,"intended_untracked":false},{"path":"internal/b.go","status":"A","old_mode":"000000","new_mode":"100644","deleted":false,"type_changed":false,"mode_only":false,"intended_untracked":false}]`
  → `sha256:a8eae5cb57b058bd4d8cee8822477d6d4f43c74e4787e8cff0c9bad45372d7c4`;
- empty slice → pre-image `[]` →
  `sha256:71e8d93aae0e05fc570092b94f5b19beb06e964fc8ab4f2a26cb02f619d69d59`.

### 3.3 Admission types

```go
const ArtifactAdmissionSchema = "lsh.review-artifact-admission/v1"

type ArtifactAdmissionDecision string
const (
	ArtifactAdmissionCompleted       ArtifactAdmissionDecision = "completed"
	ArtifactAdmissionIncomplete      ArtifactAdmissionDecision = "incomplete"
	ArtifactAdmissionAmbiguous       ArtifactAdmissionDecision = "ambiguous"
	ArtifactAdmissionOutOfScope      ArtifactAdmissionDecision = "out_of_scope"
	ArtifactAdmissionBindingMismatch ArtifactAdmissionDecision = "binding_mismatch"
)

type ArtifactInspectionStatus string
const (
	ArtifactInspectionCompleted   ArtifactInspectionStatus = "completed"
	ArtifactInspectionUnavailable ArtifactInspectionStatus = "unavailable"
)

type ArtifactInspection struct {
	Status ArtifactInspectionStatus `json:"status"`
	Paths  []string                 `json:"paths"`
	Reason string                   `json:"reason,omitempty"`
}

type ValidationInspectionStatus string
const (
	ValidationInspectionCompleted   ValidationInspectionStatus = "completed"
	ValidationInspectionUnavailable ValidationInspectionStatus = "unavailable"
)

type ValidationInspection struct {
	Status ValidationInspectionStatus `json:"status"`
	Reason string                     `json:"reason,omitempty"`
}

type ArtifactAdmissionCausalDowngrade struct {
	FindingID string `json:"finding_id"`
	Reason    string `json:"reason"`          // always "unverified_location"
}

type ArtifactAdmission struct {
	Schema                    string                             `json:"schema"`
	Decision                  ArtifactAdmissionDecision          `json:"decision"`
	SubjectHash               string                             `json:"subject_hash"`
	RawSHA256                 string                             `json:"raw_sha256"`
	CanonicalSHA256           string                             `json:"canonical_sha256"`
	ResultHash                string                             `json:"result_hash,omitempty"`
	CandidateCausalFindingIDs []string                           `json:"candidate_causal_finding_ids"`
	DowngradedCausalFindings  []ArtifactAdmissionCausalDowngrade `json:"downgraded_causal_findings,omitempty"`
	Diagnostic                string                             `json:"diagnostic,omitempty"`
}

type EvidenceDerivationStatus string
const (
	EvidenceDerivationComplete EvidenceDerivationStatus = "complete"
	EvidenceDerivationDegraded EvidenceDerivationStatus = "degraded"
)

type ArtifactAdmissionRequest struct {
	ExpectedSubject           ArtifactSubject
	FrozenContext             FrozenCandidateContext
	CanonicalSubjectHash      string
	Inspection                ArtifactInspection
	Result                    LensResult
	CandidateCausalFindingIDs []string
	EvidenceDerivation        EvidenceDerivationStatus // zero value behaves as complete
	EvidenceDerivationReason  string
	RawPayload                []byte
	CanonicalPayload          []byte
}

type ArtifactAdmissionDiagnostic struct {
	Code             string `json:"code"`
	FindingID        string `json:"finding_id,omitempty"`
	Location         string `json:"location,omitempty"`
	Reason           string `json:"reason"`
	MissingPathCount int    `json:"missing_path_count,omitempty"`
	ForeignPathCount int    `json:"foreign_path_count,omitempty"`
}

type ArtifactAdmissionError struct {
	Admission  ArtifactAdmission
	Diagnostic *ArtifactAdmissionDiagnostic
	cause      error   // unexported; returned by Unwrap
}

type InspectionCoverageError struct {
	MissingPathCount int
	ForeignPathCount int
}
```

A completed admission example (JSON as stored inside the admitted envelope):

```json
{"schema":"lsh.review-artifact-admission/v1","decision":"completed","subject_hash":"<subject hash>","raw_sha256":"sha256:7…7","canonical_sha256":"sha256:8…8","result_hash":"sha256:9…9","candidate_causal_finding_ids":["R1-a","R2-b"]}
```

A refused admission keeps `candidate_causal_finding_ids` as `null` and
carries `diagnostic`. The admitted-result envelope's published shape is
`contracts/review-integration/v1/schemas/admitted-result.schema.json`.

**`(*ArtifactAdmissionError).Error()`**:
`reviewer artifact admission <decision>: <admission.Diagnostic>`, and when
`Diagnostic` is non-nil, `; admission_diagnostic=<json.Marshal(Diagnostic)>`
appended. `Unwrap` returns the unexported cause (nil when none).

**`(*InspectionCoverageError).Error()`**: `reviewer inspection coverage:
<reason>=<count>`, where reason is `missing_and_foreign_inspection_paths`
when both counts are positive, `missing_frozen_manifest_paths` when only
missing is positive, otherwise `foreign_inspection_paths`; count is the
missing count whenever it is positive, else the foreign count. Examples:
(2,0) → `…missing_frozen_manifest_paths=2`; (0,3) →
`…foreign_inspection_paths=3`; (2,3) →
`…missing_and_foreign_inspection_paths=2`; (0,0) →
`…foreign_inspection_paths=0`. `inspectionCoverageDiagnostic(c)` is
`{code: "inspection_coverage", reason: <reason>, missing_path_count,
foreign_path_count}`, e.g. (1,2) →
`{"code":"inspection_coverage","reason":"missing_and_foreign_inspection_paths","missing_path_count":1,"foreign_path_count":2}`.

### 3.4 Canonical reviewer result payload

```go
type compactProviderReviewerResult struct {
	SubjectHash string             `json:"subject_hash"`
	Inspection  ArtifactInspection `json:"inspection"`
	Lens        string             `json:"lens,omitempty"`
	Findings    []Finding          `json:"findings"`
	Evidence    []string           `json:"evidence"`
}
```

`CanonicalReviewerResultPayload(subjectHash, inspection, result) ([]byte, error)`:
canonical paths of `inspection.Paths` (error returned); JSON of the struct
above with the inspection rebuilt as `{Status, sorted Paths}` only (the
inspection `reason` is always dropped), `lens`, `findings` and `evidence`
from the result (its `result_hash` is not included); then one LF. Example:
subject `sha256:1…1`, inspection `completed` with paths `b.go, a.go` and
reason `dropped`, lens `review-risk`, one finding `{id R1-a, severity
WARNING}`, evidence `["<e>"]` →

```text
{"subject_hash":"sha256:1111111111111111111111111111111111111111111111111111111111111111","inspection":{"status":"completed","paths":["a.go","b.go"]},"lens":"review-risk","findings":[{"id":"R1-a","severity":"WARNING"}],"evidence":["<e>"]}
```

plus LF; its plain digest is
`sha256:b670f66aeb6e219d28d103c531ff25c32ab8d7b713dc7a1afeb55da950aa951d`.
Zero inputs give
`{"subject_hash":"","inspection":{"status":"","paths":[]},"findings":null,"evidence":null}` + LF.

`CanonicalSHA256` of an admission is the plain digest of such bytes
(including the LF). `RawSHA256` is the plain digest of the raw reviewer
bytes as received.

### 3.5 Admitted role values

```go
const AdmittedReviewerResultSchema = "lsh.review-admitted-result/v2" // other file

type compactAdmittedReviewerResult struct {      // the lens role value
	Schema    string            `json:"schema"`
	Subject   ArtifactSubject   `json:"subject"`
	Admission ArtifactAdmission `json:"admission"`
	Result    json.RawMessage   `json:"result"`  // the canonical payload of 3.4 without its LF
}

type compactAdmittedRefuterValue struct {
	Results []EvidenceResult `json:"results"`
}

type compactAdmittedTargetedValidatorValue struct {
	Outcome  string                            `json:"outcome"`          // "passed" | "failed"
	Evidence *CompactTargetedValidatorEvidence `json:"evidence,omitempty"`
}
```

Each value lives in a `CompactAdmittedRoleResult` (other file:
`role`, `lens` omitempty, `selected_order` omitempty, `target_identity`,
`capture_phase_revision`, `request_hash` omitempty, `artifact_digest`,
`result_hash` omitempty, `value`) of `CompactState.AdmittedRoleResults`.
The stored `value` is the compacted JSON (`canonicalCompactRoleValue`);
because the record file is written indented (`makeCompactRecord`, other
file), a value read back from disk carries indentation, and every
comparison compacts it first. `artifact_digest` = plain digest of
`<compact value> + LF`. Example: refuter value `{"results":[]}` →
digest of `{"results":[]}\n`.

Lens entry: role `lens`, the subject's lens and order, target = subject
target identity, phase = the expected revision, no request hash,
`result_hash` = the admitted result hash. Refuter and validator entries:
role, target, phase, request hash, digest, value; no lens, order 0, no
result hash.

### 3.6 Targeted-validator evidence

```go
type CompactTargetedValidatorCheckEvidence struct {
	Passed      bool         `json:"passed"`
	Evidence    []string     `json:"evidence"`
	Regressions []Regression `json:"regressions,omitempty"`
}

type CompactTargetedValidatorEvidence struct {
	TargetedValidationRequestHash string                                `json:"targeted_validation_request_hash"`
	CorrectionTargetIdentity      string                                `json:"correction_target_identity"`
	OriginalCriteria              CompactTargetedValidatorCheckEvidence `json:"original_criteria"`
	CorrectionRegression          CompactTargetedValidatorCheckEvidence `json:"correction_regression"`
	FollowUps                     []FollowUp                            `json:"follow_ups"`
}
```

**Check digests** (`compactTargetedValidatorEvidenceHashForDomain(domain, check)`):
`"sha256:" + hex(SHA-256("lsh.facade-" + domain + "/v1" ‖ 0x00 ‖ json.Marshal(check)))`.
`(CompactTargetedValidatorEvidence).CheckDigests()` returns the digests
with domains `original-criteria` and `correction-regression`, i.e.
`lsh.facade-original-criteria/v1` and `lsh.facade-correction-regression/v1`.
The CLI computes the same digests on its side (`facadeValueHash` in
`internal/cli/review_facade.go`), so the formula is shared contract.
Examples:

- `{"passed":true,"evidence":["ok"]}` under original-criteria →
  `sha256:4fa596ffeaf8dd3f95d8e681453a80734dd10c76ae5e4b058cc446eb51e8f841`;
- `{"passed":false,"evidence":["observed"],"regressions":[{"location":"a.go:1","claim":"c","proof_refs":["p"]}]}`
  under correction-regression →
  `sha256:3a3f6c9dbaf70a75c56ffd8616947fff944266d8ad31944804815c95d28da6f5`;
- a zero check encodes as `{"passed":false,"evidence":null}`.

### 3.7 Escalation evidence

```go
type CompactEscalationEvidence struct {
	Cause           string           `json:"cause"`
	FindingIDs      []string         `json:"finding_ids"`
	RefuterOutcomes []EvidenceResult `json:"refuter_outcomes,omitempty"`
}
```

Causes: `targeted_validator_rejected`, `correction_budget_exceeded`,
`unknown_causality`, `insufficient_evidence`, `missing_refuter_outcome`,
`unresolved_severe_findings`. The CLI publishes it in status and the
last-event closure.

### 3.8 Advisory and non-blocking projections

```go
type AdvisoryDisposition string
const (
	AdvisoryInformational AdvisoryDisposition = "informational"
	AdvisoryFollowUp      AdvisoryDisposition = "follow_up"
	AdvisoryRefuted       AdvisoryDisposition = "refuted"
)

type AdvisoryFinding struct {
	ID          string              `json:"id"`
	Lens        string              `json:"lens,omitempty"`
	Location    string              `json:"location,omitempty"`
	Severity    string              `json:"severity"`
	Disposition AdvisoryDisposition `json:"disposition"`
}
type AdvisoryFindingSet struct {
	Statement string            `json:"statement"`
	Findings  []AdvisoryFinding `json:"findings"`
}

type NonBlockingFinding struct {
	ID          string              `json:"id"`
	Lens        string              `json:"lens,omitempty"`
	Location    string              `json:"location,omitempty"`
	Severity    string              `json:"severity"`
	Disposition AdvisoryDisposition `json:"disposition"`
	Claim       string              `json:"claim"`
}
type NonBlockingFindingSet struct {
	Statement string               `json:"statement"`
	Findings  []NonBlockingFinding `json:"findings"`
}
```

`AdvisoryStatement` (exact):

```text
This review is approved and its receipt stands. Every finding listed here is non-blocking: none opened a correction, none reopens this review, and no correction transition is offered for this candidate. Treat them as separate later work, never as a reason to re-run review on this candidate.
```

`NonBlockingStatement` (exact, backticks included):

```text
Every finding listed here is non-blocking: it is not a finding to correct and not an unresolved finding that stopped this review, and it needs no correction in this review. A `follow_up` finding is separate later work; a `refuted` finding needs none.
```

Published as `advisory_findings` in
`contracts/review-integration/v2/schemas/last-event-closure.schema.json`
and `non_blocking_findings` in `status-v9.schema.json`.

### 3.9 Transient types

```go
type CompactReviewerResultSlot struct {   // never persisted
	Occupied bool
	Payload  []byte   // the compact lens value plus LF
	Digest   string   // the entry's artifact_digest
}

type CompactAdmittedReviewerCapture struct {
	LensResult                       // embedded admitted result
	Slot      CompactReviewerResultSlot
	Subject   ArtifactSubject
	Admission ArtifactAdmission
}

type CompactAdmittedReviewerResultRequest struct {
	ExpectedRevision          string
	TargetIdentity            string
	FrozenContext             FrozenCandidateContext
	ArtifactSubject           ArtifactSubject
	Inspection                ArtifactInspection
	Result                    LensResult
	CandidateCausalFindingIDs []string
	RawPayload                []byte
	PreparePublication        func(CompactState) error
}

type CompactAdmittedRefuterResultRequest struct {
	ExpectedRevision, TargetIdentity, RequestHash string
	Payload                                       []byte
	PreparePublication                            func(CompactState) error
}

type CompactAdmittedTargetedValidatorResultRequest struct {
	ExpectedRequest    TargetedValidationRequest
	Payload            []byte
	Evidence           *CompactTargetedValidatorEvidence
	Validation         *ScopedValidationResult
	PreparePublication func(CompactState, TargetedValidationRequest) error
	Complete           func(*CompactState) error
}
```

(Field order of the refuter request: `ExpectedRevision`, `TargetIdentity`,
`RequestHash`, `Payload`, `PreparePublication`.)

## 4. Behavior

### 4.1 Building and validating a subject

`NewArtifactSubject(state, revision, frozen, lens, order, correction) (ArtifactSubject, error)`
returns a zero subject with the first failing check's error:

1. Invalid `state.LineageID`, invalid `revision` or invalid
   `state.InitialSnapshot.Identity` → `artifact subject authority binding
   is incomplete`.
2. `order` outside `state.SelectedLenses`, the slot's lens ≠ `lens`, or
   `lens` unsupported → `artifact subject does not bind a selected lens
   slot`.
3. Non-empty `correction` that is not a SHA identity → `artifact subject
   correction identity is invalid`.
4. Either frozen tree invalid, or ≠ the snapshot's `BaseTree` /
   `CandidateTree` → `artifact subject trees do not match the frozen
   snapshot`.
5. `ChangedPathManifestDigest(frozen.ChangedPathManifest)` error returned
   unchanged.
6. The manifest's paths, in order, must deep-equal
   `state.InitialSnapshot.Paths` (nil and empty differ) → else `artifact
   subject manifest does not match the frozen snapshot paths`.

Then the subject is `{schema constant, lineage, revision, target = snapshot
identity, frozen trees, manifest digest, lens, order, correction}`, its hash
set, and `ValidateArtifactSubject` is returned with it (it always passes).

`ValidateArtifactSubject(subject) error`, first failure wins:

| Check | Error |
|---|---|
| lineage, authority revision, target, manifest digest, lens, order ≥ 0, non-empty correction target | `artifact subject identity is incomplete` |
| schema = constant | `artifact subject schema is unsupported` |
| `candidate_diff_sha256` empty and both trees valid | `artifact subject tree identity is incomplete` |
| `subject_hash` is a SHA identity equal to the recomputed hash | `artifact subject hash does not match its binding` |

It never consults the repository.

### 4.2 `AdmitArtifact(ctx, request) (LensResult, ArtifactAdmission, error)`

The admission starts as `{schema, subject_hash = expected subject hash,
raw_sha256 = plain digest of RawPayload, canonical_sha256 = plain digest of
CanonicalPayload}` and those four fields are set on every return. A refusal
returns a zero `LensResult`, the admission with `decision` and
`diagnostic`, and an `*ArtifactAdmissionError` carrying that admission
(and, where noted, a structured diagnostic and a cause). `C` below is the
continuation sentence
`the rejected admission did not consume the lens slot, so re-run the lens and invoke lsh review capture-result again on the same lineage`
(`artifactRecaptureContinuation`).

Steps, first failure wins:

1. `ValidateArtifactSubject(expected)` → binding_mismatch, diagnostic = its
   error text.
2. Raw or canonical payload empty → incomplete `raw and canonical reviewer
   payloads are required`.
3. `CanonicalSubjectHash` empty → incomplete `canonical reviewer result
   omitted the provider-owned artifact subject`.
4. ≠ expected subject hash → binding_mismatch `canonical reviewer result
   carries a different artifact subject: expected <expected subject hash>`.
5. Frozen trees ≠ subject trees → binding_mismatch `frozen candidate trees
   do not match the artifact subject`.
6. Manifest digest of the frozen manifest fails or ≠ subject's →
   binding_mismatch `frozen changed-path manifest does not match the
   artifact subject`.
7. Inspection status `unavailable` → incomplete `reviewer declared
   inspection unavailable: <trimmed reason, or "no reason given">; C`.
8. Status not `completed` (exact, case-sensitive) → incomplete `reviewer
   did not report completed candidate inspection`.
9. Coverage (4.4): non-canonical inspected paths → out_of_scope `reviewer
   inspection paths are not canonical candidate paths`; a non-canonical
   manifest also lands here. A coverage gap → structured diagnostic of 3.3,
   cause = the coverage error; out_of_scope `reviewer inspection includes
   paths outside the frozen candidate` when any foreign path, else
   incomplete `reviewer inspection did not cover the complete frozen path
   manifest`.
10. `canonicalReviewerResult(request.Result, expected.Lens)` (other file):
    a `*reviewerResultShapeError` → its decision and message; another error
    → incomplete with its text.
11. Frozen path lookup (4.6): failure → binding_mismatch `frozen repository
    path lookup is unavailable`. The lookup's cleanup runs on return.
12. Evidence backstop: for each canonical evidence line, if 4.8 recognizes
    it → incomplete
    `reviewer evidence reports the candidate could not be inspected even though inspection.status is "completed"; declare inspection.status: "unavailable" with a non-empty inspection.reason instead of describing the failure only in evidence: C`.
    Evidence is otherwise free prose and never checked against paths.
13. For each canonical finding, in order:
    - an ID already seen → ambiguous `reviewer result repeats a finding ID`;
    - `parseFindingLocation(location)` (other file) fails → out_of_scope
      `reviewer finding location is invalid`, diagnostic
      `findingAdmissionDiagnostic("invalid_finding_location", id, location,
      <typed reason or "invalid_location">)`, cause = the parse error;
    - location path not in the manifest paths: resolve it as a basename
      (4.5); a resolver error → binding_mismatch `frozen repository path
      lookup failed`; not unique or not a manifest path → out_of_scope
      `reviewer finding location is outside the frozen candidate`. The
      location is never rewritten;
    - each proof ref through `referenceOutsideRepository` (4.5) with the
      frozen lookup: lookup error → binding_mismatch `frozen repository path
      lookup failed`; outside → out_of_scope `reviewer proof references a
      path outside the frozen repository`, diagnostic
      `findingAdmissionDiagnostic("proof_path_out_of_scope", id, offender,
      "unknown_or_malformed_repository_path")`, cause
      `outOfScopeCitationCause(<diagnostic location>)`;
    - a severe finding whose causal disposition is `introduced`,
      `behavior_activated` or `worsened` is a self-claimed candidate-causal
      finding.
14. Canonicalize the self-claimed IDs and `request.CandidateCausalFindingIDs`
    (label `candidate-causal finding id`); an error → incomplete with its
    text (e.g. `candidate-causal finding id must be non-empty`).
15. Every verified ID must be self-claimed, else out_of_scope
    `verified candidate-causal finding IDs are not a subset of the reviewer's self-claimed candidate-causal findings`,
    diagnostic `findingAdmissionDiagnostic("candidate_causality_unclaimed_id",
    id, "", "id_not_self_claimed_by_finding")`, no cause.
16. Self-claimed IDs not verified become downgrades `{id,
    "unverified_location"}` in sorted order. Any downgrade with
    `EvidenceDerivation == degraded` → out_of_scope
    `candidate-causal findings cannot be downgraded because their changed-line evidence derivation is degraded: <trimmed EvidenceDerivationReason, or "repository-derived changed-line evidence could not be fully resolved for this candidate">; C`,
    diagnostic for the first downgraded ID with code
    `candidate_causality_evidence_degraded`, reason
    `evidence_derivation_degraded`, no cause.
17. With downgrades: set each downgraded finding's causal disposition to
    `unknown` in the canonical copy (the caller's result is untouched),
    recompute `ResultHash = LensResultHash(canonical)` (other file, domain
    `lsh.lens-result/v1`), and set `canonical_sha256` to the plain digest of
    `CanonicalReviewerResultPayload(CanonicalSubjectHash, request.Inspection,
    canonical)` (its error → incomplete with the text). Without downgrades
    `canonical_sha256` stays the digest of the caller's canonical payload.
18. Success: decision completed, `result_hash` = canonical result hash,
    `candidate_causal_finding_ids` = the canonical verified IDs (non-nil),
    `downgraded_causal_findings` only when any; returns the canonical result.

### 4.3 `(ArtifactAdmission).Validate(subject, canonicalPayload) error`

First failure wins:

| Check | Error |
|---|---|
| schema, decision completed, subject hash equals `subject.SubjectHash`, raw / canonical / result hashes are SHA identities, IDs non-nil, diagnostic blank after trimming | `artifact admission is not a completed binding` |
| IDs equal their canonical form (trimmed, sorted, unique) | `artifact admission candidate-causal finding IDs are not canonical` |
| each ID matches `artifactFindingID` | `artifact admission candidate-causal finding ID is invalid` |
| each downgrade: valid ID, reason `unverified_location`, not among the IDs | `artifact admission downgraded causal finding is invalid` |
| downgrade IDs canonical (sorted, unique) | `artifact admission downgraded causal finding IDs are not canonical` |
| with downgrades only: `canonical_sha256` = plain digest of `canonicalPayload` | `artifact admission canonical digest does not match the downgraded canonical payload` |
| `ValidateArtifactSubject(subject)` | its error |

Without downgrades `canonicalPayload` is ignored (nil is fine).

### 4.4 Coverage and finding diagnostics

`validateCompleteInspectionCoverage(paths, manifest) (*InspectionCoverageError, error)`:
canonical paths of the inspected list (error → `(nil, err)`); canonical
paths of the manifest (error → `(nil, frozen changed-path manifest is not
canonical)`); foreign = inspected not in the manifest, missing = manifest
not inspected; none → `(nil, nil)`; else the same coverage value as both
results.

`findingAdmissionDiagnostic(code, id, location, reason)`: ID trimmed and
blanked when longer than 128 bytes or not matching `artifactFindingID`;
location through `safeAdmissionLocation`; code and reason as given.

`safeAdmissionLocation(code, value, reason) string` returns the trimmed
value only when all hold, else `""`:

- at most 256 bytes, valid UTF-8, no control character, exactly one `:`;
- the part before `:` passes `normalizeLogicalPath` (the normalized form is
  not compared); the part after matches `^[A-Za-z0-9+,.-]*$`;
- code `candidate_causality_unproven`: reason
  `line_not_changed_by_candidate` and `parseFindingLocation` succeeds;
- code `proof_path_out_of_scope`: reason
  `unknown_or_malformed_repository_path` and the location parses;
- any other code: code `invalid_finding_location`, the location fails
  with a `*FindingLocationError` whose reason equals `reason`.

Examples: `invalid_finding_location`, `a.go:0`, `line_must_be_positive` →
kept; same with reason `other` → dropped; `proof_path_out_of_scope`,
`missing/old.go:3` → kept; `/etc/passwd:3`, `a.go:3:4`, `a.go:3;` →
dropped; code `other` → always dropped.

`NewArtifactLocationAdmissionError(id, location, cause) error`: an
`*ArtifactAdmissionError` with admission `{decision out_of_scope,
diagnostic "reviewer finding location is invalid"}` (no schema, no
hashes), structured diagnostic `findingAdmissionDiagnostic(
"invalid_finding_location", id, location, <typed reason or
"invalid_location">)` and the cause. Example text:

```text
reviewer artifact admission out_of_scope: reviewer finding location is invalid; admission_diagnostic={"code":"invalid_finding_location","finding_id":"R3-001","location":"internal/a.go:0","reason":"line_must_be_positive"}
```

`outOfScopeCitationCause(token)`: empty → `reviewer citation names an
unknown or malformed repository path`; else `reviewer citation %q names an
unknown or malformed repository path`.

### 4.5 Citation grammar

`artifactReferenceTokens(value) []artifactReferenceToken` (`{value string;
quoted bool}`): scans runes. A `'`, `"` or backtick ends the current bare
token; if the same quote character appears later, the text between them is
one quoted token (skipped when empty) and scanning resumes after the
closing quote; an unmatched quote is dropped. Unicode white space ends a
bare token. Example: ``see (a.go:1), `b c:2` 'x' "" ` d.go:3`` →
`see`, `(a.go:1),`, quoted `b c:2`, quoted `x`, `d.go:3`.

`artifactRepositoryPathReference(token) (path string, malformed bool)`:

1. Bare tokens lose leading `([{<` and trailing `)]}>.,;!?` characters.
2. Split at the last `:`; none, at position 0, or nothing after → not a
   reference.
3. A head without `/` made only of digits and dots (host:port such as
   `127.0.0.1:8000`) → not a reference.
4. The suffix must be all ASCII digits with at least one non-zero digit
   (so `a.go:0`, `a.go:00` and ranges `a.go:1-3` are not references).
5. A head containing `://` → not a reference.
6. The head must be path-like: quoted, or containing `/` or `.` (so
   `status:500` and bare `Makefile:3` are not references, quoted
   `Makefile:3` is).
7. `normalizeLogicalPath(head)` failing or differing from the head →
   malformed (`./a.go:3`, `a//b.go:3`, `/abs/a.go:3`); else the head is the
   path.

`api.example.test:8000` is treated as a path reference.

`candidateBasenameResolver(manifest) func(name) (resolved string, unique bool, err error)`:
indexes the basename of every manifest path that has a directory part
(root-level paths are not indexed); a basename shared by two different
paths becomes ambiguous. The function answers only names without `/`:
exactly one indexed path → `(path, true, nil)`; anything else →
`("", false, nil)`. It never returns an error.

`referenceOutsideRepository(value, lookup, resolve) (outside, offender, err)`:
for each token: malformed → `(true, raw token, nil)`; not a reference →
skip; `lookup(path)` true → next; error → `(false, "", err)`; otherwise
`resolve(path)`: error returned, not unique → `(true, raw token, nil)`;
unique → `lookup(resolved)`: error returned, false → `(true, raw token,
nil)`. No offender → `(false, "", nil)`. The offender is the token's value
before punctuation trimming (e.g. `(missing/old.go:3)`).

### 4.6 Frozen repository path lookup

`newFrozenRepositoryPathLookup(ctx, frozen) (*frozenRepositoryPathLookup, cleanup func(), error)`:
nil context, empty unexported `frozen.repositoryRoot`, or an invalid base
or candidate tree → `frozen repository identity is incomplete`; then the
context error; then `isolatedImmutableTreeGit(ctx, root)` (other file;
error returned). Trees to search: base, then candidate when it differs.
Cleanup calls the isolation's cleanup and ignores its error. On failure a
no-op cleanup is returned.

`(*frozenRepositoryPathLookup).contains(path) (bool, error)`: answers from
a per-lookup cache; else for each tree runs `git ls-tree -z --full-tree
<tree> -- :(literal)<path>` through `runGitLimited` with the isolation
environment and an output cap of `len(path) + len("160000 commit ") + 64 +
2` bytes (errors returned uncached). Empty output → next tree. Otherwise
the output must be `<mode> <type> <oid>\t<path>\x00` with a valid tree-ish
object id, else `literal repository path lookup returned a non-exact
result`. `040000 tree` → next tree (directories do not count).
`100644 blob`, `100755 blob`, `120000 blob`, `160000 commit` → cached true.
Any other mode/type → `literal repository path lookup returned an invalid
file entry`. No tree has it → cached false.

### 4.7 `ExtractBoundedSingleJSONObject(payload, limit) ([]byte, ArtifactAdmissionDecision, error)`

1. `limit <= 0`, empty payload or longer than `limit` → `(nil, incomplete,
   "reviewer payload is empty or exceeds the native bound")`.
2. Scan bytes. Outside any object only `{` matters: it starts an object at
   depth 1. Inside an object, string state is tracked (backslash escapes
   one byte); outside strings `[`/`]` are counted, `{` deepens, `}`
   shallows; returning to depth 0 closes a fragment, which becomes a
   candidate only when `json.Unmarshal` into a map succeeds with a non-nil
   map (an invalid fragment is silently skipped). Every structural byte
   counted records `lastStructuralEnd = index + 1`.
3. Still open at the end and no candidate: try the tagged-prose rule
   (below); a result → `(clone, completed, nil)`.
4. Still open, or no candidate → `(nil, incomplete, "reviewer payload
   contains no complete JSON object: <census>")`, where census is
   `no object start was found in <len> bytes` when no object opened, else
   `<N object(s)> opened, <closed> closed; <N array(s)> opened, <closed>
   closed; scan ended at byte <lastStructuralEnd>` (`1 object`, `2
   objects`, `0 arrays`, `1 array`).
5. More than one candidate → `(nil, ambiguous, "reviewer payload contains
   multiple JSON objects")`.
6. One → a fresh copy of the trimmed fragment, completed, nil.

Tagged-prose rule (`objectAfterTaggedProse(payload, openBrace)`): after
trimming leading space, tab, CR, LF the payload starts with `<`; the tag up
to the first `>` is non-empty lowercase ASCII letters; the rest contains
`</tag>`; the still-open brace lies before that closing tag; the text after
the closing tag, trimmed, starts with `{` and is valid JSON as a whole →
that text; otherwise nothing.

Examples: `x {bad} {"a":[1]} y` → `{"a":[1]}`; `{"a":1} {"b":[` →
`…2 objects opened, 1 closed; 1 array opened, 0 closed; scan ended at byte
14`; `  <think>if x {</think>\n{"a":1}\n` → `{"a":1}`; the same with
trailing prose after the object, or an uppercase tag, → incomplete.

### 4.8 Inspection failure wording

`evidenceReportsUnavailableInspection(value) bool`: lowercases the value,
collapses all white-space runs to one space, and reports whether it
contains any of these phrases:

```text
inspection blocked | inspection was blocked | access denied | permission denied
candidate unavailable | candidate was unavailable | immutable candidate unavailable
could not inspect | unable to inspect | was not inspected | not inspected
could not be inspected | cannot be inspected | can not be inspected
was not able to be inspected | were not able to be inspected
no candidate contents were available | no candidate content was available
read denied | denied by filesystem | cannot read diff | cannot read manifest
could not read the candidate | unable to read the candidate
```

A bare `unavailable` never matches.

`ValidationCheckInconclusive(inspection *ValidationInspection, evidence []string) (bool, error)`:
non-nil inspection decides alone: `completed` → `(false, nil)`;
`unavailable` → `(true, nil)` (the reason is not checked here); any other
status →

```text
targeted validator inspection.status %q is invalid; the only admitted values are "completed" and "unavailable"; rerun lsh review capture-validation --execute=true with a corrected result
```

with `false`. Nil inspection → true when any evidence line matches the
phrase list, else false, never an error.

### 4.9 Role value decoding

`canonicalCompactRoleValue(value) (json.RawMessage, error)`: `json.Compact`
(its error returned unchanged, e.g. `unexpected end of JSON input`,
`invalid character '{' after top-level value`); an empty result →
`admitted role value is empty`; returns a fresh copy.

`decodeCompactAdmittedRoleValue(value, target any) error`: compact; decode
into `target` with unknown fields refused (decoder error returned, e.g.
`json: unknown field "x"`); a second value → `admitted role value must
contain exactly one object`; `json.Marshal(target)` must equal the compact
bytes exactly → else `admitted role value is not canonical` (so key order,
omitted empty fields and escaping must match the Go encoding).

`decodeCompactAdmittedReviewerValue(value)`: the same steps for the lens
envelope, with texts `admitted reviewer value must contain exactly one
object` and `admitted reviewer value is not canonical`. The raw `result`
is re-emitted verbatim, so only the envelope's own shape can fail the
canonical check.

`decodeCompactAdmittedRefuterValue(value) ([]EvidenceResult, error)`: any
decode failure or `results: null` → `admitted refuter value is invalid`;
returns a copy of the results.

`decodeCompactAdmittedTargetedValidatorValue(value)`: any decode failure
or an outcome other than `passed`/`failed` → `admitted targeted-validator
value is invalid`. `{"outcome":"failed","evidence":null}` is refused (not
canonical).

### 4.10 Lens capture (`(CompactStore).CaptureAdmittedReviewerResult(ctx, request) (CompactAdmittedReviewerCapture, error)`)

Every failure returns a zero capture. Before any lock:

1. Nil context → `capture admitted reviewer result context is nil`;
   context error returned.
2. Expected revision or target not a SHA identity, or target ≠ subject
   target → `capture admitted reviewer result requires an exact capture
   phase and target`.
3. `ValidateArtifactSubject(request.ArtifactSubject)` error returned.
4. Subject authority revision ≠ expected revision, or `Result.Lens` ≠
   subject lens → `reviewer result does not bind the requested capture
   phase lens`.
5. Raw payload empty or larger than 4 MiB → `raw reviewer result is empty
   or outside the native size bound`.
6. Canonical inspection paths (error returned; the inspection keeps its
   `reason`); `CanonicalCompactLensResult(request.Result)` (other file;
   error returned). Canonical payload = JSON of the provider struct
   `{subject hash, canonical inspection (with reason), subject lens,
   canonical findings, canonical evidence}` + LF.
7. `store.LoadContext(ctx)` (error returned). The state must be
   `reviewing` with capture phase = expected revision, initial snapshot
   identity = target, and the subject's order inside the selected lenses
   naming the subject's lens → else `capture binding does not match the
   current reviewing authority`.
8. `SnapshotBuilder{Repo: store.repo}.FrozenCandidateContext(ctx,
   initial snapshot)` (error returned); `NewArtifactSubject(state, expected
   revision, that context, subject lens, order, subject correction target)`
   (error returned).
9. The rebuilt context must deep-equal `request.FrozenContext` → else
   `reviewer frozen context does not match repository authority`; the
   rebuilt subject must equal the request's → else `reviewer artifact
   subject does not match the frozen authority`.
10. `AdmitArtifact` with the rebuilt subject and context, canonical subject
    hash = the subject hash, the canonical inspection and result, the
    verified IDs, the raw payload and the canonical payload (no evidence
    derivation status, so never degraded). Its error returned unchanged.
11. With downgrades the canonical payload is replaced by
    `CanonicalReviewerResultPayload(subject hash, canonical inspection,
    admitted)` (which drops the inspection reason).
12. Envelope = JSON `{schema: AdmittedReviewerResultSchema, subject,
    admission, result: <canonical payload without LF>}` + LF; longer than
    4 MiB → `admitted reviewer result exceeds the native size bound`.
    Value = compacted envelope; entry as in 3.5.
13. Merge (below).

**Lens merge** (`mergeAdmittedLensResult`):

1. `store.acquireReadMaintenance(ctx)` (other file; error returned; a
   non-nil hold is released on return).
2. Store lock `acquireStoreLock(store.lockPath)`: while it fails with
   `ErrConcurrentUpdate`, retry every 10 ms until `maintenanceLockTimeout`
   (package variable, 2 s) elapses → `&AuthorityLockTimeoutError{Timeout}`;
   other errors returned. Released on return.
3. `loadCompactRecordLocked` (error returned); the same binding check as
   step 7, plus subject authority revision = expected revision, same text.
4. For each existing entry that can satisfy an active capture
   (`compactAdmittedRoleResultCanSatisfyActiveCapture`, other file), with
   role `lens` and the same order and lens: compact its value (error →
   `decode stored admitted role value: %w`); identical target, phase,
   request hash, digest, result hash and value bytes → exact replay:
   return `{admitted result, slot {true, stored compact value + LF, stored
   digest}, subject, admission}` without writing (the publication hook is
   not called); any difference → `ErrCapturedReviewerResultSlotConflict`.
5. `request.PreparePublication(state)` when set (error returned).
6. Next state = `cloneCompactStateInitialAtomicStart(state)` (other file)
   with the entry appended; entries sorted by role, then (lens role only)
   selected order, then lens name; `makeCompactRecord(next)` (error
   returned); `writeAtomic(store.StatePath(), payload, 0644)` (error
   returned).
7. Return `{admitted result, slot {true, value + LF, digest}, subject,
   admission}`.

### 4.11 Lens readback

`compactAdmittedReviewerCaptureFromSlot(ctx, slot, frozen, subject)`:
unoccupied → `admitted reviewer result readback is missing`; decode error
→ `decode admitted reviewer result readback: %w`; envelope schema ≠
`AdmittedReviewerResultSchema`, envelope subject ≠ `subject`, or
`envelope.Admission.Validate(subject, result + LF)` fails → `admitted
reviewer result readback does not match repository authority`;
`reAdmitCompactReviewerResult(ctx, envelope, subject, frozen)` (other file)
not found → `admitted reviewer result readback failed native
re-admission`; else `{re-admitted result, the slot, envelope subject,
envelope admission}`.

`(CompactStore).ResolveAdmittedReviewerResult(ctx, expectedRevision, target, frozen, subject) (LensResult, bool, error)`
= `resolveAdmittedReviewerResult(…, nil)`:

1. Nil context → `resolve admitted reviewer result context is nil`;
   context error returned.
2. Revision or target not SHA identities, target ≠ subject target, or
   subject authority revision ≠ revision → `resolve admitted reviewer
   result requires an exact revision and target`.
3. `LoadContext` (error returned); state must have capture phase =
   revision, state `reviewing`, identity = target, the subject's order in
   range naming its lens → else `resolve binding does not match the
   current reviewing authority`.
4. Rebuild the frozen context and subject (errors returned); either
   differing from the arguments → `resolved reviewer result does not match
   repository authority`.
5. The first satisfiable lens entry with the same phase, target, order and
   lens: build the slot (value + LF, digest), read it back (error
   returned), compare the admission with the expected one when given (never
   in practice) → `admitted reviewer result does not match repository
   authority`; return `(result, true, nil)`. No entry → zero, false, nil.

### 4.12 Non-lens capture

`mergeAdmittedNonLensRoleResult(ctx, role, phase, target, requestHash, payload, prepare, validateCurrent, complete) error`:

1. Nil context → `capture admitted provider role result context is nil`;
   context error returned.
2. Role not refuter/targeted-validator, phase/target/request hash not SHA
   identities, payload empty or over 4 MiB, or nil `validateCurrent` →
   `capture admitted provider role result requires an exact role, phase,
   target, request, and bounded payload`.
3. Compact the payload (error returned); entry as in 3.5.
4. Maintenance hold and store lock exactly as the lens merge.
5. Load locked (error returned). Capture phase ≠ `phase`, or
   `validateCurrent(state)` failing → `provider role capture binding does
   not match the current authority` (the validator's own error text is
   discarded).
6. An existing satisfiable entry with the same role, phase, target and
   request hash: compact its value (error → `decode stored admitted
   provider role value: %w`); same digest and bytes → nil without writing;
   otherwise `ErrCapturedReviewerResultSlotConflict`.
7. `prepare(state)` when set (error returned); append; sort by role then
   selected order; `complete(&next)` when set (error returned); make the
   record and write it atomically with mode `0644` (errors returned).

`(CompactStore).CaptureAdmittedRefuterResult(ctx, request) error`: the
merge with role refuter, the request's phase, target, request hash,
payload and publication hook; `validateCurrent` requires state `reviewing`
and initial identity = target (its own text, `refuter capture binding does
not match the current reviewing authority`, never reaches the caller);
no completion hook.

`(CompactStore).CaptureAdmittedTargetedValidatorResult(ctx, request) error`:

1. `ValidateTargetedValidationRequest(request.ExpectedRequest)` (other
   file) error returned.
2. When `Evidence` or `Validation` is nil: decode the payload as a
   validator value (error returned); a completion hook or outcome `failed`
   → `terminal targeted-validator capture requires canonical evidence and
   validation`.
3. When either is non-nil: both are required → else `admitted
   targeted-validator evidence and validation must be supplied together`;
   `Evidence.Validate(request, *Validation)` error returned; the decoded
   payload must carry evidence deep-equal to `*Evidence` and outcome
   `targetedValidatorOutcome(*Validation)` (`passed` when both checks
   passed, else `failed`) → else `admitted targeted-validator payload does
   not match canonical evidence`.
4. Merge with role targeted-validator, phase = request expected revision,
   target = request correction target identity, the request hash, the
   payload; prepare = the publication hook (called with the state and the
   request) when set; completion = `request.Complete`. `validateCurrent`:
   capture phase = expected revision and initial identity = request target
   identity; then an escalated state that already holds this exact
   validator result passes (exact replay); otherwise state must be
   `correction_required` with proposed correction lines set.

### 4.13 Validator evidence and replay

`(CompactTargetedValidatorEvidence).Validate(request, validation) error`:
request hash and correction target equal the request's, both `Passed`
flags equal the validation's, `FollowUps` non-nil and deep-equal to the
validation's, and both check digests equal the validation's
`EvidenceHash` values → else `admitted targeted-validator evidence does
not match its request and digests`; then for each check (original first):
no evidence → `admitted targeted-validator evidence is empty`; a blank
line → `admitted targeted-validator evidence is not concrete`.

`(CompactState).AdmittedTargetedValidatorEvidence(phase, target, requestHash) (CompactTargetedValidatorEvidence, bool, error)`:
no matching validator role result (`AdmittedRoleResult`, other file) →
zero, false, nil; undecodable or without evidence → zero, true,
`admitted targeted-validator value has no actionable evidence`; else the
evidence, true, nil.

`RebuildAdmittedTargetedValidationRequest(state, revision) (TargetedValidationRequest, error)`:
`state.Validate()` error returned; state not `escalated`, revision ≠
capture phase, or no correction attempt → `admitted targeted-validator
replay requires an escalated correction authority`; with the last attempt,
`targetedValidationRequestForCorrection(state, revision, attempt.Snapshot)`
(other file; error returned); its stored evidence missing or unreadable →
`admitted targeted-validator replay has no canonical evidence`; the
request hash or correction target differing from the attempt's, or the
evidence failing `Validate` against a validation rebuilt from the state
(ledger = fix finding IDs, follow-ups from the evidence, the attempt's two
checks, request hash and correction target) → `admitted targeted-validator
replay does not bind the terminal correction`; else the request.

`(CompactStore).RecordInconclusiveTargetedValidatorAttempt(ctx, request, attemptDigest) (replayed bool, err error)`:
nil context → `targeted validator attempt context is nil`; context error;
invalid request or digest → `targeted validator attempt requires a valid
request and digest`; maintenance hold and store lock as above; load locked;
state must be `correction_required` with proposed lines, capture phase =
request expected revision, initial identity = request target → else
`targeted validator attempt does not match the current correction phase`;
any existing attempt with the same digest (whatever its phase) → `(true,
nil)` without writing; three attempts already →
`ErrCompactTargetedValidatorAttemptsExhausted` (other file); else append
`{phase, target = request correction target identity, request hash,
digest, outcome "inconclusive"}`, write, `(false, nil)`.

### 4.14 Escalation evidence (`(CompactState).EscalationEvidence() *CompactEscalationEvidence`)

Nil unless the state is `escalated`. `ids` = a non-nil copy of
`FixFindingIDs` (so it encodes as `[]` when empty). First match:

1. The last correction attempt has a failed original-criteria or
   correction-regression check → `{targeted_validator_rejected, ids}`.
2. Cumulative lines > budget, or proposed lines set and cumulative +
   proposed > budget → `{correction_budget_exceeded, ids}`.
3. `CompactReviewView()` succeeds and some finding has outcome
   `inconclusive` and is not in the view's fix IDs: those IDs sorted;
   cause `unknown_causality` if any of them is classified with causality
   `unknown`, else `insufficient_evidence` if any has class `insufficient`,
   else `missing_refuter_outcome` if any has class `inferential` without a
   refuter outcome, else `unresolved_severe_findings`; refuter outcomes =
   a copy of the view's when non-empty, else omitted.
4. Otherwise `{unresolved_severe_findings, ids}`.

### 4.15 Advisory projection

`advisoryDisposition(finding, outcome) (AdvisoryDisposition, bool)`:
outcome `info` → `follow_up` for a severe finding, else `informational`;
outcome `refuted` → `refuted`; any other outcome → `("", false)`.

`nonBlockingFindingsOf(view) []NonBlockingFinding`: every view finding not
listed in `view.FixFindingIDs` whose outcome maps to a disposition, with
ID, lens, location, severity, disposition and claim; sorted by ID; never
nil.

`AdvisoryFindings(state)`: nil unless the state is `approved` and its view
derives and has at least one selected finding; otherwise the selection
without claims. `AdvisoryFindingSetFor(state)`: nil when that is empty,
else `{AdvisoryStatement, findings}`.

`NonBlockingFindingSetFor(state)`: nil unless the state is
`correction_required` or `escalated` and its view derives; else
`{NonBlockingStatement, selection}` (an explicit empty list when every
finding blocks).

All three are pure reads.

## 5. Package variables and constants

| Name | Value |
|---|---|
| `ErrCapturedReviewerResultSlotConflict` | `captured reviewer result slot conflicts with different canonical bytes` |
| `artifactFindingID` | `^R[1-4]-[A-Za-z0-9][A-Za-z0-9._-]*$` (also used by `reviewer_envelope.go`) |
| `artifactAdmissionLocationSuffix` | `^[A-Za-z0-9+,.-]*$` |
| `artifactRecaptureContinuation` | `the rejected admission did not consume the lens slot, so re-run the lens and invoke lsh review capture-result again on the same lineage` |
| `AdvisoryStatement`, `NonBlockingStatement` | section 3.8 |

Borrowed from other files: `AdmittedReviewerResultSchema`,
`compactReviewerResultSizeLimit`, `maintenanceLockTimeout` (tests reassign
it), `maxCompactTargetedValidatorAttempts` (3),
`compactTargetedValidatorAttemptInconclusive` (`inconclusive`).

## 6. Seam

Lists built mechanically by type-checking the module (all packages, test
files included) and recording every identifier declared in a unit file and
used from a file outside the unit (176 before `rt_t7_contract_test.go`,
fields and methods counted individually; 124 of them have a production
user), and the reverse (161).

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit**:

| Identifier | Used in |
|---|---|
| `ArtifactSubjectSchema`, `ValidateArtifactSubject`, `ChangedPathManifestDigest`; `ArtifactSubject` fields `Schema`, `BaseTree`, `CandidateTree`, `ChangedPathManifestSHA256` | `internal/cli/review_start_contract.go`, `review_status_contract.go` (schema also `review_capabilities.go`) |
| type `ArtifactSubject`; fields `SubjectHash`, `LineageID`, `AuthorityRevision`, `TargetIdentity`, `Lens`, `SelectedOrder`, `CorrectionTargetIdentity` | `internal/cli` (`review_artifact.go`, `review_provider.go`, `review_provider_correction.go`, `review_lens_context.go`, `review_next_transition.go`, `review_incident.go`, `review_capture_unachievable.go`, `review_start_contract.go`, `review_status_contract.go`); `compact.go`, `compact_abandon.go`, `compact_result_reopen.go` |
| `NewArtifactSubject(state CompactState, revision string, frozen FrozenCandidateContext, lens string, order int, correctionTargetIdentity string) (ArtifactSubject, error)` | `internal/cli/review_artifact.go`, `review_capture_unachievable.go`, `review_lens_context.go`, `review_next_transition.go`, `review_start_contract.go`; `compact_abandon.go`, `target_status.go` |
| `AdmitArtifact(ctx context.Context, request ArtifactAdmissionRequest) (LensResult, ArtifactAdmission, error)`; type `ArtifactAdmissionRequest` and every field | `internal/cli/review_artifact.go`, `review_provider.go`; `compact_result_reopen.go` |
| type `ArtifactAdmission`; fields `Decision`, `CandidateCausalFindingIDs`, `CanonicalSHA256`, `ResultHash`, `DowngradedCausalFindings`, `Diagnostic`; method `Validate(subject ArtifactSubject, canonicalPayload []byte) error` | `internal/cli/review_artifact.go`, `review_provider.go`; `compact.go`, `compact_abandon.go`, `compact_result_reopen.go` |
| `ArtifactAdmissionCompleted` | `internal/cli/review_artifact.go`; `compact_result_reopen.go` |
| `ArtifactAdmissionIncomplete`, `ArtifactAdmissionBindingMismatch`, type `ArtifactAdmissionDecision` | `internal/cli/review_provider.go` (type also `review_artifact.go`, `review_next_transition.go`); `reviewer_envelope.go` |
| type `ArtifactAdmissionError` (field `Admission`), type `ArtifactAdmissionCausalDowngrade` | `internal/cli/review_provider.go`, `review_artifact.go` |
| `EvidenceDerivationComplete`, `EvidenceDerivationDegraded`, type `EvidenceDerivationStatus` | `internal/cli/review_artifact.go` |
| `ExtractBoundedSingleJSONObject(payload []byte, limit int) ([]byte, ArtifactAdmissionDecision, error)` | `internal/cli/review_provider.go` |
| `NewArtifactLocationAdmissionError(findingID, location string, cause error) error` | `internal/cli/review_artifact.go` |
| type `ArtifactInspection` | `internal/cli/review_facade.go`; `reviewer_envelope.go` |
| `ValidationCheckInconclusive(inspection *ValidationInspection, evidence []string) (bool, error)`, type `ValidationInspection` (fields `Status`, `Reason`), `ValidationInspectionUnavailable` | `internal/cli/review_facade.go`, `review_provider_roles.go` |
| `payloadSHA256(payload []byte) string` | `compact.go` |
| `artifactFindingID` | `reviewer_envelope.go` |
| `(CompactStore).CaptureAdmittedReviewerResult`, type `CompactAdmittedReviewerResultRequest` (fields `ExpectedRevision`, `TargetIdentity`, `FrozenContext`, `ArtifactSubject`, `Inspection`, `Result`, `CandidateCausalFindingIDs`, `RawPayload`), `CompactAdmittedReviewerCapture` fields `Slot`, `Subject`, `Admission`, `CompactReviewerResultSlot.Digest`, `ErrCapturedReviewerResultSlotConflict` | `internal/cli/review_artifact.go` |
| `(CompactStore).CaptureAdmittedRefuterResult(ctx context.Context, request CompactAdmittedRefuterResultRequest) error`, type and fields `ExpectedRevision`, `TargetIdentity`, `RequestHash`, `Payload`, `PreparePublication` | `internal/cli/review_provider_roles.go` |
| `(CompactStore).CaptureAdmittedTargetedValidatorResult(ctx context.Context, request CompactAdmittedTargetedValidatorResultRequest) error`, type and fields `ExpectedRequest`, `Payload`, `Evidence`, `Validation`, `Complete` | `internal/cli/review_provider_roles.go` |
| `(CompactStore).RecordInconclusiveTargetedValidatorAttempt(ctx context.Context, request TargetedValidationRequest, attemptDigest string) (bool, error)` | `internal/cli/review_provider_role_capture.go`, `review_provider_roles.go` |
| types `CompactTargetedValidatorEvidence` (every field), `CompactTargetedValidatorCheckEvidence` (`Passed`, `Evidence`, `Regressions`) | `internal/cli/review_provider_roles.go`, `review_last_event_closure.go`, `review_facade.go` |
| `(CompactTargetedValidatorEvidence).CheckDigests() (originalCriteria, correctionRegression string)` | `internal/cli/review_facade.go` |
| `(CompactTargetedValidatorEvidence).Validate(request TargetedValidationRequest, validation ScopedValidationResult) error`, `(CompactState).AdmittedTargetedValidatorEvidence(phase, targetIdentity, requestHash string) (CompactTargetedValidatorEvidence, bool, error)` | `internal/cli/review_last_event_closure.go` |
| `RebuildAdmittedTargetedValidationRequest(state CompactState, revision string) (TargetedValidationRequest, error)` | `internal/cli/review_provider_roles.go`; `authority_disposition_plan.go`, `target_status.go` |
| `(CompactState).EscalationEvidence() *CompactEscalationEvidence`, type `CompactEscalationEvidence` (field `Cause`) | `internal/cli/review_facade.go`, `review_last_event_closure.go`, `review_status_contract.go`; `target_status.go`, `target_status_projection.go` |
| `AdvisoryFindingSetFor(state CompactState) *AdvisoryFindingSet`, type `AdvisoryFindingSet` | `internal/cli/review_last_event_closure.go` |
| `NonBlockingFindingSetFor(state CompactState) *NonBlockingFindingSet`, type `NonBlockingFindingSet` | `internal/cli/review_status_nonblocking.go`, `review_status_contract.go` |
| type `compactAdmittedReviewerResult` (fields `Schema`, `Subject`, `Admission`, `Result`) | `compact.go`, `compact_abandon.go`, `compact_result_reopen.go` |
| type `compactProviderReviewerResult` (fields `SubjectHash`, `Inspection`, `Lens`, `Findings`, `Evidence`) | `compact.go`, `compact_result_reopen.go` |
| `compactAdmittedTargetedValidatorValue.Outcome` | `authority_disposition_plan.go`, `compact.go`, `target_status.go` |
| `canonicalCompactRoleValue(value []byte) (json.RawMessage, error)` | `compact.go`, `compact_abandon.go` |
| `decodeCompactAdmittedReviewerValue(value []byte) (compactAdmittedReviewerResult, error)`, `decodeCompactAdmittedRefuterValue(value []byte) ([]EvidenceResult, error)`, `decodeCompactAdmittedRoleValue(value []byte, target any) error` | `compact.go` |
| `decodeCompactAdmittedTargetedValidatorValue(value []byte) (compactAdmittedTargetedValidatorValue, error)` | `authority_disposition_plan.go`, `compact.go`, `target_status.go` |

The CLI encodes the subject, admission, escalation evidence, advisory and
non-blocking sets, and the compact record stores the envelope and the
validator value, so every field, tag and `omitempty` in section 3 is
contract.

**Package variables tests reassign**: none of this unit's
(`maintenanceLockTimeout` belongs to `store_lock.go`).

**Used only by existing tests**: `ArtifactAdmissionAmbiguous`,
`ArtifactAdmissionOutOfScope`, `ArtifactInspectionCompleted`, type
`ArtifactInspectionStatus`, `ArtifactInspection` fields `Status`, `Paths`,
`Reason`, `ArtifactAdmission.RawSHA256`, `ArtifactAdmissionCausalDowngrade`
fields, `ArtifactAdmissionError.Diagnostic`, `ArtifactAdmissionDiagnostic`
fields `Code`, `FindingID`, `Location`, `Reason`,
`ValidationInspectionCompleted`, type `ValidationInspectionStatus`,
`CanonicalReviewerResultPayload(subjectHash string, inspection ArtifactInspection, result LensResult) ([]byte, error)`,
`CompactAdmittedReviewerCapture.LensResult`,
`CompactReviewerResultSlot.Occupied`, `CompactEscalationEvidence.FindingIDs`,
`compactAdmittedRefuterValue` (type, `Results`),
`compactAdmittedTargetedValidatorValue` (type, `Evidence`),
`AdvisoryFollowUp`, `AdvisoryInformational`, `AdvisoryRefuted`,
`AdvisoryStatement`, `NonBlockingStatement`, `AdvisoryFindings`, the types
`AdvisoryFinding` and `NonBlockingFinding` and all their fields,
`AdvisoryFindingSet.Findings`, `NonBlockingFindingSet` fields, and:

```go
func compactTargetedValidatorEvidenceHashForDomain(domain string, check CompactTargetedValidatorCheckEvidence) string
func evidenceReportsUnavailableInspection(value string) bool
func findingAdmissionDiagnostic(code, findingID, location, reason string) *ArtifactAdmissionDiagnostic
func nonBlockingFindingsOf(view CompactReviewView) []NonBlockingFinding
func referenceOutsideRepository(value string, lookup func(string) (bool, error), resolveBasename func(string) (string, bool, error)) (outside bool, offender string, err error)
```

**Additionally used by `rt_t7_contract_test.go`**: `ArtifactAdmissionSchema`,
`ArtifactInspectionUnavailable`, every remaining exported field, the type
`ArtifactAdmissionDiagnostic`, `InspectionCoverageError` (fields, `Error`,
unexported `reason`), `ArtifactAdmissionError.Unwrap`,
`artifactAdmissionLocationSuffix`, `artifactRecaptureContinuation`,
`artifactReferenceToken` (fields `value`, `quoted`),
`(CompactStore).ResolveAdmittedReviewerResult(ctx context.Context, expectedRevision, targetIdentity string, frozen FrozenCandidateContext, subject ArtifactSubject) (LensResult, bool, error)`,
`CompactReviewerResultSlot.Payload`, and:

```go
func artifactSubjectHash(subject ArtifactSubject) string
func artifactReferenceTokens(value string) []artifactReferenceToken
func artifactRepositoryPathReference(token artifactReferenceToken) (string, bool)
func candidateBasenameResolver(manifest []ChangedPathManifestEntry) func(string) (string, bool, error)
func inspectionCoverageDiagnostic(coverage *InspectionCoverageError) *ArtifactAdmissionDiagnostic
func validateCompleteInspectionCoverage(paths []string, manifest []ChangedPathManifestEntry) (*InspectionCoverageError, error)
func safeAdmissionLocation(code, value, reason string) string
func outOfScopeCitationCause(safeToken string) error
func pluralCount(count int, noun string) string
func advisoryDisposition(finding Finding, outcome EvidenceOutcome) (AdvisoryDisposition, bool)
func targetedValidatorOutcome(validation ScopedValidationResult) string
func compactAdmittedReviewerCaptureFromSlot(ctx context.Context, slot CompactReviewerResultSlot, frozen FrozenCandidateContext, subject ArtifactSubject) (CompactAdmittedReviewerCapture, error)
func (store CompactStore) mergeAdmittedNonLensRoleResult(ctx context.Context, role CompactRole, expectedPhase, targetIdentity, requestHash string, payload []byte, prepare func(CompactState) error, validateCurrent func(CompactState) error, complete func(*CompactState) error) error
```

Every other name declared in the unit (`newArtifactSubjectIdentity`,
`objectAfterTaggedProse`, `jsonStructuralCensus` and its methods,
`frozenRepositoryPathLookup` and its fields and `contains`,
`newFrozenRepositoryPathLookup`, `resolveAdmittedReviewerResult`,
`mergeAdmittedLensResult`) is internal to the unit, subject to the
deadcode rule.

### 6.2 Identifiers the unit uses from the rest of the package (161)

Types and fields: `CompactState` (`LineageID`, `SelectedLenses`,
`InitialSnapshot`, `State`, `CapturePhaseRevision`, `AdmittedRoleResults`,
`CorrectionAttempts`, `CorrectionBudget`, `CumulativeCorrectionLines`,
`ProposedCorrectionLines`, `FixFindingIDs`, `TargetedValidatorAttempts`;
methods `AdmittedRoleResult`, `CompactReviewView`, `Validate`),
`CompactRecord.State`, `CompactStore` (`repo`, `lockPath`; methods
`LoadContext`, `StatePath`, `acquireReadMaintenance`,
`loadCompactRecordLocked`), `CompactAdmittedRoleResult` (every field),
`CompactRole`, `CompactTargetedValidatorAttempt` (`AttemptDigest` and the
fields it is built with), `CompactCorrectionAttempt` (`Snapshot`,
`OriginalCriteria`, `CorrectionRegression`,
`TargetedValidationRequestHash`, `CorrectionTargetIdentity`),
`CompactReviewView` (`Findings`, `Outcomes`, `Classifications`,
`FixFindingIDs`, `RefuterOutcomes`), `FindingEvidence` (`Causality`,
`Class`), `Snapshot` (`Identity`, `BaseTree`, `CandidateTree`, `Paths`),
`SnapshotBuilder` (`Repo`; method `FrozenCandidateContext`),
`FrozenCandidateContext` (`BaseTree`, `CandidateTree`,
`ChangedPathManifest`, unexported `repositoryRoot`),
`ChangedPathManifestEntry.Path`, `LensResult` (all fields), `Finding`
(`ID`, `Lens`, `Location`, `Severity`, `Claim`, `ProofRefs`,
`CausalDisposition`), `EvidenceResult` (`FindingID`), `EvidenceOutcome`,
`FollowUp`, `Regression`, `ScopedValidationResult` (`LedgerIDs`,
`FollowUps`, `OriginalCriteria`, `CorrectionRegression`,
`TargetedValidationRequestHash`, `CorrectionTargetIdentity`),
`ValidationCheck` (`Passed`, `EvidenceHash`), `TargetedValidationRequest`
(`ExpectedRevision`, `TargetIdentity`, `CorrectionTargetIdentity`,
`RequestHash`), `FindingLocationError.Reason`, `reviewerResultShapeError`
(`decision`, `message`), `AuthorityLockTimeoutError.Timeout`,
`MaintenanceLock.Release`, `storeLock.release`.

Constants and variables: `AdmittedReviewerResultSchema`,
`CausalIntroduced`, `CausalBehaviorActivated`, `CausalWorsened`,
`CausalUnknown`, `CompactRoleLens`, `CompactRoleRefuter`,
`CompactRoleTargetedValidator`, `EvidenceInferential`,
`EvidenceInsufficient`, `OutcomeInconclusive`, `OutcomeInfo`,
`OutcomeRefuted`, `StateApproved`, `StateCorrectionRequired`,
`StateEscalated`, `StateReviewing`, `compactReviewerResultSizeLimit`,
`compactTargetedValidatorAttemptInconclusive`,
`maxCompactTargetedValidatorAttempts`, `maintenanceLockTimeout`,
`ErrCompactTargetedValidatorAttemptsExhausted`, `ErrConcurrentUpdate`.

Functions: `CanonicalCompactLensResult`, `LensResultHash`,
`ValidateChangedPathManifest`, `ValidateTargetedValidationRequest`,
`acquireStoreLock`, `canonicalPaths`, `canonicalReviewerResult`,
`canonicalStrings`, `cloneCompactStateInitialAtomicStart`,
`compactAdmittedRoleResultCanSatisfyActiveCapture`,
`compactPreservedPayloadDigest`, `equalStrings`, `isSevereSeverity`,
`isSupportedLens`, `isolatedImmutableTreeGit`, `makeCompactRecord`,
`normalizeLogicalPath`, `parseFindingLocation`,
`reAdmitCompactReviewerResult`, `runGitLimited`, `stringIndex`,
`stringSet`, `targetedValidationRequestForCorrection`, `validGitTree`,
`validSHA256`, `validateLineageID`, `writeAtomic`.

### 6.3 File names

Keep the four names: `.refusal-ratchet-baseline.txt` keys entries by file
path and the partition plan names them. No test reads these files by
name. No build tags.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT7…`), and the helper names listed
there. Non-test code must not declare any of them. The tests in this
unit's area declare `admittedArtifactFixture`,
`admittedCandidateCausalArtifactFixture`,
`admittedTwoFindingCandidateCausalArtifactFixture`,
`artifactSubjectFixture`, `admittedAdvisoryState`,
`accountingOnlyEscalatedState`, `captureAdmittedCorrectionFinding`,
`newCompactReviewerCaptureFixture`, type `compactReviewerCaptureFixture`,
`nonBlockingFixtureFindings`, `containsFold`, `indexFold`.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): no entry for these
  files; every function must stay reachable from `cmd/lsh` as the deadcode
  tool sees it. (`ResolveAdmittedReviewerResult` has no caller anywhere,
  yet the tool does not report it today; a rewrite must not make it, or
  anything else in these files, newly reported.)
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today (each
  needs a site with exactly this literal in this file):
  - `artifact_admission.go`: `artifact admission candidate-causal finding
    ID is invalid`, `artifact admission candidate-causal finding IDs are
    not canonical`, `artifact admission is not a completed binding`,
    `reviewer payload contains multiple JSON objects`, `reviewer payload
    is empty or exceeds the native bound`;
  - `artifact_subject.go`: `artifact subject authority binding is
    incomplete`, `artifact subject correction identity is invalid`,
    `artifact subject does not bind a selected lens slot`, `artifact
    subject hash does not match its binding`, `artifact subject identity
    is incomplete`, `artifact subject manifest does not match the frozen
    snapshot paths`;
  - `compact_reviewer_capture.go`: `admitted reviewer result exceeds the
    native size bound`, `capture admitted reviewer result context is nil`,
    `raw reviewer result is empty or outside the native size bound`,
    `resolve admitted reviewer result context is nil`, `resolve admitted
    reviewer result requires an exact revision and target`, `resolved
    reviewer result does not match repository authority`, `reviewer frozen
    context does not match repository authority`.

  By-design markers today (a `// refusal:by-design <shape>: <reason>`
  comment on the line, or the line above where noted):
  - `artifact_subject.go`, world-action: `artifact subject trees do not
    match the frozen snapshot`, `artifact subject schema is unsupported`,
    `artifact subject tree identity is incomplete`;
  - `artifact_admission.go`, world-action: `frozen changed-path manifest is
    not canonical`, `artifact admission downgraded causal finding is
    invalid`, `artifact admission downgraded causal finding IDs are not
    canonical`, `artifact admission canonical digest does not match the
    downgraded canonical payload`, `frozen repository identity is
    incomplete`, `literal repository path lookup returned a non-exact
    result`, `literal repository path lookup returned an invalid file
    entry`, both `outOfScopeCitationCause` texts; operator-knowledge: the
    `no complete JSON object` census error;
  - `compact_reviewer_capture.go`, world-action:
    `ErrCapturedReviewerResultSlotConflict`, the two reviewer-value and
    two role-value decoding refusals, `admitted role value is empty`,
    `admitted refuter value is invalid`, `admitted targeted-validator value
    is invalid`, `admitted targeted-validator evidence does not match its
    request and digests`, `admitted reviewer result does not match
    repository authority`, `capture admitted reviewer result requires an
    exact capture phase and target` and `reviewer result does not bind the
    requested capture phase lens` (both multi-line, marker on the
    `errors.New(` line), `capture binding does not
    match the current reviewing authority` (two sites), `reviewer artifact
    subject does not match the frozen authority`, the four non-lens merge
    refusals (`context is nil`, `requires an exact role…`, `provider role
    capture binding…` twice), `refuter capture binding…`, the three
    validator-capture refusals, `targeted validator capture binding…`
    (two sites), and the three inconclusive-attempt refusals;
    operator-knowledge: `admitted targeted-validator evidence is empty`,
    `… is not concrete`, `admitted targeted-validator replay requires an
    escalated correction authority`, and (line above) `resolve binding
    does not match the current reviewing authority`; human-authority:
    `admitted targeted-validator value has no actionable evidence`, the
    two replay refusals (`has no canonical evidence`, `does not bind the
    terminal correction`) and (line above) the three readback refusals
    (`is missing`, `does not match repository authority`, `failed native
    re-admission`).

  `ValidationCheckInconclusive`'s error names `lsh review
  capture-validation`, which satisfies the ratchet. Messages built with
  `%w` are outside it. The admission diagnostics are plain strings, not
  error constructors, and are not collected.
- **Named continuations** (`internal/cli/review_named_continuation_test.go`
  parses every string literal of the package): the unit's literals name
  `lsh review capture-result` (no flags) and `lsh review
  capture-validation --execute=true`. Keep them valid for those verbs.
- **Retired-name scans** (`review_pre_pr_composition_deletion_test.go`,
  `review_candidate_decline_downgrade_test.go`, guard population): they
  walk every production file of the package; the unit uses none of the
  names they forbid and carries no guard marker.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| standard library | `bytes`, `context`, `crypto/sha256`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io`, `reflect`, `regexp`, `sort`, `strings`, `time`, `unicode`, `unicode/utf8` |

## 8. Tests

Existing tests around the unit: `artifact_admission_test.go`,
`artifact_subject_test.go`, `compact_reviewer_capture_test.go`,
`advisory_disposition_test.go`, `nonblocking_findings_test.go`,
`compact_escalation_accounting_test.go`,
`validation_check_inconclusive_test.go`, `reviewer_envelope_test.go`,
`compact_causality_test.go`, `compact_result_reopen_test.go`,
`target_status_test.go`, `compact_active_authority_test.go`,
`compact_recovered_evidence_test.go`, `compact_store_test.go`, the T11
contract test, and the `internal/cli` artifact, provider-role, validator
digest continuity (`review_validator_digest_continuity_test.go`, which
recomputes the `lsh.facade-…/v1` digests), slot-conflict, last-event
closure and non-blocking findings tests.

Added: `internal/reviewtransaction/rt_t7_contract_test.go` (18 tests,
`TestContractT7…`). It pins every constant, statement, regular expression
and sentinel; the subject hash (plain and with a correction target)
against independent recomputation and literals, its exclusions and the
empty-tree pre-image; the subject JSON; every `ValidateArtifactSubject` and
`NewArtifactSubject` refusal in order; the manifest digest (two entries
and empty) with literals and its refusals; admission JSON (completed and
refused), every `Validate` refusal including downgrade checks; the
admission error texts, `Unwrap`, coverage messages, reasons and
diagnostics; `findingAdmissionDiagnostic`/`safeAdmissionLocation` rules;
the citation causes; the canonical payload bytes and digest literal;
`ExtractBoundedSingleJSONObject` bounds, skipping, census texts, ambiguity
and the tagged-prose rule; tokenization, the path-reference grammar,
`referenceOutsideRepository` and the basename resolver; every inspection
phrase and `ValidationCheckInconclusive`; role-value compaction and
decoding refusals; the validator check digests (literals), evidence JSON,
`Validate` refusals, outcome mapping and `AdmittedTargetedValidatorEvidence`;
escalation causes 1, 2 and 4 with JSON; advisory dispositions, selection,
JSON shapes and state gating; every `AdmitArtifact` refusal text and
decision on a real repository, the downgrade rewrite and its hashes; and a
real capture: the stored envelope bytes, artifact digest, entry fields,
returned slot, readback refusals, slot conflict, refuter value and digest,
refuter conflict and the replaced binding text, plus the capture, merge,
resolve, rebuild, attempt and validator-capture argument refusals.

### Not pinned by a test

- The escalation causes computed from a derived review view
  (`unknown_causality`, `insufficient_evidence`, `missing_refuter_outcome`
  and the view-based `unresolved_severe_findings`): they need admitted
  lens and refuter values; `compact_escalation_accounting_test.go` and the
  T11 contract test cover them.
- A complete targeted-validator capture, its escalated replay, the
  rejected-request rebuild on real authority, and inconclusive attempts
  up to exhaustion (covered by `target_status_test.go`,
  `compact_store_test.go` and the CLI validator tests).
- The store-lock timeout, maintenance-hold failures and write failures.
- The frozen lookup's non-exact and invalid-entry refusals (they need
  contradictory Git output) and the `ls-tree` output cap.
- `ResolveAdmittedReviewerResult` finding an occupied slot (it has no
  production caller).
- A reviewer-shape refusal's exact text (owned by `reviewer_envelope.go`).

## 9. Defects and oddities (pinned as-is)

1. **Two "exactly one object" refusals are unreachable**: `json.Compact`
   already refuses a second top-level value, so callers see `invalid
   character '{' after top-level value` instead. `admitted role value is
   empty` is unreachable for the same reason (compacting empty input
   fails first).
2. **The non-lens validator's own refusal text is discarded**: the refuter
   and validator binding messages never reach a caller; every such failure
   reads `provider role capture binding does not match the current
   authority`.
3. **`ResolveAdmittedReviewerResult` has no caller**, and its
   expected-admission comparison can never run (the only entry passes
   nil).
4. **The inspection reason is inconsistent across payloads**: capture keeps
   a non-empty `reason` in the canonical payload it hashes and stores,
   while `CanonicalReviewerResultPayload` (used after a downgrade) drops it.
5. **`Validate` checks the canonical digest only when findings were
   downgraded**; otherwise the payload argument is ignored.
6. **`InspectionCoverageError.Error` prints only the missing count** when
   both counts are positive, and says `foreign_inspection_paths=0` for a
   zero value.
7. **Duplicate inspected paths are reported with the snapshot's wording**
   (`duplicate intended-untracked path …`) and classified out_of_scope
   before any coverage count.
8. **Range citations are never adjudicated**: `a.go:1-3` and `a.go:0` are
   not path references, so an unknown path cited with a range passes. A
   dotted host with a port (`api.example.test:8000`) is treated as a path
   and refused when unknown; a numeric `127.0.0.1:8000` is not.
9. **Root-level manifest paths are never basename-resolved**, and the
   resolver's error result is always nil, so the "lookup failed" branch
   for a finding location is unreachable.
10. **An invalid top-level fragment is silently skipped** by the object
    extractor, so `x {bad} {"a":1}` admits `{"a":1}`.
11. **Non-lens entries are ordered by role and selected order only** with
    an unstable sort, so two entries of the same role keep no defined
    relative order; the lens merge also sorts by lens name.
12. **Stored role values are indented on disk** (the record is written
    indented), while their artifact digest covers the compact form.
13. **An inconclusive-attempt replay matches the digest in any phase**,
    and the attempt records the correction target, not the snapshot
    target.
14. **Case is not normalized**: `Completed` is not a completed inspection,
    and `critical` is not severe (an `info` outcome on it is
    `informational`).
15. **`AdvisoryFindings` returns nil (not an empty list)** when nothing is
    selected, while `NonBlockingFindingSetFor` returns an explicit empty
    list.
16. **Two publication hooks have no setter**: no caller outside the unit
    sets `CompactAdmittedReviewerResultRequest.PreparePublication` or
    `CompactAdmittedTargetedValidatorResultRequest.PreparePublication`;
    both are still honored when set.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_candidate_decline_downgrade_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_pre_pr_composition_deletion_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_validator_digest_continuity_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/advisory_disposition_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/artifact_admission_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/artifact_subject_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_active_authority_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_causality_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_escalation_accounting_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_recovered_evidence_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_result_reopen_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_reviewer_capture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/nonblocking_findings_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/reviewer_envelope_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/target_status_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/validation_check_inconclusive_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
