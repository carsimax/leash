# K19: maintenance verbs and managed-asset tests in internal/cli

Unit K19 rewrites, clean-room, eight inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K19). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive, and
the four shared declarations listed under "Cross-file dependencies" must keep their exact names and signatures,
because already rewritten files (K6 `compat_*`, K15, K16) call them.

**Snapshot.** Branch `feat/own-license-rewrite` at `205928ed2`. All eight files resolve with `git ls-files
internal/cli/<name>_test.go`; none is missing. 48 test functions, 81 subtests (`go test -count=1 -v -run
'^(<names>)$' ./internal/cli`, about 38 s; the slowest are `TestRejectedValidatorDispositionCompiledCLI` 7.4 s,
`TestNegotiatedBoundStatusResumesSameCaptureAfterManagedAssetsConverge` 2.9 s,
`TestReviewInspectCandidateRejectsTargetedBindingDecoys` 2.5 s, `TestReviewInspectCandidateReadsOnlyBoundFrozenTrees`
2.2 s, `TestReviewAbandonRefusalTerminatesInASuccessfulAbandon` 2.0 s). All 48 pass and none skipped on the snapshot
machine (`pandoc` was on PATH, so the optional CommonMark check ran).

Skips, parallelism and process state:
- Skips: `TestRejectedValidatorDispositionCompiledCLI` skips under `testing.Short()` (`builds and runs the CLI in
  disposable state`), and its Markdown-delimiter subtest skips when `/bin/sh` is missing (`requires /bin/sh`).
  `TestManagedAssetsContinuationUsesInvokingExecutable` skips when `os.Executable()` fails (`invoking executable
  unresolvable: <err>`). No other test skips.
- Parallel: only the three pure tests of File 4 call `t.Parallel()` (keep that). Every other test must stay
  sequential: they set HOME (`reviewEnabledHome`, K0, or a direct `t.Setenv("HOME")`/`t.Setenv("USERPROFILE")`),
  `TMPDIR`, `GIT_CONFIG_*`, the process cwd (`t.Chdir`), swap `os.Args` or the production var
  `reviewManagedAssetsExecutablePath` (`review_operation_contract.go`; restored at cleanup), or run child processes.
- Child processes: `TestNegotiatedBoundStatusResumesSameCaptureAfterManagedAssetsConverge` and
  `TestManagedAssetsContinuationUsesInvokingExecutable` re-execute the test binary itself with
  `LSH_TEST_CLI_STANDIN=1`, which the kept TestMain (`protocol_probe_test.go`) routes to the real `RunSync` dispatch.
  `TestRejectedValidatorDispositionCompiledCLI` builds `./cmd/lsh` with `go build` and runs it.
- Docs read: `TestRejectedValidatorDispositionCompiledCLI` reads `docs/review-authority-threat-model.md` (see File 5).

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file(s) |
|---|---:|---:|---|---|
| review_asset_provenance | 862 | 16 (23 subtests) | 1 shared + 5 local | `review_maintenance_fixtures_test.go` (helpers), `review_managed_assets_gate_test.go` (16) |
| review_repair | 657 | 12 (11 subtests) | 2 shared + 2 local + 1 dead | `review_maintenance_fixtures_test.go` (helpers), `review_damaged_store_repair_test.go` (12) |
| review_repair_transition | 223 | 3 (2 subtests) | 1 local + 1 dead | `review_disposition_transition_test.go` (3) |
| review_rejected_disposition | 382 | 1 (15 subtests) | 2 local | `review_rejected_release_e2e_test.go` (1) |
| review_inspect_candidate | 333 | 7 (30 subtests) | 1 shared + 7 local + 1 dead | `review_maintenance_fixtures_test.go` (helper), `review_frozen_inspection_test.go` (7) |
| review_abandon | 170 | 4 | 3 local | `review_lineage_release_test.go` (4) |
| review_abandon_message | 187 | 1 | 4 local | `review_lineage_release_test.go` (1) |
| review_reclaim | 137 | 4 | 1 local | `review_store_residue_test.go` (4) |
| **total** | **2,951** | **48 (81 subtests)** | | 8 new files |

Subtest count: 4 (recorded skew) + 1 (plain verbs) + 5 (collect captures, one per registry row) + 1 (bound STATUS) +
8 (invoking executable: 4 renderer + 4 round-trip) + 4 (unsafe identities) = 23; 3 + 8 = 11 (repair); 2 (transition);
2 + 1 + 6 + 6 = 15 (rejected disposition: two top rows, the nested `verbatim shell preflight`, and six leaf subtests
under each path); 6 + 15 + 9 = 30 (inspect candidate). Total 81.

None of the eight names exists in `internal/cli` today, none is proposed in `tests-k0.md` to `tests-k18.md` or
`tests-k20.md` to `tests-k22.md`, and `git grep` of each stem (`review_maintenance_fixtures`, `review_managed_assets_gate`,
`review_damaged_store_repair`, `review_disposition_transition`, `review_rejected_release`, `review_frozen_inspection`,
`review_lineage_release`, `review_store_residue`) is empty. No new name contains an original basename
(`review_asset_provenance`, `review_repair`, `review_repair_transition`, `review_rejected_disposition`,
`review_inspect_candidate`, `review_abandon`, `review_abandon_message`, `review_reclaim`), and none is a prefix of one,
so searches for old and new names never overlap. Every new file is `package cli` (internal: the tests touch
unexported identifiers). The grouping is a proposal; any split is fine as long as each test and helper lands exactly
once. Do not reuse an original basename: the originals are deleted.

**Names.** Keep every `Test…` name unchanged (no doc cites one, but the triage and the R-specs refer to these tests by
behavior, and the naming keeps `go test -run` history usable). Keep the four shared declarations with their exact
signatures (File 1). Names of K19-internal and local helpers are free; the names given below are the originals, reuse
them or not. Do not recreate the three dead helpers (see "Cross-file dependencies").

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`. Every check is Fatal unless marked "Error" (`t.Error`/`t.Errorf`, the test goes
  on). "Log" means `t.Log`/`t.Logf`. Quoted messages are the original Fatal texts; keep their wording, the formatting
  verbs may differ. "No error" means a non-nil error is Fatal with the error (the original used a one-line
  require helper, File 1).
- `V2` = `ReviewIntegrationContractV2` = `lsh.review-integration/v2`. `RT.` abbreviates package `reviewtransaction`.
  `n×"c"` means `strings.Repeat("c", n)`. `sha(c)` = `"sha256:" + 64×c`.
- `initReviewCLIRepo` (K0) gives a fresh repo with one commit `base` holding `tracked.txt` = `base\n`. "git X" means
  `runReviewCLIGit(t, repo, X...)` (K0; Fatal on error, returns stdout).
- `writeReviewStartCandidate(t, repo, path, contents, mode)` (K11) writes the file (creating parents) and runs `git
  add` when Git did not know the path; a known path is only rewritten.
- "Run `args`" = `RunReview(args, &buf)` (production dispatcher; first word is the verb). "Strict decode" =
  `decodeStrictReviewJSON` (K0, unknown fields refused).
- "Stale home" = the home's install state records the managed-asset digest `sha256:stale` (File 1,
  `staleManagedReviewerAssets`). "Converge the home" = record the real `managedAssetDigest()` instead.
- "Selectorless STATUS" = Run `["status", "--cwd", repo, "--contract", V2, "--agent", "claude-code",
  "--next-transition"]`, no error (message names the step and the output), then strict-decode a
  `ReviewTargetStatusResult`.
- "Test continuation command (agent)" = `managedAssetsExecutableToken(os.Executable()) + " sync --agent " + agent`
  (File 1). "Agentless continuation command" = `managedAssetsExecutableToken(os.Executable()) + " sync"`.
- "Status v9 schema" = `compileWholeNativeStatusSchema(t, "status-v9.schema.json")`; "published schema (name)" =
  `compileWholePublishedReviewSchema(t, "v2", name)`; "validate against S" = `validatePublishedReviewSchema(t, S,
  payload)`.

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `managedAssetProvenanceRefusal` (`review_asset_provenance.go`) | ``managed reviewer assets are outdated; run `lsh sync` `` (no trailing space; ends with a backtick) |
| `reviewRepairTruncatedContinuation` (`review_repair.go`) | ``this authority store exceeds the bounded repair assessment, so nothing was classified here; classify every entry with `lsh review inspect-authority` `` |
| `reviewUndeclaredRuntimeIdentitySlot` | `<your-runtime-identity>` |
| `reviewTargetedValidationPurpose` | `targeted-validation` |
| `reviewNextTransitionExecute` / `Collect` / `Stop` | `execute` / `collect` / `stop` |
| `ReviewMutationNotStarted` / `ReviewMutationUnknown` | `not_started` / `unknown` |
| `ReviewRepairModePreflight` / `Execute` | `preflight` / `execute` |
| `ForecastHorizonTerminal` | `terminal` |
| `RT.TargetApplicabilityUnrelated` / `Corrupted` | `unrelated` / `corrupted` |
| `RT.TargetStatusActionRepairAuthority` / `TargetStatusActionStop` | `repair_authority` / `stop` |
| `RT.ReplayabilityManualActionRequired` | `manual_action_required` |
| `RT.AuthorityRepairUnsupported` / `Ambiguous` / `Truncated` | `unsupported` / `ambiguous` / `truncated` |
| `RT.CompactReclaimCommitted` | `committed` |
| `RT.AuthorityStatusIncomplete` | `incomplete-store-entry` |
| `RT.CompactAbandonReasonOperatorDisposition` | `operator_disposition` |
| `RT.MaxFrozenCandidateDiffBytes` | `4 << 20` |
| `RT.StateEscalated` | `escalated` |
| `RT.ErrConcurrentUpdate` | `errors.New("review transaction changed concurrently")` |

Production functions and vars the tests call directly (non-test files of `internal/cli` unless `RT.`):
`managedAssetDigest() (string, error)`, `authorizeManagedReviewerAssets() error` (both `review_asset_provenance.go`),
`withPlainReviewContinuation(err error) error`, `managedAssetsContinuation(agent string, staleAssets []string)
*ReviewStopContinuation`, `managedAssetsExecutableToken(path string) string`,
`validManagedAssetsContinuationCommand(command string) bool`, `reviewPreflightRefusal(reason reviewPreflightReason, err
error) error`, `reviewPreflightManagedAssetsReason`, `newReviewIntegrationFailure(operation string, args []string,
runErr error) ReviewIntegrationFailure`, `emitReviewIntegrationFailure(stdout io.Writer, failure
ReviewIntegrationFailure) error`, `reviewIntegrationOperationRegistry` (rows with `Operation`, `Command`,
`CollectCapture`), the var `reviewManagedAssetsExecutablePath func() (string, error)` (default `os.Executable`), and
the type `*reviewIntegrationPreflightError` (unexported field `continuation *ReviewStopContinuation`) (all
`review_operation_contract.go`); `reviewStopReasonNarration` (`review_narration.go`); `reviewCapabilitiesBuildIdentity(
packageVersion string) (ReviewCapabilitiesBuild, error)`, `validReviewCapabilitySHA256(string) bool`
(`review_capabilities.go`); `AppVersion`; `discoverCompactFacadeReview(ctx, repo, lineage string, _ bool) (RT.CompactStore,
RT.CompactRecord, error)` (`review_facade.go`); `RunReviewAbandon`, `RunReviewInspectAuthority`,
`RunReviewInspectCandidate(args []string, stdout io.Writer) error`, `runReviewInspectCandidate(args []string, help
io.Writer, deps reviewInspectCandidateDeps) ([]byte, error)`, `reviewInspectCandidateDependencies()
reviewInspectCandidateDeps` (fields `resolve`, `discover`, `inspect`, `timeout`, `operationContext`;
`review_inspect_candidate.go`), `RunReviewFacadeStart`; `newReviewRepairPreflightResult(assessment
RT.AuthorityRepairAssessment) ReviewRepairResult` (`review_repair.go`); `newReviewNextTransition(status
ReviewTargetStatusResult, selectedLenses []string, artifacts []ReviewTransitionArtifact, artifactErr error, input
reviewNextTransitionInput) ReviewNextTransition` (`review_next_transition.go`); `canonicalProviderRoleResult(any)
([]byte, error)`; `SplitPrintedCommandWords(line string) ([]string, error)`; `SetGlobalReviewMode(ctx, repo string,
enabled bool)`. `RT.`: `CompactAuthoritativeStore`, `InventoryAuthority(ctx, repo)`,
`DeriveAuthorityDispositionPlanAtRepo(ctx, repo, actor, reason string) (AuthorityDispositionPlan, error)`,
`DeriveReviewRepositoryContextHandle(ctx, repo, ReviewRepositoryContextBinding) (string, error)`,
`UnsupportedAuthorityRepairAssessment()`. Package `internal/state`: `state.Read(home)`, `state.Write(home,
InstallState)` (fields `InstalledAgents`, `ManagedAssetDigest`).

## Shared dependencies (defined elsewhere; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes HOME; with `LSH_TEST_CLI_STANDIN=1` it instead runs `RunSync(args[1:])` for `sync` (agent lookups stubbed present) and exits. |
| `reviewEnabledHome`, `initReviewCLIRepo`, `runReviewCLIGit`, `decodeStrictReviewJSON`, `decodeReviewIntegrationFailure(t, payload) ReviewIntegrationFailure`, `decodeCaptureRefusalEnvelope(t, err, output) ReviewIntegrationFailure`, `reviewCLIAuthorityRoot(t, repo) string`, `readReviewOperationFile(t, path) []byte`, `writeReconcileCLIRecord(t, repo, state) string`, `writeInspectCLIRecoveryPair(t, repo, prefix string, unchanged bool, authorization string)` | `testhelpers_test.go` (K0) | `decodeCaptureRefusalEnvelope` requires a typed `*ReviewIntegrationFailureError`, non-empty stdout, and a strict, matching envelope. `reviewCLIAuthorityRoot` = `<git-common-dir>/lsh/review-transactions`. `writeReconcileCLIRecord` writes `<root>/v2/<lineage>/review-state.json` and returns the revision. `writeInspectCLIRecoveryPair` seeds an escalated `<prefix>-predecessor` and a recovered `<prefix>-successor` carrying `authorization` (see `tests-k0.md`). |
| `assertReviewAuthorityUnchanged(t, repo, lineage string, store RT.CompactStore, before RT.CompactRecord)` | `testhome_test.go` (owner, kept) | Re-discovers the lineage; Fatal `review step mutated review authority: …` unless the record is deep-equal and `store.Dir` is set. |
| `writeReviewStartCandidate`, `boundNegotiatedStartArgs(t, args) []string`, `runNegotiatedReviewStart(t, repo, lineage) ReviewIntegrationStartResult`, `decodeNegotiatedReviewStart(t, payload) ReviewIntegrationStartResult` | `review_start_fixtures_test.go` (K11) | |
| `compileWholeNativeStatusSchema(t, name) *jsonschema.Schema` | `review_status_schema_helpers_test.go` (K13) | |
| `compileWholePublishedReviewSchema(t, version, name) *jsonschema.Schema`, `validatePublishedReviewSchema(t, schema, payload)` | `compat_published_schema_test.go` (K6) | The second Fatals unless the schema accepts `payload`. |
| `rctx2ReviewRepositoryContextForTest(t, repo, binding) string`, `replaceReviewContextArgument(t, args, handle) []string` | `review_context_e2e_test.go` (K10) | The first derives the handle and **chdirs into `repo`**. The second replaces the value after `--repository-context`. |
| `newArtifactReview(t, high bool) (string, ReviewFacadeStartResult, RT.CompactStore, RT.CompactRecord)`, `admittedReviewerPayloadForTest(t, repo, record, lens string, order int, evidence ...string) []byte`, `providerCorrectionReadyWithoutVerificationEvidence(t, startArgs ...string) (string, string, RT.TargetedValidationRequest)`, `assertApprovedAcknowledgementTransition(t, transition, repo, lineage, target, revision string)`, `assertApprovedCompactAuthorityBurned(t, store, lineage string)` | `review_capture_fixtures_test.go` (K15) | `newArtifactReview` does not set HOME; `false` gives `tracked.txt` = `candidate\n` with lenses `[review-reliability]`; `true` gives a new `service-token.ts` with four lenses. `providerCorrectionReadyWithoutVerificationEvidence` ends `correction_required` with a targeted validation request (repo, lineage, request). |
| `partiallyCapturedReview(t) (repo, lineage, snapshotIdentity string, captured []string, missing string)` | `review_capture_lifecycle_fixtures_test.go` (K16) | High-risk review with all lenses but the last captured. |
| `pristineReviewingCLIFixture(t, repo) (revision, snapshotIdentity string)`, `abandonBindingFromInventory(t, repo, lineage, revision, snapshotIdentity, actor, reason string) string`, `staleReviewingAbandonBinding(t, repo, revision, snapshotIdentity string) string`, `staleReviewingAbandonArgs(repo, revision, authorization string) []string` | `cli_regression_test.go` (K1) | Lineage `abandon-stale-reviewing`; the binding renders `RT.RenderCompactAbandonAuthorization` from the inventory's `DiscardedWork`. |
| `stubClaudeProviderResult(t, raw []byte)` | `review_test_helpers_test.go` (kept helper) | Makes the provider adapter return `raw` for `claude-code`, restored at cleanup. |

---

## File 1: `review_maintenance_fixtures_test.go` (shared helpers, no tests)

Shared declarations: keep the exact names and signatures; each starts with `t.Helper()` where it takes `t`.

1. **`newCandidateInspectionReview(t *testing.T, tracked string, hostile bool) (string, []string,
   reviewtransaction.CompactRecord, int)`** (from review_inspect_candidate). Users: review_inspect_candidate (K19, 5
   calls), `review_lens_block_e2e_test.go` (K16, 6 calls), `review_lens_block_assembly_test.go` (K16, 3 calls),
   `review_terminal_closure_e2e_test.go` (K15, 1 call; it passes the returned args to `capture-result` as a binding).
   Behavior: calls `reviewEnabledHome` itself, then `initReviewCLIRepo`; writes `tracked.txt` = `tracked` (known path,
   so only rewritten); when `hostile`, also writes the new path `drive name 'quote';$.txt` = `hostile path\n` (staged
   by the helper). Runs `runNegotiatedReviewStart(t, repo, "inspect-candidate")`, loads the compact record of the
   started lineage (`RT.CompactAuthoritativeStore` + `Load`, both Fatal on error). Returns, in order:
   - `repo`;
   - the binding args, exactly `["--cwd", repo, "--cwd", repo, "--repository-context",
     started.RepositoryContext.Handle, "--expected-revision", started.RepositoryContext.Revision, "--lineage",
     started.LineageID, "--target", started.RepositoryContext.TargetIdentity, "--lens", started.SelectedLenses[0],
     "--order", "0"]` (keep the duplicated `--cwd` exactly as written; callers pass these args on verbatim);
   - the loaded record;
   - the index of `tracked.txt` in `record.State.InitialSnapshot.Paths` (Fatal `snapshot paths omit tracked.txt:
     <paths>` when absent). With `hostile` the paths are `["drive name 'quote';$.txt", "tracked.txt"]`, so the index
     is 1; without, 0.
2. **`staleManagedReviewerAssets(t *testing.T, home string)`** (from review_asset_provenance). Users: File 2 (many),
   `compat_published_schema_test.go` (K6, 1 call). Records the digest `sha256:stale` through the helper below. It must
   not blank other state: a fixture's explicit global review mode `on` has to survive.
3. **`retireCompactAuthorityForReviewRepairTest(t *testing.T, store reviewtransaction.CompactStore, record
   reviewtransaction.CompactRecord) []byte`** (from review_repair). Users: File 3 (1 call),
   `compat_authority_history_test.go` (K6, 1 call). Rewrites the record on disk as if written by an older build:
   on a copy of `record.State`, both `InitialSnapshot.Identity` and `CurrentSnapshot.Identity` become the retired
   identity of that snapshot (formula below); the state is serialized with `json.Marshal`; the revision becomes
   `"sha256:" + hex(SHA-256("lsh.review-state/v2\x00" + <state JSON>))`; the record (that state and revision) is
   serialized with `json.MarshalIndent(record, "", "  ")` plus `\n` and written to `store.StatePath()` with mode
   0644. Returns the written bytes. Fatal on any marshal or write error.
   - Retired snapshot identity (local; name free, original `retiredReviewSnapshotIdentityForRepairTest`): a
     SHA-256 over a domain prefix then framed values. Prefix: `lsh.review-snapshot/base-workspace-overlay/v1\x00`
     when `Kind == RT.TargetBaseWorkspaceOverlay`; else `lsh.review-snapshot/v2\x00` when `Projection ==
     RT.ProjectionStaged`; else `lsh.review-snapshot/v1\x00`. Values: `[Kind, BaseTree, CandidateTree, PathsDigest,
     IntendedUntrackedProof]`, or for the staged projection `[Kind, Projection, BaseTree, CandidateTree, PathsDigest,
     IntendedUntrackedProof]`; then every `IntendedUntracked` entry, then every `LedgerIDs` entry, each value framed
     as `<decimal byte length>\x00<value>\x00`. Result `"sha256:" + hex`.
4. **`authorityDispositionAuthorization(plan reviewtransaction.AuthorityDispositionPlan) string`** (from
   review_repair). Users: File 3 (3 calls), `compat_authority_history_test.go` (K6, 1 call). Pure. Returns these lines
   joined by `\n`, no trailing newline: `lsh.review-disposition-authorization/v1`, `schema=<plan.Schema>`,
   `repository=<plan.RepositoryBinding>`, `class=<plan.AnomalyClass>`, `plan_digest=<plan.PlanDigest>`,
   `inventory_revision=<plan.AuthorityInventoryRevision>`, `actor=<plan.Actor>`, `reason=<plan.Reason>`. It mirrors
   the production binding (`authorityDispositionAuthorizationBinding` in `internal/reviewtransaction`) without
   calling it; keep it independent.

K19-internal helpers that may live here or next to their users (names free):

5. **Record managed-asset digest (t, home, digest)** (original `recordManagedAssetDigest`). Reads the user state with
   `state.Read(home)`; a not-exist error is fine (start from the zero state), any other error is Fatal. Sets only
   `ManagedAssetDigest = digest` and writes it back with `state.Write` (no error). Used by item 2 and by File 2.
6. **Forged disposition authorization** (original const `dispositionForgedAuthorization`), exactly
   `lsh.review-recovery-authorization/v1\npredecessor_lineage=impossible-mismatch\npredecessor_revision=impossible\ntarget_identity=impossible\nactor=maintainer@example.com\nreason=impossible`.
   It is schema-prefixed but binds to content no real edge has, so the store classifies the pair as
   `content_mismatched_recovery_authorization` (an eligible leaf). Used by File 3 (6 calls).

---

## File 2: `review_managed_assets_gate_test.go` (16 tests from review_asset_provenance)

### Local helpers (names free)

- **Continuation splitter** (original `splitContinuationCommand(command string) []string`). Splits one rendered
  command into argv by unquoting, never by a shell, and is written independently of the production renderer. Rules,
  scanning bytes left to right with a current open quote (none, `'` or `"`):
  - inside `"`: the pair `\"` yields a literal `"`; the closing `"` ends the quote; every other byte, backslashes
    included, is literal;
  - inside `'`: everything is literal until the closing `'`;
  - outside quotes: `\` followed by `'` or `"` yields that quote literally; a `\` before anything else stays
    literal; `'` or `"` opens a quote; a space or tab ends the current token (empty tokens are not emitted); any
    other byte is appended.
  The last token is flushed at the end.
- **No error / error containing** (originals `requireManagedAssetProvenanceNoError`,
  `requireManagedAssetProvenanceError`): the first Fatals with the error; the second Fatals `delivery error = <err>,
  want <want>` unless the error is non-nil and its text contains `want`.
- **Stale or converged home**: see Conventions and File 1.

### Test: `TestManagedReviewerAssetProvenanceRefusesOnlyRecordedSkew`

Pins: only a recorded digest that disagrees with this binary's is refused; a home that never installed anything, or
whose state has no digest, or whose digest matches, is not refused (refusing would block `go install` users).

`digest` = `managedAssetDigest()` (no error). Three subtests from a map (order free), each with a fresh temp dir as
`HOME` and `USERPROFILE` (`t.Setenv`), then its persistence step, then `authorizeManagedReviewerAssets()` must return
nil (Fatal `authorize = <err>, want no refusal`):
- `no state file at all`: nothing persisted.
- `state without a recorded digest`: `state.Write(home, {InstalledAgents: ["claude-code"]})` (no error).
- `digest matching this binary's assets`: `state.Write(home, {ManagedAssetDigest: digest})` (no error).

Fourth subtest `recorded digest that disagrees`: fresh temp HOME/USERPROFILE, stale home; the authorize error must
contain `managedAssetProvenanceRefusal` (the error-containing helper).

### Test: `TestPlainReviewVerbsRenderManagedAssetsContinuation`

Pins: a plain verb with no negotiated failure envelope (abandon) renders the executable-anchored sync command into its
refusal text, keeps both digests, keeps the typed preflight refusal, and writes nothing.

One subtest `abandon`. `home = reviewEnabledHome`, `repo = initReviewCLIRepo`, stale home. Call
`RunReviewAbandon(["--cwd", repo, "--lineage", "lineage", "--expected-revision", "revision", "--reason", "reason",
"--actor", "actor", "--maintainer-authorization", "authorization"], &out)`. It must fail (Fatal `stale managed assets
abandon succeeded: <out>`). `command` = `managedAssetsContinuation("", nil).Command`. The error text must contain each
of: `managedAssetProvenanceRefusal`, `recorded digest sha256:stale`, `this binary embeds ` (trailing space), and
`continue with: ` + `command` (Fatal `abandon refusal = <text>, want it to contain <want>`). `errors.As` into
`*reviewIntegrationPreflightError` must succeed with a non-nil `continuation` whose `Command == command` (Fatal
`abandon refusal lost the typed continuation: …`). `out` must be empty (Fatal `refused abandon wrote output: …`).

### Test: `TestPlainReviewContinuationLeavesOtherErrorsUnchanged`

Pins: only a typed refusal carrying a continuation gains the rendered command. Pure. For each of `nil`,
`errors.New("plain failure")`, and `reviewPreflightRefusal(reviewPreflightManagedAssetsReason, errors.New("typed
without continuation"))`, `withPlainReviewContinuation(err)` must return the identical error value (`==`; Fatal
`withPlainReviewContinuation(<err>) = <got>, want the same error`).

### Test: `TestNegotiatedReviewStartClassifiesStaleManagedAssetsBeforeAuthority`

Pins (#3299, #4170, #4434): a negotiated START under a stale home refuses in preflight with the typed
`managed_assets_outdated` failure, both digests in the cause, and an executable-anchored sync continuation bound to the
agent; the failure contract refuses a multiline command.

`home = reviewEnabledHome`, `repo = initReviewCLIRepo`; write `docs/stale-assets.md` = `# Candidate\n` (new); stale
home. Run `boundNegotiatedStartArgs(["start", "--contract", V2, "--cwd", repo, "--agent", "claude-code", "--consent",
"granted"])`; it must fail (Fatal `stale managed assets START succeeded: …`). `decodeReviewIntegrationFailure` on the
output must give `Operation == "review.start"`, `Phase == "preflight"`, `Code == "managed_assets_outdated"`,
`MutationOutcome == not_started`, `NextAction == "stop"` (Fatal `stale managed assets failure = …`). `Cause` must equal
exactly `managedAssetProvenanceRefusal + " (recorded digest sha256:stale, this binary embeds " + <managedAssetDigest()>
+ ")"`. `Continuation` must be non-nil with `Operation == "sync"`, `Command ==` test continuation command
(`claude-code`), `Agent == "claude-code"`, `StaleAssets == ["sha256:stale"]` (Fatal `stale managed assets continuation
= …`). `failure.Validate()` must pass (Fatal `stale managed assets failure does not satisfy its published contract:
…`). A copy of the failure whose continuation (a copied struct, not the shared pointer) has `Command =
"'/tmp/gentle\nai' sync --agent claude-code"` must fail `Validate()` (Fatal `FAILURE accepted a multiline
managed-assets continuation command`).

### Test: `TestCaptureResultClassifiesStaleManagedAssetsAsTypedRefusal`

Pins (#4379): the capture-time gate publishes the same not-started `managed_assets_outdated` refusal as START, with an
agentless executable-anchored continuation, a schema-valid envelope, and untouched authority (it used to fall through
to `operation_outcome_unknown`).

`home = reviewEnabledHome`; `(repo, started, _, record) = newArtifactReview(t, false)`; `lens =
record.State.SelectedLenses[0]`. Write `admittedReviewerPayloadForTest(t, repo, record, lens, 0)` to
`<TempDir>/result.json` (0o600). `(store, before) = discoverCompactFacadeReview(t.Context(), repo, started.LineageID,
false)` (no error). Stale home. Run `["capture-result", "--cwd", repo, "--lineage", started.LineageID, "--target",
record.State.InitialSnapshot.Identity, "--lens", lens, "--order", "0", "--input", <path>]` and pass the error and
output to `decodeCaptureRefusalEnvelope`. The envelope must have `Operation == "review.capture-result"`, `Phase ==
"preflight"`, `Code == "managed_assets_outdated"`, `MutationOutcome == not_started`, `NextAction == "stop"`, `LineageID
== started.LineageID` (Fatal `stale managed assets capture envelope = …`); `Cause` must start with
`managedAssetProvenanceRefusal` (Fatal `stale managed assets cause = <cause>, want prefix <refusal>`); `Continuation`
must be non-nil with `Operation == "sync"`, `Command ==` the agentless continuation command, `Agent == ""`,
`StaleAssets` deep-equal `["sha256:stale"]` (Fatal `stale managed assets capture continuation = …`). Validate the
output against published schema `failure.schema.json`, then `assertReviewAuthorityUnchanged(t, repo,
started.LineageID, store, before)`.

### Test: `TestManagedAssetsGateRefusalIsTypedForEveryCaller`

Pins (#4379): the shared gate itself returns a typed preflight refusal naming both digests, which classifies as the
not-started `managed_assets_outdated` preflight with a continuation, never the unknown-outcome default.

Fresh temp HOME/USERPROFILE (`t.Setenv`), stale home. `err = authorizeManagedReviewerAssets()`; `errors.As` into
`*reviewIntegrationPreflightError` must succeed (Fatal `managed-asset gate error = <type> <err>, want a typed preflight
refusal`). `err.Error()` must equal exactly `managedAssetProvenanceRefusal + " (recorded digest sha256:stale, this
binary embeds " + <managedAssetDigest()> + ")"` (Fatal `managed-asset gate text = …`). `newReviewIntegrationFailure(
"review.repair", ["--contract", V2], err)` must have `Code == "managed_assets_outdated"`, `Phase == "preflight"`,
`MutationOutcome == not_started`, a non-nil `Continuation` (Fatal `managed-asset gate failure = …`), and pass
`Validate()` (Fatal `managed-asset gate failure does not satisfy its contract: …`).

### Test: `TestManagedAssetsNarrationMatchesTheAgentlessContinuation`

Pins (#4379 review): the human narration for `managed_assets_outdated` matches the continuations the refusal carries.
Pure. `statement = reviewStopReasonNarration["managed_assets_outdated"]`. It must contain each of (Error per miss,
`managed_assets_outdated narration lacks <want>: <statement>`): `` `lsh sync` ``, `` `lsh sync --agent
<your-runtime-identity>` `` (built from `reviewUndeclaredRuntimeIdentitySlot`), `the one the last sync recorded and the
one this binary carries`, `still differ after a sync that completed successfully (a failed or partial sync`. It must
not start with ``Run `lsh sync --agent`` and must not contain `stops before it starts` (Error `managed_assets_outdated
narration still reads as a START-only refusal: …`).

### Test: `TestCollectCaptureManagedAssetsRefusalPublishesOnlyUnderV2`

Pins (#4379 review): capture verbs carry no `--contract`, so the classifier files them under the default v2 identity
with the continuation attached, and emission keeps that identity.

Fresh temp HOME/USERPROFILE, stale home. For every row of `reviewIntegrationOperationRegistry` with `CollectCapture`
set, a subtest named by the row's `Command` (on the snapshot: `capture-correction-plan`, `capture-refuter`,
`capture-result`, `capture-unachievable`, `capture-validation`; the test derives them, do not hard-code):
`newReviewIntegrationFailure(row.Operation, nil, authorizeManagedReviewerAssets())` must have `Contract == V2`, `Code ==
"managed_assets_outdated"` and a non-nil `Continuation` (Fatal `classified collect capture failure = …, want the v2
envelope carrying the continuation`), pass `Validate()`, emit without error through `emitReviewIntegrationFailure` into
a buffer, and `decodeReviewIntegrationFailure` of that buffer must keep `Contract == V2` and a non-nil `Continuation`
(Fatal `emitted collect capture failure = …`). After the loop, zero matching rows is Fatal `no CollectCapture rows in
reviewIntegrationOperationRegistry; the extraction is stale`.

### Test: `TestNegotiatedReviewStartWithCurrentManagedAssetsStillStarts`

Pins: a converged home does not block START. `home = reviewEnabledHome`, `repo = initReviewCLIRepo`; write
`docs/current-assets.md` = `# Candidate\n` (new); converge the home. Run the same bound START as the stale-START test;
no error (Fatal `current managed assets START refused: …`). `decodeNegotiatedReviewStart` of the output must pass
`Validate()` and have a non-empty `LineageID` (Fatal `current managed assets START = …, validate = …`).

### Test: `TestNegotiatedStatusReportsManagedAssetsOutdatedBeforeOfferingStart`

Pins (#3299/#4170): selectorless STATUS classifies a stale digest and names the exact sync continuation before it
ever offers a START; once the digest converges, the same candidate is offered again.

`home = reviewEnabledHome`, `repo = initReviewCLIRepo`; write `docs/status-stale-assets.md` = `# Candidate\n` (new);
stale home. Selectorless STATUS: `Applicability == unrelated`, transition non-nil with `Kind == stop`, `ReasonCode ==
"managed_assets_outdated"`, nil `Execute` (Fatal `stale managed assets STATUS transition = …`). Its `Continuation`
must be non-nil with `Operation == "sync"`, `Command ==` test continuation command (`claude-code`), `Agent ==
"claude-code"`, `StaleAssets == ["sha256:stale"]` (Fatal `stale managed assets STATUS continuation = …`). Validate the
output against status v9. Converge the home; selectorless STATUS again: transition `Kind == execute`, `ReasonCode ==
"fresh_target_ready"`, non-nil `Execute` with `Operation == "review.start"` (Fatal `converged managed assets STATUS
transition = …`).

### Test: `TestNegotiatedBoundStatusResumesSameCaptureAfterManagedAssetsConverge`

Pins: bound STATUS suspends capture offers under a stale digest without changing authority, and after running the
advertised sync it resumes the identical capture slot.

One subtest `reviewer` (the original's table has only this row; its other branch is unreachable, drop it).
`home = reviewEnabledHome`; `(repo, _, _, record) = newArtifactReview(t, false)`; `lineage =
record.State.LineageID`; `(store, before) = discoverCompactFacadeReview(…, false)` (no error). "Bound STATUS" here =
Run `["status", "--cwd", repo, "--lineage", lineage, "--contract", V2, "--agent", "claude-code",
"--next-transition"]` (no error), strict decode, `Validate()` (no error), validate against status v9.

- `initial` = bound STATUS: its transition must have a `Collect` with at least one input (Fatal `initial STATUS did not
  offer a capture: …`), and the first input must carry a non-nil `ArtifactSubject` (Fatal `initial STATUS did not
  offer a provider-bound capture: …`).
- Stale home. `stale` = bound STATUS: transition non-nil, `Kind == stop`, `ReasonCode == "managed_assets_outdated"`,
  and nil `Execute`, `Collect`, `CorrectionRequest`, `UnachievableLensSlots` (Fatal `stale bound STATUS must offer only
  stop/managed_assets_outdated: …`). Its continuation: `Operation == "sync"`, `Agent == "claude-code"`, `Command ==`
  test continuation command (`claude-code`), `StaleAssets` deep-equal `["sha256:stale"]` (Fatal `stale bound STATUS
  continuation = …`). `Authority` deep-equal and `TargetIdentity` equal to `initial`'s (Fatal `stale STATUS changed
  authority or target`). `assertReviewAuthorityUnchanged`.
- Split the continuation command with the continuation splitter and run argv directly (no shell) as a child process
  with the current environment plus `LSH_TEST_CLI_STANDIN=1`; it must succeed (Fatal `advertised sync failed: <err>\n<combined
  output>`).
- `converged` = bound STATUS: `NextTransition` and `Authority` deep-equal `initial`'s and `TargetIdentity` equal (Fatal
  `converged STATUS did not resume the identical authority and capture slot`). `assertReviewAuthorityUnchanged` again.

### Test: `TestManagedAssetsStopTransitionCarriesExactlyOneSignal`

Pins (#3299/#4170): the STATUS envelope carries exactly one signal for a stale digest; `Validate()` refuses a
multiline continuation command, the stop without its continuation, and a continuation attached to an execute
transition.

`home = reviewEnabledHome`, `repo = initReviewCLIRepo`; write `docs/dual-signal.md` = `# Candidate\n` (new); stale
home. Selectorless STATUS `stale`: transition `Kind == stop`, `ReasonCode == "managed_assets_outdated"`, non-nil
`Continuation` (Fatal `baseline stale managed assets STATUS = …`); `stale.Validate()` passes (Fatal `baseline stale
managed assets STATUS should validate: …`). On independent copies (copy the result, the transition and the
continuation; never mutate `stale` itself):
- continuation `Command = "'/tmp/gentle\rai' sync --agent claude-code"` → `Validate()` must fail (Fatal `STATUS accepted
  a multiline managed-assets continuation command`);
- transition `Continuation = nil` → must fail (Fatal `STATUS accepted a managed_assets_outdated stop with no sync
  continuation`).

Converge the home; selectorless STATUS `converged` must have transition `Kind == execute` (Fatal `converged managed
assets STATUS = …`). A copy whose transition (copied) carries `Continuation = &ReviewStopContinuation{Operation:
"sync", Command: "lsh sync --agent claude-code", Agent: "claude-code"}` must fail `Validate()` (Fatal `STATUS accepted
a sync continuation attached to an executable START transition`).

### Test: `TestManagedAssetsContinuationUsesInvokingExecutable`

Pins (#4434): the continuation runs the binary that refused, not whatever `lsh` is on PATH: quoting, fallback, the
published pattern, round-trip decoding, and end-to-end convergence by running the printed command through a shell.

`invoking = os.Executable()`; on error, skip. Expected quoting (local, independent of production): a path is "bare"
when it is non-empty and every byte is in `[a-zA-Z0-9]` or one of `/ . _ + = @ : , -`; a bare path is used as is;
otherwise it is wrapped in single quotes with each `'` replaced by `'\''`.

Renderer subtests (map, order free). Each swaps `reviewManagedAssetsExecutablePath` for the row's function and sets
`os.Args` to `["lsh"] + os.Args[1:]` (so argv zero is relative), restoring both at cleanup; then
`managedAssetsContinuation("claude-code", ["sha256:stale"]).Command` must equal the want (Fatal `continuation command =
<got>, want <want>`) and satisfy `validManagedAssetsContinuationCommand` (Fatal `continuation command <c> does not
satisfy the published pattern`):

| Subtest | Executable resolver returns | Want |
|---|---|---|
| `posix path with shell expansion uses single quotes` | `/opt/$HOME/lsh`, nil | `'/opt/$HOME/lsh' sync --agent claude-code` |
| `posix path with an embedded single quote escapes it` | `/opt/o'brien/lsh`, nil | `'/opt/o'\''brien/lsh' sync --agent claude-code` |
| `posix path over the safe bare class stays bare` | `/opt/lsh/bin/lsh`, nil | `/opt/lsh/bin/lsh sync --agent claude-code` |
| `unresolvable executable keeps the bare fallback` | `""`, `errors.New("unresolvable")` | `lsh sync --agent claude-code` |

After them, in the parent: `validManagedAssetsContinuationCommand("/opt/$HOME/lsh sync --agent pi")` must be false
(Fatal `published pattern accepted a shell-significant bare executable token`).

Round-trip subtests, named `round-trip ` + row name, paths: `posix safe path` → `/opt/lsh/bin/lsh`; `posix path with
expansion` → `/opt/$HOME/lsh`; `posix path with apostrophe` → `/opt/o'brien/lsh`; `posix path with backslashes` →
`/opt/we ird\x\lsh` (a space and two literal backslashes). Splitting `managedAssetsExecutableToken(path) + " sync
--agent claude-code"` with the continuation splitter must give exactly `[path, "sync", "--agent", "claude-code"]`
(Fatal `round-trip of <path> rendered <token> split to argv <argv>, want the original path plus the sync dispatch`).

End to end (parent, after the subtests; the cleanups above have restored the real resolver): `home =
reviewEnabledHome`, `repo = initReviewCLIRepo`; write `docs/invoking-executable.md` = `# Candidate\n` (new); stale
home. Selectorless STATUS: transition and continuation non-nil (Fatal `stale managed assets STATUS transition = …`);
the command must equal expected-quoting(`invoking`) + ` sync --agent claude-code` (Fatal `STATUS continuation command
= <got>, want <want> (rooted at the invoking executable <invoking>)`). Validate the output against status v9. Splitting
the command must give `[invoking, "sync", "--agent", "claude-code"]` (Fatal `continuation command <c> split to argv
<argv>, want the invoking executable <invoking> plus the sync dispatch`). Run `sh -c <command>` exactly as printed with
the current environment plus `LSH_TEST_CLI_STANDIN=1`; it must succeed (Fatal `executing the advertised continuation
<c> failed: <err>\n<output>`). A final selectorless STATUS must have transition `Kind == execute` and `ReasonCode ==
"fresh_target_ready"` (Fatal `post-continuation STATUS transition = …, want execute/fresh_target_ready`).

### Test: `TestManagedAssetsContinuationRejectsUnsafeExecutableIdentities`

Pins: an unusable resolver result (error or multiline path) falls through to an absolute argv zero, and an unusable
argv zero (multiline or relative) falls through to the bare `lsh` fallback; the command never contains CR or LF.

`abs` = `<TempDir>/lsh`. Four subtests, each swapping `reviewManagedAssetsExecutablePath` to return the row's
`(executable, err)` and setting `os.Args = [argvZero] + os.Args[1:]`, both restored at cleanup; then
`managedAssetsContinuation("claude-code", nil).Command` must contain no `\r` or `\n` and equal the want (Fatal
`continuation command = <got>, want <want>`):

| Subtest | Resolver | argv zero | Want |
|---|---|---|---|
| `resolver failure accepts absolute argv zero` | `""`, `errors.New("executable unavailable")` | `abs` | `managedAssetsExecutableToken(abs) + " sync --agent claude-code"` |
| `multiline resolver falls through to absolute argv zero` | `<TempDir>/gentle\nai`, nil | `abs` | same as above |
| `multiline argv zero falls through to canonical fallback` | `""`, `errors.New("executable unavailable")` | `<TempDir>/gentle\rai` | `lsh sync --agent claude-code` |
| `relative argv zero falls through to canonical fallback` | `""`, `errors.New("executable unavailable")` | `lsh` | `lsh sync --agent claude-code` |

### Test: `TestManagedAssetsPreflightDoesNotClassifyUnrelatedRuntimeRefusal`

Pins: an unrelated error is not classified as a managed-assets refusal. Pure. `newReviewIntegrationFailure(
"review.start", nil, errors.New("unrelated runtime refusal"))` must have `Code == "operation_outcome_unknown"`, `Phase
== "native_running"`, `MutationOutcome == unknown`, `NextAction == "review.status"`, and a `Cause` containing
`unrelated runtime refusal` (Fatal `unrelated runtime failure = …`).

### Test: `TestManagedAssetDigestIsStableAndAssetBound`

Pins: the digest depends on embedded assets, not build metadata. Two `managedAssetDigest()` calls (no error) must be
equal and non-empty (Fatal `digest is not stable: <a> then <b>`). `reviewCapabilitiesBuildIdentity(AppVersion)` (no
error) must have an `ID` different from the digest (Fatal `digest equals the build identity, so it still carries build
metadata`).

---

## File 3: `review_damaged_store_repair_test.go` (12 tests from review_repair)

"Repair preflight" below = Run `["repair", "--preflight", "--cwd", repo]` (Fatal on error unless stated), strict
decode a `ReviewRepairResult`, and (where stated) `Validate()` must pass (Fatal with the error). "Leaf pair `p`" =
`writeInspectCLIRecoveryPair(t, repo, p, false, <forged disposition authorization>)` (File 1 item 6). "Actor" =
`maintainer@example.com`; "reason" = `quarantine content-mismatched leaf`. "Derived plan" =
`RT.DeriveAuthorityDispositionPlanAtRepo(context.Background(), repo, actor, reason)` (no error); "its authorization"
= `authorityDispositionAuthorization(plan)` (File 1). "Execute args (digest, inventory, authorization)" = `["repair",
"--cwd", repo, "--plan-digest", digest, "--inventory-revision", inventory, "--actor", actor, "--reason", reason,
"--authorization", authorization]`.

### Test: `TestReviewRepairHelpRecommendsGenericClassifiedFlow`

Run `["repair", "--help"]` (no error). The help must contain each of `--preflight`, `provider-owned`, `leaf authority
disposition plan` (Fatal `generic repair help missing <want>: <help>`), and must not contain `repair-legacy-alias`
(Fatal `generic repair help still advertises the retired repair-legacy-alias verb: …`).

### Test: `TestReviewRepairPreflightBlocksHistoricalPlanForAdditionalAuthorityDiagnostic`

Pins: when a historical (retired-format) authority sits next to another damaged entry, inspection reports both
diagnostics in order, and preflight publishes no repair plan or mutation and changes nothing on disk.

Three subtests (in order) with the damaged sibling's shape and expected problem:

| Subtest | Problem | Sibling preparation (`p` = its `review-state.json` path) |
|---|---|---|
| `malformed` | `malformed_compact_state` | create `p`'s parent (0o755) and write `p` = `{\n` (0o644) |
| `missing` | `missing_compact_state` | create only `p`'s parent directory |
| `unreadable` | `unreadable_compact_state` | create `p` itself as a directory (0o755) |

Each: `(repo, _, store, record) = newArtifactReview(t, true)` (HOME is TestMain's); `historical =
record.State.LineageID`; `fixture = retireCompactAuthorityForReviewRepairTest(t, store, record)`; the sibling path is
`<parent of the lineage directory>/z-unrelated/review-state.json` (that is `<authority root>/v2/z-unrelated/…`); run
the preparation. `RunReviewInspectAuthority(["--cwd", repo])` (no error), strict decode `ReviewInspectAuthorityResult`:
`EntryDiagnostics` must deep-equal `[{LineageID: historical, Problem: "outdated_compact_state"}, {LineageID:
"z-unrelated", Problem: <problem>}]` (type `RT.CompactRecoveryEntryDiagnostic`; Fatal `inspection diagnostics = …,
want …`). Repair preflight with `Validate()`: `DispositionProviderInputs` nil, `DispositionSelectors` empty,
`ProviderInputs` nil, `RequiredInputs` empty, `DispositionExecution` nil (Fatal `additional <problem> diagnostic
published a repair plan or mutation: …`). The historical state file must still equal `fixture` byte for byte (Fatal
`historical authority changed after read-only preflight: …`). The sibling must be unchanged: `missing` → `p` still does
not exist; `unreadable` → `p` is still a directory; `malformed` → `p` still holds `{\n` (Fatal `<missing|unreadable|
malformed> authority state changed after preflight: …`).

### Test: `TestReviewRepairPreflightSurfacesAuthorityDispositionPlanForEligibleLeaf`

Pins (#1892): preflight on a content-mismatched leaf publishes the derived plan's digest and inventory revision,
deterministically, without leaking the path or lineage.

`repo = initReviewCLIRepo` (no `reviewEnabledHome`); leaf pair `leaf-disposition`. Run repair preflight twice; the
two outputs must be byte-identical (Fatal `disposition preflight changed between reads:\n…`). Decode the first with
`Validate()`: `Mode == preflight`, `Assessment.Status == unsupported`, non-nil `DispositionProviderInputs` whose
`PlanDigest` and `AuthorityInventoryRevision` both pass `validReviewCapabilitySHA256` (Fatal `disposition preflight =
…`). The raw output must contain neither `repo` nor `leaf-disposition-successor` (Fatal `disposition preflight leaked
path or lineage identity: …`).

### Test: `TestReviewRepairPreflightOmitsAuthorityDispositionPlanForMultiNodeShape`

Pins (#2014/#1656): with two leaves no single plan exists, so preflight offers no plan but two exact selectors, and
`Validate()` refuses every malformed variation of that result.

`repo = initReviewCLIRepo`; leaf pairs `leaf-alpha` and `leaf-bravo`. Repair preflight with `Validate()`:
`DispositionProviderInputs` nil and exactly 2 `DispositionSelectors` (Fatal `multi-edge preflight = …, want two exact
selectors`). `digest` = `DispositionSelectors[0].PredecessorExpectedRevision`. Eight subtests, in order; each mutates
a copy of the result (with its own copy of the selector slice) and `Validate()` must fail (Fatal `invalid disposition
selectors accepted`):

| Subtest | Mutation |
|---|---|
| `stopped assessment` | `Assessment.Status = ambiguous` |
| `provider inputs` | `DispositionProviderInputs = {PlanDigest: digest, AuthorityInventoryRevision: digest}` |
| `malformed lineage` | `DispositionSelectors[0].PredecessorLineageID = "alpha--invalid"` |
| `missing revision` | `DispositionSelectors[0].SuccessorExpectedRevision = ""` |
| `duplicate edge` | append a copy of `DispositionSelectors[0]` |
| `inconsistent revision` | `DispositionSelectors[1].PredecessorLineageID = DispositionSelectors[0].SuccessorLineageID` and `DispositionSelectors[1].PredecessorExpectedRevision = sha("b")` |
| `unordered edges` | swap selectors 0 and 1 |
| `execute mode` | `Mode = execute` |

### Test: `TestReviewRepairPreflightRejectsAuthorityDispositionExecutionInputs`

`repo = initReviewCLIRepo`. Run `["repair", "--preflight", "--cwd", repo, "--plan-digest", sha("a")]`; it must fail
(Fatal `preflight accepted a disposition execution input: …`).

### Test: `TestReviewRepairDispositionExecutionRequiresAllFlagsBeforeLockAcquisition`

Pins: execution needs all five flags; omitting any one refuses before any lock work and never leaks the repository
path.

`repo = initReviewCLIRepo`; leaf pair `leaf-missing-flags`; repair preflight (no `Validate()` here). Flag values:
`--plan-digest` = the preflight's `DispositionProviderInputs.PlanDigest`, `--inventory-revision` = its
`AuthorityInventoryRevision`, `--actor` = actor, `--reason` = reason, `--authorization` = `placeholder-authorization`.
For each of the five flags, run `["repair", "--cwd", repo]` plus the other four flag/value pairs (order free); it must
fail (Fatal `disposition execution proceeded without <flag>: …`) and its output must not contain `repo` (Fatal
`missing-flag disposition refusal leaked repo path: …`).

### Test: `TestReviewRepairDispositionExecutionQuarantinesEligibleLeaf`

Pins: the real CLI executes a derived plan on an eligible leaf, reports the committed disposition without leaking path
or authorization, removes the leaf, and a follow-on preflight surfaces no plan. The replay of identical plan bytes is
`internal/reviewtransaction`'s concern; keep a comment naming `TestAuthorityDispositionExecuteReplayConvergesWithoutDoubleMove`
(K22 cites this file for that name; see References).

`reviewEnabledHome`; `repo = initReviewCLIRepo`; leaf pair `leaf-execute`. `<reviewCLIAuthorityRoot>/v2/leaf-execute-successor`
must exist (Fatal with the stat error). Derived plan and its authorization. Run execute args (`plan.PlanDigest`,
`plan.AuthorityInventoryRevision`, authorization); no error (Fatal `disposition execution refused an eligible leaf:
…`). Strict decode with `Validate()`: `Mode == execute`, non-nil `DispositionExecution` with `Status == "committed"`,
`LineageID == "leaf-execute-successor"`, `PlanDigest == plan.PlanDigest`, `AuthorityInventoryRevision ==
plan.AuthorityInventoryRevision` (Fatal `disposition execution = …`). Output contains neither `repo` nor the
authorization (Fatal `disposition execution leaked path or authorization: …`). The successor directory must no longer
exist (Fatal `disposition execution left the source entry: …`). Repair preflight with `Validate()`: nil
`DispositionProviderInputs` (Fatal `follow-on preflight still surfaced a plan for an already-quarantined leaf: …`).

### Test: `TestReviewRepairDispositionExecutionDigestMismatchRefusesWithoutDefectReport`

Pins (fix cycle 1, CRITICAL-2): a by-design digest mismatch propagates its real cause, wraps `RT.ErrConcurrentUpdate`,
and is never surfaced as an unexpected tool fault with a defect report.

`reviewEnabledHome`; `repo = initReviewCLIRepo`; leaf pair `leaf-digest-mismatch`; derived plan and its authorization.
Run execute args (`sha("a")`, `plan.AuthorityInventoryRevision`, authorization). It must fail (Fatal
`digest-mismatched disposition execution was admitted`); `errors.Is(err, RT.ErrConcurrentUpdate)` (Fatal
`digest-mismatch execution error = …, want it to wrap ErrConcurrentUpdate`); the text contains `does not match the
current provider-derived plan` (Fatal `digest-mismatch execution error dropped its real cause: …`); and contains none
of `defect report`, `tool-internal fault`, `operation_outcome_unknown` (Fatal `by-design digest-mismatch refusal was
misclassified as an unexpected tool fault (<word> present): …`).

### Test: `TestReviewRepairDispositionExecutionAcceptsPreflightPublishedDigest`

Pins: the documented two-step flow works: the digest preflight publishes (derived without actor or reason) equals the
digest execution derives with them, and execution with the published values commits.

`reviewEnabledHome`; `repo = initReviewCLIRepo`; leaf pair `leaf-preflight-digest`. Repair preflight (no
`Validate()`): non-nil `DispositionProviderInputs` (Fatal `preflight surfaced no disposition plan: …`). Derived plan:
`plan.PlanDigest` must equal the preflight's `PlanDigest` (Fatal `execution-time digest … does not match
preflight-published digest … — actor/reason leaked into plan identity`). Run execute args (the preflight's
`PlanDigest`, the preflight's `AuthorityInventoryRevision`, the plan's authorization); no error (Fatal `disposition
execution refused the exact preflight-published plan_digest/inventory_revision: …`). Strict decode with `Validate()`:
`Mode == execute`, non-nil `DispositionExecution` with `Status == "committed"` and `PlanDigest ==` the preflight's
(Fatal `disposition execution = …`).

### Test: `TestReviewRepairPreflightNamesAWayForwardWhenTheStoreExceedsTheBound`

Pins (#3409, #3371): a store past the bounded assessment yields a typed `truncated` preflight that classifies nothing,
reports how far it got, and names a way forward that actually runs on the same store.

`repo = initReviewCLIRepo`. Create 512 empty directories `<repo>/.git/lsh/review-transactions/v2/oversized-store-lineage-<%04d>`
for indexes 0 to 511 (0o755). Repair preflight (no error; Fatal `repair preflight over an oversized store: …`), decoded
strictly, `Validate()` passes. Assessment `Status == truncated`, nil `Assessment.Candidate`, nil `ProviderInputs`,
empty `RequiredInputs` (Fatal `oversized-store preflight = …`). `Continuation == reviewRepairTruncatedContinuation`
(Fatal `truncated preflight continuation = …, want the named way forward …`). `Assessment.Truncated` true,
`TruncationCap == 256`, `TruncationScanned == 257` (Fatal `oversized-store preflight truncation bound = …`). The raw
output contains `lsh review inspect-authority` (Fatal `truncated preflight named no runnable continuation:\n…`).
`RunReviewInspectAuthority(["--cwd", repo])` must succeed (Fatal `the continuation named by a truncated preflight does
not run on the store that truncated: …`); strict decode: `Totals.CompactEntries == 512` and `Totals.EntryDiagnostics
== 512` (Fatal `the continuation classified <n> of 512 entries: …`).

### Test: `TestReviewRepairResultRejectsAMisplacedContinuation`

Pins: the way-forward continuation belongs only to a truncated assessment. Pure. A truncated assessment =
`RT.UnsupportedAuthorityRepairAssessment()` with `Status = truncated`. `newReviewRepairPreflightResult(truncated)` with
`Continuation` cleared must fail `Validate()` (Fatal `a truncated preflight validated with no way forward at all`).
`newReviewRepairPreflightResult(RT.UnsupportedAuthorityRepairAssessment())` must have an empty `Continuation` (Fatal
`a completed classification carried a truncation continuation: …`), and with `Continuation =
reviewRepairTruncatedContinuation` must fail `Validate()` (Fatal `a completed classification validated while claiming
it was truncated`).

### Test: `TestReviewRepairRemovedClassifiedFlagsAreUsageErrors`

Pins: the retired classified-repair flags are undefined, so each is a usage error naming the flag; bare execution
names the leaf route.

`reviewEnabledHome`; `repo = initReviewCLIRepo`. For each of `--class`, `--cause`, `--disposition`,
`--repository-binding`, `--maintainer-authorization`, `--expected-revision`: Run `["repair", "--cwd", repo, <flag>,
"x"]`; the error must contain `flag provided but not defined: -<flag without the leading -->` (for example `flag
provided but not defined: -class`; Fatal `review repair <flag> error = …, want an unknown-flag usage error`). Then Run
`["repair", "--cwd", repo]`: it must fail with text containing both `executes only a leaf authority disposition plan`
and `lsh review repair --preflight` (Fatal `bare repair execution error = …`).

---

## File 4: `review_disposition_transition_test.go` (3 pure tests from review_repair_transition)

All three call `t.Parallel()` and touch no disk.

### Local fixture: corrupted disposition status (original `corruptedDispositionStatus()`)

A `ReviewTargetStatusResult` with `Applicability = corrupted`, `Action = repair_authority`, `Replayability =
manual_action_required`, `TargetIdentity = sha("b")`, `Repair = RT.UnsupportedAuthorityRepairAssessment()`, and
`Disposition = &ReviewRepairDispositionProviderInputs{PlanDigest: sha("d"), AuthorityInventoryRevision: sha("e"),
SeedLineageID: "review-damaged-closure-seed", SeedExpectedRevision: sha("f")}`. It feeds `newReviewNextTransition`
directly; never call `Validate()` on it (the full envelope needs a binding these tests do not build).

"Disposition input" = `reviewNextTransitionInput{RepairActor: "maintainer@example.com", RepairReason: "quarantine forged
recovery authorization", RepairAuthorization: <value>}`. Every call is `newReviewNextTransition(status, nil, nil, nil,
input)`.

### Test: `TestReviewNextTransitionDispositionCollectThenExecute`

Pins: with disposition inputs present and classified repair not eligible, the transition first collects the
authorization (previewing the plan identity), then, once actor, reason and authorization are supplied, executes
`review.repair` with exact flags and the `provided` sentinel instead of the authorization bytes.

Two subtests on the fixture:
- `collect when authorization inputs are missing` (empty input): `Kind == collect` (Fatal `next transition kind = …,
  want collect: …`); `Collect` non-nil with exactly one input named `disposition_authorization` (Fatal `collect inputs
  = …, want a single disposition_authorization input`); among that input's arguments, the one named `plan-digest`
  must have value `sha("d")` and the one named `inventory-revision` value `sha("e")` (Fatal `collect arguments do not
  carry the plan_digest/inventory_revision preview: …`).
- `execute once actor/reason/authorization are supplied` (authorization
  `sha256:real-disposition-authorization-bytes-never-emitted`): `Kind == execute`; `Execute` non-nil with `Operation ==
  "review.repair"` (Fatal `execute operation = …, want review.repair`). Among `Execute.Arguments`: `plan-digest` =
  `sha("d")`, `inventory-revision` = `sha("e")`, `actor` = the actor, `reason` = the reason, each present (Fatal
  `execute arguments are missing <name>: …`) and with that value (Fatal `execute argument <name> = <got>, want
  <want>`); an argument named `authorization`, if present, must have value `provided` (Fatal `execute authorization
  argument leaks bytes: <v>, want the "provided" sentinel`). `Execute.Command` must contain `--plan-digest`,
  `--inventory-revision`, `--actor`, `--reason` and `--authorization` (Fatal `rendered command line is missing a
  required flag: …`).

### Test: `TestReviewNextTransitionCorruptedWithNeitherRepairNorDispositionStops`

A status with only `Applicability = corrupted`, `Action = repair_authority`, `Replayability = manual_action_required`,
`TargetIdentity = sha("b")` (no repair candidate, no disposition) and empty input must give `Kind == stop` with
`ReasonCode == "corrupted_or_unverifiable_authority"` (Fatal `next transition = …, want
stop/corrupted_or_unverifiable_authority (unchanged pre-Wave-6 behavior)`).

### Test: `TestReviewDispositionTransitionTokensCarryNoAuthorizationBytes`

Pins: the real authorization never appears in any emitted argument value, token or rendered command, and every
argument carries a non-empty token (all go through the shared tokenizer).

Fixture with authorization `sha256:top-secret-disposition-authorization-must-never-appear-in-output`. `Execute` must be
non-nil (Fatal `expected an execute transition, got …`). No argument's `Token` or `Value` contains the secret (Fatal
`emitted argument leaks the real authorization bytes: …`); `Execute.Command` does not contain it (Fatal `rendered
command line leaks the real authorization bytes: …`); every argument's `Token` is non-empty (Fatal `argument <name> has
no token — did not run through reviewTokenizedTransitionArguments: …`).

---

## File 5: `review_rejected_release_e2e_test.go` (1 test from review_rejected_disposition)

### Test: `TestRejectedValidatorDispositionCompiledCLI`

Pins: a targeted-validator rejection closes the lineage escalated and non-actionable; bound STATUS stops on it with a
terminal forecast; the closure and the STATUS forecast print a read-only `repair --preflight` command whose CommonMark
delimiter survives hostile paths and which runs verbatim; the exact selector leads to path-free provider inputs; the
compiled `repair --help` and the threat-model doc publish the same eight-line authorization recipe; refused executions
change nothing; and an authorized disposition releases the authority once, replays identically, and retains the
original state bytes in quarantine.

Skip under `testing.Short()` (message above). Two subtests, both running the same scenario (a local function with a
`backtickPath` flag):
- `ordinary path`: scenario with `backtickPath = false`.
- `path with Markdown delimiters`: skip unless `/bin/sh` exists; create `<TempDir>/repo`. west $literal ```` tail` (the
  directory name is exactly ``repo`. west $literal ```` tail``: a backtick, a dot, a space, `$literal`, four
  backticks) with mode 0o700, set `TMPDIR` to it (so every later temp dir, the repo included, lives under that
  path), then a nested subtest `verbatim shell preflight` runs the scenario with `backtickPath = true`.

**Scenario** (all under one subtest `t`):

1. Setup. `reviewEnabledHome`; `(repo, lineage, request) = providerCorrectionReadyWithoutVerificationEvidence(t)`;
   load the store and record (`RT.CompactAuthoritativeStore(t.Context(), repo, lineage)`, `Load`, no errors). Build
   the validator payload with `canonicalProviderRoleResult(facadeValidationResult{TargetedValidationRequestHash:
   request.RequestHash, CorrectionTargetIdentity: request.CorrectionTargetIdentity, OriginalCriteria: {Passed: true,
   Evidence: ["original correction criteria pass"]}, CorrectionRegression: {Evidence: ["named notification
   regression"], Regressions: [{ID: "successful-off-notification-suppressed", Location: "tracked.txt:1", Claim:
   "successful OFF notification is suppressed", ProofRefs: ["corrected candidate inspection"]}]}, FollowUps: []})`
   (`CorrectionRegression.Passed` false; `FollowUps` an empty non-nil slice) and `stubClaudeProviderResult` it. The
   capture runs in process (the adapter cannot be stubbed in a child): "capture" = Run `["capture-validation", "--cwd",
   repo, "--lineage", lineage, "--target", request.CorrectionTargetIdentity, "--expected-revision",
   record.State.CapturePhaseRevision, "--request-hash", request.RequestHash, "--agent", "claude-code",
   "--execute=true"]` (Fatal `capture-validation: …`), returning the output.
2. Build the CLI: `root` = absolute `../..`; `binary` = `<TempDir>/lsh`; a context with a 2-minute timeout (derived
   from `t.Context()`) bounds the build and every child; `go build -modcacherw -buildvcs=false -o <binary> ./cmd/lsh`
   in `root` (Fatal `build CLI: <err>\n<output>`). "CLI (code, args)" runs `<binary> review <args…>` with working
   directory `repo`, capturing stdout and stderr; it Fatals `CLI wanted exit <code>, err=…\nstdout=…\nstderr=…` unless
   the process ran, exited with exactly `code`, and (for code 0) wrote nothing to stderr; it returns stdout and stderr.
   "CLI read (dst, args)" = CLI (0, args) then strict decode into `dst`, returning stdout.
3. Closure. `closureJSON` = capture; strict decode `reviewLastEventClosureResult`; validate against published schema
   `last-event-closure.schema.json`. It must have `State == escalated`, `LineageID == lineage`, non-nil `Escalation`
   with `Cause == "targeted_validator_rejected"`, non-nil `TargetedValidatorEvidence` with
   `CorrectionRegression.Passed` false, nil `StatusContinuation`, nil `Acknowledgement` (Fatal `expected a
   non-actionable, canonical rejected closure: …`). `before` = bytes of `store.StatePath()`. A second capture must
   return output byte-identical to `closureJSON` (Fatal `exact capture replay changed closure:\nfresh=…\nreplay=…`).
4. Bound STATUS through the CLI: `statusArgs` = `["status", "--cwd", repo, "--lineage", lineage, "--contract", V2,
   "--next-transition"]`; `statusJSON` = CLI read into `status`. Required: `Action == stop`; transition non-nil with
   `Kind == stop`, `ReasonCode == "native_stop_required"`, nil `Execute`, `Collect`, `Continuation`; non-nil `Authority`
   with `State`, `LineageID` equal to the closure's and `Revision == closure.StoreRevision` (Fatal `unchanged rejection
   must still stop on the exact closure authority: …`). Validate `statusJSON` against status v9. `Forecast` non-nil
   with `Horizon == terminal`, exactly one step with `Step == 1` and `Kind`/`ReasonCode` equal to the transition's
   (Fatal `expected structural terminal forecast: …`).
5. Subtests `selectorless` (args `["status", "--cwd", repo, "--contract", V2, "--next-transition"]`) and `unrelated
   lineage` (same plus `--lineage review-unrelated`): CLI (0) output must not contain `lsh review repair` (Fatal
   `terminal handoff escaped its bound v2 STATUS: …`).
6. Subtest `review disabled`: `reviewEnabledHome` again (fresh HOME for this subtest), then `SetGlobalReviewMode(
   t.Context(), repo, false)` (no error). CLI read of `statusArgs`: transition non-nil, `ReasonCode ==
   "native_stop_required"`, output without `lsh review repair` (Fatal `terminal handoff changed STATUS for an existing
   lineage with review disabled: …`). CLI read of `statusArgs` with the lineage value replaced by `review-unrelated`:
   `ReasonCode == "review_disabled"` and no `lsh review repair` (Fatal `terminal handoff escaped into an review_disabled
   stop: …`).
7. Inventory: `inspectArgs` = `["inspect-authority", "--cwd", repo]`; `inspectionJSON` = CLI read into a
   `ReviewInspectAuthorityResult`: `Complete` and `Totals.CompactEntries == 1` (Fatal `expected one active authority:
   …`).
8. Printed preflight in the closure. "Extract printed preflight (text)" (local helper, original
   `rejectedValidatorPrintedPreflight`) finds the text after the first `For read-only maintainer inspection, run `; the
   run of leading backticks there is the delimiter; the command is everything up to the first occurrence of
   delimiter + `. `, and the guidance is everything after it. Fatal `preflight has an ambiguous CommonMark delimiter:
   …` unless: the marker was found, the closing delimiter + `. ` was found, the delimiter is non-empty, the command
   does not contain the delimiter, a command without any backtick uses a one-backtick delimiter, and with
   `backtickPath` the delimiter is longer than 4 backticks. Apply it to `closure.Action`: the action must start with
   `the targeted validator rejected the correction; the lineage is stopped. ` and the guidance must equal exactly ``Compare
   a successor-only disposition selector's successor_lineage_id and successor_expected_revision to this closure's
   lineage_id and store_revision. Only on an exact match, consult `lsh review repair --help`. Preflight neither
   authorizes nor performs release.`` (Fatal `closure action lacks read-only preflight and exact-selector guidance:
   …`). `SplitPrintedCommandWords(command)` must succeed and equal `["lsh", "review", "repair", "--cwd=" + repo,
   "--contract=" + V2, "--preflight=true"]` (Fatal `closure printed unexpected preflight argv …`). `preflightArgs` =
   that argv from index 2; `base` = `preflightArgs` without its last element (`--preflight=true`), as a slice whose
   appends never write into `preflightArgs`.
9. Choices. `choicesJSON` = CLI read of `preflightArgs` into a `ReviewRepairResult`: nil `DispositionProviderInputs`,
   exactly one selector (Fatal `selectorless preflight must offer an exact choice, not authority: …`), with
   `SuccessorLineageID == closure.LineageID`, `SuccessorExpectedRevision == closure.StoreRevision`, empty
   `PredecessorLineageID` and `PredecessorExpectedRevision` (Fatal `incorrect selector: …`).
10. Printed preflight in STATUS: extract from `status.Forecast.Steps[0].Description`. The command must equal the
    closure's, and the guidance must contain `authority.lineage_id and authority.revision` and not contain `closure`
    (Fatal `bound STATUS lacks read-only preflight for its own authority: …`). `SplitPrintedCommandWords` of it must
    succeed and equal the closure argv (Fatal `STATUS printed unexpected preflight argv …`).
11. Running the printed commands. With `backtickPath`: `git` = `exec.LookPath("git")`, which must be absolute (Fatal
    `expected absolute path to fixture Git: …`). If `pandoc` is on PATH, for both `closure.Action` and the STATUS
    description, `pandoc --from=commonmark --to=html` with the text on stdin must succeed and the HTML between the
    first `<code>` and the following `</code>`, HTML-unescaped, must equal the command (Fatal `CommonMark did not
    render the complete command: …`); without pandoc, Log `pandoc unavailable; skipped CommonMark rendering smoke
    check`. Then for both the closure command and the STATUS command, run `/bin/sh -c <command>` in a fresh temp dir
    (the printed `--cwd` must be enough) with the environment plus `PATH=<dir of binary>:<dir of git>`; it must succeed,
    write nothing to stderr, and print stdout byte-identical to `choicesJSON` (Fatal `verbatim preflight differed:
    …`); strict decode that output into the STATUS choices. Without `backtickPath`: CLI read of the STATUS argv from
    index 2 into the STATUS choices. Either way the STATUS preflight output must equal `choicesJSON` and its first
    selector's successor lineage and revision must equal `status.Authority.LineageID` and `.Revision` (Fatal `STATUS
    preflight did not find its exact authority: …`).
12. Exact selection. `selection` = `["--successor-lineage", selector.SuccessorLineageID, "--successor-revision",
    selector.SuccessorExpectedRevision]`; `selectedJSON` = CLI read of `preflightArgs + selection`. None of
    `statusJSON`, `inspectionJSON`, `choicesJSON` contains `"repository_binding"` (with the quotes; Fatal `repository
    binding escaped exact v2 preflight: …`). Decode `selectedJSON` leniently into `{disposition_provider_inputs:
    map[string]string}` (public JSON names only): `repository_binding`, `plan_digest` and
    `authority_inventory_revision` each pass `validReviewCapabilitySHA256` (Fatal `exact preflight lacks public
    authorization input <field>: …`); the map has exactly 3 keys, `selectedJSON` contains neither `repo` nor
    `lineage`, and the decoded result has no selectors (Fatal `exact preflight published more than the path-free
    provider inputs: …`).
13. Repair schema: `schema` = published schema `repair.schema.json`; validate `choicesJSON` and `selectedJSON`. Decode
    `selectedJSON` into a generic map; for each of `actor`, `reason`, `authorization` in turn, set
    `disposition_provider_inputs.<field> = "private value"`, require `schema.Validate(document)` to fail (Fatal `schema
    accepted <field> in disposition provider inputs`), then delete the field again.
14. Recipe. `help` = CLI (0) `["repair", "--help"]` stdout. The template is the text after `--authorization is exactly
    eight LF-separated lines with no trailing newline:\n\n` up to the next `\n\n`; both markers must be found, the
    template must contain exactly 7 newlines, and the help must not contain `lsh.review-repair-authorization/v1` (Fatal
    `missing disposition authorization recipe: …`). `docs/review-authority-threat-model.md` (under `root`) must be
    readable and contain the template as an indented fenced block: ``   ```text\n   `` + the template with each `\n`
    replaced by `\n   ` + ``\n   ``` `` (Fatal `documented binding differs from compiled help: …`).
15. Authorization: actor `operator`, reason `release rejected review`; `authorization` = the template with
    `<repository_binding>`, `<plan_digest>`, `<authority_inventory_revision>` replaced by the public inputs and
    `<actor>`, `<reason>` by those values. `args` = `base + selection + ["--plan-digest", <plan_digest>,
    "--inventory-revision", <authority_inventory_revision>, "--actor", "operator", "--reason", "release rejected
    review"]`. `quarantine` = `<reviewCLIAuthorityRoot>/quarantine`.
16. Refusals, three subtests; each runs CLI (1) with `args` plus `--authorization <value>` (no flag when the value is
    empty), strict-decodes stdout into a `ReviewIntegrationFailure`, and requires `MutationOutcome == not_started`,
    `Code == "invalid_request"`, `Cause ==` the row's cause, stderr exactly `Error: The negotiated review request is
    invalid. [invalid_request]\n`, and stdout containing neither `operator` nor `release rejected review` (Fatal
    `unexpected refusal: …`); the state file must still equal `before` (Fatal `refused invocation changed authority:
    …`); and `quarantine` must not exist or be empty (Fatal `refused invocation left audit residue: …`):

    | Subtest | Authorization | Cause |
    |---|---|---|
    | `missing authorization` | none | ``review repair leaf authority disposition execution requires --plan-digest --inventory-revision --actor --reason --authorization; run `lsh review repair --preflight` first to obtain --plan-digest and --inventory-revision`` |
    | `tampered repository` | `authorization` with its first occurrence of the repository binding replaced by `sha("0")` | `authority disposition plan refused: authorization does not bind to plan_digest and authority_inventory_revision` |
    | `trailing newline` | `authorization + "\n"` | same as above |
17. Unchanged reads: CLI (0) `statusArgs` stdout must equal `statusJSON` (Fatal `inspection and refused executions
    changed terminal STATUS: …`) and CLI (0) `inspectArgs` stdout must equal `inspectionJSON` (Fatal `… changed
    authority inventory: …`).
18. Execute twice with `args + ["--authorization", authorization]` (CLI read into a `ReviewRepairResult`, validated
    against `schema`). Each time: non-nil `DispositionExecution` with `LineageID == selector.SuccessorLineageID`, `Status
    == "committed"`, `AnomalyClass == "rejected_targeted_validator_terminal"`, `PlanDigest` and
    `AuthorityInventoryRevision` equal to the public inputs, and stdout containing neither `repo`, `operator` nor
    `release rejected review` (Fatal `disposition execution = …`). The second execution's `DispositionExecution` must
    equal the first's (Fatal `exact replay changed audit proof: …`).
19. Released: CLI read of `inspect-authority --cwd repo`: `Complete` and `Totals.CompactEntries == 0` (Fatal `active
    authority not released: …`). `quarantine` holds exactly one entry (Fatal `exactly one retained audit expected:
    …`), and `<quarantine>/<entry>/residue/review-state.json` must equal `before` byte for byte (Fatal `historical
    rejected authority bytes changed: …`).

---

## File 6: `review_frozen_inspection_test.go` (7 tests from review_inspect_candidate)

### Local helpers (names free)

- **Targeted inspection review** (original `newTargetedCandidateInspectionReview(t) (repo, args, request, store,
  index)`): calls `reviewEnabledHome`; `(repo, lineage, request) = providerCorrectionReadyWithoutVerificationEvidence(t)`;
  `store = RT.CompactAuthoritativeStore(context.Background(), repo, lineage)` (no error); `handle =
  RT.DeriveReviewRepositoryContextHandle(context.Background(), repo, {LineageID: request.LineageID, TargetIdentity:
  request.CorrectionTargetIdentity, Revision: request.ExpectedRevision})` (no error; no chdir); `index` = position of
  `tracked.txt` in `request.CorrectionPaths` (Fatal `corrected target manifest omits tracked.txt: …`). Args, exactly:
  `["--cwd", repo, "--repository-context", handle, "--expected-revision", request.ExpectedRevision, "--lineage",
  request.LineageID, "--target", request.CorrectionTargetIdentity, "--purpose", "targeted-validation",
  "--request-hash", request.RequestHash]`.
- **Replace argument (t, args, name, value)**: on a copy, set the element after the first `name`; Fatal `inspection
  arguments omit <name>: …` when absent. **Remove argument (args, name)**: on a copy, drop the first `name` and the
  element after it.
- **Failing dependencies (repo, record, phase)** (original `failingInspectionDeps`): start from
  `reviewInspectCandidateDependencies()`; `resolve` returns `repo`, `discover` returns an empty store and `record`.
  Then for the phase: `resolver` → `resolve` waits for its context to end and returns its error; `discovery` →
  `discover` does the same; `inspector` → `inspect` does the same (returning nil bytes).
- **Canceled context factory**: an `operationContext` replacement that ignores its inputs and returns an
  already-canceled context with a no-op cancel func.

### Test: `TestReviewInspectCandidateReadsOnlyBoundFrozenTrees`

Pins: every inspection form reads only the frozen base and candidate trees, with exact output, ignoring hostile Git
configuration, attributes and diff environment, and mutates neither worktree, index nor HEAD.

`reviewEnabledHome`; `(repo, args, _, index) = newCandidateInspectionReview(t, "candidate\n", true)` (index 1).
Write (new, staged) `hostile attributes` = `tracked.txt binary\n` and `hostile.gitconfig` = `[core]\n\tattributesFile =
<abs path of "hostile attributes", slash form>\n[diff]\n\texternal = false\n\talgorithm = patience\n\tcontext = 0\n`.
`t.Setenv`: `GIT_CONFIG_GLOBAL` and `GIT_CONFIG_SYSTEM` = the gitconfig path, `GIT_CONFIG_COUNT` = `1`,
`GIT_CONFIG_KEY_0` = `diff.noprefix`, `GIT_CONFIG_VALUE_0` = `true`, `GIT_DIFF_OPTS` = `--unified=0`,
`GIT_ATTR_SOURCE` = `HEAD`. git `config core.attributesFile <attributes path, slash form>`; git `config diff.external
false`. Record `git status --porcelain=v2 --untracked-files=all` and `git rev-parse HEAD`.

For each row (sequential, no subtests), Run `["inspect-candidate"] + args + row args` (Fatal `<name>: <err>`); the
output must equal exactly (Fatal `<name> output mismatch\ngot: …\nwant: …`):

| Name | Row args | Output |
|---|---|---|
| `name-status` | `--operation name-status` | `A\tdrive name 'quote';$.txt\nM\ttracked.txt\n` |
| `numstat` | `--operation numstat` | `1\t0\tdrive name 'quote';$.txt\n1\t1\ttracked.txt\n` |
| `stat` | `--operation stat --path-index <index>` | ` tracked.txt \| 2 +-\n 1 file changed, 1 insertion(+), 1 deletion(-)\n` (a literal `\|`, unescaped) |
| `patch` | `--operation patch --path-index <index>` | `diff --git a/tracked.txt b/tracked.txt\nindex df967b96a579e45a18b8251732d16804b2e56a55..02e8acdcc44da4d68465994d590e44bcab3296b2 100644\n--- a/tracked.txt\n+++ b/tracked.txt\n@@ -1 +1 @@\n-base\n+candidate\n` |
| `object-base` | `--operation object --path-index <index> --side base` | `base\n` |
| `object-candidate` | `--operation object --path-index <index> --side candidate` | `candidate\n` |

Afterwards the status and HEAD must be unchanged (Fatal `inspection mutated worktree, index, or HEAD: before=…
after=…`).

### Test: `TestReviewInspectCandidateCarriesAggregateDeadlineAndCancels`

Pins: one aggregate deadline and cancellation cover the resolver, discovery and inspector phases, and an independent
error raised after the context ends is not masked by the context error.

`reviewEnabledHome`; `(repo, args, record, _) = newCandidateInspectionReview(t, "candidate\n", true)`; append
`--operation name-status`. Two configurations: `context.DeadlineExceeded` (set `deps.timeout = 0`) and
`context.Canceled` (set `deps.operationContext` to the canceled context factory). For each configuration and each
phase `resolver`, `discovery`, `inspector`, a subtest named `<want.Error()>/<phase>` (so `context deadline
exceeded/resolver` …, `context canceled/inspector`; 6 subtests, order free): failing dependencies for the phase,
apply the configuration, `runReviewInspectCandidate(args, io.Discard, deps)`; `errors.Is(err, want)` must hold (Fatal
`<want> <phase> error = <type> <err>`).

Then in the parent: failing dependencies for `discovery` with `timeout = 0`, and `discover` replaced by one that waits
for its context to end and returns `errors.New("independent provider refusal")`. The error must satisfy `errors.Is`
for that error and must not satisfy it for `context.DeadlineExceeded` (Fatal `independent error was masked: …`).

### Test: `TestReviewInspectCandidateRejectsUnboundInput`

Pins: the help names the three closed forms, and every malformed, unbound or mismatched request is refused with a
specific reason.

`reviewEnabledHome`. Run `["inspect-candidate", "--help"]` (no error); the help must contain
`Global form: --operation name-status|numstat\nPath form: --operation stat|patch --path-index <n>\nObject form:
--operation object --path-index <n> --side base|candidate` (one string with two newlines; Fatal `inspect-candidate help
omits closed forms:\n…`). `(_, valid, _, index) = newCandidateInspectionReview(t, "candidate\n", true)`; append
`--operation name-status` to `valid`. Fifteen subtests; each calls `RunReviewInspectCandidate(argv, io.Discard)` and
requires an error containing the want (Fatal `invalid request error = …, want <want>`). "valid +" appends to a copy of
`valid` (a later `--operation` overrides the earlier one):

| Subtest | argv | Want |
|---|---|---|
| `unknown operation` | valid + `--operation show` | `unknown candidate inspection operation` |
| `unknown flag` | valid + `--operation patch --path-index <index> --binary` | `flag provided but not defined` |
| `positional` | valid + `--operation name-status HEAD` | `requires the exact provider-issued` |
| `global with selector` | valid + `--operation name-status --path-index <index>` | `global candidate inspection` |
| `path operation without selector` | valid + `--operation patch` | `path candidate inspection` |
| `patch with side` | valid + `--operation patch --path-index <index> --side base` | `path candidate inspection` |
| `object without side` | valid + `--operation object --path-index <index>` | `object candidate inspection` |
| `invalid side` | valid + `--operation object --path-index <index> --side worktree` | `object candidate inspection` |
| `out of range selector` | valid + `--operation patch --path-index 99` | `exact canonical path index` |
| `wrong context` | valid with `--repository-context` = `rctx1_` + 64×`0` | `rctx2_binding_unusable` |
| `stale binding` | valid with `--expected-revision` = `sha("0")` | `rctx2_binding_unusable` |
| `wrong lineage` | valid with `--lineage` = `wrong-lineage` | `rctx2_binding_unusable` |
| `wrong target` | valid with `--target` = `sha("0")` | `rctx2_binding_unusable` |
| `wrong binding` | valid with `--lens` = `review-risk` | `binding does not match` |
| `wrong order` | valid with `--order` = `99` | `binding does not match` |

### Test: `TestReviewInspectCandidateRejectsOversizedObject`

`reviewEnabledHome`; `(_, args, _, index) = newCandidateInspectionReview(t, (MaxFrozenCandidateDiffBytes + 1)×"x",
false)`; `RunReviewInspectCandidate(args + ["--operation", "object", "--path-index", <index>, "--side", "candidate"],
io.Discard)` must fail with text containing `byte limit` (Fatal `oversized object error = …`).

### Test: `TestReviewInspectCandidateInspectsProviderBoundCorrectedTree`

Pins: a targeted-validation inspection reads the provider-bound corrected tree from the current, unconsumed correction
authority, from an unrelated process cwd, without changing authority bytes.

Targeted inspection review → `(_, args, request, store, index)`. `store.Load()` must succeed with `State.State ==
correction_required`, `State.CapturePhaseRevision == request.ExpectedRevision` and `CorrectionAttemptConsumed()` false
(Fatal `corrected inspection must use current unconsumed correction authority: …`). `before` =
`readReviewOperationFile(store.StatePath())`. `t.Chdir` into a fresh temp dir. `RunReviewInspectCandidate(args +
["--operation", "object", "--path-index", <index>, "--side", "candidate"])` (no error) must print exactly
`base\none\ntwo\nthree\nfixed\n` (Fatal `corrected immutable inspection = …`). The state file must still equal `before`
(Fatal `inspection changed authority bytes`).

### Test: `TestReviewInspectCandidateDoesNotRequireRetiredVerificationEvidence`

Targeted inspection review → `(repo, args, request, _, _)`. Replace the `--repository-context` value with
`rctx2ReviewRepositoryContextForTest(t, repo, {LineageID: request.LineageID, TargetIdentity:
request.CorrectionTargetIdentity, Revision: request.ExpectedRevision})` (via `replaceReviewContextArgument`; this
also chdirs into `repo`). `RunReviewInspectCandidate(args + ["--operation", "name-status"])` must succeed (Fatal
`frozen corrected inspection depends on retired verification evidence: …`) and print something (Fatal `frozen
corrected inspection returned no name-status output`).

### Test: `TestReviewInspectCandidateRejectsTargetedBindingDecoys`

Pins: targeted inspection refuses missing, forged or borrowed contexts, decoy revision, target or request hash, lens
selectors, and a request hash on a lens-mode inspection.

`reviewEnabledHome`; `(_, lens, _, _) = newCandidateInspectionReview(t, "candidate\n", false)`; targeted inspection
review → `(_, targeted, request, _, _)`; `targeted` += `--operation name-status`; `lens` += `--operation name-status
--request-hash <request.RequestHash>`. Nine subtests, each `RunReviewInspectCandidate(argv, io.Discard)` must fail with
text containing the want (Fatal `targeted inspection error = …, want <want>`):

| Subtest | argv | Want |
|---|---|---|
| `missing context` | targeted without `--repository-context` and its value | `requires the exact provider-issued` |
| `forged context` | targeted with `--repository-context` = `rctx1_` + 64×`0` | `rctx2_binding_unusable` |
| `original lens context` | targeted with `--repository-context` = the value after `--repository-context` in `lens` | `rctx2_binding_unusable` |
| `stale revision` | targeted with `--expected-revision` = `sha("0")` | `rctx2_binding_unusable` |
| `forged target` | targeted with `--target` = `sha("0")` | `rctx2_binding_unusable` |
| `forged request hash` | targeted with `--request-hash` = `sha("0")` | `request hash does not match authority` |
| `lens supplied` | targeted + `--lens review-risk` | `does not accept --lens or --order` |
| `order supplied` | targeted + `--order 0` | `does not accept --lens or --order` |
| `targeted-only hash on lens mode` | `lens` | `request hash is valid only` |

---

## File 7: `review_lineage_release_test.go` (5 tests: 4 from review_abandon, 1 from review_abandon_message)

### Local helpers (names free)

- **Pristine invalidated lineage (t, repo) → (revision, snapshotIdentity)** (original
  `pristineInvalidatedCLIFixture`): write `docs/accidental.md` = `accidental\n` (plain write, parents 0o755); build a
  snapshot with `RT.SnapshotBuilder{Repo: repo}` for `Target{Kind: current-changes, IntendedUntracked:
  ["docs/accidental.md"]}`; classify its risk and lines (`ClassifySnapshotRisk`); `RT.NewCompactState(RT.Start{LineageID:
  "abandon-accidental", Mode: ordinary_bounded, Generation: 1, Snapshot, PolicyHash: "sha256:" + 32×"ab", RiskLevel:
  <risk>, SelectedLenses: [] (non-nil), OriginalChangedLines: &<lines>})`; `Invalidate("accidental empty lineage")`;
  persist with `writeReconcileCLIRecord` (its return is the revision); delete `docs/accidental.md`. Every step
  Fatal on error. Returns the revision and the state's `InitialSnapshot.Identity`.
- **Abandon args (repo, revision, authorization)**: exactly `["abandon", "--cwd", repo, "--lineage",
  "abandon-accidental", "--expected-revision", revision, "--reason", "operator_disposition", "--actor",
  "maintainer@example.com", "--maintainer-authorization", authorization]`.
- **Abandon binding (t, repo, revision, snapshotIdentity)**: `abandonBindingFromInventory(t, repo,
  "abandon-accidental", revision, snapshotIdentity, "maintainer@example.com", "operator_disposition")` (K1).
- For the refusal-recipe test (originals `reviewAbandonAuthorizationLines`, `runReviewCommandNamedBy`,
  `reviewLookupValues`, `assembleReviewAuthorization`), see that test.

### Test: `TestReviewAbandonQuarantinesTerminalInvalidatedLineageOnlyWithBinding`

Pins: a terminal (invalidated) lineage is abandonable only with the exact binding; a wrong binding refuses with no
output and no store change; success prints exactly the keys `operation` and `record` and removes the entry.

`reviewEnabledHome`; `repo = initReviewCLIRepo`; pristine invalidated lineage → `(revision, identity)`. `statePath` =
`<reviewCLIAuthorityRoot>/v2/abandon-accidental/review-state.json`; `payload` = its bytes. Run abandon args with the
binding computed with revision and identity swapped (`binding(repo, identity, revision)`): it must fail with text
containing `exact maintainer authorization binding` and print nothing (Fatal `review abandon with a wrong binding = …,
stdout …`); the state file must still equal `payload` (Fatal `refused abandon mutated authority: …`). Run abandon args
with the correct binding (`binding(repo, revision, identity)`): no error (Fatal `review abandon terminal invalidated
with the exact binding: …`). Decode the output into `map[string]json.RawMessage`: exactly 2 keys, `operation` and
`record` both present (Fatal `abandon JSON keys = …, want exactly operation and record`). `statePath` must no longer
exist (Fatal `abandoned entry still present: …`).

### Test: `TestReviewAbandonRequiresFlagsAndExactBinding`

`reviewEnabledHome`; `repo = initReviewCLIRepo`; `(revision, identity) = pristineReviewingCLIFixture(t, repo)` (K1);
`statePath` = `<reviewCLIAuthorityRoot>/v2/abandon-stale-reviewing/review-state.json`; `payload` = its bytes. Run
`["abandon", "--cwd", repo, "--lineage", "abandon-stale-reviewing"]`: must fail with text containing `requires` (Fatal
`incomplete abandon flags error = …`). Run `staleReviewingAbandonArgs(repo, revision,
staleReviewingAbandonBinding(t, repo, identity, revision))` (binding with revision and identity swapped): must fail
with text containing `exact maintainer authorization binding` (Fatal `inexact abandon binding error = …`). The state
file must still equal `payload` (Fatal `refused abandon mutated the entry: …`).

### Test: `TestReviewHelpListsAbandon`

Run `["abandon", "--help"]` (no error); the help must contain `Accepts every state` and `authorization binding`
(Fatal `review abandon help does not describe the widened coverage and the binding: …`).

### Test: `TestReviewAbandonSimpleLineageRecordMatchesBaselineKeys`

Pins (lsh#6207): a simple abandonment keeps the record keys older readers decode. `reviewEnabledHome`; `repo =
initReviewCLIRepo`; pristine invalidated lineage; Run abandon args with the correct binding (no error). Decode the
output leniently into `{Record: {Abandonment: map[string]json.RawMessage}}` (field names match case-insensitively:
`record`, `abandonment`). Every key of the abandonment must be one of `schema`, `lineage_id`, `revision`,
`snapshot_identity`, `discarded_work` (Fatal `simple-lineage abandonment record gained key <k>: …`).

### Test: `TestReviewAbandonRefusalTerminatesInASuccessfulAbandon`

Pins: a consumer who follows only the refusal message reaches a committed abandon: the message names exactly one
runnable command, every value is read from that command's JSON at the field the message names, and the
authorization is assembled from the template the message prints as its last eight lines. No wording is asserted
beyond what is needed to parse. The lineage is stale (the fixture restores a clean worktree), the case the help still
advertises as abandonable.

`reviewEnabledHome`; `(repo, _, _, expectedCaptured, _) = partiallyCapturedReview(t)` (K16; three captured lenses).
Actor `maintainer`; reason `operator_disposition`. Run `["abandon", "--cwd", repo]`: it must fail (Fatal `review
abandon without inputs succeeded: …`); `message` = the error text.

1. **Named command**: collect every message line whose trimmed form starts with `lsh review `; there must be exactly
   one (Fatal `refusal names <n> runnable commands, want exactly one:\n…`). Split it on whitespace and Run the words
   from index 2 (after `lsh review`) through `RunReview`; no error (Fatal `the command the refusal named does not run
   as printed (<line>): …`); decode the output leniently into a `map[string]any` (Fatal `the command the refusal named
   emitted no JSON object: …`).
2. **Lookup values**: `entries` must hold exactly one element (Fatal `named command reported <n> authority entries,
   want exactly one`). Start the values map with `entries[].<field>` → value for every string field of that entry.
   Its `discarded_work.captured_lens_results` must be non-empty (Fatal `refusal fixture did not expose captured lens
   results`) and, comma-joined, must equal the expected captured lenses rendered as `<index as %02d>-<lens>` joined
   by `,` (that is `00-<lens0>,01-<lens1>,02-<lens2>`; Fatal `discarded captured_lens_results = …, want …`).
   `discarded_work.findings_present` must be the boolean false (Fatal `discarded findings_present = …, want false`).
   Add the keys `entries[].discarded_work.captured_lens_results comma-joined with "," in listed order` (exactly that
   text, with the double-quoted comma) → the joined list, and `entries[].discarded_work.findings_present` → `false`.
   Then, for every message line whose trimmed form splits at ` = entries[].` into a part starting with `--` and a
   field path, the entry's string value at that path must exist and be non-empty (Fatal `refusal points <flag> at
   entries[].<path>, which the named command does not publish`) and is stored under the flag. Both `--lineage` and
   `--expected-revision` must have been found (Fatal `refusal never says where to read <flag>:\n…`).
3. Set `--actor` and `--reason` in the values.
4. **Assemble authorization**: take the last 8 lines of the message (trailing newlines trimmed first; Fatal `refusal
   is shorter than the binding it demands:\n…` when it has fewer). In each line, replace every `<token>` by
   `values[token]`: an unterminated `<` is Fatal `binding template line <l> carries an unterminated placeholder`, and
   an unknown token is Fatal `binding template placeholder <token> is never sourced by the message:\n…`. Join the 8
   lines with `\n`.
5. Run `["abandon", "--cwd", repo, "--lineage", values["--lineage"], "--expected-revision",
   values["--expected-revision"], "--reason", "operator_disposition", "--actor", "maintainer",
   "--maintainer-authorization", <authorization>]`; no error (Fatal `the refusal's own recipe does not abandon: …`).
   Strict decode `ReviewAbandonResult`: `Record.Status == "committed"` (Fatal `abandon record status = …, want
   committed`) and `Record.LineageID == values["--lineage"]` (Fatal `abandon record lineage = …`).

---

## File 8: `review_store_residue_test.go` (4 tests from review_reclaim)

### Local helper: incomplete store residue (t, repo, lineage) → dir

`<git rev-parse --path-format=absolute --git-common-dir, trimmed and cleaned>/lsh/review-transactions/v2/<lineage>`,
created with `os.MkdirAll` (0o755; Fatal on error) and returned. No state file inside. "Staged start candidate" below
= plain write `docs/start.md` = `start\n` (parents 0o755), then git `add docs/start.md`.

### Test: `TestAuthorityInventoryReportsIncompleteStoreEntry`

`repo = initReviewCLIRepo` (no `reviewEnabledHome`); residue `reclaim-audit`. `RT.InventoryAuthority(t.Context(),
repo)` (no error): the entry with `LineageID == "reclaim-audit"` must have `Status == incomplete-store-entry` (Fatal
`the incomplete store entry lost its distinct classification: …`; a missing entry also fails).

### Test: `TestReviewReclaimQuarantinesResidue`

`reviewEnabledHome`; `repo = initReviewCLIRepo`; residue `reclaim-audit`. Run `["reclaim", "--cwd", repo, "--lineage",
"reclaim-audit", "--reason", "interrupted store write residue", "--actor", "maintainer@example.com"]` (Fatal `review
reclaim: …`). Strict decode `ReviewReclaimResult`: `Operation == "review/reclaim"`, `Record.LineageID ==
"reclaim-audit"`, non-empty `Record.QuarantinePath` (Fatal `review reclaim result = …`). The residue directory must no
longer exist (Fatal `reclaimed residue still present: …`), and `<QuarantinePath>/reclaim-record.json` must exist
(Fatal `reclaim audit record missing: …`).

### Test: `TestReviewStartSucceedsDespiteIncompleteStoreResidue`

`reviewEnabledHome`; `repo = initReviewCLIRepo`; residue `reclaim-audit`; staged start candidate.
`RunReviewFacadeStart(["--cwd", repo, "--lineage", "review-reclaim-start"])` must succeed (Fatal `review start with
incomplete residue present: …`).

### Test: `TestReviewReclaimClearsEnumeratedResidueThatNeverBlockedStart`

Pins: a stray file in a state-less store directory does not block an unrelated start, the start leaves it alone,
reclaim still quarantines it, and start works on both sides of the reclaim.

`reviewEnabledHome`; `repo = initReviewCLIRepo`; residue `reclaim-audit` with `stray.tmp` = `stray\n` (0o644);
staged start candidate. `RunReviewFacadeStart(["--cwd", repo, "--lineage", "review-reclaim-start"])` must succeed
(Fatal `enumerated residue blocked an unrelated start: …`). `<residue>/stray.tmp` must still exist (Fatal `the start
consumed or cleaned the residue it should have ignored: …`). Strict decode the output as `ReviewFacadeStartResult`;
open its store (`RT.CompactAuthoritativeStore(t.Context(), repo, started.LineageID)`, no error). `Acknowledgement` must
be non-nil (Fatal `zero-lens reclaim start omitted acknowledgement: …`);
`assertApprovedAcknowledgementTransition(t, started.Acknowledgement, repo, started.LineageID, started.TargetIdentity,
started.Acknowledgement.Binding.Revision)`; `assertApprovedCompactAuthorityBurned(t, store, started.LineageID)` (both
K15). Run the same reclaim as above (Fatal `reclaim enumerated residue: …`). Start again with the same args into a
cleared buffer; it must succeed (Fatal `review start after reclaim: …`).

---

## Cross-file dependencies

Found by compiling the package with the eight originals emptied (`go test -c -o /dev/null -gcflags=-e -overlay
<overlay> ./internal/cli`, each original replaced by a file holding only `package cli`). The only undefined names are:

| Declaration | Defined in | Used by (calls) | Proposed home |
|---|---|---|---|
| `newCandidateInspectionReview(t *testing.T, tracked string, hostile bool) (string, []string, reviewtransaction.CompactRecord, int)` | review_inspect_candidate | `review_lens_block_e2e` (6; K16, rewritten), `review_lens_block_assembly` (3; K16, rewritten), `review_terminal_closure_e2e` (1; K15, rewritten) | File 1 |
| `staleManagedReviewerAssets(t *testing.T, home string)` | review_asset_provenance | `compat_published_schema` (1; K6, rewritten) | File 1 |
| `retireCompactAuthorityForReviewRepairTest(t *testing.T, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord) []byte` | review_repair | `compat_authority_history` (1; K6, rewritten) | File 1 |
| `authorityDispositionAuthorization(plan reviewtransaction.AuthorityDispositionPlan) string` | review_repair | `compat_authority_history` (1; K6, rewritten) | File 1 |

Keep all four with these exact signatures. `tests-k6.md:95, 101`, `tests-k15.md:186` and `tests-k16.md:213` already
name them as K19 declarations.

The three covered files that existed then (`review_operation_contract_test.go`, `review_wrong_exits_test.go`,
`review_validation_inconclusive_test.go`; all three since deleted by K23) used **no** K19 declaration: the overlay compile above reports nothing in
them, and `grep -w` of every K19 top-level name finds no hit there. In the other direction, emptying those three files
leaves every K19 file compiling, so K19 depends on nothing they define.

K19-internal (used across two original K19 files, names free): `dispositionForgedAuthorization` (review_repair →
review_repair_transition; the only use in review_repair_transition is inside the dead fixture below, so after the
rewrite it is local to File 3; File 1 may still host it).

Used inside one original only (names free): `managedAssetsTestContinuationCommand`, `splitContinuationCommand`,
`recordManagedAssetDigest`, `requireManagedAssetProvenanceNoError`, `requireManagedAssetProvenanceError`
(review_asset_provenance); `retiredReviewSnapshotIdentityForRepairTest` (review_repair, helper of a shared one);
`corruptedDispositionStatus` (review_repair_transition); `testRejectedValidatorDispositionCompiledCLI`,
`rejectedValidatorPrintedPreflight` (review_rejected_disposition); `inspectionCase` (type), `failingInspectionDeps`,
`inspectionContextError`, `canceledInspectionContext`, `newTargetedCandidateInspectionReview`, `replaceInspectionArg`,
`removeInspectionArg` (review_inspect_candidate); `pristineInvalidatedCLIFixture`, `abandonCLIArgs`,
`abandonCLIBinding` (review_abandon); `reviewAbandonAuthorizationLines` (const 8), `runReviewCommandNamedBy`,
`reviewLookupValues`, `assembleReviewAuthorization` (review_abandon_message); `incompleteCompactResidueDir`
(review_reclaim).

Dead (defined, never called; drop, do not recreate): `cloneReviewJSONDocument` (review_repair),
`writeNonPristineDispositionRepairFixture` (review_repair_transition; its removal also drops K19's only use of
`newInspectCLIState`, `writeReconcileCLIRecord` in that file and `compactReviewInputFromView`),
`requiredReviewTransitionArguments` (review_inspect_candidate).

Declarations K19 uses from other files: K0, K1 (`cli_regression_test.go`), K6, K10, K11, K13, K15, K16 and the kept
helper files `testhome`, `review_test_helpers`, `protocol_probe` (see "Shared dependencies"). K19 uses nothing defined
by K17, K18 or the three covered files.

## References to these files elsewhere in the repo

`git grep` of the eight `_test.go` basenames outside the files themselves (all hits are docs; no Go code, script or
build file reads these test files by path):
- `docs/specs/go/test-triage.md:85` (the K19 row) and `docs/specs/go/test-triage.tsv` rows 148 (abandon_message), 149
  (abandon), 154 (asset_provenance), 216 (inspect_candidate), 264 (reclaim), 273 (rejected_disposition), 278 (repair),
  279 (repair_transition).
- "Existing tests around the unit" lists: `docs/specs/go/cli-r8.md:1247-1255` (all eight); `cli-r4.md:1236` and
  `:1246` (asset_provenance: published-schema conformance, continuation executable and pattern) → File 2;
  `cli-r6.md:827`, `cli-r7.md:1011` and `reviewtransaction-t6.md:1253` (rejected_disposition, `Regression.ID`) →
  File 5.
- Unit specs naming these files as hosts of shared helpers: `tests-k6.md:95` (`staleManagedReviewerAssets` in
  `review_asset_provenance_test.go`) and `:101` (`retireCompactAuthorityForReviewRepairTest`,
  `authorityDispositionAuthorization` in `review_repair_test.go`) → File 1; `tests-k15.md:186` and `tests-k16.md:213`
  (`newCandidateInspectionReview` in `review_inspect_candidate_test.go`) → File 1; `tests-k10.md:548` (K10's shared
  `rctx2ReviewRepositoryContextForTest`/`replaceReviewContextArgument` exist because `review_inspect_candidate_test.go`
  calls them) → File 6.
- Line-number citations that the rewrite invalidates: `tests-k1.md:631-634` (`review_abandon_test.go:66, 113, 126,
  127` as call sites of the K1 abandon helpers) → File 7; `tests-k22.md:312` and `:556`, `:568`
  (`review_repair_test.go:356` is a comment citing `TestAuthorityDispositionExecuteReplayConvergesWithoutDoubleMove`,
  and `:39` names the production `authority_disposition_plan.go`) → File 3 (keep a comment citing that test name in
  `TestReviewRepairDispositionExecutionQuarantinesEligibleLeaf`, or update `tests-k22.md` in the same change);
  `tests-k21.md:1100` (`review_repair_transition_test.go:172`, a comment in the dead fixture naming
  `forgedRecoveryPair`) → disappears with the dead fixture; update or drop that note.
- User lists that mention K19 originals (not locations to update): `tests-k0.md:396-409, 443, 699-707`;
  `tests-k11.md:976-982`; `tests-k13.md:1064`; `tests-k15.md:7, 1023-1031, 1049`; `tests-k16.md:7, 100, 1061,
  1092-1093`; `tests-k6.md:583, 812, 864, 1000-1001`.
- `docs/specs/go/cli-r8.md:1110-1127` (mechanical list of test-only names production must not reuse) lists
  `authorityDispositionAuthorization`, `newCandidateInspectionReview` and
  `retireCompactAuthorityForReviewRepairTest`; the names survive, so the list stays valid.

**Test names cited elsewhere:** none. `git grep` of all 48 `Test…` names (including `docs/specs/prompts/**`, `bench/`,
`e2e/`, `skills/`, `internal/assets/`) finds them only in their own files' comments. The originals' comments cite
`TestAuthorityDispositionExecuteReplayConvergesWithoutDoubleMove` (K22, see above) and, internally,
`TestCaptureResultClassifiesStaleManagedAssetsAsTypedRefusal` and `TestManagedAssetsContinuationUsesInvokingExecutable`
(keep or drop). Issue numbers in comments (#3299, #4170, #4379, #4434, #1892, #2014, #1656, #3409, #3371, lsh#6207)
are context only.

## Done criteria

1. The eight new files compile in package `cli` with the eight originals deleted, and every other file (notably the
   K6 `compat_published_schema_test.go` and `compat_authority_history_test.go`, the K15
   `review_terminal_closure_e2e_test.go` and the K16 `review_lens_block_e2e_test.go` and
   `review_lens_block_assembly_test.go`) compiles unchanged: the four shared declarations exist with the same
   signatures and behavior (in particular `newCandidateInspectionReview`'s exact args, lineage `inspect-candidate` and
   returned index).
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. Counts: 48 test functions (File 2: 16, File 3: 12, File 4: 3, File 5: 1, File 6: 7, File 7: 5, File 8: 4); 81
   subtests = 23 (File 2: 4 + 1 + 5 registry rows + 1 + 8 + 4) + 11 (File 3: 3 + 8) + 2 (File 4) + 15 (File 5) + 30
   (File 6: 6 + 15 + 9).
4. Only the three File 4 tests call `t.Parallel()`; the only skips are the two in File 5 and the `os.Executable`
   skip in File 2; every swap of `os.Args` or `reviewManagedAssetsExecutablePath` is restored at cleanup.
5. `TestRejectedValidatorDispositionCompiledCLI` still checks `docs/review-authority-threat-model.md` against the
   compiled help, so that doc must not move.
6. The `test-triage.tsv` rows and the K19 row are left for the triage owner; `tests-k22.md` (`review_repair_test.go:356`)
   and `tests-k1.md:631-634` line citations are updated or the cited comment kept, as noted in References.
7. The dead helpers `cloneReviewJSONDocument`, `writeNonPristineDispositionRepairFixture` and
   `requiredReviewTransitionArguments` are not recreated.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_abandon_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_asset_provenance_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_inspect_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_operation_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repair_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repair_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_validation_inconclusive_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_wrong_exits_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
