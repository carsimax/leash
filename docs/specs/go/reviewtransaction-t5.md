# Package `internal/reviewtransaction`, unit T5 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`, no build tags):
`targeted_validation_request.go`, `corrected_inspection.go`,
`correction_plan_request.go`. The rest of the package is not part of the unit
and must keep compiling against it; section 6 lists what it and the tests rely
on. See `docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

Two independent parts:

| Part | Files | What it does |
|---|---|---|
| Targeted validation request | `targeted_validation_request.go`, `corrected_inspection.go` | the provider-owned input of the scoped validator that checks one bounded correction, its hash, and the resolution of the immutable corrected candidate for inspection |
| Correction plan request | `correction_plan_request.go` | the provider-owned input for planning one bounded correction, built from compact authority, and its hash |

Both request formats are live and cross the `internal/cli` boundary as JSON.

Removed: the verification contract (`verification_contract.go`,
`verification_convergence.go`) was unreachable from the CLI and was deleted
(`git log -- internal/reviewtransaction/verification_contract.go` shows the commit). Its records (subject, plan registry, applicability,
plan, result reference, correction-impact closure), effect gate, native
classifier and resnapshot check were produced and checked only by their own
tests. Sections 3.1–3.7 and 4 are kept as headings only so the
remaining section numbers stay stable.

Dependencies on other packages: standard library only. Everything else comes
from other files of this package (section 6.2).

## 2. Common value rules

These predicates are defined elsewhere in the package and are used throughout:

| Name in this spec | Rule |
|---|---|
| SHA identity | `sha256:` followed by exactly 64 lowercase hex digits (`validSHA256`, `receipt.go`) |
| Git tree | 40 or 64 lowercase hex digits, not all zeros (`validGitTree`) |
| lineage ID | 1–128 bytes matching `^[a-z0-9]+(?:-[a-z0-9]+)*$` (`validateLineageID`; error `lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes`) |
| logical path | non-empty, no NUL, no backslash, not absolute, equal to its `path.Clean` form, not `.`/`..`/`../…` (`normalizeLogicalPath`; errors `invalid logical path %q`, `logical path is not canonical: %q`) |
| canonical projection | `""` and `workspace` both canonicalize to `""`; `staged` stays `staged`; anything else is `unsupported projection %q` (`canonicalProjection`) |
| canonical strings | each value trimmed, non-empty, no NUL; sorted; no duplicates (`canonicalStrings`; a list is "canonical" when this succeeds and equals the input) |
| paths digest | `sha256:` + hex SHA-256 of `"lsh.paths/v1\x00"` followed, for each path in order, by `<decimal byte length>\x00<path>\x00` (`digestPaths`) |

"Non-nil" matters: a JSON `null` or a missing array decodes to a nil slice and
is rejected where an explicit array is required; `[]` is accepted.

## 3. Formats

All records are encoded with `encoding/json` defaults: fields in struct
declaration order (the order of the tables below), no indentation, HTML
escaping on. Unknown JSON fields are ignored when decoding (no
`DisallowUnknownFields`); a record is trusted only after its `Validate`
function accepts it. Every schema is a single version (`/v1`); there is no
older version to read and no newer version is accepted. Both request
formats have schemas (sections 3.8 and 3.9).

### 3.1–3.7 Verification-contract records (removed)

Removed: the verification contract (`verification_contract.go`, `verification_convergence.go`) was unreachable from the CLI and was deleted (`git log -- internal/reviewtransaction/verification_contract.go` shows the commit).

### 3.8 `TargetedValidationRequest` (`lsh.review-targeted-validation-request/v1`)

Schema file: `contracts/review-integration/v1/schemas/targeted-validation-request.schema.json`
(`$id` equals `TargetedValidationRequestSchemaID`).

| Field | JSON | Type |
|---|---|---|
| `Schema` | `schema` | `string` |
| `RequestHash` | `request_hash` | `string` |
| `LineageID` | `lineage_id` | `string` |
| `ExpectedRevision` | `expected_revision` | `string` |
| `TargetIdentity` | `target_identity` | `string` |
| `FixFindingIDs` | `fix_finding_ids` | `[]string` |
| `PolicyContent` | `policy_content` | `string` |
| `FixFindings` | `fix_findings` | `[]Finding` |
| `FixClassifications` | `fix_classifications` | `[]FindingEvidence` |
| `Projection` | `projection` | `Projection` |
| `CorrectionCandidateTree` | `correction_candidate_tree` | `string` |
| `CorrectionTargetIdentity` | `correction_target_identity` | `string` |
| `CorrectionPaths` | `correction_paths` | `[]string` |
| `CorrectionPathsDigest` | `correction_paths_digest` | `string` |

None is `omitempty` in the record: a legacy request marshals
`"policy_content":"","fix_findings":null,"fix_classifications":null`.
`Finding` and `FindingEvidence` are defined in `transaction.go` (their own
`omitempty` rules apply inside the arrays).

**Request hash** (`targetedValidationRequestHash(request) string`):
`"sha256:" + hex(SHA-256("lsh.review-targeted-validation-request/v1\x00" || P))`,
where `P` is the JSON of a separate preimage object with these keys in this
order: `schema`, `lineage_id`, `expected_revision`, `target_identity`,
`fix_finding_ids`, `policy_content` (omitted when empty), `fix_findings`
(omitted when nil or empty), `fix_classifications` (omitted when nil or
empty), `projection`, `correction_candidate_tree`,
`correction_target_identity`, `correction_paths`, `correction_paths_digest`.
`request_hash` itself is not in the preimage. Marshal errors are ignored
(they cannot occur).

Legacy example (no policy, findings or classifications):

```json
{"schema":"lsh.review-targeted-validation-request/v1","request_hash":"sha256:29583a723c246a69703464e012464f3c311d4e651cd8bd888662fb5bd4805567","lineage_id":"lineage-one","expected_revision":"sha256:1111111111111111111111111111111111111111111111111111111111111111","target_identity":"sha256:2222222222222222222222222222222222222222222222222222222222222222","fix_finding_ids":["f1","f2"],"policy_content":"","fix_findings":null,"fix_classifications":null,"projection":"workspace","correction_candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","correction_target_identity":"sha256:3333333333333333333333333333333333333333333333333333333333333333","correction_paths":["a.go","b/c.go"],"correction_paths_digest":"sha256:2da66b13de259216e025084ae584e69bedbeff1dfc29cf0b49680273eec3db31"}
```

Its preimage is exactly the record without `request_hash`,
`policy_content`, `fix_findings`, `fix_classifications`. The full-shape
example of the contract test (policy `policy text`, two findings, two
classifications) hashes to
`sha256:7cb914c97703c035a1260a70c8b2ef829d7592b82cf108132a82b25153270571`.

Rules the code applies beyond the schema: the schema requires every key and
non-empty `fix_findings`/`fix_classifications`, but the code still accepts the
legacy shape (empty policy, both arrays nil) and checks the causal arrays only
when one of the three is present; `projection` must be the literal
`workspace` or `staged`; IDs and paths must be sorted (not only unique);
paths must be logical paths and match `correction_paths_digest`; the hash
must match.

### 3.9 `CorrectionPlanRequest` (`lsh.review-correction-plan-request/v1`)

Schema file: `contracts/review-integration/v1/schemas/correction-plan-request.schema.json`
(`$id` equals `CorrectionPlanRequestSchemaID`).

| Field | JSON | Type |
|---|---|---|
| `Schema` | `schema` | `string` |
| `RequestHash` | `request_hash` | `string` |
| `LineageID` | `lineage_id` | `string` |
| `ExpectedRevision` | `expected_revision` | `string` |
| `TargetIdentity` | `target_identity` | `string` |
| `CorrectionBudget` | `correction_budget` | `int` |
| `FixFindingIDs` | `fix_finding_ids` | `[]string` |
| `Findings` | `findings` | `[]CorrectionPlanFinding` |

`CorrectionPlanFinding` (no `omitempty` anywhere): `ID "id"`, `Lens "lens"`,
`Location "location"`, `Severity "severity"`, `Claim "claim"`,
`ProofRefs []string "proof_refs"`, `Evidence "evidence"`,
`EvidenceClass EvidenceClass "evidence_class"`,
`CausalDisposition CausalDisposition "causal_disposition"`.

**Request hash** (`correctionPlanRequestHash(request) string`):
`"sha256:" + hex(SHA-256("lsh.review-correction-plan-request/v1\x00" || P))`,
`P` = JSON of the record's fields in order without `request_hash`
(`schema`, `lineage_id`, `expected_revision`, `target_identity`,
`correction_budget`, `fix_finding_ids`, `findings`).

Example:

```json
{"schema":"lsh.review-correction-plan-request/v1","request_hash":"sha256:bf46e36cfdcabb9c4762fd8eae84daf089a77a62fa771208638def6197862b75","lineage_id":"lineage-one","expected_revision":"sha256:1111111111111111111111111111111111111111111111111111111111111111","target_identity":"sha256:2222222222222222222222222222222222222222222222222222222222222222","correction_budget":40,"fix_finding_ids":["f1"],"findings":[{"id":"f1","lens":"risk","location":"a.go:1","severity":"BLOCKER","claim":"claim","proof_refs":["a.go:1"],"evidence":"evidence","evidence_class":"deterministic","causal_disposition":"introduced"}]}
```

Rules beyond the schema, and where the code is looser than the schema
(pinned as-is, see section 8): any non-blank lens is accepted (schema: one of
four); severity may also be `WARNING` or `SUGGESTION` (schema: `BLOCKER` or
`CRITICAL`); evidence class may also be `insufficient` (schema: two values);
IDs must be sorted; proof refs and evidence must be concrete (not blank and
not one of `n/a`, `na`, `none`, `todo`, `tbd`, `pass`, `passed`, `success`,
`placeholder`, case-insensitively); the hash must match.

## 4. Verification contract — API and rules (removed)

Removed: the verification contract (`verification_contract.go`, `verification_convergence.go`) was unreachable from the CLI and was deleted (`git log -- internal/reviewtransaction/verification_contract.go` shows the commit).

## 5. Requests — API and rules

### 5.1 Targeted validation request

```go
const (
	TargetedValidationRequestSchema   = "lsh.review-targeted-validation-request/v1"
	TargetedValidationRequestSchemaID = "https://lsh.dev/contracts/review-integration/v1/schemas/targeted-validation-request.schema.json"
)
func BuildTargetedValidationRequest(ctx context.Context, repo string, state CompactState, revision string) (TargetedValidationRequest, error)
func BuildTargetedValidationRequestFromSnapshot(ctx context.Context, repo string, state CompactState, revision string, live Snapshot) (TargetedValidationRequest, error)
func BuildTargetedValidationCorrection(ctx context.Context, repo string, state CompactState) (Snapshot, error)
func ValidateTargetedValidationRequest(request TargetedValidationRequest) error
func targetedValidationRequestForCorrection(state CompactState, revision string, fix Snapshot) (TargetedValidationRequest, error)   // unexported, see 6.1
```

**`ValidateTargetedValidationRequest`** (reads no repository), first failure wins:

| Check | Error |
|---|---|
| schema matches, lineage ID valid | `targeted validation request identity is incomplete` |
| request hash, expected revision, target identity, correction target identity, correction paths digest are SHA identities | `targeted validation request content binding is incomplete` |
| correction candidate tree is a Git tree | `targeted validation request candidate tree is invalid` |
| projection is exactly `workspace` or `staged` | `targeted validation request projection is invalid` |
| fix finding IDs non-empty and canonical strings | `targeted validation request finding IDs are not canonical` |
| correction paths non-empty, canonical strings, and their paths digest equals the field | `targeted validation request correction paths do not match their digest` |
| every correction path is a canonical logical path | `targeted validation request correction path is not repository-relative` |
| unless legacy shape (policy `""` and both arrays nil): findings and classifications have one entry per ID … | `targeted validation request causal evidence does not cover every fix finding` |
| … and entry *i* of each has the ID at index *i* (`Finding.ID`, `FindingEvidence.FindingID`) | `targeted validation request causal evidence is not ordered by fix finding IDs` |
| hash recomputes | `targeted validation request hash does not match its binding` |

**`targetedValidationRequestForCorrection(state, revision, fix)`** binds a
repository-validated fix snapshot. It refuses with
`targeted validation request correction binding is invalid` when the initial
snapshot's projection does not canonicalize, `revision` is not a SHA identity,
`fix.Kind` is not `fix-diff`, `fix.Projection` differs from the canonical
initial projection, `fix.LedgerIDs` differs from `state.FixFindingIDs`, or the
fix paths fall outside the correction scope (`correctionScopeRefused(fix.Paths,
state.GenesisPaths)`). Then: projection is `workspace` when the canonical
projection is empty, else `staged`; policy content from
`state.FrozenPolicyForTargetedValidation()` (error returned); causal evidence
(below); the request takes `LineageID`, `ExpectedRevision = revision`,
`TargetIdentity = state.InitialSnapshot.Identity`, a copy of
`FixFindingIDs`, the fix snapshot's candidate tree, identity, a copy of its
paths and its paths digest; the hash is set and the request validated.

**Causal evidence** (from `state`): `FixFindingIDs` must equal their
canonical form (`targeted validation causal evidence has non-canonical frozen
fix findings`); `state.CompactReviewView()` (error returned); the view's fix
IDs must be canonical and equal the state's (`targeted validation causal
evidence does not match admitted fix findings`);
`validateCompactReviewConsumerState(state, view)` (error returned); view
findings must have unique IDs (`targeted validation causal evidence repeats
an admitted finding`); for each fix ID in order there must be a finding and a
classification whose `FindingID` equals the ID (`targeted validation causal
evidence does not match the frozen fix findings`). The findings (proof refs
copied) and classifications are returned in fix-ID order.

**Build** (both entry points), in order:

1. `ctx.Err()`.
2. `state.Validate()`.
3. state `correction_required` with its correction attempt consumed →
   `ErrCompactCorrectionConsumed`.
4. `revision != state.CapturePhaseRevision` →
   `targeted validation request requires the exact compact capture phase`.
5. `CompactAuthoritativeStore(ctx, repo, state.LineageID)` (error returned),
   `Load()`; a load error, a different stored capture revision, or a stored
   state not `compactStateEqual` to `state` →
   `targeted validation request requires the current compact capture phase`.
6. state not `correction_required`, nil `ProposedCorrectionLines`, or no fix
   IDs → `targeted validation request requires a forecasted compact correction`.
7. The fix snapshot: from live Git (`BuildTargetedValidationCorrection`) or,
   for `…FromSnapshot`, from the captured live snapshot (below). Errors returned.
8. Fix candidate tree equal to the current candidate tree, or fix identity
   equal to the current identity → `targeted validation request requires a
   changed correction candidate`.
9. `admitCorrectionScope(fix.Paths, state.GenesisPaths)` (error returned).
10. `targetedValidationRequestForCorrection(state, revision, fix)`.

**`BuildTargetedValidationCorrection`**: projection is the initial snapshot's
(empty → `workspace`). When the initial kind is `base-diff`, a live
`base-diff` snapshot is built first (base ref = initial base tree, intended
untracked = initial list); if its candidate tree differs from the current
candidate tree (a committed correction), the fix comes from that snapshot
(next paragraph). Otherwise, and for every other kind, the fix is
`SnapshotBuilder.Build` of a `fix-diff` target with base ref = current
candidate tree, the initial intended-untracked list and ledger IDs = fix IDs.

**Fix from a live snapshot**: the projection must canonicalize (error
returned) and equal the live snapshot's projection (`targeted validation live
snapshot uses a different correction projection`); the live intended list
must equal the initial one (`targeted validation live snapshot uses a
different intended-untracked set`); the live snapshot must pass
`ValidateEvidence`; changed paths are taken from the current candidate tree
to the live candidate tree; the fix is `fix-diff` with the canonical
projection, the live `UnbornHead`, base = current candidate tree, candidate =
live candidate tree, those paths and their digest, the initial intended list,
the live intended-untracked proof, ledger IDs = fix IDs, and identity from
`snapshotIdentityForProjection`; it must pass `ValidateEvidence`.

### 5.2 Corrected candidate inspection

```go
type CorrectedCandidateInspectionRepositoryContextError struct{ cause error }
func (err *CorrectedCandidateInspectionRepositoryContextError) Error() string  // cause's message
func (err *CorrectedCandidateInspectionRepositoryContextError) Unwrap() error  // cause

func ResolveCorrectedCandidateInspection(ctx context.Context, repo string, repositoryContextHandle string, request TargetedValidationRequest) (Snapshot, error)
func ResolveCorrectedCandidateInspectionBinding(ctx context.Context, repo string, repositoryContextHandle string, binding ReviewRepositoryContextBinding, requestHash string) (SnapshotBuilder, Snapshot, error)
```

`internal/cli` (`review_inspect_candidate.go`) uses `errors.As` on the error
type to recognize repository-context failures.

**`ResolveCorrectedCandidateInspection`**, in order:

1. `ValidateTargetedValidationRequest` fails →
   `corrected candidate inspection request is invalid`.
2. Resolve the handle. A handle starting with `rctx2_`
   (`reviewRepositoryContextV2HandlePrefix`) goes to
   `resolveReviewRepositoryContextV2TokenForCorrectedInspection(ctx, repo, handle, requested)`
   with `requested = {LineageID, TargetIdentity: CorrectionTargetIdentity, Revision: ExpectedRevision}`;
   any other handle to `resolveOpaqueReviewRepositoryContext(ctx, handle)`
   (the `repo` argument is not used then). Both return the repository to use
   and a binding. A failure → `&CorrectedCandidateInspectionRepositoryContextError{cause}`.
3. Binding lineage, revision or target identity differ from the request →
   `corrected candidate inspection context does not match request`.
4. Load the authoritative store of the lineage (errors returned).
5. The loaded state must have the request's capture revision and lineage, be
   `correction_required`, have non-nil `ProposedCorrectionLines`, and not be
   consumed → else `corrected candidate inspection requires current
   unconsumed correction authority`.
6. Rebuild the correction snapshot without reading the worktree: `fix-diff`,
   canonical initial projection (error returned), `UnbornHead` and
   `GeneratedPathInterpretation` from the current snapshot, base = current
   candidate tree, candidate = request tree, paths and digest from the
   request, intended = initial list, ledger IDs = fix IDs, intended-untracked
   proof from `untrackedProof` (error returned), identity from
   `snapshotIdentityForProjection`.
7. `ValidateEvidence` fails or the identity differs from the request's
   correction target identity → `corrected candidate inspection tree evidence
   does not match request`.
8. `targetedValidationRequestForCorrection(state, state.CapturePhaseRevision,
   correction)` fails or is not `reflect.DeepEqual` to the request →
   `corrected candidate inspection request does not match authority`.
9. Return the correction snapshot.

**`ResolveCorrectedCandidateInspectionBinding`**, in order:

1. `resolveTargetedValidationReviewRepositoryContext(ctx, repo, handle, binding)`
   returns repository, context binding and a frozen record (with
   `RequestHash` and `CorrectionCandidateTree`); failure → the context error
   type.
2. Context binding `!=` binding → `corrected candidate inspection context does
   not match binding`.
3. Frozen request hash differs from `requestHash` → `corrected candidate
   inspection request hash does not match authority`.
4. Load the store of `binding.LineageID` (errors returned); the state must
   have capture revision `binding.Revision`, be `correction_required` with
   non-nil proposed lines and not consumed → `corrected candidate inspection
   requires current unconsumed correction authority`.
5. Re-derive the request from authority for the frozen candidate tree: the
   correction snapshot as in step 6 above but with paths computed by
   `changedPaths(current candidate tree, frozen tree)` and without a
   generated-path interpretation, validated with `ValidateEvidence`, then
   `targetedValidationRequestForCorrection` at the state's capture revision.
   Any error, a correction identity different from `binding.TargetIdentity`,
   or a hash different from `requestHash` → `corrected candidate inspection
   request hash does not match authority`.
6. `ResolveCorrectedCandidateInspection(ctx, repo, handle, request)`; its
   errors are returned.
7. Return `SnapshotBuilder{Repo: <resolved repo>}` and the snapshot.

### 5.3 Correction plan request

```go
const (
	CorrectionPlanRequestSchema   = "lsh.review-correction-plan-request/v1"
	CorrectionPlanRequestSchemaID = "https://lsh.dev/contracts/review-integration/v1/schemas/correction-plan-request.schema.json"
)
var ErrCorrectionPlanRequestUnbuildable = errors.New("correction plan request cannot be built from admitted authority")

func BuildCorrectionPlanRequest(state CompactState, revision string) (CorrectionPlanRequest, error)
func ValidateCorrectionPlanRequest(request CorrectionPlanRequest) error
```

Unexported errors: `errCorrectionPlanRequestBudgetInvalid`
(`correction plan request budget is invalid`) and
`errCorrectionPlanRequestNonActionableFinding` (`correction plan request
contains a non-actionable finding`). Type
`correctionPlanRequestUnbuildableError struct{ cause error }` (value
receivers): `Error()` is the cause's message; `Unwrap() []error` returns
`[cause, ErrCorrectionPlanRequestUnbuildable]`, so `errors.Is` matches both.

**`ValidateCorrectionPlanRequest`**, first failure wins:

| Check | Error |
|---|---|
| schema, lineage ID, request hash / expected revision / target identity SHA identities | `correction plan request identity is incomplete` |
| `1 <= CorrectionBudget <= MaxCorrectionChangedLines` (200) | `correction plan request budget is invalid` |
| fix IDs non-empty, canonical strings, and as many as findings | `correction plan request finding IDs are not canonical` |
| each finding: ID equals the fix ID at its index; as a `Finding` (ID, lens, location, severity, claim, proof refs) it passes `validateStructuredFinding` (non-blank fields, ≥1 concrete proof ref, severity `BLOCKER`/`CRITICAL`/`WARNING`/`SUGGESTION` exactly); evidence concrete; evidence class `deterministic`/`inferential`/`insufficient`; causal disposition `introduced`/`behavior-activated`/`worsened` | `correction plan request contains a non-actionable finding` |
| hash recomputes | `correction plan request hash does not match its binding` |

**`BuildCorrectionPlanRequest`**, in order:

1. `revision != state.CapturePhaseRevision` → `correction plan request
   requires the exact compact capture phase`.
2. state not `correction_required`, consumed, or no fix IDs → `correction plan
   request requires an available compact correction`.
3. fix IDs not canonical → `correction plan request finding IDs are not
   canonical`.
4. `state.CompactReviewView()` (error returned).
5. view fix IDs not canonical or not equal → `correction plan request findings
   are not satisfied by admitted compact authority`.
6. `validateCompactReviewConsumerState(state, view)` (error returned).
7. For each fix ID in order: the view must have the finding (a later duplicate
   ID in the view wins), a classification, and an outcome `corroborated` or
   `inconclusive` → else `correction plan request finding is not accepted by
   compact authority`. The projected finding copies lens, location, severity,
   claim, a copy of proof refs, and takes evidence = classification proof,
   class and causality from the classification.
8. The request takes `LineageID`, `ExpectedRevision = revision`,
   `TargetIdentity = state.CurrentSnapshot.Identity`, `CorrectionBudget`, a
   copy of fix IDs and the findings; the hash is set.
9. `ValidateCorrectionPlanRequest`: a budget or non-actionable error is
   returned wrapped as `correctionPlanRequestUnbuildableError` (same message,
   also `ErrCorrectionPlanRequestUnbuildable`); any other error unwrapped.

`validateCompactReviewConsumerState(state CompactState, view CompactReviewView) error`
is defined in this file and simply delegates to `validateCompactReviewLifecycle`
(`compact.go`); both requests use it.

## 6. Seam

Lists built mechanically by type-checking the package (all files, tests
included) and recording every use whose object is declared in a unit file
but used from another file, and the reverse.

### 6.1 Identifiers the unit defines and others use

Exported identifiers used outside the package (`internal/cli`, production
and tests): `BuildCorrectionPlanRequest`, `BuildTargetedValidationCorrection`,
`BuildTargetedValidationRequest`, `BuildTargetedValidationRequestFromSnapshot`,
`CorrectedCandidateInspectionRepositoryContextError`, `CorrectionPlanFinding`,
`CorrectionPlanRequest`, `CorrectionPlanRequestSchemaID`,
`ErrCorrectionPlanRequestUnbuildable`, `ResolveCorrectedCandidateInspectionBinding`,
`TargetedValidationRequest`, `TargetedValidationRequestSchema`,
`ValidateCorrectionPlanRequest`, `ValidateTargetedValidationRequest`. The
CLI marshals and reads both request types by field, so every field, JSON tag
and the absence of `omitempty` are part of the contract.

Used by non-test files of the package outside the unit:

| Identifier | Used in |
|---|---|
| `TargetedValidationRequest` (fields `CorrectionCandidateTree`, `CorrectionPaths`, `CorrectionPathsDigest`, `CorrectionTargetIdentity`, `ExpectedRevision`, `LineageID`, `RequestHash`, `TargetIdentity`) | `compact_recovered_evidence.go`, `compact_reviewer_capture.go`, `repository_locator.go`, `authority_disposition_plan.go`, `target_status.go` |
| `BuildTargetedValidationRequest` | `repository_locator.go` |
| `ValidateTargetedValidationRequest` | `compact_reviewer_capture.go` |
| `targetedValidationRequestForCorrection(state CompactState, revision string, fix Snapshot) (TargetedValidationRequest, error)` | `compact_recovered_evidence.go`, `compact_reviewer_capture.go` (recovery attests imported validator evidence with it) |

Used by test files (same name and shape required):

| Identifier | Shape | Test files |
|---|---|---|
| every exported name of section 5 | as declared | `targeted_validation_request_test.go`, `correction_plan_request_test.go`, `artifact_admission_test.go`, `compact_reviewer_capture_test.go`, `compact_active_authority_test.go`, `compact_recovered_evidence_test.go`, `compact_store_test.go`, `target_status_test.go`, `rt_t5_contract_test.go` |
| `targetedValidationRequestHash` | `func(TargetedValidationRequest) string` | `targeted_validation_request_test.go`, `rt_t5_contract_test.go` |
| `correctionPlanRequestHash` | `func(CorrectionPlanRequest) string` | `artifact_admission_test.go`, `rt_t5_contract_test.go` |
| `correctionPlanRequestUnbuildableError` with field `cause` | struct literal, `Error()` | `rt_t5_contract_test.go` |
| `CorrectedCandidateInspectionRepositoryContextError` field `cause` | struct literal | `rt_t5_contract_test.go` |
| struct fields of every exported record | keyed literals | the tests above |

No package-level variable of the unit is reassigned by tests.

Every other name declared in these files (`buildTargetedValidationRequest`,
`targetedValidationFixFromSnapshot`, `targetedValidationCausalEvidence`,
`validateTargetedValidationCausalEvidence`,
`frozenCorrectedCandidateInspectionRequest`,
`validateCompactReviewConsumerState`, `errCorrectionPlanRequestBudgetInvalid`,
`errCorrectionPlanRequestNonActionableFinding`) is internal to the unit,
subject to the deadcode rule of 6.5.

### 6.2 Identifiers the unit uses from the rest of the package

Do not redefine these. Types and constants: `CausalBehaviorActivated`,
`CausalDisposition`, `CausalIntroduced`, `CausalWorsened`, `CompactReviewView`,
`CompactState`, `DiffStat`, `EvidenceClass`, `Finding`, `FindingEvidence`,
`MaxCorrectionChangedLines`, `OutcomeCorroborated`, `OutcomeInconclusive`,
`Projection`, `ProjectionStaged`, `ProjectionWorkspace`,
`ReviewRepositoryContextBinding`, `Snapshot`, `SnapshotBuilder`,
`StateCorrectionRequired`, `Target`, `TargetBaseDiff`,
`TargetBaseWorkspaceOverlay`, `TargetCurrentChanges`, `TargetExactRevision`,
`TargetFixDiff`, `TargetKind`, `ErrCompactCorrectionConsumed`,
`reviewRepositoryContextV2HandlePrefix`, `semanticSourceExtensions`.

Functions and methods: `CompactAuthoritativeStore`, `(CompactStore).Load`,
`(CompactState).CompactReviewView`, `(CompactState).CorrectionAttemptConsumed`,
`(CompactState).FrozenPolicyForTargetedValidation`, `(CompactState).Validate`,
`(SnapshotBuilder).Build`, `(SnapshotBuilder).BuildStoredSnapshot`,
`(SnapshotBuilder).DiffStats`, `(SnapshotBuilder).ValidateEvidence`,
`(SnapshotBuilder).changedPaths`, `(SnapshotBuilder).repositoryRoot`,
`(SnapshotBuilder).untrackedProof`, `SnapshotsEqualExact`,
`admitCorrectionScope`, `asciiLower`, `canonicalPaths`, `canonicalProjection`,
`canonicalStrings`, `compactStateEqual`, `correctionScopeRefused`,
`digestPaths`, `equalStrings`, `isConcreteEvidence`,
`isConfigurationReviewPath`, `isOperationalMarkdownPath`,
`isStaticMDXDocument`, `isSupportedEvidenceClass`,
`isolatedImmutableTreeGit`, `normalizeLogicalPath`,
`resolveOpaqueReviewRepositoryContext`,
`resolveReviewRepositoryContextV2TokenForCorrectedInspection`,
`resolveTargetedValidationReviewRepositoryContext`, `runGitIsolated`,
`snapshotIdentityForProjection`, `validGitTree`, `validSHA256`,
`validateCompactReviewLifecycle`, `validateLineageID`,
`validateStructuredFinding`.

### 6.3 File names

Keep the three file names: `.deadcode-baseline.txt` and
`.refusal-ratchet-baseline.txt` key entries by file path (6.5), and the
partition plan names them. No build tags.

### 6.4 Names declared by test files

Non-test code must not declare any of these (top-level names declared by
`_test.go` files of `package reviewtransaction`; `go vet` reports any
collision): every name starting with `contractT5` or `contractT11`, every
`Test…` name, and:

`DeriveHistoricalReviewRepositoryContextHandle`, `SetRARPrivateDirectoryPrimitivesForTest`, `SetRARPrivateModeProbeForTest`, `abandonAuthorizationActor`, `abandonAuthorized`, `abandonEntryAbsent`, `abandonFixtureRequest`, `abandonPerEligibility`, `abandonQuarantineCount`, `accountingOnlyEscalatedRecoverableState`, `acknowledgedPredecessorFixture`, `addActiveAdmittedAuthority`, `addAdmittedResult`, `addMaterialCandidate`, `admittedReviewRecord`, `admittedReviewState`, `admitCompactRoleTestResult`, `admitCompactTestLens`, `admitFrozenScopeRecoveryLens`, `admitLensResultForTest`, `admitTestLensRoleResult`, `admittedCorrectionAuthority`, `admittedFixtureFinding`, `admittedFixtureFindingWithProof`, `admittedLensValueForTest`, `admittedRefuterValue`, `admittedRoleResultsForTest`, `advanceCompactCorrectionForTest`, `alternateScopeCompactLineage`, `approvedCompactFixture`, `approvedTargetStatusLineage`, `assertCompactRecordUnchanged`, `assertGitIsolatedEnv`, `assertNoTempResidue`, `assertPathMissing`, `authorityDispositionFixture`, `authorityDispositionPlanForTest`, `authorityRepairFixture`, `baseDiffApprovedFixture`, `baseDiffCompactCorrectionFixture`, `baseDiffCorrectionAuthority`, `baseDiffCorrectionRepo`, `benchFixtureEntry`, `bindTargetedValidationForTest`, `blockingCompactStateForTest`, `buildCompactFixture`, `buildFrozenReviewingStatus`, `captureAdmittedCorrectionFinding`, `capturedCandidateSubject`, `capturedReviewerResultForTest`, `chainOfEscalatedLineages`, `cleanupRepository`, `commitAll`, `commitCompactCorrection`, `commitFile`, `compactAbandonFixture`, `compactAbandonStoreForTest`, `compactAuthorityStorePaths`, `compactCorrectionFixture`, `compactEscalatedFixture`, `compactFixtureCaptureOptions`, `compactFixtureCorrection`, `compactFixtureEvidence`, `compactFixtureFinding`, `compactFixtureLensSet`, `compactFixtureOptions`, `compactFixtureRepo`, `compactFixtureState`, `compactLensSubject`, `compactRecordBytes`, `compactRevisionForTest`, `compactScopeRecoveryAuthority`, `compactStateForTest`, `compactTestCaptureLens`, `compactTestCompleteLensSet`, `compactTestHarness`, `compactTestState`, `compactTestStore`, `compactValidationForTest`, `copyDirectoryForTest`, `correctionContractionRecoveryFixture`, `correctionRequiredAuthorityFixture`, `correctionRequiredCompactAuthority`, `correctionScopeRecoveryFixture`, `coverageCorrectionFixture`, `createRepositoryContextFixture`, `damageCompactRecord`, `damagedStoreFixture`, `decodeCompactRecordForTest`, `escalatedCompactStoreForTest`, `escalatedFixtureLineage`, `eventuallyCompactRecord`, `expectGitAuthorityPath`, `fakeGitDirectory`, `fakeGitOutput`, `failingFileSystem`, `findingFixture`, `fixtureFinding`, `fixtureFindingEvidence`, `floorTwoBudgetFixture`, `forgeCompactAuthorization`, `forwardAuthorityFixture`, `freshRepoForTest`, `frozenCandidateFixture`, `frozenReviewingAuthority`, `gitBudgetFixture`, `gitInRepo`, `gitOutputFixture`, `gitTestRepository`, `historicalCompactFixture`, `historicalFixtureBytes`, `historicalReleaseFixture`, `identityLeaseFixture`, `inspectAuthorityFixture`, `intendedUntrackedFixture`, `invalidatedCompactFixture`, `issueRepositoryContextForTest`, `lensResultForTest`, `lineageGraphFixture`, `loadCompactRecordForTest`, `makeBareRemote`, `materialCandidateFixture`, `mustCompactRecord`, `mustJSON`, `mustLoadCompactRecord`, `mustSnapshot`, `mustWriteFile`, `nativeRequestFixture`, `newCompactRepo`, `newGitRepo`, `newTestRepo`, `pathQuoteFixture`, `pendingCompactCorrection`, `persistCompactRecordForTest`, `persistMixedOutcomeCorrectionAuthority`, `persistMixedOutcomeCorrectionAuthorityFrom`, `prePRFixture`, `priorSchemaFixture`, `privateModeCapabilityFixture`, `processControlFixture`, `projectionCompatibilityFixture`, `quarantineFixture`, `rddModeFixture`, `readCompactRecord`, `reclaimFixture`, `recordCompactCorrectionAttempt`, `recoveredEvidenceFixture`, `refuterValueForTest`, `repoWithCommit`, `repositoryContextFixture`, `resultReopenFixture`, `reviewModeCLIFixture`, `reviewerEnvelopeFixture`, `rewriteCompactState`, `runGitForTest`, `scopeRecoveryFixture`, `scopedWalkFixture`, `selectorlessCorrectionFixture`, `setCompactStateField`, `shadowFixture`, `snapshotEmptyTreeFixture`, `snapshotFixture`, `startCompactLineage`, `startCompactReview`, `storeLockFixture`, `storeResetFixture`, `targetStatusCurrentChangesRequest`, `targetStatusOperationalFailureFixture`, `targetedValidationRequestFixture`, `targetedValidationRequestFixtureWithFrozenPolicy`, `terminalConsumptionFixture`, `testCompactCandidate`, `testCompactState`, `testFinding`, `testGitRepo`, `testRepo`, `testSnapshot`, `unachievableLensFixture`, `unsupportedFilesystemFixture`, `writeApprovedTargetStatusHistory`, `writeCompactRecord`, `writeFile`, `writeTerminalTargetStatusAuthority`, `writeTestFile`.

(The authoritative list is whatever `go vet ./internal/reviewtransaction`
accepts; regenerate it mechanically when in doubt.)

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`scripts/deadcode-ratchet.sh`, keyed by file and
  symbol, line numbers ignored). No entry of `.deadcode-baseline.txt` names a
  file of this unit: every function in these files must stay reachable from
  `cmd/lsh`, or the ratchet fails. (The 49 entries it held for the
  verification contract went with the deleted files.)
- **Refusal ratchet** (`internal/cli/refusal_resolution_ratchet_test.go`,
  baseline `.refusal-ratchet-baseline.txt`; it scans `internal/reviewtransaction`
  too). Every `errors.New`/`fmt.Errorf` with a literal first argument and no
  `%w` must name a CLI command of the binary (the word "lsh", a space, a
  subcommand), carry
  `// refusal:by-design <operator-knowledge|world-action|human-authority>: <reason>`
  on the same line or the line above, or be frozen in the baseline under its
  file and exact message. A frozen entry that matches no site fails. For this
  unit:
  - frozen: 13 messages of `targeted_validation_request.go` (all listed in
    the baseline file; each is one of the messages quoted in section 5). Each
    must keep a site with exactly that literal in that file.
  - carry a by-design marker today (keep the marker, class in brackets):
    `targeted_validation_request.go`: `…requires the exact compact capture phase`,
    `…requires the current compact capture phase`, the four `targeted
    validation causal evidence …` messages [world-action], `…causal evidence
    does not cover every fix finding` [operator-knowledge], `…causal evidence
    is not ordered by fix finding IDs` [world-action];
    `corrected_inspection.go`: all nine refusals [operator-knowledge], except
    `…tree evidence does not match request` [world-action];
    `correction_plan_request.go`: all eleven refusals including
    `ErrCorrectionPlanRequestUnbuildable` and both unexported sentinels
    [world-action].
  A marker may not be combined with a message that names a CLI command and
  must sit next to a site.
- **Guard-population marker** (`internal/cli/guard_population_test.go`, which
  scans this package): `corrected_inspection.go` has one comment
  `guard:population corrected-inspection-handle-format too-tight: <claim>`
  directly above the handle-prefix `switch`. If kept, it must follow the
  grammar `guard:population <family> <too-tight|too-loose|fail-closed>: <claim>`
  and sit directly above an `if`, `switch` or `return`.
- **`TestCompactReceiptAndGateAPIsAreAbsentFromProductionPackages`**
  (`compact_receipt_gate_removal_guard_test.go`) scans every production file
  of the package: none may declare or use the retired receipt/gate API names
  it lists (`AssessCompactGateTarget`, `CompactReceipt`, `EvaluateCompactGate`,
  …).
- **`TestSourceStringsHaveNoRetiredWorkflowText`** scans `internal/cli` and
  `internal/tui` only; **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**
  walks the whole repository: no string literal may spell `--agent <a
  compiled agent ID>`. The unit has none.
- `internal/gofmtcheck` requires gofmt-clean tracked files.

## 7. Tests

Existing tests around the unit: `targeted_validation_request_test.go`,
`correction_plan_request_test.go`, `artifact_admission_test.go`,
`compact_reviewer_capture_test.go`, `compact_recovered_evidence_test.go`,
`compact_active_authority_test.go`, `compact_store_test.go`, and the
`internal/cli` review tests that build and capture both requests.

Added: `internal/reviewtransaction/rt_t5_contract_test.go` (`TestContractT5…`).
It pins every constant and sentinel message of the unit; the JSON of both
requests byte for byte; both request hashes against a literal and against an
independent recomputation of their construction; the paths digest
construction; every validation error string of section 5 that does not need
compact authority; and the error types. Its verification-contract tests were
deleted with that code.

### Not pinned by a test

- The success paths of `BuildTargetedValidationRequest`,
  `BuildTargetedValidationRequestFromSnapshot`,
  `BuildTargetedValidationCorrection`, `BuildCorrectionPlanRequest`,
  `ResolveCorrectedCandidateInspection` and
  `ResolveCorrectedCandidateInspectionBinding`, and their authority-dependent
  refusals: they need a complete compact authority (reviewed, classified,
  correction-required lineage) that only the other units can produce;
  `targeted_validation_request_test.go` and `correction_plan_request_test.go`
  cover them through those units' fixtures. Only their earliest refusals
  (cancelled context, invalid request, capture revision, state, unsorted IDs)
  are pinned.
- Repository-context handle resolution (`rctx2_` versus opaque handles): it
  belongs to `repository_locator.go` and may read lsh's own state directories.

## 8. Defects and oddities (pinned as-is)

Items about the removed verification contract were dropped with it.

1. **`workspace` spelled out is required in a targeted validation request**
   (empty is rejected there), although `canonicalProjection` treats `""` and
   `workspace` as the same projection.
2. **The targeted validation request binds the initial snapshot identity**
    (`target_identity`), while the correction plan request binds the current
    snapshot identity.
3. **`BuildCorrectionPlanRequest` lets a later duplicate finding ID win**,
    while the targeted request refuses duplicates (`…repeats an admitted
    finding`).
4. **The correction plan request validator is looser than its JSON schema**:
    it accepts any non-blank lens, `WARNING`/`SUGGESTION` severities and the
    `insufficient` evidence class, which the schema forbids.
5. **A legacy-shaped targeted request (no policy, nil causal arrays) passes
    validation but can never pass `ResolveCorrectedCandidateInspection`**,
    whose deep-equality check compares it with a freshly derived full-shape
    request.
6. **`frozenCorrectedCandidateInspectionRequest` leaves the generated-path
    interpretation empty** while the canonical resolver copies it from the
    current snapshot; only the identity and hash are compared, so the
    difference is invisible.
7. **Unknown JSON fields are ignored** when decoding every record of this
    unit; only the digest or hash detects tampering with known fields.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/guard_population_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/refusal_resolution_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/reviewtransaction/artifact_admission_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_active_authority_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_receipt_gate_removal_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_recovered_evidence_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_reviewer_capture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_store_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/correction_plan_request_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/target_status_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/targeted_validation_request_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
