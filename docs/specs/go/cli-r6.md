# Package `internal/cli`, unit R6 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags):
`review_provider_roles.go`, `review_provider_role_capture.go`,
`review_provider.go`, `review_provider_runtime.go`,
`review_provider_correction.go`, `review_rejected_result.go`,
`review_artifact.go`. The rest of the package is not part of the unit and
must keep compiling against it; section 4 lists what it and the tests rely
on. Unit R2 (`docs/specs/go/cli-r2.md`) owns the STATUS envelope whose
collect and execute transitions point callers at these commands.

## 1. Purpose

The unit captures **reviewer results** into the compact review authority:

| Command | Entry point | What it does |
|---|---|---|
| review capture-result | `RunReviewCaptureResult` | admits one strict lens reviewer result (from a file, stdin, or an in-process provider run) into its immutable slot, or previews the admission |
| review capture-refuter | `RunReviewCaptureRefuter` | runs the compiled refuter on the Go-built refuter request and captures its admitted result |
| review capture-validation | `RunReviewCaptureValidation` | runs the compiled targeted validator on the frozen targeted validation request and captures its admitted result |

`review_facade.go` (unit R1) dispatches `lsh review <verb>` to these entry
points with the remaining arguments and may wrap their errors (failure
envelopes, defect-report clauses); that wrapping is not part of this unit.

Around the commands the unit provides:

- the Go-owned **role contracts** (lens, refuter, targeted validator), the
  role prompts, and the adapter resolution with the saved Claude model and
  effort per role;
- **admission** of raw provider output: payload pre-checks, strict single-JSON
  decoding, refuter and targeted-validator result rules, concrete-evidence
  rules;
- the **one-correction retry**: a refused admission is re-asked once with a
  corrective feedback block;
- **rejected-result preservation** under the Git common directory;
- the **result artifact** format and its reference, the captured-artifact
  discovery used by STATUS, and the strict decoding of admitted results.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | `WithGitIdentityMemo`; `SnapshotBuilder{Repo}.ResolveRepositoryRoot` and `FrozenCandidateContext`; compact store (`CompactStore`, `CompactRecord`, `CompactState`, `LoadContext`, `CaptureAdmittedReviewerResult`, `CaptureAdmittedRefuterResult`, the targeted validator capture, `ErrCapturedReviewerResultSlotConflict`); `NewArtifactSubject`, `ArtifactSubject`, `ArtifactAdmission` and its decisions and downgrades, `AdmittedReviewerResultSchema`; `ExtractBoundedSingleJSONObject`; `CanonicalizeReviewerResult`; `RefuterClaim`, `EvidenceResult`, outcomes, `FindingEvidence` classes and causality, `CompactReviewInput`, `Regression`, `ValidationInspection`, `TargetedValidationRequest`, `ScopedValidationResult`; `GitCommonDir` (rejected results) |
| `internal/reviewerprovider` | `Role…` names, `Contract` (request schema, prompt instruction, result schema, result limit, required capabilities), `TransportCapability`, `Adapter`, `Invocation`/`NewInvocation`, `ClaudeAdapter` (`Model`, `Effort`), `RefuterProbeInstruction`, `RefuterProbeUnavailableNote`, `RefuterResultSchema`, `TargetedValidatorResultSchema` |
| `internal/model` | `AgentID`, `AgentClaudeCode`, `ClaudePhaseAssignment` |
| `internal/state` | `Read(home)`: `ClaudePhaseAssignments`, `ClaudeModelAssignments` |
| standard library | `flag`, `encoding/json`, `crypto/sha256`, `os`, `path/filepath`, `time`, `context`, `sort`, `slices` |

### 1.1 Flags, usage and help

All three commands use the shared flag-set layout of unit R8
(`newReviewFlagSet`, `docs/specs/go/cli-r8.md` §2.1); usage and flag errors
are printed on **stdout**. `-h` or `--help` anywhere prints the usage and
succeeds. An unknown flag returns the flag package error
(`flag provided but not defined: -<name>`) after printing that line and the
usage.

capture-result, details line
`Capture one strict reviewer result in native authority and emit its bound manifest.`:

| Flag | Default | Meaning |
|---|---|---|
| `--agent` | | compiled reviewer runtime that invokes the provider-owned request; mutually exclusive with `--input` and `--preflight` |
| `--cwd` | `.` | repository path |
| `--expected-revision` | | exact reviewing authority revision |
| `--input` | | raw reviewer result JSON file or `-` for stdin |
| `--lens` | | exact selected lens |
| `--lineage` | | exact review lineage identifier |
| `--order` | `-1` | zero-based selected lens order |
| `--preflight` | `false` | validate binding (and the result when `--input` is given) without persisting |
| `--repository-context` | | opaque provider-issued repository context, verified against `--cwd` |
| `--subject-hash` | | exact provider-issued artifact subject hash (optional) |
| `--target` | | exact frozen target identity |

capture-refuter and capture-validation, details line
`Capture one Go-issued non-lens provider role result bound to compact review authority.`:
`--agent` (runtime identity, required for `--execute`), `--cwd` (`.`),
`--execute` (`false`), `--expected-revision`, `--lineage`,
`--repository-context`, `--target`, and for capture-validation only
`--request-hash`. capture-result has no `--execute`; capture-refuter has no
`--request-hash`.

The exact usage texts are pinned in `cli_r6_contract_test.go`
(`contractR6CaptureResultUsage`, `contractR6RoleUsage`).

### 1.2 JSON outputs

| Output | Schema id | Field order | Published schema |
|---|---|---|---|
| captured lens result | `lsh.review-result-artifact/v2` | `schema, capability, path?, reference?, sha256, lineage_id, target_identity, lens, selected_order, subject_hash, admission_decision, downgraded_causal_findings?, note?` | `contracts/review-integration/v1/schemas/result-artifact-v2.schema.json` |
| capture-result `--preflight --input` | `lsh.review-capture-result-dry-run/v1` | `schema, operation, validation, lineage_id, lens, selected_order, subject_hash, admission_decision?, downgraded_causal_findings?, note?` | `contracts/review-integration/v2/schemas/capture-result-dry-run.schema.json` |
| capture-result `--preflight` without input | `lsh.review-capture-preflight/v1` (type defined in `review_incident.go`) | repository root (empty under a repository context), lineage, target, lens, order, artifact subject, trees, manifest | — |
| role capture | `lsh.review-provider-role-capture/v1` | `schema, lineage_id, target_identity, role, captured` | — |
| capture that closes the last slot | the last-event closure of `review_last_event_closure.go` (refuter capture rewrites its `operation` to the refuter capture operation) | | `v2/schemas/last-event-closure.schema.json` |
| stored admitted result | `lsh.review-admitted-result/v2` | `schema, subject, admission, result` | `v2/schemas/admitted-result.schema.json` |
| preserved rejected payload (file) | `lsh.review-rejected-result/v1` | `schema, lineage_id, lens, attempt, reason, raw_sha256, captured_at, raw` | — |

Fixed values: capability `review.native_result_artifact`; dry-run
`operation` `review/capture-result`, `validation` `accepted`; role capture
`captured` `true`, `role` `refuter` (capture-validation prints the closure
instead); `reviewResultArtifactLimit` is 4 MiB.

**Result reference.** `reference` is `rart1_` followed by the hex SHA-256 of
the `encoding/json` encoding of an untagged struct with fields, in order,
`Schema, Capability, SHA256, LineageID, TargetIdentity, Lens, SubjectHash,
SelectedOrder, AdmissionDecision` (Go field names as keys). `path`, `note`,
`reference` and the downgrades are outside the preimage. Pinned value for the
test artifact: `rart1_4b2d9bc0bd9522fab591f6e44b8fd5982175f2ac9500a09a9b4fa9f043f2a208`.

**Note.** `note` is `all self-claimed causal findings were unverified` when
the admission downgraded at least one causal finding and kept none as
candidate-caused; empty otherwise.

### 1.3 The 32 published-contract digests

`review_provider_artifact_contract_test.go` pins the SHA-256 of the **exact
raw bytes** of 32 files under `contracts/review-integration/` (no
normalization, no trailing-newline handling). The same file
`v2/schemas/status.schema.json` is pinned in two groups, so there are 31
distinct files. A rewrite must leave every byte of these files unchanged.

| Group (test) | File | SHA-256 |
|---|---|---|
| V1 | `v1/schemas/admitted-result.schema.json` | `16865b959c6fefe7da538ee8b0f628d6fcd99b77c398f5d60f0165670468343e` |
| V1 | `v1/schemas/artifact-subject.schema.json` | `6c2fb21dfd6f75597495b3ceb3830c47e5e48a530618d3ab7cada1e77d290668` |
| V1 | `v1/schemas/capabilities-v1.4.schema.json` | `7520624f3674b8bb633e2b2c7c8accdac3d5adeb7f2b53dc6b90858fcb80f2be` |
| V1 | `v1/schemas/start-v2.schema.json` | `37462d3acc9ae469ad36895fff581a52b985283c6cab79de6cca5ffbbf8d6899` |
| V1 | `v1/schemas/status-v2.schema.json` | `44f471775d6c43d9003f6d44956681d9042985434f1e0ebecc580a16c661be34` |
| V1 | `v1/schemas/transition-execution.schema.json` | `0b4cb34d06ffb38c24e0099f68d157d314f84eed13ec41a09d2a3ac624095a63` |
| V2.0 | `v2/fixtures/capabilities.fixture.json` | `b34e7cdcb55325f3ca622a806a548b700a5e948953e8c8cd02e1d783863949fe` |
| V2.0 | `v2/fixtures/consent.fixture.json` | `4d703ba0e0801a6d3e100f11246e395927a13f03950f8d1fa02af87ad9047fd4` |
| V2.0 | `v2/fixtures/status.fixture.json` | `485e36383e1bed7e328729df3496fd9dd123a37cd1957b4e6f027a40996754f7` |
| V2.0 | `v2/schemas/capabilities.schema.json` | `8e085dcf04ebbe18942f3267d90afaed3ae31f7e8589f6cb8f8f44ca2480fec5` |
| V2.0 | `v2/schemas/consent.schema.json` | `d448d9d74ea0cad0588bf45c40a5e16fbb4635503e217cb0c13e08cad8958eef` |
| V2.0 | `v2/schemas/status.schema.json` | `c3536bd0e9cf680c7f558b79d4c2f8568777877375949f2ca486393576cad3e9` |
| V2.1 | `v2/fixtures/capabilities-v2.1.fixture.json` | `56c40bf9f9a1b111d258b5ef56881cbcb566402077b840195125a914cb787d33` |
| V2.1 | `v2/fixtures/consent-v3.fixture.json` | `aa120370720852872ee1ab801275bf72235328def7f4c29b710fa5a2876a3f9b` |
| V2.1 | `v2/schemas/capabilities-v2.1.schema.json` | `417af059ba9b025dbc9991537398f489c1310aa7f593490fa8c26edf20515d1e` |
| V2.1 | `v2/schemas/consent-v3.schema.json` | `d3e23f0a7813dffcf568567af13cf99732fac3590a103d80b9a64b2694f36390` |
| V2.1 | `v2/schemas/status.schema.json` (again) | `c3536bd0e9cf680c7f558b79d4c2f8568777877375949f2ca486393576cad3e9` |
| V2.5 status | `v2/fixtures/status-v5.fixture.json` | `500c5230568eb18428f0435823a93648039f17742786a88efd19392e7271957f` |
| V2.5 status | `v2/schemas/start.schema.json` | `ab186ec04ff9d3233850b83303a94c3da6925a8880e0cdba95f6d9e4013be921` |
| V2.5 status | `v2/schemas/status-v5.schema.json` | `fee1361119ff576c4a0cca7f4fd4c1e1390cbaa11f2c8d966050bd88f9223cda` |
| V2.3 start | `v2/fixtures/capabilities-v2.3.fixture.json` | `b8ca7e284e43aa24bb26f4e6166fd1bb1793888692d8dc67dd6ce5cdf6f90d91` |
| V2.3 start | `v2/fixtures/start-v4.fixture.json` | `14d3a880e82264054804db5bc01a2a9b5c29641c83d6dfb6775e06764ff88894` |
| V2.3 start | `v2/schemas/capabilities-v2.3.schema.json` | `9e5000bee30a1487a782dd6eae256253fa9e5aa2e13fbe04cd878af055688b69` |
| V2.3 start | `v2/schemas/start-v4.schema.json` | `898cae477d35a78e58cf54d80960c255491dde492a0d08bbb5a2e4c40fa8f280` |
| V2.4 | `v2/schemas/capabilities-v2.4.schema.json` | `775a85d48e8a0ab07d651b425f642345adb9d5023754e358bee866e8829db836` |
| V2.4 | `v2/schemas/intended-untracked-selection.schema.json` | `9b588cb8768a0249d283efffcdfdfc130b6c5baed453c7f46fc664aeecd851fe` |
| V2.4 | `v2/schemas/status-v6.schema.json` | `5353f0ccc898b48890d28a8cc0490f0e161db7e5738386f144e0c3de7cc265d4` |
| Conformance | `v2/schemas/gate-result.schema.json` | `af11e9bb9823c8a1b42f31fa560e6c92e8762467bd920257ccfd468e6d967666` |
| Conformance | `v2/schemas/last-event-closure.schema.json` | `2b51e0852df33466968fcdd6671cc9eebdbd8562ed4bb00210fae80df8dfee17` |
| Conformance | `v2/schemas/transition-execution.schema.json` | `7908de50cb092454bf5068b2181826a2af26b53196e7ac133e456d03f3f87f2e` |
| Status v7 | `v2/schemas/status-v7.schema.json` | `b40b38504f0f0fed8c2ef4b143d477be6cbbe8f18fe11f534e23b1cafb167fd4` |
| Status v7 | `v2/schemas/capabilities-v2.5.schema.json` | `ae3db0e483dd293a15d9af0579ff8c4b3660ece57bc6e71791db5c0d454ad7fb` |

Group sizes: V1 6, V2.0 6, V2.1 5, V2.5 status 3, V2.3 start 4, V2.4 3,
conformance 3, status v7 2.

## 2. Commands

Every command opens a context with the Git identity memo. Refusals print
nothing on stdout.

### 2.1 capture-result

Argument rules, in order (each refusal exact):

1. Missing any of `--lineage`, `--target`, `--lens` (blank counts as missing),
   `--order` < 0, a positional argument, or neither `--input`, `--agent` nor
   `--preflight`:

```text
review capture-result requires an exact repository context, --lineage, --target, --lens, --order, and either --input or --agent (or --preflight); <status command> prints the exact bindings and <schema reviewer command> emits the result schema with a working example
```

   (the two placeholders are the backticked commands of the literal; see the
   test constant.)
2. `--agent` with `--preflight`: `review capture-result --agent cannot be combined with --preflight`.
3. `--repository-context` without `--expected-revision`:
   `review capture-result with --repository-context requires --expected-revision`.
4. `--agent` without `--repository-context`:
   `review capture-result --agent requires the provider-issued --repository-context`.
5. `--agent` naming a runtime that cannot capture in process (anything but
   `claude-code` after trimming):

```text
the active runtime is not eligible for immutable receipt review; exit receipt-driven review with `lsh review mode disable --scope clone --cwd <repo>`; supported immutable review runtimes: claude-code
```

6. `--agent` together with `--input`:
   `review capture-result --agent "<runtime>" with --input is unavailable: caller input cannot impersonate an in-process provider runtime; this runtime's compiled transport is "claude_prompt_carried"`.

Then:

- The root comes from the repository context when given, otherwise from
  `--cwd` (`resolve review repository root: %w`).
- Without `--preflight` the kill switch must allow an authority mutation
  (unit R5).
- The lineage is discovered. Failure without a repository context:

```text
resolve reviewing authority for lineage "<lineage>" under repository "<root>": <cause>; if the review was started in a different repository (for example a nested one), re-run with --cwd set to that repository
```

  With a repository context the failure is the opaque
  `repository_context_authority_unavailable` refusal.
- The authority must be reviewing, with the same lineage, the target as its
  initial snapshot, the capture phase revision equal to `--expected-revision`
  when given, and `--lens` at `--order` among the selected lenses; otherwise a
  capture-binding-mismatch refusal (frozen literal, 4.5).
- The artifact subject is derived from the frozen candidate; a provided
  `--subject-hash` must equal it.
- `--preflight` without `--input` prints the capture preflight (1.2).
- With `--agent`: the provider request is materialized for the lens, its
  binding re-checked, the lens adapter resolved (2.4) and run with one
  correction (2.5).
- With `--input`: the payload is read (`read reviewer result: %w`) and
  admitted (2.3); a refusal outside preflight is returned with the
  rejected-result clause appended (2.6).
- `--preflight --input` prints the dry run.
- Otherwise the admitted result is captured. An occupied slot is
  `reviewer_result_slot_occupied: a different reviewer result already occupies this immutable slot; refresh the negotiated STATUS transition with <status command> and follow its authoritative continuation: …`
  wrapping `ErrCapturedReviewerResultSlotConflict`. When the capture was the
  last open slot the closure is printed; otherwise the result artifact.
- Under `--repository-context` the failures name no path: a binding
  mismatch is the opaque refusal with class `capture_binding_mismatch` and
  the STATUS refresh action, and any other capture failure is the opaque
  `repository_context_capture_failed` refusal with action
  `retry capture-result with the same exact binding or refresh status`.

### 2.2 capture-refuter and capture-validation

Argument rules, in order:

1. Missing or blank `--lineage`, `--target`, `--expected-revision`, missing
   `--execute`, or a positional argument:

```text
review <command> requires --lineage, --target, --expected-revision, --agent, and --execute; <status command> prints the exact bindings
```

2. Missing `--agent`: `review <command> requires --agent naming the runtime`.
3. capture-validation without `--request-hash`:
   `review capture-validation requires --request-hash binding the frozen targeted validation request`.
4. A runtime that cannot capture in process: the runtime refusal of 2.1 rule 5.
5. Root: as in 2.1 (`resolve review repository root: %w`).
6. Missing lineage:

```text
resolve review authority for lineage "<lineage>" under repository "<root>": no compact facade review lineage "<lineage>" was found; run lsh review start --lineage <lineage> to begin a fresh compact review
```

The whole command runs under `reviewProviderRoleCaptureTimeout` (600 s).

capture-refuter: the authority must be reviewing with the target as initial
snapshot (binding-mismatch refusal otherwise); builds the refuter request
(2.4), resolves the refuter adapter, runs it with one correction, captures
the admitted result, then prints the closure or the role-capture document.

capture-validation: resolves the correction, builds the targeted validation
request; its correction target must equal `--target` and its request hash
`--request-hash` (binding-mismatch refusals); resolves the validator adapter,
runs it with one correction, and prints the closure.

### 2.3 Admission rules

- **Payload pre-check** (`validateReviewerResultPayload`), returning
  `*ReviewerResultPayloadError{Code, Message}` whose `Error()` is the message:
  empty or whitespace-only — code `empty_result`,
  `reviewer result payload is empty or whitespace-only: the task may have completed without producing output`;
  containing `<task_result>` or `</task_result>` while not being valid JSON —
  code `nested_envelope`,
  `reviewer result payload contains a raw XML task envelope: extract the strict JSON reviewer output from <task_result> before capture`.
  Anything else passes (including other non-JSON text).
- **Extraction**: one bounded JSON object within the role's result limit
  (`<role> provider result admission <decision>: %w`), not empty
  (`review provider result contains no JSON object; return exactly one JSON object and retry capture`).
- **Strict decode** (`decodeFacadeJSONBytes`): unknown fields refused (the
  `encoding/json` message), surrounding whitespace allowed, any second value
  or trailing text — `input contains multiple JSON values`.
- **Lens result**: decoded (`decode reviewer result: %w`), `findings` and
  `evidence` must be present arrays
  (`reviewer result requires explicit findings and evidence arrays`), then
  prepared, canonicalized, and its `subject_hash` echo checked (for
  `--input` without `--subject-hash`; ignored when the invocation already
  binds the slot). An omitted top-level `subject_hash` is accepted; an empty
  string or null is refused as an `incomplete` admission, a different hash as
  a `binding_mismatch` admission (both `*ArtifactAdmissionError`).
- **Concrete evidence** (`reviewProviderConcreteEvidence`): after trimming and
  lowering, empty, `n/a`, `na`, `none`, `todo`, `tbd`, `pass`, `passed`,
  `success`, `placeholder` are not concrete. `reviewProviderConcreteStrings`
  refuses an empty list (`<label> requires at least one concrete value`) and a
  placeholder (`<label>[<i>] must be concrete`).
- **`providerSHA256`**: `sha256:` plus 64 lowercase hex.
- **Refuter claims** (`reviewProviderRefuterClaims(snapshot, input, runtime)`):
  the candidate-caused (introduced, behavior-activated or worsened) findings; deterministic ones
  only for a runtime that refutes deterministic findings (`claude-code`
  only), inferential ones always; pre-existing never. Claim text comes from
  the lens finding. None —
  `provider refuter request has no severe candidate-caused findings; continue through the remaining capture route`
  (`errReviewProviderRefuterNotRequired`). Canonicalization trims, sorts by
  finding id, copies (the caller's slice is untouched), and refuses a blank
  id, a foreign snapshot or a placeholder proof
  (`provider refuter request has an invalid claim`) and repeats
  (`provider refuter request repeats finding "<id>"`).
- **Refuter result** (`reviewProviderAdmitRefuterRaw`):

```text
provider refuter request is incomplete                    (schema or hash missing)
decode provider refuter result: <json error>
provider refuter result does not bind the requested batch (hash differs or results null)
provider refuter result must cover every issued claim exactly once
provider refuter result names unexpected finding "<id>"
provider refuter result repeats finding "<id>"
provider refuter result "<id>" has unsupported outcome "<o>"
provider refuter proof_refs requires at least one concrete value
```

  Ids are trimmed, outcomes are `corroborated`, `refuted`, `inconclusive`;
  every outcome gets the runtime's probe-unavailable note
  (`probe unavailable on <runtime>`) appended to `proof_refs` when absent;
  results are sorted by finding id.
- **Targeted validator**: the raw object is reduced to its known top-level
  keys before strict decoding (`reviewProviderTargetedValidatorKnownTopLevelJSON`,
  key order of the input kept, nested objects untouched, a non-object
  refused). A `failed` regression verdict must name regressions, each with a
  concrete location and claim and concrete proof refs
  (`targeted validator reported a regression verdict without naming any regression`,
  `regressions[<i>] requires a concrete location and claim`,
  `regressions[<i>] proof_refs requires at least one concrete value`). An
  inspection that is `unavailable` must name a reason
  (`provider targeted validator <name> inspection.status is unavailable but names no reason`);
  other statuses are not checked here.
- `canonicalProviderRoleResult` is the JSON encoding followed by `\n`.
- **Stored admitted results**: `decodeAdmittedReviewerResult` refuses any
  schema other than `lsh.review-admitted-result/v2` or a subject other than the
  expected one (`captured reviewer result does not contain the exact provider-owned subject`);
  `decodeBoundAdmittedReviewerResult` first requires a capture phase
  (`captured reviewer result does not bind its stored capture phase`), then
  checks the stored digest against the compact JSON form of the payload plus a
  trailing newline
  (`captured reviewer result does not match its stored digest`);
  `discoverCapturedReviewerArtifacts` refuses a phase other than the current
  one (`captured reviewer discovery requires the current compact capture phase`).

### 2.4 Role contracts, prompts and adapters

- `reviewProviderRoleContractFor(role)`: `lens`
  (`lsh.review-lens-context/v1`), `refuter`
  (`lsh.review-provider-refuter-request/v1`), `targeted-validator`
  (`lsh.review-targeted-validation-request/v1`); anything else —
  `unsupported review provider role "<r>"; add its Go-owned contract before it can be invoked`.
- `reviewProviderRolePrompt(contract, request, runtime)`: the instruction,
  then for a refuter request the runtime's probe instruction and, when the
  frozen request context is non-blank, a request section
  (`LSH_REVIEW_REQUEST_CONTEXT` … `LSH_REVIEW_REQUEST_CONTEXT_END`, trimmed,
  introduced as untrusted evidence); for a validator request a `Frozen policy:` block; then
  `Input:` with the compact JSON of the request (hidden fields omitted) and
  `Output schema:` with the result schema, joined by blank lines. The lens
  role has no prompt here (`provider role "lens" has no non-lens prompt`).
  The prompt must fit, checked in this order, the runtime's lens context
  budget
  (`lens_context_budget_exceeded: provider-owned reviewer lens context was not produced; <action>`)
  and then the role's result limit
  (`provider <role> prompt exceeds the native <n> byte limit`).
- `reviewProviderAdapter(role, agent, lens…)`: the role must require the
  compiled transport capability (`lsh.provider-transport/v1`), then
  `reviewProviderAdapterFor` (package variable) builds the adapter; a runtime
  without one is `reviewer provider runtime "<agent>" has no registered adapter`.
  For `claude-code` the model and effort come from `savedClaudeReviewAssignment`
  with key `refuter`, `validator`, or the lens name without its `review-`
  prefix when it is `risk`, `readability`, `reliability` or `resilience`.
- `savedClaudeReviewAssignment(key)`: the saved phase assignment for the key
  in `~/.lsh/state.json` (model and effort), else the legacy model-only
  assignment (effort empty), else the built-in role default of
  `model.ResolveClaudeAssignment` (pinned: refuter, validator and risk
  `opus`/`medium`, readability `sonnet`/`medium`). An unreadable state file
  counts as empty. An empty key resolves nothing.
- `reviewProviderCaptureRuntime(agent)` is true only for `claude-code`.

### 2.5 One-correction retry

`reviewProviderCaptureRetry` runs the adapter at most
`maxReviewerResultAdmissionAttempts` (2) times:

| Outcome | Result |
|---|---|
| attempt 1 admitted | the value and raw payload |
| attempt 1 transport error | `invoke provider reviewer: <err>`, no raw |
| attempt 1 refused, `retryable` non-nil and false for the error | the admission error itself, its raw payload, nothing preserved |
| attempt 1 refused, corrective prompt over the runtime budget | `<err><clause>; the corrective re-invocation was skipped because its prompt exceeds the native reviewer context budget; re-query <continuation> and run the reoffered capture` |
| attempt 2 transport error | `invoke provider reviewer on corrective attempt 2 of 2: <err> (attempt 1 was refused: <err1><clause1>)` |
| attempt 2 admitted | the value |
| attempt 2 refused | `provider reviewer result was refused on both admission attempts: attempt 1: <err1><clause1>; corrective attempt 2: <err2><clause2>; re-query <continuation> and run the reoffered capture` |

Refusals after a model output are `*reviewProviderCaptureRefusedError` and
keep the second admission error reachable through `errors.Unwrap`. Each
refused attempt is preserved (2.6) and its clause inserted.

The corrective prompt is the original prompt, a blank line, and:

```text
LSH_REVIEW_ADMISSION_FEEDBACK
Your previous result for this exact binding was rejected and nothing was admitted. Admission error: <err>
This is the single corrective attempt. Three hard rules:
1. Return exactly one JSON object and nothing else: no prose, no code fence, no second object.
2. Close every object and array; a truncated payload is rejected.
3. Use only the fields declared in this prompt's output schema; any other field is rejected.
LSH_REVIEW_ADMISSION_FEEDBACK_END
```

followed by a newline. The continuation (`reviewProviderCaptureContinuation`)
is the status command line with `--cwd <repo>`, `--contract`, the runtime's
`--agent`, `--lineage <id>` and `--next-transition`.

### 2.6 Rejected-result preservation

`writeReviewRejectedResult(ctx, root, meta, raw)` writes
`<git common dir>/lsh/rejected-results/<lineage>/<lens>-<attempt>-<first 12 hex of sha256(raw)>.json`:

- path components keep the ASCII characters `[A-Za-z0-9._-]` and replace
  every other character (rune) with `_`; an empty component is `unknown`
  (so `..` stays `..`, pinned);
- directories mode 0700, the file mode 0600;
- content is one compact JSON line (1.2) with `raw_sha256` the full hex
  digest, `captured_at` RFC 3339 UTC to the second, `raw` the payload as text.

`reviewRejectedResultClause` returns
`; the rejected reviewer payload was preserved at <path>` or, when the write
fails (for example outside Git), the empty string.

### 2.7 Files and environment

Reads `HOME` (through `internal/state`) for model assignments, the
`--input` file or stdin, and the compact store. Writes only through the
compact store and the rejected-results directory above. The adapter spawns
the reviewer runtime process; tests replace `reviewProviderAdapterFor` or
pass a fake `reviewerprovider.Adapter`.

## 3. Rules shared with the rest of the package

- `reviewProviderRole` aliases `reviewerprovider.Role`; the three role
  constants equal its `RoleLens`, `RoleRefuter`, `RoleTargetedValidator`.
- `reviewProviderTransportCapability` equals
  `reviewerprovider.TransportCapability` (`lsh.provider-transport/v1`).
- The slot-occupied code `reviewer_result_slot_occupied` is shared with the
  failure envelope of the facade.

## 4. Seam

Built mechanically with a `go/types` scan of `./internal/cli` and its test
package, as in `cli-r2.md` §4. **143 entries in 4.1, 114 in 4.2** (the
counts include the uses by `cli_r6_contract_test.go`; without it 4.1 has 98).
No package outside `internal/cli` names an identifier of the unit.

### 4.1 Identifiers the unit defines and others use

Signatures a rewrite must keep:

```go
func RunReviewCaptureResult(args []string, stdout io.Writer) error
func RunReviewCaptureRefuter(args []string, stdout io.Writer) error
func RunReviewCaptureValidation(args []string, stdout io.Writer) error
var reviewProviderAdapterFor = func(contract reviewerprovider.Contract, agent model.AgentID) (reviewerprovider.Adapter, error) // reassigned by tests
var reviewProviderRoleCaptureTimeout = 600 * time.Second
func reviewProviderAdapter(role string, agent model.AgentID, lens ...string) (reviewerprovider.Adapter, error)
func savedClaudeReviewAssignment(role string) model.ClaudePhaseAssignment
func reviewProviderCaptureRuntime(agent model.AgentID) bool
func reviewProviderRoleContractFor(role string) (reviewProviderRoleContract, error)
func validateReviewerResultPayload(payload []byte) error
func decodeFacadeJSONBytes(payload []byte, value any) error
func providerSHA256(value string) bool
func canonicalProviderRoleResult(result any) ([]byte, error)
func reviewResultReference(artifact reviewResultArtifact) string
func reviewProviderCorrectivePrompt(original []byte, admission error) []byte
func writeReviewRejectedResult(ctx context.Context, root string, meta reviewRejectedResultMeta, raw []byte) (string, error)
func reviewRejectedResultClause(ctx context.Context, root string, meta reviewRejectedResultMeta, raw []byte) string
type ReviewerResultPayloadError struct{ Code, Message string }
const reviewerResultSlotOccupiedCode = "reviewer_result_slot_occupied"
```

`reviewProviderCaptureRetry` is generic over the admitted value:
`(ctx, adapter, invocation, runtime, admit func(context.Context, []byte) (T, error), preserve func(context.Context, int, error, []byte) string, continuation func() string, retryable func(error) bool) (T, []byte, error)`.
`retryable` returning true allows the corrective attempt and false skips it;
nil retries every refusal. capture-validation passes
`!errors.Is(err, errReviewTargetedValidationInconclusive)`; capture-result and
capture-refuter pass nil.

Full list (kind, name, production users, number of test files):

- const `maxReviewerResultAdmissionAttempts` — 1 test file
- const `reviewAdmittedResultSchema` — 1 test file
- const `reviewProviderCorrectiveFeedbackHeader` — 3 test files
- const `reviewProviderRoleCaptureSchema` — 1 test file
- const `reviewProviderRoleLens` — 2 test files
- const `reviewProviderRoleRefuter` — 4 test files
- const `reviewProviderRoleTargetedValidator` — 2 test files
- const `reviewProviderTransportCapability` — 1 test file
- const `reviewRejectedResultDirName` — 1 test file
- const `reviewRejectedResultSchema` — 1 test file
- const `reviewResultArtifactCapability` — 1 test file
- const `reviewResultArtifactLimit` — 1 test file
- const `reviewResultArtifactSchema` — `review_capabilities.go`; 7 test files
- const `reviewResultDryRunSchema` — 1 test file
- const `reviewResultReferencePrefix` — 1 test file
- const `reviewerResultSlotOccupiedCode` — `review_operation_contract.go`; 3 test files
- field `ReviewerResultPayloadError.Code` — 2 test files
- field `admittedReviewerResult.Result` — 1 test file
- field `admittedReviewerResult.Subject` — 1 test file
- field `compactProviderRefuterResult.Results` — 1 test file
- field `reviewProviderEvidence.Content` — 4 test files
- field `reviewProviderEvidence.Path` — 4 test files
- field `reviewProviderRefuterRequest.AuthorityVersion` — 2 test files
- field `reviewProviderRefuterRequest.Claims` — 4 test files
- field `reviewProviderRefuterRequest.Evidence` — 3 test files
- field `reviewProviderRefuterRequest.LineageID` — 2 test files
- field `reviewProviderRefuterRequest.RequestContext` — 1 test file
- field `reviewProviderRefuterRequest.RequestHash` — 4 test files
- field `reviewProviderRefuterRequest.Runtime` — 1 test file
- field `reviewProviderRefuterRequest.Schema` — 3 test files
- field `reviewProviderRefuterRequest.SnapshotIdentity` — 3 test files
- field `reviewProviderRefuterRequest.TargetIdentity` — 3 test files
- field `reviewProviderRequest.Binding` — 1 test file
- field `reviewProviderRequest.Invocation` — 1 test file
- field `reviewProviderRequest.Store` — 1 test file
- field `reviewProviderRequest.Subject` — 1 test file
- field `reviewProviderRoleCaptureArtifact.Captured` — 1 test file
- field `reviewProviderRoleCaptureArtifact.LineageID` — 1 test file
- field `reviewProviderRoleCaptureArtifact.Role` — 1 test file
- field `reviewProviderRoleCaptureArtifact.Schema` — 1 test file
- field `reviewProviderRoleCaptureArtifact.TargetIdentity` — 1 test file
- field `reviewProviderTargetedValidatorRequest.Invocation` — 1 test file
- field `reviewProviderTargetedValidatorRequest.ValidationRequest` — 2 test files
- field `reviewRejectedResultEnvelope.Attempt` — 3 test files
- field `reviewRejectedResultEnvelope.CapturedAt` — 2 test files
- field `reviewRejectedResultEnvelope.Lens` — 2 test files
- field `reviewRejectedResultEnvelope.LineageID` — 2 test files
- field `reviewRejectedResultEnvelope.Raw` — 2 test files
- field `reviewRejectedResultEnvelope.RawSHA256` — 2 test files
- field `reviewRejectedResultEnvelope.Reason` — 2 test files
- field `reviewRejectedResultEnvelope.Schema` — 2 test files
- field `reviewRejectedResultMeta.Attempt` — 1 test file
- field `reviewRejectedResultMeta.Lens` — 1 test file
- field `reviewRejectedResultMeta.LineageID` — 1 test file
- field `reviewRejectedResultMeta.Reason` — 1 test file
- field `reviewResultArtifact.AdmissionDecision` — 6 test files
- field `reviewResultArtifact.Capability` — 1 test file
- field `reviewResultArtifact.DowngradedCausalFindings` — 1 test file
- field `reviewResultArtifact.Lens` — 6 test files
- field `reviewResultArtifact.LineageID` — 5 test files
- field `reviewResultArtifact.Note` — 2 test files
- field `reviewResultArtifact.Path` — 2 test files
- field `reviewResultArtifact.Reference` — 2 test files
- field `reviewResultArtifact.SHA256` — 2 test files
- field `reviewResultArtifact.Schema` — 4 test files
- field `reviewResultArtifact.SelectedOrder` — 5 test files
- field `reviewResultArtifact.SubjectHash` — 4 test files
- field `reviewResultArtifact.TargetIdentity` — 3 test files
- field `reviewResultDryRun.AdmissionDecision` — 1 test file
- field `reviewResultDryRun.DowngradedCausalFindings` — 1 test file
- field `reviewResultDryRun.Lens` — 1 test file
- field `reviewResultDryRun.LineageID` — 1 test file
- field `reviewResultDryRun.Note` — 1 test file
- field `reviewResultDryRun.Operation` — 1 test file
- field `reviewResultDryRun.Schema` — 1 test file
- field `reviewResultDryRun.SubjectHash` — 1 test file
- field `reviewResultDryRun.Validation` — 1 test file
- func `RunReviewCaptureRefuter` — `review_facade.go`; 1 test file
- func `RunReviewCaptureResult` — `review_facade.go`; 29 test files
- func `RunReviewCaptureValidation` — `review_facade.go`; 6 test files
- func `canonicalProviderRoleResult` — 3 test files
- func `capturedCompactReviewView` — `review_last_event_closure.go`; 1 test file
- func `decodeAdmittedReviewerResult` — 1 test file
- func `decodeBoundAdmittedReviewerResult` — 2 test files
- func `decodeFacadeJSONBytes` — 2 test files
- func `discoverCapturedReviewerArtifacts` — `review_facade.go`, `review_last_event_closure.go`; 1 test file
- func `providerSHA256` — `review_next_transition.go`; 1 test file
- func `readCapturedProviderRefuterResult` — `review_facade.go`, `review_last_event_closure.go`
- func `readCapturedProviderTargetedValidatorResult` — `review_facade.go`
- func `reviewFullyDegradedCausalAdmissionNote` — 1 test file
- func `reviewProviderAdapter` — 2 test files
- func `reviewProviderAdmitRefuterRaw` — 1 test file
- func `reviewProviderAdmitTargetedValidatorRaw` — 1 test file
- func `reviewProviderCanonicalRefuterClaims` — 1 test file
- func `reviewProviderCaptureAdmittedRefuterResult` — 1 test file
- func `reviewProviderCaptureContinuation` — 1 test file
- func `reviewProviderCaptureRefuter` — `review_last_event_closure.go`
- func `reviewProviderCaptureRetry` — 2 test files
- func `reviewProviderCaptureRuntime` — `review_facade.go`, `review_last_event_closure.go`, `review_next_transition.go`, `review_status_contract.go`; 1 test file
- func `reviewProviderCloseTargetedValidatorRaw` — 1 test file
- func `reviewProviderConcreteEvidence` — 1 test file
- func `reviewProviderConcreteStrings` — 1 test file
- func `reviewProviderCorrectivePrompt` — 2 test files
- func `reviewProviderMaterialize` — 1 test file
- func `reviewProviderMaterializeEvidence` — 2 test files
- func `reviewProviderNewRefuterRequest` — 3 test files
- func `reviewProviderNewTargetedValidatorRequest` — `review_correction_context.go`; 2 test files
- func `reviewProviderRefuterClaims` — `review_last_event_closure.go`; 1 test file
- func `reviewProviderRefuterRequestContext` — 1 test file
- func `reviewProviderRefutesDeterministic` — 2 test files
- func `reviewProviderRoleContractFor` — 3 test files
- func `reviewProviderRoleEnvelopeFloor` — `review_lens_context.go`
- func `reviewProviderRolePrompt` — 3 test files
- func `reviewProviderTargetedValidatorCorrection` — `review_correction_context.go`; 3 test files
- func `reviewProviderTargetedValidatorEvidence` — `review_facade.go`; 2 test files
- func `reviewProviderTargetedValidatorKnownTopLevelJSON` — 1 test file
- func `reviewProviderValidateFailedRegression` — `review_facade.go`; 1 test file
- func `reviewRejectedResultClause` — 1 test file
- func `reviewRejectedResultPathComponent` — 1 test file
- func `reviewResultReference` — 1 test file
- func `reviewReviewerResultSlotOccupiedFailure` — 1 test file
- func `savedClaudeReviewAssignment` — 2 test files
- func `validateReviewerResultPayload` — 2 test files
- func `validateValidationInspection` — 1 test file
- func `writeReviewRejectedResult` — 1 test file
- type `ReviewerResultPayloadError` — 2 test files
- type `admittedReviewerResult` — 2 test files
- type `compactProviderRefuterResult` — 1 test file
- type `reviewProviderCaptureRefusedError` — 2 test files
- type `reviewProviderCaptureRetryable` — 1 test file
- type `reviewProviderEvidence` — 3 test files
- type `reviewProviderRefuterRequest` — 4 test files
- type `reviewProviderRole` — `review_facade.go`, `review_next_transition.go`
- type `reviewProviderRoleCaptureArtifact` — 1 test file
- type `reviewProviderTargetedValidatorRequest` — 2 test files
- type `reviewRejectedResultEnvelope` — 2 test files
- type `reviewRejectedResultMeta` — 1 test file
- type `reviewResultArtifact` — 7 test files
- type `reviewResultDryRun` — 2 test files
- var `errReviewProviderRefuterNotRequired` — `review_facade.go`, `review_last_event_closure.go`; 1 test file
- var `errReviewProviderRefuterResultNotCaptured` — `review_facade.go`, `review_last_event_closure.go`
- var `errReviewProviderTargetedValidatorResultNotCaptured` — `review_facade.go`
- var `reviewProviderAdapterFor` — 6 test files

### 4.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these. Defining file shown.

| Kind | Identifier | Defined in |
|---|---|---|
| const | `ReviewIntegrationContractV2` | `review_capabilities.go` |
| const | `reviewCapturePreflightCapability` | `review_incident.go` |
| const | `reviewCapturePreflightSchema` | `review_incident.go` |
| const | `reviewCaptureRefuterCaptureOperation` | `review_next_transition.go` |
| const | `reviewLensContextBudgetAction` | `review_lens_context.go` |
| const | `reviewLensContextEmptyPatchAction` | `review_lens_context.go` |
| const | `reviewLensContextRequestContext` | `review_request_context.go` |
| const | `reviewNextTransitionRefreshCommand` | `review_capabilities.go` |
| field | `ReviewTransitionArtifact.AdmissionDecision` | `review_next_transition.go` |
| field | `ReviewTransitionArtifact.Capability` | `review_next_transition.go` |
| field | `ReviewTransitionArtifact.Lens` | `review_next_transition.go` |
| field | `ReviewTransitionArtifact.LineageID` | `review_next_transition.go` |
| field | `ReviewTransitionArtifact.SHA256` | `review_next_transition.go` |
| field | `ReviewTransitionArtifact.Schema` | `review_next_transition.go` |
| field | `ReviewTransitionArtifact.SelectedOrder` | `review_next_transition.go` |
| field | `ReviewTransitionArtifact.SubjectHash` | `review_next_transition.go` |
| field | `ReviewTransitionArtifact.TargetIdentity` | `review_next_transition.go` |
| field | `facadeRefuterOutcome.FindingID` | `review_facade.go` |
| field | `facadeRefuterOutcome.Outcome` | `review_facade.go` |
| field | `facadeRefuterOutcome.ProofRefs` | `review_facade.go` |
| field | `facadeRefuterResult.RequestHash` | `review_facade.go` |
| field | `facadeRefuterResult.Results` | `review_facade.go` |
| field | `facadeReviewerResult.Evidence` | `review_facade.go` |
| field | `facadeReviewerResult.Findings` | `review_facade.go` |
| field | `facadeReviewerResult.Inspection` | `review_facade.go` |
| field | `facadeReviewerResult.SubjectHash` | `review_facade.go` |
| field | `facadeValidationCheck.Evidence` | `review_facade.go` |
| field | `facadeValidationCheck.Passed` | `review_facade.go` |
| field | `facadeValidationCheck.Regressions` | `review_facade.go` |
| field | `facadeValidationResult.CorrectionRegression` | `review_facade.go` |
| field | `facadeValidationResult.CorrectionTargetIdentity` | `review_facade.go` |
| field | `facadeValidationResult.FollowUps` | `review_facade.go` |
| field | `facadeValidationResult.OriginalCriteria` | `review_facade.go` |
| field | `facadeValidationResult.TargetedValidationRequestHash` | `review_facade.go` |
| field | `reviewCapturePreflightResult.ArtifactSubject` | `review_incident.go` |
| field | `reviewCapturePreflightResult.BaseTree` | `review_incident.go` |
| field | `reviewCapturePreflightResult.CandidateTree` | `review_incident.go` |
| field | `reviewCapturePreflightResult.Capability` | `review_incident.go` |
| field | `reviewCapturePreflightResult.ChangedPathManifest` | `review_incident.go` |
| field | `reviewCapturePreflightResult.Lens` | `review_incident.go` |
| field | `reviewCapturePreflightResult.LineageID` | `review_incident.go` |
| field | `reviewCapturePreflightResult.RepositoryRoot` | `review_incident.go` |
| field | `reviewCapturePreflightResult.Schema` | `review_incident.go` |
| field | `reviewCapturePreflightResult.SelectedOrder` | `review_incident.go` |
| field | `reviewCapturePreflightResult.TargetIdentity` | `review_incident.go` |
| field | `reviewImmutableRuntimePolicy.Transport` | `review_transport_capability.go` |
| field | `reviewLastEventClosureResult.Operation` | `review_last_event_closure.go` |
| field | `reviewLensAuthority.Binding` | `review_lens_context.go` |
| field | `reviewLensAuthority.Frozen` | `review_lens_context.go` |
| field | `reviewLensAuthority.Inspector` | `review_lens_context.go` |
| field | `reviewLensAuthority.RuntimeAgent` | `review_lens_context.go` |
| field | `reviewLensAuthority.Store` | `review_lens_context.go` |
| field | `reviewLensAuthority.Subject` | `review_lens_context.go` |
| field | `reviewLensContextBinding.Lens` | `review_lens_context.go` |
| field | `reviewLensContextBinding.Lineage` | `review_lens_context.go` |
| field | `reviewLensContextBinding.Order` | `review_lens_context.go` |
| field | `reviewLensContextBinding.Revision` | `review_lens_context.go` |
| field | `reviewLensContextBinding.Target` | `review_lens_context.go` |
| field | `reviewLensContextDeps.close` | `review_lens_context.go` |
| field | `reviewLensContextDeps.inspect` | `review_lens_context.go` |
| field | `reviewLensContextDeps.prepare` | `review_lens_context.go` |
| func | `authorizeReviewAuthorityMutation` | `review_kill_switch.go` |
| func | `closeCorrectionOnCapturedValidator` | `review_last_event_closure.go` |
| func | `closeReviewOnLastCapturedLens` | `review_last_event_closure.go` |
| func | `compactReviewInputFromView` | `review_facade.go` |
| func | `discoverCompactFacadeReview` | `review_facade.go` |
| func | `encodeReviewJSON` | `review.go` |
| func | `facadePayloadHash` | `review_facade.go` |
| func | `facadeSevere` | `review_facade.go` |
| func | `facadeValueHash` | `review_facade.go` |
| func | `newCorrectionCapturedValidatorClosure` | `review_last_event_closure.go` |
| func | `newReviewFlagSet` | `review.go` |
| func | `parseReviewFlags` | `review.go` |
| func | `prepareCompactReviewerResults` | `review_facade.go` |
| func | `readFacadeBytes` | `review_facade.go` |
| func | `resolveOpaqueReviewRepositoryRoot` | `review_incident.go` |
| func | `resolveReviewLensAuthority` | `review_lens_context.go` |
| func | `reviewCaptureResultCommandName` | `review_next_transition.go` |
| func | `reviewCorrectionContextBudgetRefusal` | `review_correction_context.go` |
| func | `reviewFlagWasProvided` | `review_operation_contract.go` |
| func | `reviewFrozenRequestContext` | `review_request_context.go` |
| func | `reviewHelpRequested` | `review.go` |
| func | `reviewImmutableRuntimeCapability` | `review_transport_capability.go` |
| func | `reviewLastCapturedLensClosureSuperseded` | `review_last_event_closure.go` |
| func | `reviewLensContextBlock` | `review_lens_context.go` |
| func | `reviewLensContextCleanup` | `review_lens_context.go` |
| func | `reviewLensContextDependencies` | `review_lens_context.go` |
| func | `reviewLensContextGeneratedSummaryFor` | `review_lens_context.go` |
| func | `reviewLensContextInspectionFailure` | `review_lens_context.go` |
| func | `reviewLensContextOmitsContent` | `review_lens_context.go` |
| func | `reviewLensContextParseNumstat` | `review_lens_context.go` |
| func | `reviewLensContextRefusal` | `review_lens_context.go` |
| func | `reviewLensContextRuntimeBudget` | `review_lens_context.go` |
| func | `reviewOpaqueContextCause` | `review_incident.go` |
| func | `reviewPreflightError` | `review_operation_contract.go` |
| func | `reviewPreflightRefusal` | `review_operation_contract.go` |
| func | `reviewProviderCaptureBudgetRefusal` | `review_correction_context.go` |
| func | `reviewRuntimeWithImmutableTransport` | `review_transport_capability.go` |
| method | `facadeRefuterResult.native` | `review_facade.go` |
| method | `facadeReviewerResult.nativeLensResult` | `review_facade.go` |
| method | `facadeValidationResult.compact` | `review_facade.go` |
| method | `reviewLensCandidateInspector.FrozenCandidateContext` | `review_lens_context.go` |
| type | `ReviewTransitionArtifact` | `review_next_transition.go` |
| type | `facadeRefuterResult` | `review_facade.go` |
| type | `facadeReviewerResult` | `review_facade.go` |
| type | `facadeValidationResult` | `review_facade.go` |
| type | `reviewCapturePreflightResult` | `review_incident.go` |
| type | `reviewLastEventClosureResult` | `review_last_event_closure.go` |
| type | `reviewLensContextBinding` | `review_lens_context.go` |
| type | `reviewLensContextDeps` | `review_lens_context.go` |
| var | `errReviewTargetedValidationInconclusive` | `review_facade.go` |
| var | `reviewPreflightCaptureBindingMismatchReason` | `review_operation_contract.go` |
| var | `reviewPreflightProviderCaptureRefusedReason` | `review_operation_contract.go` |
| var | `reviewPreflightSlotOccupiedReason` | `review_operation_contract.go` |

### 4.3 File names and build tags

No file of the unit has a build constraint; keep every name, because the
refusal and deadcode baselines key entries by file (4.5).

### 4.4 Names declared by test files

Non-test code must not declare: every name starting with `contractR6`
(`contractR6SHA`, `contractR6ErrorText`, `contractR6Git`, `contractR6Repo`,
`contractR6Snapshot`, `contractR6CaptureResultUsage`, `contractR6RoleUsage`,
`contractR6Adapter`, `contractR6Keys`, `contractR6ReferenceLiteral`), every
`Test…` name, the helpers of the existing tests around the unit (section 5)
and the package-wide list in `docs/specs/go/cli-r8.md` §4.4.
`go vet ./internal/cli` reports any collision.

### 4.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** lists three entries of
  `review_provider_roles.go`: `reviewProviderAdmissionError.Error`,
  `reviewProviderAdmissionError.Unwrap`, and
  `reviewProviderCloseTargetedValidatorRaw`. They may stay unreachable; any
  other new unreachable function fails the ratchet.
- **Refusal ratchet.** Frozen literals for `review_artifact.go` (5), each the
  exact literal of an `errors.New`/`fmt.Errorf` site in that file:

```text
capture binding does not match the current reviewing authority under repository %q; verify the frozen lineage, target, lens, and order for that repository, or re-run with --cwd set to the repository where the review was started
captured reviewer result does not contain the exact provider-owned subject
captured reviewer result no longer satisfies its admission record
input contains multiple JSON values
review capture-result with --repository-context requires --expected-revision
```

  No frozen entries for the other six files. By-design markers today:
  `review_provider_roles.go` 29 (19 `operator-knowledge`, 10 `world-action`),
  `review_provider_role_capture.go` 2 (`operator-knowledge`: the missing
  `--agent` and `--request-hash` refusals), `review_provider.go` 4 (2 and 2),
  `review_provider_runtime.go` 3 (`world-action`), `review_artifact.go` 8
  (2 `operator-knowledge`, 6 `world-action`), none in
  `review_provider_correction.go` and `review_rejected_result.go`.
  **Field-carried refusals**: `review_artifact.go` assigns the two payload
  pre-check messages to the `Message` field of `ReviewerResultPayloadError`;
  they count against the package ceiling of 70. Do not add more.
- **Named review continuations**: every literal naming an `lsh review <verb>`
  must name a dispatched verb and only flags its `--help` lists (status with
  `--cwd`, `--contract`, `--agent`, `--lineage`, `--next-transition`; start
  with `--lineage`; schema; mode disable with `--scope`, `--cwd`).
- **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**: the
  continuation must insert the runtime from a variable, never a literal
  `--agent claude-code`. **`TestSourceStringsHaveNoRetiredWorkflowText`**
  applies. Both skip `_test.go`.
- **`TestEveryDocumentedSchemaIdentityIsImplemented`**: no identity of
  `docs/review-integration.md` is carried only by this unit.
- **Published-contract digests**: 1.3.
- `internal/gofmtcheck` requires gofmt-clean files.

## 5. Tests

Existing tests around the unit: `review_artifact_test.go`,
`review_capture_result_lifecycle_test.go`,
`review_capture_refusal_envelope_test.go`,
`review_capture_validation_budget_preflight_test.go`,
`review_capture_validation_retry_test.go`, `review_captured_lens_helper_test.go`,
`review_provider_test.go`, `review_provider_roles_test.go`,
`review_provider_role_materialize_test.go`, `review_provider_correction_test.go`,
`review_provider_runtime_model_test.go`,
`review_provider_artifact_contract_test.go`,
`review_rejected_disposition_test.go`, and the source scans of 4.5.

Added: `internal/cli/cli_r6_contract_test.go` (12 tests,
`TestContractR6…`): the 31 distinct contract digests; the exact usage of
the three commands, help and parser errors; every capture-result and role
capture argument refusal, the runtime refusals and the missing-lineage
refusals in a temporary repository, which stays unchanged; payload pre-checks
and strict decoding; evidence, regression and inspection rules; refuter claim
selection, canonicalization and result admission with exact JSON; role
contracts and exact prompts; the retry table with a fake adapter; adapter
model/effort resolution under a temporary `HOME` with a written
`state.json`; rejected-result path, modes and content; the artifact, dry run
and role-capture JSON and the result reference.

### Not pinned by a test

- Successful capture-result, capture-refuter and capture-validation runs, the
  closure output, the slot-occupied capture path and the opaque
  repository-context refusals: each needs a started compact review with a
  frozen candidate; the existing lifecycle tests cover them.
- `reviewProviderMaterialize` and `reviewProviderMaterializeEvidence` (need a
  frozen snapshot and the lens-context inspector).
- Targeted validator admission end to end and
  `reviewProviderCaptureAdmittedTargetedValidatorResult`.
- The lens-result echo policy of `reviewProviderAdmitRaw`.
- The 600-second role capture timeout firing.

## 6. Defects and oddities (pinned as-is)

1. **`--agent` is trimmed** before the runtime check, so a padded
   ` claude-code ` passes it.
2. **An unknown lens resolves no model**: `reviewProviderAdapter` for a lens
   outside the four names (or with no lens) leaves model and effort empty,
   although `savedClaudeReviewAssignment`'s comment promises a reviewer never
   runs without a model.
3. **`reviewArtifactAfterLstat` and `syncReviewerArtifactDirectory` are unused
   package variables.**
4. **`reviewProviderRoleCaptureTimeout` is described as a test seam but no test
   reassigns it.**
5. **The payload pre-check passes non-JSON**; only emptiness and a raw
   `<task_result>` envelope are caught there.
6. **`validateValidationInspection` accepts unknown statuses.**
7. **Rejected-result path components may be `.` or `..`** because dots are
   allowed characters: a lineage of exactly `..` makes the file land in
   `<git common dir>/lsh/` instead of a lineage directory (`filepath.Join`
   cleans the path). Lineages issued by START never have that shape.
8. **The probe-unavailable note is appended to every refuter outcome**,
   including `refuted`.
9. **Three deadcode-baseline entries** in `review_provider_roles.go` are
   unreachable production code kept on purpose.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capture_refusal_envelope_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capture_result_lifecycle_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capture_validation_budget_preflight_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capture_validation_retry_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_captured_lens_helper_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_provider_artifact_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_provider_correction_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_provider_role_materialize_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_provider_roles_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_provider_runtime_model_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_provider_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_rejected_disposition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
