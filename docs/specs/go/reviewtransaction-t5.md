# Package `internal/reviewtransaction`, unit T5 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`, no build tags):
`verification_contract.go`, `verification_convergence.go`,
`targeted_validation_request.go`, `corrected_inspection.go`,
`correction_plan_request.go`. The rest of the package is not part of the unit
and must keep compiling against it; section 6 lists what it and the tests rely
on. See `docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

Three independent parts:

| Part | Files | What it does |
|---|---|---|
| Proportional verification contract | `verification_contract.go`, `verification_convergence.go` | versioned, digest-sealed records that decide whether a candidate needs functional verification, which owner-issued checks run, what a result binds, and what a correction must rerun; a gate that folds four effect dimensions into one decision; a resnapshot check that a verifier did not change its own subject |
| Targeted validation request | `targeted_validation_request.go`, `corrected_inspection.go` | the provider-owned input of the scoped validator that checks one bounded correction, its hash, and the resolution of the immutable corrected candidate for inspection |
| Correction plan request | `correction_plan_request.go` | the provider-owned input for planning one bounded correction, built from compact authority, and its hash |

Today the verification-contract records are produced and checked only by
tests (all their constructors are in the deadcode baseline, section 6.5); the
two request formats are live and cross the `internal/cli` boundary as JSON.

Dependencies on other packages: standard library only (`crypto/sha256`,
`encoding/hex`, `encoding/json`, `encoding/xml`, `regexp`, `sort`, `reflect`,
`unicode/utf8`, `path`, `context`, `errors`, `fmt`). Everything else comes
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
| verification ID | 1–160 bytes, no surrounding whitespace, only `a-z 0-9 . _ - / :`, first character `a-z` or `0-9` |
| canonical ID list | non-nil, every entry a verification ID, strictly increasing (sorted, unique) |
| canonical SHA list | non-nil, every entry a SHA identity, strictly increasing |
| paths digest | `sha256:` + hex SHA-256 of `"lsh.paths/v1\x00"` followed, for each path in order, by `<decimal byte length>\x00<path>\x00` (`digestPaths`) |

"Non-nil" matters: a JSON `null` or a missing array decodes to a nil slice and
is rejected where an explicit array is required; `[]` is accepted.

## 3. Formats

All records are encoded with `encoding/json` defaults: fields in struct
declaration order (the order of the tables below), no indentation, HTML
escaping on. Unknown JSON fields are ignored when decoding (no
`DisallowUnknownFields`); a record is trusted only after its `Validate`
function accepts it. Every schema is a single version (`/v1`); there is no
older version to read and no newer version is accepted. No schema under
`contracts/review-integration/` covers the verification-contract records;
the two request formats have schemas (sections 3.8 and 3.9).

### 3.1 Domain-separated digest

Four records carry a `digest` field computed the same way:

```
digest = "sha256:" + lowercase hex( SHA-256( domain || 0x00 || json.Marshal(record with digest = "") ) )
```

The preimage is the full record as marshalled with its `digest` field set to
the empty string (the key `"digest":""` is present in the preimage). Domains:

| Record | Domain |
|---|---|
| `VerificationApplicability` | `lsh.verification-applicability-digest/v1` |
| `VerificationPlanRegistry` | `lsh.verification-plan-registry-digest/v1` |
| `VerificationPlan` | `lsh.verification-plan-digest/v1` |
| `CorrectionImpactClosure` | `lsh.correction-impact-closure-digest/v1` |

The internal function names are `verificationApplicabilityDigest`,
`verificationRegistryDigest`, `verificationPlanDigest`,
`correctionImpactClosureDigest` (each `func(value T) (string, error)`; the
error is a marshal error and never happens in practice), sharing
`verificationContractDigest(domain string, value any) (string, error)`.

### 3.2 `VerificationSubject`

| Field | JSON | Type |
|---|---|---|
| `Kind` | `kind` | `TargetKind` |
| `Projection` | `projection,omitempty` | `Projection` |
| `UnbornHead` | `unborn_head,omitempty` | `bool` |
| `BaseTree` | `base_tree` | `string` |
| `CandidateTree` | `candidate_tree` | `string` |
| `PathsDigest` | `paths_digest` | `string` |
| `SnapshotIdentity` | `snapshot_identity` | `string` |

The struct is compared with `==` (it has only comparable fields; keep it so).
Example:

```json
{"kind":"current-changes","base_tree":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","paths_digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","snapshot_identity":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
```

With `Kind: base-diff`, `Projection: staged`, `UnbornHead: true` the keys
`"projection":"staged","unborn_head":true` follow `kind`.

### 3.3 `VerificationPlanRegistry` (`lsh.verification-plan-registry/v1`)

| Field | JSON | Type |
|---|---|---|
| `Schema` | `schema` | `string` |
| `PolicyHash` | `policy_hash` | `string` |
| `OperationalPaths` | `operational_paths` | `[]string` |
| `Obligations` | `obligations` | `[]VerificationObligation` |
| `Digest` | `digest` | `string` |

`VerificationObligation`:

| Field | JSON | Type |
|---|---|---|
| `ID` | `id` | `string` |
| `RequirementRef` | `requirement_ref` | `string` |
| `ArgvRef` | `argv_ref` | `string` |
| `CapabilityRef` | `capability_ref` | `string` |
| `Cost` | `cost` | `VerificationCost` |
| `MandatoryGlobal` | `mandatory_global,omitempty` | `bool` |

`VerificationObligation` is also compared with `==`. Example (policy
`sha256:e…e`, paths `tools/check.txt`, `ci/run.txt`, two obligations):

```json
{"schema":"lsh.verification-plan-registry/v1","policy_hash":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","operational_paths":["ci/run.txt","tools/check.txt"],"obligations":[{"id":"build","requirement_ref":"sha256:3333333333333333333333333333333333333333333333333333333333333333","argv_ref":"sha256:4444444444444444444444444444444444444444444444444444444444444444","capability_ref":"go:build","cost":"long","mandatory_global":true},{"id":"lint","requirement_ref":"sha256:1111111111111111111111111111111111111111111111111111111111111111","argv_ref":"sha256:2222222222222222222222222222222222222222222222222222222222222222","capability_ref":"shell","cost":"quick"}],"digest":"sha256:0667c38764fbe6f5ea74931486aabfefa1956b23f476b09a5c17d03e5162772d"}
```

The same policy with no paths and no obligations has digest
`sha256:9ff1ebc7f9d4e2ab7d1094bd4c501bccaa8eb377ead42ab40279d846cb259e5c`
(`"operational_paths":[],"obligations":[]`).

### 3.4 `VerificationApplicability` (`lsh.verification-applicability/v1`)

| Field | JSON | Type |
|---|---|---|
| `Schema` | `schema` | `string` |
| `ClassifierVersion` | `classifier_version` | `string` (`lsh.verification-classifier/v1`) |
| `Subject` | `subject` | `VerificationSubject` |
| `PolicyHash` | `policy_hash` | `string` |
| `RegistryDigest` | `registry_digest` | `string` |
| `Decision` | `decision` | `VerificationApplicabilityValue` |
| `ContentActivity` | `content_activity` | `VerificationContentActivity` |
| `Reasons` | `reasons` | `[]VerificationApplicabilityReason` |
| `EvidenceRefs` | `evidence_refs` | `[]string` |
| `Digest` | `digest` | `string` |

`VerificationApplicabilityReason` is `{Code VerificationApplicabilityReasonCode "code"; Path string "path,omitempty"}`
and is compared with `==`. Example (subject of 3.2, registry of 3.3, one
`active_source` reason, no evidence):

```json
{"schema":"lsh.verification-applicability/v1","classifier_version":"lsh.verification-classifier/v1","subject":{…3.2…},"policy_hash":"sha256:eeee…eeee","registry_digest":"sha256:0667c38764fbe6f5ea74931486aabfefa1956b23f476b09a5c17d03e5162772d","decision":"applicable","content_activity":"active","reasons":[{"code":"active_source","path":"main.go"}],"evidence_refs":[],"digest":"sha256:65b37b96703d286f36c2ec8c0950b7a29dd0347fbeb506b0433ecb8995f8fd80"}
```

The same record with decision `unknown`, activity `unknown` and the single
reason `{"code":"unknown_content"}` has digest
`sha256:01d05f591f33f6269d1b3644eda1e1f595289379bc3a652d3ff82348e390d146`.
(The contract test holds the full literal JSON.)

### 3.5 `VerificationPlan` (`lsh.verification-plan/v1`)

| Field | JSON | Type |
|---|---|---|
| `Schema` | `schema` | `string` |
| `Subject` | `subject` | `VerificationSubject` |
| `PolicyHash` | `policy_hash` | `string` |
| `RegistryDigest` | `registry_digest` | `string` |
| `ApplicabilityDigest` | `applicability_digest` | `string` |
| `Applicability` | `applicability` | `VerificationApplicabilityValue` |
| `Obligations` | `obligations` | `[]VerificationObligation` |
| `Digest` | `digest` | `string` |

The plan built from the applicable example of 3.4 and the registry of 3.3
carries both obligations in registry order and has digest
`sha256:a07286838ef48c99725745068616b25538677230d3ba14d37171704298d12401`;
the plan from the `unknown` example has `"obligations":[]` and digest
`sha256:57f2f4a61110192bc4e2bbedba7cac5a9fe6457b4b63d597dd22ec608ac4d931`.

### 3.6 `VerificationResultRef` (`lsh.verification-result-ref/v1`)

| Field | JSON | Type |
|---|---|---|
| `Schema` | `schema` | `string` |
| `ResultRef` | `result_ref` | `string` |
| `Subject` | `subject` | `VerificationSubject` |
| `PolicyHash` | `policy_hash` | `string` |
| `PlanDigest` | `plan_digest` | `string` |
| `ApplicabilityDigest` | `applicability_digest` | `string` |
| `Aggregate` | `aggregate` | `VerificationAggregate` |
| `CompletedObligations` | `completed_obligations` | `[]string` |
| `EvidenceRefs` | `evidence_refs` | `[]string` |

No digest field. Example:

```json
{"schema":"lsh.verification-result-ref/v1","result_ref":"sha256:ffff…ffff","subject":{…},"policy_hash":"sha256:eeee…eeee","plan_digest":"sha256:a07286838ef48c99725745068616b25538677230d3ba14d37171704298d12401","applicability_digest":"sha256:65b37b96703d286f36c2ec8c0950b7a29dd0347fbeb506b0433ecb8995f8fd80","aggregate":"complete","completed_obligations":["build","lint"],"evidence_refs":["sha256:9999…9999"]}
```

### 3.7 `CorrectionImpactClosure` (`lsh.correction-impact-closure/v1`)

| Field | JSON | Type |
|---|---|---|
| `Schema` | `schema` | `string` |
| `OriginalSubject` | `original_subject` | `VerificationSubject` |
| `CorrectedSubject` | `corrected_subject` | `VerificationSubject` |
| `OriginalPlanDigest` | `original_plan_digest` | `string` |
| `CorrectedPlanDigest` | `corrected_plan_digest` | `string` |
| `OriginalPolicyHash` | `original_policy_hash` | `string` |
| `CorrectedPolicyHash` | `corrected_policy_hash` | `string` |
| `OriginalRegistryDigest` | `original_registry_digest` | `string` |
| `CorrectedRegistryDigest` | `corrected_registry_digest` | `string` |
| `AffectedObligations` | `affected_obligations` | `[]string` |
| `MandatoryGlobalObligations` | `mandatory_global_obligations` | `[]string` |
| `RerunObligations` | `rerun_obligations` | `[]string` |
| `Result` | `result` | `VerificationResultRef` |
| `Digest` | `digest` | `string` |

The closure of the contract test (original subject candidate `b…b`,
corrected candidate `d…d`, same registry, complete result) has
`"affected_obligations":["build","lint"],"mandatory_global_obligations":["build"],"rerun_obligations":["build","lint"]`,
corrected plan digest
`sha256:e9e3cd8174600e010cdb80d79b8c896ba6fedbcb4f11debdbf4da3b85acbe74e`
and closure digest
`sha256:baceab9bf511e4ba66029832ddf4b9a68cac8ec558572f940dbf11dacf6392e6`.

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

## 4. Verification contract — API and rules

### 4.1 Constants

```go
const (
	VerificationApplicabilitySchema = "lsh.verification-applicability/v1"
	VerificationPlanRegistrySchema  = "lsh.verification-plan-registry/v1"
	VerificationPlanSchema          = "lsh.verification-plan/v1"
	VerificationResultRefSchema     = "lsh.verification-result-ref/v1"
	CorrectionImpactClosureSchema   = "lsh.correction-impact-closure/v1"
	VerificationClassifierVersion   = "lsh.verification-classifier/v1"
)
```

String types and their constants (`type X string`):

| Type | Constants (name = value) |
|---|---|
| `VerificationApplicabilityValue` | `VerificationApplicable` = `applicable`, `VerificationNotApplicable` = `not_applicable`, `VerificationUnknown` = `unknown` |
| `VerificationContentActivity` | `VerificationContentPassive` = `passive`, `VerificationContentActive` = `active`, `VerificationContentUnknown` = `unknown` |
| `VerificationApplicabilityReasonCode` | `VerificationReasonPassiveDocument` = `passive_document`, `VerificationReasonPassiveImage` = `passive_image`, `VerificationReasonActiveSource` = `active_source`, `VerificationReasonActiveConfig` = `active_configuration`, `VerificationReasonActiveMDX` = `active_mdx`, `VerificationReasonActiveOperational` = `active_operational_document`, `VerificationReasonActiveRegistryPath` = `active_registry_path`, `VerificationReasonMixedContent` = `mixed_content`, `VerificationReasonUnknownBinary` = `unknown_binary`, `VerificationReasonUnknownContent` = `unknown_content`, `VerificationReasonUnknownMode` = `unknown_mode`, `VerificationReasonUnknownModeChange` = `unknown_mode_change`, `VerificationReasonUnknownSubmodule` = `unknown_submodule`, `VerificationReasonUnknownSymlink` = `unknown_symlink` |
| `VerificationCost` | `VerificationCostQuick` = `quick`, `VerificationCostLong` = `long`, `VerificationCostVeryLong` = `very_long`, `VerificationCostUnknown` = `unknown` |
| `VerificationMutationEffect` | `VerificationMutationReadOnly` = `read_only`, `VerificationMutationDestructive` = `destructive` |
| `VerificationPermissionEffect` | `VerificationPermissionOrdinary` = `ordinary`, `VerificationPermissionSensitive` = `permission_sensitive` |
| `VerificationDecision` | `VerificationDecisionRejected` = `rejected`, `VerificationDecisionRecordNotApplicable` = `record_not_applicable`, `VerificationDecisionRecordEvidenceGap` = `record_evidence_gap`, `VerificationDecisionAutoRun` = `auto_run`, `VerificationDecisionFrozenPlanConsent` = `frozen_plan_consent`, `VerificationDecisionImmediateAuthorization` = `immediate_authorization` |
| `VerificationAggregate` | `VerificationAggregateNotRequired` = `not_required`, `VerificationAggregateComplete` = `complete`, `VerificationAggregateFailed` = `failed`, `VerificationAggregatePartial` = `partial`, `VerificationAggregateUnavailable` = `unavailable` |

Error values (`errors.New`):

| Variable | Message |
|---|---|
| `ErrVerificationDimensionMissing` | `verification effect dimension is missing` |
| `ErrVerificationDimensionUnsupported` | `verification effect dimension is unsupported` |
| `ErrVerificationAuthorizationStale` | `verification authorization does not bind the exact frozen plan` (declared, never returned) |
| `ErrVerificationSubjectMutated` | `verification subject mutated during final verification` |

### 4.2 Effect profile and gate

```go
type VerificationEffectProfile struct {
	Applicability    VerificationApplicabilityValue `json:"applicability"`
	Cost             VerificationCost               `json:"cost"`
	MutationEffect   VerificationMutationEffect     `json:"mutation_effect"`
	PermissionEffect VerificationPermissionEffect   `json:"permission_effect"`
}
func (profile VerificationEffectProfile) Validate() error

type VerificationGate struct {
	Decision                       VerificationDecision `json:"decision"`
	RequiresFrozenPlanConsent      bool                 `json:"requires_frozen_plan_consent"`
	RequiresImmediateAuthorization bool                 `json:"requires_immediate_authorization"`
}
func (gate VerificationGate) AllowsAutomaticRun() bool
func ResolveVerificationGate(profile VerificationEffectProfile) (VerificationGate, error)
func AggregateVerificationCost(obligations []VerificationObligation) VerificationCost
```

`Validate` checks the dimensions in the order applicability, cost, mutation
effect, permission effect, and returns at the first problem:

| Problem | Error (wraps) |
|---|---|
| empty value | `verification effect dimension is missing: <dim>` (wraps `ErrVerificationDimensionMissing`) |
| value outside its set | `verification effect dimension is unsupported: <dim> "<value>"` (wraps `ErrVerificationDimensionUnsupported`) |

`<dim>` is `applicability`, `cost`, `mutation effect` or `permission effect`.
Cost accepts `unknown`.

`ResolveVerificationGate`: an invalid profile returns the rejected gate
`{rejected, true, true}` (both gates closed) and the error
`resolve verification gate: <Validate error>` (still wrapping the sentinel).
Otherwise, first matching row wins:

| Applicability | Cost | Mutation or permission sensitive? | Gate (decision, consent, authorization) |
|---|---|---|---|
| `not_applicable` | any | any | `record_not_applicable`, false, false |
| `unknown` | any | any | `record_evidence_gap`, false, false |
| `applicable` | `unknown` | any | `record_evidence_gap`, false, false |
| `applicable` | `quick` | yes (destructive or `permission_sensitive`) | `immediate_authorization`, false, true |
| `applicable` | `long`/`very_long` | yes | `immediate_authorization`, true, true |
| `applicable` | `long`/`very_long` | no | `frozen_plan_consent`, true, false |
| `applicable` | `quick` | no | `auto_run`, false, false |

`AllowsAutomaticRun` is true only for decision `auto_run` with both flags
false. JSON of `{immediate_authorization,true,true}`:
`{"decision":"immediate_authorization","requires_frozen_plan_consent":true,"requires_immediate_authorization":true}`.

`AggregateVerificationCost`: `unknown` for an empty or nil list and whenever
any obligation's cost is not one of `quick`, `long`, `very_long` (including
`unknown` and `""`); otherwise the highest of the three (quick < long <
very_long).

### 4.3 Subject

```go
func VerificationSubjectFromSnapshot(snapshot Snapshot) (VerificationSubject, error)
func (subject VerificationSubject) Validate() error
```

`VerificationSubjectFromSnapshot` copies `Kind`, `Projection`, `UnbornHead`,
`BaseTree`, `CandidateTree`, `PathsDigest`, and `Identity` (as
`SnapshotIdentity`), then validates; on error it returns the zero subject.
`Validate`, first failure wins:

| Check | Error |
|---|---|
| kind is one of `current-changes`, `base-diff`, `base-workspace-overlay`, `commit-range`, `fix-diff` | `verification subject has unsupported target kind %q` |
| projection canonicalizes | `verification subject: unsupported projection %q` |
| projection is already canonical (so `workspace` spelled out is rejected) | `verification subject projection must use its canonical representation` |
| both trees are Git trees | `verification subject requires valid base and candidate Git trees` |
| paths digest and snapshot identity are SHA identities | `verification subject requires lowercase SHA-256 path and snapshot identities` |

### 4.4 Registry

```go
func NewVerificationPlanRegistry(policyHash string, operationalPaths []string, obligations []VerificationObligation) (VerificationPlanRegistry, error)
func (registry VerificationPlanRegistry) Validate() error
func (obligation VerificationObligation) validate() error   // unexported, see 6.1
```

`NewVerificationPlanRegistry` canonicalizes the paths with `canonicalPaths`
(normalize each, sort, refuse duplicates; error
`canonical registry paths: <cause>`, where cause is a logical-path error or
`duplicate intended-untracked path %q`), copies the obligations and sorts
them by `ID`, sets the schema, computes the digest, then runs `Validate` and
returns its error. Nil inputs become empty arrays.

Obligation `validate`, first failure wins:

| Check | Error |
|---|---|
| `ID` and `CapabilityRef` are verification IDs | `verification obligation requires canonical ID and capability refs` |
| `RequirementRef` and `ArgvRef` are SHA identities | `verification obligation requires exact requirement and argv SHA-256 refs` |
| cost in `quick`, `long`, `very_long`, `unknown` | `unsupported verification cost %q` |

Registry `Validate`, first failure wins:

| Check | Error |
|---|---|
| schema matches and policy hash is a SHA identity | `unsupported verification registry schema or policy binding` |
| `OperationalPaths` non-nil | `verification registry operational paths must be an explicit array` |
| paths equal their canonical form | `verification registry operational paths must be canonical` |
| `Obligations` non-nil | `verification registry obligations must be an explicit array` |
| each obligation valid, in index order | `verification obligation <index>: <obligation error>` |
| IDs strictly increasing (checked per index after that obligation's own check) | `verification registry obligations must be sorted with unique IDs` |
| digest matches | `verification registry digest does not match its canonical content` |

### 4.5 Applicability

```go
func (applicability VerificationApplicability) Validate() error
```

Reason categories: `passive_document`, `passive_image` → passive;
`active_source`, `active_configuration`, `active_mdx`,
`active_operational_document`, `active_registry_path` → active;
`unknown_binary`, `unknown_mode`, `unknown_mode_change`, `unknown_submodule`,
`unknown_symlink`, `unknown_content` → unknown; `mixed_content` → mixed. A
reason is well-formed when its code is known and: `mixed_content` has no
path; `unknown_content` may have a path or not; every other code has a path.

Reason list canonical form: sort by code, then path (byte order); drop any
reason whose non-empty path is not a logical path in canonical form; drop
exact duplicates. A list is canonical when it equals its canonical form.

`Validate`, first failure wins:

| Check | Error |
|---|---|
| schema and classifier version match | `unsupported verification applicability schema or classifier` |
| subject valid | the subject error (4.3), unwrapped |
| policy hash and registry digest are SHA identities | `verification applicability requires policy and registry SHA-256 bindings` |
| reasons non-empty and canonical | `verification applicability reasons must be non-empty and canonical` |
| every reason well-formed (in list order) | `invalid verification applicability reason %#v` (Go syntax of the struct, e.g. `reviewtransaction.VerificationApplicabilityReason{Code:"weird", Path:"a"}`) |
| evidence refs are a canonical SHA list | `verification applicability evidence refs must be canonical lowercase SHA-256 identities` |
| decision table below | see table |
| digest matches | `verification applicability digest does not match its canonical content` |

Decision table (P/A/U/M = some reason of category passive/active/unknown/mixed present):

| Decision | Valid when | Otherwise |
|---|---|---|
| `not_applicable` | activity `passive`, P, not A, not U, not M | `not-applicable verification must bind passive content` |
| `applicable` | activity `active`, A, not U, M exactly when P | `applicable verification must bind active content` |
| `unknown` | activity `unknown`, U, M exactly when (P and A) | `unknown verification applicability must bind unknown content` |
| other | — | `unsupported verification applicability %q` |

### 4.6 Plan

```go
func BuildVerificationPlan(applicability VerificationApplicability, registry VerificationPlanRegistry) (VerificationPlan, error)
func ValidateVerificationPlan(applicability VerificationApplicability, registry VerificationPlanRegistry, plan VerificationPlan) error
func (plan VerificationPlan) validateStructure() error   // unexported
```

`BuildVerificationPlan`: validate applicability, then registry; require
`applicability.PolicyHash == registry.PolicyHash` and
`applicability.RegistryDigest == registry.Digest`
(`verification applicability and registry bindings differ`); for decision
`applicable` the plan takes every registry obligation in registry order and
an empty registry is refused (`applicable verification requires at least one
exact obligation`); for `not_applicable` and `unknown` the plan has an empty,
non-nil obligation list. Subject, policy hash, applicability digest and
decision come from the applicability; registry digest from the registry. The
digest is computed, then the result is checked with
`ValidateVerificationPlan` and returned.

`validateStructure`, first failure wins:

| Check | Error |
|---|---|
| schema | `unsupported verification plan schema` |
| subject | subject error |
| policy, registry and applicability digests are SHA identities | `verification plan requires exact policy, registry, and applicability bindings` |
| obligations non-nil | `verification plan obligations must be an explicit array` |
| `applicable` with no obligations | `applicable verification plan requires obligations` |
| `not_applicable`/`unknown` with obligations | `non-executable verification applicability cannot carry obligations` |
| other applicability | `unsupported verification plan applicability %q` |
| each obligation valid | `verification plan obligation <index>: <obligation error>` |
| IDs strictly increasing | `verification plan obligations must be sorted with unique IDs` |
| digest | `verification plan digest does not match its canonical content` |

`ValidateVerificationPlan`: applicability `Validate`, registry `Validate`,
plan `validateStructure`, the binding check of `BuildVerificationPlan`, then
the plan must bind exactly (`subject ==`, policy hash, registry digest,
applicability digest, decision) — else `verification plan does not bind the
exact applicability and registry`. For `applicable`, the plan's obligations
must equal the registry's one-for-one: different count →
`verification plan must contain the complete owner-issued registry`; first
differing entry → `verification plan obligation %q is not the exact registry
obligation` (the plan entry's ID).

### 4.7 Result reference

```go
func (result VerificationResultRef) Validate() error
func ValidateVerificationResultRef(applicability VerificationApplicability, registry VerificationPlanRegistry, plan VerificationPlan, result VerificationResultRef) error
```

`Validate`, first failure wins: schema and result ref a SHA identity
(`unsupported verification result-ref schema or immutable result ref`);
subject; policy hash, plan digest, applicability digest SHA identities
(`verification result ref requires exact policy, plan, and applicability
bindings`); completed obligations a canonical ID list and evidence refs a
canonical SHA list (`verification result ref arrays must be canonical`);
aggregate in its set (`unsupported verification aggregate %q`).

`ValidateVerificationResultRef`: `ValidateVerificationPlan`, result
`Validate`; the result must bind the plan (`subject ==`, policy hash, plan
digest, applicability digest; else `verification result ref does not bind
the exact plan subject and policy`); every completed ID must be planned
(`verification result completed unplanned obligation %q`); then:

| Aggregate | Valid when | Error |
|---|---|---|
| `not_required` | plan `not_applicable`, no planned and no completed obligations | `not-required verification requires a native not-applicable empty plan` |
| `complete` | plan `applicable` … | `complete verification requires a native applicable plan` |
| | … and completed equals planned exactly | `complete verification must complete every planned obligation exactly` |
| `failed`, `partial`, `unavailable` | plan `applicable` (any subset completed) | `unknown or not-applicable verification cannot publish an execution result` |

### 4.8 Correction-impact closure

```go
func BuildCorrectionImpactClosure(originalApplicability VerificationApplicability, originalRegistry VerificationPlanRegistry, originalPlan VerificationPlan, correctedApplicability VerificationApplicability, correctedRegistry VerificationPlanRegistry, correctedPlan VerificationPlan, result VerificationResultRef) (CorrectionImpactClosure, error)
func ValidateCorrectionImpactClosure(originalApplicability VerificationApplicability, originalRegistry VerificationPlanRegistry, originalPlan VerificationPlan, correctedApplicability VerificationApplicability, correctedRegistry VerificationPlanRegistry, correctedPlan VerificationPlan, closure CorrectionImpactClosure) error
```

The closure is conservative: affected and rerun are every corrected-plan
obligation ID (plan order, which is sorted), mandatory-global is the IDs
whose obligation has `MandatoryGlobal` set; all three are non-nil.

`Build`: validate the original plan triple, the corrected plan triple, and
`result` against the corrected triple (4.7); fill the closure from the two
plans (subject, digest, policy hash, registry digest of each) and `result`;
compute the digest; run `ValidateCorrectionImpactClosure`.

`Validate`, first failure wins:

| Check | Error |
|---|---|
| original triple, corrected triple (4.6) | their errors |
| schema | `unsupported correction-impact closure schema` |
| the two plan subjects differ | `correction-impact closure requires a changed immutable subject` |
| subjects, plan digests, policy hashes, registry digests equal the plans' | `correction-impact closure does not bind the exact plans` |
| affected, mandatory-global, rerun are canonical ID lists | `correction-impact obligation sets must be canonical` |
| corrected plan `applicable`: every original planned ID is also planned in the corrected plan | `corrected verification plan drops original obligation %q` |
| affected = corrected planned, mandatory = corrected mandatory-global, rerun = corrected planned | `correction-impact closure must rerun the exact conservative corrected plan` |
| corrected `applicable` needs result aggregate `complete` | `applicable correction closure requires a complete result` |
| corrected `not_applicable` needs `not_required` | `not-applicable correction closure requires a not-required result` |
| corrected `unknown` | `unknown corrected applicability cannot close a correction` |
| result valid against the corrected triple (4.7) | its error |
| digest | `correction-impact closure digest does not match its canonical content` |

Because the result check of `Build` runs before `Validate`, a closure with an
`unknown` corrected plan can only reach its row through `Validate` directly.

### 4.9 Native classifier

```go
func (builder SnapshotBuilder) ClassifyVerificationApplicability(ctx context.Context, snapshot Snapshot, registry VerificationPlanRegistry, evidenceRefs []string) (VerificationApplicability, error)
func (builder SnapshotBuilder) classifyVerificationStat(ctx context.Context, snapshot Snapshot, stat DiffStat, registryPaths map[string]struct{}, repo string, isolation []string) (VerificationContentActivity, VerificationApplicabilityReason, error)
```

`ClassifyVerificationApplicability` steps and errors, in order: registry
`Validate`; `builder.ValidateEvidence(ctx, snapshot)` (error
`validate verification subject: %w`); `VerificationSubjectFromSnapshot`;
evidence refs a canonical SHA list (`verification evidence refs must be
canonical lowercase SHA-256 identities`); `builder.DiffStats`;
`builder.repositoryRoot`; an isolated immutable-tree Git environment
(`isolatedImmutableTreeGit`; error `prepare isolated verification classifier:
%w`, cleaned up on return); one reason per diff stat (below). With no stats
the reasons are just `{unknown_content}` without path and the content is
unknown. When some reason is passive and some active, a `{mixed_content}`
reason (no path) is added. Reasons are put in canonical form (4.5). Decision:
`unknown`/`unknown` if any unknown, else `applicable`/`active` if any active,
else `not_applicable`/`passive`. Policy hash and registry digest come from
the registry, evidence refs are copied, the digest is computed and the record
is validated before it is returned.

Per-stat classification (`classifyVerificationStat`). The reason's path is
the stat path. First matching row wins:

| # | Condition | Activity | Code |
|---|---|---|---|
| 1 | `ModeOnly` | unknown | `unknown_mode_change` |
| 2 | old or new mode (old checked first) is `120000` | unknown | `unknown_symlink` |
| 3 | … is `160000` | unknown | `unknown_submodule` |
| 4 | … is anything other than `""`, `000000`, `100644` (e.g. `100755`) | unknown | `unknown_mode` |
| 5 | path is exactly one of the registry's operational paths | active | `active_registry_path` |
| 6 | `Generated`, or an operational document path (below) | active | `active_operational_document` |
| 7 | configuration path (`isConfigurationReviewPath`, `risk.go`) | active | `active_configuration` |
| 8 | lowercase extension `.mdx`: binary → unknown/`unknown_binary`; every present version static per `isStaticMDXDocument` (`risk.go`) → passive/`passive_document`; else active/`active_mdx` | | |
| 9 | passive document path (below): binary → `unknown_binary`; else content activity (below) of the present versions: passive → `passive_document`, active → `active_source`, unknown → `unknown_content` | | |
| 10 | lowercase extension `.png .jpg .jpeg .gif .webp .bmp .ico .avif` (also when binary) | passive | `passive_image` |
| 11 | `.svg`: binary → `unknown_binary`; every present version a passive SVG (below) → `passive_image`; else active/`active_source` | | |
| 12 | `Binary` | unknown | `unknown_binary` |
| 13 | lowercase extension in `semanticSourceExtensions` (`risk.go`) or one of `.css .scss .sass .less .html .htm .sql .graphql .proto .xml .wasm .vue .svelte .lua .pl .swift` | active | `active_source` |
| 14 | otherwise | unknown | `unknown_content` |

"Present versions": the base-tree blob when the old mode is neither `""` nor
`000000`, and the candidate-tree blob likewise for the new mode, read with
`git cat-file blob <tree>:<path>` through `runGitIsolated`. For documents the
first non-passive version decides; for MDX and SVG one non-qualifying version
makes the whole path active. Read failures: `read immutable MDX %q: %w`,
`read immutable document %q: %w`, `read immutable SVG %q: %w`.

**Operational document path**: `isOperationalMarkdownPath` (`risk.go`) is
true, or some `/`-separated segment of the lowercased path, with its own
extension removed, contains a token (maximal run of `a-z0-9`) equal to
`policy`, `policies`, `rule` or `rules`.

**Passive document path**: not operational, and the lowercased extension is
`.md`, `.rst` or `.adoc`, or there is no extension and the lowercased base
name starts with `readme`.

**Document content activity** (extension = lowercased extension of the path):
content that is not valid UTF-8 or contains a NUL byte is unknown. CRLF is
treated as LF. Each line is trimmed of surrounding whitespace and lowercased.
For `.md` and extensionless files, fenced blocks are skipped: a line whose
trimmed form starts with three or more backticks or tildes opens a fence
named by that exact run; inside it, a line with the identical run closes it
and every other line is ignored; a file that ends inside a fence is unknown.
A line outside a fence is active when it:

- contains any of `<script`, `</script`, `javascript:`, `onload=`, `onclick=`,
  `onerror=`, `{%`, `{{`, `<iframe`, `<object`, `<embed`, `srcdoc=`,
  `srcdoc =`, `http-equiv=`, `http-equiv =`, `<link`, `<style`, `<form`,
  `<input`, `<button`; or
- matches `(?:^|[[:space:]<])on[a-z0-9_-]+[[:space:]]*=`; or
- for `.adoc`: starts with `include::`, `ifdef::`, `ifndef::`, `ifeval::`,
  `eval::`, `pass::` or `pass:`, or is exactly `++++`;
- for `.rst`: starts with `.. include::`, `.. literalinclude::` or `.. raw::`;
- for every other extension (`.md`, none): starts with `import `, `export `,
  `!include ` or `include::`.

Otherwise the content is passive.

**Passive SVG**: the content parses as an XML token stream to a clean end of
input; it contains no directive (`<!…>`); every processing instruction targets
`xml` (case-insensitive); the first element is `svg` (case-insensitive local
name); no element's lowercased local name is `script`, `foreignobject`,
`iframe`, `object`, `embed` or `style`; no attribute's lowercased local name
starts with `on`; no attribute value (trimmed, lowercased) contains
`javascript:`, `expression(`, `url(http:`, `url(https:` or `url(//`; and every
`href` or `src` attribute (local name) is empty or starts with `#`. Malformed
XML is not passive.

Example: in a repository whose only change edits `README.md` to plain prose,
the classification with evidence refs `sha256:1…1`, `sha256:2…2` is (full
literal in the contract test):

```json
{"schema":"lsh.verification-applicability/v1","classifier_version":"lsh.verification-classifier/v1","subject":{"kind":"current-changes","base_tree":"b3ea7d06842a260c5865aacdd6bc37d62b69265d","candidate_tree":"3ebfcf0811ee1c7463e34f8cce29e4ac3daf9216","paths_digest":"sha256:8c523da8b93f98b556799359f0dfd9281120d5838e7620e8ffd8beee5368ce5c","snapshot_identity":"sha256:10f12d2e779914add6d2e1ef8853617d0fabac0660d4fb544a76109353932fbd"},"policy_hash":"sha256:eeee…eeee","registry_digest":"sha256:0f9d44f4867265f7771dbad9a4064f3d96b610d5256d95c2198b21e089c6b31e","decision":"not_applicable","content_activity":"passive","reasons":[{"code":"passive_document","path":"README.md"}],"evidence_refs":["sha256:1111…1111","sha256:2222…2222"],"digest":"sha256:82fb9a85230d4964e636ba1cd47e013e7d664fa41ef3e8c939d0a649975b616e"}
```

### 4.10 Resnapshot after final verification

```go
var ErrVerificationSubjectMutated = errors.New("verification subject mutated during final verification")

type VerificationSubjectMutationError struct {
	Expected VerificationSubject
	Observed VerificationSubject
}
func (err *VerificationSubjectMutationError) Error() string
func (err *VerificationSubjectMutationError) Unwrap() error

func ResnapshotVerificationSubject(ctx context.Context, repo string, expected Snapshot) (Snapshot, error)
```

`Error()` on a nil pointer returns the sentinel message; otherwise
`verification subject mutated during final verification: expected <Expected.SnapshotIdentity>, observed <Observed.SnapshotIdentity>`.
`Unwrap` always returns `ErrVerificationSubjectMutated`.

`ResnapshotVerificationSubject`, in order:

1. nil `ctx` → `verification resnapshot context is nil`; `ctx.Err()` returned as is.
2. `SnapshotBuilder{Repo: repo}.ValidateEvidence(ctx, expected)` →
   `validate expected verification snapshot: %w`.
3. `VerificationSubjectFromSnapshot(expected)` errors are returned.
4. A target is rebuilt from the expected snapshot: same kind and projection,
   copies of its intended-untracked list and ledger IDs (non-nil), and for
   `base-diff`, `base-workspace-overlay` and `fix-diff` a base ref equal to
   the expected base tree. `current-changes` takes no base ref. Any other kind
   → `unsupported mutable verification subject kind %q`.
5. `BuildStoredSnapshot(ctx, target)` → `resnapshot verification subject: %w`.
6. The live snapshot takes the expected `GeneratedPathInterpretation`.
7. When `SnapshotsEqualExact(expected, live)` → `(live, nil)`.
8. Otherwise the live subject is derived (its error returned with an empty
   snapshot) and `(live, &VerificationSubjectMutationError{expected subject, live subject})`
   is returned — note the live snapshot is returned together with the error.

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
| every exported name of section 4 and 5 | as declared | `verification_contract_test.go`, `verification_convergence_test.go`, `targeted_validation_request_test.go`, `correction_plan_request_test.go`, `artifact_admission_test.go`, `compact_reviewer_capture_test.go`, `compact_active_authority_test.go`, `compact_recovered_evidence_test.go`, `compact_store_test.go`, `target_status_test.go`, `rt_t5_contract_test.go` |
| `(SnapshotBuilder).classifyVerificationStat` | 4.9 signature | `verification_contract_test.go`, `rt_t5_contract_test.go` |
| `verificationApplicabilityDigest`, `verificationRegistryDigest`, `verificationPlanDigest`, `correctionImpactClosureDigest` | `func(T) (string, error)` | `verification_contract_test.go`, `rt_t5_contract_test.go` |
| `verificationObligationIDs` | `func([]VerificationObligation) []string` (IDs in order, non-nil) | `verification_contract_test.go` |
| `targetedValidationRequestHash` | `func(TargetedValidationRequest) string` | `targeted_validation_request_test.go`, `rt_t5_contract_test.go` |
| `correctionPlanRequestHash` | `func(CorrectionPlanRequest) string` | `artifact_admission_test.go`, `rt_t5_contract_test.go` |
| `correctionPlanRequestUnbuildableError` with field `cause` | struct literal, `Error()` | `rt_t5_contract_test.go` |
| `CorrectedCandidateInspectionRepositoryContextError` field `cause` | struct literal | `rt_t5_contract_test.go` |
| `VerificationSubjectMutationError` fields `Expected`, `Observed` | | `rt_t5_contract_test.go` |
| struct fields of every exported record | keyed literals | the tests above |

No package-level variable of the unit is reassigned by tests.
`verificationHTMLHandlerPattern` (the compiled handler regex) is a
package-level variable used only inside the unit.

Every other name declared in these files (`buildTargetedValidationRequest`,
`targetedValidationFixFromSnapshot`, `targetedValidationCausalEvidence`,
`validateTargetedValidationCausalEvidence`,
`frozenCorrectedCandidateInspectionRequest`, `rejectedVerificationGate`,
`canonicalVerificationReasons`, `verificationReasonsCanonical`,
`verificationReasonCategory`, `equalVerificationReasons`,
`validVerificationID`, `canonicalVerificationIDs`, `canonicalSHA256Refs`,
`containsSorted`, `sortedUnion`, `verificationContractDigest`,
`verificationMDXIsStatic`, `verificationDocumentActivity`,
`verificationDocumentContentActivity`, `markdownFenceMarker`,
`documentLineIsActive`, `verificationSVGIsPassive`, `isPassiveSVG`,
`isPassiveDocumentPath`, `isOperationalVerificationDocumentPath`,
`isRasterImageExtension`, `isKnownActiveVerificationPath`,
`validateCompactReviewConsumerState`, `errCorrectionPlanRequestBudgetInvalid`,
`errCorrectionPlanRequestNonActionableFinding`, the `validate`/`validateStructure`
methods) is internal to the unit, subject to the deadcode rule of 6.5.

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

Keep the five file names: `.deadcode-baseline.txt` and
`.refusal-ratchet-baseline.txt` key entries by file path (6.5), and the
partition plan names them. No build tags.

### 6.4 Names declared by test files

Non-test code must not declare any of these (top-level names declared by
`_test.go` files of `package reviewtransaction`; `go vet` reports any
collision): every name starting with `contractT5` or `contractT11`, every
`Test…` name, and:

`DeriveHistoricalReviewRepositoryContextHandle`, `SetRARPrivateDirectoryPrimitivesForTest`, `SetRARPrivateModeProbeForTest`, `abandonAuthorizationActor`, `abandonAuthorized`, `abandonEntryAbsent`, `abandonFixtureRequest`, `abandonPerEligibility`, `abandonQuarantineCount`, `accountingOnlyEscalatedRecoverableState`, `acknowledgedPredecessorFixture`, `addActiveAdmittedAuthority`, `addAdmittedResult`, `addMaterialCandidate`, `admittedReviewRecord`, `admittedReviewState`, `admitCompactRoleTestResult`, `admitCompactTestLens`, `admitFrozenScopeRecoveryLens`, `admitLensResultForTest`, `admitTestLensRoleResult`, `admittedCorrectionAuthority`, `admittedFixtureFinding`, `admittedFixtureFindingWithProof`, `admittedLensValueForTest`, `admittedRefuterValue`, `admittedRoleResultsForTest`, `advanceCompactCorrectionForTest`, `alternateScopeCompactLineage`, `approvedCompactFixture`, `approvedTargetStatusLineage`, `assertCompactRecordUnchanged`, `assertGitIsolatedEnv`, `assertNoTempResidue`, `assertPathMissing`, `authorityDispositionFixture`, `authorityDispositionPlanForTest`, `authorityRepairFixture`, `baseDiffApprovedFixture`, `baseDiffCompactCorrectionFixture`, `baseDiffCorrectionAuthority`, `baseDiffCorrectionRepo`, `benchFixtureEntry`, `bindTargetedValidationForTest`, `blockingCompactStateForTest`, `buildCompactFixture`, `buildFrozenReviewingStatus`, `captureAdmittedCorrectionFinding`, `capturedCandidateSubject`, `capturedReviewerResultForTest`, `chainOfEscalatedLineages`, `cleanupRepository`, `commitAll`, `commitCompactCorrection`, `commitFile`, `compactAbandonFixture`, `compactAbandonStoreForTest`, `compactAuthorityStorePaths`, `compactCorrectionFixture`, `compactEscalatedFixture`, `compactFixtureCaptureOptions`, `compactFixtureCorrection`, `compactFixtureEvidence`, `compactFixtureFinding`, `compactFixtureLensSet`, `compactFixtureOptions`, `compactFixtureRepo`, `compactFixtureState`, `compactLensSubject`, `compactRecordBytes`, `compactRevisionForTest`, `compactScopeRecoveryAuthority`, `compactStateForTest`, `compactTestCaptureLens`, `compactTestCompleteLensSet`, `compactTestHarness`, `compactTestState`, `compactTestStore`, `compactValidationForTest`, `copyDirectoryForTest`, `correctionContractionRecoveryFixture`, `correctionRequiredAuthorityFixture`, `correctionRequiredCompactAuthority`, `correctionScopeRecoveryFixture`, `coverageCorrectionFixture`, `createRepositoryContextFixture`, `damageCompactRecord`, `damagedStoreFixture`, `decodeCompactRecordForTest`, `escalatedCompactStoreForTest`, `escalatedFixtureLineage`, `eventuallyCompactRecord`, `expectGitAuthorityPath`, `fakeGitDirectory`, `fakeGitOutput`, `failingFileSystem`, `findingFixture`, `fixtureFinding`, `fixtureFindingEvidence`, `floorTwoBudgetFixture`, `forgeCompactAuthorization`, `forwardAuthorityFixture`, `freshRepoForTest`, `frozenCandidateFixture`, `frozenReviewingAuthority`, `gitBudgetFixture`, `gitInRepo`, `gitOutputFixture`, `gitTestRepository`, `historicalCompactFixture`, `historicalFixtureBytes`, `historicalReleaseFixture`, `identityLeaseFixture`, `inspectAuthorityFixture`, `intendedUntrackedFixture`, `invalidatedCompactFixture`, `issueRepositoryContextForTest`, `lensResultForTest`, `lineageGraphFixture`, `loadCompactRecordForTest`, `makeBareRemote`, `materialCandidateFixture`, `mustCompactRecord`, `mustJSON`, `mustLoadCompactRecord`, `mustSnapshot`, `mustWriteFile`, `nativeRequestFixture`, `newCompactRepo`, `newGitRepo`, `newTestRepo`, `pathQuoteFixture`, `pendingCompactCorrection`, `persistCompactRecordForTest`, `persistMixedOutcomeCorrectionAuthority`, `persistMixedOutcomeCorrectionAuthorityFrom`, `prePRFixture`, `priorSchemaFixture`, `privateModeCapabilityFixture`, `processControlFixture`, `projectionCompatibilityFixture`, `quarantineFixture`, `rddModeFixture`, `readCompactRecord`, `reclaimFixture`, `recordCompactCorrectionAttempt`, `recoveredEvidenceFixture`, `refuterValueForTest`, `repoWithCommit`, `repositoryContextFixture`, `resultReopenFixture`, `reviewModeCLIFixture`, `reviewerEnvelopeFixture`, `rewriteCompactState`, `runGitForTest`, `scopeRecoveryFixture`, `scopedWalkFixture`, `selectorlessCorrectionFixture`, `setCompactStateField`, `shadowFixture`, `snapshotEmptyTreeFixture`, `snapshotFixture`, `startCompactLineage`, `startCompactReview`, `storeLockFixture`, `storeResetFixture`, `targetStatusCurrentChangesRequest`, `targetStatusOperationalFailureFixture`, `targetedValidationRequestFixture`, `targetedValidationRequestFixtureWithFrozenPolicy`, `terminalConsumptionFixture`, `testCompactCandidate`, `testCompactState`, `testFinding`, `testGitRepo`, `testRepo`, `testSnapshot`, `unachievableLensFixture`, `unsupportedFilesystemFixture`, `verificationTestApplicability`, `verificationTestHash`, `verificationTestRegistry`, `writeApprovedTargetStatusHistory`, `writeCompactRecord`, `writeFile`, `writeTerminalTargetStatusAuthority`, `writeTestFile`.

(The authoritative list is whatever `go vet ./internal/reviewtransaction`
accepts; regenerate it mechanically when in doubt.)

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`scripts/deadcode-ratchet.sh`, keyed by file and
  symbol, line numbers ignored). These entries of `.deadcode-baseline.txt`
  name this unit; every function in these files that `cmd/lsh` cannot reach
  must be one of them, under the same file and name, or the ratchet fails:
  - `verification_contract.go`: `AggregateVerificationCost`,
    `BuildCorrectionImpactClosure`, `BuildVerificationPlan`,
    `NewVerificationPlanRegistry`, `ResolveVerificationGate`,
    `SnapshotBuilder.ClassifyVerificationApplicability`,
    `SnapshotBuilder.classifyVerificationStat`,
    `ValidateCorrectionImpactClosure`, `ValidateVerificationPlan`,
    `ValidateVerificationResultRef`, `VerificationApplicability.Validate`,
    `VerificationEffectProfile.Validate`, `VerificationGate.AllowsAutomaticRun`,
    `VerificationObligation.validate`, `VerificationPlan.validateStructure`,
    `VerificationPlanRegistry.Validate`, `VerificationResultRef.Validate`,
    `VerificationSubject.Validate`, `VerificationSubjectFromSnapshot`,
    `canonicalSHA256Refs`, `canonicalVerificationIDs`,
    `canonicalVerificationReasons`, `containsSorted`,
    `correctionImpactClosureDigest`, `documentLineIsActive`,
    `equalVerificationReasons`, `isKnownActiveVerificationPath`,
    `isOperationalVerificationDocumentPath`, `isPassiveDocumentPath`,
    `isPassiveSVG`, `isRasterImageExtension`, `markdownFenceMarker`,
    `rejectedVerificationGate`, `sortedUnion`, `validVerificationID`,
    `verificationApplicabilityDigest`, `verificationContractDigest`,
    `verificationDocumentActivity`, `verificationDocumentContentActivity`,
    `verificationMDXIsStatic`, `verificationObligationIDs`,
    `verificationPlanDigest`, `verificationReasonCategory`,
    `verificationReasonsCanonical`, `verificationRegistryDigest`,
    `verificationSVGIsPassive`;
  - `verification_convergence.go`: `ResnapshotVerificationSubject`,
    `VerificationSubjectMutationError.Error`,
    `VerificationSubjectMutationError.Unwrap`.

  In practice: the whole verification contract is unreachable today, so a
  rewrite must either reuse exactly these helper names or keep its helpers
  out of the call graph of unreachable code (or regenerate the baseline after
  deliberately removing an entry with `--update`). Removing a baselined
  function only prints a note.
- **Refusal ratchet** (`internal/cli/refusal_resolution_ratchet_test.go`,
  baseline `.refusal-ratchet-baseline.txt`; it scans `internal/reviewtransaction`
  too). Every `errors.New`/`fmt.Errorf` with a literal first argument and no
  `%w` must name a CLI command of the binary (the word "lsh", a space, a
  subcommand), carry
  `// refusal:by-design <operator-knowledge|world-action|human-authority>: <reason>`
  on the same line or the line above, or be frozen in the baseline under its
  file and exact message. A frozen entry that matches no site fails. For this
  unit:
  - frozen: 60 messages of `verification_contract.go`, 3 of
    `verification_convergence.go` and 13 of `targeted_validation_request.go`
    (all listed in the baseline file; each is one of the messages quoted in
    sections 4 and 5, including `unsupported mutable verification subject kind %q`,
    `verification resnapshot context is nil`, the sentinel messages, and the
    unused `ErrVerificationAuthorizationStale` message). Each must keep a site
    with exactly that literal in that file.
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

Existing tests around the unit: `verification_contract_test.go`,
`verification_convergence_test.go`, `targeted_validation_request_test.go`,
`correction_plan_request_test.go`, `artifact_admission_test.go`,
`compact_reviewer_capture_test.go`, `compact_recovered_evidence_test.go`,
`compact_active_authority_test.go`, `compact_store_test.go`, and the
`internal/cli` review tests that build and capture both requests.

Added: `internal/reviewtransaction/rt_t5_contract_test.go` (18 tests,
`TestContractT5…`). It pins every constant and sentinel message; the JSON of
the subject, registry, applicability, plan, result reference, closure and both
requests byte for byte; every digest and request hash against a literal and
against an independent recomputation of its construction (domain, `0x00`,
preimage); the paths digest construction; every validation error string of
sections 4 and 5 that does not need compact authority; the 48-row gate table;
cost aggregation; the classifier table on a real temporary Git repository
(documents, fences, handlers, includes, SVG variants, MDX, images, binary,
mode, symlink, deleted file, registry path, operational paths) and its
decision/mixed rules; the classifier's stat-only rows; the error types; and
the resnapshot outcomes (unchanged, mutated, unsupported kind, stale
evidence, nil and cancelled context). Git runs with a temporary `HOME` and
fixed author dates.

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
- The Git read failures of the classifier (`read immutable … %q`) and the
  isolation failure: they need a broken object store.
- `isStaticMDXDocument`, `isConfigurationReviewPath`,
  `isOperationalMarkdownPath` and `semanticSourceExtensions` are another
  unit's rules; only representative paths are pinned here.

## 8. Defects and oddities (pinned as-is)

1. **`ErrVerificationAuthorizationStale` is never returned**, and
   `sortedUnion` is never called; both survive only through the baselines.
2. **The whole verification contract is unreachable from the CLI**: nothing
   in production builds a registry, plan, result or closure.
3. **Registry path errors speak of "intended-untracked"**: a duplicate
   operational path reports `canonical registry paths: duplicate
   intended-untracked path "<p>"` because the shared canonicalizer is reused.
4. **`workspace` spelled out is rejected in a verification subject**
   (canonical form is empty) **but required in a targeted validation request**
   (empty is rejected there).
5. **Any executable file is `unknown_mode`**, even a script listed as a
   registry operational path, because mode checks precede the registry check.
6. **Prose can be classified active**: a Markdown line starting with
   `Import ` or `Export ` (any case), or containing ` on<word> =` such as
   `x one = 1`, or `{{`, makes the document `active_source`.
7. **A malformed SVG is `active_source`, not unknown**, and a raster image
   is passive even when Git reports it as binary.
8. **Reasons with a non-canonical path are silently dropped** by the
   classifier's canonicalization instead of being refused.
9. **`ResnapshotVerificationSubject` returns the live snapshot together with
   the mutation error**; callers must not use it as accepted.
10. **The targeted validation request binds the initial snapshot identity**
    (`target_identity`), while the correction plan request binds the current
    snapshot identity.
11. **`BuildCorrectionPlanRequest` lets a later duplicate finding ID win**,
    while the targeted request refuses duplicates (`…repeats an admitted
    finding`).
12. **The correction plan request validator is looser than its JSON schema**:
    it accepts any non-blank lens, `WARNING`/`SUGGESTION` severities and the
    `insufficient` evidence class, which the schema forbids.
13. **A legacy-shaped targeted request (no policy, nil causal arrays) passes
    validation but can never pass `ResolveCorrectedCandidateInspection`**,
    whose deep-equality check compares it with a freshly derived full-shape
    request.
14. **`frozenCorrectedCandidateInspectionRequest` leaves the generated-path
    interpretation empty** while the canonical resolver copies it from the
    current snapshot; only the identity and hash are compared, so the
    difference is invisible.
15. **Unknown JSON fields are ignored** when decoding every record of this
    unit; only the digest or hash detects tampering with known fields.
