# Schemas v3: owner-authored review-integration schemas

This spec covers the "own v3 schemas" unit of the clean-room rewrite on `feat/own-license-rewrite`. The owner
decided that the JSON Schemas are "rewritten as our own v3". The spec takes stock of every JSON Schema document and
schema-version identifier in the repository, says which ones are inherited, proposes the v3 design and its
compatibility policy, and splits the work into writer units.

**Snapshot.** Branch `feat/own-license-rewrite` at `7db2f6c48`. Commands below were run from the repository root.

## 1. Findings in one paragraph

Every file under `contracts/` is inherited upstream text. All 44 schemas and 11 fixtures match the ignored upstream
reference copy (`.references/gentle-ai/contracts/review-integration`) once the names are mechanically swapped
(`gentle-ai.dev` to `lsh.dev`, `gentle-ai` to `lsh`). 47 of the 55 files differ in nothing else, and the other eight
(`status-v8`, `status-v9`, `consent-v3` and five fixtures) differ by 2 to 65 lines. `contracts/review-provider-contract/CONTRACT_SEMVER` (`1.7.0`) is the upstream mirror
version. The three Go-held result schemas (`internal/reviewerprovider/schemas.go`) and the Go copy of the dry-run
schema (`internal/cli/review_schema.go`) are inherited text too. The **runtime never validates against any of these
documents**: `github.com/santhosh-tekuri/jsonschema/v6` is imported only by tests. Production code embeds one file
(`intended-untracked-selection.schema.json`) and holds four schema documents as Go strings. All of them are served by
`lsh review schema`, and three are placed in reviewer prompts. The `$id` URLs show up at runtime only as the
reviewer, refuter and validator ids, in the capabilities `schemas` list and in STATUS next-transition
`input.schema`. **Persisted data never stores a contract `$id` or a schema document.** It stores *wire identifiers*
(`"schema": "lsh.review-…/vN"`), and several of those are also SHA-256 domain separators. Those identifiers are
Go-defined, short, and outside this unit (see §4).

## 2. Inventory

### 2.1 Published contract documents (`contracts/review-integration/`)

Namespace today: `$id` = `https://lsh.dev/contracts/review-integration/<v1|v2>/schemas/<file>`. The `lsh.dev` domain
is not known to belong to the owner. Columns: **Live** = the wire version the binary emits today. **Pins** = tests
that hard-code SHA-256 of the file bytes (`internal/cli/compat_contract_pins_test.go`, K6) or assert its structure.
**Persisted** = the instance format is written to disk. **Peer** = the format crosses a process boundary to a
consumer lsh does not compile.

| Schema file | Wire `schema` const | Live | Consumers (non-test) | Persisted | Peer | Pins |
|---|---|---|---|---|---|---|
| v1 `admitted-result` | `lsh.review-admitted-result/v1` | no | none | no | no | V1 pin, strict-and-bound |
| v1 `artifact-subject` | `lsh.review-artifact-subject/v1` | no | none | no | no | V1 pin, strict |
| v1 `authority-repair-assessment` | `lsh.review-authority-repair-assessment/v1` | yes | `$id` const `reviewtransaction.AuthorityRepairAssessmentSchemaID` (test-only use) | in repair flow output | agent | strict |
| v1 `capabilities-v1.4` | `…capabilities/v1.4` | no (base of v2.x via `$ref`) | none | no | no | V1 pin |
| v1 `correction-plan-request` | `lsh.review-correction-plan-request/v1` | yes | `$id` const `reviewtransaction.CorrectionPlanRequestSchemaID` | no | agent | strict |
| v1 `failure` | `…failure/v1` | no (base of v2 failure) | none | no | no | |
| v1 `operation` | `…operation/v1` | no (base of v2 operation) | none | no | no | |
| v1 `projection` | `lsh.review-integration.projection/v1` | yes | `ReviewIntegrationProjectionSchemaID` | no | agent | |
| v1 `repair` | `…repair/v1` | no (base of v2 repair) | none | no | no | strict |
| v1 `result-artifact-v2` | `lsh.review-result-artifact/v2` | yes | `reviewResultArtifactSchema` (wire id) | no | agent | strict, structure |
| v1 `start-v2` | `…start/v2` | no | none | no | no | V1 pin, structure |
| v1 `status-v2` | `…status/v2` | no (base of v3–v9 via `$ref`) | none | no | no | V1 pin, structure |
| v1 `targeted-validation-request` | `lsh.review-targeted-validation-request/v1` | yes | `TargetedValidationRequestSchemaID` | yes (frozen request in the review store) | validator subagent | |
| v1 `transition-execution` | (no `schema` property) | no | none | no | no | V1 pin, structure |
| v2 `admitted-result` | `lsh.review-admitted-result/v2` | yes | wire id `AdmittedReviewerResultSchema` | **yes** (stored lens envelopes) | no | |
| v2 `artifact-subject` | `lsh.review-artifact-subject/v2` | yes | wire id `ArtifactSubjectSchema` | yes (inside records) | agent | |
| v2 `assess` | `lsh.review-assessment/v1` | yes | `ReviewAssessmentSchemaID` | no | agent, `lsh-verification` skill | |
| v2 `capabilities` … `-v2.5` (6 files) | `…capabilities/v2` … `/v2.5` | no | `$id` consts `…SchemaIDV2`, `IDV21`–`IDV25` | no | no | V20/V21/V23/V24/V25 pins |
| v2 `capabilities-v2.6` | `…capabilities/v2.6` | yes | `ReviewIntegrationCapabilitiesSchemaIDV26` | no | agent, `scripts/test-review-capabilities.sh` | |
| v2 `capture-result-dry-run` | `lsh.review-capture-result-dry-run/v1` | yes | duplicated as Go const in `review_schema.go`, served | no | agent | |
| v2 `consent` / `consent-v3` | `…consent/v2` / `/v3` | v3 only | `ReviewIntegrationConsentSchemaIDV2/V3` | consent stale marker only (own id) | agent, `review-ledger-contract.md` | V20 / V21 pins |
| v2 `failure` | `…failure/v2` | yes | `ReviewIntegrationFailureSchemaIDV2` | no | agent | |
| v2 `gate-result` | `lsh.review-gate-result/v1` | yes | `internal/app` test | no | git hooks via `lsh review validate` | conformance pin |
| v2 `intended-untracked-selection` | `lsh.review-intended-untracked-selection/v1` | yes | **go:embed** `contracts/review-integration/v2/schemas/embedded.go` (package `reviewschemas`), served | no | agent | V24 pin |
| v2 `last-event-closure` | `lsh.review-last-event-closure/v1` | yes | none | no | agent | conformance pin |
| v2 `operation` | `…operation/v2` | yes | `ReviewIntegrationOperationSchemaIDV2` | no | agent | |
| v2 `repair` | `…repair/v2` | yes | `ReviewIntegrationRepairSchemaIDV2` | no | agent | |
| v2 `review-acknowledged` | `lsh.review-acknowledged/v1` | yes | none | no | agent, `review-ledger-contract.md` | |
| v2 `start` / `start-v4` | `…start/v3` / `/v4` | v4 only | `…StartSchemaIDV3/V4` | no | agent | V25 / V23 pins |
| v2 `status`, `status-v4` | `…status/v3`, `/v4` | no | `$id` consts | no | no | V20 pin |
| v2 `status-v5` … `status-v8` | `…status/v5` … `/v8` | advertised in capabilities, never emitted | `$id` consts | no | agent (advertised) | V25/V24/V7 pins |
| v2 `status-v9` | `…status/v9` | yes (the only STATUS emitted) | `ReviewIntegrationStatusSchemaIDV9` | no | agent | |
| v2 `transition-binding`, `transition-execution` | (fragments) | yes | none | no | agent | conformance pin |
| v2 fixtures (11 files) | | | tests only | no | no | V20–V25 pins |
| `review-provider-contract/CONTRACT_SEMVER` | `1.7.0` | | roadmap docs only | no | no | |

`$ref` graph: the v2 schemas inherit by `$ref` from v1 (`status-v9` → `v8` → `v7` → `v6` → `v5` → v1 `status-v2`;
`capabilities-v2.6` → `v2.3` → v1 `capabilities-v1.4`; v2 `failure`/`operation`/`repair` → v1 bases). That is why the
"historical" v1 files cannot be deleted on their own today.

### 2.2 Go-held schema documents

| Constant | `$id` | Served by `lsh review schema` | In prompts | Pins |
|---|---|---|---|---|
| `reviewerprovider.LensResultSchema` (= `reviewtransaction.ReviewerResultSchema`) | `https://lsh.dev/schema/review/reviewer/v1` | `reviewer` | lens context section `LSH_REVIEW_RESULT_SCHEMA` | SHA-256 in `reviewerprovider_contract_test.go` |
| `reviewerprovider.RefuterResultSchema` | `https://lsh.dev/schema/review/refuter/v1` | `refuter` | refuter prompt (`review_provider_roles.go`, "Output schema:") | same |
| `reviewerprovider.TargetedValidatorResultSchema` | `https://lsh.dev/schema/review/validator/v1` | `validator` | validator prompt | same |
| `reviewResultDryRunResponseSchema` (`internal/cli/review_schema.go`) | same `$id` as the v2 file | `capture-result-dry-run` | no | |

The three result-schema `$id`s are also wire values: they appear in capabilities `schemas` and as
`ReviewTransitionInput.Schema` in STATUS next-transition (`review_next_transition.go:810, 910, 921`;
`review_status_contract.go:1337-1338`).

### 2.3 Wire identifiers (not JSON Schema documents)

137 distinct `lsh…/vN` strings live in Go (`grep -rhoE '"lsh[a-z.-]*[a-z]/v[0-9.]+"' --include='*.go'`). They are
the `schema` field values of CLI outputs and of persisted records. The ones that matter for compatibility:

| Identifier | Where | Persisted at | Read check |
|---|---|---|---|
| `lsh.review-state-record/v2`, `lsh.review-state/v2` | `reviewtransaction/compact_store.go`, `compact.go` | `<git-common-dir>/lsh/` review store | strict equality, `compact_store.go:420, 642`; `lsh.review-state/v2` is also a digest domain (`:298`, `compact.go:532`), read by `bench/store_record.go:27` |
| `lsh.review-snapshot/v1`–`v4`, `lsh.paths/v1` | `snapshot.go`, `compact_store.go:612-614` | digests inside records | digest domains |
| `lsh.review-store-lock/v1`, `lsh.review-ledger/v1`, `lsh.review-receipt/v1`, `lsh.review-admitted-result/v2`, `lsh.review-rejected-result/v1`, authorizations, reclaim, recovery | `reviewtransaction/*`, `internal/cli/review_rejected_result.go` | review store | strict equality |
| `lsh.facade-<domain>/v1` | validator evidence digests | digest domains | `TestTargetedValidatorDigestContinuity` |
| `lsh.review-repository-context/v2` | `repository_locator.go` | `~/.lsh/review-contexts/v1/<handle>.json` | strict |
| `lsh.managed-assets/v1` | `internal/state/manifest.go` | `~/.lsh/state.json` | strict |
| `lsh.review-mode/v1`, `lsh.review-mode-override/v1`, `lsh.orchestrator-mode/v1`, `lsh.review-session-permission/v1` | cli / reviewtransaction | mode files | strict |
| `lsh.review-integration/v2` (contract) | `ReviewIntegrationContractV2` | no | `--contract` flag; installed skill `_shared/review-ledger-contract.md`; `scripts/test-review-capabilities.sh`; tests use `…/v3` as the **refused** future major |
| `lsh-bench.results/v1`, `lsh-bench.comparison/v1` | `bench/` | committed `bench/results.json` | owner-written |

The upstream names were already swapped out of these identifiers. They are short functional names, not prose. Whether
that is enough for the relicense is an OWNER DECISION (§4, D4). This spec keeps them.

## 3. Proposed v3 design

### 3.1 What "v3" means

v3 is a **new, owner-authored set of JSON Schema documents** in `contracts/review-integration/v3/schemas/`. It replaces
the inherited v1 and v2 trees. It describes the documents the binary emits and accepts *today*. The version number
belongs to the document set, not to the wire contract: the wire contract stays `lsh.review-integration/v2`, and every
`schema` const stays byte-identical (`lsh.review-integration.status/v9`, `…capabilities/v2.6`, and so on). The name
can collide with the refused future major `lsh.review-integration/v3`, which three tests use. Every v3 document
therefore has a `description` saying "schema set v3 for wire contract lsh.review-integration/v2". The tests keep
refusing `--contract lsh.review-integration/v3`.

### 3.2 Namespace (OWNER DECISION D1)

`$id` = `<base>/review/v3/<name>.schema.json`. The base must be hierarchical, so that relative `$ref`s between v3
files resolve. That rules out `urn:` and `tag:` bases: jsonschema/v6 cannot resolve `status.schema.json` against a URN.

- **Recommended:** `https://leash.invalid/schemas` (RFC 2606 reserves `.invalid`, so it can never point at someone
  else's domain, and `$id` does not need to resolve; tests add every file by `$id`).
- Alternative: a base under a domain or GitHub Pages site the owner controls, if the schemas are ever going to be
  fetched.
- Not acceptable: `lsh.dev` (ownership unknown) or any `gentle` name.

The same base applies to the three result schemas: `<base>/review/v3/reviewer-result.schema.json`, `refuter-result…`,
`validator-result…`. The module path (`github.com/gentleman-programming/gentle-ai/v5`, imported by
`review_schema.go`) is upstream too. Renaming it is a separate OWNER DECISION, outside this unit.

### 3.3 The v3 document set (live shapes only)

| v3 file | Validates wire `schema` | Replaces |
|---|---|---|
| `common.schema.json` | (shared `$defs` only: `sha256`, `lineage_id`, `lens`, `lens_order`, `repo_path`, `location`, `proof_ref`, `risk_reason`, `gate`, `projection_kind`) | the duplicated `$defs` scattered through v1/v2 |
| `failure.schema.json` | `lsh.review-integration.failure/v2` | v1+v2 failure |
| `operation.schema.json` | `lsh.review-integration.operation/v2` | v1+v2 operation |
| `gate-result.schema.json` | `lsh.review-gate-result/v1` | v2 gate-result |
| `projection.schema.json` | `lsh.review-integration.projection/v1` | v1 projection |
| `repair.schema.json` | `lsh.review-integration.repair/v2` | v1+v2 repair |
| `authority-repair-assessment.schema.json` | `lsh.review-authority-repair-assessment/v1` | v1 |
| `artifact-subject.schema.json` | `lsh.review-artifact-subject/v2` | v1+v2 |
| `admitted-result.schema.json` | `lsh.review-admitted-result/v2` | v1+v2 |
| `result-artifact.schema.json` | `lsh.review-result-artifact/v2` | v1 `result-artifact-v2` |
| `review-acknowledged.schema.json` | `lsh.review-acknowledged/v1` | v2 |
| `transition.schema.json` | binding + execution fragments (`$defs` named `binding`, `start_status_execution`, `last_event_status_execution`, `approved_acknowledgement_execution`, and the rest) | v1+v2 transition-execution, transition-binding |
| `last-event-closure.schema.json` | `lsh.review-last-event-closure/v1` | v2 |
| `start.schema.json` | `lsh.review-integration.start/v4` | v1 start-v2, v2 start, start-v4 |
| `targeted-validation-request.schema.json` | `lsh.review-targeted-validation-request/v1` | v1 |
| `correction-plan-request.schema.json` | `lsh.review-correction-plan-request/v1` | v1 |
| `status.schema.json` | `lsh.review-integration.status/v9` (one flat document, no version stack) | v1 status-v2, v2 status … status-v9 |
| `intended-untracked-selection.schema.json` | `lsh.review-intended-untracked-selection/v1` | v2 (self-contained, see below) |
| `capabilities.schema.json` | `lsh.review-integration.capabilities/v2.6` | v1 capabilities-v1.4, v2 capabilities … v2.6 |
| `consent.schema.json` | `lsh.review-integration.consent/v3` | v2 consent, consent-v3 |
| `assess.schema.json` | `lsh.review-assessment/v1` | v2 |
| `capture-result-dry-run.schema.json` | `lsh.review-capture-result-dry-run/v1` | v2 file and the Go duplicate |
| `reviewer-result.schema.json`, `refuter-result.schema.json`, `validator-result.schema.json` | (provider output, no `schema` const) | the Go-held strings in `reviewerprovider/schemas.go` |

That makes 25 documents in place of 44 schemas plus 4 Go strings.

### 3.4 What stays identical (behavior to preserve)

- **Acceptance.** Each v3 document accepts exactly the instances that the live inherited document accepts, and rejects
  exactly the ones it rejects (§3.6 proves it). That means the same property names, `required` sets,
  `additionalProperties: false` at every object level that has it today, enum values, `const` values, regex patterns
  (the `sha256:` + 64-hex form, the `^[a-z0-9]+(?:-[a-z0-9]+)*$` lineage form, the `path:line[-end]` location form, the
  placeholder-rejecting `proof_refs`/`evidence` pattern), numeric bounds, and `if`/`then` conditionals.
- **Header.** Draft `https://json-schema.org/draft/2020-12/schema`, an own `$id`, and a root
  `additionalProperties: false` wherever one exists today. K6 `TestReviewProviderArtifactSchemasAreStrictAndBound`
  enforces this rule and is retargeted to v3.
- **Served names and messages.** `lsh review schema` accepts the same five names (`capture-result-dry-run`,
  `intended-untracked-selection`, `refuter`, `reviewer`, `validator`) and keeps these exact errors and usage text:
  `review schema requires exactly one of: %s`, `unknown review schema %q; accepted names are: %s`, and
  `Usage: lsh review schema <name>\n\nEmit one input schema, with a working example where the schema carries one.\n\nAccepted names: %s\n`.
- **Examples.** The served schemas keep a working `examples` entry wherever one exists today. The usage text promises
  one.
- **Go types and wire output.** No change to any Go type, `json` tag, emitted `schema` value, or the capabilities
  `schemas` list contents. The one exception is the three result-schema `$id` values (D3).

### 3.5 What may change

- Author-chosen document structure: flat documents instead of version stacks, a shared `common.schema.json`, and new
  `$defs` names, `title`s and `description`s, all in the owner's own wording. In the three result schemas and the
  served dry-run schema, the `description` strings are reviewer-facing prompt text. Rewrite them with the same
  meaning: they tell the model what each field asserts.
- Served documents (`reviewer`, `refuter`, `validator`, `capture-result-dry-run`, `intended-untracked-selection`) must
  be **self-contained**, with no `$ref` outside the document. Today the served `intended-untracked-selection` points at
  `status-v5.schema.json#/$defs/sha256`, which a standalone consumer cannot resolve. Inline it. This fixes a defect and
  does not change acceptance.
- One source per document: `lsh review schema` serves the embedded v3 files. The Go duplicate of the dry-run schema
  goes away. The Go-held result-schema constants stay untyped string constants (`reviewerprovider.md` §1 requires
  that), but their values come from the v3 files: an `//go:embed` string var cannot be a constant. So either a test
  keeps the constant byte-equal to the v3 file, or the constants hold the text and the v3 file is generated from them.
  Unit sch7 chooses the first option: the constant is the source, and the v3 `*-result.schema.json` file is a
  byte-equal copy that a test checks.

### 3.6 Clean-room procedure and the equivalence oracle

Writers do not open the inherited v1/v2 JSON (or the reference copy) while they write v3. They work from:

1. The Go types and validators that consume or emit each format, already rewritten or specified in
   `docs/specs/go/cli-r*.md` and `reviewtransaction-t*.md`.
2. The existing specs of the tests that assert schema structure (`tests-k6.md` "strict and bound", `tests-k2.md`
   transition schema drift).
3. A **black-box oracle**: a test compiles the old documents by `$id` and reports only accept or reject for an instance
   (`schema.Validate` error or nil), never their text.

Each family unit adds a conformance corpus under `contracts/review-integration/v3/conformance/<v3-name>/accept/*.json`
and `…/reject/*.json`. Valid instances come from live command output, captured through the existing e2e helpers
(`reviewEnabledHome`, `explicitFrozenReviewingStatus`, and the rest), or are hand-built from the Go types. Reject
instances are single mutations of a valid one. Every schema needs at least one mutation of each kind that applies:
a missing required property, a wrong `const`, an extra property at each closed level, an enum outside the set, a
pattern violation, a bound violation, and a violated `if`/`then` branch. While v1/v2 still exist, the equivalence test
asserts that for every corpus instance the old live document and the v3 document give the same verdict, and that the
verdict matches the folder. After sch9 deletes v1/v2, only the folder check remains.

### 3.7 Compatibility policy (OWNER DECISION D2)

| Option | What changes | Persisted data on users' machines | Peers | Trade-off |
|---|---|---|---|---|
| **A. Document-only v3 (recommended)** | Schema documents, `$id`s, the served schema text, prompt schema text | Nothing changes. The documents are never read from disk at runtime, and no record stores a contract `$id` or a document. Existing review stores, `~/.lsh/state.json` and review contexts keep loading under the unchanged strict-equality checks. | Wire contract and `schema` values are unchanged. Installed skills need no edit. Reviewer subagents get reworded but equivalent schemas. | Smallest risk. The wire names keep their inherited version numbers (`status/v9`, `capabilities/v2.6`). |
| B. Wire bump to `lsh.review-integration/v3` | A plus the contract name, the capabilities protocol major (3.0), and every emitted `…integration.*` id | Records untouched (they use their own ids). Read-old/write-new on CLI input: accept `--contract …/v2` and v2-era STATUS/START documents as input for one sync cycle, then refuse with an exit naming `/v3`. | Installed assets (`review-ledger-contract.md`, the orchestrator skill `lsh-verification.md`, `scripts/test-review-capabilities.sh`) move in lockstep through `lsh sync`. The three "future major" tests must pick `/v4`. | Clean break in names, but it touches item 3 contracts in about 40 Go files and in installed prompts. Useful only if the inherited version numbers themselves must go. |
| C. B plus renaming persisted record ids and digest domains | Store records, snapshots, `lsh.facade-*` and `lsh.review-state/v2` digest domains | Every stored record fails strict equality, and every digest changes. That needs either a migration (rewrite each `<git-common-dir>/lsh` store and `~/.lsh/review-contexts` file, recomputing revisions and digests under `mutationjournal` backups) or a refusal that sends users to `lsh review store-reset` and loses in-flight reviews. `bench/store_record.go` also has to read both. | as B | Highest risk (item 1). Not recommended. |

**Recommendation: A.** It meets "rewritten as our own v3" for every inherited schema document. It keeps all
persisted data readable without migration and leaves every peer untouched. B can follow later as its own feature if
the owner wants new wire names.

### 3.8 Other owner decisions

- **D3. Result-schema `$id`s.** Under A, the reviewer, refuter and validator `$id`s change from
  `https://lsh.dev/schema/review/<role>/v1` to the v3 base. That changes the capabilities `schemas` list and the STATUS
  next-transition `input.schema` values. Recommended: change them. They are the only `lsh.dev` URLs left at runtime, no
  installed asset or record reads them, and a STATUS output is recomputed on every call. sch7 must still confirm that
  no transition-token digest covers `input.schema`; if one does, an in-flight token from before the upgrade refuses
  once and the agent re-runs STATUS. The alternative is to keep those three ids and change only the text.
- **D4. Wire identifiers and digest domains** (§2.3) stay as they are under A. They are functional names already
  rebranded to `lsh`. Recommended: keep them, and treat renaming as option C.
- **D5. Historical versions.** Recommended: retire the historical-only documents and fixtures (capabilities v1.4,
  v2–v2.5; status v2–v8; start v2–v3; consent v2; failure, operation and repair v1; v1 admitted-result,
  artifact-subject and transition-execution) together with their pin tests. The Go side keeps everything it accepts
  today (`r2StatusSchemaVersions` v3–v9, START v3/v4, capabilities still advertising status v5–v8). There will be no
  JSON document for versions the binary never emits. The fork has never published them; they are upstream releases.
- **D6. `contracts/review-provider-contract/CONTRACT_SEMVER`** (`1.7.0`, upstream mirror version, read by no code).
  Recommended: delete it, and replace the version references in `lsh/roadmap/gentle-shell-parity.md` with "retired".

## 4. Writer units

Shared rules for every unit:

- **Language.** English.
- **Clean room.** No unit opens inherited v1/v2 JSON text or `.references/`. They are used only through the oracle
  (§3.6).
- **New test helpers.** Start each new helper with the unit name (`sch1…`, `sch2a…`).
- **Existing tests.** Keep `Test…` names and helper signatures that other files call. Those are listed in
  `tests-k6.md` "Cross-file dependencies" and `tests-k13.md`: for example `compileWholeNativeStatusSchema`,
  `reviewSchemaRegexpEngine`, `validatePublishedReviewSchema` and `schemaStringArray`.
- **Size.** About 400 changed lines or fewer per unit, conformance corpus files excluded.

**Base acceptance** (every unit): `go vet ./...`, `go test ./internal/cli ./internal/reviewtransaction
./internal/reviewerprovider ./internal/app -count=1`, `scripts/test.sh -count=1`, `scripts/deadcode-ratchet.sh`.
Units that touch `bench/`, none planned, also run `go test ./bench/...`.

| Unit | Content | Depends on | Allowed edit surfaces |
|---|---|---|---|
| sch1 | Namespace constant, embed package, `common.schema.json`, oracle and equivalence harness | — | `contracts/review-integration/v3/**`, `internal/cli/sch_v3_equivalence_test.go`, `internal/cli/sch_v3_helpers_test.go` |
| sch2a | failure, operation, gate-result, projection + corpus | sch1 | `contracts/review-integration/v3/schemas/{failure,operation,gate-result,projection}.schema.json`, `contracts/review-integration/v3/conformance/{failure,operation,gate-result,projection}/**`, `internal/cli/sch_v3_equivalence_test.go` |
| sch2b | repair, authority-repair-assessment + corpus | sch1 | the same pattern for `repair`, `authority-repair-assessment` |
| sch3a | artifact-subject, admitted-result, result-artifact, review-acknowledged + corpus | sch1 | the same pattern for those four |
| sch3b | transition, last-event-closure + corpus | sch1 | the same pattern for those two |
| sch4 | start, targeted-validation-request, correction-plan-request + corpus | sch3a, sch3b | the same pattern for those three |
| sch5a | status, part 1: root, target, candidates, frozen context, authority (`$defs` the transition part references) + corpus of whole STATUS outputs | sch2a, sch2b, sch4 | `…/v3/schemas/status.schema.json`, `…/conformance/status/**`, the equivalence test |
| sch5b | status, part 2: next-transition, forecast, intended-untracked submission; `intended-untracked-selection` (self-contained) + corpus | sch5a | the same, plus `intended-untracked-selection` |
| sch6a | capabilities (v2.6 shape, flat) + corpus | sch1 | the same pattern for `capabilities` |
| sch6b | consent, assess, capture-result-dry-run; switch `lsh review schema` and `embedded.go` to v3 | sch5b | the same pattern for those three; `internal/cli/review_schema.go`; the move of `contracts/review-integration/v2/schemas/embedded.go` to `contracts/review-integration/v3/schemas/embedded.go` |
| sch7 | Result schemas (reviewer, refuter, validator) rewritten; `$id` per D3 | sch1 | `internal/reviewerprovider/schemas.go`, `internal/reviewerprovider/contract.go`, `internal/reviewerprovider/reviewerprovider_contract_test.go`, `internal/cli/review_capabilities.go` (the three `$id` consts only), `contracts/review-integration/v3/schemas/{reviewer,refuter,validator}-result.schema.json`, `…/conformance/{reviewer,refuter,validator}-result/**`, tests in `internal/cli` that assert those three `$id` strings (find them with `grep -rln 'lsh.dev/schema/review' internal`) |
| sch8a | Retarget live-output validation to v3 | sch5b, sch6a, sch6b, sch7 | `internal/cli/review_status_schema_helpers_test.go`, `internal/cli/review_v2_transition_schema_test.go`, `internal/cli/cli_r{2,3,4,6,8,9}_contract_test.go`, `internal/cli/review_*_e2e_test.go` and `review_*_rules_test.go` that name schema files, `internal/reviewtransaction/rt_t5_contract_test.go`, `rt_t9_contract_test.go`, `internal/app/validate_gate_delivery_test.go`, the Go `$id` consts in `internal/cli/review_{capabilities,consent_contract,operation_contract,repair,assess,status_contract}.go` and `internal/reviewtransaction/{authority_repair,correction_plan_request,targeted_validation_request}.go` |
| sch8b | Retarget K6 compat files to v3 | sch8a | `internal/cli/compat_contract_pins_test.go`, `compat_published_schema_test.go`, `compat_capabilities_test.go`, `compat_consent_envelope_test.go` |
| sch9 | Delete v1/v2 and CONTRACT_SEMVER; equivalence becomes a corpus test; docs | sch8b | `contracts/review-integration/v1/**`, `contracts/review-integration/v2/**`, `contracts/review-provider-contract/**`, `internal/cli/sch_v3_equivalence_test.go`, `docs/review-integration.md`, `lsh/roadmap/gentle-shell-parity.md`, `CLAUDE.md` (the `contracts/review-integration/` mention) |

Parallel waves on disjoint surfaces:

1. sch1
2. sch2a, sch2b, sch3a, sch3b, sch6a, sch7. These share one equivalence test file, so each unit appends its own table
   in a separate file: `internal/cli/sch_v3_equivalence_<unit>_test.go`.
3. sch4
4. sch5a
5. sch5b
6. sch6b
7. sch8a
8. sch8b
9. sch9

### sch1: foundation

Create `contracts/review-integration/v3/schemas/` with `common.schema.json`. That document holds only `$defs`, named
in §3.3. Derive each one from the Go validators: `validSHA256`/`validReviewCapabilitySHA256` (sha256 = `sha256:` + 64
lowercase hex), lineage id pattern `^[a-z0-9]+(?:-[a-z0-9]+)*$`, lens enum `risk`, `resilience`, `readability`,
`reliability`, `review-risk`, `review-resilience`, `review-readability`, `review-reliability`, selected order
0–3, the location pattern `^.+:[1-9][0-9]*(?:-[1-9][0-9]*)?$`.

Add `embedded.go` in the same directory: package `reviewschemasv3`, embedding `*.schema.json`, with
`Document(name string) (string, bool)` and `Names() []string` (sorted, without the `.schema.json` suffix). Add the
constant `IDBase` = the D1 base + `/review/v3/`.

Add the oracle helper `sch1CompileLegacy(t, version, file)`. It compiles one v1/v2 document by `$id` with every v1/v2
sibling loaded and `reviewSchemaRegexpEngine`. It is the only code allowed to read v1/v2 bytes, and it exposes
verdicts only. Add `sch1CompileV3(t, file)`, which loads every v3 file by its `$id`. Add
`sch1AssertEquivalent(t, legacyVersion, legacyFile, v3File, corpusDir)`, implementing §3.6. Add a header test: every
v3 file declares draft 2020-12, its `$id` equals `IDBase` + file name, and its root closes with
`additionalProperties: false` unless it is `common` or `transition`.

Acceptance: base, plus `go test ./internal/cli -run 'Sch1|SchV3' -count=1`.

### Family units (sch2a–sch6a)

Each family unit does the same four things:

1. Write the v3 documents for its formats from the Go emitter or consumer (see the Live column in §2.1, and the
   matching `cli-r*`/`reviewtransaction-t*` spec).
2. Write the corpus.
3. Register `sch1AssertEquivalent` rows. Each row pairs the v3 file with the **live** legacy document (for status,
   `v2/status-v9`; for capabilities, `v2/capabilities-v2.6`; for start, `v2/start-v4`; for consent,
   `v2/consent-v3`).
4. Leave Go and existing tests untouched.

Keep the JSON-pointer anchors that later units retarget, under v3 names:

- `start.schema.json#/$defs/risk_reason`, with enum codes that include `process_boundary` and `process_scan_limit`,
  and state values that include `correction_required` and `validating`.
- `status.schema.json#/$defs/intended_untracked_submission`.
- `transition.schema.json#/$defs/{start_status_execution,last_event_status_execution,approved_acknowledgement_execution}`.
- `capabilities.schema.json#/properties/features`.
- `result-artifact.schema.json`, with `required` ⊇ {`subject_hash`, `admission_decision`}, a top-level `oneOf`, and
  `admission_decision` const `completed`.

sch6a keeps the rule that the capabilities schema rejects an unknown required feature and accepts exactly the
optional-feature enum of v2.6.

### sch6b: served schemas

Write `consent`, `assess` and `capture-result-dry-run` with their corpus. Then switch production:

- Move `embedded.go` to v3 (package `reviewschemasv3`).
- `reviewInputSchemas` reads `capture-result-dry-run` and `intended-untracked-selection` through `Document`. Delete
  the Go const `reviewResultDryRunResponseSchema`.
- Update the `review_schema.go` import.
- Add `sch6bServedSchemasAreSelfContained`: every served document compiles alone, with no other resources.

The served-name list, the messages (§3.4) and the JSON encoding of the output (`encodeReviewJSON`) stay unchanged.
Acceptance: base, plus `go run ./cmd/lsh review schema intended-untracked-selection` prints a document whose `$id`
starts with `IDBase`.

### sch7: result schemas

Rewrite the three constants in owner wording with the same acceptance, using the oracle against the current
constants. Keep the corpus under `conformance/{reviewer,refuter,validator}-result`. Keep them untyped string
constants, and keep the `examples`. Change the `$id`s per D3 in `contract.go` and in the three
`review_capabilities.go` consts. Write byte-equal copies to the v3 directory, with a test that the constant equals
`Document(...)`. Update the SHA-256 pins in `reviewerprovider_contract_test.go` to the new bytes.

Before you change any `$id`, check whether a transition token or binding digest includes `ReviewTransitionInput.Schema`
(`grep -n 'Schema' internal/cli/review_next_transition.go` around the token builder). Report what you find. If it
does, report it as a token-continuity break for in-flight STATUS outputs, not as a test change.

Acceptance: base, plus `go test ./internal/reviewerprovider -count=1`.

### sch8a and sch8b: retarget

- Point every Go `$id` constant at the v3 URL. Names are unchanged; drop the historical ones per D5 (`…IDV2`,
  `IDV21`–`IDV25`, `StatusSchemaIDV3`–`IDV8`, `StartSchemaIDV3`, `ConsentSchemaIDV2`) once no test uses them.
- Make `compileWholeNativeStatusSchema(t, name)` load the v3 directory. Callers pass v3 file names; replace
  `status-v9.schema.json` with `status.schema.json`.
- `validateAgainstPublishedStatusNextTransitionSchema` and the `…V2`/`…V5` wrappers collapse to the v3 status
  document. Keep the wrapper names that other files call.

In sch8b:

- The eight K6 pin tests become one test, `TestReviewSchemaSetV3IsPinned`, which pins the SHA-256 of every v3 file.
  It replaces the inherited V1/V20/V21/V23/V24/V25/conformance/StatusV7 pins.
- Keep `TestReviewProviderArtifactSchemasAreStrictAndBound`, retargeted to v3 headers and anchors (§ family units).
- Tests that exist only to check historical documents (capabilities v2.1/v2.2/v2.3 fixtures, status version
  boundaries v2–v4, consent v2) are removed per D5. Their Go-side behavior assertions, such as the capabilities
  negotiation refusing `legacy-v1` and the START v3/v4 acceptance, move to the v3 corpus or stay as Go-level tests.

Acceptance: base.

### sch9: removal

Delete `contracts/review-integration/v1/`, `v2/` and `contracts/review-provider-contract/`. Turn
`sch1AssertEquivalent` into a verdict-only corpus check and delete `sch1CompileLegacy`.

Update `docs/review-integration.md`. The K6 doc-claim test counts the files in a schemas directory and looks for
`<count> strict JSON Schemas`. Retarget it to `v3/schemas`, write the new count into the doc, and keep the
stale-claim list.

Fix the `CLAUDE.md` mention. Then run `grep -rn 'review-integration/v[12]/\|lsh\.dev' --include='*.go' --include='*.md' --include='*.json' . --exclude-dir=.references --exclude-dir=.git`.
It must be empty, except for `docs/specs/go/*` history.

Acceptance: base, plus that grep, plus `go run ./cmd/lsh review capabilities --contract lsh.review-integration/v2`
diffed against the output before sch1. The only allowed differences are the three D3 `$id`s, and
`scripts/test-review-capabilities.sh` still passes.

## 5. Risks

Under option A:

- **Item 3, contracts (high).**
  - `lsh review schema` output changes text but must accept the same instances.
  - Reviewer, refuter and validator prompts carry new schema text. That is an external peer (the model), and a
    weaker or reworded `description` can change reviewer behavior even when acceptance is identical. Mitigation: the
    same constraint set, `description`s that keep their meaning, and the sch7 corpus.
  - The capabilities `schemas` list and STATUS `input.schema` change under D3.
  - Each of sch6b, sch7 and sch9 gets its own commit and the line `Risk: item 3`.
- **Item 6, untested (high).** The runtime never validates against these documents, so only the corpus catches a
  regression in a v3 schema. The oracle comparison in waves 2–6 is the main protection; it is only as good as the
  mutation coverage in §3.6.
- **Item 1, data: none under A.** No persisted format, record schema, digest domain or state file changes. The review
  store (`<git-common-dir>/lsh`), `~/.lsh/state.json`, `~/.lsh/review-contexts/v1/` and `bench/store_record.go` keep
  loading. This holds only while D4 keeps wire ids and digest domains frozen. Options B and C turn this row
  high-risk.
- **Consistency.** Wire contract `lsh.review-integration/v2` and document set v3 now coexist. Tests that refuse
  `--contract lsh.review-integration/v3` remain correct. The `description` note in §3.1 keeps readers from
  confusing the two.
- **Clean room.** Only the oracle reads inherited bytes, and it exposes nothing but verdicts. sch9 removes it.

## Owner decisions (2026-12-07)

- D1: namespace `https://leash.invalid/schemas/review/v3/`.
- D2: schema files only. `lsh.review-integration/v2` and every persisted `"schema"` label stay unchanged; no store migration.
- D3 to D6: accepted as recommended.
- Module path (out of this unit): `github.com/carsimax/leash`.
