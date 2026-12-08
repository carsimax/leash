# Package `internal/agents/capabilitymanifest` — behavior specification

Import path:
`github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest`

The package lives under `internal/agents/`, not directly under `internal/`.
Related specifications: `agents.md` (re-exports and validates these values),
`agents-claude.md`, `model.md`, `catalog.md`.

## 1. Purpose

Holds the one canonical, immutable description of what each supported agent
integration can do: which integration features the adapter has, the shared
numeric and boolean facts of the orchestrator's delegation rules, and which
named contracts the agent advertises. It answers four questions:

1. What is the manifest for agent X? (`ForAgent`, `MustForAgent`)
2. Is this manifest value exactly the canonical one? (`Validate`)
3. Does this manifest advertise contract C? (`Advertises`)
4. What are its stable serialized form and digests? (`CanonicalJSON`,
   `Digest`, `RoutingDigest`)

It is pure data and pure functions: no file, environment, clock or process
access, no mutable package state observable from outside. One agent is
supported: `model.AgentClaudeCode` (`"claude-code"`).

Imports: standard library (`crypto/sha256`, `encoding/hex`,
`encoding/json`, `errors`, `fmt`) and `internal/model` only. It must not
import `internal/agents` or `internal/catalog` (its tests import `catalog`;
production code must not).

### Importers and the identifiers they use

| Importer | Production code | Test code |
|---|---|---|
| `internal/agents` | `AgentCapabilityManifest`, `AgentFeatureClaims`, `ImplementationRoutingFacts`, `ContractID`, `ContractExposure` (all re-exported as type aliases), `SchemaV1`, `ContractWorkRoutingV1`, `ContractImmutableReviewExecutorV1`, `ContractExposureDormant`, `ContractExposureAdvertised` (re-exported as constants); method `Validate`; fields `AgentID`, `Features.*` | `MustForAgent`, `CanonicalImplementationRouting`, `ErrUnsupportedAgent`, `ContractReviewTransportV1`; methods `RoutingDigest`, `Advertises`; writes `ImplementationRouting.DirectInline.MaxEvidenceCalls` |
| `internal/agents/claude` | `AgentCapabilityManifest`, `MustForAgent`; reads `Features.*` | `MustForAgent` |
| `internal/cli` | `ForAgent`, `ContractReviewTransportV1`, `ContractImmutableReviewExecutorV1`; method `Advertises` | `AgentCapabilityManifest`, `ContractExposureDormant` |
| `internal/components/agentguidance` | `ForAgent` | `ForAgent`, `ErrUnsupportedAgent`, `ContractReviewTransportV1` |
| `internal/components/reviewassets` | `ForAgent`, `ContractReviewTransportV1`; method `Advertises` | — |

Usage volume: `AgentCapabilityManifest` 12 references, `ForAgent` 8,
`MustForAgent` 4, `ContractReviewTransportV1` 3, the rest one or two.

Importers compare manifests with `==` and `!=`, so
`AgentCapabilityManifest` and everything inside it must stay comparable (no
slices, maps or pointers), and they build and mutate values through exported
field names.

## 2. Exported API

Field names, field order, field types and JSON tags are all part of the
contract: the order and tags determine the serialized bytes and therefore
the digests.

```go
type SchemaVersion string
const SchemaV1 SchemaVersion = "lsh.agent-capability-manifest/v1"

type ContractID string
const ContractWorkRoutingV1             ContractID = "lsh.work-routing/v1"
const ContractReviewTransportV1         ContractID = "lsh.review-transport/v1"
const ContractImmutableReviewExecutorV1 ContractID = "lsh.immutable-review-executor/v1"

type ContractExposure string
const (
	ContractExposureDormant    ContractExposure = "dormant"
	ContractExposureAdvertised ContractExposure = "advertised"
)

type SDDSelectionPolicy string
const SDDSelectionExplicitRequestOrAcceptedProposal SDDSelectionPolicy = "explicit_request_or_accepted_proposal"

var ErrUnsupportedAgent = errors.New("unsupported agent capability manifest")

type AgentCapabilityManifest struct {
	SchemaVersion         SchemaVersion              `json:"schemaVersion"`
	AgentID               model.AgentID              `json:"agentId"`
	Features              AgentFeatureClaims         `json:"features"`
	ImplementationRouting ImplementationRoutingFacts `json:"implementationRouting"`
	Contracts             ContractClaims             `json:"contracts"`
}

type AgentFeatureClaims struct {
	OutputStyles  bool `json:"outputStyles"`
	SlashCommands bool `json:"slashCommands"`
	FileSubAgents bool `json:"fileSubAgents"`
	Skills        bool `json:"skills"`
	SystemPrompt  bool `json:"systemPrompt"`
	MCP           bool `json:"mcp"`
	Workflows     bool `json:"workflows"`
}

type ImplementationRoutingFacts struct {
	DirectInline    DirectInlineFacts    `json:"directInline"`
	DelegatedDirect DelegatedDirectFacts `json:"delegatedDirect"`
	SDD             SDDProposalFacts     `json:"sdd"`
}

type DirectInlineFacts struct {
	MinUnderstandingFiles                    uint8  `json:"minUnderstandingFiles,omitempty"` // retired, canonical 0
	MaxUnderstandingFiles                    uint8  `json:"maxUnderstandingFiles,omitempty"` // retired, canonical 0
	MaxEvidenceBatches                       uint8  `json:"maxEvidenceBatches"`
	MaxEvidenceCalls                         uint8  `json:"maxEvidenceCalls"`
	ApproxEvidenceTokens                     uint32 `json:"approxEvidenceTokens"`
	EvidenceMustUseBoundedRanges             bool   `json:"evidenceMustUseBoundedRanges"`
	MaxMechanicalWriteFiles                  uint8  `json:"maxMechanicalWriteFiles"`
	MechanicalWriteMustBeAlreadyUnderstood   bool   `json:"mechanicalWriteMustBeAlreadyUnderstood"`
	MechanicalWriteMustNotRequireResearch    bool   `json:"mechanicalWriteMustNotRequireResearch"`
	MechanicalWriteMustNotHaveOpenDesignWork bool   `json:"mechanicalWriteMustNotHaveOpenDesignWork"`
}

type DelegatedDirectFacts struct {
	MappingMinUnderstandingFiles   uint8  `json:"mappingMinUnderstandingFiles,omitempty"` // retired, canonical 0
	ApproxSequentialLookupLimit    uint8  `json:"approxSequentialLookupLimit"`
	DelegateWhenLongSessionMapping bool   `json:"delegateWhenLongSessionMapping"`
	ApproxHandoffTokens            uint32 `json:"approxHandoffTokens"`
	MaxParentSpotChecks            uint8  `json:"maxParentSpotChecks"`
	ApproxParentContextTokens      uint32 `json:"approxParentContextTokens"`
	ContextBackstopIsAdvisory      bool   `json:"contextBackstopIsAdvisory"`
	WriterMinNonTrivialFiles       uint8  `json:"writerMinNonTrivialFiles"`
	DelegateWhenReadPreparesWrite  bool   `json:"delegateWhenReadPreparesWrite"`
	DelegateWhenBroadResearch      bool   `json:"delegateWhenBroadResearch"`
}

type SDDProposalFacts struct {
	ProposeWhenSubstantialOrAmbiguous     bool               `json:"proposeWhenSubstantialOrAmbiguous"`
	DurableArtifactsMustReduceUncertainty bool               `json:"durableArtifactsMustReduceUncertainty"`
	SelectionPolicy                       SDDSelectionPolicy `json:"selectionPolicy"`
}

type ContractClaims struct {
	WorkRoutingV1             ContractClaim `json:"workRoutingV1"`
	ReviewTransportV1         ContractClaim `json:"reviewTransportV1"`
	ImmutableReviewExecutorV1 ContractClaim `json:"immutableReviewExecutorV1"`
}

type ContractClaim struct {
	ID       ContractID       `json:"id"`
	Exposure ContractExposure `json:"exposure"`
}

func ForAgent(agent model.AgentID) (AgentCapabilityManifest, error)
func MustForAgent(agent model.AgentID) AgentCapabilityManifest
func CanonicalImplementationRouting() ImplementationRoutingFacts

// Value receivers.
func (m AgentCapabilityManifest) Validate() error
func (m AgentCapabilityManifest) Advertises(contract ContractID) bool
func (m AgentCapabilityManifest) CanonicalJSON() ([]byte, error)
func (m AgentCapabilityManifest) Digest() (string, error)
func (m AgentCapabilityManifest) RoutingDigest() (string, error)
```

Exported identifiers: 28 (12 types, 7 constants, 1 variable, 3 functions,
5 methods), plus 43 exported struct fields.

### Unexported identifiers the package's own tests use

None. The existing internal test (`manifest_test.go`, `package
capabilitymanifest`) uses only exported names. Test files declare only
`Test*` functions.

## 3. Behavior

### 3.1 `ForAgent(agent)` — the canonical manifest

For `"claude-code"` (exact, case-sensitive match) returns, with a nil error:

| Field | Value |
|---|---|
| `SchemaVersion` | `lsh.agent-capability-manifest/v1` |
| `AgentID` | `claude-code` |
| `Features.OutputStyles` | true |
| `Features.SlashCommands` | true |
| `Features.FileSubAgents` | true |
| `Features.Skills` | true |
| `Features.SystemPrompt` | true |
| `Features.MCP` | true |
| `Features.Workflows` | false |
| `ImplementationRouting` | the value of `CanonicalImplementationRouting()` (3.2) |
| `Contracts.WorkRoutingV1` | id `lsh.work-routing/v1`, exposure `dormant` |
| `Contracts.ReviewTransportV1` | id `lsh.review-transport/v1`, exposure `advertised` |
| `Contracts.ImmutableReviewExecutorV1` | id `lsh.immutable-review-executor/v1`, exposure `advertised` |

For every other identifier (empty, `Claude-Code`, `claude-code ` with a
trailing space, `cursor`, `opencode`, …) returns the zero manifest and an
error with the text `unsupported agent capability manifest: "<agent>"`
(`<agent>` quoted as Go's `%q` does), wrapping `ErrUnsupportedAgent`.

Rules any future agent must follow: work routing is `dormant` for every
agent; review transport and immutable review executor are `dormant` unless
the agent is explicitly listed as `advertised` (today: Claude Code only); an
unknown agent never yields a claim.

Each call returns an independent value; mutating a returned manifest never
changes later results.

`MustForAgent(agent)` returns the same manifest, and panics with the
`ForAgent` error value (an `error`, matching `ErrUnsupportedAgent`) when the
agent is unsupported.

### 3.2 `CanonicalImplementationRouting()`

Returns the routing facts shared by every agent:

| Field | Value |
|---|---|
| `DirectInline.MinUnderstandingFiles` | 0 |
| `DirectInline.MaxUnderstandingFiles` | 0 |
| `DirectInline.MaxEvidenceBatches` | 1 |
| `DirectInline.MaxEvidenceCalls` | 3 |
| `DirectInline.ApproxEvidenceTokens` | 10000 |
| `DirectInline.EvidenceMustUseBoundedRanges` | true |
| `DirectInline.MaxMechanicalWriteFiles` | 1 |
| `DirectInline.MechanicalWriteMustBeAlreadyUnderstood` | true |
| `DirectInline.MechanicalWriteMustNotRequireResearch` | true |
| `DirectInline.MechanicalWriteMustNotHaveOpenDesignWork` | true |
| `DelegatedDirect.MappingMinUnderstandingFiles` | 0 |
| `DelegatedDirect.ApproxSequentialLookupLimit` | 3 |
| `DelegatedDirect.DelegateWhenLongSessionMapping` | true |
| `DelegatedDirect.ApproxHandoffTokens` | 2000 |
| `DelegatedDirect.MaxParentSpotChecks` | 1 |
| `DelegatedDirect.ApproxParentContextTokens` | 150000 |
| `DelegatedDirect.ContextBackstopIsAdvisory` | true |
| `DelegatedDirect.WriterMinNonTrivialFiles` | 2 |
| `DelegatedDirect.DelegateWhenReadPreparesWrite` | true |
| `DelegatedDirect.DelegateWhenBroadResearch` | true |
| `SDD.ProposeWhenSubstantialOrAmbiguous` | true |
| `SDD.DurableArtifactsMustReduceUncertainty` | true |
| `SDD.SelectionPolicy` | `explicit_request_or_accepted_proposal` |

A fresh value on every call.

### 3.3 `Validate()`

Looks up the canonical manifest for the receiver's `AgentID` and compares
the whole receiver to it with `==`.

| Receiver | Result |
|---|---|
| equal to `ForAgent(m.AgentID)` | nil |
| `AgentID` unsupported (including the zero manifest) | the `ForAgent` error: `unsupported agent capability manifest: "<id>"`, matching `ErrUnsupportedAgent` |
| supported `AgentID`, any other field different in any way (schema version, a feature, any routing number or flag in either direction, a retired counter non-zero, the selection policy, a contract id or exposure) | error with the text `agent capability manifest for "<id>" is not canonical`; it matches no sentinel |

There is no notion of "stricter is fine": lowering a limit is rejected like
raising it.

### 3.4 `Advertises(contract)`

Answers from the **receiver's own** contract claims, without validating the
manifest:

| `contract` | True when |
|---|---|
| `lsh.work-routing/v1` | `Contracts.WorkRoutingV1.ID` equals it and that claim's exposure is `advertised` |
| `lsh.review-transport/v1` | same for `Contracts.ReviewTransportV1` |
| `lsh.immutable-review-executor/v1` | same for `Contracts.ImmutableReviewExecutorV1` |
| anything else (empty, unknown, different capitalization) | never |

Comparisons are exact. For the canonical Claude Code manifest: work routing
false, review transport true, immutable review executor true. A zero manifest
advertises nothing. A slot whose identifier was replaced by another
contract's identifier stops answering for its own contract.

### 3.5 `CanonicalJSON()`, `Digest()`, `RoutingDigest()`

All three first call `Validate()` and return its error unchanged, with a nil
slice or empty string, when the manifest is not canonical.

- `CanonicalJSON()`: the compact encoding `encoding/json`'s `Marshal`
  produces for the struct: members in field declaration order, no
  whitespace, no trailing newline, the three retired counters omitted
  because they are zero. Exact bytes in 4.1. A marshal failure (unreachable)
  would be `marshal agent capability manifest: <cause>`.
- `Digest()`: `"sha256:"` followed by the lowercase hexadecimal SHA-256 of
  the concatenation: the ASCII bytes `lsh.agent-capability-manifest/v1`, one
  zero byte, the `CanonicalJSON()` bytes.
- `RoutingDigest()`: same construction with the domain text
  `lsh.implementation-routing/v1` and, as payload, the compact JSON encoding
  of the `ImplementationRouting` field alone (4.2). Marshal failure
  (unreachable): `marshal implementation routing facts: <cause>`.

Pinned values:

| Value | Digest |
|---|---|
| `Digest()` for `claude-code` | `sha256:71c4596e57307a07a1529fd88822d82b11318f01b1aa35b7cbb512f823fb8b84` |
| `RoutingDigest()` (same for every agent) | `sha256:9c0d2d7303b3335fbb26ad2f59e2288f442f4abe38ff1a46344343e14e0ad0a3` |

Decoding `CanonicalJSON()` back into an `AgentCapabilityManifest` yields a
value equal to the original.

### 3.6 Determinism

Everything is deterministic and safe for concurrent use; existing tests call
all functions from parallel subtests.

## 4. Data formats

### 4.1 Canonical manifest JSON

`CanonicalJSON()` for `claude-code`, 1244 bytes on one line, no trailing
newline (wrapped here for reading; there is no whitespace in the real
output):

```json
{"schemaVersion":"lsh.agent-capability-manifest/v1","agentId":"claude-code",
"features":{"outputStyles":true,"slashCommands":true,"fileSubAgents":true,"skills":true,"systemPrompt":true,"mcp":true,"workflows":false},
"implementationRouting":{
"directInline":{"maxEvidenceBatches":1,"maxEvidenceCalls":3,"approxEvidenceTokens":10000,"evidenceMustUseBoundedRanges":true,"maxMechanicalWriteFiles":1,"mechanicalWriteMustBeAlreadyUnderstood":true,"mechanicalWriteMustNotRequireResearch":true,"mechanicalWriteMustNotHaveOpenDesignWork":true},
"delegatedDirect":{"approxSequentialLookupLimit":3,"delegateWhenLongSessionMapping":true,"approxHandoffTokens":2000,"maxParentSpotChecks":1,"approxParentContextTokens":150000,"contextBackstopIsAdvisory":true,"writerMinNonTrivialFiles":2,"delegateWhenReadPreparesWrite":true,"delegateWhenBroadResearch":true},
"sdd":{"proposeWhenSubstantialOrAmbiguous":true,"durableArtifactsMustReduceUncertainty":true,"selectionPolicy":"explicit_request_or_accepted_proposal"}},
"contracts":{"workRoutingV1":{"id":"lsh.work-routing/v1","exposure":"dormant"},
"reviewTransportV1":{"id":"lsh.review-transport/v1","exposure":"advertised"},
"immutableReviewExecutorV1":{"id":"lsh.immutable-review-executor/v1","exposure":"advertised"}}}
```

The exact unwrapped bytes are in
`TestContractCanonicalJSONExactBytes` and in the golden file.

### 4.2 Routing JSON

The payload of `RoutingDigest()` is the value of the `implementationRouting`
member above, serialized alone (754 bytes, starting `{"directInline":{` and
ending `}}`).

### 4.3 Retired members

`minUnderstandingFiles`, `maxUnderstandingFiles` (in `directInline`) and
`mappingMinUnderstandingFiles` (in `delegatedDirect`) are still decoded when
present and still serialized when non-zero, but a manifest carrying a
non-zero value is never canonical. They never appear in canonical output.

## 5. Test inventory and file placement

Existing internal tests (`manifest_test.go`, `package capabilitymanifest`,
imports `internal/catalog`):
`TestCanonicalImplementationRoutingBoundaries`,
`TestManifestRejectsWeakenedRoutingFacts` (23 routing mutations),
`TestEveryManifestKeepsWorkRoutingDormantAndHashesCanonically`,
`TestEveryManifestDigestStaysByteStable`,
`TestReviewTransportAdvertisementIsClosedCatalogSet` (calls `MustForAgent`
for every `catalog.AllAgents()` entry: every catalog agent must have a
manifest), `TestForAgentRejectsUnknownAgent`.

Added characterization tests (`package capabilitymanifest_test`,
`manifest_contract_test.go`): 12 test functions, 49 passing cases.

- `TestManifestMatrixGolden` →
  `testdata/capabilitymanifest_matrix.golden` (flag
  `-update-capabilitymanifest-golden`): 7 blocks — for each catalog agent
  every leaf field with its Go type and JSON tag in declaration order, the
  answer for 6 contract identifiers, the canonical JSON (compact and
  indented), both digests and the routing JSON; then 6 unsupported
  identifiers with their error text.
- `TestContractConstantValues`, `TestContractForAgentErrorText`,
  `TestContractMustForAgentPanicsWithTheForAgentError`,
  `TestContractForAgentReturnsIndependentEqualValues`,
  `TestContractEveryNonCanonicalFieldIsRejected` (walks all 37 leaf fields
  other than `AgentID`, perturbs each, and requires `Validate`,
  `CanonicalJSON`, `Digest` and `RoutingDigest` to fail with the exact
  text), `TestContractValidateWithUnsupportedAgentID`,
  `TestContractAdvertisesReadsTheReceiverNotTheCanonicalTable`,
  `TestContractDigestConstruction` (recomputes both digests from the
  serialized bytes), `TestContractCanonicalJSONExactBytes`,
  `TestContractLegacyJSONKeysStillDecode`,
  `TestContractEveryCatalogAgentHasAManifest`.

File placement constraints:

- `.deadcode-baseline.txt` has no entry for this package; add no function
  unreachable from `cmd/lsh`.
- No test or script names a source file of this package. The current single
  production file is `manifest.go`.
- Other packages pin the digests indirectly (the agents registry test
  compares routing digests; review and guidance tests rely on the
  advertised contracts).

### Untestable today

- The two marshal-failure messages: these types cannot fail to serialize.
- The "explicitly dormant unless listed" rule for a second agent: only one
  agent exists, so the dormant branch for review transport and immutable
  executor is not reachable through the public API.

## 6. Improvement notes

Goals, not instructions.

1. **The canonical form is "whatever `encoding/json` emits for this struct
   layout".** Field order and tags are an implicit wire format. Goal: a
   canonical form defined independently of struct layout, so a harmless
   refactor cannot change a digest.
2. **Three retired counters remain as fields** only so old values fail
   validation. Goal: remove them once nothing can produce such a value.
3. **`Advertises` trusts a non-canonical receiver.** Goal: either validate
   first or make manifests impossible to construct outside the package.
4. **`Validate` gives one undifferentiated "not canonical" message.** Goal:
   name the first differing field.
5. **Per-agent tables with one row.** Goal: simplify to the single supported
   agent while keeping the fail-closed default for unknown identifiers.
6. **`ContractClaim.ID` is redundant** with the slot that holds it. Goal: one
   source of truth per contract.

### Hazards to pin as they are

1. **Both digests** (3.5). They are compared across packages and may be
   recorded outside this repository; any change to a field name, order, tag,
   type or canonical value changes them.
2. **Exact canonical JSON bytes** (4.1), including member order and the
   omission of the retired counters.
3. **Every canonical value in 3.1 and 3.2.** These numbers mirror the
   installed orchestrator guidance; other tests check parity.
4. **Work routing stays dormant; review transport and immutable review
   executor are advertised for Claude Code only; unknown agents fail
   closed.** Review admission depends on these answers.
5. **`Validate` is whole-value equality** and rejects changes in either
   direction.
6. **Error texts** of 3.1 and 3.3 and the `ErrUnsupportedAgent` sentinel.
7. **Comparability** of every type (callers use `==`).
8. **The digest construction**: domain text, one zero byte, payload,
   `sha256:` prefix, lowercase hex.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/agents/capabilitymanifest/manifest_test.go` | deleted; covered by `internal/agents/capabilitymanifest/manifest_contract_test.go` |

It also names 6 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestCanonicalImplementationRoutingBoundaries`, `TestEveryManifestDigestStaysByteStable`, `TestEveryManifestKeepsWorkRoutingDormantAndHashesCanonically`, `TestForAgentRejectsUnknownAgent`, `TestManifestRejectsWeakenedRoutingFacts`, `TestReviewTransportAdvertisementIsClosedCatalogSet`.
