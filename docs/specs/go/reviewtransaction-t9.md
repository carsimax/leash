# Package `internal/reviewtransaction`, unit T9 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`, no build tags):
`authority_disposition_execute.go`, `authority_disposition_plan.go`,
`authority_repair.go`, `compact_reclaim.go`, `compact_reconcile.go`. The
rest of the package is not part of the unit and must keep compiling against
it; section 6 lists what it, `internal/cli` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

All five files deal with damaged or unwanted compact-v2 review authority
under `<git-common-dir>/lsh/review-transactions/`:

| Part | Files | What it does |
|---|---|---|
| Disposition plan | `authority_disposition_plan.go` | derives, deterministically and read-only, a digest-bound plan to quarantine one closed class of anomaly (a content-mismatched recovery authorization edge, one historical entry, or one rejected-validator terminal), the selectors an operator can choose from, the inventory revision and the maintainer authorization text |
| Disposition execution | `authority_disposition_execute.go` | executes an authorized plan under the exclusive maintenance lock: re-derive, compare, validate the authorization, compare-and-set every member, quarantine members descendant-first, write the closure manifest, read the graph back; resumes an interrupted closure forward only |
| Repair assessment and entry point | `authority_repair.go` | a bounded, path-free, read-only classification of the store (the `review repair` preflight assessment), the repository binding, and the public repair entry point that chooses between resuming and a fresh plan |
| Reclaim and quarantine | `compact_reclaim.go` | the audited two-phase move of one store entry into `quarantine/`, the reclaim record and closure manifest formats, and the reclaim of an entry that never held authority |
| Edge classification | `compact_reconcile.go` | classifies one invalid recovery edge into the historical anomaly classes; two retained proof types; the abandonment command text |

Dependencies on other packages: standard library and `internal/pathquote`
(section 7).

## 2. Common rules

| Name | Rule |
|---|---|
| SHA identity | `sha256:` + 64 lowercase hex (`validSHA256`) |
| lineage ID | 1–128 bytes matching `^[a-z0-9]+(?:-[a-z0-9]+)*$` (`validateLineageID`; error `lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes`) |
| authority root (`base`) | `<git-common-dir>/lsh/review-transactions` |
| store entries | `base/v2/<lineage>/` holding `review-state.json` and other files; `base/v2/LOCK` the store lock |
| quarantine | `base/quarantine/<lineage>-<random digits>/` holding `reclaim-record.json`, `residue/` (the moved entry) and, for a closure seed, `closure-manifest.json` |
| maintenance lock | `<git-common-dir>/lsh/REVIEW-MAINTENANCE.lock` (`compactMaintenanceLockPath(base)`) |
| domain digest | `authorityDispositionDigest(domain string, value any) (string, error)` = `"sha256:" + hex(SHA-256(domain || 0x00 || json.Marshal(value)))`; maps encode with sorted keys |

## 3. Formats

All records use `encoding/json` defaults (fields in declaration order, HTML
escaping on). Unknown fields are ignored when decoding (no strict decoder
anywhere in this unit). Every schema id is a single `/v1`; no older version
of these records exists and no newer one is recognized.

### 3.1 `AuthorityDispositionPlan` (`lsh.review-authority-disposition-plan/v1`)

```go
type AuthorityDispositionPlan struct {
	Schema                     string                        `json:"schema"`
	RepositoryBinding          string                        `json:"repository_id"`
	AuthorityInventoryRevision string                        `json:"authority_inventory_revision"`
	AnomalyClass               string                        `json:"anomaly_class"`
	Selector                   *AuthorityDispositionSelector `json:"selector,omitempty"`
	SeedSet                    []string                      `json:"ordered_seed_set"`
	Closure                    []string                      `json:"ordered_closure"`
	ExpectedRevisions          map[string]string             `json:"expected_revisions"`
	PlanDigest                 string                        `json:"plan_digest"`
	Actor                      string                        `json:"actor"`
	Reason                     string                        `json:"reason"`
	Authorization              string                        `json:"authorization"`
}

type AuthorityDispositionSelector struct {
	PredecessorLineageID        string `json:"predecessor_lineage_id"`
	PredecessorExpectedRevision string `json:"predecessor_expected_revision"`
	SuccessorLineageID          string `json:"successor_lineage_id"`
	SuccessorExpectedRevision   string `json:"successor_expected_revision"`
}
```

The plan is not persisted by this unit; the CLI publishes its fields. The
selector shape is the item of `disposition_selectors` in
`contracts/review-integration/v2/schemas/repair.schema.json` (predecessor
fields may be empty, successor fields required).

Anomaly classes: `content_mismatched_recovery_authorization`
(`compactContentMismatchedRecoveryAuthorizationClass`),
`retired_compact_snapshot_identity` (`compactHistoricalSnapshotIdentityClass`),
`rejected_targeted_validator_terminal` (`RejectedValidatorDispositionClass`).

**Plan digest** (`authorityDispositionPlanDigest(plan) (string, error)`):
domain digest with domain `lsh.review-disposition-plan-digest/v1` over an
object with exactly these keys in this order: `schema`, `repository_id`,
`authority_inventory_revision`, `anomaly_class`, `selector` (omitted when
nil), `ordered_seed_set`, `ordered_closure`, `expected_revisions` (nil
slices and maps encode as `null`). `plan_digest`, `actor`, `reason` and
`authorization` are excluded, so the digest exists before anyone authorizes
and does not change with who executes.

Example (the contract test's plan): binding `sha256:1…1`, inventory
`sha256:2…2`, class content-mismatch, seed `["seed"]`, closure
`["child","seed"]`, expected `{"seed":"sha256:3…3","child":"sha256:4…4"}`,
actor `maintainer`, reason `repair`. Pre-image:

```json
{"schema":"lsh.review-authority-disposition-plan/v1","repository_id":"sha256:1111111111111111111111111111111111111111111111111111111111111111","authority_inventory_revision":"sha256:2222222222222222222222222222222222222222222222222222222222222222","anomaly_class":"content_mismatched_recovery_authorization","ordered_seed_set":["seed"],"ordered_closure":["child","seed"],"expected_revisions":{"child":"sha256:4444444444444444444444444444444444444444444444444444444444444444","seed":"sha256:3333333333333333333333333333333333333333333333333333333333333333"}}
```

Digest `sha256:53586dcc10f22014908d4b6e57e5a08a117b78778bba26af9e3416a0eab57f91`;
with selector `{"","","seed","sha256:3…3"}` (inserted before
`ordered_seed_set`) `sha256:d6939a534c6664ced7568c009f5f76ed4040b6755e2d50bfc6be848fa6da49ac`.
The plan's JSON with `plan_digest` `sha256:a…a`:

```json
{"schema":"lsh.review-authority-disposition-plan/v1","repository_id":"sha256:1111111111111111111111111111111111111111111111111111111111111111","authority_inventory_revision":"sha256:2222222222222222222222222222222222222222222222222222222222222222","anomaly_class":"content_mismatched_recovery_authorization","ordered_seed_set":["seed"],"ordered_closure":["child","seed"],"expected_revisions":{"child":"sha256:4444444444444444444444444444444444444444444444444444444444444444","seed":"sha256:3333333333333333333333333333333333333333333333333333333333333333"},"plan_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","actor":"maintainer","reason":"repair","authorization":""}
```

**Inventory revision** (`authorityInventoryRevision(records map[string]CompactRecord, historical map[string]historicalCompactForensicRecord) (string, error)`):
domain digest with domain `lsh.review-authority-inventory-revision/v1` over
the map lineage → revision built from every loaded record's `Revision`, then
every historical entry's `RawDigest` (a historical entry overwrites a loaded
record of the same lineage). Examples: loaded `{b: 5…5, a: 6…6}` plus
historical `{c: 7…7, a: 8…8}` → map `{"a":8…8,"b":5…5,"c":7…7}` →
`sha256:1f43571be22487f00f7ca410ba510017df7e1822a6f328cca26de82cb9e0d46f`;
empty (`{}`) →
`sha256:f9ffda21259e4da5378c0e4e009dd25fde4371af531b6a9cf097801ff8c2e92d`.
Generic example: domain `domain/v1` over `{"a":"1","b":"2"}` →
`sha256:24bc42e740aaa64b3eaf1322d4eac021abf91188760b6a204d897d33f2729edc`.

**Authorization binding** (`authorityDispositionAuthorizationBinding(plan) string`),
eight LF-joined lines, no trailing LF, no expiry:

```text
lsh.review-disposition-authorization/v1
schema=<plan.Schema>
repository=<plan.RepositoryBinding>
class=<plan.AnomalyClass>
plan_digest=<plan.PlanDigest>
inventory_revision=<plan.AuthorityInventoryRevision>
actor=<plan.Actor>
reason=<plan.Reason>
```

### 3.2 `AuthorityDispositionProof` (`lsh.review-authority-disposition-proof/v1`)

```go
type AuthorityDispositionProof struct {
	Schema                     string                        `json:"schema"`
	PlanDigest                 string                        `json:"plan_digest"`
	AuthorityInventoryRevision string                        `json:"authority_inventory_revision"`
	AnomalyClass               string                        `json:"anomaly_class"`
	Selector                   *AuthorityDispositionSelector `json:"selector,omitempty"`
	SeedSet                    []string                      `json:"ordered_seed_set"`
	Closure                    []string                      `json:"ordered_closure"`
	ExpectedRevisions          map[string]string             `json:"expected_revisions"`
	AuthorizationSHA256        string                        `json:"authorization_sha256"`
}
```

Stored inside each quarantined member's reclaim record. `authorization_sha256`
is `"sha256:" + hex(SHA-256(<the authorization text exactly as supplied>))`;
the text itself is not stored. Example:

```json
{"schema":"lsh.review-authority-disposition-proof/v1","plan_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","authority_inventory_revision":"sha256:2222222222222222222222222222222222222222222222222222222222222222","anomaly_class":"rejected_targeted_validator_terminal","ordered_seed_set":["s"],"ordered_closure":["s"],"expected_revisions":{"s":"sha256:3333333333333333333333333333333333333333333333333333333333333333"},"authorization_sha256":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
```

The CLI projects part of it as `disposition_execution` in the v2 repair
schema (`schema`, `status`, `lineage_id`, `plan_digest`,
`authority_inventory_revision`, `anomaly_class`, `authorization_sha256`).

### 3.3 `CompactReclaimRecord` (`lsh.review-reclaim-record/v1`)

```go
type CompactReclaimRecord struct {
	Schema                         string                                      `json:"schema"`
	Status                         string                                      `json:"status"`     // "prepared" | "committed"
	LineageID                      string                                      `json:"lineage_id"`
	Reason                         string                                      `json:"reason"`
	Actor                          string                                      `json:"actor"`
	ReclaimedAt                    time.Time                                   `json:"reclaimed_at"`
	SourcePath                     string                                      `json:"source_path"`
	QuarantinePath                 string                                      `json:"quarantine_path"`
	Residue                        []string                                    `json:"residue"`
	InvalidRecoveryEdge            *CompactInvalidRecoveryEdgeProof            `json:"invalid_recovery_edge,omitempty"`
	MalformedRecoveryAuthorization *CompactMalformedRecoveryAuthorizationProof `json:"malformed_recovery_authorization,omitempty"`
	PristineAbandonment            *CompactPristineAbandonmentProof            `json:"pristine_abandonment,omitempty"`
	IncompleteAbandonment          *CompactIncompleteAbandonmentProof          `json:"incomplete_abandonment,omitempty"`
	Abandonment                    *CompactAbandonmentProof                    `json:"abandonment,omitempty"`
	MalformedLegacyFreeze          json.RawMessage                             `json:"malformed_legacy_freeze,omitempty"`
	LegacyAliasRepair              json.RawMessage                             `json:"legacy_alias_repair,omitempty"`
	ClassifiedAuthorityRepair      json.RawMessage                             `json:"classified_authority_repair,omitempty"`
	LegacyFixScopeQuarantine       json.RawMessage                             `json:"legacy_fix_scope_quarantine,omitempty"`
	AuthorityDisposition           *AuthorityDispositionProof                  `json:"authority_disposition,omitempty"`
}

const (
	CompactReclaimRecordSchema = "lsh.review-reclaim-record/v1"
	CompactReclaimPrepared     = "prepared"
	CompactReclaimCommitted    = "committed"
)
```

The three abandonment proof types belong to `compact_abandon.go`. The two
edge proofs are retained types of this unit (3.6). The four legacy fields
are history written by retired providers: they decode as opaque JSON and
re-encode without interpretation, compacted by the encoder (whitespace is
not preserved; an explicit `null` is kept because a raw `null` is not
empty). `residue` is `null` for a nil slice, `[]` for an empty one.
`reclaimed_at` uses `time.Time` RFC 3339 encoding with nanoseconds.

**On disk**: `reclaim-record.json` inside the quarantine directory,
`json.MarshalIndent(record, "", "  ")` plus one LF, written atomically with
mode `0644` (the package's `writeAtomic`). Example:

```json
{
  "schema": "lsh.review-reclaim-record/v1",
  "status": "committed",
  "lineage_id": "l",
  "reason": "r",
  "actor": "a",
  "reclaimed_at": "2026-01-02T03:04:05.000000006Z",
  "source_path": "/s",
  "quarantine_path": "<quarantine dir>",
  "residue": []
}
```

A persist failure is reported as `persist <status> reclaim audit record: <err>` (wrapped).

`CompactReclaimRequest` (input only, not serialized):
`LineageID`, `Reason`, `Actor string`, `ReclaimedAt time.Time`.

### 3.4 `AuthorityDispositionClosureManifest` (`lsh.review-authority-disposition-closure-manifest/v1`)

```go
type AuthorityDispositionClosureManifest struct {
	Schema                     string   `json:"schema"`
	PlanDigest                 string   `json:"plan_digest"`
	AuthorityInventoryRevision string   `json:"authority_inventory_revision"`
	AnomalyClass               string   `json:"anomaly_class"`
	OrderedClosure             []string `json:"ordered_closure"`
	Disposed                   []string `json:"disposed"`
}
```

`closure-manifest.json` inside the seed's quarantine directory, written
once after every member committed: `MarshalIndent` with two spaces plus LF,
atomic, mode `0644`; failure → `persist authority disposition closure
manifest: <err>` (wrapped). Forensic only: nothing reads it except the
digest-mismatch refusal (4.6), which only checks that it exists. Example:

```json
{
  "schema": "lsh.review-authority-disposition-closure-manifest/v1",
  "plan_digest": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "authority_inventory_revision": "sha256:2222222222222222222222222222222222222222222222222222222222222222",
  "anomaly_class": "c",
  "ordered_closure": [
    "x",
    "s"
  ],
  "disposed": [
    "x",
    "s"
  ]
}
```

### 3.5 `AuthorityRepairAssessment` (`lsh.review-authority-repair-assessment/v1`)

Schema file: `contracts/review-integration/v1/schemas/authority-repair-assessment.schema.json`
(`$id` equals `AuthorityRepairAssessmentSchemaID`).

```go
const (
	AuthorityRepairAssessmentSchema    = "lsh.review-authority-repair-assessment/v1"
	AuthorityRepairAssessmentSchemaID  = "https://lsh.dev/contracts/review-integration/v1/schemas/authority-repair-assessment.schema.json"
	AuthorityRepairAuthorizationSchema = "lsh.review-repair-authorization/v1"

	AuthorityRepairUnsupported AuthorityRepairStatus = "unsupported"
	AuthorityRepairAmbiguous   AuthorityRepairStatus = "ambiguous"
	AuthorityRepairConflicting AuthorityRepairStatus = "conflicting"
	AuthorityRepairTruncated   AuthorityRepairStatus = "truncated"

	authorityRepairMaxLineages       = 256
	authorityRepairMaxEvents         = 1024
	authorityRepairMaxEventBytes     = 1 << 20
	authorityRepairMaxTotalBytes     = 8 << 20
	authorityRepairMaxOperations     = 1024
	authorityRepairMaxProofReads     = 4*1024 + 4*256  // 5120
	authorityRepairMaxProofReadBytes = 3 * (8 << 20)   // 25165824
)
var authorityRepairSupportedOperations = []string{"review/complete-fix", "review/validate-fix"}

type AuthorityRepairStatus string
type AuthorityRepairClass string
type AuthorityRepairCause string
type AuthorityRepairDisposition string

type AuthorityRepairAssessment struct {
	Schema              string                     `json:"schema"`
	Status              AuthorityRepairStatus      `json:"status"`
	Class               AuthorityRepairClass       `json:"class,omitempty"`
	Cause               AuthorityRepairCause       `json:"cause,omitempty"`
	Disposition         AuthorityRepairDisposition `json:"disposition,omitempty"`
	RepositoryBinding   string                     `json:"repository_binding,omitempty"`
	Candidate           *AuthorityRepairCandidate  `json:"candidate,omitempty"`
	Counts              AuthorityRepairCounts      `json:"counts"`
	SupportedOperations []string                   `json:"supported_operations"`
	AuthorizationSchema string                     `json:"authorization_schema"`
	Truncated           bool                       `json:"truncated,omitempty"`
	TruncationCap       int                        `json:"truncation_cap,omitempty"`
	TruncationScanned   int                        `json:"truncation_scanned,omitempty"`
}
type AuthorityRepairCandidate struct {
	LineageID       string   `json:"lineage_id"`
	Revision        string   `json:"revision"`
	ChainIdentity   string   `json:"chain_identity"`
	EventCount      int      `json:"event_count"`
	AliasEventCount int      `json:"alias_event_count"`
	Operations      []string `json:"operations"`
}
type AuthorityRepairCounts struct {
	Lineages, CompactLineages, LegacyLineages, Events, Bytes,
	EligibleCandidates, UnsupportedLineages, Conflicts int
	// JSON: lineages, compact_lineages, legacy_lineages, events, bytes,
	// eligible_candidates, unsupported_lineages, conflicts (no omitempty)
}
```

`UnsupportedAuthorityRepairAssessment()` returns the healthy/empty value
(fresh copy of the operations slice):

```json
{"schema":"lsh.review-authority-repair-assessment/v1","status":"unsupported","counts":{"lineages":0,"compact_lineages":0,"legacy_lineages":0,"events":0,"bytes":0,"eligible_candidates":0,"unsupported_lineages":0,"conflicts":0},"supported_operations":["review/complete-fix","review/validate-fix"],"authorization_schema":"lsh.review-repair-authorization/v1"}
```

A truncated assessment ends with
`…"authorization_schema":"lsh.review-repair-authorization/v1","truncated":true,"truncation_cap":256,"truncation_scanned":257}`.

Differences from the schema (pinned as-is, section 9): the schema allows
`eligible`, which `Validate` refuses; the schema does not declare
`truncated`, `truncation_cap`, `truncation_scanned` and forbids additional
properties, so every truncated assessment violates it.

**`(AuthorityRepairAssessment) Validate() error`**, first failure wins:

| Check | Error |
|---|---|
| schema, authorization schema, operations exactly the two supported | `authority repair assessment identity is invalid` |
| every count ≥ 0 | `authority repair assessment count is invalid` |
| lineages ≤ 256, events ≤ 1024, bytes ≤ 8388608, unsupported ≤ 1024, conflicts ≤ 1024, compact + legacy = lineages, eligible ≤ legacy | `authority repair assessment count exceeds its bound` |
| status is unsupported / ambiguous / conflicting / truncated | `authority repair assessment status is invalid` |
| class, cause, disposition, binding empty and candidate nil | `stopped authority repair assessment contains an executable candidate` |
| truncated status: `truncated` true, cap 256, scanned ≥ 1 | `truncated authority repair assessment is missing its scan bound` |
| other status: `truncated` false, cap 0, scanned 0 | `authority repair assessment truncation fields require a truncated status` |

### 3.6 Retained edge proofs (`compact_reconcile.go`)

```go
type CompactInvalidRecoveryEdgeProof struct {
	PredecessorLineageID string `json:"predecessor_lineage_id"`
	PredecessorRevision  string `json:"predecessor_revision"`
	SuccessorRevision    string `json:"successor_revision"`
	ValidationError      string `json:"validation_error"`
}
type CompactMalformedRecoveryAuthorizationProof struct {
	PredecessorLineageID        string `json:"predecessor_lineage_id"`
	PredecessorRevision         string `json:"predecessor_revision"`
	SuccessorRevision           string `json:"successor_revision"`
	RecordedAuthorizationSHA256 string `json:"recorded_authorization_sha256"`
	ValidationError             string `json:"validation_error"`
}
```

Nothing constructs them any more; they exist so historical reclaim records
keep decoding.

### 3.7 Repository binding

`authorityRepairRoot(root string) (base, binding string, err error)`:
`binding = "sha256:" + hex(SHA-256("lsh.review-repository-binding/v1\n" + C))`
(LF separator, not NUL), where `C` is the absolute, cleaned,
symlink-resolved Git common directory. Example: `C = /repo/.git` →
`sha256:7da41b8aebc53050504e9acba2297f75e5aecf98f6474ebe97e9a8ccea8ce2b1`.
`base = C/lsh/review-transactions`. Resolution:

1. Absolute and symlink-resolved `root` (errors returned).
2. `stat(root/.git)` (error returned). A directory: `C` is it.
3. A file: at most 4096 bytes, no CR, and after removing one trailing LF a
   single line starting `gitdir: ` → else `repository worktree metadata is
   invalid`. A relative git dir is joined to `root`; resolve symlinks
   (error returned). If `<gitdir>/commondir` exists: at most 4096 bytes, no
   CR, non-empty single line after one trailing LF is removed → else
   `repository common-directory metadata is invalid`; relative values join
   the git dir; resolve symlinks (error returned). Other read errors of
   `commondir` are returned. Without `commondir`, `C` is the git dir.
4. `C` must `stat` as a directory → else `repository common directory is invalid`.

## 4. Behavior

### 4.1 Edge classification (`classifyCompactRecoveryEdgeAnomalies`)

```go
type compactRecoveryEdgeClassification struct {
	Valid                       bool
	Anomalies                   []string
	ValidationError             error
	RecordedAuthorizationSHA256 string
	NonReconcilableError        error
	DispositionClass            string
}
func classifyCompactRecoveryEdgeAnomalies(predecessor, successor CompactRecord) compactRecoveryEdgeClassification
const compactRecoveryEdgeUnchangedTarget        = "unchanged_target"
const compactRecoveryEdgeMalformedAuthorization = "malformed_recovery_authorization"
const compactCombinedRecoveryAnomalies          = "unchanged_target,malformed_recovery_authorization"
```

Let `E = validateCompactRecoveryEdge(predecessor, successor.State)` (other
file), `R = successor.State.Recovery`, `B` = the exact recovery binding
`compactRecoveryAuthorizationBinding(predecessor lineage, predecessor
revision, successor initial snapshot identity, R.Actor, R.Reason)`, and
"schema-prefixed" = `R.MaintainerAuthorization` starts with
`lsh.review-recovery-authorization/v1`. "Repaired E" = the edge validated
again with `R.MaintainerAuthorization` replaced by `B`.

| Case | Result |
|---|---|
| `E == nil` | `Valid: true`, nothing else |
| `E` is the unchanged-target error and authorization = `B` | anomalies `[unchanged_target]`, `ValidationError = E` |
| unchanged-target, schema-prefixed, ≠ `B` | no anomalies; `DispositionClass = content_mismatched_recovery_authorization`; non-reconcilable `unchanged target is not the sole anomaly; successor %q records a lsh.review-recovery-authorization/v1 binding bound to different content, which is corruption rather than a pre-contract authorization` |
| unchanged-target, free-form text, repaired E is not the unchanged-target error | no anomalies; non-reconcilable `combined recovery anomalies do not re-derive exactly: %v` (repaired E) |
| unchanged-target, free-form text, repaired E still unchanged-target | anomalies `[unchanged_target, malformed_recovery_authorization]`; `RecordedAuthorizationSHA256 = "sha256:" + hex(SHA-256(text))` |
| `E` is `ErrCompactRecoveryAuthorizationInexact`, schema-prefixed | `DispositionClass` content-mismatch; non-reconcilable `successor %q records a lsh.review-recovery-authorization/v1 binding bound to different content; that is corruption, not a pre-contract authorization` |
| inexact, free-form, repaired E non-nil | non-reconcilable `the pre-contract authorization is not the sole edge anomaly: %v` |
| inexact, free-form, repaired E nil | anomalies `[malformed_recovery_authorization]` and the text's SHA-256 |
| any other `E` | non-reconcilable `recovery edge fails outside the unchanged-target class and the pre-contract authorization class: %v` |

`ValidationError` is `E` in every invalid case. The classifier is pure and
never stores the authorization text. Example: two zero records give
`E = recovery successor does not name its predecessor` and the last row.

### 4.2 Closure and selectors

`authorityDispositionClosure(report, seed) []string`: children of a lineage
are the successors of every report edge whose predecessor it is, sorted.
The closure is a post-order depth-first walk from the seed (each node's
children in sorted order, then the node), visiting each node once (cycles
stop at visited nodes). The seed is always last; a seed without children
gives `[seed]`. Example edges root→b, root→a, a→c, b→c, c→root, x→y:
closure(root) = `[c a b root]`, closure(a) = `[b root c a]`, closure(y) =
`[y]`.

`authorityDispositionSelectors(report, records) ([]AuthorityDispositionSelector, error)`:
one selector per report edge that is not valid, whose two lineages are both
loaded, and whose classification (4.1) has the content-mismatch disposition
class; predecessor/successor IDs and their records' revisions; sorted by
predecessor then successor. Never nil, never an error.

`isHistoricalDispositionSelector(s)`: predecessor ID and revision empty,
successor ID non-empty.

`historicalDispositionSelectors(report)`: one selector per historical entry
(`{"", "", lineage, RawDigest}`), sorted by lineage; never nil.

`historicalAuthorityDispositionPlanRecord(report) (lineage, record, ok)`:
ok only when there is exactly one historical entry, exactly one entry
diagnostic, that diagnostic names the same lineage with problem
`outdated_compact_state`, and no report edge names the lineage on either
side.

### 4.3 Plan derivation (`deriveAuthorityDispositionPlan(report, records, binding, actor, reason string, requested ...AuthorityDispositionSelector)`)

Actor and reason are always stored trimmed of surrounding whitespace. Let
`X` = `errAuthorityDispositionPlanNotDerivable` (`authority disposition plan
refused: anomaly classification is not closed`); "refuse X: m" means an
error `X: m` wrapping `X`; "drift: m" means `review transaction changed
concurrently: m` wrapping `ErrConcurrentUpdate`.

1. More than one requested selector → refuse X: `multiple exact
   content-mismatch selectors supplied`.
2. One requested selector that is historical-shaped:
   - successor lineage loaded in `records` → rejected-validator plan (4.3.2);
   - otherwise → historical plan (4.3.1).
3. Compute edge selectors (4.2).
4. No requested selector and no edge selector: if the historical record of
   4.2 is ok, return the selectorless historical plan: class
   `retired_compact_snapshot_identity`, seed and closure `[lineage]`,
   expected `{lineage: RawDigest}`, no selector, inventory revision of all
   records and historical entries, digest set.
5. One requested selector: it must equal one of the edge selectors
   exactly, else drift: `exact content-mismatch selector no longer matches
   the inspected graph`. No requested selector: exactly one edge selector,
   else refuse X: `found %d closed content-mismatch edge(s), want exactly 1
   or an exact selector`.
6. Seed = selector's successor; closure (4.2).
7. Any entry diagnostic naming a closure member → refuse X: `inspection
   carries %q diagnostic for closure member %q` (problem, lineage).
8. Every closure member must be loaded, else refuse X: `closure member %q
   has no loaded record`; expected revisions = their record revisions.
9. Plan: class content-mismatch, seed set `[seed]`, the closure, expected
   revisions, inventory revision, the selector only when one was requested,
   digest set.

#### 4.3.1 Historical plan for a selector

Lineage = selector successor.

1. Not a historical entry: the first entry diagnostic for the lineage whose
   problem is not `outdated_compact_state` → refuse X: `exact historical
   selector names %s entry %q; only an outdated historical entry admits
   this plan`; else a loaded record → refuse X: `exact historical selector
   names loadable operational authority %q; this plan is scoped to outdated
   historical entries` (unreachable from step 2 above, see section 9); else
   refuse X: `exact historical selector names lineage %q, which carries no
   authority entry in this store`.
2. Selector revision ≠ the entry's raw digest → drift: `exact historical
   selector no longer matches the inspected entry %q`.
3. Any report edge naming the lineage on either side → refuse X: `exact
   historical selector names entry %q, which retained recovery edge %s ->
   %s still references; resolve that edge before any per-entry
   disposition`.
4. Plan: class `retired_compact_snapshot_identity`, the selector, seed and
   closure `[lineage]`, expected `{lineage: raw digest}`, inventory, digest.
   Sibling diagnostics do not prevent it.

Example: report with historical `old` (raw digest `7…7`) and its single
outdated diagnostic, records `{live: 5…5}`, binding `1…1`: inventory
`sha256:354bc4cb54f570456dd1547f1e779ae0eab555c9f05d7d06ba72ce2da25dba4a`;
selectorless plan digest
`sha256:388f67bfa4849785a351e392885c4b8aa02b651a29d53fcf3fe25bbbd63a823e`;
with the exact selector `sha256:163e431fadce44bc4cb52bedd53152bc4f02c4cad9c79173cb25a7d059914b5b`.

#### 4.3.2 Rejected-validator plan for a selector

Lineage = selector successor.

1. Not loaded, report not complete, or any entry diagnostic → refuse X:
   `rejected-validator disposition of %q requires complete canonical
   authority`.
2. Record revision ≠ selector successor revision → drift: `exact
   rejected-validator selector no longer matches %q`.
3. State not `escalated`, correction attempt not consumed, or recovery
   provenance present → refuse X: `selected authority %q is not an isolated
   consumed rejected-validator terminal`.
4. Any report edge naming the lineage → refuse X: `rejected-validator
   authority %q has a retained recovery dependency`.
5. `RebuildAdmittedTargetedValidationRequest(state, capture revision)`
   fails → refuse X: `rejected-validator request of %q is not canonical: %v`.
6. The admitted `targeted-validator` role result for (capture revision,
   request correction target identity, request hash) must exist, decode,
   and have outcome `failed` → else refuse X: `selected authority %q has no
   canonical rejected-validator verdict`.
7. Plan: class `rejected_targeted_validator_terminal`, the selector, seed
   and closure `[lineage]`, expected `{lineage: record revision}`, inventory,
   digest.

#### 4.3.3 Entry points

- `deriveAuthorityDispositionPlanAtRepo(ctx, repo, actor, reason, requested...)`
  and its exported twin `DeriveAuthorityDispositionPlanAtRepo`: resolve the
  repository root (`SnapshotBuilder.ResolveRepositoryRoot`), the binding
  (3.7), then `loadCompactRecoveryRecords(ctx, root)` (the package's single
  read-only loader, a package variable in `compact_inspect.go`), then
  derive. Errors returned unchanged.
- `ListAuthorityDispositionSelectorsAtRepo(ctx, repo)`: root, loader, edge
  selectors followed by historical selectors, binding, then for every loaded
  lineage a successor-only selector `{"", "", lineage, revision}` that is
  added when a rejected-validator plan derives for it; finally sorted by
  predecessor then successor. Never nil.

#### 4.3.4 Authorization validation (`validateAuthorityDispositionAuthorization(plan, callerInventoryRevision)`)

1. `plan.AuthorityInventoryRevision != callerInventoryRevision` → drift:
   `authority inventory revision drifted from %q to %q`.
2. `plan.Authorization` ≠ the binding text of 3.1 → `authority disposition
   plan refused: authorization does not bind to plan_digest and
   authority_inventory_revision`.

`AuthorityDispositionAuthorizationSchema` (exported) equals
`authorityDispositionAuthorizationSchema` =
`lsh.review-disposition-authorization/v1`.

### 4.4 Closure admission

`admitClosureDisposition(plan) error` (exported twin
`AdmitAuthorityDispositionClosure`): exactly one seed, at least one closure
member, and the last closure member equals the seed; else

```text
authority disposition execution refused: closure shape is not admissible: closure has <N> member(s) and does not end with the sole seed; an unclassifiable or malformed multi-lineage shape (#1656) needs a maintainer's diagnosis, with no delivery-date commitment
```

wrapping `errAuthorityDispositionShape`.

### 4.5 Repair entry point

`RepairAuthorityDisposition(ctx, repo, planDigest, inventoryRevision, actor, reason, authorization string, selectors ...AuthorityDispositionSelector) (CompactReclaimRecord, error)`:
more than one selector → refuse X: `multiple exact selectors supplied`;
otherwise `repairAuthorityDispositionAtRepo` with the selector or nil:

1. **Resume check** (`reconstructAuthorityDispositionPlanForResume`):
   resolve root and binding; list `base/quarantine` (missing → not found;
   other errors → `inspect authority disposition quarantine for resume:
   %w`); for each directory in name order (context checked each time),
   read and decode `reclaim-record.json`, silently skipping unreadable or
   undecodable ones; the first record whose proof's plan digest equals
   `planDigest` gives the plan: schema constant, the fresh binding, the
   proof's inventory, class, selector, copies of seed set, closure and
   expected revisions, the proof's digest, and the current actor/reason
   (trimmed).
   - Found: a non-nil submitted selector must equal the reconstructed one
     (and the reconstructed one must exist), else drift: `submitted exact
     selector does not match the in-progress plan`. The caller's
     `inventoryRevision` is not consulted. Set the authorization and
     execute (4.6).
2. **Fresh**: derive at the repository with the selector (errors
   returned); admit the closure (4.4); the derived digest and inventory must
   equal `planDigest` and `inventoryRevision`, else drift with the
   continuation text below; set the authorization and execute.

```text
submitted plan_digest/inventory_revision does not match the current provider-derived plan; run `lsh review repair --preflight` again for the current values
```

### 4.6 Execution (`executeAuthorityDisposition(ctx, repo, plan) (CompactReclaimRecord, error)`)

1. Context error returned. Admission (4.4).
2. Root and binding; `plan.RepositoryBinding` must equal the binding, else
   `authority disposition execution refused: plan is bound to a different
   repository`.
3. Exclusive maintenance lock (`acquireMaintenanceLock(…,
   maintenanceExclusive)`); errors returned.
4. Record the current entry diagnostics (lineage → problem) with the
   under-lock loader (4.7); a load error releases the lock and is returned.
5. Locked mutation (below); the lock is released when it returns. Its error
   is returned together with whatever record it produced.
6. Readback (4.8) of the last committed record.

**Locked mutation**, with `seed = plan.SeedSet[0]`:

1. An existing record for the seed under this digest (4.9) → return it
   (exact replay; nothing moves).
2. Freshness: the first closure member has no record under this digest and
   its `base/v2/<member>` still exists (a `stat` error other than "not
   exist" → `inspect authority disposition target %q: %w`).
3. Fresh only: load under the lock; re-derive with the plan's actor,
   reason and selector (failure → `authority disposition execution refused:
   re-derivation under lock did not reproduce a closed classification: %w`);
   admit it; its digest must equal the plan's (else drift: `plan digest
   drifted under lock re-derivation (expected_revisions or
   authority_inventory_revision changed)`); the current inventory revision
   becomes the comparison value. On resume the comparison value is the
   plan's own inventory revision (so only the binding half is checked).
4. Validate the authorization (4.3.4) — on every path, fresh or resumed.
5. Compare-and-set every member before any move (loading once if not yet
   loaded): a historical member's raw digest, or a loaded member's
   revision, must equal its expected revision (missing expectation counts
   as drift); a member neither historical nor loaded is drift on a fresh
   run and skipped on resume. Drift: `expected revision for closure member
   %q drifted`.
6. For each member in closure order: an existing record under this digest
   (4.9) is taken as committed and skipped; else list `base/v2/<member>`:
   missing → the digest-mismatch refusal (below) with the seed being the
   last closure member; other errors → `inspect authority disposition
   target %q: %w`; else quarantine it (4.10) with a prepared record: schema,
   lineage, the plan's reason and actor (untrimmed as stored in the plan),
   now in UTC, source path, residue names sorted, and the proof: schema,
   digest, inventory, class, selector, copies of seed set and closure,
   cloned expected revisions, `authorization_sha256`. A quarantine error
   returns the record it produced and the error; earlier members stay
   committed (no rollback).
7. Write the closure manifest into the last committed record's quarantine
   directory: schema, digest, inventory, class, closure and disposed both a
   copy of the closure.

**Digest-mismatch refusal** (`authorityDispositionResumeDigestMismatchRefusal(base, seed, member, digest)`),
first match:

- `base/quarantine` unreadable or missing →
  `authority disposition execution refused: closure member %q is missing from the authority store with no matching quarantine record for plan_digest %q; escalate — resume never attempts a narrowing re-derivation`
- a directory named `<seed>-…` whose record's lineage is the seed and that
  holds `closure-manifest.json` →
  `authority disposition execution refused: closure member %q was already quarantined under a different plan_digest than %q; inspect <manifest path> and escalate — resume never attempts a narrowing re-derivation`
- a directory named `<member>-…` whose record's lineage is the member →
  the same text with that directory's path
- otherwise the first text.

`quarantineDirectoryLineageMatches(root, name, lineage)` is true only when
`root/name/reclaim-record.json` reads and decodes and its lineage equals the
expected one.

### 4.7 Loading under the maintenance lock (`loadCompactRecoveryRecordsUnderMaintenanceHold(ctx, repo)`)

Same classification as the ordinary loader but reading each entry without
taking the per-entry shared lock (the caller already holds the exclusive
one). Report starts complete, valid, with empty (non-nil) edges and
diagnostics and an empty historical map. Resolve the authority root
(`reviewAuthorityRoot`, errors returned); refuse a prepared batch
reconciliation (`ensureNoPreparedCompactBatchReconciliation`, error
returned); list `base/v2` (missing → empty result; other errors →
`inspect compact authority v2 root: %w`). For each entry (context checked):
a non-directory other than `LOCK` adds diagnostic
`unexpected_authority_root_entry`; a directory counts as a compact entry
and is read with `loadCompactRecordLocked`; a failure records a historical
forensic entry when the raw `review-state.json` bytes qualify
(`forensicHistoricalCompactRecord`) and adds a diagnostic with
`compactRecoveryEntryProblem(err)`; a success counts as loaded and is keyed
by its state's lineage. Finally `inspectCompactRecoveryRecordSet` fills the
edges.

### 4.8 Readback (`readBackAuthorityDisposition(ctx, root, record, retained)`)

The texts below contain `<Q>` = `pathquote.Quote(root)`; all are refusals
after the quarantine already committed:

```text
authority disposition execution refused: readback observed a non-committed record; run `lsh review inspect-authority --cwd <Q>` and escalate the report
authority disposition execution refused: retained graph still carries a %q diagnostic for quarantined closure member %q; run `lsh review inspect-authority --cwd <Q>` and escalate the report
authority disposition execution refused: retained-graph readback observed %q diagnostic on %q, which the disposed plan never scoped; run `lsh review inspect-authority --cwd <Q>` and escalate the report
authority disposition execution refused: retained graph still references quarantined closure member %q; run `lsh review inspect-authority --cwd <Q>` and escalate the report
```

Order: status must be committed (first text); run the ordinary
`InspectCompactRecoveryEdges` (error → `authority disposition readback:
%w`); members = the record's lineage plus its proof's closure; for each
diagnostic: naming a member → second text; not present before execution
with the same problem → third text; for each edge, predecessor then
successor naming a member → fourth text. The report need not be complete.

### 4.9 Discovering an existing disposition (`discoverAuthorityDispositionRecord(ctx, base, lineage, digest)`)

1. `ensureCanonicalReviewQuarantineRoot` (error returned).
2. List `base/quarantine` (missing → not found; other errors → `inspect
   authority disposition quarantine: %w`).
3. For each directory whose name starts with `<lineage>-` (context checked):
   read its record (missing file → skip; other errors → `read authority
   disposition quarantine record: %w`); decode (failure → `decode authority
   disposition quarantine record: %w`, aborting discovery even if the
   directory belongs to another lineage with the same prefix); skip records
   of another lineage, without a proof, or with another digest; a second
   match → refusal (block below).
4. No match → not found. A committed match → found. A prepared match →
   resume it (below) and return the result as found with its error.

Resume of a prepared record: `canonicalPreparedQuarantineDirectory` on the
source path and on `<quarantine>/residue` (errors returned). Both present
or both absent → refusal (block below). Source present: rename it to
`residue` through the `reclaimQuarantineResidue` hook (failure → `resume
authority disposition residue quarantine: %w`), sync the source's parent
and the quarantine directory, run the phase hook `renamed`. Then persist the
record as committed through the `persistReclaimRecord` hook and run the
phase hook `committed` (its error returned with the committed record).

```text
authority disposition execution refused: duplicate quarantine records for the same plan digest; run `lsh review inspect-authority` and escalate the report
authority disposition execution refused: ambiguous prepared residue state; run `lsh review inspect-authority` and escalate the report
authority disposition execution refused unsafe source or residue directory; run `lsh review inspect-authority` and escalate the report
```

`canonicalPreparedQuarantineDirectory(path) (bool, error)`: missing →
`(false, nil)`; other `lstat` errors returned; a symlink, a non-directory,
a path whose symlink resolution fails, or whose resolution differs from the
path exactly as given (so a trailing `/` or `/.` also fails) → the third
refusal above; else `(true, nil)`.

### 4.10 Two-phase quarantine (`quarantineCompactStoreEntry(ctx, base, dir, record)`)

1. Context error → `(zero, err)`.
2. `ensureCanonicalReviewQuarantineRoot(base, base/quarantine)`; create it
   with `MkdirAll` mode `0755`; check again; sync `base` (failure → `sync
   review authority root after quarantine creation: %w`). Errors return a
   zero record.
3. Create `base/quarantine/<lineage>-<random>` with `os.MkdirTemp` (mode
   `0700`). From here an unprepared failure removes that directory and syncs
   the quarantine root (cleanup errors are joined to the cause) and returns a
   zero record: a failed sync of the quarantine root (`sync quarantine root
   after reclaim directory creation: %w`) or a failed first persist.
4. Set the record's quarantine path; persist it (prepared) through
   `persistReclaimRecord`.
5. Phase hook `prepared`; error → `reclaim prepared before residue
   mutation: %w`, returning the prepared record.
6. Rename `dir` to `<quarantine>/residue` through `reclaimQuarantineResidue`
   (`os.Rename`); error → `reclaim was prepared at <q> but quarantining the
   residue failed: %w`.
7. Sync the source's parent (`residue was quarantined at <q> but syncing
   the source version root failed: %w`) and the quarantine directory
   (`… syncing the quarantine directory failed: %w`).
8. Phase hook `renamed`; error → `residue was quarantined before audit
   commit: %w`.
9. Persist with status committed; error → `residue was quarantined at <q>
   but the reclaim audit record could not be marked committed: %w`,
   returning the prepared record.
10. Phase hook `committed`; error → `reclaim audit committed before
    readback: %w`, returning the committed record.

Package hooks (tests reassign them): `reclaimQuarantineResidue = os.Rename`,
`persistReclaimRecord = persistCompactReclaimRecord`,
`compactReclaimPhaseHook` (production: returns `ctx.Err()`), phase names
`prepared`, `renamed`, `committed`.

`ensureCanonicalReviewQuarantineRoot(base, quarantineRoot)`: with
`C = dir(dir(base))`, `base` must equal `C/lsh/review-transactions` and the
root `base/quarantine`, else `review quarantine refused noncanonical
authority root`; then for `C/lsh`, `base`, the root (named `lsh`,
`review-transactions`, `quarantine`): missing → skip; other `lstat` errors →
`inspect review quarantine root component %q: %w`; symlink or not a
directory → `review quarantine refused unsafe authority root component %q`;
symlink resolution failing or differing → `review quarantine refused
noncanonical authority root component %q`.

### 4.11 Reclaim (`ReclaimIncompleteCompactStore(ctx, repo, request)`)

1. Context error; lineage ID (2); trimmed reason or actor empty → `review
   reclaim requires a non-empty reason and actor`.
2. `reviewAuthorityRoot(ctx, repo)` (errors returned; it also removes a
   legacy `gentle-ai` store as a side effect of that helper).
3. Take the store lock `base/v2/LOCK` (`acquireStoreLock`, errors
   returned), released on return.
4. List `base/v2/<lineage>`; error → `inspect reclaim target: %w`.
5. Any entry that is an authority artifact (`review-state.json`,
   `review-receipt.json`, `finalize-attempt-journal.json`, or a name
   starting `.atomic-`; `compactAuthoritativeArtifact`) → the refusal below.
6. Residue = all entry names sorted (files and directories alike); zero
   `ReclaimedAt` becomes now; the record has schema, prepared, lineage,
   trimmed reason and actor, time in UTC, source path, residue; then the
   two-phase quarantine (4.10).

Refusal (`compactReclaimAuthorityRefusal(ctx, repo, lineage, artifact)`),
starting `review reclaim refused: store entry %q holds authoritative
artifact %q, and reclaim only quarantines entries that never held
authority.` then, when `InspectCompactPristineAbandonment` fails or is not
eligible, ` Capture the complete machine-readable diagnosis with` plus the
inspect-authority command for `--cwd <Q>` in backticks and ` and escalate
that report`; otherwise `` `lsh review abandon` declares it lost and
quarantines it whole: `` followed by the abandon command text.

Abandon command text (`compactAbandonCommandText(repo, lineage, eligibility)`),
`<Q>` = `pathquote.Quote(repo)`, `%q` Go quoting:

```text
`lsh review abandon --cwd <Q> --lineage %q --expected-revision %q --reason %q --actor "<actor>" --maintainer-authorization "<maintainer-authorization>"`; the abandonment moves the entry (and every entry listed in the binding) into the audited quarantine and rewrites nothing, so the recorded bytes survive exactly as persisted. --maintainer-authorization is exactly these lines, joined by LF, with no trailing newline, using the same --actor:
<eligibility.Authorization(lineage, "<actor>", "operator_disposition")>
```

with `--reason` = `operator_disposition`
(`CompactAbandonReasonOperatorDisposition`) and the revision from the
eligibility.

`compactStoreHoldsAuthority(items []os.DirEntry) bool`: any item name is an
authority artifact.

### 4.12 Repair assessment (`AssessAuthorityRepair`, `AssessAuthorityRepairAtRepositoryRoot`)

`AssessAuthorityRepair(ctx, repo)` resolves the repository root and calls
`AssessAuthorityRepairAtRepositoryRoot(ctx, root)` =
`assessAuthorityRepairAtRepositoryRoot(ctx, root, false)`; the boolean says
the caller already owns the maintenance lock. Read-only; creates nothing.

1. Binding and base (3.7; errors returned). Start from the unsupported
   value with zero counts.
2. Context error returned. `base` missing → finish (healthy). Other `stat`
   errors returned.
3. Unless maintenance-owned, probe the maintenance lock: open read-write
   (missing → absent; other open error → unknown), try a non-blocking
   exclusive lock (error → unknown; busy → held), unlock (error → unknown)
   → released. Held or unknown → one conflict.
4. `base/batch-reconcile-journal.json` exists, or its `lstat` fails other
   than "not exist" → one conflict.
5. Compact scan of `base/v2`: list at most 257 entries; more than 256 →
   truncated with scanned = number listed; missing → skip; other errors →
   one unsupported and stop. Entries sorted by name. Probe `v2/LOCK` the
   same way: held or unknown → one conflict. For each entry (context
   checked): a non-directory named `LOCK` is skipped; every other entry
   counts against the 256-entry budget (exceeding → truncated); a
   non-directory or an invalid lineage name → unsupported; otherwise
   `lineages` and `compact_lineages` +1; list the lineage directory with cap
   1024 (more → truncated; other errors → unsupported); any `.atomic-` name
   → unsupported; read `review-state.json` through the budget (next
   paragraph; truncation stops the scan, other failures → unsupported);
   parse it with `parseCompactRecord` (failure → unsupported). After the
   loop, each graph violation among parsed records
   (`compactAuthorityGraphViolations`) adds one unsupported.
6. Finish: unsupported and conflict counts set; status `truncated` (with
   `truncated` true, cap 256, scanned = the larger of the listing count and
   the budget's entry count) if any bound tripped, else `conflicting` if any
   conflict, else `unsupported`.
7. `Validate` (errors returned).

Budget read: context error returned; proof reads > 5120 → truncated;
`lstat` errors returned; not a regular file, size > 1 MiB, cumulative proof
bytes > 24 MiB, or a first read of this path pushing `bytes` over 8 MiB →
truncated; read; a length different from the `lstat` size →
`errAuthorityRepairConcurrent` (`authority repair assessment changed during
proof`), counted as unsupported by the scan; first read of a path adds its
length to `counts.bytes`. `errAuthorityRepairTruncated` is `authority repair
assessment limit exceeded`.

The scan never produces `ambiguous`, never fills `legacy_lineages`,
`events` or `eligible_candidates`, and never sets a candidate.

## 5. Package variables and constants summary

| Name | Value |
|---|---|
| `compactReclaimPhasePrepared` / `Renamed` / `Committed` | `prepared` / `renamed` / `committed` |
| `reclaimQuarantineResidue` | `os.Rename` (`func(string, string) error`) |
| `persistReclaimRecord` | `persistCompactReclaimRecord` (`func(CompactReclaimRecord) error`) |
| `compactReclaimPhaseHook` | `func(ctx context.Context, phase string, record CompactReclaimRecord) error`, production returns `ctx.Err()` |
| `errAuthorityDispositionPlanNotDerivable` | `authority disposition plan refused: anomaly classification is not closed` |
| `errAuthorityDispositionShape` | `authority disposition execution refused: closure shape is not admissible` |
| `errAuthorityRepairTruncated` | `authority repair assessment limit exceeded` |
| `errAuthorityRepairConcurrent` | `authority repair assessment changed during proof` |
| `authorityRepairSupportedOperations` | `["review/complete-fix", "review/validate-fix"]` |

## 6. Seam

Lists built mechanically by type-checking the module (all packages, test
files included) and recording every identifier declared in a unit file and
used from a file outside the unit (180, fields and methods counted
individually), and the reverse (93).

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit** (65):

| Identifier | Used in |
|---|---|
| `AuthorityDispositionAuthorizationSchema` | `internal/cli/review_next_transition.go`, `review_repair.go` |
| `AuthorityDispositionPlanSchema`, `AuthorityDispositionProofSchema`, `RejectedValidatorDispositionClass`, `AuthorityRepairTruncated`, `AuthorityRepairUnsupported`, `ListAuthorityDispositionSelectorsAtRepo`, `RepairAuthorityDisposition`, types `AuthorityRepairCause`, `AuthorityRepairClass`, `AuthorityRepairDisposition` | `internal/cli/review_repair.go` |
| `AuthorityRepairAssessmentSchema` | `internal/cli/review_capabilities.go` |
| `AuthorityDispositionPlan` fields `AnomalyClass`, `AuthorityInventoryRevision`, `ExpectedRevisions`, `PlanDigest`, `RepositoryBinding`, `SeedSet` | `internal/cli/review_repair.go`, `review_facade.go`; `AnomalyClass` and `SeedSet` also `compact_inspect.go` |
| `AuthorityDispositionProof` fields `Schema`, `PlanDigest`, `AuthorityInventoryRevision`, `AnomalyClass`, `AuthorizationSHA256` | `internal/cli/review_repair.go` |
| `AuthorityDispositionSelector` (type and all four fields) | `internal/cli/review_repair.go` |
| `AuthorityRepairAssessment` (type, field `Status`, method `Validate`) | `internal/cli/review_repair.go`, `review_status_contract.go` |
| `AdmitAuthorityDispositionClosure`, `AssessAuthorityRepairAtRepositoryRoot`, `DeriveAuthorityDispositionPlanAtRepo` | `internal/cli/review_facade.go`, `review_repair.go` |
| `UnsupportedAuthorityRepairAssessment` | `internal/cli/review_status_contract.go` |
| `CompactReclaimRecord` (type; fields `Schema`, `Status`, `LineageID`, `Reason`, `Actor`, `ReclaimedAt`, `SourcePath`, `Residue`, `Abandonment`, `QuarantinePath`, `AuthorityDisposition`), `CompactReclaimRecordSchema`, `CompactReclaimPrepared`, `CompactReclaimCommitted` | `compact_abandon.go`; `internal/cli/review_abandon.go`, `review_reclaim.go`, `review_repair.go` |
| `CompactReclaimRequest` (fields `LineageID`, `Reason`, `Actor`), `ReclaimIncompleteCompactStore` | `internal/cli/review_reclaim.go` |
| `quarantineCompactStoreEntry(ctx context.Context, base, dir string, record CompactReclaimRecord) (CompactReclaimRecord, error)` | `compact_abandon.go` |
| `compactStoreHoldsAuthority(items []os.DirEntry) bool` | `status.go` |
| `compactHistoricalSnapshotIdentityClass`, `admitClosureDisposition(plan AuthorityDispositionPlan) error`, `deriveAuthorityDispositionPlanAtRepo(ctx context.Context, repo, actor, reason string, requested ...AuthorityDispositionSelector) (AuthorityDispositionPlan, error)`, `classifyCompactRecoveryEdgeAnomalies(predecessor, successor CompactRecord) compactRecoveryEdgeClassification` with fields `Valid`, `Anomalies`, `ValidationError`, `NonReconcilableError` | `compact_inspect.go` (the classifier is also called from `compact_store.go`) |

The CLI marshals and reads these records by field, so every field, JSON tag
and `omitempty` above is contract.

**Package variables tests reassign**: `compactReclaimPhaseHook`,
`persistReclaimRecord`, `reclaimQuarantineResidue` (3).

**Used only by existing tests**: `AuthorityDispositionClosureManifestSchema`,
`AuthorityRepairAmbiguous`, `AuthorityRepairAssessmentSchemaID`,
`AuthorityRepairConflicting`, `authorityRepairMaxEventBytes`,
`authorityRepairMaxLineages`, `compactCombinedRecoveryAnomalies`,
`compactContentMismatchedRecoveryAuthorizationClass`, the three phase
constants, `compactRecoveryEdgeMalformedAuthorization`,
`compactRecoveryEdgeUnchangedTarget`, `AuthorityDispositionClosureManifest`
(type and fields), `AuthorityDispositionPlan` (type; fields `Actor`,
`Reason`, `Authorization`, `Closure`, `Schema`), `AuthorityDispositionProof`
(type; fields `Closure`, `SeedSet`), `AuthorityRepairAssessment` fields
`Candidate`, `Counts`, `Truncated`, `TruncationCap`, `TruncationScanned`,
`AuthorityRepairCounts`, `CompactReclaimRecord` legacy fields
(`MalformedLegacyFreeze`, `LegacyAliasRepair`, `ClassifiedAuthorityRepair`,
`LegacyFixScopeQuarantine`), classification fields `DispositionClass`,
`RecordedAuthorizationSHA256`, `errAuthorityDispositionPlanNotDerivable`,
`AssessAuthorityRepair`, and these functions:

```go
func authorityDispositionAuthorizationBinding(plan AuthorityDispositionPlan) string
func authorityDispositionClosure(report CompactRecoveryInspectionReport, seed string) []string
func authorityDispositionPlanDigest(plan AuthorityDispositionPlan) (string, error)
func authorityRepairRoot(root string) (string, string, error)
func compactAbandonCommandText(repo, lineage string, eligibility CompactAbandonEligibility) string
func compactReclaimAuthorityRefusal(ctx context.Context, repo, lineageID, artifact string) error
func deriveAuthorityDispositionPlan(report CompactRecoveryInspectionReport, records map[string]CompactRecord, binding, actor, reason string, requested ...AuthorityDispositionSelector) (AuthorityDispositionPlan, error)
func executeAuthorityDisposition(ctx context.Context, repo string, plan AuthorityDispositionPlan) (CompactReclaimRecord, error)
func loadCompactRecoveryRecordsUnderMaintenanceHold(ctx context.Context, repo string) (CompactRecoveryInspectionReport, map[string]CompactRecord, error)
func quarantineDirectoryLineageMatches(quarantineRoot, entryName, expectedLineage string) bool
func readBackAuthorityDisposition(ctx context.Context, root string, record CompactReclaimRecord, retainedDiagnostics map[string]string) (CompactReclaimRecord, error)
func validateAuthorityDispositionAuthorization(plan AuthorityDispositionPlan, callerAuthorityInventoryRevision string) error
```

**Additionally used by `rt_t9_contract_test.go`**: the remaining
constants (`AuthorityRepairAuthorizationSchema`,
`authorityDispositionAuthorizationSchema`, every `authorityRepairMax*`),
`authorityRepairSupportedOperations`, `errAuthorityDispositionShape`,
`errAuthorityRepairConcurrent`, `errAuthorityRepairTruncated`, the
remaining fields of the plan, proof, manifest, assessment, candidate,
counts, reclaim record (`InvalidRecoveryEdge`,
`MalformedRecoveryAuthorization`) and request (`ReclaimedAt`), the types
`AuthorityRepairCandidate`, `CompactInvalidRecoveryEdgeProof`,
`CompactMalformedRecoveryAuthorizationProof`, and:

```go
func assessAuthorityRepairAtRepositoryRoot(ctx context.Context, root string, maintenanceOwned bool) (AuthorityRepairAssessment, error)
func authorityDispositionClosureMembers(record CompactReclaimRecord) map[string]bool
func authorityDispositionDigest(domain string, value any) (string, error)
func authorityDispositionResumeDigestMismatchRefusal(base, seedLineage, memberLineage, planDigest string) error
func authorityDispositionSelectors(report CompactRecoveryInspectionReport, records map[string]CompactRecord) ([]AuthorityDispositionSelector, error)
func authorityInventoryRevision(records map[string]CompactRecord, historical map[string]historicalCompactForensicRecord) (string, error)
func canonicalPreparedQuarantineDirectory(path string) (bool, error)
func compactAuthoritativeArtifact(name string) bool
func discoverAuthorityDispositionRecord(ctx context.Context, base, seed, planDigest string) (CompactReclaimRecord, bool, error)
func ensureCanonicalReviewQuarantineRoot(base, quarantineRoot string) error
func historicalAuthorityDispositionPlanRecord(report CompactRecoveryInspectionReport) (string, historicalCompactForensicRecord, bool)
func historicalDispositionPlanForSelector(report CompactRecoveryInspectionReport, records map[string]CompactRecord, binding, actor, reason string, selector AuthorityDispositionSelector) (AuthorityDispositionPlan, error)
func historicalDispositionSelectors(report CompactRecoveryInspectionReport) []AuthorityDispositionSelector
func isHistoricalDispositionSelector(selector AuthorityDispositionSelector) bool
func persistCompactReclaimRecord(record CompactReclaimRecord) error
func reconstructAuthorityDispositionPlanForResume(ctx context.Context, repo, planDigest, actor, reason string) (AuthorityDispositionPlan, bool, error)
func resumeAuthorityDispositionRecord(ctx context.Context, record CompactReclaimRecord) (CompactReclaimRecord, error)
func writeAuthorityDispositionClosureManifest(quarantineDir string, manifest AuthorityDispositionClosureManifest) error
```

Every other name declared in the unit (`rejectedValidatorDispositionPlanForSelector`,
`repairAuthorityDispositionAtRepo`, `lockedAuthorityDispositionMutation`,
`authorityDispositionClosureIsFresh`, `cloneAuthorityDispositionRevisions`,
`authorityRepairBudget` and its methods, `authorityRepairScan` and its
methods, `authorityRepairLockStatus` and its constants,
`probeAuthorityRepairLock`, `authorityRepairHasAtomicResidue`,
`readAuthorityRepairDirectory`, `compactRecoveryEdgeClassification`'s
remaining shape) is internal to the unit, subject to the deadcode rule.

### 6.2 Identifiers the unit uses from the rest of the package

Types: `CompactRecord` (fields `Revision`, `State`), `CompactState` (fields
`CapturePhaseRevision`, `InitialSnapshot`, `LineageID`, `Recovery`,
`State`; methods `AdmittedRoleResult`, `CorrectionAttemptConsumed`),
`CompactRecoveryProvenance` (fields `Actor`, `Reason`,
`MaintainerAuthorization`), `CompactStore` (fields `Dir`, `lineageID`,
`repo`, `lockPath`, `maintenanceLockPath`; methods `StatePath`,
`loadCompactRecordLocked`), `CompactRecoveryInspectionReport` (fields
`Complete`, `Valid`, `Totals`, `Edges`, `EntryDiagnostics`, `historical`),
`CompactRecoveryInspectionTotals` (`CompactEntries`, `LoadedEntries`),
`CompactRecoveryEdgeInspection` (`PredecessorLineageID`,
`SuccessorLineageID`, `Valid`), `CompactRecoveryEntryDiagnostic`
(`LineageID`, `Problem`), `historicalCompactForensicRecord` (`RawDigest`),
`CompactAbandonEligibility` (`Eligible`, `Revision`, method
`Authorization`), `CompactAbandonmentProof`, `CompactPristineAbandonmentProof`,
`CompactIncompleteAbandonmentProof`, `MaintenanceLock` (method `Release`),
`storeLock` (method `release`), `SnapshotBuilder` (field `Repo`, method
`ResolveRepositoryRoot`), `Snapshot.Identity`,
`TargetedValidationRequest` (`CorrectionTargetIdentity`, `RequestHash`),
`compactAdmittedTargetedValidatorValue.Outcome`.

Constants and variables: `CompactAbandonReasonOperatorDisposition`,
`CompactRoleTargetedValidator`, `StateEscalated`,
`compactFinalizeJournalFileName`, `compactReceiptFileName`,
`compactStateFileName`, `compactRecoveryAuthorizationSchema`,
`compactInspectionEntryOutdated`, `compactInspectionEntryUnexpected`,
`maintenanceExclusive`, `ErrCompactRecoveryAuthorizationInexact`,
`ErrConcurrentUpdate`, `errCompactRecoveryTargetUnchanged`,
`loadCompactRecoveryRecords`.

Functions: `InspectCompactPristineAbandonment`,
`InspectCompactRecoveryEdges`, `RebuildAdmittedTargetedValidationRequest`,
`SyncReviewDirectory`, `acquireMaintenanceLock`, `acquireStoreLock`,
`compactAuthorityGraphViolations`, `compactBatchReconcileMarkerPath`,
`compactMaintenanceLockPath`, `compactRecoveryAuthorizationBinding`,
`compactRecoveryEntryProblem`, `decodeCompactAdmittedTargetedValidatorValue`,
`ensureNoPreparedCompactBatchReconciliation`,
`forensicHistoricalCompactRecord`, `historicalLineageEdgeReferenced`,
`inspectCompactRecoveryRecordSet`, `parseCompactRecord`,
`reviewAuthorityRoot`, `tryLockFile`, `unlockFile`,
`validateCompactRecoveryEdge`, `validateLineageID`, `writeAtomic`.

### 6.3 File names

Keep the five names: both baselines key entries by file path, the partition
plan names them, and `compact_reviewer_capture_test.go` reads
`compact_reclaim.go` by name (6.5). No build tags.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT`, and the 229 helper names listed there. Non-test code must not
declare any of them.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`):
  `internal/reviewtransaction/authority_repair.go AssessAuthorityRepair` is
  baselined (only tests call it). Every other function of these files must
  stay reachable from `cmd/lsh`.
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today (each
  needs a site with exactly this literal in this file):
  - `authority_repair.go`: `authority repair assessment changed during
    proof`, `authority repair assessment count exceeds its bound`,
    `authority repair assessment count is invalid`, `authority repair
    assessment identity is invalid`, `authority repair assessment limit
    exceeded`, `authority repair assessment status is invalid`,
    `repository common directory is invalid`, `repository
    common-directory metadata is invalid`, `repository worktree metadata
    is invalid`, `stopped authority repair assessment contains an
    executable candidate`;
  - `compact_reclaim.go`: `review quarantine refused noncanonical authority
    root component %q`, `review quarantine refused noncanonical authority
    root`, `review quarantine refused unsafe authority root component %q`,
    `review reclaim requires a non-empty reason and actor`;
  - `compact_reconcile.go`: `combined recovery anomalies do not re-derive
    exactly: %v`, `recovery edge fails outside the unchanged-target class
    and the pre-contract authorization class: %v`, `successor %q records a
    %s binding bound to different content; that is corruption, not a
    pre-contract authorization`, `the pre-contract authorization is not the
    sole edge anomaly: %v`, `unchanged target is not the sole anomaly;
    successor %q records a %s binding bound to different content, which is
    corruption rather than a pre-contract authorization` (the `%s` is the
    recovery authorization schema).

  By-design markers today: `authority_disposition_plan.go`:
  `errAuthorityDispositionPlanNotDerivable` and the forged-authorization
  refusal (human-authority); `authority_disposition_execute.go`:
  `errAuthorityDispositionShape` (human-authority), the foreign-repository
  refusal (operator-knowledge), the four digest-mismatch refusal sites
  (human-authority); `authority_repair.go`: the two truncation-field
  refusals (world-action). Messages that name a CLI command (the
  `inspect-authority`, `repair --preflight` and `abandon` continuations)
  and messages with `%w` are outside the ratchet.
- **Named continuations** (`internal/cli/review_named_continuation_test.go`):
  every review continuation in a string literal of these files must use
  flags the verb really accepts: `inspect-authority --cwd`, `repair
  --preflight`, and `abandon --cwd --lineage --expected-revision --reason
  --actor --maintainer-authorization`.
- **`TestCompactReviewerResultSidecarOwnersAreAbsent`**
  (`compact_reviewer_capture_test.go`) reads `compact_reclaim.go` and fails
  if it contains any of `CompactReviewerResultsDir`, `reviewer-results`,
  `reviewResultArtifactPath`, `CompactIncidentsDir`,
  `EnsureCompactIncidentsDir`, `ResultDispositions` (comments included).
- **Guard-population**: no marker in these files. The receipt/gate removal
  guard and the CLI scans of retired names apply to every production file;
  the unit uses none of those names.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| `internal/pathquote` | `Quote` in the reclaim refusal, the abandon command text and the readback refusals |
| standard library | `crypto/sha256`, `encoding/hex`, `encoding/json`, `os`, `io`, `path/filepath`, `sort`, `slices`, `cmp`, `reflect`, `bytes`, `strings`, `time`, `context`, `errors`, `fmt` |

## 8. Tests

Existing tests around the unit: `authority_disposition_plan_test.go`,
`authority_disposition_execute_test.go`,
`authority_disposition_closure_execute_test.go`,
`authority_disposition_resume_test.go`,
`rejected_validator_disposition_test.go`, `authority_repair_test.go`,
`compact_reclaim_test.go`, `compact_reclaim_classified_audit_test.go`,
`legacy_history_opaque_test.go`, `compact_abandon*_test.go`,
`compact_inspect_test.go`, `compact_fixture_test.go`,
`path_quote_render_test.go`, and the `internal/cli` repair, reclaim and
abandon tests.

Added: `internal/reviewtransaction/rt_t9_contract_test.go` (14 tests,
`TestContractT9…`). It pins every constant, limit and sentinel; the generic,
plan, selected-plan, inventory and empty-inventory digests against
independent recomputation and literal values; digest exclusions; the
authorization binding text and both validation refusals; the plan, proof,
closure manifest (file bytes and mode), reclaim record (file bytes) and
legacy opaque-field JSON; closure ordering including a cycle; admission;
selector shapes and historical eligibility; the zero-record
classification; every derivation refusal reachable without real authority
and the historical plans; repository binding and worktree/commondir
metadata refusals; assessment validation, JSON and scanning (unsupported
entries, residue, byte counting, conflicts from the batch marker and a held
maintenance lock, truncation at 257 entries); quarantine-root refusals;
discovery, duplicate and undecodable records, resume of a prepared record
and the ambiguous state; the digest-mismatch refusals; readback of a
non-committed record; the entry points on an empty repository; resume
reconstruction and the selector mismatch; reclaim (validation, success with
modes and record bytes, authority refusal and abandon text); and every
two-phase failure point through the hooks.

### Not pinned by a test

- A real content-mismatched recovery edge, a real rejected-validator
  terminal and a real historical entry on disk, and therefore a complete
  successful execution, multi-node closure, under-lock re-derivation,
  compare-and-set drift and readback refusals 2–4: they need compact
  authority that only the store, capture and recovery units produce; the
  existing `authority_disposition_*_test.go` files cover them.
- The edge classification rows other than the default (same reason).
- Proof-read and byte budget truncation (needs very large stores) and the
  "changed during proof" race.
- Directory sync failures.

## 9. Defects and oddities (pinned as-is)

1. **Unreachable refusal**: `historicalDispositionPlanForSelector`'s
   "loadable operational authority" branch cannot be reached through
   derivation, which routes a loaded successor-only selector to the
   rejected-validator path first.
2. **The assessment violates its own schema when truncated**
   (`truncated`, `truncation_cap`, `truncation_scanned` are undeclared under
   `additionalProperties: false`), and refuses `eligible`, which the schema
   allows. `ambiguous`, legacy counts, events and candidates are never
   produced.
3. **`LOCK` counts against the 256-entry listing cap**: 256 lineages plus
   the store lock already truncate.
4. **Bytes are counted for unparseable state files**, and a concurrent
   size change is reported as "unsupported" rather than as a conflict.
5. **The repository binding hashes the common directory path**, so moving
   or re-mounting a repository changes every plan digest.
6. **Legacy proofs are not byte-preserved**: decoding and re-encoding a
   reclaim record compacts their whitespace (an explicit `null` survives).
7. **Discovery aborts on any undecodable record whose directory merely
   shares the name prefix**, even one belonging to another lineage.
8. **Resume ignores the caller's inventory revision**, takes the first
   matching record in directory order, skips unreadable records silently,
   and binds the caller's current actor and reason (the authorization must
   then be re-issued for them).
9. **A historical entry overrides a loaded record of the same lineage** in
   the inventory revision map.
10. **Supplying the selector changes the digest**: the same single
    content-mismatch edge derives two different plan digests depending on
    whether its selector was passed explicitly.
11. **Members are quarantined with the plan's actor and reason as stored**
    (trimmed at derivation, but not re-trimmed for a plan built elsewhere).
12. **Execution refusals after the commit** (readback) report failure for
    a quarantine that already happened.
13. **The prepared-directory check compares the unclean path**, so a
    trailing slash or `/.` is refused as unsafe.
14. **Unknown JSON fields are ignored** in reclaim records, proofs and
    manifests.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/reviewtransaction/authority_disposition_closure_execute_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/authority_disposition_execute_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/authority_disposition_plan_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/authority_disposition_resume_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/authority_repair_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_fixture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_inspect_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_reclaim_classified_audit_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_reclaim_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_reviewer_capture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/legacy_history_opaque_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/path_quote_render_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/rejected_validator_disposition_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestCompactReviewerResultSidecarOwnersAreAbsent`.
