# K6: compatibility tests in internal/cli

Unit K6 rewrites, clean-room, fourteen inherited test files of `internal/cli` (package `cli`, internal tests) listed
in the "Keep and rewrite" table of `test-triage.md`. A writer builds the new files from this document alone; then the
originals are deleted in the same commit. Every scenario, table row and assertion below has to survive.

**Snapshot.** Branch `feat/own-license-rewrite` at `8f17ce661`. All 44 test functions in scope pass today, with 26
subtests (`go test -count=1 -v -run '^(<names>)$' ./internal/cli`, about 7 s). One test skips under `-short`.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Local helpers | Proposed new file |
|---|---:|---:|---|---|
| review_capabilities | 443 | 10 (5 rows) | 3 + 1 const | `compat_capabilities_test.go` |
| review_capabilities_start_inputs | 144 | 2 (1 subtest, 3 rows) | 3 vars | `compat_capabilities_test.go` |
| review_provider_artifact_contract | 666 | 11 | 2 | `compat_contract_pins_test.go` (10 tests), `compat_published_schema_test.go` (1 test, 1 helper) |
| review_published_schema_conformance | 148 | 3 | 2 | `compat_published_schema_test.go` |
| review_status_selectorless_untracked_schema | 38 | 1 | 0 | `compat_published_schema_test.go` |
| review_status_version_boundaries | 42 | 1 (4 subtests) | 0 | `compat_published_schema_test.go` |
| review_status_contract | 101 | 2 | 5 (3 dead) | `compat_status_test.go` |
| review_frozen_manifest_binding | 190 | 2 (2 subtests) | 3 | `compat_status_test.go` |
| review_consent_envelope_bytes | 60 | 1 (3 subtests) | 0 | `compat_consent_envelope_test.go` |
| review_consent_runtime_identity | 107 | 3 (4 subtests) | 0 | `compat_consent_envelope_test.go` |
| review_newer_authority | 58 | 2 | 0 | `compat_authority_history_test.go` |
| review_repair_issue2995 | 246 | 3 (5 subtests) | 1 | `compat_authority_history_test.go` |
| review_validator_digest_continuity | 55 | 1 (2 subtests) | 0 | `compat_authority_history_test.go` |
| install_claude_command_namespace | 83 | 2 | 1 | `compat_claude_commands_test.go` |
| **total** | **2,381** | **44** | | 7 new files |

No file named `compat_*_test.go` exists in `internal/cli` today, and no other spec proposes one. Every new file is
`package cli` (internal: the tests touch unexported identifiers).

**Names.** Keep every `Test…` name unchanged: the originals go in the same commit, so reuse compiles, and
`docs/specs/go/cli-r5.md` names `TestReviewConsentEnvelopeSerializedBytesUnchanged`. Local helper names are free
**except seven that kept files call** (see "Cross-file dependencies"); keep those with the exact signature.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`; "Error" means `t.Errorf` (record and continue). Everything is Fatal unless this
  spec says Error. Only `install_claude_command_namespace` uses Error (three checks).
- "Reject" for a schema means `schema.Validate(document)` returns a non-nil error; "accept" means nil.
- Paths to published data are relative to the package directory: `../../contracts/review-integration/...` joined with
  `filepath.Join`. Read with `os.ReadFile`; Fatal on error.
- `V2` below means `ReviewIntegrationContractV2` = `lsh.review-integration/v2`. `URL(v, f)` means
  `https://lsh.dev/contracts/review-integration/<v>/schemas/<f>`.
- `jsonschema` is `github.com/santhosh-tekuri/jsonschema/v6`.
- No test sets `t.Parallel`. Tests that call `reviewEnabledHome` use `t.Setenv` and cannot run in parallel.

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `ReviewIntegrationCapabilitiesSchemaV21` … `V26` | `lsh.review-integration.capabilities/v2.1` … `/v2.6` |
| `ReviewIntegrationCapabilitiesSchemaIDV2`, `IDV21` … `IDV26` | `URL(v2, capabilities.schema.json)`, `URL(v2, capabilities-v2.1.schema.json)` … `capabilities-v2.6.schema.json` |
| `ReviewIntegrationStartSchemaV3` / `V4` (= `ReviewIntegrationStartSchema`) | `lsh.review-integration.start/v3` / `start/v4` |
| `ReviewIntegrationStartSchemaIDV3` / `IDV4` | `URL(v2, start.schema.json)` / `URL(v2, start-v4.schema.json)` |
| `ReviewIntegrationStatusSchemaV5` … `V9` | `lsh.review-integration.status/v5` … `/v9` |
| `ReviewIntegrationStatusSchemaIDV3`, `IDV4` … `IDV9` | `URL(v2, status.schema.json)`, `URL(v2, status-v4.schema.json)` … `status-v9.schema.json` |
| `ReviewIntegrationConsentSchemaV3`; `IDV2` / `IDV3` | `lsh.review-integration.consent/v3`; `URL(v2, consent.schema.json)` / `URL(v2, consent-v3.schema.json)` |
| `ReviewIntegrationFailureSchemaIDV2`, `ReviewIntegrationOperationSchemaIDV2`, `ReviewIntegrationRepairSchemaIDV2` | `URL(v2, failure.schema.json)`, `URL(v2, operation.schema.json)`, `URL(v2, repair.schema.json)` |
| `ReviewIntegrationOperationSchemaV2`, `ReviewIntegrationRepairSchemaV2`, `ReviewIntegrationProjectionSchema` | `lsh.review-integration.operation/v2`, `lsh.review-integration.repair/v2`, `lsh.review-integration.projection/v1` |
| `reviewtransaction.AuthorityRepairAssessmentSchema` / `…SchemaID` | `lsh.review-authority-repair-assessment/v1` / `URL(v1, authority-repair-assessment.schema.json)` |
| `reviewtransaction.CorrectionPlanRequestSchemaID` | `URL(v1, correction-plan-request.schema.json)` |
| `reviewResultArtifactSchema` | `lsh.review-result-artifact/v2` |
| `reviewNextTransitionRefreshCommand` | `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition` |
| `reviewAcknowledgedSchema` | `lsh.review-acknowledged/v1` |
| `reviewAuthorityNewerReleaseCode` | `review_authority_newer_release` |
| `reviewCorrectionContextBudgetCode` | `correction_context_budget_exceeded` |
| `reviewNextTransitionCollect` | `collect` |
| `reviewtransaction` states / constants | `StateReviewing` = `reviewing`, `StateApproved` = `approved`, `StateCorrectionRequired` = `correction_required`, `StateValidating` = `validating`, `RiskReasonProcessBoundary` = `process_boundary`, `RiskReasonProcessScanLimit` = `process_scan_limit`, `ArtifactAdmissionCompleted` = `completed`, `GatePreCommit` = `pre-commit`, `AuthorityRepairUnsupported` = `unsupported`, `CompactReclaimCommitted` = `committed`, `ValidationInspectionCompleted` = `completed`, `TargetCurrentChanges` = `current-changes` |
| `model.AgentClaudeCode`, `model.ComponentSDD` | `claude-code`, `sdd` |

Production entry points (all in non-test files unless noted): `RunReview(args, stdout) error` (`review_facade.go`),
`RunReviewCapabilities` (`review_capabilities.go`), `RunReviewCaptureResult` (`review_artifact.go`),
`buildReviewCapabilities`, `validateReviewIntegrationContract`, `validReviewCapabilitySHA256` (true only for
`sha256:` + 64 hex), the seams `AppVersion`, `reviewCapabilitiesExecutablePath`, `reviewCapabilitiesBuildInfoReader`
(`review_capabilities.go`), `encodeReviewJSON` (`review.go`), `reviewAcknowledgedResult` (`review_last_event_closure.go`),
`frozenManifestDigestForProjection` (`review_status_contract.go`), `validateCorrectionReleaseContinuation`
(`review_operation_contract.go`), `reviewRepositoryContextResolutionFailure` (`review_incident.go`),
`facadeValidationResult.compact` (`review_facade.go`), `reviewProviderTargetedValidatorEvidence`
(`review_provider_roles.go`), `RunSync` (`sync.go`), `backup.UserHomeDirFn`, `state.Write`. Two "entry points" are
test-only wrappers in kept files: `RunInstall` (`run_install_test.go`) and `RunReviewStatus`
(`review_context_entrypoints_test.go`, the status command bound to `context.Background()`).

## Shared dependencies (not part of K6; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes `HOME`/`USERPROFILE` for the whole package, stubs engram downloads and codegraph installs. Tests that do not call `reviewEnabledHome` run under that sandbox HOME. |
| `reviewEnabledHome(t) string`, `initReviewCLIRepo(t) string`, `runReviewCLIGit(t, repo, args...) string`, `reviewCLIAuthorityRoot(t, repo) string`, `writeReconcileCLIRecord(t, repo, state) string`, `decodeStrictReviewJSON(t, payload, target)`, `decodeReviewIntegrationFailure(t, payload) ReviewIntegrationFailure`, `stubReviewConsole(t, interactive, answer) *bytes.Buffer`, `startFacadeReviewResult(t, repo, lineage) ReviewFacadeStartResult` | `testhelpers_test.go` (K0) | Specified in `tests-k0.md`. `initReviewCLIRepo`: one commit `base` with `tracked.txt` = `base\n`. `reviewEnabledHome`: fresh HOME with review mode on. `reviewCLIAuthorityRoot`: `<git-common-dir>/lsh/review-transactions`. `writeReconcileCLIRecord`: writes the state as a v2 record at `<root>/v2/<lineage>/review-state.json` with the revision of `CompactRevisionForState`. `decodeStrictReviewJSON` refuses unknown fields. `decodeReviewIntegrationFailure` decodes strictly and Fatals unless `Validate()` passes. |
| `writeReviewStartCandidate(t, repo, path, contents, mode)`, `writeUndeclaredWorkspaceFile(t, repo, path, contents, mode)`, `boundNegotiatedStartArgs(t, args) []string`, `runNegotiatedReviewStart(t, repo, lineage) ReviewIntegrationStartResult` | `review_start_contract_test.go` (e2e unit) | `writeReviewStartCandidate` writes the file and `git add`s it when it was untracked. `writeUndeclaredWorkspaceFile` writes without adding. `boundNegotiatedStartArgs` appends `--target <snapshot identity>` and `--projection workspace` (unless given). |
| `compileWholeNativeStatusSchema(t, name) *jsonschema.Schema`, `reviewSchemaRegexpEngine` | `review_next_transition_test.go` (e2e unit) | Adds every `v1/schemas/*.schema.json` and `v2/schemas/*.schema.json` under its own `$id`, uses `reviewSchemaRegexpEngine`, compiles `URL(v2, name)`. |
| `startLowRiskFacadeReview(t, repo) string` | `review_lock_contention_test.go` (helper file) | Writes `docs/ordinary-guide.md` with 129 lines `ordinary documentation line 001` … `129`, runs a bound negotiated START, Fatals unless risk `low`, state `approved`, action `closed`; returns the lineage. |
| `assertApprovedCompactAuthorityBurned(t, store, lineage)`, `captureCleanCLIReviewerResult(t, repo, started, order, stdout)` | `review_last_event_closure_test.go` (e2e unit) | The first acknowledges a pending approval if any, then requires `v2/<lineage>`, `effect-markers/v1/<lineage>` and `incidents/<lineage>` to be absent. The second captures a zero-finding reviewer result for `order`, writing the CLI output to `stdout`. |
| `staleManagedReviewerAssets(t, home)` | `review_asset_provenance_test.go` (e2e unit) | Records managed asset digest `sha256:stale` in the home's install state. |
| `seedHistoricalApprovalForRepo(t, repo, lineage, extra...)` (fixture with field `Record`) | `review_legacy_start_test_helper_test.go` (helper file) | |
| `runConsentRelayStart(t, args) *bytes.Buffer`, `decodeConsentQuestion(t, payload) ReviewIntegrationConsentResult` | `review_consent_relay_test.go` (e2e unit) | The first Fatals unless `RunReview` succeeds. The second decodes strictly. |
| `explicitFrozenReviewingStatus(t, repo, lineage) ReviewTargetStatusResult`, `createFrozenReviewingStatusRecord(t, repo, lineage, target) (CompactStore, CompactRecord)`, `frozenReviewingStatusFixture(t, kind, intended) (string, CompactStore, CompactRecord)` | `review_frozen_status_test.go` (e2e unit) | `explicitFrozenReviewingStatus` runs `status --contract V2 --next-transition --cwd <repo> [--lineage <l>]` and decodes strictly. `createFrozenReviewingStatusRecord` persists a reviewing record through the atomic START (policy hash `sha256:` + 64 `1`, lenses by risk). `frozenReviewingStatusFixture(current-changes)` calls `reviewEnabledHome` itself, writes `service-token.ts` = `export const token = 'frozen'\n`, lineage `frozen-status-current-changes`. |
| `admittedReviewerResultForTest(t, repo, record, lens, order) facadeReviewerResult` | `review_artifact_test.go` (e2e unit) | A completed-inspection result over every frozen path, no findings. |
| `startFacadeReview(t, repo) ReviewFacadeStartResult` | `review_test_helpers_test.go` (helper file) | Atomic facade START of the current changes, default lineage. |
| `retireCompactAuthorityForReviewRepairTest(t, store, record) []byte`, `authorityDispositionAuthorization(plan) string` | `review_repair_test.go` (e2e unit) | The first rewrites both snapshot identities with the retired formula and rebinds the revision, on disk. The second builds the `lsh.review-disposition-authorization/v1` text block from the plan. |
| `installTestHome(t) string` | `testhome_test.go` (owner-written) | Temp home; stubs `osUserHomeDir`, `runCommand`, `cmdLookPath`. |
| `mustWriteFile(t, path, data)` | `sync_test.go` (kept) | `MkdirAll` 0755 then write 0644. |
| `containsPath(paths, want) bool` | `run_component_paths_test.go` (kept) | Exact string membership. |

Several of these hosts are themselves e2e or helper files that later units rewrite. Whichever unit lands later keeps
these names, or moves them to a shared fixture file.

---

## File 1: `compat_capabilities_test.go`

Replaces `review_capabilities` and `review_capabilities_start_inputs`. Theme: the capabilities advertisement stays
exactly what released callers negotiate, and the released v2.1-v2.6 artifacts stay readable.

### Local helpers (names free)

1. **Fixture executable content** constant: `lsh capability fixture\n` (23 bytes). Its SHA-256 is
   `791761388a9a3359bda389087bde52a99c00d1b192c2dc1778d9a4a94548fb50`.
2. **Capabilities schema validator** `(t, name, id string, fixture []byte) *jsonschema.Schema`:
   - New compiler with the **default** regexp engine (not `reviewSchemaRegexpEngine`).
   - Add three resources, each decoded with `json.Unmarshal` into `any`: `v1/schemas/capabilities-v1.4.schema.json`
     at `URL(v1, capabilities-v1.4.schema.json)`; `v2/schemas/capabilities-v2.3.schema.json` at
     `URL(v2, capabilities-v2.3.schema.json)`; `v2/schemas/<name>` at `id`. When `name` is the v2.3 file, the third
     replaces the second (same bytes); add it once.
   - Compile `id`, decode `fixture` into `any`, validate. Fatal `<name> rejected fixture: <err>` on rejection.
     Return the compiled schema.
3. **Capability identity stub** `(t, executable string)`: saves and later restores `AppVersion`,
   `reviewCapabilitiesExecutablePath`, `reviewCapabilitiesBuildInfoReader` (the original returns a restore func that
   callers defer; `t.Cleanup` is equivalent). Sets `AppVersion` = `2.1.7-test`; the executable path seam returns
   `executable`, nil; the build-info seam returns `&debug.BuildInfo{GoVersion: "go1.25.10", Main: {Path:
   "github.com/gentleman-programming/gentle-ai/v3", Version: "v2.1.7"}, Settings: [vcs=git,
   vcs.revision=0123456789abcdef0123456789abcdef01234567, vcs.time=2026-07-15T18:00:00Z, vcs.modified=false]}`, true.
4. **`findCapabilityForbiddenField(value any, forbidden map[string]struct{}) string`**: keep this name and signature
   (two kept files call it). Recursive walk of a decoded JSON value: for an object, for each key, if
   `strings.ToLower(key)` is in `forbidden`, return the key as written; else recurse into the child and return any
   non-empty result. For an array, recurse into each element. Anything else returns `""`.
5. **START input features** (package vars in the original; may be locals):
   - start inputs: `{start_agent_escalation, supported, requires [risk_reasons]}`,
     `{start_request_context, supported, requires [compact_v2_authority]}`;
   - preflight: `{start_options_preflight, supported, requires [native_next_transition, start_agent_escalation,
     start_request_context]}`;
   - lens selection: `{start_lens_selection, supported, requires [start_options_preflight]}`.

### Test: `TestReviewCapabilitiesV23ArtifactRemainsReadable`

Rule: the released v2.3 capabilities artifact decodes into the live type and validates against its schema; that
schema still refuses an unknown required feature.

Data: `v2/fixtures/capabilities-v2.3.fixture.json`. Steps and assertions:
1. `json.Unmarshal` (lenient) into `ReviewCapabilitiesResult`.
2. `Bootstrap` non-nil and `Bootstrap.Command` does not contain ` --agent ` (spaces on both sides).
3. `Schema` = `…capabilities/v2.3`; `Protocol` = `{Major 2, Minor 3}`; `Bootstrap.Command` =
   `reviewNextTransitionRefreshCommand`.
4. `Schemas` contains `lsh.review-integration.start/v4` and does not contain `lsh.review-integration.start/v3`.
5. Validator helper with `capabilities-v2.3.schema.json`, `IDV23`, the fixture bytes.
6. Decode the fixture again into `map[string]any`; set `features.optional[0].requires` = `["unknown_required_feature"]`;
   the returned schema must reject it.

### Test: `TestReviewCapabilitiesV26AdvertisementIsCurrent`

Rule: the live advertisement is the additive v2.6 surface.

`RunReview(["capabilities", "--contract", V2])` succeeds; `json.Unmarshal` into `ReviewCapabilitiesResult`.
Assertions: `Schema` = `…capabilities/v2.6`; `Protocol` = `{2, 6}`; `Schemas` contains status `v5`, `v6`, `v7`, `v8`,
`lsh.review-intended-untracked-selection/v1`, `start/v4`, `consent/v3`; `Schemas` contains none of
`…capabilities/v2.3`, `/v2.4`, `/v2.5`. Then the validator helper with `capabilities-v2.6.schema.json`, `IDV26`, the
output bytes.

### Test: `TestReviewCapabilitiesV26DoesNotAnnounceLegacyV1`

Rule: legacy v1 is gone from v2.6, the v2.6 schema refuses it, and negotiating v1 is refused.

1. `RunReview(["capabilities", "--contract", V2])` succeeds. Decode into `map[string]any` (`raw`);
   `compatibility` = `raw["compatibility"]` as an object.
2. `compatibility` has no `legacy_window` key. `compatibility.modes` deep-equals `["compact-v2"]`.
3. Decode the same bytes into `ReviewCapabilitiesResult`; no feature in `Features.Mandatory` + `Features.Optional` is
   named `legacy_v1_target_scoped_read_only`; `len(Features.Mandatory)` = 6.
4. The output text contains neither `legacy-v1` nor `legacy_v1`.
5. `result.Validate()` is nil.
6. Validator helper with `capabilities-v2.6.schema.json`, `IDV26`.
7. Set `compatibility.legacy_window` = `{"mode": "legacy-v1", "state": "active", "read_only": true,
   "deprecation_started": true, "removal": "not-scheduled", "minimum_compatibility_releases": 1}`; schema rejects
   `raw`.
8. Delete `legacy_window`; set `compatibility.modes` = `["compact-v2", "legacy-v1"]`; schema rejects `raw`.
9. `RunReview(["capabilities", "--contract", "lsh.review-integration/v1"])` into a fresh buffer: the error is non-nil
   **and** `decodeReviewIntegrationFailure(buffer).Code` = `unsupported_contract`.
10. `RunReviewCapabilities(["--contract", "lsh.review-integration/v1"], io.Discard)`: the error is non-nil and its text
    contains `--contract lsh.review-integration/v2`.

### Test: `TestReviewCapabilitiesV22ArtifactRemainsReadable`

Data: `v2/fixtures/capabilities-v2.2.fixture.json`. Decode only `schema` (string) and `protocol`
(`ReviewCapabilitiesProtocol`) into a small struct. Assert `schema` = `…capabilities/v2.2` and protocol `{2, 2}`. Then
the validator helper with `capabilities-v2.2.schema.json`, `IDV22`, the fixture bytes.

### Test: `TestReviewCapabilitiesV21ArtifactRemainsReadable`

Same as above with `capabilities-v2.1.fixture.json`, `…capabilities/v2.1`, `{2, 1}`, `capabilities-v2.1.schema.json`,
`IDV21`.

### Test: `TestReviewCapabilitiesContractValidationIsExactAndReadOnly` (5 rows)

Rule: the contract match is exact, and the capabilities command writes nothing.

Table over `validateReviewIntegrationContract(contract)`, one subtest per row; Fatal when `(err != nil)` differs:

| subtest | contract | error expected |
|---|---|---|
| `native Git` | `lsh.review-integration/v2` | no |
| `retired v1` | `lsh.review-integration/v1` | yes |
| `empty` | `` | yes |
| `future major` | `lsh.review-integration/v3` | yes |
| `surrounding whitespace` | one space + `lsh.review-integration/v2` | yes |

Then: create `outside := t.TempDir()`; `RunReview(["capabilities", "--contract", V2])` succeeds; `json.Unmarshal`
into `ReviewCapabilitiesResult` succeeds, `Contract` = V2, `Schema` = `…capabilities/v2.6`. `os.ReadDir(outside)`
succeeds and returns 0 entries. (The original never passes `outside` to the command; keep the check as is. A
stronger read-only check is fine to add.)

### Test: `TestReviewCapabilitiesAdvertisesOnlyNativeSurface`

Setup: write `<t.TempDir()>/lsh-fixture` with the fixture executable content, mode 0755; apply the identity stub with
that path. `RunReviewCapabilities(["--contract", V2])` succeeds; `json.Unmarshal` into `ReviewCapabilitiesResult`.

Assertions:
1. `Operations` equals exactly, in order: `review.capabilities`, `review.repair`, `review.start`, `review.status`,
   `review.validate`. `Gates` equals exactly `post-apply`, `pre-commit`, `pre-push`, `pre-pr`, `release`.
   `Projections` equals exactly `staged`, `workspace`.
2. `Schemas` contains each of: `lsh.review-result-artifact/v2`, `lsh.review-integration.operation/v2`,
   `lsh.review-integration.start/v4`, `lsh.review-integration.status/v5`, `lsh.review-integration.projection/v1`,
   `lsh.review-integration.repair/v2`, `lsh.review-authority-repair-assessment/v1`.
3. `Bootstrap` non-nil; `Command` = `lsh review status --cwd <repo> --contract lsh.review-integration/v2
   --next-transition`; `RequiredFeature` = `native_next_transition`; `UnsupportedOutcome` = `unsupported-capability`;
   `ParentOnly` true; `len(TargetSelectorVariants)` = 4.
4. `Operations` does not contain `review.capture_result`.
5. `Executable.Evidence` = `self-reported`; `Executable.Verification` = `compare-with-published-manifest`;
   `Executable.SHA256` = `sha256:791761388a9a3359bda389087bde52a99c00d1b192c2dc1778d9a4a94548fb50`.
6. Decode the output into `any`; `findCapabilityForbiddenField` with the set `model`, `provider`, `profile`, `cwd`,
   `repository`, `store_path`, `executable_path` returns `""` (else Fatal naming the field).

### Test: `TestReviewCapabilitiesFeatureRequirementsAreExplicit`

Setup as in the previous test (executable file + identity stub). `buildReviewCapabilities()` returns no error.
`Features.Mandatory` deep-equals, in this order (all `Supported` true; `Requires` is an empty non-nil slice where
shown as `[]`):

| # | name | requires |
|---:|---|---|
| 1 | `compact_v2_authority` | `[]` |
| 2 | `immutable_snapshot` | `[]` |
| 3 | `repository_independent_capabilities` | `[]` |
| 4 | `restart_safe_projection` | `target_scoped_status` |
| 5 | `target_scoped_status` | `repository_independent_capabilities` |
| 6 | `uniform_failure_envelope` | `repository_independent_capabilities` |

`Features.Optional` deep-equals, in this order (all supported):

| # | name | requires (in order) |
|---:|---|---|
| 1 | `base_ref_workspace_overlay` | `immutable_snapshot`, `restart_safe_projection` |
| 2 | `bounded_process_waits` | `uniform_failure_envelope` |
| 3 | `classified_authority_repair` | `native_next_transition`, `uniform_failure_envelope` |
| 4 | `native_frozen_candidate_context` | `immutable_snapshot` |
| 5 | `native_low_risk_verification` | `compact_v2_authority` |
| 6 | `native_next_transition` | `target_scoped_status` |
| 7 | `opaque_repository_context` | `compact_v2_authority`, `native_next_transition` |
| 8 | `provider_artifact_admission` | `compact_v2_authority`, `native_frozen_candidate_context`, `opaque_repository_context` |
| 9 | `provider_targeted_validation_request` | `compact_v2_authority`, `native_next_transition` |
| 10 | `recovered_correction_evidence` | `compact_v2_authority`, `provider_targeted_validation_request` |
| 11 | `risk_reasons` | `repository_independent_capabilities` |
| 12 | `scope_change_diagnostics` | `uniform_failure_envelope` |
| 13 | `start_agent_escalation` | `risk_reasons` |
| 14 | `start_lens_selection` | `start_options_preflight` |
| 15 | `start_options_preflight` | `native_next_transition`, `start_agent_escalation`, `start_request_context` |
| 16 | `start_request_context` | `compact_v2_authority` |
| 17 | `validating_result_reopen` | `compact_v2_authority`, `provider_artifact_admission` |
| 18 | `provider_bound_native_git_context` | `native_frozen_candidate_context`, `opaque_repository_context`, `provider_artifact_admission` |
| 19 | `provider_submission_descriptors` | `native_next_transition`, `opaque_repository_context`, `provider_targeted_validation_request` |

Then set `Features.Optional` to the single element at index 3 (`native_frozen_candidate_context`, slice `[3:4]`);
`result.Validate()` must return an error ("incomplete optional feature surface").

### Test: `TestReviewIntegrationDocumentationMatchesRuntimeContract`

Reads `../../docs/review-integration.md` (a doc, not published data; current SHA-256 `7775dbe5…`, 58,322 bytes).
The text must contain each of these 23 strings (backticks are part of the string where shown):
`` `stop` ``, `` `native_frozen_candidate_context` ``, `` `base_tree` ``, `` `candidate_tree` ``,
`` `changed_path_manifest` ``, `` `opaque_repository_context` ``, `` `provider_targeted_validation_request` ``,
`` `provider_artifact_admission` ``, `` `validating_result_reopen` ``, `` `recovered_correction_evidence` ``,
`` `artifact_subjects` ``, `` `subject_hash` ``, `` `admission_decision: completed` ``,
`` `native_low_risk_verification` ``, `` `selected_lenses: []` ``, `` `receipt_scope_changed` ``,
`25-second aggregate budget`, `120-second budget`, `180-second budget`, `one-second wait delay`,
``Persistent compact `LOCK` JSON is advisory diagnostics``, `` `context.scope_change` ``, `` `review.recover` ``.
It must contain none of these 13 stale claims: `five strict JSON Schemas`, `nine strict JSON Schemas`,
`ten strict JSON Schemas`, `sixteen strict JSON Schemas`, `eighteen strict JSON Schemas`,
`twenty strict JSON Schemas`, `twenty-two strict JSON Schemas`, `eleven deterministic conformance fixtures`,
`eighteen deterministic conformance fixtures`, `nineteen deterministic conformance fixtures`,
`twenty-one deterministic conformance fixtures`, `twenty-four deterministic conformance fixtures`,
`twenty-six deterministic conformance fixtures`. Fatal names the first missing or stale string.

### Test: `TestReviewIntegrationDocumentationMatchesPublishedArtifactInventory`

Doc text via `readReviewIntegrationDoc(t)` (kept, `review_integration_contract_guard_test.go`; reads the same doc).
One inventory row: directory `schemas`, claim `strict JSON Schemas`. List `contracts/review-integration/v1/schemas`;
every entry must be a regular file with extension `.json` (Fatal `published schemas inventory contains unexpected
entry <name>` otherwise); count them (14 today). The doc must contain `<count> strict JSON Schemas` (today
`14 strict JSON Schemas`, `docs/review-integration.md:414`).

### Test: `TestReviewCapabilitiesAdvertiseStartRequestContextAndEscalation` (1 subtest, 3 rows)

Rule: callers detect the optional START inputs and their STATUS preflight from capabilities; the v2.6 schema admits
the historical advertisements without them and refuses an unknown feature name.

One table row, subtest `v2.6`, contract V2, validated with `capabilities-v2.6.schema.json` / `IDV26`. (The original
row type carries a historical count of 13 for any non-V2 contract; with V2 it is 15, and V2 is the only row. Use 15.)

1. `RunReview(["capabilities", "--contract", V2])` succeeds; `decodeStrictReviewJSON` into `ReviewCapabilitiesResult`.
2. For each of the four features (two START inputs, preflight, lens selection): `Features.Optional` has an element
   with the same `Name`, `Supported` and `Requires` (same order).
3. Validator helper on the output (keep the returned schema). Decode output into `map[string]any`; `current` =
   `features.optional` (19 elements).
4. For each historical row, set `features.optional` to a copy of `current` without the named features, require the
   length, then require the schema to accept the document:

| removed | length |
|---|---:|
| `start_lens_selection` | 18 |
| `start_lens_selection`, `start_options_preflight` | 17 |
| `start_lens_selection`, `start_options_preflight`, `start_request_context`, `start_agent_escalation` | 15 |

5. Set `features.optional` to `current` plus `{"name": "start_options_preflight_v2", "supported": true,
   "requires": []}`; the schema must reject it.

### Test: `TestReviewCapabilitiesOlderV2AdvertisementsKeepTheirExactFeatureCount`

Rule: the in-place enum widening stays additive; v2.3-v2.5 still pin exactly 15 optional features.

1. Data `v2/fixtures/capabilities-v2.3.fixture.json`; validator helper with `capabilities-v2.3.schema.json`, `IDV23`.
2. Decode into `map[string]any`; `features.optional` has length 15.
3. For each of the two START input features and the preflight feature (three; not lens selection), set
   `features.optional` to a copy of the 15 plus `{"name": <name>, "supported": true, "requires": [<first requires
   entry>]}` (that is `risk_reasons`, `compact_v2_authority`, `native_next_transition`); the schema must reject it.
4. For `v2/schemas/capabilities-v2.4.schema.json` and `capabilities-v2.5.schema.json`: decode; the value at
   `properties.features.$ref` equals `capabilities-v2.3.schema.json#/properties/features`.

---

## File 2: `compat_contract_pins_test.go`

Replaces ten tests of `review_provider_artifact_contract`. Theme: released schema and fixture bytes are pinned, and
their structure and the fixtures still match the live Go types.

### Local helper: `schemaStringArray(t *testing.T, value any) []string`

Keep this name and signature (`review_transition_schema_drift_test.go` calls it). Fatal `schema value is not an
array` unless `value` is `[]any`; Fatal `schema array value is not a string` for any non-string element; return the
strings in order.

### Pin tests (eight)

Each test: for each `relative path → hex`, read `<root>/<path>` (`filepath.FromSlash`), compute lowercase hex of
SHA-256 of the raw bytes, Fatal `<path> digest = <actual>, want <expected>` on mismatch. Map iteration order does not
matter. All current hashes were checked equal at the snapshot.

**`TestReviewProviderArtifactV1ContractsArePinned`** (root `contracts/review-integration/v1`):

| path | SHA-256 |
|---|---|
| `schemas/admitted-result.schema.json` | `16865b959c6fefe7da538ee8b0f628d6fcd99b77c398f5d60f0165670468343e` |
| `schemas/artifact-subject.schema.json` | `6c2fb21dfd6f75597495b3ceb3830c47e5e48a530618d3ab7cada1e77d290668` |
| `schemas/capabilities-v1.4.schema.json` | `7520624f3674b8bb633e2b2c7c8accdac3d5adeb7f2b53dc6b90858fcb80f2be` |
| `schemas/start-v2.schema.json` | `37462d3acc9ae469ad36895fff581a52b985283c6cab79de6cca5ffbbf8d6899` |
| `schemas/status-v2.schema.json` | `44f471775d6c43d9003f6d44956681d9042985434f1e0ebecc580a16c661be34` |
| `schemas/transition-execution.schema.json` | `0b4cb34d06ffb38c24e0099f68d157d314f84eed13ec41a09d2a3ac624095a63` |

**`TestReviewProviderArtifactV20ContractsArePinned`** (root `…/v2`):

| path | SHA-256 |
|---|---|
| `fixtures/capabilities.fixture.json` | `b34e7cdcb55325f3ca622a806a548b700a5e948953e8c8cd02e1d783863949fe` |
| `fixtures/consent.fixture.json` | `4d703ba0e0801a6d3e100f11246e395927a13f03950f8d1fa02af87ad9047fd4` |
| `fixtures/status.fixture.json` | `485e36383e1bed7e328729df3496fd9dd123a37cd1957b4e6f027a40996754f7` |
| `schemas/capabilities.schema.json` | `8e085dcf04ebbe18942f3267d90afaed3ae31f7e8589f6cb8f8f44ca2480fec5` |
| `schemas/consent.schema.json` | `d448d9d74ea0cad0588bf45c40a5e16fbb4635503e217cb0c13e08cad8958eef` |
| `schemas/status.schema.json` | `c3536bd0e9cf680c7f558b79d4c2f8568777877375949f2ca486393576cad3e9` |

**`TestReviewProviderArtifactV21ContractsArePinned`** (root `…/v2`):

| path | SHA-256 |
|---|---|
| `fixtures/capabilities-v2.1.fixture.json` | `56c40bf9f9a1b111d258b5ef56881cbcb566402077b840195125a914cb787d33` |
| `fixtures/consent-v3.fixture.json` | `aa120370720852872ee1ab801275bf72235328def7f4c29b710fa5a2876a3f9b` |
| `schemas/capabilities-v2.1.schema.json` | `417af059ba9b025dbc9991537398f489c1310aa7f593490fa8c26edf20515d1e` |
| `schemas/consent-v3.schema.json` | `d3e23f0a7813dffcf568567af13cf99732fac3590a103d80b9a64b2694f36390` |
| `schemas/status.schema.json` | `c3536bd0e9cf680c7f558b79d4c2f8568777877375949f2ca486393576cad3e9` |

**`TestReviewProviderArtifactV25StatusContractsArePinned`** (root `…/v2`):

| path | SHA-256 |
|---|---|
| `fixtures/status-v5.fixture.json` | `500c5230568eb18428f0435823a93648039f17742786a88efd19392e7271957f` |
| `schemas/start.schema.json` | `ab186ec04ff9d3233850b83303a94c3da6925a8880e0cdba95f6d9e4013be921` |
| `schemas/status-v5.schema.json` | `fee1361119ff576c4a0cca7f4fd4c1e1390cbaa11f2c8d966050bd88f9223cda` |

**`TestReviewProviderArtifactV23StartContractsArePinned`** (root `…/v2`):

| path | SHA-256 |
|---|---|
| `fixtures/capabilities-v2.3.fixture.json` | `b8ca7e284e43aa24bb26f4e6166fd1bb1793888692d8dc67dd6ce5cdf6f90d91` |
| `fixtures/start-v4.fixture.json` | `14d3a880e82264054804db5bc01a2a9b5c29641c83d6dfb6775e06764ff88894` |
| `schemas/capabilities-v2.3.schema.json` | `9e5000bee30a1487a782dd6eae256253fa9e5aa2e13fbe04cd878af055688b69` |
| `schemas/start-v4.schema.json` | `898cae477d35a78e58cf54d80960c255491dde492a0d08bbb5a2e4c40fa8f280` |

**`TestReviewProviderArtifactV24IntendedUntrackedContractsArePinned`** (root `…/v2`):

| path | SHA-256 |
|---|---|
| `schemas/capabilities-v2.4.schema.json` | `775a85d48e8a0ab07d651b425f642345adb9d5023754e358bee866e8829db836` |
| `schemas/intended-untracked-selection.schema.json` | `9b588cb8768a0249d283efffcdfdfc130b6c5baed453c7f46fc664aeecd851fe` |
| `schemas/status-v6.schema.json` | `5353f0ccc898b48890d28a8cc0490f0e161db7e5738386f144e0c3de7cc265d4` |

**`TestReviewProviderArtifactConformanceSchemasArePinned`** (root `…/v2`):

| path | SHA-256 |
|---|---|
| `schemas/gate-result.schema.json` | `af11e9bb9823c8a1b42f31fa560e6c92e8762467bd920257ccfd468e6d967666` |
| `schemas/last-event-closure.schema.json` | `2b51e0852df33466968fcdd6671cc9eebdbd8562ed4bb00210fae80df8dfee17` |
| `schemas/transition-execution.schema.json` | `7908de50cb092454bf5068b2181826a2af26b53196e7ac133e456d03f3f87f2e` |

**`TestReviewProviderArtifactStatusV7ContractsArePinned`** (root `…/v2`):

| path | SHA-256 |
|---|---|
| `schemas/status-v7.schema.json` | `b40b38504f0f0fed8c2ef4b143d477be6cbbe8f18fe11f534e23b1cafb167fd4` |
| `schemas/capabilities-v2.5.schema.json` | `ae3db0e483dd293a15d9af0579ff8c4b3660ece57bc6e71791db5c0d454ad7fb` |

The originals carry, next to several pins, prose explaining why a pinned file was edited in place on purpose (issue
numbers, "deliberate, not drift"). Not an assertion; the new file may carry its own one-line notes.

### Test: `TestReviewProviderArtifactSchemasAreStrictAndBound`

Rule: every published schema has a 2020-12 header, its own `$id`, and closes its root object; the frozen-context
shape of the v1 and v2 capture inputs stays as released.

**v1 headers** (directory `v1/schemas`), 9 rows; for each, decode into `map[string]any` and require `$schema` =
`https://json-schema.org/draft/2020-12/schema`, `$id` = the id, and `additionalProperties` = JSON `false`:

| file | `$id` |
|---|---|
| `artifact-subject.schema.json` | `URL(v1, artifact-subject.schema.json)` |
| `admitted-result.schema.json` | `URL(v1, admitted-result.schema.json)` |
| `correction-plan-request.schema.json` | `reviewtransaction.CorrectionPlanRequestSchemaID` |
| `result-artifact-v2.schema.json` | `URL(v1, result-artifact-v2.schema.json)` |
| `start-v2.schema.json` | `URL(v1, start-v2.schema.json)` |
| `status-v2.schema.json` | `URL(v1, status-v2.schema.json)` |
| `transition-execution.schema.json` | `URL(v1, transition-execution.schema.json)` |
| `authority-repair-assessment.schema.json` | `reviewtransaction.AuthorityRepairAssessmentSchemaID` |
| `repair.schema.json` | `URL(v1, repair.schema.json)` |

**v1 structure:**
1. `result-artifact-v2`: `required` (via `schemaStringArray`) contains `subject_hash` and `admission_decision`;
   top-level `oneOf` is present (non-nil).
2. `start-v2`: `required` contains `artifact_subjects`; `$defs.risk_reason.properties.code.enum` contains
   `process_boundary` and `process_scan_limit`; `properties.state.enum` contains `correction_required` and
   `validating`.
3. `transition-execution` (v1): `$defs.transition_artifact.required` contains `subject_hash` and `admission_decision`;
   `$defs.transition_artifact.properties.schema.const` = `lsh.review-result-artifact/v2`;
   `…properties.admission_decision.const` = `completed`.
4. `status-v2`: `$defs.transition_input.allOf[1].then.required` (second element of `allOf`, by position) contains
   `artifact_subject`, `candidate_diff`, `changed_path_manifest`. In `$defs.transition_input.properties`:
   `artifact_subject.$ref` = `artifact-subject.schema.json`; `candidate_diff` present; `base_tree` absent;
   `candidate_tree` absent; `changed_path_manifest.type` = `array`.

**v2 headers** (directory `v2/schemas`), 26 rows, same three header checks (Fatal prefix `v2 <name> header`):

| file | `$id` |
|---|---|
| `artifact-subject.schema.json` | `URL(v2, artifact-subject.schema.json)` |
| `admitted-result.schema.json` | `URL(v2, admitted-result.schema.json)` |
| `start.schema.json` | `ReviewIntegrationStartSchemaIDV3` |
| `start-v4.schema.json` | `ReviewIntegrationStartSchemaIDV4` |
| `status.schema.json` | `ReviewIntegrationStatusSchemaIDV3` |
| `status-v4.schema.json` | `ReviewIntegrationStatusSchemaIDV4` |
| `status-v5.schema.json` | `ReviewIntegrationStatusSchemaIDV5` |
| `status-v6.schema.json` | `ReviewIntegrationStatusSchemaIDV6` |
| `status-v7.schema.json` | `ReviewIntegrationStatusSchemaIDV7` |
| `status-v8.schema.json` | `ReviewIntegrationStatusSchemaIDV8` |
| `status-v9.schema.json` | `ReviewIntegrationStatusSchemaIDV9` |
| `capabilities.schema.json` | `ReviewIntegrationCapabilitiesSchemaIDV2` |
| `capabilities-v2.1.schema.json` | `…IDV21` |
| `capabilities-v2.2.schema.json` | `…IDV22` |
| `capabilities-v2.3.schema.json` | `…IDV23` |
| `capabilities-v2.4.schema.json` | `…IDV24` |
| `capabilities-v2.5.schema.json` | `…IDV25` |
| `capabilities-v2.6.schema.json` | `…IDV26` |
| `intended-untracked-selection.schema.json` | `URL(v2, intended-untracked-selection.schema.json)` |
| `consent.schema.json` | `ReviewIntegrationConsentSchemaIDV2` |
| `consent-v3.schema.json` | `ReviewIntegrationConsentSchemaIDV3` |
| `failure.schema.json` | `ReviewIntegrationFailureSchemaIDV2` |
| `operation.schema.json` | `ReviewIntegrationOperationSchemaIDV2` |
| `repair.schema.json` | `ReviewIntegrationRepairSchemaIDV2` |
| `gate-result.schema.json` | `URL(v2, gate-result.schema.json)` |
| `last-event-closure.schema.json` | `URL(v2, last-event-closure.schema.json)` |

**v2 structure** (`status.schema.json`): `$defs.transition_input.allOf[1].then.required` contains `artifact_subject`,
`base_tree`, `candidate_tree`, `changed_path_manifest`. In `$defs.transition_input.properties`: `candidate_diff`
absent; `base_tree` and `candidate_tree` present.

### Test: `TestReviewProviderArtifactV2FixturesValidate`

Directory `v2/fixtures`. Each file decoded with lenient `json.Unmarshal`; Fatal on decode error or `Validate()` error:
1. `start.fixture.json` → `ReviewIntegrationStartResult`, `Validate()` nil.
2. `start-v4.fixture.json` → `ReviewIntegrationStartResult`, `Validate()` nil; `NextTransition` non-nil,
   `NextTransition.Execute` non-nil, `Execute.Operation` = `review.status`.
3. `status.fixture.json` → `ReviewTargetStatusResult`, `Validate()` nil.
4. `status-v5.fixture.json` → `ReviewTargetStatusResult`, `Validate()` nil.
5. `consent.fixture.json` → `ReviewIntegrationConsentResult`, `Validate()` nil.
6. `consent-v3.fixture.json` → `ReviewIntegrationConsentResult`, `Validate()` nil and `Agent` = `claude-code`.

---

## File 3: `compat_published_schema_test.go`

Replaces `review_published_schema_conformance`, `review_status_selectorless_untracked_schema`,
`review_status_version_boundaries`, and `TestManagedAssetsContinuationSchemaRuleIsExercised` with its helper from
`review_provider_artifact_contract`. Theme: real CLI output validates against the published schemas, and the schemas
refuse what Go refuses.

### Local helpers (keep all three names and signatures; kept files call them)

1. **`compileWholePublishedReviewSchema(t *testing.T, version, name string) *jsonschema.Schema`**:
   - New compiler with `UseRegexpEngine(reviewSchemaRegexpEngine)`.
   - Resource versions: `v1`, plus `version` when it is not `v1`.
   - For each: list `../../contracts/review-integration/<v>/schemas`; skip directories and anything whose extension is
     not `.json` (that skips `v2/schemas/embedded.go`); decode each into `any`; add it at location
     `URL(<v>, <file name>)` (by file name, not by `$id`).
   - Compile `URL(version, name)`. Fatal on any error.
2. **`validatePublishedReviewSchema(t *testing.T, schema *jsonschema.Schema, payload []byte)`**: decode `payload` into
   `any` (Fatal on error), validate (Fatal with the validation error).
3. **`decodeJSONObjectCopy(t *testing.T, payload []byte) map[string]any`**: fresh `json.Unmarshal` into
   `map[string]any` on every call (so callers can mutate without aliasing); Fatal on error.

### Test: `TestLowRiskStartBurnsUnderPublishedStatusContract`

`reviewEnabledHome`; `repo := initReviewCLIRepo`; `lineage := startLowRiskFacadeReview(t, repo)`;
`reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)` returns no error;
`assertApprovedCompactAuthorityBurned(t, store, lineage)`. Then `RunReview(["validate", "--cwd", repo, "--contract",
V2, "--gate", "pre-commit"])` succeeds; `decodeStrictReviewJSON` into `ReviewIntegrationOperationResult`;
`Validate()` nil. (Despite the name, no schema file is read.)

### Test: `TestPublishedLastEventClosureSchemaAcceptsApprovedTerminalCapture`

1. `reviewEnabledHome`; `initReviewCLIRepo`; `writeReviewStartCandidate(repo, "candidate.go", "package
   candidate\n\nfunc value() int { return 1 }\n", 0644)`.
2. `started := runNegotiatedReviewStart(t, repo, "published-approved-terminal-closure")`.
3. For each `order` over `started.SelectedLenses`: `captureCleanCLIReviewerResult(t, repo,
   ReviewFacadeStartResult{LineageID: started.LineageID, TargetIdentity: started.RepositoryContext.TargetIdentity,
   SelectedLenses: started.SelectedLenses}, order, dst)`, where `dst` is a throwaway buffer except for the last order,
   whose output is kept.
4. `schema := compileWholePublishedReviewSchema(t, "v2", "last-event-closure.schema.json")`; the kept output
   validates.
5. `reviewer_results` is an array whose length equals `len(SelectedLenses)`.
6. Fresh copy with `reviewer_results` = `[]`: accepted.
7. Fresh copy with `reviewer_results` deleted: rejected.
8. Fresh copy with `escalation` = `{"cause": "unresolved_severe_findings", "finding_ids": []}`: rejected.

### Test: `TestPublishedReviewAcknowledgedSchemaValidatesBurnEnvelope`

`encodeReviewJSON(&buf, reviewAcknowledgedResult{Schema: "lsh.review-acknowledged/v1", Operation:
"review/acknowledge-approved", Action: "acknowledged", LineageID: "review-0123456789abcdef", TargetIdentity: "sha256:"
+ 64 × "a", ConsumedRevision: "sha256:" + 64 × "b", Authority: "burned"})` succeeds. Schema
`compileWholePublishedReviewSchema(t, "v2", "review-acknowledged.schema.json")`: the bytes validate; a fresh copy with
`authority` = `active` is rejected; a fresh copy without `consumed_revision` is rejected.

### Test: `TestManagedAssetsContinuationSchemaRuleIsExercised`

Rule: `failure.schema.json` ties `continuation` to code `managed_assets_outdated` (required there, forbidden on any
other code), `status-v9.schema.json` has a dedicated stop branch for that reason code, and both refuse a multi-line
continuation command. Exercised against real envelopes.

Setup: `home := reviewEnabledHome(t)`; `repo := initReviewCLIRepo(t)`; `writeReviewStartCandidate(repo,
"docs/schema-rule.md", "# Candidate\n", 0644)`; `staleManagedReviewerAssets(t, home)`.

Multi-line commands (two values, exact bytes):
- M1: `'/tmp/gentle` + LF (0x0A) + `ai' sync --agent claude-code`
- M2: `"C:\\gentle` + CR (0x0D) + `-ai.exe" sync --agent claude-code` (two literal backslashes after `C:`)

**failure.schema.json half:**
1. `RunReview(boundNegotiatedStartArgs(t, ["start", "--contract", V2, "--cwd", repo, "--agent", "claude-code",
   "--consent", "granted"]))` must **fail** (Fatal if it succeeds).
2. `failureSchema := compileWholePublishedReviewSchema(t, "v2", "failure.schema.json")`.
3. Decode the output: `code` = `managed_assets_outdated` and `continuation` present.
4. (a) The output validates.
5. (b) Copy without `continuation`: rejected.
6. (c) Copy with `code` = `invalid_request` (continuation kept): rejected.
7. For M1 and M2: copy with `continuation.command` replaced: rejected.

**status-v9.schema.json half:**
1. `RunReview(["status", "--cwd", repo, "--contract", V2, "--agent", "claude-code", "--next-transition"])` must
   **succeed**.
2. `statusV9 := compileWholeNativeStatusSchema(t, "status-v9.schema.json")`.
3. `next_transition` is an object with `kind` = `stop`, `reason_code` = `managed_assets_outdated`, `continuation`
   present.
4. (a) The output validates.
5. (b) Copy whose `next_transition` lacks `continuation`: rejected.
6. (c) Copy whose `next_transition.reason_code` = `review_disabled` (continuation kept): rejected.
7. For M1 and M2: copy with `next_transition.continuation.command` replaced: rejected.

Every mutation starts from a fresh `decodeJSONObjectCopy`.

### Test: `TestSelectorlessUntrackedCollectValidatesAgainstPublishedSchema`

Skip with `requires git fixtures` when `testing.Short()`. Rule (#6156): the selectorless untracked-declaration collect
validates against status-v9 with and without a runtime agent; the agentless envelope carries no submission.

Setup: `reviewEnabledHome`; `initReviewCLIRepo`; `writeReviewStartCandidate(repo, "docs/chosen.md", "# Chosen\n",
0644)`; `writeUndeclaredWorkspaceFile(repo, "docs/other.md", "# Other\n", 0644)`; schema
`compileWholeNativeStatusSchema(t, "status-v9.schema.json")`.
1. `RunReviewStatus(["--contract", V2, "--next-transition", "--cwd", repo, "--agent", "claude-code"])` succeeds; the
   output validates (`validatePublishedReviewSchema`).
2. `RunReviewStatus(["--contract", V2, "--next-transition", "--cwd", repo])` succeeds; the output validates.
3. The agentless output does not contain the bytes `"submission"` (with the quotes).

### Test: `TestV9ReleaseSchemaMatchesGoBoundaryRejections` (4 subtests)

Rule: the published status-v9 schema refuses the correction-release continuations Go refuses.

Data: `v2/fixtures/status-v5.fixture.json`; schema `compileWholeNativeStatusSchema(t, "status-v9.schema.json")`.
Subtests named `<reason>/<case>` (Go nests them) for reasons `correction_request_unavailable` and
`correction_context_budget_exceeded`, crossed with:

| case | command (exact bytes) | detail |
|---|---|---|
| `escaped carriage return` | `lsh review abandon --cwd "a\` + CR (0x0D) + `b"` (one literal backslash before the CR) | `manual release` |
| `Unicode blank detail` | `lsh review abandon --cwd /repo` | U+00A0 (one no-break space) |

Each subtest:
1. `validateCorrectionReleaseContinuation(&ReviewStopContinuation{Operation: "abandon", Command, Detail})` returns
   non-nil (Fatal `Go validator unexpectedly accepted boundary input`).
2. Decode the fixture fresh into `map[string]any`; set `schema` = `lsh.review-integration.status/v9`; delete
   `forecast`; set `next_transition` = `{"kind": "stop", "reason_code": <reason>, "continuation": {"operation":
   "abandon", "command": <command>, "detail": <detail>}}`. The schema must reject it.

---

## File 4: `compat_status_test.go`

Replaces `review_status_contract` and `review_frozen_manifest_binding`. Theme: negotiated STATUS keeps routing current
and historical authority, and manifest-less capture subjects stay bound to the frozen digest.

### Local helpers

1. **`sortStrings(values []string)`**: keep name and signature (two kept files call it). Sorts in place ascending
   (`sort.Strings`).
2. **`assertReviewFailureMatchesPublishedSchema(t *testing.T, failure ReviewIntegrationFailure)`**: keep name and
   signature (`review_start_empty_candidate_test.go` calls it). Fatal `review failure violates its negotiated schema:
   <err>` when `failure.Validate()` fails. (It reads no schema file.)
3. Dead in the original, used nowhere in the repository: `transitionArgumentValue`, `retiredSnapshotIdentityForCLITest`
   (empty body), `relocateCompactRecordWithIdentities`. Drop them.
4. **Historical generated fixture** `(t) (repo string, store CompactStore, record CompactRecord)`:
   - `initReviewCLIRepo`; `writeReviewStartCandidate(repo, "go.sum", "base dependency\n", 0644)`;
     `runReviewCLIGit(repo, "add", "go.sum")`; `runReviewCLIGit(repo, "commit", "-qm", "historical generated base")`.
   - `writeReviewStartCandidate(repo, "go.sum", "candidate dependency\n", 0644)`;
     `writeReviewStartCandidate(repo, "service-token.ts", "export const token = 'candidate'\n", 0644)`.
   - `createFrozenReviewingStatusRecord(t, repo, "historical-generated-status", Target{Kind: current-changes,
     IntendedUntracked: []string{}})`.
   - Re-persist as an old writer: set `InitialSnapshot.GeneratedPathInterpretation` and
     `CurrentSnapshot.GeneratedPathInterpretation` to `""`; `writeReconcileCLIRecord(t, repo, record.State)`; reload
     with `store.Load()` (Fatal `load historical snapshot authority`).
   - Fatal unless `len(SelectedLenses) >= 2` (the partial-admission case needs two).
5. **Historical frozen context** `(t, repo, snapshot) FrozenCandidateContext`:
   `SnapshotBuilder{Repo: repo}.FrozenCandidateContext(t.Context(), snapshot)` (Fatal on error), then set `Generated`
   = false on every `ChangedPathManifest` entry.
6. **Pending-subject assertion** `(t, status ReviewTargetStatusResult, want ArtifactSubject, phase string)`: Fatal
   `historical <phase> STATUS` unless `NextTransition`, `NextTransition.Collect`, a non-empty `Collect.Inputs` and
   `Inputs[0].ArtifactSubject` are all present; then `*Inputs[0].ArtifactSubject` deep-equals `want`.

### Test: `TestCurrentStatusRoutesReviewerCaptureWithoutCompactPublication`

`reviewEnabledHome`; `initReviewCLIRepo`; overwrite `tracked.txt` with `base\nchanged\n` (0644);
`started := runNegotiatedReviewStart(t, repo, "status-current-capture")`. `RunReview(["status", "--cwd", repo,
"--lineage", started.LineageID, "--contract", V2, "--next-transition"])` succeeds; `decodeStrictReviewJSON` into
`ReviewTargetStatusResult`; `Validate()` nil. `Authority` non-nil with `State` = `reviewing`; `NextTransition`
non-nil with `Kind` = `collect` and `ReasonCode` = `reviewer_results_required`.

### Test: `TestHistoricalReceiptStatusRemainsReadable`

`reviewEnabledHome`; `initReviewCLIRepo`; overwrite `tracked.txt` with `historical candidate\n` (0644);
`fixture := seedHistoricalApprovalForRepo(t, repo, "historical-status-readable")`; `fixture.Record.State.State` =
`approved`.

### Test: `TestReviewStatusPreservesHistoricalGeneratedManifestBinding` (2 subtests)

Rule: a record written before the generated-path interpretation existed keeps its released subject binding
(`Generated` false everywhere), before and after a partial admission.

Subtests `unadmitted` (admitted = false) and `after partial admission` (admitted = true). Each:
1. `reviewEnabledHome`; historical generated fixture → `repo, store, record`; `legacyFrozen` = historical frozen
   context of `record.State.InitialSnapshot`.
2. `wantSubjects[order]` = `reviewtransaction.NewArtifactSubject(record.State, record.State.CapturePhaseRevision,
   legacyFrozen, lens, order, "")` for each selected lens (Fatal `derive historical subject <lens>`).
3. `before := explicitFrozenReviewingStatus(t, repo, lineage)`; pending-subject assertion with `wantSubjects[0]`,
   phase `before admission`.
4. Unadmitted: a second `explicitFrozenReviewingStatus`; pending-subject assertion with `wantSubjects[0]`, phase
   `unadmitted after reconstruction`; end.
5. Admitted: `lens` = `SelectedLenses[0]`, order 0; `result := admittedReviewerResultForTest(t, repo, record, lens,
   0)`; set `result.SubjectHash` = `wantSubjects[0].SubjectHash`; `json.Marshal` it to
   `<t.TempDir()>/historical-admitted-result.json` (mode 0600).
   `RunReviewCaptureResult(["--cwd", repo, "--lineage", lineage, "--target", InitialSnapshot.Identity, "--lens", lens,
   "--order", "0", "--input", <file>])` succeeds.
6. `store.Load()`: `len(State.AdmittedRoleResults)` = 1; `json.Unmarshal` of `AdmittedRoleResults[0].Value` into
   `admittedReviewerResult` succeeds; its `Subject.SubjectHash` = `wantSubjects[0].SubjectHash`.
7. A third STATUS; pending-subject assertion with `wantSubjects[1]`, phase `after partial admission`.

### Test: `TestNegotiatedStatusBindsManifestlessCaptureSubjectsToTheFrozenDigest`

Rule: a capture input without an inlined manifest is bound through the subject's manifest digest to the digest STATUS
publishes in `frozen`.

1. `repo, _, record := frozenReviewingStatusFixture(t, current-changes, nil)`;
   `status := explicitFrozenReviewingStatus(t, repo, lineage)`; `inputs := status.NextTransition.Collect.Inputs`.
2. `len(inputs) > 0` and `inputs[0].ChangedPathManifest == nil`.
3. `status.Frozen` non-nil and `Frozen.ChangedPathManifestSHA256` = `inputs[0].ArtifactSubject.ChangedPathManifestSHA256`.
4. `status.Validate()` nil.
5. `frozen := SnapshotBuilder{Repo: repo}.FrozenCandidateContext(t.Context(), record.State.InitialSnapshot)`;
   `frozenManifestDigestForProjection(frozen.ChangedPathManifest, status.Projection.Paths)` returns no error and the
   `Frozen` digest.
6. Same call with paths `["docs/extra.md"] + status.Projection.Paths`: error containing `differ from the published
   projection paths`.
7. `unbound` = a shallow copy of `status` whose `Frozen` = `&ReviewTargetStatusFrozen{Tier, OriginalChangedLines,
   CorrectionBudget}` copied from `status.Frozen` (no digest). `unbound.Validate()` errors with text containing
   `without the frozen candidate manifest digest`.
8. Forge: `subject := *inputs[0].ArtifactSubject`; `forgedFrozen` = `FrozenCandidateContext{BaseTree:
   subject.BaseTree, CandidateTree: subject.CandidateTree}` with one manifest entry per projection path: `{Path,
   Status "D", OldMode "100644", NewMode "000000", Deleted true}`. `forged := NewArtifactSubject(record.State,
   subject.AuthorityRevision, forgedFrozen, subject.Lens, subject.SelectedOrder, "")` (no error). Set
   `inputs[0].ArtifactSubject = &forged` and the value of every argument named `subject-hash` in `inputs[0].Arguments`
   to `forged.SubjectHash` (this mutates `status`, which shares the slice; `status.Frozen` is still the original).
   `status.Validate()` errors with text containing `differs from the frozen candidate manifest`.

---

## File 5: `compat_consent_envelope_test.go`

Replaces `review_consent_envelope_bytes` and `review_consent_runtime_identity`. Theme: the released consent envelopes
round-trip byte for byte and name the declared runtime.

### Test: `TestReviewConsentEnvelopeSerializedBytesUnchanged` (3 subtests)

| subtest | file |
|---|---|
| `v2 consent` | `../../contracts/review-integration/v2/fixtures/consent.fixture.json` |
| `v2.1 consent-v3` | `../../contracts/review-integration/v2/fixtures/consent-v3.fixture.json` |
| `v2.1 consent-v3 with session choice` | `testdata/consent-v3-session.fixture.json` (package-local) |

Each: decode with `DisallowUnknownFields` into `ReviewIntegrationConsentResult` (Fatal on error); `Validate()` nil;
`Reason` = `Review can help detect execution issues in these changes.` and contains no `/`;
`json.MarshalIndent(result, "", "  ")` plus one `\n` is byte-equal to the file (Fatal shows both).

### Test: `TestNegotiatedConsentEnvelopeBindsTheDeclaredRuntimeIdentity` (1 subtest)

One subtest per agent in `["claude-code"]`. Rule (#2676): the top-level `agent` matches the declared binding, as the
choice invocations do.
1. `reviewEnabledHome`; `initReviewCLIRepo`; `stubReviewConsole(t, false, "")`; `writeReviewStartCandidate(repo,
   "scripts/deploy.sh", "echo deploy\n", 0644)`.
2. `output := runConsentRelayStart(t, boundNegotiatedStartArgs(t, ["start", "--contract", V2, "--agent", agent,
   "--cwd", repo, "--lineage", "review-consent-runtime-" + agent, "--consent", "relay"]))`.
3. `question := decodeConsentQuestion(t, output)`; `Validate()` nil; `Schema` = `lsh.review-integration.consent/v3`,
   `Contract` = V2, `Agent` = agent.
4. Every `Choices[i].Invocation` contains `--agent ` + agent.

### Test: `TestConsentValidateRejectsUnknownOrEmptyRuntimeIdentity` (2 subtests)

Lenient decode of `v2/fixtures/consent-v3.fixture.json` into `base`. Subtests: `unknown runtime` (agent
`not-a-real-runtime`) and `empty runtime` (agent ``). Each copies `base`, sets `Agent`, and requires `Validate()` to
fail.

### Test: `TestConsentValidateAcceptsHistoricalShapes` (1 subtest)

One subtest per path, named by the path string `../../contracts/review-integration/v2/fixtures/consent.fixture.json`
(any stable name is fine). Lenient decode into `ReviewIntegrationConsentResult`; `Validate()` nil.

---

## File 6: `compat_authority_history_test.go`

Replaces `review_newer_authority`, `review_repair_issue2995` and `review_validator_digest_continuity`. Theme: authority
written by other releases is classified honestly, historical entries get exact repair exits, and validator digests
stay stable.

### Test: `TestNewerAuthorityIsNotReportedAsARefreshableContextFailure`

Rule (#2461): a newer-release authority is not a refreshable context failure.
`cause` = `fmt.Errorf("load compact authority: %w: json: unknown field %q",
reviewtransaction.ErrCompactAuthorityFromNewerRelease, "correction_budget_policy")`;
`message := reviewRepositoryContextResolutionFailure(cause).Error()`. Assertions: does not contain
`refresh the exact native next_transition`; does not contain `repository_context_unavailable`; contains
`review_authority_newer_release`; contains `upgrade`; contains `which -a lsh`.

### Test: `TestOrdinaryContextFailuresKeepTheirCode`

`message := reviewRepositoryContextResolutionFailure(fmt.Errorf("review repository context is stale or has no live
matching authority")).Error()` contains both `repository_context_unavailable` and
`refresh the exact native next_transition`.

### Local helper: stage two historical entries `(t) (repo string, lineages []string)`

`initReviewCLIRepo`; `writeReviewStartCandidate(repo, "alpha.txt", "alpha\n", 0644)`; `first := startFacadeReview(t,
repo)`; `writeReviewStartCandidate(repo, "beta.txt", "beta\n", 0644)`; `second := startFacadeReviewResult(t, repo,
"issue2995-beta-entry")`. For each of the two: `CompactAuthoritativeStore(context.Background(), repo, LineageID)`,
`Load()`, `retireCompactAuthorityForReviewRepairTest(t, store, record)`. Return the two lineage IDs sorted ascending.
(No test home is set here; the first two tests below run under the TestMain HOME, the third calls
`reviewEnabledHome` first.)

### Test: `TestIssue2995ReviewRepairPreflightSurfacesHistoricalSelectorsAndScopedPlans`

1. Stage. `RunReview(["repair", "--preflight", "--cwd", repo])` succeeds; strict decode into `ReviewRepairResult`;
   `Validate()` nil.
2. `DispositionProviderInputs` nil; `len(DispositionSelectors)` = 2; `Assessment.Status` = `unsupported`.
3. For selector `i`: `PredecessorLineageID` and `PredecessorExpectedRevision` both empty; `SuccessorLineageID` =
   `lineages[i]` (sorted order); `validReviewCapabilitySHA256(SuccessorExpectedRevision)` true. Remember each revision
   by lineage.
4. For each lineage: `args` = `["repair", "--preflight", "--cwd", repo, "--successor-lineage", lineage,
   "--successor-revision", <its revision>]`.
   - `RunReview(args)` succeeds; strict decode; `Validate()` nil; `DispositionProviderInputs` non-nil;
     `len(DispositionSelectors)` = 0; `validReviewCapabilitySHA256(DispositionProviderInputs.PlanDigest)` true.
   - The output text contains neither the repo path nor the lineage string.
   - `RunReview(args + ["--contract", V2])` succeeds; strict decode; `DispositionProviderInputs` non-nil and its
     dereferenced value equals (`==`) the previous one; the output does not contain `repository_binding`.
   - Remember `PlanDigest` by lineage.
5. The two plan digests differ.

### Test: `TestIssue2995ReviewRepairHistoricalSelectorRefusals` (5 subtests)

Stage; `root := reviewCLIAuthorityRoot(t, repo)`; create `<root>/v2/zz-malformed-authority/` (0755) with
`review-state.json` = `{\n` (2 bytes, 0644). `stale` = `sha256:` + 64 × `0`.

Three table subtests, each `RunReview(["repair", "--preflight", "--cwd", repo, "--successor-lineage", L,
"--successor-revision", stale])` must return an error whose text contains the given string:

| subtest | L | error contains |
|---|---|---|
| `malformed entry` | `zz-malformed-authority` | `zz-malformed-authority` |
| `missing lineage` | `review-missingentry000` | `review-missingentry000` |
| `stale expected revision` | `lineages[0]` | `no longer matches` |

Two more subtests:
- `detached successor revision refuses at the flag boundary`: `["repair", "--preflight", "--cwd", repo,
  "--successor-lineage", lineages[0]]` → error containing `--successor-revision`.
- `partial predecessor selector still demands all four flags`: `["repair", "--preflight", "--cwd", repo,
  "--predecessor-lineage", "some-predecessor"]` → error containing `--predecessor-lineage`.

### Test: `TestIssue2995ReviewRepairQuarantinesExactlySelectedHistoricalEntry`

1. `reviewEnabledHome`; stage; `selected` = `lineages[0]`, `sibling` = `lineages[1]`; `root :=
   reviewCLIAuthorityRoot`. Read the bytes of `<root>/v2/<selected>/review-state.json` and
   `<root>/v2/<sibling>/review-state.json`.
2. Selectorless preflight (as above, strict decode); take the `SuccessorExpectedRevision` of the selector whose
   `SuccessorLineageID` = `selected`; Fatal if none.
3. `actor` = `maintainer@example.com`, `reason` = `quarantine released historical entry`; `plan :=
   reviewtransaction.DeriveAuthorityDispositionPlanAtRepo(context.Background(), repo, actor, reason,
   AuthorityDispositionSelector{SuccessorLineageID: selected, SuccessorExpectedRevision: revision})` (no error);
   `plan.SeedSet[0]` = `selected`; `authorization := authorityDispositionAuthorization(plan)`.
4. `args` = `["repair", "--cwd", repo, "--plan-digest", plan.PlanDigest, "--inventory-revision",
   plan.AuthorityInventoryRevision, "--actor", actor, "--reason", reason, "--authorization", authorization,
   "--successor-lineage", selected, "--successor-revision", revision]`. Run it **twice** (attempts 0 and 1); each:
   succeeds; strict decode into `ReviewRepairResult`; `Validate()` nil; `DispositionExecution` non-nil with `Status`
   = `committed` and `LineageID` = `selected`.
5. Afterwards: `<root>/v2/<selected>/review-state.json` does not exist (`os.IsNotExist`); the sibling file reads back
   byte-equal to before; `<root>/quarantine` has exactly 1 entry; `<root>/quarantine/<entry>/residue/review-state.json`
   is byte-equal to the selected entry's bytes from step 1.

### Test: `TestTargetedValidatorDigestContinuity` (2 subtests)

Rule: the evidence digests of a targeted validator result do not change when the result carries completed
inspections, and the admitted evidence refuses tampering.

Fixed: `request` = `TargetedValidationRequest{RequestHash: "sha256:" + 64 × "1", CorrectionTargetIdentity: "sha256:"
+ 64 × "2"}`. Digest formula `D(domain, wire)` = `sha256:` + lowercase hex of SHA-256 of `lsh.facade-<domain>/v1` +
NUL (0x00) + `wire`:
- `wantOriginal` = `D("original-criteria", {"passed":true,"evidence":["marker observed"]})` =
  `sha256:cd5d3a955bf668f448df15bc070e87cf5cfa142eddc4c52ed4aade48ad35dfe5`.
- `wantRegression` = `D("correction-regression",
  {"passed":false,"evidence":["consumer failed"],"regressions":[{"location":"tracked.txt:5","claim":"marker broke consumer","proof_refs":["frozen diff"]}]})`
  = `sha256:ed41f33762fd9fda0aed895c252461969fe6c5c8f33e4b2b6020ce526e190629`.

(The wire strings are compact JSON with no spaces. Computing them in the test from the formula, as the original does,
or pinning the literal hex, are both fine.)

Subtests `legacy` and `completed`. Each builds `facadeValidationResult{TargetedValidationRequestHash:
request.RequestHash, CorrectionTargetIdentity: request.CorrectionTargetIdentity, OriginalCriteria: {Passed: true,
Evidence: ["marker observed"]}, CorrectionRegression: {Passed: false, Evidence: ["consumer failed"], Regressions:
[{Location: "tracked.txt:5", Claim: "marker broke consumer", ProofRefs: ["frozen diff"]}]}, FollowUps:
[{Observation: "inspect other consumers", ProofRefs: ["frozen diff"]}]}`. In `completed` only, both
`OriginalCriteria.Inspection` and `CorrectionRegression.Inspection` point to one
`ValidationInspection{Status: completed}`.
1. `got, err := result.compact("sha256:" + 64 × "3", ["finding-1"], request)`; no error.
2. `got.OriginalCriteria.EvidenceHash` = `wantOriginal`; `got.CorrectionRegression.EvidenceHash` = `wantRegression`.
3. `reviewProviderTargetedValidatorEvidence(result).Validate(request, got)` nil.
4. A fresh `reviewProviderTargetedValidatorEvidence(result)` with `CorrectionRegression.Regressions[0].Claim` =
   `different regression`: `Validate(request, got)` errors with exactly `admitted targeted-validator evidence does not
   match its request and digests`.

---

## File 7: `compat_claude_commands_test.go`

Replaces `install_claude_command_namespace`. Theme: the retired SDD component stays retired, and sync leaves
user-edited legacy Claude commands alone.

### Local helper: command/skill collisions `(t, home) []string`

List `<home>/.claude/commands` (Fatal `ReadDir(~/.claude/commands): <err>` on error). For each entry, strip a trailing
`.md` from the name; if `<home>/.claude/skills/<name>` exists and is a directory, collect `<name>`. Return the
collected names (nil when none).

### Test: `TestRunInstallRejectsRetiredSDDCommands`

`home := installTestHome(t)`. `RunInstall(["--agents", "claude-code", "--components", "sdd"],
system.DetectionResult{})` must return an error (Fatal `install accepted a retired SDD component`).
`<home>/.claude/commands/gentle-sdd-init.md` must not exist (`os.IsNotExist`; Fatal).

### Test: `TestRunSyncPreservesUserEditedLegacyClaudeCommandWithoutReinstallingSDD`

Setup:
- `home := installTestHome(t)`; set `backup.UserHomeDirFn` to return `home`, nil; restore it in `t.Cleanup`.
- `state.Write(home, state.InstallState{InstalledAgents: ["claude-code"], SelectionConfigured: true, Components:
  [sdd], Persona: "neutral"})` (Fatal on error).
- `legacy` = `<home>/.claude/commands/sdd-init.md` with `# user-edited former SDD command\n`; `custom` =
  `<home>/.claude/commands/my-command.md` with `keep` (no newline); both via `mustWriteFile`.

Steps and assertions:
1. `result, err := RunSync(["--agents", "claude-code"])`; Fatal on error.
2. Fatal: `legacy` reads back without error and equals `# user-edited former SDD command\n`.
3. **Error**: `containsPath(result.ChangedFiles, legacy)` is false.
4. **Error**: `<home>/.claude/commands/gentle-sdd-init.md` does not exist.
5. **Error**: `custom` still exists (`os.Stat` nil).
6. Fatal: the collision helper returns no names.

---

## Data each test reads (for the v3 contract plan)

Everything below stays byte-for-byte unchanged in K6. "Pinned" means a test compares the SHA-256; "read" means a
test decodes or compiles it.

| File | Pinned by (hex above) | Read by |
|---|---|---|
| `v1/schemas/admitted-result`, `artifact-subject`, `start-v2`, `status-v2`, `transition-execution` | V1 pins | strict-and-bound (headers; start-v2, status-v2, transition-execution structure); whole-schema compilers |
| `v1/schemas/capabilities-v1.4` | V1 pins | capabilities validator helper (every capabilities test that validates) |
| `v1/schemas/correction-plan-request`, `result-artifact-v2`, `authority-repair-assessment`, `repair` | no | strict-and-bound headers (result-artifact-v2 structure); whole-schema compilers |
| `v1/schemas/failure`, `operation`, `projection`, `targeted-validation-request` | no | whole-schema compilers only; counted by the doc-inventory test (14 `.json` files) |
| `v2/schemas/capabilities` | V20 pins | strict-and-bound |
| `v2/schemas/capabilities-v2.1` | V21 pins | v2.1 readable test |
| `v2/schemas/capabilities-v2.2` | no (`5155cd4f…`) | v2.2 readable test |
| `v2/schemas/capabilities-v2.3` | V23 start pins | validator helper (always added), v2.3 readable, older-count test |
| `v2/schemas/capabilities-v2.4`, `capabilities-v2.5` | V24 / V7 pins | older-count test (`$ref` check) |
| `v2/schemas/capabilities-v2.6` | **no** (`b7336409…`) | V26 current, legacy-v1, contract start inputs |
| `v2/schemas/status` | V20 and V21 pins | strict-and-bound structure |
| `v2/schemas/start`, `status-v5` | V25 pins | strict-and-bound |
| `v2/schemas/start-v4` | V23 start pins | strict-and-bound |
| `v2/schemas/status-v6` | V24 pins | strict-and-bound |
| `v2/schemas/status-v7` | V7 pins | strict-and-bound |
| `v2/schemas/status-v4`, `status-v8` | no | strict-and-bound |
| `v2/schemas/status-v9` | **no** (`55086d48…`) | managed-assets, selectorless, v9 boundary tests (via `compileWholeNativeStatusSchema`) |
| `v2/schemas/failure` | **no** (`8453e924…`) | managed-assets test |
| `v2/schemas/last-event-closure` | conformance pins | approved terminal capture test |
| `v2/schemas/review-acknowledged` | **no** (`e961efda…`) | acknowledged burn test |
| `v2/schemas/gate-result`, `transition-execution` | conformance pins | strict-and-bound (gate-result) |
| `v2/schemas/intended-untracked-selection` | V24 pins | strict-and-bound |
| `v2/schemas/consent`, `consent-v3` | V20 / V21 pins | strict-and-bound |
| `v2/schemas/operation`, `repair` | no | strict-and-bound |
| `v2/schemas/admitted-result`, `artifact-subject`, `assess`, `capture-result-dry-run`, `transition-binding` | no | whole-schema compilers (as `$ref` targets); first two also strict-and-bound |
| `v2/fixtures/capabilities.fixture` | V20 pins | — |
| `v2/fixtures/capabilities-v2.1.fixture`, `capabilities-v2.3.fixture` | V21 / V23 pins | v2.1 readable; v2.3 readable and older-count |
| `v2/fixtures/capabilities-v2.2.fixture` | no (`2877f36a…`) | v2.2 readable |
| `v2/fixtures/consent.fixture`, `consent-v3.fixture` | V20 / V21 pins | fixtures-validate, byte round-trip, runtime-identity tests |
| `v2/fixtures/start.fixture` | no (`50860f2c…`) | fixtures-validate |
| `v2/fixtures/start-v4.fixture` | V23 start pins | fixtures-validate |
| `v2/fixtures/status.fixture` | V20 pins | fixtures-validate |
| `v2/fixtures/status-v5.fixture` | V25 pins | fixtures-validate, v9 boundary test (as a base document) |
| `internal/cli/testdata/consent-v3-session.fixture.json` | no (`ec56af56…`, 2,865 bytes) | byte round-trip |
| `docs/review-integration.md` | no | two documentation tests (23 required strings, 13 stale strings, `14 strict JSON Schemas`) |

Notes for the v3 rewrite: the eight pin tests, the strict-and-bound header tables (9 v1 + 26 v2 `$id`s) and the
`URL(...)` addressing in `compileWholePublishedReviewSchema` are the parts tied to the v1/v2 layout. A new v3 tree can
be added beside them; moving or editing any v1/v2 file breaks these tests by design. Live CLI output is validated
against v2 `capabilities-v2.6`, `failure`, `status-v9`, `last-event-closure` and `review-acknowledged`, so a v3 wire
change needs those tests retargeted in the same change.

## Cross-file dependencies

Checked by compiling the package with the fourteen originals replaced by empty `package cli` files (`go vet -overlay`
stops at the first error; `go test -c -overlay … -gcflags=-e ./internal/cli` lists all). Undefined names, all in kept
files:

| Name and signature | Defined today in | Used by (kept files) | Goes to |
|---|---|---|---|
| `compileWholePublishedReviewSchema(t *testing.T, version, name string) *jsonschema.Schema` | `review_published_schema_conformance` | `review_assess`, `review_asset_provenance`, `review_rejected_disposition`, `review_repository_context`, `review_start_context`, `review_start_contract`, `review_transition_schema_drift` | File 3 |
| `validatePublishedReviewSchema(t *testing.T, schema *jsonschema.Schema, payload []byte)` | `review_published_schema_conformance` | `review_assess`, `review_asset_provenance`, `review_correction_request_unavailable`, `review_intended_untracked`, `review_next_transition_empty_candidate`, `review_next_transition_scope_recovery`, `review_next_transition_terminal`, `review_next_transition`, `review_rejected_disposition`, `review_repository_context`, `review_runtime_budget`, `review_start_context`, `review_start_contract`, `review_status_baseref_untracked`, `review_transition_schema_drift`, `review_unachievable_lens_slot` | File 3 |
| `decodeJSONObjectCopy(t *testing.T, payload []byte) map[string]any` | `review_provider_artifact_contract` | `review_transition_schema_drift` | File 3 |
| `schemaStringArray(t *testing.T, value any) []string` | `review_provider_artifact_contract` | `review_transition_schema_drift` | File 2 |
| `findCapabilityForbiddenField(value any, forbidden map[string]struct{}) string` | `review_capabilities` | `review_operation_contract`, `review_start_contract` | File 1 |
| `sortStrings(values []string)` | `review_status_contract` | `review_collect_transition_token`, `review_operation_contract` | File 4 |
| `assertReviewFailureMatchesPublishedSchema(t *testing.T, failure ReviewIntegrationFailure)` | `review_status_contract` | `review_start_empty_candidate` | File 4 |

No other declaration of the fourteen files is used elsewhere; no other package imports them (all `package cli`
internal tests). Not used outside the K6 files (`validateReviewCapabilitiesSchema` is shared by the two capabilities
files, both going to File 1): `capabilityFixtureExecutable`, `validateReviewCapabilitiesSchema`,
`stubReviewCapabilityIdentity`, the three START feature vars, `transitionArgumentValue`,
`retiredSnapshotIdentityForCLITest`, `relocateCompactRecordWithIdentities`, `assertHistoricalPendingSubject`,
`historicalGeneratedReviewingStatusFixture`, `historicalGeneratedFrozenContext`, `stageIssue2995HistoricalCLIStore`,
`claudeCommandSkillCollisions`. (`docs/specs/go/cli-r8.md` and `cli-r9.md` list some of these names among
test-only identifiers production code must not declare; renaming them only makes those lists stale.)

`reviewCapabilitiesExecutablePath` and `reviewCapabilitiesBuildInfoReader` are production seams; `cli_r9_contract_test`
stubs them on its own, so it does not depend on the K6 stub.

Declarations these files use from other files: see "Shared dependencies". Of those, the hosts outside K0 are e2e or
helper files rewritten by later units; whichever lands later keeps the names.

## References to these files elsewhere in the repo

`git grep` of the fourteen basenames as test-file names (excluding production files that share a stem, such as
`review_capabilities.go` and `review_status_contract.go` in `.refusal-ratchet-baseline.txt`, `cli-r*.md` symbol
tables, `large-packages-partition.md:28,30` and `reviewtransaction-t3.md:1033`):

- `docs/specs/go/test-triage.md:72` (the K6 row) and `docs/specs/go/test-triage.tsv` lines 121, 167, 168, 181, 184,
  207, 241, 256, 262, 277, 309, 313, 316, 339 (one per file).
- `docs/specs/go/tests-k0.md:398, 510, 699, 701, 703, 704, 705, 707` (lists of K0 helper users).
- `docs/specs/go/cli-r2.md:1123, 1124, 1127`; `cli-r3.md:1488`; `cli-r4.md:1235, 1236, 1247, 1252`;
  `cli-r5.md:1125, 1126` (and the test name `TestReviewConsentEnvelopeSerializedBytesUnchanged`, plus line 113 naming
  `testdata/consent-v3-session.fixture.json`); `cli-r6.md:119, 826`; `cli-r7.md:1013, 1015`; `cli-r8.md:1252`;
  `cli-r9.md:810, 813`.
- `docs/specs/go/reviewtransaction-t6.md:1251`; `reviewtransaction-t7.md:1365`.
- `lsh/tasks/review-session-permission.md:23` (history: an approved edit surface).
- Code comment only: `internal/cli/cli_r9_contract_test.go:394` and `review_named_continuation_test.go:80` name the
  production file `review_capabilities.go`, not the test.

No Go code, script or build file reads these test files by path. The path-based couplings are the data reads listed
above. The docs references are prose; after the rewrite they should point at the new file names (a doc-only
follow-up; no test reads those lines).

## Done criteria

1. The seven new files compile in package `cli` with the fourteen originals deleted, and every kept file compiles
   unchanged (the seven names above exist with the same signatures).
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. `git diff --stat -- contracts internal/cli/testdata docs/review-integration.md` is empty.
4. Counts: 44 test functions; 26 subtests = 5 (contract validation) + 1 (start inputs) + 4 (v9 boundaries) + 3
   (consent bytes) + 1 + 2 + 1 (consent identity) + 2 (frozen manifest) + 5 (repair refusals) + 2 (validator digest);
   plus 3 historical rows inside the start-inputs subtest; 32 pin entries in 8 pin tests; 9 + 26 schema header rows.
5. The selectorless test still skips under `-short`; nothing else does.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_asset_provenance_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_consent_relay_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_frozen_status_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_integration_contract_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_lock_contention_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_next_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repair_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_empty_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_transition_schema_drift_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/run_install_test.go` | deleted; rewritten as `internal/cli/install_fixtures_test.go` (`tests-k24.md`) |
